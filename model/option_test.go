package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupPricingGroupDB(t *testing.T) {
	t.Helper()
	setupPostgresAnalyticsTestDB(t, &Option{}, &PricingGroup{}, &PricingGroupStrategy{}, &PricingGroupTag{}, &PricingGroupTagBinding{}, &SubscriptionPlan{}, &ChannelMonitor{}, &ChannelMonitorHistory{}, &ContentTranslation{})
	require.NoError(t, seedPricingGroups(DB))
	preservePricingGroupConfiguration(t)
}

func TestSiteThemeOptionPersistsAndReloadsPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	key := system_setting.SiteThemeCustomizationOptionKey
	previousLogoImages := logoImageSnapshot.Load()
	common.OptionMapRWMutex.Lock()
	previousTheme, previousOptionMap := siteThemeCustomization, common.OptionMap
	common.OptionMap = make(map[string]string)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		logoImageSnapshot.Store(previousLogoImages)
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		siteThemeCustomization, common.OptionMap = previousTheme, previousOptionMap
	})

	const validTheme = `{"preset":"anthropic","font":"serif","radius":"none","scale":"lg","contentLayout":"centered","mode":"dark","sidebar":"floating","layout":"offcanvas","direction":"rtl"}`
	const invalidTheme = `{"layout":"none"}`
	expectedTheme := system_setting.SiteThemeCustomization{
		Preset: "anthropic", Font: "serif", Radius: "none", Scale: "lg", ContentLayout: "centered",
		Mode: "dark", Sidebar: "floating", Layout: "offcanvas", Direction: "rtl",
	}
	require.NoError(t, UpdateOption(key, validTheme))
	assert.Equal(t, expectedTheme, GetSiteThemeCustomization())
	require.Error(t, UpdateOption(key, invalidTheme))
	assert.Equal(t, expectedTheme, GetSiteThemeCustomization())
	var persisted Option
	require.NoError(t, DB.Where(&Option{Key: key}).First(&persisted).Error)
	assert.Equal(t, validTheme, persisted.Value)

	require.NoError(t, updateOptionMap(key, `{}`))
	assert.Equal(t, system_setting.DefaultSiteThemeCustomization(), GetSiteThemeCustomization())
	require.NoError(t, loadOptionsFromDatabase())
	assert.Equal(t, expectedTheme, GetSiteThemeCustomization())
}

func preservePricingGroupConfiguration(t *testing.T) {
	t.Helper()
	var configuration ratio_setting.PricingGroupConfiguration
	configuration.GroupTypes = ratio_setting.GetPricingGroupTypesCopy()
	configuration.GroupLogoTypes = ratio_setting.GetPricingGroupLogoTypesCopy()
	configuration.GroupIDs = ratio_setting.GetPricingGroupIDsCopy()
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.GroupRatio2JSONString(), &configuration.GroupRatios))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupEnabled2JSONString(), &configuration.GroupEnabled))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupDisplayName2JSONString(), &configuration.GroupDisplayNames))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupRemark2JSONString(), &configuration.GroupRemarks))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupModelAllowlist2JSONString(), &configuration.GroupModelAllowlist))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupOrder2JSONString(), &configuration.GroupOrder))
	configuration.GroupTags = make(map[string][]ratio_setting.PricingGroupTag, len(configuration.GroupOrder))
	for _, group := range configuration.GroupOrder {
		configuration.GroupTags[group] = ratio_setting.GetPricingGroupTags(group)
	}
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupRetryPolicy2JSONString(), &configuration.RetryPolicies))
	var routingConfiguration ratio_setting.PricingGroupRoutingConfiguration
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupRoutingStrategy2JSONString(), &routingConfiguration))
	configuration.RoutingStrategies = routingConfiguration.Strategies
	configuration.RoutingStrategyBindings = routingConfiguration.GroupBindings

	optionValues := make(map[string]string, len(pricingGroupOptionKeys))
	optionExists := make(map[string]bool, len(pricingGroupOptionKeys))
	common.OptionMapRWMutex.RLock()
	for _, key := range pricingGroupOptionKeys {
		optionValues[key], optionExists[key] = common.OptionMap[key]
	}
	common.OptionMapRWMutex.RUnlock()

	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		if common.OptionMap == nil {
			common.OptionMap = make(map[string]string)
		}
		for _, key := range pricingGroupOptionKeys {
			if optionExists[key] {
				common.OptionMap[key] = optionValues[key]
			} else {
				delete(common.OptionMap, key)
			}
		}
		ratio_setting.ApplyPricingGroupConfiguration(&configuration)
		common.OptionMapRWMutex.Unlock()
	})
}

