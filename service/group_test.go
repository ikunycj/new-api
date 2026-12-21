package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTokenGroupCandidates(t *testing.T) {
	tests := []struct {
		name        string
		userGroup   string
		groups      []string
		wantErr     bool
		messagePart string
	}{
		{name: "ordered concrete groups", userGroup: "default", groups: []string{"default", "vip"}},
		{name: "empty list clears custom selection", userGroup: "default", groups: []string{}},
		{name: "empty candidate", userGroup: "default", groups: []string{"default", " "}, wantErr: true, messagePart: "不能为空"},
		{name: "duplicate candidate", userGroup: "default", groups: []string{"default", "default"}, wantErr: true, messagePart: "不能重复"},
		{name: "virtual auto candidate", userGroup: "default", groups: []string{"auto"}, wantErr: true, messagePart: "不能包含 auto"},
		{name: "too many candidates", userGroup: "default", groups: make([]string, MaxTokenGroupCandidates+1), wantErr: true, messagePart: "不能超过"},
		{name: "candidate name too long", userGroup: "default", groups: []string{strings.Repeat("a", MaxTokenGroupNameLength+1)}, wantErr: true, messagePart: "长度"},
		{name: "unusable candidate", userGroup: "default", groups: []string{"hidden"}, wantErr: true, messagePart: "无权访问"},
		{name: "candidate without ratio", userGroup: "orphan", groups: []string{"orphan"}, wantErr: true, messagePart: "无权访问"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SubscriptionAccess(nil).ValidateTokenGroupCandidates(tt.userGroup, tt.groups)
			if !tt.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.messagePart)
		})
	}
}

func TestValidateTokenGroupCandidatesAllowsMaximum(t *testing.T) {
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousEnabled))
	})

	ratios := make(map[string]float64, MaxTokenGroupCandidates)
	groups := make([]string, 0, MaxTokenGroupCandidates)
	for index := 0; index < MaxTokenGroupCandidates; index++ {
		group := fmt.Sprintf("boundary-group-%d", index)
		groups = append(groups, group)
		ratios[group] = 1
	}
	ratioJSON, err := common.Marshal(ratios)
	require.NoError(t, err)
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(ratioJSON)))

	require.NoError(t, SubscriptionAccess(nil).ValidateTokenGroupCandidates("default", groups))
	tooMany := append(append([]string(nil), groups...), "boundary-group-overflow")
	err = SubscriptionAccess(nil).ValidateTokenGroupCandidates("default", tooMany)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不能超过 16 个")
}

func TestValidateTokenGroupAutoRequiresVirtualPermission(t *testing.T) {
	err := SubscriptionAccess(nil).ValidateTokenGroup("default", "auto")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "无权访问")

	require.NoError(t, SubscriptionAccess(nil).ValidateTokenGroupCandidates("default", []string{"default", "vip"}))
}

func TestAccountGroupDoesNotBecomePricingGroup(t *testing.T) {
	const accountGroup = "legacy-account-group-only"
	_, ok := SubscriptionAccess(nil).PricingGroups(accountGroup, false)[accountGroup]
	assert.False(t, ok)

	err := SubscriptionAccess(nil).ValidateTokenGroup(accountGroup, accountGroup)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "无权访问")
}

func TestDisabledPricingGroupIsHiddenAndRejectedForTokens(t *testing.T) {
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousEnabled := ratio_setting.PricingGroupEnabled2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(previousEnabled))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupEnabledByJSONString(`{"default":true,"vip":false}`))

	groups := SubscriptionAccess(nil).PricingGroups("default", false)
	assert.Contains(t, groups, "default")
	assert.NotContains(t, groups, "vip")

	err := SubscriptionAccess(nil).ValidateTokenGroupCandidates("default", []string{"vip"})
	require.ErrorContains(t, err, "已关闭")
}

func TestDisabledSubscriptionGroupRemainsUsableByActiveSubscribers(t *testing.T) {
	original := ratio_setting.PricingGroupConfiguration{
		GroupRatios: ratio_setting.GetGroupRatioCopy(), GroupTypes: ratio_setting.GetPricingGroupTypesCopy(), GroupIDs: ratio_setting.GetPricingGroupIDsCopy(),
		GroupEnabled: ratio_setting.GetPricingGroupEnabledCopy(), GroupOrder: ratio_setting.GetPricingGroupOrder(),
		GroupRemarks: ratio_setting.GetPricingGroupRemarkCopy(), GroupDisplayNames: ratio_setting.GetPricingGroupDisplayNameCopy(),
		RoutingStrategies: ratio_setting.GetPricingGroupRoutingStrategyCopy(), RoutingStrategyBindings: ratio_setting.GetPricingGroupRoutingStrategyBindingsCopy(),
		RetryPolicies: ratio_setting.GetPricingGroupRetryPolicyCopy(),
	}
	var err error
	original.GroupModelAllowlist, err = ratio_setting.ParsePricingGroupModelAllowlist(ratio_setting.PricingGroupModelAllowlist2JSONString(), original.GroupRatios)
	require.NoError(t, err)
	t.Cleanup(func() { ratio_setting.ApplyPricingGroupConfiguration(&original) })
	ratio_setting.ApplyPricingGroupConfiguration(&ratio_setting.PricingGroupConfiguration{
		GroupRatios:  map[string]float64{"normal-off": 1, "subscriber-off": 1},
		GroupTypes:   map[string]string{"normal-off": ratio_setting.PricingGroupTypeNormal, "subscriber-off": ratio_setting.PricingGroupTypeSubscription},
		GroupIDs:     map[string]int{"normal-off": 40, "subscriber-off": 41},
		GroupEnabled: map[string]bool{"normal-off": false, "subscriber-off": false},
		GroupOrder:   []string{"normal-off", "subscriber-off"},
	})

	access := SubscriptionAccess{41: true}
	require.NoError(t, access.ValidateTokenGroupCandidates("default", []string{"subscriber-off"}))
	assert.Contains(t, access.PricingGroups("default", false), "subscriber-off")
	assert.ErrorContains(t, (SubscriptionAccess{}).ValidateTokenGroup("default", "subscriber-off"), "无权访问")
	assert.ErrorContains(t, access.ValidateTokenGroup("default", "normal-off"), "已关闭")
	assert.NotContains(t, access.PricingGroups("default", false), "normal-off")
}
