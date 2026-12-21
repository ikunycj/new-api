-- Run once on the main PostgreSQL database with writers stopped and a verified backup.
BEGIN;
LOCK TABLE billing_group_channels IN ACCESS EXCLUSIVE MODE;

-- Zero previously excluded ordinary members but allowed forced channels.
UPDATE billing_group_channels AS member
SET enabled = FALSE
WHERE member.enabled AND COALESCE(member.weight, 0) = 0
  AND NOT EXISTS (
      SELECT 1 FROM channels AS c
      WHERE c.id = member.channel_id AND c.force_priority IS TRUE
  );

ALTER TABLE billing_group_channels DROP COLUMN weight;
COMMIT;
