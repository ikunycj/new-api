package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelDailyUsageAndFrozenPricing(t *testing.T) {
	setupConsoleSources(t, false)
	day := usageTestDay()
	previous := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "usd", Key: "fixture", PriceMultiplier: 0.7}).Error)
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 1, Quota: int(common.QuotaPerUnit), PromptTokens: 100, CreatedAt: day + 3}, UsageManual, "", 2)
	operation_setting.USDExchangeRate = 8
	next := nextLocalDay(day)
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 1, Quota: 5, PromptTokens: 200, CreatedAt: next + 15, CacheStatsAvailable: true, InputTokensTotal: 200, CacheReadTokens: 50}, UsageCustomer, "", 0)
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 1, PromptTokens: 80, CreatedAt: next + 25, InputTokensTotal: 80}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(t.Context(), day+900)
	require.NoError(t, err)
	rows, err := GetChannelUsageAt([]int{1}, time.Unix(day+900, 0))
	require.NoError(t, err)
	assert.InDelta(t, 25000, rows[1].DailyCostQuota, 0.00001)
	assert.EqualValues(t, 1, rows[1].DailyRequests)
	assert.False(t, rows[1].DailyCostIncomplete)
	require.NoError(t, DB.Create(&UsageIncident{EventID: "yesterday", ChannelID: 1, StartAt: day, EndAt: next}).Error)
	rows, err = GetChannelUsageAt([]int{1}, time.Unix(next+30, 0))
	require.NoError(t, err)
	assert.True(t, rows[1].DailyUnavailable)
	_, err = RunConsoleRollup(t.Context(), next+900)
	require.NoError(t, err)
	rows, err = GetChannelUsageAt([]int{1}, time.Unix(next+900, 0))
	require.NoError(t, err)
	assert.False(t, rows[1].Coverage.DailyPartial)
	assert.EqualValues(t, 280, rows[1].DailyTokens)
	assert.EqualValues(t, 2, rows[1].DailyRequests)
	assert.EqualValues(t, 200, rows[1].DailyCacheInputTokens)
	assert.EqualValues(t, 50, rows[1].DailyCacheReadTokens)
	assert.True(t, rows[1].DailyCostIncomplete)
}
