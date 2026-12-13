package model

import (
	"context"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/samber/hot"
	"gorm.io/gorm"
)

// Buckets only partition the input. The offset aligns daily presets to local
// midnight. Around a DST change partial buckets retain their exact Unix bounds.
const profitBucketSeconds = int64(24 * time.Hour / time.Second)

type profitDayKey struct {
	logDB        *gorm.DB
	day          int64
	offset       int
	exchangeRate float64 // Legacy USD snapshots can omit their rate.
}

type profitDay struct {
	chargedQuota int64
	baseCosts    map[int]ChannelUsage
	incomplete   bool
}

var adminProfitDays = hot.NewHotCache[profitDayKey, *profitDay](hot.LRU, 192).
	WithTTL(10 * time.Minute).Build()

func estimateAdminConsoleNetProfitCNY(ctx context.Context, start, end int64) (*float64, error) {
	exchangeRate := operation_setting.USDExchangeRate
	_, offset := time.Unix(start, 0).In(time.Local).Zone()
	firstFullDay := (start + int64(offset) + profitBucketSeconds - 1) / profitBucketSeconds
	pastEnd := min(end, time.Now().Unix())
	fullDaysEnd := (pastEnd + int64(offset)) / profitBucketSeconds
	days := make(map[int64]*profitDay)
	var missingDays []profitDayKey
	var bounds []any
	var predicates []string
	cursor := start
	for day := firstFullDay; day < fullDaysEnd; day++ {
		key := profitDayKey{LOG_DB, day, offset, exchangeRate}
		value, ok := adminProfitDays.MustGet(key)
		if !ok {
			missingDays = append(missingDays, key)
			continue
		}
		days[day] = value
		dayStart := day*profitBucketSeconds - int64(offset)
		if cursor < dayStart {
			predicates = append(predicates, "(created_at >= ? AND created_at < ?)")
			bounds = append(bounds, cursor, dayStart)
		}
		cursor = dayStart + profitBucketSeconds
	}
	if cursor < end {
		predicates = append(predicates, "(created_at >= ? AND created_at < ?)")
		bounds = append(bounds, cursor, end)
	}
	if len(predicates) > 0 {
		if err := readAdminConsoleProfitDays(ctx, offset, predicates, bounds, days); err != nil {
			return nil, err
		}
		for _, key := range missingDays {
			value := days[key.day]
			if value == nil {
				value = &profitDay{}
			}
			adminProfitDays.Set(key, value)
		}
	}
	var channels []Channel
	if err := DB.WithContext(ctx).Select("id", "price_multiplier", "price_multiplier_mode").Find(&channels).Error; err != nil {
		return nil, err
	}
	pricing := make(map[int]*Channel, len(channels))
	for i := range channels {
		pricing[channels[i].Id] = &channels[i]
	}
	var netChargedQuota int64
	var upstreamCostCNY float64
	for _, value := range days {
		if value.incomplete {
			return nil, nil
		}
		netChargedQuota += value.chargedQuota
		for channelID, base := range value.baseCosts {
			cost := pricing[channelID].EstimateCostCNY(base.TotalBaseCostUSD, base.TotalBaseCostCNY)
			if cost == nil {
				return nil, nil
			}
			upstreamCostCNY += *cost
		}
	}
	profit := float64(netChargedQuota)/common.QuotaPerUnit*exchangeRate - upstreamCostCNY
	return &profit, nil
}

func readAdminConsoleProfitDays(ctx context.Context, offset int, predicates []string, bounds []any, days map[int64]*profitDay) error {
	// Project the bucket once so PostgreSQL GROUP BY can reference its alias.
	source := LOG_DB.WithContext(ctx).Model(&Log{}).
		Select("*, (created_at + ?::bigint) / 86400 AS profit_day", offset).
		Where("type IN ?", []int{LogTypeConsume, LogTypeRefund}).Where(strings.Join(predicates, " OR "), bounds...)
	logs := LOG_DB.WithContext(ctx).Table("(?) AS period_logs", source)
	rows, err := logs.Select(`profit_day, channel_id, type, COALESCE(other, ''), COALESCE(SUM(quota), 0),
		COALESCE(SUM(CASE WHEN token_id = 0 AND token_name IN ? THEN 0 ELSE quota END), 0)`, []string{ChannelTestTokenName, ChannelProbeTokenName}).
		Group("profit_day, channel_id, type, other").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var day, quota, charged int64
		var channelID, logType int
		var other string
		if err := rows.Scan(&day, &channelID, &logType, &other, &quota, &charged); err != nil {
			return err
		}
		value := days[day]
		if value == nil {
			value = &profitDay{baseCosts: make(map[int]ChannelUsage)}
			days[day] = value
		}
		if logType == LogTypeRefund {
			value.chargedQuota -= charged
			continue
		}
		value.chargedQuota += charged
		if value.incomplete {
			continue
		}
		group, rate, scale, incomplete := parseFrozenPricing(other)
		if incomplete || quota < 0 {
			value.incomplete = true
			continue
		}
		usd, cny := channelUsageBaseCosts(quota, group, rate, scale)
		base := value.baseCosts[channelID]
		base.TotalBaseCostUSD += usd
		base.TotalBaseCostCNY += cny
		value.baseCosts[channelID] = base
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return nil
}
