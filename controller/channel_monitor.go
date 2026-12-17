package controller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type channelMonitorCreateRequest struct {
	PricingGroup             string   `json:"pricing_group"`
	TestModel                string   `json:"test_model"`
	IntervalSeconds          int      `json:"interval_seconds"`
	TimeoutSeconds           int      `json:"timeout_seconds"`
	Enabled                  *bool    `json:"enabled"`
	Visible                  *bool    `json:"visible"`
	AvailabilityBoostPercent *float64 `json:"availability_boost_percent"`
}

type channelMonitorUpdateRequest struct {
	TestModel                string   `json:"test_model"`
	IntervalSeconds          int      `json:"interval_seconds"`
	TimeoutSeconds           int      `json:"timeout_seconds"`
	Enabled                  *bool    `json:"enabled"`
	Visible                  *bool    `json:"visible"`
	AvailabilityBoostPercent *float64 `json:"availability_boost_percent"`
}

type channelMonitorResultResponse struct {
	Id           int64  `json:"id"`
	Success      bool   `json:"success"`
	LatencyMs    int    `json:"latency_ms"`
	StatusCode   int    `json:"status_code"`
	ErrorMessage string `json:"error_message,omitempty"`
	CheckedAt    int64  `json:"checked_at"`
}

type channelMonitorResponse struct {
	Id                       int                            `json:"id"`
	PricingGroup             string                         `json:"pricing_group"`
	TestModel                string                         `json:"test_model"`
	IntervalSeconds          int                            `json:"interval_seconds"`
	TimeoutSeconds           int                            `json:"timeout_seconds"`
	Enabled                  bool                           `json:"enabled"`
	Visible                  bool                           `json:"visible"`
	Status                   string                         `json:"status"`
	LatestLatencyMs          *int                           `json:"latest_latency_ms"`
	LatestStatusCode         *int                           `json:"latest_status_code"`
	LatestError              string                         `json:"latest_error,omitempty"`
	LastCheckedAt            *int64                         `json:"last_checked_at"`
	NextCheckAt              *int64                         `json:"next_check_at"`
	RawAvailability24h       *float64                       `json:"raw_availability_24h"`
	RawAvailability7d        *float64                       `json:"raw_availability_7d"`
	RawAvailability30d       *float64                       `json:"raw_availability_30d"`
	Availability24h          *float64                       `json:"availability_24h"`
	Availability7d           *float64                       `json:"availability_7d"`
	Availability30d          *float64                       `json:"availability_30d"`
	AvailabilityBoostPercent float64                        `json:"availability_boost_percent"`
	RecentResults            []channelMonitorResultResponse `json:"recent_results"`
	CreatedAt                int64                          `json:"created_at"`
	UpdatedAt                int64                          `json:"updated_at"`
}

type groupStatusResponse struct {
	LogoType            int                            `json:"logo_type"`
	Id                  int                            `json:"id"`
	PricingGroup        string                         `json:"pricing_group"`
	TestModel           string                         `json:"test_model"`
	TestModels          []string                       `json:"test_models"`
	IntervalSeconds     int                            `json:"interval_seconds"`
	Status              string                         `json:"status"`
	LatestLatencyMs     *int                           `json:"latest_latency_ms"`
	LastCheckedAt       *int64                         `json:"last_checked_at"`
	NextCheckAt         *int64                         `json:"next_check_at"`
	Availability24h     *float64                       `json:"availability_24h"`
	Availability7d      *float64                       `json:"availability_7d"`
	Availability30d     *float64                       `json:"availability_30d"`
	CanTest             bool                           `json:"can_test"`
	UserTestAvailableAt *int64                         `json:"user_test_available_at"`
	RecentResults       []channelMonitorResultResponse `json:"recent_results"`
	LatestIQTest        *model.ChannelIQTestSummary    `json:"latest_iq_test"`
}

type groupStatusTestResultResponse struct {
	Success   bool  `json:"success"`
	LatencyMs int   `json:"latency_ms"`
	CheckedAt int64 `json:"checked_at"`
}

func channelMonitorResultToResponse(result *model.ChannelMonitorHistory, includeError bool) channelMonitorResultResponse {
	response := channelMonitorResultResponse{
		Id:         result.Id,
		Success:    result.Success,
		LatencyMs:  result.LatencyMs,
		StatusCode: result.StatusCode,
		CheckedAt:  result.CheckedAt,
	}
	if includeError {
		response.ErrorMessage = result.ErrorMessage
	}
	return response
}

