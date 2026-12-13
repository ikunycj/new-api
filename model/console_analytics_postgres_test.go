package model

import (
	"errors"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestConsoleAnalyticsSameKeyAcrossPagesPostgres(t *testing.T) {
	setupConsoleSources(t, false)
	ctx := t.Context()
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	end := start + 3600
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	const insert = `INSERT INTO logs
		(created_at, type, user_id, username, token_id, channel_id, model_name, "group", quota,
		 prompt_tokens, completion_tokens, use_time, cache_stats_available, input_tokens_total, cache_read_tokens, other)
		SELECT ?, ?, 7, 'one', 8, 3, 'demo', 'standard', 11, 5, 2, 60, TRUE, 10, 4,
			'{"group_ratio":1,"quota_currency":"USD"}' FROM generate_series(1, ?::integer)`
	const batchRows, pageSize = 6, 3
	require.NoError(t, LOG_DB.Exec(insert, start+100, LogTypeConsume, batchRows).Error)
	first, err := runConsoleLogs(ctx, end, pageSize, 1)
	require.NoError(t, err)
	require.True(t, first.Pending)
	assert.Equal(t, pageSize, first.Rows)
	assert.Zero(t, first.CompleteBefore)
	var unpublished AdminConsoleStats
	require.NoError(t, readConsoleUsage(LOG_DB, DB, start, end, &unpublished))
	assert.Zero(t, unpublished.Requests.Total)
	rows, err := readConsoleQuotaDates(LOG_DB, start, end, false)
	require.NoError(t, err)
	assert.Empty(t, rows)

	// The new transaction has the same completion time and a larger ID. It
	// falls after the page cursor but outside the fixed extraction snapshot.
	require.NoError(t, LOG_DB.Exec(insert, start+100, LogTypeConsume, 1).Error)
	checkPublished := func(want int) {
		t.Helper()
		var stats AdminConsoleStats
		require.NoError(t, readConsoleUsage(LOG_DB, DB, start, end, &stats))
		require.NoError(t, readConsoleAnalytics(LOG_DB, start, end, &stats))
		assert.EqualValues(t, want, stats.Requests.Success)
		assert.EqualValues(t, 7*want, stats.Tokens.Total)
		assert.EqualValues(t, 11*want, stats.Quota.Total)
		assert.EqualValues(t, 1, stats.Users.ActiveToday)
		assert.EqualValues(t, 1, stats.APIKeys.Active)
		assert.EqualValues(t, want, stats.Performance.ConcurrencyP99)
		for _, byUser := range []bool{false, true} {
			hours, err := readConsoleQuotaDates(LOG_DB, start, end, byUser)
			require.NoError(t, err)
			require.Len(t, hours, 1)
			assert.EqualValues(t, stats.Requests.Total, hours[0].Count)
			assert.EqualValues(t, stats.Tokens.Total, hours[0].TokenUsed)
			assert.EqualValues(t, stats.Quota.Total, hours[0].Quota)
		}
	}
	remaining, err := runConsoleLogs(ctx, end, pageSize, batchRows/pageSize)
	require.NoError(t, err)
	require.False(t, remaining.Pending)
	assert.Equal(t, end, remaining.CompleteBefore)
	assert.Equal(t, batchRows, first.Rows+remaining.Rows)
	checkPublished(batchRows)
	late, err := runConsoleLogs(ctx, end, pageSize, 1)
	require.NoError(t, err)
	require.False(t, late.Pending)
	assert.Equal(t, 1, late.Rows)
	checkPublished(batchRows + 1)
	unchanged, err := runConsoleLogs(ctx, end, pageSize, 1)
	require.NoError(t, err)
	require.False(t, unchanged.Pending)
	assert.Zero(t, unchanged.Rows)
	checkPublished(batchRows + 1)
}

func TestConsoleAnalyticsChartCoveragePostgres(t *testing.T) {
	setupConsoleSources(t, true)
	ctx := t.Context()
	previousExport, previousCache := common.DataExportEnabled, common.MemoryCacheEnabled
	common.DataExportEnabled, common.MemoryCacheEnabled = true, false
	t.Cleanup(func() { common.DataExportEnabled, common.MemoryCacheEnabled = previousExport, previousCache })
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local).Unix()
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	require.NoError(t, DB.Create(&Channel{Id: 3, Name: "chart", Key: "fixture"}).Error)
	entry := Log{Type: LogTypeConsume, CreatedAt: day + 601, ModelName: "demo", Username: "first", ChannelId: 3, CacheStatsAvailable: true, CacheReadTokens: 3, InputTokensTotal: 6, CacheWriteTokens: 2}
	require.NoError(t, LOG_DB.Create(&entry).Error)
	entry.Id, entry.CreatedAt, entry.Username = 0, day+3700, "second"
	require.NoError(t, LOG_DB.Create(&entry).Error)
	batch, err := runConsoleLogs(ctx, day+4500, 1, 1)
	require.NoError(t, err)
	require.True(t, batch.Pending)
	_, err = GetConsoleQuotaDates(ctx, day, day+7199, false)
	require.ErrorContains(t, err, "待更新")
	batch, err = runConsoleLogs(ctx, day+4500, 1, 3)
	require.NoError(t, err)
	require.False(t, batch.Pending)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE logs RENAME TO hidden_chart_logs").Error)
	models, err := GetConsoleQuotaDates(ctx, day, day+7199, false)
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, day, models[0].CreatedAt)
	assert.Equal(t, "demo", models[0].ModelName)
	assert.Equal(t, "chart #3", models[0].ChannelName)
	users, err := GetConsoleQuotaDates(ctx, day, day+7199, true)
	require.NoError(t, err)
	require.Len(t, users, 1)
	assert.Equal(t, "first", users[0].Username)
	_, err = GetConsoleQuotaDates(ctx, day+3600, day+7199, true)
	require.ErrorContains(t, err, "完整统计分片")
	filters := LogCacheTrendFilters{Dimension: LogCacheTrendDimensionChannel, StartTimestamp: day, EndTimestamp: day + 7199, Granularity: "hour"}
	points, err := GetConsoleCacheTrend(ctx, filters)
	require.NoError(t, err)
	require.Len(t, points, 2)
	assert.Equal(t, day+3600, points[1].Timestamp)
	assert.Equal(t, formatChannelDisplayName(3, "chart"), points[1].Name)
	assert.Equal(t, 50.0, points[1].CacheHitRate)
	assert.Equal(t, int64(2), points[1].CacheWriteTokens)
	filters.StartTimestamp, filters.EndTimestamp = day+900, day+1799
	points, err = GetConsoleCacheTrend(ctx, filters)
	require.NoError(t, err)
	assert.Empty(t, points)
	filters.StartTimestamp, filters.EndTimestamp = day-100*86400, day-99*86400
	_, err = GetConsoleCacheTrend(ctx, filters)
	require.ErrorContains(t, err, "未覆盖")
	common.DataExportEnabled = false
	_, err = GetConsoleQuotaDates(ctx, day, day+7199, true)
	require.ErrorContains(t, err, "导出已关闭")
}

func TestConsoleAnalyticsStagedPublicationPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Log{})
	require.NoError(t, migrateConsoleAnalytics(LOG_DB))
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local).Unix()
	end := day + 3600
	original := Log{Type: LogTypeConsume, CreatedAt: day + 50, UserId: 10, Username: "test", TokenId: 3, UseTime: 30, CacheStatsAvailable: true, InputTokensTotal: 20, CacheReadTokens: 8, Quota: 10}
	require.NoError(t, appendConsoleAnalytics(LOG_DB.Set("consoleStage", true), []Log{original}, day))
	require.NoError(t, finishConsoleAnalytics(LOG_DB.Set("consoleStage", true), end))
	late := original
	late.UserId, late.TokenId, late.UseTime = 11, 4, 40
	for _, page := range [][]Log{{late}, {late, original}} {
		require.NoError(t, appendConsoleAnalytics(LOG_DB.Set("consoleStage", true), page, day))
	}
	check := func(requests, users int, average float64, concurrency int64) {
		t.Helper()
		var stats AdminConsoleStats
		require.NoError(t, readConsoleAnalytics(LOG_DB, day, day+900, &stats))
		assert.Equal(t, int64(users), stats.Users.ActiveToday)
		assert.Equal(t, int64(users), stats.APIKeys.Active)
		assert.Equal(t, average, stats.Performance.AverageResponseSeconds)
		assert.Equal(t, concurrency, stats.Performance.ConcurrencyP99)
		assert.InDelta(t, float64(requests)*0.86, stats.Performance.TodayRPMP99, 1e-9)
		for _, byUser := range []bool{true, false} {
			rows, err := readConsoleQuotaDates(LOG_DB, day, end, byUser)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assert.Equal(t, requests, rows[0].Count)
			assert.Equal(t, 10*requests, rows[0].Quota)
		}
		cache, err := readConsoleCacheTrend(LOG_DB, day, end, LogCacheTrendFilters{Dimension: LogCacheTrendDimensionGroup})
		require.NoError(t, err)
		require.Len(t, cache, 1)
		assert.Equal(t, int64(requests), cache[0].CacheEligibleRequests)
	}
	check(1, 1, 30, 1)
	failure := errors.New("simulate failure before commit")
	err := LOG_DB.Transaction(func(tx *gorm.DB) error {
		if err := finishConsoleAnalytics(tx.Set("consoleStage", true), end); err != nil {
			return err
		}
		return failure
	})
	require.ErrorIs(t, err, failure)
	check(1, 1, 30, 1)
	require.NoError(t, finishConsoleAnalytics(LOG_DB.Set("consoleStage", true), end))
	check(4, 2, 35, 4)
	require.NoError(t, finishConsoleAnalytics(LOG_DB.Set("consoleStage", true), end))
	check(4, 2, 35, 4)
}

func TestConsoleAnalyticsPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Log{}, &Channel{})
	require.NoError(t, migrateConsoleAnalytics(LOG_DB))
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local).Unix()
	start := day - 3600
	first := []Log{
		{Type: LogTypeConsume, CreatedAt: day + 40, UserId: 7, TokenId: 9, Username: "one", UseTime: 10, PromptTokens: 6, CompletionTokens: 4, ModelName: "test", Group: "demo", ChannelId: 3, Quota: 20, CacheStatsAvailable: true, InputTokensTotal: 50, CacheReadTokens: 20, CacheWriteTokens: 4},
		{Type: LogTypeConsume, CreatedAt: day + 120, UserId: 7, TokenId: 9, Username: "one", UseTime: 20, PromptTokens: 10, CompletionTokens: 5, ModelName: "test", Group: "demo", ChannelId: 3, Quota: 22},
		{Type: LogTypeError, CreatedAt: day + 100, UserId: 9, TokenId: 99, UseTime: 500, CacheStatsAvailable: true},
		{Type: LogTypeConsume, CreatedAt: day + 2000, UserId: 7, TokenId: 9, Username: "renamed", ModelName: "task", Group: "demo", Quota: 30},
		{Type: LogTypeConsume, CreatedAt: day - 50, UserId: 7, TokenId: 8, Username: "one", UseTime: 10},
	}
	second := []Log{
		{Type: LogTypeConsume, CreatedAt: day + 45, UserId: 3, TokenId: 6, Username: "two", UseTime: 10, PromptTokens: 1, CompletionTokens: 2, ModelName: "test", Group: "demo", ChannelId: 3, Quota: 3, CacheStatsAvailable: true, InputTokensTotal: 30},
		{Type: LogTypeConsume, CreatedAt: day + 4600, UserId: 3, TokenId: 6, Username: "two", CacheStatsAvailable: true, InputTokensTotal: 10, CacheReadTokens: 3},
	}
	for _, rows := range [][]Log{first, second} {
		require.NoError(t, LOG_DB.Create(&rows).Error)
		require.NoError(t, appendConsoleAnalytics(LOG_DB, rows, start))
	}
	require.NoError(t, finishConsoleAnalytics(LOG_DB, nextLocalDay(day)))
	filters := LogCacheTrendFilters{StartTimestamp: day, EndTimestamp: day + 7199, Granularity: "week", TimezoneOffset: 17, Dimension: LogCacheTrendDimensionGroup}
	wantCache, err := GetLogCacheTrend(filters)
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE logs RENAME TO hidden_analytics_logs").Error)
	var stats AdminConsoleStats
	require.NoError(t, readConsoleAnalytics(LOG_DB, day, day+900, &stats))
	assert.Equal(t, int64(2), stats.APIKeys.Active)
	assert.Equal(t, int64(2), stats.Users.ActiveToday)
	assert.InDelta(t, 40.0/3, stats.Performance.AverageResponseSeconds, 1e-9)
	assert.Equal(t, 10.0, stats.Performance.TodayResponseP50Seconds)
	assert.InDelta(t, 18.0, stats.Performance.TodayResponseP90Seconds, 1e-9)
	assert.InDelta(t, 19.8, stats.Performance.TodayResponseP99Seconds, 1e-9)
	assert.Zero(t, stats.Performance.TodayRPMP50)
	assert.InDelta(t, 0.6, stats.Performance.TodayRPMP90, 1e-9)
	assert.InDelta(t, 1.86, stats.Performance.TodayRPMP99, 1e-9)
	assert.InDelta(t, 14.72, stats.Performance.TodayTPMP99, 1e-9)
	assert.Equal(t, int64(1), stats.Performance.ConcurrencyP99)
	assert.Zero(t, stats.Performance.MonthConcurrencyP95)
	require.NoError(t, readConsoleAnalytics(LOG_DB, start, nextLocalDay(day), &stats))
	assert.Equal(t, int64(3), stats.APIKeys.Active)
	assert.Equal(t, int64(2), stats.Users.ActiveToday)
	models, err := readConsoleQuotaDates(LOG_DB, day, day+3600, false)
	require.NoError(t, err)
	assert.ElementsMatch(t, []*QuotaData{
		{CreatedAt: day, ModelName: "test", UseGroup: "demo", ChannelID: 3, Count: 3, Quota: 45, TokenUsed: 28},
		{CreatedAt: day, ModelName: "task", UseGroup: "demo", Count: 1, Quota: 30},
	}, models)
	users, err := readConsoleQuotaDates(LOG_DB, day, day+3600, true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []*QuotaData{
		{CreatedAt: day, Username: "one", Count: 2, Quota: 42, TokenUsed: 25},
		{CreatedAt: day, Username: "two", Count: 1, Quota: 3, TokenUsed: 3},
		{CreatedAt: day, Username: "renamed", Count: 1, Quota: 30},
	}, users)
	cache, err := readConsoleCacheTrend(LOG_DB, day, day+7200, filters)
	require.NoError(t, err)
	assert.Equal(t, wantCache, cache)
	filters.Dimension = LogCacheTrendDimensionChannel
	cache, err = readConsoleCacheTrend(LOG_DB, day, day+3600, filters)
	require.NoError(t, err)
	require.Len(t, cache, 1)
	assert.Equal(t, 3, cache[0].ChannelID)
	assert.Equal(t, 25.0, cache[0].CacheHitRate)
	assert.Equal(t, int64(2), cache[0].CacheEligibleRequests)
	assert.Equal(t, int64(1), cache[0].CacheHitRequests)
	assert.Equal(t, int64(4), cache[0].CacheWriteTokens)
}

