package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fixedPriceBillingQuota = 25000 // $1 * 0.05 * 500000 quota/USD

func newFixedPriceBillingRelayInfo(userID, channelID int) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		UserId:                userID,
		ChannelMeta:           &relaycommon.ChannelMeta{ChannelId: channelID},
		OriginModelName:       "fixed-price-audio",
		UsingGroup:            "billing-sale",
		FinalPreConsumedQuota: fixedPriceBillingQuota,
		IsPlayground:          true,
		StartTime:             time.Now(),
		FirstResponseTime:     time.Now(),
		PriceData: types.PriceData{
			UsePrice:       true,
			ModelPrice:     1,
			GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.05},
		},
	}
}

func newBillingCurrencyTestContext() *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/realtime", nil)
	return ctx
}

func TestPostWssConsumeQuotaFixedPriceUsesModelPrice(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	const userID, channelID, initialQuota = 51, 51, 1_000_000
	seedUser(t, userID, initialQuota)
	seedChannel(t, channelID)
	relayInfo := newFixedPriceBillingRelayInfo(userID, channelID)
	usage := &dto.RealtimeUsage{
		TotalTokens: 1,
		InputTokens: 1,
		InputTokenDetails: dto.InputTokenDetails{
			TextTokens: 1,
		},
	}

	PostWssConsumeQuota(newBillingCurrencyTestContext(), relayInfo, relayInfo.OriginModelName, usage, "")

	log := getLastLog(t)
	require.NotNil(t, log)
	assert.Equal(t, fixedPriceBillingQuota, log.Quota)
	assert.Equal(t, initialQuota, getUserQuota(t, userID))
}

func TestPostAudioConsumeQuotaFixedPriceUsesModelPrice(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	const userID, channelID, initialQuota = 52, 52, 1_000_000
	seedUser(t, userID, initialQuota)
	seedChannel(t, channelID)
	relayInfo := newFixedPriceBillingRelayInfo(userID, channelID)
	usage := &dto.Usage{
		PromptTokens: 1,
		TotalTokens:  1,
		PromptTokensDetails: dto.InputTokenDetails{
			TextTokens: 1,
		},
	}

	PostAudioConsumeQuota(newBillingCurrencyTestContext(), relayInfo, usage, "")

	log := getLastLog(t)
	require.NotNil(t, log)
	assert.Equal(t, fixedPriceBillingQuota, log.Quota)
	assert.Equal(t, initialQuota, getUserQuota(t, userID))
}

func setupAudioBillingPostgres(t *testing.T) {
	t.Helper()
	setupImageBillingPostgres(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.ChannelPricingGroup{}, &model.PricingGroup{}, &model.UsageIncident{}))
	require.NoError(t, model.CreateLogSchema(model.LOG_DB, time.Now()))
}

func TestPostWssConsumeQuotaCacheStatsPostgres(t *testing.T) {
	setupAudioBillingPostgres(t)
	const userID, channelID, initialQuota = 54, 54, 1_000_000
	seedUser(t, userID, initialQuota)
	seedChannel(t, channelID)
	for i, available := range []bool{true, false} {
		info := newFixedPriceBillingRelayInfo(userID, channelID)
		usage := &dto.RealtimeUsage{
			TotalTokens: 110, InputTokens: 100, OutputTokens: 10,
			InputTokenDetails:   dto.InputTokenDetails{TextTokens: 100, CachedTokens: 25},
			CacheStatsAvailable: available, CacheWriteTokens: 7,
		}
		PostWssConsumeQuota(newBillingCurrencyTestContext(), info, info.OriginModelName, usage, "")
		require.Equal(t, int64(i+1), countLogs(t))
		log := getLastLog(t)
		require.NotNil(t, log)
		assert.Equal(t, fixedPriceBillingQuota, log.Quota)
		assert.Equal(t, 100, log.PromptTokens)
		assert.Equal(t, 10, log.CompletionTokens)
		assert.Equal(t, available, log.CacheStatsAvailable)
		var other map[string]any
		require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
		if available {
			assert.Equal(t, 100, log.InputTokensTotal)
			assert.Equal(t, 25, log.CacheReadTokens)
			assert.Equal(t, 7, log.CacheWriteTokens)
			assert.Equal(t, 100.0, other["input_tokens_total"])
			assert.Equal(t, 25.0, other["cache_tokens"])
			assert.Equal(t, 7.0, other["cache_write_tokens"])
		} else {
			assert.Zero(t, log.InputTokensTotal)
			assert.Zero(t, log.CacheReadTokens)
			assert.Zero(t, log.CacheWriteTokens)
			assert.NotContains(t, other, "input_tokens_total")
		}
	}
	assert.Equal(t, initialQuota, getUserQuota(t, userID))
}

