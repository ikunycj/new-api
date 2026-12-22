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

	IQTestSourceGroupDefault = "group_default"
)

// ChannelIQTestRun belongs to the requested model, including models other than the routing probe model.
type ChannelIQTestRun struct {
	ID             int64     `json:"id" gorm:"primaryKey;index:idx_channel_iq_latest,priority:4,sort:desc;index:idx_group_iq_latest,priority:4,sort:desc"`
	MonitorID      *int      `json:"-" gorm:"index:idx_group_iq_latest,priority:1"`
	PricingGroupID *int      `json:"-"`
	ChannelID      int       `json:"channel_id" gorm:"not null;index:idx_channel_iq_latest,priority:1"`
	TestModel      string    `json:"model" gorm:"not null;index:idx_channel_iq_latest,priority:2;index:idx_group_iq_latest,priority:2"`
	Engine         string    `json:"engine" gorm:"not null"`
	Source         string    `json:"source" gorm:"not null"`
	CompletedAt    int64     `json:"completed_at" gorm:"not null;index:idx_channel_iq_latest,priority:3,sort:desc;index:idx_group_iq_latest,priority:3,sort:desc"`
	DurationMs     *int64    `json:"duration_ms,omitempty"`
	Status         string    `json:"status" gorm:"not null"`
	ErrorMessage   string    `json:"error_message,omitempty" gorm:"type:text"`
	Analysis       JSONValue `json:"analysis,omitempty" gorm:"type:jsonb"`
	HTML           string    `json:"html,omitempty" gorm:"type:text"`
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

func SavePricingGroupIQTest(ctx context.Context, groupID int, run *ChannelIQTestRun) error {
	run.PricingGroupID = &groupID
	run.Source = IQTestSourceGroupDefault
	return DB.WithContext(ctx).Create(run).Error
}

// Only a saved group edit publishes an administrator's test. A more recent
// preview or a historical user test must never change the published result.
func pricingGroupDefaultIQTests(ctx context.Context) *gorm.DB {
	return DB.WithContext(ctx).Model(&ChannelIQTestRun{}).
		Joins("JOIN pricing_groups pg ON pg.default_iq_test_id = channel_iq_test_runs.id AND pg.id = channel_iq_test_runs.pricing_group_id").
		Where("pg.deleted_at IS NULL AND channel_iq_test_runs.source = ?", IQTestSourceGroupDefault)
}

func PublishedGroupIQTestSummaries(ctx context.Context, groups []string) (map[int]*ChannelIQTestSummary, error) {
	var runs []ChannelIQTestRun
	if err := pricingGroupDefaultIQTests(ctx).
		Select("channel_iq_test_runs.id, pricing_group_id, test_model, engine, completed_at, status, analysis").
		Where("pg.show_default_iq_test AND pg.id IN ?", groups).Find(&runs).Error; err != nil {
		return nil, err
	}
	summaries := make(map[int]*ChannelIQTestSummary, len(runs))
	for _, run := range runs {
		summaries[*run.PricingGroupID] = &ChannelIQTestSummary{
			ID: run.ID, TestModel: run.TestModel, Engine: run.Engine, CompletedAt: run.CompletedAt,
			Status: run.Status, Analysis: run.Analysis,
		}
	}
	return summaries, nil
}

func GetPricingGroupDefaultIQTest(ctx context.Context, groupID int, publishedOnly bool) (*ChannelIQTestRun, error) {
	query := pricingGroupDefaultIQTests(ctx).Where("pg.id = ?", groupID)
	if publishedOnly {
		query = query.Where("pg.show_default_iq_test")
	}
	var run ChannelIQTestRun
	if err := query.Take(&run).Error; err != nil {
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
