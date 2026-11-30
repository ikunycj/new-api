package oaichat

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatCompletionsRequestToResponsesRequestInstructionsAndTools(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-test",
		N:     lo.ToPtr(1),
		Messages: []dto.Message{
			{Role: "system", Content: "system rules"},
			{Role: "developer", Content: "developer rules"},
			{Role: "user", Content: []any{
				map[string]any{"type": "text", "text": "look"},
				map[string]any{"type": "image_url", "image_url": map[string]any{"url": "https://example.test/a.png"}},
			}},
			assistantMessageWithTool("partial text", "call_1", "lookup", `{"q":"x"}`),
			{Role: "tool", ToolCallId: "call_1", Content: "tool result"},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	require.NoError(t, err)

	assert.Equal(t, "gpt-test", got.Model)
	assert.Equal(t, `"system rules\n\ndeveloper rules"`, string(got.Instructions))
	assert.JSONEq(t, `{"type":"input_image","image_url":"https://example.test/a.png","detail":"auto"}`, gjson.GetBytes(got.Input, "0.content.1").Raw)
	assert.Equal(t, "function_call", gjson.GetBytes(got.Input, "2.type").String())
	assert.Equal(t, "call_1", gjson.GetBytes(got.Input, "2.call_id").String())
	assert.Equal(t, "function_call_output", gjson.GetBytes(got.Input, "3.type").String())
}

func TestChatToResponsesPreservesTwelveHourCacheOptions(t *testing.T) {
	request := &dto.GeneralOpenAIRequest{
		Model: "gpt-5.6-terra", Messages: []dto.Message{{Role: "user", Content: "hello"}},
		PromptCacheOptions: []byte(`{"ttl":"12h"}`),
	}
	response, err := ChatCompletionsRequestToResponsesRequest(request)
	require.NoError(t, err)
	assert.JSONEq(t, `{"ttl":"12h"}`, string(response.PromptCacheOptions))
}

func TestChatToResponsesPreservesPromptCacheKeyAndRetention(t *testing.T) {
	request := &dto.GeneralOpenAIRequest{
		Model: "gpt-5.4", Messages: []dto.Message{{Role: "user", Content: "hello"}},
		PromptCacheKey:       "stable cache \"key\"",
		PromptCacheRetention: []byte(`"24h"`),
	}
	response, err := ChatCompletionsRequestToResponsesRequest(request)
	require.NoError(t, err)
	assert.JSONEq(t, `"stable cache \"key\""`, string(response.PromptCacheKey))
	assert.JSONEq(t, `"24h"`, string(response.PromptCacheRetention))
}

func TestChatToResponsesPreservesPromptCacheBreakpointsAndMessageOrder(t *testing.T) {
	var request dto.GeneralOpenAIRequest
	require.NoError(t, kitutil.Unmarshal([]byte(`{
		"model":"gpt-5.6-terra",
		"prompt_cache_options":{"mode":"explicit"},
		"messages":[
			{"role":"system","content":"stable system"},
			{"role":"developer","content":[{"type":"text","text":"stable developer","prompt_cache_breakpoint":{"mode":"explicit","ttl":"30m"}}]},
			{"role":"user","content":[
				{"type":"image_url","image_url":{"url":"https://example.test/prefix.png","detail":"low"}},
				{"type":"file","file":{"file_id":"file_prefix"}},
				{"type":"text","text":"end of prefix","prompt_cache_breakpoint":{}}
			]},
			{"role":"assistant","content":[{"type":"text","text":"I will call.","prompt_cache_breakpoint":{"mode":"explicit"}}],"tool_calls":[{"type":"function","id":"call_1","function":{"name":"lookup","arguments":"{}"}}]},
			{"role":"tool","tool_call_id":"call_1","content":[{"type":"text","text":"stable result","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"text","text":"variable result"}]}
		]
	}`), &request))
	response, err := ChatCompletionsRequestToResponsesRequest(&request)
	require.NoError(t, err)
	assert.Empty(t, response.Instructions)
	assert.JSONEq(t, `[
		{"role":"system","content":"stable system"},
		{"role":"developer","content":[{"type":"input_text","text":"stable developer","prompt_cache_breakpoint":{"mode":"explicit","ttl":"30m"}}]},
		{"role":"user","content":[
			{"type":"input_image","image_url":"https://example.test/prefix.png","detail":"low"},
			{"type":"input_file","file_id":"file_prefix"},
			{"type":"input_text","text":"end of prefix","prompt_cache_breakpoint":{}}
		]},
		{"role":"assistant","content":[{"type":"input_text","text":"I will call.","prompt_cache_breakpoint":{"mode":"explicit"}}]},
		{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_1","output":[{"type":"input_text","text":"stable result","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"variable result"}]}
	]`, string(response.Input))
}

func TestChatToResponsesKeepsGPT62InstructionsCacheable(t *testing.T) {
	tests := []struct {
		model        string
		instructions string
		input        string
	}{
		{"gpt-6.2-astra-2026-11-19", "", `[{"role":"developer","content":"stable prefix"},{"role":"user","content":"variable suffix"}]`},
		{"gpt-6-sol", `"stable prefix"`, `[{"role":"user","content":"variable suffix"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			request := &dto.GeneralOpenAIRequest{Model: tt.model, Messages: []dto.Message{
				{Role: "developer", Content: "stable prefix"},
				{Role: "user", Content: "variable suffix"},
			}}
			response, err := ChatCompletionsRequestToResponsesRequest(request)
			require.NoError(t, err)
			assert.Equal(t, tt.instructions, string(response.Instructions))
			assert.JSONEq(t, tt.input, string(response.Input))
		})
	}
}

func TestChatCompletionsRequestToResponsesRequestRejectsMultipleChoices(t *testing.T) {
	_, err := ChatCompletionsRequestToResponsesRequest(&dto.GeneralOpenAIRequest{
		Model: "gpt-test",
		N:     lo.ToPtr(2),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "n>1")
}

func assistantMessageWithTool(content string, id string, name string, args string) dto.Message {
	msg := dto.Message{Role: "assistant", Content: content}
	msg.SetToolCalls([]dto.ToolCallRequest{
		{
			ID:   id,
			Type: "function",
			Function: dto.FunctionRequest{
				Name:      name,
				Arguments: args,
			},
		},
	})
	return msg
}
