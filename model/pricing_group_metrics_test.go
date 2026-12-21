package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPricingGroupMetricsAggregateUsageAndChannelCounts(t *testing.T) {
	setupConsoleSources(t, false)
	for _, code := range []string{"1", "2"} {
		require.NoError(t, DB.Create(&PricingGroup{Name: code, GroupType: "normal"}).Error)
	}
	now := time.Unix(usageTestDay(), 0).AddDate(0, 0, 2).Add(12 * time.Hour)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	yesterdayStart := todayStart.AddDate(0, 0, -1)

	require.NoError(t, DB.Create(&[]Channel{
		{Name: "shared", Key: "key-1", Group: "1,2", Status: common.ChannelStatusEnabled},
		{Name: "disabled", Key: "key-2", Group: "1", Status: common.ChannelStatusManuallyDisabled},
		{Name: "2", Key: "key-3", Group: "2", Status: common.ChannelStatusEnabled},
	}).Error)
	for _, log := range []Log{
		{Type: LogTypeConsume, Group: "1", CreatedAt: todayStart.Add(time.Hour).Unix(), PromptTokens: 100, CompletionTokens: 20, Quota: 300},
		{Type: LogTypeConsume, Group: "1", CreatedAt: yesterdayStart.Add(time.Hour).Unix(), PromptTokens: 200, CompletionTokens: 50, Quota: 600},
		{Type: LogTypeConsume, Group: "1", CreatedAt: yesterdayStart.AddDate(0, 0, -1).Unix(), PromptTokens: 10, CompletionTokens: 5, Quota: 40},
		{Type: LogTypeConsume, Group: "2", CreatedAt: todayStart.Add(2 * time.Hour).Unix(), PromptTokens: 30, CompletionTokens: 10, Quota: 90},
		{Type: LogTypeError, Group: "1", CreatedAt: todayStart.Add(3 * time.Hour).Unix(), PromptTokens: 999, CompletionTokens: 999, Quota: 999},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}
	for boundary := usageTestDay() + 86400; boundary <= todayStart.Unix()+86400; boundary += 86400 {
		_, err := RunConsoleRollup(t.Context(), boundary)
		require.NoError(t, err)
	}
	require.NoError(t, LOG_DB.Where("created_at < ?", now.Unix()).Delete(&Log{}).Error)

	usage, err := GetPricingGroupUsageAt(now)
	require.NoError(t, err)
	assert.Equal(t, PricingGroupUsage{
		Today:     PricingGroupUsagePeriod{Tokens: 120, Quota: 300},
		Yesterday: PricingGroupUsagePeriod{Tokens: 250, Quota: 600},
		Total:     PricingGroupUsagePeriod{Tokens: 385, Quota: 940},
	}, usage["1"])
	assert.Equal(t, PricingGroupUsagePeriod{Tokens: 40, Quota: 90}, usage["2"].Today)

	channels, err := GetPricingGroupChannelCounts()
	require.NoError(t, err)
	assert.Equal(t, PricingGroupChannelCount{Available: 1, Total: 2}, channels["1"])
	assert.Equal(t, PricingGroupChannelCount{Available: 2, Total: 2}, channels["2"])
}
