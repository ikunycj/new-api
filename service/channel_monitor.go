package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	channelMonitorRunnerInterval          = time.Second
	channelMonitorLeaseSeconds            = int64(180)
	channelMonitorClaimLimit              = 16
	channelMonitorMaxConcurrency          = 8
	channelMonitorMaxErrorLength          = 500
	channelMonitorMinInterval             = 1
	channelMonitorMaxInterval             = 86400
	channelMonitorMinTimeout              = 1
	channelMonitorMaxTimeout              = 120
	ChannelMonitorUserTestCooldownSeconds = int64(10)
	channelMonitorIQTestTimeoutSeconds    = int64(90)
)

var ErrChannelMonitorUserTestUnavailable = errors.New("channel monitor is not available for user tests")
var ErrChannelMonitorTestModelUnavailable = errors.New("selected model is not available for this test")

// Only administrator-configured probes contribute to shared channel health.
type customMonitorTestKey struct{}

func IsCustomMonitorTest(ctx context.Context) bool {
	return ctx != nil && ctx.Value(customMonitorTestKey{}) == true
}

type ChannelMonitorIQTestError struct {
	causes []error
}

func (err *ChannelMonitorIQTestError) Error() string {
	return "智商测试暂时无法完成"
}

func (err *ChannelMonitorIQTestError) Unwrap() []error {
	return err.causes
}

func channelMonitorIQTestError(causes ...error) error {
	return &ChannelMonitorIQTestError{causes: causes}
}

type ChannelMonitorUserTestCooldownError struct {
	NextTestAt int64
}

func (err *ChannelMonitorUserTestCooldownError) Error() string {
	return "channel monitor user test is cooling down"
}

type ChannelMonitorInput struct {
	PricingGroup             string
	TestModel                string
	IntervalSeconds          int
	TimeoutSeconds           int
	Enabled                  bool
	Visible                  bool
	AvailabilityBoostPercent float64
	CreatedBy                int
}

type ChannelMonitorProbe func(context.Context, *model.Channel, *model.ChannelMonitor) (statusCode int, latencyMs int, err error)

type ChannelMonitorView struct {
	Monitor            *model.ChannelMonitor
	Status             string
	Latest             *model.ChannelMonitorHistory
	RawAvailability24h *float64
	RawAvailability7d  *float64
	RawAvailability30d *float64
	Availability24h    *float64
	Availability7d     *float64
	Availability30d    *float64
	RecentResults      []*model.ChannelMonitorHistory
}

type ChannelMonitorUserTestResult struct {
	Success    bool
	LatencyMs  int
	CheckedAt  int64
	NextTestAt int64
}

type ChannelMonitorIQTestRunner func(context.Context, *model.Channel, *model.ChannelMonitor) (*model.ChannelIQTestRun, error)

type ChannelMonitorUserIQTestResult struct {
	Run        *model.ChannelIQTestRun
	NextTestAt int64
}

func validateChannelMonitorAvailabilityBoost(value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
		return errors.New("availability boost must be between 0 and 100")
	}
	return nil
}

func applyChannelMonitorAvailabilityBoost(raw *float64, boost float64) *float64 {
	if raw == nil {
		return nil
	}
	value := *raw + (100-*raw)*boost/100
	value = math.Max(0, math.Min(100, value))
	value = math.Round(value*100) / 100
	return &value
}

func normalizeChannelMonitorInput(input ChannelMonitorInput) (ChannelMonitorInput, error) {
	input.PricingGroup = strings.TrimSpace(input.PricingGroup)
	input.TestModel = strings.TrimSpace(input.TestModel)

	if input.PricingGroup == "" || len(input.PricingGroup) > 100 {
		return input, errors.New("pricing group must contain 1 to 100 characters")
	}
	if !ratio_setting.ContainsGroupRatio(input.PricingGroup) {
		return input, errors.New("pricing group does not exist")
	}
	if input.TestModel == "" || len(input.TestModel) > 200 {
		return input, errors.New("test model must contain 1 to 200 characters")
	}
	if input.IntervalSeconds < channelMonitorMinInterval || input.IntervalSeconds > channelMonitorMaxInterval {
		return input, fmt.Errorf("test interval must be between %d and %d seconds", channelMonitorMinInterval, channelMonitorMaxInterval)
	}
	if input.TimeoutSeconds == 0 {
		input.TimeoutSeconds = 15
	}
	if input.TimeoutSeconds < channelMonitorMinTimeout || input.TimeoutSeconds > channelMonitorMaxTimeout {
		return input, fmt.Errorf("request timeout must be between %d and %d seconds", channelMonitorMinTimeout, channelMonitorMaxTimeout)
	}
	if err := validateChannelMonitorAvailabilityBoost(input.AvailabilityBoostPercent); err != nil {
		return input, err
	}
	return input, nil
}