func TestPostAudioConsumeQuotaCacheStatsPostgres(t *testing.T) {
	setupAudioBillingPostgres(t)
	const userID, channelID, initialQuota = 53, 53, 1_000_000
	seedUser(t, userID, initialQuota)
	seedChannel(t, channelID)
	for _, test := range []struct {
		name               string
		billing            *dto.BillingUsage
		estimatedInput     bool
		input, read, write int
	}{
		{
			name: "normalized responses usage with cache aliases",
			billing: dto.NewOpenAIResponsesBillingUsage(&dto.Usage{
				InputTokens:        100,
				InputTokensDetails: &dto.InputTokenDetails{AudioTokens: 10, CachedTokens: 25, CacheWriteTokens: 7, CachedCreationTokens: 7},
			}),
			input: 100, read: 25, write: 7,
		},
		{
			name:    "upstream zero hits",
			billing: dto.NewOpenAIChatBillingUsage(&dto.Usage{PromptTokens: 50}),
			input:   50,
		},
		{name: "unknown cache usage"},
		{
			name:           "local estimates excluded",
			billing:        dto.NewOpenAIChatBillingUsage(&dto.Usage{PromptTokens: 50}),
			estimatedInput: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newBillingCurrencyTestContext()
			info := newFixedPriceBillingRelayInfo(userID, channelID)
			info.FinalRequestRelayFormat = types.RelayFormatOpenAIResponses
			usage := &dto.Usage{
				PromptTokens: 45, CompletionTokens: 3, TotalTokens: 48,
				PromptTokensDetails:  dto.InputTokenDetails{AudioTokens: 10, TextTokens: 35},
				BillingUsage:         test.billing,
				InputTokensEstimated: test.estimatedInput,
			}
			before := countLogs(t)
			PostAudioConsumeQuota(ctx, info, usage, "")

			require.Equal(t, before+1, countLogs(t))
			log := getLastLog(t)
			require.NotNil(t, log)
			assert.Equal(t, fixedPriceBillingQuota, log.Quota)
			assert.Equal(t, 45, log.PromptTokens)
			assert.Equal(t, 3, log.CompletionTokens)
			assert.Equal(t, test.input > 0, log.CacheStatsAvailable)
			assert.Equal(t, test.input, log.InputTokensTotal)
			assert.Equal(t, test.read, log.CacheReadTokens)
			assert.Equal(t, test.write, log.CacheWriteTokens)
			var other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
			assert.Equal(t, float64(test.read), other["cache_tokens"])
			if test.write > 0 {
				assert.Equal(t, float64(test.write), other["cache_write_tokens"])
				assert.Equal(t, float64(test.write), other["cache_creation_tokens"])
			}
			if test.input > 0 {
				assert.Equal(t, float64(test.input), other["input_tokens_total"])
			} else {
				assert.NotContains(t, other, "input_tokens_total")
			}
		})
	}
	assert.Equal(t, initialQuota, getUserQuota(t, userID))
}

func TestCalcViolationFeeQuotaUsesUSDAndGroupRatio(t *testing.T) {
	quota, clamp := calcViolationFeeQuota(1, 0.05)

	assert.Nil(t, clamp)
	assert.Equal(t, fixedPriceBillingQuota, quota)
}

func TestCalculateAudioQuotaUsesFrozenRequestRatios(t *testing.T) {
	quota, clamp := calculateAudioQuota(QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  100,
			AudioTokens: 100,
		},
		OutputDetails: TokenDetails{
			TextTokens:  100,
			AudioTokens: 100,
		},
		ModelRatio:           2,
		CompletionRatio:      2,
		AudioRatio:           3,
		AudioCompletionRatio: 2,
		GroupRatio:           0.05,
	})

	assert.Nil(t, clamp)
	assert.Equal(t, 120, quota)
}
