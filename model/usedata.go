package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// QuotaData 柱状图数据
type QuotaData struct {
	Id              int    `json:"id"`
	UserID          int    `json:"user_id"`
	Username        string `json:"username"`
	ModelName       string `json:"model_name"`
	CreatedAt       int64  `json:"created_at"`
	UseGroup        string `json:"use_group"`
	TokenID         int    `json:"token_id"`
	ChannelID       int    `json:"channel_id"`
	ChannelName     string `json:"channel_name,omitempty" gorm:"-"`
	NodeName        string `json:"node_name"`
	TokenUsed       int    `json:"token_used"`
	Count           int    `json:"count"`
	Quota           int    `json:"quota"`
	Failed          int64  `json:"failed,omitempty"`
	InputTokens     int64  `json:"input_tokens,omitempty"`
	OutputTokens    int64  `json:"output_tokens,omitempty"`
	CacheReadTokens *int64 `json:"cache_read_tokens,omitempty"`
}

type UserQuotaSummary struct {
	TotalRequests int64 `json:"total_requests"`
	TotalTokens   int64 `json:"total_tokens"`
}

func usageUserIDs(main *gorm.DB, username string) ([]int, error) {
	var ids []int
	err := main.Model(&User{}).Where("username=?", username).Pluck("id", &ids).Error
	return ids, err
}

func usageUserNames(main *gorm.DB, ids []int) (map[int]string, error) {
	names := map[int]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var users []User
	if err := main.Select("id,username").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, u := range users {
		names[u.Id] = u.Username
	}
	return names, nil
}

func hourlyUsage(tx *gorm.DB, start, end int64, dims string, ids []int, includeBreakdown bool) ([]*QuotaData, error) {
	rows := make([]*QuotaData, 0)
	if start >= end {
		return rows, nil
	}
	q := usageRows(tx, start, end, 3600)
	fields := dims + ",bucket_start-bucket_start%3600 AS created_at,SUM(count) AS count,SUM(quota) AS quota,SUM(prompt_tokens+completion_tokens) AS token_used"
	if includeBreakdown {
		q = q.Where("consume_count > 0 OR failed > 0")
		fields += ",SUM(failed) AS failed,SUM(prompt_tokens) AS input_tokens,SUM(completion_tokens) AS output_tokens," +
			"SUM(cache_read) FILTER (WHERE cache_requests > 0) AS cache_read_tokens"
	} else {
		q = q.Where("consume_count > 0")
	}
	if ids != nil {
		q = q.Where("user_id IN ?", ids)
	}
	err := q.Select(fields).Group(dims + ",created_at").Order("created_at").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	var users []int
	for _, row := range rows {
		if row.UserID > 0 {
			users = append(users, row.UserID)
		}
	}
	names, err := usageUserNames(mainForUsageRead(tx), users)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		row.Username = names[row.UserID]
	}
	return rows, nil
}

type BalanceUsage struct {
	WalletQuota   int64    `json:"wallet_quota"`
	OfficialQuota *float64 `json:"official_quota,omitempty"`
}

// GetUserQuotaUsage keeps the optional wallet comparison and hourly chart on
// the same publication, including transactions that committed late.
func GetUserQuotaUsage(ctx context.Context, userID int, startTime, endTime int64, includeBalance bool) ([]*QuotaData, *BalanceUsage, error) {
	start, end := completeConsoleBuckets(startTime, endTime+1, consoleSliceSeconds)
	if !includeBalance {
		rows, err := hourlyUsage(LOG_DB.WithContext(ctx), start, end, "user_id,model_name", []int{userID}, false)
		return rows, nil, err
	}
	var rows []*QuotaData
	var balance *BalanceUsage
	err := consoleReadSnapshot(ctx, LOG_DB, func(tx *gorm.DB) error {
		var state usageProgress
		if err := tx.First(&state, 1).Error; err != nil {
			return err
		}
		coversStart := start >= state.FromAt && start >= state.DetailFrom
		start, end = max(start, state.FromAt), min(end, state.UntilAt)
		if start >= end {
			rows = []*QuotaData{}
			return nil
		}
		var err error
		rows, err = hourlyUsage(tx, start, end, "user_id,model_name", []int{userID}, true)
		if err != nil || !coversStart {
			return err
		}
		balance, err = readBalanceUsage(tx, userID, start, end, state)
		return err
	})
	return rows, balance, err
}

