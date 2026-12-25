package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupPostgresAnalyticsTestDB(t *testing.T, tables ...any) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL analytics tests")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	tx := db.Begin()
	require.NoError(t, tx.Error)

	previousDB, previousLogDB := DB, LOG_DB
	previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		DB, LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMainType, previousLogType)
		_ = tx.Rollback().Error
		_ = sqlDB.Close()
	})

	// PostgreSQL DDL is transactional, so this isolated schema disappears with
	// the rollback and never touches tables already present in the test database.
	schema := fmt.Sprintf("new_api_analytics_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec(`CREATE SCHEMA "`+schema+`"`).Error)
	require.NoError(t, tx.Exec(`SET LOCAL search_path TO "`+schema+`"`).Error)

	DB, LOG_DB = tx, tx
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	require.NoError(t, tx.AutoMigrate(tables...))
	for _, table := range tables {
		if _, ok := table.(*Channel); ok {
			require.NoError(t, tx.AutoMigrate(&PricingGroup{}, &ChannelPricingGroup{}))
			for _, code := range []string{"default", "test", "pricing-a"} {
				require.NoError(t, tx.Create(&PricingGroup{Name: code, GroupType: "normal", Enabled: true}).Error)
			}
			break
		}
	}
}

func TestGetAdminConsoleRealtimeStatsUsesSixtySecondWindow(t *testing.T) {
	setupConsoleSources(t, true)

	now := time.Date(2026, time.August, 22, 12, 0, 0, 0, time.Local)
	for _, log := range []Log{
		{Type: LogTypeConsume, CreatedAt: now.Unix() - 60, CompletionTokens: 100, UseTime: 1},
		{Type: LogTypeConsume, CreatedAt: now.Unix() - 59, CompletionTokens: 20, UseTime: 2},
		{Type: LogTypeConsume, CreatedAt: now.Unix(), CompletionTokens: 30, UseTime: 4},
		{Type: LogTypeConsume, CreatedAt: now.Unix() + 1, CompletionTokens: 200, UseTime: 8},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}
	stats, err := getAdminConsoleRealtimeStatsAt(now)
	require.NoError(t, err)
	assert.Equal(t, int64(2), stats.RPM)
	assert.Equal(t, int64(50), stats.TPM)
	assert.InDelta(t, 3, stats.ResponseSeconds, 0.001)
}

