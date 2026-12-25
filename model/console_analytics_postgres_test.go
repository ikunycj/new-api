package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageLateSpanAndAtomicPublication(t *testing.T) {
	setupConsoleSources(t, false)
	b := usageTestDay()
	ctx := t.Context()
	seedUsage(t, Log{CreatedAt: b + 895, Type: LogTypeConsume, ChannelId: 3, UseTime: 5, PromptTokens: 1}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(ctx, b+900)
	require.NoError(t, err)
	seedUsage(t, Log{CreatedAt: b + 850, Type: LogTypeConsume, ChannelId: 3, UseTime: 5, PromptTokens: 2}, UsageCustomer, "", 1)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE usage_5m ADD CONSTRAINT bad_bucket CHECK (count<2)").Error)
	_, err = RunConsoleRollup(ctx, b+1800)
	require.Error(t, err)
	var state usageProgress
	require.NoError(t, LOG_DB.First(&state).Error)
	assert.Equal(t, b+900, state.UntilAt)
	var buckets int64
	require.NoError(t, LOG_DB.Model(&usage5m{}).Where("bucket_start=? AND channel_id=?", b+600, 3).Count(&buckets).Error)
	assert.Equal(t, int64(1), buckets)
	var bucket usage5m
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b+600, 3).First(&bucket).Error)
	assert.Equal(t, int64(1), bucket.PromptTokens)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE usage_5m DROP CONSTRAINT bad_bucket").Error)
	_, err = RunConsoleRollup(ctx, b+1800)
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b+600, 3).First(&bucket).Error)
	assert.Equal(t, int64(2), bucket.Count)
	assert.Equal(t, int64(3), bucket.PromptTokens)
	stats := AdminConsoleStats{Coverage: &AdminConsoleCoverage{PerformanceAvailable: true}}
	require.NoError(t, readConsoleAnalytics(LOG_DB, b, b+1800, &stats))
	require.NotNil(t, stats.Performance.AverageResponseSeconds)
	assert.Equal(t, 5.0, *stats.Performance.AverageResponseSeconds)
	assert.Equal(t, 0.0, stats.Performance.RPMP50)
	assert.Equal(t, int64(1800), stats.Performance.LoadSeconds)
}
func TestUsageCacheAndUnpriced(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	for i := 1; i <= 2; i++ {
		seedUsage(t, Log{Type: LogTypeConsume, UserId: 2, CreatedAt: day + 10, ChannelId: i, Group: "vip", PromptTokens: 100, InputTokensTotal: 100, CacheReadTokens: 25, CacheStatsAvailable: true}, UsageCustomer, "", 0)
	}
	_, err := RunConsoleRollup(t.Context(), day+900)
	require.NoError(t, err)
	var row usageBucket
	require.NoError(t, usageRows(LOG_DB, day, day+900, 3600).
		Select("SUM(cache_hits) AS cache_hits,SUM(cache_requests) AS cache_requests,SUM(cache_input) AS cache_input,SUM(cache_read) AS cache_read,SUM(cache_write) AS cache_write").
		Where("use_group='vip'").Scan(&row).Error)
	assert.Equal(t, int64(2), row.CacheHits)
	assert.Equal(t, int64(2), row.CacheRequests)
	assert.Equal(t, int64(200), row.CacheInput)
	assert.Equal(t, int64(50), row.CacheRead)
	stats, err := readConsoleOverview(t.Context(), day, day+900)
	require.NoError(t, err)
	assert.Nil(t, stats.EstimatedNetProfitQuota)
	assert.Equal(t, int64(200), stats.Tokens.Total)
	assert.Equal(t, int64(1), stats.Users.Active)
}

func TestConsoleAnalyticsKeepsAggregateAverageWhenDetailsExpire(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: day + 60, UseTime: 5, PromptTokens: 1}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(t.Context(), day+900)
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Model(&usageProgress{}).Where("id=1").Update("detail_from", day+300).Error)

	stats, err := readConsoleOverview(t.Context(), day, day+900)
	require.NoError(t, err)
	assert.Equal(t, "partial", stats.Coverage.Status)
	assert.False(t, stats.Coverage.PerformanceAvailable)
	assert.Contains(t, stats.Coverage.Reason, "原始日志已过期")
	require.NotNil(t, stats.Performance.AverageResponseSeconds)
	assert.Equal(t, 5.0, *stats.Performance.AverageResponseSeconds)
	assert.Zero(t, stats.Performance.ResponseP50Seconds)
	assert.Zero(t, stats.Performance.RPMP50)
	assert.Zero(t, stats.Performance.ConcurrencyP50)
}

func TestUsageChartsRejectMixedVersions(t *testing.T) {
	setupConsoleSources(t, true)
	old := common.DataExportEnabled
	common.DataExportEnabled = true
	t.Cleanup(func() { common.DataExportEnabled = old })
	day := usageTestDay()
	_, err := RunConsoleRollup(t.Context(), day+3600)
	require.NoError(t, err)
	var state usageProgress
	require.NoError(t, LOG_DB.First(&state, 1).Error)
	_, err = GetConsoleQuotaDates(t.Context(), day, day+3599, true, "", state.Revision)
	require.NoError(t, err)
	seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: day + 1, Quota: 5}, UsageCustomer, "", 1)
	_, err = RunConsoleRollup(t.Context(), day+3600)
	require.NoError(t, err)
	_, err = GetConsoleQuotaDates(t.Context(), day, day+3599, true, "", state.Revision)
	require.ErrorIs(t, err, ErrUsageRevisionChanged)
	_, err = GetConsoleCacheTrend(t.Context(), LogCacheTrendFilters{Revision: state.Revision, StartTimestamp: day, EndTimestamp: day + 3599, Granularity: "hour", Dimension: LogCacheTrendDimensionGroup})
	require.ErrorIs(t, err, ErrUsageRevisionChanged)
}
