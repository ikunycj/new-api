package oaichat

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIChatToClaudeEnablesCachingWithExplicitOpenAIMode(t *testing.T) {
	var req dto.GeneralOpenAIRequest
	require.NoError(t, kitutil.UnmarshalJsonStr(`{
		"model":"claude-test","max_tokens":128,"prompt_cache_options":{"mode":"explicit"},
		"messages":[{"role":"user","content":"hello"}]
	}`, &req))
	got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, req)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"ephemeral"}`, string(got.CacheControl))
}

func TestOpenAIChatToClaudePreservesExplicitClaudeBreakpoint(t *testing.T) {
	var req dto.GeneralOpenAIRequest
	require.NoError(t, kitutil.UnmarshalJsonStr(`{
		"model":"claude-test","max_tokens":128,
		"messages":[{"role":"user","content":[{"type":"text","text":"reference","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":"question"}]}]
	}`, &req))
	got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, req)
	require.NoError(t, err)
	body, err := kitutil.Marshal(got)
	require.NoError(t, err)
	assert.False(t, gjson.GetBytes(body, "cache_control").Exists())
	assert.JSONEq(t, `[{"type":"text","text":"reference","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":"question"}]`, gjson.GetBytes(body, "messages.0.content").Raw)
}
