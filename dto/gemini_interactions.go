package dto

import (
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// GeminiInteractionRequest is the create body of the Gemini Interactions API
// (POST /v1beta/interactions). The body is relayed upstream unchanged except
// for the model name, so only the fields the gateway routes, validates or
// prices on are declared here.
type GeminiInteractionRequest struct {
	Model                 string                             `json:"model,omitempty"`
	Agent                 string                             `json:"agent,omitempty"`
	Input                 json.RawMessage                    `json:"input,omitempty"`
	SystemInstruction     json.RawMessage                    `json:"system_instruction,omitempty"`
	Tools                 json.RawMessage                    `json:"tools,omitempty"`
	GenerationConfig      *GeminiInteractionGenerationConfig `json:"generation_config,omitempty"`
	PreviousInteractionID string                             `json:"previous_interaction_id,omitempty"`
	Stream                *bool                              `json:"stream,omitempty"`
	Store                 *bool                              `json:"store,omitempty"`
	Background            *bool                              `json:"background,omitempty"`
}

type GeminiInteractionGenerationConfig struct {
	MaxOutputTokens *uint `json:"max_output_tokens,omitempty"`
}

func (r *GeminiInteractionRequest) GetTokenCountMeta() *types.TokenCountMeta {
	var texts []string
	collectInteractionTexts(gjson.ParseBytes(r.SystemInstruction), &texts)
	collectInteractionTexts(gjson.ParseBytes(r.Input), &texts)

	meta := &types.TokenCountMeta{
		TokenType:   types.TokenTypeTokenizer,
		CombineText: strings.Join(texts, "\n"),
	}
	if tools := gjson.ParseBytes(r.Tools); tools.IsArray() {
		meta.ToolsCount = len(tools.Array())
	}
	if r.GenerationConfig != nil && r.GenerationConfig.MaxOutputTokens != nil {
		meta.MaxTokens = int(*r.GenerationConfig.MaxOutputTokens)
	}
	return meta
}

// collectInteractionTexts gathers the text a prompt estimate should count:
// a bare string input, or every "text" field of the content/turn objects.
// Inline media (base64 "data") is skipped so it does not inflate the estimate.
func collectInteractionTexts(value gjson.Result, texts *[]string) {
	switch {
	case value.Type == gjson.String:
		if value.Str != "" {
			*texts = append(*texts, value.Str)
		}
	case value.IsArray():
		for _, item := range value.Array() {
			collectInteractionTexts(item, texts)
		}
	case value.IsObject():
		value.ForEach(func(key, item gjson.Result) bool {
			switch key.Str {
			case "text":
				if item.Type == gjson.String && item.Str != "" {
					*texts = append(*texts, item.Str)
				}
			case "content", "parts", "input", "result", "arguments":
				collectInteractionTexts(item, texts)
			}
			return true
		})
	}
}

func (r *GeminiInteractionRequest) IsStream(c *gin.Context) bool {
	return r.Stream != nil && *r.Stream
}

func (r *GeminiInteractionRequest) SetModelName(modelName string) {
	if modelName != "" {
		r.Model = modelName
	}
}

// GeminiInteractionModalityTokens is one entry of the *_by_modality usage lists.
type GeminiInteractionModalityTokens struct {
	Modality string `json:"modality"`
	Tokens   int    `json:"tokens"`
}

// GeminiInteractionUsage is the usage object of an Interaction resource.
type GeminiInteractionUsage struct {
	TotalInputTokens        int                               `json:"total_input_tokens"`
	InputTokensByModality   []GeminiInteractionModalityTokens `json:"input_tokens_by_modality"`
	TotalCachedTokens       int                               `json:"total_cached_tokens"`
	TotalOutputTokens       int                               `json:"total_output_tokens"`
	OutputTokensByModality  []GeminiInteractionModalityTokens `json:"output_tokens_by_modality"`
	TotalToolUseTokens      int                               `json:"total_tool_use_tokens"`
	ToolUseTokensByModality []GeminiInteractionModalityTokens `json:"tool_use_tokens_by_modality"`
	TotalThoughtTokens      int                               `json:"total_thought_tokens"`
	TotalTokens             int                               `json:"total_tokens"`
}

// ToGeminiUsageMetadata maps Interactions usage onto generateContent's
// usageMetadata, so an interaction is priced exactly like the same tokens
// sent through generateContent.
func (u *GeminiInteractionUsage) ToGeminiUsageMetadata() *GeminiUsageMetadata {
	if u == nil {
		return nil
	}
	return &GeminiUsageMetadata{
		PromptTokenCount:           u.TotalInputTokens,
		ToolUsePromptTokenCount:    u.TotalToolUseTokens,
		CandidatesTokenCount:       u.TotalOutputTokens,
		ThoughtsTokenCount:         u.TotalThoughtTokens,
		CachedContentTokenCount:    u.TotalCachedTokens,
		TotalTokenCount:            u.TotalTokens,
		PromptTokensDetails:        interactionModalityDetails(u.InputTokensByModality),
		ToolUsePromptTokensDetails: interactionModalityDetails(u.ToolUseTokensByModality),
		CandidatesTokensDetails:    interactionModalityDetails(u.OutputTokensByModality),
	}
}

// interactionModalityDetails converts lowercase Interactions modalities
// ("text", "image") to generateContent's uppercase ones ("TEXT", "IMAGE").
func interactionModalityDetails(entries []GeminiInteractionModalityTokens) []GeminiPromptTokensDetails {
	if len(entries) == 0 {
		return nil
	}
	details := make([]GeminiPromptTokensDetails, 0, len(entries))
	for _, entry := range entries {
		details = append(details, GeminiPromptTokensDetails{
			Modality:   strings.ToUpper(entry.Modality),
			TokenCount: entry.Tokens,
		})
	}
	return details
}
