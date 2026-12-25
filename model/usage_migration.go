package model

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// UsageUpgrade describes the offline conversion, including a rolled-back rehearsal.
type UsageUpgrade struct {
	From, Until, DetailFrom  int64
	Retained, Expired        int64
	FiveMinutes, Hours, Days int64
}

// UpgradeUsageHistory runs only from db-usage-migrate, with writers stopped.
// A committed local XID anchors imported rows even on a restored cluster.
// The old XIDs are meaningful only against the imported publication snapshot.
func UpgradeUsageHistory(db *gorm.DB, apply bool) (UsageUpgrade, error) {
	var report UsageUpgrade
	var anchor int64
	if err := db.Raw("SELECT txid_current()").Scan(&anchor).Error; err != nil {
		return report, err
	}
	rehearsal := errors.New("rollback rehearsal")
	err := migrateSchema(db, logSchemaLock, SchemaMigrate, func(tx *gorm.DB, canCreate bool) error {
		m := tx.Migrator()
		if !canCreate || !m.HasTable("usage_events") || m.HasColumn(&usageProgress{}, "detail_from") {
			return errors.New("需要由所有者在旧版用量库执行一次离线迁移")
		}
		if !m.HasColumn("usage_events", "cost_quota") {
			return errors.New("请先执行 scripts/migrate-usage-cost-quota.sql")
		}
		if err := tx.Exec(`LOCK TABLE usage_progress,logs,usage_events,usage_channel_15m,usage_channel_day,
			usage_user_day,usage_model_day,usage_flow_15m,usage_frequency_15m,usage_cache_minute
			IN ACCESS EXCLUSIVE MODE NOWAIT`).Error; err != nil {
			return err
		}
		var state usageProgress
		if err := tx.First(&state, 1).Error; err != nil {
			return err
		}
		if state.FromAt <= 0 || state.FromAt > state.UntilAt || state.FromAt%consoleSliceSeconds != 0 ||
			state.UntilAt%consoleSliceSeconds != 0 || (state.UntilAt > state.FromAt && state.Snapshot == "") {
			return errors.New("原统计起点、截止时间或快照无效")
		}
		report.From, report.Until = state.FromAt, state.UntilAt
		var check struct {
			Invalid, Missing, LastMissing int64
		}
		if err := tx.Raw(`SELECT
			count(*) FILTER (WHERE e.event_id IS NULL OR e.event_id='' OR e.kind NOT IN (2,5,6)
				OR (l.id IS NULL AND e.occurred_at>=?)
				OR (l.id IS NOT NULL AND ((l.created_at,l.type) IS DISTINCT FROM (e.occurred_at,e.kind)
					OR (e.occurred_at>=? AND (l.user_id,l.token_id,l.model_name,l.channel_id,
						l.prompt_tokens,l.completion_tokens,l.input_tokens_total,l.cache_read_tokens,l.cache_write_tokens,
						l.cache_stats_available,l.is_stream) IS DISTINCT FROM
						(e.user_id,e.token_id,e.model,e.channel_id,e.prompt_tokens,e.completion_tokens,
						e.cache_input,e.cache_read,e.cache_write,e.cache_available,e.is_stream))))) AS invalid,
			count(*) FILTER (WHERE l.id IS NULL) AS missing,
			coalesce(max(e.occurred_at) FILTER (WHERE l.id IS NULL),0) AS last_missing
			FROM (SELECT * FROM logs WHERE type IN (2,5,6)) l FULL JOIN usage_events e USING(event_id)`,
			state.UntilAt, state.FromAt).Scan(&check).Error; err != nil {
			return err
		}
		if check.Invalid != 0 {
			return fmt.Errorf("有 %d 条用量记录无法与日志核对", check.Invalid)
		}
		report.Expired = check.Missing
		report.DetailFrom = max(state.FromAt, check.LastMissing+1)
		// Ordinary audit logs have no event ID and must remain repeatable.
		if err := tx.Exec("CREATE UNIQUE INDEX idx_logs_event_id ON logs(event_id) WHERE event_id <> ''").Error; err != nil {
			return err
		}
		if err := tx.AutoMigrate(&Log{}, &usageProgress{}); err != nil {
			return err
		}
		if err := m.CreateTable(&usage5m{}, &usage1h{}, &usage1d{}); err != nil {
			return err
		}
		updated := tx.Exec(`UPDATE logs l SET origin=e.origin,node_name=e.node,ttft_ms=e.ttft_ms,
			"group"=e.pricing_group,pricing_group_id=e.pricing_group_id,
			quota=e.quota,group_ratio=e.group_ratio,cost_quota=e.cost_quota,cost_backfilled=e.cost_backfilled,
			price_error=e.price_error,request_path=e.request_path,upstream_path=e.upstream_path,
			task_id=e.task_id,ingest_xid=? FROM usage_events e WHERE l.event_id=e.event_id`, anchor)
		if updated.Error != nil {
			return updated.Error
		}
		report.Retained = updated.RowsAffected
		// The legacy event store includes the measurements for expired logs.
		// Aggregate them directly without recreating deleted diagnostic data.
		source := tx.Table("usage_events").Select(`occurred_at AS created_at,kind AS type,origin,event_id,
			user_id,token_id,model AS model_name,pricing_group AS use_group,channel_id,node AS node_name,
			prompt_tokens,completion_tokens,quota,cache_available AS cache_stats_available,
			cache_input AS input_tokens_total,cache_read AS cache_read_tokens,cache_write AS cache_write_tokens,
			is_stream,ttft_ms,coalesce(occurred_at-started_at,0) AS use_time,cost_quota,cost_backfilled`).
			Where("occurred_at >= ? AND occurred_at < ?", state.FromAt, state.UntilAt).Session(&gorm.Session{})
		visible := "txid_visible_in_snapshot(ingest_xid,NULLIF(?,'')::txid_snapshot)"
		if err := addNewLogUsage(tx, source.Where(visible, state.Snapshot)); err != nil {
			return err
		}
		var mismatch bool
		if err := tx.Raw(`WITH rebuilt AS (
			SELECT bucket_start-bucket_start%900 AS bucket_start, channel_id,
				sum(count) AS success,sum(failed) AS failed,sum(prompt_tokens) AS prompt_tokens,
				sum(completion_tokens) AS completion_tokens,sum(quota) AS quota,sum(charged) AS charged,
				sum(refunded) AS refunded,sum(unpriced) AS unpriced,
				CASE WHEN sum(unpriced)=0 THEN sum(cost_quota) END AS cost_quota
			FROM usage_5m GROUP BY 1,2
		) SELECT EXISTS(SELECT FROM usage_channel_15m a FULL JOIN rebuilt b USING(bucket_start,channel_id)
			WHERE (a.success,a.failed,a.prompt_tokens,a.completion_tokens,a.quota,a.charged,a.refunded,a.unpriced,a.cost_quota)
			IS DISTINCT FROM (b.success,b.failed,b.prompt_tokens,b.completion_tokens,b.quota,b.charged,b.refunded,b.unpriced,b.cost_quota))`).Scan(&mismatch).Error; err != nil {
			return err
		}
		if mismatch {
			return errors.New("新旧渠道分时汇总不一致")
		}
		if err := addNewLogUsage(tx, source.Where("NOT "+visible, state.Snapshot)); err != nil {
			return err
		}
		if err := insertUsagePeriods(tx, "usage_1h", state.FromAt, state.UntilAt-state.UntilAt%3600); err != nil {
			return err
		}
		for day := localDayStart(time.Unix(state.FromAt, 0)); nextLocalDay(day) <= state.UntilAt; day = nextLocalDay(day) {
			if err := insertUsagePeriods(tx, "usage_1d", day, nextLocalDay(day)); err != nil {
				return err
			}
		}
		if err := tx.Raw(`SELECT (SELECT count(*) FROM usage_5m) AS five_minutes,
			(SELECT count(*) FROM usage_1h) AS hours,(SELECT count(*) FROM usage_1d) AS days`).Scan(&report).Error; err != nil {
			return err
		}
		if err := tx.Model(&state).Updates(map[string]any{
			"snapshot": gorm.Expr("txid_current_snapshot()::text"), "revision": state.Revision + 1,
			"detail_from": report.DetailFrom, "published_at": time.Now().Unix(),
		}).Error; err != nil {
			return err
		}
		if err := verifySchema(tx, logSchemaModels()); err != nil {
			return err
		}
		if err := tx.Exec(`DROP TABLE usage_events,usage_channel_15m,usage_channel_day,
			usage_user_day,usage_model_day,usage_flow_15m,usage_frequency_15m,usage_cache_minute`).Error; err != nil {
			return err
		}
		if err := tx.Exec("DROP TABLE IF EXISTS usage_channel_total").Error; err != nil {
			return err
		}
		if !apply {
			return rehearsal
		}
		return nil
	})
	if errors.Is(err, rehearsal) {
		return report, nil
	}
	return report, err
}
