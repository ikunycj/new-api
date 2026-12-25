package model

import (
	"errors"
	"math"

	"gorm.io/gorm"
)

// Aggregate metrics remain available after log details expire. Exact
// distributions are calculated only while the selected interval's logs remain.
func readConsoleAnalytics(tx *gorm.DB, start, end int64, stats *AdminConsoleStats) error {
	var active struct {
		Users  int64
		Tokens int64
	}
	if err := usageRows(tx, start, end, 86400).
		Where("count > 0").
		Select("COUNT(DISTINCT NULLIF(user_id,0)) AS users,COUNT(DISTINCT NULLIF(token_id,0)) AS tokens").
		Scan(&active).Error; err != nil {
		return err
	}
	stats.APIKeys.Active = active.Tokens
	stats.Users.Active = active.Users

	var incidents []UsageGap
	if stats.Coverage != nil {
		incidents = stats.Coverage.Incidents
	}
	missingBuckets := consoleMissingBuckets(incidents, start, end)
	// Recorded request durations remain valid during a capture incident.
	// Only load metrics need to exclude the affected wall-clock intervals.
	responseRows := usageRows(tx, start, end, 86400)
	var response struct {
		Sum   float64
		Count int64
	}
	if err := responseRows.Select("COALESCE(SUM(response_sum),0) AS sum,COALESCE(SUM(response_count),0) AS count").Scan(&response).Error; err != nil {
		return err
	}
	performance := &stats.Performance
	performance.LoadSeconds = end - start - int64(len(missingBuckets))*consoleSliceSeconds
	if response.Count > 0 {
		average := response.Sum / float64(response.Count)
		performance.AverageResponseSeconds = &average
	}
	if stats.Coverage == nil || !stats.Coverage.PerformanceAvailable {
		return nil
	}

	var state usageProgress
	if err := tx.First(&state, 1).Error; err != nil {
		return err
	}
	detailLogs := tx.Model(&Log{}).
		Where("created_at>=? AND created_at<? AND type=?", start, end, LogTypeConsume).
		Where("event_id NOT LIKE ? AND event_id NOT LIKE ?", TaskSettlementEventPrefix+"%", violationFeeEventPrefix+"%").
		Where("txid_visible_in_snapshot(ingest_xid,?::txid_snapshot)", state.Snapshot)

	var preciseResponse struct {
		P50     float64
		P90     float64
		P99     float64
		Samples int64
	}
	if err := detailLogs.Select(
		"PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY use_time) FILTER (WHERE use_time>0) AS p50," +
			"PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY use_time) FILTER (WHERE use_time>0) AS p90," +
			"PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY use_time) FILTER (WHERE use_time>0) AS p99," +
			"COUNT(*) FILTER (WHERE use_time>0) AS samples").Scan(&preciseResponse).Error; err != nil {
		return err
	}

	var missing []int64
	for bucket := range missingBuckets {
		missing = append(missing, bucket)
	}
	rateSQL := `WITH minutes AS (
		SELECT generate_series(?::bigint,?::bigint-60,60) AS minute
	), rates AS (
		SELECT created_at-created_at%60 AS minute,COUNT(*) AS rpm,
			SUM(prompt_tokens::bigint+completion_tokens::bigint) AS tpm
		FROM logs
		WHERE type=? AND created_at>=? AND created_at<?
			AND event_id NOT LIKE ? AND event_id NOT LIKE ?
			AND txid_visible_in_snapshot(ingest_xid,?::txid_snapshot)
		GROUP BY 1
	)
	SELECT PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY COALESCE(rpm,0)) AS rpm_p50,
		PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY COALESCE(rpm,0)) AS rpm_p90,
		PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY COALESCE(rpm,0)) AS rpm_p99,
		PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY COALESCE(tpm,0)) AS tpm_p50,
		PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY COALESCE(tpm,0)) AS tpm_p90,
		PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY COALESCE(tpm,0)) AS tpm_p99
	FROM minutes LEFT JOIN rates USING (minute)`
	rateArgs := []any{start, end, LogTypeConsume, start, end, TaskSettlementEventPrefix + "%", violationFeeEventPrefix + "%", state.Snapshot}
	if len(missing) > 0 {
		rateSQL += " WHERE minute - minute % ? NOT IN ?"
		rateArgs = append(rateArgs, consoleSliceSeconds, missing)
	}
	var rates struct {
		RPMP50 float64 `gorm:"column:rpm_p50"`
		RPMP90 float64 `gorm:"column:rpm_p90"`
		RPMP99 float64 `gorm:"column:rpm_p99"`
		TPMP50 float64 `gorm:"column:tpm_p50"`
		TPMP90 float64 `gorm:"column:tpm_p90"`
		TPMP99 float64 `gorm:"column:tpm_p99"`
	}
	if err := tx.Raw(rateSQL, rateArgs...).Scan(&rates).Error; err != nil {
		return err
	}

	// Clip every retained request span to each covered five-minute bucket. This
	// excludes only gap intervals when a request crosses an incident boundary.
	concurrencySQL := `WITH covered AS (
		SELECT generate_series(?::bigint,?::bigint-?::bigint,?::bigint) AS bucket
	), spans AS (
		SELECT GREATEST(l.created_at-l.use_time,covered.bucket) AS first_at,
			LEAST(l.created_at,covered.bucket+?) AS last_at
		FROM logs l CROSS JOIN covered
		WHERE l.type=? AND l.use_time>0
			AND l.created_at>covered.bucket AND l.created_at-l.use_time<covered.bucket+?
			AND l.event_id NOT LIKE ? AND l.event_id NOT LIKE ?
			AND txid_visible_in_snapshot(l.ingest_xid,?::txid_snapshot)`
	concurrencyArgs := []any{start, end, consoleSliceSeconds, consoleSliceSeconds, consoleSliceSeconds,
		LogTypeConsume, consoleSliceSeconds, TaskSettlementEventPrefix + "%", violationFeeEventPrefix + "%", state.Snapshot}
	if len(missing) > 0 {
		concurrencySQL += " AND covered.bucket NOT IN ?"
		concurrencyArgs = append(concurrencyArgs, missing)
	}
	concurrencySQL += `
	), changes AS (
		SELECT first_at AS at_second,1 AS delta FROM spans
		UNION ALL SELECT last_at,-1 FROM spans
	), durations AS (
		SELECT SUM(SUM(delta)) OVER (ORDER BY at_second) AS active,
			LEAD(at_second) OVER (ORDER BY at_second)-at_second AS seconds
		FROM changes GROUP BY at_second
	)
	SELECT active,SUM(seconds) AS seconds FROM durations WHERE active>0 GROUP BY active ORDER BY active`
	var activeDurations []struct {
		Active  int64
		Seconds int64
	}
	if err := tx.Raw(concurrencySQL, concurrencyArgs...).Scan(&activeDurations).Error; err != nil {
		return err
	}

	if preciseResponse.Samples > 0 {
		performance.ResponseP50Seconds = preciseResponse.P50
		performance.ResponseP90Seconds = preciseResponse.P90
		performance.ResponseP99Seconds = preciseResponse.P99
	}
	performance.RPMP50, performance.RPMP90, performance.RPMP99 = rates.RPMP50, rates.RPMP90, rates.RPMP99
	performance.TPMP50, performance.TPMP90, performance.TPMP99 = rates.TPMP50, rates.TPMP90, rates.TPMP99

	var activeSeconds int64
	for _, row := range activeDurations {
		activeSeconds += row.Seconds
	}
	idleSeconds := performance.LoadSeconds - activeSeconds
	if idleSeconds < 0 {
		return errors.New("控制台分布统计超出已覆盖时段")
	}
	if idleSeconds > 0 {
		activeDurations = append([]struct {
			Active  int64
			Seconds int64
		}{{Seconds: idleSeconds}}, activeDurations...)
	}
	performance.ConcurrencyP50 = concurrencyPercentile(activeDurations, performance.LoadSeconds, 50)
	performance.ConcurrencyP90 = concurrencyPercentile(activeDurations, performance.LoadSeconds, 90)
	performance.ConcurrencyP99 = concurrencyPercentile(activeDurations, performance.LoadSeconds, 99)
	return nil
}

func consoleMissingBuckets(incidents []UsageGap, start, end int64) map[int64]struct{} {
	missing := make(map[int64]struct{})
	for _, gap := range incidents {
		from := max(start, gap.StartAt)
		for at := from - from%consoleSliceSeconds; at < min(end, gap.EndAt); at += consoleSliceSeconds {
			missing[at] = struct{}{}
		}
	}
	return missing
}

func concurrencyPercentile(rows []struct {
	Active  int64
	Seconds int64
}, totalSeconds int64, percentile int64) int64 {
	if totalSeconds <= 0 {
		return 0
	}
	target := math.Ceil(float64(totalSeconds) * float64(percentile) / 100)
	var duration int64
	for _, row := range rows {
		duration += row.Seconds
		if float64(duration) >= target {
			return row.Active
		}
	}
	return 0
}
