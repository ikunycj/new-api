package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestFilterVendorsByPricingUsesDistinctReferencedVendors(t *testing.T) {
	vendors := []model.PricingVendor{
		{ID: 1, Name: "OpenAI"},
		{ID: 2, Name: "xAI"},
		{ID: 3, Name: "讯飞"},
	}
	pricing := []model.Pricing{
		{ModelName: "gpt-5", VendorID: 1, EnableGroup: []string{"default", "vip"}},
		{ModelName: "gpt-5-mini", VendorID: 1, EnableGroup: []string{"default"}},
		{ModelName: "grok-4", VendorID: 2, EnableGroup: []string{"vip"}},
	}

	filtered := filterVendorsByPricing(vendors, pricing)

	require.Equal(t, []model.PricingVendor{
		{ID: 1, Name: "OpenAI"},
		{ID: 2, Name: "xAI"},
	}, filtered)
}

func TestFilterVendorsByPricingReturnsEmptyWithoutVendorReferences(t *testing.T) {
	vendors := []model.PricingVendor{{ID: 1, Name: "OpenAI"}}
	pricing := []model.Pricing{{ModelName: "unmapped-model", VendorID: 0}}

	require.Empty(t, filterVendorsByPricing(vendors, pricing))
}

func TestGetPricingUsesDefaultGroupCatalogAndEffectiveModelMemberships(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run pricing catalog tests")
	}
	conn, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := conn.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, pool.Close()) })
	db := conn.Begin()
	require.NoError(t, db.Error)
	t.Cleanup(func() { assert.NoError(t, db.Rollback().Error) })
	schema := fmt.Sprintf("pricing_catalog_%d", time.Now().UnixNano())
	require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, db.Exec("SET LOCAL search_path TO "+schema).Error)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}))
	setupGroupReferences(t, db, "default", "ChatGPT企业", "viewer-only")
	previousDB, previousRedis, previousMain := model.DB, common.RedisEnabled, common.MainDatabaseType()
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
	previous.GroupTags = make(map[string][]ratio_setting.PricingGroupTag, len(previous.GroupOrder))
	for _, group := range previous.GroupOrder {
		previous.GroupTags[group] = ratio_setting.GetPricingGroupTags(group)
	}
	previousPermissions := setting.UserGroupPricingGroups2JSONString()
	t.Cleanup(func() {
		model.DB, common.RedisEnabled = previousDB, previousRedis
		common.SetMainDatabaseType(previousMain)
		ratio_setting.ApplyPricingGroupConfiguration(previous)
		require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(previousPermissions))
		model.InvalidatePricingCache()
	})

	model.DB, common.RedisEnabled = db, false
	common.SetMainDatabaseType(common.DatabaseTypePostgreSQL)
	publicTag := ratio_setting.PricingGroupTag{ID: 1, Name: "低延迟", Color: "violet"}
	privateTag := ratio_setting.PricingGroupTag{ID: 2, Name: "内部专用", Color: "slate"}
	ratio_setting.ApplyPricingGroupConfiguration(&ratio_setting.PricingGroupConfiguration{
		GroupRatios:         map[string]float64{"1": 1, "2": 0.8, "3": 0.6},
		GroupEnabled:        map[string]bool{"1": true, "2": false, "3": true},
		GroupOrder:          []string{"2", "1", "3"},
		GroupDisplayNames:   map[string]string{"1": "default", "2": "ChatGPT企业", "3": "viewer-only"},
		GroupRemarks:        map[string]string{"1": "常规定价", "3": "私有备注"},
		GroupLogoTypes:      map[string]int{"1": constant.ChannelTypeAnthropic, "3": constant.ChannelTypeDeepSeek},
		GroupTags:           map[string][]ratio_setting.PricingGroupTag{"1": {publicTag}, "3": {privateTag}},
		GroupModelAllowlist: map[string][]string{"1": {"allowed-model"}},
	})
	require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(`{"default":["1","2"],"viewer":["3"]}`))

	require.NoError(t, db.Create(&model.User{
		Id:       9201,
		Username: "pricing-catalog-viewer",
		Password: "password",
		Group:    "viewer",
		Status:   common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&model.Channel{Id: 9201, Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "1", Model: "allowed-model", ChannelId: 9201, Enabled: true},
		{Group: "1", Model: "denied-model", ChannelId: 9201, Enabled: true},
		{Group: "1", Model: "shared-model", ChannelId: 9201, Enabled: true},
		{Group: "3", Model: "shared-model", ChannelId: 9201, Enabled: true},
	}).Error)
	model.InvalidatePricingCache()

	ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/group/pricing-groups", nil, 9201)
	GetPricingGroups(ctx)
	var admin struct {
		Success      bool                                       `json:"success"`
		GroupRemarks map[string]string                          `json:"group_remarks"`
		GroupTags    map[string][]ratio_setting.PricingGroupTag `json:"group_tags"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &admin))
	require.True(t, admin.Success)
	assert.Equal(t, map[string]string{"1": "常规定价", "3": "私有备注"}, admin.GroupRemarks)
	assert.Equal(t, map[string][]ratio_setting.PricingGroupTag{"1": {publicTag}, "2": {}, "3": {privateTag}}, admin.GroupTags)

	ctx, recorder = newAuthenticatedContext(t, http.MethodGet, "/api/user/self/groups", nil, 9201)
	GetUserGroups(ctx)
	var user struct {
		Success bool `json:"success"`
		Data    map[string]struct {
			Remark string                          `json:"remark"`
			Tags   []ratio_setting.PricingGroupTag `json:"tags"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &user))
	require.True(t, user.Success)
	require.Len(t, user.Data, 1)
	assert.Equal(t, "私有备注", user.Data["3"].Remark)
	assert.Equal(t, []ratio_setting.PricingGroupTag{privateTag}, user.Data["3"].Tags)

	getModelGroups := func() map[string][]string {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
		ctx.Set("id", 9201)
		GetPricing(ctx)

		require.Equal(t, http.StatusOK, recorder.Code)
		var payload struct {
			Success        bool                                       `json:"success"`
			Data           []model.Pricing                            `json:"data"`
			GroupRatio     map[string]float64                         `json:"group_ratio"`
			GroupRemarks   map[string]string                          `json:"group_remarks"`
			GroupLogoTypes map[string]int                             `json:"group_logo_types"`
			GroupTags      map[string][]ratio_setting.PricingGroupTag `json:"group_tags"`
			UsableGroup    map[string]string                          `json:"usable_group"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
		require.True(t, payload.Success)
		assert.Equal(t, map[string]float64{"1": 1, "2": 0.8}, payload.GroupRatio)
		assert.Equal(t, map[string]string{"1": "default", "2": "ChatGPT企业"}, payload.UsableGroup)
		assert.Equal(t, map[string]string{"1": "常规定价"}, payload.GroupRemarks)
		assert.Equal(t, map[string]int{"1": constant.ChannelTypeAnthropic, "2": constant.ChannelTypeAdvancedCustom}, payload.GroupLogoTypes)
		assert.Equal(t, map[string][]ratio_setting.PricingGroupTag{"1": {publicTag}, "2": {}}, payload.GroupTags)
		groupsByModel := make(map[string][]string)
		for _, item := range payload.Data {
			groupsByModel[item.ModelName] = item.EnableGroup
		}
		return groupsByModel
	}
	assert.Equal(t, map[string][]string{
		"allowed-model": {"1"},
		"shared-model":  {"3"},
	}, getModelGroups())
	assert.ElementsMatch(t, []string{"1", "3"}, model.GetModelEnableGroups("shared-model"))

	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{"1":["allowed-model","denied-model","shared-model"]}`))
	groupsByModel := getModelGroups()
	assert.Equal(t, []string{"1"}, groupsByModel["denied-model"])
	assert.ElementsMatch(t, []string{"1", "3"}, groupsByModel["shared-model"])
}