func TestPricingOptionsBulkValidatesAndPersistsTogetherPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{})
	optionKeys := []string{"billing_setting.billing_mode", "billing_setting.billing_expr"}
	previousValues := map[string]string{}
	previousExists := map[string]bool{}
	common.OptionMapRWMutex.RLock()
	for _, key := range optionKeys {
		previousValues[key], previousExists[key] = common.OptionMap[key]
	}
	common.OptionMapRWMutex.RUnlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		for _, key := range optionKeys {
			if previousExists[key] {
				common.OptionMap[key] = previousValues[key]
			} else {
				delete(common.OptionMap, key)
			}
		}
	})
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(saved)) })
	const mode = `{"image-01":"tiered_expr"}`
	const expression = `{"image-01":"tier(\"image\", fixed(0.0035)) * image_count"}`
	require.NoError(t, UpdateOptionsBulk(map[string]string{
		"billing_setting.billing_mode": mode,
		"billing_setting.billing_expr": expression,
	}))
	assert.Equal(t, "tiered_expr", billing_setting.GetBillingMode("image-01"))
	actual, ok := billing_setting.GetBillingExpr("image-01")
	assert.True(t, ok)
	assert.Equal(t, `tier("image", fixed(0.0035)) * image_count`, actual)
	var options []Option
	require.NoError(t, DB.Find(&options).Error)
	persisted := map[string]string{}
	for _, option := range options {
		persisted[option.Key] = option.Value
	}
	assert.Equal(t, map[string]string{"billing_setting.billing_mode": mode, "billing_setting.billing_expr": expression}, persisted)
	err := UpdateOptionsBulk(map[string]string{
		"billing_setting.billing_expr": `{"image-01":"tier(\"image\", invalid_cache)"}`,
		"ModelRatio":                   `{"image-01":99}`,
	})
	require.ErrorContains(t, err, "invalid_cache")
	var count int64
	require.NoError(t, DB.Model(&Option{}).Count(&count).Error)
	assert.EqualValues(t, 2, count)
	var unchanged Option
	require.NoError(t, DB.Where(commonKeyCol+" = ?", "billing_setting.billing_expr").First(&unchanged).Error)
	assert.Equal(t, expression, unchanged.Value)
}

func TestRetiredOptionsCannotBeRestored(t *testing.T) {
	truncateTables(t)

	retiredKeys := []string{
		"AutomaticEnableChannelEnabled",
		"RetryTimes",
		"UserUsableGroups",
		"general_setting.docs_link",
		"group_ratio_setting.group_ratio",
		"group_ratio_setting.pricing_group_retry_policy",
		"monitor_setting.auto_test_channel_enabled",
		"monitor_setting.auto_test_channel_minutes",
		"monitor_setting.channel_test_mode",
		"console_setting.faq",
		"console_setting.faq_enabled",
	}
	var retiredCount int64
	for _, key := range retiredKeys {
		require.ErrorIs(t, UpdateOption(key, `{}`), errRetiredOption)
	}
	require.NoError(t, DB.Model(&Option{}).Where(commonKeyCol+" IN ?", retiredKeys).Count(&retiredCount).Error)
	assert.Zero(t, retiredCount)
}

func TestPricingGroupPersistsAllSettings(t *testing.T) {
	setupPricingGroupDB(t)

	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	first.Name, second.Name = "1", "2"
	*first.Ratio, *first.Enabled = 2, false
	first.RetryTimes = 99
	second.RetryMode, second.RetryTimes = "fixed", 2
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	_, alphaExists := ratio_setting.GetPricingGroupRetryPolicy("2")
	_, betaExists := ratio_setting.GetPricingGroupRetryPolicy("1")
	assert.True(t, alphaExists)
	assert.True(t, betaExists)
	assert.Equal(t, []string{"1", "2"}, ratio_setting.GetPricingGroupOrder())
	assert.Equal(t, float64(2), ratio_setting.GetGroupRatio("1"))
	assert.False(t, ratio_setting.IsPricingGroupEnabled("1"))

	var count int64
	require.NoError(t, DB.Model(&Option{}).Where(commonKeyCol+" IN ?", pricingGroupOptionKeys).Count(&count).Error)
	assert.Zero(t, count)
	var rows []PricingGroup
	require.NoError(t, DB.Order("sort_order").Find(&rows).Error)
	require.Len(t, rows, 2)
	assert.Equal(t, "1", rows[0].Name)
	assert.False(t, rows[0].Enabled)
	assert.Equal(t, ratio_setting.PricingGroupRetryModeFollowChannels, rows[0].RetryMode)
	assert.Zero(t, rows[0].RetryTimes)
	assert.Equal(t, "2", rows[1].Name)
	assert.Equal(t, 2, rows[1].RetryTimes)
	assert.Equal(t, "normal", rows[1].GroupType)
	assert.Equal(t, rows[1].Id, ratio_setting.PricingGroupID("2"))
}

