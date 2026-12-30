package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserInFlightRatesPostgres(t *testing.T) {
	now := time.Now()
	tx := setupChannelPageMetricsDB(t, now)
	require.NoError(t, tx.Create(&[]model.Log{
		{UserId: 7, Type: model.LogTypeConsume, CreatedAt: now.Unix(), PromptTokens: 12, CompletionTokens: 5},
		{UserId: 7, Type: model.LogTypeConsume, CreatedAt: now.Unix() - 60, PromptTokens: 100},
		{UserId: 8, Type: model.LogTypeConsume, CreatedAt: now.Unix(), PromptTokens: 200},
		{UserId: 7, Type: model.LogTypeError, CreatedAt: now.Unix()},
		{UserId: 7, Type: model.LogTypeConsume, CreatedAt: now.Unix(), EventID: "task:settle:job"},
		{UserId: 7, Type: model.LogTypeConsume, CreatedAt: now.Unix(), EventID: "fee:violation:job"},
	}).Error)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("id", 7)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/user/self/in-flight?user_id=8", nil)
	GetUserInFlight(c)
	var response struct {
		Success bool
		Data    map[string]any
	}
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
	require.True(t, response.Success)
	assert.Contains(t, response.Data, "in_flight")
	assert.Equal(t, 1.0, response.Data["rpm"])
	assert.Equal(t, 17.0, response.Data["tpm"])
}

func TestLogStatRequestFiltersAndCoveragePostgres(t *testing.T) {
	// The fixture starts collection an hour before the supplied time.
	tx := setupChannelPageMetricsDB(t, time.Unix(7200, 0))
	require.NoError(t, tx.Create(&[]model.Log{
		{EventID: "first", UserId: 7, ChannelId: 5, CreatedAt: 3601, Type: model.LogTypeConsume, RequestId: "shared", UpstreamRequestId: "up", Quota: 10},
		{EventID: "second", UserId: 7, ChannelId: 5, CreatedAt: 3602, Type: model.LogTypeConsume, RequestId: "other", UpstreamRequestId: "up", Quota: 20},
		{EventID: "third", UserId: 8, ChannelId: 6, CreatedAt: 3603, Type: model.LogTypeConsume, RequestId: "shared", UpstreamRequestId: "different", Quota: 40},
		{EventID: "live", UserId: 7, ChannelId: 5, CreatedAt: 3900, Type: model.LogTypeConsume, RequestId: "live", Quota: 80},
	}).Error)
	_, err := model.RunConsoleRollup(t.Context(), 3900)
	require.NoError(t, err)
	require.NoError(t, tx.Create(&model.UsageIncident{EventID: "gap", ChannelID: 6, StartAt: 3899, EndAt: 3900}).Error)

	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("id", 7) })
	router.GET("/api/log/stat", GetLogsStat)
	router.GET("/api/log/self/stat", GetLogsSelfStat)
	for _, tc := range []struct {
		name, path                     string
		quota                          int
		truncated, incidents, complete bool
	}{
		{"admin local ID across users", "/api/log/stat?request_id=shared&start_timestamp=3600&end_timestamp=3898", 50, false, false, true},
		{"admin upstream ID", "/api/log/stat?upstream_request_id=up&start_timestamp=3600&end_timestamp=3898", 30, false, false, true},
		{"admin intersects both IDs", "/api/log/stat?request_id=shared&upstream_request_id=up&start_timestamp=3600&end_timestamp=3898", 10, false, false, true},
		{"admin live tail on unaffected channel", "/api/log/stat?channel=5&start_timestamp=3600&end_timestamp=3900", 110, false, false, false},
		{"admin collection gap", "/api/log/stat?start_timestamp=3600&end_timestamp=3899", 70, false, true, false},
		{"self uses authenticated user", "/api/log/self/stat?user_id=8&request_id=shared&start_timestamp=3600&end_timestamp=3898", 10, false, false, true},
		{"self partial history", "/api/log/self/stat?start_timestamp=3599&end_timestamp=3898", 30, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, w.Code)
			var response struct {
				Success bool `json:"success"`
				Data    struct {
					Quota    int            `json:"quota"`
					Coverage map[string]any `json:"coverage"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
			require.True(t, response.Success, w.Body.String())
			assert.Equal(t, tc.quota, response.Data.Quota)
			assert.Equal(t, map[string]any{
				"available_from": 3600.0, "published_until": 3900.0,
				"truncated": tc.truncated, "has_incidents": tc.incidents, "complete": tc.complete,
			}, response.Data.Coverage)
		})
	}
	for _, query := range []string{"upstream_request_id=up", "channel=5", "channel_id=5"} {
		t.Run("self rejects "+query, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/log/self/stat?"+query, nil))
			require.Equal(t, http.StatusOK, w.Code)
			assert.JSONEq(t, `{"success":false,"message":"不支持按内部渠道或上游请求 ID 查询"}`, w.Body.String())
		})
	}
}
