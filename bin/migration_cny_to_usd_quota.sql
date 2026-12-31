\set ON_ERROR_STOP on
BEGIN;

-- The operator supplies the agreed CNY value of 1 USD.
SELECT set_config('new_api.quota_cutover_rate', :'cutover_rate', true);
DO $$
DECLARE
    rate numeric := current_setting('new_api.quota_cutover_rate')::numeric;
BEGIN
    IF rate < 1 OR rate::text IN ('NaN', 'Infinity', '-Infinity') THEN
        RAISE EXCEPTION 'Provide a finite CNY-per-USD cutover rate of at least 1';
    END IF;
    IF EXISTS (SELECT 1 FROM options WHERE "key" = 'QuotaPerUnit' AND value::numeric <> 500000) THEN
        RAISE EXCEPTION 'Expected legacy scale of 500000 quota per CNY';
    END IF;
    IF EXISTS (SELECT 1 FROM tasks WHERE coalesce(status, '') NOT IN ('SUCCESS', 'FAILURE'))
        OR EXISTS (SELECT 1 FROM midjourneys WHERE coalesce(progress, '') <> '100%' AND coalesce(status, '') NOT IN ('SUCCESS', 'FAILURE'))
        OR EXISTS (SELECT 1 FROM top_ups WHERE status = 'pending')
        OR EXISTS (SELECT 1 FROM subscription_orders WHERE status = 'pending') THEN
        RAISE EXCEPTION 'Settle tasks and reconcile pending payment orders before cutover';
    END IF;
END
$$;

-- The existing primary key makes a second cutover fail before any conversion.
INSERT INTO options ("key", value)
VALUES ('QuotaAccountingBasis', 'USD'),
       ('QuotaAccountingCutoverRate', current_setting('new_api.quota_cutover_rate'));

CREATE FUNCTION pg_temp.usd_quota(old_quota numeric) RETURNS numeric
LANGUAGE sql STABLE STRICT AS $$
    SELECT round(old_quota / current_setting('new_api.quota_cutover_rate')::numeric)
$$;

UPDATE users SET quota = pg_temp.usd_quota(quota), used_quota = pg_temp.usd_quota(used_quota),
    aff_quota = pg_temp.usd_quota(aff_quota), aff_history = pg_temp.usd_quota(aff_history);
UPDATE tokens SET remain_quota = pg_temp.usd_quota(remain_quota), used_quota = pg_temp.usd_quota(used_quota);
UPDATE channels SET used_quota = pg_temp.usd_quota(used_quota);
UPDATE checkins SET quota_awarded = pg_temp.usd_quota(quota_awarded);
UPDATE redemptions SET quota = pg_temp.usd_quota(quota);
UPDATE tasks SET quota = pg_temp.usd_quota(quota);
UPDATE midjourneys SET quota = pg_temp.usd_quota(quota);
UPDATE quota_data SET quota = pg_temp.usd_quota(quota);
-- Older settled wallet orders did not always persist the quota credited by the callback.
-- Subscription receipts store amount = 0 and do not credit the wallet.
UPDATE top_ups SET credited_quota = pg_temp.usd_quota(CASE
    WHEN credited_quota > 0 THEN credited_quota
    WHEN status = 'success' AND amount > 0 THEN
        CASE coalesce(nullif(payment_provider, ''), payment_method)
            WHEN 'stripe' THEN trunc(money::numeric * 500000)
            WHEN 'creem' THEN amount
            ELSE amount::numeric * 500000
        END
    ELSE credited_quota
END);
UPDATE subscription_plans SET
    total_amount = CASE WHEN total_amount > 0 THEN greatest(1, pg_temp.usd_quota(total_amount)) ELSE total_amount END;
UPDATE user_subscriptions SET
    amount_total = CASE WHEN amount_total > 0 THEN greatest(1, pg_temp.usd_quota(amount_total)) ELSE amount_total END,
    amount_used = pg_temp.usd_quota(amount_used);
UPDATE subscription_pre_consume_records SET pre_consumed = pg_temp.usd_quota(pre_consumed);

UPDATE affiliate_user_overrides SET inviter_reward_quota = pg_temp.usd_quota(inviter_reward_quota),
    invitee_reward_quota = pg_temp.usd_quota(invitee_reward_quota), fixed_reward_quota = pg_temp.usd_quota(fixed_reward_quota),
    maximum_reward_quota = pg_temp.usd_quota(maximum_reward_quota), minimum_transfer_quota = pg_temp.usd_quota(minimum_transfer_quota);

