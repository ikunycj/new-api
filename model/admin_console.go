package model

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const adminConsoleMaxRangeSeconds = int64(90 * 24 * time.Hour / time.Second)

type AdminConsoleKeyStats struct {
	Total   int64 `json:"total"`
	Active  int64 `json:"active"`
	Enabled int64 `json:"enabled"`
}

type AdminConsoleChannelStats struct {
	Total        int64 `json:"total"`
	Enabled      int64 `json:"enabled"`
	AutoDisabled int64 `json:"auto_disabled"`
	Disabled     int64 `json:"disabled"`
}

type AdminConsoleTokenStats struct {
	Total        int64    `json:"total"`
	CacheHitRate *float64 `json:"cache_hit_rate"`
}

type AdminConsoleRequestStats struct {
	Success int64 `json:"success"`
	Failed  int64 `json:"failed"`
}

type AdminConsoleUserStats struct {
	New    int64 `json:"new"`
	Total  int64 `json:"total"`
	Active int64 `json:"active"`
}

type AdminConsoleRevenueStats struct {
	OrderCount int64   `json:"order_count"`
	Amount     float64 `json:"amount"`
}

type AdminConsolePerformanceStats struct {
	LoadSeconds            int64    `json:"load_seconds"`
	AverageResponseSeconds *float64 `json:"average_response_seconds"`
	ResponseP50Seconds     float64  `json:"response_p50_seconds"`
	ResponseP90Seconds     float64  `json:"response_p90_seconds"`
	ResponseP99Seconds     float64  `json:"response_p99_seconds"`
	RPMP50                 float64  `json:"rpm_p50"`
	RPMP90                 float64  `json:"rpm_p90"`
	RPMP99                 float64  `json:"rpm_p99"`
	TPMP50                 float64  `json:"tpm_p50"`
	TPMP90                 float64  `json:"tpm_p90"`
	TPMP99                 float64  `json:"tpm_p99"`
	ConcurrencyP50         int64    `json:"concurrency_p50"`
	ConcurrencyP90         int64    `json:"concurrency_p90"`
	ConcurrencyP99         int64    `json:"concurrency_p99"`
}

type AdminConsoleRealtimeStats struct {
	CurrentConcurrency int64   `json:"current_concurrency"`
	ResponseSeconds    float64 `json:"response_seconds"`
	RPM                int64   `json:"rpm"`
	TPM                int64   `json:"tpm"`
}

type AdminConsoleSystemLoad struct {
	CPUUsagePercent     float64 `json:"cpu_usage_percent"`
	MemoryUsagePercent  float64 `json:"memory_usage_percent"`
	StorageUsagePercent float64 `json:"storage_usage_percent"`
}

type AdminConsoleStats struct {
	Coverage                *AdminConsoleCoverage        `json:"coverage,omitempty"`
	ProfitUnavailableReason string                       `json:"profit_unavailable_reason,omitempty"`
	CostBackfilled          bool                         `json:"cost_backfilled,omitempty"`
	EstimatedNetProfitQuota *float64                     `json:"estimated_net_profit_quota"`
	APIKeys                 AdminConsoleKeyStats         `json:"api_keys"`
	Channels                AdminConsoleChannelStats     `json:"channels"`
	Requests                AdminConsoleRequestStats     `json:"requests"`
	Users                   AdminConsoleUserStats        `json:"users"`
	Tokens                  AdminConsoleTokenStats       `json:"tokens"`
	NetQuota                int64                        `json:"net_quota"`
	Revenue                 AdminConsoleRevenueStats     `json:"revenue"`
	Performance             AdminConsolePerformanceStats `json:"performance"`
}

type adminConsoleRealtimeRow struct {
	ResponseSeconds float64 `gorm:"column:response_seconds"`
	RPM             int64   `gorm:"column:rpm"`
	TPM             int64   `gorm:"column:tpm"`
}

const adminConsoleMaxInt64 = int64(^uint64(0) >> 1)

