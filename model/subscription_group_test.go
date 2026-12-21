package model

import (
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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
	_, err = PreConsumeGroupSubscription("cancelled", 13, groups[1].Id, "test-model", 1)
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
	plan := SubscriptionPlan{Title: "Closed plan", PricingGroupId: group.Id, PriceQuota: 2_500_000, Enabled: true}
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

func TestBalancePurchaseUsesExactSubscriptionPriceQuota(t *testing.T) {
	setupSubscriptionGroupTest(t)
	require.NoError(t, LOG_DB.AutoMigrate(&Log{}))
	group := PricingGroup{Name: "price-group", GroupType: "subscription", Enabled: true}
	require.NoError(t, DB.Create(&group).Error)
	plan := SubscriptionPlan{Title: "Quota plan", PricingGroupId: group.Id, PriceQuota: 9_995_001, TotalAmount: 80_000_000, Enabled: true}
	require.NoError(t, SaveSubscriptionPlan(&plan))
	user := User{Username: "quota-price-buyer", Quota: 9_995_000}
	require.NoError(t, DB.Create(&user).Error)
	require.ErrorContains(t, PurchaseSubscriptionWithBalance(user.Id, plan.Id), "余额不足")
	var count int64
	require.NoError(t, DB.Model(&SubscriptionOrder{}).Count(&count).Error)
	assert.Zero(t, count)
	require.NoError(t, DB.Model(&user).Update("quota", gorm.Expr("quota + 1")).Error)
	require.NoError(t, PurchaseSubscriptionWithBalance(user.Id, plan.Id))
	require.NoError(t, DB.First(&user, user.Id).Error)
	assert.Zero(t, user.Quota)
	var order SubscriptionOrder
	require.NoError(t, DB.Where("user_id = ?", user.Id).First(&order).Error)
	assert.Equal(t, "charged_quota=9995001", order.ProviderPayload)
	assert.Equal(t, 19.990002, order.Money)
	var sub UserSubscription
	require.NoError(t, DB.Where("user_id = ?", user.Id).First(&sub).Error)
	assert.Equal(t, plan.TotalAmount, sub.AmountTotal)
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
	res, err := PreConsumeGroupSubscription("first", 7, 1, "test-model", 50)
	require.NoError(t, err)
	assert.Equal(t, id, res.UserSubscriptionId)
	replay, err := PreConsumeGroupSubscription("first", 7, 1, "test-model", 50)
	require.NoError(t, err)
	assert.EqualValues(t, 50, replay.AmountUsedAfter)
	_, err = PreConsumeGroupSubscription("first", 7, 2, "test-model", 50)
	require.Error(t, err)
	require.NoError(t, AdjustGroupSubscription("first", id, 10))
	require.Error(t, AdjustGroupSubscription("first", id, 1))
	_, err = PreConsumeGroupSubscription("excess", 7, 1, "test-model", 1)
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
	_, err = PreConsumeGroupSubscription("exceeds-week", 7, 1, "test-model", 41)
	require.ErrorContains(t, err, "subscription quota insufficient")
	_, err = PreConsumeGroupSubscription("second", 7, 1, "test-model", 40)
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
	_, err = PreConsumeGroupSubscription("third", 7, 1, "test-model", 20)
	require.NoError(t, err)
	require.NoError(t, SettleGroupSubscription("second", id, 5))
	sub = getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 65, sub.Used5h)
	assert.EqualValues(t, 20, sub.Used7d)
	assert.EqualValues(t, 65, sub.AmountUsed)
	_, err = PreConsumeGroupSubscription("blocked", 7, 1, "test-model", 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	require.Error(t, SettleGroupSubscription("third", id, math.MaxInt64))
	require.NoError(t, RefundSubscriptionPreConsume("second"))
	sub = getSubscriptionResetSub(t, id)
	assert.EqualValues(t, 20, sub.Used5h)
	assert.EqualValues(t, 20, sub.Used7d)
	assert.EqualValues(t, 20, sub.AmountUsed)
}

func TestSubscriptionGroupScopedQuotas(t *testing.T) {
	setupSubscriptionGroupTest(t)
	require.NoError(t, DB.AutoMigrate(&Model{}, &Vendor{}))
	require.NoError(t, DB.Create(&[]Vendor{{Id: 11, Name: "First vendor"}, {Id: 12, Name: "Second vendor"}}).Error)
	require.NoError(t, DB.Create(&[]Model{
		{ModelName: "large", VendorID: 11}, {ModelName: "small", VendorID: 11}, {ModelName: "other", VendorID: 12},
	}).Error)
	plan := SubscriptionPlan{Title: "Model and vendor limits", PricingGroupId: 1}
	require.NoError(t, DB.Create(&plan).Error)
	sub := UserSubscription{
		UserId: 7, PlanId: plan.Id, EndTime: common.GetTimestamp() + 864000, Status: "active",
		Quota5h: 100, Quota7d: 300,
		QuotaLimits: []SubscriptionQuotaLimit{
			{Scope: "vendor", Target: "11", Quota5h: 50, Quota7d: 80},
			{Scope: "model", Target: "large", Quota5h: 30, Quota7d: 60},
		},
	}
	require.NoError(t, DB.Create(&sub).Error)
	_, err := PreConsumeGroupSubscription("large-request", 7, 1, "large", 25)
	require.NoError(t, err)
	require.NoError(t, AdjustGroupSubscription("large-request", sub.Id, 5))
	require.ErrorContains(t, AdjustGroupSubscription("large-request", sub.Id, 1), "subscription quota insufficient")
	_, err = PreConsumeGroupSubscription("large-request", 7, 2, "large", 25)
	require.ErrorIs(t, err, ErrNoActiveSubscription)
	_, err = PreConsumeGroupSubscription("large-request", 7, 1, "small", 25)
	require.Error(t, err, "a replay cannot change models")
	_, err = PreConsumeGroupSubscription("same-model", 7, 1, "large", 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	_, err = PreConsumeGroupSubscription("small-request", 7, 1, "small", 20)
	require.NoError(t, err)
	_, err = PreConsumeGroupSubscription("same-vendor", 7, 1, "small", 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	_, err = PreConsumeGroupSubscription("other-request", 7, 1, "other", 10)
	require.NoError(t, err)
	got := getSubscriptionResetSub(t, sub.Id)
	require.Len(t, got.QuotaLimits, 2)
	assert.EqualValues(t, 60, got.AmountUsed)
	assert.EqualValues(t, 60, got.Used5h)
	assert.EqualValues(t, 60, got.Used7d)
	assert.EqualValues(t, 50, got.QuotaLimits[0].Used5h)
	assert.EqualValues(t, 30, got.QuotaLimits[1].Used5h)

	// Delayed settlement and refunds use the original vendor even if catalog
	// metadata changes before the job completes.
	require.NoError(t, DB.Model(&Model{}).Where("model_name = ?", "large").Update("vendor_id", 12).Error)
	require.NoError(t, SettleGroupSubscription("large-request", sub.Id, -5))
	got = getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 45, got.QuotaLimits[0].Used7d)
	assert.EqualValues(t, 25, got.QuotaLimits[1].Used7d)
	require.NoError(t, RefundSubscriptionPreConsume("large-request"))
	require.NoError(t, RefundSubscriptionPreConsume("large-request"))
	got = getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 30, got.AmountUsed)
	assert.EqualValues(t, 20, got.QuotaLimits[0].Used5h)
	assert.EqualValues(t, 20, got.QuotaLimits[0].Used7d)
	assert.Zero(t, got.QuotaLimits[1].Used5h)
	assert.Zero(t, got.QuotaLimits[1].Used7d)
}

func TestSubscriptionGroupScopedWindowsWithoutPlanCap(t *testing.T) {
	setupSubscriptionGroupTest(t)
	plan := SubscriptionPlan{Title: "Model caps", PricingGroupId: 1}
	require.NoError(t, DB.Create(&plan).Error)
	now := common.GetTimestamp()
	sub := UserSubscription{
		UserId: 7, PlanId: plan.Id, EndTime: now + 864000, Status: "active",
		QuotaLimits: []SubscriptionQuotaLimit{{Scope: "model", Target: "large", Quota5h: 30, Quota7d: 40}},
	}
	require.NoError(t, DB.Create(&sub).Error)
	_, err := PreConsumeGroupSubscription("first", 7, 1, "large", 25)
	require.NoError(t, err)
	got := getSubscriptionResetSub(t, sub.Id)
	assert.GreaterOrEqual(t, got.Reset5hAt, now+5*3600)
	assert.GreaterOrEqual(t, got.Reset7dAt, now+7*24*3600)
	require.NoError(t, DB.Model(&sub).Update("reset_5h_at", now).Error)
	all, err := GetAllUserSubscriptions(7)
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Len(t, all[0].Subscription.QuotaLimits, 1)
	assert.Zero(t, all[0].Subscription.QuotaLimits[0].Used5h)
	assert.EqualValues(t, 25, all[0].Subscription.QuotaLimits[0].Used7d)
	_, err = PreConsumeGroupSubscription("second", 7, 1, "large", 15)
	require.NoError(t, err)
	_, err = PreConsumeGroupSubscription("week-full", 7, 1, "large", 1)
	require.ErrorContains(t, err, "subscription quota insufficient")
	reset, err := AdminResetSubscriptionWeek(sub.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 15, reset.QuotaLimits[0].Used5h)
	assert.Zero(t, reset.QuotaLimits[0].Used7d)
	_, err = PreConsumeGroupSubscription("third", 7, 1, "large", 10)
	require.NoError(t, err)
	require.NoError(t, RefundSubscriptionPreConsume("first"))
	require.NoError(t, SettleGroupSubscription("second", sub.Id, 3))
	got = getSubscriptionResetSub(t, sub.Id)
	assert.EqualValues(t, 28, got.AmountUsed)
	assert.EqualValues(t, 28, got.QuotaLimits[0].Used5h)
	assert.EqualValues(t, 10, got.QuotaLimits[0].Used7d)
	_, err = AdminResetPlanSubscriptions(plan.Id, false)
	require.NoError(t, err)
	got = getSubscriptionResetSub(t, sub.Id)
	assert.Zero(t, got.QuotaLimits[0].Used5h)
	assert.Zero(t, got.QuotaLimits[0].Used7d)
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
			_, err := PreConsumeGroupSubscription(request, 8, 4, "test-model", 7)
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
	first, err := PreConsumeGroupSubscription("earliest", 61, 8, "test-model", 20)
	require.NoError(t, err)
	assert.Equal(t, subs[1].Id, first.UserSubscriptionId)
	second, err := PreConsumeGroupSubscription("next", 61, 8, "test-model", 5)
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
