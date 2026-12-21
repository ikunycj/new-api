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

func TestGroupStatusIQTestRunsAreScopedToMonitor(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &ChannelIQTestRun{})
	firstMonitorID, secondMonitorID := 41, 42
	firstRun := &ChannelIQTestRun{
		ChannelID: 7, TestModel: "shared-model", Engine: "pelican", Status: IQTestSucceeded,
		CompletedAt: 100, HTML: "first-monitor-result",
	}
	secondRun := &ChannelIQTestRun{
		ChannelID: 7, TestModel: "shared-model", Engine: "fingerprint", Status: IQTestInconclusive,
		CompletedAt: 200, Analysis: JSONValue("{\"decision\":\"unscorable\"}"), HTML: "second-monitor-result",
	}
	require.NoError(t, SaveGroupStatusChannelIQTestRun(t.Context(), firstMonitorID, firstRun))
	require.NoError(t, SaveGroupStatusChannelIQTestRun(t.Context(), secondMonitorID, secondRun))

	firstLatest, err := LatestGroupStatusChannelIQTestRun(t.Context(), firstMonitorID, true)
	require.NoError(t, err)
	require.NotNil(t, firstLatest)
	assert.Equal(t, firstRun.ID, firstLatest.ID)
	assert.Equal(t, "first-monitor-result", firstLatest.HTML)

	secondSummary, err := LatestGroupStatusChannelIQTestRun(t.Context(), secondMonitorID, false)
	require.NoError(t, err)
	require.NotNil(t, secondSummary)
	assert.Equal(t, secondRun.ID, secondSummary.ID)
	assert.Equal(t, IQTestInconclusive, secondSummary.Status)
	assert.Empty(t, secondSummary.HTML)

	custom := &ChannelIQTestRun{
		ChannelID: 7, TestModel: "other-model", Engine: "pelican", Status: IQTestSucceeded,
		CompletedAt: secondRun.CompletedAt, HTML: "custom-model-result",
	}
	require.NoError(t, SaveGroupStatusChannelIQTestRun(t.Context(), secondMonitorID, custom))
	latest, err := LatestGroupStatusChannelIQTestRun(t.Context(), secondMonitorID, true)
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.Equal(t, custom.ID, latest.ID)
	assert.Equal(t, custom.TestModel, latest.TestModel)
	assert.Equal(t, custom.HTML, latest.HTML)
}
