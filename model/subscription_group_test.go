package model

import (
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupSubscriptionGroupTest(t *testing.T) {
	t.Helper()
	setupUsageDatabases(t, false)
	require.NoError(t, DB.AutoMigrate(&PricingGroup{}, &SubscriptionPlan{}, &UserSubscription{}, &SubscriptionPreConsumeRecord{}, &SubscriptionOrder{}, &User{}))
}

func TestSubscriptionGroupBindingAndEntitlements(t *testing.T) {
	setupSubscriptionGroupTest(t)
	groups := []PricingGroup{{Name: "normal", GroupType: "normal"}, {Name: "weekly", GroupType: "subscription"}, {Name: "monthly", GroupType: "subscription"}}
	require.NoError(t, DB.Create(&groups).Error)
	plan := SubscriptionPlan{Title: "Weekly", DurationUnit: SubscriptionDurationMonth, DurationValue: 1, Quota5h: 60, Quota7d: 100, Enabled: true}
	require.Error(t, SaveSubscriptionPlan(&plan))
	plan.PricingGroupId = groups[0].Id
	require.Error(t, SaveSubscriptionPlan(&plan))
	plan.PricingGroupId = groups[1].Id
	require.NoError(t, SaveSubscriptionPlan(&plan))
	copyPlan := plan
	copyPlan.Id = 0
	require.Error(t, SaveSubscriptionPlan(&copyPlan))
	copyPlan = plan
	copyPlan.PricingGroupId = groups[2].Id
	require.Error(t, SaveSubscriptionPlan(&copyPlan))
	sub, err := CreateUserSubscriptionFromPlanTx(DB, 13, &plan, PaymentMethodBalance)
	require.NoError(t, err)
	plan.Quota5h, plan.Quota7d = 0, 0
	plan.Enabled = false
	require.NoError(t, SaveSubscriptionPlan(&plan))
	active := getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 60, active.Quota5h)
	assert.EqualValues(t, 100, active.Quota7d)
	activeGroups, err := GetUserSubscriptionGroupIDs(13)
	require.NoError(t, err)
	assert.Equal(t, map[int]bool{groups[1].Id: true}, activeGroups)
	unentitled, err := GetUserSubscriptionGroupIDs(14)
	require.NoError(t, err)
	assert.Empty(t, unentitled)
	_, err = AdminInvalidateUserSubscription(sub.Id)
	require.NoError(t, err)
	inactive, err := GetUserSubscriptionGroupIDs(13)
	require.NoError(t, err)
	assert.Empty(t, inactive)
	_, err = PreConsumeGroupSubscription("cancelled", 13, groups[1].Id, 1)
	require.ErrorContains(t, err, "no active subscription")
}

func TestSubscriptionPlanCannotBePurchasedWhenItsGroupIsClosed(t *testing.T) {
	setupSubscriptionGroupTest(t)
	groups := []PricingGroup{
		{Name: "subscription-open", GroupType: "subscription", Enabled: true},
		{Name: "subscription-closed", GroupType: "subscription", Enabled: false},
		{Name: "normal", GroupType: "normal", Enabled: true},
	}
	require.NoError(t, DB.Create(&groups).Error)
	plans := []SubscriptionPlan{
		{Title: "Open", PricingGroupId: groups[0].Id, Enabled: true},
		{Title: "Closed", PricingGroupId: groups[1].Id, Enabled: true},
		{Title: "Wrong type", PricingGroupId: groups[2].Id, Enabled: true},
		{Title: "Unbound", Enabled: true},
	}
	require.NoError(t, DB.Create(&plans).Error)

	available, err := SubscriptionPlanAvailableForPurchase(&plans[0])
	require.NoError(t, err)
	assert.True(t, available)
	available, err = SubscriptionPlanAvailableForPurchase(&plans[1])
	require.NoError(t, err)
	assert.False(t, available)
	available, err = SubscriptionPlanAvailableForPurchase(&plans[2])
	require.NoError(t, err)
	assert.False(t, available)
	available, err = SubscriptionPlanAvailableForPurchase(&plans[3])
	require.NoError(t, err)
	assert.False(t, available)

	require.NoError(t, DB.Model(&PricingGroup{}).Where("id = ?", groups[1].Id).Update("enabled", true).Error)
	available, err = SubscriptionPlanAvailableForPurchase(&plans[1])
	require.NoError(t, err)
	assert.True(t, available)
}

