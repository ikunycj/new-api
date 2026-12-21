package model

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

type SubscriptionAvailableModel struct {
	Name     string `json:"name"`
	VendorID int    `json:"vendor_id"`
	GroupID  int    `json:"group_id"`
}

type SubscriptionLimitOptions struct {
	Vendors []PricingVendor              `json:"vendors"`
	Models  []SubscriptionAvailableModel `json:"models"`
}

// Match public model names before channel mappings, in the same order as
// updatePricing. A configured model with no vendor overrides name inference.
func subscriptionVendors(tx *gorm.DB, names []string) (map[string]int, error) {
	ids := make(map[string]int, len(names))
	if len(names) == 0 {
		return ids, nil
	}
	var metadata []Model
	if err := tx.Select("model_name", "name_rule", "vendor_id").
		Where("model_name IN ? OR name_rule <> ?", names, NameRuleExact).
		Order("id").Find(&metadata).Error; err != nil {
		return nil, err
	}
	for _, m := range metadata {
		if m.NameRule == NameRuleExact {
			ids[m.ModelName] = m.VendorID
		}
	}
	for _, rule := range []struct {
		kind    int
		matches func(string, string) bool
	}{
		{NameRulePrefix, strings.HasPrefix},
		{NameRuleSuffix, strings.HasSuffix},
		{NameRuleContains, strings.Contains},
	} {
		for _, m := range metadata {
			if m.NameRule != rule.kind {
				continue
			}
			for _, name := range names {
				if _, matched := ids[name]; !matched && rule.matches(name, m.ModelName) {
					ids[name] = m.VendorID
				}
			}
		}
	}
	// Only existing vendor IDs can be quota targets. Reading a subscription or
	// reserving funds must not create catalog entries.
	inferred := make(map[string][]string)
	for _, name := range names {
		if _, matched := ids[name]; matched {
			continue
		}
		if vendor := inferDefaultVendor(name); vendor != "" {
			inferred[vendor] = append(inferred[vendor], name)
		}
	}
	if len(inferred) > 0 {
		var vendors []Vendor
		if err := tx.Select("id", "name").Where("name IN ?", slices.Collect(maps.Keys(inferred))).Find(&vendors).Error; err != nil {
			return nil, err
		}
		for _, v := range vendors {
			for _, name := range inferred[v.Name] {
				ids[name] = v.Id
			}
		}
	}
	return ids, nil
}

func SubscriptionVendorID(tx *gorm.DB, modelName string) (int, error) {
	ids, err := subscriptionVendors(tx, []string{modelName})
	return ids[modelName], err
}

