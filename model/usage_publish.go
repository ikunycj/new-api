package model

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
)

const consoleSliceSeconds int64 = 15 * 60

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
	for i := 0; i < 120; i++ {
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

// Each transaction publishes one closed bucket and any earlier corrections.
// An older XID can commit after a higher one; the previous snapshot, not the
// highest sequence or timestamp, determines which transactions are new.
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
		// Only newly visible rows can change a published bucket. Include new
		// completions whose span starts before this bucket, even on the first pass.
		buckets := map[int64]bool{}
		if stop > start {
			buckets[start] = true
		}
		var affected []struct{ Bucket, FirstAt, Count int64 }
		q := tx.Model(&UsageEvent{}).Select(`occurred_at - occurred_at % 900 AS bucket,
 MIN(COALESCE(started_at,occurred_at)) AS first_at,COUNT(*) AS count`).
			Where("occurred_at >= ? AND occurred_at < ?", state.FromAt, stop)
		if state.Snapshot != "" {
			q = q.Where(`occurred_at >= ? OR (ingest_xid >= txid_snapshot_xmin(?::txid_snapshot) AND NOT txid_visible_in_snapshot(ingest_xid,?::txid_snapshot))`, start, state.Snapshot, state.Snapshot)
		}
		if err := q.Group("occurred_at - occurred_at % 900").Scan(&affected).Error; err != nil {
			return err
		}
		for _, a := range affected {
			result.Rows += int(a.Count)
			buckets[a.Bucket] = true
			for b := max(state.FromAt, a.FirstAt-a.FirstAt%consoleSliceSeconds); b < a.Bucket; b += consoleSliceSeconds {
				if _, ok := buckets[b]; !ok {
					buckets[b] = false
				}
			}
		}
		result.CompleteBefore, result.Pending = stop, stop < boundary
		if len(buckets) == 0 {
			return nil
		}
		days := map[int64]bool{}
		for b, full := range buckets {
			if full {
				if err := rebuildUsageBucket(tx, b); err != nil {
					return err
				}
				days[localDayStart(time.Unix(b, 0))] = true
			}
			if err := rebuildConcurrency(tx, b, stop); err != nil {
				return err
			}
		}
		for day := range days {
			if err := rebuildUsageDay(tx, day); err != nil {
				return err
			}
		}
		state.UntilAt, state.Snapshot, state.PublishedAt = stop, snapshot, time.Now().Unix()
		state.Revision++
		return tx.Save(&state).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ConsoleRollupResult{}, err
	}
	return result, nil
}