func TestGetLogAnalyticsUsesPostgresPercentilesAndUserSearch(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, DB.Create(&[]User{
		{Id: 7, Username: "alice", Email: "alice@example.com", Remark: "Finance", AffCode: "alice"},
		{Id: 999, Username: "ghost", Email: "ghost@example.com", AffCode: "ghost"},
	}).Error)
	for _, log := range []Log{
		{UserId: 7, Username: "alice", Type: LogTypeConsume, CreatedAt: 100, UseTime: 2, PromptTokens: 10, CompletionTokens: 5, InputTokensTotal: 20, CacheReadTokens: 5, CacheWriteTokens: 2, CacheStatsAvailable: true, Quota: 100, Group: "paid", ModelName: "model-a"},
		{UserId: 8, Username: "bob", Type: LogTypeConsume, CreatedAt: 200, UseTime: 4, PromptTokens: 20, CompletionTokens: 10, InputTokensTotal: 30, CacheReadTokens: 15, CacheStatsAvailable: true, Quota: 200, Group: "free", ModelName: "model-b"},
		{UserId: 7, Username: "alice", Type: LogTypeError, CreatedAt: 300, UseTime: 8, Quota: 50, Group: "paid", ModelName: "model-a"},
		{UserId: 999, Username: "ghost", Type: LogTypeConsume, CreatedAt: 400, PromptTokens: 1, CompletionTokens: 1, Quota: 1},
		{UserId: 7, Username: "alice", Type: LogTypeConsume, CreatedAt: time.Date(2026, time.August, 22, 15, 30, 0, 0, time.UTC).Unix(), PromptTokens: 1},
		{UserId: 7, Username: "alice", Type: LogTypeConsume, CreatedAt: time.Date(2026, time.August, 22, 16, 30, 0, 0, time.UTC).Unix(), PromptTokens: 1},
	} {
		// A generated timestamp in the request ID can also match the numeric user search.
		log.RequestId = fmt.Sprintf("request-%d", log.CreatedAt)
		seedUsage(t, log, UsageCustomer, "", 1)
	}

	analytics, err := GetLogAnalytics(LogAnalyticsFilters{StartTimestamp: 1, EndTimestamp: 300, Granularity: "day", UserLimit: 10})
	require.NoError(t, err)
	assert.False(t, analytics.Coverage.Complete)
	assert.Positive(t, analytics.Coverage.AvailableFrom)
	assert.Equal(t, int64(3), analytics.Summary.TotalRequests)
	assert.Equal(t, int64(2), analytics.Summary.SuccessRequests)
	assert.Equal(t, int64(1), analytics.Summary.FailedRequests)
	assert.Equal(t, int64(30), analytics.Summary.InputTokens)
	assert.Equal(t, int64(15), analytics.Summary.OutputTokens)
	assert.Equal(t, int64(20), analytics.Summary.CacheReadTokens)
	assert.Equal(t, int64(2), analytics.Summary.CacheWriteTokens)
	assert.Equal(t, int64(45), analytics.Summary.TotalTokens)
	assert.Equal(t, int64(300), analytics.Summary.TotalQuota)
	assert.InDelta(t, 14.0/3.0, analytics.Summary.AverageUseTime, 0.001)
	assert.InDelta(t, 7.2, analytics.Summary.P90UseTime, 0.001)
	assert.InDelta(t, 7.92, analytics.Summary.P99UseTime, 0.001)
	require.Len(t, analytics.TokenTrend, 1)
	assert.InDelta(t, 40, analytics.TokenTrend[0].CacheHitRate, 0.001)
	assert.Len(t, analytics.GroupDistribution, 2)
	assert.Len(t, analytics.ModelDistribution, 2)

	filtered, err := GetLogAnalytics(LogAnalyticsFilters{Keyword: "999", StartTimestamp: 1, EndTimestamp: 500, UserLimit: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), filtered.Summary.TotalRequests)
	assert.Equal(t, int64(2), filtered.Summary.TotalTokens)

	var progress usageProgress
	require.NoError(t, LOG_DB.First(&progress, 1).Error)
	future, err := GetLogAnalytics(LogAnalyticsFilters{
		StartTimestamp: progress.UntilAt + 1,
		EndTimestamp:   progress.UntilAt + 600,
		UserLimit:      10,
	})
	require.NoError(t, err)
	assert.False(t, future.Coverage.Complete)

	localDay, err := GetLogAnalytics(LogAnalyticsFilters{
		StartTimestamp: time.Date(2026, time.August, 22, 15, 0, 0, 0, time.UTC).Unix(),
		EndTimestamp:   time.Date(2026, time.August, 22, 17, 0, 0, 0, time.UTC).Unix(),
		Granularity:    "day",
		TimezoneOffset: -8 * 60,
		UserLimit:      10,
	})
	require.NoError(t, err)
	require.Len(t, localDay.TokenTrend, 2)
	assert.Equal(t, time.Date(2026, time.August, 21, 16, 0, 0, 0, time.UTC).Unix(), localDay.TokenTrend[0].Timestamp)
	assert.Equal(t, time.Date(2026, time.August, 22, 16, 0, 0, 0, time.UTC).Unix(), localDay.TokenTrend[1].Timestamp)
}

func TestGetLogAnalyticsExcludesUnavailableCacheStats(t *testing.T) {
	setupConsoleSources(t, true)
	for _, log := range []Log{
		{Type: LogTypeConsume, CreatedAt: 100, PromptTokens: 10, InputTokensTotal: 100, CacheReadTokens: 25, CacheWriteTokens: 5, CacheStatsAvailable: true},
		{Type: LogTypeConsume, CreatedAt: 200, PromptTokens: 20, InputTokensTotal: 900, CacheReadTokens: 900, CacheWriteTokens: 900, CacheStatsAvailable: false},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}

	analytics, err := GetLogAnalytics(LogAnalyticsFilters{StartTimestamp: 1, EndTimestamp: 300, UserLimit: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(25), analytics.Summary.CacheReadTokens)
	assert.Equal(t, int64(5), analytics.Summary.CacheWriteTokens)
	require.Len(t, analytics.TokenTrend, 1)
	assert.Equal(t, int64(25), analytics.TokenTrend[0].CacheReadTokens)
	assert.InDelta(t, 25.0, analytics.TokenTrend[0].CacheHitRate, 0.001)
}

func TestGetLogAnalyticsUsesSnapshotConnectionForUserSearch(t *testing.T) {
	setupConsoleSources(t, false)
	pool, err := LOG_DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, DB.Create(&User{Id: 7, Username: "alice", Email: "alice@example.com"}).Error)
	seedUsage(t, Log{UserId: 7, Username: "alice", Type: LogTypeConsume, CreatedAt: 100, PromptTokens: 10}, UsageCustomer, "", 1)

	analytics, err := GetLogAnalytics(LogAnalyticsFilters{
		Keyword:        "alice",
		UserKeyword:    "alice",
		StartTimestamp: 1,
		EndTimestamp:   300,
		UserLimit:      10,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), analytics.Summary.TotalRequests)
	require.Len(t, analytics.UserTrend, 1)
}

