package relay

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/gemini"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

// GeminiInteractionsHelper relays POST /v1beta/interactions to the selected
// Gemini channel's own /v1beta/interactions. The client body is forwarded as
// is (only the model name follows the channel's model mapping), and the
// interaction's usage is billed with the same prices as generateContent.
func GeminiInteractionsHelper(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	info.InitChannelMeta(c)

	if info.ApiType != constant.APITypeGemini {
		return types.NewErrorWithStatusCode(
			fmt.Errorf("channel type %d does not support the Gemini Interactions API", info.ChannelType),
			types.ErrorCodeInvalidApiType, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}

	request, ok := info.Request.(*dto.GeminiInteractionRequest)
	if !ok {
		return types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected *dto.GeminiInteractionRequest, got %T", info.Request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	request, err := common.DeepCopy(request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	if err := helper.ModelMappedHelper(c, info, request); err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}

	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	body, err := storage.Bytes()
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if info.UpstreamModelName != info.OriginModelName {
		if body, err = sjson.SetBytes(body, "model", info.UpstreamModelName); err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
	}
	info.UpstreamRequestBodySize = int64(len(body))

	adaptor := &gemini.Adaptor{}
	adaptor.Init(info)
	resp, err := channel.DoApiRequest(geminiInteractionsAdaptor{adaptor}, c, info, bytes.NewReader(body))
	if err != nil {
		logger.LogError(c, "Do gemini interactions request failed: "+err.Error())
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")
	if resp.StatusCode != http.StatusOK {
		newAPIError := service.RelayErrorHandler(c.Request.Context(), resp, false)
		service.ResetStatusCode(newAPIError, statusCodeMappingStr)
		return newAPIError
	}

	var usage *dto.Usage
	var apiErr *types.NewAPIError
	if info.IsStream || strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		info.IsStream = true
		usage, apiErr = gemini.InteractionStreamHandler(c, info, resp)
	} else {
		usage, apiErr = gemini.InteractionHandler(c, info, resp)
	}
	if apiErr != nil {
		service.ResetStatusCode(apiErr, statusCodeMappingStr)
		return apiErr
	}

	service.PostTextConsumeQuota(c, info, usage, nil)
	return nil
}

// geminiInteractionsAdaptor keeps the Gemini adaptor's headers (x-goog-api-key,
// header overrides) and transport, and only points the request at the
// channel's Interactions endpoint.
type geminiInteractionsAdaptor struct{ *gemini.Adaptor }

func (a geminiInteractionsAdaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return strings.TrimRight(info.ChannelBaseUrl, "/") + "/v1beta/interactions", nil
}
