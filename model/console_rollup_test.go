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

// Committed test schemas let two independent writers finish out of order.
func setupConsoleSources(t *testing.T, split bool) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL console tests")
	}
	oldMain, oldLogs := DB, LOG_DB
	mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
	t.Cleanup(func() { DB, LOG_DB = oldMain, oldLogs; common.SetDatabaseTypes(mainType, logType); initCol() })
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
	initCol()
	require.NoError(t, DB.AutoMigrate(&Token{}, &Channel{}, &User{}, &TopUp{}))
	require.NoError(t, LOG_DB.AutoMigrate(&Log{}, &ChannelUsageRollup{}, &LogRollupState{}))
}

func TestConsoleRollupPublicationAndColdRead(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%v", split), func(t *testing.T) {
			setupConsoleSources(t, split)
			t.Setenv("LOG_ROLLUP_ENABLED", "true")
			previous := operation_setting.USDExchangeRate
			operation_setting.USDExchangeRate = 7
			t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
			ctx := t.Context()
			day := localDayStart(time.Now().AddDate(0, 0, -3))
			boundary := nextLocalDay(day)
			require.NoError(t, DB.Create(&User{Username: "signup", CreatedAt: day + 10}).Error)
			require.NoError(t, DB.Create(&Token{UserId: 1, Key: "fixture", Status: common.TokenStatusEnabled}).Error)
			require.NoError(t, DB.Create(&Channel{Id: 1, Name: "metered", Key: "fixture", PriceMultiplier: 0.5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY}).Error)
			require.NoError(t, DB.Create(&TopUp{TradeNo: "one", Status: common.TopUpStatusSuccess, PaymentMethod: "stripe", PaidCents: 1200, CreateTime: day + 2}).Error)
			consume := Log{CreatedAt: day + 30, ChannelId: 1, UserId: 1, TokenId: 1, Type: LogTypeConsume, PromptTokens: 5, CompletionTokens: 2, UseTime: 10, Quota: 500000, Other: "{\"group_ratio\":1,\"quota_currency\":\"USD\"}"}
			require.NoError(t, LOG_DB.Create(&consume).Error)
			require.NoError(t, migrateConsoleLogs(LOG_DB))
			require.NoError(t, migrateConsoleWallet(DB))
			require.NoError(t, runConsoleWallet(ctx, boundary))
			late := LOG_DB.Begin()
			require.NoError(t, late.Error)
			defer late.Rollback()
			require.NoError(t, late.Create(&Log{Type: LogTypeRefund, CreatedAt: day + 1, Quota: 250000}).Error)
			require.NoError(t, LOG_DB.Create(&Log{Type: LogTypeError, CreatedAt: day + 31}).Error)
			result, err := runConsoleLogs(ctx, boundary, 1, 1)
			require.NoError(t, err)
			require.True(t, result.Pending)
			first, err := ReadAdminConsoleStats(ctx, day, boundary-1, true)
			require.NoError(t, err)
			require.Equal(t, "pending", first.Coverage.Status)
			assert.Equal(t, day+30, first.Coverage.BackfillCursor)
			assert.Equal(t, boundary, first.Coverage.BackfillTarget)
			assert.Zero(t, first.Coverage.End)
			assert.Zero(t, first.Requests.Total)
			assert.Nil(t, first.EstimatedNetProfitCNY)
			assert.Equal(t, day, first.Coverage.WalletStart)
			assert.Equal(t, boundary, first.Coverage.WalletEnd)
			assert.EqualValues(t, 12, first.Revenue.Today)
			assert.EqualValues(t, 1, first.Revenue.OrderCount)
			assert.Equal(t, boundary, first.Coverage.AccountsAt)
			assert.EqualValues(t, 1, first.Users.Today)
			assert.EqualValues(t, 1, first.Users.Total)
			assert.EqualValues(t, 1, first.APIKeys.Enabled)
			pending, err := GetAdminConsoleOverviewForRange(day+1, day+1798)
			require.NoError(t, err)
			assert.Zero(t, pending.Coverage.WalletEnd)
			assert.Zero(t, pending.Revenue.OrderCount)
			assert.EqualValues(t, 1, pending.APIKeys.Total)
			require.NoError(t, late.Commit().Error)
			result, err = runConsoleLogs(ctx, boundary, 1, 5)
			require.NoError(t, err)
			require.False(t, result.Pending)
			overview, err := GetAdminConsoleOverviewForRange(day, boundary-1)
			require.NoError(t, err)
			assert.Zero(t, overview.Coverage.BackfillCursor)
			assert.Zero(t, overview.Coverage.BackfillTarget)
			assert.Equal(t, overview.Coverage.End, overview.Coverage.WalletEnd)
			require.NotNil(t, overview.EstimatedNetProfitCNY)
			assert.InDelta(t, 3.5, *overview.EstimatedNetProfitCNY, 1e-8)
			assert.EqualValues(t, 2, overview.Requests.Total)
			assert.EqualValues(t, 1, overview.Requests.Success)
			assert.EqualValues(t, 1, overview.Requests.Failed)
			assert.EqualValues(t, 7, overview.Tokens.Total)
			assert.EqualValues(t, 1, overview.Revenue.OrderCount)
			assert.EqualValues(t, 12, overview.Revenue.Total)
			assert.EqualValues(t, 1, overview.APIKeys.Active)
			assert.EqualValues(t, 10, overview.Performance.TodayResponseP50Seconds)
			result, err = runConsoleLogs(ctx, boundary, 2, 3)
			require.NoError(t, err)
			assert.Equal(t, 1, result.Rows)
			result, err = runConsoleLogs(ctx, boundary, 2, 3)
			require.NoError(t, err)
			assert.Zero(t, result.Rows)
			_, err = RunLogRollup(ctx, time.Second)
			require.NoError(t, err)
			var daily ChannelUsageRollup
			require.NoError(t, LOG_DB.Where("bucket_start=?", day).First(&daily).Error)
			assert.EqualValues(t, 1, daily.RequestCount)
			require.NoError(t, LOG_DB.Exec("ALTER TABLE logs RENAME TO hidden_console_logs").Error)
			require.NoError(t, DB.Exec("ALTER TABLE top_ups RENAME TO hidden_console_orders").Error)
			require.NoError(t, DB.Exec("ALTER TABLE users RENAME TO hidden_console_users").Error)
			require.NoError(t, DB.Exec("ALTER TABLE tokens RENAME TO hidden_console_tokens").Error)
			operation_setting.USDExchangeRate = 8
			require.NoError(t, DB.Model(&Channel{}).Where("id=1").Update("price_multiplier", 0.75).Error)
			overview, err = GetAdminConsoleOverviewForRange(day, boundary-1)
			require.NoError(t, err)
			require.NotNil(t, overview.EstimatedNetProfitCNY)
			assert.InDelta(t, -2, *overview.EstimatedNetProfitCNY, 1e-8)
			assert.EqualValues(t, 1, overview.Users.Total)
			assert.EqualValues(t, 1, overview.Users.Today)
			assert.EqualValues(t, 1, overview.APIKeys.Total)
			assert.EqualValues(t, 1, overview.APIKeys.Enabled)
			assert.EqualValues(t, 2, overview.Requests.Today)
			assert.EqualValues(t, 12, overview.Revenue.Today)
			empty, err := GetAdminConsoleOverviewForRange(day+901, day+3599)
			require.NoError(t, err)
			assert.EqualValues(t, day+1800, empty.Coverage.Start)
			assert.EqualValues(t, 0, empty.Requests.Today)
			assert.Zero(t, empty.Users.Today)
		})
	}
}

