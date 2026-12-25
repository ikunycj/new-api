package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelReconciliationCountModeUsesRequestCostWithoutPriceBase(t *testing.T) {
	oldRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = oldRate })

	channel := &Channel{
		PriceMultiplier:     100,
		PriceMultiplierMode: ChannelPriceMultiplierModeCount,
		PricePerRequestCNY:  0.005,
	}
	event := Log{Type: LogTypeConsume, Origin: UsageManual}
	event.CostQuota = channel.CostPrice().estimate(&event)
	var summary ChannelReconciliationSummary
	aggregateChannelEvent(event, &summary)

	assert.EqualValues(t, 1, summary.Requests)
	assert.Zero(t, summary.Unpriced)
	assert.InDelta(t, 0.005/7*500000, summary.estimatedTotal.InexactFloat64(), 1e-9)
}

func TestChannelReconciliationTokenMetricsFollowUsageLogSemantics(t *testing.T) {
	var summary ChannelReconciliationSummary
	daily := map[string]*ChannelReconciliationBucket{}
	aggregateChannelEvent(Log{
		Type:                LogTypeConsume,
		CreatedAt:           100,
		PromptTokens:        10,
		CompletionTokens:    5,
		CacheReadTokens:     7,
		CacheWriteTokens:    3,
		CacheStatsAvailable: false,
	}, &summary, daily)
	aggregateChannelEvent(Log{
		Type:                LogTypeRefund,
		CreatedAt:           101,
		PromptTokens:        100,
		CompletionTokens:    50,
		CacheReadTokens:     70,
		CacheWriteTokens:    30,
		CacheStatsAvailable: true,
	}, &summary, daily)
	aggregateChannelEvent(Log{
		Type:                LogTypeConsume,
		CreatedAt:           102,
		PromptTokens:        20,
		CompletionTokens:    8,
		CacheReadTokens:     9,
		CacheWriteTokens:    4,
		CacheStatsAvailable: true,
	}, &summary, daily)

	assert.EqualValues(t, 30, summary.PromptTokens)
	assert.EqualValues(t, 13, summary.CompletionTokens)
	assert.EqualValues(t, 9, summary.CacheReadTokens)
	assert.EqualValues(t, 4, summary.CacheWriteTokens)
	bucket := daily[time.Unix(100, 0).In(time.Local).Format("2006-01-02")]
	require.NotNil(t, bucket)
	assert.EqualValues(t, 30, bucket.PromptTokens)
	assert.EqualValues(t, 13, bucket.CompletionTokens)
	assert.EqualValues(t, 9, bucket.CacheReadTokens)
	assert.EqualValues(t, 4, bucket.CacheWriteTokens)
}

func TestValidateChannelCostEntry(t *testing.T) {
	entry := &ChannelCostEntry{ChannelId: 1, StartAt: 100, EndAt: 200, AmountUSD: 2}
	require.NoError(t, ValidateChannelCostEntry(entry))
	assert.Equal(t, "USD", entry.Currency)
	assert.Equal(t, "manual", entry.Source)

	entry.AmountUSD = -1
	assert.Error(t, ValidateChannelCostEntry(entry))
	entry.AmountUSD = 1
	entry.EndAt = entry.StartAt + int64(MaxChannelCostEntryRange/time.Second) + 1
	assert.Error(t, ValidateChannelCostEntry(entry))
}

func TestProratedCostUsesRangeIntersection(t *testing.T) {
	entry := ChannelCostEntry{StartAt: 100, EndAt: 200, AmountQuota: 5000000}
	assert.InDelta(t, 2500000, proratedCost(entry, 150, 250), 0.0001)
	assert.Zero(t, proratedCost(entry, 200, 250))
}

func TestAllocateCostToDailyIncludesDaysWithoutRequests(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local).Unix()
	daily := map[string]*ChannelReconciliationBucket{}
	allocateCostToDaily(1_000_000, start, start+48*60*60, daily)
	assert.Contains(t, daily, "2026-01-02")
	assert.InDelta(t, 500000, daily["2026-01-01"].ActualCostQuota, 0.0001)
	assert.InDelta(t, 500000, daily["2026-01-02"].ActualCostQuota, 0.0001)
}

