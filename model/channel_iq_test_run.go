package model

import "context"

const (
	IQTestSucceeded    = "success"
	IQTestFailed       = "error"
	IQTestInconclusive = "inconclusive"
)

// ChannelIQTestRun belongs to the requested model, including models other than the routing probe model.
type ChannelIQTestRun struct {
	ID           int64     `json:"id" gorm:"primaryKey;index:idx_channel_iq_latest,priority:4,sort:desc"`
	ChannelID    int       `json:"channel_id" gorm:"not null;index:idx_channel_iq_latest,priority:1"`
	TestModel    string    `json:"model" gorm:"not null;index:idx_channel_iq_latest,priority:2"`
	Engine       string    `json:"engine" gorm:"not null"`
	Source       string    `json:"source" gorm:"not null"`
	CompletedAt  int64     `json:"completed_at" gorm:"not null;index:idx_channel_iq_latest,priority:3,sort:desc"`
	DurationMs   *int64    `json:"duration_ms,omitempty"`
	Status       string    `json:"status" gorm:"not null"`
	ErrorMessage string    `json:"error_message,omitempty" gorm:"type:text"`
	Analysis     JSONValue `json:"analysis,omitempty" gorm:"type:jsonb"`
	HTML         string    `json:"html,omitempty" gorm:"type:text"`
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
