package controller

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/observability"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {

	requestId := c.GetString(common.RequestIdKey)
	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
	)
	requestStartedAt := time.Now()
	finalProvider := observability.ProviderOther
	finalChannelID := 0
	finalModel := ""
	finalStream := false
	attemptedUpstream := false
	previousChannelID := 0
	failoverOccurred := false
	defer func() {
		contextErr := c.Request.Context().Err()
		errorClass := observability.ErrorClass(newAPIError, contextErr)
		status := c.Writer.Status()
		if newAPIError != nil {
			status = newAPIError.StatusCode
		}
		if errorClass == observability.ErrorClientCancelled {
			status = 499
			observability.RecordClientCancellation(finalProvider, finalChannelID, cancellationPhase(c, attemptedUpstream))
		}
		observability.RecordRequest(finalProvider, finalChannelID, errorClass, status, time.Since(requestStartedAt))
		event := observability.Event{
			Event:             "request_finished",
			RequestID:         requestId,
			ClientTraceID:     c.GetString(common.ClientTraceIdKey),
			UpstreamRequestID: c.GetString(common.UpstreamRequestIdKey),
			Provider:          finalProvider,
			ChannelID:         finalChannelID,
			Route:             c.FullPath(),
			Model:             finalModel,
			Stream:            finalStream,
			Status:            status,
			ErrorClass:        errorClass,
			DurationMS:        time.Since(requestStartedAt).Milliseconds(),
		}
		if newAPIError != nil {
			event.ErrorCode = string(newAPIError.GetErrorCode())
			event.ErrorSource = string(newAPIError.GetErrorSource())
			event.SourceCode = newAPIError.SourceCode()
		}
		observability.LogEvent(c, event)
	}()
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			helper.WssError(c, ws, newAPIError.ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			if !newAPIError.HasRetryable() {
				newAPIError.SetRetryable(isFailoverEligible(c, newAPIError))
			}
			newAPIError.SetRequestID(requestId)
			newAPIError.SetAttemptCount(len(c.GetStringSlice("use_channel")))
			// The internal classification stays available to authenticated
			// internal callers, whose tooling classifies failures by
			// X-Alltoken-Code. Once the projection is on, a normal caller only
			// gets X-Request-Id: the rest would enumerate the channel pool.
			if internalErrorDetailAllowed(c) {
				c.Header("X-Alltoken-Error-Source", string(newAPIError.GetErrorSource()))
				c.Header("X-Alltoken-Error-Code", newAPIError.SourceCode())
				c.Header("X-Alltoken-Code", fmt.Sprintf("%06d", newAPIError.AlltokenCode()))
				c.Header("X-Alltoken-Error-Ref", newAPIError.ErrorRef())
				c.Header("X-Alltoken-Retryable", fmt.Sprintf("%t", newAPIError.IsRetryable()))
			}
			logger.LogError(c, fmt.Sprintf("relay error: %s", common.LocalLogPreview(newAPIError.Error())))
			writeRelayError(c, relayFormat, ws, newAPIError, requestId)
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		// Map "request body too large" to 413 so clients can handle it correctly
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest)
		}
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}
	finalModel = relayInfo.OriginModelName
	finalStream = relayInfo.IsStream
	if service.IsMockLoadTestRequest(c) {
		// Reject forged markers before token counting or any other expensive
		// request processing. The same check is repeated by the executor after
		// parsing its configuration as defense in depth.
		channelsJSON := strings.TrimSpace(c.GetHeader("X-Alltoken-Mock-Channels"))
		if authErr := service.VerifyMockLoadTestRequest(c, channelsJSON, parseMockFloatHeader(c, "X-Alltoken-Mock-Failure-Rate"), parseMockIntHeader(c, "X-Alltoken-Mock-Failure-Status"), parseMockIntHeader(c, "X-Alltoken-Mock-Latency-Ms")); authErr != nil {
			if apiErr, ok := authErr.(*types.NewAPIError); ok {
				newAPIError = apiErr
			} else {
				newAPIError = types.NewErrorWithStatusCode(authErr, types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
			}
			return
		}
		// The run id was verified against this token's signature, so the
		// caller is our own load-test agent. Mark the request as internal
		// before it can fail, so a failed run still reports the real
		// classification in the response headers.
		c.Set(contextKeyInternalErrorDetail, true)
	}

	needSensitiveCheck := setting.ShouldCheckPromptSensitive()
	needCountToken := constant.CountToken
	// Avoid building huge CombineText (strings.Join) when token counting and sensitive check are both disabled.
	var meta *types.TokenCountMeta
	if needSensitiveCheck || needCountToken {
		meta = request.GetTokenCountMeta()
	} else {
		meta = fastTokenCountMetaForPricing(request)
	}

	if needSensitiveCheck && meta != nil {
		contains, words := service.CheckSensitiveText(meta.CombineText)
		if contains {
			logger.LogWarn(c, fmt.Sprintf("user sensitive words detected: %s", strings.Join(words, ", ")))
			newAPIError = types.NewError(err, types.ErrorCodeSensitiveWordsDetected)
			return
		}
	}

	tokens, err := service.EstimateRequestToken(c, meta, relayInfo)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeCountTokenFailed)
		return
	}

	relayInfo.SetEstimatePromptTokens(tokens)

	// Managed load-test mock requests are handled entirely in-process. This
	// branch intentionally precedes pricing, quota pre-consumption, channel
	// selection, circuit state, and relay handlers; an authorized mock run can
	// therefore never consume a real token/号池 or issue an upstream request.
	if service.IsMockLoadTestRequest(c) {
		newAPIError = executeInternalMockLoadTest(c, relayInfo, relayFormat, tokens)
		return
	}

	priceData, err := helper.ModelPriceHelper(c, relayInfo, tokens, meta)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
		return
	}

	// common.SetContextKey(c, constant.ContextKeyTokenCountMeta, meta)

	if priceData.FreeModel {
		logger.LogInfo(c, fmt.Sprintf("模型 %s 免费，跳过预扣费", relayInfo.OriginModelName))
	} else {
		newAPIError = service.PreConsumeBilling(c, priceData.QuotaToPreConsume, relayInfo)
		if newAPIError != nil {
			return
		}
	}

	defer func() {
		// Only return quota if downstream failed and quota was actually pre-consumed
		if newAPIError != nil {
			newAPIError = service.NormalizeViolationFeeError(newAPIError)
			if relayInfo.Billing != nil {
				relayInfo.Billing.Refund(c)
			}
			service.ChargeViolationFeeIfNeeded(c, relayInfo, newAPIError)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil

	for {
		relayInfo.RetryIndex = retryParam.GetRetry()
		previousGroup := relayInfo.UsingGroup
		channel, channelErr := getChannel(c, relayInfo, retryParam)
		if channelErr != nil {
			logger.LogError(c, channelErr.Error())
			if relayInfo.LastError != nil {
				newAPIError = relayInfo.LastError
			} else {
				newAPIError = channelErr
			}
			break
		}
		// The distributor seeds the first channel on the Gin context. Initialize
		// dynamic metadata before local routing guards so a rejected first
		// candidate does not get selected repeatedly on the next loop.
		relayInfo.InitChannelMeta(c)
		policy := retryParam.RuntimePolicy()
		route := c.FullPath()
		if !service.ChannelCircuitAllows(channel.Id, route, policy) {
			retryParam.ExcludeChannel(channel.Id)
			if retryParam.HasNextRetry() && retryParam.AdvanceRetry() {
				continue
			}
			newAPIError = types.NewErrorWithStatusCode(errors.New("all candidate channel circuits are open"), types.ErrorCodeUpstreamExhausted, http.StatusServiceUnavailable)
			newAPIError.SetChannelLocation(channel.Id, channel.Name)
			break
		}
		provider := observability.ProviderFromBaseURL(relayInfo.ChannelBaseUrl)
		finalProvider = provider
		finalChannelID = channel.Id
		if previousChannelID > 0 && previousChannelID != channel.Id {
			observability.RecordChannelSwitch(previousChannelID, channel.Id, policy.Mode)
			failoverOccurred = true
		}
		previousChannelID = channel.Id
		if previousGroup != relayInfo.UsingGroup {
			if billingErr := reserveRelayGroupBilling(c, relayInfo, tokens, meta); billingErr != nil {
				newAPIError = billingErr
				break
			}
		}
		profitGuard := retryParam.EvaluateProfitGuard(channel.Id, relayInfo.PriceData)
		service.RecordProfitGuardDecision(c, profitGuard)
		observability.RecordProfitGuardDecision(profitGuard.Mode, profitGuard.Decision)
		if profitGuard.Decision == "warn" {
			logger.LogWarn(c, fmt.Sprintf(
				"profit guard warning: channel=%d projected_margin=%.2f minimum_margin=%.2f",
				channel.Id, profitGuard.ProjectedProfitMargin, profitGuard.MinimumProfitMargin,
			))
		}
		if profitGuard.Decision == "block" {
			newAPIError = types.NewErrorWithStatusCode(
				fmt.Errorf("upstream attempt blocked by profit margin protection"),
				types.ErrorCodeUpstreamExhausted,
				http.StatusServiceUnavailable,
				types.ErrOptionWithSkipRetry(),
			)
			newAPIError.SetChannelLocation(channel.Id, channel.Name)
			break
		}

		addUsedChannel(c, channel.Id, relayInfo.UsingGroup)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		attemptStartedAt := time.Now()
		finishInFlight := observability.IncInFlight(provider, channel.Id)
		attemptedUpstream = true
		retryParam.MarkChannelAttempted(channel.Id)
		func() {
			defer finishInFlight()
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				newAPIError = relay.WssHelper(c, relayInfo)
			case types.RelayFormatClaude:
				newAPIError = relay.ClaudeHelper(c, relayInfo)
			case types.RelayFormatGemini:
				newAPIError = geminiRelayHandler(c, relayInfo)
			case types.RelayFormatGeminiInteractions:
				newAPIError = relay.GeminiInteractionsHelper(c, relayInfo)
			default:
				newAPIError = relayHandler(c, relayInfo)
			}
		}()
		attemptDuration := time.Since(attemptStartedAt)
		if newAPIError != nil && relayInfo.ClaudeConvertInfo != nil {
			service.RecordFailedAttemptUsage(c, relayInfo, relayInfo.UsingGroup, channel.Id, relayInfo.ClaudeConvertInfo.Usage)
		}

		contextErr := c.Request.Context().Err()
		attemptClass := observability.ErrorClass(newAPIError, contextErr)
		upstreamStatus := http.StatusOK
		if newAPIError != nil {
			newAPIError = service.NormalizeViolationFeeError(newAPIError)
			newAPIError.EnsureErrorSource(types.ResolveErrorSource(relayInfo.ChannelSetting.ErrorSource, relayInfo.ChannelBaseUrl))
			newAPIError.SetChannelLocation(channel.Id, channel.Name)
			if mapping, ok := model.MatchUpstreamErrorMapping(channel.Id, channel.Type, string(newAPIError.GetErrorCode()), newAPIError.StatusCode); ok {
				newAPIError.SetClassification(
					mapping.AlltokenCode,
					mapping.Category,
					mapping.FailureScope,
					mapping.Action,
					mapping.Retryable,
				)
			}
			newAPIError.SetErrorAction(retryParam.RetryAction(
				newAPIError.ErrorCategory(),
				newAPIError.StatusCode,
				newAPIError.ErrorAction(),
			))
			observability.RecordErrorEvent("upstream_attempt", newAPIError)
			observability.RecordChannelRequest(channel.Id, "error")
			if newAPIError.FailureScope() == "channel" || newAPIError.FailureScope() == "provider" {
				retryParam.HandleChannelFailure(channel.Id, newAPIError.ErrorAction())
				service.RecordChannelCircuitFailure(channel.Id, route, policy)
				service.RecordChannelHealthSample(service.ChannelHealthSample{
					ChannelID: channel.Id,
					Route:     route,
					ModelName: relayInfo.OriginModelName,
					Success:   false,
					Latency:   attemptDuration,
				})
			}
			attemptClass = observability.ErrorClass(newAPIError, contextErr)
			upstreamStatus = newAPIError.StatusCode
		}
		if attemptClass == observability.ErrorClientCancelled {
			upstreamStatus = 499
		}

		willRetry := false
		if newAPIError != nil {
			relayInfo.LastError = newAPIError
			newAPIError.SetRetryable(isFailoverEligible(c, newAPIError))
			processChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError)
			if !relayRetryCommitted(c, relayInfo) && shouldRetry(c, newAPIError, boolToRetryCount(retryParam.HasNextRetry())) {
				willRetry = retryParam.AdvanceRetry()
			}
		}

		observability.RecordAttempt(provider, channel.Id, attemptClass, upstreamStatus, attemptDuration)
		observability.LogEvent(c, observability.Event{
			Event:             "relay_attempt_finished",
			RequestID:         requestId,
			ClientTraceID:     c.GetString(common.ClientTraceIdKey),
			UpstreamRequestID: c.GetString(common.UpstreamRequestIdKey),
			Provider:          provider,
			ChannelID:         channel.Id,
			RetryIndex:        relayInfo.RetryIndex,
			Route:             c.FullPath(),
			Model:             relayInfo.OriginModelName,
			Stream:            relayInfo.IsStream,
			UpstreamStatus:    upstreamStatus,
			ErrorClass:        attemptClass,
			ErrorSource:       errorSource(newAPIError),
			SourceCode:        sourceCode(newAPIError),
			AttemptDurationMS: attemptDuration.Milliseconds(),
			Retried:           willRetry,
			AlltokenCode:      errorAlltokenCode(newAPIError),
			ErrorRef:          errorRef(newAPIError),
			Category:          errorCategory(newAPIError),
			ChannelName:       channel.Name,
			BillingGroup:      relayInfo.UsingGroup,
			FailureScope:      errorFailureScope(newAPIError),
			Action:            errorAction(newAPIError),
			FailoverMode:      policy.Mode,
		})

		if newAPIError == nil {
			service.RecordChannelCircuitSuccess(channel.Id, route)
			service.RecordChannelHealthSample(service.ChannelHealthSample{
				ChannelID: channel.Id,
				Route:     route,
				ModelName: relayInfo.OriginModelName,
				Success:   true,
				Latency:   attemptDuration,
			})
			observability.RecordChannelRequest(channel.Id, "success")
			if failoverOccurred {
				observability.RecordFailoverDuration("success", policy.Mode, time.Since(requestStartedAt))
			}
			relayInfo.LastError = nil
			return
		}
		if !willRetry {
			break
		}
		observability.RecordRetry(provider, channel.Id, attemptClass)
		observability.LogEvent(c, observability.Event{
			Event:       "relay_retry",
			RequestID:   requestId,
			Provider:    provider,
			ChannelID:   channel.Id,
			RetryIndex:  relayInfo.RetryIndex,
			Model:       relayInfo.OriginModelName,
			ErrorClass:  attemptClass,
			ErrorCode:   string(newAPIError.GetErrorCode()),
			ErrorSource: errorSource(newAPIError),
			SourceCode:  sourceCode(newAPIError),
			Retried:     true,
		})
	}

	useChannel := c.GetStringSlice("use_channel")
	if newAPIError != nil && attemptedUpstream && isFailoverEligible(c, newAPIError) && !relayRetryCommitted(c, relayInfo) {
		newAPIError = types.NewUpstreamExhaustedError(newAPIError, len(useChannel))
		relayInfo.LastError = newAPIError
	}
	if newAPIError != nil {
		observability.RecordErrorEvent("final_response", newAPIError)
		if failoverOccurred || attemptedUpstream {
			observability.RecordFailoverDuration("exhausted", retryParam.RuntimePolicy().Mode, time.Since(requestStartedAt))
		}
	}
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
	if newAPIError != nil {
		gopool.Go(func() {
			perfmetrics.RecordRelaySample(relayInfo, false, 0)
		})
	}
}

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol TODO add other protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

