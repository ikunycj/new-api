package controller

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

const defaultUserGroup = model.DefaultUserGroup

func managedUserGroups() []string {
	groups, err := model.ListUserGroupNames()
	if err != nil || len(groups) == 0 {
		return []string{defaultUserGroup}
	}
	return groups
}

func isManagedUserGroup(group string) bool {
	group = strings.TrimSpace(group)
	if group == "" {
		return false
	}
	known, err := model.IsUserGroupName(group)
	if err != nil {
		return group == defaultUserGroup
	}
	return known
}

func GetGroups(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    managedUserGroups(),
	})
}

func applyDefaultAPITokenGroups(token *model.Token, userGroup, value string) error {
	if value == "" {
		return nil
	}
	groups := []string{value}
	if strings.HasPrefix(strings.TrimSpace(value), "[") {
		if err := common.UnmarshalJsonStr(value, &groups); err != nil {
			return errors.New("默认 API 分组必须是分组 ID 或 ID 字符串数组")
		}
	}
	if slices.Contains(groups, setting.AllPricingGroups) {
		return errors.New("请选择具体的定价分组")
	}
	return applyTokenGroupSelection(token, userGroup, &groups)
}

func GetPricingGroups(c *gin.Context) {
	groups, err := model.GetPricingGroupNames()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	displayNames := make(map[string]string, len(groups))
	groupRemarks := make(map[string]string, len(groups))
	groupTags := make(map[string][]ratio_setting.PricingGroupTag, len(groups))
	locale := c.Query("locale")
	if locale == "" {
		locale = c.GetString(string(constant.ContextKeyLanguage))
	}
	if locale == "" {
		locale = "en"
	}
	locale, err = model.NormalizeContentLocale(locale)
	if err != nil {
		common.ApiErrorMsg(c, "内容语言无效")
		return
	}
	groupIDs := make([]int, 0, len(groups))
	for _, group := range groups {
		if id := ratio_setting.PricingGroupID(group); id > 0 {
			groupIDs = append(groupIDs, id)
		}
	}
	translations, err := model.GetPricingGroupTranslations(locale, groupIDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	availableToNewUsers := make([]string, 0, len(groups))
	for _, group := range groups {
		displayName := ratio_setting.GetPricingGroupDisplayNameOrName(group)
		remark := ratio_setting.GetPricingGroupRemark(group)
		tags := ratio_setting.GetPricingGroupTags(group)
		if id := ratio_setting.PricingGroupID(group); id > 0 {
			if translated, ok := translations[id]; ok {
				displayName = translated.Name
				if translated.Description != "" {
					remark = translated.Description
				}
			}
		}
		displayNames[group] = displayName
		if remark != "" {
			groupRemarks[group] = remark
		}
		groupTags[group] = tags
		if service.SubscriptionAccess(nil).ValidateTokenGroup(defaultUserGroup, group) == nil {
			availableToNewUsers = append(availableToNewUsers, group)
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success":                true,
		"message":                "",
		"data":                   groups,
		"group_types":            ratio_setting.GetPricingGroupTypesCopy(),
		"group_logo_types":       ratio_setting.GetPricingGroupLogoTypesCopy(),
		"group_remarks":          groupRemarks,
		"group_tags":             groupTags,
		"display_names":          displayNames,
		"available_to_new_users": availableToNewUsers,
	})
}

func GetManagedUserGroups(c *gin.Context) {
	groups, err := model.ListUserGroupSummaries()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, groups)
}

type userGroupRequest struct {
	Name string `json:"name"`
}

type updateUserGroupRequest struct {
	Name             *string   `json:"name"`
	TopupRatio       *float64  `json:"topup_ratio"`
	PricingGroups    *[]string `json:"pricing_groups"`
	PricingGroupsAll *bool     `json:"pricing_groups_all"`
}

func CreateManagedUserGroup(c *gin.Context) {
	var req userGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "用户分组名称不能为空")
		return
	}
	group, err := model.CreateUserGroup(req.Name)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	summary, err := model.GetUserGroupSummary(group.Name)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func UpdateManagedUserGroup(c *gin.Context) {
	var req updateUserGroupRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的用户分组配置")
		return
	}
	updatedName, err := model.UpdateUserGroupConfiguration(c.Param("name"), model.UserGroupUpdate{
		Name:             req.Name,
		TopupRatio:       req.TopupRatio,
		PricingGroups:    req.PricingGroups,
		PricingGroupsAll: req.PricingGroupsAll,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	group, err := model.GetUserGroupSummary(updatedName)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, group)
}

func DeleteManagedUserGroup(c *gin.Context) {
	if err := model.DeleteUserGroup(c.Param("name")); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func GetUserGroups(c *gin.Context) {
	usableGroups := make(map[string]map[string]interface{})
	userId := c.GetInt("id")
	// Group permissions can be changed outside the application (for example
	// during an operational SSH repair). Read the persisted value here so the
	// API-key selector does not keep serving a stale Redis group.
	userGroup, err := model.GetUserGroup(userId, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	orderNames := ratio_setting.GetPricingGroupOrder()
	access, err := service.LoadSubscriptionAccess(userId, orderNames)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pricingGroups := access.PricingGroups(userGroup, false)
	types := ratio_setting.GetPricingGroupTypesCopy()
	locale := c.Query("locale")
	if locale == "" {
		locale = c.GetString(string(constant.ContextKeyLanguage))
	}
	if locale == "" {
		locale = "en"
	}
	locale, err = model.NormalizeContentLocale(locale)
	if err != nil {
		common.ApiErrorMsg(c, "内容语言无效")
		return
	}
	groupIDs := make([]int, 0, len(orderNames))
	for _, groupName := range orderNames {
		if id := ratio_setting.PricingGroupID(groupName); id > 0 {
			groupIDs = append(groupIDs, id)
		}
	}
	translations, err := model.GetPricingGroupTranslations(locale, groupIDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for order, groupName := range orderNames {
		if _, ok := pricingGroups[groupName]; ok {
			remark := ratio_setting.GetPricingGroupRemark(groupName)
			displayName := ratio_setting.GetPricingGroupDisplayNameOrName(groupName)
			tags := ratio_setting.GetPricingGroupTags(groupName)
			if id := ratio_setting.PricingGroupID(groupName); id > 0 {
				if translated, ok := translations[id]; ok {
					displayName = translated.Name
					if translated.Description != "" {
						remark = translated.Description
					}
				}
			}
			usableGroups[groupName] = map[string]interface{}{
				"ratio":      ratio_setting.GetGroupRatio(groupName),
				"desc":       displayName,
				"remark":     remark,
				"tags":       tags,
				"order":      order,
				"group_type": types[groupName],
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    usableGroups,
	})
}

func GetSubscriptionSettings(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"allow_mixed_groups": service.AllowMixedGroups()})
}

func UpdateSubscriptionSettings(c *gin.Context) {
	var req struct {
		AllowMixedGroups *bool `json:"allow_mixed_groups"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.AllowMixedGroups == nil {
		common.ApiErrorMsg(c, "请选择是否允许混合分组")
		return
	}
	if err := model.UpdateOption(service.AllowMixedGroupsOption, strconv.FormatBool(*req.AllowMixedGroups)); err != nil {
		common.ApiError(c, err)
		return
	}
	GetSubscriptionSettings(c)
}
