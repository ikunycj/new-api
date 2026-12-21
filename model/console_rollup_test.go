package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupConsoleSources(t *testing.T, split bool) {
	t.Helper()
	setupUsageDatabases(t, split)
	require.NoError(t, DB.AutoMigrate(&Token{}, &ChannelPricingGroup{}, &PricingGroup{}, &Channel{}, &User{}, &TopUp{}, &UsageIncident{}, &ChannelCostEntry{}, &ChannelProbeState{}, &ChannelProbeHistory{}, &BillingGroupRoute{}, &BillingGroupChannel{}))
	require.NoError(t, CreateLogSchema(LOG_DB, time.Unix(usageTestDay(), 0)))
}

// Committed test schemas let two independent writers finish out of order.
func setupUsageDatabases(t *testing.T, split bool) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL console tests")
	}
	oldMain, oldLogs := DB, LOG_DB
	mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
	t.Cleanup(func() { DB, LOG_DB = oldMain, oldLogs; common.SetDatabaseTypes(mainType, logType) })
	newSource := func() *gorm.DB {
		cfg, err := pgx.ParseConfig(dsn)
		require.NoError(t, err)
		schema := fmt.Sprintf("console_verify_%d", time.Now().UnixNano())
		cfg.RuntimeParams["search_path"] = schema
		pool := stdlib.OpenDB(*cfg)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{})
		require.NoError(t, err)
		require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
		t.Cleanup(func() {
			assert.NoError(t, db.Exec("DROP SCHEMA "+schema+" CASCADE").Error)
			assert.NoError(t, pool.Close())
		})
		return db
	}
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	DB = newSource()
	LOG_DB = DB
	if split {
		LOG_DB = newSource()
	}
}

func usageTestDay() int64 { return localDayStart(time.Now().AddDate(0, 0, -4)) }

func seedUsage(t *testing.T, log Log, origin UsageOrigin, node string, ratio float64) {
	t.Helper()
	log.UpstreamPath = "/chat"
	require.NoError(t, recordUsage(&log, origin, node, map[string]any{"group_ratio": ratio, "frt": float64(25), "request_path": "/v1/chat?token=hidden"}))
}

