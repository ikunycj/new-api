package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeModelNames(t *testing.T) {
	result := normalizeModelNames([]string{
		" gpt-4o ",
		"",
		"gpt-4o",
		"gpt-4.1",
		"   ",
	})

	require.Equal(t, []string{"gpt-4o", "gpt-4.1"}, result)
}

func TestMergeModelNames(t *testing.T) {
	result := mergeModelNames(
		[]string{"gpt-4o", "gpt-4.1"},
		[]string{"gpt-4.1", " gpt-4.1-mini ", "gpt-4o"},
	)

	require.Equal(t, []string{"gpt-4o", "gpt-4.1", "gpt-4.1-mini"}, result)
}

func TestSubtractModelNames(t *testing.T) {
	result := subtractModelNames(
		[]string{"gpt-4o", "gpt-4.1", "gpt-4.1-mini"},
		[]string{"gpt-4.1", "not-exists"},
	)

	require.Equal(t, []string{"gpt-4o", "gpt-4.1-mini"}, result)
}

func TestIntersectModelNames(t *testing.T) {
	result := intersectModelNames(
		[]string{"gpt-4o", "gpt-4.1", "gpt-4.1", "not-exists"},
		[]string{"gpt-4.1", "gpt-4o-mini", "gpt-4o"},
	)

	require.Equal(t, []string{"gpt-4o", "gpt-4.1"}, result)
}

func TestApplySelectedModelChanges(t *testing.T) {
	t.Run("add and remove together", func(t *testing.T) {
		result := applySelectedModelChanges(
			[]string{"gpt-4o", "gpt-4.1", "claude-3"},
			[]string{"gpt-4.1-mini"},
			[]string{"claude-3"},
		)

		require.Equal(t, []string{"gpt-4o", "gpt-4.1", "gpt-4.1-mini"}, result)
	})

	t.Run("add wins when conflict with remove", func(t *testing.T) {
		result := applySelectedModelChanges(
			[]string{"gpt-4o"},
			[]string{"gpt-4.1"},
			[]string{"gpt-4.1"},
		)

		require.Equal(t, []string{"gpt-4o", "gpt-4.1"}, result)
	})
}

func TestCollectPendingApplyUpstreamModelChanges(t *testing.T) {
	settings := dto.ChannelOtherSettings{
		UpstreamModelUpdateLastDetectedModels: []string{" gpt-4o ", "gpt-4o", "gpt-4.1"},
		UpstreamModelUpdateLastRemovedModels:  []string{" old-model ", "", "old-model"},
	}

	pendingAddModels, pendingRemoveModels := collectPendingApplyUpstreamModelChanges(settings)

	require.Equal(t, []string{"gpt-4o", "gpt-4.1"}, pendingAddModels)
	require.Equal(t, []string{"old-model"}, pendingRemoveModels)
}

func TestNormalizeChannelModelMapping(t *testing.T) {
	modelMapping := `{
		" alias-model ": " upstream-model ",
		"": "invalid",
		"invalid-target": ""
	}`
	channel := &model.Channel{
		ModelMapping: &modelMapping,
	}

	result := normalizeChannelModelMapping(channel)
	require.Equal(t, map[string]string{
		"alias-model": "upstream-model",
	}, result)
}

func TestCollectPendingUpstreamModelChangesFromModels_WithModelMapping(t *testing.T) {
	pendingAddModels, pendingRemoveModels := collectPendingUpstreamModelChangesFromModels(
		[]string{"alias-model", "gpt-4o", "stale-model"},
		[]string{"gpt-4o", "gpt-4.1", "mapped-target"},
		[]string{"gpt-4.1"},
		map[string]string{
			"alias-model": "mapped-target",
		},
	)

	require.Equal(t, []string{}, pendingAddModels)
	require.Equal(t, []string{"stale-model"}, pendingRemoveModels)
}

