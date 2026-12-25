package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageCleanupProtectsLateRowsAndPreservesDailyUsage(t *testing.T) {
	setupConsoleSources(t, true)
	b := usageTestDay()
	ctx := t.Context()
	_, err := RunConsoleRollup(ctx, b+86400)
	require.NoError(t, err)
	seedUsage(t, Log{CreatedAt: b + 2, Type: LogTypeConsume, ChannelId: 2, UseTime: 15, PromptTokens: 3}, UsageCustomer, "", 1)
	n, err := deletePublishedLogBatch(ctx, b+86400, 100)
	require.Error(t, err)
	assert.Zero(t, n)
	_, err = RunConsoleRollup(ctx, b+86400)
	require.NoError(t, err)
	n, err = deletePublishedLogBatch(ctx, b+86400, 100)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	overview, err := readConsoleOverview(ctx, b, b+86400)
	require.NoError(t, err)
	assert.False(t, overview.Coverage.PerformanceAvailable)
	assert.EqualValues(t, 3, overview.Tokens.Total)
	require.NotNil(t, overview.Performance.AverageResponseSeconds)
	assert.Equal(t, 15.0, *overview.Performance.AverageResponseSeconds)
	seedUsage(t, Log{CreatedAt: b + 5, Type: LogTypeConsume, ChannelId: 2, PromptTokens: 7}, UsageCustomer, "", 1)
	_, err = RunConsoleRollup(ctx, b+86400)
	require.NoError(t, err)
	var day usage1d
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b, 2).First(&day).Error)
	assert.Equal(t, int64(10), day.PromptTokens)
	ok, err := CanDeleteLogsBefore(ctx, b+86401)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestUsageCleanupRejectsPartialSecondForReconciliation(t *testing.T) {
	setupConsoleSources(t, true)
	b := usageTestDay()
	ctx := t.Context()
	require.NoError(t, DB.Create(&Channel{Id: 2, Name: "metered", Key: "fixture"}).Error)
	for _, eventID := range []string{"same-second-a", "same-second-b"} {
		require.NoError(t, recordUsage(&Log{
			EventID: eventID, CreatedAt: b + 2, Type: LogTypeConsume, ChannelId: 2, PromptTokens: 1,
		}, UsageCustomer, "", nil))
	}
	_, err := RunConsoleRollup(ctx, b+86400)
	require.NoError(t, err)

	deleted, err := deletePublishedLogBatch(ctx, b+86400, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 1, deleted)
	var state usageProgress
	require.NoError(t, LOG_DB.First(&state, 1).Error)
	assert.Equal(t, b+3, state.DetailFrom)
	_, err = GetChannelReconciliation(2, b+2, b+300)
	require.ErrorContains(t, err, "逐笔日志已超过留存范围")

	deleted, err = deletePublishedLogBatch(ctx, b+86400, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 1, deleted)
	require.NoError(t, LOG_DB.First(&state, 1).Error)
	assert.Equal(t, b+3, state.DetailFrom)
}
