-- Run once on the main PostgreSQL database with writers stopped and a verified backup.
BEGIN;
LOCK TABLE subscription_plans IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT FROM subscription_plans
        WHERE currency IS DISTINCT FROM 'USD'
           OR price_amount IS NULL OR price_amount NOT BETWEEN 0 AND 9999
    ) THEN
        RAISE EXCEPTION 'Expected subscription plan prices in USD between 0 and 9999';
    END IF;
END $$;

-- Preserve the old wallet charge, including its upward rounding of fractional quota.
ALTER TABLE subscription_plans
    ALTER COLUMN price_amount DROP DEFAULT,
    ALTER COLUMN price_amount TYPE bigint USING ceil(price_amount * 500000)::bigint,
    DROP COLUMN currency;
ALTER TABLE subscription_plans RENAME COLUMN price_amount TO price_quota;
ALTER TABLE subscription_plans ALTER COLUMN price_quota SET DEFAULT 0;
COMMIT;
