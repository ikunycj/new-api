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

type AdminConsoleCoverage struct {
	Status               string `json:"status"`
	Start                int64  `json:"start"`
	End                  int64  `json:"end"`
	LogsCompleteBefore   int64  `json:"logs_complete_before"`
	BackfillCursor       int64  `json:"backfill_cursor,omitempty"`
	BackfillTarget       int64  `json:"backfill_target,omitempty"`
	WalletCompleteBefore int64  `json:"wallet_complete_before"`
	WalletStart          int64  `json:"wallet_start"`
	WalletEnd            int64  `json:"wallet_end"`
	PublishedAt          int64  `json:"published_at"`
	AccountsAt           int64  `json:"accounts_at"`
	Correcting           bool   `json:"correcting"`
	Reason               string `json:"reason"`
}

func consoleReadSnapshot(ctx context.Context, db *gorm.DB, read func(tx *gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(read, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

func readConsoleCoverage(tx *gorm.DB, start, end, bucket int64) (AdminConsoleCoverage, error) {
	var state consoleLogState
	if err := tx.Where("id=1").Find(&state).Error; err != nil {
		return AdminConsoleCoverage{}, err
	}
	c := consoleCoveredRange(state, start, end, bucket)
	if state.CaptureInterrupted {
		c.Correcting = true
		c.Reason = "日志统计采集中断，待核对"
		if c.End > 0 {
			c.Status = "partial"
		}
	}
	if c.End > 0 {
		var gap consoleDay
		if err := tx.Where("missing AND bucket_start>=? AND bucket_start<?", localDayStart(time.Unix(c.Start, 0)), c.End).Limit(1).Find(&gap).Error; err != nil {
			return c, err
		}
		if gap.Missing {
			c.Status = "missing"
			c.Start, c.End = 0, 0
			c.Reason = "历史日志缺失或与渠道日汇总不一致"
		}
	}
	return c, nil
}

func consoleCoveredRange(state consoleLogState, start, end, bucket int64) AdminConsoleCoverage {
	c := AdminConsoleCoverage{Status: "pending", LogsCompleteBefore: state.CompleteBefore, PublishedAt: state.PublishedAt, Correcting: state.ScanTo != ""}
	if state.CompleteBefore == 0 {
		c.BackfillCursor, c.BackfillTarget = state.CursorTime, state.Target
		c.Reason = "统计待更新"
		return c
	}
	if start < state.StartAt {
		c.Status = "missing"
		c.Reason = "所选时间包含未覆盖的历史记录"
		return c
	}
	c.Start, c.End = completeConsoleBuckets(start, min(end, state.CompleteBefore), bucket)
	if c.End == 0 {
		c.Reason = "所选区间不含完整统计分片"
		if start >= state.CompleteBefore {
			c.Reason = "统计待更新"
		}
		return c
	}
	c.Status = "ready"
	if c.Start != start || c.End != end {
		c.Status = "partial"
	}
	return c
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

// WithConsoleLogRange pins the watermark and all chart rows to one snapshot.
func WithConsoleLogRange(ctx context.Context, start, endExclusive, minBucket int64, read func(tx *gorm.DB, start, end int64) error) error {
	if start <= 0 || endExclusive <= start || endExclusive-start > adminConsoleMaxRangeSeconds+1 || minBucket <= 0 {
		return errors.New("invalid admin console time range")
	}
	return consoleReadSnapshot(ctx, LOG_DB, func(tx *gorm.DB) error {
		coverage, err := readConsoleCoverage(tx, start, endExclusive, max(minBucket, consoleSliceSeconds))
		if err != nil {
			return err
		}
		if coverage.End == 0 {
			return errors.New(coverage.Reason)
		}
		return read(tx, coverage.Start, coverage.End)
	})
}

func readConsoleOverview(ctx context.Context, start, end int64) (AdminConsoleStats, error) {
	var stats AdminConsoleStats
	err := consoleReadSnapshot(ctx, DB, func(main *gorm.DB) error {
		wallet, err := consoleWalletCoverage(main)
		if err != nil {
			return err
		}
		stats.Users.Total = wallet.UsersTotal
		stats.APIKeys.Total, stats.APIKeys.Enabled = wallet.KeysTotal, wallet.KeysEnabled
		walletEnd := min(wallet.CompleteBefore, wallet.AccountsAt, end)
		read := func(tx *gorm.DB) error {
			c, err := readConsoleCoverage(tx, start, walletEnd, consoleSliceSeconds)
			if err != nil {
				return err
			}
			c.WalletCompleteBefore = wallet.CompleteBefore
			c.AccountsAt = wallet.AccountsAt
			if wallet.CaptureInterrupted && c.Status != "missing" {
				c.Correcting = true
				c.Reason = "钱包统计采集中断，待核对"
				if c.End > 0 {
					c.Status = "partial"
				}
			}
			c.Correcting = c.Correcting || wallet.Correcting || wallet.ScanTo != ""
			if c.Status == "ready" && c.End < end {
				c.Status = "partial"
			}
			stats.Coverage = &c
			// Wallet and signup slices publish together. Keep the shared window
			// when log metrics are available, even if the wallet is further ahead.
			c.WalletStart, c.WalletEnd = c.Start, c.End
			if c.End == 0 {
				c.WalletStart, c.WalletEnd = completeConsoleBuckets(start, walletEnd, consoleSliceSeconds)
				if walletEnd <= start && c.Status == "pending" {
					c.Reason = "统计待更新"
				}
			}
			if c.WalletEnd == 0 {
				return nil
			}
			if err := main.Model(&consoleSignupSlice{}).Select("COALESCE(SUM(users),0)").Where("bucket_start>=? AND bucket_start<?", c.WalletStart, c.WalletEnd).Scan(&stats.Users.Today).Error; err != nil {
				return err
			}
			stats.Revenue, err = readConsoleWallet(main, c.WalletStart, c.WalletEnd)
			if err != nil || c.End == 0 {
				return err
			}
			if err := readConsoleUsage(tx, main, c.Start, c.End, &stats); err != nil {
				return err
			}
			return readConsoleAnalytics(tx, c.Start, c.End, &stats)
		}
		if DB == LOG_DB {
			return read(main)
		}
		return consoleReadSnapshot(ctx, LOG_DB, read)
	})
	return stats, err
}

func readConsoleUsage(tx, main *gorm.DB, start, end int64, stats *AdminConsoleStats) error {
	first := localDayStart(time.Unix(start, 0))
	if first < start {
		first = nextLocalDay(first)
	}
	last := localDayStart(time.Unix(end, 0))
	if last < first {
		first, last = end, end
	}
	// The legacy channel table owns verified full days. Before reconciliation
	// the matching console day serves the same fields, including late changes.
	const columns = `bucket_start,channel_id,success,failed,prompt_tokens,completion_tokens,cache_input,cache_read,
		quota,charged,refunded,base_usd,base_cny,floating_usd,incomplete`
	daily := `SELECT ` + columns + ` FROM console_usage_days WHERE bucket_start>=? AND bucket_start<?`
	if logRollupEnabled() {
		daily = `SELECT d.bucket_start,d.channel_id,COALESCE(r.request_count,d.success) AS success,d.failed,
			COALESCE(r.prompt_tokens,d.prompt_tokens) AS prompt_tokens,COALESCE(r.completion_tokens,d.completion_tokens) AS completion_tokens,
			d.cache_input,d.cache_read,COALESCE(r.quota,d.quota) AS quota,d.charged,d.refunded,d.base_usd,d.base_cny,d.floating_usd,d.incomplete
			FROM console_usage_days d LEFT JOIN console_days m ON m.bucket_start=d.bucket_start
			LEFT JOIN channel_usage_rollups r ON r.bucket_start=d.bucket_start AND r.channel_id=d.channel_id AND NOT m.dirty AND d.channel_id>0
			WHERE d.bucket_start>=? AND d.bucket_start<?`
	}
	var rows []consoleUsageSlice
	if err := tx.Raw(`SELECT channel_id,SUM(success) AS success,SUM(failed) AS failed,SUM(prompt_tokens) AS prompt_tokens,
		SUM(completion_tokens) AS completion_tokens,SUM(cache_input) AS cache_input,SUM(cache_read) AS cache_read,
		SUM(quota) AS quota,SUM(charged) AS charged,SUM(refunded) AS refunded,SUM(base_usd) AS base_usd,
		SUM(base_cny) AS base_cny,SUM(floating_usd) AS floating_usd,BOOL_OR(incomplete) AS incomplete FROM (`+daily+`
		UNION ALL SELECT `+columns+` FROM console_usage_slices WHERE (bucket_start>=? AND bucket_start<?) OR (bucket_start>=? AND bucket_start<?)
		) selected GROUP BY channel_id ORDER BY channel_id`, first, last, start, first, last, end).Scan(&rows).Error; err != nil {
		return err
	}
	var channels []Channel
	if err := main.Select("id", "status", "price_multiplier", "price_multiplier_mode").Find(&channels).Error; err != nil {
		return err
	}
	pricing := make(map[int]*Channel, len(channels))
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
	var charged, cacheInput, cacheRead int64
	var cost float64
	rate := operation_setting.USDExchangeRate
	for _, row := range rows {
		stats.Requests.Success += row.Success
		stats.Requests.Failed += row.Failed
		stats.Quota.Today += row.Quota
		stats.Tokens.Today += row.PromptTokens + row.CompletionTokens
		cacheInput += row.CacheInput
		cacheRead += row.CacheRead
		charged += row.Charged - row.Refunded
		if row.Success == 0 {
			continue
		}
		estimate := pricing[row.ChannelID].EstimateCostCNY(row.BaseUSD, row.BaseCNY+row.FloatingUSD*rate)
		if row.Incomplete || estimate == nil {
			stats.ProfitUnavailableReason = "渠道成本或计价信息不完整"
			continue
		}
		cost += *estimate
	}
	stats.Requests.Today = stats.Requests.Success + stats.Requests.Failed
	for _, period := range []*AdminConsolePeriodStats{&stats.Requests.AdminConsolePeriodStats, &stats.Quota, &stats.Tokens.AdminConsolePeriodStats} {
		period.Total, period.Month = period.Today, period.Today
	}
	if cacheInput > 0 {
		stats.Tokens.CacheHitRate = 100 * float64(cacheRead) / float64(cacheInput)
	}
	profit := float64(charged)/common.QuotaPerUnit*rate - cost
	if math.IsNaN(profit) || math.IsInf(profit, 0) || rate <= 0 {
		stats.ProfitUnavailableReason = "计价汇率或成本不可用"
	}
	if stats.ProfitUnavailableReason == "" {
		stats.EstimatedNetProfitCNY = &profit
	}
	return nil
}
