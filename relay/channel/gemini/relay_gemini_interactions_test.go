package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newInteractionTestContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder, *relaycommon.RelayInfo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/interactions", nil)
	info := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatGeminiInteractions,
		OriginModelName: "gemini-3.8-flash",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3.8-flash"},
	}
	return c, recorder, info
}

// The interaction is billed like generateContent: tool-use tokens are input,
// thought tokens are output, cached tokens stay visible for cache pricing.
func TestInteractionHandlerBillsUsageAndRelaysBodyUnchanged(t *testing.T) {
	c, recorder, info := newInteractionTestContext(t)
	body := `{"id":"v1_abc","status":"completed","model":"gemini-3.8-flash",` +
		`"steps":[{"type":"model_output","content":[{"type":"text","text":"Hi"}]}],` +
		`"usage":{"total_input_tokens":120,"total_cached_tokens":100,"total_tool_use_tokens":30,` +
		`"total_output_tokens":23,"total_thought_tokens":49,"total_tokens":222,` +
		`"input_tokens_by_modality":[{"modality":"text","tokens":120}]}}`

	usage, apiErr := InteractionHandler(c, info, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	})

	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 150, usage.PromptTokens)
	assert.Equal(t, 72, usage.CompletionTokens)
	assert.Equal(t, 222, usage.TotalTokens)
	assert.Equal(t, 49, usage.CompletionTokenDetails.ReasoningTokens)
	assert.Equal(t, 100, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 120, usage.PromptTokensDetails.TextTokens)
	assert.Equal(t, body, recorder.Body.String())
}

// Streams keep the latest cumulative usage, so the zero snapshot in
// interaction.created does not override the completed totals, and each event
// is re-emitted with its event_type as the SSE event name.
func TestInteractionStreamHandlerUsesFinalUsage(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	c, recorder, info := newInteractionTestContext(t)
	info.IsStream = true
	stream := strings.Join([]string{
		`event: interaction.created`,
		`data: {"event_type":"interaction.created","interaction":{"id":"v1_abc","status":"in_progress","usage":{"total_tokens":0}}}`,
		``,
		`event: step.delta`,
		`data: {"event_type":"step.delta","index":0,"delta":{"type":"text","text":"Hello"}}`,
		``,
		`event: interaction.completed`,
		`data: {"event_type":"interaction.completed","interaction":{"id":"v1_abc","status":"completed","usage":{"total_input_tokens":7,"total_output_tokens":23,"total_thought_tokens":49,"total_tokens":79}}}`,
		``,
	}, "\n")

	usage, apiErr := InteractionStreamHandler(c, info, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(stream)),
	})

	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 7, usage.PromptTokens)
	assert.Equal(t, 72, usage.CompletionTokens)
	assert.Equal(t, 79, usage.TotalTokens)
	out := recorder.Body.String()
	assert.Contains(t, out, "event: interaction.created\ndata: {\"event_type\":\"interaction.created\"")
	assert.Contains(t, out, "event: step.delta\ndata: {\"event_type\":\"step.delta\"")
	assert.Contains(t, out, "event: interaction.completed\ndata: {\"event_type\":\"interaction.completed\"")
}

// A stream cut before any usage still bills the output it delivered.
func TestInteractionStreamHandlerEstimatesWithoutUsage(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() { constant.StreamingTimeout = oldStreamingTimeout })

	c, _, info := newInteractionTestContext(t)
	info.IsStream = true
	info.SetEstimatePromptTokens(12)
	stream := "data: {\"event_type\":\"step.delta\",\"index\":0,\"delta\":{\"type\":\"text\",\"text\":\"Hello there, this is a partial answer\"}}\n\n"

	usage, apiErr := InteractionStreamHandler(c, info, &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(stream)),
	})

	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 12, usage.PromptTokens)
	assert.Positive(t, usage.CompletionTokens)
	require.NotNil(t, usage.BillingUsage)
}
