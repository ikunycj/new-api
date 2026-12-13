package model

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var commonGroupCol string
var commonKeyCol string
var commonTrueVal string
var commonFalseVal string

var logKeyCol string
var logGroupCol string

func initCol() {
	// init common column names
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		commonGroupCol = `"group"`
		commonKeyCol = `"key"`
		commonTrueVal = "true"
		commonFalseVal = "false"
	} else {
		commonGroupCol = "`group`"
		commonKeyCol = "`key`"
		commonTrueVal = "1"
		commonFalseVal = "0"
	}
	switch common.LogDatabaseType() {
	case common.DatabaseTypePostgreSQL:
		logGroupCol = `"group"`
		logKeyCol = `"key"`
	default:
		logGroupCol = "`group`"
		logKeyCol = "`key`"
	}
}

var DB *gorm.DB

var LOG_DB *gorm.DB

func createRootAccountIfNeed() error {
	var user User
	//if user.Status != common.UserStatusEnabled {
	if err := DB.First(&user).Error; err != nil {
		common.SysLog("no user exists, create a root user for you: username is root, password is 123456")
		hashedPassword, err := common.Password2Hash("123456")
		if err != nil {
			return err
		}
		rootUser := User{
			Username:    "root",
			Password:    hashedPassword,
			Role:        common.RoleRootUser,
			Status:      common.UserStatusEnabled,
			DisplayName: "Root User",
			AccessToken: nil,
			Quota:       100000000,
		}
		DB.Create(&rootUser)
	}
	return nil
}

func CheckSetup() {
	setup := GetSetup()
	if setup == nil {
		// No setup record exists, check if we have a root user
		if RootUserExists() {
			common.SysLog("system is not initialized, but root user exists")
			// Create setup record
			newSetup := Setup{
				Version:       common.Version,
				InitializedAt: time.Now().Unix(),
			}
			err := DB.Create(&newSetup).Error
			if err != nil {
				common.SysLog("failed to create setup record: " + err.Error())
			}
			constant.Setup = true
		} else {
			common.SysLog("system is not initialized and no root user exists")
			constant.Setup = false
		}
	} else {
		// Setup record exists, system is initialized
		common.SysLog("system is already initialized at: " + time.Unix(setup.InitializedAt, 0).String())
		constant.Setup = true
	}
}

func isClickHouseDSN(dsn string) bool {
	return strings.HasPrefix(dsn, "clickhouse://") ||
		strings.HasPrefix(dsn, "tcp://") ||
		strings.HasPrefix(dsn, "http://") ||
		strings.HasPrefix(dsn, "https://")
}

func normalizeClickHouseDSN(dsn string) string {
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Scheme != "https" {
		return dsn
	}
	query := parsed.Query()
	if _, ok := query["secure"]; !ok {
		query.Set("secure", "true")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

func chooseDB(envName string, isLog bool) (*gorm.DB, common.DatabaseType, error) {
	dsn := os.Getenv(envName)
	if dsn != "" {
		if isClickHouseDSN(dsn) {
			if !isLog {
				return nil, "", fmt.Errorf("%s does not support ClickHouse; use SQLite, MySQL, or PostgreSQL for the primary database and LOG_SQL_DSN for ClickHouse logs", envName)
			}
			common.SysLog("using ClickHouse as log database")
			db, err := gorm.Open(clickhouse.Open(normalizeClickHouseDSN(dsn)), &gorm.Config{
				PrepareStmt: false,
			})
			return db, common.DatabaseTypeClickHouse, err
		}
		if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
			// Use PostgreSQL
			common.SysLog("using PostgreSQL as database")
			db, err := gorm.Open(postgres.New(postgres.Config{
				DSN:                  dsn,
				PreferSimpleProtocol: true, // disables implicit prepared statement usage
			}), &gorm.Config{
				PrepareStmt: true, // precompile SQL
			})
			return db, common.DatabaseTypePostgreSQL, err
		}
		if strings.HasPrefix(dsn, "local") {
			common.SysLog("SQL_DSN not set, using SQLite as database")
			db, err := gorm.Open(sqlite.Open(common.SQLitePath), &gorm.Config{
				PrepareStmt: true, // precompile SQL
			})
			return db, common.DatabaseTypeSQLite, err
		}
		// Use MySQL
		common.SysLog("using MySQL as database")
		// check parseTime
		if !strings.Contains(dsn, "parseTime") {
			if strings.Contains(dsn, "?") {
				dsn += "&parseTime=true"
			} else {
				dsn += "?parseTime=true"
			}
		}
		db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
			PrepareStmt: true, // precompile SQL
		})
		return db, common.DatabaseTypeMySQL, err
	}
	// Use SQLite
	common.SysLog("SQL_DSN not set, using SQLite as database")
	db, err := gorm.Open(sqlite.Open(common.SQLitePath), &gorm.Config{
		PrepareStmt: true, // precompile SQL
	})
	return db, common.DatabaseTypeSQLite, err
}

