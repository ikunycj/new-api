package model

import (
	"errors"
	"math"
	"time"

	"gorm.io/gorm"
)

// Rebuild each affected histogram once, after the last page. Idle seconds
// and minutes are represented by the unoccupied part of the covered range.
func finishConsoleAnalytics(tx *gorm.DB, boundary int64) error {
	if staged, _ := tx.Get("consoleStage"); staged == true {
		tx = tx.Session(&gorm.Session{NewDB: true})
		if err := publishConsoleAnalytics(tx); err != nil {
			return err
		}
	}
	dirty := tx.Model(&consoleDistribution{}).Select("bucket").Where("dirty AND bucket < ?", boundary)
	if err := tx.Where("bucket IN (?) AND metric <> 'response'", dirty).Delete(&consoleFrequency{}).Error; err != nil {
		return err
	}
	if err := tx.Exec(`
		WITH changed AS (
			SELECT bucket, carry FROM console_distributions WHERE dirty AND bucket < ?
		), events AS (
			SELECT bucket, bucket AS at_second, carry AS delta FROM changed
			UNION ALL
			SELECT s.bucket, s.second, s.delta FROM console_seconds s JOIN changed USING (bucket)
		), durations AS (
			SELECT bucket, SUM(SUM(delta)) OVER w AS active,
				LEAD(at_second, 1, bucket + ?) OVER w - at_second AS seconds
			FROM events GROUP BY bucket, at_second
			WINDOW w AS (PARTITION BY bucket ORDER BY at_second)
		), rates AS (
			SELECT bucket, requests, tokens FROM console_minutes JOIN changed USING (bucket)
		)
		INSERT INTO console_frequencies (bucket, metric, value, frequency)
		SELECT bucket, 'concurrency', active, SUM(seconds) FROM durations WHERE active > 0 GROUP BY bucket, active
		UNION ALL
		SELECT bucket, 'rpm', requests, COUNT(*) FROM rates GROUP BY bucket, requests
		UNION ALL
		SELECT bucket, 'tpm', tokens, COUNT(*) FROM rates WHERE tokens <> 0 GROUP BY bucket, tokens`, boundary, consoleSliceSeconds).Error; err != nil {
		return err
	}
	return tx.Model(&consoleDistribution{}).Where("dirty AND bucket < ?", boundary).Update("dirty", false).Error
}

type consoleHistogram []consoleFrequency

// Match PostgreSQL PERCENTILE_CONT on the expanded, ordered sample without
// materializing one entry per request or elapsed minute.
func (h consoleHistogram) continuous(p float64) float64 {
	var total int64
	for _, row := range h {
		total += row.Frequency
	}
	if total == 0 {
		return 0
	}
	rank := p * float64(total-1)
	lower := int64(math.Floor(rank))
	var count int64
	for i, row := range h {
		count += row.Frequency
		if count > lower {
			value := float64(row.Value)
			if count == lower+1 && i+1 < len(h) {
				value += (rank - float64(lower)) * (float64(h[i+1].Value) - value)
			}
			return value
		}
	}
	return 0
}

func (h consoleHistogram) threshold(seconds, percentile int64) int64 {
	var duration int64
	for _, row := range h {
		duration += row.Frequency
		if duration*100 >= seconds*percentile {
			return row.Value
		}
	}
	return 0
}

func readConsoleAnalytics(tx *gorm.DB, start, end int64, stats *AdminConsoleStats) error {
	firstDay := localDayStart(time.Unix(start, 0).In(time.Local))
	if firstDay < start {
		firstDay = nextLocalDay(firstDay)
	}
	lastDay := localDayStart(time.Unix(end, 0).In(time.Local))
	var active struct{ Users, Tokens int64 }
	if err := tx.Model(&consoleMember{}).
		Select(`COUNT(DISTINCT member_id) FILTER (WHERE kind = 'user') AS users,
			COUNT(DISTINCT member_id) FILTER (WHERE kind = 'token') AS tokens`).
		Where(`(daily AND bucket >= ? AND bucket < ?) OR
			(NOT daily AND bucket >= ? AND bucket < ?) OR
			(NOT daily AND bucket >= ? AND bucket < ?)`, firstDay, lastDay, start, min(end, firstDay), max(firstDay, lastDay), end).
		Scan(&active).Error; err != nil {
		return err
	}
	stats.APIKeys.Active = active.Tokens
	stats.Users.ActiveToday, stats.Users.ActiveWeek, stats.Users.ActiveMonth = active.Users, active.Users, active.Users
	var rows []consoleFrequency
	if err := tx.Model(&consoleFrequency{}).Select("metric, value, SUM(frequency) AS frequency").
		Where("bucket >= ? AND bucket < ?", start, end).Group("metric, value").Order("metric, value").Scan(&rows).Error; err != nil {
		return err
	}
	histograms := make(map[string]consoleHistogram)
	var elapsed float64
	var samples int64
	seconds := end - start
	idle := map[string]int64{"rpm": seconds / 60, "tpm": seconds / 60, "concurrency": seconds}
	for _, row := range rows {
		histograms[row.Metric] = append(histograms[row.Metric], row)
		if row.Metric == "response" {
			elapsed += float64(row.Value) * float64(row.Frequency)
			samples += row.Frequency
		} else {
			idle[row.Metric] -= row.Frequency
		}
	}
	for metric, count := range idle {
		if count < 0 {
			return errors.New("控制台分布统计超出已覆盖时段")
		}
		if count > 0 {
			histograms[metric] = append(consoleHistogram{{Frequency: count}}, histograms[metric]...)
		}
	}
	response, rpm, tpm, concurrency := histograms["response"], histograms["rpm"], histograms["tpm"], histograms["concurrency"]
	performance := &stats.Performance
	if samples > 0 {
		performance.AverageResponseSeconds = elapsed / float64(samples)
	}
	performance.TodayResponseP50Seconds = response.continuous(0.5)
	performance.TodayResponseP90Seconds = response.continuous(0.9)
	performance.TodayResponseP99Seconds = response.continuous(0.99)
	performance.TodayRPMP50 = rpm.continuous(0.5)
	performance.TodayRPMP90 = rpm.continuous(0.9)
	performance.TodayRPMP99 = rpm.continuous(0.99)
	performance.TodayTPMP50 = tpm.continuous(0.5)
	performance.TodayTPMP90 = tpm.continuous(0.9)
	performance.TodayTPMP99 = tpm.continuous(0.99)
	performance.ConcurrencyP50 = concurrency.threshold(seconds, 50)
	performance.ConcurrencyP90 = concurrency.threshold(seconds, 90)
	performance.ConcurrencyP99 = concurrency.threshold(seconds, 99)
	performance.MonthConcurrencyP50 = performance.ConcurrencyP50
	performance.MonthConcurrencyP90 = performance.ConcurrencyP90
	performance.MonthConcurrencyP95 = concurrency.threshold(seconds, 95)
	return nil
}
