package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsagePublicationClosesEmptyParentBuckets(t *testing.T) {
	setupConsoleSources(t, false)
	day := usageTestDay()
	seedUsage(t, Log{
		Type:         LogTypeConsume,
		CreatedAt:    day + 60,
		ChannelId:    9,
		PromptTokens: 4,
	}, UsageCustomer, "", 1)

	_, err := RunConsoleRollup(t.Context(), day+300)
	require.NoError(t, err)
	_, err = RunConsoleRollup(t.Context(), day+3600)
	require.NoError(t, err)

	var hour usage1h
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", day-day%3600, 9).First(&hour).Error)
	assert.Equal(t, int64(1), hour.Count)
	assert.Equal(t, int64(4), hour.PromptTokens)

	dayEnd := nextLocalDay(day)
	_, err = RunConsoleRollup(t.Context(), dayEnd)
	require.NoError(t, err)
	var daily usage1d
	require.NoError(t, LOG_DB.Where("bucket_start=? AND channel_id=?", day, 9).First(&daily).Error)
	assert.Equal(t, int64(1), daily.Count)
	assert.Equal(t, int64(4), daily.PromptTokens)

	var total usageBucket
	require.NoError(t, usageRows(LOG_DB, day, dayEnd, 86400).
		Select("SUM(count) AS count, SUM(prompt_tokens) AS prompt_tokens").
		Where("channel_id=?", 9).Scan(&total).Error)
	assert.Equal(t, int64(1), total.Count)
	assert.Equal(t, int64(4), total.PromptTokens)
}

func TestUsagePublicationLocalMidnightInsideUTCHour(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("UTC+05:45", 5*3600+45*60)
	t.Cleanup(func() { time.Local = previous })
	setupConsoleSources(t, false)
	day := usageTestDay()
	end := nextLocalDay(day)
	seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: day, PromptTokens: 2}, UsageCustomer, "", 1)
	seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: end - 1, PromptTokens: 3}, UsageCustomer, "", 1)
	seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: end, PromptTokens: 100}, UsageCustomer, "", 1)

	// Publish both midnight edges, then revise each edge independently while
	// the UTC hour containing the closing midnight is still open.
	for _, step := range []struct {
		lateAt, boundary, wantTokens int64
	}{
		{0, end, 5},
		{day + 1, end, 12},
		{end - 2, end, 19},
		{0, end + 3600, 19},
	} {
		if step.lateAt != 0 {
			seedUsage(t, Log{Type: LogTypeConsume, CreatedAt: step.lateAt, PromptTokens: 7}, UsageCustomer, "", 1)
		}
		result, err := RunConsoleRollup(t.Context(), step.boundary)
		require.NoError(t, err)
		require.False(t, result.Pending)
		var daily usage1d
		require.NoError(t, LOG_DB.Where("bucket_start=?", day).First(&daily).Error)
		assert.Equal(t, step.wantTokens, daily.PromptTokens)
	}
}
