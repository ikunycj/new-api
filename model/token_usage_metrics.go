package model

import (
	"errors"
	"time"
)

// TokenUsageMetrics counts published consumption in raw quota units.
type TokenUsageMetrics struct {
	DailyTokens int64
	TotalTokens int64
	DailyQuota  int64
	TotalQuota  int64
}

// The lifetime here is the entire published interval, independent of log retention.
func GetTokenUsageMetricsAt(tokenIDs []int, now time.Time) (map[int]TokenUsageMetrics, error) {
	usageByToken := make(map[int]TokenUsageMetrics, len(tokenIDs))
	if len(tokenIDs) == 0 {
		return usageByToken, nil
	}
	if LOG_DB == nil {
		return nil, errors.New("log database is not initialized")
	}

	// Deduplicate IDs before constructing the IN list. This keeps the query
	// stable when a caller accidentally supplies the same key more than once.
	uniqueTokenIDs := make([]int, 0, len(tokenIDs))
	seen := make(map[int]struct{}, len(tokenIDs))
	for _, tokenID := range tokenIDs {
		if tokenID <= 0 {
			continue
		}
		if _, exists := seen[tokenID]; exists {
			continue
		}
		seen[tokenID] = struct{}{}
		uniqueTokenIDs = append(uniqueTokenIDs, tokenID)
		usageByToken[tokenID] = TokenUsageMetrics{}
	}
	if len(uniqueTokenIDs) == 0 {
		return usageByToken, nil
	}

	today := localDayStart(now)
	tomorrow := nextLocalDay(today)
	var rows []struct {
		TokenID           int
		TokenUsageMetrics `gorm:"embedded"`
	}
	query := usageRows(LOG_DB, 0, 0, 86400).Select(`token_id,
		COALESCE(SUM(prompt_tokens + completion_tokens) FILTER (WHERE bucket_start>=? AND bucket_start<?),0) AS daily_tokens,
		SUM(prompt_tokens + completion_tokens) AS total_tokens,
		COALESCE(SUM(quota) FILTER (WHERE bucket_start>=? AND bucket_start<?),0) AS daily_quota,
		SUM(quota) AS total_quota`, today, tomorrow, today, tomorrow).
		Where("token_id IN ? AND consume_count > 0", uniqueTokenIDs).Group("token_id")
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		usageByToken[row.TokenID] = row.TokenUsageMetrics
	}
	return usageByToken, nil
}
