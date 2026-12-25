-- Log database, once, with writers stopped and a verified restorable backup.
-- In this session set migration.usd_exchange_rate and migration.business_timezone.
-- For split databases, load pg_temp.migration_channel_prices from main first.
-- See docs/design/database-usage-design.md for the exact columns and commands.
BEGIN;
SELECT pg_advisory_xact_lock(hashtext('new_api_log_schema_migration'));
LOCK TABLE usage_progress, usage_events, usage_channel_15m, usage_channel_day
    IN ACCESS EXCLUSIVE MODE NOWAIT;

DO $$
DECLARE
    rate numeric := current_setting('migration.usd_exchange_rate')::numeric;
BEGIN
    IF rate <= 0 OR rate::text IN ('NaN', 'Infinity') THEN
        RAISE EXCEPTION 'Invalid cutover exchange rate';
    END IF;
    PERFORM set_config('TimeZone', current_setting('migration.business_timezone'), true);
    IF NOT EXISTS (SELECT FROM usage_progress WHERE id=1 AND from_at <= until_at
                   AND (from_at = until_at OR snapshot <> '')) THEN
        RAISE EXCEPTION 'Missing usage publication boundary or snapshot';
    END IF;
    IF to_regclass('pg_temp.migration_channel_prices') IS NULL THEN
        CREATE TEMP TABLE migration_channel_prices ON COMMIT DROP AS
        SELECT id, price_multiplier_mode, price_multiplier, price_per_request_cny
        FROM channels;
    ELSIF NOT EXISTS (SELECT FROM pg_temp.migration_channel_prices) THEN
        RAISE EXCEPTION 'Empty channel price import';
    END IF;
END $$;

CREATE TEMP TABLE cutover_prices ON COMMIT DROP AS
SELECT id, lower(btrim(coalesce(price_multiplier_mode, ''))) AS mode,
       CASE WHEN price_multiplier > 0 AND price_multiplier::text NOT IN ('NaN', 'Infinity')
            THEN price_multiplier::text::numeric END AS multiplier,
       CASE WHEN price_per_request_cny > 0 AND price_per_request_cny::text NOT IN ('NaN', 'Infinity')
            THEN price_per_request_cny::text::numeric END AS per_request,
       current_setting('migration.usd_exchange_rate')::numeric AS rate
FROM pg_temp.migration_channel_prices;
ALTER TABLE cutover_prices ADD PRIMARY KEY (id);

ALTER TABLE usage_events
    ADD COLUMN cost_quota numeric CONSTRAINT chk_usage_events_cost_quota CHECK (cost_quota >= 0),
    ADD COLUMN cost_backfilled boolean NOT NULL DEFAULT false,
    DROP COLUMN base_usd, DROP COLUMN base_cny, DROP COLUMN exchange_rate;

-- Keep the event identity and original ingest_xid intact, including unpublished
-- events. Match ChannelCostPrice.estimate's rounding and zero-cost adjustments.
UPDATE usage_events e
SET (cost_quota, cost_backfilled, price_error) = (
    SELECT cost, cost IS NOT NULL,
        CASE WHEN cost IS NOT NULL THEN ''
             WHEN mode IS NULL THEN 'channel'
             WHEN mode <> 'count' AND coalesce(e.group_ratio, 0) <= 0 THEN 'group_ratio'
             ELSE 'channel_price' END
    FROM (
        SELECT p.mode, round(CASE
            WHEN p.mode = 'count' AND (e.event_id LIKE 'task:settle:%' OR e.event_id LIKE 'fee:violation:%') THEN 0
            WHEN p.mode = 'count' THEN p.per_request * 500000.000000000000000000 / p.rate
            WHEN e.group_ratio > 0 AND e.group_ratio::text NOT IN ('NaN', 'Infinity') THEN
                e.quota * 1.000000000000000000 * p.multiplier /
                    (e.group_ratio * CASE WHEN p.mode = 'cny' THEN 1 WHEN p.mode IN ('', 'usd') THEN p.rate END)
        END, 18) AS cost
        FROM (VALUES (e.channel_id)) AS ch(id) LEFT JOIN cutover_prices p ON p.id = ch.id
    ) AS priced
)
WHERE kind = 2;

