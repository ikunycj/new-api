package model

import "time"

type ChannelRuntimeMetrics struct {
	LastTestAt              int64
	LastTTFTAtMS            int64
	LastTestOrigin          UsageOrigin
	LastTestTTFTMs          float64
	Last24hProbeSuccessRate float64
	Last24hProbeSampleCount int
	Last24hAverageTTFTMs    float64
	Last24hTTFTSampleCount  int64
	Usage                   ChannelUsage
}

// Reuse the group's rolling metrics and load daily usage only for the current page.
func CompleteChannelRuntimeMetrics(channelIDs []int, now time.Time, result map[int]ChannelRuntimeMetrics) (map[int]ChannelRuntimeMetrics, error) {
	if result == nil {
		var err error
		result, err = GetChannelRankingMetrics(channelIDs, now)
		if err != nil {
			return nil, err
		}
	}
	usage, err := GetChannelUsageAt(channelIDs, now)
	if err != nil {
		return nil, err
	}
	for _, id := range channelIDs {
		m := result[id]
		m.Usage = usage[id]
		result[id] = m
	}
	return result, nil
}

func GetChannelRankingMetrics(channelIDs []int, now time.Time) (map[int]ChannelRuntimeMetrics, error) {
	states, err := channelTestStates(channelIDs)
	if err != nil {
		return nil, err
	}
	rates, samples, err := last24hChannelProbeStats(channelIDs, now)
	if err != nil {
		return nil, err
	}
	averages, err := last24hChannelTTFTs(channelIDs, now)
	if err != nil {
		return nil, err
	}
	result := make(map[int]ChannelRuntimeMetrics, len(channelIDs))
	for _, id := range channelIDs {
		state := states[id]
		result[id] = ChannelRuntimeMetrics{
			LastTestAt:              state.LastTestAt / 1000,
			LastTestOrigin:          state.LastTestOrigin,
			LastTestTTFTMs:          state.LastTTFTMS,
			LastTTFTAtMS:            state.LastTTFTAt,
			Last24hProbeSuccessRate: rates[id],
			Last24hProbeSampleCount: samples[id],
			Last24hAverageTTFTMs:    averages[id].AverageMS,
			Last24hTTFTSampleCount:  averages[id].Count,
		}
	}
	return result, nil
}