func validateAdminConsoleRange(startTimestamp, endTimestamp int64) error {
	if startTimestamp <= 0 || endTimestamp < startTimestamp || endTimestamp == adminConsoleMaxInt64 {
		return errors.New("invalid admin console time range")
	}
	if endTimestamp-startTimestamp >= adminConsoleMaxRangeSeconds {
		return errors.New("admin console time range cannot exceed 90 days")
	}
	return nil
}

func GetAdminConsoleStats() (AdminConsoleStats, error) {
	return ReadAdminConsoleStats(context.Background(), 0, 0)
}

// GetAdminConsoleStatsForRange returns console metrics for the inclusive Unix
// timestamp range. The range is normalized to an exclusive end internally.
func GetAdminConsoleStatsForRange(startTimestamp, endTimestamp int64) (AdminConsoleStats, error) {
	if startTimestamp == 0 && endTimestamp == 0 {
		return AdminConsoleStats{}, errors.New("invalid admin console time range")
	}
	return ReadAdminConsoleStats(context.Background(), startTimestamp, endTimestamp)
}

func ReadAdminConsoleStats(ctx context.Context, startTimestamp, endTimestamp int64) (AdminConsoleStats, error) {
	now := time.Now()
	if startTimestamp == 0 && endTimestamp == 0 {
		return readConsoleOverview(ctx, localDayStart(now), now.Unix()+1)
	}
	if err := validateAdminConsoleRange(startTimestamp, endTimestamp); err != nil {
		return AdminConsoleStats{}, err
	}
	return readConsoleOverview(ctx, startTimestamp, endTimestamp+1)
}

func getAdminConsoleRealtimeStatsAt(now time.Time) (AdminConsoleRealtimeStats, error) {
	var row adminConsoleRealtimeRow
	nowTimestamp := now.Unix()
	query := `
		SELECT
			COUNT(*) AS rpm,
			COALESCE(SUM(prompt_tokens::bigint + completion_tokens::bigint), 0) AS tpm,
			COALESCE(AVG(use_time) FILTER (WHERE use_time>0), 0) AS response_seconds
		FROM logs
		WHERE type = ? AND created_at >= ? AND created_at < ?
			AND event_id NOT LIKE ? AND event_id NOT LIKE ?`
	if err := LOG_DB.Raw(
		query,
		LogTypeConsume,
		nowTimestamp-59,
		nowTimestamp+1,
		TaskSettlementEventPrefix+"%",
		violationFeeEventPrefix+"%",
	).Scan(&row).Error; err != nil {
		return AdminConsoleRealtimeStats{}, err
	}
	return AdminConsoleRealtimeStats{
		ResponseSeconds: row.ResponseSeconds,
		RPM:             row.RPM,
		TPM:             row.TPM,
	}, nil
}

func GetAdminConsoleRealtimeStats() (AdminConsoleRealtimeStats, error) {
	return getAdminConsoleRealtimeStatsAt(time.Now())
}

// GetAdminConsoleRealtimeStatsForRange validates the selected range while
// retaining the realtime endpoint's rolling 60-second snapshot semantics.
func GetAdminConsoleRealtimeStatsForRange(startTimestamp, endTimestamp int64) (AdminConsoleRealtimeStats, error) {
	if err := validateAdminConsoleRange(startTimestamp, endTimestamp); err != nil {
		return AdminConsoleRealtimeStats{}, err
	}
	return GetAdminConsoleRealtimeStats()
}

func GetAdminConsoleSystemLoad() AdminConsoleSystemLoad {
	return getAdminConsoleSystemLoad(false)
}

func getAdminConsoleSystemLoad(refresh bool) AdminConsoleSystemLoad {
	systemStatus := common.GetSystemStatus()
	if refresh {
		systemStatus = common.RefreshSystemStatus()
	}
	return AdminConsoleSystemLoad{
		CPUUsagePercent:     systemStatus.CPUUsage,
		MemoryUsagePercent:  systemStatus.MemoryUsage,
		StorageUsagePercent: systemStatus.DiskUsage,
	}
}
