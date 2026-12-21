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

// RequestID correlates retries and refunds. Only EventID identifies a single action.
type UsageEvent struct {
	EventID          string `gorm:"primaryKey"`
	RequestID        string
	OccurredAt       int64       `gorm:"not null;index:idx_usage_time;index:idx_usage_channel_time,priority:2"`
	IngestXID        int64       `gorm:"column:ingest_xid;type:bigint;not null;default:txid_current();index;->"`
	Kind             int         `gorm:"not null"`
	Origin           UsageOrigin `gorm:"not null"`
	ChannelID        int         `gorm:"index:idx_usage_channel_time,priority:1"`
	UserID           int
	TokenID          int
	Model            string
	PricingGroup     string
	PricingGroupID   *int
	Node             string
	PromptTokens     int64
	CompletionTokens int64
	CacheAvailable   bool
	CacheInput       int64
	CacheRead        int64
	CacheWrite       int64
	IsStream         bool
	TTFTMS           *float64 `gorm:"column:ttft_ms"`
	StartedAt        *int64
	Quota            int64           `gorm:"not null;check:quota >= 0"`
	GroupRatio       decimal.Decimal `gorm:"type:numeric"`
	ExchangeRate     decimal.Decimal `gorm:"type:numeric"`
	BaseUSD          decimal.Decimal `gorm:"type:numeric"`
	BaseCNY          decimal.Decimal `gorm:"type:numeric"`
	PriceError       string
	RequestPath      string
	UpstreamPath     string
	TaskID           string
}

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

func usageEvent(log *Log, origin UsageOrigin, node string, other map[string]any, rate float64) UsageEvent {
	if origin == "" {
		origin = UsageCustomer
	}
	if node == "" {
		node = common.NodeName
	}
	event := UsageEvent{
		EventID:          log.EventID,
		RequestID:        log.RequestId,
		OccurredAt:       log.CreatedAt,
		Kind:             log.Type,
		Origin:           origin,
		ChannelID:        log.ChannelId,
		UserID:           log.UserId,
		TokenID:          log.TokenId,
		Model:            log.ModelName,
		PricingGroup:     log.Group,
		PricingGroupID:   log.PricingGroupID,
		Node:             node,
		PromptTokens:     int64(log.PromptTokens),
		CompletionTokens: int64(log.CompletionTokens),
		CacheAvailable:   log.CacheStatsAvailable,
		CacheInput:       int64(log.InputTokensTotal),
		CacheRead:        int64(log.CacheReadTokens),
		CacheWrite:       int64(log.CacheWriteTokens),
		IsStream:         log.IsStream,
		Quota:            int64(log.Quota),
	}
	event.TaskID, _ = other["task_id"].(string)
	path, _ := other["request_path"].(string)
	event.RequestPath, _, _ = strings.Cut(path, "?")
	event.UpstreamPath = log.UpstreamPath
	if log.UseTime > 0 {
		start := log.CreatedAt - int64(log.UseTime)
		event.StartedAt = &start
	}
	if log.Type != LogTypeConsume {
		return event
	}
	if ms, ok := other["frt"].(float64); ok && ms > 0 && !math.IsInf(ms, 0) {
		event.TTFTMS = &ms
	}
	ratio, _ := other["group_ratio"].(float64)
	switch {
	case !(ratio > 0) || math.IsInf(ratio, 0):
		event.PriceError = "group_ratio"
	case !(rate > 0) || math.IsInf(rate, 0):
		event.PriceError = "exchange_rate"
	default:
		event.GroupRatio = decimal.NewFromFloat(ratio)
		event.ExchangeRate = decimal.NewFromFloat(rate)
		event.BaseUSD = decimal.NewFromInt(event.Quota).DivRound(decimal.NewFromFloat(common.QuotaPerUnit).Mul(event.GroupRatio), 18)
		event.BaseCNY = event.BaseUSD.Mul(event.ExchangeRate)
	}
	return event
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
	log.Other = common.MapToJsonStr(other)
	event := usageEvent(log, origin, node, other, rate)
	err := LOG_DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(&event)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return tx.Create(log).Error
	})
	if err != nil {
		gap := noteUsageIncident(UsageIncident{EventID: event.EventID, StartAt: event.OccurredAt, EndAt: event.OccurredAt + 1, ChannelID: event.ChannelID, Reason: "write_failed"})
		return fmt.Errorf("记录用量失败 event_id=%s: %w", event.EventID, errors.Join(err, gap))
	}
	return nil
}

// Record a single gap per quarter-hour without retaining request identities.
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
