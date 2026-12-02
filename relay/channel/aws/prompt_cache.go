package aws

import (
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// applyClaudePromptCaching maps automatic cache control to a Bedrock Runtime
// breakpoint, retaining any breakpoint placement the caller already supplied.
func applyClaudePromptCaching(body []byte, modelID string) ([]byte, error) {
	model := modelID
	if _, name, ok := strings.Cut(modelID, "anthropic."); ok {
		model = name
	}
	switch {
	case strings.HasPrefix(model, "claude-3-sonnet-"),
		strings.HasPrefix(model, "claude-3-opus-"),
		strings.HasPrefix(model, "claude-3-haiku-"),
		strings.HasPrefix(model, "claude-3-5-sonnet-20240620"):
		return sjson.DeleteBytes(body, "cache_control")
	}

	request := gjson.ParseBytes(body)
	control := request.Get("cache_control")
	if control.Exists() {
		var err error
		body, err = sjson.DeleteBytes(body, "cache_control")
		if err != nil {
			return nil, err
		}
	}

	cacheControl := `{"type":"ephemeral"}`
	if control.Get("type").String() == "ephemeral" {
		ttl := control.Get("ttl").String()
		// These models support only the default five-minute TTL. Bedrock can
		// reject the request if they get an explicit ttl field.
		fiveMinutesOnly := strings.HasPrefix(model, "claude-3-5-") ||
			strings.HasPrefix(model, "claude-3-7-") || strings.HasPrefix(model, "claude-sonnet-4-20250514") ||
			strings.HasPrefix(model, "claude-opus-4-20250514")
		if !fiveMinutesOnly && (ttl == "1h" || ttl == "5m") {
			cacheControl = control.Raw
		}
	}

	var candidate string
	var text string
	chooseBlock := func(path string, block gjson.Result, tool bool) (explicit bool) {
		if control := block.Get("cache_control"); control.IsObject() {
			return true
		}
		if candidate != "" || !block.IsObject() {
			return false
		}
		blockType := block.Get("type").String()
		if tool {
			if block.Get("name").String() != "" && !block.Get("defer_loading").Bool() {
				candidate = path
			}
			return false
		}
		switch blockType {
		case "text":
			if block.Get("text").String() != "" {
				candidate = path
			}
		case "image", "document", "tool_use", "tool_result":
			candidate = path
		}
		return false
	}

	messages := request.Get("messages").Array()
	for i := len(messages) - 1; i >= 0; i-- {
		content := messages[i].Get("content")
		path := "messages." + strconv.Itoa(i) + ".content"
		if content.Type == gjson.String {
			if candidate == "" && content.String() != "" {
				candidate, text = path, content.Raw
			}
			continue
		}
		blocks := content.Array()
		for j := len(blocks) - 1; j >= 0; j-- {
			if chooseBlock(path+"."+strconv.Itoa(j), blocks[j], false) {
				return body, nil
			}
		}
	}
	system := request.Get("system")
	if system.Type == gjson.String {
		if candidate == "" && system.String() != "" {
			candidate, text = "system", system.Raw
		}
	} else {
		blocks := system.Array()
		for i := len(blocks) - 1; i >= 0; i-- {
			if chooseBlock("system."+strconv.Itoa(i), blocks[i], false) {
				return body, nil
			}
		}
	}
	tools := request.Get("tools").Array()
	for i := len(tools) - 1; i >= 0; i-- {
		if chooseBlock("tools."+strconv.Itoa(i), tools[i], true) {
			return body, nil
		}
	}
	if candidate == "" {
		return body, nil
	}
	if text != "" {
		return sjson.SetRawBytes(body, candidate, []byte(`[{"type":"text","text":`+text+`,"cache_control":`+cacheControl+`}]`))
	}
	return sjson.SetRawBytes(body, candidate+".cache_control", []byte(cacheControl))
}
