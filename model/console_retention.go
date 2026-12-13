package model

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// An empty baseline day has no staged rows. Start from the legacy evidence so
// a day with fully expired raw data cannot be published as a verified zero.
func markConsoleBaselineGaps(tx *gorm.DB, start, end int64) error {
	if !tx.Migrator().HasTable(&ChannelUsageRollup{}) {
		return nil
	}
	return tx.Exec(`INSERT INTO console_days (bucket_start,dirty,sealed,missing)
		SELECT DISTINCT legacy.bucket_start, false, false, true
		FROM channel_usage_rollups legacy
		LEFT JOIN console_usage_days current_day ON current_day.bucket_start = legacy.bucket_start
			AND current_day.channel_id = legacy.channel_id
		WHERE legacy.bucket_start >= ? AND legacy.bucket_start < ?
			AND (legacy.request_count > COALESCE(current_day.success,0)
				OR legacy.prompt_tokens > COALESCE(current_day.prompt_tokens,0)
				OR legacy.completion_tokens > COALESCE(current_day.completion_tokens,0)
				OR legacy.quota > COALESCE(current_day.quota,0))
		ON CONFLICT (bucket_start) DO UPDATE SET missing=true`,
		start, localDayStart(time.Unix(end, 0))).Error
}

// Only the channel day task may replace channel_usage_rollups. A late log
// invalidates the day in the same transaction that publishes its projection.
func reconcileConsoleDay(ctx context.Context) (bool, int, error) {
	var updated bool
	var count int
	err := LOG_DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state LogRollupState
		if err := lockForUpdate(tx).Where("id = ?", logRollupStateID).Find(&state).Error; err != nil {
			return err
		}
		var progress consoleLogState
		if err := tx.Where("id=1").Find(&progress).Error; err != nil {
			return err
		}
		var day consoleDay
		result := lockForUpdate(tx).Where("dirty AND NOT missing AND bucket_start >= ? AND bucket_start < ?", state.ExcludedBefore, min(state.ReadyBefore, localDayStart(time.Unix(progress.CompleteBefore, 0)))).Order("bucket_start").Limit(1).Find(&day)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		var err error
		count, err = publishChannelUsageDay(tx, day.BucketStart)
		updated = err == nil
		return err
	})
	return updated, count, err
}

func publishChannelUsageDay(tx *gorm.DB, day int64) (int, error) {
	var marker consoleDay
	if err := lockForUpdate(tx).Where("bucket_start = ?", day).Find(&marker).Error; err != nil {
		return 0, err
	}
	if marker.Missing {
		return 0, errors.New("历史明细不完整，保留已有渠道日汇总")
	}
	var rows []consoleUsageDay
	if err := tx.Where("bucket_start = ? AND channel_id > 0 AND success > 0", day).Find(&rows).Error; err != nil {
		return 0, err
	}
	var previous []ChannelUsageRollup
	if err := tx.Where("bucket_start = ?", day).Find(&previous).Error; err != nil {
		return 0, err
	}
	byChannel := make(map[int]consoleUsageDay, len(rows))
	for _, row := range rows {
		byChannel[row.ChannelID] = row
	}
	for _, old := range previous {
		row := byChannel[old.ChannelID]
		if row.Success < old.RequestCount || row.PromptTokens < old.PromptTokens || row.CompletionTokens < old.CompletionTokens || row.Quota < old.Quota {
			return 0, tx.Model(&consoleDay{}).Where("bucket_start=?", day).Update("missing", true).Error
		}
	}
	var count int
	result := make([]ChannelUsageRollup, 0, len(rows))
	for _, row := range rows {
		count += int(row.Success)
		result = append(result, ChannelUsageRollup{BucketStart: day, ChannelID: row.ChannelID, RequestCount: row.Success,
			PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens, Quota: row.Quota, BaseCostUSD: row.BaseUSD,
			BaseCostCNY: row.BaseCNY + row.FloatingUSD*operation_setting.USDExchangeRate, CostIncomplete: row.Incomplete, UpdatedAt: common.GetTimestamp()})
	}
	if len(result) > 0 {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(result, 500).Error; err != nil {
			return 0, err
		}
	}
	return count, tx.Model(&consoleDay{}).Where("bucket_start = ?", day).Update("dirty", false).Error
}