func InitDB() (err error) {
	db, dbType, err := chooseDB("SQL_DSN", false)
	if err == nil {
		common.SetMainDatabaseType(dbType)
		if os.Getenv("LOG_SQL_DSN") == "" {
			common.SetLogDatabaseType(dbType)
		}
		initCol()
		if common.DebugEnabled {
			db = db.Debug()
		}
		DB = db
		// MySQL charset/collation startup check: ensure Chinese-capable charset
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			if err := checkMySQLChineseSupport(DB); err != nil {
				panic(err)
			}
		}
		sqlDB, err := DB.DB()
		if err != nil {
			return err
		}
		sqlDB.SetMaxIdleConns(common.GetEnvOrDefault("SQL_MAX_IDLE_CONNS", 100))
		sqlDB.SetMaxOpenConns(common.GetEnvOrDefault("SQL_MAX_OPEN_CONNS", 1000))
		sqlDB.SetConnMaxLifetime(time.Second * time.Duration(common.GetEnvOrDefault("SQL_MAX_LIFETIME", 60)))

		if err := ensureQuotaAccountingBasis(DB, common.IsMasterNode); err != nil {
			return err
		}
		if !common.IsMasterNode {
			return nil
		}
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			//_, _ = sqlDB.Exec("ALTER TABLE channels MODIFY model_mapping TEXT;") // TODO: delete this line when most users have upgraded
		}
		common.SysLog("database migration started")
		err = migrateDB()
		return err
	} else {
		common.FatalLog(err)
	}
	return err
}

func InitLogDB() (err error) {
	if os.Getenv("LOG_SQL_DSN") == "" {
		LOG_DB = DB
		common.SetLogDatabaseType(common.MainDatabaseType())
		initCol()
		return verifyQuotaLogCutover(DB, LOG_DB)
	}
	db, dbType, err := chooseDB("LOG_SQL_DSN", true)
	if err == nil {
		common.SetLogDatabaseType(dbType)
		initCol()
		if common.DebugEnabled {
			db = db.Debug()
		}
		LOG_DB = db
		// If log DB is MySQL, also ensure Chinese-capable charset
		if common.UsingLogDatabase(common.DatabaseTypeMySQL) {
			if err := checkMySQLChineseSupport(LOG_DB); err != nil {
				panic(err)
			}
		}
		sqlDB, err := LOG_DB.DB()
		if err != nil {
			return err
		}
		sqlDB.SetMaxIdleConns(common.GetEnvOrDefault("SQL_MAX_IDLE_CONNS", 100))
		sqlDB.SetMaxOpenConns(common.GetEnvOrDefault("SQL_MAX_OPEN_CONNS", 1000))
		sqlDB.SetConnMaxLifetime(time.Second * time.Duration(common.GetEnvOrDefault("SQL_MAX_LIFETIME", 60)))

		if err := verifyQuotaLogCutover(DB, LOG_DB); err != nil {
			return err
		}
		if !common.IsMasterNode {
			return nil
		}
		common.SysLog("database migration started")
		err = migrateLOGDB()
		return err
	} else {
		common.FatalLog(err)
	}
	return err
}

func migrateDB() error {
	if err := migrateSubscriptionPlanPriceAmount(); err != nil {
		return err
	}
	// Migrate model_limits column from varchar to text for existing tables
	if err := migrateTokenModelLimitsToText(); err != nil {
		return err
	}
	if err := removeLegacyTokenGroupRetryTimesColumn(); err != nil {
		return err
	}
	if err := removeLegacyChannelWeights(); err != nil {
		return err
	}
	if err := removeLegacyChannelProbePolicyColumns(); err != nil {
		return err
	}
	if err := migrateChannelProbePeriod(); err != nil {
		return err
	}
	if err := migrateUsernameToNonUnique(); err != nil {
		return err
	}
	if err := removeLegacyUserClassificationColumn(); err != nil {
		return err
	}
	if err := resetChannelMonitorSchema(); err != nil {
		return err
	}
	err := DB.AutoMigrate(
		&Channel{},
		&Token{},
		&UserGroup{},
		&User{},
		&PasskeyCredential{},
		&Option{},
		&PublicSiteFile{},
		&PublicSiteDocumentImage{},
		&Redemption{},
		&Ability{},
		&Log{},
		&Midjourney{},
		&TopUp{},
		&QuotaData{},
		&Task{},
		&Model{},
		&Vendor{},
		&PrefillGroup{},
		&Setup{},
		&TwoFA{},
		&TwoFABackupCode{},
		&Checkin{},
		&SubscriptionPlan{},
		&SubscriptionOrder{},
		&UserSubscription{},
		&SubscriptionPreConsumeRecord{},
		&CustomOAuthProvider{},
		&UserOAuthBinding{},
		&PerfMetric{},
		&SystemInstance{},
		&SystemTask{},
		&SystemTaskLock{},
		&ChannelMonitor{},
		&ChannelMonitorHistory{},
		&ChannelProbeState{},
		&ChannelProbeHistory{},
		&ChannelIQTestRun{},
		&ChannelCostEntry{},
		&BillingGroupRoute{},
		&BillingGroupChannel{},
		&CasbinRule{},
		&AuthzRole{},
		&AffiliateRuleVersion{},
		&AffiliateUserOverride{},
		&AffiliateSubAgent{},
		&AffiliateReferral{},
		&AffiliateReward{},
		&AffiliateQuotaAccount{},
		&AffiliateQuotaLedger{},
		&AffiliateBalanceTransfer{},
		&AffiliateAdjustment{},
		&AffiliateTopUpEvent{},
		&AffiliateCampaign{},
		&AffiliateCashReward{},
		&AffiliateCashAccount{},
		&AffiliateCashLedger{},
		&AffiliateCashTransfer{},
		&AffiliateQuotaGrant{},
	)
	if err != nil {
		return err
	}
	if err := backfillAffiliateAgentRoles(); err != nil {
		return err
	}
	if err := migrateAffiliateCashRewardTopUpIndex(); err != nil {
		return err
	}
	if err := backfillChannelIQSnapshots(); err != nil {
		return err
	}
	if err := normalizeChannelIQProbeDefaults(); err != nil {
		return err
	}
	if err := normalizeLegacyUserGroups(); err != nil {
		return err
	}
	if err := removeRetiredOptions(); err != nil {
		return err
	}
	if err := migrateConsoleMain(); err != nil {
		return err
	}
	return migratePublicSiteDocuments()
}