func channelMonitorViewToResponse(view *service.ChannelMonitorView) channelMonitorResponse {
	monitor := view.Monitor
	response := channelMonitorResponse{
		Id:                       monitor.Id,
		PricingGroup:             monitor.PricingGroup,
		TestModel:                monitor.TestModel,
		IntervalSeconds:          monitor.IntervalSeconds,
		TimeoutSeconds:           monitor.TimeoutSeconds,
		Enabled:                  monitor.Enabled,
		Visible:                  monitor.Visible,
		Status:                   view.Status,
		LastCheckedAt:            monitor.LastCheckedAt,
		NextCheckAt:              monitor.NextCheckAt,
		RawAvailability24h:       view.RawAvailability24h,
		RawAvailability7d:        view.RawAvailability7d,
		RawAvailability30d:       view.RawAvailability30d,
		Availability24h:          view.Availability24h,
		Availability7d:           view.Availability7d,
		Availability30d:          view.Availability30d,
		AvailabilityBoostPercent: monitor.AvailabilityBoostPercent,
		RecentResults:            make([]channelMonitorResultResponse, 0, len(view.RecentResults)),
		CreatedAt:                monitor.CreatedAt,
		UpdatedAt:                monitor.UpdatedAt,
	}
	if view.Latest != nil {
		response.LatestLatencyMs = &view.Latest.LatencyMs
		response.LatestStatusCode = &view.Latest.StatusCode
		response.LatestError = view.Latest.ErrorMessage
	}
	for _, result := range view.RecentResults {
		response.RecentResults = append(response.RecentResults, channelMonitorResultToResponse(result, true))
	}
	return response
}

func channelMonitorViewToGroupStatus(view *service.ChannelMonitorView) groupStatusResponse {
	monitor := view.Monitor
	response := groupStatusResponse{
		LogoType:            ratio_setting.GetPricingGroupLogoType(monitor.PricingGroup),
		Id:                  monitor.Id,
		PricingGroup:        monitor.PricingGroup,
		TestModel:           monitor.TestModel,
		IntervalSeconds:     monitor.IntervalSeconds,
		Status:              view.Status,
		LastCheckedAt:       monitor.LastCheckedAt,
		NextCheckAt:         monitor.NextCheckAt,
		Availability24h:     view.Availability24h,
		Availability7d:      view.Availability7d,
		Availability30d:     view.Availability30d,
		CanTest:             monitor.Enabled,
		UserTestAvailableAt: monitor.UserTestAvailableAt,
		RecentResults:       make([]channelMonitorResultResponse, 0, len(view.RecentResults)),
	}
	if view.Latest != nil {
		response.LatestLatencyMs = &view.Latest.LatencyMs
	}
	for _, result := range view.RecentResults {
		response.RecentResults = append(response.RecentResults, channelMonitorResultToResponse(result, false))
	}
	return response
}

func parseChannelMonitorId(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid monitor ID"})
		return 0, false
	}
	return id, true
}

func respondChannelMonitorError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "monitor not found"})
		return
	}
	common.ApiError(c, err)
}

