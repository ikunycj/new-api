package model

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type consoleMember struct {
	Daily    bool   `gorm:"primaryKey"`
	Bucket   int64  `gorm:"primaryKey;autoIncrement:false"`
	Kind     string `gorm:"primaryKey"`
	MemberID int    `gorm:"primaryKey;autoIncrement:false"`
}

type consoleFrequency struct {
	Bucket    int64  `gorm:"primaryKey;autoIncrement:false"`
	Metric    string `gorm:"primaryKey"`
	Value     int64  `gorm:"primaryKey;autoIncrement:false"`
	Frequency int64
}

type consoleMinute struct {
	Bucket   int64 `gorm:"primaryKey;autoIncrement:false"`
	Minute   int64 `gorm:"primaryKey;autoIncrement:false"`
	Requests int64
	Tokens   int64
}

type consoleSecond struct {
	Bucket int64 `gorm:"primaryKey;autoIncrement:false"`
	Second int64 `gorm:"primaryKey;autoIncrement:false"`
	Delta  int64
}

type consoleDistribution struct {
	Bucket int64 `gorm:"primaryKey;autoIncrement:false"`
	Carry  int64
	Dirty  bool
}

type consoleModelHour struct {
	Bucket    int64  `gorm:"primaryKey;autoIncrement:false"`
	ModelName string `gorm:"primaryKey"`
	UseGroup  string `gorm:"primaryKey"`
	ChannelID int    `gorm:"primaryKey;autoIncrement:false"`
	Count     int64
	Quota     int64
	TokenUsed int64
}

type consoleUserHour struct {
	Bucket    int64  `gorm:"primaryKey;autoIncrement:false"`
	Username  string `gorm:"primaryKey"`
	Count     int64
	Quota     int64
	TokenUsed int64
}

type consoleCacheMinute struct {
	Dimension             LogCacheTrendDimension `gorm:"primaryKey"`
	Bucket                int64                  `gorm:"primaryKey;autoIncrement:false"`
	Name                  string                 `gorm:"primaryKey"`
	ChannelID             int                    `gorm:"primaryKey;autoIncrement:false"`
	CacheInputTokens      int64
	CacheReadTokens       int64
	CacheWriteTokens      int64
	CacheHitRequests      int64
	CacheEligibleRequests int64
}

func consoleAnalyticsTables() []any {
	return []any{&consoleMember{}, &consoleFrequency{}, &consoleMinute{}, &consoleSecond{},
		&consoleDistribution{}, &consoleModelHour{}, &consoleUserHour{}, &consoleCacheMinute{}}
}

func migrateConsoleAnalytics(db *gorm.DB) error {
	if err := db.AutoMigrate(consoleAnalyticsTables()...); err != nil {
		return err
	}
	for _, model := range consoleAnalyticsTables() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return err
		}
		if err := db.Table(stmt.Table + "_pending").AutoMigrate(model); err != nil {
			return err
		}
	}
	return db.Exec(`CREATE INDEX IF NOT EXISTS idx_console_dirty_distributions ON console_distributions (bucket) WHERE dirty`).Error
}

