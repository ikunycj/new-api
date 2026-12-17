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
	assert.Equal(t, map[string]int{"default": 58, "vip": 58, "svip": 58}, groups.GroupLogoTypes)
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