func addUsedChannel(c *gin.Context, channelId int, group string) {
	useChannel := c.GetStringSlice("use_channel")
	useChannel = append(useChannel, fmt.Sprintf("%d", channelId))
	c.Set("use_channel", useChannel)
	useGroups := c.GetStringSlice("use_channel_groups")
	useGroups = append(useGroups, group)
	c.Set("use_channel_groups", useGroups)
}

func fastTokenCountMetaForPricing(request dto.Request) *types.TokenCountMeta {
	if request == nil {
		return &types.TokenCountMeta{}
	}
	meta := &types.TokenCountMeta{
		TokenType: types.TokenTypeTokenizer,
	}
	switch r := request.(type) {
	case *dto.GeneralOpenAIRequest:
		maxCompletionTokens := lo.FromPtrOr(r.MaxCompletionTokens, uint(0))
		maxTokens := lo.FromPtrOr(r.MaxTokens, uint(0))
		if maxCompletionTokens > maxTokens {
			meta.MaxTokens = int(maxCompletionTokens)
		} else {
			meta.MaxTokens = int(maxTokens)
		}
	case *dto.OpenAIResponsesRequest:
		meta.MaxTokens = int(lo.FromPtrOr(r.MaxOutputTokens, uint(0)))
	case *dto.ClaudeRequest:
		meta.MaxTokens = int(lo.FromPtr(r.MaxTokens))
	case *dto.ImageRequest:
		// Pricing for image requests depends on ImagePriceRatio; safe to compute even when CountToken is disabled.
		return r.GetTokenCountMeta()
	default:
		// Best-effort: leave CombineText empty to avoid large allocations.
	}
	return meta
}