func migrateDBFast() error {
	if err := removeLegacyTokenGroupRetryTimesColumn(); err != nil {
		return err
	}
	if err := removeLegacyChannelWeights(); err != nil {
		return err
	}
	if err := removeLegacyChannelProbePolicyColumns(); err != nil {
		return err
	}
	if err := migrateUsernameToNonUnique(); err != nil {
		return err
	}
	if err := removeLegacyUserClassificationColumn(); err != nil {
		return err
	}
	if err := resetChannelMonitorSchema(); err != nil {
		return err
	}
	var wg sync.WaitGroup

	migrations := []struct {
		model interface{}
		name  string
	}{
		{&Channel{}, "Channel"},
		{&Token{}, "Token"},
		{&UserGroup{}, "UserGroup"},
		{&User{}, "User"},
		{&PasskeyCredential{}, "PasskeyCredential"},
		{&Option{}, "Option"},
		{&Redemption{}, "Redemption"},
		{&Ability{}, "Ability"},
		{&Log{}, "Log"},
		{&Midjourney{}, "Midjourney"},
		{&TopUp{}, "TopUp"},
		{&QuotaData{}, "QuotaData"},
		{&Task{}, "Task"},
		{&Model{}, "Model"},
		{&Vendor{}, "Vendor"},
		{&PrefillGroup{}, "PrefillGroup"},
		{&Setup{}, "Setup"},
		{&TwoFA{}, "TwoFA"},
		{&TwoFABackupCode{}, "TwoFABackupCode"},
		{&Checkin{}, "Checkin"},
		{&SubscriptionPlan{}, "SubscriptionPlan"},
		{&SubscriptionOrder{}, "SubscriptionOrder"},
		{&UserSubscription{}, "UserSubscription"},
		{&SubscriptionPreConsumeRecord{}, "SubscriptionPreConsumeRecord"},
		{&CustomOAuthProvider{}, "CustomOAuthProvider"},
		{&UserOAuthBinding{}, "UserOAuthBinding"},
		{&PerfMetric{}, "PerfMetric"},
		{&SystemInstance{}, "SystemInstance"},
		{&SystemTask{}, "SystemTask"},
		{&SystemTaskLock{}, "SystemTaskLock"},
		{&ChannelMonitor{}, "ChannelMonitor"},
		{&ChannelMonitorHistory{}, "ChannelMonitorHistory"},
		{&ChannelProbeState{}, "ChannelProbeState"},
		{&ChannelProbeHistory{}, "ChannelProbeHistory"},
		{&ChannelIQTestRun{}, "ChannelIQTestRun"},
		{&ChannelCostEntry{}, "ChannelCostEntry"},
		{&BillingGroupRoute{}, "BillingGroupRoute"},
		{&BillingGroupChannel{}, "BillingGroupChannel"},
		{&AffiliateRuleVersion{}, "AffiliateRuleVersion"},
		{&AffiliateUserOverride{}, "AffiliateUserOverride"},
		{&AffiliateSubAgent{}, "AffiliateSubAgent"},
		{&AffiliateReferral{}, "AffiliateReferral"},
		{&AffiliateReward{}, "AffiliateReward"},
		{&AffiliateQuotaAccount{}, "AffiliateQuotaAccount"},
		{&AffiliateQuotaLedger{}, "AffiliateQuotaLedger"},
		{&AffiliateBalanceTransfer{}, "AffiliateBalanceTransfer"},
		{&AffiliateAdjustment{}, "AffiliateAdjustment"},
		{&AffiliateTopUpEvent{}, "AffiliateTopUpEvent"},
		{&AffiliateCampaign{}, "AffiliateCampaign"},
		{&AffiliateCashReward{}, "AffiliateCashReward"},
		{&AffiliateCashAccount{}, "AffiliateCashAccount"},
		{&AffiliateCashLedger{}, "AffiliateCashLedger"},
		{&AffiliateCashTransfer{}, "AffiliateCashTransfer"},
		{&AffiliateQuotaGrant{}, "AffiliateQuotaGrant"},
	}
	// 动态计算migration数量，确保errChan缓冲区足够大
	errChan := make(chan error, len(migrations))

	for _, m := range migrations {
		wg.Add(1)
		go func(model interface{}, name string) {
			defer wg.Done()
			if err := DB.AutoMigrate(model); err != nil {
				errChan <- fmt.Errorf("failed to migrate %s: %v", name, err)
			}
		}(m.model, m.name)
	}

	// Wait for all migrations to complete
	wg.Wait()
	close(errChan)

	// Check for any errors
	for err := range errChan {
		if err != nil {
			return err
		}
	}
	if err := DB.AutoMigrate(&PublicSiteFile{}, &PublicSiteDocumentImage{}); err != nil {
		return err
	}
	if err := backfillAffiliateAgentRoles(); err != nil {
		return err
	}
	if err := migrateAffiliateCashRewardTopUpIndex(); err != nil {
		return err
	}
	if err := backfillChannelIQSnapshots(); err != nil {
		return err
	}
	if err := normalizeChannelIQProbeDefaults(); err != nil {
		return err
	}
	if err := normalizeLegacyUserGroups(); err != nil {
		return err
	}
	if err := removeRetiredOptions(); err != nil {
		return err
	}
	if err := migrateConsoleMain(); err != nil {
		return err
	}
	if err := migratePublicSiteDocuments(); err != nil {
		return err
	}
	common.SysLog("database migrated")
	return nil
}

