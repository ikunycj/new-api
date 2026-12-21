package model

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

const (
	IQTestSucceeded    = "success"
	IQTestFailed       = "error"
	IQTestInconclusive = "inconclusive"
)

// ChannelIQTestRun belongs to the requested model, including models other than the routing probe model.
type ChannelIQTestRun struct {
	ID           int64     `json:"id" gorm:"primaryKey;index:idx_channel_iq_latest,priority:4,sort:desc;index:idx_group_iq_latest,priority:4,sort:desc"`
	MonitorID    *int      `json:"-" gorm:"index:idx_group_iq_latest,priority:1"`
	ChannelID    int       `json:"channel_id" gorm:"not null;index:idx_channel_iq_latest,priority:1"`
	TestModel    string    `json:"model" gorm:"not null;index:idx_channel_iq_latest,priority:2;index:idx_group_iq_latest,priority:2"`
	Engine       string    `json:"engine" gorm:"not null"`
	Source       string    `json:"source" gorm:"not null"`
	CompletedAt  int64     `json:"completed_at" gorm:"not null;index:idx_channel_iq_latest,priority:3,sort:desc;index:idx_group_iq_latest,priority:3,sort:desc"`
	DurationMs   *int64    `json:"duration_ms,omitempty"`
	Status       string    `json:"status" gorm:"not null"`
	ErrorMessage string    `json:"error_message,omitempty" gorm:"type:text"`
	Analysis     JSONValue `json:"analysis,omitempty" gorm:"type:jsonb"`
	HTML         string    `json:"html,omitempty" gorm:"type:text"`
}

type ChannelIQTestSummary struct {
	ID           int64     `json:"id"`
	Engine       string    `json:"engine"`
	TestModel    string    `json:"model"`
	CompletedAt  int64     `json:"completed_at"`
	Status       string    `json:"status"`
	Analysis     JSONValue `json:"analysis,omitempty"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

func SaveGroupStatusChannelIQTestRun(ctx context.Context, monitorID int, run *ChannelIQTestRun) error {
	run.MonitorID = &monitorID
	run.Source = "group_status"
	return DB.WithContext(ctx).Create(run).Error
}

func LatestGroupStatusChannelIQTestRun(ctx context.Context, monitorID int, includeHTML bool) (*ChannelIQTestRun, error) {
	var run ChannelIQTestRun
	query := DB.WithContext(ctx).Model(&ChannelIQTestRun{}).
		Where("channel_iq_test_runs.monitor_id = ? AND channel_iq_test_runs.source = ?", monitorID, "group_status").
		Where("channel_iq_test_runs.engine IN ? AND channel_iq_test_runs.status IN ?", []string{"pelican", "fingerprint"}, []string{IQTestSucceeded, IQTestFailed, IQTestInconclusive}).
		Order("channel_iq_test_runs.completed_at DESC, channel_iq_test_runs.id DESC")
	if !includeHTML {
		query = query.Select("channel_iq_test_runs.id, channel_iq_test_runs.test_model, channel_iq_test_runs.engine, channel_iq_test_runs.completed_at, channel_iq_test_runs.status, channel_iq_test_runs.analysis")
	}
	if err := query.First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func LatestChannelIQTestRuns(ctx context.Context, channelID int, models []string) ([]ChannelIQTestRun, error) {
	var runs []ChannelIQTestRun
	err := DB.WithContext(ctx).Select("DISTINCT ON (test_model) *").
		Where("channel_id = ? AND test_model IN ?", channelID, models).
		Order("test_model, completed_at DESC, id DESC").Find(&runs).Error
	return runs, err
}

func ListChannelIQTestRuns(ctx context.Context, channelID int, testModel string, offset, limit int) ([]ChannelIQTestRun, int64, error) {
	query := DB.WithContext(ctx).Model(&ChannelIQTestRun{}).Where("channel_id = ? AND test_model = ?", channelID, testModel)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var runs []ChannelIQTestRun
	err := query.Order("completed_at DESC, id DESC").Offset(offset).Limit(limit).Find(&runs).Error
	return runs, total, err
}