func TestPricingGroupLogoTypePersistsAndSurvivesUnrelatedWritePostgres(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	first.GroupType, first.LogoType = "subscription", 14
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	assert.Equal(t, 14, ratio_setting.GetPricingGroupLogoType("1"))
	_, err = DeletePricingGroup(2)
	require.NoError(t, err)
	second.ID = 0
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	_, err = ReorderPricingGroups([]int{4, 1})
	require.NoError(t, err)
	require.NoError(t, loadOptionsFromDatabase())
	assert.JSONEq(t, `{"1":14,"4":58}`, common.OptionMap["PricingGroupLogoType"])
	assert.True(t, ratio_setting.IsSubscriptionGroup("1"))
	assert.Equal(t, 14, ratio_setting.GetPricingGroupLogoType("1"))
	assert.Equal(t, 58, ratio_setting.GetPricingGroupLogoType("4"))
	require.ErrorIs(t, UpdateOption("PricingGroupLogoType", `{}`), errPricingGroupOptionRequiresAtomicUpdate)
}

func TestPricingGroupPersistsDisplayNames(t *testing.T) {
	setupPricingGroupDB(t)

	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	first.Name, second.Name = "  企业套餐 ", "2"
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupDisplayName("1"))
	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupDisplayNameOrName("1"))
	assert.Equal(t, "2", ratio_setting.GetPricingGroupDisplayName("2"))
	assert.Equal(t, "2", ratio_setting.GetPricingGroupDisplayNameOrName("2"))

	require.NoError(t, ratio_setting.UpdatePricingGroupDisplayNameByJSONString(`{}`))
	require.NoError(t, loadOptionsFromDatabase())
	assert.JSONEq(t, `{"1":"企业套餐","2":"2"}`, common.OptionMap[pricingGroupDisplayNameOptionKey])
}

