package model

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ChannelTestTokenName  = "模型测试"
	ChannelProbeTokenName = "渠道探测"
)

// A failed test advances the test clock, not the sample clock. A delayed
// successful test can therefore still be the newest valid latency sample.
func RecordChannelTestSample(channelID int, origin UsageOrigin, at int64, ms float64) error {
	sample := ChannelProbeState{ChannelID: channelID, LastTestAt: at, LastTestOrigin: origin}
	updates := map[string]any{
		"last_test_at":     gorm.Expr("GREATEST(channel_probe_states.last_test_at,excluded.last_test_at)"),
		"last_test_origin": gorm.Expr("CASE WHEN COALESCE(channel_probe_states.last_test_at,0)<=excluded.last_test_at THEN excluded.last_test_origin ELSE channel_probe_states.last_test_origin END"),
	}
	if ms > 0 {
		sample.LastTTFTAt, sample.LastTTFTMS = at, ms
		updates["last_ttft_at"] = gorm.Expr("GREATEST(channel_probe_states.last_ttft_at,excluded.last_ttft_at)")
		updates["last_ttft_ms"] = gorm.Expr("CASE WHEN COALESCE(channel_probe_states.last_ttft_at,0)<=excluded.last_ttft_at THEN excluded.last_ttft_ms ELSE channel_probe_states.last_ttft_ms END")
	}
	return DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "channel_id"}}, DoUpdates: clause.Assignments(updates)}).Create(&sample).Error
}

func channelTestStates(channelIDs []int) (map[int]ChannelProbeState, error) {
	states := make(map[int]ChannelProbeState, len(channelIDs))
	if len(channelIDs) == 0 {
		return states, nil
	}
	var rows []ChannelProbeState
	if err := DB.Select("channel_id,last_test_at,last_test_origin,last_ttft_at,last_ttft_ms").Where("channel_id IN ?", channelIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		states[row.ChannelID] = row
	}
	return states, nil
}

func GetLatestChannelTestTTFTs(channelIDs []int) (map[int]float64, error) {
	states, err := channelTestStates(channelIDs)
	if err != nil {
		return nil, err
	}
	samples := map[int]float64{}
	for id, state := range states {
		if state.LastTTFTMS > 0 {
			samples[id] = state.LastTTFTMS
		}
	}
	return samples, nil
}

type channelTTFTStats struct {
	AverageMS float64
	Count     int64
}

// Use published sums for complete buckets and logs for the uncovered edges.
// Read progress and both sample sources in one snapshot so they never overlap.
func last24hChannelTTFTs(channelIDs []int, now time.Time) (map[int]channelTTFTStats, error) {
	result := make(map[int]channelTTFTStats, len(channelIDs))
	if len(channelIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		ChannelID int
		AverageMS float64 `gorm:"column:average_ms"`
		Samples   int64
	}
	err := consoleReadSnapshot(context.Background(), LOG_DB, func(tx *gorm.DB) error {
		var state usageProgress
		if err := tx.First(&state, 1).Error; err != nil {
			return err
		}
		start, end := max(now.Add(-24*time.Hour).Unix(), state.FromAt), now.Unix()
		if start >= end {
			return nil
		}
		first, after := completeConsoleBuckets(start, min(end, state.UntilAt), consoleSliceSeconds)
		if after == 0 {
			first, after = start, start
		}
		published := usageRows(tx, first, after, 3600).
			Select("channel_id, ttft_sum, ttft_count").
			Where("channel_id IN ? AND ttft_count > 0", channelIDs)
		return tx.Raw(`SELECT channel_id, SUM(ttft_sum)/SUM(ttft_count) AS average_ms, SUM(ttft_count) AS samples
			FROM (
				?
				UNION ALL
				SELECT channel_id, SUM(ttft_ms), COUNT(*) FROM logs
				WHERE channel_id IN ? AND type=? AND is_stream AND ttft_ms IS NOT NULL
				  AND created_at >= ? AND created_at < ? AND (created_at < ? OR created_at >= ?)
				GROUP BY channel_id
			) AS samples GROUP BY channel_id`, published, channelIDs, LogTypeConsume,
			max(start, state.DetailFrom), end, first, after).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ChannelID] = channelTTFTStats{AverageMS: row.AverageMS, Count: row.Samples}
	}
	return result, nil
}
