package claudemessages

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeMessagesRequestCacheControlOnOpenRouter(t *testing.T) {
	var request dto.ClaudeRequest
	require.NoError(t, kitutil.Unmarshal([]byte(`{
		"model":"claude-sonnet-test",
		"cache_control":{"type":"ephemeral","ttl":"1h"},
		"messages":[{"role":"user","content":[{"type":"text","text":"reference","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":"question"}]}]
	}`), &request))

	t.Run("OpenRouter Claude", func(t *testing.T) {
		info := &convmeta.Values{
			ChannelMetaAttached: true,
			UpstreamModelName:   "anthropic/claude-sonnet-test",
			Options:             &convmeta.Options{OpenRouterDialect: true},
		}
		converted, err := ClaudeMessagesRequestToOpenAIChat(request, info)
		require.NoError(t, err)
		body, err := kitutil.Marshal(converted)
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"model":"claude-sonnet-test",
			"cache_control":{"type":"ephemeral","ttl":"1h"},
			"messages":[{"role":"user","content":[{"type":"text","text":"reference","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":"question"}]}]
		}`, string(body))
	})

	t.Run("standard Chat", func(t *testing.T) {
		converted, err := ClaudeMessagesRequestToOpenAIChat(request, nil)
		require.NoError(t, err)
		body, err := kitutil.Marshal(converted)
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"model":"claude-sonnet-test",
			"messages":[{"role":"user","content":[{"type":"text","text":"reference"},{"type":"text","text":"question"}]}]
		}`, string(body))
	})
}
