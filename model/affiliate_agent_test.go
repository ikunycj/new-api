package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentInvitedUsersPostgres(t *testing.T) {
	setupPostgresAffiliateTestDB(t)
	users := []User{
		{Id: 1, Username: "first-agent", AffCode: "first"},
		{Id: 2, Username: "second-agent", AffCode: "second"},
		{Id: 3, Username: "legacy-direct", AffCode: "old", InviterId: 1},
		{Id: 4, Username: "direct", AffCode: "new"},
		{Id: 5, Username: "other", AffCode: "conflict", InviterId: 1},
		{Id: 6, Username: "indirect", AffCode: "third", InviterId: 4},
	}
	require.NoError(t, DB.Create(&users).Error)
	require.NoError(t, DB.Create(&[]AffiliateReferral{{InviteeUserID: 4, InviterUserID: 1}, {InviteeUserID: 5, InviterUserID: 2}}).Error)
	items, total, err := GetAgentInvitedUsers(1, "", 0, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, items, 1)
	assert.Equal(t, 4, items[0].ID)
	items, total, err = GetAgentInvitedUsers(1, "dirECT", 1, 10)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, items, 1)
	assert.Equal(t, 3, items[0].ID)
	items, total, err = GetAgentInvitedUsers(1, "5", 0, 10)
	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func TestAffiliateAgentRoleLifecyclePostgres(t *testing.T) {
	setupPostgresAffiliateTestDB(t)
	users := []User{
		{Username: "manager", AffCode: "root", Role: common.RoleRootUser},
		{Username: "legacy", AffCode: "legacy"},
		{Username: "newagent", AffCode: "new"},
		{Username: "sub", AffCode: "sub"},
		{Username: "legacy-admin", AffCode: "admin", Role: common.RoleAdminUser},
	}
	require.NoError(t, DB.Create(&users).Error)
	root, legacy, agent, child := users[0], users[1], users[2], users[3]
	admin := users[4]
	require.NoError(t, DB.Create(&[]AffiliateUserOverride{{UserID: legacy.Id}, {UserID: root.Id}, {UserID: admin.Id}}).Error)
	require.NoError(t, backfillAffiliateAgentRoles())
	assertRole := func(id, expected int) {
		t.Helper()
		var role int
		require.NoError(t, DB.Model(&User{}).Where("id = ?", id).Pluck("role", &role).Error)
		assert.Equal(t, expected, role)
	}
	assertRole(legacy.Id, common.RoleAgent)
	assertRole(root.Id, common.RoleRootUser)
	assertRole(admin.Id, common.RoleAdminUser)
	require.NoError(t, SetUserRoleWithTx(DB, &admin, common.RoleCommonUser, root.Id))
	rate := int64(125)
	_, err := SaveAffiliateAgents(root.Id, []AffiliateAgentUpdate{{UserID: agent.Id, SubAgents: []AffiliateSubAgentUpdate{{UserID: child.Id, RateBps: &rate}}}})
	require.NoError(t, err)
	assertRole(agent.Id, common.RoleAgent)
	assertRole(child.Id, common.RoleAgent)
	require.NoError(t, DeleteAffiliateUserOverride(agent.Id))
	assertRole(agent.Id, common.RoleCommonUser)
	assertRole(child.Id, common.RoleAgent)
	require.NoError(t, backfillAffiliateAgentRoles())
	assertRole(agent.Id, common.RoleCommonUser)
	assertRole(admin.Id, common.RoleCommonUser)
}
