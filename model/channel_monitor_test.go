package model

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newTestChannelMonitor(pricingGroup string) *ChannelMonitor {
	return &ChannelMonitor{
		PricingGroup:             pricingGroup,
		TestModel:                "gpt-test",
		IntervalSeconds:          60,
		TimeoutSeconds:           15,
		Enabled:                  true,
		AvailabilityBoostPercent: 12.5,
	}
}

func TestChannelMonitorIsOwnedByUniquePricingGroup(t *testing.T) {
	truncateTables(t)

	monitor := newTestChannelMonitor("5")
	require.NoError(t, CreateChannelMonitor(monitor))

	persisted, err := GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Equal(t, "5", persisted.PricingGroup)
	assert.Equal(t, "gpt-test", persisted.TestModel)

	duplicate := newTestChannelMonitor("5")
	require.Error(t, CreateChannelMonitor(duplicate))
}

func TestChannelMonitorAvailabilityAndRecentHistory(t *testing.T) {
	truncateTables(t)

	monitor := newTestChannelMonitor("6")
	require.NoError(t, CreateChannelMonitor(monitor))

	results := []*ChannelMonitorHistory{
		{MonitorId: monitor.Id, Success: true, LatencyMs: 100, StatusCode: 200, CheckedAt: 1000},
		{MonitorId: monitor.Id, Success: false, LatencyMs: 200, StatusCode: 500, CheckedAt: 1100},
		{MonitorId: monitor.Id, Success: true, LatencyMs: 150, StatusCode: 200, CheckedAt: 1200},
	}
	for _, result := range results {
		require.NoError(t, DB.Create(result).Error)
	}

	availability, err := GetChannelMonitorAvailability(monitor.Id, 900)
	require.NoError(t, err)
	require.NotNil(t, availability)
	assert.Equal(t, 66.67, *availability)

	history, err := ListChannelMonitorHistory(monitor.Id, 2)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, int64(1200), history[0].CheckedAt)
	assert.Equal(t, int64(1100), history[1].CheckedAt)
}

func TestClaimDueChannelMonitorsOnlyClaimsOncePerLease(t *testing.T) {
	truncateTables(t)

	now := int64(2000)
	monitor := newTestChannelMonitor("7")
	monitor.NextCheckAt = &now
	require.NoError(t, CreateChannelMonitor(monitor))

	first, err := ClaimDueChannelMonitors(now, 180, 10)
	require.NoError(t, err)
	require.Len(t, first, 1)
	assert.Equal(t, monitor.Id, first[0].Id)
	require.NotNil(t, first[0].LeaseExpiresAt)
	assert.Equal(t, int64(2180), *first[0].LeaseExpiresAt)

	second, err := ClaimDueChannelMonitors(now, 180, 10)
	require.NoError(t, err)
	assert.Empty(t, second)
}

func TestUpdateChannelMonitorSettings(t *testing.T) {
	truncateTables(t)

	monitor := newTestChannelMonitor("8")
	require.NoError(t, CreateChannelMonitor(monitor))

	monitor.AvailabilityBoostPercent = 7.75
	require.NoError(t, UpdateChannelMonitor(monitor))

	updated, err := GetChannelMonitorByID(monitor.Id)
	require.NoError(t, err)
	assert.Equal(t, 7.75, updated.AvailabilityBoostPercent)
}

