package dto

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The pre-consume estimate counts prompt text in system_instruction and input
// turns, but not inline media data.
func TestGeminiInteractionRequestTokenCountMetaText(t *testing.T) {
	request := &GeminiInteractionRequest{
		SystemInstruction: []byte(`"be brief"`),
		Input: []byte(`[{"role":"user","content":[{"type":"text","text":"describe"},` +
			`{"type":"image","data":"QUJDREVGRw==","mime_type":"image/png"}]}]`),
	}
	meta := request.GetTokenCountMeta()
	assert.Equal(t, "be brief\ndescribe", meta.CombineText)
}