func TestCollectPendingUpstreamModelChangesFromModels_WithIgnoredRegexPatterns(t *testing.T) {
	pendingAddModels, pendingRemoveModels := collectPendingUpstreamModelChangesFromModels(
		[]string{"gpt-4o"},
		[]string{"gpt-4o", "claude-3-5-sonnet", "sora-video", "gpt-4.1"},
		[]string{"regex:^sora-.*$", "gpt-4.1"},
		nil,
	)

	require.Equal(t, []string{"claude-3-5-sonnet"}, pendingAddModels)
	require.Equal(t, []string{}, pendingRemoveModels)
}

type upstreamModelTestTransport struct {
	t        *testing.T
	attempts map[string]int
	models   string
}

func (transport *upstreamModelTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t := transport.t
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	if req.URL.Path == "/v1/models" {
		assert.Equal(t, http.MethodGet, req.Method)
		w.WriteString(transport.models)
		return w.Result(), nil
	}
	if req.URL.Path == "/v1beta/models" {
		w.WriteString(`{"models":[{"name":"models/gemini-2.5-flash-image"}]}`)
		return w.Result(), nil
	}

	assert.Equal(t, http.MethodPost, req.Method)
	defer req.Body.Close()
	if req.URL.Path == "/v1beta/models/gemini-2.5-flash-image:generateContent" {
		var payload dto.GeminiChatRequest
		if err := common.DecodeJson(req.Body, &payload); err != nil {
			return nil, err
		}
		assert.Contains(t, payload.GenerationConfig.ResponseModalities, "IMAGE")
		transport.attempts["gemini-2.5-flash-image"]++
		if transport.attempts["gemini-2.5-flash-image"] == 1 {
			w.WriteString(`{"candidates":[{"content":{"parts":[{"text":"no image"}]}}],"usageMetadata":{"totalTokenCount":1}}`)
		} else {
			w.WriteString(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"aW1hZ2U="}}]}}],"usageMetadata":{"totalTokenCount":1}}`)
		}
		return w.Result(), nil
	}
	assert.Equal(t, "test-org", req.Header.Get("OpenAI-Organization"))
	var payload struct {
		Model    string        `json:"model"`
		Prompt   string        `json:"prompt"`
		Messages []dto.Message `json:"messages"`
		N        int           `json:"n"`
		Stream   bool          `json:"stream"`
	}
	if err := common.DecodeJson(req.Body, &payload); err != nil {
		return nil, err
	}
	transport.attempts[payload.Model]++
	switch payload.Model {
	case "codex-new":
		assert.True(t, payload.Stream)
		assert.Equal(t, "/v1/responses", req.URL.Path)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteString(`data: {"type":"response.output_text.delta","delta":"` + strings.Repeat("x", 8192) + `"}` + "\n\n")
		if transport.attempts[payload.Model] == 1 {
			w.WriteString(`data: {"type":"response.failed","response":{"status":"failed"}}` + "\n\n")
		} else {
			w.WriteString(`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n\n")
		}
	case "unavailable":
		w.WriteHeader(http.StatusServiceUnavailable)
		w.WriteString(`{"error":{"message":"upstream unavailable","type":"server_error"}}`)
	case "recovering":
		if transport.attempts[payload.Model] <= 4 {
			w.WriteString(`{"choices":[{"message":{},"finish_reason":"error"}]}`)
		} else {
			w.WriteString(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
		}
	case "custom-art":
		assert.Equal(t, "/v1/images/generations", req.URL.Path)
		w.WriteString(`{"data":[{"url":"https://example.invalid/test.png"}]}`)
	case "gpt-image-1":
		assert.Equal(t, "/v1/images/generations", req.URL.Path)
		assert.NotEmpty(t, payload.Prompt)
		assert.Equal(t, 1, payload.N)
		assert.False(t, payload.Stream)
		assert.Empty(t, payload.Messages)
		if transport.attempts[payload.Model] == 1 {
			w.WriteString(`{"data":[]}`)
		} else {
			w.WriteString(`{"data":[{"b64_json":"aW1hZ2U="}]}`)
		}
	case "gpt-4.1":
		assert.Equal(t, "/v1/chat/completions", req.URL.Path)
		assert.NotEmpty(t, payload.Messages)
		w.WriteString(`{"model":"gpt-4.1","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	default:
		t.Errorf("unexpected upstream model test: %q", payload.Model)
		w.WriteHeader(http.StatusBadRequest)
	}
	return w.Result(), nil
}

func TestChannelUpstreamModelAutoSync(t *testing.T) {
	for _, tc := range []struct {
		name           string
		autoSync       bool
		allowAutoApply bool
	}{
		{name: "scheduled auto sync", autoSync: true, allowAutoApply: true},
		{name: "manual detection", autoSync: true},
		{name: "auto sync disabled", allowAutoApply: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, channel, userID, _, _ := setupChannelRecoveryControllerDB(t)
			withSelfUseModeDisabled(t)
			require.NoError(t, db.Model(&model.User{}).Where("id = ?", userID).Update("setting", "{}").Error)
			transport := &upstreamModelTestTransport{t: t, attempts: make(map[string]int), models: `{"data":[
				{"id":"gpt-4o"},{"id":"ignored"},{"id":"unavailable"},{"id":"gpt-image-1"},
				{"id":"custom-art","supported_endpoint_types":["image-generation"]},{"id":"gpt-4.1"},{"id":"gpt-4.1"}]}`}
			service.GetHttpClient().Transport = transport
			settings := dto.ChannelOtherSettings{
				UpstreamModelUpdateCheckEnabled:    true,
				UpstreamModelUpdateAutoSyncEnabled: tc.autoSync,
				UpstreamModelUpdateIgnoredModels:   []string{"ignored"},
			}
			channel.SetOtherSettings(settings)
			channel.OpenAIOrganization = common.GetPointer("test-org")
			channel.Status = common.ChannelStatusEnabled
			channel.Models = "gpt-4o,stale"
			require.NoError(t, channel.Update("status", "models", "settings", "OpenAIOrganization"))
			channels, err := findEnabledChannelsAfterID(0, 100)
			require.NoError(t, err)
			require.Len(t, channels, 1)
			channel = channels[0]

			changed, added, err := checkAndPersistChannelUpstreamModelUpdates(t.Context(), channel, &settings, !tc.allowAutoApply, tc.allowAutoApply)
			require.NoError(t, err)
			var stored model.Channel
			require.NoError(t, db.First(&stored, channel.Id).Error)
			persisted := stored.GetOtherSettings()
			assert.Equal(t, []string{"stale"}, persisted.UpstreamModelUpdateLastRemovedModels)
			if !tc.allowAutoApply || !tc.autoSync {
				assert.False(t, changed)
				assert.Zero(t, added)
				assert.Empty(t, transport.attempts)
				assert.Equal(t, "gpt-4o,stale", stored.Models)
				assert.Equal(t, []string{"unavailable", "gpt-image-1", "custom-art", "gpt-4.1"}, persisted.UpstreamModelUpdateLastDetectedModels)
				return
			}
			assert.True(t, changed)
			assert.Equal(t, 3, added)
			assert.Equal(t, map[string]int{"unavailable": 4, "gpt-image-1": 2, "custom-art": 1, "gpt-4.1": 1}, transport.attempts)
			assert.Equal(t, "gpt-4o,stale,gpt-image-1,custom-art,gpt-4.1", stored.Models)
			assert.Equal(t, []string{"unavailable"}, persisted.UpstreamModelUpdateLastDetectedModels)
			assert.Equal(t, common.ChannelStatusEnabled, stored.Status)
			var samples int64
			require.NoError(t, db.Model(&model.ChannelProbeState{}).Where("channel_id = ?", channel.Id).Count(&samples).Error)
			assert.Zero(t, samples)
			var enabledModels []string
			require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ? AND enabled", channel.Id).Pluck("model", &enabledModels).Error)
			assert.ElementsMatch(t, stored.GetModels(), enabledModels)
		})
	}
}

func TestChannelUpstreamModelAutoSyncRetriesPendingNextCycle(t *testing.T) {
	db, channel, _, _, _ := setupChannelRecoveryControllerDB(t)
	transport := &upstreamModelTestTransport{t: t, attempts: make(map[string]int), models: `{"data":[{"id":"gpt-4o"},{"id":"recovering"}]}`}
	service.GetHttpClient().Transport = transport
	channel.Status = common.ChannelStatusEnabled
	channel.OpenAIOrganization = common.GetPointer("test-org")
	settings := dto.ChannelOtherSettings{UpstreamModelUpdateCheckEnabled: true, UpstreamModelUpdateAutoSyncEnabled: true}
	channel.SetOtherSettings(settings)
	require.NoError(t, db.Save(channel).Error)

	changed, added, err := checkAndPersistChannelUpstreamModelUpdates(t.Context(), channel, &settings, false, true)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Zero(t, added)
	assert.Equal(t, 4, transport.attempts["recovering"])
	channel, err = model.GetChannelById(channel.Id, true)
	require.NoError(t, err)
	settings = channel.GetOtherSettings()
	assert.Equal(t, []string{"recovering"}, settings.UpstreamModelUpdateLastDetectedModels)
	assert.Equal(t, "gpt-4o", channel.Models)

	changed, added, err = checkAndPersistChannelUpstreamModelUpdates(t.Context(), channel, &settings, true, true)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 1, added)
	assert.Equal(t, 5, transport.attempts["recovering"])
	assert.Empty(t, settings.UpstreamModelUpdateLastDetectedModels)
	assert.Equal(t, "gpt-4o,recovering", channel.Models)
}

func TestChannelUpstreamModelAutoSyncStream(t *testing.T) {
	db, channel, _, _, _ := setupChannelRecoveryControllerDB(t)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	transport := &upstreamModelTestTransport{t: t, attempts: make(map[string]int), models: `{"data":[{"id":"gpt-4o"},{"id":"codex-new"}]}`}
	service.GetHttpClient().Transport = transport
	channel.Status = common.ChannelStatusEnabled
	channel.ProbeStreamEnabled = true
	channel.OpenAIOrganization = common.GetPointer("test-org")
	settings := dto.ChannelOtherSettings{UpstreamModelUpdateCheckEnabled: true, UpstreamModelUpdateAutoSyncEnabled: true}
	channel.SetOtherSettings(settings)
	require.NoError(t, db.Save(channel).Error)

	changed, added, err := checkAndPersistChannelUpstreamModelUpdates(t.Context(), channel, &settings, false, true)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 1, added)
	assert.Equal(t, 2, transport.attempts["codex-new"])
	assert.Equal(t, "gpt-4o,codex-new", channel.Models)
}

func TestChannelUpstreamModelAutoSyncPreservesEdits(t *testing.T) {
	db, channel, _, _, _ := setupChannelRecoveryControllerDB(t)
	channel.Status = common.ChannelStatusEnabled
	settings := dto.ChannelOtherSettings{UpstreamModelUpdateCheckEnabled: true, UpstreamModelUpdateAutoSyncEnabled: true}
	channel.SetOtherSettings(settings)
	require.NoError(t, db.Save(channel).Error)

	// An administrator switched off auto-sync after the task read the channel.
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", channel.Id).Update("settings", `{"upstream_model_update_check_enabled":true}`).Error)
	require.Error(t, channel.SaveUpstreamModelSync(t.Context(), "gpt-4o,gpt-4.1", settings))
	var stored model.Channel
	require.NoError(t, db.First(&stored, channel.Id).Error)
	assert.False(t, stored.GetOtherSettings().UpstreamModelUpdateAutoSyncEnabled)
	assert.Equal(t, "gpt-4o", stored.Models)
}

func TestChannelUpstreamModelAutoSyncGeminiImage(t *testing.T) {
	db, channel, _, _, _ := setupChannelRecoveryControllerDB(t)
	transport := &upstreamModelTestTransport{t: t, attempts: make(map[string]int)}
	service.GetHttpClient().Transport = transport
	channel.Status = common.ChannelStatusEnabled
	channel.Type = constant.ChannelTypeGemini
	channel.ProbeStreamEnabled = true
	settings := dto.ChannelOtherSettings{UpstreamModelUpdateCheckEnabled: true, UpstreamModelUpdateAutoSyncEnabled: true}
	channel.SetOtherSettings(settings)
	require.NoError(t, db.Save(channel).Error)

	changed, added, err := checkAndPersistChannelUpstreamModelUpdates(t.Context(), channel, &settings, false, true)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 1, added)
	assert.Equal(t, map[string]int{"gemini-2.5-flash-image": 2}, transport.attempts)
	assert.Equal(t, "gpt-4o,gemini-2.5-flash-image", channel.Models)
	assert.Empty(t, settings.UpstreamModelUpdateLastDetectedModels)
}

func TestBuildUpstreamModelUpdateTaskNotificationContent_OmitOverflowDetails(t *testing.T) {
	channelSummaries := make([]upstreamModelUpdateChannelSummary, 0, 12)
	for i := 0; i < 12; i++ {
		channelSummaries = append(channelSummaries, upstreamModelUpdateChannelSummary{
			ChannelName: "channel-" + string(rune('A'+i)),
			AddCount:    i + 1,
			RemoveCount: i,
		})
	}

	content := buildUpstreamModelUpdateTaskNotificationContent(
		24,
		12,
		56,
		21,
		9,
		[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		channelSummaries,
		[]string{
			"gpt-4.1", "gpt-4.1-mini", "o3", "o4-mini", "gemini-2.5-pro", "claude-3.7-sonnet",
			"qwen-max", "deepseek-r1", "llama-3.3-70b", "mistral-large", "command-r-plus", "doubao-pro-32k",
			"hunyuan-large",
		},
		[]string{
			"gpt-3.5-turbo", "claude-2.1", "gemini-1.5-pro", "mixtral-8x7b", "qwen-plus", "glm-4",
			"yi-large", "moonshot-v1", "doubao-lite",
		},
	)

	require.Contains(t, content, "其余 4 个渠道已省略")
	require.Contains(t, content, "其余 1 个已省略")
	require.Contains(t, content, "失败渠道 ID（展示 10/12）")
	require.Contains(t, content, "其余 2 个已省略")
}

func TestShouldSendUpstreamModelUpdateNotification(t *testing.T) {
	channelUpstreamModelUpdateNotifyState.Lock()
	channelUpstreamModelUpdateNotifyState.lastNotifiedAt = 0
	channelUpstreamModelUpdateNotifyState.lastChangedChannels = 0
	channelUpstreamModelUpdateNotifyState.lastFailedChannels = 0
	channelUpstreamModelUpdateNotifyState.Unlock()

	baseTime := int64(2000000)

	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime, 6, 0))
	require.False(t, shouldSendUpstreamModelUpdateNotification(baseTime+3600, 6, 0))
	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime+3600, 7, 0))
	require.False(t, shouldSendUpstreamModelUpdateNotification(baseTime+7200, 7, 0))
	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime+8000, 0, 3))
	require.False(t, shouldSendUpstreamModelUpdateNotification(baseTime+9000, 0, 3))
	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime+10000, 0, 4))
	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime+90000, 7, 0))
	require.True(t, shouldSendUpstreamModelUpdateNotification(baseTime+90001, 0, 0))
}

func TestDetectAllChannelUpstreamModelUpdatesRejectsExistingActiveTask(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}, &model.SystemTaskLock{}))

	existing, err := model.CreateSystemTask(model.SystemTaskTypeModelUpdate, nil, nil)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/upstream-models/detect-all", nil)

	DetectAllChannelUpstreamModelUpdates(ctx)

	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), existing.TaskID)
	require.Contains(t, recorder.Body.String(), "已有模型更新任务正在运行或等待中")
}
