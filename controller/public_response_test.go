package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestRelayInvalidCallerRequestReturnsBadRequest(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
	}{
		{"missing model", `{}`, "model is required"},
		{"missing messages", `{"model":"test-model","messages":[]}`, "field messages is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(common.RequestIdKey, "req_invalid_caller")
			Relay(c, types.RelayFormatOpenAI)
			require.Equal(t, http.StatusBadRequest, w.Code)
			var response struct {
				Error types.PublicOpenAIError `json:"error"`
			}
			require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
			assert.Equal(t, "invalid_request", response.Error.Code)
			assert.Equal(t, tc.message, response.Error.Message)
			assert.Equal(t, "req_invalid_caller", response.Error.RequestID)
			assert.NotContains(t, w.Body.String(), "channel_id")
		})
	}
}

func TestUserQuotaResponseProjectsChannelWithoutChangingAdminDataPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL public quota response tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	previousDB, previousLogs, previousCache, previousExport := model.DB, model.LOG_DB, common.MemoryCacheEnabled, common.DataExportEnabled
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.MemoryCacheEnabled, common.DataExportEnabled = previousDB, previousLogs, previousCache, previousExport
		assert.NoError(t, tx.Rollback().Error)
		assert.NoError(t, sqlDB.Close())
	})
	schema := fmt.Sprintf("public_quota_test_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec(`CREATE SCHEMA "`+schema+`"`).Error)
	require.NoError(t, tx.Exec(`SET LOCAL search_path TO "`+schema+`"`).Error)
	model.DB, model.LOG_DB, common.MemoryCacheEnabled, common.DataExportEnabled = tx, tx, false, true
	require.NoError(t, tx.AutoMigrate(&model.User{}, &model.Channel{}))
	require.NoError(t, tx.Create(&model.Channel{Id: 923, Name: "private-supplier", Key: "test-key"}).Error)
	require.NoError(t, model.CreateLogSchema(tx, time.Unix(3600, 0)))
	require.NoError(t, tx.Exec("UPDATE usage_progress SET until_at=7200,revision=1,snapshot='10:10:' WHERE id=1").Error)
	require.NoError(t, tx.Exec(`INSERT INTO usage_1h (bucket_start,user_id,token_id,channel_id,model_name,use_group,node_name,quota,prompt_tokens,completion_tokens,count,consume_count)
		VALUES (3600,7,1,923,'public-model','paid','',50,10,0,1,1),(3600,8,1,923,'other-model','paid','',90,20,0,2,2)`).Error)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("id", 7)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/data/self?start_timestamp=3600&end_timestamp=7199", nil)
	GetUserQuotaDates(c)
	var response struct {
		Success bool              `json:"success"`
		Data    []model.QuotaData `json:"data"`
	}
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.Len(t, response.Data, 1)
	assert.Equal(t, 1, response.Data[0].ChannelID)
	assert.Equal(t, "auto", response.Data[0].ChannelName)
	assert.Equal(t, 50, response.Data[0].Quota)
	assert.Equal(t, 10, response.Data[0].TokenUsed)
	assert.NotContains(t, w.Body.String(), "balance_usage")
	t.Run("optional wallet comparison", func(t *testing.T) {
		require.NoError(t, tx.AutoMigrate(&model.UsageIncident{}))
		require.NoError(t, tx.Create(&model.Log{
			EventID: "wallet", GroupRatio: decimal.NewFromFloat(0.1), UserId: 7, CreatedAt: 3601, Type: model.LogTypeConsume, Quota: 50, Other: `{"billing_source":"wallet"}`,
		}).Error)
		require.NoError(t, tx.Exec("UPDATE logs SET ingest_xid=9 WHERE event_id='wallet'").Error)
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("id", 7)
		ctx.Request = httptest.NewRequest(http.MethodGet, c.Request.URL.String()+"&include_balance_usage=true", nil)
		GetUserQuotaDates(ctx)
		require.Equal(t, http.StatusOK, recorder.Code)
		var result struct {
			Success bool              `json:"success"`
			Data    []model.QuotaData `json:"data"`
			Balance map[string]any    `json:"balance_usage"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &result))
		require.True(t, result.Success, recorder.Body.String())
		assert.Equal(t, response.Data, result.Data)
		assert.Equal(t, map[string]any{"wallet_quota": 50.0, "official_quota": 500.0}, result.Balance)
	})
	adminData, err := model.GetAllQuotaDates(3600, 7199, "")
	require.NoError(t, err)
	require.Len(t, adminData, 2)
	for _, row := range adminData {
		assert.Equal(t, 923, row.ChannelID)
		assert.Equal(t, "private-supplier #923", row.ChannelName)
	}
	var stored model.QuotaData
	require.NoError(t, tx.Table("usage_1h").Where("user_id = ?", 7).Take(&stored).Error)
	assert.Equal(t, 923, stored.ChannelID)
}