func deleteConsoleAnalyticsBefore(tx *gorm.DB, cutoff int64) error {
	for _, model := range consoleAnalyticsTables() {
		stmt := &gorm.Statement{DB: tx}
		if err := stmt.Parse(model); err != nil {
			return err
		}
		for _, table := range []string{stmt.Table, stmt.Table + "_pending"} {
			if err := tx.Table(table).Where("bucket < ?", cutoff).Delete(model).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// The projections have three types of fields: primary-key dimensions,
// additive counters, and the dirty marker. Use the same merge rule for
// page-to-stage and stage-to-published writes.
func consoleAnalyticsConflict(stmt *gorm.Statement, table string) clause.OnConflict {
	var conflict clause.OnConflict
	for _, field := range stmt.Schema.Fields {
		name := field.DBName
		if field.PrimaryKey {
			conflict.Columns = append(conflict.Columns, clause.Column{Name: name})
			continue
		}
		value := gorm.Expr(table + "." + name + " + EXCLUDED." + name)
		if name == "dirty" {
			value = gorm.Expr("TRUE")
		}
		conflict.DoUpdates = append(conflict.DoUpdates, clause.Assignment{Column: clause.Column{Name: name}, Value: value})
	}
	conflict.DoNothing = len(conflict.DoUpdates) == 0
	return conflict
}

func publishConsoleAnalytics(tx *gorm.DB) error {
	for _, model := range consoleAnalyticsTables() {
		stmt := &gorm.Statement{DB: tx}
		if err := stmt.Parse(model); err != nil {
			return err
		}
		columns := strings.Join(stmt.Schema.DBNames, ", ")
		conflict := consoleAnalyticsConflict(stmt, stmt.Table)
		conflict.Build(stmt)
		query := "WITH staged AS (DELETE FROM " + stmt.Table + "_pending RETURNING " + columns + ") " +
			"INSERT INTO " + stmt.Table + " (" + columns + ") SELECT " + columns + " FROM staged WHERE TRUE ON CONFLICT " + stmt.SQL.String()
		if err := tx.Exec(query).Error; err != nil {
			return err
		}
	}
	return nil
}

// Each page contributes at most one row per key. Counters are additive across
// pages, while set membership is idempotent and dirty flags stay set until publish.
func mergeConsoleRows[K comparable, V any](tx *gorm.DB, rows map[K]*V) error {
	if len(rows) == 0 {
		return nil
	}
	stmt := &gorm.Statement{DB: tx}
	if err := stmt.Parse(new(V)); err != nil {
		return err
	}
	table := stmt.Table
	if staged, _ := tx.Get("consoleStage"); staged == true {
		table += "_pending"
	}
	return tx.Session(&gorm.Session{NewDB: true}).Table(table).Clauses(consoleAnalyticsConflict(stmt, table)).CreateInBatches(slices.Collect(maps.Values(rows)), 1000).Error
}

func appendConsoleAnalytics(tx *gorm.DB, logs []Log, start int64) error {
	members := make(map[consoleMember]*consoleMember)
	responses := make(map[[2]int64]*consoleFrequency)
	minutes := make(map[int64]*consoleMinute)
	seconds := make(map[int64]*consoleSecond)
	dirty := make(map[int64]*consoleDistribution)
	carryChanges := make(map[int64]int64)
	models := make(map[consoleModelHour]*consoleModelHour)
	users := make(map[consoleUserHour]*consoleUserHour)
	caches := make(map[consoleCacheMinute]*consoleCacheMinute)

	for i := range logs {
		log := &logs[i]
		if log.Type != LogTypeConsume || log.CreatedAt < start {
			continue
		}
		at := log.CreatedAt
		bucket := at - at%consoleSliceSeconds
		day := localDayStart(time.Unix(at, 0))
		for _, member := range []consoleMember{{Kind: "user", MemberID: log.UserId}, {Kind: "token", MemberID: log.TokenId}} {
			if member.MemberID == 0 {
				continue
			}
			member.Bucket = bucket
			sliceMember := member
			members[sliceMember] = &sliceMember
			member.Bucket, member.Daily = day, true
			members[member] = &member
		}
		if dirty[bucket] == nil {
			dirty[bucket] = &consoleDistribution{Bucket: bucket, Dirty: true}
		}
		minute := at - at%60
		if minutes[minute] == nil {
			minutes[minute] = &consoleMinute{Bucket: bucket, Minute: minute}
		}
		tokens := int64(log.PromptTokens) + int64(log.CompletionTokens)
		minutes[minute].Requests++
		minutes[minute].Tokens += tokens

		if log.UseTime > 0 {
			elapsed := int64(log.UseTime)
			key := [2]int64{bucket, elapsed}
			if responses[key] == nil {
				responses[key] = &consoleFrequency{Bucket: bucket, Metric: "response", Value: elapsed}
			}
			responses[key].Frequency++
			// Endpoints are local to their slices. Every subsequent slice
			// beginning strictly before completion receives one extra active
			// request at its boundary. Coalesce overlapping spans per page.
			begin := max(start, at-elapsed)
			if begin < at {
				first := begin - begin%consoleSliceSeconds
				if dirty[first] == nil {
					dirty[first] = &consoleDistribution{Bucket: first, Dirty: true}
				}
				if seconds[begin] == nil {
					seconds[begin] = &consoleSecond{Bucket: first, Second: begin}
				}
				seconds[begin].Delta++
				if at != bucket {
					if seconds[at] == nil {
						seconds[at] = &consoleSecond{Bucket: bucket, Second: at}
					}
					seconds[at].Delta--
				}
				if first+consoleSliceSeconds < at {
					last := (at - 1) / consoleSliceSeconds * consoleSliceSeconds
					carryChanges[first+consoleSliceSeconds]++
					carryChanges[last+consoleSliceSeconds]--
				}
			}
		}

		hour := at - at%3600
		model := consoleModelHour{Bucket: hour, ModelName: log.ModelName, UseGroup: log.Group, ChannelID: log.ChannelId}
		if models[model] == nil {
			row := model
			models[model] = &row
		}
		models[model].Count++
		models[model].TokenUsed += tokens
		models[model].Quota += int64(log.Quota)
		user := consoleUserHour{Bucket: hour, Username: log.Username}
		if users[user] == nil {
			row := user
			users[user] = &row
		}
		users[user].Count++
		users[user].TokenUsed += tokens
		users[user].Quota += int64(log.Quota)

		if log.CacheStatsAvailable {
			for _, key := range []consoleCacheMinute{
				{Bucket: minute, Dimension: LogCacheTrendDimensionGroup, Name: log.Group},
				{Bucket: minute, Dimension: LogCacheTrendDimensionChannel, ChannelID: log.ChannelId},
			} {
				if caches[key] == nil {
					row := key
					caches[key] = &row
				}
				row := caches[key]
				row.CacheInputTokens += int64(log.InputTokensTotal)
				row.CacheReadTokens += int64(log.CacheReadTokens)
				row.CacheWriteTokens += int64(log.CacheWriteTokens)
				row.CacheEligibleRequests++
				if log.CacheReadTokens > 0 {
					row.CacheHitRequests++
				}
			}
		}
	}
	var previous, carry int64
	for _, end := range slices.Sorted(maps.Keys(carryChanges)) {
		if carry > 0 {
			for bucket := previous; bucket < end; bucket += consoleSliceSeconds {
				dirty[bucket] = &consoleDistribution{Bucket: bucket, Carry: carry, Dirty: true}
			}
		}
		carry += carryChanges[end]
		previous = end
	}
	if err := mergeConsoleRows(tx, members); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, responses); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, minutes); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, seconds); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, dirty); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, models); err != nil {
		return err
	}
	if err := mergeConsoleRows(tx, users); err != nil {
		return err
	}
	return mergeConsoleRows(tx, caches)
}
