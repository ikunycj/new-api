-- Main PostgreSQL database only. Stop writers and verify a restorable backup first.
-- Scheduled monitors retain their enabled state, settings and test history.
BEGIN;
ALTER TABLE channel_monitors DROP COLUMN visible;
COMMIT;