func subscriptionModels(tx *gorm.DB, groups []int) ([]SubscriptionAvailableModel, error) {
	keys := make([]string, len(groups))
	for i, id := range groups {
		keys[i] = strconv.Itoa(id)
	}
	byGroup, err := getPricingGroupModelsTx(tx, keys)
	if err != nil {
		return nil, err
	}
	models := make([]SubscriptionAvailableModel, 0)
	names := make(map[string]struct{})
	for i, key := range keys {
		for _, name := range byGroup[key] {
			names[name] = struct{}{}
			models = append(models, SubscriptionAvailableModel{Name: name, GroupID: groups[i]})
		}
	}
	vendors, err := subscriptionVendors(tx, slices.Collect(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	for i := range models {
		models[i].VendorID = vendors[models[i].Name]
	}
	return models, nil
}

func subscriptionOptions(tx *gorm.DB, groups []int) (*SubscriptionLimitOptions, error) {
	models, err := subscriptionModels(tx, groups)
	if err != nil {
		return nil, err
	}
	ids := make(map[int]bool)
	for _, m := range models {
		if m.VendorID > 0 {
			ids[m.VendorID] = true
		}
	}
	vendors := make([]PricingVendor, 0, len(ids))
	if len(ids) > 0 {
		if err := tx.Model(&Vendor{}).Select("id", "name").Where("id IN ?", slices.Collect(maps.Keys(ids))).
			Order("name, id").Find(&vendors).Error; err != nil {
			return nil, err
		}
	}
	return &SubscriptionLimitOptions{Vendors: vendors, Models: models}, nil
}

func GetSubscriptionLimitOptions() (*SubscriptionLimitOptions, error) {
	var groups []int
	if err := DB.Model(&PricingGroup{}).Where("group_type = ?", ratio_setting.PricingGroupTypeSubscription).
		Order("id").Pluck("id", &groups).Error; err != nil {
		return nil, err
	}
	return subscriptionOptions(DB, groups)
}

func ValidateSubscriptionLimits(tx *gorm.DB, plan *SubscriptionPlan) error {
	if len(plan.QuotaLimits) == 0 {
		return nil
	}
	type target struct{ scope, key string }
	seen := make(map[target]bool)
	for _, limit := range plan.QuotaLimits {
		if limit.Scope != "vendor" && limit.Scope != "model" {
			return errors.New("不支持的订阅限额类型")
		}
		if limit.Quota5h < 0 || limit.Quota7d < 0 {
			return errors.New("订阅限额不能为负数")
		}
		if limit.Quota5h == 0 && limit.Quota7d == 0 {
			return errors.New("独立限额至少需要设置一个窗口")
		}
		key := target{limit.Scope, limit.Target}
		if seen[key] {
			return fmt.Errorf("订阅限额对象重复：%s", limit.Target)
		}
		seen[key] = true
	}
	labels := make(map[target]string)
	options, err := subscriptionOptions(tx, []int{plan.PricingGroupId})
	if err != nil {
		return err
	}
	for _, v := range options.Vendors {
		labels[target{"vendor", strconv.Itoa(v.ID)}] = v.Name
	}
	for _, m := range options.Models {
		labels[target{"model", m.Name}] = m.Name
	}
	for i, limit := range plan.QuotaLimits {
		label, ok := labels[target{limit.Scope, limit.Target}]
		if !ok {
			return fmt.Errorf("所选套餐没有此限额对象：%s", limit.Target)
		}
		plan.QuotaLimits[i].Label = label
		plan.QuotaLimits[i].Used5h, plan.QuotaLimits[i].Used7d = 0, 0
	}
	return nil
}

// A model can belong to several plans. Project just the routes owned by the
// current subscription so another plan cannot make a capped model appear usable.
func PopulateSubscriptionModels(summaries []SubscriptionSummary) error {
	now := common.GetTimestamp()
	active := make(map[int][]*UserSubscription)
	for _, summary := range summaries {
		sub := summary.Subscription
		if sub.Status == "active" && sub.StartTime <= now && sub.EndTime > now {
			active[sub.PlanId] = append(active[sub.PlanId], sub)
		}
	}
	if len(active) == 0 {
		return nil
	}
	var plans []SubscriptionPlan
	if err := DB.Select("subscription_plans.id", "subscription_plans.pricing_group_id").
		Joins("JOIN pricing_groups pg ON pg.id = subscription_plans.pricing_group_id AND pg.deleted_at IS NULL").
		Where("subscription_plans.id IN ? AND pg.group_type = ?", slices.Collect(maps.Keys(active)), ratio_setting.PricingGroupTypeSubscription).
		Find(&plans).Error; err != nil {
		return err
	}
	groups := make([]int, 0, len(plans))
	for _, plan := range plans {
		groups = append(groups, plan.PricingGroupId)
	}
	models, err := subscriptionModels(DB, groups)
	if err != nil {
		return err
	}
	byGroup := make(map[int][]SubscriptionAvailableModel)
	for _, m := range models {
		byGroup[m.GroupID] = append(byGroup[m.GroupID], m)
	}
	for _, plan := range plans {
		for _, sub := range active[plan.Id] {
			sub.AvailableModels = byGroup[plan.PricingGroupId]
		}
	}
	return nil
}
