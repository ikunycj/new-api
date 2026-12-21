-- PostgreSQL, main database only. Stop writers, verify a restorable backup, then
-- run once on a restored copy before cutover. Use psql -X -v ON_ERROR_STOP=1.
BEGIN;
LOCK TABLE options IN SHARE ROW EXCLUSIVE MODE;

-- Same DDL as CreateMainSchema for the two new GORM models.
CREATE TABLE pricing_group_strategies (
    id text PRIMARY KEY,
    definition jsonb NOT NULL
);
CREATE TABLE pricing_groups (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    group_type text NOT NULL,
    logo_type bigint NOT NULL DEFAULT 58,
    ratio double precision NOT NULL,
    enabled boolean NOT NULL,
    display_name text NOT NULL,
    remark text NOT NULL,
    sort_order bigint NOT NULL,
    retry_mode text NOT NULL,
    retry_times bigint NOT NULL,
    strategy_id text NOT NULL,
    model_allowlist jsonb,
    CONSTRAINT chk_pricing_groups_group_type CHECK (group_type IN ('normal','subscription')),
    CONSTRAINT chk_pricing_groups_ratio CHECK (ratio >= 0 AND ratio < 'Infinity')
);
CREATE UNIQUE INDEX idx_pricing_groups_name ON pricing_groups (name);

DO $migration$
DECLARE
    cfg jsonb;
    ratios jsonb;
    enabled jsonb;
    group_order jsonb;
    retry jsonb;
    routing jsonb;
    default_routing boolean;
    notices jsonb;
    labels jsonb;
    logo_types jsonb;
    allowlists jsonb;
    entry record;
BEGIN
    SELECT jsonb_object_agg("key", NULLIF(btrim(value), '')::jsonb) INTO cfg
      FROM options WHERE "key" IN (
        'GroupRatio', 'PricingGroupEnabled', 'PricingGroupOrder', 'PricingGroupRetryPolicy',
        'PricingGroupRoutingStrategy', 'PricingGroupRemark', 'PricingGroupDisplayName',
        'PricingGroupLogoType', 'PricingGroupModelAllowlist'
      );
    -- Untouched sites previously obtained these defaults from the Go snapshot.
    ratios := COALESCE(cfg->'GroupRatio', '{"default":1,"vip":1,"svip":1}'::jsonb);
    enabled := NULLIF(cfg->'PricingGroupEnabled', 'null'::jsonb);
    group_order := COALESCE(cfg->'PricingGroupOrder', '["default","vip","svip"]'::jsonb);
    retry := NULLIF(cfg->'PricingGroupRetryPolicy', '{}'::jsonb);
    routing := NULLIF(NULLIF(cfg->'PricingGroupRoutingStrategy', '{}'::jsonb), 'null'::jsonb);
    default_routing := routing IS NULL;
    notices := NULLIF(cfg->'PricingGroupRemark', 'null'::jsonb);
    labels := NULLIF(cfg->'PricingGroupDisplayName', 'null'::jsonb);
    logo_types := NULLIF(cfg->'PricingGroupLogoType', 'null'::jsonb);
    allowlists := cfg->'PricingGroupModelAllowlist';

    IF jsonb_typeof(ratios) <> 'object' OR jsonb_typeof(enabled) <> 'object'
        OR jsonb_typeof(group_order) <> 'array' OR jsonb_typeof(retry) <> 'object'
        OR jsonb_typeof(notices) <> 'object' OR jsonb_typeof(labels) <> 'object'
        OR jsonb_typeof(logo_types) <> 'object' OR jsonb_typeof(allowlists) <> 'object' THEN
        RAISE EXCEPTION 'Invalid pricing group configuration shape';
    END IF;
    IF default_routing THEN
        routing := '{"strategies":{
            "price_first":{"name":"价格优先","price_weight":65,"availability_weight":20,"load_weight":15},
            "balanced":{"name":"均衡","price_weight":40,"availability_weight":40,"load_weight":20},
            "stable":{"name":"稳定","price_weight":20,"availability_weight":60,"load_weight":20}
        }}'::jsonb;
    ELSIF jsonb_typeof(routing->'group_bindings') IS DISTINCT FROM 'object' THEN
        RAISE EXCEPTION 'Missing pricing group routing bindings';
    END IF;

    INSERT INTO pricing_group_strategies (id, definition)
        SELECT key, value FROM jsonb_each(routing->'strategies');
    IF NOT FOUND OR EXISTS (
        SELECT 1 FROM pricing_group_strategies
         WHERE id = '' OR id <> btrim(id) OR COALESCE(btrim(definition->>'name'), '') = ''
            OR jsonb_typeof(definition->'price_weight') IS DISTINCT FROM 'number'
            OR jsonb_typeof(definition->'availability_weight') IS DISTINCT FROM 'number'
            OR jsonb_typeof(definition->'load_weight') IS DISTINCT FROM 'number'
    ) THEN
        RAISE EXCEPTION 'Invalid pricing group strategy catalog';
    END IF;

    IF EXISTS (
        SELECT 1 FROM jsonb_array_elements_text(group_order) AS item(name)
        GROUP BY btrim(name) HAVING count(*) > 1 OR btrim(name) = '' OR btrim(name) IS NULL
    ) THEN
        RAISE EXCEPTION 'Invalid or duplicate pricing group in display order';
    END IF;
    FOR entry IN SELECT * FROM jsonb_each(ratios) LOOP
        IF entry.key = '' OR entry.key <> btrim(entry.key) OR jsonb_typeof(entry.value) <> 'number'
            OR (enabled IS NOT NULL AND jsonb_typeof(enabled->entry.key) IS DISTINCT FROM 'boolean')
            OR jsonb_typeof(logo_types->entry.key) NOT IN ('number', 'null')
            OR (retry IS NOT NULL AND COALESCE(retry->entry.key->>'mode', '') NOT IN ('fixed','active_channels','follow_channels'))
            OR (retry->entry.key->>'mode' = 'fixed' AND COALESCE((retry->entry.key->>'retry_times')::int, 0) NOT BETWEEN 0 AND 100)
            OR (NOT default_routing AND NOT EXISTS (
                SELECT 1 FROM pricing_group_strategies WHERE id = btrim(routing->'group_bindings'->>entry.key)
            ))
            OR (allowlists ? entry.key AND (jsonb_typeof(allowlists->entry.key) <> 'array' OR jsonb_array_length(allowlists->entry.key) = 0))
        THEN
            RAISE EXCEPTION 'Invalid or incomplete pricing group configuration for %', entry.key;
        END IF;
    END LOOP;

    -- Stale names in the old order/label maps are ignored. Unordered groups
    -- follow the explicit entries in bytewise order, as in the Go snapshot.
    INSERT INTO pricing_groups (
        name, group_type, ratio, enabled, display_name, remark, sort_order,
        retry_mode, retry_times, strategy_id, model_allowlist, logo_type
    )
    SELECT r.key, 'normal', r.value::double precision, COALESCE((enabled->>r.key)::boolean, true),
        COALESCE(btrim(labels->>r.key), ''), COALESCE(btrim(notices->>r.key), ''),
        row_number() OVER (ORDER BY o.position NULLS LAST, r.key COLLATE "C") - 1,
        CASE WHEN retry->r.key->>'mode' = 'fixed' THEN 'fixed' ELSE 'follow_channels' END,
        CASE WHEN retry->r.key->>'mode' = 'fixed' THEN COALESCE((retry->r.key->>'retry_times')::integer, 0) ELSE 0 END,
        CASE WHEN default_routing THEN 'balanced' ELSE btrim(routing->'group_bindings'->>r.key) END,
        allowlists->r.key, COALESCE(NULLIF((logo_types->>r.key)::bigint, 0), 58)
    FROM jsonb_each_text(ratios) AS r
    LEFT JOIN jsonb_array_elements_text(group_order) WITH ORDINALITY AS o(name, position)
        ON btrim(o.name) = r.key
    ORDER BY 7;

    IF (SELECT count(*) FROM pricing_groups) <> (SELECT count(*) FROM jsonb_each(ratios)) THEN
        RAISE EXCEPTION 'Pricing group migration count mismatch';
    END IF;
