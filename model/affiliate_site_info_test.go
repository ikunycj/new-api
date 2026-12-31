package model

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeAffiliateSiteOverridesUsesRootValuesWhenEmpty(t *testing.T) {
	root := AffiliateSiteValues{
		SystemName:      "Root name",
		Logo:            "https://root.example/logo.png",
		Footer:          "Root footer",
		About:           "Root contact",
		HomePageContent: "Root home",
		CustomerService: "Root support",
		SiteThemeCustomization: system_setting.SiteThemeCustomization{
			Preset: "anthropic",
		},
	}

	got, err := mergeAffiliateSiteOverrides(root, `{"SystemName":"","Logo":" ","Footer":"","About":"","HomePageContent":"","CustomerService":"","SiteThemeCustomization":null}`)
	require.NoError(t, err)
	assert.Equal(t, root, got)

	got, err = mergeAffiliateSiteOverrides(root, `{"SystemName":"Agent name"}`)
	require.NoError(t, err)
	assert.Equal(t, "Agent name", got.SystemName)
	assert.Equal(t, root.Logo, got.Logo)
	assert.Equal(t, root.SiteThemeCustomization, got.SiteThemeCustomization)
}

func TestAffiliateSiteInfoAllowsAgentToConfigureAndClearSubdomain(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	original := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.com"
	t.Cleanup(func() { system_setting.ServerAddress = original })
	agent := User{Username: "site-agent", AffCode: "SITEAGENT", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&agent).Error)
	rootValues := defaultAffiliateSiteValues()
	info, err := GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Empty(t, info.Values.SystemName)
	assert.Empty(t, info.Values.Logo)
	assert.Empty(t, info.Values.Footer)
	assert.Empty(t, info.Values.About)
	assert.Empty(t, info.Values.HomePageContent)
	assert.Empty(t, info.Values.CustomerService)
	assert.Nil(t, info.Values.SiteThemeCustomization)
	require.ErrorContains(t,
		UpdateAffiliateSiteInfo(agent.Id, "", nil, map[string]json.RawMessage{
			"Footer": json.RawMessage(`"agent footer"`),
		}),
		"请先配置二级域名",
	)

	label := "sales"
	changes := map[string]json.RawMessage{"SystemName": json.RawMessage(`"Sales site"`)}
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, "", &label, changes))

	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, "sales.example.com", info.Domain)
	assert.Equal(t, "example.com", info.DomainSuffix)
	assert.Equal(t, "Sales site", info.Values.SystemName)
	payload, err := common.Marshal(info)
	require.NoError(t, err)
	for _, protected := range []string{"ServerAddress", "TopUpLink", "legal.user_agreement", "legal.privacy_policy"} {
		assert.NotContains(t, string(payload), protected)
	}

	newLabel := "renamed"
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, &newLabel, nil))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, "renamed.example.com", info.Domain)
	assert.Equal(t, "Sales site", info.Values.SystemName)
	public, err := SiteValuesForHost(info.Domain)
	require.NoError(t, err)
	assert.Equal(t, "Sales site", public.SystemName)

	emptySystemName := map[string]json.RawMessage{"SystemName": json.RawMessage(`""`)}
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, nil, emptySystemName))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Empty(t, info.Values.SystemName)
	public, err = SiteValuesForHost(info.Domain)
	require.NoError(t, err)
	assert.Equal(t, rootValues.SystemName, public.SystemName)

	themeOverride := map[string]json.RawMessage{
		"SiteThemeCustomization": json.RawMessage(`{"preset":"anthropic"}`),
	}
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, nil, themeOverride))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	require.NotNil(t, info.Values.SiteThemeCustomization)
	assert.Equal(t, "anthropic", info.Values.SiteThemeCustomization.Preset)

	clearThemeOverride := map[string]json.RawMessage{
		"SiteThemeCustomization": json.RawMessage(`null`),
	}
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, nil, clearThemeOverride))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Nil(t, info.Values.SiteThemeCustomization)
	public, err = SiteValuesForHost(info.Domain)
	require.NoError(t, err)
	assert.Equal(t, rootValues.SiteThemeCustomization, public.SiteThemeCustomization)

	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, nil, changes))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)

	empty := ""
	require.ErrorContains(t,
		UpdateAffiliateSiteInfo(agent.Id, info.Domain, &empty, changes),
		"二级域名为空时不能修改其他配置",
	)
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, info.Domain, &empty, nil))
	info, err = GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Empty(t, info.Domain)
	assert.Equal(t, "Sales site", info.Values.SystemName)
	public, err = SiteValuesForHost("renamed.example.com")
	require.NoError(t, err)
	assert.Equal(t, common.SystemName, public.SystemName)
}

