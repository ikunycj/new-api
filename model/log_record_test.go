package model

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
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
	setupPostgresAnalyticsTestDB(t, &User{}, &Log{}, &UsageEvent{}, &UsageIncident{})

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
	RecordConsumeLog(consumeContext, 42, RecordConsumeLogParams{
		ModelName: "test-model",
		Content:   "consume",
		Other:     map[string]any{"group_ratio": 1.0},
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
		var event UsageEvent
		require.NoError(t, LOG_DB.First(&event, "event_id = ?", log.EventID).Error)
		assert.Equal(t, "/private/v1/messages", event.UpstreamPath)
		assert.NotContains(t, log.Other, "/private/")
		if log.Type == LogTypeConsume {
			var detail map[string]any
			require.NoError(t, common.UnmarshalJsonStr(log.Other, &detail))
			assert.Equal(t, event.ExchangeRate.InexactFloat64(), detail["billing_usd_to_cny_rate"])
			assert.Equal(t, "USD", detail["quota_currency"])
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
