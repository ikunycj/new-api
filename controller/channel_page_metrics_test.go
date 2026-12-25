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
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupChannelPageMetricsDB(t *testing.T, now time.Time) *gorm.DB {
	t.Helper()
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
	mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogs
		common.SetDatabaseTypes(mainType, logType)
		assert.NoError(t, tx.Rollback().Error)
	})
	schema := fmt.Sprintf("channel_metrics_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	model.DB, model.LOG_DB = tx, tx
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	require.NoError(t, tx.AutoMigrate(&model.Channel{}, &model.ChannelProbeState{}, &model.ChannelProbeHistory{}, &model.UsageIncident{}))
	setupGroupReferences(t, tx, "default")
	require.NoError(t, model.CreateLogSchema(tx, now.Add(-time.Hour)))
	return tx
}

func TestChannelPageMetricsBeforeFirstPublication(t *testing.T) {
	now := time.Now()
	tx := setupChannelPageMetricsDB(t, now)
	require.NoError(t, tx.Create(&model.Channel{Id: 5, Name: "test", Key: "fixture"}).Error)
	require.NoError(t, tx.Create(&model.ChannelProbeHistory{ChannelID: 5, Success: true, CheckedAt: now.Unix() - 60}).Error)
	ms := 123.5
	require.NoError(t, tx.Create(&model.Log{
		EventID: "stream", ChannelId: 5, CreatedAt: now.Unix() - 60, Type: model.LogTypeConsume, IsStream: true, TTFTMS: &ms,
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
	for _, key := range []string{"daily_cache_input_tokens", "daily_cache_read_tokens", "daily_cost_quota", "daily_tokens"} {
		assert.Contains(t, row, key)
		assert.Nil(t, row[key])
	}
	for _, key := range []string{"total_tokens", "total_cost_cny", "previous_day_probe_success_rate", "previous_day_average_ttft_ms"} {
		assert.NotContains(t, row, key)
	}
}

func TestChannelPageMetricsUseCacheLimitsOutsideCurrentPage(t *testing.T) {
	now := time.Now()
	tx := setupChannelPageMetricsDB(t, now)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"cache":{"name":"缓存优先","price_weight":1,"availability_weight":0,"load_weight":0,
			"daily_cache_hit_rate_weight":1,"min_daily_cache_hit_rate":50}},"group_bindings":{"1":"cache"}
	}`))
	require.NoError(t, tx.Create(&[]model.Channel{
		{Id: 5, Name: "page", Key: "fixture", Group: "1", PriceMultiplier: 1},
		{Id: 6, Name: "off-page", Key: "fixture", Group: "1", PriceMultiplier: 0.1},
	}).Error)
	// Use the first complete five-minute bucket, even immediately after midnight.
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix()
	require.NoError(t, tx.Table("usage_progress").Where("id = 1").Updates(map[string]any{"from_at": day, "until_at": day + 300}).Error)
	require.NoError(t, tx.Exec(`INSERT INTO usage_5m (bucket_start, user_id, token_id, model_name, use_group, channel_id, node_name, cache_input, cache_read)
		VALUES (?, 1, 1, 'm', '1', 5, '', 200, 150), (?, 1, 1, 'm', '1', 6, '', 200, 0)`, day, day).Error)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/runtime-metrics", strings.NewReader(`{"ids":[5],"group":"1"}`))
	GetChannelPageMetrics(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool                      `json:"success"`
		Data    map[string]map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success, recorder.Body.String())
	require.Len(t, response.Data, 1)
	row := response.Data["5"]
	assert.Equal(t, 200.0, row["daily_cache_input_tokens"])
	assert.Equal(t, 150.0, row["daily_cache_read_tokens"])
	// Channel 6 misses the threshold, so channel 5 earns the full price score.
	assert.Equal(t, 87.5, row["priority_score"])
}
