package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const consoleSliceSeconds int64 = 15 * 60

// Snapshot is the last published set of log transactions. ScanTo and the
// keyset cursor identify an immutable batch, even across worker restarts.
type consoleLogState struct {
	ID                 int `gorm:"primaryKey;autoIncrement:false"`
	StartAt            int64
	CompleteBefore     int64
	Snapshot           string
	ScanTo             string
	Target             int64
	CursorTime         int64
	CursorXID          int64 `gorm:"column:cursor_xid"`
	CursorID           int64
	PublishedAt        int64
	CaptureInterrupted bool
}

func (consoleLogState) TableName() string { return "console_log_state" }

// One row per local day for which the channel rollup needs reconciliation.
type consoleDay struct {
	BucketStart int64 `gorm:"primaryKey;autoIncrement:false"`
	Dirty       bool  `gorm:"index:idx_console_dirty_days,where:dirty"`
	Sealed      bool
	Missing     bool
}

type consoleUsageSlice struct {
	BucketStart      int64 `gorm:"primaryKey;autoIncrement:false"`
	ChannelID        int   `gorm:"primaryKey;autoIncrement:false"`
	Success          int64
	Failed           int64
	PromptTokens     int64
	CompletionTokens int64
	CacheInput       int64
	CacheRead        int64
	Quota            int64
	Charged          int64
	Refunded         int64
	BaseUSD          float64 `gorm:"column:base_usd"`
	BaseCNY          float64 `gorm:"column:base_cny"`
	FloatingUSD      float64 `gorm:"column:floating_usd"`
	Incomplete       bool
}

type consoleUsageDay consoleUsageSlice
type consoleUsagePending struct {
	Usage    consoleUsageSlice `gorm:"embedded"`
	DayStart int64
}

func migrateConsoleMain() error {
	if !common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		return nil
	}
	if err := migrateConsoleWallet(DB); err != nil {
		return err
	}
	if os.Getenv("LOG_SQL_DSN") == "" {
		return migrateConsoleLogs(DB)
	}
	return nil
}

func consoleMarkerEnabled(db *gorm.DB, table string) (bool, error) {
	var enabled bool
	err := db.Raw(`SELECT EXISTS (SELECT FROM pg_attribute a JOIN pg_attrdef d
		ON d.adrelid=a.attrelid AND d.adnum=a.attnum
		WHERE a.attrelid=?::regclass AND a.attname='rollup_xid' AND NOT a.attisdropped
		AND pg_get_expr(d.adbin,d.adrelid)='txid_current()')`, table).Scan(&enabled).Error
	return enabled, err
}

// Both names come only from the two schema migrations below. Existing rows
// stay unmarked, avoiding a rewrite when adding the volatile default.
func migrateConsoleMarker(db *gorm.DB, table string, state any) error {
	enabled, err := consoleMarkerEnabled(db, table)
	if err != nil || enabled {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(state).Where("id = 1").Update("capture_interrupted", true).Error; err != nil {
			return err
		}
		if err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN IF NOT EXISTS rollup_xid bigint").Error; err != nil {
			return err
		}
		return tx.Exec("ALTER TABLE " + table + " ALTER COLUMN rollup_xid SET DEFAULT txid_current()").Error
	})
}

// Remember a detected capture gap even after the column default is restored.
// Advancing an old snapshot across the gap would silently miss writes.
func checkConsoleMarker(db *gorm.DB, table string, state any) error {
	enabled, err := consoleMarkerEnabled(db, table)
	if err != nil || enabled {
		return err
	}
	err = db.Model(state).Where("id=1").Update("capture_interrupted", true).Error
	return errors.Join(fmt.Errorf("%s 统计采集标记异常，需核对历史数据", table), err)
}

