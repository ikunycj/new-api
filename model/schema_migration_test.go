package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestMigrateMainSchemaRequiresPricingDataCutover(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{})

	err := MigrateMainSchema(DB)
	require.ErrorContains(t, err, "定价分组数据切换")
	assert.False(t, DB.Migrator().HasTable(&Channel{}))
}

func TestMigrateMainSchemaRestoresGroupIQOwnership(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL schema migration tests")
	}

	config, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("schema_migration_%d", time.Now().UnixNano())
	config.RuntimeParams["search_path"] = schema
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool := stdlib.OpenDB(*config)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{PrepareStmt: true})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE SCHEMA "`+schema+`"`).Error)
	t.Cleanup(func() { assert.NoError(t, db.Exec(`DROP SCHEMA "`+schema+`" CASCADE`).Error) })

	require.NoError(t, CreateMainSchema(db))
	require.NoError(t, seedPricingGroups(db))
	require.NoError(t, db.Exec("ALTER TABLE pricing_groups DROP COLUMN logo_type").Error)
	require.NoError(t, db.Exec("DROP INDEX IF EXISTS idx_group_iq_latest").Error)
	require.NoError(t, db.Exec("ALTER TABLE channel_iq_test_runs DROP COLUMN monitor_id").Error)

	require.NoError(t, MigrateMainSchema(db))
	require.NoError(t, MigrateMainSchema(db))
	assert.True(t, db.Migrator().HasColumn(&ChannelIQTestRun{}, "monitor_id"))
	assert.True(t, db.Migrator().HasIndex(&ChannelIQTestRun{}, "idx_group_iq_latest"))
	groups, err := loadPricingGroupConfiguration(db)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"1": 58, "2": 58, "3": 58}, groups.GroupLogoTypes)
}

func TestMigrateLogSchemaAddsProjectionTablesWithoutResettingProgress(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Log{}, &UsageEvent{}, &usageProgress{})
	before := usageProgress{ID: 1, FromAt: 100, UntilAt: 200, Snapshot: "current", Revision: 3, PublishedAt: 250}
	require.NoError(t, LOG_DB.Create(&before).Error)

	require.NoError(t, MigrateLogSchema(LOG_DB))
	require.NoError(t, MigrateLogSchema(LOG_DB))
	for _, table := range []string{
		"usage_channel_15m", "usage_channel_day", "usage_flow_15m", "usage_user_day",
		"usage_model_day", "usage_cache_minute", "usage_frequency_15m",
	} {
		assert.True(t, LOG_DB.Migrator().HasTable(table), "expected %s", table)
	}
	assert.True(t, LOG_DB.Migrator().HasIndex(&UsageEvent{}, "idx_usage_span"))
	var after usageProgress
	require.NoError(t, LOG_DB.First(&after, before.ID).Error)
	assert.Equal(t, before, after)
}

func TestRemoveChannelMonitorVisiblePostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, CreateMainSchema(DB))
	require.False(t, DB.Migrator().HasColumn(&ChannelMonitor{}, "visible"))
	require.NoError(t, DB.Exec(`ALTER TABLE channel_monitors ADD COLUMN visible boolean NOT NULL;
	INSERT INTO channel_monitors (pricing_group_id,test_model,interval_seconds,timeout_seconds,enabled,visible)
	VALUES (1,'enabled',60,15,true,false),(2,'disabled',60,15,false,true)`).Error)
	require.ErrorContains(t, MigrateMainSchema(DB), "remove-channel-monitor-visible.sql")
	sql, err := os.ReadFile("../scripts/remove-channel-monitor-visible.sql")
	require.NoError(t, err)
	require.NoError(t, DB.Exec(string(sql)).Error)
	require.NoError(t, MigrateMainSchema(DB))
	assert.False(t, DB.Migrator().HasColumn(&ChannelMonitor{}, "visible"))
	list, err := ListChannelMonitors(true)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "enabled", list[0].TestModel)
}
