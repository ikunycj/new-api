package model

import (
	"errors"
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

func TestPrepareDatabaseStartupPostgres(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%t", split), func(t *testing.T) {
			setupUsageDatabases(t, split)
			seed := func(tx *gorm.DB) error {
				return tx.Create(&AuthzRole{Key: "admin", Name: "Admin", Enabled: true}).Error
			}
			require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaVerify, seed), "先启动主节点")
			assert.False(t, DB.Migrator().HasTable(&UserGroup{}))
			assert.False(t, LOG_DB.Migrator().HasTable(&Log{}))

			// Two processes may reach the same empty installation together.
			results := make(chan error, 2)
			for range 2 {
				go func() { results <- PrepareDatabase(DB, LOG_DB, SchemaMigrate, seed) }()
			}
			first, second := <-results, <-results
			require.NoError(t, first)
			require.NoError(t, second)
			require.NoError(t, PrepareDatabase(DB, LOG_DB, SchemaVerify, seed))
			require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaCreate, seed), "仅适用于空库")
			var users, pricing []string
			require.NoError(t, DB.Model(&UserGroup{}).Pluck("name", &users).Error)
			assert.Equal(t, []string{DefaultUserGroup}, users)
			require.NoError(t, DB.Model(&PricingGroup{}).Order("id").Pluck("name", &pricing).Error)
			assert.Equal(t, []string{"default", "vip", "svip"}, pricing)
			var before, after usageProgress
			require.NoError(t, LOG_DB.First(&before, 1).Error)
			assert.Positive(t, before.FromAt)
			assert.Equal(t, before.FromAt, before.DetailFrom)
			assert.Equal(t, before.FromAt, before.UntilAt)

			// Even an owner connection must not apply DDL in slave mode.
			require.NoError(t, DB.Model(&AuthzRole{}).Where("key = ?", "admin").Update("enabled", false).Error)
			require.NoError(t, DB.Exec("ALTER TABLE subscription_orders DROP COLUMN payment_currency").Error)
			require.NoError(t, LOG_DB.Exec("DROP INDEX idx_logs_event_id").Error)
			require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaVerify, seed), "payment_currency")
			assert.False(t, DB.Migrator().HasColumn(&SubscriptionOrder{}, "payment_currency"))
			assert.False(t, LOG_DB.Migrator().HasIndex(&Log{}, "idx_logs_event_id"))
			require.NoError(t, PrepareDatabase(DB, LOG_DB, SchemaMigrate, seed))
			require.NoError(t, PrepareDatabase(DB, LOG_DB, SchemaVerify, seed))
			var role AuthzRole
			require.NoError(t, DB.Where("key = ?", "admin").First(&role).Error)
			assert.False(t, role.Enabled)
			require.NoError(t, LOG_DB.First(&after, 1).Error)
			assert.Equal(t, before, after)
		})
	}
}

func TestPrepareDatabaseRejectsPartialInstallationPostgres(t *testing.T) {
	setupUsageDatabases(t, true)
	seed := func(*gorm.DB) error { return errors.New("role seed failed") }
	require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaMigrate, seed), "role seed failed")
	assert.False(t, DB.Migrator().HasTable(&PricingGroup{}))
	assert.False(t, LOG_DB.Migrator().HasTable(&usageProgress{}))
	require.NoError(t, CreateMainSchema(DB))
	require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaMigrate, seed), "只有一方为空")
	assert.False(t, LOG_DB.Migrator().HasTable(&usageProgress{}))
}

func TestPrepareDatabasePreservesLegacyLogStorePostgres(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%t", split), func(t *testing.T) {
			setupUsageDatabases(t, split)
			require.NoError(t, CreateMainSchema(DB))
			require.NoError(t, LOG_DB.Exec("CREATE TABLE usage_events (event_id text PRIMARY KEY)").Error)
			require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaVerify, nil), "db-usage-migrate")
			require.NoError(t, DB.Exec("ALTER TABLE subscription_orders DROP COLUMN payment_currency").Error)
			require.ErrorContains(t, PrepareDatabase(DB, LOG_DB, SchemaMigrate, nil), "db-usage-migrate")
			assert.False(t, DB.Migrator().HasColumn(&SubscriptionOrder{}, "payment_currency"))
			assert.True(t, LOG_DB.Migrator().HasTable("usage_events"))
			assert.False(t, LOG_DB.Migrator().HasTable(&usageProgress{}))
		})
	}
}

