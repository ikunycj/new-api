package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAnnouncementsPagination(t *testing.T) {
	setting := console_setting.GetConsoleSetting()
	original := *setting
	t.Cleanup(func() { *setting = original })
	setting.Announcements = `[
		{"id":"old","content":"Old","publishDate":"2020-01-01T00:00:00Z","type":"warning"},
		{"id":"new","content":"New","publishDate":"2021-01-01T00:00:00Z","importance":5},
		{"id":"future","content":"Scheduled","publishDate":"2999-01-01T00:00:00Z"},
		{"id":"withdrawn","content":"Withdrawn","withdrawn":true},
		{"id":"expired","content":"Expired","expiresAt":"2020-01-01T00:00:00Z"}
	]`
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name, query, id string
		enabled         bool
		page, size      int
		total, stars    int
	}{
		{name: "first", query: "?p=1&page_size=1", id: "new", enabled: true, page: 1, size: 1, total: 2, stars: 5},
		{name: "second", query: "?p=2&page_size=1", id: "old", enabled: true, page: 2, size: 1, total: 2, stars: 4},
		{name: "out of range", query: "?p=9223372036854775807&page_size=100", enabled: true, page: 9223372036854775807, size: 100, total: 2},
		{name: "disabled", query: "?p=-1&page_size=-10", page: 1, size: common.ItemsPerPage},
	} {
		t.Run(test.name, func(t *testing.T) {
			setting.AnnouncementsEnabled = test.enabled
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/api/announcements"+test.query, nil)
			GetAnnouncements(ctx)
			require.Equal(t, http.StatusOK, recorder.Code)
			assert.NotContains(t, recorder.Body.String(), `"_source_content"`)
			assert.NotContains(t, recorder.Body.String(), `"_source_extra"`)
			var response struct {
				Success bool `json:"success"`
				Data    struct {
					Page     int `json:"page"`
					PageSize int `json:"page_size"`
					Total    int `json:"total"`
					Items    []struct {
						ID         string `json:"id"`
						Importance int    `json:"importance"`
					} `json:"items"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			require.True(t, response.Success)
			assert.Equal(t, test.page, response.Data.Page)
			assert.Equal(t, test.size, response.Data.PageSize)
			assert.Equal(t, test.total, response.Data.Total)
			require.NotNil(t, response.Data.Items)
			if test.id == "" {
				assert.Empty(t, response.Data.Items)
			} else {
				require.Len(t, response.Data.Items, 1)
				assert.Equal(t, test.id, response.Data.Items[0].ID)
				assert.Equal(t, test.stars, response.Data.Items[0].Importance)
			}
		})
	}
}

type statusReleaseResponse struct {
	Success bool `json:"success"`
	Data    struct {
		BuildCommit            string                                `json:"build_commit"`
		BuildRelease           string                                `json:"build_release"`
		BuildTime              string                                `json:"build_time"`
		CustomerService        string                                `json:"customer_service"`
		SiteThemeCustomization system_setting.SiteThemeCustomization `json:"site_theme_customization"`
	} `json:"data"`
}

func TestGetStatusExposesBuildMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldCommit, oldRelease, oldTime := common.BuildCommit, common.BuildRelease, common.BuildTime
	common.BuildCommit, common.BuildRelease, common.BuildTime = "abc123", "abc123-v1", "2026-08-02T00:00:00Z"
	t.Cleanup(func() {
		common.BuildCommit, common.BuildRelease, common.BuildTime = oldCommit, oldRelease, oldTime
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	GetStatus(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	var response statusReleaseResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	assert.Equal(t, "abc123", response.Data.BuildCommit)
	assert.Equal(t, "abc123-v1", response.Data.BuildRelease)
	assert.Equal(t, "2026-08-02T00:00:00Z", response.Data.BuildTime)
	assert.Equal(t, system_setting.DefaultSiteThemeCustomization(), response.Data.SiteThemeCustomization)
}

func TestGetStatusOnlyExposesAnnouncementSwitch(t *testing.T) {
	setting := console_setting.GetConsoleSetting()
	original := *setting
	t.Cleanup(func() { *setting = original })
	setting.Announcements = `[{"id":1,"content":"Pinned","pinned":true}]`
	for _, enabled := range []bool{true, false} {
		setting.AnnouncementsEnabled = enabled
		for _, path := range []string{"/api/status", "/api/status?announcement_view=header&locale=en"} {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, path, nil)
			GetStatus(ctx)
			require.Equal(t, http.StatusOK, recorder.Code)
			var response struct {
				Data map[string]interface{} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			assert.Equal(t, enabled, response.Data["announcements_enabled"], path)
			assert.NotContains(t, response.Data, "announcements", path)
			assert.NotContains(t, response.Data, "announcement_index", path)
		}
	}
}

func TestGetAnnouncementsHeaderProjection(t *testing.T) {
	setting := console_setting.GetConsoleSetting()
	original := *setting
	t.Cleanup(func() { *setting = original })
	setting.AnnouncementsEnabled = true
	setting.Announcements = `[
		{"id":4,"content":"Numeric","publishDate":"2020-01-01T00:00:00Z","pinned":true},
		{"id":"text","content":"Text","publishDate":"2020-01-02T00:00:00Z","pinned":false,"expiresAt":"2999-01-01T00:00:00Z"},
		{"content":"原文","locale":"zh-CN","publishDate":"2020-01-03T00:00:00Z","type":"warning","extra":"正文","pinned":true,
		 "translations":{"en":{"content":"Legacy","extra":"Body","source_hash":"d616b91dd931cf7c562521ab0b321f790437dac8d7c2c483e629f264fda8a43e"}}},
		{"id":"future","content":"Scheduled","pinned":true,"publishDate":"2999-01-01T00:00:00Z"},
		{"id":"withdrawn","content":"Withdrawn","pinned":true,"withdrawn":true},
		{"id":"expired","content":"Expired","pinned":true,"expiresAt":"2020-01-01T00:00:00Z"}
	]`
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/announcements?view=header&locale=en&page_size=1", nil)
	GetAnnouncements(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Data struct {
			Announcements     []map[string]interface{} `json:"announcements"`
			AnnouncementIndex []map[string]interface{} `json:"announcement_index"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Data.Announcements, 2)
	assert.Equal(t, "Legacy", response.Data.Announcements[0]["content"])
	assert.Equal(t, "Body", response.Data.Announcements[0]["extra"])
	assert.NotContains(t, response.Data.Announcements[0], "_source_content")
	assert.NotContains(t, response.Data.Announcements[0], "_source_extra")
	assert.NotContains(t, response.Data.Announcements[0], "translations")
	assert.Equal(t, float64(4), response.Data.Announcements[1]["id"])
	require.Len(t, response.Data.AnnouncementIndex, 3)
	assert.Equal(t, "原文", response.Data.AnnouncementIndex[0]["content"])
	assert.Equal(t, "正文", response.Data.AnnouncementIndex[0]["extra"])
	assert.Equal(t, "warning", response.Data.AnnouncementIndex[0]["type"])
	assert.Equal(t, map[string]interface{}{"id": "text", "expiresAt": "2999-01-01T00:00:00Z"}, response.Data.AnnouncementIndex[1])
	assert.Equal(t, float64(4), response.Data.AnnouncementIndex[2]["id"])
	assert.NotContains(t, response.Data.AnnouncementIndex[2], "content")
}

func TestGetAnnouncementsHeaderDisabled(t *testing.T) {
	setting := console_setting.GetConsoleSetting()
	original := *setting
	t.Cleanup(func() { *setting = original })
	setting.AnnouncementsEnabled = false
	setting.Announcements = `[{"id":1,"content":"Pinned","pinned":true}]`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/announcements?view=header", nil)
	GetAnnouncements(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"success":true,"message":"","data":{"announcements":[],"announcement_index":[]}}`, recorder.Body.String())
}

func TestGetStatusExposesCustomerService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	common.OptionMapRWMutex.Lock()
	originalOptionMap := common.OptionMap
	common.OptionMap = map[string]string{
		"CustomerService": "Email: support@example.com\nHours: 09:00-18:00",
	}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = originalOptionMap
		common.OptionMapRWMutex.Unlock()
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	GetStatus(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	var response statusReleaseResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "Email: support@example.com\nHours: 09:00-18:00", response.Data.CustomerService)
}
