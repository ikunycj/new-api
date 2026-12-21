package model

import (
	"database/sql/driver"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

// Plan limits are copied to the subscription at purchase. The counters then
// live under the same row lock as the two shared windows.
type SubscriptionQuotaLimit struct {
	Scope   string `json:"scope"`
	Target  string `json:"target"`
	Label   string `json:"label"`
	Quota5h int64  `json:"quota_5h"`
	Quota7d int64  `json:"quota_7d"`
	Used5h  int64  `json:"used_5h"`
	Used7d  int64  `json:"used_7d"`
}

type SubscriptionQuotaLimits []SubscriptionQuotaLimit

func (l SubscriptionQuotaLimits) Value() (driver.Value, error) {
	if len(l) == 0 {
		return nil, nil
	}
	data, err := common.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (l *SubscriptionQuotaLimits) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*l = nil
		return nil
	case []byte:
		return common.Unmarshal(v, l)
	case string:
		return common.UnmarshalJsonStr(v, l)
	default:
		return fmt.Errorf("invalid subscription limits type %T", value)
	}
}

func ListSubscriptionPlans(forSale bool) ([]SubscriptionPlan, error) {
	var plans []SubscriptionPlan
	query := DB.Order("sort_order DESC, id DESC")
	if forSale {
		groups := DB.Model(&PricingGroup{}).Select("id").Where("enabled = ? AND group_type = ?", true, ratio_setting.PricingGroupTypeSubscription)
		query = query.Where("enabled = ? AND pricing_group_id IN (?)", true, groups).Omit("PricingGroupId")
	}
	err := query.Find(&plans).Error
	return plans, err
}
