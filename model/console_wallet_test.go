package model

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Snapshot tests need independent commits. The ordinary analytics fixture
// rolls back a single outer transaction and cannot exercise that ordering.
func setupConsoleWalletDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL wallet rollup tests")
	}
	schema := fmt.Sprintf("console_wallet_test_%d", time.Now().UnixNano())
	previous := DB
	previousType := common.MainDatabaseType()
	common.SetMainDatabaseType(common.DatabaseTypePostgreSQL)
	t.Cleanup(func() {
		DB = previous
		common.SetMainDatabaseType(previousType)
	})
	connections := make([]*gorm.DB, 2)
	for i := range connections {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		require.NoError(t, err)
		pool, err := db.DB()
		require.NoError(t, err)
		pool.SetMaxOpenConns(1)
		t.Cleanup(func() { assert.NoError(t, pool.Close()) })
		if i == 0 {
			require.NoError(t, db.Exec(`CREATE SCHEMA `+schema).Error)
			t.Cleanup(func() { assert.NoError(t, db.Exec(`DROP SCHEMA `+schema+` CASCADE`).Error) })
		}
		require.NoError(t, db.Exec(`SET search_path TO `+schema).Error)
		connections[i] = db
	}
	DB = connections[0]
	require.NoError(t, DB.AutoMigrate(&TopUp{}, &User{}, &Token{}))
	return connections[1]
}

func TestConsoleWalletRollup(t *testing.T) {
	reader := setupConsoleWalletDB(t)
	ctx := context.Background()
	day := time.Date(2026, 1, 12, 0, 0, 0, 0, time.Local).Unix()
	next := nextLocalDay(day)
	require.NoError(t, DB.Exec(`ALTER TABLE top_ups DROP COLUMN rollup_xid`).Error)
	require.NoError(t, DB.Exec(`INSERT INTO top_ups (trade_no, create_time, money, status) VALUES ('legacy', ?, 12.3456, ?)`, day+25, common.TopUpStatusSuccess).Error)
	require.NoError(t, migrateConsoleWallet(DB))
	require.NoError(t, DB.AutoMigrate(&TopUp{}, &User{}, &Token{}))
	require.NoError(t, migrateConsoleWallet(DB))
	var legacyUnmarked bool
	require.NoError(t, DB.Raw(`SELECT rollup_xid IS NULL FROM top_ups WHERE trade_no = 'legacy'`).Scan(&legacyUnmarked).Error)
	assert.True(t, legacyUnmarked)
	coverage, err := consoleWalletCoverage(DB)
	require.NoError(t, err)
	assert.Zero(t, coverage.CompleteBefore)
	assert.False(t, coverage.Correcting)

	order := TopUp{TradeNo: "paid", Status: common.TopUpStatusSuccess, PaidCents: 10000, Money: 1, CreateTime: day, CompleteTime: day + 3600}
	require.NoError(t, order.Insert())
	require.NoError(t, DB.Create(&[]TopUp{
		{TradeNo: "balance", Status: common.TopUpStatusSuccess, PaymentMethod: PaymentMethodBalance, Money: 9, CreateTime: day},
		{TradeNo: "pending", Status: common.TopUpStatusPending, Money: 42, CreateTime: day},
		{TradeNo: "empty", Status: common.TopUpStatusSuccess, CreateTime: day},
		{TradeNo: "future", Status: common.TopUpStatusSuccess, PaidCents: 232, CompleteTime: next + 910},
	}).Error)
	require.NoError(t, runConsoleWallet(ctx, next))
	got, err := readConsoleWallet(DB, day, next)
	require.NoError(t, err)
	assert.Equal(t, AdminConsoleRevenueStats{Today: 112.3456, Month: 112.3456, Total: 112.3456, OrderCount: 2}, got)
	coverage, err = consoleWalletCoverage(DB)
	require.NoError(t, err)
	assert.Equal(t, next, coverage.CompleteBefore)
	assert.False(t, coverage.Correcting)

	// A move into an open slice keeps the previous contribution until due.
	require.NoError(t, DB.Where("trade_no = ?", order.TradeNo).First(&order).Error)
	require.NotZero(t, order.RollupXID)
	order.CompleteTime = next + 300
	require.NoError(t, order.Update())
	require.NoError(t, runConsoleWallet(ctx, next))
	coverage, err = consoleWalletCoverage(DB)
	require.NoError(t, err)
	assert.True(t, coverage.Correcting)
	old := reader.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	require.NoError(t, old.Error)
	defer old.Rollback()
	got, err = readConsoleWallet(old, day+3600, day+4500)
	require.NoError(t, err)
	assert.Equal(t, int64(1), got.OrderCount)
	assert.Equal(t, 100.0, got.Today)
	require.NoError(t, runConsoleWallet(ctx, next+900))
	got, err = readConsoleWallet(old, day, next)
	require.NoError(t, err)
	assert.Equal(t, 112.3456, got.Today)
	got, err = readConsoleWallet(DB, day, next)
	require.NoError(t, err)
	assert.Equal(t, 12.3456, got.Today)
	assert.Equal(t, int64(1), got.OrderCount)
	got, err = readConsoleWallet(DB, day+900, next+900)
	require.NoError(t, err)
	assert.Equal(t, 100.0, got.Today)
	assert.Equal(t, int64(1), got.OrderCount)
	coverage, err = consoleWalletCoverage(DB)
	require.NoError(t, err)
	assert.False(t, coverage.Correcting)

	// A saved order can change several times between two publications.
	order.PaidCents = 10500
	require.NoError(t, order.Update())
	order.Status = common.TopUpStatusPending
	require.NoError(t, order.Update())
	require.NoError(t, runConsoleWallet(ctx, next+1800))
	require.NoError(t, runConsoleWallet(ctx, next+1800))
	got, err = readConsoleWallet(DB, next, next+1800)
	require.NoError(t, err)
	assert.Equal(t, 2.32, got.Today)
	assert.Equal(t, int64(1), got.OrderCount)
}

