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
	assert.Equal(t, []string{"1", "2", "3"}, fresh.GroupOrder)
	assert.Equal(t, map[string]int{"1": 58, "2": 58, "3": 58}, fresh.GroupLogoTypes)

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

	require.NoError(t, upgrade.Exec(`
        CREATE TABLE channels (id bigint PRIMARY KEY, "group" text);
        CREATE TABLE tokens (id bigint PRIMARY KEY, "group" text,group_candidates text);
        CREATE TABLE abilities ("group" text,model text,channel_id bigint, PRIMARY KEY ("group",model,channel_id));
        CREATE TABLE billing_group_routes (id bigint PRIMARY KEY,billing_group text);
        CREATE TABLE channel_monitors (id bigint PRIMARY KEY,pricing_group text);
        INSERT INTO channels VALUES (1,'gold,legacy,old');
        INSERT INTO abilities VALUES ('gold','m',1);
        INSERT INTO tokens VALUES (1,'auto','["legacy","gold","old"]'),(2,'gold',NULL);
        INSERT INTO billing_group_routes VALUES (1,'gold');
        INSERT INTO channel_monitors VALUES (1,'legacy');
    `).Error)
	cutover, err := os.ReadFile("../scripts/migrate-pricing-group-identities.sql")
	require.NoError(t, err)
	require.NoError(t, upgrade.Exec(string(cutover)).Error)
	require.NoError(t, upgrade.Create(&[]Option{
		{Key: "UserGroupPricingGroups", Value: `{"default":["*"],"vip":["old","gold"]}`},
		{Key: "DefaultAPITokenGroup", Value: `["legacy","gold","old"]`},
	}).Error)
	selectors, err := os.ReadFile("../scripts/migrate-pricing-group-selectors.sql")
	require.NoError(t, err)
	require.NoError(t, upgrade.Exec(string(selectors)).Error)
	require.NoError(t, upgrade.AutoMigrate(&PricingGroup{}, &PricingGroupTag{}, &PricingGroupTagBinding{}))
	var codes []string
	require.NoError(t, upgrade.Raw(`SELECT p.name FROM tokens t CROSS JOIN LATERAL jsonb_array_elements_text(t.pricing_group_candidates::jsonb) WITH ORDINALITY v(id,ord) JOIN pricing_groups p ON p.id=v.id::bigint WHERE t.id=1 ORDER BY ord`).Scan(&codes).Error)
	assert.Equal(t, []string{"legacy", "黄金", "old"}, codes)
	var references int64
	require.NoError(t, upgrade.Raw(`SELECT count(*) FROM tokens t JOIN abilities a USING(pricing_group_id) JOIN channel_pricing_groups c USING(pricing_group_id) JOIN billing_group_routes r USING(pricing_group_id) WHERE t.id=2`).Scan(&references).Error)
	assert.EqualValues(t, 1, references)
	const columns = `SELECT table_name || '.' || column_name || ':' || data_type || ':' || is_nullable
		FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name IN ('pricing_groups','pricing_group_strategies','pricing_group_tags','pricing_group_tag_bindings') ORDER BY table_name, column_name`
	var before, after []string
	require.NoError(t, DB.Raw(columns).Scan(&before).Error)
	require.NoError(t, upgrade.Raw(columns).Scan(&after).Error)
	require.NotEmpty(t, before)
	assert.Equal(t, before, after)
	cfg, err := loadPricingGroupConfiguration(upgrade)
	require.NoError(t, err)
	require.Len(t, cfg.GroupOrder, 3)
	legacy, gold, free := cfg.GroupOrder[0], cfg.GroupOrder[1], cfg.GroupOrder[2]
	assert.Equal(t, "legacy", cfg.GroupDisplayNames[legacy])
	assert.Equal(t, "free", cfg.GroupDisplayNames[free])
	assert.Equal(t, map[string]int{legacy: 58, gold: 14, free: 58}, cfg.GroupLogoTypes)
	assert.Equal(t, map[string]float64{gold: 0.3, legacy: 1.2, free: 0}, cfg.GroupRatios)
	assert.Equal(t, map[string]bool{gold: true, legacy: false, free: true}, cfg.GroupEnabled)
	assert.Equal(t, map[string]string{gold: "normal", legacy: "normal", free: "normal"}, cfg.GroupTypes)
	assert.Equal(t, "黄金", cfg.GroupDisplayNames[gold])
	assert.Equal(t, "旧版本", cfg.GroupRemarks[legacy])
	assert.Equal(t, 3, cfg.RetryPolicies[gold].RetryTimes)
	assert.Equal(t, ratio_setting.PricingGroupRetryPolicy{Mode: ratio_setting.PricingGroupRetryModeFollowChannels}, cfg.RetryPolicies[legacy])
	assert.Equal(t, map[string][]string{gold: {"a", "b"}}, cfg.GroupModelAllowlist)
	assert.Equal(t, 150.0, cfg.RoutingStrategies["a"].PriceWeight)
	assert.Contains(t, cfg.RoutingStrategies, "unused")
	var options []Option
	require.NoError(t, upgrade.Find(&options).Error)
	var retired string
	require.NoError(t, upgrade.Raw("SELECT id::text FROM pricing_groups WHERE deleted_at IS NOT NULL AND NOT enabled AND name='old'").Scan(&retired).Error)
	require.NotEmpty(t, retired)
	require.Len(t, options, 3)
	for _, opt := range options {
		switch opt.Key {
		case "DefaultAPITokenGroup":
			assert.JSONEq(t, `["`+legacy+`","`+gold+`","`+retired+`"]`, opt.Value)
		case "UserGroupPricingGroups":
			assert.JSONEq(t, `{"default":["*"],"vip":["`+retired+`","`+gold+`"]}`, opt.Value)
		default:
			assert.Equal(t, Option{Key: "SystemName", Value: "existing"}, opt)
		}
	}
	var amount int64
	require.NoError(t, upgrade.Table("user_subscriptions").Select("amount_used").Scan(&amount).Error)
	assert.EqualValues(t, 12345, amount)
}

func TestPricingGroupTagsPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, []ratio_setting.PricingGroupTag{}, catalog.Tags)
	assert.Equal(t, []int{}, catalog.Groups[0].TagIDs)

	for _, tag := range []ratio_setting.PricingGroupTag{
		{Name: "  高并发  ", Color: "violet"}, {Name: "低延迟", Color: "blue"},
		{Name: "高性价比", Color: "ochre"}, {Name: "多模态", Color: "slate"},
		{Name: "长上下文优先", Color: "#1aB2c3"},
	} {
		catalog, err = SavePricingGroupTag(tag)
		require.NoError(t, err)
	}
	require.Len(t, catalog.Tags, 5)
	assert.Equal(t, "高并发", catalog.Tags[0].Name)
	assert.Equal(t, "#1AB2C3", catalog.Tags[4].Color)
	for _, color := range []string{"", "#abc", "123456", "#12345678", "#12345g", " #ABCDEF", "#abcdef\n", "#１２３４５６"} {
		_, err = SavePricingGroupTag(ratio_setting.PricingGroupTag{Name: "自定义", Color: color})
		require.ErrorContains(t, err, "#RRGGBB")
	}
	for _, tag := range []ratio_setting.PricingGroupTag{
		{Name: "  ", Color: "blue"}, {Name: "超出六个字符了", Color: "blue"},
		{Name: "高并发 ", Color: "slate"}, {Name: "自定义", Color: "red"},
		{ID: catalog.Tags[1].ID, Name: "高并发", Color: "blue"},
		{ID: 999, Name: "不存在", Color: "violet"},
	} {
		_, err = SavePricingGroupTag(tag)
		require.Error(t, err)
	}

	first, second := catalog.Groups[0], catalog.Groups[1]
	first.TagIDs = []int{5, 4, 3, 2, 1}
	second.TagIDs = []int{1}
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	saved, err := SavePricingGroup(second)
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2, 3, 4, 5}, saved.Groups[0].TagIDs)
	assert.Equal(t, catalog.Tags, ratio_setting.GetPricingGroupTags("1"))
	for _, ids := range [][]int{{1, 1}, {1, 999}, {0}} {
		first.TagIDs = ids
		first.Name = "不应修改"
		_, err = SavePricingGroup(first)
		require.Error(t, err)
	}
	loaded, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)

	renamed := ratio_setting.PricingGroupTag{ID: 1, Name: "优先推荐", Color: "#aabbcc"}
	_, err = SavePricingGroupTag(renamed)
	require.NoError(t, err)
	require.NoError(t, loadOptionsFromDatabase())
	renamed.Color = "#AABBCC"
	assert.Equal(t, renamed, ratio_setting.GetPricingGroupTags("1")[0])
	assert.Equal(t, []ratio_setting.PricingGroupTag{renamed}, ratio_setting.GetPricingGroupTags("2"))
	updated, err := DeletePricingGroupTag(1)
	require.NoError(t, err)
	assert.Equal(t, []int{2, 3, 4, 5}, updated.Groups[0].TagIDs)
	assert.Equal(t, []int{}, updated.Groups[1].TagIDs)
	assert.Equal(t, []ratio_setting.PricingGroupTag{}, ratio_setting.GetPricingGroupTags("2"))
	_, err = DeletePricingGroupTag(1)
	require.Error(t, err)
	_, err = SavePricingGroup(second)
	require.Error(t, err)
	_, err = DeletePricingGroup(first.ID)
	require.NoError(t, err)
	var count int64
	require.NoError(t, DB.Model(&PricingGroupTagBinding{}).Count(&count).Error)
	assert.Zero(t, count)
	assert.Empty(t, ratio_setting.GetPricingGroupTags("1"))
}

