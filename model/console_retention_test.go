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
	seedUsage(t, Log{CreatedAt: b + 5, Type: LogTypeConsume, ChannelId: 2, PromptTokens: 7}, UsageCustomer, "", 1)
	_, err = RunConsoleRollup(ctx, b+86400)
	require.NoError(t, err)
	var day usageChannelDay
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", b, 2).First(&day).Error)
	assert.Equal(t, int64(10), day.PromptTokens)
	ok, err := CanDeleteLogsBefore(ctx, b+86401)
	require.NoError(t, err)
	assert.False(t, ok)
}
