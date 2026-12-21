-- Only for the intermediate multi-group schema, with writers stopped and backup verified.
-- In the same connection set migration.subscription_groups to a JSON object mapping
-- each multi-group plan ID to one of its current group IDs before running this script.
BEGIN;
LOCK TABLE subscription_plans, subscription_plan_groups, pricing_groups, user_subscriptions IN ACCESS EXCLUSIVE MODE;
ALTER TABLE subscription_plans ADD COLUMN pricing_group_id bigint;

WITH selected AS (
    SELECT plan_id, CASE WHEN count(*) = 1 THEN min(pricing_group_id)
        ELSE (current_setting('migration.subscription_groups', true)::jsonb ->> plan_id::text)::bigint
        END AS group_id
    FROM subscription_plan_groups GROUP BY plan_id
)
UPDATE subscription_plans p SET pricing_group_id = s.group_id
FROM selected s WHERE p.id = s.plan_id;

DO $$
BEGIN
    IF EXISTS (
        SELECT FROM subscription_plan_groups b
        LEFT JOIN subscription_plans p ON p.id = b.plan_id
        WHERE NOT EXISTS (
            SELECT FROM subscription_plan_groups keep
            JOIN pricing_groups g ON g.id = keep.pricing_group_id
            WHERE keep.plan_id = p.id AND keep.pricing_group_id = p.pricing_group_id
              AND g.group_type = 'subscription' AND g.deleted_at IS NULL
        )
    ) THEN
        RAISE EXCEPTION 'Every bound plan needs a valid subscription group. Set explicit choices for multi-group plans in migration.subscription_groups';
    END IF;
END $$;

-- Keep the tighter nonzero cap for the retained group. PostgreSQL LEAST ignores NULL.
CREATE FUNCTION pg_temp.single_group_limits(rules jsonb, group_id bigint, short_cap bigint, week_cap bigint)
RETURNS TABLE (new_rules jsonb, new_short bigint, new_week bigint)
LANGUAGE sql AS $$
    SELECT jsonb_agg(rule ORDER BY pos) FILTER (WHERE rule->>'scope' <> 'group'),
        coalesce(least(nullif(short_cap,0), min(nullif((rule->>'quota_5h')::bigint,0))
            FILTER (WHERE rule->>'scope' = 'group' AND rule->>'target' = group_id::text)),0),
        coalesce(least(nullif(week_cap,0), min(nullif((rule->>'quota_7d')::bigint,0))
            FILTER (WHERE rule->>'scope' = 'group' AND rule->>'target' = group_id::text)),0)
    FROM jsonb_array_elements(rules) WITH ORDINALITY AS items(rule,pos)
$$;

UPDATE subscription_plans p SET (quota_limits,quota_5h,quota_7d) =
    (SELECT * FROM pg_temp.single_group_limits(p.quota_limits,p.pricing_group_id,p.quota_5h,p.quota_7d))
WHERE p.quota_limits @> '[{"scope":"group"}]';

-- Where a plan window was unlimited, only its group counter recorded the usage.
UPDATE user_subscriptions u SET
    (quota_limits,quota_5h,quota_7d) =
        (SELECT * FROM pg_temp.single_group_limits(u.quota_limits,p.pricing_group_id,u.quota_5h,u.quota_7d)),
    used_5h = CASE WHEN u.quota_5h = 0 THEN coalesce((SELECT (r->>'used_5h')::bigint
        FROM jsonb_array_elements(u.quota_limits) r WHERE r->>'scope'='group' AND r->>'target'=p.pricing_group_id::text),u.used_5h) ELSE u.used_5h END,
    used_7d = CASE WHEN u.quota_7d = 0 THEN coalesce((SELECT (r->>'used_7d')::bigint
        FROM jsonb_array_elements(u.quota_limits) r WHERE r->>'scope'='group' AND r->>'target'=p.pricing_group_id::text),u.used_7d) ELSE u.used_7d END
FROM subscription_plans p WHERE p.id = u.plan_id AND u.quota_limits @> '[{"scope":"group"}]';

CREATE UNIQUE INDEX idx_subscription_plans_pricing_group_id ON subscription_plans (pricing_group_id);
DROP TABLE subscription_plan_groups;
COMMIT;