func GetAllChannelMonitors(c *gin.Context) {
	views, err := service.ListChannelMonitorViews(false)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	items := make([]channelMonitorResponse, 0, len(views))
	for _, view := range views {
		items = append(items, channelMonitorViewToResponse(view))
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

func GetPricingGroupMetrics(c *gin.Context) {
	items, err := service.GetPricingGroupMetrics(ratio_setting.GetPricingGroupOrder())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

func GetChannelMonitor(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	view, err := service.GetChannelMonitorView(id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	common.ApiSuccess(c, channelMonitorViewToResponse(view))
}

func CreateChannelMonitor(c *gin.Context) {
	var request channelMonitorCreateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	visible := true
	if request.Visible != nil {
		visible = *request.Visible
	}
	availabilityBoostPercent := 0.0
	if request.AvailabilityBoostPercent != nil {
		availabilityBoostPercent = *request.AvailabilityBoostPercent
	}
	monitor, err := service.CreateChannelMonitor(service.ChannelMonitorInput{
		PricingGroup:             request.PricingGroup,
		TestModel:                request.TestModel,
		IntervalSeconds:          request.IntervalSeconds,
		TimeoutSeconds:           request.TimeoutSeconds,
		Enabled:                  enabled,
		Visible:                  visible,
		AvailabilityBoostPercent: availabilityBoostPercent,
		CreatedBy:                c.GetInt("id"),
	})
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	view, err := service.GetChannelMonitorView(monitor.Id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	common.ApiSuccess(c, channelMonitorViewToResponse(view))
}

func UpdateChannelMonitor(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	current, err := service.GetChannelMonitorView(id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	var request channelMonitorUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	enabled := current.Monitor.Enabled
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	visible := current.Monitor.Visible
	if request.Visible != nil {
		visible = *request.Visible
	}
	availabilityBoostPercent := current.Monitor.AvailabilityBoostPercent
	if request.AvailabilityBoostPercent != nil {
		availabilityBoostPercent = *request.AvailabilityBoostPercent
	}
	_, err = service.UpdateChannelMonitor(id, service.ChannelMonitorInput{
		PricingGroup:             current.Monitor.PricingGroup,
		TestModel:                request.TestModel,
		IntervalSeconds:          request.IntervalSeconds,
		TimeoutSeconds:           request.TimeoutSeconds,
		Enabled:                  enabled,
		Visible:                  visible,
		AvailabilityBoostPercent: availabilityBoostPercent,
	})
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	view, err := service.GetChannelMonitorView(id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	common.ApiSuccess(c, channelMonitorViewToResponse(view))
}

func RunChannelMonitor(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	result, err := service.RunChannelMonitorCheck(c.Request.Context(), id, ProbePricingGroupChannel)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	view, err := service.GetChannelMonitorView(id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"result":  channelMonitorResultToResponse(result, true),
		"monitor": channelMonitorViewToResponse(view),
	})
}

func GetChannelMonitorHistory(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	history, err := service.ListChannelMonitorHistory(id, limit)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	items := make([]channelMonitorResultResponse, 0, len(history))
	for _, result := range history {
		items = append(items, channelMonitorResultToResponse(result, true))
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

func GetGroupStatus(c *gin.Context) {
	views, err := service.ListChannelMonitorViews(true)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	access, err := service.LoadSubscriptionAccess(c.GetInt("id"), ratio_setting.GetPricingGroupOrder())
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	groups := make([]string, 0, len(views))
	for _, view := range views {
		if view.Monitor.Enabled && access.Allows(view.Monitor.PricingGroup) {
			groups = append(groups, view.Monitor.PricingGroup)
		}
	}
	models, err := service.UserMonitorTestModels(c.GetInt("id"), access, groups)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	items := make([]groupStatusResponse, 0, len(views))
	for _, view := range views {
		if !access.Allows(view.Monitor.PricingGroup) {
			continue
		}
		item := channelMonitorViewToGroupStatus(view)
		item.TestModels = models[item.PricingGroup]
		if item.TestModels == nil {
			item.TestModels = []string{}
		}
		latestIQTest, err := model.LatestGroupStatusChannelIQTestRun(c.Request.Context(), view.Monitor.Id, false)
		if err != nil {
			respondChannelMonitorError(c, err)
			return
		}
		if latestIQTest != nil {
			item.LatestIQTest = &model.ChannelIQTestSummary{
				ID: latestIQTest.ID, Engine: latestIQTest.Engine, TestModel: latestIQTest.TestModel,
				CompletedAt: latestIQTest.CompletedAt, Status: latestIQTest.Status, Analysis: latestIQTest.Analysis, ErrorMessage: groupStatusIQTestErrorMessage(latestIQTest.Status),
			}
		}
		items = append(items, item)
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

func RunGroupStatusTest(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	var request struct {
		TestModel *string `json:"test_model"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil && !errors.Is(err, io.EOF) {
		common.ApiError(c, err)
		return
	}
	result, err := service.RunUserChannelMonitorTest(c.Request.Context(), c.GetInt("id"), id, request.TestModel, ProbePricingGroupChannel)
	if err != nil {
		if errors.Is(err, service.ErrChannelMonitorTestModelUnavailable) {
			common.ApiErrorI18n(c, i18n.MsgChannelTestModelUnavailable)
			return
		}
		var cooldownErr *service.ChannelMonitorUserTestCooldownError
		if errors.As(err, &cooldownErr) {
			retryAfter := cooldownErr.NextTestAt - common.GetTimestamp()
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.JSON(http.StatusTooManyRequests, gin.H{
				"success": false,
				"message": "availability test is cooling down",
				"data": gin.H{
					"retry_after":  retryAfter,
					"next_test_at": cooldownErr.NextTestAt,
				},
			})
			return
		}
		if errors.Is(err, service.ErrChannelMonitorUserTestUnavailable) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "monitor not found"})
			return
		}
		respondChannelMonitorError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"result": groupStatusTestResultResponse{
			Success:   result.Success,
			LatencyMs: result.LatencyMs,
			CheckedAt: result.CheckedAt,
		},
		"cooldown_seconds": service.ChannelMonitorUserTestCooldownSeconds,
		"next_test_at":     result.NextTestAt,
	})
}

type groupStatusIQTestRequest struct {
	Engine    string  `json:"engine"`
	TestModel *string `json:"test_model"`
}

type groupStatusIQTestRunResponse struct {
	ID           int64           `json:"id"`
	Engine       string          `json:"engine"`
	TestModel    string          `json:"model"`
	CompletedAt  int64           `json:"completed_at"`
	DurationMs   *int64          `json:"duration_ms,omitempty"`
	Status       string          `json:"status"`
	Analysis     model.JSONValue `json:"analysis,omitempty"`
	HTML         string          `json:"html,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
}

func groupStatusIQTestErrorMessage(status string) string {
	switch status {
	case model.IQTestFailed:
		return "智商测试失败"
	case model.IQTestInconclusive:
		return "测试完成，未能判断模型表现"
	default:
		return ""
	}
}

func groupStatusIQTestRunToResponse(run *model.ChannelIQTestRun) groupStatusIQTestRunResponse {
	return groupStatusIQTestRunResponse{
		ID: run.ID, Engine: run.Engine, TestModel: run.TestModel,
		CompletedAt: run.CompletedAt, DurationMs: run.DurationMs,
		Status: run.Status, Analysis: run.Analysis, HTML: run.HTML, ErrorMessage: groupStatusIQTestErrorMessage(run.Status),
	}
}

func RunGroupStatusIQTest(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	var request groupStatusIQTestRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	engine := normalizeChannelIQTestEngine(request.Engine)
	if engine == "" {
		common.ApiErrorMsg(c, "无效的智商测试引擎")
		return
	}
	userID := c.GetInt("id")
	result, err := service.RunUserChannelMonitorIQTest(c.Request.Context(), userID, id, request.TestModel, func(ctx context.Context, channel *model.Channel, monitor *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
		testUserID, err := resolveChannelTestUserID(c)
		if err != nil {
			return nil, err
		}
		startedAt := time.Now()
		var test testResult
		if engine == channelIQTestEngineFingerprint {
			test = testChannelWithFingerprint(ctx, channel, testUserID, monitor.TestModel, "", model.UsageProbe, monitor.PricingGroup, common.GetPointer(channelProbeLogGroupRatio))
		} else {
			test = testChannelWithPromptEngine(ctx, channel, testUserID, monitor.TestModel, "", false, model.UsageProbe, monitor.PricingGroup, channelIQTestPrompt, engine, common.GetPointer(channelProbeLogGroupRatio))
		}
		return test.iqTestRun(channel.Id, monitor.TestModel, engine, time.Since(startedAt))
	})
	if err != nil {
		if errors.Is(err, service.ErrChannelMonitorTestModelUnavailable) {
			common.ApiErrorI18n(c, i18n.MsgChannelTestModelUnavailable)
			return
		}
		var iqTestErr *service.ChannelMonitorIQTestError
		if errors.As(err, &iqTestErr) {
			common.ApiErrorMsg(c, "智商测试暂时无法完成")
			return
		}
		var cooldownErr *service.ChannelMonitorUserTestCooldownError
		if errors.As(err, &cooldownErr) {
			retryAfter := cooldownErr.NextTestAt - common.GetTimestamp()
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.JSON(http.StatusTooManyRequests, gin.H{
				"success": false,
				"message": "IQ test is cooling down",
				"data":    gin.H{"retry_after": retryAfter, "next_test_at": cooldownErr.NextTestAt},
			})
			return
		}
		if errors.Is(err, service.ErrChannelMonitorUserTestUnavailable) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "monitor not found"})
			return
		}
		common.ApiErrorMsg(c, "智商测试暂时无法完成")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	common.ApiSuccess(c, gin.H{
		"result":       groupStatusIQTestRunToResponse(result.Run),
		"next_test_at": result.NextTestAt,
	})
}

func GetLatestGroupStatusIQTest(c *gin.Context) {
	id, ok := parseChannelMonitorId(c)
	if !ok {
		return
	}
	monitor, err := model.GetChannelMonitorByID(id)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	access, err := service.LoadSubscriptionAccess(c.GetInt("id"), []string{monitor.PricingGroup})
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	if !monitor.Visible || !access.Allows(monitor.PricingGroup) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "monitor not found"})
		return
	}
	run, err := model.LatestGroupStatusChannelIQTestRun(c.Request.Context(), monitor.Id, true)
	if err != nil {
		respondChannelMonitorError(c, err)
		return
	}
	if run != nil && ((run.Engine != channelIQTestEnginePelican && run.Engine != channelIQTestEngineFingerprint) ||
		(run.Status != model.IQTestSucceeded && run.Status != model.IQTestFailed && run.Status != model.IQTestInconclusive)) {
		common.ApiSuccess(c, gin.H{"result": nil})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	var response *groupStatusIQTestRunResponse
	if run != nil {
		result := groupStatusIQTestRunToResponse(run)
		response = &result
	}
	common.ApiSuccess(c, gin.H{"result": response})
}
