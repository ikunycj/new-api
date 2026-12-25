package openai

import (
	"fmt"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/tidwall/gjson"
)

func OpenaiRealtimeHandler(c *gin.Context, info *relaycommon.RelayInfo) (*types.NewAPIError, *dto.RealtimeUsage) {
	if info == nil || info.ClientWs == nil || info.TargetWs == nil {
		return types.NewError(fmt.Errorf("invalid websocket connection"), types.ErrorCodeBadResponse), nil
	}

	info.IsStream = true
	clientConn := info.ClientWs
	targetConn := info.TargetWs

	clientClosed := make(chan struct{})
	targetClosed := make(chan struct{})
	sendChan := make(chan []byte, 100)
	receiveChan := make(chan []byte, 100)
	errChan := make(chan error, 2)

	var session realtimeUsageSession

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in client reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := clientConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from client: %v", err)
					}
					close(clientClosed)
					return
				}

				if err := session.record(c, info, message, true); err != nil {
					errChan <- err
					return
				}

				err = helper.WssString(c, targetConn, string(message))
				if err != nil {
					errChan <- fmt.Errorf("error writing to target: %v", err)
					return
				}

				select {
				case sendChan <- message:
				default:
				}
			}
		}
	})

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in target reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := targetConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from target: %v", err)
					}
					close(targetClosed)
					return
				}
				if err := session.record(c, info, message, false); err != nil {
					errChan <- err
					return
				}

				publicMessage, _ := service.ProjectPublicStreamData(string(message))
				err = helper.WssString(c, clientConn, publicMessage)
				if err != nil {
					errChan <- fmt.Errorf("error writing to client: %v", err)
					return
				}

				select {
				case receiveChan <- message:
				default:
				}
			}
		}
	})

	select {
	case <-clientClosed:
	case <-targetClosed:
	case err := <-errChan:
		//return service.OpenAIErrorWrapper(err, "realtime_error", http.StatusInternalServerError), nil
		logger.LogError(c, "realtime error: "+err.Error())
	case <-c.Done():
	}

	return nil, session.finish(c, info)
}

// Both socket readers and connection teardown can touch the same pending turn.
// Serialize its handoff so a turn is reserved and counted exactly once.
type realtimeUsageSession struct {
	mu              sync.Mutex
	local           dto.RealtimeUsage
	total           dto.RealtimeUsage
	incompleteCache bool
	closed          bool
}

func (s *realtimeUsageSession) record(ctx *gin.Context, info *relaycommon.RelayInfo, message []byte, fromClient bool) error {
	var event dto.RealtimeEvent
	if err := common.Unmarshal(message, &event); err != nil {
		return fmt.Errorf("error unmarshalling message: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("realtime session closed")
	}
	if fromClient {
		if event.Type == dto.RealtimeEventTypeSessionUpdate && event.Session != nil && event.Session.Tools != nil {
			info.RealtimeTools = event.Session.Tools
		}
	} else {
		info.SetFirstResponseTime()
		switch event.Type {
		case dto.RealtimeEventTypeResponseDone:
			if event.Response != nil && event.Response.Usage != nil {
				usage := event.Response.Usage
				// The DTO maps both omitted and explicit zero cached_tokens to 0.
				cached := gjson.GetBytes(message, "response.usage.input_token_details.cached_tokens")
				if cached.Type != gjson.Number || usage.InputTokens <= 0 || usage.InputTokenDetails.CachedTokens < 0 || usage.InputTokenDetails.CachedTokens > usage.InputTokens {
					s.incompleteCache = true
				}
				return s.consume(ctx, info, *usage)
			}
		case dto.RealtimeEventTypeSessionUpdated, dto.RealtimeEventTypeSessionCreated:
			if event.Session != nil {
				info.InputAudioFormat = common.GetStringIfEmpty(event.Session.InputAudioFormat, info.InputAudioFormat)
				info.OutputAudioFormat = common.GetStringIfEmpty(event.Session.OutputAudioFormat, info.OutputAudioFormat)
			}
			return nil
		}
	}

	text, audio, err := service.CountTokenRealtime(info, event, info.UpstreamModelName)
	if err != nil {
		return fmt.Errorf("error counting text token: %w", err)
	}
	logger.LogInfo(ctx, fmt.Sprintf("type: %s, textToken: %d, audioToken: %d", event.Type, text, audio))
	s.local.TotalTokens += text + audio
	if fromClient || event.Type == dto.RealtimeEventTypeResponseDone {
		s.local.InputTokens += text + audio
		s.local.InputTokenDetails.TextTokens += text
		s.local.InputTokenDetails.AudioTokens += audio
		if !fromClient {
			info.IsFirstRequest = false
			s.incompleteCache = true
			return s.consume(ctx, info, s.local)
		}
	} else {
		s.local.OutputTokens += text + audio
		s.local.OutputTokenDetails.TextTokens += text
		s.local.OutputTokenDetails.AudioTokens += audio
	}
	return nil
}

func (s *realtimeUsageSession) consume(ctx *gin.Context, info *relaycommon.RelayInfo, usage dto.RealtimeUsage) error {
	// Even a failed reservation has already contributed to the session total.
	s.local = dto.RealtimeUsage{}
	s.total.TotalTokens += usage.TotalTokens
	s.total.InputTokens += usage.InputTokens
	s.total.OutputTokens += usage.OutputTokens
	s.total.InputTokenDetails.CachedTokens += usage.InputTokenDetails.CachedTokens
	s.total.InputTokenDetails.TextTokens += usage.InputTokenDetails.TextTokens
	s.total.InputTokenDetails.AudioTokens += usage.InputTokenDetails.AudioTokens
	s.total.OutputTokenDetails.TextTokens += usage.OutputTokenDetails.TextTokens
	s.total.OutputTokenDetails.AudioTokens += usage.OutputTokenDetails.AudioTokens
	s.total.CacheWriteTokens += usage.InputTokenDetails.CacheCreationTokensTotal()
	if err := service.PreWssConsumeQuota(ctx, info, &s.total); err != nil {
		return fmt.Errorf("error consume usage: %w", err)
	}
	return nil
}

func (s *realtimeUsageSession) finish(ctx *gin.Context, info *relaycommon.RelayInfo) *dto.RealtimeUsage {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.local.TotalTokens != 0 {
		s.incompleteCache = true
		if err := s.consume(ctx, info, s.local); err != nil {
			logger.LogError(ctx, err.Error())
		}
	}
	s.total.CacheStatsAvailable = !s.incompleteCache && s.total.InputTokens > 0
	return &s.total
}