func TestBalancePurchaseRejectsClosedSubscriptionGroup(t *testing.T) {
	setupSubscriptionGroupTest(t)
	group := PricingGroup{Name: "closed-group", GroupType: "subscription", Enabled: false}
	require.NoError(t, DB.Create(&group).Error)
	plan := SubscriptionPlan{Title: "Closed plan", PricingGroupId: group.Id, PriceAmount: 5, Enabled: true}
	require.NoError(t, DB.Create(&plan).Error)
	user := User{Id: 423, Username: "closed-group-buyer", Quota: 100}
	require.NoError(t, DB.Create(&user).Error)

	oldRedis, oldBatch := common.RedisEnabled, common.BatchUpdateEnabled
	common.RedisEnabled, common.BatchUpdateEnabled = false, false
	t.Cleanup(func() { common.RedisEnabled, common.BatchUpdateEnabled = oldRedis, oldBatch })
	require.ErrorContains(t, PurchaseSubscriptionWithBalance(user.Id, plan.Id), "订阅分组已关闭")
	require.NoError(t, DB.First(&user, user.Id).Error)
	assert.Equal(t, 100, user.Quota)
	var subscriptionCount int64
	require.NoError(t, DB.Model(&UserSubscription{}).Where("user_id = ?", user.Id).Count(&subscriptionCount).Error)
	assert.Zero(t, subscriptionCount)
}

func TestSubscriptionGroupQuotaWindowsAndRefunds(t *testing.T) {
	setupSubscriptionGroupTest(t)
	now := common.GetTimestamp()
	plans := []SubscriptionPlan{{Title: "A", PricingGroupId: 1}, {Title: "B", PricingGroupId: 2}}
	require.NoError(t, DB.Create(&plans).Error)
	subs := []UserSubscription{
		{UserId: 7, PlanId: plans[0].Id, Quota5h: 60, Quota7d: 100, StartTime: now - 1, EndTime: now + 864000, Status: "active"},
		{UserId: 7, PlanId: plans[1].Id, Quota5h: 1000, Quota7d: 2000, StartTime: now - 1, EndTime: now + 3600, Status: "active"},
	}
	require.NoError(t, DB.Create(&subs).Error)
	id := subs[0].Id
	res, err := PreConsumeGroupSubscription("first", 7, 1, 50)
	require.NoError(t, err)
	assert.Equal(t, id, res.UserSubscriptionId)
	replay, err := PreConsumeGroupSubscription("first", 7, 1, 50)
	require.NoError(t, err)
	assert.EqualValues(t, 50, replay.AmountUsedAfter)
	_, err = PreConsumeGroupSubscription("first", 7, 2, 50)
	require.Error(t, err)
	require.NoError(t, AdjustGroupSubscription("first", id, 10))
	require.Error(t, AdjustGroupSubscription("first", id, 1))
	_, err = PreConsumeGroupSubscription("excess", 7, 1, 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	assert.Zero(t, getSubscriptionResetSub(t, subs[1].Id).AmountUsed)
	sub := getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 60, sub.Used5h)
	assert.EqualValues(t, 60, sub.Used7d)
	assert.GreaterOrEqual(t, sub.Reset5hAt, now+5*3600)
	assert.LessOrEqual(t, sub.Reset5hAt, common.GetTimestamp()+5*3600)
	assert.EqualValues(t, (7*24-5)*3600, sub.Reset7dAt-sub.Reset5hAt)

	require.NoError(t, DB.Model(&sub).Update("reset_5h_at", now).Error)
	all, err := GetAllUserSubscriptions(7)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Zero(t, all[0].Subscription.Used5h)
	assert.EqualValues(t, 60, all[0].Subscription.Used7d)
	_, err = PreConsumeGroupSubscription("exceeds-week", 7, 1, 41)
	require.ErrorContains(t, err, "subscription quota insufficient")
	_, err = PreConsumeGroupSubscription("second", 7, 1, 40)
	require.NoError(t, err)
	require.NoError(t, RefundSubscriptionPreConsume("first"))
	require.NoError(t, RefundSubscriptionPreConsume("first"))
	sub = getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 40, sub.Used5h)
	assert.EqualValues(t, 40, sub.Used7d)
	assert.EqualValues(t, 40, sub.AmountUsed)

	reset, err := AdminResetSubscriptionWeek(id)
	require.NoError(t, err)
	assert.EqualValues(t, 40, reset.Used5h)
	assert.Equal(t, sub.Reset5hAt, reset.Reset5hAt)
	assert.EqualValues(t, 40, reset.AmountUsed)
	assert.Zero(t, reset.Used7d)
	assert.Zero(t, reset.Reset7dAt)
	require.ErrorContains(t, AdjustGroupSubscription("second", id, 1), "window has reset")
	_, err = PreConsumeGroupSubscription("third", 7, 1, 20)
	require.NoError(t, err)
	require.NoError(t, SettleGroupSubscription("second", id, 5))
	sub = getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 65, sub.Used5h)
	assert.EqualValues(t, 20, sub.Used7d)
	assert.EqualValues(t, 65, sub.AmountUsed)
	_, err = PreConsumeGroupSubscription("blocked", 7, 1, 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	require.Error(t, SettleGroupSubscription("third", id, math.MaxInt64))
	require.NoError(t, RefundSubscriptionPreConsume("second"))
	sub = getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 20, sub.Used5h)
	assert.EqualValues(t, 20, sub.Used7d)
	assert.EqualValues(t, 20, sub.AmountUsed)
}