func CreateChannelMonitor(input ChannelMonitorInput) (*model.ChannelMonitor, error) {
	normalized, err := normalizeChannelMonitorInput(input)
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	monitor := &model.ChannelMonitor{
		PricingGroup:             normalized.PricingGroup,
		TestModel:                normalized.TestModel,
		IntervalSeconds:          normalized.IntervalSeconds,
		TimeoutSeconds:           normalized.TimeoutSeconds,
		Enabled:                  normalized.Enabled,
		Visible:                  normalized.Visible,
		AvailabilityBoostPercent: normalized.AvailabilityBoostPercent,
		CreatedBy:                normalized.CreatedBy,
	}
	if monitor.Enabled {
		monitor.NextCheckAt = &now
	}
	if err := model.CreateChannelMonitor(monitor); err != nil {
		return nil, err
	}
	return monitor, nil
}

func UpdateChannelMonitor(id int, input ChannelMonitorInput) (*model.ChannelMonitor, error) {
	monitor, err := model.GetChannelMonitorByID(id)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeChannelMonitorInput(input)
	if err != nil {
		return nil, err
	}
	if normalized.PricingGroup != monitor.PricingGroup {
		return nil, errors.New("pricing group cannot be changed on a monitor")
	}
	monitor.TestModel = normalized.TestModel
	monitor.IntervalSeconds = normalized.IntervalSeconds
	monitor.TimeoutSeconds = normalized.TimeoutSeconds
	monitor.Enabled = normalized.Enabled
	monitor.Visible = normalized.Visible
	monitor.AvailabilityBoostPercent = normalized.AvailabilityBoostPercent
	now := common.GetTimestamp()
	if monitor.Enabled {
		monitor.NextCheckAt = &now
	} else {
		monitor.NextCheckAt = nil
	}
	if err := model.UpdateChannelMonitor(monitor); err != nil {
		return nil, err
	}
	return model.GetChannelMonitorByID(id)
}

