package aws

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoAwsClientRequest_AppliesRuntimeHeaderOverrideToAnthropicBeta(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	info := &relaycommon.RelayInfo{
		OriginModelName:           "claude-3-5-sonnet-20240620",
		IsStream:                  false,
		UseRuntimeHeadersOverride: true,
		RuntimeHeadersOverride: map[string]any{
			"anthropic-beta": "computer-use-2025-01-24",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiKey:            "access-key|secret-key|us-east-1",
			UpstreamModelName: "claude-3-5-sonnet-20240620",
		},
	}

	requestBody := bytes.NewBufferString(`{"messages":[{"role":"user","content":"hello"}],"max_tokens":128}`)
	adaptor := &Adaptor{}

	_, err := doAwsClientRequest(ctx, info, adaptor, requestBody)
	require.NoError(t, err)

	awsReq, ok := adaptor.AwsReq.(*bedrockruntime.InvokeModelInput)
	require.True(t, ok)

	var payload map[string]any
	require.NoError(t, common.Unmarshal(awsReq.Body, &payload))

	anthropicBeta, exists := payload["anthropic_beta"]
	require.True(t, exists)

	values, ok := anthropicBeta.([]any)
	require.True(t, ok)
	require.Equal(t, []any{"computer-use-2025-01-24"}, values)
}

func TestDoAwsClientRequestClaudePromptCaching(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name        string
		model       string
		body        string
		wantBody    string
		stream      bool
		chat        bool
		passthrough bool
		format      types.RelayFormat
	}{
		{
			name:     "native Messages cache default in InvokeModel",
			model:    "global.anthropic.claude-fable-5-2",
			body:     `{"max_tokens":128,"messages":[{"role":"user","content":"question"}]}`,
			wantBody: `{"anthropic_version":"bedrock-2023-05-31","max_tokens":128,"messages":[{"role":"user","content":[{"type":"text","text":"question","cache_control":{"type":"ephemeral"}}]}]}`,
		},
		{
			name:     "converted Chat cache TTL in streaming InvokeModel",
			model:    "claude-sonnet-4-6",
			body:     `{"max_tokens":128,"stream":true,"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"question"}]}`,
			wantBody: `{"anthropic_version":"bedrock-2023-05-31","max_tokens":128,"tools":[],"messages":[{"role":"user","content":[{"type":"text","text":"question","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`,
			stream:   true,
			chat:     true,
			format:   types.RelayFormatOpenAI,
		},
		{
			name:     "supplied system breakpoint is preserved",
			model:    "claude-sonnet-4-6",
			body:     `{"cache_control":{"type":"ephemeral"},"system":[{"type":"text","text":"instructions","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":"question"}]}`,
			wantBody: `{"anthropic_version":"bedrock-2023-05-31","system":[{"type":"text","text":"instructions","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":"question"}]}`,
		},
		{
			name:        "passthrough preserves unmodeled payload fields and skips ineligible blocks",
			model:       "anthropic.claude-opus-4-6-v1",
			body:        `{"model":"anthropic.claude-opus-4-6-v1","stream":true,"anthropic_version":"bedrock-2023-05-31","tools":[{"name":"function","input_schema":{"type":"object"}}],"custom":{"counter":9007199254740993},"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":[{"type":"document","source":{"type":"text","data":"reference"},"title":"Reference"},{"type":"text","text":""}]},{"role":"assistant","content":[{"type":"redacted_thinking","data":"encoded"}]}]}`,
			wantBody:    `{"anthropic_version":"bedrock-2023-05-31","tools":[{"name":"function","input_schema":{"type":"object"}}],"custom":{"counter":9007199254740993},"messages":[{"role":"user","content":[{"type":"document","source":{"type":"text","data":"reference"},"title":"Reference","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":""}]},{"role":"assistant","content":[{"type":"redacted_thinking","data":"encoded"}]}]}`,
			stream:      true,
			passthrough: true,
			format:      types.RelayFormatOpenAI,
		},
		{
			name:        "non Claude passthrough keeps provider body",
			model:       "openai.gpt-oss-120b-1:0",
			body:        `{"model":"openai.gpt-oss-120b-1:0","stream":false,"messages":[{"role":"user","content":"question"}],"custom":{"counter":9007199254740993}}`,
			wantBody:    `{"messages":[{"role":"user","content":"question"}],"custom":{"counter":9007199254740993}}`,
			passthrough: true,
			format:      types.RelayFormatOpenAI,
		},
		{
			name:     "five minute model omits ttl field",
			model:    "claude-sonnet-4-20250514",
			body:     `{"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"question"}]}`,
			wantBody: `{"anthropic_version":"bedrock-2023-05-31","messages":[{"role":"user","content":[{"type":"text","text":"question","cache_control":{"type":"ephemeral"}}]}]}`,
		},
		{
			name:     "unsupported Bedrock model omits gateway cache marker",
			model:    "claude-3-haiku-20240307",
			body:     `{"cache_control":{"type":"ephemeral"},"messages":[{"role":"user","content":"question"}]}`,
			wantBody: `{"anthropic_version":"bedrock-2023-05-31","messages":[{"role":"user","content":"question"}]}`,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(tt.body))
			format := types.RelayFormat(types.RelayFormatClaude)
			if tt.format != "" {
				format = tt.format
				ctx.Request.URL.Path = "/v1/chat/completions"
			}
			info := &relaycommon.RelayInfo{
				RelayFormat:     format,
				OriginModelName: tt.model,
				IsStream:        tt.stream,
				ChannelMeta: &relaycommon.ChannelMeta{
					ApiKey:            "api-key|us-east-1",
					UpstreamModelName: tt.model,
					ChannelSetting:    dto.ChannelSettings{PassThroughBodyEnabled: tt.passthrough},
				},
			}
			adaptor := &Adaptor{}
			body := []byte(tt.body)
			if tt.chat {
				var request dto.GeneralOpenAIRequest
				require.NoError(t, common.Unmarshal(body, &request))
				request.Model = tt.model
				converted, err := adaptor.ConvertOpenAIRequest(ctx, info, &request)
				require.NoError(t, err)
				body, err = common.Marshal(converted)
				require.NoError(t, err)
			}
			_, err := adaptor.DoRequest(ctx, info, bytes.NewReader(body))
			require.NoError(t, err)
			if tt.stream {
				awsReq, ok := adaptor.AwsReq.(*bedrockruntime.InvokeModelWithResponseStreamInput)
				require.True(t, ok)
				body = awsReq.Body
			} else {
				awsReq, ok := adaptor.AwsReq.(*bedrockruntime.InvokeModelInput)
				require.True(t, ok)
				body = awsReq.Body
			}
			assert.JSONEq(t, tt.wantBody, string(body))
			if tt.passthrough {
				assert.Contains(t, string(body), `"counter":9007199254740993`)
			}
		})
	}
}
