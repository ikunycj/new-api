package model

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentApplicationPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, DB.AutoMigrate(&User{}, &AffiliateUserOverride{}, &AgentApplication{}))
	prev := system_setting.ServerAddress
	t.Cleanup(func() { system_setting.ServerAddress = prev })
	system_setting.ServerAddress = "https://example.org"
	create := func(name string, role int) int {
		t.Helper()
		user := User{Username: name, AffCode: name, Role: role, Status: common.UserStatusEnabled}
		require.NoError(t, DB.Create(&user).Error)
		return user.Id
	}
	a, b := create("first", common.RoleCommonUser), create("second", common.RoleCommonUser)
	admin := create("admin", common.RoleAdminUser)
	agent := create("agent", common.RoleAgent)
	const ip = "192.0.2.1"
	for _, tc := range []struct {
		id    int
		role  int
		label string
	}{{agent, common.RoleAgent, "existing"}, {admin, common.RoleAdminUser, "manager"}, {create("root", common.RoleRootUser), common.RoleRootUser, "owner"}} {
		request, err := SubmitAgentApplication(tc.id, tc.label, ip)
		require.NoError(t, err)
		require.NoError(t, DecideAgentApplication(request.ID, 1, 99, TicketApproved, "", nil))
		state, err := GetAgentApplication(tc.id)
		require.NoError(t, err)
		assert.Equal(t, tc.role, state.Role)
		assert.Equal(t, tc.label+".example.org", state.Domain)
		_, err = SubmitAgentApplication(tc.id, tc.label, ip)
		assert.ErrorIs(t, err, ErrAgentDomainUnchanged)
	}
	for _, label := range []string{"", "api", "a.b", "www", "a:3000", "-x", "x-"} {
		_, err := SubmitAgentApplication(a, label, ip)
		assert.ErrorIs(t, err, ErrAffiliateDomainInvalid)
	}
	first, err := SubmitAgentApplication(a, " Team ", ip)
	require.NoError(t, err)
	assert.Equal(t, "team", first.Subdomain)
	assert.ErrorIs(t, CheckAgentSubdomain("TEAM"), ErrAffiliateDomainTaken)
	_, err = SubmitAgentApplication(a, "another", ip)
	assert.ErrorIs(t, err, ErrAgentPending)
	_, err = SubmitAgentApplication(b, "team", ip)
	assert.ErrorIs(t, err, ErrAffiliateDomainTaken)
	label := "team"
	assert.ErrorIs(t, UpdateAffiliateSiteInfo(agent, "existing.example.org", &label, nil), ErrAffiliateDomainTaken)
	second, err := SubmitAgentApplication(b, "other", ip)
	require.NoError(t, err)
	err = DecideAgentApplication(second.ID, 1, admin, TicketApproved, "", &label)
	require.ErrorIs(t, err, ErrAffiliateDomainTaken)
	state, err := GetAgentApplication(b)
	require.NoError(t, err)
	require.NotNil(t, state.Application)
	assert.Equal(t, common.RoleCommonUser, state.Role)
	assert.Equal(t, TicketPending, state.Application.Status)
	assert.Empty(t, state.Domain)
	require.NoError(t, DecideAgentApplication(first.ID, 1, admin, TicketRejected, "change name", nil))
	state, err = GetAgentApplication(a)
	require.NoError(t, err)
	assert.Equal(t, "change name", state.Application.Reason)
	require.NoError(t, CheckAgentSubdomain(label))
	require.NoError(t, DecideAgentApplication(second.ID, 1, admin, TicketApproved, "", &label))
	assert.ErrorIs(t, DecideAgentApplication(second.ID, 1, admin, TicketRejected, "late", nil), ErrTicketProcessed)
	state, err = GetAgentApplication(b)
	require.NoError(t, err)
	assert.Equal(t, common.RoleAgent, state.Role)
	assert.Equal(t, "team.example.org", state.Domain)
	assert.Equal(t, "other", state.Application.Subdomain)
	assert.Equal(t, state.Domain, state.Application.ApprovedDomain)
	assert.ErrorIs(t, CheckAgentSubdomain(label), ErrAffiliateDomainTaken)
	retry, err := SubmitAgentApplication(a, "other", ip)
	require.NoError(t, err)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", a).Update("role", common.RoleAgent).Error)
	label = "current"
	require.NoError(t, UpdateAffiliateSiteInfo(a, "", &label, nil))
	assert.ErrorIs(t, DecideAgentApplication(retry.ID, 1, admin, TicketApproved, "", nil), ErrAgentSiteDomainChanged)
	state, err = GetAgentApplication(a)
	require.NoError(t, err)
	assert.Equal(t, "current.example.org", state.Domain)
	require.NoError(t, DecideAgentApplication(retry.ID, 1, admin, TicketRejected, "already agent", nil))
}

func TestAgentApplicationChangeDomainPostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	prev := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.org"
	t.Cleanup(func() { system_setting.ServerAddress = prev })
	agent := User{Username: "agent", AffCode: "agent", Role: common.RoleAgent}
	require.NoError(t, DB.Create(&agent).Error)
	label := "original"
	rate := int64(2450)
	require.NoError(t, DB.Create(&AffiliateUserOverride{UserID: agent.Id, AffiliateDomain: &label, UpdatedBy: 99, RewardRateBps: &rate}).Error)
	require.NoError(t, DB.Table("affiliate_user_overrides").Where("user_id = ?", agent.Id).Update("site_info", `{"SystemName":"Original site"}`).Error)
	const ip = "192.0.2.1"
	_, err := SubmitAgentApplication(agent.Id, " Original ", ip)
	require.ErrorIs(t, err, ErrAgentDomainUnchanged)
	request, err := SubmitAgentApplication(agent.Id, "new", ip)
	require.NoError(t, err)
	assert.Equal(t, "original.example.org", request.PreviousDomain)
	require.ErrorIs(t, DecideAgentApplication(request.ID, 1, 99, TicketApproved, "", &label), ErrAgentDomainUnchanged)
	require.NoError(t, DecideAgentApplication(request.ID, 1, 99, TicketRejected, "try again", nil))
	state, err := GetAgentApplication(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, "original.example.org", state.Domain)
	request, err = SubmitAgentApplication(agent.Id, "new", ip)
	require.NoError(t, err)
	final := "approved"
	require.NoError(t, DecideAgentApplication(request.ID, 1, 99, TicketApproved, "", &final))
	require.NoError(t, CheckAgentSubdomain("original"))
	site, err := GetAffiliateSiteInfo(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, "approved.example.org", site.Domain)
	assert.Equal(t, "Original site", site.Values.SystemName)
	var binding AffiliateUserOverride
	require.NoError(t, DB.Where("user_id = ?", agent.Id).First(&binding).Error)
	require.NotNil(t, binding.RewardRateBps)
	assert.Equal(t, rate, *binding.RewardRateBps)
}

func TestAgentApplicationRevokePostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	prev := system_setting.ServerAddress
	system_setting.ServerAddress = "https://example.org"
	t.Cleanup(func() { system_setting.ServerAddress = prev })
	create := func(name string, role int) User {
		t.Helper()
		user := User{Username: name, AffCode: name, Role: role, Status: common.UserStatusEnabled}
		require.NoError(t, DB.Create(&user).Error)
		return user
	}
	const ip = "192.0.2.1"
	admin := create("admin", common.RoleAdminUser)
	user := create("new", common.RoleCommonUser)
	request, err := SubmitAgentApplication(user.Id, "requested", ip)
	require.NoError(t, err)
	approved := "live"
	require.NoError(t, DecideAgentApplication(request.ID, request.Version, admin.Id, TicketApproved, "", &approved))
	// Another applicant can already hold the discarded label.
	_, err = SubmitAgentApplication(admin.Id, "requested", ip)
	require.NoError(t, err)
	require.NoError(t, RevokeAgentApplication(request.ID, 2, admin.Id))
	state, err := GetAgentApplication(user.Id)
	require.NoError(t, err)
	assert.Equal(t, common.RoleCommonUser, state.Role)
	assert.Empty(t, state.Domain)
	require.NotNil(t, state.Application)
	assert.Equal(t, TicketPending, state.Application.Status)
	assert.Equal(t, 3, state.Application.Version)
	assert.Zero(t, state.Application.ReviewerID)
	assert.Zero(t, state.Application.ReviewedAt)
	assert.Equal(t, "live", state.Application.Subdomain)
	assert.Empty(t, state.Application.ApprovedDomain)
	assert.ErrorIs(t, CheckAgentSubdomain("live"), ErrAffiliateDomainTaken)
	var count int64
	require.NoError(t, DB.Model(&AffiliateUserOverride{}).Where("user_id = ?", user.Id).Count(&count).Error)
	assert.Zero(t, count)
	assert.ErrorIs(t, RevokeAgentApplication(request.ID, 2, admin.Id), ErrTicketRevokeUnavailable)
	require.NoError(t, DecideAgentApplication(request.ID, 3, admin.Id, TicketApproved, "", nil))
	assert.ErrorIs(t, RevokeAgentApplication(request.ID, 2, admin.Id), ErrTicketRevokeUnavailable)
	siteName, err := common.Marshal("Configured during approval")
	require.NoError(t, err)
	require.NoError(t, UpdateAffiliateSiteInfo(user.Id, "live.example.org", nil, map[string]json.RawMessage{"SystemName": siteName}))
	require.NoError(t, RevokeAgentApplication(request.ID, 4, admin.Id))
	site, err := GetAffiliateSiteInfo(user.Id)
	require.NoError(t, err)
	assert.Empty(t, site.Domain)
	assert.Equal(t, "Configured during approval", site.Values.SystemName)

	agent := create("existing", common.RoleAgent)
	prior := "prior"
	rate := int64(2450)
	require.NoError(t, DB.Create(&AffiliateUserOverride{UserID: agent.Id, AffiliateDomain: &prior, RewardRateBps: &rate}).Error)
	request, err = SubmitAgentApplication(agent.Id, "replacement", ip)
	require.NoError(t, err)
	require.NoError(t, DecideAgentApplication(request.ID, 1, admin.Id, TicketApproved, "", nil))
	other := create("other", common.RoleCommonUser)
	conflict, err := SubmitAgentApplication(other.Id, prior, ip)
	require.NoError(t, err)
	assert.ErrorIs(t, RevokeAgentApplication(request.ID, 2, admin.Id), ErrAffiliateDomainTaken)
	state, err = GetAgentApplication(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, TicketApproved, state.Application.Status)
	assert.Equal(t, "replacement.example.org", state.Domain)
	require.NoError(t, DecideAgentApplication(conflict.ID, 1, admin.Id, TicketRejected, "unavailable", nil))
	require.NoError(t, DB.Model(&AffiliateUserOverride{}).Where("user_id = ?", agent.Id).Updates(map[string]any{"reward_rate_bps": 1800, "updated_by": 11}).Error)
	require.NoError(t, RevokeAgentApplication(request.ID, 2, admin.Id))
	state, err = GetAgentApplication(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, common.RoleAgent, state.Role)
	assert.Equal(t, "prior.example.org", state.Domain)
	require.NotNil(t, state.Application)
	assert.Equal(t, TicketPending, state.Application.Status)
	var binding AffiliateUserOverride
	require.NoError(t, DB.First(&binding, "user_id = ?", agent.Id).Error)
	require.NotNil(t, binding.RewardRateBps)
	assert.EqualValues(t, 1800, *binding.RewardRateBps)
	require.NoError(t, DecideAgentApplication(request.ID, 3, admin.Id, TicketApproved, "", nil))
	next, err := SubmitAgentApplication(agent.Id, "third", ip)
	require.NoError(t, err)
	assert.ErrorIs(t, RevokeAgentApplication(request.ID, 4, admin.Id), ErrTicketRevokeUnavailable)
	require.NoError(t, DecideAgentApplication(next.ID, 1, admin.Id, TicketApproved, "", nil))
	manual := "manual"
	require.NoError(t, UpdateAffiliateSiteInfo(agent.Id, "third.example.org", &manual, nil))
	assert.ErrorIs(t, RevokeAgentApplication(next.ID, 2, admin.Id), ErrTicketRevokeUnavailable)
	state, err = GetAgentApplication(agent.Id)
	require.NoError(t, err)
	assert.Equal(t, TicketApproved, state.Application.Status)
	assert.Equal(t, "manual.example.org", state.Domain)
}

