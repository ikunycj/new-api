package model

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

var (
	ErrSubscriptionQuotaInsufficient = errors.New("subscription quota insufficient")
	ErrNoActiveSubscription          = errors.New("no active subscription")
)

// A subscription follows its plan when the administrator changes the group.
func SaveSubscriptionPlan(plan *SubscriptionPlan) error {
	if plan.PricingGroupId <= 0 {
		return errors.New("请选择订阅专属定价分组")
	}
	if plan.Quota5h < 0 || plan.Quota7d < 0 {
		return errors.New("窗口额度不能为负数")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var group PricingGroup
		if err := lockForUpdate(tx).Where("id = ?", plan.PricingGroupId).First(&group).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("定价分组不存在")
			}
			return err
		}
		if group.GroupType != ratio_setting.PricingGroupTypeSubscription {
			return errors.New("只能绑定订阅专属定价分组")
		}
		var count int64
		if err := tx.Model(&SubscriptionPlan{}).Where("pricing_group_id = ? AND id <> ?", group.Id, plan.Id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("此定价分组已绑定其他套餐")
		}
		if err := ValidateSubscriptionLimits(tx, plan); err != nil {
			return err
		}
		if plan.Id == 0 {
			plan.NormalizeDefaults()
			return tx.Create(plan).Error
		}
		var current SubscriptionPlan
		if err := lockForUpdate(tx).First(&current, plan.Id).Error; err != nil {
			return err
		}
		if plan.AllowBalancePay == nil {
			plan.AllowBalancePay = current.AllowBalancePay
		}
		plan.CreatedAt = current.CreatedAt
		return tx.Save(plan).Error
	})
}

func AdminResetSubscriptionWeek(id int) (*UserSubscription, error) {
	var sub UserSubscription
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&sub, id).Error; err != nil {
			return err
		}
		now := common.GetTimestamp()
		_, weekly := sub.quotaWindows()
		if sub.Status != "active" || sub.StartTime > now || sub.EndTime <= now || !weekly {
			return errors.New("订阅未生效或未设置周限额")
		}
		sub.Period7d++
		sub.clearWindowUsage(false, true)
		sub.Reset7dAt = 0
		return tx.Save(&sub).Error
	})
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

// The plan and all its limits share one clock for each window, even if
// only a single model has a cap in that window.
func (sub *UserSubscription) quotaWindows() (short, weekly bool) {
	short, weekly = sub.Quota5h > 0, sub.Quota7d > 0
	for _, limit := range sub.QuotaLimits {
		short = short || limit.Quota5h > 0
		weekly = weekly || limit.Quota7d > 0
	}
	return
}

func (sub *UserSubscription) clearWindowUsage(short, weekly bool) {
	if short {
		sub.Used5h = 0
	}
	if weekly {
		sub.Used7d = 0
	}
	for i := range sub.QuotaLimits {
		if short {
			sub.QuotaLimits[i].Used5h = 0
		}
		if weekly {
			sub.QuotaLimits[i].Used7d = 0
		}
	}
}

// Expired windows stay idle until another reservation succeeds.
func (sub *UserSubscription) expireWindows(now int64) {
	short := sub.Reset5hAt > 0 && sub.Reset5hAt <= now
	weekly := sub.Reset7dAt > 0 && sub.Reset7dAt <= now
	if short || weekly {
		sub.clearWindowUsage(short, weekly)
	}
	if short {
		sub.Reset5hAt = 0
		sub.Period5h++
	}
	if weekly {
		sub.Reset7dAt = 0
		sub.Period7d++
	}
}

func (limit *SubscriptionQuotaLimit) matchesReservation(record *SubscriptionPreConsumeRecord) bool {
	switch limit.Scope {
	case "vendor":
		return limit.Target == strconv.Itoa(record.VendorID)
	case "model":
		return limit.Target == record.ModelName
	}
	return false
}

