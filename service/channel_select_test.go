package service

import (
	"math"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetDynamicScheduleStates() {
	dynamicGroupScheduleState.Lock()
	dynamicGroupScheduleState.current = make(map[string]float64)
	dynamicGroupScheduleState.Unlock()
	dynamicScheduleState.Lock()
	dynamicScheduleState.current = make(map[string]float64)
	dynamicScheduleState.Unlock()
}

func setupChannelRoute(t *testing.T) []model.Channel {
	t.Helper()
	resetDynamicScheduleStates()
	require.NoError(t, model.DB.AutoMigrate(&model.Ability{}, &model.BillingGroupRoute{}, &model.BillingGroupChannel{}))
	for _, table := range []string{"channel_pricing_groups", "billing_group_channels", "billing_group_routes", "abilities", "channels"} {
		require.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
	}
	channelRetries := 1
	channelNoRetries := 0
	channels := []model.Channel{
		{Id: 92001, Name: "Claude Pro", Key: "pro", Status: common.ChannelStatusEnabled, Models: "claude-test", Group: "1", UpstreamMaxRetries: &channelRetries},
		{Id: 92002, Name: "Claude Official", Key: "official", Status: common.ChannelStatusEnabled, Models: "claude-test", Group: "1", UpstreamMaxRetries: &channelNoRetries},
	}
	require.NoError(t, model.DB.Create(&channels).Error)
	for _, channel := range channels {
		require.NoError(t, model.DB.Create(&model.Ability{Group: "1", Model: "claude-test", ChannelId: channel.Id, Enabled: true}).Error)
	}
	route := model.BillingGroupRoute{Id: 81, BillingGroup: "1", Name: "Claude", Enabled: true}
	require.NoError(t, model.DB.Create(&route).Error)
	require.NoError(t, model.DB.Create(&[]model.BillingGroupChannel{
		{BillingGroupRouteId: route.Id, ChannelId: channels[0].Id, Priority: 1, Enabled: true},
		{BillingGroupRouteId: route.Id, ChannelId: channels[1].Id, Priority: 2, Enabled: true},
	}).Error)
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	model.InitChannelCache()
	t.Cleanup(func() {
		resetDynamicScheduleStates()
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		for _, table := range []string{"billing_group_channels", "billing_group_routes", "abilities", "channels"} {
			_ = model.DB.Exec("DELETE FROM " + table).Error
		}
	})
	return channels
}

func TestConfiguredRouteRetriesChannelThenSwitchesInOrder(t *testing.T) {
	channels := setupChannelRoute(t)
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}

	first, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, "1", group)
	assert.Equal(t, channels[0].Id, first.Id)

	param.MarkChannelAttempted(first.Id)
	param.HandleChannelFailure(first.Id, "retry_channel")
	require.True(t, param.HasNextRetry())
	require.True(t, param.AdvanceRetry())
	second, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	assert.Equal(t, channels[0].Id, second.Id)

	param.MarkChannelAttempted(second.Id)
	param.HandleChannelFailure(second.Id, "retry_channel")
	require.True(t, param.AdvanceRetry())
	third, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	assert.Equal(t, channels[1].Id, third.Id)

	param.MarkChannelAttempted(third.Id)
	assert.False(t, param.HasNextRetry())
}

func TestConfiguredRouteSwitchActionSkipsRemainingChannelAttempts(t *testing.T) {
	channels := setupChannelRoute(t)
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}

	first, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, channels[0].Id, first.Id)

	param.MarkChannelAttempted(first.Id)
	param.HandleChannelFailure(first.Id, "switch_channel")
	require.True(t, param.AdvanceRetry())
	second, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, channels[1].Id, second.Id)
}

func TestCrossGroupRetryRequiresTokenPermission(t *testing.T) {
	setupChannelRoute(t)
	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "missing"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, false)
	param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	param.ExcludeChannel(channel.Id)
	param.ExcludeChannel(92002)
	param.MarkAttempted()
	assert.False(t, param.AdvanceRetry())
}

func TestRuntimeRoutingRejectsDisabledPricingGroup(t *testing.T) {
	channels := setupChannelRoute(t)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousEnabled))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"1":false}`))

	param := &RetryParam{TokenGroup: "1", ModelName: "claude-test"}
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	assert.Nil(t, channel)
	require.ErrorContains(t, err, "pricing group is disabled")

	adminParam := &RetryParam{TokenGroup: "1", ModelName: "claude-test", AllowDisabledPricingGroups: true}
	channel, group, err := CacheGetRandomSatisfiedChannel(adminParam)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, "1", group)

	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     "3",
		Model:     "claude-test",
		ChannelId: channels[0].Id,
		Enabled:   true,
	}).Error)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1,"3":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"1":false,"3":true}`))
	model.InitChannelCache()
	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "3"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	autoParam := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test"}
	channel, group, err = CacheGetRandomSatisfiedChannel(autoParam)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, "3", group)
}