func TestMigrateMainSchemaRequiresPricingDataCutover(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{})

	err := MigrateMainSchema(DB)
	require.ErrorContains(t, err, "定价分组数据切换")
	assert.False(t, DB.Migrator().HasTable(&Channel{}))
}

func TestMigrateSchemaWithRestrictedRuntimeRole(t *testing.T) {
	setupUsageDatabases(t, false)
	var superuser bool
	require.NoError(t, DB.Raw("SELECT rolsuper FROM pg_roles WHERE rolname = current_user").Scan(&superuser).Error)
	if !superuser {
		t.Skip("creating an isolated runtime role requires a privileged PostgreSQL test account")
	}
	tx := DB.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
	require.NoError(t, CreateMainSchema(tx))
	require.NoError(t, CreateLogSchema(tx, time.Now()))
	var schema string
	require.NoError(t, tx.Raw("SELECT current_schema()").Scan(&schema).Error)
	role := fmt.Sprintf("runtime_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE ROLE "+role).Error)
	require.NoError(t, tx.Exec("GRANT USAGE ON SCHEMA "+schema+" TO "+role).Error)
	require.NoError(t, tx.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA "+schema+" TO "+role).Error)
	require.NoError(t, tx.Exec("GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA "+schema+" TO "+role).Error)
	require.NoError(t, tx.Exec("SET LOCAL ROLE "+role).Error)
	require.NoError(t, MigrateMainSchema(tx))
	require.NoError(t, MigrateLogSchema(tx))
	require.NoError(t, tx.SavePoint("before_missing_progress").Error)
	require.NoError(t, tx.Delete(&usageProgress{}, 1).Error)
	require.ErrorContains(t, MigrateLogSchema(tx), "usage_progress")
	require.NoError(t, tx.RollbackTo("before_missing_progress").Error)

	require.NoError(t, tx.Exec("RESET ROLE").Error)
	require.NoError(t, tx.Exec("ALTER TABLE usage_5m DROP CONSTRAINT usage_5m_pkey").Error)
	require.NoError(t, tx.Exec("SET LOCAL ROLE "+role).Error)
	require.ErrorContains(t, MigrateLogSchema(tx), "usage_5m 主键不匹配")

	require.NoError(t, tx.Exec("RESET ROLE").Error)
	require.NoError(t, tx.Exec("ALTER TABLE usage_5m ADD PRIMARY KEY (bucket_start,user_id,token_id,model_name,use_group,channel_id,node_name)").Error)
	require.NoError(t, tx.Exec("ALTER TABLE subscription_orders DROP COLUMN payment_currency").Error)
	require.NoError(t, tx.Exec("DROP INDEX idx_logs_event_id").Error)
	require.NoError(t, tx.Exec("SET LOCAL ROLE "+role).Error)
	require.ErrorContains(t, MigrateMainSchema(tx), "subscription_orders.payment_currency")
	require.ErrorContains(t, MigrateLogSchema(tx), "logs.idx_logs_event_id")
}

