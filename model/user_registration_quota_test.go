package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestNewUserQuotaIPWindowPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &Option{}, &Log{}, &AffiliateQuotaAccount{})

	const optionKey = "NewUserQuotaIPWindowMinutes"
	const initialQuota = 10000
	const sharedIP = "192.0.2.12"
	common.OptionMapRWMutex.Lock()
	previousOptions := common.OptionMap
	previousWindow, exists := previousOptions[optionKey]
	if !exists {
		previousWindow = "0"
	}
	previousQuota := common.QuotaForNewUser
	common.OptionMap = make(map[string]string)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		require.NoError(t, updateOptionMap(optionKey, previousWindow))
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.OptionMap = previousOptions
		common.QuotaForNewUser = previousQuota
	})
	require.NoError(t, UpdateOption("QuotaForNewUser", "10000"))
	require.NoError(t, UpdateOption(optionKey, "60"))
	for _, invalid := range []string{"-1", "0.5", "2147483648"} {
		assert.Error(t, UpdateOption(optionKey, invalid), "accepted minutes %s", invalid)
	}
	var savedOption Option
	require.NoError(t, DB.First(&savedOption, &Option{Key: optionKey}).Error)
	assert.Equal(t, "60", savedOption.Value)

	assertQuota := func(user User, quota int) {
		t.Helper()
		var saved User
		require.NoError(t, DB.First(&saved, user.Id).Error)
		assert.Equal(t, quota, saved.Quota, "quota for %s", saved.Username)
		var logs []Log
		require.NoError(t, LOG_DB.Where("user_id = ? AND type = ?", user.Id, LogTypeSystem).Find(&logs).Error)
		if quota == 0 {
			assert.Empty(t, logs)
			return
		}
		require.Len(t, logs, 1)
		assert.Equal(t, "新用户注册赠送 "+logger.LogQuota(quota), logs[0].Content)
	}
	register := func(username, ip string, quota int) User {
		t.Helper()
		user := User{Username: username, CreatedIP: ip, OnboardingVersion: NewUserOnboardingVersion()}
		require.NoError(t, user.Insert(0))
		assertQuota(user, quota)
		return user
	}

	first := register("first-registration", sharedIP, initialQuota)
	oauthUser := User{
		Username: "same-ip-oauth", CreatedIP: "::ffff:" + sharedIP,
		OnboardingVersion: NewUserOnboardingVersion(),
	}
	require.NoError(t, DB.Transaction(func(tx *gorm.DB) error {
		return oauthUser.InsertWithTx(tx, 0)
	}))
	oauthUser.FinalizeOAuthUserCreation(0)
	assertQuota(oauthUser, 0)
	register("other-ip", "198.51.100.12", initialQuota)

	outsideWindow := time.Now().Add(-2 * time.Hour).Unix()
	require.NoError(t, DB.Model(&first).UpdateColumn("created_at", outsideWindow).Error)
	require.NoError(t, DB.Delete(&oauthUser).Error)

	// The recent OAuth signup still counts after it was denied the bonus and deleted.
	third := register("after-deleted-registration", sharedIP, 0)
	require.NoError(t, DB.Unscoped().Model(&User{}).Where("id IN ?", []int{oauthUser.Id, third.Id}).
		UpdateColumn("created_at", outsideWindow).Error)
	register("after-window-expired", sharedIP, initialQuota)

	require.NoError(t, UpdateOption(optionKey, "0"))
	register("with-window-disabled", sharedIP, initialQuota)
}
