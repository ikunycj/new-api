package model

import (
	"fmt"
	"math"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	quotaAccountingBasisKey        = "QuotaAccountingBasis"
	quotaAccountingCutoverRateKey  = "QuotaAccountingCutoverRate"
	quotaAccountingBasisUSD        = "USD"
	quotaAccountingLogCutoverTable = "quota_log_accounting_basis"
)

func ensureQuotaAccountingBasis(db *gorm.DB, master bool) error {
	if db.Migrator().HasTable(&Option{}) {
		var marker Option
		result := db.Where(&Option{Key: quotaAccountingBasisKey}).Limit(1).Find(&marker)
		if result.Error != nil {
			return result.Error
		}
		if marker.Value == quotaAccountingBasisUSD {
			return nil
		}
	} else if master && !db.Migrator().HasTable(&User{}) && !db.Migrator().HasTable(&Log{}) {
		// Commit the marker before the remaining schema and setup are created,
		// so a restart during first startup can finish initializing the database.
		return db.Transaction(func(tx *gorm.DB) error {
			if err := tx.AutoMigrate(&Option{}); err != nil {
				return err
			}
			return tx.Create(&Option{Key: quotaAccountingBasisKey, Value: quotaAccountingBasisUSD}).Error
		})
	}

	return fmt.Errorf("database quota basis has not been verified as USD: complete the cutover in docs/billing/usd-quota-cutover.md before starting")
}

func verifyQuotaLogCutover(mainDB, logDB *gorm.DB) error {
	var marker Option
	result := mainDB.Where(&Option{Key: quotaAccountingCutoverRateKey}).Limit(1).Find(&marker)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}

	rate, err := strconv.ParseFloat(marker.Value, 64)
	if err != nil || rate < 1 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return fmt.Errorf("invalid database quota cutover rate")
	}
	if !common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		return fmt.Errorf("quota cutover log verification requires the migrated PostgreSQL log database")
	}

	if logDB.Migrator().HasTable(quotaAccountingLogCutoverTable) {
		var count int64
		if err := logDB.Table(quotaAccountingLogCutoverTable).
			Where("id = ? AND cutover_rate = CAST(? AS numeric)", 1, marker.Value).Count(&count).Error; err != nil {
			return err
		}
		if count == 1 {
			return nil
		}
	}
	return fmt.Errorf("log database quota cutover does not match the primary database: run bin/migration_cny_to_usd_log_quota.sql with the same rate")
}