// Replacement, including the cumulative delta, is atomic with the watermark.
func rebuildUsageBucket(tx *gorm.DB, b int64) error {
	end := b + consoleSliceSeconds
	if err := tx.Exec(`UPDATE usage_channel_total t SET tokens=t.tokens-s.prompt_tokens-s.completion_tokens,
 base_usd=t.base_usd-s.base_usd,base_cny=t.base_cny-s.base_cny,unpriced=t.unpriced-s.unpriced
 FROM usage_channel_15m s WHERE s.bucket_start=? AND s.channel_id=t.channel_id`, b).Error; err != nil {
		return err
	}
	for _, model := range []any{&usageChannel{}, &usageFlow{}, &usageCacheMinute{}, &usageFrequency{}} {
		col := "bucket"
		switch model.(type) {
		case *usageChannel:
			col = "bucket_start"
		case *usageCacheMinute:
			col = "minute"
		}
		if err := tx.Where(col+" >= ? AND "+col+" < ?", b, end).Delete(model).Error; err != nil {
			return err
		}
	}
	if err := tx.Exec(`WITH e AS (SELECT *,kind=? AS consumed FROM usage_events WHERE occurred_at>=? AND occurred_at<?)
 INSERT INTO usage_channel_15m (bucket_start,channel_id,success,failed,prompt_tokens,completion_tokens,quota,charged,refunded,
 cache_input,cache_read,cache_write,base_usd,base_cny,unpriced,ttft_sum,ttft_count)
 SELECT ?,channel_id,COUNT(*) FILTER (WHERE consumed),COUNT(*) FILTER (WHERE kind=?),
 SUM(CASE WHEN consumed THEN prompt_tokens ELSE 0 END),SUM(CASE WHEN consumed THEN completion_tokens ELSE 0 END),
 SUM(CASE WHEN consumed THEN quota ELSE 0 END),SUM(CASE WHEN consumed AND origin='customer' THEN quota ELSE 0 END),
 SUM(CASE WHEN kind=? AND origin='customer' THEN quota ELSE 0 END),
 SUM(CASE WHEN consumed AND cache_available THEN cache_input ELSE 0 END),
 SUM(CASE WHEN consumed AND cache_available THEN cache_read ELSE 0 END),SUM(CASE WHEN consumed AND cache_available THEN cache_write ELSE 0 END),
 SUM(base_usd),SUM(base_cny),COUNT(*) FILTER (WHERE consumed AND price_error<>''),
 COALESCE(SUM(ttft_ms) FILTER (WHERE consumed AND is_stream),0),COUNT(ttft_ms) FILTER (WHERE consumed AND is_stream)
 FROM e GROUP BY channel_id`, LogTypeConsume, b, end, b, LogTypeError, LogTypeRefund).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO usage_channel_total AS t (channel_id,tokens,base_usd,base_cny,unpriced)
 SELECT channel_id,prompt_tokens+completion_tokens,base_usd,base_cny,unpriced FROM usage_channel_15m WHERE bucket_start=?
 ON CONFLICT(channel_id) DO UPDATE SET tokens=t.tokens+excluded.tokens,base_usd=t.base_usd+excluded.base_usd,
 base_cny=t.base_cny+excluded.base_cny,unpriced=t.unpriced+excluded.unpriced`, b).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO usage_flow_15m (bucket,user_id,token_id,model_name,use_group,channel_id,node_name,count,prompt_tokens,completion_tokens,quota)
 SELECT ?,user_id,token_id,model,pricing_group,channel_id,node,COUNT(*),SUM(prompt_tokens),SUM(completion_tokens),SUM(quota)
 FROM usage_events WHERE kind=? AND occurred_at>=? AND occurred_at<? GROUP BY user_id,token_id,model,pricing_group,channel_id,node`, b, LogTypeConsume, b, end).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO usage_cache_minute (minute,channel_id,pricing_group,requests,hits,input_tokens,read_tokens,write_tokens)
 SELECT occurred_at-occurred_at%60,channel_id,pricing_group,COUNT(*),COUNT(*) FILTER (WHERE cache_read>0),SUM(cache_input),SUM(cache_read),SUM(cache_write)
 FROM usage_events WHERE kind=? AND cache_available AND occurred_at>=? AND occurred_at<? GROUP BY 1,2,3`, LogTypeConsume, b, end).Error; err != nil {
		return err
	}
	return tx.Exec(`WITH e AS (SELECT occurred_at,started_at,prompt_tokens,completion_tokens FROM usage_events WHERE kind=? AND occurred_at>=? AND occurred_at<?),
 rates AS (SELECT occurred_at/60,COUNT(*) AS rpm,SUM(prompt_tokens+completion_tokens) AS tpm FROM e GROUP BY 1)
 INSERT INTO usage_frequency_15m (bucket,metric,value,frequency)
 SELECT ?::bigint,'response',occurred_at-started_at,COUNT(*) FROM e WHERE started_at IS NOT NULL GROUP BY 3
 UNION ALL SELECT ?::bigint,'rpm',rpm,COUNT(*) FROM rates GROUP BY rpm
 UNION ALL SELECT ?::bigint,'tpm',tpm,COUNT(*) FROM rates WHERE tpm>0 GROUP BY tpm`, LogTypeConsume, b, end, b, b, b).Error
}

func rebuildConcurrency(tx *gorm.DB, b, stop int64) error {
	if err := tx.Where("bucket=? AND metric='concurrency'", b).Delete(&usageFrequency{}).Error; err != nil {
		return err
	}
	end := b + consoleSliceSeconds
	return tx.Exec(`WITH spans AS (
 SELECT GREATEST(started_at,?) AS first_at,LEAST(occurred_at,?) AS last_at FROM usage_events
 WHERE kind=? AND started_at IS NOT NULL AND occurred_at<? AND int8range(started_at,occurred_at,'[)') && int8range(?,?,'[)')
 ), changes AS (SELECT first_at AS at_second,1 AS delta FROM spans UNION ALL SELECT last_at,-1 FROM spans),
 durations AS (SELECT SUM(SUM(delta)) OVER (ORDER BY at_second) AS active,LEAD(at_second) OVER (ORDER BY at_second)-at_second AS seconds FROM changes GROUP BY at_second)
 INSERT INTO usage_frequency_15m (bucket,metric,value,frequency)
 SELECT ?,'concurrency',active,SUM(seconds) FROM durations WHERE active>0 GROUP BY active`, b, end, LogTypeConsume, stop, b, end, b).Error
}

func rebuildUsageDay(tx *gorm.DB, day int64) error {
	end := nextLocalDay(day)
	if err := tx.Where("bucket_start=?", day).Delete(&usageChannelDay{}).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO usage_channel_day (bucket_start,channel_id,success,failed,prompt_tokens,completion_tokens,cache_input,cache_read,cache_write,quota,charged,refunded,base_usd,base_cny,unpriced,ttft_sum,ttft_count)
 SELECT ?,channel_id,SUM(success),SUM(failed),SUM(prompt_tokens),SUM(completion_tokens),SUM(cache_input),SUM(cache_read),SUM(cache_write),SUM(quota),SUM(charged),SUM(refunded),SUM(base_usd),SUM(base_cny),SUM(unpriced),SUM(ttft_sum),SUM(ttft_count)
 FROM usage_channel_15m WHERE bucket_start>=? AND bucket_start<? GROUP BY channel_id`, day, day, end).Error; err != nil {
		return err
	}
	for _, dim := range []struct{ table, key string }{{"usage_user_day", "user_id"}, {"usage_model_day", "model_name"}} {
		if err := tx.Exec("DELETE FROM "+dim.table+" WHERE day=?", day).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO "+dim.table+" (day,"+dim.key+",count,token_used,quota) SELECT ?,"+dim.key+`,SUM(count),SUM(prompt_tokens+completion_tokens),SUM(quota) FROM usage_flow_15m WHERE bucket>=? AND bucket<? GROUP BY 2`, day, day, end).Error; err != nil {
			return err
		}
	}
	return nil
}
