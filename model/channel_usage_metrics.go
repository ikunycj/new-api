package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type ChannelUsageCoverage struct {
	DailyFrom    int64 `json:"daily_from"`
	Until        int64 `json:"until"`
	DailyPartial bool  `json:"daily_partial"`
}

// ChannelUsage separates model base charges from customer pricing. The caller
// applies current channel pricing to the historical bases or successful request count.
type ChannelUsage struct {
	Coverage              ChannelUsageCoverage
	DailyUnavailable      bool
	DailyRequests         int64
	DailyTokens           int64
	DailyCacheInputTokens int64
	DailyCacheReadTokens  int64
	DailyBaseCostUSD      float64
	DailyBaseCostCNY      float64
	DailyCostIncomplete   bool
}

// DailyCacheHitRate returns the token-weighted percentage before display rounding.
func (channel *Channel) DailyCacheHitRate() (float64, bool) {
	if channel.DailyCacheInputTokens == nil || *channel.DailyCacheInputTokens <= 0 || channel.DailyCacheReadTokens == nil {
		return 0, false
	}
	return float64(*channel.DailyCacheReadTokens) * 100 / float64(*channel.DailyCacheInputTokens), true
}

// Daily rows and the publication cursor are committed together. Routing only
// needs the published token counts, without cost or incident data.
func loadChannelDailyCacheStats(byID map[int]*Channel, ids []int, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		ChannelID  int
		CacheInput int64
		CacheRead  int64
	}
	if err := LOG_DB.Model(&usageChannelDay{}).Select("channel_id, cache_input, cache_read").
		Where("bucket_start = ? AND channel_id IN ? AND cache_input > 0", localDayStart(now), ids).
		Find(&rows).Error; err != nil {
		return err
	}
	for i := range rows {
		row := &rows[i]
		if channel := byID[row.ChannelID]; channel != nil {
			channel.DailyCacheInputTokens = &row.CacheInput
			channel.DailyCacheReadTokens = &row.CacheRead
		}
	}
	return nil
}

func GetChannelUsageAt(channelIDs []int, now time.Time) (map[int]ChannelUsage, error) {
	result := make(map[int]ChannelUsage, len(channelIDs))
	if len(channelIDs) == 0 {
		return result, nil
	}
	today := localDayStart(now)
	var state usageProgress
	err := consoleReadSnapshot(context.Background(), LOG_DB, func(tx *gorm.DB) error {
		if err := tx.First(&state, 1).Error; err != nil {
			return err
		}
		dailyFrom := max(today, state.FromAt)
		for _, id := range channelIDs {
			result[id] = ChannelUsage{
				Coverage:         ChannelUsageCoverage{DailyFrom: dailyFrom, Until: state.UntilAt},
				DailyUnavailable: state.UntilAt <= dailyFrom,
			}
		}
		var days []usageChannelDay
		if err := tx.Select("channel_id,success,prompt_tokens,completion_tokens,cache_input,cache_read,base_usd,base_cny,unpriced").
			Where("bucket_start=? AND channel_id IN ?", today, channelIDs).Find(&days).Error; err != nil {
			return err
		}
		for _, d := range days {
			u := result[d.ChannelID]
			u.DailyRequests = d.Success
			u.DailyTokens = d.PromptTokens + d.CompletionTokens
			u.DailyCacheInputTokens = d.CacheInput
			u.DailyCacheReadTokens = d.CacheRead
			u.DailyBaseCostUSD = d.BaseUSD.InexactFloat64()
			u.DailyBaseCostCNY = d.BaseCNY.InexactFloat64()
			u.DailyCostIncomplete = d.Unpriced > 0
			result[d.ChannelID] = u
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dailyFrom := max(today, state.FromAt)
	if state.UntilAt <= dailyFrom {
		return result, nil
	}
	var gaps []int
	if err := DB.Model(&UsageIncident{}).Distinct("channel_id").
		Where("resolved_at=0 AND start_at<? AND end_at>? AND (channel_id=0 OR channel_id IN ?)", state.UntilAt, dailyFrom, channelIDs).
		Pluck("channel_id", &gaps).Error; err != nil {
		return nil, err
	}
	for _, gap := range gaps {
		ids := []int{gap}
		if gap == 0 {
			ids = channelIDs
		}
		for _, id := range ids {
			u := result[id]
			u.Coverage.DailyPartial = true
			result[id] = u
		}
	}
	return result, nil
}