func TestRuntimeRoutingAllowsEntitledDisabledSubscriptionGroup(t *testing.T) {
	channels := setupChannelRoute(t)
	original := ratio_setting.PricingGroupConfiguration{
		GroupRatios: ratio_setting.GetGroupRatioCopy(), GroupTypes: ratio_setting.GetPricingGroupTypesCopy(), GroupIDs: ratio_setting.GetPricingGroupIDsCopy(),
		GroupEnabled: ratio_setting.GetPricingGroupEnabledCopy(), GroupOrder: ratio_setting.GetPricingGroupOrder(),
		GroupRemarks: ratio_setting.GetPricingGroupRemarkCopy(), GroupDisplayNames: ratio_setting.GetPricingGroupDisplayNameCopy(),
		RoutingStrategies: ratio_setting.GetPricingGroupRoutingStrategyCopy(), RoutingStrategyBindings: ratio_setting.GetPricingGroupRoutingStrategyBindingsCopy(),
		RetryPolicies: ratio_setting.GetPricingGroupRetryPolicyCopy(),
	}
	var err error
	original.GroupModelAllowlist, err = ratio_setting.ParsePricingGroupModelAllowlist(ratio_setting.PricingGroupModelAllowlist2JSONString(), original.GroupRatios)
	require.NoError(t, err)
	t.Cleanup(func() { ratio_setting.ApplyPricingGroupConfiguration(&original) })

	configuration := original
	configuration.GroupRatios = make(map[string]float64, len(original.GroupRatios)+1)
	for key, value := range original.GroupRatios {
		configuration.GroupRatios[key] = value
	}
	configuration.GroupTypes = make(map[string]string, len(original.GroupTypes)+1)
	for key, value := range original.GroupTypes {
		configuration.GroupTypes[key] = value
	}
	configuration.GroupIDs = make(map[string]int, len(original.GroupIDs)+1)
	for key, value := range original.GroupIDs {
		configuration.GroupIDs[key] = value
	}
	configuration.GroupEnabled = make(map[string]bool, len(original.GroupEnabled)+1)
	for key, value := range original.GroupEnabled {
		configuration.GroupEnabled[key] = value
	}
	configuration.GroupModelAllowlist = make(map[string][]string, len(original.GroupModelAllowlist))
	for key, value := range original.GroupModelAllowlist {
		configuration.GroupModelAllowlist[key] = value
	}
	configuration.GroupOrder = append([]string(nil), original.GroupOrder...)
	configuration.GroupRatios["9041"] = 1
	configuration.GroupTypes["9041"] = ratio_setting.PricingGroupTypeSubscription
	configuration.GroupIDs["9041"] = 9041
	configuration.GroupEnabled["9041"] = false
	configuration.GroupOrder = append(configuration.GroupOrder, "9041")
	require.NoError(t, model.DB.Create(&model.Ability{Group: "9041", Model: "claude-test", ChannelId: channels[0].Id, Enabled: true}).Error)
	model.InitChannelCache()
	ratio_setting.ApplyPricingGroupConfiguration(&configuration)

	param := &RetryParam{TokenGroup: "9041", ModelName: "claude-test"}
	channel, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, "9041", group)
	assert.Equal(t, channels[0].Id, channel.Id)

	ctx, _ := gin.CreateTestContext(nil)
	pinned, err := ResolvePinnedPricingGroup(ctx, "9041", "claude-test", channels[0].Id, "")
	require.NoError(t, err)
	assert.Equal(t, "9041", pinned)
}

func TestPricingGroupModelAllowlistControlsSelectionAndRetry(t *testing.T) {
	channels := setupChannelRoute(t)
	previousAllowlist := ratio_setting.PricingGroupModelAllowlist2JSONString()
	previousRatios := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(previousAllowlist))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1,"2":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{"1":["another-model"],"2":["claude-test"]}`))
	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     "2",
		Model:     "claude-test",
		ChannelId: channels[0].Id,
		Enabled:   true,
	}).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "2"})
	param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test"}
	selected, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[0].Id, selected.Id)
	assert.Equal(t, "2", group)

	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	param.MarkChannelAttempted(selected.Id)
	param.HandleChannelFailure(selected.Id, "switch_channel")
	assert.False(t, param.HasNextRetry())
	assert.False(t, param.AdvanceRetry())

	pinnedGroup, err := ResolvePinnedPricingGroup(ctx, "auto", "claude-test", channels[0].Id, "1")
	require.NoError(t, err)
	assert.Equal(t, "2", pinnedGroup)
	_, err = ResolvePinnedPricingGroup(ctx, "auto", "claude-test", channels[1].Id, "1")
	assert.ErrorIs(t, err, ErrPricingGroupModelForbidden)
}

func TestCrossGroupRetryExhaustsEarlierGroupsFirst(t *testing.T) {
	channels := setupChannelRoute(t)
	cheaperChannel := model.Channel{
		Id:                  92003,
		Name:                "Economy",
		Key:                 "2",
		Status:              common.ChannelStatusEnabled,
		Models:              "claude-test",
		Group:               "2",
		PriceMultiplier:     0.1,
		PriceMultiplierMode: model.ChannelPriceMultiplierModeUSD,
	}
	require.NoError(t, model.DB.Create(&cheaperChannel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     "2",
		Model:     "claude-test",
		ChannelId: cheaperChannel.Id,
		Enabled:   true,
	}).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "2"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}

	first, firstGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, cheaperChannel.Id, first.Id)
	assert.Equal(t, "2", firstGroup)

	param.MarkChannelAttempted(first.Id)
	param.HandleChannelFailure(first.Id, "switch_channel")
	require.True(t, param.AdvanceRetry())

	second, secondGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, channels[0].Id, second.Id)
	assert.Equal(t, "1", secondGroup)

	param.MarkChannelAttempted(second.Id)
	param.HandleChannelFailure(second.Id, "switch_channel")
	require.True(t, param.AdvanceRetry())

	third, thirdGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, third)
	assert.Equal(t, channels[1].Id, third.Id)
	assert.Equal(t, "1", thirdGroup)
}

func TestCrossGroupRetryUsesIndependentPricingGroupRetryBudgets(t *testing.T) {
	channels := setupChannelRoute(t)
	economyChannel := model.Channel{
		Id:     92003,
		Name:   "Economy",
		Key:    "2",
		Status: common.ChannelStatusEnabled,
		Models: "claude-test",
		Group:  "2",
	}
	require.NoError(t, model.DB.Create(&economyChannel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     "2",
		Model:     "claude-test",
		ChannelId: economyChannel.Id,
		Enabled:   true,
	}).Error)
	economyRoute := model.BillingGroupRoute{
		Id:           82,
		BillingGroup: "2",
		Name:         "Economy",
		Enabled:      true,
	}
	require.NoError(t, model.DB.Create(&economyRoute).Error)
	require.NoError(t, model.DB.Create(&model.BillingGroupChannel{
		BillingGroupRouteId: economyRoute.Id,
		ChannelId:           economyChannel.Id,
		Priority:            100,
		Enabled:             true,
	}).Error)
	previousPolicies := ratio_setting.PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"fixed","retry_times":1},"2":{"mode":"fixed","retry_times":0}}`,
	))
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "2"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}

	for _, expectedChannelID := range []int{channels[0].Id, channels[1].Id} {
		channel, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel)
		assert.Equal(t, expectedChannelID, channel.Id)
		assert.Equal(t, "1", group)
		param.MarkChannelAttempted(channel.Id)
		param.HandleChannelFailure(channel.Id, "switch_channel")
		require.True(t, param.HasNextRetry())
		require.True(t, param.AdvanceRetry())
	}

	channel, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, economyChannel.Id, channel.Id)
	assert.Equal(t, "2", group)
	assert.Equal(t, 2, param.groupAttemptCounts["1"])
	assert.Zero(t, param.groupAttemptCounts["2"])
}

