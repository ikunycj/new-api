package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSumUsedQuotaAggregatesCacheHitRateFromEligibleLogs(t *testing.T) {
	setupConsoleSources(t, true)
	now := time.Now().Unix()
	for _, log := range []Log{
		{
			UserId:              7,
			Type:                LogTypeConsume,
			CreatedAt:           now,
			InputTokensTotal:    100,
			CacheReadTokens:     40,
			CacheWriteTokens:    10,
			CacheStatsAvailable: true,
		},
		{
			UserId:              7,
			Type:                LogTypeConsume,
			CreatedAt:           now,
			InputTokensTotal:    50,
			CacheStatsAvailable: true,
		},
		{
			UserId:           7,
			Type:             LogTypeConsume,
			CreatedAt:        now,
			InputTokensTotal: 100,
			CacheReadTokens:  100,
		},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}

	stat, err := SumUsedQuota(LogTypeConsume, now-1, now+1, "", "", "", 0, "", 0)
	require.NoError(t, err)
	assert.EqualValues(t, 150, stat.CacheInputTokens)
	assert.EqualValues(t, 40, stat.CacheReadTokens)
	assert.EqualValues(t, 10, stat.CacheWriteTokens)
	assert.EqualValues(t, 1, stat.CacheHitRequests)
	assert.EqualValues(t, 2, stat.CacheEligibleRequests)
	assert.InDelta(t, 26.6667, stat.CacheHitRate, 0.0001)
}
