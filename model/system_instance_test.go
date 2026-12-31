package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemInstanceLimitsPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &SystemInstance{})
	_, err := UpsertSystemInstance(t.Context(), "edge", nil, 10, 20)
	require.NoError(t, err)
	_, err = UpsertSystemInstance(t.Context(), "primary", nil, 10, 115)
	require.NoError(t, err)
	up, down, traffic := 25.5, 100.0, 500.0
	limits := SystemInstanceLimits{UploadMbps: &up, DownloadMbps: &down, TrafficGB: &traffic}
	updated, err := UpdateSystemInstanceLimits("edge", limits)
	require.NoError(t, err)
	require.True(t, updated)
	instances, err := ListSystemInstances()
	require.NoError(t, err)
	require.Len(t, instances, 2)
	assert.Equal(t, SystemInstanceLimits{}, instances[0].Limits)
	edge := instances[1].ToResponse(120)
	assert.Equal(t, "edge", edge.NodeName)
	assert.Equal(t, SystemInstanceStatusStale, edge.Status)
	assert.Equal(t, int64(20), edge.LastSeenAt)
	assert.Equal(t, limits, edge.Limits)

	reported, err := UpsertSystemInstance(t.Context(), "edge", map[string]int{"version": 2}, 125, 135)
	require.NoError(t, err)
	assert.Equal(t, limits.UploadMbps, reported.UploadMbps)
	assert.Equal(t, limits.DownloadMbps, reported.DownloadMbps)
	var after SystemInstance
	require.NoError(t, DB.Where("node_name = ?", "edge").Take(&after).Error)
	assert.Equal(t, limits, after.Limits)
	assert.Equal(t, SystemInstanceStatusOnline, after.ToResponse(140).Status)
	assert.Equal(t, int64(135), after.LastSeenAt)
	updated, err = UpdateSystemInstanceLimits("edge", SystemInstanceLimits{DownloadMbps: &down})
	require.NoError(t, err)
	require.True(t, updated)
	var cleared SystemInstance
	require.NoError(t, DB.Where("node_name = ?", "edge").Take(&cleared).Error)
	assert.Equal(t, SystemInstanceLimits{DownloadMbps: &down}, cleared.Limits)
	assert.Equal(t, after.Info, cleared.Info)
	updated, err = UpdateSystemInstanceLimits("unknown", limits)
	require.NoError(t, err)
	assert.False(t, updated)
}
