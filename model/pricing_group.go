package model

import (
	"database/sql"
	"encoding/json"
	"fmt"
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
	ratio_setting.PricingGroupIQTestDefault
	DefaultIQTest *ChannelIQTestRun `json:"-" gorm:"foreignKey:DefaultIQTestID;constraint:OnDelete:SET NULL"`
}

// Strategies can be shared or unassigned. Their group bindings live only on
// pricing_groups, including when all groups have been deleted.
type PricingGroupStrategy struct {
	ID         string `gorm:"primaryKey"`
	Definition string `gorm:"type:jsonb;not null"`
}

type PricingGroupTag struct {
	ID    int    `gorm:"primaryKey"`
	Name  string `gorm:"size:6;not null;uniqueIndex"`
	Color string `gorm:"not null;check:chk_pricing_group_tags_color_format,color IN ('violet','blue','ochre','slate') OR color ~ '^#[0123456789ABCDEF]{6}$'"`
}

type PricingGroupTagBinding struct {
	PricingGroupID int `gorm:"primaryKey;autoIncrement:false"`
	TagID          int `gorm:"primaryKey;autoIncrement:false;index"`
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
	var tags []ratio_setting.PricingGroupTag
	var bindings []PricingGroupTagBinding
	// Read bindings and their strategy and tag definitions from one snapshot.
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Order("sort_order, id").Find(&rows).Error; err != nil {
			return err
		}
		if err := tx.Find(&strategies).Error; err != nil {
			return err
		}
		if err := tx.Model(&PricingGroupTag{}).Order("id").Find(&tags).Error; err != nil {
			return err
		}
		return tx.Order("pricing_group_id, tag_id").Find(&bindings).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	cfg := &ratio_setting.PricingGroupConfiguration{
		GroupIQTestDefaults: make(map[string]ratio_setting.PricingGroupIQTestDefault, len(rows)),
		GroupIDs:            map[string]int{}, GroupTypes: map[string]string{}, GroupLogoTypes: map[string]int{},
		GroupRatios: map[string]float64{}, GroupEnabled: map[string]bool{},
		GroupDisplayNames: map[string]string{}, GroupRemarks: map[string]string{},
		Tags: tags, GroupTags: map[string][]ratio_setting.PricingGroupTag{},
		GroupOrder: make([]string, 0, len(rows)), RetryPolicies: map[string]ratio_setting.PricingGroupRetryPolicy{},
		RoutingStrategyBindings: map[string]string{}, GroupModelAllowlist: map[string][]string{},
	}
	for _, row := range rows {
		key := strconv.Itoa(row.Id)
		cfg.GroupOrder = append(cfg.GroupOrder, key)
		cfg.GroupIDs[key], cfg.GroupTypes[key] = row.Id, row.GroupType
		cfg.GroupLogoTypes[key] = row.LogoType
		cfg.GroupIQTestDefaults[key] = row.PricingGroupIQTestDefault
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
	tagsByID := make(map[int]ratio_setting.PricingGroupTag, len(tags))
	for _, tag := range tags {
		tagsByID[tag.ID] = tag
	}
	for _, binding := range bindings {
		tag, ok := tagsByID[binding.TagID]
		if !ok {
			return nil, fmt.Errorf("分组 %d 绑定的标签 %d 不存在", binding.PricingGroupID, binding.TagID)
		}
		key := strconv.Itoa(binding.PricingGroupID)
		cfg.GroupTags[key] = append(cfg.GroupTags[key], tag)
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
