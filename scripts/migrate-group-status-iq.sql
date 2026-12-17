-- PostgreSQL main database upgrade for group-status IQ test ownership.
-- Run once after verifying a restorable backup and stopping application writers.
BEGIN;
ALTER TABLE channel_iq_test_runs
    ADD COLUMN IF NOT EXISTS monitor_id bigint;
CREATE INDEX IF NOT EXISTS idx_group_iq_latest
    ON channel_iq_test_runs (monitor_id, test_model, completed_at DESC, id DESC);
COMMIT;
