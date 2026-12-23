-- Log database only. See docs/design/admin-console-statistics.md.
-- psql -X -v cutover=UNIX_SECONDS [-v apply=on] -f scripts/migrate-usage-pricing-groups.sql < groups.csv
-- Input is the verified old code,id mapping without a header. Stop all writers
-- and verify a restorable backup before applying. Default runs roll back.
\set ON_ERROR_STOP on
\if :{?apply}
\else
  \set apply off
\endif

BEGIN;
CREATE TEMP TABLE migration_window (
    cutover bigint NOT NULL CHECK (cutover > 0 AND cutover <= extract(epoch FROM now()))
) ON COMMIT DROP;
INSERT INTO migration_window VALUES (:'cutover'::bigint);
CREATE TEMP TABLE group_map (
    code text PRIMARY KEY CHECK (code = btrim(code) AND code NOT IN ('', 'auto', '*')),
    id bigint UNIQUE NOT NULL CHECK (id > 0)
) ON COMMIT DROP;
\copy group_map (code, id) FROM pstdin WITH (FORMAT csv)
ANALYZE group_map;

LOCK TABLE usage_progress, usage_events, usage_flow_15m, usage_cache_minute
    IN SHARE ROW EXCLUSIVE MODE NOWAIT;
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM group_map) THEN
        RAISE EXCEPTION 'Missing verified pricing group mapping';
    END IF;
    IF NOT EXISTS (SELECT FROM usage_progress WHERE id = 1 AND from_at <= until_at
                   AND (from_at = until_at OR snapshot <> '')) THEN
        RAISE EXCEPTION 'Missing usage publication boundary or snapshot';
    END IF;
END $$;

-- Keep unresolved codes visible for review. A numeric legacy code with no
-- mapping could otherwise be counted as an unrelated current ID.
CREATE TEMP TABLE migration_plan ON COMMIT DROP AS
SELECT e.pricing_group AS old_code, m.id AS target_id, count(*) AS events
FROM usage_events e LEFT JOIN group_map m ON m.code = e.pricing_group
WHERE e.pricing_group_id IS NULL AND e.occurred_at < (SELECT cutover FROM migration_window)
  AND e.pricing_group <> ''
GROUP BY e.pricing_group, m.id;
SELECT * FROM migration_plan ORDER BY old_code;
DO $$
BEGIN
    IF EXISTS (SELECT FROM migration_plan WHERE target_id IS NULL AND old_code ~ '^[1-9][0-9]*$') THEN
        RAISE EXCEPTION 'Resolve numeric legacy codes before migrating';
    END IF;
END $$;

-- Publication reads pricing_group. Keep it in sync with the typed ID so
-- subsequent corrections to old buckets will reproduce the same grouping.
CREATE TEMP TABLE affected_buckets (bucket bigint PRIMARY KEY) ON COMMIT DROP;
WITH changed AS (
    UPDATE usage_events e SET pricing_group_id = m.id, pricing_group = m.id::text
    FROM group_map m
    WHERE e.pricing_group_id IS NULL AND e.pricing_group = m.code
      AND e.occurred_at < (SELECT cutover FROM migration_window)
    RETURNING e.occurred_at, e.kind, e.ingest_xid
)
INSERT INTO affected_buckets
SELECT DISTINCT e.occurred_at - e.occurred_at % 900
FROM changed e JOIN usage_progress p ON p.id = 1
WHERE e.kind = 2 AND e.occurred_at >= p.from_at AND e.occurred_at < p.until_at
  AND txid_visible_in_snapshot(e.ingest_xid, NULLIF(p.snapshot, '')::txid_snapshot);
ANALYZE affected_buckets;

-- Compare both sets of totals at their original time granularity.
CREATE TEMP VIEW group_totals AS
SELECT 'flow' AS source, f.bucket AS at_time, sum(f.count) AS requests,
       sum(f.prompt_tokens) AS input, sum(f.completion_tokens) AS output,
       sum(f.quota) AS quota, 0::numeric AS hits, 0::numeric AS writes
FROM usage_flow_15m f JOIN affected_buckets b USING (bucket)
GROUP BY f.bucket
UNION ALL
SELECT 'cache', c.minute, sum(c.requests), sum(c.input_tokens), sum(c.read_tokens),
       0, sum(c.hits), sum(c.write_tokens)
FROM usage_cache_minute c JOIN affected_buckets b ON b.bucket = c.minute - c.minute % 900
GROUP BY c.minute;
CREATE TEMP TABLE totals_before ON COMMIT DROP AS SELECT * FROM group_totals;

-- Rebuild entire affected buckets, including unmapped and already-ID rows.
-- Use the publisher's snapshot to exclude late writes pending publication.
CREATE TEMP VIEW published_consumption AS
SELECT b.bucket, e.*
FROM usage_events e
JOIN affected_buckets b ON b.bucket = e.occurred_at - e.occurred_at % 900
JOIN usage_progress p ON p.id = 1
WHERE e.kind = 2
  AND txid_visible_in_snapshot(e.ingest_xid, NULLIF(p.snapshot, '')::txid_snapshot);

DELETE FROM usage_flow_15m f USING affected_buckets b WHERE f.bucket = b.bucket;
INSERT INTO usage_flow_15m (bucket, user_id, token_id, model_name, use_group, channel_id,
                            node_name, count, prompt_tokens, completion_tokens, quota)
SELECT bucket, user_id, token_id, model, pricing_group, channel_id, node,
       count(*), sum(prompt_tokens), sum(completion_tokens), sum(quota)
FROM published_consumption
GROUP BY bucket, user_id, token_id, model, pricing_group, channel_id, node;

DELETE FROM usage_cache_minute c USING affected_buckets b WHERE c.minute - c.minute % 900 = b.bucket;
INSERT INTO usage_cache_minute (minute, channel_id, pricing_group, requests, hits,
                                input_tokens, read_tokens, write_tokens)
SELECT occurred_at - occurred_at % 60, channel_id, pricing_group, count(*),
       count(*) FILTER (WHERE cache_read > 0), sum(cache_input), sum(cache_read), sum(cache_write)
FROM published_consumption WHERE cache_available
GROUP BY 1, 2, 3;

DO $$
BEGIN
    IF EXISTS (
        (SELECT * FROM totals_before EXCEPT SELECT * FROM group_totals)
        UNION ALL
        (SELECT * FROM group_totals EXCEPT SELECT * FROM totals_before)
    ) THEN
        RAISE EXCEPTION 'Flow or cache totals changed during pricing group migration';
    END IF;
END $$;

UPDATE usage_progress SET revision = revision + 1
WHERE id = 1 AND EXISTS (SELECT FROM affected_buckets);
SELECT current_database() AS log_database, count(*) AS rebuilt_buckets FROM affected_buckets;
SELECT source, sum(requests) AS requests, sum(input) AS input_tokens, sum(output) AS output_or_read_tokens,
       sum(quota) AS quota, sum(hits) AS hits, sum(writes) AS write_tokens
FROM group_totals GROUP BY source;

\if :apply
  COMMIT;
\else
  ROLLBACK;
\endif
