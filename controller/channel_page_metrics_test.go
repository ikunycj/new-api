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
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestChannelPageMetricsBeforeFirstPublication(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL channel metrics tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, pool.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	previousDB, previousLogs := model.DB, model.LOG_DB
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogs
		assert.NoError(t, tx.Rollback().Error)
	})
	schema := fmt.Sprintf("channel_metrics_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	model.DB, model.LOG_DB = tx, tx
	now := time.Now()
	require.NoError(t, tx.AutoMigrate(&model.Channel{}, &model.ChannelProbeState{}, &model.ChannelProbeHistory{}))
	setupGroupReferences(t, tx, "default")
	require.NoError(t, model.CreateLogSchema(tx, now.Add(-time.Hour)))
	require.NoError(t, tx.Create(&model.Channel{Id: 5, Name: "test", Key: "fixture"}).Error)
	require.NoError(t, tx.Create(&model.ChannelProbeHistory{ChannelID: 5, Success: true, CheckedAt: now.Unix() - 60}).Error)
	ms := 123.5
	require.NoError(t, tx.Create(&model.UsageEvent{
		EventID: "stream", ChannelID: 5, OccurredAt: now.Unix() - 60, Kind: model.LogTypeConsume, IsStream: true, TTFTMS: &ms,
	}).Error)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/runtime-metrics", strings.NewReader(`{"ids":[5]}`))
	GetChannelPageMetrics(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool                      `json:"success"`
		Data    map[string]map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success, recorder.Body.String())
	row := response.Data["5"]
	require.NotNil(t, row)
	assert.Equal(t, 100.0, row["last_24h_probe_success_rate"])
	assert.Equal(t, 1.0, row["last_24h_probe_sample_count"])
	assert.Equal(t, ms, row["last_24h_average_ttft_ms"])
	assert.Equal(t, 1.0, row["last_24h_ttft_sample_count"])
	for _, key := range []string{"daily_cache_input_tokens", "daily_cache_read_tokens", "daily_cost_cny", "daily_tokens"} {
		assert.Contains(t, row, key)
		assert.Nil(t, row[key])
	}
	for _, key := range []string{"total_tokens", "total_cost_cny", "previous_day_probe_success_rate", "previous_day_average_ttft_ms"} {
		assert.NotContains(t, row, key)
	}
}
