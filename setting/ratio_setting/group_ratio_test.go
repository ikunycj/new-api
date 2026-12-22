package ratio_setting

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPricingGroupOrderKeepsConfiguredOrderAndAppendsMissingGroups(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousOrder := PricingGroupOrder2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupOrderByJSONString(previousOrder))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":1,"gamma":1}`))
	require.NoError(t, UpdatePricingGroupOrderByJSONString(`["gamma","alpha","removed"]`))

	assert.Equal(t, []string{"gamma", "alpha", "beta"}, GetPricingGroupOrder())
}

func TestPricingGroupRetryPolicyValidationAndNormalization(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousPolicies := PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":1}`))

	value := `{
		"alpha":{"mode":"fixed","retry_times":5},
		"beta":{"mode":"active_channels","retry_times":99}
	}`
	require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(value))

	alpha, exists := GetPricingGroupRetryPolicy("alpha")
	require.True(t, exists)
	assert.Equal(t, PricingGroupRetryPolicy{Mode: PricingGroupRetryModeFixed, RetryTimes: 5}, alpha)
	beta, exists := GetPricingGroupRetryPolicy("beta")
	require.True(t, exists)
	assert.Equal(t, PricingGroupRetryPolicy{Mode: PricingGroupRetryModeFollowChannels, RetryTimes: 0}, beta)

	for _, invalid := range []string{
		`{"alpha":{"mode":"fixed","retry_times":-1}}`,
		`{"alpha":{"mode":"fixed","retry_times":101}}`,
		`{"alpha":{"mode":"unknown","retry_times":1}}`,
	} {
		require.Error(t, UpdatePricingGroupRetryPolicyByJSONString(invalid), invalid)
	}
}

func TestPricingGroupRetryPolicyNormalizesLegacyActiveChannelsMode(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousPolicies := PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1}`))
	require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(
		`{"alpha":{"mode":"active_channels","retry_times":9}}`,
	))

	policy, exists := GetPricingGroupRetryPolicy("alpha")
	require.True(t, exists)
	assert.Equal(t, PricingGroupRetryModeFollowChannels, policy.Mode)
	assert.Zero(t, policy.RetryTimes)
}

func TestPricingGroupRemarkRoundTripAndValidation(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousRemarks := PricingGroupRemark2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupRemarkByJSONString(previousRemarks))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":2}`))
	require.NoError(t, UpdatePricingGroupRemarkByJSONString(`{"alpha":"企业套餐","removed":"旧备注"}`))

	assert.Equal(t, "企业套餐", GetPricingGroupRemark("alpha"))
	assert.Empty(t, GetPricingGroupRemark("beta"))
	assert.NotContains(t, GetPricingGroupRemarkCopy(), "removed")
	assert.JSONEq(t, `{"alpha":"企业套餐"}`, PricingGroupRemark2JSONString())

	_, err := ParsePricingGroupConfiguration(
		`{"alpha":1}`,
		`{"alpha":true}`,
		`["alpha"]`,
		`{"alpha":{"mode":"active_channels"}}`,
		`{}`,
		`{"alpha":"备注"}`,
	)
	require.NoError(t, err)

	require.Error(t, UpdatePricingGroupRemarkByJSONString(
		`{"alpha":"`+strings.Repeat("a", MaxPricingGroupRemarkLength+1)+`"}`,
	))
}

func TestPricingGroupDisplayNameRoundTripAndFallback(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousDisplayNames := PricingGroupDisplayName2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupDisplayNameByJSONString(previousDisplayNames))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":2}`))
	require.NoError(t, UpdatePricingGroupDisplayNameByJSONString(
		`{"alpha":" 企业套餐 ","beta":"   ","removed":"旧名称"}`,
	))

	assert.Equal(t, "企业套餐", GetPricingGroupDisplayName("alpha"))
	assert.Equal(t, "企业套餐", GetPricingGroupDisplayNameOrName("alpha"))
	assert.Empty(t, GetPricingGroupDisplayName("beta"))
	assert.Equal(t, "beta", GetPricingGroupDisplayNameOrName("beta"))
	assert.Equal(t, "beta", GetPricingGroupDisplayNameOrName(" beta "))
	assert.NotContains(t, GetPricingGroupDisplayNameCopy(), "removed")
	assert.JSONEq(t, `{"alpha":"企业套餐"}`, PricingGroupDisplayName2JSONString())

	require.Error(t, UpdatePricingGroupDisplayNameByJSONString(
		`{"alpha":"`+strings.Repeat("a", MaxPricingGroupDisplayNameLength+1)+`"}`,
	))
}