func TestGetLogCacheTrendAggregatesByDimension(t *testing.T) {
	setupConsoleSources(t, true)

	base := usageTestDay()
	require.NoError(t, DB.Create(&[]Channel{
		{Id: 1, Name: "primary"},
		{Id: 2, Name: "secondary"},
	}).Error)
	for _, log := range []Log{
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 60,
			Group:               "paid",
			ChannelId:           1,
			InputTokensTotal:    100,
			CacheReadTokens:     60,
			CacheWriteTokens:    10,
			CacheStatsAvailable: true,
		},
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 120,
			Group:               "paid",
			ChannelId:           1,
			InputTokensTotal:    50,
			CacheWriteTokens:    5,
			CacheStatsAvailable: true,
		},
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 3600 + 60,
			Group:               "paid",
			ChannelId:           2,
			InputTokensTotal:    200,
			CacheReadTokens:     50,
			CacheStatsAvailable: true,
		},
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 60,
			Group:               "legacy",
			ChannelId:           2,
			InputTokensTotal:    999,
			CacheReadTokens:     999,
			CacheStatsAvailable: false,
		},
		{
			Type:                LogTypeError,
			CreatedAt:           base + 120,
			Group:               "paid",
			ChannelId:           1,
			InputTokensTotal:    500,
			CacheReadTokens:     500,
			CacheStatsAvailable: true,
		},
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 7200 + 60,
			Group:               "zero",
			InputTokensTotal:    0,
			CacheStatsAvailable: true,
		}} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}
	_, publishErr := RunConsoleRollup(t.Context(), base+3*3600)
	require.NoError(t, publishErr)

	filters := LogCacheTrendFilters{
		StartTimestamp: base,
		EndTimestamp:   base + 3*3600,
		Granularity:    "hour",
		TimezoneOffset: 0,
	}

	groupFilters := filters
	groupFilters.Dimension = LogCacheTrendDimensionGroup
	groupPoints, err := GetConsoleCacheTrend(t.Context(), groupFilters)
	require.NoError(t, err)
	require.Len(t, groupPoints, 3)
	assert.Equal(t, base, groupPoints[0].Timestamp)
	assert.Equal(t, "paid", groupPoints[0].Name)
	assert.Equal(t, int64(150), groupPoints[0].CacheInputTokens)
	assert.Equal(t, int64(60), groupPoints[0].CacheReadTokens)
	assert.Equal(t, int64(15), groupPoints[0].CacheWriteTokens)
	assert.Equal(t, int64(1), groupPoints[0].CacheHitRequests)
	assert.Equal(t, int64(2), groupPoints[0].CacheEligibleRequests)
	assert.InDelta(t, 40, groupPoints[0].CacheHitRate, 0.001)
	assert.Equal(t, base+3600, groupPoints[1].Timestamp)
	assert.Equal(t, "paid", groupPoints[1].Name)
	assert.InDelta(t, 25, groupPoints[1].CacheHitRate, 0.001)
	assert.Equal(t, base+7200, groupPoints[2].Timestamp)
	assert.Equal(t, "zero", groupPoints[2].Name)
	assert.Zero(t, groupPoints[2].CacheHitRate)

	channelFilters := filters
	channelFilters.Dimension = LogCacheTrendDimensionChannel
	channelPoints, err := GetConsoleCacheTrend(t.Context(), channelFilters)
	require.NoError(t, err)
	require.Len(t, channelPoints, 3)
	assert.Equal(t, "primary #1", channelPoints[0].Name)
	assert.Equal(t, 1, channelPoints[0].ChannelID)
	assert.Equal(t, int64(150), channelPoints[0].CacheInputTokens)
	assert.InDelta(t, 40, channelPoints[0].CacheHitRate, 0.001)
	assert.Equal(t, "secondary #2", channelPoints[1].Name)
	assert.Equal(t, 2, channelPoints[1].ChannelID)
	assert.InDelta(t, 25, channelPoints[1].CacheHitRate, 0.001)
	assert.Equal(t, "未记录渠道", channelPoints[2].Name)
	assert.Zero(t, channelPoints[2].ChannelID)
}

