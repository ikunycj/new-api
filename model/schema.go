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
		&TrialQuotaClaim{},
		&TrialQuotaGrant{},
		&AgentApplication{},
		&PasskeyCredential{},
		&Option{},
		&PricingGroupStrategy{},
		&ChannelIQTestRun{},
		&PricingGroup{},
		&PricingGroupTag{},
		&PricingGroupTagBinding{},
		&ContentTranslation{},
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
	if err := db.Migrator().CreateTable(mainSchemaModels()...); err != nil {
		return err
	}
	return db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_content_translation_source_locale ON content_translations (resource_type, resource_id, field) WHERE method = 'source'").Error
}

// MigrateMainSchema reconciles the current tables, columns, constraints and
// indexes in an existing PostgreSQL database. It deliberately does not seed data or
// convert legacy configuration, because those operations need their own
// deployment-level review.
func MigrateMainSchema(db *gorm.DB) error {
	return migrateSchema(db, mainSchemaLock, SchemaMigrate, migrateMainSchema)
}

func migrateMainSchema(tx *gorm.DB, canCreate bool) error {
	if !tx.Migrator().HasTable(&PricingGroup{}) ||
		!tx.Migrator().HasTable(&PricingGroupStrategy{}) ||
		!tx.Migrator().HasTable(&SubscriptionPlan{}) {
		return errors.New("启动自动迁移前需先完成定价分组数据切换")
	}
	if !tx.Migrator().HasColumn(&PricingGroup{}, "deleted_at") {
		return errors.New("请先离线执行 scripts/migrate-pricing-group-identities.sql 完成分组 ID 迁移")
	}
	if tx.Migrator().HasColumn(&PricingGroup{}, "code") {
		return errors.New("请先离线执行 scripts/migrate-pricing-group-selectors.sql 移除分组编码")
	}
	if tx.Migrator().HasTable("subscription_plan_groups") {
		return errors.New("请先离线执行 scripts/migrate-subscription-single-group.sql 恢复套餐单分组")
	}
	if !tx.Migrator().HasColumn(&SubscriptionPlan{}, "price_quota") {
		return errors.New("请先离线执行 scripts/migrate-subscription-price-quota.sql 将套餐价格转换为 Quota")
	}
	if tx.Migrator().HasColumn(&BillingGroupChannel{}, "weight") {
		return errors.New("请先离线执行 scripts/remove-channel-route-weight.sql 移除渠道固定权重")
	}
	if tx.Migrator().HasColumn(&ChannelMonitor{}, "visible") {
		return errors.New("请先离线执行 scripts/remove-channel-monitor-visible.sql 移除监控展示开关")
	}
	// AutoMigrate adds the new color check by name but keeps the older,
	// preset-only check. Replace it in the same migration transaction.
	const presetOnlyColor = "chk_pricing_group_tags_color"
	hasPresetOnlyColor := tx.Migrator().HasConstraint(&PricingGroupTag{}, presetOnlyColor)
	if !canCreate {
		if hasPresetOnlyColor {
			return errors.New("请由数据库所有者离线升级 pricing_group_tags 的颜色约束")
		}
		if err := verifySchema(tx, mainSchemaModels()); err != nil {
			return err
		}
		var hasSourceIndex bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'content_translations' AND indexname = 'idx_content_translation_source_locale')").Scan(&hasSourceIndex).Error; err != nil {
			return err
		}
		if !hasSourceIndex {
			return errors.New("请由数据库所有者离线升级，缺少索引 content_translations.idx_content_translation_source_locale")
		}
		return nil
	}
	if err := tx.AutoMigrate(mainSchemaModels()...); err != nil {
		return err
	}
	if err := tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_content_translation_source_locale ON content_translations (resource_type, resource_id, field) WHERE method = 'source'").Error; err != nil {
		return err
	}
	if hasPresetOnlyColor {
		return tx.Migrator().DropConstraint(&PricingGroupTag{}, presetOnlyColor)
	}
	return nil
}

// SeedMainDatabase installs the defaults that belong to a new site.
func SeedMainDatabase(db *gorm.DB) error {
	if err := db.Create(&UserGroup{Name: DefaultUserGroup}).Error; err != nil {
		return err
	}
	return seedPricingGroups(db)
}
