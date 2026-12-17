package model

import (
	"fmt"

	"gorm.io/gorm"
)

// GORM inspects a table with SELECT * before and after adding columns. A
// prepared plan cannot return both row shapes in PostgreSQL. Keep the same
// transaction and lock, but bypass the statement cache for schema changes.
func migrateSchema(db *gorm.DB, lockName string, migrate func(*gorm.DB) error) error {
	if db == nil {
		return gorm.ErrInvalidDB
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if prepared, ok := tx.Statement.ConnPool.(*gorm.PreparedStmtTX); ok {
			tx = tx.Session(&gorm.Session{Context: tx.Statement.Context})
			tx.PrepareStmt = false
			tx.Statement.ConnPool = prepared.Tx
		}
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockName).Error; err != nil {
			return err
		}
		return migrate(tx)
	})
}

// MigrateLogSchema reconciles an already initialized event
// store. The event store itself is intentionally not created here. Creating it
// without the offline history cutover would make the dashboard look complete
// while silently losing historical coverage.
func MigrateLogSchema(db *gorm.DB) error {
	logModels := []any{
		&Log{},
		&UsageEvent{},
		&usageProgress{},
		&usageChannel{},
		&usageChannelDay{},
		&usageFlow{},
		&usageUserDay{},
		&usageModelDay{},
		&usageCacheMinute{},
		&usageFrequency{},
	}

	return migrateSchema(db, "new_api_log_schema_migration", func(tx *gorm.DB) error {
		if !tx.Migrator().HasTable(&Log{}) || !tx.Migrator().HasTable(&UsageEvent{}) || !tx.Migrator().HasTable(&usageProgress{}) {
			return fmt.Errorf("日志库缺少历史切换所需的 logs、usage_events 或 usage_progress 表，请先完成离线用量切换")
		}
		if err := tx.AutoMigrate(logModels...); err != nil {
			return err
		}
		return tx.Exec(`CREATE INDEX IF NOT EXISTS idx_usage_span
ON usage_events USING gist (int8range(started_at, occurred_at, '[)'))
WHERE started_at IS NOT NULL`).Error
	})
}