// normalizeChannelIQProbeDefaults fills values added after the initial channel
// and probe-state schema was created. AutoMigrate preserves existing rows and
// therefore leaves newly added nullable columns as NULL; the runtime models
// and lease predicates require concrete defaults.
func normalizeChannelIQProbeDefaults() error {
	if DB == nil {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable(&Channel{}) {
			updates := []struct {
				column string
				value  any
				where  string
			}{
				{"iq_probe_enabled", false, "iq_probe_enabled IS NULL"},
				{"iq_probe_period_minutes", DefaultChannelIQProbePeriodMinutes, "iq_probe_period_minutes IS NULL OR iq_probe_period_minutes = 0"},
				{"iq_probe_sample_count", DefaultChannelIQProbeSampleCount, "iq_probe_sample_count IS NULL OR iq_probe_sample_count = 0"},
				{"iq_probe_engine", DefaultChannelIQProbeEngine, "iq_probe_engine IS NULL OR iq_probe_engine = ''"},
				{"iq_auto_disable_degraded", false, "iq_auto_disable_degraded IS NULL"},
			}
			for _, update := range updates {
				if !tx.Migrator().HasColumn(&Channel{}, update.column) {
					continue
				}
				if err := tx.Model(&Channel{}).
					Where(update.where).
					Update(update.column, update.value).Error; err != nil {
					return err
				}
			}
			if tx.Migrator().HasColumn(&Channel{}, "iq_probe_engine") {
				if err := tx.Model(&Channel{}).
					Where("iq_probe_engine IS NULL OR iq_probe_engine = '' OR iq_probe_engine <> ?", DefaultChannelIQProbeEngine).
					Update("iq_probe_engine", DefaultChannelIQProbeEngine).Error; err != nil {
					return err
				}
			}
		}
		if tx.Migrator().HasTable(&ChannelProbeState{}) {
			for _, column := range []string{"last_iq_probe_at", "iq_lease_until"} {
				if !tx.Migrator().HasColumn(&ChannelProbeState{}, column) {
					continue
				}
				if err := tx.Model(&ChannelProbeState{}).
					Where(column+" IS NULL").
					Update(column, int64(0)).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// migrateUsernameToNonUnique removes the legacy username uniqueness constraint.
// Email remains the sole unique user identifier; usernames are allowed to repeat.
func migrateUsernameToNonUnique() error {
	if DB == nil || !DB.Migrator().HasTable(&User{}) {
		return nil
	}

	switch common.MainDatabaseType() {
	case common.DatabaseTypeSQLite:
		columnTypes, err := DB.Migrator().ColumnTypes(&User{})
		if err != nil {
			return fmt.Errorf("inspect users.username uniqueness: %w", err)
		}
		for _, columnType := range columnTypes {
			if columnType.Name() != "username" {
				continue
			}
			if unique, ok := columnType.Unique(); ok && unique {
				if err := DB.Migrator().AlterColumn(&User{}, "username"); err != nil {
					return fmt.Errorf("remove users.username uniqueness: %w", err)
				}
			}
			return nil
		}
		return nil
	case common.DatabaseTypeMySQL:
		var indexNames []string
		if err := DB.Raw(`
SELECT index_name
FROM information_schema.statistics
WHERE table_schema = DATABASE()
  AND table_name = ?
  AND non_unique = 0
GROUP BY index_name
HAVING COUNT(*) = 1 AND MAX(column_name) = ?`, "users", "username").Scan(&indexNames).Error; err != nil {
			return fmt.Errorf("inspect users.username indexes: %w", err)
		}
		for _, indexName := range indexNames {
			if indexName == "PRIMARY" {
				continue
			}
			if err := DB.Migrator().DropIndex(&User{}, indexName); err != nil {
				return fmt.Errorf("remove users.username unique index %q: %w", indexName, err)
			}
		}
		return nil
	case common.DatabaseTypePostgreSQL:
		var constraintNames []string
		if err := DB.Raw(`
SELECT tc.constraint_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_schema = kcu.constraint_schema
 AND tc.constraint_name = kcu.constraint_name
 AND tc.table_name = kcu.table_name
WHERE tc.constraint_schema = current_schema()
  AND tc.table_name = ?
  AND tc.constraint_type = 'UNIQUE'
GROUP BY tc.constraint_name
HAVING COUNT(*) = 1 AND MAX(kcu.column_name) = ?`, "users", "username").Scan(&constraintNames).Error; err != nil {
			return fmt.Errorf("inspect users.username constraints: %w", err)
		}
		for _, constraintName := range constraintNames {
			if err := DB.Exec("ALTER TABLE ? DROP CONSTRAINT ?", clause.Table{Name: "users"}, clause.Column{Name: constraintName}).Error; err != nil {
				return fmt.Errorf("remove users.username unique constraint %q: %w", constraintName, err)
			}
		}

		indexes, err := DB.Migrator().GetIndexes(&User{})
		if err != nil {
			return fmt.Errorf("inspect users.username unique indexes: %w", err)
		}
		for _, index := range indexes {
			unique, ok := index.Unique()
			columns := index.Columns()
			if !ok || !unique || len(columns) != 1 || columns[0] != "username" {
				continue
			}
			if primaryKey, ok := index.PrimaryKey(); ok && primaryKey {
				continue
			}
			if err := DB.Migrator().DropIndex(&User{}, index.Name()); err != nil {
				return fmt.Errorf("remove users.username unique index %q: %w", index.Name(), err)
			}
		}
		return nil
	default:
		return nil
	}
}

func resetChannelMonitorSchema() error {
	migrator := DB.Migrator()
	if migrator.HasTable(&Option{}) {
		if err := DB.Where(commonKeyCol+" = ?", "ChannelMonitorEncryptionKey").Delete(&Option{}).Error; err != nil {
			return fmt.Errorf("remove obsolete channel monitor encryption option: %w", err)
		}
	}
	if !migrator.HasTable(&ChannelMonitor{}) {
		return nil
	}
	legacyColumns := []string{"name", "api_url", "api_key_encrypted", "manual_availability_7d", "manual_availability_30d"}
	hasObsoleteSchema := !migrator.HasColumn(&ChannelMonitor{}, "pricing_group")
	for _, column := range legacyColumns {
		if migrator.HasColumn(&ChannelMonitor{}, column) {
			hasObsoleteSchema = true
			break
		}
	}
	if !hasObsoleteSchema {
		if migrator.HasColumn(&ChannelMonitor{}, "retry_count") {
			if err := migrator.DropColumn(&ChannelMonitor{}, "retry_count"); err != nil {
				return fmt.Errorf("remove obsolete channel monitor retry count: %w", err)
			}
		}
		return nil
	}
	if migrator.HasTable(&ChannelMonitorHistory{}) {
		if err := migrator.DropTable(&ChannelMonitorHistory{}); err != nil {
			return fmt.Errorf("drop obsolete channel monitor history: %w", err)
		}
	}
	if err := migrator.DropTable(&ChannelMonitor{}); err != nil {
		return fmt.Errorf("drop obsolete channel monitors: %w", err)
	}
	return nil
}

type legacyUserClassificationColumn struct {
	Value string `gorm:"column:user_type"`
}

func (legacyUserClassificationColumn) TableName() string {
	return "users"
}

func removeLegacyUserClassificationColumn() error {
	legacy := &legacyUserClassificationColumn{}
	migrator := DB.Migrator()
	if !migrator.HasTable(legacy) || !migrator.HasColumn(legacy, "user_type") {
		return nil
	}
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		var indexes []struct {
			Name string
			SQL  string
		}
		if err := DB.Raw("SELECT name, sql FROM sqlite_master WHERE type = ? AND tbl_name = ? AND sql IS NOT NULL", "index", "users").Scan(&indexes).Error; err != nil {
			return fmt.Errorf("inspect users.user_type indexes: %w", err)
		}
		for _, index := range indexes {
			if !strings.Contains(strings.ToLower(index.SQL), "user_type") {
				continue
			}
			if err := migrator.DropIndex(legacy, index.Name); err != nil {
				return fmt.Errorf("remove users.user_type index %s: %w", index.Name, err)
			}
		}
		if err := DB.Exec("ALTER TABLE ? DROP COLUMN ?", clause.Table{Name: "users"}, clause.Column{Name: "user_type"}).Error; err != nil {
			return fmt.Errorf("remove legacy users.user_type column: %w", err)
		}
		return nil
	}
	if err := migrator.DropColumn(legacy, "user_type"); err != nil {
		return fmt.Errorf("remove legacy users.user_type column: %w", err)
	}
	return nil
}

// migrateChannelProbePeriod converts the old per-channel second interval to
// minute-based period groups, then removes obsolete scheduling columns.
func migrateChannelProbePeriod() error {
	if DB == nil {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		migrator := tx.Migrator()
		if migrator.HasTable(&Channel{}) {
			hasLegacyInterval := migrator.HasColumn(&Channel{}, "probe_interval_seconds")
			hasProbePeriod := migrator.HasColumn(&Channel{}, "probe_period_minutes")
			if hasLegacyInterval {
				type legacyProbeInterval struct {
					ID      int `gorm:"column:id"`
					Seconds int `gorm:"column:probe_interval_seconds"`
				}
				var intervals []legacyProbeInterval
				if err := tx.Table("channels").Select("id", "probe_interval_seconds").Find(&intervals).Error; err != nil {
					return fmt.Errorf("read legacy channel probe intervals: %w", err)
				}
				if !hasProbePeriod {
					if err := migrator.RenameColumn(&Channel{}, "probe_interval_seconds", "probe_period_minutes"); err != nil {
						return fmt.Errorf("rename channel probe interval column: %w", err)
					}
				} else if err := migrator.DropColumn(&Channel{}, "probe_interval_seconds"); err != nil {
					return fmt.Errorf("remove legacy channel probe interval column: %w", err)
				}
				for _, interval := range intervals {
					minutes := DefaultChannelProbePeriodMinutes
					if interval.Seconds > 0 {
						minutes = (interval.Seconds + 59) / 60
						if minutes > MaxChannelProbePeriodMinutes {
							minutes = MaxChannelProbePeriodMinutes
						}
					}
					if err := tx.Table("channels").Where("id = ?", interval.ID).Update("probe_period_minutes", minutes).Error; err != nil {
						return fmt.Errorf("convert channel %d probe period: %w", interval.ID, err)
					}
				}
			}
			if migrator.HasColumn(&Channel{}, "auto_disabled_probe_interval_seconds") {
				if err := migrator.DropColumn(&Channel{}, "auto_disabled_probe_interval_seconds"); err != nil {
					return fmt.Errorf("remove auto-disabled channel probe interval column: %w", err)
				}
			}
		}
		if migrator.HasTable(&ChannelProbeState{}) && migrator.HasColumn(&ChannelProbeState{}, "next_probe_at") {
			if err := migrator.DropColumn(&ChannelProbeState{}, "next_probe_at"); err != nil {
				return fmt.Errorf("remove per-channel next probe column: %w", err)
			}
		}
		return nil
	})
}

func removeLegacyChannelWeights() error {
	for _, table := range []string{"channels", "abilities"} {
		if DB.Migrator().HasColumn(table, "weight") {
			if err := DB.Exec("ALTER TABLE ? DROP COLUMN IF EXISTS weight", clause.Table{Name: table}).Error; err != nil {
				return fmt.Errorf("remove legacy %s.weight: %w", table, err)
			}
		}
	}
	return nil
}

// removeLegacyChannelProbePolicyColumns 仅删除旧开关，不推导或覆盖统一开关。
func removeLegacyChannelProbePolicyColumns() error {
	migrator := DB.Migrator()
	if !migrator.HasTable(&Channel{}) {
		return nil
	}
	for _, column := range []string{"probe_failure_auto_ban", "probe_success_auto_enable"} {
		if !migrator.HasColumn(&Channel{}, column) {
			continue
		}
		if err := DB.Exec("ALTER TABLE ? DROP COLUMN IF EXISTS ?", clause.Table{Name: "channels"}, clause.Column{Name: column}).Error; err != nil {
			return fmt.Errorf("remove legacy channel probe column %s: %w", column, err)
		}
	}
	return nil
}

// removeLegacyTokenGroupRetryTimesColumn removes the API-key-specific retry
// override that is no longer part of the token contract. AutoMigrate does not
// drop columns removed from a model, so keep this cleanup explicit and
// idempotent for existing databases.
func removeLegacyTokenGroupRetryTimesColumn() error {
	migrator := DB.Migrator()
	if !migrator.HasTable(&Token{}) || !migrator.HasColumn(&Token{}, "group_retry_times") {
		return nil
	}
	if err := DB.Exec("ALTER TABLE ? DROP COLUMN ?", clause.Table{Name: "tokens"}, clause.Column{Name: "group_retry_times"}).Error; err != nil {
		return fmt.Errorf("remove legacy token group retry times column: %w", err)
	}
	return nil
}

// normalizeLegacyUserGroups repairs values created by the old shared
// user/pricing-group namespace. Token, ability, channel, and historical log
// groups are intentionally untouched because they belong to pricing/routing.
func normalizeLegacyUserGroups() error {
	if DB == nil || !DB.Migrator().HasTable(&User{}) || !DB.Migrator().HasColumn(&User{}, "group") {
		return nil
	}
	if err := EnsureDefaultUserGroup(); err != nil {
		return err
	}
	condition := commonGroupCol + " IS NULL OR TRIM(" + commonGroupCol + ") = ''"
	var ids []int
	if err := DB.Model(&User{}).Where(condition).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return normalizeUnknownUserGroups()
	}
	if err := DB.Model(&User{}).Where(condition).
		Update("group", DefaultUserGroup).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := invalidateUserCache(id); err != nil {
			common.SysLog(fmt.Sprintf("failed to invalidate normalized user group cache for user %d: %v", id, err))
		}
	}
	return normalizeUnknownUserGroups()
}

