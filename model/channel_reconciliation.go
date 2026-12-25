package model

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	MaxChannelReconciliationRange = 90 * 24 * time.Hour
	MaxChannelCostEntryRange      = 366 * 24 * time.Hour
)

var (
	ErrChannelCostEntryOverlap  = errors.New("channel cost period overlaps an existing entry")
	ErrChannelCostEntryNotFound = errors.New("channel cost entry not found")
)

type ChannelCostEntry struct {
	Id          int     `json:"id"`
	ChannelId   int     `json:"channel_id" gorm:"index:idx_channel_cost_period,priority:1;not null"`
	StartAt     int64   `json:"start_at" gorm:"bigint;index:idx_channel_cost_period,priority:2;not null"`
	EndAt       int64   `json:"end_at" gorm:"bigint;index:idx_channel_cost_period,priority:3;not null"`
	AmountUSD   float64 `json:"-" gorm:"type:decimal(18,6);not null"`
	AmountQuota float64 `json:"amount_quota" gorm:"-"`
	Currency    string  `json:"currency" gorm:"type:varchar(8);not null"`
	Source      string  `json:"source" gorm:"type:varchar(32);not null"`
	Note        string  `json:"note" gorm:"type:varchar(500)"`
	CreatedBy   int     `json:"created_by" gorm:"index;not null"`
	CreatedAt   int64   `json:"created_at" gorm:"bigint;not null"`
	UpdatedAt   int64   `json:"updated_at" gorm:"bigint;not null"`
}

// Keep the original invoice in USD. Its decimal(18,6) amount has a fixed
// conversion to quota, independent of the site's display exchange rate.
func (entry ChannelCostEntry) amountInQuota() float64 {
	return decimal.NewFromFloat(entry.AmountUSD).Round(6).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).InexactFloat64()
}

func (entry *ChannelCostEntry) BeforeCreate(_ *gorm.DB) error {
	now := common.GetTimestamp()
	if entry.CreatedAt == 0 {
		entry.CreatedAt = now
	}
	entry.UpdatedAt = now
	entry.AmountQuota = entry.amountInQuota()
	return nil
}

type ChannelReconciliationSummary struct {
	CostBackfilled        bool     `json:"cost_backfilled,omitempty"`
	Requests              int64    `json:"requests"`
	PromptTokens          int64    `json:"prompt_tokens"`
	CompletionTokens      int64    `json:"completion_tokens"`
	CacheReadTokens       int64    `json:"cache_read_tokens"`
	CacheWriteTokens      int64    `json:"cache_write_tokens"`
	UserChargeQuota       int64    `json:"user_charge_quota"`
	EstimatedCostQuota    *float64 `json:"estimated_cost_quota"`
	estimatedTotal        decimal.Decimal
	ActualCostQuota       float64  `json:"actual_cost_quota"`
	GrossMarginQuota      float64  `json:"gross_margin_quota"`
	EstimateVarianceQuota *float64 `json:"estimate_variance_quota"`
	AverageLatencyMS      *float64 `json:"average_latency_ms"`
	latencySamples        int64
	latencyTotal          float64
	Unpriced              int64  `json:"unpriced"`
	ActiveDays            int    `json:"active_days"`
	CostSource            string `json:"cost_source"`
}

type ChannelReconciliationBucket struct {
	Name               string   `json:"name"`
	Requests           int64    `json:"requests"`
	PromptTokens       int64    `json:"prompt_tokens"`
	CompletionTokens   int64    `json:"completion_tokens"`
	CacheReadTokens    int64    `json:"cache_read_tokens"`
	CacheWriteTokens   int64    `json:"cache_write_tokens"`
	UserChargeQuota    int64    `json:"user_charge_quota"`
	EstimatedCostQuota *float64 `json:"estimated_cost_quota"`
	estimatedTotal     decimal.Decimal
	ActualCostQuota    float64 `json:"actual_cost_quota"`
	Unpriced           int64   `json:"unpriced"`
}

type ChannelReconciliationResult struct {
	Channel struct {
		Id   int    `json:"id"`
		Name string `json:"name"`
	} `json:"channel"`
	Range struct {
		StartTimestamp int64 `json:"start_timestamp"`
		EndTimestamp   int64 `json:"end_timestamp"`
	} `json:"range"`
	Summary           ChannelReconciliationSummary  `json:"summary"`
	Daily             []ChannelReconciliationBucket `json:"daily"`
	Models            []ChannelReconciliationBucket `json:"models"`
	InboundEndpoints  []ChannelReconciliationBucket `json:"inbound_endpoints"`
	UpstreamEndpoints []ChannelReconciliationBucket `json:"upstream_endpoints"`
	CostEntries       []ChannelCostEntry            `json:"cost_entries"`
}

