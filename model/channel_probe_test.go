package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelProbeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	testDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, testDB.AutoMigrate(&ChannelProbeState{}, &ChannelProbeHistory{}))

	previousDB := DB
	previousMainDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	DB = testDB
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		DB = previousDB
		common.SetDatabaseTypes(previousMainDatabaseType, previousLogDatabaseType)
	})
	return testDB
}

func TestClaimChannelProbeAllowsOnlyOneActiveLease(t *testing.T) {
	db := setupChannelProbeTestDB(t)

	claimed, err := ClaimChannelProbe(1001, 100, 300)
	require.NoError(t, err)
	assert.True(t, claimed)

	claimed, err = ClaimChannelProbe(1001, 100, 300)
	require.NoError(t, err)
	assert.False(t, claimed)

	var state ChannelProbeState
	require.NoError(t, db.First(&state, "channel_id = ?", 1001).Error)
	assert.Equal(t, int64(400), state.LeaseUntil)

	claimed, err = ClaimChannelProbe(1001, 400, 300)
	require.NoError(t, err)
	assert.True(t, claimed)
	assert.Equal(t, int64(700), readProbeLease(t, db, 1001))
}

func TestReleaseChannelProbeDoesNotClearAReplacementLease(t *testing.T) {
	db := setupChannelProbeTestDB(t)

	claimed, err := ClaimChannelProbe(1002, 100, 300)
	require.NoError(t, err)
	require.True(t, claimed)
	claimed, err = ClaimChannelProbe(1002, 401, 300)
	require.NoError(t, err)
	require.True(t, claimed)

	require.NoError(t, ReleaseChannelProbe(1002, 400))
	assert.Equal(t, int64(701), readProbeLease(t, db, 1002))

	require.NoError(t, ReleaseChannelProbe(1002, 701))
	assert.Zero(t, readProbeLease(t, db, 1002))
}

func TestSaveChannelProbeResultWithLeaseRejectsStaleOwner(t *testing.T) {
	db := setupChannelProbeTestDB(t)

	claimed, err := ClaimChannelProbe(1003, 100, 300)
	require.NoError(t, err)
	require.True(t, claimed)
	claimed, err = ClaimChannelProbe(1003, 401, 300)
	require.NoError(t, err)
	require.True(t, claimed)

	err = SaveChannelProbeResultWithLease(1003, ChannelProbeHistory{
		ChannelID: 1003,
		Success:   false,
		CheckedAt: 450,
	}, 400)
	require.Error(t, err)
	assert.Equal(t, int64(701), readProbeLease(t, db, 1003))

	var historyCount int64
	require.NoError(t, db.Model(&ChannelProbeHistory{}).Where("channel_id = ?", 1003).Count(&historyCount).Error)
	assert.Zero(t, historyCount, "a stale write must roll back its history row")

	require.NoError(t, SaveChannelProbeResultWithLease(1003, ChannelProbeHistory{
		ChannelID: 1003,
		Success:   true,
		LatencyMs: 42,
		CheckedAt: 500,
	}, 701))
	assert.Zero(t, readProbeLease(t, db, 1003))

	var stored ChannelProbeHistory
	require.NoError(t, db.Where("channel_id = ?", 1003).First(&stored).Error)
	assert.True(t, stored.Success)
	assert.Equal(t, int64(42), stored.LatencyMs)
	var state ChannelProbeState
	require.NoError(t, db.First(&state, "channel_id = ?", 1003).Error)
	assert.Equal(t, int64(500), state.LastProbeAt)
}

func TestSaveChannelProbeResultUsesAuthoritativeChannelIDAndCleansGlobalHistory(t *testing.T) {
	db := setupChannelProbeTestDB(t)
	require.NoError(t, db.Create(&ChannelProbeState{ChannelID: 1006}).Error)
	require.NoError(t, db.Create(&ChannelProbeHistory{ChannelID: 2000, CheckedAt: 1}).Error)

	require.NoError(t, SaveChannelProbeResult(1006, ChannelProbeHistory{
		ChannelID: 9999,
		Success:   true,
		CheckedAt: int64(channelProbeHistoryRetention/time.Second) + 10,
	}))

	var stored []ChannelProbeHistory
	require.NoError(t, db.Order("id ASC").Find(&stored).Error)
	require.Len(t, stored, 1)
	assert.Equal(t, 1006, stored[0].ChannelID)
}