func TestDeletePricingGroupMonitorsRemovesOwnedHistory(t *testing.T) {
	truncateTables(t)

	kept := newTestChannelMonitor("1")
	removed := newTestChannelMonitor("2")
	require.NoError(t, CreateChannelMonitor(kept))
	require.NoError(t, CreateChannelMonitor(removed))
	require.NoError(t, DB.Create(&[]ChannelMonitorHistory{
		{MonitorId: kept.Id, Success: true, CheckedAt: 1000},
		{MonitorId: removed.Id, Success: false, CheckedAt: 1000},
	}).Error)

	require.NoError(t, DB.Transaction(func(tx *gorm.DB) error {
		return deletePricingGroupMonitors(tx, 2)
	}))

	_, err := GetChannelMonitorByID(kept.Id)
	require.NoError(t, err)
	_, err = GetChannelMonitorByID(removed.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var keptHistoryCount int64
	require.NoError(t, DB.Model(&ChannelMonitorHistory{}).Where("monitor_id = ?", kept.Id).Count(&keptHistoryCount).Error)
	assert.Equal(t, int64(1), keptHistoryCount)
	var removedHistoryCount int64
	require.NoError(t, DB.Model(&ChannelMonitorHistory{}).Where("monitor_id = ?", removed.Id).Count(&removedHistoryCount).Error)
	assert.Zero(t, removedHistoryCount)
}

func TestDeletePricingGroupRemovesOwnedMonitorAndHistory(t *testing.T) {
	setupPricingGroupDB(t)

	kept := newTestChannelMonitor("1")
	removed := newTestChannelMonitor("2")
	require.NoError(t, CreateChannelMonitor(kept))
	require.NoError(t, CreateChannelMonitor(removed))
	require.NoError(t, DB.Create(&[]ChannelMonitorHistory{
		{MonitorId: kept.Id, Success: true, CheckedAt: 1000},
		{MonitorId: removed.Id, Success: false, CheckedAt: 1000},
	}).Error)

	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	*catalog.Groups[0].Enabled = false
	_, err = SavePricingGroup(catalog.Groups[0])
	require.NoError(t, err)
	_, err = DeletePricingGroup(2)
	require.NoError(t, err)
	require.NoError(t, loadOptionsFromDatabase())
	assert.True(t, ratio_setting.ContainsGroupRatio("1"))
	assert.False(t, ratio_setting.IsPricingGroupEnabled("1"))
	assert.False(t, ratio_setting.ContainsGroupRatio("2"))

	_, err = GetChannelMonitorByID(kept.Id)
	require.NoError(t, err)
	_, err = GetChannelMonitorByID(removed.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var keptHistoryCount int64
	require.NoError(t, DB.Model(&ChannelMonitorHistory{}).Where("monitor_id = ?", kept.Id).Count(&keptHistoryCount).Error)
	assert.Equal(t, int64(1), keptHistoryCount)
	var removedHistoryCount int64
	require.NoError(t, DB.Model(&ChannelMonitorHistory{}).Where("monitor_id = ?", removed.Id).Count(&removedHistoryCount).Error)
	assert.Zero(t, removedHistoryCount)
}

func TestClaimChannelMonitorUserTestEnforcesSharedCooldown(t *testing.T) {
	truncateTables(t)

	monitor := newTestChannelMonitor("11")
	require.NoError(t, CreateChannelMonitor(monitor))

	claimed, err := ClaimChannelMonitorUserTest(monitor.Id, 100, 125)
	require.NoError(t, err)
	assert.True(t, claimed)

	claimed, err = ClaimChannelMonitorUserTest(monitor.Id, 110, 135)
	require.NoError(t, err)
	assert.False(t, claimed)

	require.NoError(t, CompleteChannelMonitorUserTest(monitor.Id, 120))
	claimed, err = ClaimChannelMonitorUserTest(monitor.Id, 119, 144)
	require.NoError(t, err)
	assert.False(t, claimed)

	claimed, err = ClaimChannelMonitorUserTest(monitor.Id, 120, 145)
	require.NoError(t, err)
	assert.True(t, claimed)
}

func TestCreatePricingGroupWithMonitorPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	group := catalog.Groups[0]
	group.ID = 0
	group.Name = "监控新分组"
	group.Monitor = &ChannelMonitorSettings{TestModel: "test-a", Enabled: true}
	_, err = SavePricingGroup(group)
	require.Error(t, err)

	group.Monitor.IntervalSeconds = 60
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	var created PricingGroup
	require.NoError(t, DB.Where("name = ?", group.Name).First(&created).Error)
	monitors, err := ListChannelMonitors(true)
	require.NoError(t, err)
	require.Len(t, monitors, 1)
	assert.Equal(t, created.Id, monitors[0].PricingGroupID)
	assert.Equal(t, "test-a", monitors[0].TestModel)
	assert.NotNil(t, monitors[0].NextCheckAt)
}

func TestPricingGroupMonitorAtomicSavePostgres(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	group := catalog.Groups[0]
	group.Name = "标准"
	group.Monitor = &ChannelMonitorSettings{TestModel: " test-a ", IntervalSeconds: 60, TimeoutSeconds: 15, CreatedBy: 8, Enabled: true}
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	list, err := ListChannelMonitors(true)
	require.NoError(t, err)
	require.Len(t, list, 1)
	first := list[0]
	assert.Equal(t, group.ID, first.PricingGroupID)
	assert.Equal(t, "test-a", first.TestModel)
	require.NotNil(t, first.NextCheckAt)
	require.NoError(t, DB.Create(&ChannelMonitorHistory{MonitorId: first.Id, Success: true, CheckedAt: 100}).Error)
	group.Name = "不应生效"
	group.Monitor.IntervalSeconds = 0
	_, err = SavePricingGroup(group)
	require.Error(t, err)
	loaded, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Equal(t, "标准", loaded.Groups[0].Name)
	group = loaded.Groups[0]
	group.Monitor = &ChannelMonitorSettings{TestModel: "test-b", IntervalSeconds: 300, TimeoutSeconds: 20, CreatedBy: 9, Enabled: false}
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	list, err = ListChannelMonitors(true)
	require.NoError(t, err)
	assert.Empty(t, list)
	claimed, err := ClaimChannelMonitorUserTest(first.Id, 111, 222)
	require.NoError(t, err)
	assert.False(t, claimed)
	list, err = ListChannelMonitors(false)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, first.Id, list[0].Id)
	assert.Equal(t, 8, list[0].CreatedBy)
	assert.Equal(t, "test-b", list[0].TestModel)
	assert.Nil(t, list[0].NextCheckAt)
	latest, err := GetLatestChannelMonitorHistory(first.Id)
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.True(t, latest.Success)
	group.Monitor.Enabled = true
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	require.NoError(t, DB.Model(&ChannelMonitor{}).Where("id = ?", first.Id).UpdateColumn("next_check_at", 999).Error)
	group.Monitor = nil
	group.Name = "新名称"
	_, err = SavePricingGroup(group)
	require.NoError(t, err)
	list, err = ListChannelMonitors(true)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].NextCheckAt)
	assert.EqualValues(t, 999, *list[0].NextCheckAt)
}
