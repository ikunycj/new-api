package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
