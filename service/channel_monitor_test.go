package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const channelMonitorTestPricingGroup = "1"

func setupChannelMonitorServiceTest(t *testing.T) {
	t.Helper()

	previousGroupRatios := ratio_setting.GroupRatio2JSONString()
	previousGroupEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	previousRetryPolicies := ratio_setting.PricingGroupRetryPolicy2JSONString()
	previousMemoryCacheEnabled := common.MemoryCacheEnabled
	t.Cleanup(func() {
		for _, table := range []string{
			"channel_monitor_histories",
			"channel_monitors",
			"billing_group_channels",
			"billing_group_routes",
			"abilities",
			"channels",
		} {
			assert.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
		}
		assert.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousGroupRatios))
		assert.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousGroupEnabled))
		assert.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(previousRetryPolicies))
		common.MemoryCacheEnabled = previousMemoryCacheEnabled
		model.InitChannelRoutingCache()
		if previousMemoryCacheEnabled {
			model.InitChannelCache()
		}
	})

	require.NoError(t, model.DB.AutoMigrate(
		&model.Channel{},
		&model.Ability{},
		&model.BillingGroupRoute{},
		&model.BillingGroupChannel{},
		&model.ChannelMonitor{},
		&model.ChannelMonitorHistory{},
	))
	for _, table := range []string{
		"channel_monitor_histories",
		"channel_monitors",
		"billing_group_channels",
		"billing_group_routes",
		"abilities",
		"channels",
	} {
		require.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
	}
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"1":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"fixed","retry_times":3}}`,
	))
	common.MemoryCacheEnabled = false
	model.InitChannelRoutingCache()
}

func validChannelMonitorInput() model.ChannelMonitorSettings {
	return model.ChannelMonitorSettings{
		TestModel:                "gpt-test",
		IntervalSeconds:          60,
		TimeoutSeconds:           15,
		Enabled:                  true,
		AvailabilityBoostPercent: 0,
		CreatedBy:                1,
	}
}

func seedChannelMonitorCandidate(t *testing.T) *model.Channel {
	t.Helper()
	channel := &model.Channel{
		Id:     93001,
		Name:   "Monitor candidate",
		Key:    "sk-internal",
		Status: common.ChannelStatusEnabled,
		Models: "gpt-test",
		Group:  channelMonitorTestPricingGroup,
	}
	require.NoError(t, model.DB.Create(channel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     channelMonitorTestPricingGroup,
		Model:     "gpt-test",
		ChannelId: channel.Id,
		Enabled:   true,
	}).Error)
	return channel
}

func seedAdditionalChannelMonitorCandidate(t *testing.T, id int) *model.Channel {
	t.Helper()
	channel := &model.Channel{
		Id:     id,
		Name:   "Additional monitor candidate",
		Key:    "sk-internal-additional",
		Status: common.ChannelStatusEnabled,
		Models: "gpt-test",
		Group:  channelMonitorTestPricingGroup,
	}
	require.NoError(t, model.DB.Create(channel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{
		Group:     channelMonitorTestPricingGroup,
		Model:     "gpt-test",
		ChannelId: channel.Id,
		Enabled:   true,
	}).Error)
	return channel
}

func TestChannelMonitorAvailabilityBoostValidation(t *testing.T) {
	input := validChannelMonitorInput()
	input.AvailabilityBoostPercent = 99.95
	_, err := input.NewMonitor(channelMonitorTestPricingGroup)
	require.NoError(t, err)

	for _, invalid := range []float64{-0.01, 100.01, math.NaN(), math.Inf(1)} {
		t.Run("invalid", func(t *testing.T) {
			input.AvailabilityBoostPercent = invalid
			_, err := input.NewMonitor(channelMonitorTestPricingGroup)
			require.Error(t, err)
		})
	}
}

func TestApplyChannelMonitorAvailabilityBoostUsesFailureGap(t *testing.T) {
	tests := []struct {
		name     string
		raw      float64
		boost    float64
		expected float64
	}{
		{name: "zero boost preserves raw value", raw: 80, boost: 0, expected: 80},
		{name: "ten percent recovers ten percent of failures", raw: 80, boost: 10, expected: 82},
		{name: "twenty percent recovers twenty percent of failures", raw: 95, boost: 20, expected: 96},
		{name: "result keeps two decimals", raw: 99.5, boost: 10, expected: 99.55},
		{name: "one hundred stays capped", raw: 100, boost: 100, expected: 100},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resolved := applyChannelMonitorAvailabilityBoost(&test.raw, test.boost)
			require.NotNil(t, resolved)
			assert.Equal(t, test.expected, *resolved)
		})
	}
	assert.Nil(t, applyChannelMonitorAvailabilityBoost(nil, 100))
}

func TestCreateChannelMonitorRequiresExistingPricingGroup(t *testing.T) {
	setupChannelMonitorServiceTest(t)

	input := validChannelMonitorInput()
	_, err := CreateChannelMonitor("missing-pricing", input)
	require.EqualError(t, err, "pricing group does not exist")

	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)
	assert.Equal(t, channelMonitorTestPricingGroup, monitor.PricingGroup)
}

func TestUpdateChannelMonitorEnablesAndDisablesScheduling(t *testing.T) {
	setupChannelMonitorServiceTest(t)

	input := validChannelMonitorInput()
	input.Enabled = false
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, input)
	require.NoError(t, err)
	assert.Nil(t, monitor.NextCheckAt)

	input.Enabled = true
	enabled, err := UpdateChannelMonitor(monitor.Id, input)
	require.NoError(t, err)
	require.NotNil(t, enabled.NextCheckAt)

	input.Enabled = false
	disabled, err := UpdateChannelMonitor(monitor.Id, input)
	require.NoError(t, err)
	assert.Nil(t, disabled.NextCheckAt)
}

func TestRunUserChannelMonitorTestPersistsProbeResultAndEnforcesCooldown(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	channel := seedChannelMonitorCandidate(t)
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	probeCalls := 0
	probe := func(ctx context.Context, selected *model.Channel, selectedMonitor *model.ChannelMonitor) (int, int, error) {
		probeCalls++
		assert.Equal(t, channel.Id, selected.Id)
		assert.Equal(t, channelMonitorTestPricingGroup, selectedMonitor.PricingGroup)
		assert.Equal(t, "gpt-test", selectedMonitor.TestModel)
		_, hasDeadline := ctx.Deadline()
		assert.True(t, hasDeadline)
		return 204, 37, nil
	}

	result, err := RunUserChannelMonitorTest(context.Background(), 1, monitor.Id, nil, probe)
	require.NoError(t, err)
	assert.True(t, result.Success)
	assert.Equal(t, 37, result.LatencyMs)
	assert.Equal(t, 1, probeCalls)
	assert.GreaterOrEqual(t, result.NextTestAt, result.CheckedAt+ChannelMonitorUserTestCooldownSeconds)

	history, err := model.ListChannelMonitorHistory(monitor.Id, 10)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.True(t, history[0].Success)
	assert.Equal(t, 204, history[0].StatusCode)
	assert.Equal(t, 37, history[0].LatencyMs)
	assert.Equal(t, result.CheckedAt, history[0].CheckedAt)

	updated, err := model.GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	require.NotNil(t, updated.LastCheckedAt)
	assert.Equal(t, result.CheckedAt, *updated.LastCheckedAt)
	require.NotNil(t, updated.NextCheckAt)
	assert.Equal(t, result.CheckedAt+int64(monitor.IntervalSeconds), *updated.NextCheckAt)

	_, err = RunUserChannelMonitorTest(context.Background(), 1, monitor.Id, nil, probe)
	var cooldownErr *ChannelMonitorUserTestCooldownError
	require.True(t, errors.As(err, &cooldownErr))
	assert.Equal(t, result.NextTestAt, cooldownErr.NextTestAt)
	assert.Equal(t, 1, probeCalls)
}

func TestRunUserChannelMonitorIQTestUsesSharedCooldownWithoutSavingResults(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelIQTestRun{}))
	channel := seedChannelMonitorCandidate(t)
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	run := &model.ChannelIQTestRun{
		ChannelID: channel.Id, TestModel: monitor.TestModel, Engine: "fingerprint",
		Status: model.IQTestSucceeded, CompletedAt: common.GetTimestamp(),
	}
	runnerCalls := 0
	runner := func(ctx context.Context, selected *model.Channel, selectedMonitor *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
		runnerCalls++
		assert.True(t, IsCustomMonitorTest(ctx))
		assert.Equal(t, channel.Id, selected.Id)
		assert.Equal(t, monitor.PricingGroup, selectedMonitor.PricingGroup)
		return run, nil
	}

	result, err := RunUserChannelMonitorIQTest(context.Background(), 1, monitor.Id, nil, runner)
	require.NoError(t, err)
	assert.Equal(t, run, result.Run)
	assert.Equal(t, 1, runnerCalls)
	assert.GreaterOrEqual(t, result.NextTestAt, run.CompletedAt+ChannelMonitorUserTestCooldownSeconds)

	var historyCount int64
	require.NoError(t, model.DB.Model(&model.ChannelMonitorHistory{}).Where("monitor_id = ?", monitor.Id).Count(&historyCount).Error)
	assert.Zero(t, historyCount)
	var runCount int64
	require.NoError(t, model.DB.Model(&model.ChannelIQTestRun{}).Where("channel_id = ?", channel.Id).Count(&runCount).Error)
	assert.Zero(t, runCount)

	_, err = RunUserChannelMonitorIQTest(context.Background(), 1, monitor.Id, nil, runner)
	var cooldownErr *ChannelMonitorUserTestCooldownError
	require.True(t, errors.As(err, &cooldownErr))
	assert.Equal(t, result.NextTestAt, cooldownErr.NextTestAt)
	assert.Equal(t, 1, runnerCalls)

	require.NoError(t, model.DB.Model(monitor).Update("user_test_available_at", common.GetTimestamp()).Error)
	upstreamErr := errors.New("upstream request failed")
	_, err = RunUserChannelMonitorIQTest(context.Background(), 1, monitor.Id, nil, func(context.Context, *model.Channel, *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
		return nil, upstreamErr
	})
	var iqTestErr *ChannelMonitorIQTestError
	require.ErrorAs(t, err, &iqTestErr)
	require.ErrorIs(t, err, upstreamErr)
	assert.Equal(t, "智商测试暂时无法完成", err.Error())
	updated, err := model.GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	require.NotNil(t, updated.UserTestAvailableAt)
	assert.LessOrEqual(t, *updated.UserTestAvailableAt, common.GetTimestamp()+ChannelMonitorUserTestCooldownSeconds)
	require.NoError(t, model.DB.Model(&model.ChannelMonitorHistory{}).Where("monitor_id = ?", monitor.Id).Count(&historyCount).Error)
	assert.Zero(t, historyCount)
}

func TestRunUserChannelMonitorIQTestReturnsCustomModelResultsWithoutSaving(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelIQTestRun{}))
	channel := seedChannelMonitorCandidate(t)
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	const userID = 93216
	const customModel = "gpt-custom"
	require.NoError(t, model.DB.Create(&model.User{Id: userID, Username: "monitor-iq", Group: "tester"}).Error)
	previousAccess := setting.UserGroupPricingGroups2JSONString()
	previousAllowlist := ratio_setting.PricingGroupModelAllowlist2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, model.DB.Unscoped().Delete(&model.User{}, userID).Error)
		assert.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(previousAccess))
		assert.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(previousAllowlist))
	})
	require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(`{"tester":["1"]}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(`{"1":["gpt-test","gpt-custom"]}`))
	require.NoError(t, model.DB.Model(channel).Update("models", channel.Models+","+customModel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{
		Group: monitor.PricingGroup, Model: customModel, ChannelId: channel.Id, Enabled: true,
	}).Error)

	const html = "<html><body><svg></svg></body></html>"
	const analysis = `{"decision":"scored","prediction":"gpt-custom","probability":0.91}`
	for _, test := range []struct {
		engine   string
		html     string
		analysis model.JSONValue
	}{
		{engine: "pelican", html: html},
		{engine: "fingerprint", analysis: model.JSONValue(analysis)},
	} {
		require.NoError(t, model.DB.Model(monitor).Update("user_test_available_at", common.GetTimestamp()).Error)
		result, err := RunUserChannelMonitorIQTest(t.Context(), userID, monitor.Id, common.GetPointer(customModel), func(_ context.Context, selected *model.Channel, requested *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
			return &model.ChannelIQTestRun{
				ChannelID: selected.Id, TestModel: requested.TestModel, Engine: test.engine,
				Status: model.IQTestSucceeded, CompletedAt: common.GetTimestamp(), HTML: test.html, Analysis: test.analysis,
			}, nil
		})
		require.NoError(t, err)
		require.NotNil(t, result.Run)
		assert.Equal(t, customModel, result.Run.TestModel)
		assert.Equal(t, test.engine, result.Run.Engine)
		assert.Equal(t, test.html, result.Run.HTML)
		assert.Equal(t, test.analysis, result.Run.Analysis)
	}

	var runCount int64
	require.NoError(t, model.DB.Model(&model.ChannelIQTestRun{}).Where("channel_id = ?", channel.Id).Count(&runCount).Error)
	assert.Zero(t, runCount)

	saved, err := model.GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Equal(t, monitor.TestModel, saved.TestModel)
	assert.Equal(t, monitor.NextCheckAt, saved.NextCheckAt)
	history, err := model.ListChannelMonitorHistory(monitor.Id, 10)
	require.NoError(t, err)
	assert.Empty(t, history)
}

