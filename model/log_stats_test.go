package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSumUsedQuotaAggregatesCacheHitRateFromEligibleLogs(t *testing.T) {
	setupConsoleSources(t, true)
	now := time.Now().Unix()
	for _, log := range []Log{
		{
			UserId:              7,
			Type:                LogTypeConsume,
			CreatedAt:           now,
			InputTokensTotal:    100,
			CacheReadTokens:     40,
			CacheWriteTokens:    10,
			CacheStatsAvailable: true,
		},
		{
			UserId:              7,
			Type:                LogTypeConsume,
			CreatedAt:           now,
			InputTokensTotal:    50,
			CacheStatsAvailable: true,
		},
		{
			UserId:           7,
			Type:             LogTypeConsume,
			CreatedAt:        now,
			InputTokensTotal: 100,
			CacheReadTokens:  100,
		},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}

	stat, err := SumUsedQuota(t.Context(), LogStatFilters{StartTimestamp: now - 1, EndTimestamp: now + 1})
	require.NoError(t, err)
	assert.EqualValues(t, 150, stat.CacheInputTokens)
	assert.EqualValues(t, 40, stat.CacheReadTokens)
	assert.EqualValues(t, 10, stat.CacheWriteTokens)
	assert.EqualValues(t, 1, stat.CacheHitRequests)
	assert.EqualValues(t, 2, stat.CacheEligibleRequests)
	assert.InDelta(t, 26.6667, stat.CacheHitRate, 0.0001)
}

func TestLogStatsSeparateCallsFromChargesAndUseRequestFilters(t *testing.T) {
	setupConsoleSources(t, false)
	now := time.Now().Unix()
	for _, row := range []Log{
		{EventID: "regular", RequestId: "req", UpstreamRequestId: "up", UserId: 7, CreatedAt: now, PromptTokens: 5, Quota: 40},
		{EventID: "task:settle:job:10:20", RequestId: "req", UpstreamRequestId: "up", UserId: 7, CreatedAt: now, Quota: 10},
		{EventID: "fee:violation:job", RequestId: "req", UpstreamRequestId: "up", UserId: 7, CreatedAt: now, Quota: 3},
		{EventID: "other", RequestId: "other", UpstreamRequestId: "other", UserId: 7, CreatedAt: now, PromptTokens: 9, Quota: 99},
		{EventID: "second-user", RequestId: "req", UpstreamRequestId: "different", UserId: 8, CreatedAt: now, Quota: 100},
		{EventID: "future", RequestId: "req", UpstreamRequestId: "up", UserId: 7, CreatedAt: now + 3600, PromptTokens: 8, Quota: 80},
	} {
		row.Type = LogTypeConsume
		seedUsage(t, row, UsageCustomer, "", 1)
	}
	for _, f := range []LogStatFilters{
		{UserID: 7, RequestID: "req"},
		{UpstreamRequestID: "up"},
	} {
		f.StartTimestamp, f.EndTimestamp = now-10, now
		stats, err := SumUsedQuota(t.Context(), f)
		require.NoError(t, err)
		assert.Equal(t, 53, stats.Quota)
		assert.Equal(t, 1, stats.Rpm)
		assert.Equal(t, 5, stats.Tpm)
		assert.False(t, stats.Coverage.Truncated)
		assert.False(t, stats.Coverage.Complete)
	}
	analytics, err := GetLogAnalytics(LogAnalyticsFilters{StartTimestamp: now - 10, EndTimestamp: now})
	require.NoError(t, err)
	assert.EqualValues(t, 3, analytics.Summary.TotalRequests)
	assert.EqualValues(t, 3, analytics.Summary.SuccessRequests)
	assert.EqualValues(t, 252, analytics.Summary.TotalQuota)
	for _, distribution := range [][]LogDistributionItem{analytics.ModelDistribution, analytics.GroupDistribution} {
		require.Len(t, distribution, 1)
		assert.EqualValues(t, 3, distribution[0].Requests)
		assert.EqualValues(t, 252, distribution[0].Quota)
	}
}

func TestLogCoverageUsesRetentionPublicationAndChannelIncidents(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	_, err := RunConsoleRollup(t.Context(), day+300)
	require.NoError(t, err)
	require.NoError(t, DB.Create(&UsageIncident{EventID: "missing", ChannelID: 2, StartAt: day + 299, EndAt: day + 300}).Error)
	for _, tc := range []struct {
		channel                  int
		start, end               int64
		truncated, gap, complete bool
	}{
		{1, day, day + 299, false, false, true},
		{1, day - 1, day + 299, true, false, false},
		{1, day, day + 300, false, false, false},
		{2, day, day + 298, false, false, true},
		{2, day, day + 299, false, true, false},
		{0, day, day + 299, false, true, false},
	} {
		want := LogAnalyticsCoverage{AvailableFrom: day, PublishedUntil: day + 300, Truncated: tc.truncated, HasIncidents: tc.gap, Complete: tc.complete}
		stats, err := SumUsedQuota(t.Context(), LogStatFilters{Channel: tc.channel, StartTimestamp: tc.start, EndTimestamp: tc.end})
		require.NoError(t, err)
		assert.Equal(t, want, stats.Coverage)
		analytics, err := GetLogAnalytics(LogAnalyticsFilters{Channel: tc.channel, StartTimestamp: tc.start, EndTimestamp: tc.end})
		require.NoError(t, err)
		assert.Equal(t, want, analytics.Coverage)
	}
}
