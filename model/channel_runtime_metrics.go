package model

import "time"

// ChannelRuntimeMetrics combines channel health with published page metrics.
type ChannelRuntimeMetrics struct {
	LastTestAt                  int64
	LastTTFTAtMS                int64
	PreviousDayTTFTSampleCount  int64
	LastTestOrigin              UsageOrigin
	LastTestTTFTMs              float64      `json:"last_test_ttft_ms"`
	PreviousDayProbeSuccessRate float64      `json:"previous_day_probe_success_rate"`
	PreviousDayProbeSampleCount int          `json:"previous_day_probe_sample_count"`
	PreviousDayAverageTTFTMs    float64      `json:"previous_day_average_ttft_ms"`
	Usage                       ChannelUsage `json:"usage"`
}

// CompleteChannelRuntimeMetrics adds page-only statistics to existing ranking data.
func CompleteChannelRuntimeMetrics(channelIDs []int, now time.Time, result map[int]ChannelRuntimeMetrics) (map[int]ChannelRuntimeMetrics, error) {
	usage, err := GetChannelUsageAt(channelIDs, now)
	if err != nil {
		return nil, err
	}
	for _, id := range channelIDs {
		metrics := result[id]
		metrics.Usage = usage[id]
		result[id] = metrics
	}
	return result, nil
}

func GetChannelRankingMetrics(channelIDs []int, now time.Time) (map[int]ChannelRuntimeMetrics, error) {
	states, err := channelTestStates(channelIDs)
	if err != nil {
		return nil, err
	}
	rates, samples, err := GetPreviousDayChannelProbeStats(channelIDs, now)
	if err != nil {
		return nil, err
	}
	averages, err := previousDayChannelTTFTs(channelIDs, now)
	if err != nil {
		return nil, err
	}
	result := make(map[int]ChannelRuntimeMetrics, len(channelIDs))
	for _, id := range channelIDs {
		result[id] = ChannelRuntimeMetrics{
			LastTestAt:                  states[id].LastTestAt / 1000,
			LastTestOrigin:              states[id].LastTestOrigin,
			LastTestTTFTMs:              states[id].LastTTFTMS,
			PreviousDayProbeSuccessRate: rates[id],
			PreviousDayProbeSampleCount: samples[id],
			PreviousDayAverageTTFTMs:    averages[id].AverageMS,
			PreviousDayTTFTSampleCount:  averages[id].Count,
			LastTTFTAtMS:                states[id].LastTTFTAt,
		}
	}
	return result, nil
}
