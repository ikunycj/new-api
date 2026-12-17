package model

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Name is the stable routing key used by existing channels, tokens and logs.
// Subscription plans bind to Id so that display changes cannot reassign quota.
type PricingGroup struct {
	Id             int     `json:"id" gorm:"primaryKey"`
	Name           string  `json:"name" gorm:"not null;uniqueIndex"`
	GroupType      string  `json:"group_type" gorm:"not null;check:group_type IN ('normal','subscription')"`
	LogoType       int     `json:"logo_type" gorm:"not null;default:58"`
	Ratio          float64 `json:"ratio" gorm:"type:double precision;not null;check:ratio >= 0 AND ratio < 'Infinity'"`
	Enabled        bool    `json:"enabled" gorm:"not null"`
	DisplayName    string  `json:"display_name" gorm:"not null"`
	Remark         string  `json:"remark" gorm:"not null"`
	SortOrder      int     `json:"sort_order" gorm:"not null"`
	RetryMode      string  `json:"retry_mode" gorm:"not null"`
	RetryTimes     int     `json:"retry_times" gorm:"not null"`
	StrategyID     string  `json:"strategy_id" gorm:"not null"`
	ModelAllowlist *string `json:"-" gorm:"type:jsonb"`
}

// Strategies can be shared or unassigned. Their group bindings live only on
// pricing_groups, including when all groups have been deleted.
type PricingGroupStrategy struct {
	ID         string `gorm:"primaryKey"`
	Definition string `gorm:"type:jsonb;not null"`
}

