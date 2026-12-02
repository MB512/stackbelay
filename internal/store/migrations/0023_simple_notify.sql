-- Notifications report failed jobs only, configured by environment
-- variables (issue #56): the settings, the summary, the stack monitor and
-- the mutes are gone.
DROP TABLE notify_settings;
DROP TABLE stack_health;
ALTER TABLE stacks DROP COLUMN notify_muted;

-- The outbox holds finished jobs only again (the monitor's stack events
-- are dropped). SQLite cannot change constraints, so the table is rebuilt;
-- nothing references it.
CREATE TABLE notify_events_new (
  id         INTEGER PRIMARY KEY,
  created_at TEXT NOT NULL,
  job_id     TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE
) STRICT;
INSERT INTO notify_events_new (id, created_at, job_id)
  SELECT id, created_at, job_id FROM notify_events WHERE kind = '';
DROP TABLE notify_events;
ALTER TABLE notify_events_new RENAME TO notify_events;