func TestRunAdminPricingGroupIQTestRequiresEligibleGroupModelWithoutMonitor(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelIQTestRun{}))
	channel := seedChannelMonitorCandidate(t)
	noKeyChannel := &model.Channel{
		Id:     93002,
		Name:   "Monitor candidate without key",
		Status: common.ChannelStatusEnabled,
		Models: "no-key",
		Group:  channelMonitorTestPricingGroup,
	}
	require.NoError(t, model.DB.Create(noKeyChannel).Error)
	previousAllowlist := ratio_setting.PricingGroupModelAllowlist2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(previousAllowlist))
	})
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"1":false}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(
		`{"1":["gpt-test","embedding","other","disabled","no-key"]}`,
	))
	require.NoError(t, model.DB.Create(&[]model.Ability{
		{Group: "1", Model: "embedding", ChannelId: channel.Id, Enabled: true},
		{Group: "1", Model: "forbidden", ChannelId: channel.Id, Enabled: true},
		{Group: "1", Model: "disabled", ChannelId: channel.Id},
		{Group: "1", Model: "no-key", ChannelId: noKeyChannel.Id, Enabled: true},
		{Group: "2", Model: "other", ChannelId: channel.Id, Enabled: true},
	}).Error)
	models, err := PricingGroupIQTestModels(1)
	require.NoError(t, err)
	assert.Equal(t, []string{"gpt-test"}, models)
	runner := func(ctx context.Context, selected *model.Channel, target *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
		assert.True(t, IsCustomMonitorTest(ctx))
		assert.Equal(t, channel.Id, selected.Id)
		assert.Equal(t, channelMonitorTestPricingGroup, target.PricingGroup)
		assert.Equal(t, "gpt-test", target.TestModel)
		assert.Equal(t, 1, CurrentChannelConcurrency(channel.Id))
		return &model.ChannelIQTestRun{ChannelID: selected.Id, TestModel: target.TestModel, Status: model.IQTestSucceeded}, nil
	}
	for _, name := range []string{"embedding", "forbidden", "disabled", "other", "no-key"} {
		_, err := RunAdminPricingGroupIQTest(t.Context(), 1, name, runner)
		require.ErrorIs(t, err, ErrChannelMonitorTestModelUnavailable, name)
	}
	run, err := RunAdminPricingGroupIQTest(t.Context(), 1, "gpt-test", runner)
	require.NoError(t, err)
	require.NotNil(t, run)
	assert.Equal(t, model.IQTestSucceeded, run.Status)
	assert.Zero(t, CurrentChannelConcurrency(channel.Id))
	var count int64
	require.NoError(t, model.DB.Model(&model.ChannelIQTestRun{}).Where("channel_id = ?", channel.Id).Count(&count).Error)
	assert.Zero(t, count)
	require.NoError(t, model.DB.Model(&model.ChannelMonitor{}).Count(&count).Error)
	assert.Zero(t, count)
	require.NoError(t, model.DB.Model(&model.ChannelMonitorHistory{}).Count(&count).Error)
	assert.Zero(t, count)
}

