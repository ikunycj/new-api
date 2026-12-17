package model

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Compare an upgraded database with the normal first-install path, using two
// isolated PostgreSQL schemas. The migration owns its transaction.
func TestPricingGroupMigrationPostgres(t *testing.T) {
	setupUsageDatabases(t, true)
	require.NoError(t, CreateMainSchema(DB))
	require.NoError(t, SeedMainDatabase(DB))
	fresh, err := loadPricingGroupConfiguration(DB)
	require.NoError(t, err)
	assert.Equal(t, []string{"default", "vip", "svip"}, fresh.GroupOrder)
	assert.Equal(t, map[string]int{"default": 58, "vip": 58, "svip": 58}, fresh.GroupLogoTypes)

	upgrade := LOG_DB
	require.NoError(t, upgrade.Exec(`
		CREATE TABLE options ("key" text PRIMARY KEY, value text);
		CREATE TABLE subscription_plans (id bigint PRIMARY KEY, enabled boolean DEFAULT true, allow_wallet_overflow boolean);
		CREATE TABLE user_subscriptions (id bigint PRIMARY KEY, amount_used bigint, allow_wallet_overflow boolean);
		CREATE TABLE subscription_pre_consume_records (id bigint PRIMARY KEY);
		CREATE TABLE midjourneys (id bigint PRIMARY KEY);
		INSERT INTO subscription_plans VALUES (1, true, true);
		INSERT INTO user_subscriptions VALUES (1, 12345, true);
	`).Error)
	require.NoError(t, upgrade.Create(&[]Option{
		{Key: "GroupRatio", Value: `{"gold":0.3,"legacy":1.2,"free":0}`},
		{Key: "PricingGroupEnabled", Value: `{"gold":true,"legacy":false,"free":true}`},
		{Key: "PricingGroupOrder", Value: `["removed","legacy","gold"]`},
		{Key: "PricingGroupDisplayName", Value: `{"gold":"黄金"}`},
		{Key: "PricingGroupLogoType", Value: `{"gold":14,"legacy":0}`},
		{Key: "PricingGroupRemark", Value: `{"legacy":"旧版本"}`},
		{Key: "PricingGroupRetryPolicy", Value: `{"gold":{"mode":"fixed","retry_times":3},"legacy":{"mode":"active_channels","retry_times":8},"free":{"mode":"follow_channels"}}`},
		{Key: "PricingGroupRoutingStrategy", Value: `{"strategies":{"a":{"name":"优选","price_weight":150,"availability_weight":2,"load_weight":3},"unused":{"name":"未绑定","price_weight":0,"availability_weight":1,"load_weight":0}},"group_bindings":{"gold":"a","legacy":"a","free":"a"}}`},
		{Key: "PricingGroupModelAllowlist", Value: `{"gold":["a","b"],"removed":["stale"]}`},
		{Key: "SystemName", Value: "existing"},
	}).Error)
	sql, err := os.ReadFile("../scripts/migrate-pricing-groups.sql")
	require.NoError(t, err)
	require.NoError(t, upgrade.Exec(string(sql)).Error)

	const columns = `SELECT table_name || '.' || column_name || ':' || data_type || ':' || is_nullable
		FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name IN ('pricing_groups','pricing_group_strategies') ORDER BY table_name, column_name`
	var before, after []string
	require.NoError(t, DB.Raw(columns).Scan(&before).Error)
	require.NoError(t, upgrade.Raw(columns).Scan(&after).Error)
	require.NotEmpty(t, before)
	assert.Equal(t, before, after)
	cfg, err := loadPricingGroupConfiguration(upgrade)
	require.NoError(t, err)
	assert.Equal(t, []string{"legacy", "gold", "free"}, cfg.GroupOrder)
	assert.Equal(t, map[string]int{"legacy": 58, "gold": 14, "free": 58}, cfg.GroupLogoTypes)
	assert.Equal(t, map[string]float64{"gold": 0.3, "legacy": 1.2, "free": 0}, cfg.GroupRatios)
	assert.Equal(t, map[string]bool{"gold": true, "legacy": false, "free": true}, cfg.GroupEnabled)
	assert.Equal(t, map[string]string{"gold": "normal", "legacy": "normal", "free": "normal"}, cfg.GroupTypes)
	assert.Equal(t, "黄金", cfg.GroupDisplayNames["gold"])
	assert.Equal(t, "旧版本", cfg.GroupRemarks["legacy"])
	assert.Equal(t, 3, cfg.RetryPolicies["gold"].RetryTimes)
	assert.Equal(t, ratio_setting.PricingGroupRetryPolicy{Mode: ratio_setting.PricingGroupRetryModeFollowChannels}, cfg.RetryPolicies["legacy"])
	assert.Equal(t, map[string][]string{"gold": {"a", "b"}}, cfg.GroupModelAllowlist)
	assert.Equal(t, 150.0, cfg.RoutingStrategies["a"].PriceWeight)
	assert.Contains(t, cfg.RoutingStrategies, "unused")
	var options []Option
	require.NoError(t, upgrade.Find(&options).Error)
	assert.Equal(t, []Option{{Key: "SystemName", Value: "existing"}}, options)
	var amount int64
	require.NoError(t, upgrade.Table("user_subscriptions").Select("amount_used").Scan(&amount).Error)
	assert.EqualValues(t, 12345, amount)
}
