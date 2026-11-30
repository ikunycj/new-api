package oaichat

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/samber/lo"
)

func chatImageURL(v any) (string, string) {
	switch image := v.(type) {
	case string:
		return image, ""
	case map[string]any:
		return kitutil.Interface2String(image["url"]), kitutil.Interface2String(image["detail"])
	case dto.MessageImageUrl:
		return image.Url, image.RequestedDetail()
	case *dto.MessageImageUrl:
		if image != nil {
			return image.Url, image.RequestedDetail()
		}
	}
	return "", ""
}

func convertChatResponseFormatToResponsesText(reqFormat *dto.ResponseFormat) json.RawMessage {
	if reqFormat == nil || strings.TrimSpace(reqFormat.Type) == "" {
		return nil
	}

	format := map[string]any{
		"type": reqFormat.Type,
	}

	if reqFormat.Type == "json_schema" && len(reqFormat.JsonSchema) > 0 {
		var chatSchema map[string]any
		if err := kitutil.Unmarshal(reqFormat.JsonSchema, &chatSchema); err == nil {
			for key, value := range chatSchema {
				if key == "type" {
					continue
				}
				format[key] = value
			}

			if nested, ok := format["json_schema"].(map[string]any); ok {
				for key, value := range nested {
					if _, exists := format[key]; !exists {
						format[key] = value
					}
				}
				delete(format, "json_schema")
			}
		} else {
			format["json_schema"] = reqFormat.JsonSchema
		}
	}

	textRaw, _ := kitutil.Marshal(map[string]any{
		"format": format,
	})
	return textRaw
}