func TestUserMonitorTestModelsRespectAccessBeforeClaimingCooldown(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	channel := seedChannelMonitorCandidate(t)
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)
	const userID = 93215
	require.NoError(t, model.DB.Create(&model.User{Id: userID, Username: "monitor-models", Group: "tester"}).Error)
	previousAccess := setting.UserGroupPricingGroups2JSONString()
	previousAllowlist := ratio_setting.PricingGroupModelAllowlist2JSONString()
	t.Cleanup(func() {
		assert.NoError(t, model.DB.Unscoped().Delete(&model.User{}, userID).Error)
		assert.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(previousAccess))
		assert.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(previousAllowlist))
	})
	require.NoError(t, model.DB.Create(&[]model.Ability{
		{Group: monitor.PricingGroup, Model: "allowed", ChannelId: channel.Id, Enabled: true},
		{Group: monitor.PricingGroup, Model: "disabled", ChannelId: channel.Id},
		{Group: monitor.PricingGroup, Model: "forbidden", ChannelId: channel.Id, Enabled: true},
		{Group: monitor.PricingGroup, Model: "embedding", ChannelId: channel.Id, Enabled: true},
		{Group: "2", Model: "other", ChannelId: channel.Id, Enabled: true},
	}).Error)
	require.NoError(t, ratio_setting.UpdatePricingGroupModelAllowlistByJSONString(
		`{"1":["gpt-test","allowed","other","disabled","embedding"]}`,
	))
	require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(`{"tester":["2"]}`))
	_, err = RunUserChannelMonitorTest(t.Context(), userID, monitor.Id, common.GetPointer("allowed"), nil)
	require.ErrorIs(t, err, ErrChannelMonitorTestModelUnavailable)
	require.NoError(t, setting.UpdateUserGroupPricingGroupsByJSONString(`{"tester":["1"]}`))
	models, err := UserMonitorTestModels(userID, nil, []string{monitor.PricingGroup})
	require.NoError(t, err)
	assert.Equal(t, []string{"allowed", "embedding", "gpt-test"}, models[monitor.PricingGroup])
	for _, name := range []string{" ", "other", "disabled", "forbidden"} {
		_, err = RunUserChannelMonitorTest(t.Context(), userID, monitor.Id, &name, nil)
		require.ErrorIs(t, err, ErrChannelMonitorTestModelUnavailable, name)
	}
	_, err = RunUserChannelMonitorIQTest(t.Context(), userID, monitor.Id, common.GetPointer("embedding"), func(context.Context, *model.Channel, *model.ChannelMonitor) (*model.ChannelIQTestRun, error) {
		t.Fatal("unsupported model reached the IQ test runner")
		return nil, nil
	})
	require.ErrorIs(t, err, ErrChannelMonitorTestModelUnavailable)
	saved, err := model.GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Nil(t, saved.UserTestAvailableAt)
}