func normalizeUnknownUserGroups() error {
	var groups []string
	if err := DB.Model(&User{}).
		Where(commonGroupCol+" IS NOT NULL AND TRIM("+commonGroupCol+") <> '' AND "+commonGroupCol+" <> ?", DefaultUserGroup).
		Distinct().Pluck("group", &groups).Error; err != nil {
		return err
	}
	for _, group := range groups {
		known, err := IsUserGroupName(group)
		if err != nil {
			return err
		}
		if known {
			continue
		}
		var ids []int
		if err := DB.Model(&User{}).Where(commonGroupCol+" = ?", group).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if err := DB.Model(&User{}).Where(commonGroupCol+" = ?", group).Update("group", DefaultUserGroup).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if err := invalidateUserCache(id); err != nil {
				common.SysLog(fmt.Sprintf("failed to invalidate normalized user group cache for user %d: %v", id, err))
			}
		}
	}
	return nil
}

func migrateLOGDB() error {
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return migrateClickHouseLogDB()
	}
	if err := LOG_DB.AutoMigrate(&Log{}); err != nil {
		return err
	}
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		if err := migrateConsoleLogs(LOG_DB); err != nil {
			return err
		}
	}
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) && logRollupEnabled() {
		// The previous development-only schema used an ID checkpoint and price
		// dimensions. Remove it once before creating the final day-based schema.
		legacyCheckpointTable := LOG_DB.Migrator().HasTable("log_rollup_checkpoints")
		legacyRollupSchema := LOG_DB.Migrator().HasTable("channel_usage_rollups") &&
			(LOG_DB.Migrator().HasColumn("channel_usage_rollups", "group_ratio_raw") ||
				LOG_DB.Migrator().HasColumn("channel_usage_rollups", "billing_rate_raw"))
		if legacyCheckpointTable || legacyRollupSchema {
			if err := LOG_DB.Migrator().DropTable("channel_usage_rollups", "log_rollup_checkpoints", "log_rollup_state"); err != nil {
				return err
			}
		}
		return LOG_DB.AutoMigrate(&ChannelUsageRollup{}, &LogRollupState{})
	}
	return nil
}