func TestConsoleAnalyticsLateConcurrencyPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Log{})
	require.NoError(t, migrateConsoleAnalytics(LOG_DB))
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local).Unix()
	start := day - 1800
	// Half of the final pre-midnight slice is occupied; the exact threshold is idle.
	require.NoError(t, appendConsoleAnalytics(LOG_DB, []Log{{Type: LogTypeConsume, CreatedAt: day, UseTime: 450}}, start))
	require.NoError(t, finishConsoleAnalytics(LOG_DB, day))
	var stats AdminConsoleStats
	require.NoError(t, readConsoleAnalytics(LOG_DB, day-900, day, &stats))
	assert.Zero(t, stats.Performance.ConcurrencyP50)
	assert.Equal(t, int64(1), stats.Performance.ConcurrencyP90)
	// One long request arrives late, with both endpoints outside the tested
	// pre-midnight interval. The second ends in the next, still open slice.
	require.NoError(t, appendConsoleAnalytics(LOG_DB, []Log{{Type: LogTypeConsume, CreatedAt: day + 300, UseTime: 3000}}, start))
	require.NoError(t, appendConsoleAnalytics(LOG_DB, []Log{{Type: LogTypeConsume, CreatedAt: day + 910, UseTime: 1810}}, start))
	require.NoError(t, finishConsoleAnalytics(LOG_DB, day+900))
	require.NoError(t, readConsoleAnalytics(LOG_DB, day-900, day, &stats))
	assert.Equal(t, int64(2), stats.Performance.ConcurrencyP50)
	assert.Equal(t, int64(3), stats.Performance.ConcurrencyP90)
	require.NoError(t, finishConsoleAnalytics(LOG_DB, day+1800))
	require.NoError(t, readConsoleAnalytics(LOG_DB, day, day+900, &stats))
	assert.Equal(t, int64(1), stats.Performance.ConcurrencyP50)
	assert.Equal(t, int64(2), stats.Performance.ConcurrencyP90)
	require.NoError(t, deleteConsoleAnalyticsBefore(LOG_DB, day))
	require.NoError(t, finishConsoleAnalytics(LOG_DB, day+2700))
	var empty AdminConsoleStats
	require.NoError(t, readConsoleAnalytics(LOG_DB, start, day, &empty))
	assert.Zero(t, empty)
	require.NoError(t, readConsoleAnalytics(LOG_DB, day+900, day+1800, &stats))
	assert.Equal(t, int64(1), stats.Performance.ConcurrencyP99)
	assert.Zero(t, stats.Performance.ConcurrencyP90)
}
