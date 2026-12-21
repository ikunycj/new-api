package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEligibleChannelsLoadProbeRatesWithoutMemoryCache(t *testing.T) {
	setupConsoleSources(t, false)
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}, &ChannelProbeHistory{}, &Log{}))
	for _, table := range []string{"channel_probe_histories", "logs", "abilities", "channels"} {
		require.NoError(t, DB.Exec("DELETE FROM "+table).Error)
	}
	t.Cleanup(func() {
		for _, table := range []string{"channel_probe_histories", "logs", "abilities", "channels"} {
			_ = DB.Exec("DELETE FROM " + table).Error
		}
	})

	require.NoError(t, DB.Create(&PricingGroup{Id: 1, Name: "probe", GroupType: "normal", Enabled: true}).Error)

	channels := []Channel{
		{Id: 94001, Name: "probe-low", Key: "probe-low", Models: "shared-model", Group: "1", Status: common.ChannelStatusEnabled},
		{Id: 94002, Name: "probe-high", Key: "probe-high", Models: "shared-model", Group: "1", Status: common.ChannelStatusEnabled},
	}
	require.NoError(t, DB.Create(&channels).Error)
	for index := range channels {
		require.NoError(t, channels[index].UpdateAbilities(DB))
	}
	now := time.Now()
	recent, old := now.Add(-time.Hour).Unix(), now.Add(-25*time.Hour).Unix()
	require.NoError(t, DB.Create(&[]ChannelProbeHistory{
		{ChannelID: channels[0].Id, Success: false, CheckedAt: recent},
		{ChannelID: channels[1].Id, Success: true, CheckedAt: recent},
		{ChannelID: channels[1].Id, Success: false, CheckedAt: old},
	}).Error)
	require.NoError(t, recordUsage(&Log{ChannelId: channels[1].Id, Type: LogTypeConsume, CreatedAt: recent, IsStream: true}, UsageCustomer, "", map[string]any{"frt": 120.5}))
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { common.MemoryCacheEnabled = originalMemoryCacheEnabled })

	eligible, err := GetEligibleChannels("1", "shared-model", "", nil)
	require.NoError(t, err)
	require.Len(t, eligible, 2)
	assert.Equal(t, 1, eligible[0].Last24hProbeSampleCount)
	assert.Zero(t, eligible[0].Last24hProbeSuccessRate)
	assert.Equal(t, float64(100), eligible[1].Last24hProbeSuccessRate)
	assert.InDelta(t, 120.5, eligible[1].Last24hAverageTTFTMs, 0.000001)
	assert.Zero(t, eligible[0].Last24hAverageTTFTMs)
}

func TestMemoryChannelCacheLoadsRollingHealthMetrics(t *testing.T) {
	setupConsoleSources(t, false)
	const channelID = 94005
	group := "2"
	modelName := "ttft-model"
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}, &Log{}))
	_ = DB.Where("channel_id = ?", channelID).Delete(&Ability{}).Error
	_ = DB.Where("channel_id = ?", channelID).Delete(&Log{}).Error
	_ = DB.Where("id = ?", channelID).Delete(&Channel{}).Error

	require.NoError(t, DB.Create(&PricingGroup{Id: 2, Name: "probe", GroupType: "normal", Enabled: true}).Error)

	channel := &Channel{
		Id:     channelID,
		Name:   "ttft-cache",
		Key:    "ttft-cache-key",
		Models: modelName,
		Group:  group,
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, DB.Create(channel).Error)
	require.NoError(t, DB.Create(&Ability{
		Group:     group,
		Model:     modelName,
		ChannelId: channelID,
		Enabled:   true,
	}).Error)
	now := time.Now()
	recent, old := now.Add(-time.Hour).Unix(), now.Add(-25*time.Hour).Unix()
	require.NoError(t, DB.Create(&[]ChannelProbeHistory{
		{ChannelID: channelID, Success: true, CheckedAt: recent},
		{ChannelID: channelID, Success: false, CheckedAt: old},
	}).Error)
	require.NoError(t, recordUsage(&Log{ChannelId: channelID, Type: LogTypeConsume, CreatedAt: recent, IsStream: true}, UsageCustomer, "", map[string]any{"frt": 100.0}))
	require.NoError(t, recordUsage(&Log{ChannelId: channelID, Type: LogTypeConsume, CreatedAt: old, IsStream: true}, UsageCustomer, "", map[string]any{"frt": 900.0}))
	require.NoError(t, RecordChannelTestSample(channelID, UsageManual, time.Now().UnixMilli(), 70))
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() {
		_ = DB.Where("channel_id = ?", channelID).Delete(&Ability{}).Error
		_ = DB.Where("channel_id = ?", channelID).Delete(&Log{}).Error
		_ = DB.Where("id = ?", channelID).Delete(&Channel{}).Error
		common.MemoryCacheEnabled = true
		InitChannelCache()
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
	})

	InitChannelCache()
	eligible, err := GetEligibleChannels(group, modelName, "", nil)
	require.NoError(t, err)
	require.Len(t, eligible, 1)
	assert.Equal(t, 1, eligible[0].Last24hProbeSampleCount)
	assert.Equal(t, 100.0, eligible[0].Last24hProbeSuccessRate)
	assert.Equal(t, 100.0, eligible[0].Last24hAverageTTFTMs)
	assert.InDelta(t, 70, eligible[0].LastTestTTFTMs, 0.000001)
}

func TestMemoryChannelCacheHonorsDisabledAbilities(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}))
	for _, table := range []string{"abilities", "channels"} {
		require.NoError(t, DB.Exec("DELETE FROM "+table).Error)
	}
	t.Cleanup(func() {
		for _, table := range []string{"abilities", "channels"} {
			_ = DB.Exec("DELETE FROM " + table).Error
		}
		InitChannelCache()
	})

	channel := &Channel{
		Id:     94004,
		Name:   "disabled-ability",
		Key:    "disabled-ability-key",
		Models: "shared-model",
		Group:  "3",
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, DB.Create(channel).Error)
	require.NoError(t, DB.Create(&Ability{
		Group:     "3",
		Model:     "shared-model",
		ChannelId: channel.Id,
		Enabled:   false,
	}).Error)

	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	InitChannelCache()
	t.Cleanup(func() { common.MemoryCacheEnabled = originalMemoryCacheEnabled })

	assert.False(t, IsChannelEnabledForGroupModel("3", "shared-model", channel.Id))
	channels, err := GetEligibleChannels("3", "shared-model", "", nil)
	require.NoError(t, err)
	assert.Empty(t, channels)
}
