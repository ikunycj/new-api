package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsoleBaselineReportsExpiredAndPartialChannelDays(t *testing.T) {
	setupConsoleSources(t, true)
	ctx := t.Context()
	empty := localDayStart(time.Now().AddDate(0, 0, -6))
	partial := nextLocalDay(empty)
	complete := nextLocalDay(partial)
	boundary := nextLocalDay(complete)
	require.NoError(t, LOG_DB.Create(&[]ChannelUsageRollup{
		{BucketStart: empty, ChannelID: 1, RequestCount: 5},
		{BucketStart: partial, ChannelID: 1, RequestCount: 2},
		{BucketStart: complete, ChannelID: 2, RequestCount: 1},
	}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{CreatedAt: partial + 7, ChannelId: 1, Type: LogTypeConsume},
		{CreatedAt: complete + 9, ChannelId: 2, Type: LogTypeConsume},
	}).Error)
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	result, err := runConsoleLogs(ctx, boundary, 1, 5)
	require.NoError(t, err)
	require.False(t, result.Pending)
	for _, day := range []int64{empty, partial, complete} {
		coverage, err := readConsoleCoverage(LOG_DB, day, nextLocalDay(day), consoleSliceSeconds)
		require.NoError(t, err)
		if day == complete {
			assert.Equal(t, "ready", coverage.Status)
		} else {
			assert.Equal(t, "missing", coverage.Status)
		}
	}
}

func TestConsoleCleanupKeepsUncoveredHistory(t *testing.T) {
	setupConsoleSources(t, false)
	ctx := t.Context()
	day := localDayStart(time.Now().AddDate(0, 0, -3))
	boundary := nextLocalDay(day)
	outside := localDayStart(time.Unix(boundary-adminConsoleMaxRangeSeconds, 0).AddDate(0, 0, -1))
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	require.NoError(t, LOG_DB.Create(&LogRollupState{ID: 1, ReadyBefore: boundary}).Error)
	require.NoError(t, LOG_DB.Create(&Log{CreatedAt: outside + 1, Type: LogTypeRefund}).Error)
	_, err := runConsoleLogs(ctx, boundary, 2, 3)
	require.NoError(t, err)
	deleted, err := DeleteOldLogBatch(ctx, boundary, 5)
	require.ErrorContains(t, err, "覆盖起点")
	assert.Zero(t, deleted)
	var oldCount int64
	require.NoError(t, LOG_DB.Model(&Log{}).Where("created_at < ?", day).Count(&oldCount).Error)
	assert.EqualValues(t, 1, oldCount)
}

func TestConsoleCleanupKeepsCrossDayRequestNeededByMissingDay(t *testing.T) {
	setupConsoleSources(t, true)
	ctx := t.Context()
	missingDay := localDayStart(time.Now().AddDate(0, 0, -4))
	day := nextLocalDay(missingDay)
	boundary := nextLocalDay(day)
	require.NoError(t, LOG_DB.Create(&ChannelUsageRollup{BucketStart: missingDay, ChannelID: 8, RequestCount: 3}).Error)
	require.NoError(t, LOG_DB.Create(&LogRollupState{ID: 1, ReadyBefore: boundary}).Error)
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	entry := Log{CreatedAt: day + 5, UseTime: 20, Type: LogTypeConsume, ChannelId: 8}
	require.NoError(t, LOG_DB.Create(&entry).Error)
	_, err := runConsoleLogs(ctx, boundary, 2, 2)
	require.NoError(t, err)
	_, _, err = reconcileConsoleDay(ctx)
	require.NoError(t, err)
	deleted, err := DeleteOldLogBatch(ctx, boundary, 2)
	require.ErrorContains(t, err, "跨日请求")
	assert.Zero(t, deleted)
	var source Log
	require.NoError(t, LOG_DB.First(&source, entry.Id).Error)
}

func TestConsoleRetentionLateConsumptionAndChannelExclusion(t *testing.T) {
	setupConsoleSources(t, true)
	t.Setenv("LOG_ROLLUP_ENABLED", "true")
	ctx := t.Context()
	day := localDayStart(time.Now().AddDate(0, 0, -4))
	boundary := nextLocalDay(day)
	require.NoError(t, migrateConsoleLogs(LOG_DB))
	require.NoError(t, LOG_DB.Create(&LogRollupState{ID: 1, ReadyBefore: boundary}).Error)
	appendUsage := func() {
		t.Helper()
		require.NoError(t, LOG_DB.Create(&Log{CreatedAt: day + 2, Type: LogTypeConsume, ChannelId: 5, Quota: 10}).Error)
		_, err := runConsoleLogs(ctx, boundary, 2, 2)
		require.NoError(t, err)
		_, _, err = reconcileConsoleDay(ctx)
		require.NoError(t, err)
	}
	appendUsage()
	deleted, err := DeleteOldLogBatch(ctx, boundary, 4)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	appendUsage()
	var daily ChannelUsageRollup
	require.NoError(t, LOG_DB.Where("bucket_start = ? AND channel_id = ?", day, 5).First(&daily).Error)
	assert.EqualValues(t, 2, daily.RequestCount)
	assert.EqualValues(t, 20, daily.Quota)
	var marker consoleDay
	require.NoError(t, LOG_DB.First(&marker, "bucket_start = ?", day).Error)
	assert.True(t, marker.Sealed)
	assert.False(t, marker.Missing)
	deleted, err = DeleteChannelUsageRollupsBefore(ctx, boundary)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	appendUsage()
	var legacyCount int64
	require.NoError(t, LOG_DB.Model(&ChannelUsageRollup{}).Where("bucket_start = ?", day).Count(&legacyCount).Error)
	assert.Zero(t, legacyCount)
	var console consoleUsageDay
	require.NoError(t, LOG_DB.First(&console, "bucket_start=? AND channel_id=?", day, 5).Error)
	assert.EqualValues(t, 3, console.Success)
}