func migrateClickHouseLogDB() error {
	ttlDays := clickHouseLogTTLDays()
	if err := LOG_DB.Exec(clickHouseLogCreateTableSQL(ttlDays)).Error; err != nil {
		return err
	}
	if err := LOG_DB.Exec("ALTER TABLE logs ADD COLUMN IF NOT EXISTS input_tokens_total Int32 DEFAULT 0").Error; err != nil {
		return err
	}
	if err := LOG_DB.Exec("ALTER TABLE logs ADD COLUMN IF NOT EXISTS cache_read_tokens Int32 DEFAULT 0").Error; err != nil {
		return err
	}
	if err := LOG_DB.Exec("ALTER TABLE logs ADD COLUMN IF NOT EXISTS cache_write_tokens Int32 DEFAULT 0").Error; err != nil {
		return err
	}
	if err := LOG_DB.Exec("ALTER TABLE logs ADD COLUMN IF NOT EXISTS cache_stats_available UInt8 DEFAULT 0").Error; err != nil {
		return err
	}
	return syncClickHouseLogTTL(ttlDays)
}

func clickHouseLogTTLDays() int {
	ttlDays := common.GetEnvOrDefault("LOG_SQL_CLICKHOUSE_TTL_DAYS", 0)
	if ttlDays < 0 {
		return 0
	}
	return ttlDays
}

