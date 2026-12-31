package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func insertUserForPaymentGuardTest(t *testing.T, id int, quota int) {
	t.Helper()
	user := &User{
		Id:       id,
		Username: "payment_guard_user",
		Status:   common.UserStatusEnabled,
		Quota:    quota,
	}
	require.NoError(t, DB.Create(user).Error)
}

func insertSubscriptionPlanForPaymentGuardTest(t *testing.T, id int) *SubscriptionPlan {
	t.Helper()
	plan := &SubscriptionPlan{
		Id:            id,
		Title:         "Guard Plan",
		PriceQuota:    4_995_000,
		DurationUnit:  SubscriptionDurationMonth,
		DurationValue: 1,
		Enabled:       true,
		TotalAmount:   1000,
	}
	require.NoError(t, DB.Create(plan).Error)
	return plan
}

func insertSubscriptionOrderForPaymentGuardTest(t *testing.T, tradeNo string, userID int, planID int, paymentProvider string) {
	t.Helper()
	order := &SubscriptionOrder{
		UserId:          userID,
		PlanId:          planID,
		Money:           9.99,
		TradeNo:         tradeNo,
		PaymentMethod:   paymentProvider,
		PaymentProvider: paymentProvider,
		Status:          common.TopUpStatusPending,
		CreateTime:      time.Now().Unix(),
	}
	require.NoError(t, order.Insert())
}

func insertTopUpForPaymentGuardTest(t *testing.T, tradeNo string, userID int, paymentProvider string) {
	t.Helper()
	topUp := &TopUp{
		UserId:          userID,
		Amount:          2,
		Money:           9.99,
		TradeNo:         tradeNo,
		PaymentMethod:   paymentProvider,
		PaymentProvider: paymentProvider,
		Status:          common.TopUpStatusPending,
		CreateTime:      time.Now().Unix(),
	}
	require.NoError(t, topUp.Insert())
}

func getTopUpStatusForPaymentGuardTest(t *testing.T, tradeNo string) string {
	t.Helper()
	topUp := GetTopUpByTradeNo(tradeNo)
	require.NotNil(t, topUp)
	return topUp.Status
}

func TestUserTopUpHistoryIncludesOlderOrdersPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, DB.AutoMigrate(&TopUp{}))
	now := time.Now()
	old := now.AddDate(-1, 0, 0).Unix()
	require.NoError(t, DB.Create(&[]TopUp{
		{UserId: 101, TradeNo: "old-101", CreateTime: old},
		{UserId: 102, TradeNo: "old-102", CreateTime: old},
		{UserId: 101, TradeNo: "recent-101", CreateTime: now.Unix()},
	}).Error)

	orders, total, err := GetUserTopUps(101, &common.PageInfo{Page: 2, PageSize: 1})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	require.Len(t, orders, 1)
	assert.Equal(t, "old-101", orders[0].TradeNo)

	orders, total, err = SearchUserTopUps(101, "old-%", &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, orders, 1)
	assert.Equal(t, "old-101", orders[0].TradeNo)
}

func TestUserTopUpInvoiceOwnershipPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &TopUp{})
	order := &TopUp{
		UserId: 101, TradeNo: "WAFFO_PANCAKE-101-100000-test",
		PaymentProvider: PaymentProviderWaffoPancake, PaymentMethod: PaymentMethodWaffoPancake,
		Status: common.TopUpStatusSuccess, CompletionSource: TopUpCompletionSourceOnlineWallet,
	}
	require.NoError(t, order.Insert())
	owned, err := GetUserTopUpByID(order.UserId, order.Id)
	require.NoError(t, err)
	assert.Equal(t, order.TradeNo, owned.TradeNo)
	assert.True(t, owned.SupportsInvoice())
	other, err := GetUserTopUpByID(102, order.Id)
	require.ErrorIs(t, err, ErrTopUpNotFound)
	assert.Nil(t, other)
}

func countUserSubscriptionsForPaymentGuardTest(t *testing.T, userID int) int64 {
	t.Helper()
	var count int64
	require.NoError(t, DB.Model(&UserSubscription{}).Where("user_id = ?", userID).Count(&count).Error)
	return count
}

func getUserQuotaForPaymentGuardTest(t *testing.T, userID int) int {
	t.Helper()
	var user User
	require.NoError(t, DB.Select("quota").Where("id = ?", userID).First(&user).Error)
	return user.Quota
}

