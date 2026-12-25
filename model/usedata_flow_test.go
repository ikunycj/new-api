package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func seedFlowLookupData(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "east"}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 2, Name: "west"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 11, UserId: 1, Key: "sk-primary", Name: "primary"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 22, UserId: 2, Key: "sk-backup", Name: "backup"}).Error)
	require.NoError(t, DB.Delete(&Token{Id: 11}).Error)
}

func TestGetFlowQuotaDataUsesQuotaDataRoleSpecificDimensions(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, DB.Create(&[]User{{Id: 1, AffCode: "a1", Username: "alice"}, {Id: 2, AffCode: "a2", Username: "bob"}}).Error)
	seedFlowLookupData(t)

	start := usageTestDay()
	for _, log := range []Log{
		{UserId: 1, TokenId: 11, Group: "vip", ModelName: "gpt-a", ChannelId: 1, CreatedAt: start + 1, Quota: 50, PromptTokens: 20},
		{UserId: 1, TokenId: 11, Group: "vip", ModelName: "gpt-a", ChannelId: 1, CreatedAt: start + 2, Quota: 50, PromptTokens: 20},
		{UserId: 1, TokenId: 11, Group: "vip", ModelName: "gpt-a", ChannelId: 1, CreatedAt: start + 3600, Quota: 50, CompletionTokens: 20},
		{UserId: 1, TokenId: 11, Group: "vip", ModelName: "gpt-a", ChannelId: 2, CreatedAt: start + 3601, Quota: 25, PromptTokens: 10},
		{UserId: 1, ModelName: "legacy", CreatedAt: start + 3, Quota: 999, PromptTokens: 999},
	} {
		log.Type = LogTypeConsume
		seedUsage(t, log, UsageCustomer, "node-a", 1)
	}
	seedUsage(t, Log{UserId: 2, TokenId: 22, Group: "default", ModelName: "gpt-b", ChannelId: 1, Type: LogTypeConsume, CreatedAt: start + 4, Quota: 70, PromptTokens: 30}, UsageCustomer, "node-b", 1)
	seedUsage(t, Log{UserId: 1, Group: "vip", Type: LogTypeError, CreatedAt: start + 5}, UsageCustomer, "node-a", 1)
	seedUsage(t, Log{UserId: 1, Group: "vip", Type: LogTypeRefund, CreatedAt: start + 6, Quota: 25}, UsageCustomer, "node-a", 1)
	end := start + 3900
	_, err := RunConsoleRollup(t.Context(), end)
	require.NoError(t, err)

	rootRows, err := GetFlowQuotaData(start, end-1, "", 0, common.RoleRootUser)
	require.NoError(t, err)
	require.Len(t, rootRows, 3)
	// Token 11 was soft-deleted, so its name is intentionally left empty for the
	// frontend to render a localized "deleted (id)" label instead.
	require.Equal(t, FlowQuotaData{
		UserID:      1,
		Username:    "alice",
		NodeName:    "node-a",
		TokenID:     11,
		TokenName:   "",
		UseGroup:    "vip",
		ChannelID:   1,
		ChannelName: "east",
		ModelName:   "gpt-a",
		TokenUsed:   60,
		Count:       3,
		Quota:       150,
	}, *rootRows[0])
	// A token that still exists resolves to its current name.
	require.Equal(t, 22, rootRows[1].TokenID)
	require.Equal(t, "backup", rootRows[1].TokenName)

	adminRows, err := GetFlowQuotaData(start, end-1, "alice", 0, common.RoleAdminUser)
	require.NoError(t, err)
	require.Len(t, adminRows, 2)
	require.Equal(t, 0, adminRows[0].TokenID)
	require.Empty(t, adminRows[0].TokenName)
	require.Empty(t, adminRows[0].NodeName)
	require.Equal(t, "alice", adminRows[0].Username)
	require.Equal(t, "vip", adminRows[0].UseGroup)
	require.Equal(t, "east", adminRows[0].ChannelName)
	require.Equal(t, 150, adminRows[0].Quota)

	selfRows, err := GetFlowQuotaData(start, end-1, "", 1, common.RoleCommonUser)
	require.NoError(t, err)
	require.Len(t, selfRows, 1)
	require.Empty(t, selfRows[0].Username)
	require.Equal(t, 0, selfRows[0].ChannelID)
	require.Empty(t, selfRows[0].ChannelName)
	require.Empty(t, selfRows[0].TokenName)
	require.Equal(t, "vip", selfRows[0].UseGroup)
	require.Equal(t, 175, selfRows[0].Quota)
}
