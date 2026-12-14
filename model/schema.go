package model

import "gorm.io/gorm"

// CreateMainSchema installs the current business tables in an empty schema.
func CreateMainSchema(db *gorm.DB) error {
	return db.Migrator().CreateTable(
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
	)
}

// SeedMainDatabase installs the defaults that belong to a new site.
func SeedMainDatabase(db *gorm.DB) error {
	if err := db.Create(&UserGroup{Name: DefaultUserGroup}).Error; err != nil {
		return err
	}
	return seedPublicSiteDocuments(db)
}
