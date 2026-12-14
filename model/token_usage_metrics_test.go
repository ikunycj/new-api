package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetTokenUsageMetricsAtAggregatesTodayAndLifetimeConsumeUsage(t *testing.T) {
	setupConsoleSources(t, true)

	now := time.Unix(usageTestDay(), 0).AddDate(0, 0, 1)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	yesterdayStart := todayStart.AddDate(0, 0, -1)

	for _, log := range []Log{
		{TokenId: 101, Type: LogTypeConsume, CreatedAt: todayStart.Add(time.Hour).Unix(), PromptTokens: 100, CompletionTokens: 20, Quota: 1100},
		{TokenId: 101, Type: LogTypeConsume, CreatedAt: yesterdayStart.Add(time.Hour).Unix(), PromptTokens: 200, CompletionTokens: 50, Quota: 2200},
		{TokenId: 101, Type: LogTypeError, CreatedAt: todayStart.Add(2 * time.Hour).Unix(), PromptTokens: 999, CompletionTokens: 999, Quota: 9999},
		{TokenId: 101, Type: LogTypeRefund, CreatedAt: todayStart.Add(3 * time.Hour).Unix(), PromptTokens: 500, CompletionTokens: 500, Quota: 5000},
		{TokenId: 202, Type: LogTypeConsume, CreatedAt: todayStart.Add(4 * time.Hour).Unix(), PromptTokens: 30, CompletionTokens: 10, Quota: 400},
		{TokenId: 202, Type: LogTypeConsume, CreatedAt: todayStart.AddDate(0, 0, 1).Unix(), PromptTokens: 700, CompletionTokens: 80, Quota: 7000},
	} {
		seedUsage(t, log, UsageCustomer, "n1", 1)
	}
	boundary := todayStart.AddDate(0, 0, 1).Unix()
	for {
		result, err := RunConsoleRollup(t.Context(), boundary)
		require.NoError(t, err)
		if !result.Pending {
			break
		}
	}
	deleted, err := deletePublishedLogBatch(t.Context(), boundary, 10)
	require.NoError(t, err)
	assert.EqualValues(t, 5, deleted)

	usage, err := GetTokenUsageMetricsAt([]int{101, 202, 303, 101}, now)
	require.NoError(t, err)
	assert.Equal(t, TokenUsageMetrics{DailyTokens: 120, TotalTokens: 370, DailyQuota: 1100, TotalQuota: 3300}, usage[101])
	assert.Equal(t, TokenUsageMetrics{DailyTokens: 40, TotalTokens: 40, DailyQuota: 400, TotalQuota: 400}, usage[202])
	assert.Equal(t, TokenUsageMetrics{}, usage[303])
}
