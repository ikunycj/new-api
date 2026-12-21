package model

import (
	"errors"

	"gorm.io/gorm"
)

// mainSchemaModels is the single model list shared by fresh-database setup and
// additive upgrades of an existing PostgreSQL database.
func mainSchemaModels() []any {
	return []any{
		&Channel{},
		&ChannelPricingGroup{},
		&Token{},
		&UserGroup{},
		&User{},
		&PasskeyCredential{},
		&Option{},
		&PricingGroupStrategy{},
		&PricingGroup{},
		&PublicSiteFile{},
		&PublicSiteDocumentImage{},
		&Redemption{},
		&Ability{},
		&Midjourney{},
		&TopUp{},
		&UsageIncident{},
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
	}
}

// CreateMainSchema installs the current business tables in an empty schema.
func CreateMainSchema(db *gorm.DB) error {
	return db.Migrator().CreateTable(mainSchemaModels()...)
}

// MigrateMainSchema reconciles the current tables, columns, constraints and
// indexes in an existing PostgreSQL database. It deliberately does not seed data or
// convert legacy configuration, because those operations need their own
// deployment-level review.
func MigrateMainSchema(db *gorm.DB) error {
	return migrateSchema(db, "new_api_main_schema_migration", func(tx *gorm.DB) error {
		if !tx.Migrator().HasTable(&PricingGroup{}) ||
			!tx.Migrator().HasTable(&PricingGroupStrategy{}) ||
			!tx.Migrator().HasColumn(&SubscriptionPlan{}, "pricing_group_id") {
			return errors.New("启动自动迁移前需先完成定价分组数据切换")
		}
		if !tx.Migrator().HasColumn(&PricingGroup{}, "deleted_at") {
			return errors.New("请先离线执行 scripts/migrate-pricing-group-identities.sql 完成分组 ID 迁移")
		}
		if tx.Migrator().HasColumn(&PricingGroup{}, "code") {
			return errors.New("请先离线执行 scripts/migrate-pricing-group-selectors.sql 移除分组编码")
		}
		if tx.Migrator().HasColumn(&ChannelMonitor{}, "visible") {
			return errors.New("请先离线执行 scripts/remove-channel-monitor-visible.sql 移除监控展示开关")
		}
		return tx.AutoMigrate(mainSchemaModels()...)
	})
}

// SeedMainDatabase installs the defaults that belong to a new site.
func SeedMainDatabase(db *gorm.DB) error {
	if err := db.Create(&UserGroup{Name: DefaultUserGroup}).Error; err != nil {
		return err
	}
	return seedPricingGroups(db)
}
