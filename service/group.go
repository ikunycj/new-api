package service

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

const (
	MaxTokenGroupCandidates = 16
	MaxTokenGroupNameLength = 64
)

const AllowMixedGroupsOption = "SubscriptionAllowMixedGroups"

func AllowMixedGroups() bool {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[AllowMixedGroupsOption] != "false"
}

// SubscriptionAccess is scoped to one authenticated request. The account
// group's wildcard grants normal groups only.
type SubscriptionAccess map[int]bool

func LoadSubscriptionAccess(userID int, groups []string) (SubscriptionAccess, error) {
	if userID > 0 {
		for _, group := range groups {
			if ratio_setting.IsSubscriptionGroup(group) {
				return model.GetUserSubscriptionGroupIDs(userID)
			}
		}
	}
	return nil, nil
}

func (access SubscriptionAccess) Allows(group string) bool {
	return !ratio_setting.IsSubscriptionGroup(group) || access[ratio_setting.PricingGroupID(group)]
}

// PricingGroups returns selectable groups, including closed subscription groups
// for users who still hold an active entitlement. The public catalog also
// lists disabled normal groups, as before.
func (access SubscriptionAccess) PricingGroups(userGroup string, catalog bool) map[string]string {
	groups := make(map[string]string)
	all := setting.UserGroupPricingGroupsAreAll(userGroup)
	allowed := setting.GetUserGroupPricingGroups(userGroup)
	for _, group := range ratio_setting.GetPricingGroupOrder() {
		if group == "" || group == "auto" || group == setting.AllPricingGroups {
			continue
		}
		if ratio_setting.IsSubscriptionGroup(group) {
			if access.Allows(group) {
				groups[group] = group
			}
		} else if (catalog || ratio_setting.IsPricingGroupEnabled(group)) && (all || slices.Contains(allowed, group)) {
			groups[group] = group
		}
	}
	return groups
}

func (access SubscriptionAccess) canUse(userGroup, group string) bool {
	if group == "" || group == "auto" || group == setting.AllPricingGroups || !ratio_setting.ContainsGroupRatio(group) {
		return false
	}
	if ratio_setting.IsSubscriptionGroup(group) {
		return access.Allows(group)
	}
	if !ratio_setting.IsPricingGroupEnabled(group) {
		return false
	}
	return setting.UserGroupPricingGroupsAreAll(userGroup) || slices.Contains(setting.GetUserGroupPricingGroups(userGroup), group)
}

func (access SubscriptionAccess) ValidateTokenGroup(userGroup, group string) error {
	if group == "" {
		return nil
	}
	if strings.TrimSpace(group) == "" {
		return fmt.Errorf("分组不能为空")
	}
	if utf8.RuneCountInString(group) > MaxTokenGroupNameLength {
		return fmt.Errorf("分组名称长度不能超过 %d 个字符", MaxTokenGroupNameLength)
	}
	return access.validateConcreteTokenGroup(userGroup, group)
}

// ValidateTokenGroupCandidates validates concrete groups independently of the
// internal "auto" marker used for ordered candidates. The marker itself is
// never accepted as a selectable pricing group.
func (access SubscriptionAccess) ValidateTokenGroupCandidates(userGroup string, groups []string) error {
	if len(groups) > MaxTokenGroupCandidates {
		return fmt.Errorf("候选分组不能超过 %d 个", MaxTokenGroupCandidates)
	}
	seen := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		if strings.TrimSpace(group) == "" {
			return fmt.Errorf("候选分组不能为空")
		}
		if utf8.RuneCountInString(group) > MaxTokenGroupNameLength {
			return fmt.Errorf("候选分组名称长度不能超过 %d 个字符", MaxTokenGroupNameLength)
		}
		if group == "auto" {
			return fmt.Errorf("候选分组不能包含 auto")
		}
		if _, ok := seen[group]; ok {
			return fmt.Errorf("候选分组不能重复: %s", group)
		}
		seen[group] = struct{}{}
		if err := access.validateConcreteTokenGroup(userGroup, group); err != nil {
			return err
		}
	}
	return nil
}

func (access SubscriptionAccess) validateConcreteTokenGroup(userGroup, group string) error {
	if ratio_setting.ContainsGroupRatio(group) && !ratio_setting.IsSubscriptionGroup(group) && !ratio_setting.IsPricingGroupEnabled(group) {
		return fmt.Errorf("分组 %s 已关闭", group)
	}
	if !access.canUse(userGroup, group) {
		return fmt.Errorf("无权访问 %s 分组", group)
	}
	return nil
}