func TestPricingGroupPersistsRoutingStrategies(t *testing.T) {
	setupPricingGroupDB(t)

	initial, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	minimum, maximum := 0.1, 0.3
	definition := ratio_setting.PricingGroupRoutingStrategy{
		Name: "企业策略", MinPriceMultiplier: &minimum, MaxPriceMultiplier: &maximum,
		MinDailyCacheHitRate: common.GetPointer(0.0), MaxRecentTestTTFTMs: common.GetPointer(1000.5), DailyCacheHitRateWeight: 3.5,
		PriceWeight: 45, AvailabilityWeight: 20, LoadWeight: 10, TTFTWeight: 5, RecentTestTTFTWeight: 20, IQTestConfidenceWeight: 2.5,
	}
	created, err := SavePricingGroupStrategy("", definition)
	require.NoError(t, err)
	var id string
	for key := range created.Strategies {
		if _, ok := initial.Strategies[key]; !ok {
			id = key
		}
	}
	require.NotEmpty(t, id)
	first := initial.Groups[0]
	first.StrategyID = id
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = DeletePricingGroupStrategy(id)
	require.ErrorContains(t, err, "仍被")
	strategy, exists := ratio_setting.GetPricingGroupRoutingStrategy("1")
	require.True(t, exists)
	assert.Equal(t, id, strategy.Strategy)
	assert.Equal(t, float64(45), strategy.PriceWeight)
	assert.Equal(t, float64(20), strategy.AvailabilityWeight)
	assert.Equal(t, float64(10), strategy.LoadWeight)
	assert.Equal(t, float64(5), strategy.TTFTWeight)
	assert.Equal(t, float64(20), strategy.RecentTestTTFTWeight)
	assert.Equal(t, 2.5, strategy.IQTestConfidenceWeight)
	assert.Equal(t, definition.DailyCacheHitRateWeight, strategy.DailyCacheHitRateWeight)
	assert.Equal(t, definition.MinDailyCacheHitRate, strategy.MinDailyCacheHitRate)
	assert.Equal(t, definition.MaxRecentTestTTFTMs, strategy.MaxRecentTestTTFTMs)

	require.NoError(t, loadOptionsFromDatabase())
	var persisted ratio_setting.PricingGroupRoutingConfiguration
	require.NoError(t, common.UnmarshalJsonStr(common.OptionMap["PricingGroupRoutingStrategy"], &persisted))
	persistedStrategy, exists := persisted.Strategies[id]
	require.True(t, exists)
	assert.Equal(t, "企业策略", persistedStrategy.Name)
	assert.Equal(t, float64(45), persistedStrategy.PriceWeight)
	assert.Equal(t, float64(20), persistedStrategy.AvailabilityWeight)
	assert.Equal(t, float64(10), persistedStrategy.LoadWeight)
	assert.Equal(t, float64(5), persistedStrategy.TTFTWeight)
	assert.Equal(t, float64(20), persistedStrategy.RecentTestTTFTWeight)
	assert.Equal(t, 2.5, persistedStrategy.IQTestConfidenceWeight)
	assert.Equal(t, definition.DailyCacheHitRateWeight, persistedStrategy.DailyCacheHitRateWeight)
	assert.Equal(t, definition.MinDailyCacheHitRate, persistedStrategy.MinDailyCacheHitRate)
	assert.Equal(t, definition.MaxRecentTestTTFTMs, persistedStrategy.MaxRecentTestTTFTMs)
	require.NotNil(t, persistedStrategy.MinPriceMultiplier)
	require.NotNil(t, persistedStrategy.MaxPriceMultiplier)
	assert.Equal(t, 0.1, *persistedStrategy.MinPriceMultiplier)
	assert.Equal(t, 0.3, *persistedStrategy.MaxPriceMultiplier)
	assert.Equal(t, id, persisted.GroupBindings["1"])
}

func TestPricingGroupPersistsRemarks(t *testing.T) {
	setupPricingGroupDB(t)

	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	first.Description, second.Description = "企业套餐", "备用套餐"
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupRemark("1"))
	require.NoError(t, ratio_setting.UpdatePricingGroupRemarkByJSONString(`{}`))
	require.NoError(t, loadOptionsFromDatabase())
	assert.JSONEq(t, `{"1":"企业套餐","2":"备用套餐"}`, common.OptionMap[pricingGroupRemarkOptionKey])
}

func TestLoadOptionsPublishesCompletePricingGroupConfiguration(t *testing.T) {
	setupPricingGroupDB(t)

	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	*first.Ratio = 2
	second.RetryMode, second.RetryTimes = "fixed", 4
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
	require.NoError(t, loadOptionsFromDatabase())

	assert.Equal(t, []string{"1", "2"}, ratio_setting.GetPricingGroupOrder())
	assert.Equal(t, float64(2), ratio_setting.GetGroupRatio("1"))
	policy, exists := ratio_setting.GetPricingGroupRetryPolicy("1")
	require.True(t, exists)
	assert.Equal(t, ratio_setting.PricingGroupRetryPolicy{
		Mode: ratio_setting.PricingGroupRetryModeFollowChannels,
	}, policy)

	common.OptionMapRWMutex.RLock()
	storedPolicies := common.OptionMap["PricingGroupRetryPolicy"]
	storedEnabled := common.OptionMap["PricingGroupEnabled"]
	common.OptionMapRWMutex.RUnlock()
	var policies map[string]ratio_setting.PricingGroupRetryPolicy
	require.NoError(t, common.UnmarshalJsonStr(storedPolicies, &policies))
	assert.Equal(t, policy, policies["1"])
	assert.JSONEq(t, `{"2":true,"1":true}`, storedEnabled)
	assert.True(t, ratio_setting.IsPricingGroupEnabled("2"))
	assert.True(t, ratio_setting.IsPricingGroupEnabled("1"))
}

