package model

import (
	"errors"
	"math"

	"gorm.io/gorm"
)

// Only covered seconds and minutes contribute idle samples.
type consoleHistogram []usageFrequency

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
	var active struct{ Users, Tokens int64 }
	if err := tx.Model(&usageFlow{}).Select("COUNT(DISTINCT NULLIF(user_id,0)) AS users, COUNT(DISTINCT NULLIF(token_id,0)) AS tokens").Where("bucket>=? AND bucket<?", start, end).Scan(&active).Error; err != nil {
		return err
	}
	stats.APIKeys.Active = active.Tokens
	stats.Users.Active = active.Users
	var rows []usageFrequency
	// Counts and response times describe the recorded requests. Unknown load
	// during interrupted capture must never introduce fictitious idle minutes.
	missing := make(map[int64]struct{})
	if stats.Coverage != nil {
		for _, gap := range stats.Coverage.Incidents {
			from := max(start, gap.StartAt)
			for at := from - from%consoleSliceSeconds; at < min(end, gap.EndAt); at += consoleSliceSeconds {
				missing[at] = struct{}{}
			}
		}
	}
	q := tx.Model(&usageFrequency{}).Select("metric, value, SUM(frequency) AS frequency").Where("bucket >= ? AND bucket < ?", start, end)
	if len(missing) > 0 {
		buckets := make([]int64, 0, len(missing))
		for b := range missing {
			buckets = append(buckets, b)
		}
		q = q.Where("metric='response' OR bucket NOT IN ?", buckets)
	}
	if err := q.Group("metric, value").Order("metric, value").Scan(&rows).Error; err != nil {
		return err
	}
	histograms := make(map[string]consoleHistogram)
	var elapsed float64
	var samples int64
	seconds := end - start - int64(len(missing))*consoleSliceSeconds
	stats.Performance.LoadSeconds = seconds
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
		average := elapsed / float64(samples)
		performance.AverageResponseSeconds = &average
	}
	performance.ResponseP50Seconds = response.continuous(0.5)
	performance.ResponseP90Seconds = response.continuous(0.9)
	performance.ResponseP99Seconds = response.continuous(0.99)
	performance.RPMP50 = rpm.continuous(0.5)
	performance.RPMP90 = rpm.continuous(0.9)
	performance.RPMP99 = rpm.continuous(0.99)
	performance.TPMP50 = tpm.continuous(0.5)
	performance.TPMP90 = tpm.continuous(0.9)
	performance.TPMP99 = tpm.continuous(0.99)
	performance.ConcurrencyP50 = concurrency.threshold(seconds, 50)
	performance.ConcurrencyP90 = concurrency.threshold(seconds, 90)
	performance.ConcurrencyP99 = concurrency.threshold(seconds, 99)
	return nil
}
