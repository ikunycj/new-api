package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func DueChannelMultiplierSyncs(ctx context.Context, limit int) ([]int, error) {
	var ids []int
	query := DB.WithContext(ctx).Model(&Channel{}).Where("price_multiplier_auto_sync = ? AND price_multiplier_checked_at <= ?", true, time.Now().Add(-time.Hour).Unix()).Order("price_multiplier_checked_at, id")
	if limit > 0 {
		query = query.Limit(limit)
	}
	err := query.Pluck("id", &ids).Error
	return ids, err
}

// Use the key from the most recent local consumption when a channel rotates keys.
func (channel *Channel) MultiplierSyncKey(ctx context.Context) (string, error) {
	if !channel.ChannelInfo.IsMultiKey {
		return channel.Key, nil
	}
	var latest Log
	if err := LOG_DB.WithContext(ctx).Select("other").Where("channel_id = ? AND type = ?", channel.Id, LogTypeConsume).Order("created_at DESC, id DESC").Limit(1).Find(&latest).Error; err != nil {
		return "", err
	}
	keys := channel.GetKeys()
	var meta struct {
		AdminInfo struct {
			Index *int `json:"multi_key_index"`
		} `json:"admin_info"`
	}
	if latest.Other != "" {
		if err := common.UnmarshalJsonStr(latest.Other, &meta); err != nil {
			return "", err
		}
	}
	if idx := meta.AdminInfo.Index; idx != nil && *idx >= 0 && *idx < len(keys) {
		if status, ok := channel.ChannelInfo.MultiKeyStatusList[*idx]; !ok || status == common.ChannelStatusEnabled {
			return keys[*idx], nil
		}
	}
	for idx, key := range keys {
		if status, ok := channel.ChannelInfo.MultiKeyStatusList[idx]; !ok || status == common.ChannelStatusEnabled {
			return key, nil
		}
	}
	return "", nil
}

// Commit only if the channel still points to the upstream that was queried.
func (channel *Channel) SaveMultiplierSync(ctx context.Context, rate float64, syncError string) (bool, error) {
	var saved bool
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current Channel
		result := lockForUpdate(tx).Where("id = ?", channel.Id).Limit(1).Find(&current)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 || !current.PriceMultiplierAutoSync || current.PriceMultiplierCheckedAt != channel.PriceMultiplierCheckedAt || current.GetBaseURL() != channel.GetBaseURL() || current.Key != channel.Key {
			return nil
		}
		fields := map[string]any{"price_multiplier_checked_at": time.Now().Unix(), "price_multiplier_sync_error": syncError}
		if syncError == "" {
			fields["price_multiplier"] = rate
		}
		update := tx.Model(&current).Updates(fields)
		saved = update.RowsAffected > 0
		return update.Error
	})
	return saved && err == nil, err
}
