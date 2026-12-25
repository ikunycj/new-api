package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogKeywordSearchMatchesUserEmailAndRemark(t *testing.T) {
	setupConsoleSources(t, true)
	now := time.Now().Unix()
	require.NoError(t, DB.Create(&User{
		Id:       7,
		Username: "alice",
		Password: "password123",
		Email:    "alice@example.com",
		Remark:   "Finance owner",
	}).Error)
	for _, log := range []Log{
		{UserId: 7, Username: "alice", Type: LogTypeConsume, CreatedAt: now, Quota: 42},
		{UserId: 8, Username: "bob", Type: LogTypeConsume, CreatedAt: now, Quota: 100},
	} {
		seedUsage(t, log, UsageCustomer, "", 1)
	}

	logs, total, err := GetAllLogs(LogTypeUnknown, now-1, now+1, "", "finance", "", 0, 20, 0, "", "", "")
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, logs, 1)
	assert.Equal(t, 7, logs[0].UserId)
	assert.Equal(t, 42, logs[0].Quota)

	stat, err := SumUsedQuota(t.Context(), LogStatFilters{StartTimestamp: now - 1, EndTimestamp: now + 1, Keyword: "example.com"})
	require.NoError(t, err)
	assert.EqualValues(t, 42, stat.Quota)
}
