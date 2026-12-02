package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertGeminiRequestWithOpenAIUpstream(t *testing.T) {
	info := &relaycommon.RelayInfo{
		RelayFormat:    types.RelayFormatGemini,
		IsStream:       true,
		RequestURLPath: "/v1beta/models/gpt-5.1:streamGenerateContent",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:          constant.ChannelTypeOpenAI,
			ChannelBaseUrl:       "https://api.openai.com",
			UpstreamModelName:    "gpt-5.1",
			SupportStreamOptions: true,
		},
	}
	adaptor := &Adaptor{}
	request := &dto.GeminiChatRequest{CachedContent: "cachedContents/context-123"}
	_, err := adaptor.ConvertGeminiRequest(nil, info, request)
	require.ErrorContains(t, err, "cachedContent")
	var apiErr *types.NewAPIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)

	request.CachedContent = ""
	request.Contents = []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "hello"}}}}
	converted, err := adaptor.ConvertGeminiRequest(nil, info, request)
	require.NoError(t, err)
	output, ok := converted.(*dto.GeneralOpenAIRequest)
	require.True(t, ok)
	require.NotNil(t, output.StreamOptions)
	assert.True(t, output.StreamOptions.IncludeUsage)
}

func TestConvertGeminiStreamOmitsUsageOptionForCompatibleOpenAIUpstream(t *testing.T) {
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatGemini,
		IsStream:    true,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:          constant.ChannelTypeOpenAI,
			ChannelBaseUrl:       "https://api.openai.com.compatible.example",
			UpstreamModelName:    "gpt-test",
			SupportStreamOptions: true,
		},
	}
	adaptor := &Adaptor{}
	converted, err := adaptor.ConvertGeminiRequest(nil, info, &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "hello"}}}},
	})
	require.NoError(t, err)
	request, ok := converted.(*dto.GeneralOpenAIRequest)
	require.True(t, ok)
	assert.True(t, request.IsStream(nil))
	assert.Nil(t, request.StreamOptions)
}

func TestOpenAIStreamToGeminiIncludesFinalCacheUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gpt-5.1:streamGenerateContent", nil)

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatGemini,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			UpstreamModelName: "gpt-5.1",
		},
	}
	body := "data: " + `{"choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}` + "\n\n" +
		"data: " + `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
		"data: " + `{"choices":[],"usage":{"prompt_tokens":4096,"completion_tokens":5,"total_tokens":4101,"prompt_tokens_details":{"cached_tokens":3072}}}` + "\n\n" +
		"data: [DONE]\n\n"
	usage, apiErr := OaiStreamHandler(c, info, &http.Response{
		Body: io.NopCloser(strings.NewReader(body)),
	})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 3072, usage.PromptTokensDetails.CachedTokens)

	var final dto.GeminiChatResponse
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			require.NoError(t, common.UnmarshalJsonStr(data, &final))
		}
	}
	assert.Empty(t, final.Candidates)
	require.True(t, final.HasUsageMetadata)
	assert.Equal(t, 4096, final.UsageMetadata.PromptTokenCount)
	assert.Equal(t, 5, final.UsageMetadata.CandidatesTokenCount)
	assert.Equal(t, 4101, final.UsageMetadata.TotalTokenCount)
	assert.Equal(t, 3072, final.UsageMetadata.CachedContentTokenCount)
}
