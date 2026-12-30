package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupStatusCustomModelPostgres(t *testing.T) {
	channel, userID, transport, _ := setupFingerprintTest(t, http.StatusOK)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios)) })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	db := model.DB
	require.NoError(t, db.AutoMigrate(&model.ChannelMonitor{}, &model.ChannelMonitorHistory{}))
	channel.Status = common.ChannelStatusEnabled
	channel.Models = "gpt-4o,gpt-default"
	require.NoError(t, db.Save(channel).Error)
	require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", channel.Id).Update("enabled", true).Error)
	require.NoError(t, db.Create(&model.Ability{Group: channel.Group, Model: "gpt-default", ChannelId: channel.Id, Enabled: true}).Error)
	monitor := &model.ChannelMonitor{
		PricingGroup: channel.Group, TestModel: "gpt-default", Enabled: true,
		TimeoutSeconds: 15, IntervalSeconds: 60, NextCheckAt: common.GetPointer(common.GetTimestamp() + 60),
	}
	require.NoError(t, model.CreateChannelMonitor(monitor))

	status := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(status)
	c.Set("id", userID)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/", nil)
	GetGroupStatus(c)
	var catalog struct {
		Data struct{ Items []groupStatusResponse }
	}
	require.NoError(t, common.Unmarshal(status.Body.Bytes(), &catalog))
	require.Len(t, catalog.Data.Items, 1, status.Body.String())
	assert.Equal(t, "gpt-default", catalog.Data.Items[0].TestModel)
	assert.Equal(t, []string{"gpt-4o", "gpt-default"}, catalog.Data.Items[0].TestModels)

	post := func(path, body string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("id", userID)
		id := strconv.Itoa(monitor.Id)
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Request = httptest.NewRequest(http.MethodPost, "/api/group-status/"+id+"/"+path, strings.NewReader(body))
		handler(c)
		return w
	}
	invalid := post("iq-test", `{"engine":"fingerprint","test_model":"other-group"}`, RunGroupStatusIQTest)
	assert.Contains(t, invalid.Body.String(), `"success":false`)
	require.Empty(t, transport.snapshot())
	availability := post("test", `{"test_model":"gpt-4o"}`, RunGroupStatusTest)
	var response struct {
		Success bool
		Data    struct{ Result groupStatusTestResultResponse }
	}
	require.NoError(t, common.Unmarshal(availability.Body.Bytes(), &response))
	require.True(t, response.Success, availability.Body.String())
	assert.True(t, response.Data.Result.Success)
	require.Len(t, transport.snapshot(), 1)
	assert.Equal(t, "mapped-model", transport.snapshot()[0].model)

	const body = `{"engine":"pelican","test_model":"gpt-4o"}`
	cooldown := post("iq-test", body, RunGroupStatusIQTest)
	assert.Equal(t, http.StatusTooManyRequests, cooldown.Code)
	require.NoError(t, model.CompleteChannelMonitorUserTest(monitor.Id, common.GetTimestamp()))
	transport.reply = `<html><body><svg><circle /><animate attributeName="x" values="0;10" dur="1s" repeatCount="indefinite" /></svg></body></html>`
	iq := post("iq-test", body, RunGroupStatusIQTest)
	var result struct {
		Success bool
		Data    struct{ Result groupStatusIQTestRunResponse }
	}
	require.NoError(t, common.Unmarshal(iq.Body.Bytes(), &result))
	require.True(t, result.Success, iq.Body.String())
	require.Equal(t, model.IQTestSucceeded, result.Data.Result.Status)
	require.Zero(t, result.Data.Result.ID)
	var runCount int64
	require.NoError(t, db.Model(&model.ChannelIQTestRun{}).Count(&runCount).Error)
	assert.Zero(t, runCount)
	assert.Equal(t, "gpt-4o", result.Data.Result.TestModel)
	assert.Equal(t, "pelican", result.Data.Result.Engine)
	require.Len(t, transport.snapshot(), 2)
	assert.Equal(t, "mapped-model", transport.snapshot()[1].model)

	viewer := &model.User{Username: "monitor-viewer", AffCode: "VIEWER", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default"}
	require.NoError(t, db.Create(viewer).Error)
	status = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(status)
	c.Set("id", viewer.Id)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/", nil)
	GetGroupStatus(c)
	require.NoError(t, common.Unmarshal(status.Body.Bytes(), &catalog))
	require.Len(t, catalog.Data.Items, 1)
	item := catalog.Data.Items[0]
	assert.Equal(t, "gpt-default", item.TestModel)
	assert.Nil(t, item.LatestIQTest)
	assert.NotContains(t, status.Body.String(), `"html"`)

	// The administrator runs a separate preview. Only saving its ID publishes it.
	groupID := strconv.Itoa(monitor.PricingGroupID)
	adminPath := "/api/option/pricing-groups/" + groupID + "/iq-test"
	admin := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(admin)
	c.Set("id", userID)
	c.Params = gin.Params{{Key: "id", Value: groupID}}
	c.Request = httptest.NewRequest(http.MethodPost, adminPath, strings.NewReader(body))
	RunPricingGroupIQTest(c)
	var adminResult struct {
		Success bool
		Data    struct{ Result groupStatusIQTestRunResponse }
	}
	require.NoError(t, common.Unmarshal(admin.Body.Bytes(), &adminResult))
	require.True(t, adminResult.Success, admin.Body.String())
	require.Positive(t, adminResult.Data.Result.ID)
	assert.Equal(t, result.Data.Result.HTML, adminResult.Data.Result.HTML)
	var savedRun model.ChannelIQTestRun
	require.NoError(t, db.First(&savedRun, adminResult.Data.Result.ID).Error)
	assert.Equal(t, model.IQTestSourceGroupDefault, savedRun.Source)
	assert.Nil(t, savedRun.MonitorID)
	require.NotNil(t, savedRun.PricingGroupID)
	assert.Equal(t, monitor.PricingGroupID, *savedRun.PricingGroupID)
	detail := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(detail)
	c.Set("id", viewer.Id)
	id := strconv.Itoa(monitor.Id)
	c.Params = gin.Params{{Key: "id", Value: id}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/"+id+"/iq-test/latest", nil)
	GetLatestGroupStatusIQTest(c)
	var latest struct {
		Success bool
		Data    struct{ Result *groupStatusIQTestRunResponse }
	}
	require.NoError(t, common.Unmarshal(detail.Body.Bytes(), &latest))
	require.True(t, latest.Success, detail.Body.String())
	assert.Nil(t, latest.Data.Result)
	require.NoError(t, db.Table("pricing_groups").Where("id = ?", monitor.PricingGroupID).
		Updates(map[string]any{"default_iq_test_id": adminResult.Data.Result.ID, "show_default_iq_test": true}).Error)
	require.NoError(t, db.Create(&model.Ability{Group: channel.Group, Model: "embedding", ChannelId: channel.Id, Enabled: true}).Error)
	adminGet := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(adminGet)
	c.Set("id", userID)
	c.Params = gin.Params{{Key: "id", Value: groupID}}
	c.Request = httptest.NewRequest(http.MethodGet, adminPath, nil)
	GetPricingGroupIQTest(c)
	var adminCatalog struct {
		Success bool
		Data    struct {
			Result     *groupStatusIQTestRunResponse
			TestModels []string `json:"test_models"`
		}
	}
	require.NoError(t, common.Unmarshal(adminGet.Body.Bytes(), &adminCatalog))
	require.True(t, adminCatalog.Success, adminGet.Body.String())
	require.NotNil(t, adminCatalog.Data.Result)
	assert.Equal(t, adminResult.Data.Result.ID, adminCatalog.Data.Result.ID)
	assert.Equal(t, []string{"gpt-4o", "gpt-default"}, adminCatalog.Data.TestModels)
	detail = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(detail)
	c.Set("id", viewer.Id)
	c.Params = gin.Params{{Key: "id", Value: id}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/"+id+"/iq-test/latest", nil)
	GetLatestGroupStatusIQTest(c)
	require.NoError(t, common.Unmarshal(detail.Body.Bytes(), &latest))
	require.NotNil(t, latest.Data.Result)
	assert.Equal(t, adminResult.Data.Result.ID, latest.Data.Result.ID)
	assert.Equal(t, "gpt-4o", latest.Data.Result.TestModel)
	assert.Equal(t, transport.reply, latest.Data.Result.HTML)
	status = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(status)
	c.Set("id", viewer.Id)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/", nil)
	GetGroupStatus(c)
	require.NoError(t, common.Unmarshal(status.Body.Bytes(), &catalog))
	require.Len(t, catalog.Data.Items, 1)
	require.NotNil(t, catalog.Data.Items[0].LatestIQTest)
	assert.Equal(t, adminResult.Data.Result.ID, catalog.Data.Items[0].LatestIQTest.ID)
	assert.NotContains(t, status.Body.String(), `"html"`)

	for _, table := range []any{&model.ChannelMonitorHistory{}, &model.ChannelProbeState{}} {
		var count int64
		require.NoError(t, db.Model(table).Count(&count).Error)
		assert.Zero(t, count, "%T", table)
	}
	saved, err := model.GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Equal(t, monitor.TestModel, saved.TestModel)
	assert.Equal(t, monitor.NextCheckAt, saved.NextCheckAt)
	assert.Nil(t, saved.LastCheckedAt)
	require.NotNil(t, saved.UserTestAvailableAt)
	assert.Greater(t, *saved.UserTestAvailableAt, common.GetTimestamp())

	require.NoError(t, model.CompleteChannelMonitorUserTest(monitor.Id, common.GetTimestamp()))
	noBody := post("test", "", RunGroupStatusTest)
	require.NoError(t, common.Unmarshal(noBody.Body.Bytes(), &response))
	require.True(t, response.Success, noBody.Body.String())
	history, err := model.ListChannelMonitorHistory(monitor.Id, 10)
	require.NoError(t, err)
	require.Len(t, history, 1)

	require.NoError(t, db.Model(monitor).Update("test_model", "gpt-4o").Error)
	status = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(status)
	c.Set("id", viewer.Id)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/", nil)
	GetGroupStatus(c)
	require.NoError(t, common.Unmarshal(status.Body.Bytes(), &catalog))
	require.Len(t, catalog.Data.Items, 1)
	assert.Equal(t, "gpt-4o", catalog.Data.Items[0].TestModel)
	require.Len(t, catalog.Data.Items[0].RecentResults, 1)
	assert.Equal(t, "gpt-default", catalog.Data.Items[0].RecentResults[0].TestModel)

	require.NoError(t, db.Model(monitor).Update("enabled", false).Error)
	status = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(status)
	c.Set("id", viewer.Id)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/", nil)
	GetGroupStatus(c)
	require.NoError(t, common.Unmarshal(status.Body.Bytes(), &catalog))
	assert.Empty(t, catalog.Data.Items)
	detail = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(detail)
	c.Set("id", viewer.Id)
	c.Params = gin.Params{{Key: "id", Value: id}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/group-status/"+id+"/iq-test/latest", nil)
	GetLatestGroupStatusIQTest(c)
	assert.Equal(t, http.StatusNotFound, detail.Code)
}

func TestGroupStatusUsesConfiguredPricingGroupLogo(t *testing.T) {
	previous, err := ratio_setting.ParsePersistedPricingGroupConfiguration(
		ratio_setting.GroupRatio2JSONString(), ratio_setting.PricingGroupEnabled2JSONString(),
		ratio_setting.PricingGroupOrder2JSONString(), ratio_setting.PricingGroupRetryPolicy2JSONString(),
		ratio_setting.PricingGroupRoutingStrategy2JSONString(), ratio_setting.PricingGroupRemark2JSONString(),
		ratio_setting.PricingGroupDisplayName2JSONString(), ratio_setting.PricingGroupModelAllowlist2JSONString(),
	)
	require.NoError(t, err)
	previous.GroupIDs = ratio_setting.GetPricingGroupIDsCopy()
	previous.GroupTypes = ratio_setting.GetPricingGroupTypesCopy()
	previous.GroupLogoTypes = ratio_setting.GetPricingGroupLogoTypesCopy()
	t.Cleanup(func() { ratio_setting.ApplyPricingGroupConfiguration(previous) })

	ratio_setting.ApplyPricingGroupConfiguration(&ratio_setting.PricingGroupConfiguration{
		GroupRatios:    map[string]float64{"selected": 1, "other": 1},
		GroupLogoTypes: map[string]int{"selected": constant.ChannelTypeAnthropic},
	})
	for group, expected := range map[string]int{"selected": constant.ChannelTypeAnthropic, "other": constant.ChannelTypeAdvancedCustom} {
		response := channelMonitorViewToGroupStatus(&service.ChannelMonitorView{
			Monitor: &model.ChannelMonitor{PricingGroup: group, TestModel: "same-model"},
		})
		data, err := common.Marshal(response)
		require.NoError(t, err)
		var item struct {
			LogoType int `json:"logo_type"`
		}
		require.NoError(t, common.Unmarshal(data, &item))
		assert.Equal(t, expected, item.LogoType, group)
	}
}
