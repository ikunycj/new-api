package controller

import (
	"fmt"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestMixedKeyBillingPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run mixed key billing")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	oldDB, oldLog := model.DB, model.LOG_DB
	oldMain, oldLogs := common.MainDatabaseType(), common.LogDatabaseType()
	oldRedis, oldBatch := common.RedisEnabled, common.BatchUpdateEnabled
	original := ratio_setting.PricingGroupConfiguration{
		GroupRatios: ratio_setting.GetGroupRatioCopy(), GroupTypes: ratio_setting.GetPricingGroupTypesCopy(), GroupIDs: ratio_setting.GetPricingGroupIDsCopy(),
		GroupEnabled: ratio_setting.GetPricingGroupEnabledCopy(), GroupOrder: ratio_setting.GetPricingGroupOrder(),
		GroupRemarks: ratio_setting.GetPricingGroupRemarkCopy(), GroupDisplayNames: ratio_setting.GetPricingGroupDisplayNameCopy(),
		RoutingStrategies: ratio_setting.GetPricingGroupRoutingStrategyCopy(), RoutingStrategyBindings: ratio_setting.GetPricingGroupRoutingStrategyBindingsCopy(),
		RetryPolicies: ratio_setting.GetPricingGroupRetryPolicyCopy(),
	}
	original.GroupModelAllowlist, err = ratio_setting.ParsePricingGroupModelAllowlist(ratio_setting.PricingGroupModelAllowlist2JSONString(), original.GroupRatios)
	require.NoError(t, err)
	oldOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLog
		common.SetDatabaseTypes(oldMain, oldLogs)
		common.RedisEnabled, common.BatchUpdateEnabled = oldRedis, oldBatch
		common.OptionMap = oldOptions
		ratio_setting.ApplyPricingGroupConfiguration(&original)
		assert.NoError(t, tx.Rollback().Error)
		assert.NoError(t, pool.Close())
	})
	schema := fmt.Sprintf("mixed_billing_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	require.NoError(t, tx.AutoMigrate(&model.User{}, &model.Token{}, &model.SubscriptionPlan{}, &model.UserSubscription{}, &model.SubscriptionPreConsumeRecord{}, &model.Option{}, &model.ChannelMonitor{}, &model.ChannelMonitorHistory{}, &model.ChannelIQTestRun{}, &model.Ability{}, &model.Channel{}))
	setupGroupReferences(t, tx)
	require.NoError(t, tx.Create(&[]groupReferenceFixture{{ID: 15}, {ID: 16}, {ID: 17}, {ID: 18}}).Error)
	model.DB, model.LOG_DB = tx, tx
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	common.RedisEnabled, common.BatchUpdateEnabled = false, false
	withOrderedRoutingBillingSettings(t)
	ratios := ratio_setting.GetGroupRatioCopy()
	enabled := map[string]bool{"16": true, "17": true, "18": true}
	enabled["15"] = false // Existing subscribers retain access after sales close.
	ratio_setting.ApplyPricingGroupConfiguration(&ratio_setting.PricingGroupConfiguration{
		GroupRatios:  map[string]float64{"15": ratios["cheap"], "16": ratios["expensive"], "17": ratios["paid"], "18": ratios["free"]},
		GroupOrder:   []string{"15", "17", "16", "18"},
		GroupEnabled: enabled,
		GroupTypes:   map[string]string{"15": "subscription", "16": "subscription", "17": "normal", "18": "normal"},
		GroupIDs:     map[string]int{"15": 15, "16": 16, "17": 17, "18": 18},
	})
	user := model.User{Id: 1423, Username: "subscriber", Quota: 1000, Group: "default"}
	key := model.Token{Id: 1965, UserId: user.Id, Key: common.GetUUID(), RemainQuota: 300}
	require.NoError(t, tx.Create(&user).Error)
	require.NoError(t, tx.Create(&key).Error)
	groups := []string{"15", "17", "16"}
	catalog := func(id int) map[string]map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("id", id)
		GetUserGroups(c)
		var response struct {
			Success bool
			Data    map[string]map[string]any
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		require.True(t, response.Success, w.Body.String())
		return response.Data
	}
	monitor := model.ChannelMonitor{PricingGroup: "15", TestModel: "guarded", Enabled: true}
	require.NoError(t, tx.Create(&monitor).Error)
	monitorCatalog := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/group/status", nil)
		c.Set("id", user.Id)
		GetGroupStatus(c)
		require.Equal(t, 200, w.Code)
		return w.Body.String()
	}
	assert.NotContains(t, monitorCatalog(), "guarded")
	_, err = service.RunUserChannelMonitorTest(t.Context(), user.Id, monitor.Id, nil, nil)
	require.ErrorIs(t, err, service.ErrChannelMonitorUserTestUnavailable)
	assert.NotContains(t, catalog(user.Id), "15")
	require.Error(t, applyTokenGroupSelection(&key, "default", &groups))
	plans := []model.SubscriptionPlan{{Id: 981, Title: "A", PricingGroupId: 15}, {Id: 982, Title: "B", PricingGroupId: 16}}
	require.NoError(t, tx.Create(&plans).Error)
	now := common.GetTimestamp()
	subs := []model.UserSubscription{
		{Id: 881, UserId: user.Id, PlanId: 981, StartTime: now - 1, EndTime: now + 3600, Status: "active", Quota5h: 80, Quota7d: 100},
		{Id: 882, UserId: user.Id, PlanId: 982, StartTime: now - 1, EndTime: now + 7200, Status: "active", Quota5h: 300, Quota7d: 400},
	}
	require.NoError(t, tx.Create(&subs).Error)
	assert.Contains(t, monitorCatalog(), "guarded")
	assert.Equal(t, "subscription", catalog(user.Id)["15"]["group_type"])
	assert.NotContains(t, catalog(0), "15")
	require.NoError(t, applyTokenGroupSelection(&key, "default", &groups))
	selected, err := key.GetGroupCandidates()
	require.NoError(t, err)
	assert.Equal(t, groups, selected)
	assert.True(t, key.CrossGroupRetry)
	require.NoError(t, model.UpdateOption(service.AllowMixedGroupsOption, "false"))
	require.ErrorContains(t, applyTokenGroupSelection(&key, "default", &groups), "不能加入")
	require.NoError(t, applyTokenGroupSelection(&key, "default", &[]string{"15", "16"}))

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	info := newOrderedRoutingBillingInfo(user.Id)
	info.IsPlayground = false
	info.TokenId, info.TokenKey = key.Id, key.Key
	info.RequestId = common.NewRequestId()
	reserve := func(group string) *types.NewAPIError {
		common.SetContextKey(ctx, constant.ContextKeyAutoGroup, group)
		return reserveRelayGroupBilling(ctx, info, 0, &types.TokenCountMeta{})
	}
	check := func(wallet, token int, a, b int64) {
		t.Helper()
		require.NoError(t, tx.First(&user, user.Id).Error)
		require.NoError(t, tx.First(&key, key.Id).Error)
		assert.Equal(t, wallet, user.Quota)
		assert.Equal(t, token, key.RemainQuota)
		assert.Equal(t, 300-token, key.UsedQuota)
		for i, want := range []int64{a, b} {
			var sub model.UserSubscription
			require.NoError(t, tx.First(&sub, subs[i].Id).Error)
			assert.Equal(t, want, sub.AmountUsed)
			assert.Equal(t, want, sub.Used5h)
			assert.Equal(t, want, sub.Used7d)
		}
	}
	require.NoError(t, tx.Model(&subs[0]).Update("quota_limits", model.SubscriptionQuotaLimits{
		{Scope: "model", Target: info.OriginModelName, Quota5h: 49},
	}).Error)
	require.ErrorIs(t, reserve("15"), model.ErrSubscriptionQuotaInsufficient)
	check(1000, 300, 0, 0)
	require.Nil(t, reserve("16"))
	check(1000, 100, 0, 200)
	require.ErrorIs(t, reserve("15"), model.ErrSubscriptionQuotaInsufficient)
	check(1000, 100, 0, 0)
	require.Nil(t, reserve("16"))
	check(1000, 100, 0, 200)
	info.Billing.Refund(ctx)
	info.Billing = nil
	check(1000, 300, 0, 0)
	require.NoError(t, tx.Model(&subs[0]).Update("quota_limits", nil).Error)
	require.Nil(t, reserve("15"))
	assert.Equal(t, 881, info.SubscriptionId)
	firstID := info.SubscriptionRequestID
	require.NoError(t, info.Billing.Reserve(70))
	check(1000, 230, 70, 0)
	require.Nil(t, reserve("17"))
	assert.Equal(t, service.BillingSourceWallet, info.BillingSource)
	assert.Empty(t, info.SubscriptionRequestID)
	assert.Zero(t, info.SubscriptionPlanId)
	check(900, 200, 0, 0)
	require.Nil(t, reserve("15"))
	assert.NotEqual(t, firstID, info.SubscriptionRequestID)
	// The subscription holds 50, while the key still holds 100 until settlement.
	check(1000, 200, 50, 0)
	require.Nil(t, reserve("16"))
	assert.Equal(t, 882, info.SubscriptionId)
	check(1000, 100, 0, 200)
	require.NoError(t, service.SettleBilling(ctx, info, 160))
	info.Billing.Refund(ctx)
	check(1000, 140, 0, 160)
	info.Billing = nil
	require.Nil(t, reserve("17"))
	require.Nil(t, reserve("15"))
	require.Nil(t, reserve("18"))
	require.NoError(t, service.SettleBilling(ctx, info, 0))
	info.Billing.Refund(ctx)
	check(1000, 140, 0, 160)
	info.Billing = nil
	require.Nil(t, reserve("15"))
	require.Error(t, info.Billing.Reserve(81))
	info.Billing.Refund(ctx)
	info.Billing.Refund(ctx)
	check(1000, 140, 0, 160)
	info.Billing = nil
	require.Nil(t, reserve("17"))
	require.Nil(t, reserve("15"))
	require.NoError(t, service.SettleBilling(ctx, info, 50))
	check(1000, 90, 50, 160)
	info.Billing = nil
	// Hold 50 of the remaining 90. Simulate the next lookup still returning
	// 90 because the first debit has not reached the quota cache yet.
	require.NoError(t, tx.Model(&subs[0]).Update("quota_5h", 100).Error)
	require.Nil(t, reserve("15"))
	check(1000, 40, 100, 160)
	require.NoError(t, tx.Model(&key).UpdateColumn("remain_quota", 90).Error)
	var sameGroupErr *types.NewAPIError
	require.ErrorAs(t, info.Billing.Reserve(100), &sameGroupErr)
	assert.Equal(t, types.ErrorCodePreConsumeTokenQuotaFailed, sameGroupErr.GetErrorCode())
	overLimit := reserve("17")
	require.NotNil(t, overLimit)
	assert.Equal(t, types.ErrorCodePreConsumeTokenQuotaFailed, overLimit.GetErrorCode())
	// Restore only the simulated stale balance, leaving actual funding changes intact.
	require.NoError(t, tx.Model(&key).UpdateColumn("remain_quota", 40).Error)
	info.Billing.Refund(ctx)
	check(1000, 90, 50, 160)
	info.Billing = nil
	require.NoError(t, tx.Model(&subs[0]).Update("status", "cancelled").Error)
	visible := catalog(user.Id)
	assert.NotContains(t, visible, "15")
	assert.Contains(t, visible, "16")
	denied := reserve("15")
	require.NotNil(t, denied)
	assert.Equal(t, types.ErrorCodeInsufficientUserQuota, denied.GetErrorCode())
	check(1000, 90, 50, 160)
}