func TestConsoleRollupProfitAndLogWriteGap(t *testing.T) {
	setupConsoleSources(t, false)
	t.Setenv("LOG_ROLLUP_ENABLED", "true")
	ctx := t.Context()
	previous := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7
	t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
	day := localDayStart(time.Now().AddDate(0, 0, -2))
	require.NoError(t, migrateConsoleWallet(DB))
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "test", Key: "fixture", PriceMultiplier: 0.5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY}).Error)
	require.NoError(t, DB.Create(&TopUp{TradeNo: "paid", Status: common.TopUpStatusSuccess, PaymentMethod: "stripe", PaidCents: 250, CreateTime: day + 2}).Error)
	const pricing = `{"group_ratio":1,"quota_currency":"USD","usd_exchange_rate":6}`
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Type: LogTypeConsume, CreatedAt: day, ChannelId: 1, TokenName: ChannelProbeTokenName, Quota: 500000, Other: pricing},
		{Type: LogTypeConsume, CreatedAt: day, ChannelId: 1, TokenName: ChannelTestTokenName, Quota: 500000, Other: pricing},
		{Type: LogTypeConsume, CreatedAt: day, ChannelId: 1, TokenId: 7, TokenName: ChannelTestTokenName, Quota: 500000, Other: pricing},
		{Type: LogTypeRefund, CreatedAt: day + 10, Quota: 250000, TokenId: 7},
		{Type: LogTypeConsume, CreatedAt: day + 900, ChannelId: 1, Quota: 20},
	}).Error)
	_, err := RunConsoleRollup(ctx, day+1800)
	require.NoError(t, err)
	stats, err := GetAdminConsoleOverviewForRange(day, day+899)
	require.NoError(t, err)
	require.NotNil(t, stats.EstimatedNetProfitCNY)
	// One billable dollar less half a dollar refunded, minus three upstream calls.
	assert.InDelta(t, 0.5*7-3*0.5*6, *stats.EstimatedNetProfitCNY, 1e-8)
	assert.EqualValues(t, 1500000, stats.Quota.Today)
	stats, err = GetAdminConsoleOverviewForRange(day, day+1799)
	require.NoError(t, err)
	assert.Nil(t, stats.EstimatedNetProfitCNY)
	assert.NotEmpty(t, stats.ProfitUnavailableReason)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE logs ADD CONSTRAINT reject_failure_fixture CHECK (user_id <> 1234)").Error)
	require.Error(t, createLog(&Log{Type: LogTypeError, CreatedAt: day + 100, UserId: 1234}))
	stats, err = GetAdminConsoleOverviewForRange(day, day+899)
	require.NoError(t, err)
	assert.Equal(t, "missing", stats.Coverage.Status)
	assert.Zero(t, stats.Coverage.End)
	assert.Nil(t, stats.EstimatedNetProfitCNY)
	assert.Equal(t, day, stats.Coverage.WalletStart)
	assert.Equal(t, day+900, stats.Coverage.WalletEnd)
	assert.EqualValues(t, 1, stats.Revenue.OrderCount)
	assert.Equal(t, 2.5, stats.Revenue.Today)
}