func TestUsagePublicationAndColdRead(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%v", split), func(t *testing.T) {
			setupConsoleSources(t, split)
			day := usageTestDay()
			old := operation_setting.USDExchangeRate
			operation_setting.USDExchangeRate = 7
			t.Cleanup(func() { operation_setting.USDExchangeRate = old })
			require.NoError(t, DB.Create(&Channel{Id: 1, Name: "metered", Key: "fixture", PriceMultiplier: 0.5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY}).Error)
			require.NoError(t, DB.Create(&User{Id: 1, AffCode: "a1", Username: "same", CreatedAt: day + 30}).Error)
			require.NoError(t, DB.Create(&User{Id: 2, AffCode: "a2", Username: "same", CreatedAt: day + 30}).Error)
			require.NoError(t, DB.Create(&Token{UserId: 1, Key: "example", Status: common.TokenStatusEnabled}).Error)
			amount := int(common.QuotaPerUnit)
			log := Log{EventID: "charge", RequestId: "req", UserId: 1, TokenId: 1, Group: "g", ModelName: "model", Type: LogTypeConsume, CreatedAt: day + 5, ChannelId: 1, Quota: amount, PromptTokens: 7, CompletionTokens: 3, IsStream: true, CacheStatsAvailable: true, InputTokensTotal: 10, CacheReadTokens: 4, UseTime: 3}
			seedUsage(t, log, UsageCustomer, "node-a", 1)
			seedUsage(t, log, UsageCustomer, "node-a", 1)
			log.EventID = "probe"
			log.UserId = 2
			log.TokenId = 0
			log.CreatedAt = day + 50
			seedUsage(t, log, UsageProbe, "node-b", 2)
			late := LOG_DB.Begin()
			require.NoError(t, late.Error)
			defer late.Rollback()
			require.NoError(t, late.Create(&UsageEvent{EventID: "refund", RequestID: "req", ChannelID: 1, Origin: UsageCustomer, OccurredAt: day + 1, Kind: LogTypeRefund, Quota: int64(amount / 4)}).Error)
			seedUsage(t, Log{Type: LogTypeError, CreatedAt: day + 7, ChannelId: 1}, UsageCustomer, "node-a", 1)
			result, err := publishUsage(t.Context(), day+3600)
			require.NoError(t, err)
			assert.True(t, result.Pending)
			assert.Equal(t, day+900, result.CompleteBefore)
			before, err := ReadAdminConsoleStats(t.Context(), day, day+3599)
			require.NoError(t, err)
			require.NotNil(t, before.EstimatedNetProfitCNY)
			assert.InDelta(t, 1.75, *before.EstimatedNetProfitCNY, 0.00001)
			require.NoError(t, late.Commit().Error)
			_, err = RunConsoleRollup(t.Context(), day+3600)
			require.NoError(t, err)
			_, err = RunConsoleRollup(t.Context(), day+3600)
			require.NoError(t, err)
			stats, err := ReadAdminConsoleStats(t.Context(), day, day+3599)
			require.NoError(t, err)
			assert.Equal(t, int64(2), stats.Requests.Success)
			assert.Equal(t, int64(1), stats.Requests.Failed)
			assert.Equal(t, int64(20), stats.Tokens.Total)
			assert.Equal(t, int64(2), stats.Users.Active)
			assert.Equal(t, int64(1), stats.APIKeys.Active)
			require.NotNil(t, stats.Tokens.CacheHitRate)
			assert.Equal(t, 40.0, *stats.Tokens.CacheHitRate)
			assert.EqualValues(t, amount*3/4, stats.NetQuota)
			require.NotNil(t, stats.EstimatedNetProfitCNY)
			assert.InDelta(t, 0, *stats.EstimatedNetProfitCNY, 0.00001)
			byUser, err := readConsoleQuotaDates(LOG_DB, day, day+3600, true)
			require.NoError(t, err)
			require.Len(t, byUser, 2)
			assert.NotEqual(t, byUser[0].UserID, byUser[1].UserID)
			summary, err := GetUserQuotaSummary(1)
			require.NoError(t, err)
			assert.Equal(t, int64(10), summary.TotalTokens)
			usage, err := GetChannelUsageAt([]int{1, 2}, time.Unix(day+3600, 0))
			require.NoError(t, err)
			assert.Equal(t, stats.Tokens.Total, usage[1].DailyTokens)
			assert.EqualValues(t, 20, usage[1].DailyCacheInputTokens)
			assert.EqualValues(t, 8, usage[1].DailyCacheReadTokens)
			assert.InDelta(t, 10.5, usage[1].DailyBaseCostCNY, 0.00001)
			var event UsageEvent
			require.NoError(t, LOG_DB.Where("event_id=?", "charge").First(&event).Error)
			assert.Equal(t, "/v1/chat", event.RequestPath)
			assert.Equal(t, "/chat", event.UpstreamPath)
			assert.Equal(t, "node-a", event.Node)
			require.NoError(t, DB.Create(&[]UsageIncident{
				{EventID: "failed", ChannelID: 1, StartAt: day, EndAt: day + 1, Reason: "write_failed"},
				{EventID: "also-failed", ChannelID: 1, StartAt: day, EndAt: day + 1, Reason: "write_failed"},
			}).Error)
			usage, err = GetChannelUsageAt([]int{1, 2}, time.Unix(day+3600, 0))
			require.NoError(t, err)
			assert.True(t, usage[1].Coverage.DailyPartial)
			assert.False(t, usage[1].DailyUnavailable)
			assert.EqualValues(t, 20, usage[1].DailyTokens)
			assert.Equal(t, day, usage[1].Coverage.DailyFrom)
			assert.Equal(t, day+3600, usage[1].Coverage.Until)
			assert.False(t, usage[2].Coverage.DailyPartial)
			stats, err = ReadAdminConsoleStats(t.Context(), day, day+3599)
			require.NoError(t, err)
			assert.Equal(t, "partial", stats.Coverage.Status)
			assert.Len(t, stats.Coverage.Incidents, 1)
			assert.EqualValues(t, 20, stats.Tokens.Total)
			assert.EqualValues(t, 2, stats.Users.Active)
			assert.EqualValues(t, 2700, stats.Performance.LoadSeconds)
			assert.Nil(t, stats.EstimatedNetProfitCNY)
			require.NotNil(t, stats.Performance.AverageResponseSeconds)
			assert.Equal(t, 3.0, *stats.Performance.AverageResponseSeconds)
		})
	}
}

