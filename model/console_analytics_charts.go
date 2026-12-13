package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func GetConsoleQuotaDates(ctx context.Context, start, endInclusive int64, byUser bool) ([]*QuotaData, error) {
	if !common.DataExportEnabled {
		return nil, errors.New("用量数据导出已关闭")
	}
	if endInclusive == adminConsoleMaxInt64 {
		return nil, errors.New("请选择不超过 90 天的有效时间范围")
	}
	var rows []*QuotaData
	err := WithConsoleLogRange(ctx, start, endInclusive+1, 3600, func(tx *gorm.DB, start, end int64) error {
		var err error
		rows, err = readConsoleQuotaDates(tx, start, end, byUser)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !byUser {
		return rows, fillQuotaDataChannelNames(rows)
	}
	return rows, nil
}

func readConsoleQuotaDates(tx *gorm.DB, start, end int64, byUser bool) ([]*QuotaData, error) {
	rows := make([]*QuotaData, 0)
	query := tx.Where("bucket >= ? AND bucket < ?", start, end).Order("bucket")
	if byUser {
		query = query.Model(&consoleUserHour{}).Select("bucket AS created_at, username, count, quota, token_used")
	} else {
		query = query.Model(&consoleModelHour{}).Select("bucket AS created_at, model_name, use_group, channel_id, count, quota, token_used")
	}
	err := query.Scan(&rows).Error
	return rows, err
}

func GetConsoleCacheTrend(ctx context.Context, filters LogCacheTrendFilters) ([]LogCacheTrendPoint, error) {
	if err := validateLogCacheTrendFilters(&filters); err != nil {
		return nil, err
	}
	if filters.EndTimestamp == adminConsoleMaxInt64 {
		return nil, errors.New("请选择不超过 90 天的有效时间范围")
	}
	var points []LogCacheTrendPoint
	err := WithConsoleLogRange(ctx, filters.StartTimestamp, filters.EndTimestamp+1, consoleSliceSeconds, func(tx *gorm.DB, start, end int64) error {
		var err error
		points, err = readConsoleCacheTrend(tx, start, end, filters)
		return err
	})
	if err != nil {
		return nil, err
	}
	if filters.Dimension == LogCacheTrendDimensionChannel {
		channelIDs := make([]int, 0)
		seen := make(map[int]bool)
		for _, point := range points {
			if !seen[point.ChannelID] {
				channelIDs = append(channelIDs, point.ChannelID)
				seen[point.ChannelID] = true
			}
		}
		names := getLogCacheTrendChannelNames(channelIDs)
		for i := range points {
			id := points[i].ChannelID
			points[i].Name = formatChannelDisplayName(id, names[id])
		}
	}
	return points, nil
}

func readConsoleCacheTrend(tx *gorm.DB, start, end int64, filters LogCacheTrendFilters) ([]LogCacheTrendPoint, error) {
	points := make([]LogCacheTrendPoint, 0)
	// The existing bucket expression expects an epoch-second column called
	// logs.created_at. Give it the persisted minute so weekly anchors match.
	minutes := tx.Model(&consoleCacheMinute{}).Select("bucket AS created_at, name, channel_id, cache_input_tokens, cache_read_tokens, cache_write_tokens, cache_hit_requests, cache_eligible_requests").
		Where("dimension = ? AND bucket >= ? AND bucket < ?", filters.Dimension, start, end)
	bucket := logAnalyticsBucketExpression(filters.Granularity, filters.TimezoneOffset)
	if err := tx.Table("(?) AS logs", minutes).Select(bucket + ` AS timestamp, name, channel_id,
		SUM(cache_input_tokens) AS cache_input_tokens, SUM(cache_read_tokens) AS cache_read_tokens,
		SUM(cache_write_tokens) AS cache_write_tokens, SUM(cache_hit_requests) AS cache_hit_requests,
		SUM(cache_eligible_requests) AS cache_eligible_requests`).
		Group(bucket + ", name, channel_id").Order("timestamp, name, channel_id").Scan(&points).Error; err != nil {
		return nil, err
	}
	for i := range points {
		setCacheTrendHitRate(&points[i])
		if filters.Dimension == LogCacheTrendDimensionGroup && strings.TrimSpace(points[i].Name) == "" {
			points[i].Name = "未记录分组"
		}
	}
	return points, nil
}