func TestConsoleRollupInterruptedCapture(t *testing.T) {
	setupConsoleSources(t, true)
	ctx := t.Context()
	boundary := localDayStart(time.Now())
	require.NoError(t, migrateConsoleWallet(DB))
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	_, err := RunConsoleRollup(ctx, boundary)
	require.NoError(t, err)
	// A normal process restart must preserve the marker and published state.
	require.NoError(t, DB.AutoMigrate(&TopUp{}))
	require.NoError(t, migrateConsoleWallet(DB))
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	_, err = RunConsoleRollup(ctx, boundary+900)
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Exec("ALTER TABLE logs ALTER COLUMN rollup_xid DROP DEFAULT").Error)
	require.NoError(t, DB.Exec("ALTER TABLE top_ups ALTER COLUMN rollup_xid DROP DEFAULT").Error)
	require.NoError(t, LOG_DB.Create(&Log{Type: LogTypeError, CreatedAt: boundary + 1}).Error)
	require.NoError(t, DB.Create(&TopUp{TradeNo: "unmarked", Status: common.TopUpStatusSuccess, PaidCents: 15, CreateTime: boundary + 1}).Error)
	_, err = RunConsoleRollup(ctx, boundary+1800)
	require.ErrorContains(t, err, "采集标记异常")
	require.NoError(t, migrateConsoleWallet(DB))
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	_, err = RunConsoleRollup(ctx, boundary+1800)
	require.ErrorContains(t, err, "采集中断")
	stats, err := GetAdminConsoleOverviewForRange(boundary, boundary+1799)
	require.NoError(t, err)
	assert.Equal(t, boundary+900, stats.Coverage.End)
	assert.True(t, stats.Coverage.Correcting)
	_, err = DeleteOldLogBatch(ctx, boundary+1800, 10)
	require.ErrorContains(t, err, "采集中断")
}

func TestConsoleRollupCleanupStopsAtUnpublishedRows(t *testing.T) {
	setupConsoleSources(t, false)
	t.Setenv("LOG_ROLLUP_ENABLED", "true")
	ctx := t.Context()
	day := localDayStart(time.Now().AddDate(0, 0, -3))
	cutoff := nextLocalDay(day)
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	require.NoError(t, LOG_DB.Create(&LogRollupState{ID: 1, ReadyBefore: cutoff}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{{CreatedAt: day + 10, Type: LogTypeError}, {CreatedAt: day + 11, Type: LogTypeError}, {CreatedAt: day + 12, Type: LogTypeError}, {CreatedAt: cutoff + 1, Type: LogTypeError}}).Error)
	_, err := runConsoleLogs(ctx, cutoff, 3, 4)
	require.NoError(t, err)
	n, err := DeleteOldLogBatch(ctx, cutoff+100, 2)
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
	require.NoError(t, LOG_DB.Create(&Log{CreatedAt: day + 1, Type: LogTypeError}).Error)
	n, err = DeleteOldLogBatch(ctx, cutoff+100, 2)
	require.ErrorContains(t, err, "未发布")
	assert.Zero(t, n)
	_, err = runConsoleLogs(ctx, cutoff, 2, 4)
	require.NoError(t, err)
	n, err = DeleteOldLogBatch(ctx, cutoff+100, 2)
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
	n, err = DeleteOldLogBatch(ctx, cutoff+100, 2)
	require.ErrorContains(t, err, "渠道日统计")
	assert.Zero(t, n)
	var remaining []Log
	require.NoError(t, LOG_DB.Find(&remaining).Error)
	require.Len(t, remaining, 1)
	assert.Equal(t, cutoff+1, remaining[0].CreatedAt)
}
