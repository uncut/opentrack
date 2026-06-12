ALTER TABLE trackers ADD COLUMN IF NOT EXISTS entry_count int NOT NULL DEFAULT 0;

UPDATE trackers
SET entry_count = COALESCE(
  (SELECT count(*)::int FROM entries WHERE tracker_id = trackers.id),
  0
);
