package claudemessages

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeStreamUsageUsesExplicitZeroUncachedInput(t *testing.T) {
	const startJSON = `{"type":"message_start","message":{"usage":{"input_tokens":100}}}`
	tests := []struct {
		name             string
		deltaUsage       string
		uncachedInput    int
		cachedInput      int
		cacheWrite       int
		clientTotalInput int
	}{
		{name: "input omitted", deltaUsage: `{"output_tokens":5}`, uncachedInput: 100, clientTotalInput: 100},
		{name: "input null", deltaUsage: `{"input_tokens":null,"output_tokens":5}`, uncachedInput: 100, clientTotalInput: 100},
		{name: "fully cached", deltaUsage: `{"input_tokens":0,"cache_read_input_tokens":100,"output_tokens":5}`, cachedInput: 100, clientTotalInput: 100},
		{name: "fully written", deltaUsage: `{"input_tokens":0,"cache_creation_input_tokens":100,"output_tokens":5}`, cacheWrite: 100, clientTotalInput: 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var start, delta dto.ClaudeResponse
			require.NoError(t, kitutil.UnmarshalJsonStr(startJSON, &start))
			deltaJSON := `{"type":"message_delta","usage":` + tt.deltaUsage + `}`
			require.NoError(t, kitutil.UnmarshalJsonStr(deltaJSON, &delta))
			info := &ClaudeResponseInfo{}
			require.True(t, FormatClaudeResponseInfo(&start, nil, info))
			require.True(t, FormatClaudeResponseInfo(&delta, nil, info))
			assert.True(t, info.HasInputTokens)

			billingUsage := info.Usage.BillingUsage
			require.NotNil(t, billingUsage)
			require.NotNil(t, billingUsage.ClaudeUsage)
			assert.Equal(t, tt.uncachedInput, billingUsage.ClaudeUsage.InputTokens)
			assert.Equal(t, tt.cachedInput, billingUsage.ClaudeUsage.CacheReadInputTokens)
			assert.Equal(t, tt.cacheWrite, billingUsage.ClaudeUsage.CacheCreationInputTokens)
			assert.Equal(t, tt.clientTotalInput, UsageFromClaudeUsage(info.Usage).PromptTokens)
		})
	}
}
