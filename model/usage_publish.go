package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

const consoleSliceSeconds int64 = 5 * 60

func localDayStart(t time.Time) int64 {
	local := t.In(time.Local)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local).Unix()
}

func nextLocalDay(start int64) int64 {
	return time.Unix(start, 0).In(time.Local).AddDate(0, 0, 1).Unix()
}

type ConsoleRollupResult struct {
	Rows           int   `json:"rows"`
	CompleteBefore int64 `json:"logs_complete_before"`
	Pending        bool  `json:"pending"`
}

func RunConsoleRollup(ctx context.Context, boundary int64) (ConsoleRollupResult, error) {
	if boundary <= 0 || boundary%consoleSliceSeconds != 0 || boundary > time.Now().Unix() {
		return ConsoleRollupResult{}, errors.New("invalid usage publication boundary")
	}
	var result ConsoleRollupResult
	// A 5-minute publication can cover one complete local day in a single call,
	// including the 25-hour day at a daylight-saving transition.
	for i := 0; i < 300; i++ {
		step, err := publishUsage(ctx, boundary)
		if err != nil {
			return result, err
		}
		result.Rows += step.Rows
		result.CompleteBefore, result.Pending = step.CompleteBefore, step.Pending
		if !step.Pending {
			break
		}
	}
	return result, nil
}

// Each transaction applies only logs that became visible since the previous
// snapshot. This also catches a transaction that committed late into an older
// time bucket, without replacing already-published data from which logs expired.
func publishUsage(ctx context.Context, boundary int64) (ConsoleRollupResult, error) {
	var result ConsoleRollupResult
	err := LOG_DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state usageProgress
		if err := lockForUpdate(tx).First(&state, 1).Error; err != nil {
			return err
		}
		start := state.UntilAt
		stop := max(start, min(start+consoleSliceSeconds, boundary))
		var snapshot string
		if err := tx.Raw("SELECT txid_current_snapshot()::text").Scan(&snapshot).Error; err != nil {
			return err
		}

		predicate := "created_at >= ? AND created_at < ? AND type IN ?"
		args := []any{state.FromAt, stop, []int{LogTypeConsume, LogTypeError, LogTypeRefund}}
		if state.Snapshot != "" {
			predicate += ` AND (created_at >= ? OR
				(ingest_xid >= txid_snapshot_xmin(?::txid_snapshot)
				AND NOT txid_visible_in_snapshot(ingest_xid, ?::txid_snapshot)))`
			args = append(args, start, state.Snapshot, state.Snapshot)
		}

		var affected []struct {
			Bucket int64
			Rows   int64
		}
		bucketExpr := fmt.Sprintf("created_at - created_at %% %d", consoleSliceSeconds)
		if err := tx.Model(&Log{}).
			Select(bucketExpr+" AS bucket, COUNT(*) AS rows").
			Where(predicate, args...).
			Group(bucketExpr).
			Order("bucket").
			Scan(&affected).Error; err != nil {
			return err
		}
		if stop == start && len(affected) == 0 {
			result.CompleteBefore = start
			return nil
		}
		for _, bucket := range affected {
			result.Rows += int(bucket.Rows)
		}
		source := tx.Model(&Log{}).Where(predicate, args...).Select(`created_at, type, origin, event_id, user_id, token_id, model_name, "group" AS use_group,
			channel_id, node_name, prompt_tokens, completion_tokens, quota, cache_stats_available,
			input_tokens_total, cache_read_tokens, cache_write_tokens, is_stream, ttft_ms, use_time,
			cost_quota, cost_backfilled`)
		if err := addNewLogUsage(tx, source); err != nil {
			return err
		}

		hours := make(map[int64]struct{})
		days := make(map[int64]struct{})
		// Materialize every closed parent period, including periods whose last
		// 5-minute bucket had no events. Sparse aggregate tables still omit
		// empty dimension combinations.
		for hour := start - start%3600; hour+3600 <= stop; hour += 3600 {
			if hour+3600 > start {
				hours[hour] = struct{}{}
			}
		}
		for day := localDayStart(time.Unix(start, 0)); nextLocalDay(day) <= stop; day = nextLocalDay(day) {
			if nextLocalDay(day) > start {
				days[day] = struct{}{}
			}
		}
		for _, bucket := range affected {
			hour := bucket.Bucket - bucket.Bucket%3600
			if hour+3600 <= stop {
				hours[hour] = struct{}{}
			}
			// A local day can close before its last UTC hour does.
			day := localDayStart(time.Unix(bucket.Bucket, 0))
			if nextLocalDay(day) <= stop {
				days[day] = struct{}{}
			}
		}
		for hour := range hours {
			if err := rebuildUsagePeriod(tx, "usage_1h", hour, 3600); err != nil {
				return err
			}
		}
		for day := range days {
			if err := rebuildUsagePeriod(tx, "usage_1d", day, nextLocalDay(day)-day); err != nil {
				return err
			}
		}

		result.CompleteBefore, result.Pending = stop, stop < boundary
		state.UntilAt, state.Snapshot, state.PublishedAt = stop, snapshot, time.Now().Unix()
		state.Revision++
		return tx.Save(&state).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ConsoleRollupResult{}, err
	}
	return result, nil
}