func TestRechargeWaffoPancake_RejectsMismatchedPaymentMethod(t *testing.T) {
	truncateTables(t)

	insertUserForPaymentGuardTest(t, 101, 0)
	insertTopUpForPaymentGuardTest(t, "waffo-pancake-guard", 101, PaymentProviderStripe)

	err := RechargeWaffoPancake("waffo-pancake-guard")
	require.Error(t, err)

	topUp := GetTopUpByTradeNo("waffo-pancake-guard")
	require.NotNil(t, topUp)
	assert.Equal(t, common.TopUpStatusPending, topUp.Status)
	assert.Equal(t, 0, getUserQuotaForPaymentGuardTest(t, 101))
}

func TestRechargeWaffoPancake_ExcludesPaymentFeeFromCreditAndRewards(t *testing.T) {
	setupPostgresAffiliateTestDB(t)
	require.NoError(t, DB.AutoMigrate(&Log{}))
	unit := configureAffiliateTest(t, nil)
	inviter, invitee := createAffiliateUsers(t, "pancake@example.com")
	order := &TopUp{
		UserId: invitee.Id, TradeNo: "pancake-card-with-fee", Amount: 10,
		Money: 10.99, PaymentCurrency: "USD", PaidCents: 1000, CreditedQuota: 10 * unit,
		PaymentMethod: PaymentMethodWaffoPancake, PaymentProvider: PaymentProviderWaffoPancake,
		Status: common.TopUpStatusPending, CreateTime: common.GetTimestamp(),
	}
	require.NoError(t, order.Insert())
	require.NoError(t, RechargeWaffoPancake(order.TradeNo))

	settled := GetTopUpByTradeNo(order.TradeNo)
	require.NotNil(t, settled)
	assert.Equal(t, 10.99, settled.Money)
	assert.EqualValues(t, 10*unit, getUserQuotaForPaymentGuardTest(t, invitee.Id))
	assert.EqualValues(t, 2*unit, getUserQuotaForPaymentGuardTest(t, inviter.Id))
	var event AffiliateTopUpEvent
	require.NoError(t, DB.Where("top_up_id = ?", order.Id).First(&event).Error)
	assert.EqualValues(t, 1000, event.CumulativePaidCents)
	wallet, err := readConsoleWallet(DB, settled.CompleteTime, settled.CompleteTime+1)
	require.NoError(t, err)
	assert.Equal(t, 10.0, wallet.Amount)
}

func TestRechargeWaffoPancake_RetriesWhenBalanceHasRoom(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &TopUp{}, &Log{}, &AffiliateReferral{}, &AffiliateTopUpEvent{}, &AffiliateReward{}, &AffiliateCashReward{})
	const userID = 101
	const credited = 500_000
	const tradeNo = "waffo-pancake-balance-limit"
	insertUserForPaymentGuardTest(t, userID, common.MaxQuota-credited+1)
	require.NoError(t, (&TopUp{
		UserId:          userID,
		Amount:          1,
		Money:           7,
		PaymentCurrency: "CNY",
		PaidCents:       700,
		CreditedQuota:   credited,
		TradeNo:         tradeNo,
		PaymentMethod:   PaymentMethodWaffoPancake,
		PaymentProvider: PaymentProviderWaffoPancake,
		Status:          common.TopUpStatusPending,
	}).Insert())

	require.Error(t, RechargeWaffoPancake(tradeNo))
	assert.Equal(t, common.TopUpStatusPending, getTopUpStatusForPaymentGuardTest(t, tradeNo))
	assert.Equal(t, common.MaxQuota-credited+1, getUserQuotaForPaymentGuardTest(t, userID))

	require.NoError(t, DB.Model(&User{}).Where("id = ?", userID).Update("quota", common.MaxQuota-credited).Error)
	require.NoError(t, RechargeWaffoPancake(tradeNo))
	require.NoError(t, RechargeWaffoPancake(tradeNo))
	assert.Equal(t, common.TopUpStatusSuccess, getTopUpStatusForPaymentGuardTest(t, tradeNo))
	assert.Equal(t, common.MaxQuota, getUserQuotaForPaymentGuardTest(t, userID))
}

