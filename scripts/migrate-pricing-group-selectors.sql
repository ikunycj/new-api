-- Main PostgreSQL database only, after migrate-pricing-group-identities.sql.
-- Stop writers and verify a restorable backup before running. Run once.
BEGIN;
LOCK TABLE pricing_groups, options IN ACCESS EXCLUSIVE MODE;

-- Preserve explicit historical grants as references to retired IDs. Dropping
-- an unresolved grant could turn a restricted list into wildcard access.
CREATE FUNCTION pg_temp.pricing_selector(old_value text) RETURNS text
LANGUAGE plpgsql STABLE AS $$
DECLARE
    mapped text;
BEGIN
    IF old_value = '*' THEN RETURN '*'; END IF;
    SELECT id::text INTO mapped FROM pricing_groups WHERE code = old_value;
    IF mapped IS NULL THEN
        RAISE EXCEPTION 'Unresolved pricing group in configuration: %', old_value;
    END IF;
    RETURN mapped;
END $$;

CREATE FUNCTION pg_temp.pricing_selectors(items jsonb) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT COALESCE(jsonb_agg(pg_temp.pricing_selector(item) ORDER BY ord), '[]'::jsonb)
    FROM jsonb_array_elements_text(items) WITH ORDINALITY AS entry(item, ord)
$$;

UPDATE options SET value = (
    SELECT COALESCE(jsonb_object_agg(account, pg_temp.pricing_selectors(items)), '{}'::jsonb)::text
    FROM jsonb_each(value::jsonb) AS permissions(account, items)
) WHERE "key" = 'UserGroupPricingGroups' AND value <> '';

UPDATE options o SET value = CASE
    WHEN EXISTS (SELECT FROM pricing_groups WHERE code = o.value) THEN pg_temp.pricing_selector(o.value)
    WHEN left(btrim(o.value), 1) = '[' THEN pg_temp.pricing_selectors(o.value::jsonb)::text
    ELSE pg_temp.pricing_selector(o.value)
END WHERE "key" = 'DefaultAPITokenGroup' AND value <> '';

-- Rate limits can also name account groups. Preserve those keys. Refuse
-- collisions so a limit cannot be silently assigned to a different group.
DO $$
DECLARE
    limits jsonb;
    mapped jsonb;
BEGIN
    SELECT value::jsonb INTO limits FROM options WHERE "key" = 'ModelRequestRateLimitGroup' AND value <> '';
    IF limits IS NOT NULL THEN
        SELECT COALESCE(jsonb_object_agg(COALESCE(p.id::text, e.k), e.v), '{}'::jsonb)
        INTO mapped FROM jsonb_each(limits) e(k,v) LEFT JOIN pricing_groups p ON p.code = e.k;
        IF (SELECT count(*) FROM jsonb_object_keys(mapped)) <> (SELECT count(*) FROM jsonb_object_keys(limits)) THEN
            RAISE EXCEPTION 'Conflicting rate limit keys after pricing group migration';
        END IF;
        UPDATE options SET value = mapped::text WHERE "key" = 'ModelRequestRateLimitGroup';
    END IF;
    IF to_regclass('tasks') IS NOT NULL THEN
        UPDATE tasks t SET "group" = pg_temp.pricing_selector(t."group")
        WHERE t."group" NOT IN ('', 'auto');
    END IF;
END $$;

DROP FUNCTION pg_temp.pricing_selectors(jsonb);
DROP FUNCTION pg_temp.pricing_selector(text);
ALTER TABLE pricing_groups DROP COLUMN code;
COMMIT;
