package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type realtimeBillingRecorder struct {
	reserved []int
}

func (r *realtimeBillingRecorder) Settle(int) error         { return nil }
func (r *realtimeBillingRecorder) Refund(*gin.Context)      {}
func (r *realtimeBillingRecorder) NeedsRefund() bool        { return false }
func (r *realtimeBillingRecorder) GetPreConsumedQuota() int { return 0 }
func (r *realtimeBillingRecorder) Reserve(quota int) error {
	r.reserved = append(r.reserved, quota)
	return nil
}

func TestPreWssConsumeQuotaReservesCumulativeTieredRealtimeUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const expression = `tier("base", p * 2 + c * 10)`
	billing := &realtimeBillingRecorder{}
	info := &relaycommon.RelayInfo{
		Billing: billing,
		PriceData: types.PriceData{
			GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1},
		},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:  billing_setting.BillingModeTieredExpr,
			ExprString:   expression,
			ExprHash:     billingexpr.ExprHashString(expression),
			GroupRatio:   1,
			QuotaPerUnit: 500_000,
		},
	}
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/realtime", nil)

	first := &dto.RealtimeUsage{
		TotalTokens:        150,
		InputTokens:        100,
		OutputTokens:       50,
		InputTokenDetails:  dto.InputTokenDetails{TextTokens: 100},
		OutputTokenDetails: dto.OutputTokenDetails{TextTokens: 50},
	}
	require.NoError(t, PreWssConsumeQuota(ctx, info, first))

	second := &dto.RealtimeUsage{
		TotalTokens:        300,
		InputTokens:        200,
		OutputTokens:       100,
		InputTokenDetails:  dto.InputTokenDetails{TextTokens: 200},
		OutputTokenDetails: dto.OutputTokenDetails{TextTokens: 100},
	}
	require.NoError(t, PreWssConsumeQuota(ctx, info, second))
	require.Equal(t, []int{350, 700}, billing.reserved)
}

func TestPreWssConsumeQuotaRejectsTieredQuotaClamp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const expression = `tier("base", p * 2)`
	billing := &realtimeBillingRecorder{}
	info := &relaycommon.RelayInfo{
		Billing: billing,
		PriceData: types.PriceData{
			GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1},
		},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:  billing_setting.BillingModeTieredExpr,
			ExprString:   expression,
			ExprHash:     billingexpr.ExprHashString(expression),
			GroupRatio:   1,
			QuotaPerUnit: 1e20,
		},
	}
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/realtime", nil)
	usage := &dto.RealtimeUsage{
		TotalTokens:       1,
		InputTokens:       1,
		InputTokenDetails: dto.InputTokenDetails{TextTokens: 1},
	}

	err := PreWssConsumeQuota(ctx, info, usage)
	require.Error(t, err)
	var clamp *common.QuotaClamp
	require.ErrorAs(t, err, &clamp)
	require.Empty(t, billing.reserved)
}
