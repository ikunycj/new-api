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

func TestSiteThemeOptionPersistsAndReloadsPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{})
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
	preservePricingGroupConfiguration(t)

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
	loadOptionsFromDatabase()
	assert.Equal(t, expectedTheme, GetSiteThemeCustomization())
}

func preservePricingGroupConfiguration(t *testing.T) {
	t.Helper()
	var configuration ratio_setting.PricingGroupConfiguration
	configuration.GroupLogoTypes = ratio_setting.GetPricingGroupLogoTypesCopy()
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.GroupRatio2JSONString(), &configuration.GroupRatios))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupEnabled2JSONString(), &configuration.GroupEnabled))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupDisplayName2JSONString(), &configuration.GroupDisplayNames))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupRemark2JSONString(), &configuration.GroupRemarks))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupModelAllowlist2JSONString(), &configuration.GroupModelAllowlist))
	require.NoError(t, common.UnmarshalJsonStr(ratio_setting.PricingGroupOrder2JSONString(), &configuration.GroupOrder))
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
	}
	var retiredCount int64
	for _, key := range retiredKeys {
		require.ErrorIs(t, UpdateOption(key, `{}`), errRetiredOption)
	}
	require.NoError(t, DB.Model(&Option{}).Where(commonKeyCol+" IN ?", retiredKeys).Count(&retiredCount).Error)
	assert.Zero(t, retiredCount)
}

func TestUpdatePricingGroupConfigurationPersistsAllSettings(t *testing.T) {
	truncateTables(t)
	preservePricingGroupConfiguration(t)

	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		`{"alpha":true,"beta":false}`,
		`["beta","alpha"]`,
		`{
			"alpha":{"mode":"fixed","retry_times":2},
			"beta":{"mode":"active_channels","retry_times":99}
			}`,
		`{}`,
	))

	_, alphaExists := ratio_setting.GetPricingGroupRetryPolicy("alpha")
	_, betaExists := ratio_setting.GetPricingGroupRetryPolicy("beta")
	assert.True(t, alphaExists)
	assert.True(t, betaExists)
	assert.Equal(t, []string{"beta", "alpha"}, ratio_setting.GetPricingGroupOrder())
	assert.Equal(t, float64(2), ratio_setting.GetGroupRatio("beta"))
	assert.False(t, ratio_setting.IsPricingGroupEnabled("beta"))

	var stored []Option
	require.NoError(t, DB.Where(commonKeyCol+" IN ?", pricingGroupOptionKeys).Find(&stored).Error)
	require.Len(t, stored, len(pricingGroupOptionKeys))
	var retryPolicyValue string
	var enabledValue string
	for _, option := range stored {
		if option.Key == "PricingGroupRetryPolicy" {
			retryPolicyValue = option.Value
		}
		if option.Key == "PricingGroupEnabled" {
			enabledValue = option.Value
		}
	}
	assert.JSONEq(t, `{"alpha":true,"beta":false}`, enabledValue)
	var persisted map[string]ratio_setting.PricingGroupRetryPolicy
	require.NoError(t, common.UnmarshalJsonStr(retryPolicyValue, &persisted))
	assert.Equal(t, ratio_setting.PricingGroupRetryPolicy{
		Mode:       ratio_setting.PricingGroupRetryModeFollowChannels,
		RetryTimes: 0,
	}, persisted["beta"])
}