func TestSubscriptionGroupConcurrentReservations(t *testing.T) {
	setupSubscriptionGroupTest(t)
	plan := SubscriptionPlan{Title: "Short", PricingGroupId: 4}
	require.NoError(t, DB.Create(&plan).Error)
	sub := UserSubscription{UserId: 8, PlanId: plan.Id, Quota5h: 10, EndTime: common.GetTimestamp() + 3600, Status: "active"}
	require.NoError(t, DB.Create(&sub).Error)
	start := make(chan struct{})
	completed := make(chan error, 2)
	for _, request := range []string{"request-a", "request-b"} {
		go func() {
			<-start
			_, err := PreConsumeGroupSubscription(request, 8, 4, 7)
			completed <- err
		}()
	}
	close(start)
	first, second := <-completed, <-completed
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorContains(t, second, "subscription quota insufficient")
	stored := getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 7, stored.AmountUsed)
	assert.EqualValues(t, 7, stored.Used5h)
	assert.Zero(t, stored.Reset7dAt)
	assert.Zero(t, stored.Used7d)
}

func TestSubscriptionGroupOrderAndRevocation(t *testing.T) {
	setupSubscriptionGroupTest(t)
	plan := SubscriptionPlan{Title: "Weekly", PricingGroupId: 8}
	require.NoError(t, DB.Create(&plan).Error)
	now := common.GetTimestamp()
	subs := []UserSubscription{
		{UserId: 61, PlanId: plan.Id, Quota7d: 20, EndTime: now + 3600, Status: "active"},
		{UserId: 61, PlanId: plan.Id, Quota7d: 20, EndTime: now + 1800, Status: "active"},
		{UserId: 61, PlanId: plan.Id, Quota7d: 20, StartTime: now + 100, EndTime: now + 900, Status: "active"},
	}
	require.NoError(t, DB.Create(&subs).Error)
	first, err := PreConsumeGroupSubscription("earliest", 61, 8, 20)
	require.NoError(t, err)
	assert.Equal(t, subs[1].Id, first.UserSubscriptionId)
	second, err := PreConsumeGroupSubscription("next", 61, 8, 5)
	require.NoError(t, err)
	assert.Equal(t, subs[0].Id, second.UserSubscriptionId)
	_, err = AdminInvalidateUserSubscription(second.UserSubscriptionId)
	require.NoError(t, err)
	require.ErrorContains(t, AdjustGroupSubscription("next", second.UserSubscriptionId, 1), "no active subscription")
	require.NoError(t, SettleGroupSubscription("next", second.UserSubscriptionId, -2))
	assert.EqualValues(t, 3, getSubscriptionResetSub(t, second.UserSubscriptionId).Used7d)
}

func TestSubscriptionReservationCleanupProtectsPendingJobs(t *testing.T) {
	setupSubscriptionGroupTest(t)
	require.NoError(t, DB.AutoMigrate(&Task{}, &Midjourney{}))
	records := []SubscriptionPreConsumeRecord{
		{RequestId: "old", Status: "refunded"},
		{RequestId: "video", Status: "consumed"},
		{RequestId: "image", Status: "consumed"},
	}
	require.NoError(t, DB.Create(&records).Error)
	require.NoError(t, DB.Model(&SubscriptionPreConsumeRecord{}).Where("request_id IN ?", []string{"old", "video", "image"}).UpdateColumn("updated_at", 1).Error)
	task := Task{Status: TaskStatusInProgress, PrivateData: TaskPrivateData{SubscriptionRequestID: "video"}}
	img := Midjourney{Progress: "50%", SubscriptionRequestID: "image"}
	require.NoError(t, DB.Create(&task).Error)
	require.NoError(t, DB.Create(&img).Error)
	removed, err := CleanupSubscriptionPreConsumeRecords(60)
	require.NoError(t, err)
	assert.EqualValues(t, 1, removed)
	require.NoError(t, DB.Model(&task).Update("status", TaskStatusSuccess).Error)
	require.NoError(t, DB.Model(&img).Update("progress", "100%").Error)
	removed, err = CleanupSubscriptionPreConsumeRecords(60)
	require.NoError(t, err)
	assert.EqualValues(t, 2, removed)
}
