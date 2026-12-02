package vertex

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertOpenAIRequestAppliesClaudeCacheDefaults(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeVertexAi, UpstreamModelName: "claude-sonnet-test",
	}}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	request := &dto.GeneralOpenAIRequest{
		Model: "claude-sonnet-test", MaxTokens: common.GetPointer(uint(128)),
		Messages: []dto.Message{{Role: "user", Content: "hello"}},
	}

	converted, err := adaptor.ConvertOpenAIRequest(c, info, request)
	require.NoError(t, err)
	vertexRequest, ok := converted.(*VertexAIClaudeRequest)
	require.True(t, ok)
	assert.JSONEq(t, `{"type":"ephemeral"}`, string(vertexRequest.CacheControl))

	request.CacheControl = []byte(`{"type":"ephemeral","ttl":"1h"}`)
	converted, err = adaptor.ConvertOpenAIRequest(c, info, request)
	require.NoError(t, err)
	vertexRequest, ok = converted.(*VertexAIClaudeRequest)
	require.True(t, ok)
	assert.JSONEq(t, string(request.CacheControl), string(vertexRequest.CacheControl))
}

func TestConvertClaudeRequestAppliesVertexCacheDefault(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeVertexAi, UpstreamModelName: "claude-sonnet-test",
	}}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	converted, err := adaptor.ConvertClaudeRequest(c, info, &dto.ClaudeRequest{
		Model: "claude-sonnet-test", Messages: []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
	})
	require.NoError(t, err)
	vertexRequest, ok := converted.(*VertexAIClaudeRequest)
	require.True(t, ok)
	assert.JSONEq(t, `{"type":"ephemeral"}`, string(vertexRequest.CacheControl))
}
