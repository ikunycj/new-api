package model

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAffiliateSiteInfoIsScopedToCurrentDomain(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{})
	original := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.com"
	t.Cleanup(func() { system_setting.ServerAddress = original })
	first := User{Username: "site-first", AffCode: "SITE1", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	second := User{Username: "site-second", AffCode: "SITE2", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&first).Error)
	require.NoError(t, DB.Create(&second).Error)
	a, b := "a.example.com", "b.example.com"
	createAffiliateUserOverride(t, first.Id, first.Id, AffiliateUserOverride{AffiliateDomain: &a})
	createAffiliateUserOverride(t, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &b})
	change := map[string]json.RawMessage{"SystemName": json.RawMessage(`"A site"`), "Footer": json.RawMessage(`"A footer"`)}
	require.ErrorIs(t, UpdateAffiliateSiteInfo(second.Id, a, change), ErrAgentSiteDomainChanged)
	require.NoError(t, UpdateAffiliateSiteInfo(first.Id, a, change))

	info, err := GetAffiliateSiteInfo(first.Id)
	require.NoError(t, err)
	assert.Equal(t, a, info.Domain)
	assert.Equal(t, "A site", info.Values.SystemName)
	public, err := SiteValuesForHost("A.EXAMPLE.COM.:443")
	require.NoError(t, err)
	assert.Equal(t, info.Values, public)
	for _, host := range []string{b, "a.other.com", "example.com", "a"} {
		public, err = SiteValuesForHost(host)
		require.NoError(t, err)
		assert.Equal(t, common.SystemName, public.SystemName)
	}

	newDomain := "renamed.example.com"
	err = DB.Transaction(func(tx *gorm.DB) error {
		return saveAffiliateUserOverrideWithTx(tx, first.Id, first.Id, AffiliateUserOverride{AffiliateDomain: &newDomain})
	})
	require.NoError(t, err)
	err = DB.Transaction(func(tx *gorm.DB) error {
		return saveAffiliateUserOverrideWithTx(tx, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &a})
	})
	require.NoError(t, err)
	require.ErrorIs(t, UpdateAffiliateSiteInfo(first.Id, a, change), ErrAgentSiteDomainChanged)
	for _, host := range []string{a, newDomain} {
		public, err = SiteValuesForHost(host)
		require.NoError(t, err)
		assert.Equal(t, common.SystemName, public.SystemName)
	}
}

func TestAffiliateSiteInfoRejectsProtectedOptions(t *testing.T) {
	for _, field := range []string{"ServerAddress", "TopUpLink", "legal.user_agreement", "legal.privacy_policy"} {
		require.ErrorContains(t, UpdateAffiliateSiteInfo(1, "a.example.com", map[string]json.RawMessage{field: json.RawMessage(`"changed"`)}), "不允许修改")
	}
}

func TestAffiliateSiteInfoRequiresUniqueResolvedDomain(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{})
	original := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.com"
	t.Cleanup(func() { system_setting.ServerAddress = original })
	first := User{Username: "legacy-owner", AffCode: "legacy", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	second := User{Username: "other-owner", AffCode: "other", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&first).Error)
	require.NoError(t, DB.Create(&second).Error)
	label, domain := "sales", "sales.example.com"
	createAffiliateUserOverride(t, first.Id, first.Id, AffiliateUserOverride{AffiliateDomain: &label})
	change := map[string]json.RawMessage{"SystemName": json.RawMessage(`"Sales"`)}
	require.NoError(t, UpdateAffiliateSiteInfo(first.Id, domain, change))
	err := DB.Transaction(func(tx *gorm.DB) error {
		return saveAffiliateUserOverrideWithTx(tx, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &domain})
	})
	require.ErrorIs(t, err, ErrAffiliateDomainTaken)
	// A pre-existing conflict cannot authorize either account to publish.
	createAffiliateUserOverride(t, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &domain})
	for _, userID := range []int{first.Id, second.Id} {
		info, err := GetAffiliateSiteInfo(userID)
		require.NoError(t, err)
		assert.Empty(t, info.Domain)
		require.ErrorIs(t, UpdateAffiliateSiteInfo(userID, domain, change), ErrAgentSiteDomainChanged)
	}
	site, err := SiteValuesForHost(domain)
	require.NoError(t, err)
	assert.Equal(t, common.SystemName, site.SystemName)
}