func addNewLogUsage(tx, source *gorm.DB) error {
	query := fmt.Sprintf(`
		WITH source AS (?)
		INSERT INTO usage_5m (
			bucket_start,user_id,token_id,model_name,use_group,channel_id,node_name,
			count,failed,prompt_tokens,completion_tokens,quota,charged,refunded,
			cache_input,cache_read,cache_write,cache_requests,cache_hits,
			ttft_sum,ttft_count,response_sum,response_count,cost_quota,unpriced,cost_backfilled,
			consume_count,refund_count
		)
		SELECT created_at - created_at %% %d, user_id, token_id, model_name, use_group, channel_id, node_name,
			COUNT(*) FILTER (WHERE type=%d AND event_id NOT LIKE 'task:settle:%%' AND event_id NOT LIKE 'fee:violation:%%'),
			COUNT(*) FILTER (WHERE type=%d),
			COALESCE(SUM(prompt_tokens) FILTER (WHERE type=%d),0),
			COALESCE(SUM(completion_tokens) FILTER (WHERE type=%d),0),
			COALESCE(SUM(quota) FILTER (WHERE type=%d),0),
			COALESCE(SUM(quota) FILTER (WHERE type=%d AND origin='customer'),0),
			COALESCE(SUM(quota) FILTER (WHERE type=%d AND origin='customer'),0),
			COALESCE(SUM(input_tokens_total) FILTER (WHERE type=%d AND cache_stats_available),0),
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE type=%d AND cache_stats_available),0),
			COALESCE(SUM(cache_write_tokens) FILTER (WHERE type=%d AND cache_stats_available),0),
			COUNT(*) FILTER (WHERE type=%d AND cache_stats_available),
			COUNT(*) FILTER (WHERE type=%d AND cache_stats_available AND cache_read_tokens>0),
			COALESCE(SUM(ttft_ms) FILTER (WHERE type=%d AND is_stream AND ttft_ms IS NOT NULL),0),
			COUNT(ttft_ms) FILTER (WHERE type=%d AND is_stream),
			COALESCE(SUM(use_time) FILTER (WHERE type=%d AND use_time>0 AND event_id NOT LIKE 'task:settle:%%' AND event_id NOT LIKE 'fee:violation:%%'),0),
			COUNT(*) FILTER (WHERE type=%d AND use_time>0 AND event_id NOT LIKE 'task:settle:%%' AND event_id NOT LIKE 'fee:violation:%%'),
			CASE WHEN COUNT(*) FILTER (WHERE type=%d AND cost_quota IS NULL)=0 THEN COALESCE(SUM(cost_quota) FILTER (WHERE type=%d),0) END,
			COUNT(*) FILTER (WHERE type=%d AND cost_quota IS NULL),
			COALESCE(bool_or(cost_backfilled) FILTER (WHERE type=%d),false),
			COUNT(*) FILTER (WHERE type=%d),
			COUNT(*) FILTER (WHERE type=%d)
		FROM source
		GROUP BY 1,2,3,4,5,6,7
		ON CONFLICT (bucket_start,user_id,token_id,model_name,use_group,channel_id,node_name) DO UPDATE SET
			count=usage_5m.count+EXCLUDED.count,
			failed=usage_5m.failed+EXCLUDED.failed,
			prompt_tokens=usage_5m.prompt_tokens+EXCLUDED.prompt_tokens,
			completion_tokens=usage_5m.completion_tokens+EXCLUDED.completion_tokens,
			quota=usage_5m.quota+EXCLUDED.quota,
			charged=usage_5m.charged+EXCLUDED.charged,
			refunded=usage_5m.refunded+EXCLUDED.refunded,
			cache_input=usage_5m.cache_input+EXCLUDED.cache_input,
			cache_read=usage_5m.cache_read+EXCLUDED.cache_read,
			cache_write=usage_5m.cache_write+EXCLUDED.cache_write,
			cache_requests=usage_5m.cache_requests+EXCLUDED.cache_requests,
			cache_hits=usage_5m.cache_hits+EXCLUDED.cache_hits,
			ttft_sum=usage_5m.ttft_sum+EXCLUDED.ttft_sum,
			ttft_count=usage_5m.ttft_count+EXCLUDED.ttft_count,
			response_sum=usage_5m.response_sum+EXCLUDED.response_sum,
			response_count=usage_5m.response_count+EXCLUDED.response_count,
			cost_quota=usage_5m.cost_quota+EXCLUDED.cost_quota,
			unpriced=usage_5m.unpriced+EXCLUDED.unpriced,
			cost_backfilled=usage_5m.cost_backfilled OR EXCLUDED.cost_backfilled,
			consume_count=usage_5m.consume_count+EXCLUDED.consume_count,
			refund_count=usage_5m.refund_count+EXCLUDED.refund_count
	`, consoleSliceSeconds,
		LogTypeConsume, LogTypeError,
		LogTypeConsume, LogTypeConsume, LogTypeConsume, LogTypeConsume, LogTypeRefund,
		LogTypeConsume, LogTypeConsume, LogTypeConsume, LogTypeConsume, LogTypeConsume,
		LogTypeConsume, LogTypeConsume,
		LogTypeConsume, LogTypeConsume,
		LogTypeConsume, LogTypeConsume,
		LogTypeConsume, LogTypeConsume,
		LogTypeConsume, LogTypeRefund)
	return tx.Exec(query, source).Error
}

