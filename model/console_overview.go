package model

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

const (
	ConsoleProfitGap     = "采集异常，无法估算完整利润"
	ConsoleProfitPricing = "渠道成本或计价信息不完整"
	ConsoleProfitRate    = "计价汇率或成本不可用"
)

type AdminConsoleCoverage struct {
	CollectionStart    int64      `json:"-"`
	Revision           int64      `json:"revision"`
	Incidents          []UsageGap `json:"incidents,omitempty"`
	Status             string     `json:"status"`
	Start              int64      `json:"start"`
	End                int64      `json:"end"`
	LogsCompleteBefore int64      `json:"logs_complete_before"`

	WalletCompleteBefore int64 `json:"wallet_complete_before"`
	WalletStart          int64 `json:"wallet_start"`
	WalletEnd            int64 `json:"wallet_end"`
	PublishedAt          int64 `json:"published_at"`
	AccountsAt           int64 `json:"accounts_at"`

	Reason string `json:"reason"`
}

func consoleReadSnapshot(ctx context.Context, db *gorm.DB, read func(tx *gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(read, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

// Reuse the transaction for main-table lookups on a shared pool. A second
// connection can otherwise block behind the read snapshot that needs it.
func mainForUsageRead(logs *gorm.DB) *gorm.DB {
	if DB == LOG_DB {
		return logs
	}
	return DB.WithContext(logs.Statement.Context)
}

func readConsoleCoverage(tx *gorm.DB, start, end, bucket int64) (AdminConsoleCoverage, error) {
	var state usageProgress
	if err := tx.First(&state, 1).Error; err != nil {
		return AdminConsoleCoverage{}, err
	}
	c := AdminConsoleCoverage{Status: "pending", Revision: state.Revision, LogsCompleteBefore: state.UntilAt, PublishedAt: state.PublishedAt}
	if end <= state.FromAt {
		c.Status = "missing"
		c.CollectionStart = state.FromAt
		c.Reason = "统计起点为 " + time.Unix(state.FromAt, 0).In(time.Local).Format("2006-01-02 15:04 MST")
		return c, nil
	}
	c.Start, c.End = completeConsoleBuckets(max(start, state.FromAt), min(end, state.UntilAt), bucket)
	if c.End == 0 {
		c.Reason = "所选区间没有已发布的完整统计分片"
		return c, nil
	}
	c.Status = "ready"
	if c.Start != start || c.End != end {
		c.Status = "partial"
	}
	return c, nil
}

func completeConsoleBuckets(start, end, bucket int64) (int64, int64) {
	end -= end % bucket
	if end-start < bucket {
		return 0, 0
	}
	if start%bucket != 0 {
		start = start - start%bucket + bucket
	}
	return start, end
}

var ErrUsageRevisionChanged = errors.New("统计版本已更新，请刷新概览")

// WithConsoleLogRange pins the watermark and all chart rows to one snapshot.
func WithConsoleLogRange(ctx context.Context, start, endExclusive, minBucket, expectedRevision int64, read func(tx *gorm.DB, start, end int64) error) error {
	if start <= 0 || endExclusive <= start || endExclusive-start > adminConsoleMaxRangeSeconds || minBucket <= 0 {
		return errors.New("invalid admin console time range")
	}
	return consoleReadSnapshot(ctx, LOG_DB, func(tx *gorm.DB) error {
		coverage, err := readConsoleCoverage(tx, start, endExclusive, max(minBucket, consoleSliceSeconds))
		if err != nil {
			return err
		}
		if expectedRevision != 0 && coverage.Revision != expectedRevision {
			return ErrUsageRevisionChanged
		}
		if coverage.End == 0 {
			return errors.New(coverage.Reason)
		}
		return read(tx, coverage.Start, coverage.End)
	})
}

type UsageGap struct {
	ChannelID int    `json:"channel_id"`
	StartAt   int64  `json:"start_at"`
	EndAt     int64  `json:"end_at"`
	Reason    string `json:"reason"`
}

func readConsoleOverview(ctx context.Context, start, end int64) (AdminConsoleStats, error) {
	var stats AdminConsoleStats
	var pricing map[int]*Channel
	now := time.Now().Unix()
	err := consoleReadSnapshot(ctx, DB, func(main *gorm.DB) error {
		if err := main.Table("users").Select("COUNT(*),COUNT(*) FILTER (WHERE created_at>=? AND created_at<?)", start, end).Row().Scan(&stats.Users.Total, &stats.Users.New); err != nil {
			return err
		}
		if err := main.Model(&Token{}).Select("COUNT(*),COUNT(*) FILTER (WHERE status=?)", common.TokenStatusEnabled).Row().Scan(&stats.APIKeys.Total, &stats.APIKeys.Enabled); err != nil {
			return err
		}
		revenue, err := readConsoleWallet(main, start, end)
		if err != nil {
			return err
		}
		stats.Revenue = revenue
		var channels []Channel
		if err := main.Select("id", "status", "price_multiplier", "price_multiplier_mode", "price_per_request_cny").Find(&channels).Error; err != nil {
			return err
		}
		pricing = make(map[int]*Channel, len(channels))
		for i := range channels {
			ch := &channels[i]
			pricing[ch.Id] = ch
			stats.Channels.Total++
			switch ch.Status {
			case common.ChannelStatusEnabled:
				stats.Channels.Enabled++
			case common.ChannelStatusAutoDisabled:
				stats.Channels.AutoDisabled++
			case common.ChannelStatusManuallyDisabled:
				stats.Channels.Disabled++
			}
		}
		if DB == LOG_DB {
			return readPublishedOverview(main, start, end, pricing, &stats)
		}
		return nil
	})
	if err != nil {
		return AdminConsoleStats{}, err
	}
	// In split deployments, release the account snapshot before waiting for
	// logs. Chart and reconciliation readers can hold logs while reading main.
	if DB != LOG_DB {
		accounts := stats
		err = consoleReadSnapshot(ctx, LOG_DB, func(logs *gorm.DB) error {
			return readPublishedOverview(logs, start, end, pricing, &stats)
		})
		if err != nil {
			if ctx.Err() != nil {
				return AdminConsoleStats{}, err
			}
			common.SysError("读取用量统计失败: " + err.Error())
			stats = accounts
			stats.Coverage = &AdminConsoleCoverage{Status: "unavailable", Reason: "用量统计读取失败，请稍后重试"}
		}
	}
	c := stats.Coverage
	c.WalletStart, c.WalletEnd, c.AccountsAt, c.WalletCompleteBefore = start, min(end, now+1), now, now+1
	return stats, nil
}

func readPublishedOverview(tx *gorm.DB, start, end int64, pricing map[int]*Channel, stats *AdminConsoleStats) error {
	c, err := readConsoleCoverage(tx, start, end, consoleSliceSeconds)
	if err != nil {
		return err
	}
	stats.Coverage = &c
	if c.End == 0 {
		return nil
	}
	if err := mainForUsageRead(tx).Model(&UsageIncident{}).
		Distinct("channel_id", "start_at", "end_at", "reason").
		Where("resolved_at=0 AND start_at<? AND end_at>?", c.End, c.Start).
		Order("start_at,channel_id,end_at,reason").Scan(&c.Incidents).Error; err != nil {
		return err
	}
	if len(c.Incidents) > 0 {
		c.Status = "partial"
		c.Reason = "采集异常，展示已记录的小计，负载分位数排除受影响的刻钟"
		stats.ProfitUnavailableReason = ConsoleProfitGap
	}
	if err := readConsoleUsage(tx, pricing, c, stats); err != nil {
		return err
	}
	return readConsoleAnalytics(tx, c.Start, c.End, stats)
}

func readConsoleWallet(tx *gorm.DB, start, end int64) (AdminConsoleRevenueStats, error) {
	var result AdminConsoleRevenueStats
	err := tx.Model(&TopUp{}).Select(`COALESCE(SUM(CASE WHEN paid_cents>0 THEN paid_cents::numeric/100 ELSE money::numeric END),0) AS amount,COUNT(*) AS order_count`).
		Where("status=? AND COALESCE(payment_method,'')<>? AND (paid_cents>0 OR money>0)", common.TopUpStatusSuccess, PaymentMethodBalance).
		Where("(CASE WHEN complete_time>0 THEN complete_time ELSE create_time END)>=? AND (CASE WHEN complete_time>0 THEN complete_time ELSE create_time END)<?", start, end).Scan(&result).Error
	return result, err
}

func readConsoleUsage(tx *gorm.DB, pricing map[int]*Channel, coverage AdminConsoleCoverage, stats *AdminConsoleStats) error {
	start, end := coverage.Start, coverage.End
	first := localDayStart(time.Unix(start, 0))
	if first < start {
		first = nextLocalDay(first)
	}
	last := localDayStart(time.Unix(end, 0))
	if last < first {
		first, last = end, end
	}

	const columns = `bucket_start,channel_id,success,failed,prompt_tokens,completion_tokens,cache_input,cache_read,
		charged,refunded,base_usd,base_cny,unpriced`
	daily := `SELECT ` + columns + ` FROM usage_channel_day WHERE bucket_start>=? AND bucket_start<?`
	var rows []usageChannel
	selection := tx.Table("("+daily+` UNION ALL SELECT `+columns+` FROM usage_channel_15m WHERE (bucket_start>=? AND bucket_start<?) OR (bucket_start>=? AND bucket_start<?)) selected`, first, last, start, first, last, end)
	if err := selection.Select(`channel_id,SUM(success) AS success,SUM(failed) AS failed,SUM(prompt_tokens) AS prompt_tokens,
		SUM(completion_tokens) AS completion_tokens,SUM(cache_input) AS cache_input,SUM(cache_read) AS cache_read,
		SUM(charged) AS charged,SUM(refunded) AS refunded,SUM(base_usd) AS base_usd,
		SUM(base_cny) AS base_cny,SUM(unpriced) AS unpriced`).Group("channel_id").Order("channel_id").Scan(&rows).Error; err != nil {
		return err
	}
	var cacheInput, cacheRead int64
	var cost float64
	rate := operation_setting.USDExchangeRate
	for _, row := range rows {
		stats.Requests.Success += row.Success
		stats.NetQuota += row.Charged - row.Refunded
		stats.Tokens.Total += row.PromptTokens + row.CompletionTokens
		stats.Requests.Failed += row.Failed
		cacheInput += row.CacheInput
		cacheRead += row.CacheRead
		if row.Success == 0 && row.Charged == 0 {
			continue
		}
		estimate := pricing[row.ChannelID].EstimateCostCNY(row.BaseUSD.InexactFloat64(), row.BaseCNY.InexactFloat64(), row.Success)
		if (row.Unpriced > 0 && pricing[row.ChannelID].GetPriceMultiplierMode() != ChannelPriceMultiplierModeCount) || estimate == nil {
			stats.ProfitUnavailableReason = ConsoleProfitPricing
			continue
		}
		cost += *estimate
	}
	if cacheInput > 0 {
		rate := 100 * float64(cacheRead) / float64(cacheInput)
		stats.Tokens.CacheHitRate = &rate
	}
	profit := float64(stats.NetQuota)/common.QuotaPerUnit*rate - cost
	if math.IsNaN(profit) || math.IsInf(profit, 0) || rate <= 0 {
		stats.ProfitUnavailableReason = ConsoleProfitRate
	}
	if stats.ProfitUnavailableReason == "" {
		stats.EstimatedNetProfitCNY = &profit
	}
	return nil
}
