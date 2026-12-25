package model

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	mainSchemaLock = "new_api_main_schema_migration"
	logSchemaLock  = "new_api_log_schema_migration"
)

type SchemaMode int

const (
	SchemaVerify  SchemaMode = iota // Slave
	SchemaMigrate                   // Standalone or Master
	SchemaCreate                    // Explicit db-init, empty schemas only
)

// PrepareDatabase checks both targets under the same locks as offline upgrades.
// A missing half of an existing site must never start a new usage history.
func PrepareDatabase(mainDB, logDB *gorm.DB, mode SchemaMode, seedRoles func(*gorm.DB) error) error {
	return migrateSchema(mainDB, mainSchemaLock, mode, func(main *gorm.DB, mainDDL bool) error {
		if logDB == mainDB {
			logDB = main
		}
		return migrateSchema(logDB, logSchemaLock, mode, func(logs *gorm.DB, logDDL bool) error {
			const emptySchema = "SELECT NOT EXISTS (SELECT FROM pg_tables WHERE schemaname = current_schema())"
			var mainEmpty, logsEmpty bool
			if err := main.Raw(emptySchema).Scan(&mainEmpty).Error; err != nil {
				return err
			}
			if err := logs.Raw(emptySchema).Scan(&logsEmpty).Error; err != nil {
				return err
			}
			if mainEmpty != logsEmpty {
				return errors.New("主库和日志库只有一方为空，请核对连接配置和 schema，不能自动初始化")
			}
			if mainEmpty {
				if mode == SchemaVerify {
					return errors.New("数据库尚未初始化，请先启动主节点")
				}
				if !mainDDL || !logDDL {
					return errors.New("初始化需要主库和日志库的 CREATE 权限，请由数据库所有者执行 db-init")
				}
				return initializeDatabase(main, logs, seedRoles)
			}
			if mode == SchemaCreate {
				return errors.New("db-init 仅适用于空库，已有数据库请直接启动主节点")
			}
			if err := migrateMainSchema(main, mainDDL); err != nil {
				return fmt.Errorf("主库结构检查失败: %w", err)
			}
			if err := migrateLogSchema(logs, logDDL); err != nil {
				return fmt.Errorf("日志库结构检查失败: %w", err)
			}
			return nil
		})
	})
}

func initializeDatabase(main, logs *gorm.DB, seedRoles func(*gorm.DB) error) error {
	if err := CreateMainSchema(main); err != nil {
		return fmt.Errorf("创建主库失败: %w", err)
	}
	if err := SeedMainDatabase(main); err != nil {
		return err
	}
	if err := seedRoles(main); err != nil {
		return fmt.Errorf("初始化权限失败: %w", err)
	}
	return CreateLogSchema(logs, time.Now())
}

// GORM inspects a table with SELECT * before and after adding columns. A
// prepared plan cannot return both row shapes in PostgreSQL. Keep the same
// transaction and lock, but bypass the statement cache for schema changes.
func migrateSchema(db *gorm.DB, lockName string, mode SchemaMode, migrate func(*gorm.DB, bool) error) error {
	if db == nil {
		return gorm.ErrInvalidDB
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if prepared, ok := tx.Statement.ConnPool.(*gorm.PreparedStmtTX); ok {
			tx = tx.Session(&gorm.Session{Context: tx.Statement.Context})
			tx.PrepareStmt = false
			tx.Statement.ConnPool = prepared.Tx
		}
		// Slaves can check concurrently, but must wait for any active migration.
		if mode == SchemaVerify {
			if err := tx.Exec("SELECT pg_advisory_xact_lock_shared(hashtext(?))", lockName).Error; err != nil {
				return err
			}
			return migrate(tx, false)
		}
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockName).Error; err != nil {
			return err
		}
		var canCreate bool
		if err := tx.Raw("SELECT has_schema_privilege(current_schema(), 'CREATE')").Scan(&canCreate).Error; err != nil {
			return err
		}
		return migrate(tx, canCreate)
	})
}