ALTER TABLE usage_channel_15m
    ADD COLUMN cost_quota numeric CONSTRAINT chk_usage_channel_15m_cost_quota CHECK (cost_quota >= 0),
    ADD COLUMN cost_backfilled boolean NOT NULL DEFAULT false,
    DROP COLUMN base_usd, DROP COLUMN base_cny;
ALTER TABLE usage_channel_day
    ADD COLUMN cost_quota numeric CONSTRAINT chk_usage_channel_day_cost_quota CHECK (cost_quota >= 0),
    ADD COLUMN cost_backfilled boolean NOT NULL DEFAULT false,
    DROP COLUMN base_usd, DROP COLUMN base_cny;

-- A late commit may already be in the event store but absent from the last
-- publication. Use the same snapshot and bounds as the reconciliation reader.
CREATE TEMP TABLE published_costs ON COMMIT DROP AS
SELECT e.occurred_at - e.occurred_at % 900 AS bucket_start, e.channel_id,
       sum(CASE WHEN kind = 2 THEN quota ELSE 0 END) AS quota,
       count(*) FILTER (WHERE kind = 2 AND event_id NOT LIKE 'task:settle:%'
                         AND event_id NOT LIKE 'fee:violation:%') AS success,
       CASE WHEN NOT bool_or(kind = 2 AND cost_quota IS NULL)
            THEN coalesce(sum(cost_quota) FILTER (WHERE kind = 2), 0) END AS cost_quota,
       bool_or(cost_backfilled) AS cost_backfilled,
       count(*) FILTER (WHERE kind = 2 AND cost_quota IS NULL) AS unpriced
FROM usage_events e JOIN usage_progress p ON p.id = 1
WHERE e.occurred_at >= p.from_at AND e.occurred_at < p.until_at
  AND txid_visible_in_snapshot(e.ingest_xid, nullif(p.snapshot, '')::txid_snapshot)
GROUP BY 1, 2;

CREATE TEMP TABLE daily_costs ON COMMIT DROP AS
SELECT extract(epoch FROM date_trunc('day', to_timestamp(bucket_start)))::bigint AS bucket_start,
       channel_id, sum(quota) AS quota, sum(success) AS success,
       CASE WHEN sum(unpriced) = 0 THEN sum(cost_quota) END AS cost_quota,
       bool_or(cost_backfilled) AS cost_backfilled, sum(unpriced) AS unpriced
FROM published_costs GROUP BY 1, 2;

DO $$
BEGIN
    IF EXISTS (SELECT FROM usage_channel_15m u FULL JOIN published_costs c USING (bucket_start, channel_id)
               WHERE (u.quota, u.success) IS DISTINCT FROM (c.quota, c.success)) THEN
        RAISE EXCEPTION 'Published quarter-hour usage does not match event snapshot';
    END IF;
    IF EXISTS (SELECT FROM usage_channel_day u FULL JOIN daily_costs c USING (bucket_start, channel_id)
               WHERE (u.quota, u.success) IS DISTINCT FROM (c.quota, c.success)) THEN
        RAISE EXCEPTION 'Published daily usage does not match event snapshot; check business time zone';
    END IF;
END $$;

UPDATE usage_channel_15m u SET cost_quota=c.cost_quota, cost_backfilled=c.cost_backfilled, unpriced=c.unpriced
FROM published_costs c WHERE u.bucket_start=c.bucket_start AND u.channel_id=c.channel_id;
UPDATE usage_channel_day u SET cost_quota=c.cost_quota, cost_backfilled=c.cost_backfilled, unpriced=c.unpriced
FROM daily_costs c WHERE u.bucket_start=c.bucket_start AND u.channel_id=c.channel_id;

SELECT count(*) FILTER (WHERE cost_backfilled) AS estimated_events,
       count(*) FILTER (WHERE cost_quota IS NULL) AS unpriced_events,
       sum(cost_quota) AS priced_subtotal_quota
FROM usage_events WHERE kind = 2;
COMMIT;