func TestPricingGroupModelAllowlistPersistsReloadsAndSurvivesUnrelatedWritePostgres(t *testing.T) {
	setupPricingGroupDB(t)

	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	first.ModelAllowlist, second.ModelAllowlist = []string{"model-b", "model-a"}, []string{"model-c"}
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	assert.True(t, ratio_setting.PricingGroupAllowsModel("1", "model-a"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("1", "Model-a"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("1", "model-c"))

	// A second node can commit a new allowlist before this node refreshes its options.
	var stored PricingGroup
	require.NoError(t, DB.Where("id = ?", 1).First(&stored).Error)
	require.NotNil(t, stored.ModelAllowlist)
	assert.JSONEq(t, `["model-a","model-b"]`, *stored.ModelAllowlist)
	require.NoError(t, DB.Model(&stored).Update("model_allowlist", `["model-d"]`).Error)
	_, err = DeletePricingGroup(second.ID)
	require.NoError(t, err)
	require.NoError(t, DB.First(&stored).Error)
	require.NotNil(t, stored.ModelAllowlist)
	assert.JSONEq(t, `["model-d"]`, *stored.ModelAllowlist)

	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{}`))
	require.NoError(t, loadOptionsFromDatabase())
	assert.True(t, ratio_setting.PricingGroupAllowsModel("1", "model-d"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("1", "model-a"))
	assert.True(t, ratio_setting.PricingGroupAllowsModel("2", "model-a"))
	assert.JSONEq(t, `{"1":["model-d"]}`, common.OptionMap[pricingGroupModelAllowlistOptionKey])
}

func TestSubscriptionGroupRetainsIdentityAndRejectsBreakingPlanBindingPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := DeletePricingGroup(3)
	require.NoError(t, err)
	group := catalog.Groups[1]
	group.GroupType = "subscription"
	*group.Ratio = 0.5
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	id := ratio_setting.PricingGroupID("2")
	require.Positive(t, id)
	require.True(t, ratio_setting.IsSubscriptionGroup("2"))
	assert.False(t, ratio_setting.IsSubscriptionGroup("1"))
	require.NoError(t, DB.Create(&SubscriptionPlan{Title: "Weekly", PricingGroupId: id}).Error)
	group.Name = "每周"
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	_, err = ReorderPricingGroups([]int{2, 1})
	require.NoError(t, err)
	require.NoError(t, loadOptionsFromDatabase())
	assert.True(t, ratio_setting.IsSubscriptionGroup("2"))
	assert.Equal(t, id, ratio_setting.PricingGroupID("2"))
	assert.JSONEq(t, `{"1":"normal","2":"subscription"}`, common.OptionMap["PricingGroupType"])
	assert.NotContains(t, common.OptionMap, "PricingGroupID")
	group.GroupType = "normal"
	_, err = SavePricingGroup(group)
	require.ErrorContains(t, err, "已绑定")
	_, err = DeletePricingGroup(id)
	require.ErrorContains(t, err, "已绑定")
	require.NoError(t, loadOptionsFromDatabase())
	assert.Equal(t, []string{"2", "1"}, ratio_setting.GetPricingGroupOrder())
	assert.Equal(t, id, ratio_setting.PricingGroupID("2"))
	assert.Equal(t, 1.0, ratio_setting.GetGroupRatio("1"))
	require.ErrorIs(t, UpdateOption("PricingGroupID", `{}`), errPricingGroupOptionRequiresAtomicUpdate)
	require.ErrorIs(t, UpdateOptionsBulk(map[string]string{"PricingGroupType": `{}`}), errPricingGroupOptionRequiresAtomicUpdate)
}

func TestPricingGroupScopedWritesAndRollbackPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	initial, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	first, second := initial.Groups[0], initial.Groups[1]
	strategy := initial.Strategies[first.StrategyID]
	strategy.Name = "已更新"
	_, err = SavePricingGroupStrategy(first.StrategyID, strategy)
	require.NoError(t, err)
	second.Description = "其他管理员已修改"
	_, err = SavePricingGroup(second)
	require.NoError(t, err)
	_, err = ReorderPricingGroups([]int{3, 2, 1})
	require.NoError(t, err)
	*first.Ratio = 0
	*first.Enabled = false
	updated, err := SavePricingGroup(first)
	require.NoError(t, err)
	assert.Equal(t, first, updated.Groups[2])
	assert.Equal(t, second, updated.Groups[1])
	assert.Equal(t, strategy, updated.Strategies[first.StrategyID])
	strategy.PriceWeight = -1
	_, err = SavePricingGroupStrategy(first.StrategyID, strategy)
	require.Error(t, err)
	first.StrategyID = "missing"
	_, err = SavePricingGroup(first)
	require.Error(t, err)
	saved, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, updated, saved)
	assert.Equal(t, "已更新", saved.Strategies[second.StrategyID].Name)
}
