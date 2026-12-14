package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelUsageLongRangeAndFrozenPricing(t *testing.T) {
	setupConsoleSources(t, false)
	day := usageTestDay()
	previous := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 1, Quota: int(common.QuotaPerUnit), PromptTokens: 100, CreatedAt: day + 3}, UsageManual, "", 2)
	operation_setting.USDExchangeRate = 8
	seedUsage(t, Log{Type: LogTypeConsume, ChannelId: 1, Quota: 5, PromptTokens: 200, CreatedAt: day + 86415}, UsageCustomer, "", 0)
	_, err := RunConsoleRollup(t.Context(), day+87300)
	require.NoError(t, err)
	rows, err := GetChannelUsageAt([]int{1}, time.Unix(day+87300, 0))
	require.NoError(t, err)
	assert.Equal(t, int64(200), rows[1].DailyTokens)
	assert.Equal(t, int64(300), rows[1].TotalTokens)
	assert.True(t, rows[1].TotalCostIncomplete)
	assert.InDelta(t, 3.5, rows[1].TotalBaseCostCNY, 0.00001)
}
