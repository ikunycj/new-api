package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func GetConsoleQuotaDates(ctx context.Context, start, endInclusive int64, byUser bool, username string, revision int64) ([]*QuotaData, error) {
	if !common.DataExportEnabled {
		return nil, errors.New("用量数据导出已关闭")
	}
	if endInclusive == adminConsoleMaxInt64 {
		return nil, errors.New("请选择不超过 90 天的有效时间范围")
	}
	var rows []*QuotaData
	err := WithConsoleLogRange(ctx, start, endInclusive+1, 3600, revision, func(tx *gorm.DB, start, end int64) error {
		var err error
		if username != "" {
			ids, e := usageUserIDs(mainForUsageRead(tx), username)
			if e != nil {
				return e
			}
			if len(ids) == 0 {
				rows = []*QuotaData{}
				return nil
			}
			rows, err = hourlyUsage(tx, start, end, "user_id,model_name,use_group,channel_id", ids, false)
		} else {
			rows, err = readConsoleQuotaDates(tx, start, end, byUser)
		}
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
	if byUser {
		return hourlyUsage(tx, start, end, "user_id", nil, false)
	}
	return hourlyUsage(tx, start, end, "model_name,use_group,channel_id", nil, false)
}

func GetConsoleCacheTrend(ctx context.Context, filters LogCacheTrendFilters) ([]LogCacheTrendPoint, error) {
	if err := validateLogCacheTrendFilters(&filters); err != nil {
		return nil, err
	}
	if filters.EndTimestamp == adminConsoleMaxInt64 {
		return nil, errors.New("请选择不超过 90 天的有效时间范围")
	}
	var points []LogCacheTrendPoint
	err := WithConsoleLogRange(ctx, filters.StartTimestamp, filters.EndTimestamp+1, consoleSliceSeconds, filters.Revision, func(tx *gorm.DB, start, end int64) error {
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
	dimensions := "'' AS name, channel_id"
	if filters.Dimension == LogCacheTrendDimensionGroup {
		dimensions = "use_group AS name,0 AS channel_id"
	}
	maxPeriod := int64(3600)
	if filters.TimezoneOffset%60 != 0 {
		maxPeriod = consoleSliceSeconds
	}
	minutes := usageRows(tx, start, end, maxPeriod).Where("cache_requests > 0").Select("bucket_start AS created_at," + dimensions + "," +
		"cache_input AS cache_input_tokens,cache_read AS cache_read_tokens,cache_write AS cache_write_tokens," +
		"cache_hits AS cache_hit_requests,cache_requests AS cache_eligible_requests")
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
