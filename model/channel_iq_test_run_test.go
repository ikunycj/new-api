package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageChannelIQResultsKeepLatestPerModel(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &ChannelIQTestRun{})
	rows := []ChannelIQTestRun{{ChannelID: 1, TestModel: "a", CompletedAt: 1}, {ChannelID: 1, TestModel: "a", CompletedAt: 2}, {ChannelID: 1, TestModel: "b", CompletedAt: 3}, {ChannelID: 2, TestModel: "a", CompletedAt: 4}}
	require.NoError(t, DB.Create(&rows).Error)
	latest, err := LatestChannelIQTestRuns(t.Context(), 1, []string{"a", "b"})
	require.NoError(t, err)
	ids := map[string]int64{}
	for _, r := range latest {
		ids[r.TestModel] = r.CompletedAt
	}
	assert.Equal(t, map[string]int64{"a": 2, "b": 3}, ids)
}