func TestChannelProbeStateDistinguishesMissingSamples(t *testing.T) {
	db := setupChannelProbeTestDB(t)
	require.NoError(t, db.Create(&ChannelProbeState{ChannelID: 1010, LastProbeAt: 200}).Error)
	state, err := GetChannelProbeState(1010)
	require.NoError(t, err)
	assert.EqualValues(t, 200, state.LastProbeAt)
	state, err = GetChannelProbeState(1012)
	require.NoError(t, err)
	assert.Equal(t, 1012, state.ChannelID)
	assert.Zero(t, state.LastProbeAt)
}

func TestChannelProbeSettingsKeepPeriodAndRetryDefaultsSeparate(t *testing.T) {
	retries := 0
	channel := &Channel{
		ProbePeriodMinutes: 3,
		UpstreamMaxRetries: &retries,
	}
	assert.Equal(t, 3, channel.GetProbePeriodMinutes())
	assert.Zero(t, channel.GetUpstreamMaxRetries())

	channel.ProbePeriodMinutes = 0
	channel.UpstreamMaxRetries = nil
	assert.Equal(t, 5, channel.GetProbePeriodMinutes())
	assert.Zero(t, channel.GetUpstreamMaxRetries())
	assert.Equal(t, 1000, channel.GetMaxConcurrency())
	maxConcurrency := 7
	channel.MaxConcurrency = &maxConcurrency
	assert.Equal(t, maxConcurrency, channel.GetMaxConcurrency())
	maxConcurrency = 0
	assert.Equal(t, 1000, channel.GetMaxConcurrency())

	falseValue := false
	trueValue := true
	assert.False(t, channel.ShouldAutoProbe())
	channel.AutoProbeEnabled = &trueValue
	assert.True(t, channel.ShouldAutoProbe())
	channel.AutoProbeEnabled = &falseValue
	assert.False(t, channel.ShouldAutoProbe())
}

func TestHasEnabledKeyTreatsMissingMultiKeyStatusAsEnabled(t *testing.T) {
	channel := &Channel{
		Key: "first\nsecond",
		ChannelInfo: ChannelInfo{
			IsMultiKey:         true,
			MultiKeyStatusList: map[int]int{1: common.ChannelStatusAutoDisabled},
		},
	}

	assert.True(t, channel.HasEnabledKey())

	channel.ChannelInfo.MultiKeyStatusList[0] = common.ChannelStatusAutoDisabled
	assert.False(t, channel.HasEnabledKey())
}

func TestRollingProbeStatsDistinguishNoSampleAcrossDaylightSaving(t *testing.T) {
	setupConsoleSources(t, false)
	location, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	for _, now := range []time.Time{
		time.Date(2026, time.March, 8, 12, 0, 0, 0, location),
		time.Date(2026, time.November, 1, 12, 0, 0, 0, location),
	} {
		end := now.Unix()
		start := end - 86400
		require.NoError(t, DB.Create(&[]ChannelProbeHistory{
			{ChannelID: 1004, Success: true, CheckedAt: start - 1},
			{ChannelID: 1004, Success: true, CheckedAt: start},
			{ChannelID: 1004, Success: false, CheckedAt: end - 1},
			{ChannelID: 1004, Success: true, CheckedAt: end},
		}).Error)
		rates, samples, err := last24hChannelProbeStats([]int{1004, 1005}, now)
		require.NoError(t, err)
		assert.Equal(t, 50.0, rates[1004])
		assert.Equal(t, 2, samples[1004])
		assert.Zero(t, samples[1005])
		assert.NotContains(t, rates, 1005)
	}
}

func readProbeLease(t *testing.T, db *gorm.DB, channelID int) int64 {
	t.Helper()
	var state ChannelProbeState
	require.NoError(t, db.First(&state, "channel_id = ?", channelID).Error)
	return state.LeaseUntil
}
