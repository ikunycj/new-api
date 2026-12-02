package dto

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaudeMessagesPromptCaching(t *testing.T) {
	tests := []struct {
		name    string
		request string
		control string
	}{
		{
			name:    "default for string content",
			request: `{"messages":[{"role":"user","content":"hello"}]}`,
			control: `{"type":"ephemeral"}`,
		},
		{
			name:    "null is absent",
			request: `{"cache_control":null,"messages":[{"role":"user","content":[{"type":"text","text":"hello","cache_control":null}]}]}`,
			control: `{"type":"ephemeral"}`,
		},
		{
			name:    "preserve top-level TTL",
			request: `{"cache_control":{"type":"ephemeral","ttl":"1h"}}`,
			control: `{"type":"ephemeral","ttl":"1h"}`,
		},
		{
			name:    "preserve explicit tool breakpoint",
			request: `{"tools":[{"name":"lookup","input_schema":{"type":"object"},"cache_control":{"type":"ephemeral","ttl":"1h"}}]}`,
		},
		{
			name:    "preserve explicit system breakpoint",
			request: `{"system":[{"type":"text","text":"instructions","cache_control":{"type":"ephemeral"}}]}`,
		},
		{
			name: "preserve mixed TTLs and all four slots",
			request: `{"messages":[{"role":"user","content":[
				{"type":"text","text":"one","cache_control":{"type":"ephemeral","ttl":"1h"}},
				{"type":"text","text":"two","cache_control":{"type":"ephemeral","ttl":"1h"}},
				{"type":"text","text":"three","cache_control":{"type":"ephemeral","ttl":"5m"}},
				{"type":"text","text":"four","cache_control":{"type":"ephemeral","ttl":"5m"}}
			]}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req ClaudeRequest
			require.NoError(t, kitutil.UnmarshalJsonStr(tt.request, &req))
			req.EnsurePromptCaching()
			raw, err := EnsureClaudePromptCaching([]byte(tt.request))
			require.NoError(t, err)
			got := gjson.GetBytes(raw, "cache_control")
			if tt.control == "" {
				assert.Empty(t, req.CacheControl)
				assert.False(t, got.Exists())
				assert.Equal(t, tt.request, string(raw))
				return
			}
			assert.JSONEq(t, tt.control, string(req.CacheControl))
			assert.JSONEq(t, tt.control, got.Raw)
		})
	}
}

func TestClaudeRawMessagesCachingPreservesExtensionFields(t *testing.T) {
	const body = `{"model":"claude-test","future_option":{"precise":9007199254740993},"messages":[{"role":"user","content":"hello","future_field":false}]}`
	got, err := EnsureClaudePromptCaching([]byte(body))
	require.NoError(t, err)
	assert.Equal(t, body[:len(body)-1]+`,"cache_control":{"type":"ephemeral"}}`, string(got))
}