func migrateConsoleLogs(db *gorm.DB) error {
	if err := db.AutoMigrate(&consoleLogState{}, &consoleDay{}, &consoleUsageSlice{}, &consoleUsageDay{}, &consoleUsagePending{}); err != nil {
		return err
	}
	if err := migrateConsoleMarker(db, "logs", &consoleLogState{}); err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_rollup_xid_id ON logs (rollup_xid, id) WHERE rollup_xid IS NOT NULL`).Error; err != nil {
		return err
	}
	return migrateConsoleAnalytics(db)
}

type ConsoleRollupResult struct {
	Rows           int   `json:"rows"`
	CompleteBefore int64 `json:"logs_complete_before"`
	Pending        bool  `json:"pending"`
}

func RunConsoleRollup(ctx context.Context, boundary int64) (ConsoleRollupResult, error) {
	if boundary <= 0 || boundary%consoleSliceSeconds != 0 {
		return ConsoleRollupResult{}, errors.New("invalid console rollup boundary")
	}
	walletErr := runConsoleWallet(ctx, boundary)
	result, err := runConsoleLogs(ctx, boundary, 1000, 120)
	return result, errors.Join(walletErr, err)
}

func runConsoleLogs(ctx context.Context, boundary int64, pageSize, maxPages int) (ConsoleRollupResult, error) {
	var result ConsoleRollupResult
	if err := checkConsoleMarker(LOG_DB.WithContext(ctx), "logs", &consoleLogState{}); err != nil {
		return result, err
	}
	for page := 0; page < maxPages; page++ {
		var state consoleLogState
		var count int
		err := LOG_DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&consoleLogState{ID: 1}).Error; err != nil {
				return err
			}
			if err := lockForUpdate(tx).First(&state, 1).Error; err != nil {
				return err
			}
			if state.CaptureInterrupted {
				return errors.New("日志统计采集中断，需核对历史数据")
			}
			if state.ScanTo == "" {
				if boundary < state.CompleteBefore {
					return nil
				}
				if err := tx.Raw(`SELECT txid_current_snapshot()::text`).Scan(&state.ScanTo).Error; err != nil {
					return err
				}
				state.Target = boundary
				if state.StartAt == 0 {
					state.StartAt = localDayStart(time.Unix(boundary-adminConsoleMaxRangeSeconds, 0))
					state.CursorTime = state.StartAt
				}
			}
			logs, err := consoleLogPage(tx, &state, pageSize)
			if err != nil {
				return err
			}
			count = len(logs)
			if count > 0 {
				if err := stageConsoleUsage(tx, logs); err != nil {
					return err
				}
				if err := appendConsoleAnalytics(tx.Set("consoleStage", true).Session(&gorm.Session{}), logs, state.StartAt); err != nil {
					return err
				}
			}
			if count < pageSize {
				if err := publishConsoleUsage(tx); err != nil {
					return err
				}
				if state.Snapshot == "" {
					if err := markConsoleBaselineGaps(tx, state.StartAt, state.Target); err != nil {
						return err
					}
				}
				if err := finishConsoleAnalytics(tx.Set("consoleStage", true).Session(&gorm.Session{}), state.Target); err != nil {
					return err
				}
				state.Snapshot, state.ScanTo = state.ScanTo, ""
				state.CompleteBefore, state.Target = state.Target, 0
				state.CursorID, state.CursorXID, state.CursorTime = 0, 0, 0
				state.PublishedAt = common.GetTimestamp()
			}
			return tx.Save(&state).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			return result, err
		}
		result.Rows += count
		result.CompleteBefore = state.CompleteBefore
		result.Pending = state.ScanTo != "" || state.CompleteBefore < boundary
		if !result.Pending {
			break
		}
	}
	return result, nil
}

func consoleLogPage(tx *gorm.DB, state *consoleLogState, limit int) ([]Log, error) {
	const columns = `id,created_at,type,channel_id,user_id,token_id,token_name,username,model_name,"group",quota,
		prompt_tokens,completion_tokens,cache_stats_available,input_tokens_total,cache_read_tokens,cache_write_tokens,use_time,other,rollup_xid`
	var rows []struct {
		Log `gorm:"embedded"`
		XID int64 `gorm:"column:rollup_xid"`
	}
	var query *gorm.DB
	if state.Snapshot == "" {
		query = tx.Table("logs").Select(columns).
			Where("(created_at,id) > (?,?) AND type IN ?", state.CursorTime, state.CursorID, []int{LogTypeConsume, LogTypeError, LogTypeRefund}).
			Where("rollup_xid IS NULL OR txid_visible_in_snapshot(rollup_xid, ?::txid_snapshot)", state.ScanTo).
			Order("created_at, id").Limit(limit)
	} else {
		// Transactions already in flight at the previous snapshot can commit
		// below xmax, including transactions with smaller primary keys.
		const source = `SELECT ` + columns + ` FROM logs WHERE rollup_xid < txid_snapshot_xmax(?::txid_snapshot)
			AND txid_visible_in_snapshot(rollup_xid, ?::txid_snapshot)
			AND created_at >= ? AND type IN ? AND `
		const changes = `(` + source + `(rollup_xid,id) > (GREATEST(txid_snapshot_xmax(?::txid_snapshot), ?),
			CASE WHEN ? < txid_snapshot_xmax(?::txid_snapshot) THEN 0 ELSE ?::bigint END) ORDER BY rollup_xid,id LIMIT ?)
			UNION ALL (` + source + `rollup_xid = ANY(ARRAY(SELECT txid_snapshot_xip(?::txid_snapshot)))
			AND (rollup_xid,id) > (?,?) ORDER BY rollup_xid,id LIMIT ?)
			ORDER BY rollup_xid,id LIMIT ?`
		types := []int{LogTypeConsume, LogTypeError, LogTypeRefund}
		query = tx.Raw(changes, state.ScanTo, state.ScanTo, state.StartAt, types,
			state.Snapshot, state.CursorXID, state.CursorXID, state.Snapshot, state.CursorID, limit,
			state.ScanTo, state.ScanTo, state.StartAt, types, state.Snapshot, state.CursorXID, state.CursorID, limit, limit)
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	logs := make([]Log, len(rows))
	for i, row := range rows {
		logs[i] = row.Log
	}
	if len(rows) > 0 {
		last := rows[len(rows)-1]
		state.CursorTime, state.CursorXID, state.CursorID = last.CreatedAt, last.XID, int64(last.Id)
	}
	return logs, nil
}

func stageConsoleUsage(tx *gorm.DB, logs []Log) error {
	type key struct {
		bucket  int64
		channel int
	}
	rows := make(map[key]*consoleUsageSlice)
	for _, log := range logs {
		k := key{log.CreatedAt - log.CreatedAt%consoleSliceSeconds, log.ChannelId}
		row := rows[k]
		if row == nil {
			row = &consoleUsageSlice{BucketStart: k.bucket, ChannelID: k.channel}
			rows[k] = row
		}
		internal := log.TokenId == 0 && (log.TokenName == ChannelTestTokenName || log.TokenName == ChannelProbeTokenName)
		switch log.Type {
		case LogTypeError:
			row.Failed++
		case LogTypeRefund:
			if !internal {
				row.Refunded += int64(log.Quota)
			}
		case LogTypeConsume:
			row.Success++
			row.PromptTokens += int64(log.PromptTokens)
			row.CompletionTokens += int64(log.CompletionTokens)
			row.Quota += int64(log.Quota)
			if !internal {
				row.Charged += int64(log.Quota)
			}
			if log.CacheStatsAvailable {
				row.CacheInput += int64(log.InputTokensTotal)
				row.CacheRead += int64(log.CacheReadTokens)
			}
			group, rate, scale, incomplete, floating := parseConsolePricing(log.Other)
			if incomplete || log.Quota < 0 {
				row.Incomplete = true
				continue
			}
			usd, cny := channelUsageBaseCosts(int64(log.Quota), group, rate, scale)
			row.BaseUSD += usd
			if floating {
				row.FloatingUSD += usd
			} else {
				row.BaseCNY += cny
			}
		}
	}
	batch := make([]consoleUsagePending, 0, len(rows))
	for _, row := range rows {
		batch = append(batch, consoleUsagePending{Usage: *row, DayStart: localDayStart(time.Unix(row.BucketStart, 0))})
	}
	return tx.Clauses(consoleUsageConflict()).Create(&batch).Error
}

func consoleUsageConflict() clause.OnConflict {
	const table = "console_usage_pendings"
	values := map[string]any{"incomplete": gorm.Expr(table + ".incomplete OR EXCLUDED.incomplete")}
	for _, field := range []string{"success", "failed", "prompt_tokens", "completion_tokens", "cache_input", "cache_read", "quota", "charged", "refunded", "base_usd", "base_cny", "floating_usd"} {
		values[field] = gorm.Expr(table + "." + field + " + EXCLUDED." + field)
	}
	return clause.OnConflict{Columns: []clause.Column{{Name: "bucket_start"}, {Name: "channel_id"}}, DoUpdates: clause.Assignments(values)}
}

// PostgreSQL combines the staged keys in place. Only a single page of raw
// input and its counters ever has to fit in the worker's Go heap.
func publishConsoleUsage(tx *gorm.DB) error {
	const columns = "bucket_start,channel_id,success,failed,prompt_tokens,completion_tokens,cache_input,cache_read,quota,charged,refunded,base_usd,base_cny,floating_usd,incomplete"
	const merge = ` ON CONFLICT (bucket_start,channel_id) DO UPDATE SET
		success=dest.success+EXCLUDED.success,failed=dest.failed+EXCLUDED.failed,
		prompt_tokens=dest.prompt_tokens+EXCLUDED.prompt_tokens,completion_tokens=dest.completion_tokens+EXCLUDED.completion_tokens,
		cache_input=dest.cache_input+EXCLUDED.cache_input,cache_read=dest.cache_read+EXCLUDED.cache_read,
		quota=dest.quota+EXCLUDED.quota,charged=dest.charged+EXCLUDED.charged,refunded=dest.refunded+EXCLUDED.refunded,
		base_usd=dest.base_usd+EXCLUDED.base_usd,base_cny=dest.base_cny+EXCLUDED.base_cny,
		floating_usd=dest.floating_usd+EXCLUDED.floating_usd,incomplete=dest.incomplete OR EXCLUDED.incomplete`
	result := tx.Exec("INSERT INTO console_usage_slices AS dest (" + columns + ") SELECT " + columns + " FROM console_usage_pendings" + merge)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	if err := tx.Exec("INSERT INTO console_usage_days AS dest (" + columns + `) SELECT day_start,channel_id,
		SUM(success),SUM(failed),SUM(prompt_tokens),SUM(completion_tokens),SUM(cache_input),SUM(cache_read),SUM(quota),
		SUM(charged),SUM(refunded),SUM(base_usd),SUM(base_cny),SUM(floating_usd),BOOL_OR(incomplete)
		FROM console_usage_pendings GROUP BY day_start,channel_id` + merge).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO console_days (bucket_start,dirty,sealed,missing)
		SELECT DISTINCT day_start,true,false,false FROM console_usage_pendings WHERE channel_id>0 AND success>0
		ON CONFLICT (bucket_start) DO UPDATE SET dirty=true`).Error; err != nil {
		return err
	}
	return tx.Where("1=1").Delete(&consoleUsagePending{}).Error
}
