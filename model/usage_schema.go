package model

import (
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type usageProgress struct {
	ID          int `gorm:"primaryKey;autoIncrement:false"`
	FromAt      int64
	DetailFrom  int64
	UntilAt     int64
	Snapshot    string
	Revision    int64
	PublishedAt int64
}

func (usageProgress) TableName() string { return "usage_progress" }

// All resolutions share exactly the same dimensions. Only observed combinations exist.
type usageBucket struct {
	BucketStart      int64  `gorm:"primaryKey;autoIncrement:false;index:,composite:user_time,priority:2;index:,composite:channel_time,priority:2;index:,composite:token_time,priority:2;index:,composite:group_time,priority:2"`
	UserID           int    `gorm:"primaryKey;autoIncrement:false;index:,composite:user_time,priority:1"`
	TokenID          int    `gorm:"primaryKey;autoIncrement:false;index:,composite:token_time,priority:1"`
	ModelName        string `gorm:"primaryKey"`
	UseGroup         string `gorm:"primaryKey;index:,composite:group_time,priority:1"`
	ChannelID        int    `gorm:"primaryKey;autoIncrement:false;index:,composite:channel_time,priority:1"`
	NodeName         string `gorm:"primaryKey"`
	Count            int64
	Failed           int64
	PromptTokens     int64
	CompletionTokens int64
	Quota            int64
	Charged          int64
	Refunded         int64
	CacheInput       int64
	CacheRead        int64
	CacheWrite       int64
	CacheRequests    int64
	CacheHits        int64
	TTFTSum          float64 `gorm:"column:ttft_sum"`
	TTFTCount        int64   `gorm:"column:ttft_count"`
	ResponseSum      int64
	ResponseCount    int64
	CostQuota        *decimal.Decimal `gorm:"type:numeric;check:cost_quota >= 0"`
	Unpriced         int64
	CostBackfilled   bool `gorm:"not null;default:false"`
	ConsumeCount     int64
	RefundCount      int64
}

type usage5m usageBucket
type usage1h usageBucket
type usage1d usageBucket

func (usage5m) TableName() string { return "usage_5m" }
func (usage1h) TableName() string { return "usage_1h" }
func (usage1d) TableName() string { return "usage_1d" }

func logSchemaModels() []any {
	return []any{&Log{}, &usageProgress{}, &usage5m{}, &usage1h{}, &usage1d{}}
}

func CreateLogSchema(db *gorm.DB, activation time.Time) error {
	from := activation.Truncate(5 * time.Minute).Unix()
	if err := db.Migrator().CreateTable(logSchemaModels()...); err != nil {
		return err
	}
	return db.Create(&usageProgress{ID: 1, FromAt: from, DetailFrom: from, UntilAt: from}).Error
}

// usageRows chooses disjoint published ranges. The caller can filter dimensions
// outside the union. Zero bounds denote the beginning or end of coverage.
func usageRows(tx *gorm.DB, start, end, maxPeriod int64) *gorm.DB {
	var state usageProgress
	if err := tx.First(&state, 1).Error; err != nil {
		q := tx.Session(&gorm.Session{NewDB: true}).Table("usage_5m AS usage")
		q.AddError(err)
		return q
	}
	start = max(start, state.FromAt)
	if end == 0 || end > state.UntilAt {
		end = state.UntilAt
	}
	start, end = completeConsoleBuckets(start, end, consoleSliceSeconds)
	var parts []string
	var args []any
	appendRange := func(table string, from, to int64) {
		if from >= to {
			return
		}
		parts = append(parts, "SELECT * FROM "+table+" WHERE bucket_start >= ? AND bucket_start < ?")
		args = append(args, from, to)
	}
	addHours := func(from, to int64) {
		first, last := completeConsoleBuckets(from, to, 3600)
		if maxPeriod < 3600 || last == 0 {
			appendRange("usage_5m", from, to)
			return
		}
		appendRange("usage_5m", from, first)
		appendRange("usage_1h", first, last)
		appendRange("usage_5m", last, to)
	}
	first := localDayStart(time.Unix(start, 0))
	if first < start {
		first = nextLocalDay(first)
	}
	last := localDayStart(time.Unix(end, 0))
	if maxPeriod >= 86400 && last > first {
		addHours(start, first)
		appendRange("usage_1d", first, last)
		addHours(last, end)
	} else {
		addHours(start, end)
	}
	if len(parts) == 0 {
		return tx.Table("usage_5m AS usage").Where("FALSE")
	}
	return tx.Table("("+strings.Join(parts, " UNION ALL ")+") AS usage", args...)
}