func TestConfiguredRouteWithoutMemoryCacheUsesDynamicScoreBeforeRouteOrder(t *testing.T) {
	channels := setupChannelRoute(t)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("price_multiplier", 100).Error)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[1].Id).Update("price_multiplier", 0.1).Error)
	common.MemoryCacheEnabled = false
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}

	first, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, channels[1].Id, first.Id)

	param.ExcludeChannel(first.Id)
	second, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, channels[0].Id, second.Id)
}

func TestConfiguredRouteDynamicSignalsWinOverRoutePriority(t *testing.T) {
	channels := setupChannelRoute(t)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("price_multiplier", 100).Error)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[1].Id).Update("price_multiplier", 0.1).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}

	selected, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[1].Id, selected.Id)
}

func TestConfiguredRouteExcludesDisabledMember(t *testing.T) {
	channels := setupChannelRoute(t)
	require.NoError(t, model.DB.Model(&model.BillingGroupChannel{}).
		Where("billing_group_route_id = ? AND channel_id = ?", 81, channels[0].Id).
		Update("enabled", false).Error)
	model.InitChannelCache()
	ctx, _ := gin.CreateTestContext(nil)
	selected, _, err := CacheGetRandomSatisfiedChannel(&RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"})
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[1].Id, selected.Id)
}

func TestEqualChannelsRotateWithAndWithoutRoute(t *testing.T) {
	for _, mode := range []string{"configured", "unconfigured"} {
		t.Run(mode, func(t *testing.T) {
			channels := setupChannelRoute(t)
			if mode == "unconfigured" {
				require.NoError(t, model.DB.Exec("DELETE FROM billing_group_channels").Error)
				require.NoError(t, model.DB.Exec("DELETE FROM billing_group_routes").Error)
				model.InitChannelCache()
			}
			var ids []int
			for range 2 {
				ctx, _ := gin.CreateTestContext(nil)
				param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
				selected, _, err := CacheGetRandomSatisfiedChannel(param)
				require.NoError(t, err)
				require.NotNil(t, selected)
				param.MarkChannelAttempted(selected.Id)
				ids = append(ids, selected.Id)
			}
			assert.ElementsMatch(t, []int{channels[0].Id, channels[1].Id}, ids)
		})
	}
}

func TestMarkChannelAttemptedInitializesDefaultBudget(t *testing.T) {
	param := &RetryParam{}

	assert.NotPanics(t, func() { param.MarkChannelAttempted(92001) })
	assert.Equal(t, 1, param.attemptCounts[92001])
	assert.Equal(t, model.DefaultChannelUpstreamMaxRetries+1, param.channelLimits[92001])
}

func TestFollowChannelRetryPolicyUsesRequestScopedChannelBudget(t *testing.T) {
	channels := setupChannelRoute(t)
	previousPolicies := ratio_setting.PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"follow_channels","retry_times":0}}`,
	))

	param := &RetryParam{TokenGroup: "1", ModelName: "claude-test", RequestPath: "/v1/messages"}
	limit, configured := param.groupRetryLimit("1")
	require.True(t, configured)
	assert.Equal(t, 3, limit)

	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[1].Id).Update("status", common.ChannelStatusManuallyDisabled).Error)
	model.InitChannelCache()
	cachedLimit, configured := param.groupRetryLimit("1")
	require.True(t, configured)
	assert.Equal(t, 3, cachedLimit)

	newRequest := &RetryParam{TokenGroup: "1", ModelName: "claude-test", RequestPath: "/v1/messages"}
	newLimit, configured := newRequest.groupRetryLimit("1")
	require.True(t, configured)
	assert.Equal(t, 2, newLimit)
}

func TestFollowChannelRetryPolicySumsChannelBudgets(t *testing.T) {
	channels := setupChannelRoute(t)
	previousPolicies := ratio_setting.PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"follow_channels","retry_times":0}}`,
	))
	require.NoError(t, model.DB.Model(&model.Channel{}).
		Where("id = ?", channels[0].Id).
		Update("upstream_max_retries", 2).Error)
	model.InitChannelCache()

	param := &RetryParam{TokenGroup: "1", ModelName: "claude-test", RequestPath: "/v1/messages"}
	limit, configured := param.groupRetryLimit("1")

	require.True(t, configured)
	// Channel 1 contributes 1 + 2 attempts and channel 2 contributes 1.
	assert.Equal(t, 4, limit)
}