// Callers hold the subscription row lock. Check every affected counter before
// mutating any of them, without adding an unbounded amount to an int64.
func (sub *UserSubscription) applySubscriptionDelta(delta int64, record *SubscriptionPreConsumeRecord, settle bool) bool {
	type counter struct {
		used  *int64
		limit int64
	}
	// A charge can match one vendor and one model.
	counters := make([]counter, 0, 7)
	if sub.TotalPeriod == record.TotalPeriod {
		counters = append(counters, counter{&sub.AmountUsed, sub.AmountTotal})
	}
	short := sub.Period5h == record.Period5h
	weekly := sub.Period7d == record.Period7d
	if short && sub.Quota5h > 0 {
		counters = append(counters, counter{&sub.Used5h, sub.Quota5h})
	}
	if weekly && sub.Quota7d > 0 {
		counters = append(counters, counter{&sub.Used7d, sub.Quota7d})
	}
	for i := range sub.QuotaLimits {
		limit := &sub.QuotaLimits[i]
		if !limit.matchesReservation(record) {
			continue
		}
		if short && limit.Quota5h > 0 {
			counters = append(counters, counter{&limit.Used5h, limit.Quota5h})
		}
		if weekly && limit.Quota7d > 0 {
			counters = append(counters, counter{&limit.Used7d, limit.Quota7d})
		}
	}
	for _, c := range counters {
		if delta > 0 && (delta > math.MaxInt64-*c.used || (!settle && c.limit > 0 && delta > c.limit-*c.used)) {
			return false
		}
	}
	for _, c := range counters {
		*c.used = max(0, *c.used+delta)
	}
	return true
}