func TestConsoleWalletLateCommit(t *testing.T) {
	writer := setupConsoleWalletDB(t)
	require.NoError(t, migrateConsoleWallet(DB))
	ctx := context.Background()
	day := time.Date(2026, 1, 12, 0, 0, 0, 0, time.Local).Unix()
	late := writer.Begin()
	require.NoError(t, late.Error)
	defer late.Rollback()
	require.NoError(t, late.Create(&TopUp{TradeNo: "late", Status: common.TopUpStatusSuccess, PaidCents: 200, CompleteTime: day + 10}).Error)
	require.NoError(t, DB.Create(&TopUp{TradeNo: "early", Status: common.TopUpStatusSuccess, PaidCents: 300, CompleteTime: day + 20}).Error)
	require.NoError(t, runConsoleWallet(ctx, day+900))
	got, err := readConsoleWallet(DB, day, day+900)
	require.NoError(t, err)
	assert.Equal(t, 3.0, got.Today)
	require.NoError(t, late.Commit().Error)
	require.NoError(t, runConsoleWallet(ctx, day+1800))
	require.NoError(t, runConsoleWallet(ctx, day+2700))
	got, err = readConsoleWallet(DB, day, day+2700)
	require.NoError(t, err)
	assert.Equal(t, 5.0, got.Today)
	assert.Equal(t, int64(2), got.OrderCount)
}

func TestConsoleWalletResume(t *testing.T) {
	setupConsoleWalletDB(t)
	require.NoError(t, migrateConsoleWallet(DB))
	ctx := context.Background()
	day := time.Date(2026, 1, 12, 0, 0, 0, 0, time.Local).Unix()
	const insertPage = `INSERT INTO top_ups (trade_no, status, paid_cents, create_time)
		SELECT ?::text || i, ?, 100, ? FROM generate_series(1, ?) i`
	require.NoError(t, DB.Exec(insertPage, "baseline", common.TopUpStatusSuccess, day, consoleWalletPageSize+1).Error)
	// Commit one private page to reproduce a restart partway through backfill.
	require.NoError(t, DB.Transaction(func(tx *gorm.DB) error {
		state := consoleWalletState{ID: 1, BaselineMax: consoleWalletPageSize + 1}
		if err := tx.Raw(`SELECT txid_current_snapshot()::text`).Scan(&state.Snapshot).Error; err != nil {
			return err
		}
		_, err := advanceConsoleWallet(tx, &state, day+900)
		if err != nil {
			return err
		}
		return tx.Create(&state).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead}))
	got, err := readConsoleWallet(DB, day, day+900)
	require.NoError(t, err)
	assert.Zero(t, got.OrderCount)
	var order TopUp
	require.NoError(t, DB.First(&order, 1).Error)
	order.CompleteTime = day + 900
	require.NoError(t, order.Update())
	require.NoError(t, runConsoleWallet(ctx, day+900))
	got, err = readConsoleWallet(DB, day, day+900)
	require.NoError(t, err)
	assert.Equal(t, int64(consoleWalletPageSize), got.OrderCount)
	assert.Equal(t, float64(consoleWalletPageSize), got.Today)
	// All these new IDs share a transaction, spanning two keyset pages.
	require.NoError(t, DB.Exec(insertPage, "delta", common.TopUpStatusSuccess, day+900, consoleWalletPageSize+1).Error)
	require.NoError(t, runConsoleWallet(ctx, day+1800))
	got, err = readConsoleWallet(DB, day, day+1800)
	require.NoError(t, err)
	assert.Equal(t, int64(2*(consoleWalletPageSize+1)), got.OrderCount)
	assert.Equal(t, float64(2*(consoleWalletPageSize+1)), got.Today)
}