func TestGetLogCacheTrendKeepsSameNamedChannelsSeparate(t *testing.T) {
	setupConsoleSources(t, true)

	base := usageTestDay()
	require.NoError(t, DB.Create(&[]Channel{
		{Id: 1, Name: "ChatGPT Plus"},
		{Id: 2, Name: "ChatGPT Plus"},
	}).Error)
	for _, log := range []Log{
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 60,
			ChannelId:           1,
			InputTokensTotal:    100,
			CacheReadTokens:     40,
			CacheStatsAvailable: true,
		},
		{
			Type:                LogTypeConsume,
			CreatedAt:           base + 120,
			ChannelId:           2,
			InputTokensTotal:    200,
			CacheReadTokens:     20,
			CacheStatsAvailable: true,
		}} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}
	_, publishErr := RunConsoleRollup(t.Context(), base+3*3600)
	require.NoError(t, publishErr)

	points, err := GetConsoleCacheTrend(t.Context(), LogCacheTrendFilters{
		Dimension:      LogCacheTrendDimensionChannel,
		StartTimestamp: base,
		EndTimestamp:   base + int64(time.Hour/time.Second),
		Granularity:    "hour",
	})
	require.NoError(t, err)
	require.Len(t, points, 2)
	assert.Equal(t, "ChatGPT Plus #1", points[0].Name)
	assert.InDelta(t, 40, points[0].CacheHitRate, 0.001)
	assert.Equal(t, "ChatGPT Plus #2", points[1].Name)
	assert.InDelta(t, 10, points[1].CacheHitRate, 0.001)
}

func TestGetLogCacheTrendUsesStableNameForDeletedChannels(t *testing.T) {
	setupConsoleSources(t, true)

	base := usageTestDay()
	for _, log := range []Log{{
		Type:                LogTypeConsume,
		CreatedAt:           base + 60,
		ChannelId:           12,
		InputTokensTotal:    100,
		CacheReadTokens:     25,
		CacheStatsAvailable: true}} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}
	_, publishErr := RunConsoleRollup(t.Context(), base+3*3600)
	require.NoError(t, publishErr)

	points, err := GetConsoleCacheTrend(t.Context(), LogCacheTrendFilters{
		Dimension:      LogCacheTrendDimensionChannel,
		StartTimestamp: base,
		EndTimestamp:   base + int64(time.Hour/time.Second),
		Granularity:    "hour",
	})
	require.NoError(t, err)
	require.Len(t, points, 1)
	assert.Equal(t, "渠道 #12", points[0].Name)
}

func TestGetAllQuotaDatesUsesStableNameForDeletedChannels(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, LOG_DB.Model(&usageProgress{}).Where("id=1").Updates(map[string]any{"from_at": 3600, "until_at": 7200}).Error)
	old := common.DataExportEnabled
	common.DataExportEnabled = true
	t.Cleanup(func() { common.DataExportEnabled = old })
	require.NoError(t, LOG_DB.Create(&usage1h{
		ModelName:    "gpt-a",
		ChannelID:    12,
		BucketStart:  3600,
		Count:        1,
		ConsumeCount: 1,
	}).Error)

	rows, err := GetAllQuotaDates(3600, 7199, "")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "渠道 #12", rows[0].ChannelName)
}

