package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionCheckoutPrice(t *testing.T) {
	for _, tc := range []struct {
		quota  int64
		amount string
	}{
		{2_500, "0.01"},
		{9_995_001, "19.99"},
		{9_997_500, "20.00"},
		{4_999_500_000, "9999.00"},
	} {
		price, err := subscriptionCheckoutPrice(tc.quota)
		require.NoError(t, err)
		assert.Equal(t, tc.amount, price.StringFixed(2))
	}
	for _, invalid := range []int64{-1, 0, 2499, model.MaxSubscriptionPriceQuota + 1} {
		_, err := subscriptionCheckoutPrice(invalid)
		require.Error(t, err)
	}
}

func TestSubscriptionCheckoutPriceForCurrency(t *testing.T) {
	originalRate := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = originalRate })
	operation_setting.USDExchangeRate = 7.3

	price, currency, err := subscriptionCheckoutPriceForCurrency(10_000_000, "CNY")
	require.NoError(t, err)
	assert.Equal(t, "CNY", currency)
	assert.Equal(t, "146.00", price.StringFixed(2))

	price, currency, err = subscriptionCheckoutPriceForCurrency(10_000_000, "")
	require.NoError(t, err)
	assert.Equal(t, "USD", currency)
	assert.Equal(t, "20.00", price.StringFixed(2))

	_, _, err = subscriptionCheckoutPriceForCurrency(10_000_000, "EUR")
	require.Error(t, err)
}

func TestAdminPlanPriceRequiresExplicitIntegerQuota(t *testing.T) {
	confirmPaymentComplianceForTest(t)
	for _, tc := range []struct {
		price   string
		message string
	}{
		{`"price_amount":19.99`, "请填写整数 Quota"},
		{`"price_quota":null`, "请填写整数 Quota"},
		{`"price_quota":1.5`, "请填写整数 Quota"},
		{`"price_quota":-1`, "价格应在"},
		{`"price_quota":4999500001`, "价格应在"},
		{`"price_quota":0`, "请选择订阅专属定价分组"},
		{`"price_quota":9995001`, "请选择订阅专属定价分组"},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/subscription/admin/plans", strings.NewReader(`{"plan":{"title":"Test",`+tc.price+`}}`))
		AdminCreateSubscriptionPlan(c)
		assert.Contains(t, rec.Body.String(), tc.message, tc.price)
	}
}