func seedPricingGroups(db *gorm.DB) error {
	for id, strategy := range ratio_setting.DefaultPricingGroupRoutingStrategies() {
		data, err := common.Marshal(strategy)
		if err != nil {
			return err
		}
		if err := db.Create(&PricingGroupStrategy{ID: id, Definition: string(data)}).Error; err != nil {
			return err
		}
	}
	for i, name := range []string{"default", "vip", "svip"} {
		if err := db.Create(&PricingGroup{
			Name: name, GroupType: ratio_setting.PricingGroupTypeNormal, Ratio: 1,
			Enabled: true, SortOrder: i, RetryMode: ratio_setting.PricingGroupRetryModeFollowChannels,
			StrategyID: ratio_setting.PricingGroupRoutingStrategyBalanced,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func loadPricingGroupConfiguration(db *gorm.DB) (*ratio_setting.PricingGroupConfiguration, error) {
	var rows []PricingGroup
	var strategies []PricingGroupStrategy
	// A concurrent catalog update must never combine new bindings with an old
	// strategy (or the reverse) on another gateway.
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Order("sort_order, id").Find(&rows).Error; err != nil {
			return err
		}
		return tx.Find(&strategies).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	cfg := &ratio_setting.PricingGroupConfiguration{
		GroupIDs: map[string]int{}, GroupTypes: map[string]string{}, GroupLogoTypes: map[string]int{},
		GroupRatios: map[string]float64{}, GroupEnabled: map[string]bool{},
		GroupDisplayNames: map[string]string{}, GroupRemarks: map[string]string{},
		GroupOrder: make([]string, 0, len(rows)), RetryPolicies: map[string]ratio_setting.PricingGroupRetryPolicy{},
		RoutingStrategyBindings: map[string]string{}, GroupModelAllowlist: map[string][]string{},
	}
	for _, row := range rows {
		name := row.Name
		cfg.GroupOrder = append(cfg.GroupOrder, name)
		cfg.GroupIDs[name], cfg.GroupTypes[name] = row.Id, row.GroupType
		cfg.GroupLogoTypes[name] = row.LogoType
		cfg.GroupRatios[name], cfg.GroupEnabled[name] = row.Ratio, row.Enabled
		if row.DisplayName != "" {
			cfg.GroupDisplayNames[name] = row.DisplayName
		}
		if row.Remark != "" {
			cfg.GroupRemarks[name] = row.Remark
		}
		cfg.RetryPolicies[name] = ratio_setting.PricingGroupRetryPolicy{Mode: row.RetryMode, RetryTimes: row.RetryTimes}
		cfg.RoutingStrategyBindings[name] = row.StrategyID
		if row.ModelAllowlist != nil {
			var allowlist []string
			if err := common.UnmarshalJsonStr(*row.ModelAllowlist, &allowlist); err != nil {
				return nil, err
			}
			cfg.GroupModelAllowlist[name] = allowlist
		}
	}
	definitions := make(map[string]json.RawMessage, len(strategies))
	for _, strategy := range strategies {
		definitions[strategy.ID] = json.RawMessage(strategy.Definition)
	}
	data, err := common.Marshal(map[string]any{"strategies": definitions, "group_bindings": cfg.RoutingStrategyBindings})
	if err != nil {
		return nil, err
	}
	routing, err := ratio_setting.ParsePricingGroupRoutingConfiguration(string(data), cfg.GroupRatios)
	if err != nil {
		return nil, err
	}
	cfg.RoutingStrategies = routing.Strategies
	return cfg, nil
}

func savePricingGroupConfiguration(tx *gorm.DB, cfg *ratio_setting.PricingGroupConfiguration) error {
	// Serialize whole-catalog replacements across nodes, even for an empty
	// catalog, then lock existing rows against concurrent plan assignments.
	if err := tx.Exec("LOCK TABLE pricing_groups IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
		return err
	}
	var existing []PricingGroup
	if err := lockForUpdate(tx).Order("id").Find(&existing).Error; err != nil {
		return err
	}
	cfg.GroupIDs = make(map[string]int, len(cfg.GroupOrder))
	keepTypes := cfg.GroupTypes == nil
	if keepTypes {
		cfg.GroupTypes = make(map[string]string, len(cfg.GroupOrder))
	}
	keepLogoTypes := cfg.GroupLogoTypes == nil
	if keepLogoTypes {
		cfg.GroupLogoTypes = make(map[string]int, len(cfg.GroupOrder))
	}
	keepAllowlist := cfg.GroupModelAllowlist == nil
	if keepAllowlist {
		cfg.GroupModelAllowlist = map[string][]string{}
	}
	var removed, unbound []int
	for _, row := range existing {
		_, retained := cfg.GroupRatios[row.Name]
		if !retained {
			removed = append(removed, row.Id)
		} else {
			cfg.GroupIDs[row.Name] = row.Id
			if keepTypes {
				cfg.GroupTypes[row.Name] = row.GroupType
			}
			if keepLogoTypes {
				cfg.GroupLogoTypes[row.Name] = row.LogoType
			}
			if keepAllowlist && row.ModelAllowlist != nil {
				var models []string
				if err := common.UnmarshalJsonStr(*row.ModelAllowlist, &models); err != nil {
					return err
				}
				cfg.GroupModelAllowlist[row.Name] = models
			}
		}
		if row.GroupType == ratio_setting.PricingGroupTypeSubscription && (!retained || cfg.GroupTypes[row.Name] != row.GroupType) {
			unbound = append(unbound, row.Id)
		}
	}
	if len(unbound) > 0 {
		var count int64
		if err := tx.Model(&SubscriptionPlan{}).Where("pricing_group_id IN ?", unbound).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("已绑定订阅套餐的定价分组不能删除或改为普通分组")
		}
	}
	if len(removed) > 0 {
		if err := tx.Delete(&PricingGroup{}, removed).Error; err != nil {
			return err
		}
	}
	strategies := make([]PricingGroupStrategy, 0, len(cfg.RoutingStrategies))
	strategyIDs := make([]string, 0, len(cfg.RoutingStrategies))
	for id, definition := range cfg.RoutingStrategies {
		data, err := common.Marshal(definition)
		if err != nil {
			return err
		}
		strategies = append(strategies, PricingGroupStrategy{ID: id, Definition: string(data)})
		strategyIDs = append(strategyIDs, id)
	}
	if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&strategies).Error; err != nil {
		return err
	}
	for i, name := range cfg.GroupOrder {
		if keepTypes && cfg.GroupTypes[name] == "" {
			cfg.GroupTypes[name] = ratio_setting.PricingGroupTypeNormal
		}
		if keepLogoTypes && cfg.GroupLogoTypes[name] == 0 {
			cfg.GroupLogoTypes[name] = constant.ChannelTypeAdvancedCustom
		}
		policy := cfg.RetryPolicies[name]
		row := PricingGroup{
			Id: cfg.GroupIDs[name], Name: name, GroupType: cfg.GroupTypes[name],
			LogoType: cfg.GroupLogoTypes[name],
			Ratio:    cfg.GroupRatios[name], Enabled: cfg.GroupEnabled[name],
			DisplayName: cfg.GroupDisplayNames[name], Remark: cfg.GroupRemarks[name], SortOrder: i,
			RetryMode: policy.Mode, RetryTimes: policy.RetryTimes, StrategyID: cfg.RoutingStrategyBindings[name],
		}
		if models, ok := cfg.GroupModelAllowlist[name]; ok {
			data, err := common.Marshal(models)
			if err != nil {
				return err
			}
			value := string(data)
			row.ModelAllowlist = &value
		}
		if err := tx.Save(&row).Error; err != nil {
			return fmt.Errorf("保存定价分组 %s 失败: %w", name, err)
		}
		cfg.GroupIDs[name] = row.Id
	}
	if err := tx.Where("id NOT IN ?", strategyIDs).Delete(&PricingGroupStrategy{}).Error; err != nil {
		return err
	}
	return DeleteChannelMonitorsOutsidePricingGroups(tx, cfg.GroupOrder)
}