func TestConsoleOverviewCountModeUsesSuccessfulRequestsWithoutMultiplier(t *testing.T) {
	setupConsoleSources(t, false)
	day := usageTestDay()
	oldRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = oldRate })
	require.NoError(t, DB.Create(&Channel{
		Id:                  1,
		Name:                "metered-image",
		Key:                 "fixture",
		PriceMultiplier:     100,
		PriceMultiplierMode: ChannelPriceMultiplierModeCount,
		PricePerRequestCNY:  0.005,
	}).Error)

	seedUsage(t, Log{EventID: "count-customer", Type: LogTypeConsume, CreatedAt: day + 60, ChannelId: 1, Quota: int(common.QuotaPerUnit)}, UsageCustomer, "", 1)
	seedUsage(t, Log{EventID: "count-probe", Type: LogTypeConsume, CreatedAt: day + 120, ChannelId: 1}, UsageProbe, "", 0)
	seedUsage(t, Log{EventID: "count-failed", Type: LogTypeError, CreatedAt: day + 180, ChannelId: 1}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(t.Context(), day+900)
	require.NoError(t, err)

	stats, err := ReadAdminConsoleStats(t.Context(), day, day+899)
	require.NoError(t, err)
	assert.EqualValues(t, 2, stats.Requests.Success)
	assert.EqualValues(t, 1, stats.Requests.Failed)
	require.NotNil(t, stats.EstimatedNetProfitCNY)
	assert.InDelta(t, 6.99, *stats.EstimatedNetProfitCNY, 0.00001)
}

func TestBillingAdjustmentsDoNotAddUpstreamRequests(t *testing.T) {
	setupConsoleSources(t, false)
	day := usageTestDay()
	oldRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = oldRate })
	channel := Channel{
		Name: "async", Key: "fixture", PriceMultiplier: 0.5,
		PriceMultiplierMode: ChannelPriceMultiplierModeCount, PricePerRequestCNY: 0.005,
	}
	require.NoError(t, DB.Create(&channel).Error)
	quota := int(common.QuotaPerUnit)
	seedUsage(t, Log{EventID: "task:charge:example", Type: LogTypeConsume, CreatedAt: day + 60, ChannelId: channel.Id, Quota: quota}, UsageCustomer, "", 1)
	require.NoError(t, recordUsage(&Log{Type: LogTypeConsume, CreatedAt: day + 120, ChannelId: channel.Id, Quota: quota}, UsageCustomer, "", map[string]any{"violation_fee": true, "group_ratio": 1.0}))
	seedUsage(t, Log{EventID: fmt.Sprintf("task:settle:example:%d:%d", quota, 2*quota), Type: LogTypeConsume, CreatedAt: day + 960, ChannelId: channel.Id, Quota: quota}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(t.Context(), day+1800)
	require.NoError(t, err)

	usage, err := GetChannelUsageAt([]int{channel.Id}, time.Unix(day+1800, 0))
	require.NoError(t, err)
	assert.EqualValues(t, 1, usage[channel.Id].DailyRequests)
	result, err := GetChannelReconciliation(channel.Id, day, day+1800)
	require.NoError(t, err)
	assert.EqualValues(t, 1, result.Summary.Requests)
	assert.Equal(t, 3.0, result.Summary.UserChargeUSD)
	require.NotNil(t, result.Summary.EstimatedCostUSD)
	assert.InDelta(t, 0.005/7, *result.Summary.EstimatedCostUSD, 1e-9)

	stats, err := ReadAdminConsoleStats(t.Context(), day, day+1799)
	require.NoError(t, err)
	assert.EqualValues(t, 1, stats.Requests.Success)
	require.NotNil(t, stats.EstimatedNetProfitCNY)
	assert.InDelta(t, 21-0.005, *stats.EstimatedNetProfitCNY, 1e-9)

	// A settlement-only interval still has a procurement cost in multiplier modes.
	require.NoError(t, DB.Model(&channel).Update("price_multiplier_mode", ChannelPriceMultiplierModeCNY).Error)
	stats, err = ReadAdminConsoleStats(t.Context(), day+900, day+1799)
	require.NoError(t, err)
	assert.Zero(t, stats.Requests.Success)
	require.NotNil(t, stats.EstimatedNetProfitCNY)
	assert.InDelta(t, 3.5, *stats.EstimatedNetProfitCNY, 1e-9)
}