func TestFollowChannelRetryPolicyCountsOnlyConfiguredRouteChannels(t *testing.T) {
	channels := setupChannelRoute(t)
	previousPolicies := ratio_setting.PricingGroupRetryPolicy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(previousPolicies))
	})
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"follow_channels","retry_times":0}}`,
	))
	require.NoError(t, model.DB.Model(&model.Channel{}).
		Where("id = ?", channels[0].Id).
		Update("upstream_max_retries", 2).Error)
	require.NoError(t, model.DB.Model(&model.BillingGroupChannel{}).
		Where("billing_group_route_id = ? AND channel_id = ?", 81, channels[1].Id).
		Update("enabled", false).Error)
	model.InitChannelCache()

	param := &RetryParam{TokenGroup: "1", ModelName: "claude-test", RequestPath: "/v1/messages"}
	limit, configured := param.groupRetryLimit("1")

	require.True(t, configured)
	assert.Equal(t, 3, limit)
}

func TestUnconfiguredRouteHonorsChannelRetryBudget(t *testing.T) {
	channels := setupChannelRoute(t)
	// Remove the optional billing-group route so the selector must rely on the
	// channel-level retry setting. The default runtime policy must not truncate
	// an explicitly larger channel budget.
	require.NoError(t, model.DB.Exec("DELETE FROM billing_group_channels").Error)
	require.NoError(t, model.DB.Exec("DELETE FROM billing_group_routes").Error)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("upstream_max_retries", 10).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
	param.ExcludeChannel(channels[1].Id)
	for attempt := 1; attempt <= 11; attempt++ {
		channel, _, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel)
		assert.Equal(t, channels[0].Id, channel.Id)
		param.MarkChannelAttempted(channel.Id)
		if attempt < 11 {
			require.True(t, param.HasNextRetry(), "attempt %d should still have the channel retry budget", attempt)
			require.True(t, param.AdvanceRetry())
		} else {
			assert.False(t, param.HasNextRetry())
		}
	}
}

func TestDynamicCandidateRanking(t *testing.T) {
	force := true
	notForced := false
	base := &model.Channel{Id: 1, PriceMultiplier: 1, PriceMultiplierMode: model.ChannelPriceMultiplierModeUSD, Last24hProbeSuccessRate: 90, Last24hProbeSampleCount: 100, ForcePriority: &notForced}

	t.Run("cross-group force wins before price", func(t *testing.T) {
		forced := *base
		forced.Id = 2
		forced.PriceMultiplier = 100
		forced.ForcePriority = &force
		forced.ForcePriorityScope = model.ChannelForcePriorityScopeCrossGroup
		assert.True(t, dynamicCandidateLess(
			dynamicChannelCandidate{channel: &forced, groupIndex: 1},
			dynamicChannelCandidate{channel: base, groupIndex: 0},
		))
	})

	t.Run("price multiplier is compared without currency conversion", func(t *testing.T) {
		cny := *base
		cny.Id = 2
		cny.PriceMultiplier = 6
		cny.PriceMultiplierMode = model.ChannelPriceMultiplierModeCNY
		assert.True(t, dynamicCandidateLess(
			dynamicChannelCandidate{channel: base},
			dynamicChannelCandidate{channel: &cny},
		))
	})

	t.Run("probe rate breaks equal-cost ties", func(t *testing.T) {
		healthier := *base
		healthier.Id = 2
		healthier.Last24hProbeSuccessRate = 99
		assert.True(t, dynamicCandidateLess(
			dynamicChannelCandidate{channel: &healthier},
			dynamicChannelCandidate{channel: base},
		))
	})

	t.Run("group-scoped force does not overtake an earlier group", func(t *testing.T) {
		laterForced := *base
		laterForced.Id = 2
		laterForced.PriceMultiplier = 0.1
		laterForced.Last24hProbeSuccessRate = 100
		laterForced.ForcePriority = &force
		laterForced.ForcePriorityScope = model.ChannelForcePriorityScopeGroup
		assert.True(t, dynamicCandidateLess(
			dynamicChannelCandidate{channel: base, groupIndex: 0},
			dynamicChannelCandidate{channel: &laterForced, groupIndex: 1},
		))
	})

	t.Run("group-scoped force wins before price within one group", func(t *testing.T) {
		forced := *base
		forced.Id = 2
		forced.PriceMultiplier = 100
		forced.Last24hProbeSuccessRate = 1
		forced.ForcePriority = &force
		forced.ForcePriorityScope = model.ChannelForcePriorityScopeGroup
		assert.True(t, dynamicCandidateLess(
			dynamicChannelCandidate{channel: &forced, groupIndex: 0},
			dynamicChannelCandidate{channel: base, groupIndex: 0},
		))
	})
}

func TestForcePriorityLayerWinsOverHigherDynamicScore(t *testing.T) {
	forced := true
	normal := false
	forcedChannel := &model.Channel{
		Id:                      93901,
		PriceMultiplier:         10,
		Last24hProbeSuccessRate: 10,
		Last24hProbeSampleCount: 100,
		ForcePriority:           &forced,
	}
	normalChannel := &model.Channel{
		Id:                      93902,
		PriceMultiplier:         0.1,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
		ForcePriority:           &normal,
	}
	candidates := []dynamicChannelCandidate{
		{channel: forcedChannel, group: "forced", groupIndex: 0},
		{channel: normalChannel, group: "forced", groupIndex: 0},
	}
	annotateDynamicCandidateScores(candidates)
	assert.Less(t, candidates[0].score, candidates[1].score)
	ranked := rankDynamicCandidateOrder(candidates)
	require.Len(t, ranked, 1)
	assert.Equal(t, forcedChannel.Id, ranked[0].channel.Id)
}

func TestDynamicGroupScoreIgnoresNormalChannelsWhenForceLayerIsActive(t *testing.T) {
	forced := true
	normal := false
	forcedGroup := &model.Channel{
		Id:                      93911,
		PriceMultiplier:         10,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
		ForcePriority:           &forced,
		ForcePriorityScope:      model.ChannelForcePriorityScopeCrossGroup,
	}
	otherForcedGroup := &model.Channel{
		Id:                      93912,
		PriceMultiplier:         20,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
		ForcePriority:           &forced,
		ForcePriorityScope:      model.ChannelForcePriorityScopeCrossGroup,
	}
	normalChannel := &model.Channel{
		Id:                      93913,
		PriceMultiplier:         1,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
		ForcePriority:           &normal,
	}
	grouped := [][]dynamicChannelCandidate{
		{
			{channel: forcedGroup, group: "forced", groupIndex: 0},
			{channel: normalChannel, group: "forced", groupIndex: 0},
		},
		{{channel: otherForcedGroup, group: "other", groupIndex: 1}},
	}

	selected := selectDynamicGroupIndex(nil, grouped, []int{0, 1}, false)
	assert.Equal(t, 0, selected)
}

func TestRoutingReusesConcurrencyOnlyWithinOneSelection(t *testing.T) {
	channels := setupChannelRoute(t)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("max_concurrency", 1).Error)
	model.InitChannelCache()
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
	param.ExcludeChannel(channels[1].Id)
	candidates := param.availableCandidates(false)
	require.Len(t, candidates, 1)

	// A competing request changes the load only for subsequent selections.
	t.Cleanup(BeginChannelRequest(channels[0].Id))
	strategy := ratio_setting.PricingGroupRoutingStrategy{Strategy: "load", LoadWeight: 100}
	assert.Equal(t, 100.0, dynamicCandidateScore(candidates[0], 1, strategy))
	assert.Equal(t, 100.0, dynamicGroupScore(candidates, 1, strategy))
	next := param.availableCandidates(false)
	require.Len(t, next, 1)
	assert.Equal(t, 0.0, dynamicCandidateScore(next[0], 1, strategy))
	assert.Equal(t, 0.0, dynamicGroupScore(next, 1, strategy))
}

func TestDynamicCandidateScoreUsesAvailabilityPriorAndLoad(t *testing.T) {
	maxConcurrency := 10
	lowLoad := &model.Channel{
		Id:                      93001,
		PriceMultiplier:         1,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
		MaxConcurrency:          &maxConcurrency,
	}
	highLoad := *lowLoad
	highLoad.Id = 93002
	highLoad.Last24hProbeSuccessRate = 50
	highLoad.Last24hProbeSampleCount = 1
	for range 9 {
		t.Cleanup(BeginChannelRequest(highLoad.Id))
	}
	strategy := ratio_setting.DefaultPricingGroupRoutingStrategy()

	lowScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: lowLoad},
		1,
		strategy,
	)
	highScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: &highLoad},
		1,
		strategy,
	)
	assert.Greater(t, lowScore, highScore)
	assert.InDelta(t, 79.82, highScore, 0.01)
}

func TestDynamicGroupScoreUsesAggregateCapacity(t *testing.T) {
	smallLimit, largeLimit := 10, 100
	strategy := ratio_setting.DefaultPricingGroupRoutingStrategy()
	for range 10 {
		t.Cleanup(BeginChannelRequest(94101))
	}
	score := dynamicGroupScore([]dynamicChannelCandidate{
		{
			channel:         &model.Channel{Id: 94101, PriceMultiplier: 1, Last24hProbeSuccessRate: 95, Last24hProbeSampleCount: 100, MaxConcurrency: &smallLimit},
			routeConfigured: true,
		},
		{
			channel:         &model.Channel{Id: 94102, PriceMultiplier: 1, Last24hProbeSuccessRate: 95, Last24hProbeSampleCount: 100, MaxConcurrency: &largeLimit},
			routeConfigured: true,
		},
	}, 1, strategy)

	// With 10 of 110 slots in use, the expected score is 40% price + 40% availability + 20% load.
	assert.InDelta(t, 96.18, score, 0.02)
}

func TestDynamicRoutingStrategiesChangeCandidatePreference(t *testing.T) {
	cheapUnstable := &model.Channel{
		Id:                      94111,
		PriceMultiplier:         1,
		Last24hProbeSuccessRate: 50,
		Last24hProbeSampleCount: 100,
	}
	expensiveStable := &model.Channel{
		Id:                      94112,
		PriceMultiplier:         1.2,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
	}
	priceFirst := ratio_setting.PricingGroupRoutingStrategyPreset(ratio_setting.PricingGroupRoutingStrategyPriceFirst)
	stable := ratio_setting.PricingGroupRoutingStrategyPreset(ratio_setting.PricingGroupRoutingStrategyStable)

	cheapPriceFirst := dynamicCandidateScore(dynamicChannelCandidate{channel: cheapUnstable}, 1, priceFirst)
	stablePriceFirst := dynamicCandidateScore(dynamicChannelCandidate{channel: expensiveStable}, 1, priceFirst)
	cheapStable := dynamicCandidateScore(dynamicChannelCandidate{channel: cheapUnstable}, 1, stable)
	stableStable := dynamicCandidateScore(dynamicChannelCandidate{channel: expensiveStable}, 1, stable)

	assert.Greater(t, cheapPriceFirst, stablePriceFirst)
	assert.Greater(t, stableStable, cheapStable)
}

func TestDynamicRoutingUsesConfiguredStrategyWeights(t *testing.T) {
	cheapUnstable := &model.Channel{
		Id:                      94113,
		PriceMultiplier:         1,
		Last24hProbeSuccessRate: 50,
		Last24hProbeSampleCount: 100,
	}
	expensiveStable := &model.Channel{
		Id:                      94114,
		PriceMultiplier:         1.1,
		Last24hProbeSuccessRate: 100,
		Last24hProbeSampleCount: 100,
	}

	priceHeavy := ratio_setting.PricingGroupRoutingStrategy{
		Strategy:           "custom_price_heavy",
		PriceWeight:        100,
		AvailabilityWeight: 0,
		LoadWeight:         0,
	}
	availabilityHeavy := ratio_setting.PricingGroupRoutingStrategy{
		Strategy:           "custom_availability_heavy",
		PriceWeight:        0,
		AvailabilityWeight: 100,
		LoadWeight:         0,
	}

	cheapPriceScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: cheapUnstable},
		1,
		priceHeavy,
	)
	expensivePriceScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: expensiveStable},
		1,
		priceHeavy,
	)
	cheapAvailabilityScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: cheapUnstable},
		1,
		availabilityHeavy,
	)
	expensiveAvailabilityScore := dynamicCandidateScore(
		dynamicChannelCandidate{channel: expensiveStable},
		1,
		availabilityHeavy,
	)

	assert.Greater(t, cheapPriceScore, expensivePriceScore)
	assert.Greater(t, expensiveAvailabilityScore, cheapAvailabilityScore)
}

func TestDynamicRoutingNormalizesRelativeStrategyWeights(t *testing.T) {
	confidence := 0.25
	candidate := dynamicChannelCandidate{
		channel:         &model.Channel{PriceMultiplier: 1, IQTestConfidence: &confidence},
		routeConfigured: true,
	}
	for _, tc := range []struct {
		name      string
		price, iq float64
	}{
		{"below 100", 1, 3},
		{"percentage", 25, 75},
		{"above 100", 200, 600},
		{"sum exceeds float64", 5e307, 1.5e308},
	} {
		t.Run(tc.name, func(t *testing.T) {
			strategy := ratio_setting.PricingGroupRoutingStrategy{
				Strategy: "relative", PriceWeight: tc.price, IQTestConfidenceWeight: tc.iq,
			}
			// 25 points for price plus 75 points weighted by 0.25 confidence.
			assert.InDelta(t, 43.75, dynamicCandidateScore(candidate, 1, strategy), 1e-9)
			assert.InDelta(t, 43.75, dynamicGroupScore([]dynamicChannelCandidate{candidate}, 1, strategy), 1e-9)
		})
	}
}

func TestDynamicRoutingUsesTTFTWeightAndNeutralMissingSamples(t *testing.T) {
	fast := &model.Channel{Id: 94115, Last24hAverageTTFTMs: 100}
	slow := &model.Channel{Id: 94116, Last24hAverageTTFTMs: 200}
	missing := &model.Channel{Id: 94117}
	strategy := ratio_setting.PricingGroupRoutingStrategy{
		Strategy:           "custom_ttft_only",
		PriceWeight:        0,
		AvailabilityWeight: 0,
		LoadWeight:         0,
		TTFTWeight:         100,
	}
	candidates := []dynamicChannelCandidate{
		{channel: fast},
		{channel: slow},
		{channel: missing},
	}
	baseline := dynamicTTFTBaseline(candidates)
	fastScore := dynamicCandidateScore(candidates[0], 1, strategy, baseline)
	slowScore := dynamicCandidateScore(candidates[1], 1, strategy, baseline)
	missingScore := dynamicCandidateScore(candidates[2], 1, strategy, baseline)

	assert.Greater(t, fastScore, slowScore)
	assert.InDelta(t, 100, fastScore, 0.0001)
	assert.InDelta(t, 50, slowScore, 0.0001)
	assert.InDelta(t, 50, missingScore, 0.0001)

	groupScore := dynamicGroupScore(candidates[:2], 1, strategy)
	assert.InDelta(t, 75, groupScore, 0.0001)
}

func TestDynamicRoutingUsesRecentTestTTFTWeightAndNeutralMissingSamples(t *testing.T) {
	fast := &model.Channel{Id: 94118, LastTestTTFTMs: 80}
	slow := &model.Channel{Id: 94119, LastTestTTFTMs: 160}
	missing := &model.Channel{Id: 94120}
	strategy := ratio_setting.PricingGroupRoutingStrategy{
		Strategy:             "custom_recent_ttft_only",
		PriceWeight:          0,
		AvailabilityWeight:   0,
		LoadWeight:           0,
		TTFTWeight:           0,
		RecentTestTTFTWeight: 100,
	}
	candidates := []dynamicChannelCandidate{
		{channel: fast},
		{channel: slow},
		{channel: missing},
	}
	baseline := dynamicRecentTestTTFTBaseline(candidates)
	fastScore := dynamicCandidateScore(candidates[0], 1, strategy, math.Inf(1), baseline)
	slowScore := dynamicCandidateScore(candidates[1], 1, strategy, math.Inf(1), baseline)
	missingScore := dynamicCandidateScore(candidates[2], 1, strategy, math.Inf(1), baseline)

	assert.Greater(t, fastScore, slowScore)
	assert.InDelta(t, 100, fastScore, 0.0001)
	assert.InDelta(t, 50, slowScore, 0.0001)
	assert.InDelta(t, 50, missingScore, 0.0001)
	assert.InDelta(t, 75, dynamicGroupScore(candidates[:2], 1, strategy, math.Inf(1), baseline), 0.0001)
}

func TestDynamicRoutingScoresDailyCacheHitsForChannelsAndGroups(t *testing.T) {
	strategy := ratio_setting.PricingGroupRoutingStrategy{Strategy: "cache", DailyCacheHitRateWeight: 3}
	candidates := []dynamicChannelCandidate{
		{channel: &model.Channel{DailyCacheInputTokens: common.GetPointer(int64(200)), DailyCacheReadTokens: common.GetPointer(int64(150))}},
		{channel: &model.Channel{DailyCacheInputTokens: common.GetPointer(int64(10)), DailyCacheReadTokens: common.GetPointer(int64(0))}},
		{channel: &model.Channel{}},
		{channel: &model.Channel{DailyCacheInputTokens: common.GetPointer(int64(0)), DailyCacheReadTokens: common.GetPointer(int64(0))}},
	}
	for i, expected := range []float64{75, 0, 50, 50} {
		assert.InDelta(t, expected, dynamicCandidateScore(candidates[i], 1, strategy), 1e-9)
	}
	assert.InDelta(t, 43.75, dynamicGroupScore(candidates, 1, strategy), 1e-9)
}

func TestDynamicRoutingUsesIQTestConfidenceWeightAndNeutralMissingData(t *testing.T) {
	confidence := 0.25
	measured := &model.Channel{Id: 94121, IQTestConfidence: &confidence}
	missing := &model.Channel{Id: 94122}
	strategy := ratio_setting.PricingGroupRoutingStrategy{
		Strategy:               "iq_confidence_only",
		IQTestConfidenceWeight: 100,
	}

	measuredScore := dynamicCandidateScore(dynamicChannelCandidate{channel: measured}, 1, strategy)
	missingScore := dynamicCandidateScore(dynamicChannelCandidate{channel: missing}, 1, strategy)
	assert.InDelta(t, 25, measuredScore, 0.0001)
	assert.InDelta(t, 100, missingScore, 0.0001)

	groupScore := dynamicGroupScore([]dynamicChannelCandidate{
		{channel: measured},
		{channel: missing},
	}, 1, strategy)
	assert.InDelta(t, 62.5, groupScore, 0.0001)
}

func TestDynamicRoutingFullSnapshotReducesScoreWithoutBlockingAttempts(t *testing.T) {
	channels := setupChannelRoute(t)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	previous := channelConcurrency
	t.Cleanup(func() {
		channelConcurrency = previous
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{
			"load_only":{"name":"Load","price_weight":0,"availability_weight":0,"load_weight":100,"ttft_weight":0,"recent_test_ttft_weight":0,"iq_test_confidence_weight":0}
		},
		"group_bindings":{"1":"load_only"}
	}`))
	channelConcurrency = &channelConcurrencyTracker{
		active:   make(map[int]int),
		totals:   map[int]int{channels[0].Id: channels[0].GetMaxConcurrency() + 1},
		syncedAt: time.Now(),
	}
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
	t.Cleanup(param.CancelRoutingSelection)
	budget, err := param.followChannelRetryBudget("1")
	require.NoError(t, err)
	assert.Equal(t, 3, budget)

	selected, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[1].Id, selected.Id)
	param.CancelRoutingSelection()
	param.ExcludeChannel(channels[1].Id)
	selected, _, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[0].Id, selected.Id)
}

