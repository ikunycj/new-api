package model

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Save includes every field, even when the order was loaded in a different
// transaction. Always ask PostgreSQL for the current writer's transaction ID.
type topUpRollupXID int64

func (topUpRollupXID) GormValue(context.Context, *gorm.DB) clause.Expr {
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		return gorm.Expr("DEFAULT")
	}
	return gorm.Expr("NULL")
}

type consoleWalletState struct {
	ID                 int `gorm:"primaryKey;autoIncrement:false"`
	Snapshot           string
	BaselineMax        int64
	BaselineID         int64
	ScanTo             string
	LastXID            int64 `gorm:"column:last_xid"`
	LastID             int64
	CompleteBefore     int64
	Correcting         bool
	CaptureInterrupted bool
	AccountsAt         int64
	UsersTotal         int64
	KeysTotal          int64
	KeysEnabled        int64
}

func (consoleWalletState) TableName() string { return "console_wallet_state" }

type consoleWalletContribution struct {
	TopUpID    int64           `gorm:"primaryKey;autoIncrement:false"`
	SliceStart int64           `gorm:"not null"`
	DayStart   int64           `gorm:"not null"`
	Amount     decimal.Decimal `gorm:"type:numeric;not null"`
}

func (consoleWalletContribution) TableName() string { return "console_wallet_applied" }

type consoleWalletPending consoleWalletContribution

func (consoleWalletPending) TableName() string { return "console_wallet_pending" }

type consoleWalletSlice struct {
	BucketStart int64           `gorm:"primaryKey;autoIncrement:false"`
	Amount      decimal.Decimal `gorm:"type:numeric;not null"`
	OrderCount  int64           `gorm:"not null"`
}

type consoleWalletDay consoleWalletSlice

type consoleSignupSlice struct {
	BucketStart int64 `gorm:"primaryKey;autoIncrement:false"`
	Users       int64
}