func rebuildUsagePeriod(tx *gorm.DB, destination string, bucket, period int64) error {
	if err := tx.Exec("DELETE FROM "+destination+" WHERE bucket_start=?", bucket).Error; err != nil {
		return err
	}
	return insertUsagePeriods(tx, destination, bucket, bucket+period)
}

// Hourly backfills can group an entire range at once. Each day uses its
// actual local midnight boundaries, including days with a clock change.
func insertUsagePeriods(tx *gorm.DB, destination string, start, end int64) error {
	source := "usage_5m"
	bucket := "bucket_start - bucket_start % 3600"
	if destination == "usage_1d" {
		// Whole UTC hours cover the day exactly only when both local
		// midnights align. Otherwise use the five-minute buckets directly.
		if start%3600 == 0 && end%3600 == 0 {
			source = "usage_1h"
		}
		bucket = fmt.Sprintf("%d::bigint", start)
	}
	return tx.Exec(fmt.Sprintf(`
		INSERT INTO %s (
			bucket_start,user_id,token_id,model_name,use_group,channel_id,node_name,
			count,failed,prompt_tokens,completion_tokens,quota,charged,refunded,
			cache_input,cache_read,cache_write,cache_requests,cache_hits,
			ttft_sum,ttft_count,response_sum,response_count,cost_quota,unpriced,cost_backfilled,
			consume_count,refund_count
		)
		SELECT %s,user_id,token_id,model_name,use_group,channel_id,node_name,
			SUM(count),SUM(failed),SUM(prompt_tokens),SUM(completion_tokens),SUM(quota),SUM(charged),SUM(refunded),
			SUM(cache_input),SUM(cache_read),SUM(cache_write),SUM(cache_requests),SUM(cache_hits),
			SUM(ttft_sum),SUM(ttft_count),SUM(response_sum),SUM(response_count),CASE WHEN SUM(unpriced)=0 THEN SUM(cost_quota) END,SUM(unpriced),
			bool_or(cost_backfilled),SUM(consume_count),SUM(refund_count)
		FROM %s WHERE bucket_start>=? AND bucket_start<? GROUP BY 1,2,3,4,5,6,7
	`, destination, bucket, source), start, end).Error
}