func TestAffiliateSiteInfoRejectsStaleOrUnavailableSubdomains(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	original := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.com"
	t.Cleanup(func() { system_setting.ServerAddress = original })
	first := User{Username: "site-first", AffCode: "SITE1", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	second := User{Username: "site-second", AffCode: "SITE2", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&first).Error)
	require.NoError(t, DB.Create(&second).Error)
	createAffiliateUserOverride(t, first.Id, first.Id, AffiliateUserOverride{})
	otherDomain := "sales"
	createAffiliateUserOverride(t, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &otherDomain})

	sales := "sales"
	require.ErrorIs(t, UpdateAffiliateSiteInfo(first.Id, "", &sales, nil), ErrAffiliateDomainTaken)
	for _, invalid := range []string{"admin", "api", "a.b", "bad_label"} {
		require.ErrorIs(t, UpdateAffiliateSiteInfo(first.Id, "", &invalid, nil), ErrAffiliateDomainInvalid)
	}

	_, err := GetAffiliateSiteInfo(first.Id)
	require.NoError(t, err)
	require.ErrorIs(t, UpdateAffiliateSiteInfo(second.Id, "", nil, nil), ErrAgentSiteDomainChanged)
}

func TestAffiliateSiteInfoReservesLabelUntilServerAddressIsConfigured(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	original := system_setting.ServerAddress
	system_setting.ServerAddress = ""
	t.Cleanup(func() { system_setting.ServerAddress = original })
	first := User{Username: "site-full-domain-first", AffCode: "SITEFULL1", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	second := User{Username: "site-full-domain-second", AffCode: "SITEFULL2", Role: common.RoleAgent, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&first).Error)
	require.NoError(t, DB.Create(&second).Error)

	label := "erji"
	changes := map[string]json.RawMessage{"SystemName": json.RawMessage(`"Sales site"`)}
	require.NoError(t, UpdateAffiliateSiteInfo(first.Id, "", &label, nil))

	info, err := GetAffiliateSiteInfo(first.Id)
	require.NoError(t, err)
	assert.Equal(t, label, info.Domain)
	assert.Empty(t, info.DomainSuffix)
	require.NoError(t, UpdateAffiliateSiteInfo(first.Id, info.Domain, nil, changes))
	duplicate := "ERJI"
	require.ErrorIs(t, UpdateAffiliateSiteInfo(second.Id, "", &duplicate, nil), ErrAffiliateDomainTaken)
	fullDomain := "erji.example.com"
	require.ErrorIs(t, UpdateAffiliateSiteInfo(second.Id, "", &fullDomain, nil), ErrAffiliateDomainInvalid)

	public, err := SiteValuesForHost(fullDomain)
	require.NoError(t, err)
	assert.Equal(t, common.SystemName, public.SystemName)
	_, matched, err := ResolveAffiliateInviterByHost(fullDomain)
	require.NoError(t, err)
	assert.False(t, matched)

	legacyDomain := "shop.example.org"
	createAffiliateUserOverride(t, second.Id, second.Id, AffiliateUserOverride{AffiliateDomain: &legacyDomain})
	legacyLabel := "shop"
	require.ErrorIs(t, UpdateAffiliateSiteInfo(first.Id, info.Domain, &legacyLabel, nil), ErrAffiliateDomainTaken)

	for _, address := range []string{"example.com", "https://EXAMPLE.com:8443/console"} {
		system_setting.ServerAddress = address
		info, err = GetAffiliateSiteInfo(first.Id)
		require.NoError(t, err)
		assert.Equal(t, "example.com", info.DomainSuffix)
		assert.Equal(t, fullDomain, info.Domain)
		public, err = SiteValuesForHost(fullDomain)
		require.NoError(t, err)
		assert.Equal(t, "Sales site", public.SystemName)
		id, matched, err := ResolveAffiliateInviterByHost(fullDomain)
		require.NoError(t, err)
		assert.True(t, matched)
		assert.Equal(t, first.Id, id)
	}
	for _, host := range []string{"erji", "erji.example.org", "a.erji.example.com"} {
		public, err = SiteValuesForHost(host)
		require.NoError(t, err)
		assert.Equal(t, common.SystemName, public.SystemName)
		_, matched, err = ResolveAffiliateInviterByHost(host)
		require.NoError(t, err)
		assert.False(t, matched)
	}
}

func TestAffiliateSiteInfoRejectsProtectedOptions(t *testing.T) {
	for _, field := range []string{"ServerAddress", "TopUpLink", "legal.user_agreement", "legal.privacy_policy"} {
		require.ErrorContains(t,
			UpdateAffiliateSiteInfo(1, "", nil, map[string]json.RawMessage{field: json.RawMessage(`"changed"`)}),
			"不允许修改",
		)
	}
}