func TestPricingGroupLogoTypeValidationAndSnapshot(t *testing.T) {
	previous := currentPricingGroupSnapshot()
	previousNames := GetPricingGroupDisplayNameCopy()
	t.Cleanup(func() {
		pricingGroupSnapshotValue.Store(previous)
		pricingGroupDisplayNamesValue.Store(previousNames)
	})
	parse := func(logos string) (*PricingGroupConfiguration, error) {
		return ParsePricingGroupConfiguration(
			`{"alpha":1}`, `{"alpha":true}`, `["alpha"]`, `{"alpha":{"mode":"follow_channels"}}`,
			`{}`, `{}`, `{}`, "", `{"alpha":"subscription"}`, logos,
		)
	}
	for _, value := range []string{`null`, `{}`, `{"other":14}`, `{"alpha":0}`, `{"alpha":28}`, `{"alpha":"14"}`} {
		_, err := parse(value)
		require.Error(t, err, value)
	}
	cfg, err := parse(`{"alpha":14}`)
	require.NoError(t, err)
	ApplyPricingGroupConfiguration(cfg)
	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":2}`))
	assert.Equal(t, map[string]int{"alpha": 14, "beta": 58}, GetPricingGroupLogoTypesCopy())
	assert.True(t, IsSubscriptionGroup("alpha"))
}

