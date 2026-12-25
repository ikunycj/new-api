package controller

import (
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterVendorsByPricing(vendors []model.PricingVendor, pricing []model.Pricing) []model.PricingVendor {
	usedVendorIDs := make(map[int]struct{})
	for _, item := range pricing {
		if item.VendorID != 0 {
			usedVendorIDs[item.VendorID] = struct{}{}
		}
	}

	filtered := make([]model.PricingVendor, 0, len(usedVendorIDs))
	for _, vendor := range vendors {
		if _, ok := usedVendorIDs[vendor.ID]; ok {
			filtered = append(filtered, vendor)
		}
	}
	return filtered
}

func GetPricing(c *gin.Context) {
	access, err := service.LoadSubscriptionAccess(c.GetInt("id"), ratio_setting.GetPricingGroupOrder())
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	cachedPricing := model.GetPricing()
	groupNames := make(map[string]struct{})
	for _, item := range cachedPricing {
		for _, group := range item.EnableGroup {
			if access.Allows(group) {
				groupNames[group] = struct{}{}
			}
		}
	}
	groups := slices.Sorted(maps.Keys(groupNames))
	modelsByGroup, err := model.GetPricingGroupModels(groups)
	if err != nil {
		common.SysError("failed to load model square groups: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	groupsByModel := make(map[string][]string, len(cachedPricing))
	for _, group := range groups {
		for _, name := range modelsByGroup[group] {
			groupsByModel[name] = append(groupsByModel[name], group)
		}
	}
	pricing := make([]model.Pricing, 0, len(cachedPricing))
	for _, item := range cachedPricing {
		if groups := groupsByModel[item.ModelName]; len(groups) > 0 {
			item.EnableGroup = groups
			pricing = append(pricing, item)
		}
	}

	// The model square is a public catalog, so its group list is based on the
	// default account group's configured visibility rather than the viewer's
	// permissions or each model's currently enabled abilities.
	usableGroup := access.PricingGroups(model.DefaultUserGroup, true)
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
	groupIDs := make([]int, 0, len(usableGroup))
	for group := range usableGroup {
		if id := ratio_setting.PricingGroupID(group); id > 0 {
			groupIDs = append(groupIDs, id)
		}
	}
	translations, err := model.GetPricingGroupTranslations(locale, groupIDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groupRatio := ratio_setting.GetGroupRatioCopy()
	groupRemarks := make(map[string]string)
	groupLogoTypes := make(map[string]int, len(usableGroup))
	groupTags := make(map[string][]ratio_setting.PricingGroupTag, len(usableGroup))
	for group := range groupRatio {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
			continue
		}
		displayName := ratio_setting.GetPricingGroupDisplayNameOrName(group)
		groupRemark := ratio_setting.GetPricingGroupRemark(group)
		groupTags[group] = ratio_setting.GetPricingGroupTags(group)
		if id := ratio_setting.PricingGroupID(group); id > 0 {
			if translated, ok := translations[id]; ok {
				displayName = translated.Name
				if translated.Description != "" {
					groupRemark = translated.Description
				}
			}
		}
		usableGroup[group] = displayName
		groupLogoTypes[group] = ratio_setting.GetPricingGroupLogoType(group)
		if groupRemark != "" {
			groupRemarks[group] = groupRemark
		}
	}

	c.JSON(200, gin.H{
		"success":            true,
		"data":               pricing,
		"vendors":            filterVendorsByPricing(model.GetVendors(), pricing),
		"group_ratio":        groupRatio,
		"usable_group":       usableGroup,
		"group_remarks":      groupRemarks,
		"group_logo_types":   groupLogoTypes,
		"group_tags":         groupTags,
		"supported_endpoint": model.GetSupportedEndpointMap(),
		"pricing_version":    "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "重置模型倍率成功",
	})
}
