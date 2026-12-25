package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageCostQuotaMigrationPostgres(t *testing.T) {
	script, err := os.ReadFile("../scripts/migrate-usage-cost-quota.sql")
	require.NoError(t, err)
	previousZone := time.Local
	time.Local, err = time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	t.Cleanup(func() { time.Local = previousZone })

	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%t", split), func(t *testing.T) {
			setupConsoleSources(t, split)
			pool, err := LOG_DB.DB()
			require.NoError(t, err)
			pool.SetMaxOpenConns(1)
			channels := []Channel{
				{Id: 1, Key: "fixture", PriceMultiplier: 0.7},
				{Id: 2, Key: "fixture", PriceMultiplierMode: "cny", PriceMultiplier: 0.4},
				{Id: 3, Key: "fixture", PriceMultiplierMode: "count", PricePerRequestCNY: 0.005},
				{Id: 4, Key: "fixture", PriceMultiplierMode: "usd"},
			}
			require.NoError(t, DB.Create(&channels).Error)
			day := usageTestDay()
			for _, row := range []struct {
				id                   string
				channel, kind, quota int
				ratio                float64
			}{
				{"usd", 1, LogTypeConsume, 500000, 2},
				{"refund", 1, LogTypeRefund, 1000, 0},
				{"cny", 2, LogTypeConsume, 100, 2},
				{"count", 3, LogTypeConsume, 10, 0},
				{"task:settle:x", 3, LogTypeConsume, 5, 1},
				{"fee:violation:x", 3, LogTypeConsume, 3, 1},
				{"zero-price", 4, LogTypeConsume, 30, 1},
				{"deleted", 5, LogTypeConsume, 40, 1},
			} {
				seedUsage(t, Log{EventID: row.id, ChannelId: row.channel, Type: row.kind, CreatedAt: day + 1, Quota: row.quota}, UsageCustomer, "", row.ratio)
			}
			_, err = RunConsoleRollup(t.Context(), day+900)
			require.NoError(t, err)
			var before usageProgress
			require.NoError(t, LOG_DB.First(&before, 1).Error)
			seedUsage(t, Log{EventID: "late", ChannelId: 1, Type: LogTypeConsume, CreatedAt: day + 2, Quota: 200}, UsageCustomer, "", 1)
			// Reproduce the former event store and its published rows without
			// keeping any retired model in the runtime schema.
			require.NoError(t, LOG_DB.Exec(`CREATE TABLE usage_events AS
				SELECT event_id, created_at AS occurred_at, ingest_xid, type AS kind,
					origin, user_id, token_id, model_name AS model, "group" AS pricing_group,
					pricing_group_id, node_name AS node, prompt_tokens, completion_tokens,
					cache_stats_available AS cache_available, input_tokens_total AS cache_input,
					cache_read_tokens AS cache_read, cache_write_tokens AS cache_write, is_stream,
					ttft_ms, created_at-use_time AS started_at, request_path, upstream_path, task_id,
					channel_id, quota, group_ratio, price_error, NULL::numeric AS base_usd,
					NULL::numeric AS base_cny, NULL::numeric AS exchange_rate
				FROM logs;
				CREATE TABLE usage_channel_15m AS
				SELECT bucket_start,channel_id,sum(count) AS success,sum(quota) AS quota,
					sum(failed) AS failed,sum(prompt_tokens) AS prompt_tokens,sum(completion_tokens) AS completion_tokens,
					sum(charged) AS charged,sum(refunded) AS refunded,0::bigint AS unpriced,
					NULL::numeric AS base_usd,NULL::numeric AS base_cny
				FROM usage_5m GROUP BY 1,2;
				CREATE TABLE usage_channel_day AS TABLE usage_channel_15m`).Error)
			require.ErrorContains(t, MigrateLogSchema(LOG_DB), "migrate-usage-cost-quota.sql")
			if split {
				require.NoError(t, LOG_DB.Exec("CREATE TEMP TABLE migration_channel_prices (id bigint, price_multiplier_mode text, price_multiplier double precision, price_per_request_cny double precision)").Error)
				for _, ch := range channels {
					require.NoError(t, LOG_DB.Exec("INSERT INTO migration_channel_prices VALUES (?,?,?,?)", ch.Id, ch.PriceMultiplierMode, ch.PriceMultiplier, ch.PricePerRequestCNY).Error)
				}
			}
			if !split {
				// A mismatched time zone must abort and leave the old schema usable.
				require.NoError(t, LOG_DB.Exec("SET migration.usd_exchange_rate='7'; SET migration.business_timezone='UTC'").Error)
				require.ErrorContains(t, LOG_DB.Exec(string(script)).Error, "business time zone")
				require.NoError(t, LOG_DB.Exec("ROLLBACK").Error)
				require.True(t, LOG_DB.Migrator().HasColumn("usage_events", "base_usd"))
				require.False(t, LOG_DB.Migrator().HasColumn("usage_events", "cost_quota"))
			}
			require.NoError(t, LOG_DB.Exec("SET migration.usd_exchange_rate='7'; SET migration.business_timezone='Asia/Shanghai'").Error)
			require.NoError(t, LOG_DB.Exec(string(script)).Error)
			require.Error(t, MigrateLogSchema(LOG_DB), "old event storage still requires offline conversion")
			var after usageProgress
			require.NoError(t, LOG_DB.First(&after, 1).Error)
			assert.Equal(t, before, after)
			var events []Log
			require.NoError(t, LOG_DB.Table("usage_events").Select("event_id,kind AS type,cost_quota,cost_backfilled,price_error").Scan(&events).Error)
			expected := map[string]string{"usd": "25000", "cny": "20", "count": "357.142857142857142857", "task:settle:x": "0", "fee:violation:x": "0", "late": "20"}
			require.Len(t, events, len(expected)+3)
			for _, e := range events {
				cost, ok := expected[e.EventID]
				assert.Equal(t, ok, e.CostBackfilled, e.EventID)
				if ok {
					require.NotNil(t, e.CostQuota)
					assert.Equal(t, cost, e.CostQuota.String(), e.EventID)
					assert.Empty(t, e.PriceError)
				} else {
					assert.Nil(t, e.CostQuota)
					if e.Type == LogTypeConsume {
						assert.NotEmpty(t, e.PriceError)
					}
				}
			}
			var daily usageBucket
			require.NoError(t, LOG_DB.Table("usage_channel_day").Where("channel_id=1").Take(&daily).Error)
			require.NotNil(t, daily.CostQuota)
			assert.Equal(t, "25000", daily.CostQuota.String())
			assert.True(t, daily.CostBackfilled)
			assert.EqualValues(t, 1000, daily.Refunded)
			assert.EqualValues(t, 500000, daily.Charged)
			var missing usageBucket
			require.NoError(t, LOG_DB.Table("usage_channel_15m").Where("channel_id=4").Take(&missing).Error)
			assert.Nil(t, missing.CostQuota)
			assert.EqualValues(t, 1, missing.Unpriced)
			require.NoError(t, LOG_DB.Exec(`DROP TABLE usage_5m,usage_1h,usage_1d;
				CREATE TABLE usage_user_day ();
				CREATE TABLE usage_model_day ();
				CREATE TABLE usage_flow_15m ();
				CREATE TABLE usage_frequency_15m ();
				CREATE TABLE usage_cache_minute ();
				ALTER TABLE usage_progress DROP COLUMN detail_from;
				DROP INDEX idx_logs_event_id;
				DELETE FROM logs WHERE event_id='deleted';
				UPDATE logs SET "group"='old' WHERE event_id='usd';
				UPDATE usage_events SET pricing_group='3',pricing_group_id=3 WHERE event_id='usd';
				INSERT INTO logs(event_id,type) VALUES ('',1),('',3);
				ALTER TABLE logs DROP COLUMN quota, DROP COLUMN cost_quota, DROP COLUMN ingest_xid;
				UPDATE usage_channel_15m SET quota=quota+1 WHERE channel_id=1`).Error)
			// The offline command opens a new connection after the schema change.
			pool.SetMaxIdleConns(0)
			_, err = UpgradeUsageHistory(LOG_DB, true)
			require.ErrorContains(t, err, "新旧渠道分时汇总不一致")
			require.NoError(t, LOG_DB.Exec("UPDATE usage_channel_15m SET quota=quota-1 WHERE channel_id=1").Error)
			preview, err := UpgradeUsageHistory(LOG_DB, false)
			require.NoError(t, err)
			assert.True(t, LOG_DB.Migrator().HasTable("usage_events"))
			assert.False(t, LOG_DB.Migrator().HasTable("usage_5m"))
			report, err := UpgradeUsageHistory(LOG_DB, true)
			require.NoError(t, err)
			assert.Equal(t, preview, report)
			assert.EqualValues(t, 1, report.Expired)
			assert.Equal(t, day+2, report.DetailFrom)
			assert.False(t, LOG_DB.Migrator().HasTable("usage_events"))
			require.NoError(t, MigrateLogSchema(LOG_DB))
			_, err = GetChannelReconciliation(1, day, day+900)
			require.ErrorContains(t, err, "逐笔日志")
			var mapped Log
			require.NoError(t, LOG_DB.Where("event_id='usd'").First(&mapped).Error)
			assert.Equal(t, "3", mapped.Group)
			require.NotNil(t, mapped.PricingGroupID)
			assert.Equal(t, 3, *mapped.PricingGroupID)
			var expired usage5m
			require.NoError(t, LOG_DB.Where("channel_id=5").Take(&expired).Error)
			assert.EqualValues(t, 40, expired.Quota)
			assert.Nil(t, expired.CostQuota)
			require.NoError(t, DB.Model(&Channel{}).Where("id=1").Update("price_multiplier", 4).Error)
			_, err = RunConsoleRollup(t.Context(), day+900)
			require.NoError(t, err)
			result, err := GetChannelReconciliation(1, day+2, day+900)
			require.NoError(t, err)
			assert.True(t, result.Summary.CostBackfilled)
			assert.EqualValues(t, 200, result.Summary.UserChargeQuota)
			require.NotNil(t, result.Summary.EstimatedCostQuota)
			assert.EqualValues(t, 20, *result.Summary.EstimatedCostQuota)
			usage, err := GetChannelUsageAt([]int{1}, time.Unix(day+900, 0))
			require.NoError(t, err)
			assert.EqualValues(t, 25020, usage[1].DailyCostQuota)
			assert.True(t, usage[1].Coverage.CostBackfilled)
		})
	}
}