func TestParsePricingGroupConfigurationRequiresMatchingGroups(t *testing.T) {
	configuration, err := ParsePricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		`{"alpha":true,"beta":false}`,
		`["beta","alpha"]`,
		`{
			"alpha":{"mode":"fixed","retry_times":4},
			"beta":{"mode":"active_channels","retry_times":99}
			}`,
		`{}`,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"beta", "alpha"}, configuration.GroupOrder)
	assert.Equal(t, map[string]bool{"alpha": true, "beta": false}, configuration.GroupEnabled)
	assert.Equal(t, PricingGroupRetryPolicy{
		Mode:       PricingGroupRetryModeFollowChannels,
		RetryTimes: 0,
	}, configuration.RetryPolicies["beta"])

	for _, testCase := range []struct {
		name       string
		ratios     string
		enabled    string
		order      string
		policies   string
		strategies string
	}{
		{
			name:       "empty group name",
			ratios:     `{"":1}`,
			enabled:    `{"":true}`,
			order:      `[""]`,
			policies:   `{"":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
		{
			name:       "missing order entry",
			ratios:     `{"alpha":1,"beta":1}`,
			enabled:    `{"alpha":true,"beta":true}`,
			order:      `["alpha"]`,
			policies:   `{"alpha":{"mode":"fixed","retry_times":1},"beta":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
		{
			name:       "missing retry policy",
			ratios:     `{"alpha":1,"beta":1}`,
			enabled:    `{"alpha":true,"beta":true}`,
			order:      `["alpha","beta"]`,
			policies:   `{"alpha":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
		{
			name:       "unknown retry policy group",
			ratios:     `{"alpha":1}`,
			enabled:    `{"alpha":true}`,
			order:      `["alpha"]`,
			policies:   `{"unknown":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
		{
			name:       "missing enabled entry",
			ratios:     `{"alpha":1,"beta":1}`,
			enabled:    `{"alpha":true}`,
			order:      `["alpha","beta"]`,
			policies:   `{"alpha":{"mode":"fixed","retry_times":1},"beta":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
		{
			name:       "unknown enabled group",
			ratios:     `{"alpha":1}`,
			enabled:    `{"unknown":true}`,
			order:      `["alpha"]`,
			policies:   `{"alpha":{"mode":"fixed","retry_times":1}}`,
			strategies: `{}`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ParsePricingGroupConfiguration(testCase.ratios, testCase.enabled, testCase.order, testCase.policies, testCase.strategies)
			require.Error(t, err)
		})
	}
}

func TestParsePersistedPricingGroupConfigurationBuildsCompleteSnapshot(t *testing.T) {
	configuration, err := ParsePersistedPricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		"",
		`["retired","beta"]`,
		`{"alpha":{"mode":"fixed","retry_times":4},"beta":{"mode":"active_channels"}}`,
		`{
			"strategies":{"cheap":{"name":"低价","price_weight":65,"availability_weight":20,"load_weight":15}},
			"group_bindings":{"alpha":"cheap","beta":"cheap"}
		}`,
	)
	require.NoError(t, err)

	assert.Equal(t, []string{"beta", "alpha"}, configuration.GroupOrder)
	assert.Equal(t, map[string]bool{"alpha": true, "beta": true}, configuration.GroupEnabled)
	assert.Equal(t, map[string]PricingGroupRetryPolicy{
		"alpha": {Mode: PricingGroupRetryModeFixed, RetryTimes: 4},
		"beta":  {Mode: PricingGroupRetryModeFollowChannels},
	}, configuration.RetryPolicies)
}

func TestParsePersistedPricingGroupConfigurationRejectsInvalidStoredEnabledMap(t *testing.T) {
	_, err := ParsePersistedPricingGroupConfiguration(
		`{"alpha":1,"beta":2}`,
		`{"alpha":true}`,
		`["alpha","beta"]`,
		`{"alpha":{"mode":"fixed","retry_times":1},"beta":{"mode":"fixed","retry_times":1}}`,
		`{}`,
	)
	require.ErrorContains(t, err, "启用状态必须覆盖全部定价分组")
}

func TestPricingGroupRetryPolicyDefaultsToActiveChannels(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousPolicies := PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1}`))
	require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(`{}`))

	policy, exists := GetPricingGroupRetryPolicy("alpha")
	require.True(t, exists)
	assert.Equal(t, PricingGroupRetryPolicy{
		Mode: PricingGroupRetryModeFollowChannels,
	}, policy)

	_, exists = GetPricingGroupRetryPolicy("unknown")
	assert.False(t, exists)
}

func TestPricingGroupRoutingStrategyPresetsAndDefaults(t *testing.T) {
	assert.Equal(t, PricingGroupRoutingStrategy{
		Strategy:               PricingGroupRoutingStrategyPriceFirst,
		PriceWeight:            65,
		AvailabilityWeight:     20,
		LoadWeight:             15,
		TTFTWeight:             0,
		IQTestConfidenceWeight: 0,
	}, PricingGroupRoutingStrategyPreset(PricingGroupRoutingStrategyPriceFirst))
	assert.Equal(t, DefaultPricingGroupRoutingStrategy(), PricingGroupRoutingStrategyPreset("unknown"))

	previousRatios := GroupRatio2JSONString()
	previousOrder := PricingGroupOrder2JSONString()
	previousPolicies := PricingGroupRetryPolicy2JSONString()
	previousStrategies := PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupOrderByJSONString(previousOrder))
		require.NoError(t, UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
		require.NoError(t, UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1}`))
	require.NoError(t, UpdatePricingGroupRoutingStrategyByJSONString(`{}`))
	strategy, exists := GetPricingGroupRoutingStrategy("alpha")
	require.True(t, exists)
	assert.Equal(t, DefaultPricingGroupRoutingStrategy(), strategy)
}

func TestPricingGroupRoutingConfigurationCRUDValidation(t *testing.T) {
	valid := `{
		"strategies":{
			"balanced":{"name":"均衡","price_weight":40,"availability_weight":40,"load_weight":20},
			"custom":{"name":"企业稳定","price_weight":20,"availability_weight":65,"load_weight":15}
		},
		"group_bindings":{"alpha":"custom","beta":"balanced"}
	}`
	configuration, err := ParsePricingGroupRoutingConfiguration(valid, map[string]float64{"alpha": 1, "beta": 1})
	require.NoError(t, err)
	assert.Equal(t, "custom", configuration.GroupBindings["alpha"])
	assert.Equal(t, "企业稳定", configuration.Strategies["custom"].Name)

	for _, value := range []string{
		`{"strategies":{"bad":{"name":"错误","price_weight":-1,"availability_weight":20,"load_weight":20}},"group_bindings":{"alpha":"bad","beta":"bad"}}`,
		`{"strategies":{"zero":{"name":"零权重","price_weight":0,"availability_weight":0,"load_weight":0}},"group_bindings":{"alpha":"zero","beta":"zero"}}`,
		`{"strategies":{"one":{"name":"重复","price_weight":40,"availability_weight":40,"load_weight":20},"two":{"name":"重复","price_weight":20,"availability_weight":60,"load_weight":20}},"group_bindings":{"alpha":"one","beta":"two"}}`,
		`{"strategies":{"one":{"name":"存在","price_weight":40,"availability_weight":40,"load_weight":20}},"group_bindings":{"alpha":"missing","beta":"one"}}`,
		`{"strategies":{"one":{"name":"存在","price_weight":40,"availability_weight":40,"load_weight":20}},"group_bindings":{"alpha":"one"}}`,
		`{"alpha":{"strategy":"balanced","price_weight":40,"availability_weight":40,"load_weight":20}}`,
	} {
		_, err := ParsePricingGroupRoutingConfiguration(value, map[string]float64{"alpha": 1, "beta": 1})
		require.Error(t, err, value)
	}
}

func TestPricingGroupRoutingConfigurationSupportsTTFTWeight(t *testing.T) {
	configuration, err := ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"latency":{"name":"低延迟","price_weight":20,"availability_weight":20,"load_weight":10,"ttft_weight":20,"recent_test_ttft_weight":20,"iq_test_confidence_weight":10}},
		"group_bindings":{"alpha":"latency"}
	}`, map[string]float64{"alpha": 1})
	require.NoError(t, err)
	assert.Equal(t, float64(20), configuration.Strategies["latency"].TTFTWeight)
	assert.Equal(t, float64(20), configuration.Strategies["latency"].RecentTestTTFTWeight)
	assert.Equal(t, float64(10), configuration.Strategies["latency"].IQTestConfidenceWeight)

	// Existing persisted configurations omit ttft_weight and retain their
	// original three-weight total.
	legacy, err := ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"legacy":{"name":"旧策略","price_weight":40,"availability_weight":40,"load_weight":20}},
		"group_bindings":{"alpha":"legacy"}
	}`, map[string]float64{"alpha": 1})
	require.NoError(t, err)
	assert.Zero(t, legacy.Strategies["legacy"].TTFTWeight)
	assert.Zero(t, legacy.Strategies["legacy"].RecentTestTTFTWeight)
	assert.Zero(t, legacy.Strategies["legacy"].IQTestConfidenceWeight)
	assert.Zero(t, legacy.Strategies["legacy"].DailyCacheHitRateWeight)
	assert.False(t, legacy.Strategies["legacy"].UsesDailyCacheHitRate())
	assert.False(t, legacy.Strategies["legacy"].HasChannelLimits())

	_, err = ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"invalid":{"name":"无效","price_weight":30,"availability_weight":30,"load_weight":20,"recent_test_ttft_weight":-1}},
		"group_bindings":{"alpha":"invalid"}
	}`, map[string]float64{"alpha": 1})
	require.Error(t, err)
	_, err = ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"invalid":{"name":"无效","price_weight":30,"availability_weight":30,"load_weight":20,"iq_test_confidence_weight":-1}},
		"group_bindings":{"alpha":"invalid"}
	}`, map[string]float64{"alpha": 1})
	require.Error(t, err)
}

func TestPricingGroupRoutingConfigurationAcceptsRelativeWeights(t *testing.T) {
	configuration, err := ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"relative":{"name":"相对权重","price_weight":10,"availability_weight":10,"load_weight":1000}},
		"group_bindings":{"alpha":"relative"}
	}`, map[string]float64{"alpha": 1})
	require.NoError(t, err)
	assert.Equal(t, PricingGroupRoutingStrategy{
		Strategy: "relative", Name: "相对权重", PriceWeight: 10, AvailabilityWeight: 10, LoadWeight: 1000,
	}, configuration.Strategies["relative"])
}

