package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http/httptest"
	"slices"
	"strconv"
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
	ChannelMonitorUserTestCooldownSeconds = int64(10)
	channelMonitorIQTestTimeoutSeconds    = int64(90)
)

var ErrChannelMonitorUserTestUnavailable = errors.New("channel monitor is not available for user tests")
var ErrChannelMonitorTestModelUnavailable = errors.New("selected model is not available for this test")
var ErrChannelMonitorTestChannelUnavailable = errors.New("selected model has no available channel for this test")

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

func applyChannelMonitorAvailabilityBoost(raw *float64, boost float64) *float64 {
	if raw == nil {
		return nil
	}
	value := *raw + (100-*raw)*boost/100
	value = math.Max(0, math.Min(100, value))
	value = math.Round(value*100) / 100
	return &value
}

func CreateChannelMonitor(group string, settings model.ChannelMonitorSettings) (*model.ChannelMonitor, error) {
	group = strings.TrimSpace(group)
	if !ratio_setting.ContainsGroupRatio(group) {
		return nil, errors.New("pricing group does not exist")
	}
	monitor, err := settings.NewMonitor(group)
	if err != nil {
		return nil, err
	}
	if err := model.CreateChannelMonitor(monitor); err != nil {
		return nil, err
	}
	return monitor, nil
}

func UpdateChannelMonitor(id int, settings model.ChannelMonitorSettings) (*model.ChannelMonitor, error) {
	current, err := model.GetChannelMonitorByID(id)
	if err != nil {
		return nil, err
	}
	if !ratio_setting.ContainsGroupRatio(current.PricingGroup) {
		return nil, errors.New("pricing group does not exist")
	}
	monitor, err := settings.NewMonitor(current.PricingGroup)
	if err != nil {
		return nil, err
	}
	monitor.Id = id
	if err := model.UpdateChannelMonitor(monitor); err != nil {
		return nil, err
	}
	return model.GetChannelMonitorByID(id)
}

func ListChannelMonitorViews(enabledOnly bool) ([]*ChannelMonitorView, error) {
	monitors, err := model.ListChannelMonitors(enabledOnly)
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
	route, err := channelMonitorIQTestRoute(monitor, runner)
	if err != nil {
		return nil, err
	}

	now := common.GetTimestamp()
	leaseSeconds := max(int64(monitor.TimeoutSeconds), channelMonitorIQTestTimeoutSeconds) + ChannelMonitorUserTestCooldownSeconds
	if err := claimUserChannelMonitorTest(monitor.Id, now, leaseSeconds); err != nil {
		return nil, err
	}

	run, runErr := runChannelMonitorIQTest(ctx, monitor, route, runner)
	nextTestAt := common.GetTimestamp() + ChannelMonitorUserTestCooldownSeconds
	if err := completeChannelMonitorIQTest(monitor.Id, nextTestAt, runErr); err != nil {
		return nil, err
	}
	return &ChannelMonitorUserIQTestResult{Run: run, NextTestAt: nextTestAt}, nil
}

func PricingGroupIQTestModels(groupID int) ([]string, error) {
	group := strconv.Itoa(groupID)
	models, err := model.GetPricingGroupModels([]string{group})
	if err != nil {
		return nil, err
	}
	available := make([]string, 0, len(models[group]))
	for _, modelName := range models[group] {
		if unsupportedMonitorIQTestModel(modelName) {
			continue
		}
		requestPath := "/v1/chat/completions"
		if strings.Contains(strings.ToLower(modelName), "codex") {
			requestPath = "/v1/responses"
		}
		channels, err := model.GetEligibleChannels(group, modelName, requestPath, nil)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(channels, func(channel *model.Channel) bool {
			return channel != nil && channel.HasEnabledKey()
		}) {
			available = append(available, modelName)
		}
	}
	return available, nil
}

func RunAdminPricingGroupIQTest(ctx context.Context, groupID int, testModel string, runner ChannelMonitorIQTestRunner) (*model.ChannelIQTestRun, error) {
	group := strconv.Itoa(groupID)
	models, err := PricingGroupIQTestModels(groupID)
	if err != nil {
		return nil, err
	}
	testModel = strings.TrimSpace(testModel)
	if !slices.Contains(models, testModel) {
		return nil, ErrChannelMonitorTestModelUnavailable
	}
	monitor := &model.ChannelMonitor{PricingGroupID: groupID, PricingGroup: group, TestModel: testModel}
	route, err := channelMonitorIQTestRoute(monitor, runner)
	if err != nil {
		return nil, err
	}
	route.AllowDisabledPricingGroups = true
	route.IgnoreRoutingLimits = true
	return runChannelMonitorIQTest(ctx, monitor, route, runner)
}

func unsupportedMonitorIQTestModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	return strings.Contains(modelName, "embed") || strings.HasPrefix(modelName, "m3e") ||
		strings.Contains(modelName, "bge-") || strings.Contains(modelName, "rerank") ||
		common.IsImageGenerationModel(modelName) || strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix)
}

func channelMonitorIQTestRoute(monitor *model.ChannelMonitor, runner ChannelMonitorIQTestRunner) (*RetryParam, error) {
	if runner == nil {
		return nil, channelMonitorIQTestError(errors.New("channel monitor IQ test runner is not configured"))
	}

	requestPath := "/v1/chat/completions"
	if unsupportedMonitorIQTestModel(monitor.TestModel) {
		return nil, ErrChannelMonitorTestModelUnavailable
	}
	if strings.Contains(strings.ToLower(monitor.TestModel), "codex") {
		requestPath = "/v1/responses"
	}

	requestContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	return &RetryParam{
		Ctx:         requestContext,
		TokenGroup:  monitor.PricingGroup,
		ModelName:   monitor.TestModel,
		RequestPath: requestPath,
	}, nil
}

func runChannelMonitorIQTest(ctx context.Context, monitor *model.ChannelMonitor, route *RetryParam, runner ChannelMonitorIQTestRunner) (*model.ChannelIQTestRun, error) {
	defer route.CancelRoutingSelection()
	channel, _, err := CacheGetRandomSatisfiedChannel(route)
	if err != nil {
		return nil, channelMonitorIQTestError(err)
	}
	if channel == nil {
		return nil, ErrChannelMonitorTestChannelUnavailable
	}
	if !TryAcquireChannelConcurrency(channel.Id, channel.GetMaxConcurrency()) {
		return nil, ErrChannelMonitorUserTestUnavailable
	}
	defer ReleaseChannelConcurrency(channel.Id)

	// Neither a personal test nor a group preview is a shared health sample.
	run, err := runner(context.WithValue(ctx, customMonitorTestKey{}, true), channel, monitor)
	if err != nil {
		return nil, channelMonitorIQTestError(err)
	}
	return run, nil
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
	if !monitor.Enabled || !access.Allows(monitor.PricingGroup) {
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
