package model

import "gorm.io/gorm"

type RankingQuotaTotal struct {
	ModelName   string `json:"model_name"`
	TotalTokens int64  `json:"total_tokens"`
}

type RankingQuotaBucket struct {
	ModelName string `json:"model_name"`
	Bucket    int64  `json:"bucket"`
	Tokens    int64  `json:"tokens"`
}

func rankingUsageRows(startTime, endTime, maxPeriod int64) *gorm.DB {
	if endTime > 0 {
		endTime++
	}
	return usageRows(LOG_DB, startTime, endTime, maxPeriod).
		Where("model_name <> '' AND consume_count > 0")
}

func GetRankingQuotaTotals(startTime int64, endTime int64) ([]RankingQuotaTotal, error) {
	var rows []RankingQuotaTotal
	query := rankingUsageRows(startTime, endTime, 86400).
		Select("model_name,sum(prompt_tokens+completion_tokens) as total_tokens").
		Group("model_name").
		Having("sum(prompt_tokens+completion_tokens) > 0").
		Order("total_tokens DESC")
	err := query.Find(&rows).Error
	return rows, err
}

func GetRankingQuotaBuckets(startTime int64, endTime int64, bucketSize int64) ([]RankingQuotaBucket, error) {
	if bucketSize <= 0 {
		bucketSize = 3600
	}
	// Ranking buckets start at Unix epoch multiples, which need not match local days.
	maxPeriod := consoleSliceSeconds
	if bucketSize%3600 == 0 {
		maxPeriod = 3600
	}
	var rows []RankingQuotaBucket
	query := rankingUsageRows(startTime, endTime, maxPeriod).
		Select("model_name, (bucket_start / ?) * ? as bucket, sum(prompt_tokens+completion_tokens) as tokens", bucketSize, bucketSize).
		Group("model_name, bucket").
		Having("sum(prompt_tokens+completion_tokens) > 0").
		Order("bucket ASC")
	err := query.Find(&rows).Error
	return rows, err
}
