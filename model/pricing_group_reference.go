package model

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// The token and channel APIs carry decimal IDs alongside "auto" and empty selectors.
func pricingGroupReference(tx *gorm.DB, value string) (int, error) {
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 || strconv.Itoa(id) != value {
		return 0, fmt.Errorf("定价分组 ID 无效：%s", value)
	}
	var group PricingGroup
	if err := tx.Select("id").Take(&group, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, fmt.Errorf("定价分组不存在或已删除：%d", id)
		}
		return 0, err
	}
	return id, nil
}

func (token *Token) BeforeSave(tx *gorm.DB) error {
	if len(tx.Statement.Selects) > 0 && !slices.Contains(tx.Statement.Selects, "*") && !slices.Contains(tx.Statement.Selects, "pricing_group_id") {
		return nil
	}
	token.PricingGroupID = nil
	token.AutoGroup = token.Group == "auto"
	token.PricingGroupCandidates = ""
	if !token.AutoGroup {
		if token.Group == "" {
			return nil
		}
		id, err := pricingGroupReference(tx, token.Group)
		if err != nil {
			return err
		}
		token.PricingGroupID = &id
		return nil
	}
	selectors, err := token.GetGroupCandidates()
	if err != nil || len(selectors) == 0 {
		return err
	}
	ids := make([]int, len(selectors))
	for i, selector := range selectors {
		ids[i], err = pricingGroupReference(tx, selector)
		if err != nil {
			return err
		}
	}
	data, err := common.Marshal(ids)
	if err != nil {
		return err
	}
	token.PricingGroupCandidates = string(data)
	return nil
}

func (token *Token) AfterFind(tx *gorm.DB) error {
	token.Group, token.GroupCandidates = "", ""
	if token.PricingGroupID != nil {
		token.Group = strconv.Itoa(*token.PricingGroupID)
		return nil
	}
	if !token.AutoGroup {
		return nil
	}
	token.Group = "auto"
	if token.PricingGroupCandidates == "" {
		return nil
	}
	var ids []int
	if err := common.UnmarshalJsonStr(token.PricingGroupCandidates, &ids); err != nil {
		return err
	}
	if len(ids) == 0 {
		return errors.New("令牌候选分组不能为空")
	}
	selectors := make([]string, len(ids))
	for i, id := range ids {
		selectors[i] = strconv.Itoa(id)
	}
	return token.SetGroupCandidates(selectors)
}

type ChannelPricingGroup struct {
	ChannelID      int `gorm:"primaryKey;autoIncrement:false"`
	PricingGroupID int `gorm:"primaryKey;autoIncrement:false;index"`
	Position       int `gorm:"not null"`
}

func (channel *Channel) AfterCreate(tx *gorm.DB) error {
	if channel.Group == "" {
		return nil
	}
	return channel.saveGroupMemberships(tx)
}

func (channel *Channel) saveGroupMemberships(tx *gorm.DB) error {
	links := make([]ChannelPricingGroup, 0)
	for i, selector := range channel.GetGroups() {
		id, err := pricingGroupReference(tx, selector)
		if err != nil {
			return err
		}
		links = append(links, ChannelPricingGroup{ChannelID: channel.Id, PricingGroupID: id, Position: i})
	}
	if err := tx.Where("channel_id = ?", channel.Id).Delete(&ChannelPricingGroup{}).Error; err != nil {
		return err
	}
	if len(links) == 0 {
		return nil
	}
	return tx.Create(&links).Error
}

// Resolve a whole result page together, including channels without any models.
// Only the API projection uses comma-separated IDs.
func (channel *Channel) AfterFind(tx *gorm.DB) error {
	if channel.Id == 0 {
		return nil
	}
	channels := map[int]*Channel{}
	switch rows := tx.Statement.Dest.(type) {
	case *[]*Channel:
		if channel != (*rows)[0] {
			return nil
		}
		for _, row := range *rows {
			channels[row.Id] = row
		}
	case *[]Channel:
		if channel != &(*rows)[0] {
			return nil
		}
		for i := range *rows {
			channels[(*rows)[i].Id] = &(*rows)[i]
		}
	default:
		channels[channel.Id] = channel
	}
	ids := make([]int, 0, len(channels))
	for id, row := range channels {
		ids = append(ids, id)
		row.Group = ""
	}
	var links []struct {
		ChannelID      int
		PricingGroupID int
	}
	if err := tx.Table("channel_pricing_groups AS membership").
		Select("membership.channel_id, membership.pricing_group_id").
		Joins("JOIN pricing_groups pg ON pg.id = membership.pricing_group_id AND pg.deleted_at IS NULL").
		Where("membership.channel_id IN ?", ids).Order("membership.position").Scan(&links).Error; err != nil {
		return err
	}
	for _, link := range links {
		row := channels[link.ChannelID]
		if row.Group != "" {
			row.Group += ","
		}
		row.Group += strconv.Itoa(link.PricingGroupID)
	}
	return nil
}

func (a *Ability) BeforeCreate(tx *gorm.DB) error {
	id, err := pricingGroupReference(tx, a.Group)
	a.PricingGroupID = id
	return err
}

func (a *Ability) AfterFind(tx *gorm.DB) error {
	if a.PricingGroupID == 0 {
		return nil
	}
	a.Group = strconv.Itoa(a.PricingGroupID)
	return nil
}

func (route *BillingGroupRoute) BeforeCreate(tx *gorm.DB) error {
	id, err := pricingGroupReference(tx, route.BillingGroup)
	route.PricingGroupID = id
	return err
}

func (route *BillingGroupRoute) AfterFind(tx *gorm.DB) error {
	route.BillingGroup = strconv.Itoa(route.PricingGroupID)
	return nil
}

func (monitor *ChannelMonitor) AfterFind(tx *gorm.DB) error {
	if monitor.PricingGroupID == 0 {
		return nil
	}
	monitor.PricingGroup = strconv.Itoa(monitor.PricingGroupID)
	return nil
}
