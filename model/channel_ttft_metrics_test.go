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
	rates, samples, err := last24hChannelProbeStats([]int{1, 2, 3}, now)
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
	assert.Equal(t, 150.0, metrics[1].Last24hAverageTTFTMs)
	assert.EqualValues(t, 2, metrics[1].Last24hTTFTSampleCount)
	assert.EqualValues(t, 150, metrics[1].LastTTFTAtMS)
	assert.Equal(t, 234.0, metrics[1].LastTestTTFTMs)
	assert.Zero(t, metrics[2].Last24hTTFTSampleCount)
}

func TestChannelRollingMetricsIncludeBothEdgesAndWeightSamples(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	start := day + 600
	now := time.Unix(start, 0).Add(24 * time.Hour)
	end := now.Unix()
	require.NoError(t, DB.Create(&[]ChannelProbeHistory{
		{ChannelID: 1, CheckedAt: start - 1, Success: true},
		{ChannelID: 1, CheckedAt: start},
		{ChannelID: 1, CheckedAt: end - 1, Success: true},
		{ChannelID: 1, CheckedAt: end, Success: true},
		{ChannelID: 2, CheckedAt: end - 1},
	}).Error)
	require.NoError(t, RecordChannelTestSample(1, UsageProbe, (end-1)*1000, 88))
	for _, sample := range []struct {
		at     int64
		ms     float64
		stream bool
	}{
		{start - 1, 900, true},
		{start, 100, true},
		{day + 900, 200, true},
		{day + 901, 300, true},
		{end - 600, 400, true},
		{end - 2, 900, false},
		{end - 1, 500, true},
		{end, 900, true},
	} {
		require.NoError(t, recordUsage(&Log{ChannelId: 1, Type: LogTypeConsume, CreatedAt: sample.at, IsStream: sample.stream}, UsageCustomer, "", map[string]any{"frt": sample.ms}))
	}
	ids := []int{1, 2, 3}
	// Before the first publication, the rolling window can already contain samples.
	unpublished, err := CompleteChannelRuntimeMetrics(ids, now, nil)
	require.NoError(t, err)
	assert.True(t, unpublished[1].Usage.DailyUnavailable)
	assert.Equal(t, 300.0, unpublished[1].Last24hAverageTTFTMs)
	assert.EqualValues(t, 5, unpublished[1].Last24hTTFTSampleCount)
	_, err = RunConsoleRollup(t.Context(), end-600)
	require.NoError(t, err)
	ranking, err := GetChannelRankingMetrics(ids, now)
	require.NoError(t, err)
	assert.Equal(t, 2, ranking[1].Last24hProbeSampleCount)
	assert.Equal(t, 50.0, ranking[1].Last24hProbeSuccessRate)
	assert.Equal(t, 300.0, ranking[1].Last24hAverageTTFTMs)
	assert.EqualValues(t, 5, ranking[1].Last24hTTFTSampleCount)
	metrics, err := CompleteChannelRuntimeMetrics(ids, now, ranking)
	require.NoError(t, err)
	assert.Equal(t, 88.0, unpublished[1].LastTestTTFTMs)
	assert.Equal(t, 1, metrics[2].Last24hProbeSampleCount)
	assert.Zero(t, metrics[2].Last24hProbeSuccessRate)
	assert.Equal(t, unpublished[1].Last24hProbeSuccessRate, metrics[1].Last24hProbeSuccessRate)
	assert.Equal(t, unpublished[1].Last24hAverageTTFTMs, metrics[1].Last24hAverageTTFTMs)
	assert.Equal(t, 88.0, metrics[1].LastTestTTFTMs)
	assert.Zero(t, metrics[2].Last24hTTFTSampleCount)
	assert.Zero(t, metrics[3].Last24hProbeSampleCount)
}