-- Legacy referral balances were imported into the account directly. Preserve the
-- portion outside the reward rows and round each linked reward's remainder separately.
WITH reward_balances AS (
    SELECT a.user_id,
        sum(r.actual_quota - r.adjusted_quota - r.transferred_quota) FILTER (WHERE r.status = 'pending') AS old_pending,
        sum(r.actual_quota - r.adjusted_quota - r.transferred_quota) FILTER (WHERE r.status = 'available') AS old_available,
        sum(pg_temp.usd_quota(r.actual_quota - r.adjusted_quota - r.transferred_quota)) FILTER (WHERE r.status = 'pending') AS new_pending,
        sum(pg_temp.usd_quota(r.actual_quota - r.adjusted_quota - r.transferred_quota)) FILTER (WHERE r.status = 'available') AS new_available
    FROM affiliate_quota_accounts AS a LEFT JOIN affiliate_rewards AS r
        ON r.recipient_user_id = a.user_id AND r.status IN ('pending', 'available')
    GROUP BY a.user_id
)
UPDATE affiliate_quota_accounts AS a SET
    pending_quota = pg_temp.usd_quota(a.pending_quota - coalesce(r.old_pending, 0)) + coalesce(r.new_pending, 0),
    available_quota = pg_temp.usd_quota(a.available_quota - coalesce(r.old_available, 0)) + coalesce(r.new_available, 0),
    transferred_quota = pg_temp.usd_quota(a.transferred_quota),
    lifetime_earned_quota = pg_temp.usd_quota(a.lifetime_earned_quota)
FROM reward_balances AS r WHERE r.user_id = a.user_id;

UPDATE affiliate_rewards SET fixed_reward_quota = pg_temp.usd_quota(fixed_reward_quota),
    maximum_reward_quota = pg_temp.usd_quota(maximum_reward_quota),
    actual_quota = pg_temp.usd_quota(transferred_quota) + pg_temp.usd_quota(adjusted_quota)
        + pg_temp.usd_quota(actual_quota - transferred_quota - adjusted_quota),
    transferred_quota = pg_temp.usd_quota(transferred_quota),
    adjusted_quota = pg_temp.usd_quota(adjusted_quota),
    quota_per_unit_snapshot = quota_per_unit_snapshot / current_setting('new_api.quota_cutover_rate')::numeric;
UPDATE affiliate_referrals SET cashback_rewarded_quota = pg_temp.usd_quota(cashback_rewarded_quota);
UPDATE affiliate_adjustments SET requested_quota = pg_temp.usd_quota(requested_quota),
    applied_quota = pg_temp.usd_quota(applied_quota), pending_manual_quota = pg_temp.usd_quota(pending_manual_quota);
UPDATE affiliate_quota_grants SET base_quota = pg_temp.usd_quota(base_quota), bonus_quota = pg_temp.usd_quota(bonus_quota);

UPDATE affiliate_rule_versions SET inviter_reward_quota = pg_temp.usd_quota(inviter_reward_quota),
    invitee_reward_quota = pg_temp.usd_quota(invitee_reward_quota), fixed_reward_quota = pg_temp.usd_quota(fixed_reward_quota),
    maximum_reward_quota = pg_temp.usd_quota(maximum_reward_quota), minimum_transfer_quota = pg_temp.usd_quota(minimum_transfer_quota);
UPDATE affiliate_quota_ledgers SET amount_quota = pg_temp.usd_quota(amount_quota),
    pending_delta_quota = pg_temp.usd_quota(pending_delta_quota), available_delta_quota = pg_temp.usd_quota(available_delta_quota),
    transferred_delta_quota = pg_temp.usd_quota(transferred_delta_quota), pending_balance_quota = pg_temp.usd_quota(pending_balance_quota),
    available_balance_quota = pg_temp.usd_quota(available_balance_quota), transferred_balance_quota = pg_temp.usd_quota(transferred_balance_quota);
UPDATE affiliate_balance_transfers SET amount_quota = pg_temp.usd_quota(amount_quota),
    affiliate_balance_before = pg_temp.usd_quota(affiliate_balance_before),
    affiliate_balance_after = pg_temp.usd_quota(affiliate_balance_after),
    user_quota_before = pg_temp.usd_quota(user_quota_before), user_quota_after = pg_temp.usd_quota(user_quota_after);
UPDATE affiliate_cash_transfers SET credited_quota = pg_temp.usd_quota(credited_quota),
    user_quota_before = pg_temp.usd_quota(user_quota_before), user_quota_after = pg_temp.usd_quota(user_quota_after);

UPDATE users
SET setting = jsonb_set(setting::jsonb, '{quota_warning_threshold}',
    to_jsonb(pg_temp.usd_quota((setting::jsonb ->> 'quota_warning_threshold')::numeric)))::text
WHERE nullif(btrim(setting), '') IS NOT NULL
    AND jsonb_typeof(setting::jsonb -> 'quota_warning_threshold') = 'number';

UPDATE options SET value = pg_temp.usd_quota(value::numeric)::text
WHERE "key" IN ('QuotaForNewUser', 'QuotaRemindThreshold', 'PreConsumedQuota',
    'checkin_setting.min_quota', 'checkin_setting.max_quota',
    'affiliate_setting.inviter_reward_quota', 'affiliate_setting.invitee_reward_quota',
    'affiliate_setting.fixed_reward_quota', 'affiliate_setting.maximum_reward_quota',
    'affiliate_setting.minimum_transfer_quota');

INSERT INTO options ("key", value)
VALUES ('USDExchangeRate', current_setting('new_api.quota_cutover_rate'))
ON CONFLICT ("key") DO UPDATE SET value = EXCLUDED.value;
DELETE FROM options WHERE "key" = 'BillingUSDToCNYRate';

COMMIT;