func ValidateChannelReconciliationRange(startAt, endAt int64) error {
	if startAt <= 0 || endAt <= startAt {
		return errors.New("invalid reconciliation time range")
	}
	if endAt-startAt > int64(MaxChannelReconciliationRange/time.Second) {
		return errors.New("reconciliation time range cannot exceed 90 days")
	}
	return nil
}

func ValidateChannelCostEntry(entry *ChannelCostEntry) error {
	if entry == nil || entry.ChannelId <= 0 || entry.StartAt <= 0 || entry.EndAt <= entry.StartAt {
		return errors.New("invalid channel cost entry")
	}
	if entry.EndAt-entry.StartAt > int64(MaxChannelCostEntryRange/time.Second) {
		return errors.New("cost period cannot exceed 366 days")
	}
	if entry.AmountUSD < 0 || math.IsNaN(entry.AmountUSD) || math.IsInf(entry.AmountUSD, 0) {
		return errors.New("cost amount must be a finite non-negative number")
	}
	entry.Currency = strings.ToUpper(strings.TrimSpace(entry.Currency))
	if entry.Currency == "" {
		entry.Currency = "USD"
	}
	if entry.Currency != "USD" {
		return errors.New("only USD cost entries are supported")
	}
	entry.Source = strings.ToLower(strings.TrimSpace(entry.Source))
	if entry.Source == "" {
		entry.Source = "manual"
	}
	if entry.Source != "manual" && entry.Source != "imported" && entry.Source != "provider_api" {
		return errors.New("unsupported cost source")
	}
	entry.Note = strings.TrimSpace(entry.Note)
	if len(entry.Note) > 500 {
		return errors.New("cost note cannot exceed 500 characters")
	}
	return nil
}

func CreateChannelCostEntry(entry *ChannelCostEntry) error {
	if err := ValidateChannelCostEntry(entry); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var channel Channel
		if err := lockForUpdate(tx).Select("id").Where("id = ?", entry.ChannelId).First(&channel).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&ChannelCostEntry{}).
			Where("channel_id = ? AND start_at < ? AND end_at > ?", entry.ChannelId, entry.EndAt, entry.StartAt).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrChannelCostEntryOverlap
		}
		return tx.Create(entry).Error
	})
}

