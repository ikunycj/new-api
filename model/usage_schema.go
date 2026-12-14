package model

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type usageProgress struct {
	ID          int `gorm:"primaryKey;autoIncrement:false"`
	FromAt      int64
	UntilAt     int64
	Snapshot    string
	Revision    int64
	PublishedAt int64
}

func (usageProgress) TableName() string { return "usage_progress" }

type usageChannel struct {
	BucketStart      int64 `gorm:"primaryKey;autoIncrement:false"`
	ChannelID        int   `gorm:"primaryKey;autoIncrement:false"`
	Success          int64
	Failed           int64
	PromptTokens     int64
	CompletionTokens int64
	CacheInput       int64
	CacheRead        int64
	CacheWrite       int64
	Quota            int64
	Charged          int64
	Refunded         int64
	BaseUSD          decimal.Decimal `gorm:"type:numeric"`
	BaseCNY          decimal.Decimal `gorm:"type:numeric"`
	Unpriced         int64
	TTFTSum          float64 `gorm:"column:ttft_sum"`
	TTFTCount        int64   `gorm:"column:ttft_count"`
}

func (usageChannel) TableName() string { return "usage_channel_15m" }

type usageChannelDay usageChannel

func (usageChannelDay) TableName() string { return "usage_channel_day" }

type usageChannelTotal struct {
	ChannelID int `gorm:"primaryKey;autoIncrement:false"`
	Tokens    int64
	BaseUSD   decimal.Decimal `gorm:"type:numeric"`
	BaseCNY   decimal.Decimal `gorm:"type:numeric"`
	Unpriced  int64
}

func (usageChannelTotal) TableName() string { return "usage_channel_total" }

type usageFlow struct {
	Bucket           int64  `gorm:"primaryKey;autoIncrement:false;index:idx_usage_user_time,priority:2"`
	UserID           int    `gorm:"primaryKey;autoIncrement:false;index:idx_usage_user_time,priority:1"`
	TokenID          int    `gorm:"primaryKey;autoIncrement:false;index:idx_usage_flow_token"`
	ModelName        string `gorm:"primaryKey"`
	UseGroup         string `gorm:"primaryKey"`
	ChannelID        int    `gorm:"primaryKey;autoIncrement:false"`
	NodeName         string `gorm:"primaryKey"`
	Count            int64
	PromptTokens     int64
	CompletionTokens int64
	Quota            int64
}

func (usageFlow) TableName() string { return "usage_flow_15m" }

type usageUserDay struct {
	Day       int64 `gorm:"primaryKey;autoIncrement:false"`
	UserID    int   `gorm:"primaryKey;autoIncrement:false;index"`
	Count     int64
	TokenUsed int64
	Quota     int64
}

func (usageUserDay) TableName() string { return "usage_user_day" }

type usageModelDay struct {
	Day       int64  `gorm:"primaryKey;autoIncrement:false"`
	ModelName string `gorm:"primaryKey"`
	Count     int64
	TokenUsed int64
	Quota     int64
}

func (usageModelDay) TableName() string { return "usage_model_day" }

type usageCacheMinute struct {
	Minute       int64  `gorm:"primaryKey;autoIncrement:false"`
	ChannelID    int    `gorm:"primaryKey;autoIncrement:false"`
	PricingGroup string `gorm:"primaryKey"`
	Requests     int64
	Hits         int64
	InputTokens  int64
	ReadTokens   int64
	WriteTokens  int64
}

func (usageCacheMinute) TableName() string { return "usage_cache_minute" }

type usageFrequency struct {
	Bucket    int64  `gorm:"primaryKey;autoIncrement:false"`
	Metric    string `gorm:"primaryKey"`
	Value     int64  `gorm:"primaryKey;autoIncrement:false"`
	Frequency int64
}

func (usageFrequency) TableName() string { return "usage_frequency_15m" }

// CreateLogSchema installs a new event store and starts publication at the
// beginning of the activation quarter-hour.
func CreateLogSchema(db *gorm.DB, activation time.Time) error {
	from := activation.Truncate(15 * time.Minute).Unix()
	if err := db.Migrator().CreateTable(
		&Log{}, &UsageEvent{}, &usageProgress{},
		&usageChannel{}, &usageChannelDay{}, &usageChannelTotal{},
		&usageFlow{}, &usageUserDay{}, &usageModelDay{},
		&usageCacheMinute{}, &usageFrequency{},
	); err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX idx_usage_span ON usage_events USING gist (int8range(started_at,occurred_at,'[)')) WHERE started_at IS NOT NULL`).Error; err != nil {
		return err
	}
	return db.Create(&usageProgress{ID: 1, FromAt: from, UntilAt: from}).Error
}