func TestPricingGroupRoutingConfigurationRejectsDeletingReferencedStrategy(t *testing.T) {
	_, err := ParsePricingGroupRoutingConfiguration(`{
		"strategies":{"remaining":{"name":"保留","price_weight":40,"availability_weight":40,"load_weight":20}},
		"group_bindings":{"alpha":"deleted"}
	}`, map[string]float64{"alpha": 1})
	require.ErrorContains(t, err, "引用了不存在的策略")
}

func TestGetPricingGroupRoutingStrategyResolvesGroupBinding(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousStrategies := PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, UpdateGroupRatioByJSONString(`{"alpha":1,"beta":1}`))
	require.NoError(t, UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"shared":{"name":"共享策略","price_weight":55,"availability_weight":30,"load_weight":15,"min_daily_cache_hit_rate":62.5,"max_recent_test_ttft_ms":850.5}},
		"group_bindings":{"alpha":"shared","beta":"shared"}
	}`))

	alpha, alphaExists := GetPricingGroupRoutingStrategy("alpha")
	beta, betaExists := GetPricingGroupRoutingStrategy("beta")
	require.True(t, alphaExists)
	require.True(t, betaExists)
	assert.Equal(t, "shared", alpha.Strategy)
	assert.Equal(t, alpha, beta)
	require.NotNil(t, alpha.MinDailyCacheHitRate)
	require.NotNil(t, alpha.MaxRecentTestTTFTMs)
	*alpha.MinDailyCacheHitRate = 0
	*alpha.MaxRecentTestTTFTMs = 0
	shared, exists := GetPricingGroupRoutingStrategy("beta")
	require.True(t, exists)
	assert.Equal(t, 62.5, *shared.MinDailyCacheHitRate)
	assert.Equal(t, 850.5, *shared.MaxRecentTestTTFTMs)
}

func TestRoutingPriceMultiplierLimits(t *testing.T) {
	for _, tc := range []struct {
		bounds  string
		valid   bool
		allowed bool
	}{
		{`"min_price_multiplier":null,"max_price_multiplier":null`, true, true},
		{`"min_price_multiplier":1,"max_price_multiplier":1`, true, true},
		{`"min_price_multiplier":1.01`, true, false},
		{`"max_price_multiplier":0`, true, false},
		{`"max_price_multiplier":-1`, false, false},
		{`"min_price_multiplier":1,"max_price_multiplier":0.9`, false, false},
		{`"min_price_multiplier":1e400`, false, false},
	} {
		t.Run(tc.bounds, func(t *testing.T) {
			config, err := ParsePricingGroupRoutingConfiguration(
				`{"strategies":{"a":{"name":"限定倍率","price_weight":200,"availability_weight":0,"load_weight":0,`+tc.bounds+`}},"group_bindings":{"test":"a"}}`, nil)
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.allowed, config.Strategies["a"].AllowsPriceMultiplier(1, false))
		})
	}
	minPrice, maxPrice := 0.1, 0.8
	strategy := PricingGroupRoutingStrategy{MinPriceMultiplier: &minPrice, MaxPriceMultiplier: &maxPrice}
	assert.True(t, strategy.AllowsPriceMultiplier(1, true))
	assert.False(t, strategy.AllowsPriceMultiplier(0.05, true))
}

func TestRoutingCacheWeightAndMetricLimits(t *testing.T) {
	cfg, err := ParsePricingGroupRoutingConfiguration(`{
		"strategies":{
			"cache":{"name":"按缓存评分","price_weight":0,"availability_weight":0,"load_weight":0,"daily_cache_hit_rate_weight":2.5},
			"limits":{"name":"仅设阈值","price_weight":1,"availability_weight":0,"load_weight":0,"min_daily_cache_hit_rate":100,"max_recent_test_ttft_ms":0}
		},"group_bindings":{}
	}`, nil)
	require.NoError(t, err)
	cache := cfg.Strategies["cache"]
	assert.True(t, cache.UsesDailyCacheHitRate())
	assert.False(t, cache.HasChannelLimits())
	normalized, err := cache.WithNormalizedWeights()
	require.NoError(t, err)
	assert.Equal(t, 100.0, normalized.DailyCacheHitRateWeight)
	limits := cfg.Strategies["limits"]
	assert.True(t, limits.UsesDailyCacheHitRate())
	assert.True(t, limits.HasChannelLimits())
	require.NotNil(t, limits.MinDailyCacheHitRate)
	require.NotNil(t, limits.MaxRecentTestTTFTMs)
	assert.Equal(t, 100.0, *limits.MinDailyCacheHitRate)
	assert.Zero(t, *limits.MaxRecentTestTTFTMs)

	for _, invalid := range []string{
		`"daily_cache_hit_rate_weight":-1`,
		`"min_daily_cache_hit_rate":-0.1`,
		`"min_daily_cache_hit_rate":100.1`,
		`"max_recent_test_ttft_ms":-0.1`,
	} {
		_, err := ParsePricingGroupRoutingConfiguration(
			`{"strategies":{"a":{"name":"无效","price_weight":1,"availability_weight":0,"load_weight":0,`+invalid+`}},"group_bindings":{}}`, nil)
		require.Error(t, err, invalid)
	}
}
