package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRankingUsageAcrossLocalDayAndUTCBuckets(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("UTC+8", 8*3600)
	t.Cleanup(func() { time.Local = previous })
	setupConsoleSources(t, true)
	start := usageTestDay()
	for _, entry := range []struct {
		offset int64
		tokens int
	}{
		{1, 1}, {300, 2}, {8 * 3600, 4}, {86400, 8}, {86400 + 3600, 16},
	} {
		seedUsage(t, Log{UserId: 1, ModelName: "m", Type: LogTypeConsume, CreatedAt: start + entry.offset, PromptTokens: entry.tokens}, UsageCustomer, "node", 1)
	}
	end := start + 86400 + 3600 + 300
	for {
		result, err := RunConsoleRollup(t.Context(), end)
		require.NoError(t, err)
		if !result.Pending {
			break
		}
	}
	totals, err := GetRankingQuotaTotals(0, 0)
	require.NoError(t, err)
	assert.Equal(t, []RankingQuotaTotal{{ModelName: "m", TotalTokens: 31}}, totals)
	summary, err := GetUserQuotaSummary(1)
	require.NoError(t, err)
	assert.Equal(t, UserQuotaSummary{TotalRequests: 5, TotalTokens: 31}, summary)
	days, err := GetRankingQuotaBuckets(start, end-1, 86400)
	require.NoError(t, err)
	assert.Equal(t, []RankingQuotaBucket{
		{ModelName: "m", Bucket: start - 16*3600, Tokens: 3},
		{ModelName: "m", Bucket: start + 8*3600, Tokens: 28},
	}, days)
	minutes, err := GetRankingQuotaBuckets(start, start+3599, 300)
	require.NoError(t, err)
	assert.Equal(t, []RankingQuotaBucket{
		{ModelName: "m", Bucket: start, Tokens: 1},
		{ModelName: "m", Bucket: start + 300, Tokens: 2},
	}, minutes)
	totals, err = GetRankingQuotaTotals(start+1, end-2)
	require.NoError(t, err)
	assert.Equal(t, []RankingQuotaTotal{{ModelName: "m", TotalTokens: 14}}, totals)
}
