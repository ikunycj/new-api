package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SystemInstanceStatusOnline = "online"
	SystemInstanceStatusStale  = "stale"

	SystemInstanceStaleAfterSeconds int64 = 90
)

type SystemInstanceLimits struct {
	UploadMbps   *float64 `json:"upload_mbps" gorm:"column:upload_mbps"`
	DownloadMbps *float64 `json:"download_mbps" gorm:"column:download_mbps"`
	TrafficGB    *float64 `json:"traffic_gb" gorm:"column:traffic_gb"`
}

type SystemInstance struct {
	NodeName   string               `json:"node_name" gorm:"type:varchar(128);primaryKey"`
	Limits     SystemInstanceLimits `json:"limits" gorm:"embedded"`
	Info       string               `json:"info" gorm:"type:text"`
	StartedAt  int64                `json:"started_at" gorm:"bigint;index"`
	LastSeenAt int64                `json:"last_seen_at" gorm:"bigint;index"`
	CreatedAt  int64                `json:"created_at" gorm:"bigint;index"`
	UpdatedAt  int64                `json:"updated_at" gorm:"bigint;index"`
}

type SystemInstanceResponse struct {
	NodeName          string               `json:"node_name"`
	Limits            SystemInstanceLimits `json:"limits"`
	Status            string               `json:"status"`
	StaleAfterSeconds int64                `json:"stale_after_seconds"`
	StartedAt         int64                `json:"started_at"`
	LastSeenAt        int64                `json:"last_seen_at"`
	Info              any                  `json:"info"`
}

func (instance *SystemInstance) BeforeCreate(_ *gorm.DB) error {
	now := common.GetTimestamp()
	if instance.CreatedAt == 0 {
		instance.CreatedAt = now
	}
	if instance.UpdatedAt == 0 {
		instance.UpdatedAt = now
	}
	return nil
}

func UpsertSystemInstance(ctx context.Context, nodeName string, info any, startedAt int64, lastSeenAt int64) (SystemInstanceLimits, error) {
	infoText, err := marshalSystemInstanceInfo(info)
	if err != nil {
		return SystemInstanceLimits{}, err
	}
	if lastSeenAt == 0 {
		lastSeenAt = common.GetTimestamp()
	}
	instance := &SystemInstance{
		NodeName:   nodeName,
		Info:       infoText,
		StartedAt:  startedAt,
		LastSeenAt: lastSeenAt,
		UpdatedAt:  lastSeenAt,
	}
	// Read the admin-configured limits back with the heartbeat, never overwrite them.
	err = DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "node_name"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"info",
			"started_at",
			"last_seen_at",
			"updated_at",
		}),
	}, clause.Returning{Columns: []clause.Column{{Name: "upload_mbps"}, {Name: "download_mbps"}}}).Create(instance).Error
	return instance.Limits, err
}

func ListSystemInstances() ([]*SystemInstance, error) {
	var instances []*SystemInstance
	err := DB.Order("last_seen_at desc").Find(&instances).Error
	return instances, err
}

func UpdateSystemInstanceLimits(nodeName string, limits SystemInstanceLimits) (bool, error) {
	result := DB.Model(&SystemInstance{}).Where("node_name = ?", nodeName).
		Select("upload_mbps", "download_mbps", "traffic_gb").
		UpdateColumns(SystemInstance{Limits: limits})
	return result.RowsAffected > 0, result.Error
}

func DeleteStaleSystemInstances(now int64) (int64, error) {
	result := DB.Where("last_seen_at < ?", now-SystemInstanceStaleAfterSeconds).Delete(&SystemInstance{})
	return result.RowsAffected, result.Error
}

func DeleteStaleSystemInstance(nodeName string, now int64) (bool, error) {
	result := DB.Where("node_name = ? AND last_seen_at < ?", nodeName, now-SystemInstanceStaleAfterSeconds).Delete(&SystemInstance{})
	return result.RowsAffected > 0, result.Error
}

func (instance *SystemInstance) ToResponse(now int64) SystemInstanceResponse {
	status := SystemInstanceStatusOnline
	if now-instance.LastSeenAt > SystemInstanceStaleAfterSeconds {
		status = SystemInstanceStatusStale
	}
	return SystemInstanceResponse{
		NodeName:          instance.NodeName,
		Limits:            instance.Limits,
		Status:            status,
		StaleAfterSeconds: SystemInstanceStaleAfterSeconds,
		StartedAt:         instance.StartedAt,
		LastSeenAt:        instance.LastSeenAt,
		Info:              decodeSystemInstanceInfo(instance.Info),
	}
}

func marshalSystemInstanceInfo(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	data, err := common.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func decodeSystemInstanceInfo(data string) any {
	if data == "" {
		return nil
	}
	var value any
	if err := common.UnmarshalJsonStr(data, &value); err != nil {
		return data
	}
	return value
}