// Even an up-to-date database can receive ALTER TABLE from AutoMigrate. A
// runtime role without schema CREATE relies on the owner for offline upgrades.
func verifySchema(tx *gorm.DB, models []any) error {
	var indexes []struct {
		TableName, Name, Columns       string
		IsUnique, IsPrimary, IsPartial bool
	}
	if err := tx.Raw(`SELECT t.relname AS table_name, i.relname AS name,
		x.indisunique AS is_unique, x.indisprimary AS is_primary, x.indpred IS NOT NULL AS is_partial,
		array_to_string(ARRAY(SELECT a.attname FROM unnest(x.indkey) WITH ORDINALITY AS k(num, pos)
			JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.num ORDER BY k.pos), ',') AS columns
		FROM pg_index x JOIN pg_class t ON t.oid = x.indrelid JOIN pg_class i ON i.oid = x.indexrelid
		WHERE t.relnamespace = current_schema()::regnamespace AND x.indisvalid AND x.indisready`).Scan(&indexes).Error; err != nil {
		return err
	}
	primary := make(map[string]string)
	unique := make(map[string]bool)
	named := make(map[string]bool)
	for _, index := range indexes {
		named[index.TableName+"."+index.Name] = index.IsUnique
		if index.IsPrimary {
			primary[index.TableName] = index.Columns
		}
		if index.IsUnique && !index.IsPartial {
			unique[index.TableName+"."+index.Columns] = true
		}
	}
	for _, value := range models {
		stmt := &gorm.Statement{DB: tx}
		if err := stmt.Parse(value); err != nil {
			return err
		}
		s := stmt.Schema
		var columns []string
		if err := tx.Raw(`SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ?`, s.Table).Scan(&columns).Error; err != nil {
			return err
		}
		for _, name := range s.DBNames {
			field := s.FieldsByDBName[name]
			if field.IgnoreMigration {
				continue
			}
			if !slices.Contains(columns, name) {
				return fmt.Errorf("请由数据库所有者离线升级并授权，缺少或无法访问列 %s.%s", s.Table, name)
			}
			if _, ok := field.TagSettings["UNIQUE"]; ok && !unique[s.Table+"."+name] {
				return fmt.Errorf("请由数据库所有者离线升级，缺少唯一约束 %s.%s", s.Table, name)
			}
		}
		if len(s.PrimaryFieldDBNames) > 0 && primary[s.Table] != strings.Join(s.PrimaryFieldDBNames, ",") {
			return fmt.Errorf("请由数据库所有者离线升级，表 %s 主键不匹配", s.Table)
		}
		for name, index := range s.ParseIndexes() {
			if isUnique, ok := named[s.Table+"."+name]; !ok || (index.Class == "UNIQUE" && !isUnique) {
				return fmt.Errorf("请由数据库所有者离线升级，缺少有效索引 %s.%s", s.Table, name)
			}
		}
		for name := range s.ParseCheckConstraints() {
			if !tx.Migrator().HasConstraint(value, name) {
				return fmt.Errorf("请由数据库所有者离线升级，缺少约束 %s.%s", s.Table, name)
			}
		}
	}
	return nil
}

// History must be upgraded offline before enabling a different publisher.
func MigrateLogSchema(db *gorm.DB) error {
	return migrateSchema(db, logSchemaLock, SchemaMigrate, migrateLogSchema)
}

func migrateLogSchema(tx *gorm.DB, canCreate bool) error {
	m := tx.Migrator()
	if m.HasTable("usage_events") {
		if m.HasColumn("usage_events", "base_usd") {
			return errors.New("请先执行 scripts/migrate-usage-cost-quota.sql 回算历史渠道成本")
		}
		return errors.New("请先完成离线用量切换，运行 db-usage-migrate")
	}
	models := logSchemaModels()
	for _, model := range models {
		if !m.HasTable(model) {
			return errors.New("日志库缺少统计表，请核对日志库配置和历史备份")
		}
	}
	if !m.HasColumn(&usageProgress{}, "detail_from") {
		return errors.New("日志库缺少 usage_progress.detail_from，请核对用量迁移记录和历史备份")
	}
	// Without the previous snapshot the publisher would add all retained
	// logs to the existing totals again. Only an empty interval can lack it.
	var valid int64
	if err := tx.Model(&usageProgress{}).
		Where("id = 1 AND from_at > 0 AND detail_from BETWEEN from_at AND until_at").
		Where("from_at % ? = 0 AND until_at % ? = 0", consoleSliceSeconds, consoleSliceSeconds).
		Where("(from_at = until_at AND COALESCE(snapshot, '') = '') OR NULLIF(snapshot, '')::txid_snapshot IS NOT NULL").
		Count(&valid).Error; err != nil {
		return fmt.Errorf("校验 usage_progress 失败: %w", err)
	}
	if valid != 1 {
		return fmt.Errorf("usage_progress 缺少有效的统计起点、明细范围或发布快照，请核查迁移或恢复备份")
	}
	if !canCreate {
		return verifySchema(tx, models)
	}
	return tx.AutoMigrate(models...)
}