func TestPricingGroupLogoTypePersistsAndSurvivesOmittedUpdatePostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{}, &ChannelMonitor{}, &ChannelMonitorHistory{})
	preservePricingGroupConfiguration(t)
	const (
		ratios  = `{"alpha":1}`
		enabled = `{"alpha":true}`
		order   = `["alpha"]`
		retry   = `{"alpha":{"mode":"follow_channels"}}`
	)
	require.NoError(t, UpdatePricingGroupConfiguration(ratios, enabled, order, retry, `{}`, `{}`, `{}`, `{}`, `{"alpha":14}`))
	assert.Equal(t, 14, ratio_setting.GetPricingGroupLogoType("alpha"))
	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1,"beta":2}`, `{"alpha":true,"beta":true}`, `["beta","alpha"]`,
		`{"alpha":{"mode":"follow_channels"},"beta":{"mode":"follow_channels"}}`, `{}`,
	))
	loadOptionsFromDatabase()
	assert.JSONEq(t, `{"alpha":14,"beta":58}`, common.OptionMap["PricingGroupLogoType"])
	assert.Equal(t, 14, ratio_setting.GetPricingGroupLogoType("alpha"))
	assert.Equal(t, 58, ratio_setting.GetPricingGroupLogoType("beta"))
	require.ErrorIs(t, UpdateOption("PricingGroupLogoType", `{}`), errPricingGroupOptionRequiresAtomicUpdate)
}

func TestUpdatePricingGroupConfigurationPersistsDisplayNames(t *testing.T) {
	truncateTables(t)
	preservePricingGroupConfiguration(t)

	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		`{"alpha":true,"beta":true}`,
		`["alpha","beta"]`,
		`{"alpha":{"mode":"active_channels"},"beta":{"mode":"active_channels"}}`,
		`{}`,
		`{}`,
		`{"alpha":"企业套餐","beta":"  "}`,
	))

	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupDisplayName("alpha"))
	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupDisplayNameOrName("alpha"))
	assert.Empty(t, ratio_setting.GetPricingGroupDisplayName("beta"))
	assert.Equal(t, "beta", ratio_setting.GetPricingGroupDisplayNameOrName("beta"))

	var stored Option
	require.NoError(t, DB.Where(commonKeyCol+" = ?", pricingGroupDisplayNameOptionKey).First(&stored).Error)
	assert.JSONEq(t, `{"alpha":"企业套餐"}`, stored.Value)
}

func TestUpdatePricingGroupConfigurationPersistsRoutingStrategies(t *testing.T) {
	truncateTables(t)
	previous := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		_ = ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previous)
	})

	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1}`,
		`{"alpha":true}`,
		`["alpha"]`,
		`{"alpha":{"mode":"active_channels","retry_times":0}}`,
		`{
			"strategies":{"enterprise":{"name":"企业策略","price_weight":45,"availability_weight":20,"load_weight":10,"ttft_weight":5,"recent_test_ttft_weight":20,"iq_test_confidence_weight":2.5}},
			"group_bindings":{"alpha":"enterprise"}
		}`,
	))
	strategy, exists := ratio_setting.GetPricingGroupRoutingStrategy("alpha")
	require.True(t, exists)
	assert.Equal(t, "enterprise", strategy.Strategy)
	assert.Equal(t, float64(45), strategy.PriceWeight)
	assert.Equal(t, float64(20), strategy.AvailabilityWeight)
	assert.Equal(t, float64(10), strategy.LoadWeight)
	assert.Equal(t, float64(5), strategy.TTFTWeight)
	assert.Equal(t, float64(20), strategy.RecentTestTTFTWeight)
	assert.Equal(t, 2.5, strategy.IQTestConfidenceWeight)

	var stored Option
	require.NoError(t, DB.Where(commonKeyCol+" = ?", "PricingGroupRoutingStrategy").First(&stored).Error)
	var persisted ratio_setting.PricingGroupRoutingConfiguration
	require.NoError(t, common.UnmarshalJsonStr(stored.Value, &persisted))
	persistedStrategy, exists := persisted.Strategies["enterprise"]
	require.True(t, exists)
	assert.Equal(t, float64(45), persistedStrategy.PriceWeight)
	assert.Equal(t, float64(20), persistedStrategy.AvailabilityWeight)
	assert.Equal(t, float64(10), persistedStrategy.LoadWeight)
	assert.Equal(t, float64(5), persistedStrategy.TTFTWeight)
	assert.Equal(t, float64(20), persistedStrategy.RecentTestTTFTWeight)
	assert.Equal(t, 2.5, persistedStrategy.IQTestConfidenceWeight)
	assert.Equal(t, "enterprise", persisted.GroupBindings["alpha"])
}

