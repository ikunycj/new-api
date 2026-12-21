package service

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBillingSessionReserveRechecksWalletBeforeHigherCandidate(t *testing.T) {
	truncate(t)
	const userID = 30001
	seedUser(t, userID, 1000)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		UserId:          userID,
		IsPlayground:    true,
		ForcePreConsume: true,
	}

	session, apiErr := NewBillingSession(c, info, 100)
	require.Nil(t, apiErr)
	require.NotNil(t, session)
	require.NoError(t, session.Reserve(250))
	assert.Equal(t, 250, session.GetPreConsumedQuota())

	userQuota, err := model.GetUserQuota(userID, true)
	require.NoError(t, err)
	assert.Equal(t, 750, userQuota)
}

func TestBillingSessionReserveRejectsInsufficientWalletForHigherCandidate(t *testing.T) {
	truncate(t)
	const userID = 30002
	seedUser(t, userID, 200)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		UserId:          userID,
		IsPlayground:    true,
		ForcePreConsume: true,
	}

	session, apiErr := NewBillingSession(c, info, 100)
	require.Nil(t, apiErr)
	require.NotNil(t, session)

	reserveErr := session.Reserve(250)
	var apiReserveErr *types.NewAPIError
	require.ErrorAs(t, reserveErr, &apiReserveErr)
	assert.Equal(t, types.ErrorCodeInsufficientUserQuota, apiReserveErr.GetErrorCode())
	assert.Equal(t, 100, session.GetPreConsumedQuota())

	userQuota, err := model.GetUserQuota(userID, true)
	require.NoError(t, err)
	assert.Equal(t, 100, userQuota)
}

func TestBillingSessionReserveRechecksTrustedWalletForHigherCandidate(t *testing.T) {
	truncate(t)
	const userID = 30003
	initialQuota := common.GetTrustQuota() + 100
	seedUser(t, userID, initialQuota)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		UserId:          userID,
		TokenUnlimited:  true,
		IsPlayground:    true,
		ForcePreConsume: false,
	}

	session, apiErr := NewBillingSession(c, info, 50)
	require.Nil(t, apiErr)
	require.NotNil(t, session)
	assert.Equal(t, 0, session.GetPreConsumedQuota())

	reserveErr := session.Reserve(initialQuota + 1)
	var apiReserveErr *types.NewAPIError
	require.ErrorAs(t, reserveErr, &apiReserveErr)
	assert.Equal(t, types.ErrorCodeInsufficientUserQuota, apiReserveErr.GetErrorCode())
	assert.Equal(t, 0, session.GetPreConsumedQuota())

	userQuota, err := model.GetUserQuota(userID, true)
	require.NoError(t, err)
	assert.Equal(t, initialQuota, userQuota)
}

func TestBillingSessionFundingSwitchKeepsTokenReservation(t *testing.T) {
	truncate(t)
	require.NoError(t, model.DB.AutoMigrate(
		&model.SubscriptionPlan{},
		&model.UserSubscription{},
		&model.SubscriptionPreConsumeRecord{},
	))
	const userID, tokenID, groupID = 30004, 31004, 19004
	const tokenKey = "sk-billing-switch-test"
	seedUser(t, userID, 1000)
	seedToken(t, tokenID, userID, tokenKey, 100)
	now := common.GetTimestamp()
	plan := model.SubscriptionPlan{Title: "Billing switch", PricingGroupId: groupID, TotalAmount: 1000}
	require.NoError(t, model.DB.Create(&plan).Error)
	t.Cleanup(func() {
		model.DB.Where("user_id = ?", userID).Delete(&model.SubscriptionPreConsumeRecord{})
		model.DB.Where("user_id = ?", userID).Delete(&model.UserSubscription{})
		model.DB.Delete(&plan)
	})
	subscription := model.UserSubscription{
		UserId: userID, PlanId: plan.Id, AmountTotal: 1000,
		QuotaLimits: []model.SubscriptionQuotaLimit{{Scope: "model", Target: "model-a", Quota5h: 85}},
		StartTime:   now - 1, EndTime: now + 3600, Status: "active",
	}
	require.NoError(t, model.DB.Create(&subscription).Error)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		UserId: userID, TokenId: tokenID, TokenKey: tokenKey,
		UsingGroup: "normal", ForcePreConsume: true,
	}
	session, apiErr := NewBillingSession(c, info, 70)
	require.Nil(t, apiErr)

	newFunding := &SubscriptionFunding{requestId: common.GetUUID(), userId: userID, groupID: groupID, modelName: "model-a"}
	apiErr = session.SwitchFunding(c, newFunding, 80)
	require.Nil(t, apiErr)
	var token model.Token
	require.NoError(t, model.DB.First(&token, tokenID).Error)
	assert.Equal(t, 20, token.RemainQuota, "switching sources should reserve only the additional key quota")
	userQuota, err := model.GetUserQuota(userID, true)
	require.NoError(t, err)
	assert.Equal(t, 1000, userQuota, "the previous wallet reservation is returned when subscription funding takes over")
	require.NoError(t, model.DB.First(&subscription, subscription.Id).Error)
	assert.EqualValues(t, 80, subscription.AmountUsed)
	require.Error(t, session.Reserve(86))
	assert.EqualValues(t, 80, subscription.QuotaLimits[0].Used5h)

	require.NoError(t, session.Settle(75))
	require.NoError(t, model.DB.First(&token, tokenID).Error)
	assert.Equal(t, 25, token.RemainQuota, "settlement adjusts the retained key reservation to actual usage")
	require.NoError(t, model.DB.First(&subscription, subscription.Id).Error)
	assert.EqualValues(t, 75, subscription.AmountUsed)
	assert.EqualValues(t, 75, subscription.QuotaLimits[0].Used5h)
}