func TestDynamicRoutingZeroConfidenceOnlyExcludesChannelInMatchingGroup(t *testing.T) {
	channels := setupChannelRoute(t)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1,"5":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{
			"confidence_only":{"name":"置信度优先","price_weight":0,"availability_weight":0,"load_weight":0,"ttft_weight":0,"recent_test_ttft_weight":0,"iq_test_confidence_weight":100},
			"balanced":{"name":"均衡","price_weight":0,"availability_weight":100,"load_weight":0,"ttft_weight":0,"recent_test_ttft_weight":0,"iq_test_confidence_weight":0}
		},
		"group_bindings":{"1":"confidence_only","5":"balanced"}
	}`))

	testModel := "test-model"
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Updates(map[string]any{
		"test_model": testModel,
		"other_info": `{"iq_probe_at":123,"iq_probe_model_confidences":{"test-model":0}}`,
	}).Error)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[1].Id).Update("test_model", testModel).Error)
	require.NoError(t, model.DB.Create(&model.ChannelPricingGroup{ChannelID: channels[0].Id, PricingGroupID: 5, Position: 1}).Error)
	require.NoError(t, model.DB.Create(&model.Ability{Group: "5", Model: "claude-test", ChannelId: channels[0].Id, Enabled: true}).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "5"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	param := &RetryParam{Ctx: ctx, TokenGroup: "auto", ModelName: "claude-test", randomIntn: func(int) int { return 0 }}
	require.True(t, param.HasNextRetry())
	selected, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	require.Equal(t, "1", group)
	require.Equal(t, channels[1].Id, selected.Id)

	param.MarkChannelAttempted(selected.Id)
	param.HandleChannelFailure(selected.Id, "switch_channel")
	require.True(t, param.HasNextRetry())
	require.True(t, param.AdvanceRetry())
	selected, group, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "5", group)
	assert.Equal(t, channels[0].Id, selected.Id)

	var zeroScoreChannel model.Channel
	require.NoError(t, model.DB.First(&zeroScoreChannel, channels[0].Id).Error)
	assert.Equal(t, common.ChannelStatusEnabled, zeroScoreChannel.Status)
	var activeAbilities int64
	require.NoError(t, model.DB.Model(&model.Ability{}).Where("channel_id = ? AND enabled", channels[0].Id).Count(&activeAbilities).Error)
	assert.Equal(t, int64(2), activeAbilities)
}

func TestDynamicPriorityScoreUsesNormalizedPriceMultiplier(t *testing.T) {
	strategy := ratio_setting.DefaultPricingGroupRoutingStrategy()
	candidates := []dynamicChannelCandidate{
		{
			channel: &model.Channel{
				Id:                      94001,
				PriceMultiplier:         0.10,
				Last24hProbeSuccessRate: 95,
				Last24hProbeSampleCount: 100,
			},
			group:           "plus",
			routingStrategy: strategy,
		},
		{
			channel: &model.Channel{
				Id:                      94002,
				PriceMultiplier:         0.11,
				Last24hProbeSuccessRate: 95,
				Last24hProbeSampleCount: 100,
			},
			group:           "plus",
			routingStrategy: strategy,
		},
		{
			channel: &model.Channel{
				Id:                      94003,
				PriceMultiplier:         0.14,
				Last24hProbeSuccessRate: 95,
				Last24hProbeSampleCount: 100,
			},
			group:           "plus",
			routingStrategy: strategy,
		},
	}

	annotateDynamicCandidateScores(candidates)
	assert.InDelta(t, 98.0000, candidates[0].score, 0.0001)
	assert.InDelta(t, 94.3636, candidates[1].score, 0.0001)
	assert.InDelta(t, 86.5714, candidates[2].score, 0.0001)

	ranked := rankDynamicCandidateOrder(candidates)
	require.Len(t, ranked, 3)
	assert.Equal(t, 94001, ranked[0].channel.Id)
	assert.Equal(t, 94002, ranked[1].channel.Id)
	assert.Equal(t, 94003, ranked[2].channel.Id)
}

func TestDynamicPriorityIgnoresIQDegradation(t *testing.T) {
	strategy := ratio_setting.DefaultPricingGroupRoutingStrategy()
	base := &model.Channel{
		Id:                      94011,
		PriceMultiplier:         1,
		Last24hProbeSuccessRate: 95,
		Last24hProbeSampleCount: 100,
	}
	baseScore := dynamicCandidateScore(dynamicChannelCandidate{channel: base}, 1, strategy)

	degraded := *base
	degraded.OtherInfo = `{"iq_probe_degraded":true}`
	degradedScore := dynamicCandidateScore(dynamicChannelCandidate{channel: &degraded}, 1, strategy)
	assert.InDelta(t, baseScore, degradedScore, 0.0001)
}

func TestDynamicRoutingRotatesEqualQualityGroups(t *testing.T) {
	resetDynamicScheduleStates()
	t.Cleanup(resetDynamicScheduleStates)
	grouped := [][]dynamicChannelCandidate{
		{{channel: &model.Channel{Id: 94011, PriceMultiplier: 1, Last24hProbeSuccessRate: 95, Last24hProbeSampleCount: 100}, group: "fair-a"}},
		{{channel: &model.Channel{Id: 94012, PriceMultiplier: 1, Last24hProbeSuccessRate: 95, Last24hProbeSampleCount: 100}, group: "fair-b"}},
	}
	first := selectDynamicGroupIndex(nil, grouped, []int{0, 1})
	second := selectDynamicGroupIndex(nil, grouped, []int{0, 1})
	assert.NotEqual(t, first, second)
}

func TestRoutingSelectionRollbackRestoresSmoothSchedulerCredit(t *testing.T) {
	resetDynamicScheduleStates()
	t.Cleanup(resetDynamicScheduleStates)

	newCandidate := func(id int, group string) dynamicChannelCandidate {
		return dynamicChannelCandidate{
			channel: &model.Channel{
				Id:                      id,
				PriceMultiplier:         1,
				Last24hProbeSuccessRate: 95,
				Last24hProbeSampleCount: 100,
			},
			group:      group,
			groupIndex: id / 10,
		}
	}
	grouped := [][]dynamicChannelCandidate{
		{newCandidate(95101, "rollback-a"), newCandidate(95102, "rollback-a")},
		{newCandidate(95201, "rollback-b"), newCandidate(95202, "rollback-b")},
	}
	ctx, _ := gin.CreateTestContext(nil)
	selectorParam := &RetryParam{Ctx: ctx}
	selectorParam.beginRoutingSelection()
	selectedGroup := selectDynamicGroupIndex(selectorParam, grouped, []int{0, 1})
	require.GreaterOrEqual(t, selectedGroup, 0)
	ranked := selectorParam.rankDynamicCandidates(grouped[selectedGroup])
	require.NotEmpty(t, ranked)
	selectorParam.finishRoutingSelection(ranked[0].channel.Id)

	dynamicGroupScheduleState.Lock()
	assert.NotEmpty(t, dynamicGroupScheduleState.current)
	dynamicGroupScheduleState.Unlock()
	dynamicScheduleState.Lock()
	assert.NotEmpty(t, dynamicScheduleState.current)
	dynamicScheduleState.Unlock()

	// The controller owns a different RetryParam than the distributor. The Gin
	// context ticket must still let a cancelled upstream attempt roll back
	// both scheduler reservations.
	controllerParam := &RetryParam{Ctx: ctx}
	controllerParam.CancelRoutingSelection()

	dynamicGroupScheduleState.Lock()
	assert.Empty(t, dynamicGroupScheduleState.current)
	dynamicGroupScheduleState.Unlock()
	dynamicScheduleState.Lock()
	assert.Empty(t, dynamicScheduleState.current)
	dynamicScheduleState.Unlock()
}

func TestRankDynamicCandidatesWeightsOnlyBestEquivalentSet(t *testing.T) {
	first := &model.Channel{Id: 1, PriceMultiplier: 1, Last24hProbeSuccessRate: 90}
	second := &model.Channel{Id: 2, PriceMultiplier: 1, Last24hProbeSuccessRate: 90}
	worse := &model.Channel{Id: 3, PriceMultiplier: 2, Last24hProbeSuccessRate: 90}
	draws := 0
	param := &RetryParam{randomIntn: func(total int) int {
		draws++
		assert.Equal(t, 2, total)
		return 10
	}}

	ranked := param.rankDynamicCandidates([]dynamicChannelCandidate{
		{channel: worse, group: "test", groupIndex: 0},
		{channel: first, group: "test", groupIndex: 0},
		{channel: second, group: "test", groupIndex: 0},
	})

	require.Len(t, ranked, 3)
	assert.Equal(t, 1, draws)
	assert.Equal(t, []int{2, 1, 3}, []int{ranked[0].channel.Id, ranked[1].channel.Id, ranked[2].channel.Id})
}

func TestRankDynamicCandidatesKeepsConcreteRetryFirst(t *testing.T) {
	first := &model.Channel{Id: 1, PriceMultiplier: 1, Last24hProbeSuccessRate: 90}
	second := &model.Channel{Id: 2, PriceMultiplier: 1, Last24hProbeSuccessRate: 90}
	param := &RetryParam{
		concreteAttempted: true,
		currentChannelID:  1,
		attemptCounts:     map[int]int{1: 1},
		channelLimits:     map[int]int{1: 2},
		channelGroups:     map[int]string{1: "test"},
		randomIntn:        func(int) int { return 10 },
	}

	ranked := param.rankDynamicCandidates([]dynamicChannelCandidate{
		{channel: first, group: "test", groupIndex: 0},
		{channel: second, group: "test", groupIndex: 0},
	})

	require.Len(t, ranked, 2)
	assert.Equal(t, 1, ranked[0].channel.Id)
}

func TestPricingGroupPriceLimitsExcludeForcedChannelFromRoutingAndRetryBudget(t *testing.T) {
	channels := setupChannelRoute(t)
	previous, err := ratio_setting.ParsePersistedPricingGroupConfiguration(
		ratio_setting.GroupRatio2JSONString(), ratio_setting.PricingGroupEnabled2JSONString(),
		ratio_setting.PricingGroupOrder2JSONString(), ratio_setting.PricingGroupRetryPolicy2JSONString(),
		ratio_setting.PricingGroupRoutingStrategy2JSONString(), ratio_setting.PricingGroupRemark2JSONString(),
		ratio_setting.PricingGroupDisplayName2JSONString(), ratio_setting.PricingGroupModelAllowlist2JSONString(),
	)
	require.NoError(t, err)
	previous.GroupTypes = ratio_setting.GetPricingGroupTypesCopy()
	previous.GroupIDs = ratio_setting.GetPricingGroupIDsCopy()
	t.Cleanup(func() { ratio_setting.ApplyPricingGroupConfiguration(previous) })

	config, err := ratio_setting.ParsePricingGroupConfiguration(
		`{"1":1,"4":0.5}`, `{"1":true,"4":true}`, `["1","4"]`,
		`{"1":{"mode":"follow_channels"},"4":{"mode":"follow_channels"}}`,
		`{"strategies":{
			"limited":{"name":"限制倍率","price_weight":0,"availability_weight":100,"load_weight":0,"min_price_multiplier":0.5,"max_price_multiplier":1},
			"free":{"name":"无限制","price_weight":0,"availability_weight":100,"load_weight":0}
		},"group_bindings":{"1":"limited","4":"free"}}`,
		`{}`, `{}`, `{}`, `{"1":"normal","4":"subscription"}`,
	)
	require.NoError(t, err)
	ratio_setting.ApplyPricingGroupConfiguration(config)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Updates(map[string]any{
		"price_multiplier": 1.01, "force_priority": true,
		"force_priority_scope": model.ChannelForcePriorityScopeCrossGroup,
	}).Error)
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[1].Id).Update("price_multiplier", 0.5).Error)
	require.NoError(t, model.DB.Create(&model.ChannelPricingGroup{ChannelID: channels[0].Id, PricingGroupID: 4, Position: 1}).Error)
	require.NoError(t, model.DB.Create(&model.Ability{Group: "4", Model: "claude-test", ChannelId: channels[0].Id, Enabled: true}).Error)
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
	selected, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[1].Id, selected.Id)
	assert.Equal(t, "1", group)
	limit, configured := param.groupRetryLimit("1")
	require.True(t, configured)
	assert.Equal(t, 1, limit)

	common.SetContextKey(ctx, constant.ContextKeyTokenGroupCandidates, []string{"1", "4"})
	pinned, err := ResolvePinnedPricingGroup(ctx, "auto", "claude-test", channels[0].Id, "1")
	require.NoError(t, err)
	assert.Equal(t, "4", pinned)
	_, err = ResolvePinnedPricingGroup(ctx, "1", "claude-test", channels[0].Id, "")
	require.ErrorIs(t, err, ErrPricingGroupModelForbidden)
	_, err = ResolvePinnedPricingGroup(ctx, "4", "claude-test", channels[1].Id, "")
	require.ErrorIs(t, err, ErrPricingGroupModelForbidden)
}

func TestRecentTTFTLimitAppliesToForcedPinnedAndRetryChannels(t *testing.T) {
	channels := setupChannelRoute(t)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"fast":{"name":"低延迟","price_weight":0,"availability_weight":0,"load_weight":1,"max_recent_test_ttft_ms":1000}},
		"group_bindings":{"1":"fast"}
	}`))
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("force_priority", true).Error)
	model.InitChannelCache()
	model.UpdateCachedChannelTestTTFT(channels[0].Id, 1000.1)
	model.UpdateCachedChannelTestTTFT(channels[1].Id, 1000)
	ctx, _ := gin.CreateTestContext(nil)
	param := &RetryParam{Ctx: ctx, TokenGroup: "1", ModelName: "claude-test"}
	selected, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, channels[1].Id, selected.Id)
	budget, err := param.followChannelRetryBudget("1")
	require.NoError(t, err)
	assert.Equal(t, 1, budget)
	_, err = ResolvePinnedPricingGroup(ctx, "1", param.ModelName, channels[0].Id, "")
	require.ErrorIs(t, err, ErrPricingGroupModelForbidden)
	model.UpdateCachedChannelTestTTFT(channels[0].Id, 999)
	_, err = ResolvePinnedPricingGroup(ctx, "1", param.ModelName, channels[0].Id, "")
	require.NoError(t, err)
}