// The selected IDs, their transaction visibility and the delete share one
// lock order with publication. PostgreSQL does not apply LIMIT to a DELETE.
func deletePublishedLogBatch(ctx context.Context, cutoff int64, limit int) (int64, error) {
	if err := checkConsoleMarker(LOG_DB.WithContext(ctx), "logs", &consoleLogState{}); err != nil {
		return 0, err
	}
	var deleted int64
	err := LOG_DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var legacy LogRollupState
		if logRollupEnabled() {
			if err := lockForUpdate(tx).Where("id = ?", logRollupStateID).Find(&legacy).Error; err != nil {
				return err
			}
		}
		var progress consoleLogState
		if err := lockForUpdate(tx).Where("id=1").Find(&progress).Error; err != nil {
			return err
		}
		if progress.CaptureInterrupted {
			return errors.New("日志统计采集中断，已暂停清理")
		}
		var first Log
		query := tx.Select("created_at").Where("created_at < ?", cutoff).Order("created_at,id").Limit(1).Find(&first)
		if query.Error != nil || query.RowsAffected == 0 {
			return query.Error
		}
		day := localDayStart(time.Unix(first.CreatedAt, 0))
		next := nextLocalDay(day)
		if logRollupEnabled() && legacy.ReadyBefore < next {
			return errors.New("渠道日统计尚未完成，已暂停清理")
		}
		var marker consoleDay
		if err := lockForUpdate(tx).Where("bucket_start=?", day).Find(&marker).Error; err != nil {
			return err
		}
		if marker.Missing || (logRollupEnabled() && day >= legacy.ExcludedBefore && marker.Dirty) {
			return errors.New("历史统计待核对，已暂停清理")
		}
		upper := min(next, cutoff)
		var batch []struct {
			ID        int
			Type      int
			CreatedAt int64
			UseTime   int
			Published bool
		}
		if err := lockForUpdate(tx).Model(&Log{}).Select(`id, type, created_at, use_time,
			(rollup_xid IS NULL OR COALESCE(txid_visible_in_snapshot(rollup_xid,NULLIF(?,'')::txid_snapshot),false)) AS published`, progress.Snapshot).
			Where("created_at>=? AND created_at<?", day, upper).Order("created_at,id").Limit(limit).Find(&batch).Error; err != nil {
			return err
		}
		ids := make([]int, 0, len(batch))
		var hasUsage bool
		earliestDependency := day
		for _, row := range batch {
			switch row.Type {
			case LogTypeConsume, LogTypeError, LogTypeRefund:
				hasUsage = true
				if progress.StartAt > day {
					return errors.New("日志早于控制台历史覆盖起点，已暂停清理")
				}
				if progress.StartAt == 0 || progress.CompleteBefore < next || progress.ScanTo != "" || progress.Snapshot == "" {
					return errors.New("控制台统计尚未完成，已暂停清理")
				}
				if !row.Published {
					return errors.New("日志存在未发布的变更，已暂停清理")
				}
				if row.Type == LogTypeConsume && row.UseTime > 0 {
					earliestDependency = min(earliestDependency, max(progress.StartAt, row.CreatedAt-int64(row.UseTime)))
				}
			}
			ids = append(ids, row.ID)
		}
		if len(ids) == 0 {
			return nil
		}
		if earliestDependency < day {
			var missing consoleDay
			if err := tx.Where("missing AND bucket_start>=? AND bucket_start<?", localDayStart(time.Unix(earliestDependency, 0)), day).Limit(1).Find(&missing).Error; err != nil {
				return err
			}
			if missing.Missing {
				return errors.New("跨日请求依赖缺失的历史统计，已暂停清理")
			}
		}
		if hasUsage {
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "bucket_start"}}, DoUpdates: clause.Assignments(map[string]any{"sealed": true})}).Create(&consoleDay{BucketStart: day, Sealed: true}).Error; err != nil {
				return err
			}
		}
		result := tx.Where("created_at>=? AND created_at<? AND id IN ?", day, upper, ids).Delete(&Log{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(ids)) {
			return errors.New("日志清理数量与已锁定记录不一致")
		}
		deleted = result.RowsAffected
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
