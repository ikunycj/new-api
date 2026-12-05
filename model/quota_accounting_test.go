package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuotaAccountingRejectsLegacyDatabaseOnEveryNode(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{}, &User{})
	require.NoError(t, DB.Create(&Option{Key: "BillingUSDToCNYRate", Value: "7"}).Error)
	require.NoError(t, DB.Create(&User{Username: "legacy", AffCode: "legacy", Quota: 34_000_000}).Error)

	for _, master := range []bool{true, false} {
		require.ErrorContains(t, ensureQuotaAccountingBasis(DB, master), "has not been verified as USD")
	}

	var rate Option
	require.NoError(t, DB.Where(&Option{Key: "BillingUSDToCNYRate"}).First(&rate).Error)
	assert.Equal(t, "7", rate.Value)
	var user User
	require.NoError(t, DB.First(&user).Error)
	assert.Equal(t, 34_000_000, user.Quota)
}

func TestQuotaAccountingBootstrapsFreshDatabaseOnce(t *testing.T) {
	setupPostgresAnalyticsTestDB(t)

	require.ErrorContains(t, ensureQuotaAccountingBasis(DB, false), "has not been verified as USD")
	require.NoError(t, ensureQuotaAccountingBasis(DB, true))
	require.NoError(t, ensureQuotaAccountingBasis(DB, true))
	require.NoError(t, ensureQuotaAccountingBasis(DB, false))
	require.NoError(t, verifyQuotaLogCutover(DB, LOG_DB))
}

func TestQuotaAccountingRequiresLogDatabaseWithTheSameCutover(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{})
	require.NoError(t, DB.Create(&[]Option{
		{Key: quotaAccountingBasisKey, Value: quotaAccountingBasisUSD},
		{Key: quotaAccountingCutoverRateKey, Value: "7.00"},
		{Key: "USDExchangeRate", Value: "6.9"},
	}).Error)
	require.NoError(t, ensureQuotaAccountingBasis(DB, true))
	require.ErrorContains(t, verifyQuotaLogCutover(DB, LOG_DB), "does not match the primary database")

	// A separate PostgreSQL schema substitutes for a separately routed log DB.
	require.NoError(t, LOG_DB.Exec("CREATE SCHEMA quota_log_cutover_test").Error)
	require.NoError(t, LOG_DB.Exec("CREATE TABLE quota_log_cutover_test.quota_log_accounting_basis (id smallint PRIMARY KEY, cutover_rate numeric NOT NULL)").Error)
	require.NoError(t, LOG_DB.Exec("INSERT INTO quota_log_cutover_test.quota_log_accounting_basis VALUES (1, 6.9)").Error)
	require.NoError(t, LOG_DB.Exec("SELECT set_config('search_path', 'quota_log_cutover_test, ' || current_setting('search_path'), true)").Error)
	require.ErrorContains(t, verifyQuotaLogCutover(DB, LOG_DB), "does not match the primary database")
	require.NoError(t, LOG_DB.Exec("UPDATE quota_log_cutover_test.quota_log_accounting_basis SET cutover_rate = 7").Error)
	require.NoError(t, verifyQuotaLogCutover(DB, LOG_DB))
}

func TestQuotaAccountingMarkersCannotBeWrittenThroughOptions(t *testing.T) {
	for _, key := range []string{quotaAccountingBasisKey, quotaAccountingCutoverRateKey} {
		require.Error(t, UpdateOption(key, "invalid"))
		require.Error(t, UpdateOptionsBulk(map[string]string{key: "invalid"}))
	}
}

func TestTransferPreservesAccessToImportedAffiliateQuota(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateReward{}, &AffiliateQuotaAccount{}, &AffiliateQuotaLedger{}, &AffiliateBalanceTransfer{})
	const imported = 4_857_143
	user := User{Username: "legacy-referral", AffCode: "legacy-referral", AffQuota: imported, AffHistoryQuota: imported}
	require.NoError(t, DB.Create(&user).Error)

	transfer, err := CreateAffiliateBalanceTransfer(user.Id, imported, "migration-transfer")
	require.NoError(t, err)
	assert.EqualValues(t, imported, transfer.AmountQuota)
	assert.Zero(t, transfer.AffiliateBalanceAfter)
	assert.Equal(t, imported, getUserQuotaForPaymentGuardTest(t, user.Id))
	_, err = CreateAffiliateBalanceTransfer(user.Id, 1, "migration-overdraw")
	require.ErrorIs(t, err, ErrAffiliateBalance)
}
