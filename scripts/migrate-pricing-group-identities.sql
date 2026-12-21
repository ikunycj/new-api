-- Main PostgreSQL database only. Stop writers and verify a backup before running.
-- Run after migrate-pricing-groups.sql, before starting the new binary.
BEGIN;
LOCK TABLE pricing_groups, channels, abilities, tokens, billing_group_routes, channel_monitors IN ACCESS EXCLUSIVE MODE;

ALTER TABLE pricing_groups RENAME COLUMN name TO code;
ALTER INDEX idx_pricing_groups_name RENAME TO idx_pricing_groups_code;
ALTER TABLE pricing_groups RENAME COLUMN display_name TO name;
ALTER TABLE pricing_groups RENAME COLUMN remark TO description;
ALTER TABLE pricing_groups ADD COLUMN created_at bigint, ADD COLUMN updated_at bigint,
    ADD COLUMN deleted_at timestamptz, ADD COLUMN IF NOT EXISTS logo_type bigint NOT NULL DEFAULT 58;
UPDATE pricing_groups SET name = COALESCE(NULLIF(btrim(name), ''), code);
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pricing_groups GROUP BY name HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'Duplicate pricing group names. Resolve display names before migration.';
    END IF;
    IF EXISTS (SELECT 1 FROM pricing_groups WHERE code IN ('auto', '*', '') OR code LIKE '%,%' OR btrim(code) <> code) THEN
        RAISE EXCEPTION 'Reserved or invalid pricing group code';
    END IF;
    IF EXISTS (SELECT 1 FROM tokens WHERE coalesce(group_candidates, '') <> ''
               AND ("group" IS DISTINCT FROM 'auto' OR jsonb_array_length(group_candidates::jsonb) = 0)) THEN
        RAISE EXCEPTION 'Invalid token group candidates';
    END IF;
END $$;

-- A retired code stays unavailable and cannot silently be assigned to a future group.
WITH referenced(code) AS (
    SELECT "group" FROM tokens WHERE "group" NOT IN ('auto','')
    UNION SELECT jsonb_array_elements_text(NULLIF(group_candidates, '')::jsonb) FROM tokens
    UNION SELECT btrim(unnest(string_to_array("group", ','))) FROM channels
    UNION SELECT "group" FROM abilities
    UNION SELECT billing_group FROM billing_group_routes
    UNION SELECT pricing_group FROM channel_monitors
)
INSERT INTO pricing_groups (code, name, group_type, logo_type, ratio, enabled, description, sort_order,
                            retry_mode, retry_times, strategy_id, deleted_at)
SELECT code, code, 'normal', 58, 0, false, '', 0, 'follow_channels', 0, '', CURRENT_TIMESTAMP
FROM referenced WHERE code <> '' AND NOT EXISTS (SELECT FROM pricing_groups p WHERE p.code = referenced.code)
ORDER BY code;

CREATE TABLE channel_pricing_groups (
    channel_id bigint NOT NULL, pricing_group_id bigint NOT NULL, position bigint NOT NULL,
    PRIMARY KEY (channel_id, pricing_group_id)
);
CREATE INDEX idx_channel_pricing_groups_pricing_group_id ON channel_pricing_groups (pricing_group_id);
INSERT INTO channel_pricing_groups (channel_id, pricing_group_id, position)
SELECT c.id, p.id, min(v.ord) - 1 FROM channels c
CROSS JOIN LATERAL unnest(string_to_array(c."group", ',')) WITH ORDINALITY AS v(code, ord)
JOIN pricing_groups p ON p.code = btrim(v.code)
GROUP BY c.id, p.id;
ALTER TABLE channels DROP COLUMN "group";

ALTER TABLE abilities ADD COLUMN pricing_group_id bigint;
UPDATE abilities a SET pricing_group_id = p.id FROM pricing_groups p WHERE p.code = a."group";
ALTER TABLE abilities DROP COLUMN "group", ADD PRIMARY KEY (pricing_group_id, model, channel_id);

ALTER TABLE tokens ADD COLUMN pricing_group_id bigint, ADD COLUMN auto_group boolean NOT NULL DEFAULT false,
    ADD COLUMN pricing_group_candidates text;
UPDATE tokens t SET pricing_group_id = p.id FROM pricing_groups p WHERE t."group" NOT IN ('', 'auto') AND p.code = t."group";
UPDATE tokens t SET auto_group = true, pricing_group_candidates = (
    SELECT jsonb_agg(p.id ORDER BY v.ord)::text
    FROM jsonb_array_elements_text(NULLIF(t.group_candidates, '')::jsonb) WITH ORDINALITY AS v(code, ord)
    LEFT JOIN pricing_groups p ON p.code = v.code
) WHERE t."group" = 'auto';
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM tokens WHERE ("group" NOT IN ('auto','') AND pricing_group_id IS NULL)
               OR pricing_group_candidates::jsonb @> '[null]'::jsonb) THEN
        RAISE EXCEPTION 'Unresolved token references';
    END IF;
END $$;
ALTER TABLE tokens DROP COLUMN "group", DROP COLUMN group_candidates;

ALTER TABLE billing_group_routes ADD COLUMN pricing_group_id bigint;
UPDATE billing_group_routes r SET pricing_group_id = p.id FROM pricing_groups p WHERE p.code = r.billing_group;
ALTER TABLE billing_group_routes ALTER COLUMN pricing_group_id SET NOT NULL, DROP COLUMN billing_group;
CREATE UNIQUE INDEX idx_billing_group_routes_pricing_group_id ON billing_group_routes (pricing_group_id);
ALTER TABLE channel_monitors ADD COLUMN pricing_group_id bigint;
UPDATE channel_monitors m SET pricing_group_id = p.id FROM pricing_groups p WHERE p.code = m.pricing_group;
ALTER TABLE channel_monitors ALTER COLUMN pricing_group_id SET NOT NULL, DROP COLUMN pricing_group;
CREATE UNIQUE INDEX idx_channel_monitors_pricing_group_id ON channel_monitors (pricing_group_id);
COMMIT;