func clickHouseLogTTLExpression(ttlDays int) string {
	if ttlDays <= 0 {
		return ""
	}
	return fmt.Sprintf("toDateTime(created_at) + INTERVAL %d DAY DELETE", ttlDays)
}

func clickHouseLogTTLClause(ttlDays int) string {
	expression := clickHouseLogTTLExpression(ttlDays)
	if expression == "" {
		return ""
	}
	return "\nTTL " + expression
}

func clickHouseLogCreateTableSQL(ttlDays int) string {
	return fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS logs (
	id Int64 DEFAULT 0,
	user_id Int32 DEFAULT 0,
	created_at Int64 DEFAULT 0,
	type Int32 DEFAULT 0,
	content String DEFAULT '',
	username String DEFAULT '',
	token_name String DEFAULT '',
	model_name String DEFAULT '',
	quota Int32 DEFAULT 0,
	prompt_tokens Int32 DEFAULT 0,
	completion_tokens Int32 DEFAULT 0,
	input_tokens_total Int32 DEFAULT 0,
	cache_read_tokens Int32 DEFAULT 0,
	cache_write_tokens Int32 DEFAULT 0,
	cache_stats_available UInt8 DEFAULT 0,
	use_time Int32 DEFAULT 0,
	is_stream UInt8 DEFAULT 0,
	channel_id Int32 DEFAULT 0,
	token_id Int32 DEFAULT 0,
	`+"`group`"+` String DEFAULT '',
	ip String DEFAULT '',
	request_id String DEFAULT '',
	upstream_request_id String DEFAULT '',
	other String DEFAULT ''
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(toDateTime(created_at))
ORDER BY (created_at, request_id)%s`, clickHouseLogTTLClause(ttlDays))
}

func syncClickHouseLogTTL(ttlDays int) error {
	expression := clickHouseLogTTLExpression(ttlDays)
	if expression != "" {
		return LOG_DB.Exec("ALTER TABLE logs MODIFY TTL " + expression).Error
	}

	hasTTL, err := clickHouseLogTableHasTTL()
	if err != nil {
		return err
	}
	if !hasTTL {
		return nil
	}
	return LOG_DB.Exec("ALTER TABLE logs REMOVE TTL").Error
}

func clickHouseLogTableHasTTL() (bool, error) {
	var createTableSQL string
	if err := LOG_DB.Raw("SHOW CREATE TABLE logs").Scan(&createTableSQL).Error; err != nil {
		return false, err
	}
	return clickHouseCreateTableHasTTL(createTableSQL), nil
}

func clickHouseCreateTableHasTTL(createTableSQL string) bool {
	upperSQL := strings.ToUpper(createTableSQL)
	return strings.Contains(upperSQL, "\nTTL ") || strings.Contains(upperSQL, " TTL ")
}

func migrateSubscriptionPlanPriceAmount() error {
	if !common.UsingMainDatabase(common.DatabaseTypePostgreSQL) ||
		!DB.Migrator().HasTable(&SubscriptionPlan{}) ||
		!DB.Migrator().HasColumn(&SubscriptionPlan{}, "price_amount") {
		return nil
	}

	var dataType string
	if err := DB.Raw(`SELECT data_type FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
		"subscription_plans", "price_amount").Scan(&dataType).Error; err != nil {
		return fmt.Errorf("inspect subscription_plans.price_amount: %w", err)
	}
	if dataType == "numeric" {
		return nil
	}
	if err := DB.Exec(`ALTER TABLE subscription_plans
		ALTER COLUMN price_amount TYPE decimal(10,6)
		USING price_amount::decimal(10,6)`).Error; err != nil {
		return fmt.Errorf("migrate subscription_plans.price_amount: %w", err)
	}
	return nil
}