func TestGetChannelReconciliationIsolatesChannelAndRejectsOverlappingCost(t *testing.T) {
	setupConsoleSources(t, true)
	channels := []Channel{
		{PriceMultiplier: 0.5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY, Name: "reconciliation-a", Key: "key-a", CreatedTime: 1},
		{PriceMultiplier: 0.5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY, Name: "reconciliation-b", Key: "key-b", CreatedTime: 1},
	}
	require.NoError(t, DB.Create(&channels).Error)
	start := usageTestDay()
	for i, ch := range channels {
		seedUsage(t, Log{ChannelId: ch.Id, Type: LogTypeConsume, CreatedAt: start + 60, Quota: int(common.QuotaPerUnit), ModelName: []string{"model-a", "model-b"}[i]}, UsageCustomer, "", 1)
	}
	_, err := RunConsoleRollup(t.Context(), start+86400)
	require.NoError(t, err)
	entry := &ChannelCostEntry{ChannelId: channels[0].Id, StartAt: start, EndAt: start + 86400, AmountUSD: 3, CreatedBy: 1}
	require.NoError(t, CreateChannelCostEntry(entry))
	overlap := &ChannelCostEntry{ChannelId: channels[0].Id, StartAt: start + 3600, EndAt: start + 7200, AmountUSD: 1, CreatedBy: 1}
	assert.ErrorIs(t, CreateChannelCostEntry(overlap), ErrChannelCostEntryOverlap)

	result, err := GetChannelReconciliation(channels[0].Id, start, start+86400)
	require.NoError(t, err)
	assert.Equal(t, int64(1), result.Summary.Requests)
	assert.InDelta(t, 500000, result.Summary.UserChargeQuota, 0.0001)
	assert.InDelta(t, 1500000, result.Summary.ActualCostQuota, 0.0001)
	require.Len(t, result.CostEntries, 1)
	assert.Equal(t, 3.0, result.CostEntries[0].AmountUSD)
	assert.Equal(t, 1500000.0, result.CostEntries[0].AmountQuota)
	assert.Equal(t, -1000000.0, result.Summary.GrossMarginQuota)
	require.NotNil(t, result.Summary.EstimateVarianceQuota)
	assert.Equal(t, 1250000.0, *result.Summary.EstimateVarianceQuota)
	require.Len(t, result.Models, 1)
	assert.Equal(t, "model-a", result.Models[0].Name)
}

func TestUsageReconciliationPublishedEventsAndMissingPrice(t *testing.T) {
	setupConsoleSources(t, true)
	ch := Channel{Name: "single", Key: "key", PriceMultiplier: 1, PriceMultiplierMode: ChannelPriceMultiplierModeCNY}
	require.NoError(t, DB.Create(&ch).Error)
	start := usageTestDay()
	entry := ChannelCostEntry{ChannelId: ch.Id, StartAt: start, EndAt: start + 900, AmountUSD: 3, CreatedBy: 1}
	require.NoError(t, CreateChannelCostEntry(&entry))
	_, err := RunConsoleRollup(t.Context(), start+900)
	require.NoError(t, err)
	require.NoError(t, recordUsage(&Log{ChannelId: ch.Id, Type: LogTypeConsume, CreatedAt: start + 60, Quota: int(common.QuotaPerUnit)}, UsageCustomer, "", nil))
	before, err := GetChannelReconciliation(ch.Id, start+1, start+1800)
	require.NoError(t, err)
	assert.Zero(t, before.Summary.Requests)
	assert.Equal(t, start+1, before.Range.StartTimestamp)
	assert.Equal(t, start+900, before.Range.EndTimestamp)
	_, err = RunConsoleRollup(t.Context(), start+900)
	require.NoError(t, err)
	after, err := GetChannelReconciliation(ch.Id, start, start+1800)
	require.NoError(t, err)
	assert.Equal(t, int64(1), after.Summary.Requests)
	assert.EqualValues(t, 500000, after.Summary.UserChargeQuota)
	assert.Equal(t, 1500000.0, after.Summary.ActualCostQuota)
	assert.Nil(t, after.Summary.EstimatedCostQuota)
	assert.Nil(t, after.Summary.EstimateVarianceQuota)
	assert.Nil(t, after.Summary.AverageLatencyMS)
	require.Len(t, after.Daily, 1)
	assert.Nil(t, after.Daily[0].EstimatedCostQuota)
	assert.Equal(t, 1500000.0, after.Daily[0].ActualCostQuota)
}

func TestSharedUsageReadsWithSingleConnection(t *testing.T) {
	setupConsoleSources(t, false)
	pool, err := DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	previous := common.DataExportEnabled
	common.DataExportEnabled = true
	t.Cleanup(func() { common.DataExportEnabled = previous })
	require.NoError(t, DB.Create(&User{Id: 12, Username: "alice"}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 42, Name: "first", Key: "fixture"}).Error)
	day := usageTestDay()
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 42, CreatedAt: day + 60, UserId: 12, PromptTokens: 16}, UsageCustomer, "", 1)
	_, err = RunConsoleRollup(t.Context(), day+3600)
	require.NoError(t, err)
	rows, err := GetConsoleQuotaDates(t.Context(), day, day+3599, false, "alice", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "alice", rows[0].Username)
	assert.Equal(t, 16, rows[0].TokenUsed)
	require.NoError(t, DB.Create(&UsageIncident{EventID: "other", ChannelID: 43, StartAt: day, EndAt: day + 1}).Error)
	result, err := GetChannelReconciliation(42, day, day+3600)
	require.NoError(t, err)
	assert.EqualValues(t, 1, result.Summary.Requests)
	require.NoError(t, DB.Create(&UsageIncident{EventID: "affected", ChannelID: 42, StartAt: day, EndAt: day + 1}).Error)
	_, err = GetChannelReconciliation(42, day, day+3600)
	require.ErrorContains(t, err, "无法完整对账")
}
