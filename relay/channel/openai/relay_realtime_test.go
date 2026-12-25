package openai

import (
	"errors"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	realtimeCached  = `{"type":"response.done","response":{"usage":{"total_tokens":110,"input_tokens":100,"output_tokens":10,"input_token_details":{"text_tokens":100,"cached_tokens":25,"cache_write_tokens":7,"cached_creation_tokens":7},"output_token_details":{"text_tokens":10}}}}`
	realtimeZero    = `{"type":"response.done","response":{"usage":{"total_tokens":10,"input_tokens":10,"input_token_details":{"text_tokens":10,"cached_tokens":0}}}}`
	realtimeMissing = `{"type":"response.done","response":{"usage":{"total_tokens":10,"input_tokens":10,"input_token_details":{"text_tokens":10}}}}`
	realtimeLocal   = `{"type":"response.audio_transcript.delta","delta":"Welcome to the test"}`
)

func TestRealtimeSessionCacheCoverage(t *testing.T) {
	for _, test := range []struct {
		name               string
		messages           []string
		available          bool
		input, read, write int
	}{
		{"explicit zero", []string{realtimeZero}, true, 10, 0, 0},
		{"complete upstream turns", []string{realtimeCached, realtimeZero}, true, 110, 25, 7},
		{"missing before reported", []string{realtimeMissing, realtimeCached}, false, 110, 25, 7},
		{"missing after reported", []string{realtimeCached, realtimeMissing}, false, 110, 25, 7},
		{"local turn", []string{realtimeLocal, `{"type":"response.done","response":{}}`, realtimeCached}, false, 100, 25, 7},
		{"unfinished local tail", []string{realtimeCached, realtimeLocal}, false, 100, 25, 7},
		{"replaced local estimate", []string{realtimeLocal, realtimeCached}, true, 100, 25, 7},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest("GET", "/v1/realtime", nil)
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}, PriceData: types.PriceData{UsePrice: true}}
			var session realtimeUsageSession
			for _, message := range test.messages {
				require.NoError(t, session.record(ctx, info, []byte(message), false))
			}
			usage := session.finish(ctx, info)
			assert.Equal(t, test.available, usage.CacheStatsAvailable)
			assert.Equal(t, test.input, usage.InputTokens)
			assert.Equal(t, test.read, usage.InputTokenDetails.CachedTokens)
			assert.Equal(t, test.write, usage.CacheWriteTokens)
			// Analytics-only cache writes must not enter tiered token calculations.
			assert.Zero(t, usage.InputTokenDetails.CacheCreationTokensTotal())
		})
	}
}

type failedRealtimeReservation struct {
	started chan int
	release chan struct{}
}

func (b *failedRealtimeReservation) Settle(int) error         { return nil }
func (b *failedRealtimeReservation) Refund(*gin.Context)      {}
func (b *failedRealtimeReservation) NeedsRefund() bool        { return false }
func (b *failedRealtimeReservation) GetPreConsumedQuota() int { return 0 }
func (b *failedRealtimeReservation) Reserve(quota int) error {
	b.started <- quota
	<-b.release
	return errors.New("reservation rejected")
}

func TestRealtimeSessionFailedReservationDuringCloseCountedOnce(t *testing.T) {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("GET", "/v1/realtime", nil)
	billing := &failedRealtimeReservation{started: make(chan int, 2), release: make(chan struct{})}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{},
		Billing:     billing,
		PriceData:   types.PriceData{ModelRatio: 1, CompletionRatio: 2, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
	}
	var session realtimeUsageSession
	require.NoError(t, session.record(ctx, info, []byte(`{"type":"session.update","session":{"instructions":"Pending prompt"}}`), true))
	errs := make(chan error, 1)
	go func() { errs <- session.record(ctx, info, []byte(realtimeCached), false) }()
	assert.Equal(t, 120, <-billing.started)
	finished := make(chan *dto.RealtimeUsage, 1)
	go func() { finished <- session.finish(ctx, info) }()
	close(billing.release)
	require.ErrorContains(t, <-errs, "reservation rejected")
	usage := <-finished
	assert.Empty(t, billing.started)
	assert.Equal(t, 110, usage.TotalTokens)
	assert.Equal(t, 100, usage.InputTokens)
	assert.Equal(t, 10, usage.OutputTokens)
	assert.Equal(t, 25, usage.InputTokenDetails.CachedTokens)
	require.Error(t, session.record(ctx, info, []byte(realtimeCached), false))
	assert.Equal(t, 110, usage.TotalTokens)
}