func TestGetLogFilterOptionsUsesConfiguredPricingGroups(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Channel{}, &Log{})

	previousGroupRatios := ratio_setting.GroupRatio2JSONString()
	previousGroupEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	previousGroupOrder := ratio_setting.PricingGroupOrder2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousGroupRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousGroupEnabled))
		require.NoError(t, ratio_setting.UpdatePricingGroupOrderByJSONString(previousGroupOrder))
	})

	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"configured":0.5,"disabled":1,"auto":0.8}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"configured":true,"disabled":false,"auto":true}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupOrderByJSONString(`["configured","auto","disabled"]`))

	require.NoError(t, DB.Create(&Channel{Id: 7, Name: "configured-channel"}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Type: LogTypeConsume, Group: "configured", ChannelId: 7},
		{Type: LogTypeConsume, Group: "auto", ChannelId: 7},
		{Type: LogTypeConsume, Group: "legacy", ChannelId: 7},
	}).Error)

	options, err := GetLogFilterOptions()
	require.NoError(t, err)
	assert.Equal(t, []string{"configured", "disabled"}, options.Groups)
	assert.Equal(t, []LogFilterChannel{{ID: 7, Name: "configured-channel"}}, options.Channels)
}

func TestGetAllQuotaDatesPreservesGroupAndChannelTrendDimensions(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, LOG_DB.Model(&usageProgress{}).Where("id=1").Updates(map[string]any{"from_at": 3600, "until_at": 7200}).Error)
	old := common.DataExportEnabled
	common.DataExportEnabled = true
	t.Cleanup(func() { common.DataExportEnabled = old })
	require.NoError(t, DB.Create(&[]Channel{
		{Id: 1, Name: "east"},
		{Id: 2, Name: "west"},
	}).Error)
	require.NoError(t, DB.Create(&[]User{{Id: 1, AffCode: "a1", Username: "alice"}, {Id: 2, AffCode: "b2", Username: "bob"}}).Error)
	require.NoError(t, LOG_DB.Create(&[]usage1h{
		{UserID: 1, ModelName: "gpt-a", UseGroup: "vip", ChannelID: 1, BucketStart: 3600, PromptTokens: 40, Quota: 100, Count: 2, ConsumeCount: 2},
		{UserID: 1, ModelName: "gpt-a", UseGroup: "vip", ChannelID: 1, BucketStart: 3600, TokenID: 2, PromptTokens: 20, Quota: 50, Count: 1, ConsumeCount: 1},
		{UserID: 1, ModelName: "gpt-a", UseGroup: "vip", ChannelID: 2, BucketStart: 3600, PromptTokens: 10, Quota: 25, Count: 1, ConsumeCount: 1},
		{UserID: 2, ModelName: "gpt-b", UseGroup: "default", ChannelID: 1, BucketStart: 3600, PromptTokens: 30, Quota: 70, Count: 3, ConsumeCount: 3},
	}).Error)

	rows, err := GetAllQuotaDates(3600, 7199, "")
	require.NoError(t, err)
	require.Len(t, rows, 3)

	byDimension := make(map[string]*QuotaData, len(rows))
	for _, row := range rows {
		key := fmt.Sprintf("%s/%d/%d", row.UseGroup, row.ChannelID, row.CreatedAt)
		byDimension[key] = row
	}
	require.Contains(t, byDimension, "vip/1/3600")
	assert.Equal(t, "east #1", byDimension["vip/1/3600"].ChannelName)
	assert.Equal(t, 60, byDimension["vip/1/3600"].TokenUsed)
	assert.Equal(t, 150, byDimension["vip/1/3600"].Quota)
	assert.Equal(t, "west #2", byDimension["vip/2/3600"].ChannelName)
	assert.Equal(t, "default", byDimension["default/1/3600"].UseGroup)

	userRows, err := GetQuotaDataGroupByUser(3600, 7199)
	require.NoError(t, err)
	require.Len(t, userRows, 2)
	userQuotaByName := make(map[string]int, len(userRows))
	for _, row := range userRows {
		userQuotaByName[row.Username] = row.Quota
	}
	assert.Equal(t, 175, userQuotaByName["alice"])
	assert.Equal(t, 70, userQuotaByName["bob"])

	filtered, err := GetAllQuotaDates(3600, 7199, "alice")
	require.NoError(t, err)
	require.Len(t, filtered, 2)
	for _, row := range filtered {
		assert.Equal(t, "alice", row.Username)
		assert.Equal(t, "vip", row.UseGroup)
		assert.NotEmpty(t, row.ChannelName)
	}
}

func TestUsageExportDisabledWithUsername(t *testing.T) {
	old := common.DataExportEnabled
	common.DataExportEnabled = false
	t.Cleanup(func() { common.DataExportEnabled = old })
	for _, username := range []string{"", "alice"} {
		_, err := GetAllQuotaDates(3600, 7199, username)
		require.ErrorContains(t, err, "用量数据导出已关闭")
	}
}