func TestPricingGroupCatalogRenamePostgres(t *testing.T) {
	setupPricingGroupDB(t)
	require.NoError(t, DB.AutoMigrate(&Token{}, &Channel{}, &ChannelPricingGroup{}, &Ability{}, &BillingGroupRoute{}))
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	require.Len(t, catalog.Groups, 3)
	id := catalog.Groups[0].ID
	token := Token{Key: "sample", Group: "1"}
	require.NoError(t, DB.Create(&token).Error)
	channel := Channel{Key: "sample", Group: "1,2", Models: "m", Status: 1}
	require.NoError(t, channel.Insert())
	monitor := newTestChannelMonitor("1")
	require.NoError(t, CreateChannelMonitor(monitor))
	catalog.Groups[0].Name = "标准"
	catalog.Groups[0].Description = "公开说明"
	_, err = SavePricingGroup(catalog.Groups[0])
	require.NoError(t, err)
	catalog, err = ReorderPricingGroups([]int{2, 1, 3})
	require.NoError(t, err)
	reloaded, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, *catalog, *reloaded)
	assert.Equal(t, id, reloaded.Groups[1].ID)
	assert.Equal(t, "标准", ratio_setting.GetPricingGroupDisplayNameOrName("1"))
	var saved Token
	require.NoError(t, DB.First(&saved, token.Id).Error)
	require.NotNil(t, saved.PricingGroupID)
	assert.Equal(t, id, *saved.PricingGroupID)
	assert.Equal(t, "1", saved.Group)
	var savedChannel Channel
	require.NoError(t, DB.First(&savedChannel, channel.Id).Error)
	assert.Equal(t, "1,2", savedChannel.Group)
	loaded, err := GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Equal(t, id, loaded.PricingGroupID)
	assert.True(t, isChannelEnabledForGroupModelDB("1", "m", channel.Id))
	catalog.Groups[1].ID = 999
	_, err = SavePricingGroup(catalog.Groups[1])
	require.ErrorContains(t, err, "不存在")
	catalog.Groups[1].ID = id
	catalog.Groups[1].Name = catalog.Groups[0].Name
	_, err = SavePricingGroup(catalog.Groups[1])
	require.ErrorContains(t, err, "重复")
	for _, order := range [][]int{{1, 2}, {1, 2, 2}, {1, 2, 99}} {
		_, err = ReorderPricingGroups(order)
		require.Error(t, err)
	}
	unchanged, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, reloaded, unchanged)
	first, second := unchanged.Groups[0], unchanged.Groups[1]
	first.ID, second.ID = 0, 0
	first.Name, second.Name = "新增甲", "新增乙"
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	unchanged, err = SavePricingGroup(second)
	require.NoError(t, err)
	require.Len(t, unchanged.Groups, 5)
	assert.Positive(t, unchanged.Groups[3].ID)
	assert.NotEqual(t, unchanged.Groups[3].ID, unchanged.Groups[4].ID)
	assert.Equal(t, "新增乙", unchanged.Groups[4].Name)
	_, err = DeletePricingGroup(id)
	require.NoError(t, err)
	var deleted PricingGroup
	require.NoError(t, DB.Unscoped().First(&deleted, id).Error)
	assert.True(t, deleted.DeletedAt.Valid)
	assert.False(t, deleted.Enabled)
	_, err = SavePricingGroup(reloaded.Groups[1])
	require.ErrorContains(t, err, "不存在")
	require.NoError(t, DB.First(&saved, token.Id).Error)
	assert.Equal(t, "1", saved.Group)
	require.Error(t, DB.Create(&Token{Key: "deleted", Group: "1"}).Error)
}
