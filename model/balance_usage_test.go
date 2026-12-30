package model

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserOverviewIncludesFailureOnlyBuckets(t *testing.T) {
	setupConsoleSources(t, true)
	start := usageTestDay()
	for _, log := range []Log{
		{UserId: 7, Type: LogTypeConsume, CreatedAt: start, PromptTokens: 30, CompletionTokens: 6, CacheStatsAvailable: true, InputTokensTotal: 30, CacheReadTokens: 11},
		{UserId: 7, Type: LogTypeError, CreatedAt: start + 3600},
		{UserId: 8, Type: LogTypeError, CreatedAt: start + 3600},
	} {
		seedUsage(t, log, UsageCustomer, "node", 1)
	}
	_, err := RunConsoleRollup(t.Context(), start+3900)
	require.NoError(t, err)
	rows, _, err := GetUserQuotaUsage(t.Context(), 7, start, start+3899, true)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, 1, rows[0].Count)
	assert.EqualValues(t, 30, rows[0].InputTokens)
	assert.EqualValues(t, 6, rows[0].OutputTokens)
	assert.Equal(t, 36, rows[0].TokenUsed)
	require.NotNil(t, rows[0].CacheReadTokens)
	assert.EqualValues(t, 11, *rows[0].CacheReadTokens)
	assert.Zero(t, rows[1].Count)
	assert.EqualValues(t, 1, rows[1].Failed)
	assert.Nil(t, rows[1].CacheReadTokens)
}

func TestUserBalanceUsagePublishedWalletOnly(t *testing.T) {
	setupConsoleSources(t, true)
	previous := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
	start := usageTestDay()
	end := start + 900
	record := func(user int, kind, quota int, source, task string, ratio float64) {
		t.Helper()
		log := Log{UserId: user, ModelName: "model-a", Type: kind, Quota: quota, CreatedAt: start + 1}
		require.NoError(t, recordUsage(&log, UsageCustomer, "node", map[string]any{
			"billing_source": source, "task_id": task, "group_ratio": ratio,
		}))
	}
	record(1, LogTypeConsume, 50000, "wallet", "", 0.05)
	record(1, LogTypeConsume, 150000, "wallet", "job", 0.2)
	record(1, LogTypeRefund, 50000, "wallet", "job", 0.2)
	record(1, LogTypeConsume, 400000, "subscription", "", 0)
	record(1, LogTypeRefund, 10000, "subscription", "sub", 0)
	seedUsage(t, Log{UserId: 1, ModelName: "model-a", Type: LogTypeConsume, Quota: 7000, CreatedAt: start + 2}, UsageManual, "", 1)
	record(2, LogTypeConsume, 40000, "wallet", "", 0.1)
	record(2, LogTypeConsume, 10000, "wallet", "", 0)
	record(3, LogTypeConsume, 20000, "wallet", "", 0.1)
	record(3, LogTypeRefund, 5000, "wallet", "previous-day", 0.1)
	record(4, LogTypeConsume, 30000, "", "unknown-source", 0.1)
	record(5, LogTypeConsume, 30000, "subscription", "", 0.1)
	for user, extra := range map[int]map[string]any{
		7: {"violation_fee": true},
		8: {"admin_info": map[string]any{"quota_saturation": map[string]any{"clamped": true}}},
	} {
		extra["billing_source"], extra["group_ratio"] = "wallet", 0.1
		require.NoError(t, recordUsage(&Log{UserId: user, ModelName: "model-a", Type: LogTypeConsume, Quota: 25000, CreatedAt: start + 1}, UsageCustomer, "node", extra))
	}
	_, err := RunConsoleRollup(t.Context(), end)
	require.NoError(t, err)
	// Late arrivals must not get ahead of the chart's published snapshot.
	record(1, LogTypeConsume, 100000, "wallet", "", 0.5)

	rows, balance, err := GetUserQuotaUsage(t.Context(), 1, start, end-1, true)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, 607000, rows[0].Quota)
	require.NotNil(t, balance)
	assert.EqualValues(t, 150000, balance.WalletQuota)
	require.NotNil(t, balance.OfficialQuota)
	assert.Equal(t, 1_500_000.0, *balance.OfficialQuota)
	rows, balance, err = GetUserQuotaUsage(t.Context(), 1, start-900, end-1, true)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Nil(t, balance, "a partial day must not be presented as the entire day")
	rows, _, err = GetUserQuotaUsage(t.Context(), 1, start, start+298, false)
	require.NoError(t, err)
	assert.Empty(t, rows, "an interval shorter than one bucket must not select all history")
	rows, balance, err = GetUserQuotaUsage(t.Context(), 7, start, start+299, true)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Zero(t, rows[0].Count, "a violation fee is not an additional request")
	assert.Equal(t, 25000, rows[0].Quota)
	assert.Equal(t, &BalanceUsage{WalletQuota: 25000}, balance)

	for _, tc := range []struct {
		user int
		want *BalanceUsage
	}{
		{2, &BalanceUsage{WalletQuota: 50000}},
		{3, &BalanceUsage{WalletQuota: 15000}},
		{4, nil},
		{5, &BalanceUsage{}},
		{6, &BalanceUsage{}},
		{7, &BalanceUsage{WalletQuota: 25000}},
		{8, &BalanceUsage{WalletQuota: 25000}},
	} {
		_, actual, err := GetUserQuotaUsage(t.Context(), tc.user, start, end-1, true)
		require.NoError(t, err)
		assert.Equal(t, tc.want, actual, "user %d", tc.user)
	}

	require.NoError(t, DB.Create(&UsageIncident{EventID: "missing", StartAt: start, EndAt: end, Reason: "write_failed"}).Error)
	_, balance, err = GetUserQuotaUsage(t.Context(), 1, start, end-1, true)
	require.NoError(t, err)
	assert.Equal(t, &BalanceUsage{WalletQuota: 150000}, balance)
}

func TestBalanceUsageMissingRefundDetail(t *testing.T) {
	setupConsoleSources(t, false)
	start := usageTestDay()
	seedUsage(t, Log{UserId: 1, Type: LogTypeRefund, Quota: 1000, CreatedAt: start + 1}, UsageCustomer, "", 0.1)
	seedUsage(t, Log{UserId: 1, Type: LogTypeConsume, Quota: 3000, CreatedAt: start + 2}, UsageCustomer, "", 0.1)
	for {
		result, err := RunConsoleRollup(t.Context(), nextLocalDay(start))
		require.NoError(t, err)
		if !result.Pending {
			break
		}
	}
	_, balance, err := GetUserQuotaUsage(t.Context(), 1, start, start+899, true)
	require.NoError(t, err)
	require.Equal(t, &BalanceUsage{WalletQuota: 2000}, balance)
	deleted, err := DeleteOldLogBatch(t.Context(), start+2, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	rows, balance, err := GetUserQuotaUsage(t.Context(), 1, start, start+899, true)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Nil(t, balance)
}
