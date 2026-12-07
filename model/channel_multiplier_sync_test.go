package model

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelMultiplierSyncScheduleAndPersistence(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Channel{})
	ctx := context.Background()
	now := time.Now().Unix()
	channels := []Channel{
		{Id: 1, Key: "old", PriceMultiplier: 2, PriceMultiplierAutoSync: true, PriceMultiplierCheckedAt: now - 3601},
		{Id: 2, PriceMultiplierAutoSync: true, PriceMultiplierCheckedAt: now - 60},
		{Id: 3},
	}
	require.NoError(t, DB.Create(&channels).Error)
	ids, err := DueChannelMultiplierSyncs(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, []int{1}, ids)
	saved, err := channels[0].SaveMultiplierSync(ctx, 0, "无消费记录")
	require.NoError(t, err)
	assert.True(t, saved)
	ch, err := GetChannelById(1, true)
	require.NoError(t, err)
	assert.Equal(t, 2.0, ch.PriceMultiplier)
	assert.Equal(t, "无消费记录", ch.PriceMultiplierSyncError)
	saved, err = ch.SaveMultiplierSync(ctx, 0.8, "")
	require.NoError(t, err)
	assert.True(t, saved)
	updated, err := GetChannelById(1, true)
	require.NoError(t, err)
	assert.Equal(t, 0.8, updated.PriceMultiplier)
	assert.Empty(t, updated.PriceMultiplierSyncError)
	require.NoError(t, DB.Model(updated).Update("price_multiplier_auto_sync", false).Error)
	saved, err = updated.SaveMultiplierSync(ctx, 3, "")
	require.NoError(t, err)
	assert.False(t, saved)
	updated, err = GetChannelById(1, true)
	require.NoError(t, err)
	assert.Equal(t, 0.8, updated.PriceMultiplier)
}
