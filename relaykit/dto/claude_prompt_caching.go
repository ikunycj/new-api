package dto

import (
	"errors"

	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const claudeDefaultCacheControl = `{"type":"ephemeral"}`

// EnsurePromptCaching enables automatic prompt caching unless the request
// already configures a top-level control or an explicit caching breakpoint.
func (r *ClaudeRequest) EnsurePromptCaching() {
	if len(r.CacheControl) > 0 && kitutil.GetJsonType(r.CacheControl) != "null" {
		return
	}
	if hasClaudeCacheBreakpoint(r.Tools) || hasClaudeCacheBreakpoint(r.System) {
		return
	}
	for _, message := range r.Messages {
		if hasClaudeCacheBreakpoint(message.Content) {
			return
		}
	}
	r.CacheControl = []byte(claudeDefaultCacheControl)
}

// EnsureClaudePromptCaching applies the same Messages caching policy to the
// final JSON body, retaining extension fields in requests sent as raw bytes.
func EnsureClaudePromptCaching(body []byte) ([]byte, error) {
	if kitutil.GetJsonType(body) != "object" || !gjson.ValidBytes(body) {
		return nil, errors.New("Claude Messages request must be a JSON object")
	}
	if gjson.GetBytes(body, "cache_control").Type != gjson.Null {
		return body, nil
	}
	if hasClaudeCacheBreakpointJSON(gjson.GetBytes(body, "tools")) || hasClaudeCacheBreakpointJSON(gjson.GetBytes(body, "system")) {
		return body, nil
	}
	for _, message := range gjson.GetBytes(body, "messages").Array() {
		if hasClaudeCacheBreakpointJSON(message.Get("content")) {
			return body, nil
		}
	}
	return sjson.SetRawBytes(body, "cache_control", []byte(claudeDefaultCacheControl))
}

func hasClaudeCacheBreakpoint(blocks any) bool {
	switch blocks := blocks.(type) {
	case nil, string:
		return false
	case []ClaudeMediaMessage:
		for _, block := range blocks {
			if len(block.CacheControl) > 0 && isClaudeCacheBreakpoint(gjson.ParseBytes(block.CacheControl)) {
				return true
			}
		}
		return false
	default:
		raw, err := kitutil.Marshal(blocks)
		return err == nil && hasClaudeCacheBreakpointJSON(gjson.ParseBytes(raw))
	}
}

func hasClaudeCacheBreakpointJSON(blocks gjson.Result) bool {
	if !blocks.IsArray() {
		return false
	}
	for _, block := range blocks.Array() {
		if isClaudeCacheBreakpoint(block.Get("cache_control")) {
			return true
		}
	}
	return false
}

func isClaudeCacheBreakpoint(control gjson.Result) bool {
	if !control.IsObject() || control.Get("type").String() != "ephemeral" {
		return false
	}
	ttl := control.Get("ttl")
	return ttl.Type == gjson.Null || ttl.String() == "5m" || ttl.String() == "1h"
}