func ChatCompletionsRequestToResponsesRequest(req *dto.GeneralOpenAIRequest) (*dto.OpenAIResponsesRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}
	if lo.FromPtrOr(req.N, 1) > 1 {
		return nil, fmt.Errorf("n>1 is not supported in responses compatibility mode")
	}

	// Keep the exact message order when a request marks a cacheable prefix.
	// GPT-6.2 also excludes top-level instructions from its implicit cache.
	keepInstructionsInInput := req.Model == "gpt-6.2" || strings.HasPrefix(req.Model, "gpt-6.2-")
	if !keepInstructionsInInput {
		for i := range req.Messages {
			if slices.ContainsFunc(req.Messages[i].ParseContent(), hasPromptCacheBreakpoint) {
				keepInstructionsInInput = true
				break
			}
		}
	}

	var instructionsParts []string
	inputItems := make([]map[string]any, 0, len(req.Messages))

	for _, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		if role == "" {
			continue
		}

		if role == "tool" || role == "function" {
			callID := strings.TrimSpace(msg.ToolCallId)

			var output any
			parts := msg.ParseContent()
			if slices.ContainsFunc(parts, hasPromptCacheBreakpoint) {
				if callID == "" {
					return nil, errors.New("cannot preserve prompt_cache_breakpoint in a tool result without tool_call_id")
				}
				var err error
				output, err = chatContentPartsToResponses(parts, role)
				if err != nil {
					return nil, err
				}
			} else if msg.Content == nil {
				output = ""
			} else if msg.IsStringContent() {
				output = msg.StringContent()
			} else {
				if b, err := kitutil.Marshal(msg.Content); err == nil {
					output = string(b)
				} else {
					output = fmt.Sprintf("%v", msg.Content)
				}
			}

			if callID == "" {
				inputItems = append(inputItems, map[string]any{
					"role":    "user",
					"content": fmt.Sprintf("[tool_output_missing_call_id] %v", output),
				})
				continue
			}

			inputItems = append(inputItems, map[string]any{
				"type":    "function_call_output",
				"call_id": callID,
				"output":  output,
			})
			continue
		}

		// Prefer mapping system/developer messages into `instructions`.
		if !keepInstructionsInInput && (role == "system" || role == "developer") {
			if msg.Content == nil {
				continue
			}
			if msg.IsStringContent() {
				if s := strings.TrimSpace(msg.StringContent()); s != "" {
					instructionsParts = append(instructionsParts, s)
				}
				continue
			}
			parts := msg.ParseContent()
			var sb strings.Builder
			for _, part := range parts {
				if part.Type == dto.ContentTypeText && strings.TrimSpace(part.Text) != "" {
					if sb.Len() > 0 {
						sb.WriteString("\n")
					}
					sb.WriteString(part.Text)
				}
			}
			if s := strings.TrimSpace(sb.String()); s != "" {
				instructionsParts = append(instructionsParts, s)
			}
			continue
		}

		item := map[string]any{
			"role": role,
		}

		if msg.Content == nil {
			item["content"] = ""
			inputItems = append(inputItems, item)

			if role == "assistant" {
				for _, tc := range msg.ParseToolCalls() {
					if strings.TrimSpace(tc.ID) == "" {
						continue
					}
					if tc.Type != "" && tc.Type != "function" {
						continue
					}
					name := strings.TrimSpace(tc.Function.Name)
					if name == "" {
						continue
					}
					inputItems = append(inputItems, map[string]any{
						"type":      "function_call",
						"call_id":   tc.ID,
						"name":      name,
						"arguments": tc.Function.Arguments,
					})
				}
			}
			continue
		}

		if msg.IsStringContent() {
			item["content"] = msg.StringContent()
			inputItems = append(inputItems, item)

			if role == "assistant" {
				for _, tc := range msg.ParseToolCalls() {
					if strings.TrimSpace(tc.ID) == "" {
						continue
					}
					if tc.Type != "" && tc.Type != "function" {
						continue
					}
					name := strings.TrimSpace(tc.Function.Name)
					if name == "" {
						continue
					}
					inputItems = append(inputItems, map[string]any{
						"type":      "function_call",
						"call_id":   tc.ID,
						"name":      name,
						"arguments": tc.Function.Arguments,
					})
				}
			}
			continue
		}

		contentParts, err := chatContentPartsToResponses(msg.ParseContent(), role)
		if err != nil {
			return nil, err
		}
		item["content"] = contentParts
		inputItems = append(inputItems, item)

		if role == "assistant" {
			for _, tc := range msg.ParseToolCalls() {
				if strings.TrimSpace(tc.ID) == "" {
					continue
				}
				if tc.Type != "" && tc.Type != "function" {
					continue
				}
				name := strings.TrimSpace(tc.Function.Name)
				if name == "" {
					continue
				}
				inputItems = append(inputItems, map[string]any{
					"type":      "function_call",
					"call_id":   tc.ID,
					"name":      name,
					"arguments": tc.Function.Arguments,
				})
			}
		}
	}

	inputRaw, err := kitutil.Marshal(inputItems)
	if err != nil {
		return nil, err
	}

	var instructionsRaw json.RawMessage
	if len(instructionsParts) > 0 {
		instructions := strings.Join(instructionsParts, "\n\n")
		instructionsRaw, _ = kitutil.Marshal(instructions)
	}

	var toolsRaw json.RawMessage
	if req.Tools != nil {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			switch tool.Type {
			case "function":
				tools = append(tools, map[string]any{
					"type":        "function",
					"name":        tool.Function.Name,
					"description": tool.Function.Description,
					"parameters":  tool.Function.Parameters,
				})
			default:
				// Best-effort: keep original tool shape for unknown types.
				var m map[string]any
				if b, err := kitutil.Marshal(tool); err == nil {
					_ = kitutil.Unmarshal(b, &m)
				}
				if len(m) == 0 {
					m = map[string]any{"type": tool.Type}
				}
				tools = append(tools, m)
			}
		}
		toolsRaw, _ = kitutil.Marshal(tools)
	}

	var toolChoiceRaw json.RawMessage
	if req.ToolChoice != nil {
		switch v := req.ToolChoice.(type) {
		case string:
			toolChoiceRaw, _ = kitutil.Marshal(v)
		default:
			var m map[string]any
			if b, err := kitutil.Marshal(v); err == nil {
				_ = kitutil.Unmarshal(b, &m)
			}
			if m == nil {
				toolChoiceRaw, _ = kitutil.Marshal(v)
			} else if t, _ := m["type"].(string); t == "function" {
				// Chat: {"type":"function","function":{"name":"..."}}
				// Responses: {"type":"function","name":"..."}
				if name, ok := m["name"].(string); ok && name != "" {
					toolChoiceRaw, _ = kitutil.Marshal(map[string]any{
						"type": "function",
						"name": name,
					})
				} else if fn, ok := m["function"].(map[string]any); ok {
					if name, ok := fn["name"].(string); ok && name != "" {
						toolChoiceRaw, _ = kitutil.Marshal(map[string]any{
							"type": "function",
							"name": name,
						})
					} else {
						toolChoiceRaw, _ = kitutil.Marshal(v)
					}
				} else {
					toolChoiceRaw, _ = kitutil.Marshal(v)
				}
			} else {
				toolChoiceRaw, _ = kitutil.Marshal(v)
			}
		}
	}

	var parallelToolCallsRaw json.RawMessage
	if req.ParallelTooCalls != nil {
		parallelToolCallsRaw, _ = kitutil.Marshal(*req.ParallelTooCalls)
	}

	textRaw := convertChatResponseFormatToResponsesText(req.ResponseFormat)

	maxOutputTokens := lo.FromPtrOr(req.MaxTokens, uint(0))
	maxCompletionTokens := lo.FromPtrOr(req.MaxCompletionTokens, uint(0))
	if maxCompletionTokens > maxOutputTokens {
		maxOutputTokens = maxCompletionTokens
	}
	// OpenAI Responses API rejects max_output_tokens < 16 when explicitly provided.
	//if maxOutputTokens > 0 && maxOutputTokens < 16 {
	//	maxOutputTokens = 16
	//}

	var topP *float64
	if req.TopP != nil {
		topP = kitutil.GetPointer(lo.FromPtr(req.TopP))
	}

	out := &dto.OpenAIResponsesRequest{
		Model:                req.Model,
		Input:                inputRaw,
		Instructions:         instructionsRaw,
		Stream:               req.Stream,
		Temperature:          req.Temperature,
		Text:                 textRaw,
		ToolChoice:           toolChoiceRaw,
		Tools:                toolsRaw,
		TopP:                 topP,
		User:                 req.User,
		ParallelToolCalls:    parallelToolCallsRaw,
		Store:                req.Store,
		Metadata:             req.Metadata,
		PromptCacheOptions:   req.PromptCacheOptions,
		PromptCacheRetention: req.PromptCacheRetention,
	}
	if req.PromptCacheKey != "" {
		out.PromptCacheKey, _ = kitutil.Marshal(req.PromptCacheKey)
	}
	if req.MaxTokens != nil || req.MaxCompletionTokens != nil {
		out.MaxOutputTokens = lo.ToPtr(maxOutputTokens)
	}

	if req.ReasoningEffort != "" {
		out.Reasoning = &dto.Reasoning{
			Effort:  req.ReasoningEffort,
			Summary: "detailed",
		}
	}

	return out, nil
}

