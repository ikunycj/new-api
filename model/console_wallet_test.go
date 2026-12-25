package model

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsoleWalletLiveCorrection(t *testing.T) {
	setupConsoleSources(t, true)
	day := usageTestDay()
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "active", Key: "fixture", Status: common.ChannelStatusEnabled}).Error)
	orders := []TopUp{
		{TradeNo: "one", Status: common.TopUpStatusSuccess, PaidCents: 1234, Money: 40, CreateTime: day + 1, PaymentMethod: "stripe"},
		{TradeNo: "two", Status: common.TopUpStatusSuccess, PaidCents: 300, CreateTime: day + 2, PaymentMethod: PaymentMethodBalance},
		{TradeNo: "three", Status: common.TopUpStatusSuccess, Money: 12, CreateTime: day - 1, CompleteTime: day + 1, PaymentMethod: "stripe"},
	}
	require.NoError(t, DB.Create(&orders).Error)
	wallet, err := readConsoleWallet(DB, day, day+900)
	require.NoError(t, err)
	assert.InDelta(t, 24.34, wallet.Amount, 0.0001)
	assert.EqualValues(t, 2, wallet.OrderCount)
	require.NoError(t, DB.Model(&orders[0]).Update("status", "cancelled").Error)
	stats, err := readConsoleOverview(t.Context(), day, day+900)
	require.NoError(t, err)
	assert.Equal(t, 12.0, stats.Revenue.Amount)
	assert.EqualValues(t, 1, stats.Revenue.OrderCount)
	assert.Equal(t, "pending", stats.Coverage.Status)
	assert.EqualValues(t, 1, stats.Channels.Enabled)

	stats, err = readConsoleOverview(t.Context(), day-900, day)
	require.NoError(t, err)
	assert.Equal(t, "missing", stats.Coverage.Status)
	assert.Contains(t, stats.Coverage.Reason, "统计起点")
	assert.EqualValues(t, 1, stats.Channels.Enabled)

	require.NoError(t, LOG_DB.Migrator().DropTable(&usageProgress{}))
	stats, err = readConsoleOverview(t.Context(), day, day+900)
	require.NoError(t, err)
	assert.Equal(t, "unavailable", stats.Coverage.Status)
	assert.EqualValues(t, 1, stats.Channels.Enabled)
	assert.Equal(t, 12.0, stats.Revenue.Amount)
	assert.Nil(t, stats.EstimatedNetProfitQuota)
}

func TestSplitOverviewReleasesMainConnectionBeforeWaitingForLogs(t *testing.T) {
	setupConsoleSources(t, true)
	mainPool, err := DB.DB()
	require.NoError(t, err)
	logs, err := LOG_DB.DB()
	require.NoError(t, err)
	mainPool.SetMaxOpenConns(1)
	logs.SetMaxOpenConns(1)

	// A chart holds the last log connection and needs a username while an
	// overview is queued for the log database. Both reads must finish.
	chart, err := logs.Conn(t.Context())
	require.NoError(t, err)
	defer chart.Close()
	waits := logs.Stats().WaitCount
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	day := usageTestDay()
	go func() {
		_, err := readConsoleOverview(ctx, day, day+900)
		done <- err
	}()
	require.Eventually(t, func() bool { return logs.Stats().WaitCount > waits }, 3*time.Second, time.Millisecond)
	_, err = usageUserIDs(DB.WithContext(ctx), "alice")
	require.NoError(t, err)
	require.NoError(t, chart.Close())
	require.NoError(t, <-done)
}