func TestMigrateMainSchemaPricingGroupTagColorsPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, CreateMainSchema(DB))
	require.NoError(t, seedPricingGroups(DB))
	require.NoError(t, DB.Exec(`ALTER TABLE pricing_group_tags
		DROP CONSTRAINT chk_pricing_group_tags_color_format,
		ADD CONSTRAINT chk_pricing_group_tags_color CHECK (color IN ('violet','blue','ochre','slate'))`).Error)
	tag := PricingGroupTag{Name: "低延迟", Color: "blue"}
	require.NoError(t, DB.Create(&tag).Error)
	require.NoError(t, DB.Create(&PricingGroupTagBinding{PricingGroupID: 1, TagID: tag.ID}).Error)

	require.NoError(t, MigrateMainSchema(DB))
	require.NoError(t, MigrateMainSchema(DB))
	groups, err := loadPricingGroupConfiguration(DB)
	require.NoError(t, err)
	require.Len(t, groups.GroupTags["1"], 1)
	assert.Equal(t, "blue", groups.GroupTags["1"][0].Color)
	require.NoError(t, DB.Model(&tag).Update("color", "#12ABF0").Error)
	assert.ErrorContains(t, DB.Model(&tag).Update("color", "#BAD").Error, "chk_pricing_group_tags_color_format")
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
	require.NoError(t, db.Migrator().DropTable(&PricingGroupTagBinding{}, &PricingGroupTag{}))
	require.NoError(t, db.Exec("ALTER TABLE pricing_groups DROP COLUMN logo_type, DROP COLUMN show_default_iq_test, DROP COLUMN default_iq_test_id").Error)
	require.NoError(t, db.Exec("DROP INDEX IF EXISTS idx_group_iq_latest").Error)
	require.NoError(t, db.Exec("ALTER TABLE channel_iq_test_runs DROP COLUMN monitor_id, DROP COLUMN pricing_group_id").Error)

	require.NoError(t, MigrateMainSchema(db))
	require.NoError(t, MigrateMainSchema(db))
	assert.True(t, db.Migrator().HasColumn(&ChannelIQTestRun{}, "monitor_id"))
	assert.True(t, db.Migrator().HasColumn(&ChannelIQTestRun{}, "pricing_group_id"))
	assert.True(t, db.Migrator().HasIndex(&ChannelIQTestRun{}, "idx_group_iq_latest"))
	groups, err := loadPricingGroupConfiguration(db)
	require.NoError(t, err)
	assert.Empty(t, groups.Tags)
	assert.Empty(t, groups.GroupTags)
	assert.Equal(t, map[string]int{"1": 58, "2": 58, "3": 58}, groups.GroupLogoTypes)
	for _, entry := range pricingGroupCatalog(groups).Groups {
		assert.False(t, entry.ShowDefaultIQTest)
		assert.Nil(t, entry.DefaultIQTestID)
	}
}

func TestRemoveChannelRouteWeightPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, CreateMainSchema(DB))
	require.False(t, DB.Migrator().HasColumn(&BillingGroupChannel{}, "weight"))
	require.NoError(t, DB.Exec(`ALTER TABLE billing_group_channels ADD COLUMN weight bigint;
		INSERT INTO channels (id, "key", force_priority) VALUES
		(1, 'test', false), (2, 'test', true), (3, 'test', false), (4, 'test', true);
		INSERT INTO billing_group_channels (billing_group_route_id,channel_id,enabled,weight)
		VALUES (1,1,true,0), (1,2,true,0), (1,3,true,10), (1,4,false,0), (2,1,true,1)`).Error)
	require.ErrorContains(t, MigrateMainSchema(DB), "remove-channel-route-weight.sql")
	sql, err := os.ReadFile("../scripts/remove-channel-route-weight.sql")
	require.NoError(t, err)
	require.NoError(t, DB.Exec(string(sql)).Error)
	require.NoError(t, MigrateMainSchema(DB))
	assert.False(t, DB.Migrator().HasColumn(&BillingGroupChannel{}, "weight"))
	var enabled []bool
	require.NoError(t, DB.Model(&BillingGroupChannel{}).Order("billing_group_route_id, channel_id").Pluck("enabled", &enabled).Error)
	assert.Equal(t, []bool{false, true, true, false, true}, enabled)
}

func TestSubscriptionSingleGroupMigrationPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, CreateMainSchema(DB))
	require.NoError(t, DB.Create(&[]PricingGroup{
		{Id: 4, Name: "first", GroupType: "subscription", Enabled: false},
		{Id: 5, Name: "second", GroupType: "subscription", Enabled: true},
		{Id: 16, Name: "extra", GroupType: "subscription", Enabled: true},
	}).Error)
	limits := SubscriptionQuotaLimits{{Scope: "group", Target: "4", Quota5h: 30, Used5h: 10}, {Scope: "group", Target: "16", Quota7d: 20}, {Scope: "model", Target: "model-a", Quota7d: 50, Used7d: 12}}
	plans := []SubscriptionPlan{{Id: 1, Title: "Existing", Quota5h: 50, Quota7d: 300, Enabled: true, QuotaLimits: limits}, {Id: 2, Title: "Single"}, {Id: 3, Title: "Unbound"}}
	require.NoError(t, DB.Create(&plans).Error)
	require.NoError(t, DB.Exec(`ALTER TABLE subscription_plans DROP COLUMN pricing_group_id;
		CREATE TABLE subscription_plan_groups (pricing_group_id bigint PRIMARY KEY,plan_id bigint NOT NULL);
		INSERT INTO subscription_plan_groups VALUES (4,1),(16,1),(5,2);`).Error)
	require.NoError(t, DB.Create(&UserSubscription{UserId: 7, PlanId: 1, Status: "active", StartTime: 1, EndTime: 4102444800, AmountUsed: 150, Quota5h: 50, Quota7d: 300, Used5h: 10, Used7d: 30, QuotaLimits: limits}).Error)
	require.ErrorContains(t, MigrateMainSchema(DB), "migrate-subscription-single-group.sql")
	sql, err := os.ReadFile("../scripts/migrate-subscription-single-group.sql")
	require.NoError(t, err)
	conn, err := DB.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	require.ErrorContains(t, DB.Exec(string(sql)).Error, "explicit")
	require.NoError(t, DB.Exec("ROLLBACK").Error)
	require.True(t, DB.Migrator().HasTable("subscription_plan_groups"))
	require.NoError(t, DB.Exec(`SET migration.subscription_groups = '{"1":4}' `).Error)
	require.NoError(t, DB.Exec(string(sql)).Error)
	require.False(t, DB.Migrator().HasTable("subscription_plan_groups"))
	ids, err := GetUserSubscriptionGroupIDs(7)
	require.NoError(t, err)
	assert.Equal(t, map[int]bool{4: true}, ids)
	admin, err := ListSubscriptionPlans(false)
	require.NoError(t, err)
	require.Len(t, admin, 3)
	assert.Zero(t, admin[0].PricingGroupId)
	assert.Equal(t, 5, admin[1].PricingGroupId)
	assert.Equal(t, 4, admin[2].PricingGroupId)
	assert.EqualValues(t, 30, admin[2].Quota5h)
	assert.EqualValues(t, 300, admin[2].Quota7d)
	assert.Equal(t, limits[2:], admin[2].QuotaLimits)
	var sub UserSubscription
	require.NoError(t, DB.First(&sub).Error)
	assert.EqualValues(t, 150, sub.AmountUsed)
	assert.EqualValues(t, 10, sub.Used5h)
	assert.EqualValues(t, 30, sub.Used7d)
	assert.EqualValues(t, 30, sub.Quota5h)
	assert.EqualValues(t, 300, sub.Quota7d)
	assert.Equal(t, limits[2:], sub.QuotaLimits)
	require.ErrorContains(t, DB.Create(&SubscriptionPlan{Id: 10, Title: "Duplicate", PricingGroupId: 4}).Error, "idx_subscription_plans_pricing_group_id")
}

func TestSubscriptionPriceQuotaMigrationPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, CreateMainSchema(DB))
	require.True(t, DB.Migrator().HasColumn(&SubscriptionPlan{}, "price_quota"))
	require.NoError(t, DB.Exec(`ALTER TABLE subscription_plans DROP COLUMN price_quota,
		ADD COLUMN price_amount decimal(10,6) NOT NULL DEFAULT 0,
		ADD COLUMN currency varchar(8) NOT NULL DEFAULT 'USD';
		INSERT INTO subscription_plans (title, price_amount, currency) VALUES
		('Free', 0, 'USD'), ('Fractional', 0.000001, 'USD'),
		('Standard', 19.99, 'USD'), ('Maximum', 9999, 'USD'), ('Invalid', 1, 'CNY')`).Error)
	require.ErrorContains(t, MigrateMainSchema(DB), "migrate-subscription-price-quota.sql")
	sql, err := os.ReadFile("../scripts/migrate-subscription-price-quota.sql")
	require.NoError(t, err)
	conn, err := DB.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	require.ErrorContains(t, DB.Exec(string(sql)).Error, "USD")
	require.NoError(t, DB.Exec("ROLLBACK").Error)
	require.NoError(t, DB.Exec("UPDATE subscription_plans SET currency = 'USD', price_amount = -1 WHERE title = 'Invalid'").Error)
	require.ErrorContains(t, DB.Exec(string(sql)).Error, "between 0 and 9999")
	require.NoError(t, DB.Exec("ROLLBACK").Error)
	require.NoError(t, DB.Exec("UPDATE subscription_plans SET price_amount = 1.000001 WHERE title = 'Invalid'").Error)
	require.NoError(t, DB.Exec(string(sql)).Error)
	require.NoError(t, MigrateMainSchema(DB))
	assert.False(t, DB.Migrator().HasColumn(&SubscriptionPlan{}, "price_amount"))
	assert.False(t, DB.Migrator().HasColumn(&SubscriptionPlan{}, "currency"))
	var prices []int64
	require.NoError(t, DB.Model(&SubscriptionPlan{}).Order("id").Pluck("price_quota", &prices).Error)
	assert.Equal(t, []int64{0, 1, 9_995_000, 4_999_500_000, 500_001}, prices)
}

func TestMigrateLogSchemaRequiresValidProgress(t *testing.T) {
	setupUsageDatabases(t, true)
	day := usageTestDay()
	require.NoError(t, CreateLogSchema(LOG_DB, time.Unix(day, 0)))
	// A fresh installation has no published interval and no snapshot yet.
	require.NoError(t, MigrateLogSchema(LOG_DB))
	var initial usageProgress
	require.NoError(t, LOG_DB.First(&initial, 1).Error)
	assert.Empty(t, initial.Snapshot)
	assert.Equal(t, day, initial.UntilAt)

	for _, test := range []struct {
		name    string
		changes map[string]any
	}{
		{"published without snapshot", map[string]any{"until_at": day + 300}},
		{"malformed snapshot", map[string]any{"until_at": day + 300, "snapshot": "invalid"}},
		{"detail before collection", map[string]any{"detail_from": day - 1}},
		{"detail after publication", map[string]any{"detail_from": day + 1}},
		{"misaligned bucket", map[string]any{"from_at": day + 1, "until_at": day + 1, "detail_from": day + 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx := LOG_DB.Begin()
			require.NoError(t, tx.Error)
			t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
			require.NoError(t, tx.Model(&usageProgress{ID: 1}).Updates(test.changes).Error)
			var before, after usageProgress
			require.NoError(t, tx.First(&before, 1).Error)
			require.ErrorContains(t, MigrateLogSchema(tx), "usage_progress")
			require.NoError(t, tx.First(&after, 1).Error)
			assert.Equal(t, before, after)
		})
	}
	require.NoError(t, LOG_DB.Delete(&usageProgress{}, 1).Error)
	require.ErrorContains(t, MigrateLogSchema(LOG_DB), "usage_progress")
	var rows int64
	require.NoError(t, LOG_DB.Model(&usageProgress{}).Count(&rows).Error)
	assert.Zero(t, rows)
}

func TestMigrateLogSchemaRequiresCompleteTablesWithoutResettingProgress(t *testing.T) {
	setupConsoleSources(t, true)
	seedUsage(t, Log{Type: LogTypeConsume, UserId: 1, CreatedAt: usageTestDay() + 1}, UsageCustomer, "", 1)
	_, err := RunConsoleRollup(t.Context(), usageTestDay()+300)
	require.NoError(t, err)
	var before usageProgress
	require.NoError(t, LOG_DB.First(&before, 1).Error)
	require.NoError(t, MigrateLogSchema(LOG_DB))
	require.NoError(t, MigrateLogSchema(LOG_DB))
	require.NoError(t, LOG_DB.Migrator().DropTable(&usage1d{}))
	require.Error(t, MigrateLogSchema(LOG_DB))
	assert.False(t, LOG_DB.Migrator().HasTable(&usage1d{}))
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
