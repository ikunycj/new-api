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
	_, err := publishUsage(ctx, b+900)
	require.NoError(t, err)
	seedUsage(t, Log{CreatedAt: b + 903, Type: LogTypeConsume, ChannelId: 3, UseTime: 5, PromptTokens: 2}, UsageCustomer, "", 1)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE usage_channel_day ADD CONSTRAINT bad_day CHECK (success<2)").Error)
	_, err = publishUsage(ctx, b+1800)
	require.Error(t, err)
	var state usageProgress
	require.NoError(t, LOG_DB.First(&state).Error)
	assert.Equal(t, b+900, state.UntilAt)
	var buckets int64
	require.NoError(t, LOG_DB.Model(&usageChannel{}).Where("bucket_start=? AND channel_id=?", b+900, 3).Count(&buckets).Error)
	assert.Zero(t, buckets)
	var day usageChannelDay
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b, 3).First(&day).Error)
	assert.Equal(t, int64(1), day.PromptTokens)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE usage_channel_day DROP CONSTRAINT bad_day").Error)
	_, err = publishUsage(ctx, b+1800)
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b, 3).First(&day).Error)
	assert.Equal(t, int64(3), day.PromptTokens)
	var rows []usageFrequency
	require.NoError(t, LOG_DB.Where("metric='concurrency'").Order("bucket").Find(&rows).Error)
	require.Len(t, rows, 2)
	assert.Equal(t, int64(7), rows[0].Frequency)
	assert.Equal(t, int64(3), rows[1].Frequency)
	var stats AdminConsoleStats
	require.NoError(t, readConsoleAnalytics(LOG_DB, b, b+1800, &stats))
	require.NotNil(t, stats.Performance.AverageResponseSeconds)
	assert.Equal(t, 5.0, *stats.Performance.AverageResponseSeconds)
	assert.Equal(t, 0.0, stats.Performance.RPMP50)
}
func TestUsageCacheAndUnpriced(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	for i := 1; i <= 2; i++ {
		seedUsage(t, Log{Type: LogTypeConsume, UserId: 2, CreatedAt: day + 10, ChannelId: i, Group: "vip", PromptTokens: 100, InputTokensTotal: 100, CacheReadTokens: 25, CacheStatsAvailable: true}, UsageCustomer, "", 0)
	}
	_, err := RunConsoleRollup(t.Context(), day+900)
	require.NoError(t, err)
	var row usageCacheMinute
	require.NoError(t, LOG_DB.Model(&usageCacheMinute{}).Select("SUM(hits) AS hits,SUM(input_tokens) AS input_tokens,SUM(read_tokens) AS read_tokens").Where("pricing_group='vip'").Scan(&row).Error)
	assert.Equal(t, int64(2), row.Hits)
	assert.Equal(t, int64(200), row.InputTokens)
	assert.Equal(t, int64(50), row.ReadTokens)
	stats, err := readConsoleOverview(t.Context(), day, day+900)
	require.NoError(t, err)
	assert.Nil(t, stats.EstimatedNetProfitCNY)
	assert.Equal(t, int64(200), stats.Tokens.Total)
	assert.Equal(t, int64(1), stats.Users.Active)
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
