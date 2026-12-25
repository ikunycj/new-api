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

// Move the detail boundary atomically with each batch, even if a later
// batch is blocked by a late commit.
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
			CreatedAt int64
			Published bool
		}
		if err := tx.Table("logs l").Select(`l.id, l.created_at, (l.type NOT IN ? OR (l.created_at<? AND txid_visible_in_snapshot(l.ingest_xid,?::txid_snapshot))) AS published`, []int{LogTypeConsume, LogTypeError, LogTypeRefund}, state.UntilAt, state.Snapshot).Where("l.created_at<?", cutoff).Order("l.created_at,l.id").Limit(limit).Scan(&rows).Error; err != nil {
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
		// Deleting even one row makes its entire second incomplete. Later
		// batches still select by cutoff, including rows behind detail_from.
		from := rows[len(rows)-1].CreatedAt + 1
		if from <= state.DetailFrom {
			return nil
		}
		return tx.Model(&state).Updates(map[string]any{"detail_from": from, "revision": state.Revision + 1}).Error
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