func TestUsageAtomicLogFailure(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE logs ADD CONSTRAINT fail_write CHECK (event_id <> 'failed')").Error)
	err := recordUsage(&Log{EventID: "failed", CreatedAt: usageTestDay(), ChannelId: 5, Quota: 111, Type: LogTypeConsume}, UsageCustomer, "a", nil)
	require.ErrorContains(t, err, "failed")
	var count int64
	require.NoError(t, LOG_DB.Model(&UsageEvent{}).Count(&count).Error)
	assert.Zero(t, count)
	var incident UsageIncident
	require.NoError(t, DB.First(&incident).Error)
	assert.Equal(t, 5, incident.ChannelID)
}

func TestUsageFreshDatabaseLayout(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%t", split), func(t *testing.T) {
			setupUsageDatabases(t, split)
			require.NoError(t, CreateMainSchema(DB))
			require.NoError(t, SeedMainDatabase(DB))
			var group UserGroup
			require.NoError(t, DB.Where("name = ?", DefaultUserGroup).First(&group).Error)
			require.NoError(t, CreateLogSchema(LOG_DB, time.Now()))
			require.True(t, DB.Migrator().HasTable(&UsageIncident{}))
			require.Equal(t, !split, DB.Migrator().HasTable(&Log{}))
			require.False(t, LOG_DB.Migrator().HasColumn(&Log{}, "quota"))
			require.Equal(t, !split, LOG_DB.Migrator().HasTable(&User{}))
			require.True(t, LOG_DB.Migrator().HasIndex(&UsageEvent{}, "idx_usage_span"))
			var tables []string
			require.NoError(t, LOG_DB.Raw("SELECT tablename FROM pg_tables WHERE schemaname=current_schema() AND tablename LIKE 'usage_%' AND tablename <> 'usage_incidents'").Scan(&tables).Error)
			assert.ElementsMatch(t, []string{"usage_events", "usage_progress", "usage_channel_15m", "usage_channel_day", "usage_user_day", "usage_model_day", "usage_flow_15m", "usage_cache_minute", "usage_frequency_15m"}, tables)
			var before, after usageProgress
			require.NoError(t, LOG_DB.First(&before, 1).Error)
			require.Positive(t, before.FromAt)
			require.Error(t, DB.Transaction(CreateMainSchema))
			require.Error(t, LOG_DB.Transaction(func(tx *gorm.DB) error { return CreateLogSchema(tx, time.Now().Add(time.Hour)) }))
			require.NoError(t, LOG_DB.First(&after, 1).Error)
			assert.Equal(t, before, after)
		})
	}
}
