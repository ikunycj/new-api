package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
)

func TestParseFrozenPricingDefaultsMissingBillingRate(t *testing.T) {
	group, rate, scale, incomplete := parseFrozenPricing(`{"group_ratio":"0.5"}`)
	require.Equal(t, 0.5, group)
	require.Equal(t, 1.0, rate)
	require.Equal(t, 1.0, scale)
	require.False(t, incomplete)
}

func TestLogRollupAggregatesCNYAndUSDQuotas(t *testing.T) {
	rate := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = rate })
	operation_setting.USDExchangeRate = 8
	rows := map[int]*rollupAccumulator{}
	now := time.Now().Unix()
	addRollupLog(rows, &Log{ChannelId: 1, CreatedAt: now, Quota: 700000, Other: `{"group_ratio":0.2,"billing_usd_to_cny_rate":7}`}, now)
	addRollupLog(rows, &Log{ChannelId: 1, CreatedAt: now, Quota: 100000, Other: `{"group_ratio":0.2,"quota_currency":"USD"}`}, now)
	require.InDelta(t, 2, rows[1].BaseCostUSD, 1e-9)
	require.InDelta(t, 15, rows[1].BaseCostCNY, 1e-9)
}

func TestLogRollupUsesSameExchangeRateAsRawLogAfterRateChange(t *testing.T) {
	rate := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = rate })
	operation_setting.USDExchangeRate = 7
	other := quotaLogOther(map[string]interface{}{"group_ratio": 1})
	operation_setting.USDExchangeRate = 9
	rows := map[int]*rollupAccumulator{}
	addRollupLog(rows, &Log{ChannelId: 1, Quota: 500_000, Other: other}, 1)
	addRollupLog(rows, &Log{ChannelId: 2, Quota: 500_000, Other: `{"group_ratio":1,"legacy_cny_quota":3500000,"legacy_quota_cutover_rate":7,"quota_currency":"USD"}`}, 1)
	for _, id := range []int{1, 2} {
		require.False(t, rows[id].CostIncomplete)
		require.InDelta(t, 1, rows[id].BaseCostUSD, 1e-9)
		require.InDelta(t, 7, rows[id].BaseCostCNY, 1e-9)
	}
}

func TestAddRollupLogAggregatesByChannelAndDay(t *testing.T) {
	day := time.Date(2026, 9, 18, 12, 0, 0, 0, time.Local)
	rows := make(map[int]*rollupAccumulator)
	addRollupLog(rows, &Log{CreatedAt: day.Unix(), ChannelId: 9, Type: LogTypeConsume, PromptTokens: 2, CompletionTokens: 3, Quota: 500000, Other: `{"group_ratio":1,"billing_usd_to_cny_rate":7}`}, 1)
	addRollupLog(rows, &Log{CreatedAt: day.Add(time.Hour).Unix(), ChannelId: 9, Type: LogTypeConsume, PromptTokens: 5, CompletionTokens: 7, Quota: 1000000, Other: `{"group_ratio":0.5,"billing_usd_to_cny_rate":7}`}, 2)
	require.Len(t, rows, 1)
	row := rows[9]
	require.EqualValues(t, 2, row.RequestCount)
	require.EqualValues(t, 7, row.PromptTokens)
	require.EqualValues(t, 10, row.CompletionTokens)
	require.EqualValues(t, 1500000, row.Quota)
	require.InDelta(t, 5.0/7.0, row.BaseCostUSD, 1e-9)
	require.Equal(t, localDayStart(day), row.BucketStart)
}

func TestRequiredRollupBoundaryForLogCleanup(t *testing.T) {
	day := localDayStart(time.Date(2026, 9, 18, 0, 0, 0, 0, time.Local))
	require.Equal(t, day, requiredRollupBoundaryForLogCleanup(day))
	require.Equal(t, nextLocalDay(day), requiredRollupBoundaryForLogCleanup(day+3600))
}
