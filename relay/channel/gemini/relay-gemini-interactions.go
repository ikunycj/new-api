package gemini

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// InteractionHandler relays a non-streaming Interactions API response as is
// and returns its usage for billing.
func InteractionHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	logger.LogDebug(c, "Gemini interactions response body: %s", responseBody)
	if !gjson.ValidBytes(responseBody) {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid interactions response body"), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	interaction := gjson.ParseBytes(responseBody)
	usage := interactionUsage(c, info, interaction.Get("usage"), interactionOutputText(interaction))

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

// InteractionStreamHandler relays Interactions API SSE events and takes the
// final cumulative usage from them. Every event carries its type in
// "event_type"; it is re-emitted as the SSE "event:" line.
func InteractionStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	helper.SetEventStreamHeaders(c)

	var usageResult gjson.Result
	responseText := strings.Builder{}
	// Usage in the stream is cumulative; keep the latest one that has tokens so
	// an early zero snapshot (interaction.created) never wins.
	keepUsage := func(candidate gjson.Result) {
		if candidate.IsObject() && (candidate.Get("total_tokens").Int() > 0 ||
			candidate.Get("total_input_tokens").Int() > 0 || candidate.Get("total_output_tokens").Int() > 0) {
			usageResult = candidate
		}
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if !gjson.Valid(data) {
			sr.Stop(fmt.Errorf("invalid interactions stream event"))
			return
		}
		event := gjson.Parse(data)
		eventType := event.Get("event_type").Str

		switch eventType {
		case "step.delta":
			if delta := event.Get("delta"); delta.Get("type").Str == "text" {
				responseText.WriteString(delta.Get("text").Str)
			}
			keepUsage(event.Get("metadata.total_usage"))
		case "step.stop", "interaction.status_update":
			keepUsage(event.Get("usage"))
		case "interaction.created", "interaction.completed":
			keepUsage(event.Get("interaction.usage"))
		}

		if eventType != "" {
			c.Render(-1, common.CustomEvent{Data: "event: " + eventType + "\n"})
		}
		if err := helper.StringData(c, data); err != nil {
			logger.LogError(c, "failed to write interactions stream data: "+err.Error())
			sr.Stop(err)
			return
		}
		info.SendResponseCount++
	})

	return interactionUsage(c, info, usageResult, responseText.String()), nil
}

// interactionUsage converts the upstream usage object into billing usage with
// generateContent's semantics. Without usable upstream numbers (for example a
// client abort before interaction.completed) it estimates from the text seen,
// the same fallback the generateContent path uses.
func interactionUsage(c *gin.Context, info *relaycommon.RelayInfo, usageResult gjson.Result, responseText string) *dto.Usage {
	if usageResult.IsObject() {
		var interactionUsage dto.GeminiInteractionUsage
		if err := common.UnmarshalJsonStr(usageResult.Raw, &interactionUsage); err == nil {
			metadata := interactionUsage.ToGeminiUsageMetadata()
			if dto.HasGeminiUsageMetadataTokens(metadata) {
				usage := buildUsageFromGeminiMetadata(metadata, info.GetEstimatePromptTokens())
				patchGeminiZeroCompletionUsage(c, info, &usage, responseText, 0)
				return &usage
			}
		}
	}
	usage := service.ResponseText2Usage(c, responseText, info.UpstreamModelName, info.GetEstimatePromptTokens())
	return attachEstimatedGeminiBillingUsage(usage)
}

// interactionOutputText collects the model's text from a non-streamed
// Interaction ("steps" in the current API, "outputs" in early previews); it is
// only used to estimate output tokens when usage is missing.
func interactionOutputText(interaction gjson.Result) string {
	var text strings.Builder
	for _, field := range []string{"steps", "outputs"} {
		for _, item := range interaction.Get(field).Array() {
			if item.Get("type").Str == "text" {
				text.WriteString(item.Get("text").Str)
			}
			for _, content := range item.Get("content").Array() {
				if content.Get("type").Str == "text" {
					text.WriteString(content.Get("text").Str)
				}
			}
		}
	}
	return text.String()
}