func migrateConsoleWallet(db *gorm.DB) error {
	if err := db.AutoMigrate(&consoleWalletState{}, &consoleWalletContribution{}, &consoleWalletPending{}, &consoleWalletSlice{}, &consoleWalletDay{}, &consoleSignupSlice{}); err != nil {
		return err
	}
	if err := migrateConsoleMarker(db, "top_ups", &consoleWalletState{}); err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_console_wallet_pending_slice ON console_wallet_pending (slice_start)`).Error; err != nil {
		return err
	}
	return db.Exec(`CREATE INDEX IF NOT EXISTS idx_top_ups_rollup_xid_id ON top_ups (rollup_xid, id) WHERE rollup_xid IS NOT NULL`).Error
}

const consoleWalletPageSize = 2000

func runConsoleWallet(ctx context.Context, boundary int64) error {
	if err := checkConsoleMarker(DB.WithContext(ctx), "top_ups", &consoleWalletState{}); err != nil {
		return err
	}
	for page := 0; page < 60; page++ {
		var done bool
		err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var state consoleWalletState
			if err := lockForUpdate(tx).Where("id = 1").Find(&state).Error; err != nil {
				return err
			}
			if state.CaptureInterrupted {
				return errors.New("钱包统计采集中断，需核对历史数据")
			}
			if state.ID == 0 {
				if err := tx.Raw(`SELECT txid_current_snapshot()::text AS snapshot, COALESCE(max(id), 0) AS baseline_max FROM top_ups`).Scan(&state).Error; err != nil {
					return err
				}
				state.ID = 1
				if err := tx.Create(&state).Error; err != nil {
					return err
				}
			}
			if boundary < state.CompleteBefore {
				done = true
				return nil
			}
			var err error
			done, err = advanceConsoleWallet(tx, &state, boundary)
			if err != nil {
				return err
			}
			if done && state.AccountsAt < boundary {
				if err := refreshConsoleAccounts(tx, &state, boundary); err != nil {
					return err
				}
			}
			return tx.Save(&state).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil || done {
			return err
		}
	}
	return nil
}

// Sample current account status once per published boundary. Hard deletes can
// remove the final signup in a historical bucket, so remove vanished keys too.
func refreshConsoleAccounts(tx *gorm.DB, state *consoleWalletState, boundary int64) error {
	const snapshot = `WITH signups AS (
		SELECT COALESCE(created_at - created_at % ?, 0) AS bucket_start, COUNT(*) AS users
		FROM users GROUP BY 1
	), changed AS (
		INSERT INTO console_signup_slices (bucket_start, users)
		SELECT bucket_start, users FROM signups
		ON CONFLICT (bucket_start) DO UPDATE SET users=EXCLUDED.users
		WHERE console_signup_slices.users <> EXCLUDED.users
	), removed AS (
		DELETE FROM console_signup_slices old WHERE NOT EXISTS (
			SELECT 1 FROM signups WHERE bucket_start=old.bucket_start
		)
	)
	SELECT (SELECT COALESCE(SUM(users),0) FROM signups), COUNT(*), COUNT(*) FILTER (WHERE status=?)
	FROM tokens WHERE deleted_at IS NULL`
	if err := tx.Raw(snapshot, consoleSliceSeconds, common.TokenStatusEnabled).Row().Scan(&state.UsersTotal, &state.KeysTotal, &state.KeysEnabled); err != nil {
		return err
	}
	state.AccountsAt = boundary
	return nil
}

type consoleWalletOrder struct {
	ID        int64
	XID       int64 `gorm:"column:rollup_xid"`
	SettledAt int64
	Amount    decimal.Decimal
}

// Pages only write the private projection. If a mutable row changes while
// paging, its new writer is captured by the next pass starting at ScanTo.
func advanceConsoleWallet(tx *gorm.DB, state *consoleWalletState, boundary int64) (bool, error) {
	const columns = `id, rollup_xid,
		CASE WHEN complete_time > 0 THEN complete_time ELSE create_time END AS settled_at,
		CASE WHEN status = ? AND COALESCE(payment_method, '') <> ? AND (paid_cents > 0 OR money > 0)
			THEN CASE WHEN paid_cents > 0 THEN paid_cents::numeric / 100 ELSE money::numeric END
			ELSE 0 END AS amount`
	baseline := state.BaselineID < state.BaselineMax
	currentPass := state.ScanTo == ""
	var orders []consoleWalletOrder
	if baseline {
		if err := tx.Table("top_ups").Select(columns, common.TopUpStatusSuccess, PaymentMethodBalance).
			Where("id > ? AND id <= ?", state.BaselineID, state.BaselineMax).
			Order("id").Limit(consoleWalletPageSize).Scan(&orders).Error; err != nil {
			return false, err
		}
		if len(orders) < consoleWalletPageSize {
			state.BaselineID = state.BaselineMax
		} else {
			state.BaselineID = orders[len(orders)-1].ID
		}
	} else {
		var firstXID, firstID int64
		var snapshot string
		if err := tx.Raw(`SELECT txid_snapshot_xmax(?::txid_snapshot), txid_current_snapshot()::text`, state.Snapshot).
			Row().Scan(&firstXID, &snapshot); err != nil {
			return false, err
		}
		if currentPass {
			state.ScanTo = snapshot
		}
		// A separate lower bound of (0,0) can make PostgreSQL walk the entire
		// index before reaching xmax. Seek to the actual start of this page.
		if state.LastXID >= firstXID {
			firstXID, firstID = state.LastXID, state.LastID
		}
		// Both branches use (rollup_xid,id). A transaction that was still open
		// at the previous snapshot can have a smaller ID than the high bound.
		const changes = `SELECT id, rollup_xid, complete_time, create_time, status, payment_method, paid_cents, money
			FROM top_ups WHERE (rollup_xid, id) > (?, ?)
			AND rollup_xid < txid_snapshot_xmax(?::txid_snapshot)
			AND txid_visible_in_snapshot(rollup_xid, ?::txid_snapshot)`
		query := `SELECT ` + columns + ` FROM (
			(` + changes + ` ORDER BY rollup_xid, id LIMIT ?)
			UNION ALL
			(` + changes + ` AND rollup_xid = ANY(ARRAY(SELECT txid_snapshot_xip(?::txid_snapshot)))
			ORDER BY rollup_xid, id LIMIT ?)
		) changed ORDER BY rollup_xid, id LIMIT ?`
		if err := tx.Raw(query, common.TopUpStatusSuccess, PaymentMethodBalance,
			firstXID, firstID, state.ScanTo, state.ScanTo, consoleWalletPageSize,
			state.LastXID, state.LastID, state.ScanTo, state.ScanTo, state.Snapshot, consoleWalletPageSize,
			consoleWalletPageSize).Scan(&orders).Error; err != nil {
			return false, err
		}
	}

	pending := make([]consoleWalletPending, 0, len(orders))
	for _, order := range orders {
		if baseline && order.Amount.IsZero() {
			continue
		}
		entry := consoleWalletPending{TopUpID: order.ID, Amount: order.Amount}
		if order.Amount.IsPositive() {
			entry.SliceStart = order.SettledAt - order.SettledAt%consoleSliceSeconds
			entry.DayStart = localDayStart(time.Unix(order.SettledAt, 0))
		}
		pending = append(pending, entry)
	}
	if len(pending) != 0 {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "top_up_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"slice_start", "day_start", "amount"}),
		}).Create(&pending).Error; err != nil {
			return false, err
		}
	}
	if baseline {
		// The first generation is private until CompleteBefore is published.
		return false, publishConsoleWallet(tx, boundary, false)
	}
	if len(orders) == consoleWalletPageSize {
		last := orders[len(orders)-1]
		state.LastXID, state.LastID = last.XID, last.ID
		return false, nil
	}
	state.Snapshot, state.ScanTo = state.ScanTo, ""
	state.LastXID, state.LastID = 0, 0
	if !currentPass {
		return false, nil
	}
	if err := publishConsoleWallet(tx, boundary, state.CompleteBefore == 0); err != nil {
		return false, err
	}
	state.CompleteBefore = boundary
	return true, tx.Raw(`SELECT EXISTS(SELECT 1 FROM console_wallet_pending JOIN console_wallet_applied USING (top_up_id))`).Scan(&state.Correcting).Error
}

// An open destination keeps the previous contribution until the move can be
// published atomically. Before the first publication there is no old value to
// retain, so discard any now-obsolete provisional contribution from backfill.
func publishConsoleWallet(tx *gorm.DB, boundary int64, firstPublication bool) error {
	return tx.Exec(`WITH due AS (
		DELETE FROM console_wallet_pending WHERE slice_start < ? RETURNING *
	), changes AS (
		SELECT * FROM due
		UNION ALL
		SELECT top_up_id, 0, 0, 0 FROM console_wallet_pending
		WHERE ? AND slice_start >= ?
	), deltas AS (
		SELECT a.slice_start, a.day_start, -a.amount AS amount, -1 AS orders
		FROM changes c JOIN console_wallet_applied a USING (top_up_id)
		UNION ALL
		SELECT slice_start, day_start, amount, 1 FROM changes WHERE amount > 0
	), removed AS (
		DELETE FROM console_wallet_applied a USING changes c WHERE a.top_up_id = c.top_up_id AND c.amount = 0
	), applied AS (
		INSERT INTO console_wallet_applied (top_up_id, slice_start, day_start, amount)
		SELECT top_up_id, slice_start, day_start, amount FROM changes WHERE amount > 0
		ON CONFLICT (top_up_id) DO UPDATE SET slice_start = excluded.slice_start, day_start = excluded.day_start, amount = excluded.amount
	), slices AS (
		INSERT INTO console_wallet_slices (bucket_start, amount, order_count)
		SELECT slice_start, sum(amount), sum(orders) FROM deltas GROUP BY slice_start
		HAVING sum(amount) <> 0 OR sum(orders) <> 0
		ON CONFLICT (bucket_start) DO UPDATE SET amount = console_wallet_slices.amount + excluded.amount,
			order_count = console_wallet_slices.order_count + excluded.order_count
	)
	INSERT INTO console_wallet_days (bucket_start, amount, order_count)
	SELECT day_start, sum(amount), sum(orders) FROM deltas GROUP BY day_start
	HAVING sum(amount) <> 0 OR sum(orders) <> 0
	ON CONFLICT (bucket_start) DO UPDATE SET amount = console_wallet_days.amount + excluded.amount,
		order_count = console_wallet_days.order_count + excluded.order_count`, boundary, firstPublication, boundary).Error
}

func consoleWalletCoverage(tx *gorm.DB) (consoleWalletState, error) {
	var state consoleWalletState
	err := tx.Select("complete_before", "correcting", "scan_to", "accounts_at", "users_total", "keys_total", "keys_enabled", "capture_interrupted").Where("id = 1").Find(&state).Error
	return state, err
}

// The range API projects all three revenue fields onto the selected window.
func readConsoleWallet(tx *gorm.DB, start, end int64) (AdminConsoleRevenueStats, error) {
	var result AdminConsoleRevenueStats
	if end <= start {
		return result, nil
	}
	firstDay := localDayStart(time.Unix(start, 0))
	if firstDay < start {
		firstDay = nextLocalDay(firstDay)
	}
	lastDay := localDayStart(time.Unix(end, 0))
	if firstDay > lastDay {
		firstDay, lastDay = end, end
	}
	err := tx.Raw(`SELECT COALESCE(sum(amount), 0) AS today, COALESCE(sum(order_count), 0) AS order_count FROM (
		SELECT amount, order_count FROM console_wallet_days WHERE bucket_start >= ? AND bucket_start < ?
		UNION ALL
		SELECT amount, order_count FROM console_wallet_slices WHERE bucket_start >= ? AND bucket_start < ?
		UNION ALL
		SELECT amount, order_count FROM console_wallet_slices WHERE bucket_start >= ? AND bucket_start < ?
	) selected WHERE EXISTS (SELECT 1 FROM console_wallet_state WHERE id = 1 AND complete_before > 0)`,
		firstDay, lastDay, start, firstDay, lastDay, end).Scan(&result).Error
	result.Month, result.Total = result.Today, result.Today
	return result, err
}
