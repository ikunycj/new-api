package model

import (
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

type PricingGroup struct {
	Id             int            `json:"id" gorm:"primaryKey"`
	GroupType      string         `json:"group_type" gorm:"not null;check:group_type IN ('normal','subscription')"`
	LogoType       int            `json:"logo_type" gorm:"not null;default:58"`
	Ratio          float64        `json:"ratio" gorm:"type:double precision;not null;check:ratio >= 0 AND ratio < 'Infinity'"`
	Enabled        bool           `json:"enabled" gorm:"not null"`
	Name           string         `json:"name" gorm:"not null"`
	Description    string         `json:"description" gorm:"not null"`
	DeletedAt      gorm.DeletedAt `json:"-"`
	CreatedAt      int64          `json:"created_at"`
	UpdatedAt      int64          `json:"updated_at"`
	SortOrder      int            `json:"sort_order" gorm:"not null"`
	RetryMode      string         `json:"retry_mode" gorm:"not null"`
	RetryTimes     int            `json:"retry_times" gorm:"not null"`
	StrategyID     string         `json:"strategy_id" gorm:"not null"`
	ModelAllowlist *string        `json:"-" gorm:"type:jsonb"`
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
		key := strconv.Itoa(row.Id)
		cfg.GroupOrder = append(cfg.GroupOrder, key)
		cfg.GroupIDs[key], cfg.GroupTypes[key] = row.Id, row.GroupType
		cfg.GroupLogoTypes[key] = row.LogoType
		cfg.GroupRatios[key], cfg.GroupEnabled[key] = row.Ratio, row.Enabled
		if row.Name != "" {
			cfg.GroupDisplayNames[key] = row.Name
		}
		if row.Description != "" {
			cfg.GroupRemarks[key] = row.Description
		}
		cfg.RetryPolicies[key] = ratio_setting.PricingGroupRetryPolicy{Mode: row.RetryMode, RetryTimes: row.RetryTimes}
		cfg.RoutingStrategyBindings[key] = row.StrategyID
		if row.ModelAllowlist != nil {
			var allowlist []string
			if err := common.UnmarshalJsonStr(*row.ModelAllowlist, &allowlist); err != nil {
				return nil, err
			}
			cfg.GroupModelAllowlist[key] = allowlist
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