func readBalanceUsage(tx *gorm.DB, userID int, start, end int64, state usageProgress) (*BalanceUsage, error) {
	// Match the published snapshot even if an earlier transaction committed late.
	events := tx.Model(&Log{}).
		Where("user_id=? AND created_at>=? AND created_at<? AND type IN ?", userID, start, end, []int{LogTypeConsume, LogTypeRefund}).
		Where("txid_visible_in_snapshot(ingest_xid, ?::txid_snapshot)", state.Snapshot).
		Select(`task_id, type=? AS consumed, origin=? AND quota>0 AS paid,
			quota, group_ratio,
			COALESCE(NULLIF(other,'')::json->>'billing_source','') AS source,
			NULLIF(other,'')::json AS info`, LogTypeConsume, UsageCustomer)

	// Only net a refund against the same task. No task ID or a charge from
	// another day leaves the wallet movement known but its comparison unknown.
	var groups []struct {
		TaskID, Source                       string
		Paid, Unpriced                       bool
		Requests, Refunds, Charged, Refunded int64
		ReferenceQuota                       decimal.Decimal
	}
	err := tx.Table("(?) AS actions", events).
		Select(`task_id, source, paid, COUNT(*) FILTER (WHERE consumed) AS requests,
			COUNT(*) FILTER (WHERE NOT consumed) AS refunds,
			SUM(CASE WHEN consumed THEN quota ELSE 0 END) AS charged,
			SUM(CASE WHEN consumed THEN 0 ELSE quota END) AS refunded,
			SUM(CASE WHEN consumed AND group_ratio>0 THEN quota::numeric / group_ratio ELSE 0 END) AS reference_quota,
			bool_or(consumed AND (COALESCE(group_ratio,0)<=0
				OR COALESCE(info->>'violation_fee','')='true'
				OR info->'admin_info'->'quota_saturation' IS NOT NULL))
			OR (task_id<>'' AND MIN(group_ratio) FILTER (WHERE consumed)
				<> MAX(group_ratio) FILTER (WHERE consumed)) AS unpriced`).
		Group("task_id,source,paid").Scan(&groups).Error
	if err != nil {
		return nil, err
	}

	var balance BalanceUsage
	var requests, refunds int64
	var official decimal.Decimal
	priced := true
	for _, group := range groups {
		requests += group.Requests
		refunds += group.Refunds
		if !group.Paid || group.Source == "subscription" {
			continue
		}
		// An empty source denotes wallet billing for synchronous calls.
		// Older async logs did not distinguish subscriptions from wallets.
		if group.Source != "wallet" && (group.Source != "" || group.TaskID != "") {
			return nil, nil
		}
		net := group.Charged - group.Refunded
		balance.WalletQuota += net
		if group.Unpriced || net < 0 || (group.Refunded > 0 && group.TaskID == "") {
			priced = false
		} else if group.Refunded == 0 {
			official = official.Add(group.ReferenceQuota)
		} else if net > 0 {
			// The task's original multiplier applies to its partial refund.
			official = official.Add(group.ReferenceQuota.Mul(decimal.NewFromInt(net)).DivRound(decimal.NewFromInt(group.Charged), 18))
		}
	}
	// Supplementary charges and fees count as financial events, not requests.
	var published struct{ Consumes, Refunds int64 }
	err = usageRows(tx, start, end, 86400).
		Select("COALESCE(SUM(consume_count),0) AS consumes, COALESCE(SUM(refund_count),0) AS refunds").
		Where("user_id=?", userID).Scan(&published).Error
	if err != nil || published.Consumes != requests || published.Refunds != refunds {
		return nil, err
	}
	if !priced || balance.WalletQuota <= 0 {
		return &balance, nil
	}
	var gaps int64
	if err := mainForUsageRead(tx).Model(&UsageIncident{}).Where("resolved_at=0 AND start_at<? AND end_at>?", end, start).Count(&gaps).Error; err != nil {
		return nil, err
	}
	if gaps == 0 {
		quota := official.InexactFloat64()
		balance.OfficialQuota = &quota
	}
	return &balance, nil
}

func GetUserQuotaSummary(userId int) (summary UserQuotaSummary, err error) {
	err = usageRows(LOG_DB, 0, 0, 86400).
		Select("COALESCE(SUM(count), 0) AS total_requests, COALESCE(SUM(prompt_tokens+completion_tokens), 0) AS total_tokens").
		Where("user_id = ?", userId).
		Scan(&summary).Error
	return summary, err
}

func GetQuotaDataGroupByUser(startTime, endTime int64) ([]*QuotaData, error) {
	return GetConsoleQuotaDates(context.Background(), startTime, endTime, true, "", 0)
}

func GetAllQuotaDates(startTime, endTime int64, username string) ([]*QuotaData, error) {
	return GetConsoleQuotaDates(context.Background(), startTime, endTime, false, username, 0)
}

func fillQuotaDataChannelNames(rows []*QuotaData) error {
	channelIDSet := make(map[int]struct{})
	channelIDs := make([]int, 0)
	for _, row := range rows {
		if row.ChannelID <= 0 {
			continue
		}
		if _, ok := channelIDSet[row.ChannelID]; ok {
			continue
		}
		channelIDSet[row.ChannelID] = struct{}{}
		channelIDs = append(channelIDs, row.ChannelID)
	}
	if len(channelIDs) == 0 {
		return nil
	}

	channelNameByID := make(map[int]string, len(channelIDs))
	if common.MemoryCacheEnabled {
		for _, channelID := range channelIDs {
			if channel, err := CacheGetChannel(channelID); err == nil {
				channelNameByID[channelID] = channel.Name
			}
		}
	} else {
		var channels []struct {
			Id   int    `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if err := DB.Table("channels").Select("id, name").Where("id IN ?", channelIDs).Find(&channels).Error; err != nil {
			return err
		}
		for _, channel := range channels {
			channelNameByID[channel.Id] = channel.Name
		}
	}
	for _, row := range rows {
		row.ChannelName = formatChannelDisplayName(row.ChannelID, channelNameByID[row.ChannelID])
	}
	return nil
}