func boolToRetryCount(canRetry bool) int {
	if canRetry {
		return 1
	}
	return 0
}

func errorSource(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return string(err.GetErrorSource())
}

func sourceCode(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return err.SourceCode()
}

func errorAlltokenCode(err *types.NewAPIError) int {
	if err == nil {
		return 0
	}
	return err.AlltokenCode()
}

func errorRef(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return err.ErrorRef()
}

func errorCategory(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return err.ErrorCategory()
}

func errorFailureScope(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return err.FailureScope()
}

func errorAction(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	return err.ErrorAction()
}

// isFailoverEligible answers whether a different upstream candidate could
// plausibly handle the request. It deliberately ignores retry budget; callers
// use RetryParam to decide whether another candidate exists.
func isFailoverEligible(c *gin.Context, err *types.NewAPIError) bool {
	if err == nil || service.ShouldSkipRetryAfterChannelAffinityFailure(c) || types.IsSkipRetryError(err) {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if action := err.ErrorAction(); action == "none" || action == "abort" || action == "manual" {
		return false
	}
	if err.HasRetryable() {
		return err.IsRetryable()
	}
	if types.IsChannelError(err) {
		return true
	}
	if err.StatusCode >= 200 && err.StatusCode < 300 {
		return false
	}
	source := err.GetErrorSource()
	return source == types.ErrorSourceOpenAI || source == types.ErrorSourceIkun || operation_setting.ShouldRetryByStatusCode(err.StatusCode)
}

// reserveRelayGroupBilling refreshes pricing after an ordered candidate
// transition and reserves the higher target before any bytes are sent to the
// new provider. A free first candidate can therefore create its BillingSession
// only when the paid fallback is actually selected.
func reserveRelayGroupBilling(c *gin.Context, info *relaycommon.RelayInfo, promptTokens int, meta *types.TokenCountMeta) *types.NewAPIError {
	var priceData types.PriceData
	var err error
	billingRate := info.PriceData.BillingUSDToCNYRate
	if billingRate > 0 && !math.IsNaN(billingRate) && !math.IsInf(billingRate, 0) {
		priceData, err = helper.ModelPriceHelperWithBillingRate(c, info, promptTokens, meta, billingRate)
	} else {
		priceData, err = helper.ModelPriceHelper(c, info, promptTokens, meta)
	}
	if err != nil {
		return types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
	}
	if priceData.FreeModel {
		return nil
	}
	if info.Billing == nil {
		return service.PreConsumeBilling(c, priceData.QuotaToPreConsume, info)
	}
	if err := info.Billing.Reserve(priceData.QuotaToPreConsume); err != nil {
		var apiErr *types.NewAPIError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
	return nil
}

func cancellationPhase(c *gin.Context, attemptedUpstream bool) string {
	if c != nil && c.Writer != nil && c.Writer.Size() > 0 {
		return "response"
	}
	if attemptedUpstream {
		return "upstream"
	}
	return "before_upstream"
}

// Once streaming output is visible to the client, replaying the request against
// another provider would splice two upstream responses into one stream. Client
// cancellation is terminal even if no bytes were written.
func relayRetryCommitted(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if c != nil && c.Request != nil && c.Request.Context().Err() != nil {
		return true
	}
	if info == nil || !info.IsStream {
		return false
	}
	if c != nil && c.Writer != nil && c.Writer.Size() > 0 {
		return true
	}
	return info.ClientWs != nil && info.HasSendResponse()
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	if info.ChannelMeta == nil {
		autoBan := c.GetBool("auto_ban")
		autoBanInt := 1
		if !autoBan {
			autoBanInt = 0
		}
		return &model.Channel{
			Id:      c.GetInt("channel_id"),
			Type:    c.GetInt("channel_type"),
			Name:    c.GetString("channel_name"),
			AutoBan: &autoBanInt,
		}, nil
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannel(retryParam)

	if err != nil {
		return nil, types.NewError(fmt.Errorf("获取分组 %s 下模型 %s 的可用渠道失败（retry）: %s", selectGroup, info.OriginModelName, err.Error()), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		return nil, types.NewError(fmt.Errorf("分组 %s 下模型 %s 的可用渠道不存在（retry）", selectGroup, info.OriginModelName), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName)
	if newAPIError != nil {
		return nil, newAPIError
	}
	// CacheGetRandomSatisfiedChannel records the concrete auto candidate on the
	// request context. Keep RelayInfo in sync before the retry loop compares
	// groups and refreshes billing for a more expensive fallback.
	helper.HandleGroupRatio(c, info)
	return channel, nil
}

func shouldRetry(c *gin.Context, openaiErr *types.NewAPIError, retryTimes int) bool {
	if openaiErr == nil {
		return false
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if scope := openaiErr.FailureScope(); scope == "channel" || scope == "provider" {
		switch openaiErr.ErrorAction() {
		case "none", "retry_later", "abort", "manual":
			return false
		case "retry_channel", "switch_channel":
			return retryTimes > 0
		default:
			return retryTimes > 0
		}
	}
	if types.IsSkipRetryError(openaiErr) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	if openaiErr.HasRetryable() {
		return openaiErr.IsRetryable()
	}
	if source := openaiErr.GetErrorSource(); source == types.ErrorSourceOpenAI || source == types.ErrorSourceIkun {
		return openaiErr.StatusCode < 200 || openaiErr.StatusCode >= 300
	}
	code := openaiErr.StatusCode
	if code >= 200 && code < 300 {
		return false
	}
	if code < 100 || code > 599 {
		return true
	}
	if operation_setting.IsAlwaysSkipRetryCode(openaiErr.GetErrorCode()) {
		return false
	}
	return operation_setting.ShouldRetryByStatusCode(code)
}

func processChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError) {
	logger.LogError(c, fmt.Sprintf("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.Error())))
	// 不要使用context获取渠道信息，异步处理时可能会出现渠道信息不一致的情况
	// do not use context to get channel info, there may be inconsistent channel info when processing asynchronously
	channel, _ := model.GetChannelById(channelError.ChannelId, true)
	if service.ShouldDisableChannelForChannel(err, channel) && channelError.AutoBan {
		gopool.Go(func() {
			service.DisableChannel(channelError, err.ErrorWithStatusCode())
		})
	}

	if constant.ErrorLogEnabled && types.IsRecordErrorLog(err) {
		// 保存错误日志到mysql中
		userId := c.GetInt("id")
		tokenName := c.GetString("token_name")
		modelName := c.GetString("original_model")
		tokenId := c.GetInt("token_id")
		userGroup := c.GetString("group")
		channelId := c.GetInt("channel_id")
		other := make(map[string]interface{})
		if c.Request != nil && c.Request.URL != nil {
			other["request_path"] = c.Request.URL.Path
		}
		other["error_type"] = err.GetErrorType()
		other["error_code"] = err.GetErrorCode()
		other["error_source"] = err.GetErrorSource()
		other["source_code"] = err.SourceCode()
		other["retryable"] = err.IsRetryable()
		other["status_code"] = err.StatusCode
		other["channel_id"] = channelId
		other["channel_name"] = c.GetString("channel_name")
		other["channel_type"] = c.GetInt("channel_type")
		adminInfo := make(map[string]interface{})
		adminInfo["use_channel"] = c.GetStringSlice("use_channel")
		isMultiKey := common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey)
		if isMultiKey {
			adminInfo["is_multi_key"] = true
			adminInfo["multi_key_index"] = common.GetContextKeyInt(c, constant.ContextKeyChannelMultiKeyIndex)
		}
		service.AppendChannelAffinityAdminInfo(c, adminInfo)
		other["admin_info"] = adminInfo
		startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
		if startTime.IsZero() {
			startTime = time.Now()
		}
		useTimeSeconds := int(time.Since(startTime).Seconds())
		model.RecordErrorLog(c, userId, channelId, modelName, tokenName, err.MaskSensitiveErrorWithStatusCode(), tokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), userGroup, other)
	}

}

func RelayMidjourney(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", err.Error()),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *dto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relay.RelayMidjourneySubmit(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		statusCode := http.StatusBadRequest
		if mjErr.Code == 30 {
			mjErr.Result = "当前分组负载已饱和，请稍后再试，或升级账户以提升服务质量。"
			statusCode = http.StatusTooManyRequests
		}
		c.JSON(statusCode, gin.H{
			"description": fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result),
			"type":        "upstream_error",
			"code":        mjErr.Code,
		})
		channelId := c.GetInt("channel_id")
		logger.LogError(c, fmt.Sprintf("relay error (channel #%d, status code %d): %s", channelId, statusCode, fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)))
	}
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &dto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

func RelayTask(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &dto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskError(c, taskErr)
		return
	}

	var result *relay.TaskSubmitResult
	var taskErr *dto.TaskError
	defer func() {
		if taskErr != nil && relayInfo.Billing != nil {
			relayInfo.Billing.Refund(c)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}
	lockedChannel, hasLockedChannel := relayInfo.LockedChannel.(*model.Channel)
	hasLockedChannel = hasLockedChannel && lockedChannel != nil

	for {
		var channel *model.Channel

		if hasLockedChannel {
			channel = lockedChannel
			if retryParam.GetRetry() > 0 {
				if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
					taskErr = service.TaskErrorWrapperLocal(setupErr.Err, "setup_locked_channel_failed", http.StatusInternalServerError)
					break
				}
			}
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				logger.LogError(c, channelErr.Error())
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", http.StatusInternalServerError)
				break
			}
		}

		addUsedChannel(c, channel.Id, relayInfo.UsingGroup)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		retryParam.MarkAttempted()
		result, taskErr = relay.RelayTaskSubmit(c, relayInfo)
		if taskErr == nil {
			break
		}

		if !taskErr.LocalError {
			processChannelError(c,
				*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()),
				types.NewOpenAIError(taskErr.Error, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode))
		}

		hasNextRetry := retryParam.HasNextRetry()
		if hasLockedChannel {
			hasNextRetry = retryParam.GetRetry() < common.RetryTimes
		}
		if !shouldRetryTaskRelay(c, channel.Id, taskErr, boolToRetryCount(hasNextRetry)) {
			break
		}
		if hasLockedChannel {
			retryParam.IncreaseRetry()
		} else if !retryParam.AdvanceRetry() {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	// ── 成功：结算 + 日志 + 插入任务 ──
	if taskErr == nil {
		if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
			common.SysError("settle task billing error: " + settleErr.Error())
		}
		service.LogTaskConsumption(c, relayInfo)

		task := model.InitTask(result.Platform, relayInfo)
		task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
		task.PrivateData.BillingSource = relayInfo.BillingSource
		task.PrivateData.SubscriptionId = relayInfo.SubscriptionId
		task.PrivateData.TokenId = relayInfo.TokenId
		task.PrivateData.NodeName = common.NodeName
		task.PrivateData.BillingContext = &model.TaskBillingContext{
			ModelPrice:          relayInfo.PriceData.ModelPrice,
			GroupRatio:          relayInfo.PriceData.GroupRatioInfo.GroupRatio,
			ModelRatio:          relayInfo.PriceData.ModelRatio,
			BillingUSDToCNYRate: relayInfo.PriceData.EffectiveBillingUSDToCNYRate(),
			OtherRatios:         relayInfo.PriceData.OtherRatios(),
			OriginModelName:     relayInfo.OriginModelName,
			PerCallBilling:      common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		}
		task.Quota = result.Quota
		task.Data = result.TaskData
		task.Action = relayInfo.Action
		if insertErr := task.Insert(); insertErr != nil {
			common.SysError("insert task error: " + insertErr.Error())
		}
	}

	if taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

// respondTaskError 统一输出 Task 错误响应（含 429 限流提示改写）
func respondTaskError(c *gin.Context, taskErr *dto.TaskError) {
	if taskErr.StatusCode == http.StatusTooManyRequests {
		taskErr.Message = "当前分组上游负载已饱和，请稍后再试"
	}
	c.JSON(taskErr.StatusCode, taskErr)
}

func shouldRetryTaskRelay(c *gin.Context, channelId int, taskErr *dto.TaskError, retryTimes int) bool {
	if taskErr == nil {
		return false
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if taskErr.StatusCode == http.StatusTooManyRequests {
		return true
	}
	if taskErr.StatusCode == 307 {
		return true
	}
	if taskErr.StatusCode/100 == 5 {
		// 超时不重试
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			return false
		}
		return true
	}
	if taskErr.StatusCode == http.StatusBadRequest {
		return false
	}
	if taskErr.StatusCode == 408 {
		// azure处理超时不重试
		return false
	}
	if taskErr.LocalError {
		return false
	}
	if taskErr.StatusCode/100 == 2 {
		return false
	}
	return true
}
