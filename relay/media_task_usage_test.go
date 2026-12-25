package relay

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupMediaTaskPostgres(t *testing.T, tables ...any) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL media task tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
	schema := fmt.Sprintf("media_tasks_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	previousDB, previousLogs := model.DB, model.LOG_DB
	mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
	cache, batch, logEnabled := common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogs
		common.SetDatabaseTypes(mainType, logType)
		common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled = cache, batch, logEnabled
	})
	model.DB, model.LOG_DB = tx, tx
	common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
	common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled = false, false, true
	require.NoError(t, tx.AutoMigrate(&model.Channel{}, &model.PricingGroup{}, &model.ChannelPricingGroup{}))
	require.NoError(t, tx.AutoMigrate(tables...))
}

func TestMidjourneyUsageFollowsSubmittedTaskPostgres(t *testing.T) {
	setupMediaTaskPostgres(t, &model.User{}, &model.Midjourney{}, &model.Log{})
	previousPrices := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() { assert.NoError(t, ratio_setting.UpdateModelPriceByJSONString(previousPrices)) })
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"mj_upscale":0.05,"swap_face":0.05}`))
	service.InitHttpClient()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/origin/mj/submit/change", "/origin/mj/task/parent/image-seed":
			assert.Equal(t, "origin", r.Header.Get("mj-api-secret"))
			_, _ = w.Write([]byte(`{"code":1,"result":"child"}`))
		case "/selected/mj/insight-face/swap":
			assert.Equal(t, "selected", r.Header.Get("mj-api-secret"))
			_, _ = w.Write([]byte(`{"code":1,"result":"swap"}`))
		default:
			t.Errorf("unexpected upstream path %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(upstream.Close)
	origin := &model.Channel{
		Id: 23, Type: constant.ChannelTypeMidjourney, Key: "disabled\norigin", BaseURL: common.GetPointer(upstream.URL + "/origin"),
		ChannelInfo:         model.ChannelInfo{IsMultiKey: true, MultiKeyStatusList: map[int]int{0: common.ChannelStatusManuallyDisabled}},
		PriceMultiplierMode: model.ChannelPriceMultiplierModeCNY, PriceMultiplier: 0.5,
	}
	selected := &model.Channel{
		Id: 24, Type: constant.ChannelTypeMidjourney, Key: "selected", BaseURL: common.GetPointer(upstream.URL + "/selected"),
		PriceMultiplierMode: model.ChannelPriceMultiplierModeCNY, PriceMultiplier: 1,
	}
	require.NoError(t, model.DB.Create(origin).Error)
	require.NoError(t, model.DB.Create(selected).Error)
	require.NoError(t, model.DB.Create(&model.User{Id: 7, Username: "media", Quota: 10_000_000}).Error)
	require.NoError(t, model.DB.Create(&model.Midjourney{UserId: 7, MjId: "parent", ChannelId: origin.Id, Status: "SUCCESS"}).Error)

	for _, tc := range []struct {
		path, body, modelName, taskID string
		channel                       *model.Channel
	}{
		{"/mj/submit/change", `{"taskId":"parent","action":"UPSCALE","index":1}`, "mj_upscale", "child", origin},
		{"/mj/insight-face/swap", `{"sourceBase64":"a","targetBase64":"b"}`, "swap_face", "swap", selected},
	} {
		t.Run(tc.modelName, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("id", 7)
			c.Set("group", "default")
			require.Nil(t, middleware.SetupContextForSelectedChannel(c, selected, tc.modelName))
			info, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)
			require.NoError(t, err)
			info.IsPlayground = true
			if tc.modelName == "swap_face" {
				require.Nil(t, RelaySwapFace(c, info))
			} else {
				require.Nil(t, RelayMidjourneySubmit(c, info))
			}
			task := model.GetByMJId(7, tc.taskID)
			require.NotNil(t, task)
			require.Positive(t, task.Quota)
			assert.Equal(t, tc.channel.Id, task.ChannelId)
			var log model.Log
			require.NoError(t, model.LOG_DB.Where("task_id = ? AND type = ?", task.MjId, model.LogTypeConsume).Take(&log).Error)
			assert.Equal(t, task.ChannelId, log.ChannelId)
			assert.Equal(t, task.Quota, log.Quota)
			require.NotNil(t, log.CostQuota)
			assert.True(t, log.CostQuota.Equal(decimal.NewFromInt(int64(task.Quota)).Mul(tc.channel.CostPrice().Unit)))
			price, ok := common.GetContextKeyType[model.ChannelCostPrice](c, constant.ContextKeyChannelCostPrice)
			require.True(t, ok)
			assert.Equal(t, tc.channel.CostPrice(), price)
			channel, err := model.GetChannelById(task.ChannelId, false)
			require.NoError(t, err)
			assert.Equal(t, int64(task.Quota), channel.UsedQuota)
		})
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/mj/task/parent/image-seed", nil)
	c.Params = gin.Params{{Key: "id", Value: "parent"}}
	c.Set("id", 7)
	require.Nil(t, RelayMidjourneyTaskImageSeed(c))
	assert.Equal(t, http.StatusOK, c.Writer.Status())
}

func TestResolveOriginTaskLocksRemixCostPostgres(t *testing.T) {
	setupMediaTaskPostgres(t, &model.Task{})
	origin := &model.Channel{Id: 23, Key: "origin", PriceMultiplierMode: model.ChannelPriceMultiplierModeCNY, PriceMultiplier: 0.5}
	require.NoError(t, model.DB.Create(origin).Error)
	require.NoError(t, model.DB.Create(&model.Task{
		UserId: 7, TaskID: "video", ChannelId: origin.Id, Group: "default", Properties: model.Properties{OriginModelName: "sora-2"},
	}).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/video/remix", nil)
	c.Params = gin.Params{{Key: "video_id", Value: "video"}}
	c.Set("id", 7)
	c.Set("group", "default")
	info, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	require.NoError(t, err)
	require.Nil(t, ResolveOriginTask(c, info))
	assert.Equal(t, origin.Id, info.ChannelId)
	assert.Equal(t, origin.Key, info.ApiKey)
	price, ok := common.GetContextKeyType[model.ChannelCostPrice](c, constant.ContextKeyChannelCostPrice)
	require.True(t, ok)
	assert.Equal(t, origin.CostPrice(), price)
}