func hasPromptCacheBreakpoint(part dto.MediaContent) bool {
	return len(part.PromptCacheBreakpoint) > 0
}

func chatContentPartsToResponses(parts []dto.MediaContent, role string) ([]map[string]any, error) {
	content := make([]map[string]any, 0, len(parts))
	textType := "input_text"
	if role == "assistant" && !slices.ContainsFunc(parts, hasPromptCacheBreakpoint) {
		textType = "output_text"
	}
	for _, part := range parts {
		if (role == "tool" || role == "function") && part.Type != dto.ContentTypeText {
			return nil, fmt.Errorf("cannot preserve prompt_cache_breakpoint with tool content type %q", part.Type)
		}
		converted := make(map[string]any, 3)
		switch part.Type {
		case dto.ContentTypeText:
			converted["type"] = textType
			converted["text"] = part.Text
		case dto.ContentTypeImageURL:
			url, detail := chatImageURL(part.ImageUrl)
			if detail == "" {
				detail = "auto"
			}
			converted["type"] = "input_image"
			converted["image_url"] = url
			converted["detail"] = detail
		case dto.ContentTypeInputAudio:
			converted["type"] = "input_audio"
			converted["input_audio"] = part.InputAudio
		case dto.ContentTypeFile:
			converted["type"] = "input_file"
			file, err := kitutil.Any2Type[map[string]any](part.File)
			if err != nil {
				return nil, err
			}
			for _, key := range []string{"file_id", "file_data", "filename"} {
				if value, ok := file[key]; ok {
					converted[key] = value
				}
			}
		case dto.ContentTypeVideoUrl:
			converted["type"] = "input_video"
			converted["video_url"] = part.VideoUrl
		default:
			converted["type"] = part.Type
		}
		if hasPromptCacheBreakpoint(part) {
			switch part.Type {
			case dto.ContentTypeText, dto.ContentTypeImageURL, dto.ContentTypeFile:
				converted["prompt_cache_breakpoint"] = part.PromptCacheBreakpoint
			default:
				return nil, fmt.Errorf("cannot preserve prompt_cache_breakpoint on Chat content type %q", part.Type)
			}
		}
		content = append(content, converted)
	}
	return content, nil
}
