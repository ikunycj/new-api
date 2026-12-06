package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaffoPancakeTopUpQuote(t *testing.T) {
	originalUnitPrice := setting.WaffoPancakeUnitPrice
	originalRate := operation_setting.USDExchangeRate
	originalQuotaDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	originalDiscounts := operation_setting.GetPaymentSetting().AmountDiscount
	originalTopupGroupRatio := common.TopupGroupRatio2JSONString()

	t.Cleanup(func() {
		setting.WaffoPancakeUnitPrice = originalUnitPrice
		operation_setting.USDExchangeRate = originalRate
		operation_setting.GetGeneralSetting().QuotaDisplayType = originalQuotaDisplayType
		operation_setting.GetPaymentSetting().AmountDiscount = originalDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(originalTopupGroupRatio))
	})

	operation_setting.USDExchangeRate = 7
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{
		10:                           0.8,
		int(common.QuotaPerUnit * 3): 0.5,
		20:                           0,
	}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1,"vip":1.2}`))

	testCases := []struct {
		name              string
		request           WaffoPancakePayRequest
		group             string
		quotaDisplayType  string
		unitPrice         float64
		expectedCurrency  string
		expectedPayMoney  string
		expectedPaidCents int64
		expectedQuota     int
	}{
		{
			name:              "one CNY pays one yuan and converts only the credited quota",
			request:           WaffoPancakePayRequest{Amount: 1, Currency: "CNY", FaceValue: true},
			group:             "default",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeUSD,
			unitPrice:         1,
			expectedCurrency:  "CNY",
			expectedPayMoney:  "1.00",
			expectedPaidCents: 100,
			expectedQuota:     71429,
		},
		{
			name:              "USD face keeps its denomination and retains configured pricing",
			request:           WaffoPancakePayRequest{Amount: 10, Currency: "USD", FaceValue: true},
			group:             "vip",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeTokens,
			unitPrice:         2.5,
			expectedCurrency:  "USD",
			expectedPayMoney:  "9.60",
			expectedPaidCents: 6720,
			expectedQuota:     2000000,
		},
		{
			name:              "CNY face applies unit price to quota and discount and group to payment",
			request:           WaffoPancakePayRequest{Amount: 10, Currency: "CNY", FaceValue: true},
			group:             "vip",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeTokens,
			unitPrice:         2.5,
			expectedCurrency:  "CNY",
			expectedPayMoney:  "9.60",
			expectedPaidCents: 960,
			expectedQuota:     285714,
		},
		{
			name:              "legacy currency request still quotes a USD quota amount",
			request:           WaffoPancakePayRequest{Amount: 10, Currency: "CNY"},
			group:             "vip",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeUSD,
			unitPrice:         2.5,
			expectedCurrency:  "CNY",
			expectedPayMoney:  "168.00",
			expectedPaidCents: 16800,
			expectedQuota:     5000000,
		},
		{
			name:              "legacy request without currency defaults to USD and honors token display",
			request:           WaffoPancakePayRequest{Amount: int64(common.QuotaPerUnit * 3)},
			group:             "vip",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeTokens,
			unitPrice:         2.5,
			expectedCurrency:  "USD",
			expectedPayMoney:  "4.50",
			expectedPaidCents: 3150,
			expectedQuota:     1500000,
		},
		{
			name:              "non-positive discount falls back to no discount",
			request:           WaffoPancakePayRequest{Amount: 20, Currency: "USD"},
			group:             "default",
			quotaDisplayType:  operation_setting.QuotaDisplayTypeUSD,
			unitPrice:         2.5,
			expectedCurrency:  "USD",
			expectedPayMoney:  "50.00",
			expectedPaidCents: 35000,
			expectedQuota:     10000000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.quotaDisplayType
			setting.WaffoPancakeUnitPrice = tc.unitPrice
			quote, err := quoteWaffoPancakeTopUp(tc.request, tc.group)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedCurrency, quote.currency)
			assert.Equal(t, tc.expectedPayMoney, quote.payMoney.StringFixed(2))
			assert.Equal(t, tc.expectedPaidCents, quote.paidCents)
			assert.Equal(t, tc.expectedQuota, quote.quota)
		})
	}
}