func TestUpdatePricingGroupConfigurationPersistsRemarks(t *testing.T) {
	truncateTables(t)
	preservePricingGroupConfiguration(t)

	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		`{"alpha":true,"beta":true}`,
		`["alpha","beta"]`,
		`{"alpha":{"mode":"active_channels"},"beta":{"mode":"active_channels"}}`,
		`{}`,
		`{"alpha":"企业套餐","beta":"备用套餐"}`,
	))

	assert.Equal(t, "企业套餐", ratio_setting.GetPricingGroupRemark("alpha"))
	var stored Option
	require.NoError(t, DB.Where(commonKeyCol+" = ?", pricingGroupRemarkOptionKey).First(&stored).Error)
	assert.JSONEq(t, `{"alpha":"企业套餐","beta":"备用套餐"}`, stored.Value)
}

func TestLoadOptionsPublishesCompletePricingGroupConfiguration(t *testing.T) {
	truncateTables(t)
	preservePricingGroupConfiguration(t)

	require.NoError(t, DB.Create(&[]Option{
		{Key: "GroupRatio", Value: `{"alpha":1,"beta":2}`},
		{Key: "PricingGroupOrder", Value: `["beta","alpha"]`},
		{Key: "PricingGroupRetryPolicy", Value: `{"alpha":{"mode":"fixed","retry_times":4},"beta":{"mode":"active_channels"}}`},
	}).Error)

	loadOptionsFromDatabase()

	assert.Equal(t, []string{"beta", "alpha"}, ratio_setting.GetPricingGroupOrder())
	assert.Equal(t, float64(2), ratio_setting.GetGroupRatio("beta"))
	policy, exists := ratio_setting.GetPricingGroupRetryPolicy("beta")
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
	assert.Equal(t, policy, policies["beta"])
	assert.JSONEq(t, `{"alpha":true,"beta":true}`, storedEnabled)
	assert.True(t, ratio_setting.IsPricingGroupEnabled("alpha"))
	assert.True(t, ratio_setting.IsPricingGroupEnabled("beta"))
}

func TestPricingGroupModelAllowlistPersistsReloadsAndSurvivesOmittedUpdatePostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{}, &ChannelMonitor{}, &ChannelMonitorHistory{})
	preservePricingGroupConfiguration(t)

	initialRatios := `{"alpha":1,"beta":2}`
	initialEnabled := `{"alpha":true,"beta":true}`
	initialOrder := `["alpha","beta"]`
	initialRetryPolicies := `{"alpha":{"mode":"follow_channels"},"beta":{"mode":"follow_channels"}}`

	require.NoError(t, UpdatePricingGroupConfiguration(
		initialRatios, initialEnabled, initialOrder, initialRetryPolicies, `{}`,
		`{}`, `{}`, `{"alpha":["model-b","model-a"],"beta":["model-c"]}`,
	))
	assert.True(t, ratio_setting.PricingGroupAllowsModel("alpha", "model-a"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("alpha", "Model-a"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("alpha", "model-c"))

	// A second node can commit a new allowlist before this node refreshes its options.
	var stored Option
	require.NoError(t, DB.Where(commonKeyCol+" = ?", pricingGroupModelAllowlistOptionKey).First(&stored).Error)
	assert.JSONEq(t, `{"alpha":["model-a","model-b"],"beta":["model-c"]}`, stored.Value)
	require.NoError(t, DB.Model(&stored).Update("value", `{"alpha":["model-d"],"beta":["model-c"]}`).Error)
	require.NoError(t, UpdatePricingGroupConfiguration(
		`{"alpha":1}`, `{"alpha":true}`, `["alpha"]`,
		`{"alpha":{"mode":"follow_channels"}}`, `{}`,
	))
	require.NoError(t, DB.Where(commonKeyCol+" = ?", pricingGroupModelAllowlistOptionKey).First(&stored).Error)
	assert.JSONEq(t, `{"alpha":["model-d"]}`, stored.Value)

	// Older versions may remove a group without removing its allowlist entry.
	require.NoError(t, DB.Model(&stored).Update("value", `{"alpha":["model-d"],"beta":["model-c"]}`).Error)
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{}`))
	loadOptionsFromDatabase()
	assert.True(t, ratio_setting.PricingGroupAllowsModel("alpha", "model-d"))
	assert.False(t, ratio_setting.PricingGroupAllowsModel("alpha", "model-a"))
	assert.True(t, ratio_setting.PricingGroupAllowsModel("beta", "model-a"))
	assert.JSONEq(t, `{"alpha":["model-d"]}`, common.OptionMap[pricingGroupModelAllowlistOptionKey])
}
