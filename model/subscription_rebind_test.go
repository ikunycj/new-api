package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionPlanRebindPreservesUsageAndReleasesOldGroup(t *testing.T) {
	setupSubscriptionGroupTest(t)
	groups := []PricingGroup{{Name: "Original", GroupType: "subscription", Enabled: true}, {Name: "Next", GroupType: "subscription", Enabled: true}}
	require.NoError(t, DB.Create(&groups).Error)
	original, next := groups[0].Id, groups[1].Id
	plan := SubscriptionPlan{Title: "Weekly", Enabled: true, DurationUnit: SubscriptionDurationDay, DurationValue: 28, PricingGroupId: original, Quota5h: 15, Quota7d: 100}
	require.NoError(t, SaveSubscriptionPlan(&plan))
	sub, err := CreateUserSubscriptionFromPlanTx(DB, 24, &plan, "admin")
	require.NoError(t, err)
	_, err = PreConsumeGroupSubscription("prior", 24, original, "demo", 10)
	require.NoError(t, err)
	before := getSubscriptionResetSub(t, sub.Id)
	plan.PricingGroupId = next
	plan.Quota5h = 40
	require.NoError(t, SaveSubscriptionPlan(&plan))
	other := SubscriptionPlan{Title: "Other", PricingGroupId: next}
	require.ErrorContains(t, SaveSubscriptionPlan(&other), "已绑定")
	other.PricingGroupId = original
	require.NoError(t, SaveSubscriptionPlan(&other))
	ids, err := GetUserSubscriptionGroupIDs(24)
	require.NoError(t, err)
	assert.Equal(t, map[int]bool{next: true}, ids)
	_, err = PreConsumeGroupSubscription("old-group", 24, original, "demo", 1)
	require.ErrorIs(t, err, ErrNoActiveSubscription)
	_, err = PreConsumeGroupSubscription("over", 24, next, "demo", 6)
	require.ErrorIs(t, err, ErrSubscriptionQuotaInsufficient)
	_, err = PreConsumeGroupSubscription("new-group", 24, next, "demo", 5)
	require.NoError(t, err)
	require.NoError(t, RefundSubscriptionPreConsume("prior"))
	now := getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 5, now.AmountUsed)
	assert.EqualValues(t, 5, now.Used5h)
	assert.EqualValues(t, 5, now.Used7d)
	assert.Equal(t, before.Reset5hAt, now.Reset5hAt)
	assert.Equal(t, before.Reset7dAt, now.Reset7dAt)
	assert.EqualValues(t, 15, now.Quota5h)
	visible, err := ListSubscriptionPlans(true)
	require.NoError(t, err)
	require.Len(t, visible, 1)
	assert.Zero(t, visible[0].PricingGroupId)
	assert.EqualValues(t, 40, visible[0].Quota5h)
}
