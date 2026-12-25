package model

import (
	"math"
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelGetGroupsTrimsDropsEmptyAndDeduplicates(t *testing.T) {
	channel := &Channel{Group: " alpha, beta,alpha, , beta,gamma "}
	assert.Equal(t, []string{"alpha", "beta", "gamma"}, channel.GetGroups())
	channel.NormalizeGroups()
	assert.Equal(t, "alpha,beta,gamma", channel.Group)
}

func TestChannelSelectionFieldDefaults(t *testing.T) {
	channel := &Channel{}
	assert.Equal(t, float64(1), channel.GetPriceMultiplier())
	assert.Equal(t, ChannelPriceMultiplierModeUSD, channel.GetPriceMultiplierMode())
	assert.Equal(t, ChannelForcePriorityScopeGroup, channel.GetForcePriorityScope())

	channel.PriceMultiplier = math.Inf(1)
	channel.PriceMultiplierMode = " CNY "
	channel.ForcePriorityScope = " CROSS_GROUP "
	assert.Equal(t, float64(1), channel.GetPriceMultiplier())
	assert.Equal(t, ChannelPriceMultiplierModeCNY, channel.GetPriceMultiplierMode())
	assert.Equal(t, ChannelForcePriorityScopeCrossGroup, channel.GetForcePriorityScope())
}

func TestChannelCostQuotaUsesSelectedPrice(t *testing.T) {
	previous := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = previous })
	event := &Log{Quota: 250000, GroupRatio: decimal.NewFromFloat(0.5)}
	for _, tt := range []struct {
		mode string
		want float64
	}{
		{ChannelPriceMultiplierModeUSD, 500000.0 / 9},
		{ChannelPriceMultiplierModeCNY, 400000},
		{ChannelPriceMultiplierModeCount, 500000.0 / 240},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			operation_setting.USDExchangeRate = 7.2
			channel := Channel{PriceMultiplier: 0.8, PriceMultiplierMode: tt.mode, PricePerRequestCNY: 0.03}
			price := channel.CostPrice()
			operation_setting.USDExchangeRate = 8
			channel.PriceMultiplier = 1.2
			cost := price.estimate(event)
			require.NotNil(t, cost)
			assert.InDelta(t, tt.want, cost.InexactFloat64(), 1e-9)
		})
	}
}

func TestChannelCostQuotaMissingPriceAndZero(t *testing.T) {
	for _, multiplier := range []float64{0, -1, math.Inf(1), math.NaN()} {
		channel := Channel{PriceMultiplier: multiplier}
		assert.Nil(t, channel.CostPrice().estimate(&Log{Quota: 100, GroupRatio: decimal.NewFromInt(1)}))
	}
	channel := Channel{PriceMultiplier: 0.2}
	assert.Nil(t, channel.CostPrice().estimate(&Log{Quota: 100}))
	cost := channel.CostPrice().estimate(&Log{GroupRatio: decimal.NewFromInt(1)})
	require.NotNil(t, cost)
	assert.True(t, cost.IsZero())
}

func TestChannelGetTestModel(t *testing.T) {
	testModel := "  gpt-4o-mini  "
	channel := &Channel{TestModel: &testModel}

	assert.Equal(t, "gpt-4o-mini", channel.GetTestModel())
	assert.Empty(t, (&Channel{}).GetTestModel())
}

func TestEnrichChannelIQProbeMetricsSelectsCurrentModelConfidence(t *testing.T) {
	testModel := "model-b"
	channel := &Channel{
		TestModel: &testModel,
		OtherInfo: `{"iq_probe_at":123,"iq_probe_prediction":"model-a","iq_probe_confidence":0.92,"iq_probe_model_confidences":{"model-a":0.92,"model-b":0.03}}`,
	}

	EnrichChannelIQProbeMetrics([]*Channel{channel})

	require.NotNil(t, channel.IQTestConfidence)
	assert.InDelta(t, 0.03, *channel.IQTestConfidence, 0.0001)
	assert.Equal(t, "model-a", channel.IQProbePrediction)
	require.NotNil(t, channel.IQProbeConfidence)
	assert.InDelta(t, 0.92, *channel.IQProbeConfidence, 0.0001)
	assert.Equal(t, map[string]float64{"model-a": 0.92, "model-b": 0.03}, channel.IQProbeModelConfidences)
}

func TestEnrichChannelIQProbeMetricsUsesNeutralConfidenceWithoutResults(t *testing.T) {
	channel := &Channel{}

	EnrichChannelIQProbeMetrics([]*Channel{channel})

	require.NotNil(t, channel.IQTestConfidence)
	assert.Equal(t, float64(1), *channel.IQTestConfidence)
	assert.Nil(t, channel.IQProbeConfidence)
	assert.Empty(t, channel.IQProbeModelConfidences)
}

func TestEnrichChannelIQProbeMetricsUsesZeroForUnlistedModelAfterTest(t *testing.T) {
	testModel := "unlisted-model"
	channel := &Channel{
		TestModel: &testModel,
		OtherInfo: `{"iq_probe_at":123,"iq_probe_model_confidences":{"model-a":0.92}}`,
	}

	EnrichChannelIQProbeMetrics([]*Channel{channel})

	require.NotNil(t, channel.IQTestConfidence)
	assert.Zero(t, *channel.IQTestConfidence)
}

func TestSetChannelIQProbeAnalysisIgnoresMissingAnalysis(t *testing.T) {
	channel := &Channel{OtherInfo: `{"iq_probe_at":123,"iq_probe_prediction":"model-a","iq_probe_model_confidences":{"model-a":0.92}}`}
	original := channel.OtherInfo

	require.Error(t, setChannelIQProbeAnalysis(channel, "model-b", nil, 456))

	assert.Equal(t, original, channel.OtherInfo)
}

func TestSetChannelIQProbeAnalysisWithNullMetadata(t *testing.T) {
	testModel := "model-a"
	channel := &Channel{OtherInfo: "null", TestModel: &testModel}
	require.NoError(t, setChannelIQProbeAnalysis(channel, testModel, &ChannelIQProbeAnalysis{
		Prediction: "model-a", ModelConfidences: map[string]float64{"model-a": 0.9},
	}, 456))
	EnrichChannelIQProbeMetrics([]*Channel{channel})
	require.NotNil(t, channel.IQTestConfidence)
	assert.Equal(t, 0.9, *channel.IQTestConfidence)
	assert.Equal(t, int64(456), channel.IQProbeAt)
}