func TestChannelMonitorCanProbeDisabledPricingGroup(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	channel := seedChannelMonitorCandidate(t)
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"1":false}`))
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	result, err := RunChannelMonitorCheck(context.Background(), monitor.Id, func(_ context.Context, selected *model.Channel, _ *model.ChannelMonitor) (int, int, error) {
		assert.Equal(t, channel.Id, selected.Id)
		return 200, 5, nil
	})
	require.NoError(t, err)
	assert.True(t, result.Success)
}

func TestRunChannelMonitorCheckPersistsFailureWhenNoChannelIsAvailable(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	probeCalled := false
	result, err := RunChannelMonitorCheck(context.Background(), monitor.Id, func(context.Context, *model.Channel, *model.ChannelMonitor) (int, int, error) {
		probeCalled = true
		return 200, 1, nil
	})
	require.NoError(t, err)
	assert.False(t, probeCalled)
	assert.False(t, result.Success)
	assert.Zero(t, result.StatusCode)
	assert.Contains(t, result.ErrorMessage, "no enabled channel")
	assert.Contains(t, result.ErrorMessage, channelMonitorTestPricingGroup)

	history, err := model.ListChannelMonitorHistory(monitor.Id, 10)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, result.ErrorMessage, history[0].ErrorMessage)
	assert.False(t, history[0].Success)
}

func TestRunChannelMonitorCheckUsesPricingGroupRetryPolicyAcrossDifferentChannels(t *testing.T) {
	setupChannelMonitorServiceTest(t)
	seedChannelMonitorCandidate(t)
	seedAdditionalChannelMonitorCandidate(t, 93002)
	seedAdditionalChannelMonitorCandidate(t, 93003)
	require.NoError(t, ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(
		`{"1":{"mode":"fixed","retry_times":1}}`,
	))
	monitor, err := CreateChannelMonitor(channelMonitorTestPricingGroup, validChannelMonitorInput())
	require.NoError(t, err)

	attempted := make(map[int]int)
	result, err := RunChannelMonitorCheck(context.Background(), monitor.Id, func(_ context.Context, channel *model.Channel, _ *model.ChannelMonitor) (int, int, error) {
		attempted[channel.Id]++
		return 503, 8, errors.New("upstream unavailable")
	})
	require.NoError(t, err)
	assert.False(t, result.Success)
	assert.Len(t, attempted, 2)
	for _, attempts := range attempted {
		assert.Equal(t, 1, attempts)
	}
}
