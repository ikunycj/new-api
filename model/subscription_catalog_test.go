package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionVendorMatchesPublicModel(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Model{}, &Vendor{})
	require.NoError(t, DB.Create(&[]Vendor{
		{Id: 1, Name: "OpenAI"}, {Id: 2, Name: "Anthropic"},
		{Id: 3, Name: "Custom"}, {Id: 4, Name: "Other"},
	}).Error)
	require.NoError(t, DB.Create(&[]Model{
		{ModelName: "deep", NameRule: NameRuleContains, VendorID: 4},
		{ModelName: "/v1", NameRule: NameRuleSuffix, VendorID: 3},
		{ModelName: "custom/", NameRule: NameRulePrefix, VendorID: 2},
		{ModelName: "custom/deep/gpt/v1", NameRule: NameRuleExact, VendorID: 1},
		{ModelName: "gpt-custom", NameRule: NameRuleExact},
	}).Error)
	for name, want := range map[string]int{
		"custom/deep/gpt/v1": 1, "custom/deep/v1": 2, "deep/v1": 3,
		"deep": 4, "gpt-5": 1, "gpt-custom": 0, "unmapped": 0, "gemini-new": 0,
	} {
		got, err := SubscriptionVendorID(DB, name)
		require.NoError(t, err)
		assert.Equal(t, want, got, name)
	}
}

func TestSubscriptionLimitCatalogAndEntitlements(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Channel{}, &Ability{}, &Vendor{}, &Model{}, &SubscriptionPlan{})
	preservePricingGroupConfiguration(t)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"4":1,"5":1,"6":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{"4":["shared","claude-sonnet"]}`))
	channelRoutingLookup.Lock()
	previous := channelRoutingLookup.value
	channelRoutingLookup.value = channelRoutingLookupCache{}
	channelRoutingLookup.Unlock()
	t.Cleanup(func() {
		channelRoutingLookup.Lock()
		channelRoutingLookup.value = previous
		channelRoutingLookup.Unlock()
	})
	require.NoError(t, DB.Create(&[]PricingGroup{
		{Id: 4, Name: "Closed", GroupType: "subscription", Enabled: false},
		{Id: 5, Name: "Fast", GroupType: "subscription", Enabled: true},
		{Id: 6, Name: "Other", GroupType: "subscription", Enabled: true},
	}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 17, Name: "shared", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, DB.Create(&[]Ability{
		{Group: "1", Model: "wallet-only", ChannelId: 17, Enabled: true},
		{Group: "4", Model: "shared", ChannelId: 17, Enabled: true},
		{Group: "4", Model: "filtered", ChannelId: 17, Enabled: true},
		{Group: "4", Model: "claude-sonnet", ChannelId: 17, Enabled: true},
		{Group: "5", Model: "shared", ChannelId: 17, Enabled: true},
		{Group: "6", Model: "shared", ChannelId: 17, Enabled: true},
		{Group: "6", Model: "other-only", ChannelId: 17, Enabled: true},
	}).Error)
	require.NoError(t, DB.Create(&[]Vendor{
		{Id: 1, Name: "Anthropic"}, {Id: 2, Name: "Custom"}, {Id: 3, Name: "Unused"},
	}).Error)
	require.NoError(t, DB.Create(&Model{ModelName: "shared", VendorID: 2}).Error)
	require.NoError(t, DB.Create(&[]SubscriptionPlan{
		{Id: 1, Title: "First", PricingGroupId: 4}, {Id: 2, Title: "Second", PricingGroupId: 6},
	}).Error)
	options, err := GetSubscriptionLimitOptions()
	require.NoError(t, err)
	assert.Equal(t, []PricingVendor{{ID: 1, Name: "Anthropic"}, {ID: 2, Name: "Custom"}}, options.Vendors)
	assert.Equal(t, []SubscriptionAvailableModel{
		{Name: "claude-sonnet", VendorID: 1, GroupID: 4},
		{Name: "shared", VendorID: 2, GroupID: 4},
		{Name: "shared", VendorID: 2, GroupID: 5},
		{Name: "other-only", GroupID: 6},
		{Name: "shared", VendorID: 2, GroupID: 6},
	}, options.Models)

	now := common.GetTimestamp()
	summaries := buildSubscriptionSummaries([]UserSubscription{
		{PlanId: 1, Status: "active", EndTime: now + 100},
		{PlanId: 2, Status: "active", EndTime: now + 100},
		{PlanId: 1, Status: "active", EndTime: now - 1},
	})
	require.NoError(t, PopulateSubscriptionModels(summaries))
	assert.Equal(t, []SubscriptionAvailableModel{
		{Name: "claude-sonnet", VendorID: 1, GroupID: 4},
		{Name: "shared", VendorID: 2, GroupID: 4},
	}, summaries[0].Subscription.AvailableModels)
	assert.Equal(t, []SubscriptionAvailableModel{
		{Name: "other-only", GroupID: 6},
		{Name: "shared", VendorID: 2, GroupID: 6},
	}, summaries[1].Subscription.AvailableModels)
	assert.Empty(t, summaries[2].Subscription.AvailableModels)

	plan := SubscriptionPlan{PricingGroupId: 4, QuotaLimits: SubscriptionQuotaLimits{
		{Scope: "vendor", Target: "1", Quota7d: 8, Used7d: 3},
		{Scope: "model", Target: "shared", Quota7d: 9},
	}}
	require.NoError(t, ValidateSubscriptionLimits(DB, &plan))
	assert.Equal(t, SubscriptionQuotaLimits{
		{Scope: "vendor", Target: "1", Quota7d: 8, Label: "Anthropic"},
		{Scope: "model", Target: "shared", Quota7d: 9, Label: "shared"},
	}, plan.QuotaLimits)
	for _, limits := range []SubscriptionQuotaLimits{
		{{Scope: "group", Target: "4", Quota7d: 1}},
		{{Scope: "vendor", Target: "3", Quota7d: 1}},
		{{Scope: "model", Target: "filtered", Quota7d: 1}},
		{{Scope: "model", Target: "other-only", Quota5h: 1}},
		{{Scope: "model", Target: "shared", Quota7d: -1}},
		{{Scope: "model", Target: "shared"}},
		{{Scope: "unknown", Target: "4", Quota7d: 1}},
		{{Scope: "model", Target: "shared", Quota7d: 1}, {Scope: "model", Target: "shared", Quota5h: 1}},
	} {
		plan.QuotaLimits = limits
		require.Error(t, ValidateSubscriptionLimits(DB, &plan), "%+v", limits)
	}
}