func TestGetUserGroupsKeepsPricingKeysAndReturnsDisplayNames(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	previousOrder := ratio_setting.PricingGroupOrder2JSONString()
	previousDisplayNames := ratio_setting.PricingGroupDisplayName2JSONString()
	previousPermissions := setting.UserGroupPricingGroups2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousEnabled))
		require.NoError(t, ratio_setting.UpdatePricingGroupOrderByJSONString(previousOrder))
		require.NoError(t, ratio_setting.UpdatePricingGroupDisplayNameByJSONString(previousDisplayNames))
		require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(previousPermissions))
	})

	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"ChatGPT高质量":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"ChatGPT高质量":true}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupOrderByJSONString(`["ChatGPT高质量"]`))
	require.NoError(t, ratio_setting.UpdatePricingGroupDisplayNameByJSONString(`{"ChatGPT高质量":"高质量模型"}`))
	require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(`{"VIP":["ChatGPT高质量"]}`))
	require.NoError(t, db.Create(&model.User{
		Id:       9202,
		Username: "pricing-group-user",
		Password: "password",
		Group:    "VIP",
		Status:   common.UserStatusEnabled,
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/self/groups", nil)
	ctx.Set("id", 9202)

	GetUserGroups(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload struct {
		Success bool `json:"success"`
		Data    map[string]struct {
			Desc string `json:"desc"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Success)
	group, ok := payload.Data["ChatGPT高质量"]
	require.True(t, ok)
	assert.Equal(t, "高质量模型", group.Desc)
}
