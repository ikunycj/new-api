package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

func CanDeleteLogsBefore(ctx context.Context, targetTimestamp int64) (bool, error) {
	var state usageProgress
	if err := LOG_DB.WithContext(ctx).First(&state, 1).Error; err != nil {
		return false, err
	}
	boundary := nextLocalDay(localDayStart(time.Unix(targetTimestamp-1, 0)))
	return state.Snapshot != "" && state.UntilAt >= boundary, nil
}

// Removing diagnostic details cannot change a projection. Keep the immutable
// events for corrections, reconciliation and spans crossing the cutoff.
func deletePublishedLogBatch(ctx context.Context, cutoff int64, limit int) (int64, error) {
	var deleted int64
	err := LOG_DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state usageProgress
		if err := lockForUpdate(tx).First(&state, 1).Error; err != nil {
			return err
		}
		if state.Snapshot == "" || state.UntilAt < nextLocalDay(localDayStart(time.Unix(cutoff-1, 0))) {
			return errors.New("统计尚未发布，已暂停清理")
		}
		var rows []struct {
			ID        int
			Published bool
		}
		if err := tx.Table("logs l").Select(`l.id, (l.type NOT IN ? OR (e.occurred_at<? AND txid_visible_in_snapshot(e.ingest_xid,?::txid_snapshot))) AS published`, []int{LogTypeConsume, LogTypeError, LogTypeRefund}, state.UntilAt, state.Snapshot).Joins("LEFT JOIN usage_events e ON e.event_id=l.event_id").Where("l.created_at<?", cutoff).Order("l.created_at,l.id").Limit(limit).Scan(&rows).Error; err != nil {
			return err
		}
		ids := make([]int, 0, len(rows))
		for _, row := range rows {
			if !row.Published {
				return errors.New("日志存在未发布的变更，已暂停清理")
			}
			ids = append(ids, row.ID)
		}
		if len(ids) == 0 {
			return nil
		}
		result := tx.Where("id IN ?", ids).Delete(&Log{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(ids)) {
			return errors.New("清理日志数量不一致")
		}
		deleted = result.RowsAffected
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
