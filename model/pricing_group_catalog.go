package model

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

// The order of Groups is the order shown to users.
type PricingGroupCatalog struct {
	Groups     []PricingGroupEntry                                  `json:"groups"`
	Tags       []ratio_setting.PricingGroupTag                      `json:"tags"`
	Strategies map[string]ratio_setting.PricingGroupRoutingStrategy `json:"strategies"`
}

type PricingGroupEntry struct {
	ID             int                     `json:"id"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	TagIDs         []int                   `json:"tag_ids"`
	GroupType      string                  `json:"group_type"`
	LogoType       int                     `json:"logo_type"`
	Ratio          *float64                `json:"ratio"`
	Enabled        *bool                   `json:"enabled"`
	RetryMode      string                  `json:"retry_mode"`
	RetryTimes     int                     `json:"retry_times"`
	StrategyID     string                  `json:"strategy_id"`
	ModelAllowlist []string                `json:"model_allowlist"`
	Monitor        *ChannelMonitorSettings `json:"monitor,omitempty"`
	ratio_setting.PricingGroupIQTestDefault
}

func LoadPricingGroupCatalog() (*PricingGroupCatalog, error) {
	cfg, err := loadPricingGroupConfiguration(DB)
	if err != nil {
		return nil, err
	}
	return pricingGroupCatalog(cfg), nil
}

func pricingGroupCatalog(cfg *ratio_setting.PricingGroupConfiguration) *PricingGroupCatalog {
	catalog := &PricingGroupCatalog{
		Groups:     make([]PricingGroupEntry, 0, len(cfg.GroupOrder)),
		Tags:       cfg.Tags,
		Strategies: cfg.RoutingStrategies,
	}
	for _, key := range cfg.GroupOrder {
		ratio, enabled := cfg.GroupRatios[key], cfg.GroupEnabled[key]
		policy := cfg.RetryPolicies[key]
		tagIDs := make([]int, len(cfg.GroupTags[key]))
		for i, tag := range cfg.GroupTags[key] {
			tagIDs[i] = tag.ID
		}
		catalog.Groups = append(catalog.Groups, PricingGroupEntry{
			ID: cfg.GroupIDs[key], Name: cfg.GroupDisplayNames[key], Description: cfg.GroupRemarks[key],
			TagIDs:    tagIDs,
			GroupType: cfg.GroupTypes[key], LogoType: cfg.GroupLogoTypes[key], Ratio: &ratio, Enabled: &enabled,
			RetryMode: policy.Mode, RetryTimes: policy.RetryTimes, StrategyID: cfg.RoutingStrategyBindings[key],
			ModelAllowlist:            cfg.GroupModelAllowlist[key],
			PricingGroupIQTestDefault: cfg.GroupIQTestDefaults[key],
		})
	}
	return catalog
}

func SavePricingGroup(entry PricingGroupEntry) (*PricingGroupCatalog, error) {
	name := strings.TrimSpace(entry.Name)
	description := strings.TrimSpace(entry.Description)
	if name == "" || utf8.RuneCountInString(name) > ratio_setting.MaxPricingGroupDisplayNameLength || utf8.RuneCountInString(description) > ratio_setting.MaxPricingGroupRemarkLength {
		return nil, errors.New("分组名称不能为空，名称和描述均不能超过 255 个字符")
	}
	if entry.GroupType != ratio_setting.PricingGroupTypeNormal && entry.GroupType != ratio_setting.PricingGroupTypeSubscription {
		return nil, errors.New("分组类型无效")
	}
	if _, ok := constant.ChannelTypeNames[entry.LogoType]; !ok || entry.LogoType == constant.ChannelTypeUnknown {
		return nil, errors.New("分组图标类型无效")
	}
	if entry.Enabled == nil || entry.Ratio == nil || *entry.Ratio < 0 || math.IsInf(*entry.Ratio, 0) || math.IsNaN(*entry.Ratio) {
		return nil, errors.New("必须设置启用状态和非负的分组倍率")
	}
	switch entry.RetryMode {
	case ratio_setting.PricingGroupRetryModeFollowChannels:
		entry.RetryTimes = 0
	case ratio_setting.PricingGroupRetryModeFixed:
		if entry.RetryTimes < 0 || entry.RetryTimes > ratio_setting.MaxPricingGroupRetryTimes {
			return nil, errors.New("固定重试次数必须在 0 到 100 之间")
		}
	default:
		return nil, errors.New("重试模式无效")
	}
	row := PricingGroup{
		PricingGroupIQTestDefault: entry.PricingGroupIQTestDefault,
		Name:                      name, Description: description, GroupType: entry.GroupType, LogoType: entry.LogoType,
		Enabled: *entry.Enabled, Ratio: *entry.Ratio, RetryMode: entry.RetryMode, RetryTimes: entry.RetryTimes,
		StrategyID: strings.TrimSpace(entry.StrategyID),
	}
	if entry.ModelAllowlist != nil {
		if err := ratio_setting.NormalizePricingGroupModels(name, entry.ModelAllowlist); err != nil {
			return nil, err
		}
		data, err := common.Marshal(entry.ModelAllowlist)
		if err != nil {
			return nil, err
		}
		value := string(data)
		row.ModelAllowlist = &value
	}
	return persistPricingGroups(func(tx *gorm.DB) error {
		if entry.DefaultIQTestID != nil {
			var count int64
			if err := tx.Model(&ChannelIQTestRun{}).
				Where("id = ? AND pricing_group_id = ? AND source = ?", *entry.DefaultIQTestID, entry.ID, IQTestSourceGroupDefault).
				Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return errors.New("默认智商记录必须是本分组的管理员测试结果")
			}
		}
		if entry.ID != 0 {
			if err := checkPricingGroupBinding(tx, entry.ID, row.GroupType); err != nil {
				return err
			}
		}
		var count int64
		if err := tx.Model(&PricingGroup{}).Where("name = ? AND id <> ?", name, entry.ID).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("分组名称重复：" + name)
		}
		if entry.ID == 0 {
			if err := tx.Model(&PricingGroup{}).Select("COALESCE(MAX(sort_order), -1) + 1").Scan(&row.SortOrder).Error; err != nil {
				return err
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else {
			row.Id = entry.ID
			if err := tx.Model(&PricingGroup{}).Where("id = ?", entry.ID).
				Select("name", "description", "group_type", "logo_type", "enabled", "ratio", "retry_mode", "retry_times", "strategy_id", "model_allowlist", "show_default_iq_test", "default_iq_test_id").Updates(&row).Error; err != nil {
				return err
			}
		}
		if err := replacePricingGroupTags(tx, row.Id, entry.TagIDs); err != nil {
			return err
		}
		if entry.Monitor != nil {
			return savePricingGroupMonitor(tx, row.Id, *entry.Monitor)
		}
		return nil
	})
}

// Lock the same row as subscription plan assignment before removing eligibility.
func checkPricingGroupBinding(tx *gorm.DB, id int, nextType string) error {
	var group PricingGroup
	err := lockForUpdate(tx).First(&group, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("定价分组 ID 不存在或已删除，请刷新后重试")
	}
	if err != nil {
		return err
	}
	if group.GroupType != ratio_setting.PricingGroupTypeSubscription || nextType == group.GroupType {
		return nil
	}
	var count int64
	if err := tx.Model(&SubscriptionPlan{}).Where("pricing_group_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return errors.New("已绑定订阅套餐的定价分组不能删除或改为普通分组")
	}
	return nil
}

func DeletePricingGroup(id int) (*PricingGroupCatalog, error) {
	catalog, err := persistPricingGroups(func(tx *gorm.DB) error {
		if err := checkPricingGroupBinding(tx, id, ""); err != nil {
			return err
		}
		if err := tx.Model(&PricingGroup{}).Where("id = ?", id).Updates(map[string]any{"enabled": false, "deleted_at": time.Now()}).Error; err != nil {
			return err
		}
		if err := tx.Where("resource_type = ? AND resource_id = ?", ContentResourcePricingGroup, strconv.Itoa(id)).Delete(&ContentTranslation{}).Error; err != nil {
			return err
		}
		if err := replacePricingGroupTags(tx, id, nil); err != nil {
			return err
		}
		return deletePricingGroupMonitors(tx, id)
	})
	if err != nil {
		return nil, err
	}
	if err := RefreshContentTranslationCache(); err != nil {
		common.SysError("failed to refresh content translation cache after deleting pricing group: " + err.Error())
	}
	return catalog, nil
}

func replacePricingGroupTags(tx *gorm.DB, groupID int, tagIDs []int) error {
	if err := tx.Where("pricing_group_id = ?", groupID).Delete(&PricingGroupTagBinding{}).Error; err != nil {
		return err
	}
	if len(tagIDs) == 0 {
		return nil
	}
	var count int64
	if err := tx.Model(&PricingGroupTag{}).Where("id IN ?", tagIDs).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(tagIDs)) {
		return errors.New("分组标签重复或不存在，请刷新后重试")
	}
	bindings := make([]PricingGroupTagBinding, len(tagIDs))
	for i, tagID := range tagIDs {
		bindings[i] = PricingGroupTagBinding{PricingGroupID: groupID, TagID: tagID}
	}
	return tx.Create(&bindings).Error
}

var pricingGroupTagHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func SavePricingGroupTag(tag ratio_setting.PricingGroupTag) (*PricingGroupCatalog, error) {
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" || utf8.RuneCountInString(tag.Name) > 6 {
		return nil, errors.New("标签名称须为 1 到 6 个字符")
	}
	switch tag.Color {
	case "violet", "blue", "ochre", "slate":
	default:
		if !pricingGroupTagHexColor.MatchString(tag.Color) {
			return nil, errors.New("标签颜色须为预设颜色或 #RRGGBB 格式")
		}
		tag.Color = strings.ToUpper(tag.Color)
	}
	return persistPricingGroups(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&PricingGroupTag{}).Where("name = ? AND id <> ?", tag.Name, tag.ID).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("标签名称重复：" + tag.Name)
		}
		row := PricingGroupTag{Name: tag.Name, Color: tag.Color}
		if tag.ID == 0 {
			return tx.Create(&row).Error
		}
		result := tx.Model(&PricingGroupTag{}).Where("id = ?", tag.ID).Updates(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("标签不存在，请刷新后重试")
		}
		return nil
	})
}

func DeletePricingGroupTag(id int) (*PricingGroupCatalog, error) {
	return persistPricingGroups(func(tx *gorm.DB) error {
		if err := tx.Where("tag_id = ?", id).Delete(&PricingGroupTagBinding{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&PricingGroupTag{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("标签不存在，请刷新后重试")
		}
		return nil
	})
}

func ReorderPricingGroups(ids []int) (*PricingGroupCatalog, error) {
	return persistPricingGroups(func(tx *gorm.DB) error {
		var rows []PricingGroup
		if err := tx.Select("id", "sort_order").Find(&rows).Error; err != nil {
			return err
		}
		if ids == nil || len(rows) != len(ids) {
			return errors.New("定价分组已变更，请刷新后重新排序")
		}
		positions := make(map[int]int, len(rows))
		for _, row := range rows {
			positions[row.Id] = row.SortOrder
		}
		for i, id := range ids {
			previous, ok := positions[id]
			if !ok {
				return errors.New("排序包含重复或不存在的定价分组，请刷新后重试")
			}
			delete(positions, id)
			if previous != i {
				if err := tx.Model(&PricingGroup{}).Where("id = ?", id).UpdateColumn("sort_order", i).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func SavePricingGroupStrategy(id string, strategy ratio_setting.PricingGroupRoutingStrategy) (*PricingGroupCatalog, error) {
	strategy.Name = strings.TrimSpace(strategy.Name)
	data, err := common.Marshal(strategy)
	if err != nil {
		return nil, err
	}
	return persistPricingGroups(func(tx *gorm.DB) error {
		if id == "" {
			return tx.Create(&PricingGroupStrategy{ID: common.GetUUID(), Definition: string(data)}).Error
		}
		result := tx.Model(&PricingGroupStrategy{}).Where("id = ?", id).Update("definition", string(data))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("策略不存在，请刷新后重试")
		}
		return nil
	})
}

func DeletePricingGroupStrategy(id string) (*PricingGroupCatalog, error) {
	return persistPricingGroups(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&PricingGroup{}).Where("strategy_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("该策略仍被定价分组使用，请先修改分组策略")
		}
		result := tx.Where("id = ?", id).Delete(&PricingGroupStrategy{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("策略不存在，请刷新后重试")
		}
		return nil
	})
}
