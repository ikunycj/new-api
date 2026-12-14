package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type ChannelUsageCoverage struct {
	From         int64 `json:"from"`
	DailyFrom    int64 `json:"daily_from"`
	Until        int64 `json:"until"`
	DailyPartial bool  `json:"daily_partial"`
	TotalPartial bool  `json:"total_partial"`
}

// ChannelUsage separates model base charges from customer pricing. The caller
// applies the channel's current upstream multiplier to these historical bases.
type ChannelUsage struct {
	Coverage            ChannelUsageCoverage
	DailyUnavailable    bool
	TotalUnavailable    bool
	DailyTokens         int64
	TotalTokens         int64
	DailyBaseCostUSD    float64
	TotalBaseCostUSD    float64
	DailyBaseCostCNY    float64
	TotalBaseCostCNY    float64
	DailyCostIncomplete bool
	TotalCostIncomplete bool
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
		for _, id := range channelIDs {
			result[id] = ChannelUsage{
				Coverage:         ChannelUsageCoverage{From: state.FromAt, DailyFrom: max(today, state.FromAt), Until: state.UntilAt},
				DailyUnavailable: state.UntilAt <= max(today, state.FromAt), TotalUnavailable: state.FromAt >= state.UntilAt,
			}
		}
		var totals []usageChannelTotal
		if err := tx.Where("channel_id IN ?", channelIDs).Find(&totals).Error; err != nil {
			return err
		}
		for _, t := range totals {
			u := result[t.ChannelID]
			u.TotalTokens = t.Tokens
			u.TotalBaseCostUSD = t.BaseUSD.InexactFloat64()
			u.TotalBaseCostCNY = t.BaseCNY.InexactFloat64()
			u.TotalCostIncomplete = t.Unpriced > 0
			result[t.ChannelID] = u
		}
		var days []usageChannelDay
		if err := tx.Where("bucket_start=? AND channel_id IN ?", today, channelIDs).Find(&days).Error; err != nil {
			return err
		}
		for _, d := range days {
			u := result[d.ChannelID]
			u.DailyTokens = d.PromptTokens + d.CompletionTokens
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
	var gaps []struct {
		ChannelID int
		LastEnd   int64
	}
	if err := DB.Model(&UsageIncident{}).Select("channel_id,MAX(end_at) AS last_end").Where("resolved_at=0 AND start_at<? AND end_at>? AND (channel_id=0 OR channel_id IN ?)", state.UntilAt, state.FromAt, channelIDs).Group("channel_id").Scan(&gaps).Error; err != nil {
		return nil, err
	}
	for _, gap := range gaps {
		ids := []int{gap.ChannelID}
		if gap.ChannelID == 0 {
			ids = channelIDs
		}
		for _, id := range ids {
			u := result[id]
			u.Coverage.TotalPartial = true
			u.Coverage.DailyPartial = u.Coverage.DailyPartial || gap.LastEnd > today
			result[id] = u
		}
	}
	return result, nil
}