func DeleteChannelCostEntry(channelId, entryId int) error {
	result := DB.Where("id = ? AND channel_id = ?", entryId, channelId).Delete(&ChannelCostEntry{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrChannelCostEntryNotFound
	}
	return nil
}

func GetChannelReconciliation(channelId int, startAt, endAt int64) (*ChannelReconciliationResult, error) {
	if err := ValidateChannelReconciliationRange(startAt, endAt); err != nil {
		return nil, err
	}
	channel, err := GetChannelById(channelId, false)
	if err != nil {
		return nil, err
	}
	result := &ChannelReconciliationResult{
		Daily:             make([]ChannelReconciliationBucket, 0),
		Models:            make([]ChannelReconciliationBucket, 0),
		InboundEndpoints:  make([]ChannelReconciliationBucket, 0),
		UpstreamEndpoints: make([]ChannelReconciliationBucket, 0),
		CostEntries:       make([]ChannelCostEntry, 0),
	}
	result.Channel.Id = channel.Id
	result.Channel.Name = channel.Name
	result.Range.StartTimestamp = startAt
	result.Range.EndTimestamp = endAt

	daily := map[string]*ChannelReconciliationBucket{}
	models := map[string]*ChannelReconciliationBucket{}
	inbound := map[string]*ChannelReconciliationBucket{}
	upstream := map[string]*ChannelReconciliationBucket{}

	err = consoleReadSnapshot(context.Background(), LOG_DB, func(tx *gorm.DB) error {
		var state usageProgress
		if err := tx.First(&state, 1).Error; err != nil {
			return err
		}
		startAt, endAt = max(startAt, state.FromAt), min(endAt, state.UntilAt)
		if endAt <= startAt {
			return errors.New("所选区间没有已发布的用量")
		}
		if startAt < state.DetailFrom {
			return errors.New("逐笔日志已超过留存范围，无法完成此区间的渠道对账")
		}
		result.Range.StartTimestamp, result.Range.EndTimestamp = startAt, endAt
		var gaps int64
		if err := mainForUsageRead(tx).Model(&UsageIncident{}).Where("resolved_at=0 AND start_at<? AND end_at>? AND channel_id IN ?", endAt, startAt, []int{0, channelId}).Count(&gaps).Error; err != nil {
			return err
		}
		if gaps > 0 {
			return errors.New("所选渠道存在采集异常，无法完整对账")
		}
		rows, err := tx.Model(&Log{}).Where("channel_id=? AND type IN ? AND created_at>=? AND created_at<?", channelId, []int{LogTypeConsume, LogTypeRefund}, startAt, endAt).
			Where("txid_visible_in_snapshot(ingest_xid, ?::txid_snapshot)", state.Snapshot).Rows()
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e Log
			if err := tx.ScanRows(rows, &e); err != nil {
				return err
			}
			aggregateChannelEvent(e, &result.Summary, daily, models, inbound, upstream)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if err := DB.Where("channel_id = ? AND start_at < ? AND end_at > ?", channelId, endAt, startAt).
		Order("start_at asc, id asc").Find(&result.CostEntries).Error; err != nil {
		return nil, err
	}

	// Convert once per result after summing the same numeric values as the rollups.
	if len(daily) > 0 {
		result.Summary.EstimatedCostQuota = estimateQuota(result.Summary.estimatedTotal, result.Summary.Unpriced)
	}
	for _, buckets := range []map[string]*ChannelReconciliationBucket{daily, models, inbound, upstream} {
		for _, bucket := range buckets {
			bucket.EstimatedCostQuota = estimateQuota(bucket.estimatedTotal, bucket.Unpriced)
		}
	}
	if result.Summary.latencySamples > 0 {
		avg := result.Summary.latencyTotal / float64(result.Summary.latencySamples)
		result.Summary.AverageLatencyMS = &avg
	}
	result.Summary.ActiveDays = len(daily)
	result.Summary.CostSource = "none"
	for i := range result.CostEntries {
		entry := &result.CostEntries[i]
		entry.AmountQuota = entry.amountInQuota()
		actual := proratedCost(*entry, startAt, endAt)
		result.Summary.ActualCostQuota += actual
		allocateCostToDaily(actual, maxInt64(startAt, entry.StartAt), minInt64(endAt, entry.EndAt), daily)
	}
	if len(result.CostEntries) > 0 {
		result.Summary.CostSource = "manual"
	}
	result.Summary.GrossMarginQuota = float64(result.Summary.UserChargeQuota) - result.Summary.ActualCostQuota
	if result.Summary.EstimatedCostQuota != nil && len(result.CostEntries) > 0 {
		variance := result.Summary.ActualCostQuota - *result.Summary.EstimatedCostQuota
		result.Summary.EstimateVarianceQuota = &variance
	}
	allocateActualCost(result.Summary.ActualCostQuota, models)
	allocateActualCost(result.Summary.ActualCostQuota, inbound)
	allocateActualCost(result.Summary.ActualCostQuota, upstream)

	result.Daily = sortedBuckets(daily, false)
	result.Models = sortedBuckets(models, true)
	result.InboundEndpoints = sortedBuckets(inbound, true)
	result.UpstreamEndpoints = sortedBuckets(upstream, true)
	return result, nil
}

func aggregateChannelEvent(e Log, summary *ChannelReconciliationSummary, bucketMaps ...map[string]*ChannelReconciliationBucket) {
	var charge int64
	if e.Origin == UsageCustomer {
		charge = int64(e.Quota)
		if e.Type == LogTypeRefund {
			charge = -charge
		}
	}
	var estimatedCost decimal.Decimal
	var unpriced int64
	var requests int64
	if e.Type == LogTypeConsume {
		if !strings.HasPrefix(e.EventID, TaskSettlementEventPrefix) && !strings.HasPrefix(e.EventID, violationFeeEventPrefix) {
			requests = 1
		}
		summary.CostBackfilled = summary.CostBackfilled || e.CostBackfilled
		if e.CostQuota == nil {
			unpriced = 1
		} else {
			estimatedCost = *e.CostQuota
		}
		if requests > 0 && e.UseTime > 0 {
			summary.latencySamples++
			summary.latencyTotal += float64(e.UseTime) * 1000
		}
	}
	summary.Requests += requests
	if e.Type == LogTypeConsume {
		summary.PromptTokens += int64(e.PromptTokens)
		summary.CompletionTokens += int64(e.CompletionTokens)
		if e.CacheStatsAvailable {
			summary.CacheReadTokens += int64(e.CacheReadTokens)
			summary.CacheWriteTokens += int64(e.CacheWriteTokens)
		}
	}
	summary.UserChargeQuota += charge
	summary.Unpriced += unpriced
	summary.estimatedTotal = summary.estimatedTotal.Add(estimatedCost)
	keys := []string{time.Unix(e.CreatedAt, 0).In(time.Local).Format("2006-01-02"), e.ModelName, e.RequestPath, e.UpstreamPath}
	for i, buckets := range bucketMaps {
		name := strings.TrimSpace(keys[i])
		if name == "" {
			name = "Unknown"
		}
		b := buckets[name]
		if b == nil {
			b = &ChannelReconciliationBucket{Name: name}
			buckets[name] = b
		}
		b.Requests += requests
		if e.Type == LogTypeConsume {
			b.PromptTokens += int64(e.PromptTokens)
			b.CompletionTokens += int64(e.CompletionTokens)
			if e.CacheStatsAvailable {
				b.CacheReadTokens += int64(e.CacheReadTokens)
				b.CacheWriteTokens += int64(e.CacheWriteTokens)
			}
		}
		b.UserChargeQuota += charge
		b.Unpriced += unpriced
		b.estimatedTotal = b.estimatedTotal.Add(estimatedCost)
	}
}

func estimateQuota(total decimal.Decimal, missing int64) *float64 {
	if missing > 0 {
		return nil
	}
	value := total.InexactFloat64()
	return &value
}

func proratedCost(entry ChannelCostEntry, startAt, endAt int64) float64 {
	overlapStart := maxInt64(entry.StartAt, startAt)
	overlapEnd := minInt64(entry.EndAt, endAt)
	if overlapEnd <= overlapStart || entry.EndAt <= entry.StartAt {
		return 0
	}
	return entry.AmountQuota * float64(overlapEnd-overlapStart) / float64(entry.EndAt-entry.StartAt)
}

func allocateCostToDaily(amount float64, startAt, endAt int64, daily map[string]*ChannelReconciliationBucket) {
	if amount <= 0 || endAt <= startAt {
		return
	}
	type dailyCandidate struct {
		bucket         *ChannelReconciliationBucket
		overlapSeconds int64
	}
	candidates := make([]dailyCandidate, 0)
	totalEstimate := 0.0
	complete := true
	for dayStart := time.Unix(localDayStart(time.Unix(startAt, 0)), 0).In(time.Local); dayStart.Unix() < endAt; dayStart = dayStart.AddDate(0, 0, 1) {
		dayEnd := dayStart.AddDate(0, 0, 1)
		overlapStart := maxInt64(startAt, dayStart.Unix())
		overlapEnd := minInt64(endAt, dayEnd.Unix())
		if overlapEnd <= overlapStart {
			continue
		}
		name := dayStart.Format("2006-01-02")
		bucket := daily[name]
		if bucket == nil {
			bucket = &ChannelReconciliationBucket{Name: name}
			daily[name] = bucket
		}
		candidates = append(candidates, dailyCandidate{bucket: bucket, overlapSeconds: overlapEnd - overlapStart})
		if bucket.Unpriced > 0 {
			complete = false
		} else if bucket.EstimatedCostQuota != nil {
			totalEstimate += *bucket.EstimatedCostQuota
		}
	}
	if len(candidates) == 0 {
		return
	}
	if complete && totalEstimate > 0 {
		for _, candidate := range candidates {
			if candidate.bucket.EstimatedCostQuota != nil {
				candidate.bucket.ActualCostQuota += amount * *candidate.bucket.EstimatedCostQuota / totalEstimate
			}
		}
		return
	}
	totalSeconds := int64(0)
	for _, candidate := range candidates {
		totalSeconds += candidate.overlapSeconds
	}
	if totalSeconds > 0 {
		for _, candidate := range candidates {
			candidate.bucket.ActualCostQuota += amount * float64(candidate.overlapSeconds) / float64(totalSeconds)
		}
	}
}

func allocateActualCost(amount float64, buckets map[string]*ChannelReconciliationBucket) {
	if amount <= 0 || len(buckets) == 0 {
		return
	}
	totalEstimate := 0.0
	complete := true
	for _, bucket := range buckets {
		if bucket.Unpriced > 0 {
			complete = false
		} else if bucket.EstimatedCostQuota != nil {
			totalEstimate += *bucket.EstimatedCostQuota
		}
	}
	if complete && totalEstimate > 0 {
		for _, bucket := range buckets {
			if bucket.EstimatedCostQuota != nil {
				bucket.ActualCostQuota = amount * *bucket.EstimatedCostQuota / totalEstimate
			}
		}
		return
	}
	totalRequests := int64(0)
	for _, bucket := range buckets {
		totalRequests += bucket.Requests
	}
	if totalRequests == 0 {
		return
	}
	for _, bucket := range buckets {
		bucket.ActualCostQuota = amount * float64(bucket.Requests) / float64(totalRequests)
	}
}

func sortedBuckets(buckets map[string]*ChannelReconciliationBucket, byUsage bool) []ChannelReconciliationBucket {
	result := make([]ChannelReconciliationBucket, 0, len(buckets))
	for _, bucket := range buckets {
		result = append(result, *bucket)
	}
	sort.Slice(result, func(i, j int) bool {
		if byUsage && result[i].Requests != result[j].Requests {
			return result[i].Requests > result[j].Requests
		}
		return result[i].Name < result[j].Name
	})
	return result
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
