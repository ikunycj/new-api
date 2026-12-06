package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestEpayFaceValueQuoteCheckoutAndSettlement(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL Epay tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
	schema := fmt.Sprintf("epay_topup_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec(`CREATE SCHEMA "`+schema+`"`).Error)
	require.NoError(t, tx.Exec(`SET LOCAL search_path TO "`+schema+`"`).Error)
	require.NoError(t, tx.AutoMigrate(&model.Option{}, &model.User{}, &model.TopUp{}, &model.Log{}, &model.AffiliateReferral{}, &model.AffiliateTopUpEvent{}, &model.AffiliateReward{}, &model.AffiliateCashReward{}))
	previousDB, previousLogDB, previousRedis := model.DB, model.LOG_DB, common.RedisEnabled
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	t.Setenv("LOG_SQL_DSN", "")
	model.DB, common.RedisEnabled = tx, false
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	t.Cleanup(func() {
		common.SetDatabaseTypes(previousMain, previousLog)
		_ = model.InitLogDB()
		model.DB, model.LOG_DB, common.RedisEnabled = previousDB, previousLogDB, previousRedis
		common.SetDatabaseTypes(previousMain, previousLog)
	})
	require.NoError(t, model.InitLogDB())

	confirmPaymentComplianceForTest(t)
	settings := operation_setting.GetPaymentSetting()
	general := operation_setting.GetGeneralSetting()
	previousDiscounts, previousDisplayType := settings.AmountDiscount, general.QuotaDisplayType
	previousPrice, previousMin, previousRate := operation_setting.Price, operation_setting.MinTopUp, operation_setting.USDExchangeRate
	previousPayAddress, previousEpayID, previousEpayKey, previousPayMethods := operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey, operation_setting.PayMethods
	t.Cleanup(func() {
		settings.AmountDiscount, general.QuotaDisplayType = previousDiscounts, previousDisplayType
		operation_setting.Price, operation_setting.MinTopUp = previousPrice, previousMin
		operation_setting.USDExchangeRate = previousRate
		operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey, operation_setting.PayMethods = previousPayAddress, previousEpayID, previousEpayKey, previousPayMethods
	})
	settings.AmountDiscount = map[int]float64{10: 0.8}
	general.QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.Price, operation_setting.MinTopUp, operation_setting.USDExchangeRate = 2, 1, 7
	operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = "https://payment.example.com", "test-merchant", "test-key"
	operation_setting.PayMethods = []map[string]string{{"type": "alipay"}}
	user := &model.User{Username: "epay-user", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, tx.Create(user).Error)

	request := func(handler gin.HandlerFunc, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("id", user.Id)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		handler(c)
		require.Equal(t, http.StatusOK, w.Code)
		return w
	}
	require.JSONEq(t, `{"message":"success","data":"2.00"}`, request(RequestAmount, `{"amount":1}`).Body.String())
	require.JSONEq(t, `{"message":"error","data":"易支付仅支持人民币付款"}`, request(RequestAmount, `{"amount":1,"currency":"USD","face_value":true}`).Body.String())
	require.JSONEq(t, `{"message":"success","data":"1.00","currency":"CNY","quota":71429}`, request(RequestAmount, `{"amount":1,"currency":"CNY","face_value":true}`).Body.String())
	require.JSONEq(t, `{"message":"success","data":"8.00","currency":"CNY","quota":714286}`, request(RequestAmount, `{"amount":10,"face_value":true}`).Body.String())
	require.JSONEq(t, `{"message":"error","data":"quote_changed"}`, request(RequestEpay, `{"amount":1,"face_value":true,"payment_method":"alipay","quoted_amount":"7.00","quoted_quota":500000}`).Body.String())
	var checkout struct {
		Message string            `json:"message"`
		Data    map[string]string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(request(RequestEpay, `{"amount":1,"face_value":true,"payment_method":"alipay","quoted_amount":"1.00","quoted_quota":71429}`).Body.Bytes(), &checkout))
	require.Equal(t, "success", checkout.Message)
	assert.Equal(t, "1.00", checkout.Data["money"])
	order := model.GetTopUpByTradeNo(checkout.Data["out_trade_no"])
	require.NotNil(t, order)
	assert.Zero(t, order.Amount)
	assert.Equal(t, "CNY", order.PaymentCurrency)
	assert.EqualValues(t, 71429, order.CreditedQuota)
	assert.EqualValues(t, 100, order.PaidCents)

	callback := func(amount string) string {
		t.Helper()
		signed := epay.GenerateParams(map[string]string{
			"out_trade_no": order.TradeNo, "type": "alipay", "trade_status": epay.StatusTradeSuccess,
			"money": amount, "sign": "", "sign_type": "MD5",
		}, operation_setting.EpayKey)
		query := url.Values{}
		for key, value := range signed {
			query.Set(key, value)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+query.Encode(), nil)
		EpayNotify(c)
		return w.Body.String()
	}

	operation_setting.USDExchangeRate = 10
	assert.Equal(t, "fail", callback("0.99"))
	assert.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo(order.TradeNo).Status)
	require.NoError(t, tx.Model(user).Update("quota", common.MaxQuota-71_428).Error)
	assert.Equal(t, "fail", callback("1.00"))
	assert.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo(order.TradeNo).Status)
	require.NoError(t, tx.Model(user).Update("quota", 0).Error)
	assert.Equal(t, "success", callback("1.00"))
	assert.Equal(t, "success", callback("1.00"))
	assert.Equal(t, common.TopUpStatusSuccess, model.GetTopUpByTradeNo(order.TradeNo).Status)
	quota, err := model.GetUserQuota(user.Id, true)
	require.NoError(t, err)
	assert.Equal(t, 71429, quota)

	require.NoError(t, (&model.TopUp{
		UserId: user.Id, TradeNo: "manual-face-value-epay", Amount: 1, Money: 1,
		PaymentCurrency: "CNY", PaidCents: 100, CreditedQuota: 71429,
		PaymentMethod: "alipay", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusPending,
	}).Insert())
	require.NoError(t, model.ManualCompleteTopUp("manual-face-value-epay", "127.0.0.1"))
	quota, err = model.GetUserQuota(user.Id, true)
	require.NoError(t, err)
	assert.Equal(t, 142858, quota)
}
