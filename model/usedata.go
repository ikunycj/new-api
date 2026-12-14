package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// QuotaData 柱状图数据
type QuotaData struct {
	Id          int    `json:"id"`
	UserID      int    `json:"user_id"`
	Username    string `json:"username"`
	ModelName   string `json:"model_name"`
	CreatedAt   int64  `json:"created_at"`
	UseGroup    string `json:"use_group"`
	TokenID     int    `json:"token_id"`
	ChannelID   int    `json:"channel_id"`
	ChannelName string `json:"channel_name,omitempty" gorm:"-"`
	NodeName    string `json:"node_name"`
	TokenUsed   int    `json:"token_used"`
	Count       int    `json:"count"`
	Quota       int    `json:"quota"`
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

func hourlyUsage(tx *gorm.DB, start, end int64, dims string, ids []int) ([]*QuotaData, error) {
	rows := make([]*QuotaData, 0)
	q := tx.Model(&usageFlow{}).Where("bucket>=? AND bucket<?", start, end)
	if ids != nil {
		q = q.Where("user_id IN ?", ids)
	}
	err := q.Select(dims + ",bucket-bucket%3600 AS created_at,SUM(count) AS count,SUM(quota) AS quota,SUM(prompt_tokens+completion_tokens) AS token_used").Group(dims + ",created_at").Order("created_at").Scan(&rows).Error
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

func GetQuotaDataByUserId(userId int, startTime, endTime int64) ([]*QuotaData, error) {
	start, end := completeConsoleBuckets(startTime, endTime+1, consoleSliceSeconds)
	return hourlyUsage(LOG_DB, start, end, "user_id,model_name", []int{userId})
}

func GetUserQuotaSummary(userId int) (summary UserQuotaSummary, err error) {
	err = LOG_DB.Model(&usageUserDay{}).
		Select("COALESCE(SUM(count), 0) AS total_requests, COALESCE(SUM(token_used), 0) AS total_tokens").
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
