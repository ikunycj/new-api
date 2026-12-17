package model

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

// SaveSubscriptionPlan binds a plan once. Reassigning a sold plan would
// silently move every outstanding subscription and payment to another group.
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
		if plan.Id == 0 {
			plan.NormalizeDefaults()
			return tx.Create(plan).Error
		}
		var current SubscriptionPlan
		if err := lockForUpdate(tx).First(&current, plan.Id).Error; err != nil {
			return err
		}
		if current.PricingGroupId > 0 && current.PricingGroupId != plan.PricingGroupId {
			return errors.New("套餐已绑定定价分组，不能更换")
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
		if sub.Status != "active" || sub.StartTime > now || sub.EndTime <= now || sub.Quota7d <= 0 {
			return errors.New("订阅未生效或未设置周限额")
		}
		sub.Period7d++
		sub.Used7d, sub.Reset7dAt = 0, 0
		return tx.Save(&sub).Error
	})
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

// Expired windows stay idle until another reservation succeeds.
func (sub *UserSubscription) expireWindows(now int64) {
	if sub.Reset5hAt > 0 && sub.Reset5hAt <= now {
		sub.Used5h, sub.Reset5hAt = 0, 0
		sub.Period5h++
	}
	if sub.Reset7dAt > 0 && sub.Reset7dAt <= now {
		sub.Used7d, sub.Reset7dAt = 0, 0
		sub.Period7d++
	}
}

func quotaFits(used, limit, delta int64, settle bool) bool {
	return delta <= math.MaxInt64-used && (settle || limit == 0 || delta <= limit-used)
}

// Callers hold the subscription row lock. Check every affected counter before
// mutating any of them, without adding an unbounded amount to an int64.
func (sub *UserSubscription) applySubscriptionDelta(delta int64, periods SubscriptionQuotaPeriods, settle bool) bool {
	total := sub.TotalPeriod == periods.TotalPeriod
	short := sub.Quota5h > 0 && sub.Period5h == periods.Period5h
	weekly := sub.Quota7d > 0 && sub.Period7d == periods.Period7d
	if delta > 0 && (total && !quotaFits(sub.AmountUsed, sub.AmountTotal, delta, settle) ||
		short && !quotaFits(sub.Used5h, sub.Quota5h, delta, settle) ||
		weekly && !quotaFits(sub.Used7d, sub.Quota7d, delta, settle)) {
		return false
	}
	if total {
		sub.AmountUsed = max(0, sub.AmountUsed+delta)
	}
	if short {
		sub.Used5h = max(0, sub.Used5h+delta)
	}
	if weekly {
		sub.Used7d = max(0, sub.Used7d+delta)
	}
	return true
}

// PreConsumeGroupSubscription reserves only against the plan bound to the chosen group.
// Multiple purchases of that plan are spent in expiry order.
func PreConsumeGroupSubscription(requestId string, userId, groupID int, amount int64) (*SubscriptionPreConsumeResult, error) {
	if userId <= 0 || groupID <= 0 || strings.TrimSpace(requestId) == "" || amount <= 0 {
		return nil, errors.New("invalid subscription reservation")
	}
	var result SubscriptionPreConsumeResult
	err := DB.Transaction(func(tx *gorm.DB) error {
		var plan SubscriptionPlan
		if err := tx.Where("pricing_group_id = ?", groupID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("no active subscription")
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
			return errors.New("no active subscription")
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
				if existing.UserId == userId && existing.UserSubscriptionId == sub.Id {
					result = SubscriptionPreConsumeResult{
						UserSubscriptionId: sub.Id, PreConsumed: existing.PreConsumed, AmountTotal: sub.AmountTotal,
						AmountUsedBefore: sub.AmountUsed, AmountUsedAfter: sub.AmountUsed,
					}
					return nil
				}
			}
			return errors.New("subscription reservation does not match user or group")
		}
		now = common.GetTimestamp()
		for _, sub := range subs {
			if sub.EndTime <= now {
				continue
			}
			if err := maybeResetUserSubscriptionWithPlanTx(tx, &sub, &plan, now); err != nil {
				return err
			}
			sub.expireWindows(now)
			before := sub.AmountUsed
			if !sub.applySubscriptionDelta(amount, sub.SubscriptionQuotaPeriods, false) {
				continue
			}
			if sub.Quota5h > 0 && sub.Reset5hAt == 0 {
				sub.Reset5hAt = now + 5*3600
			}
			if sub.Quota7d > 0 && sub.Reset7dAt == 0 {
				sub.Reset7dAt = now + 7*24*3600
			}
			record := SubscriptionPreConsumeRecord{
				RequestId: requestId, UserId: userId, UserSubscriptionId: sub.Id, PreConsumed: amount,
				Status: "consumed", SubscriptionQuotaPeriods: sub.SubscriptionQuotaPeriods,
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
		return fmt.Errorf("subscription quota insufficient, need=%d", amount)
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
				return errors.New("no active subscription")
			}
			// New funds cannot be reserved against an already closed window.
			// Settlement and refunds still use the original period counters.
			sub.expireWindows(now)
			if sub.SubscriptionQuotaPeriods != record.SubscriptionQuotaPeriods || (sub.NextResetTime > 0 && sub.NextResetTime <= now) {
				return errors.New("subscription reservation window has reset")
			}
		}
		if !sub.applySubscriptionDelta(delta, record.SubscriptionQuotaPeriods, action == settleQuota) {
			return errors.New("subscription quota insufficient")
		}
		if err := tx.Save(&sub).Error; err != nil {
			return err
		}
		return tx.Save(&record).Error
	})
}