// migrateTokenModelLimitsToText migrates model_limits column from varchar(1024) to text
// This is safe to run multiple times - it checks the column type first
func migrateTokenModelLimitsToText() error {
	// SQLite uses type affinity, so TEXT and VARCHAR are effectively the same — no migration needed
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		return nil
	}

	tableName := "tokens"
	columnName := "model_limits"

	if !DB.Migrator().HasTable(tableName) {
		return nil
	}

	if !DB.Migrator().HasColumn(&Token{}, columnName) {
		return nil
	}

	var alterSQL string
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		var dataType string
		if err := DB.Raw(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&dataType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if dataType == "text" {
			return nil
		}
		alterSQL = fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s TYPE text`, tableName, columnName)
	} else if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		var columnType string
		if err := DB.Raw(`SELECT COLUMN_TYPE FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&columnType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if strings.ToLower(columnType) == "text" {
			return nil
		}
		alterSQL = fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s text", tableName, columnName)
	} else {
		return nil
	}

	if alterSQL != "" {
		if err := DB.Exec(alterSQL).Error; err != nil {
			return fmt.Errorf("failed to migrate %s.%s to text: %w", tableName, columnName, err)
		}
		common.SysLog(fmt.Sprintf("Successfully migrated %s.%s to text", tableName, columnName))
	}
	return nil
}

func closeDB(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	return err
}

func CloseDB() error {
	if LOG_DB != DB {
		err := closeDB(LOG_DB)
		if err != nil {
			return err
		}
	}
	return closeDB(DB)
}

// checkMySQLChineseSupport ensures the MySQL connection and current schema
// default charset/collation can store Chinese characters. It allows common
// Chinese-capable charsets (utf8mb4, utf8, gbk, big5, gb18030) and panics otherwise.
func checkMySQLChineseSupport(db *gorm.DB) error {
	// 仅检测：当前库默认字符集/排序规则 + 各表的排序规则（隐含字符集）

	// Read current schema defaults
	var schemaCharset, schemaCollation string
	err := db.Raw("SELECT DEFAULT_CHARACTER_SET_NAME, DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = DATABASE()").Row().Scan(&schemaCharset, &schemaCollation)
	if err != nil {
		return fmt.Errorf("读取当前库默认字符集/排序规则失败 / Failed to read schema default charset/collation: %v", err)
	}

	toLower := func(s string) string { return strings.ToLower(s) }
	// Allowed charsets that can store Chinese text
	allowedCharsets := map[string]string{
		"utf8mb4": "utf8mb4_",
		"utf8":    "utf8_",
		"gbk":     "gbk_",
		"big5":    "big5_",
		"gb18030": "gb18030_",
	}
	isChineseCapable := func(cs, cl string) bool {
		csLower := toLower(cs)
		clLower := toLower(cl)
		if prefix, ok := allowedCharsets[csLower]; ok {
			if clLower == "" {
				return true
			}
			return strings.HasPrefix(clLower, prefix)
		}
		// 如果仅提供了排序规则，尝试按排序规则前缀判断
		for _, prefix := range allowedCharsets {
			if strings.HasPrefix(clLower, prefix) {
				return true
			}
		}
		return false
	}

	// 1) 当前库默认值必须支持中文
	if !isChineseCapable(schemaCharset, schemaCollation) {
		return fmt.Errorf("当前库默认字符集/排序规则不支持中文：schema(%s/%s)。请将库设置为 utf8mb4/utf8/gbk/big5/gb18030 / Schema default charset/collation is not Chinese-capable: schema(%s/%s). Please set to utf8mb4/utf8/gbk/big5/gb18030",
			schemaCharset, schemaCollation, schemaCharset, schemaCollation)
	}

	// 2) 所有物理表的排序规则（隐含字符集）必须支持中文
	type tableInfo struct {
		Name      string
		Collation *string
	}
	var tables []tableInfo
	if err := db.Raw("SELECT TABLE_NAME, TABLE_COLLATION FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'").Scan(&tables).Error; err != nil {
		return fmt.Errorf("读取表排序规则失败 / Failed to read table collations: %v", err)
	}

	var badTables []string
	for _, t := range tables {
		// NULL 或空表示继承库默认设置，已在上面校验库默认，视为通过
		if t.Collation == nil || *t.Collation == "" {
			continue
		}
		cl := *t.Collation
		// 仅凭排序规则判断是否中文可用
		ok := false
		lower := strings.ToLower(cl)
		for _, prefix := range allowedCharsets {
			if strings.HasPrefix(lower, prefix) {
				ok = true
				break
			}
		}
		if !ok {
			badTables = append(badTables, fmt.Sprintf("%s(%s)", t.Name, cl))
		}
	}

	if len(badTables) > 0 {
		// 限制输出数量以避免日志过长
		maxShow := 20
		shown := badTables
		if len(shown) > maxShow {
			shown = shown[:maxShow]
		}
		return fmt.Errorf(
			"存在不支持中文的表，请修复其排序规则/字符集。示例（最多展示 %d 项）：%v / Found tables not Chinese-capable. Please fix their collation/charset. Examples (showing up to %d): %v",
			maxShow, shown, maxShow, shown,
		)
	}
	return nil
}

var (
	lastPingTime time.Time
	pingMutex    sync.Mutex
)

func PingDB() error {
	pingMutex.Lock()
	defer pingMutex.Unlock()

	if time.Since(lastPingTime) < time.Second*10 {
		return nil
	}

	sqlDB, err := DB.DB()
	if err != nil {
		log.Printf("Error getting sql.DB from GORM: %v", err)
		return err
	}

	err = sqlDB.Ping()
	if err != nil {
		log.Printf("Error pinging DB: %v", err)
		return err
	}

	lastPingTime = time.Now()
	common.SysLog("Database pinged successfully")
	return nil
}