END
$migration$;

DELETE FROM options WHERE "key" IN (
    'GroupRatio', 'PricingGroupEnabled', 'PricingGroupOrder', 'PricingGroupRetryPolicy',
    'PricingGroupRoutingStrategy', 'PricingGroupRemark', 'PricingGroupDisplayName',
    'PricingGroupLogoType', 'PricingGroupModelAllowlist', 'group_ratio_setting.pricing_group_routing_strategy'
);

-- Existing plans must be mapped to a dedicated subscription group before sale or use.
ALTER TABLE subscription_plans
    ALTER COLUMN enabled DROP DEFAULT,
    ADD COLUMN IF NOT EXISTS pricing_group_id bigint,
    ADD COLUMN IF NOT EXISTS quota_5h bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS quota_7d bigint NOT NULL DEFAULT 0,
    DROP COLUMN IF EXISTS allow_wallet_overflow;
CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_plans_pricing_group_id ON subscription_plans (pricing_group_id);

ALTER TABLE user_subscriptions
    ADD COLUMN IF NOT EXISTS quota_5h bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS quota_7d bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS used_5h bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS used_7d bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reset_5h_at bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reset_7d_at bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_period bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS period_5h bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS period_7d bigint NOT NULL DEFAULT 0,
    DROP COLUMN IF EXISTS allow_wallet_overflow;

ALTER TABLE subscription_pre_consume_records
    ADD COLUMN IF NOT EXISTS total_period bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS period_5h bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS period_7d bigint NOT NULL DEFAULT 0;

ALTER TABLE midjourneys
    ADD COLUMN subscription_request_id text,
    ADD COLUMN token_id bigint;

-- Preserve the original groups and all existing subscription balances. An
-- unbound plan is excluded from sale until an administrator assigns it.
COMMIT;