func TestManualCompleteTopUp_PreservesProviderAmountUnits(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		amount    int64
		money     float64
		wantQuota int
	}{
		{
			name:      "epay amount is account credit",
			provider:  PaymentProviderEpay,
			amount:    1,
			money:     1,
			wantQuota: int(common.QuotaPerUnit),
		},
		{
			name:      "stripe money is credited account units",
			provider:  PaymentProviderStripe,
			amount:    1,
			money:     2,
			wantQuota: int(2 * common.QuotaPerUnit),
		},
		{
			name:      "creem amount is already raw quota",
			provider:  PaymentProviderCreem,
			amount:    int64(common.QuotaPerUnit),
			money:     1,
			wantQuota: int(common.QuotaPerUnit),
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateTables(t)
			userID := 500 + i
			tradeNo := "manual-topup-unit-" + tt.provider
			insertUserForPaymentGuardTest(t, userID, 0)
			topUp := &TopUp{
				UserId:          userID,
				Amount:          tt.amount,
				Money:           tt.money,
				TradeNo:         tradeNo,
				PaymentMethod:   tt.provider,
				PaymentProvider: tt.provider,
				Status:          common.TopUpStatusPending,
				CreateTime:      time.Now().Unix(),
			}
			require.NoError(t, topUp.Insert())

			require.NoError(t, ManualCompleteTopUp(tradeNo, "127.0.0.1"))
			assert.Equal(t, tt.wantQuota, getUserQuotaForPaymentGuardTest(t, userID))
			assert.Equal(t, common.TopUpStatusSuccess, getTopUpStatusForPaymentGuardTest(t, tradeNo))
		})
	}
}

func TestUpdatePendingTopUpStatus_RejectsMismatchedPaymentProvider(t *testing.T) {
	testCases := []struct {
		name                    string
		tradeNo                 string
		storedPaymentProvider   string
		expectedPaymentProvider string
		targetStatus            string
	}{
		{
			name:                    "stripe expire",
			tradeNo:                 "stripe-expire-guard",
			storedPaymentProvider:   PaymentProviderCreem,
			expectedPaymentProvider: PaymentProviderStripe,
			targetStatus:            common.TopUpStatusExpired,
		},
		{
			name:                    "waffo failed",
			tradeNo:                 "waffo-failed-guard",
			storedPaymentProvider:   PaymentProviderStripe,
			expectedPaymentProvider: PaymentProviderWaffo,
			targetStatus:            common.TopUpStatusFailed,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			truncateTables(t)
			insertUserForPaymentGuardTest(t, 150, 0)
			insertTopUpForPaymentGuardTest(t, tc.tradeNo, 150, tc.storedPaymentProvider)

			err := UpdatePendingTopUpStatus(tc.tradeNo, tc.expectedPaymentProvider, tc.targetStatus)
			require.ErrorIs(t, err, ErrPaymentMethodMismatch)
			assert.Equal(t, common.TopUpStatusPending, getTopUpStatusForPaymentGuardTest(t, tc.tradeNo))
		})
	}
}

func TestCompleteSubscriptionOrder_RejectsMismatchedPaymentProvider(t *testing.T) {
	truncateTables(t)

	insertUserForPaymentGuardTest(t, 202, 0)
	plan := insertSubscriptionPlanForPaymentGuardTest(t, 301)
	insertSubscriptionOrderForPaymentGuardTest(t, "sub-guard-order", 202, plan.Id, PaymentProviderStripe)

	err := CompleteSubscriptionOrder("sub-guard-order", `{"provider":"epay"}`, PaymentProviderEpay, "alipay")
	require.ErrorIs(t, err, ErrPaymentMethodMismatch)

	order := GetSubscriptionOrderByTradeNo("sub-guard-order")
	require.NotNil(t, order)
	assert.Equal(t, common.TopUpStatusPending, order.Status)
	assert.Zero(t, countUserSubscriptionsForPaymentGuardTest(t, 202))

	topUp := GetTopUpByTradeNo("sub-guard-order")
	assert.Nil(t, topUp)
}

func TestExpireSubscriptionOrder_RejectsMismatchedPaymentProvider(t *testing.T) {
	truncateTables(t)

	insertUserForPaymentGuardTest(t, 303, 0)
	plan := insertSubscriptionPlanForPaymentGuardTest(t, 401)
	insertSubscriptionOrderForPaymentGuardTest(t, "sub-expire-guard", 303, plan.Id, PaymentProviderStripe)

	err := ExpireSubscriptionOrder("sub-expire-guard", PaymentProviderCreem)
	require.ErrorIs(t, err, ErrPaymentMethodMismatch)

	order := GetSubscriptionOrderByTradeNo("sub-expire-guard")
	require.NotNil(t, order)
	assert.Equal(t, common.TopUpStatusPending, order.Status)
}
