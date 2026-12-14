package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageChannelTTFTAndProbeSamples(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	now := time.Unix(nextLocalDay(day), 0)
	require.NoError(t, RecordChannelTestSample(1, UsageManual, 100, 123))
	require.NoError(t, RecordChannelTestSample(1, UsageProbe, 200, 0))
	require.NoError(t, RecordChannelTestSample(1, UsageManual, 50, 321))
	latest, err := GetLatestChannelTestTTFTs([]int{1, 2})
	require.NoError(t, err)
	assert.Equal(t, map[int]float64{1: 123}, latest)
	require.NoError(t, RecordChannelTestSample(1, UsageManual, 150, 234))
	states, err := channelTestStates([]int{1})
	require.NoError(t, err)
	assert.Equal(t, int64(200), states[1].LastTestAt)
	assert.Equal(t, UsageProbe, states[1].LastTestOrigin)
	assert.Equal(t, 234.0, states[1].LastTTFTMS)
	require.NoError(t, DB.Create(&[]ChannelProbeHistory{{ChannelID: 1, CheckedAt: day + 10, Success: true}, {ChannelID: 1, CheckedAt: day + 20}, {ChannelID: 3, CheckedAt: day + 20}}).Error)
	rates, samples, err := GetPreviousDayChannelProbeStats([]int{1, 2, 3}, now)
	require.NoError(t, err)
	assert.Equal(t, 50.0, rates[1])
	assert.Equal(t, 2, samples[1])
	assert.Zero(t, samples[2])
	assert.Equal(t, 1, samples[3])
	assert.Zero(t, rates[3])
	for i, ms := range []float64{100, 200, 0, 900} {
		require.NoError(t, recordUsage(&Log{ChannelId: 1, Type: LogTypeConsume, CreatedAt: day + int64(i)*900, IsStream: i != 3}, UsageCustomer, "", map[string]any{"frt": ms}))
	}
	_, err = RunConsoleRollup(t.Context(), now.Unix())
	require.NoError(t, err)
	metrics, err := GetChannelRankingMetrics([]int{1, 2}, now)
	require.NoError(t, err)
	assert.Equal(t, 150.0, metrics[1].PreviousDayAverageTTFTMs)
	assert.EqualValues(t, 2, metrics[1].PreviousDayTTFTSampleCount)
	assert.EqualValues(t, 150, metrics[1].LastTTFTAtMS)
	assert.Equal(t, 234.0, metrics[1].LastTestTTFTMs)
	assert.Zero(t, metrics[2].PreviousDayTTFTSampleCount)
}
