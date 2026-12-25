package model

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UsageOrigin string

const (
	UsageCustomer UsageOrigin = "customer"
	UsageManual   UsageOrigin = "manual"
	UsageProbe    UsageOrigin = "probe"
)

// These charges affect revenue without an additional successful API call.
const (
	TaskSettlementEventPrefix = "task:settle:"
	violationFeeEventPrefix   = "fee:violation:"
)

type UsageIncident struct {
	ID         int64
	EventID    string `gorm:"uniqueIndex"`
	StartAt    int64  `gorm:"index"`
	EndAt      int64
	ChannelID  int
	Reason     string
	ResolvedAt int64
}

func noteUsageIncident(incident UsageIncident) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return DB.WithContext(ctx).Create(&incident).Error
}

// ChannelCostPrice freezes the selected upstream terms, including the conversion
// rate. No channel credentials or user-facing prices are copied into the log.
type ChannelCostPrice struct {
	ChannelID  int             `json:"channel_id"`
	PerRequest bool            `json:"per_request"`
	Unit       decimal.Decimal `json:"unit"`
	Divisor    decimal.Decimal `json:"divisor"`
}

func (ch *Channel) CostPrice() ChannelCostPrice {
	price := ChannelCostPrice{ChannelID: ch.Id}
	mode := strings.ToLower(strings.TrimSpace(ch.PriceMultiplierMode))
	price.PerRequest = mode == ChannelPriceMultiplierModeCount
	amount := ch.PriceMultiplier
	if price.PerRequest {
		amount = ch.PricePerRequestCNY
	}
	if !(amount > 0) || math.IsInf(amount, 0) {
		return price
	}
	switch mode {
	case ChannelPriceMultiplierModeCNY:
		price.Divisor = decimal.NewFromInt(1)
	case "", ChannelPriceMultiplierModeUSD, ChannelPriceMultiplierModeCount:
		rate := operation_setting.USDExchangeRate
		if !(rate > 0) || math.IsInf(rate, 0) {
			return price
		}
		price.Divisor = decimal.NewFromFloat(rate)
	default:
		return price
	}
	price.Unit = decimal.NewFromFloat(amount)
	if price.PerRequest {
		price.Unit = price.Unit.Mul(decimal.NewFromFloat(common.QuotaPerUnit))
	}
	return price
}

func (price ChannelCostPrice) estimate(log *Log) *decimal.Decimal {
	if price.PerRequest && (strings.HasPrefix(log.EventID, TaskSettlementEventPrefix) || strings.HasPrefix(log.EventID, violationFeeEventPrefix)) {
		zero := decimal.Zero
		return &zero
	}
	if !price.Unit.IsPositive() || !price.Divisor.IsPositive() {
		return nil
	}
	numerator, divisor := price.Unit, price.Divisor
	if !price.PerRequest {
		if !log.GroupRatio.IsPositive() {
			return nil
		}
		numerator = numerator.Mul(decimal.NewFromInt(int64(log.Quota)))
		divisor = divisor.Mul(log.GroupRatio)
	}
	cost := numerator.DivRound(divisor, 18)
	return &cost
}

func prepareUsageLog(log *Log, origin UsageOrigin, node string, other map[string]any) {
	if origin == "" {
		origin = UsageCustomer
	}
	if node == "" {
		node = common.NodeName
	}
	log.Origin, log.NodeName = origin, node
	log.TaskID, _ = other["task_id"].(string)
	if path, ok := other["request_path"].(string); ok {
		log.RequestPath, _, _ = strings.Cut(path, "?")
		other["request_path"] = log.RequestPath
	}
	if log.Type != LogTypeConsume {
		return
	}
	if ms, ok := other["frt"].(float64); ok && ms > 0 && !math.IsInf(ms, 0) {
		log.TTFTMS = &ms
	}
	ratio, _ := other["group_ratio"].(float64)
	if ratio > 0 && !math.IsInf(ratio, 0) {
		log.GroupRatio = decimal.NewFromFloat(ratio)
	}
	price := log.costPrice
	// Writers without a selected channel snapshot resolve the price in the
	// main database before opening the log transaction.
	if log.ChannelId > 0 && price.ChannelID != log.ChannelId {
		var ch Channel
		err := DB.Session(&gorm.Session{SkipHooks: true}).
			Select("id", "price_multiplier_mode", "price_multiplier", "price_per_request_cny").
			Where("id = ?", log.ChannelId).Take(&ch).Error
		if err != nil {
			log.PriceError = "channel"
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				common.SysError(fmt.Sprintf("读取渠道 %d 采购价格失败: %v", log.ChannelId, err))
			}
			return
		}
		price = ch.CostPrice()
	}
	log.CostQuota = price.estimate(log)
	if log.CostQuota == nil {
		log.PriceError = "channel_price"
		if !price.PerRequest && !log.GroupRatio.IsPositive() {
			log.PriceError = "group_ratio"
		}
	}
}

func recordUsage(log *Log, origin UsageOrigin, node string, other map[string]any) error {
	ensureLogRequestId(log)
	if log.EventID == "" {
		log.EventID = common.NewRequestId()
		if other["violation_fee"] == true {
			log.EventID = violationFeeEventPrefix + log.EventID
		}
	}
	rate := operation_setting.USDExchangeRate
	if log.Type == LogTypeConsume || log.Type == LogTypeRefund {
		if other == nil {
			other = make(map[string]any, 1)
		}
		other["billing_usd_to_cny_rate"] = rate
	}
	prepareUsageLog(log, origin, node, other)
	log.Other = common.MapToJsonStr(other)
	// Request IDs correlate retries and refunds. Only a nonempty event ID
	// uniquely identifies a charge, refund or failed attempt.
	err := LOG_DB.Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "event_id"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "event_id <> ''"}}},
		DoNothing:   true,
	}).Create(log).Error
	if err != nil {
		gap := noteUsageIncident(UsageIncident{EventID: log.EventID, StartAt: log.CreatedAt, EndAt: log.CreatedAt + 1, ChannelID: log.ChannelId, Reason: "write_failed"})
		return fmt.Errorf("记录用量失败 event_id=%s: %w", log.EventID, errors.Join(err, gap))
	}
	return nil
}

// Record a single gap per bucket without retaining request identities.
func markUsageCaptureDisabled() {
	now := common.GetTimestamp()
	start := now - now%consoleSliceSeconds
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&UsageIncident{EventID: fmt.Sprintf("disabled:%d", start), StartAt: start, EndAt: start + consoleSliceSeconds, Reason: "capture_disabled"}).Error
	if err != nil {
		common.SysError("记录用量停采时段失败: " + err.Error())
	}
}
