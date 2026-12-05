\set ON_ERROR_STOP on
BEGIN;

SELECT set_config('new_api.quota_cutover_rate', :'cutover_rate', true);
CREATE TABLE IF NOT EXISTS quota_log_accounting_basis (
    id smallint PRIMARY KEY CHECK (id = 1),
    cutover_rate numeric NOT NULL
);
LOCK TABLE quota_log_accounting_basis IN EXCLUSIVE MODE;
DO $$
DECLARE
    rate numeric := current_setting('new_api.quota_cutover_rate')::numeric;
BEGIN
    IF rate < 1 OR rate::text IN ('NaN', 'Infinity', '-Infinity') THEN
        RAISE EXCEPTION 'Provide the same finite cutover rate used for the primary database';
    END IF;
    IF EXISTS (SELECT 1 FROM quota_log_accounting_basis WHERE id = 1 AND cutover_rate <> rate) THEN
        RAISE EXCEPTION 'Log quota cutover already recorded at a different rate';
    END IF;
END
$$;

CREATE FUNCTION pg_temp.log_pricing(raw text) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
    pricing jsonb;
BEGIN
    IF raw IS NULL OR btrim(raw) = '' THEN
        RETURN '{}'::jsonb;
    END IF;
    pricing := raw::jsonb;
    IF jsonb_typeof(pricing) = 'object' THEN
        RETURN pricing;
    END IF;
    RETURN jsonb_build_object('legacy_raw_other', raw);
EXCEPTION WHEN data_exception THEN
    RETURN jsonb_build_object('legacy_raw_other', raw);
END
$$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM logs
        WHERE type IN (2, 6)
            AND pg_temp.log_pricing(other) ? 'legacy_quota_cutover_rate'
            AND pg_temp.log_pricing(other) -> 'legacy_quota_cutover_rate'
                IS DISTINCT FROM to_jsonb(current_setting('new_api.quota_cutover_rate')::numeric)
    ) THEN
        RAISE EXCEPTION 'Existing log quota was converted at a different rate';
    END IF;
END
$$;

-- Also migrate retained aggregate quota, even when its source logs were removed.
-- Preserve identifiable native USD logs in mixed buckets. The session TimeZone
-- must match the analyzing application's local time zone.
DO $$
BEGIN
    IF to_regclass('channel_usage_rollups') IS NOT NULL
        AND NOT EXISTS (SELECT 1 FROM quota_log_accounting_basis WHERE id = 1) THEN
        WITH native_usd AS (
            SELECT channel_id,
                extract(epoch FROM date_trunc('day', to_timestamp(created_at)))::bigint AS bucket_start,
                sum(quota::numeric) AS quota
            FROM logs
            WHERE type = 2 AND channel_id > 0
                AND pg_temp.log_pricing(other) ->> 'quota_currency' = 'USD'
                AND NOT pg_temp.log_pricing(other) ? 'legacy_cny_quota'
            GROUP BY 1, 2
        )
        UPDATE channel_usage_rollups AS rollup
        SET quota = rounded.legacy_quota + rounded.native_quota
        FROM (
            SELECT stored.channel_id, stored.bucket_start, coalesce(native_usd.quota, 0) AS native_quota,
                round((stored.quota::numeric - coalesce(native_usd.quota, 0))
                    / current_setting('new_api.quota_cutover_rate')::numeric) AS legacy_quota
            FROM channel_usage_rollups AS stored
            LEFT JOIN native_usd USING (channel_id, bucket_start)
        ) AS rounded
        WHERE rollup.channel_id = rounded.channel_id AND rollup.bucket_start = rounded.bucket_start;
    END IF;
END
$$;

-- Preserve the original amount and metadata used for historical log display and reconciliation.
-- Mark each row in the same transaction so retrying never divides it twice.
WITH legacy_logs AS (
    SELECT id, pg_temp.log_pricing(other) AS pricing
    FROM logs
    WHERE type IN (2, 6)
)
UPDATE logs
SET other = (legacy_logs.pricing || jsonb_build_object(
        'quota_currency', 'USD', 'legacy_cny_quota', logs.quota,
        'legacy_quota_cutover_rate', current_setting('new_api.quota_cutover_rate')::numeric))::text,
    quota = round(logs.quota::numeric / current_setting('new_api.quota_cutover_rate')::numeric)
FROM legacy_logs
WHERE logs.id = legacy_logs.id AND (legacy_logs.pricing ->> 'quota_currency') IS DISTINCT FROM 'USD';

-- USD rows written before the cutover already use the new amount scale.
-- Capture their available exchange rate for later channel cost rollups.
WITH usd_logs AS (
    SELECT id, pg_temp.log_pricing(other) AS pricing
    FROM logs
    WHERE type = 2
)
UPDATE logs
SET other = (usd_logs.pricing || jsonb_build_object(
    'usd_exchange_rate', current_setting('new_api.quota_cutover_rate')::numeric))::text
FROM usd_logs
WHERE logs.id = usd_logs.id
    AND usd_logs.pricing ->> 'quota_currency' = 'USD'
    AND NOT usd_logs.pricing ? 'legacy_quota_cutover_rate'
    AND NOT usd_logs.pricing ? 'usd_exchange_rate';

INSERT INTO quota_log_accounting_basis (id, cutover_rate)
VALUES (1, current_setting('new_api.quota_cutover_rate')::numeric)
ON CONFLICT (id) DO NOTHING;

COMMIT;