// PreConsumeGroupSubscription reserves only against the plan bound to the chosen group.
// Multiple purchases of that plan are spent in expiry order.
func PreConsumeGroupSubscription(requestId string, userId, groupID int, modelName string, amount int64) (*SubscriptionPreConsumeResult, error) {
	if userId <= 0 || groupID <= 0 || strings.TrimSpace(requestId) == "" || amount <= 0 {
		return nil, errors.New("invalid subscription reservation")
	}
	var result SubscriptionPreConsumeResult
	err := DB.Transaction(func(tx *gorm.DB) error {
		var plan SubscriptionPlan
		if err := tx.Where("pricing_group_id = ?", groupID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNoActiveSubscription
			}
			return err
		}
		now := common.GetTimestamp()
		var subs []UserSubscription
		if err := lockForUpdate(tx).
			Where("user_id = ? AND plan_id = ? AND status = ? AND start_time <= ? AND end_time > ?", userId, plan.Id, "active", now, now).
			Order("end_time asc, id asc").Find(&subs).Error; err != nil {
			return err
		}
		if len(subs) == 0 {
			return ErrNoActiveSubscription
		}
		// Check idempotency after acquiring the subscription lock, so concurrent
		// duplicate reservations see the committed record at READ COMMITTED.
		var existing SubscriptionPreConsumeRecord
		query := tx.Where("request_id = ?", requestId).Limit(1).Find(&existing)
		if query.Error != nil {
			return query.Error
		}
		if query.RowsAffected > 0 {
			if existing.Status == "refunded" {
				return errors.New("subscription pre-consume already refunded")
			}
			for _, sub := range subs {
				if existing.UserId == userId && existing.UserSubscriptionId == sub.Id && existing.PricingGroupID == groupID && existing.ModelName == modelName {
					result = SubscriptionPreConsumeResult{
						UserSubscriptionId: sub.Id, PreConsumed: existing.PreConsumed, AmountTotal: sub.AmountTotal,
						AmountUsedBefore: sub.AmountUsed, AmountUsedAfter: sub.AmountUsed,
					}
					return nil
				}
			}
			return errors.New("subscription reservation does not match user, group or model")
		}
		now = common.GetTimestamp()
		record := SubscriptionPreConsumeRecord{
			RequestId: requestId, UserId: userId, PreConsumed: amount, Status: "consumed",
			PricingGroupID: groupID, ModelName: modelName,
		}
		vendorResolved := false
		for _, sub := range subs {
			if sub.EndTime <= now {
				continue
			}
			if err := maybeResetUserSubscriptionWithPlanTx(tx, &sub, &plan, now); err != nil {
				return err
			}
			sub.expireWindows(now)
			for _, limit := range sub.QuotaLimits {
				if (limit.Scope == "vendor" || limit.Scope == "model") && modelName == "" {
					return errors.New("missing model for subscription reservation")
				}
				if limit.Scope == "vendor" && !vendorResolved {
					vendorID, err := SubscriptionVendorID(tx, modelName)
					if err != nil {
						return err
					}
					record.VendorID = vendorID
					vendorResolved = true
					break
				}
			}
			record.UserSubscriptionId = sub.Id
			record.SubscriptionQuotaPeriods = sub.SubscriptionQuotaPeriods
			before := sub.AmountUsed
			if !sub.applySubscriptionDelta(amount, &record, false) {
				continue
			}
			short, weekly := sub.quotaWindows()
			if short && sub.Reset5hAt == 0 {
				sub.Reset5hAt = now + 5*3600
			}
			if weekly && sub.Reset7dAt == 0 {
				sub.Reset7dAt = now + 7*24*3600
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			if err := tx.Save(&sub).Error; err != nil {
				return err
			}
			result = SubscriptionPreConsumeResult{
				UserSubscriptionId: sub.Id, PreConsumed: amount, AmountTotal: sub.AmountTotal,
				AmountUsedBefore: before, AmountUsedAfter: sub.AmountUsed,
			}
			return nil
		}
		return fmt.Errorf("%w, need=%d", ErrSubscriptionQuotaInsufficient, amount)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// AdjustGroupSubscription applies an incremental reservation or rollback to
// the original subscription, preserving the amount a full refund must release.
func AdjustGroupSubscription(requestId string, subscriptionId int, delta int64) error {
	if subscriptionId <= 0 {
		return errors.New("invalid subscription id")
	}
	return updateSubscriptionReservation(requestId, subscriptionId, delta, reserveQuota)
}

// SettleGroupSubscription records the actual cost after delivery. A request can
// exceed its estimate, but new reservations still have to fit the remaining limits.
func SettleGroupSubscription(requestId string, subscriptionId int, delta int64) error {
	if subscriptionId <= 0 {
		return errors.New("invalid subscription id")
	}
	return updateSubscriptionReservation(requestId, subscriptionId, delta, settleQuota)
}

// RefundSubscriptionPreConsume atomically returns all outstanding reservations
// once, including reservations added while streaming.
func RefundSubscriptionPreConsume(requestId string) error {
	return updateSubscriptionReservation(requestId, 0, 0, refundQuota)
}

type subscriptionQuotaAction int

const (
	reserveQuota subscriptionQuotaAction = iota
	settleQuota
	refundQuota
)

func updateSubscriptionReservation(requestId string, subscriptionId int, delta int64, action subscriptionQuotaAction) error {
	if strings.TrimSpace(requestId) == "" {
		return errors.New("requestId is empty")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var record SubscriptionPreConsumeRecord
		if err := lockForUpdate(tx).Where("request_id = ?", requestId).First(&record).Error; err != nil {
			return err
		}
		if record.Status == "refunded" {
			if action == refundQuota {
				return nil
			}
			return errors.New("subscription pre-consume already refunded")
		}
		if action == refundQuota {
			delta = -record.PreConsumed
			record.Status = "refunded"
		} else {
			if record.UserSubscriptionId != subscriptionId || delta < -record.PreConsumed || delta > math.MaxInt64-record.PreConsumed {
				return errors.New("invalid subscription adjustment")
			}
			record.PreConsumed += delta
		}
		var sub UserSubscription
		if err := lockForUpdate(tx).First(&sub, record.UserSubscriptionId).Error; err != nil {
			return err
		}
		if action == reserveQuota && delta > 0 {
			now := common.GetTimestamp()
			if sub.Status != "active" || sub.EndTime <= now {
				return ErrNoActiveSubscription
			}
			// New funds cannot be reserved against an already closed window.
			// Settlement and refunds still use the original period counters.
			sub.expireWindows(now)
			if sub.SubscriptionQuotaPeriods != record.SubscriptionQuotaPeriods || (sub.NextResetTime > 0 && sub.NextResetTime <= now) {
				return errors.New("subscription reservation window has reset")
			}
		}
		if !sub.applySubscriptionDelta(delta, &record, action == settleQuota) {
			return ErrSubscriptionQuotaInsufficient
		}
		if err := tx.Save(&sub).Error; err != nil {
			return err
		}
		return tx.Save(&record).Error
	})
}
