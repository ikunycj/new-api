package model

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLogRecordTestContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Request.RemoteAddr = "198.51.100.24:43123"
	c.Set("username", "ip-test-user")
	c.Set(common.UpstreamPathKey, "/private/v1/messages")
	return c
}

func TestRecordConsumeAndErrorLogsAlwaysRecordClientIP(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &Log{}, &UsageIncident{})

	previousLogConsumeEnabled := common.LogConsumeEnabled
	previousDataExportEnabled := common.DataExportEnabled
	common.LogConsumeEnabled = true
	common.DataExportEnabled = false
	t.Cleanup(func() {
		common.LogConsumeEnabled = previousLogConsumeEnabled
		common.DataExportEnabled = previousDataExportEnabled
	})
	require.NoError(t, DB.Omit("AffCode").Create(&[]User{
		{Id: 42, Username: "consume-user"},
		{Id: 43, Username: "error-user"},
	}).Error)

	consumeContext := newLogRecordTestContext()
	selected := Channel{Id: 5, PriceMultiplierMode: ChannelPriceMultiplierModeCNY, PriceMultiplier: 0.4}
	common.SetContextKey(consumeContext, constant.ContextKeyChannelCostPrice, selected.CostPrice())
	selected.PriceMultiplier = 0.9
	RecordConsumeLog(consumeContext, 42, RecordConsumeLogParams{
		ChannelId: selected.Id,
		Quota:     150,
		ModelName: "test-model",
		Content:   "consume",
		Other:     map[string]any{"group_ratio": 1.0, "request_path": "/v1/chat?token=hidden", "frt": 125.0},
	})

	errorContext := newLogRecordTestContext()
	RecordErrorLog(errorContext, 43, 1, "test-model", "test-token", "error", 2, 1, false, "default", nil)

	var logs []Log
	require.NoError(t, LOG_DB.Where("user_id IN ?", []int{42, 43}).Order("user_id asc").Find(&logs).Error)
	require.Len(t, logs, 2)
	assert.Equal(t, LogTypeConsume, logs[0].Type)
	assert.Equal(t, "198.51.100.24", logs[0].Ip)
	assert.Equal(t, LogTypeError, logs[1].Type)
	assert.Equal(t, "198.51.100.24", logs[1].Ip)

	for _, log := range logs {
		assert.NotEmpty(t, log.EventID)
		assert.Equal(t, UsageCustomer, log.Origin)
		assert.Equal(t, "/private/v1/messages", log.UpstreamPath)
		assert.NotContains(t, log.Other, "/private/")
		if log.Type == LogTypeConsume {
			assert.Equal(t, "/v1/chat", log.RequestPath)
			assert.NotContains(t, log.Other, "hidden")
			require.NotNil(t, log.TTFTMS)
			assert.Equal(t, 125.0, *log.TTFTMS)
			assert.Equal(t, 150, log.Quota)
			require.NotNil(t, log.CostQuota)
			assert.Equal(t, "60", log.CostQuota.String())
			assert.False(t, log.CostBackfilled)
			var detail map[string]any
			require.NoError(t, common.UnmarshalJsonStr(log.Other, &detail))
			assert.Equal(t, operation_setting.USDExchangeRate, detail["billing_usd_to_cny_rate"])
			assert.NotContains(t, detail, "quota_currency")
		}
	}

	var user User
	require.NoError(t, DB.First(&user, 42).Error)
	assert.Equal(t, "198.51.100.24", user.LastUsedIP)
}

func TestLoginAndUsageIPSurviveDiagnosticRetention(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{})
	require.NoError(t, DB.Create(&User{Id: 102, Username: "sample"}).Error)
	UpdateUserLastLoginAtWithIP(102, "203.0.113.9")
	UpdateUserLastUsedIP(102, "198.51.100.3")
	var user User
	require.NoError(t, DB.First(&user, 102).Error)
	assert.Equal(t, "203.0.113.9", user.LastLoginIP)
	assert.Equal(t, "198.51.100.3", user.LastUsedIP)
}

func TestRecordUsageIsIdempotentByEventID(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Log{}, &UsageIncident{})

	first := Log{EventID: "idempotent-event", UserId: 9, CreatedAt: 100, Type: LogTypeConsume, Quota: 41}
	require.NoError(t, recordUsage(&first, UsageCustomer, "node-a", nil))
	replay := Log{EventID: "idempotent-event", UserId: 9, CreatedAt: 101, Type: LogTypeConsume, Quota: 99}
	require.NoError(t, recordUsage(&replay, UsageCustomer, "node-b", nil))

	var rows []Log
	require.NoError(t, LOG_DB.Where("event_id = ?", "idempotent-event").Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Equal(t, 41, rows[0].Quota)
	assert.Equal(t, int64(100), rows[0].CreatedAt)
	assert.Equal(t, "node-a", rows[0].NodeName)
}

func TestRecordTaskBillingLogPreservesTokenID(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &Token{}, &Log{}, &UsageIncident{})
	require.NoError(t, DB.Create(&User{Id: 55, Username: "task-user"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 77, UserId: 55, Name: "task-token", Key: "task-key"}).Error)

	RecordTaskBillingLog(RecordTaskBillingLogParams{
		EventID:   "mj:refund:token-preserved",
		UserId:    55,
		LogType:   LogTypeRefund,
		ChannelId: 9,
		ModelName: "mj_imagine",
		Quota:     123,
		TokenId:   77,
		Other:     map[string]interface{}{"task_id": "token-preserved"},
	})

	var log Log
	require.NoError(t, LOG_DB.Where("event_id = ?", "mj:refund:token-preserved").First(&log).Error)
	assert.Equal(t, 77, log.TokenId)
}