func TestAgentApplicationRevokeRolePostgres(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &User{}, &AffiliateUserOverride{}, &AgentApplication{})
	user := User{Username: "applicant", AffCode: "applicant", Role: common.RoleCommonUser}
	require.NoError(t, DB.Create(&user).Error)
	request, err := SubmitAgentApplication(user.Id, "team", "192.0.2.1")
	require.NoError(t, err)
	require.NoError(t, DB.Model(&user).Update("role", common.RoleAdminUser).Error)
	require.NoError(t, DecideAgentApplication(request.ID, 1, 99, TicketApproved, "", nil))
	require.NoError(t, RevokeAgentApplication(request.ID, 2, 99))
	state, err := GetAgentApplication(user.Id)
	require.NoError(t, err)
	assert.Equal(t, common.RoleAdminUser, state.Role)
	assert.Empty(t, state.Domain)
	require.NoError(t, DecideAgentApplication(request.ID, 3, 99, TicketApproved, "", nil))
	require.NoError(t, DB.Model(&user).Update("role", common.RoleRootUser).Error)
	require.ErrorIs(t, RevokeAgentApplication(request.ID, 4, 99), ErrTicketRevokeUnavailable)
	state, err = GetAgentApplication(user.Id)
	require.NoError(t, err)
	assert.Equal(t, common.RoleRootUser, state.Role)
	assert.Equal(t, TicketApproved, state.Application.Status)
	assert.Equal(t, affiliateSiteDomain("team"), state.Domain)
}
func TestAgentApplicationConcurrentPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, DB.AutoMigrate(&User{}, &AffiliateUserOverride{}, &AgentApplication{}))
	users := []User{{Username: "a", AffCode: "a"}, {Username: "b", AffCode: "b"}}
	require.NoError(t, DB.Create(&users).Error)
	errs := make(chan error, 2)
	for _, user := range users {
		go func(id int) {
			_, err := SubmitAgentApplication(id, "shared", "192.0.2.1")
			errs <- err
		}(user.Id)
	}
	require.ElementsMatch(t, []error{nil, ErrAffiliateDomainTaken}, []error{<-errs, <-errs})
	var pending AgentApplication
	require.NoError(t, DB.First(&pending).Error)
	for _, id := range []int{99, 100} {
		go func(admin int) { errs <- DecideAgentApplication(pending.ID, 1, admin, TicketApproved, "", nil) }(id)
	}
	require.ElementsMatch(t, []error{nil, ErrTicketProcessed}, []error{<-errs, <-errs})
	state, err := GetAgentApplication(pending.UserID)
	require.NoError(t, err)
	assert.Equal(t, common.RoleAgent, state.Role)
	assert.Equal(t, affiliateSiteDomain("shared"), state.Domain)
}