func ListChannelMonitorViews(visibleOnly bool) ([]*ChannelMonitorView, error) {
	monitors, err := model.ListChannelMonitors(visibleOnly)
	if err != nil {
		return nil, err
	}
	views := make([]*ChannelMonitorView, 0, len(monitors))
	for _, monitor := range monitors {
		view, err := buildChannelMonitorView(monitor)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func GetChannelMonitorView(id int) (*ChannelMonitorView, error) {
	monitor, err := model.GetChannelMonitorByID(id)
	if err != nil {
		return nil, err
	}
	return buildChannelMonitorView(monitor)
}

func buildChannelMonitorView(monitor *model.ChannelMonitor) (*ChannelMonitorView, error) {
	now := common.GetTimestamp()
	view := &ChannelMonitorView{Monitor: monitor, Status: "unknown"}
	latest, err := model.GetLatestChannelMonitorHistory(monitor.Id)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err == nil {
		view.Latest = latest
		if latest.Success {
			view.Status = "success"
		} else {
			view.Status = "failed"
		}
	}
	view.RawAvailability24h, err = model.GetChannelMonitorAvailability(monitor.Id, now-24*60*60)
	if err != nil {
		return nil, err
	}
	view.RawAvailability7d, err = model.GetChannelMonitorAvailability(monitor.Id, now-7*24*60*60)
	if err != nil {
		return nil, err
	}
	view.RawAvailability30d, err = model.GetChannelMonitorAvailability(monitor.Id, now-30*24*60*60)
	if err != nil {
		return nil, err
	}
	view.Availability24h = applyChannelMonitorAvailabilityBoost(view.RawAvailability24h, monitor.AvailabilityBoostPercent)
	view.Availability7d = applyChannelMonitorAvailabilityBoost(view.RawAvailability7d, monitor.AvailabilityBoostPercent)
	view.Availability30d = applyChannelMonitorAvailabilityBoost(view.RawAvailability30d, monitor.AvailabilityBoostPercent)
	view.RecentResults, err = model.ListChannelMonitorHistory(monitor.Id, 30)
	if err != nil {
		return nil, err
	}
	for left, right := 0, len(view.RecentResults)-1; left < right; left, right = left+1, right-1 {
		view.RecentResults[left], view.RecentResults[right] = view.RecentResults[right], view.RecentResults[left]
	}
	return view, nil
}

func ListChannelMonitorHistory(id int, limit int) ([]*model.ChannelMonitorHistory, error) {
	if _, err := model.GetChannelMonitorByID(id); err != nil {
		return nil, err
	}
	return model.ListChannelMonitorHistory(id, limit)
}

func RunChannelMonitorCheck(ctx context.Context, id int, probe ChannelMonitorProbe) (*model.ChannelMonitorHistory, error) {
	monitor, err := model.GetChannelMonitorByID(id)
	if err != nil {
		return nil, err
	}
	return runChannelMonitorCheck(ctx, monitor, probe)
}

func RunUserChannelMonitorTest(ctx context.Context, userID, id int, testModel *string, probe ChannelMonitorProbe) (*ChannelMonitorUserTestResult, error) {
	monitor, ctx, err := loadUserChannelMonitor(ctx, userID, id, testModel)
	if err != nil {
		return nil, err
	}

	now := common.GetTimestamp()
	if err := claimUserChannelMonitorTest(monitor.Id, now, int64(monitor.TimeoutSeconds)+ChannelMonitorUserTestCooldownSeconds); err != nil {
		return nil, err
	}

	history, err := runChannelMonitorCheck(ctx, monitor, probe)
	if err != nil {
		return nil, err
	}
	result := &ChannelMonitorUserTestResult{
		Success:   history.Success,
		LatencyMs: history.LatencyMs,
		CheckedAt: history.CheckedAt,
	}
	result.NextTestAt = common.GetTimestamp() + ChannelMonitorUserTestCooldownSeconds
	if completeErr := model.CompleteChannelMonitorUserTest(monitor.Id, result.NextTestAt); completeErr != nil {
		return nil, completeErr
	}
	return result, nil
}

func RunUserChannelMonitorIQTest(ctx context.Context, userID, id int, testModel *string, runner ChannelMonitorIQTestRunner) (*ChannelMonitorUserIQTestResult, error) {
	monitor, ctx, err := loadUserChannelMonitor(ctx, userID, id, testModel)
	if err != nil {
		return nil, err
	}
	if runner == nil {
		return nil, channelMonitorIQTestError(errors.New("channel monitor IQ test runner is not configured"))
	}

	requestPath := "/v1/chat/completions"
	modelName := strings.ToLower(monitor.TestModel)
	switch {
	case strings.Contains(modelName, "embed"), strings.HasPrefix(modelName, "m3e"),
		strings.Contains(modelName, "bge-"), strings.Contains(modelName, "rerank"),
		common.IsImageGenerationModel(modelName), strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix):
		return nil, ErrChannelMonitorTestModelUnavailable
	case strings.Contains(modelName, "codex"):
		requestPath = "/v1/responses"
	}

	now := common.GetTimestamp()
	leaseSeconds := max(int64(monitor.TimeoutSeconds), channelMonitorIQTestTimeoutSeconds) + ChannelMonitorUserTestCooldownSeconds
	if err := claimUserChannelMonitorTest(monitor.Id, now, leaseSeconds); err != nil {
		return nil, err
	}

	requestContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	retryParam := &RetryParam{
		Ctx:         requestContext,
		TokenGroup:  monitor.PricingGroup,
		ModelName:   monitor.TestModel,
		RequestPath: requestPath,
	}
	defer retryParam.CancelRoutingSelection()
	channel, _, err := CacheGetRandomSatisfiedChannel(retryParam)
	if err != nil {
		cause := channelMonitorIQTestError(err)
		return nil, completeChannelMonitorIQTest(monitor.Id, now+ChannelMonitorUserTestCooldownSeconds, cause)
	}
	if channel == nil || !TryAcquireChannelConcurrency(channel.Id, channel.GetMaxConcurrency()) {
		cause := ErrChannelMonitorUserTestUnavailable
		if releaseErr := completeChannelMonitorIQTest(monitor.Id, now+ChannelMonitorUserTestCooldownSeconds, cause); releaseErr != nil {
			return nil, releaseErr
		}
		return nil, cause
	}
	defer ReleaseChannelConcurrency(channel.Id)

	run, runErr := runner(ctx, channel, monitor)
	if runErr == nil {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		runErr = model.SaveGroupStatusChannelIQTestRun(saveCtx, monitor.Id, run)
		cancel()
	}
	nextTestAt := common.GetTimestamp() + ChannelMonitorUserTestCooldownSeconds
	if runErr != nil {
		runErr = channelMonitorIQTestError(runErr)
	}
	if err := completeChannelMonitorIQTest(monitor.Id, nextTestAt, runErr); err != nil {
		return nil, err
	}
	return &ChannelMonitorUserIQTestResult{Run: run, NextTestAt: nextTestAt}, nil
}

func completeChannelMonitorIQTest(monitorID int, nextTestAt int64, cause error) error {
	if err := model.CompleteChannelMonitorUserTest(monitorID, nextTestAt); err != nil {
		if cause != nil {
			return channelMonitorIQTestError(cause, err)
		}
		return channelMonitorIQTestError(err)
	}
	return cause
}

func claimUserChannelMonitorTest(monitorID int, now, leaseSeconds int64) error {
	leaseUntil := now + leaseSeconds
	claimed, err := model.ClaimChannelMonitorUserTest(monitorID, now, leaseUntil)
	if err != nil {
		return err
	}
	if claimed {
		return nil
	}
	current, err := model.GetChannelMonitorByID(monitorID)
	if err != nil {
		return err
	}
	nextTestAt := now + ChannelMonitorUserTestCooldownSeconds
	if current.UserTestAvailableAt != nil && *current.UserTestAvailableAt > now {
		nextTestAt = *current.UserTestAvailableAt
	}
	return &ChannelMonitorUserTestCooldownError{NextTestAt: nextTestAt}
}

// UserMonitorTestModels applies the same account permissions, routing and
// allowlists to both the model picker and the submitted public model ID.
func UserMonitorTestModels(userID int, access SubscriptionAccess, groups []string) (map[string][]string, error) {
	userGroup, err := model.GetUserGroup(userID, true)
	if err != nil {
		return nil, err
	}
	allowed := make([]string, 0, len(groups))
	for _, group := range groups {
		if access.canUse(userGroup, group) {
			allowed = append(allowed, group)
		}
	}
	return model.GetPricingGroupModels(allowed)
}

func loadUserChannelMonitor(ctx context.Context, userID, id int, testModel *string) (*model.ChannelMonitor, context.Context, error) {
	monitor, err := model.GetChannelMonitorByID(id)
	if err != nil {
		return nil, nil, err
	}
	access, err := LoadSubscriptionAccess(userID, []string{monitor.PricingGroup})
	if err != nil {
		return nil, nil, err
	}
	if !monitor.Enabled || !monitor.Visible || !access.Allows(monitor.PricingGroup) {
		return nil, nil, ErrChannelMonitorUserTestUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if testModel == nil {
		return monitor, ctx, nil
	}
	name := strings.TrimSpace(*testModel)
	if name == "" {
		return nil, nil, ErrChannelMonitorTestModelUnavailable
	}
	if name == monitor.TestModel {
		return monitor, ctx, nil
	}
	models, err := UserMonitorTestModels(userID, access, []string{monitor.PricingGroup})
	if err != nil {
		return nil, nil, err
	}
	if !slices.Contains(models[monitor.PricingGroup], name) {
		return nil, nil, ErrChannelMonitorTestModelUnavailable
	}
	// The override belongs to the test run, not the monitor configuration.
	monitor.TestModel = name
	return monitor, context.WithValue(ctx, customMonitorTestKey{}, true), nil
}

func runChannelMonitorCheck(parent context.Context, monitor *model.ChannelMonitor, probe ChannelMonitorProbe) (*model.ChannelMonitorHistory, error) {
	checkedAt := common.GetTimestamp()
	result := &model.ChannelMonitorHistory{
		MonitorId: monitor.Id,
		CheckedAt: checkedAt,
	}
	if probe == nil {
		result.ErrorMessage = "pricing group monitor probe is not configured"
	} else {
		if parent == nil {
			parent = context.Background()
		}
		requestPath := "/v1/chat/completions"
		modelName := strings.ToLower(monitor.TestModel)
		switch {
		case strings.Contains(modelName, "embedding") || strings.HasPrefix(modelName, "m3e") || strings.Contains(modelName, "bge-"):
			requestPath = "/v1/embeddings"
		case strings.Contains(modelName, "rerank"):
			requestPath = "/v1/rerank"
		case strings.Contains(modelName, "codex") || strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix):
			requestPath = "/v1/responses"
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		retryParam := &RetryParam{
			Ctx:                        c,
			TokenGroup:                 monitor.PricingGroup,
			ModelName:                  monitor.TestModel,
			RequestPath:                requestPath,
			AllowDisabledPricingGroups: !IsCustomMonitorTest(parent),
		}
		defer retryParam.CancelRoutingSelection()
		ctx, cancel := context.WithTimeout(parent, time.Duration(monitor.TimeoutSeconds)*time.Second)
		var lastErr error
		attemptLimit, configured := retryParam.groupRetryLimit(monitor.PricingGroup)
		if !configured {
			attemptLimit = 1
		}
		for attempt := 0; attempt < attemptLimit; attempt++ {
			if err := ctx.Err(); err != nil {
				lastErr = err
				break
			}
			channel, _, err := CacheGetRandomSatisfiedChannel(retryParam)
			if err != nil {
				lastErr = err
				break
			}
			if channel == nil {
				lastErr = fmt.Errorf("no enabled channel for pricing group %q and model %q", monitor.PricingGroup, monitor.TestModel)
				break
			}
			if !TryAcquireChannelConcurrency(channel.Id, channel.GetMaxConcurrency()) {
				retryParam.ExcludeChannel(channel.Id)
				continue
			}
			result.StatusCode, result.LatencyMs, lastErr = func() (int, int, error) {
				defer ReleaseChannelConcurrency(channel.Id)
				return probe(ctx, channel, monitor)
			}()
			retryParam.MarkChannelAttempted(channel.Id)
			if lastErr == nil {
				result.Success = true
				break
			}
			retryParam.ExcludeChannel(channel.Id)
		}
		cancel()
		if lastErr != nil {
			result.ErrorMessage = truncateChannelMonitorError(lastErr.Error())
		}
	}
	if IsCustomMonitorTest(parent) {
		return result, nil
	}
	if err := model.SaveChannelMonitorResult(monitor, result); err != nil {
		nextCheckAt := checkedAt + int64(monitor.IntervalSeconds)
		_ = model.ReleaseChannelMonitorLease(monitor.Id, nextCheckAt)
		return nil, err
	}
	return result, nil
}

func truncateChannelMonitorError(message string) string {
	message = strings.TrimSpace(message)
	if len(message) <= channelMonitorMaxErrorLength {
		return message
	}
	return message[:channelMonitorMaxErrorLength]
}

var channelMonitorRunnerOnce sync.Once

func StartChannelMonitorRunner(probe ChannelMonitorProbe) {
	if !common.IsMasterNode {
		return
	}
	if probe == nil {
		common.SysError("channel monitor scheduler requires a pricing group probe")
		return
	}
	channelMonitorRunnerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(channelMonitorRunnerInterval)
			defer ticker.Stop()
			semaphore := make(chan struct{}, channelMonitorMaxConcurrency)
			for range ticker.C {
				now := common.GetTimestamp()
				monitors, err := model.ClaimDueChannelMonitors(now, channelMonitorLeaseSeconds, channelMonitorClaimLimit)
				if err != nil {
					common.SysError("channel monitor scheduler failed: " + err.Error())
					continue
				}
				for _, monitor := range monitors {
					semaphore <- struct{}{}
					go func(claimed *model.ChannelMonitor) {
						defer func() { <-semaphore }()
						if _, err := runChannelMonitorCheck(context.Background(), claimed, probe); err != nil {
							common.SysError(fmt.Sprintf("channel monitor %d failed to persist result: %v", claimed.Id, err))
						}
					}(monitor)
				}
			}
		}()
		common.SysLog("channel monitor scheduler started")
	})
}
