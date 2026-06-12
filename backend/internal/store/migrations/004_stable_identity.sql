-- Data format v2.
--
-- Tracker identity used to be hub_row — the row POSITION in the hub
-- spreadsheet. When the hub sheet inserted or deleted a row, every artist
-- below it shifted and the upsert overwrote existing tracker ids with a
-- different artist's metadata while keeping the old entries attached.
-- Identity is now source_key: the Google resource id (or normalized URL)
-- plus the artist name — stable across hub reordering.
--
-- Also adds explicit per-tracker parse state (never/ok/failed/unsupported,
-- last error, timestamps) so failures surface instead of silently serving
-- stale or empty data, and converts entry display fields from
-- guess-the-type jsonb to plain text.

-- 1. Entry display fields: jsonb -> text, normalized at ingest from now on.
ALTER TABLE entries
  ALTER COLUMN era       TYPE text USING COALESCE(era #>> '{}', ''),
  ALTER COLUMN rec_era   TYPE text USING COALESCE(rec_era #>> '{}', ''),
  ALTER COLUMN rel_era   TYPE text USING COALESCE(rel_era #>> '{}', ''),
  ALTER COLUMN name      TYPE text USING COALESCE(name #>> '{}', ''),
  ALTER COLUMN notes     TYPE text USING COALESCE(notes #>> '{}', ''),
  ALTER COLUMN length    TYPE text USING COALESCE(length #>> '{}', ''),
  ALTER COLUMN file_date TYPE text USING COALESCE(file_date #>> '{}', ''),
  ALTER COLUMN leak_date TYPE text USING COALESCE(leak_date #>> '{}', ''),
  ALTER COLUMN type      TYPE text USING COALESCE(type #>> '{}', ''),
  ALTER COLUMN portion   TYPE text USING COALESCE(portion #>> '{}', ''),
  ALTER COLUMN quality   TYPE text USING COALESCE(quality #>> '{}', '');

ALTER TABLE entries
  ALTER COLUMN era       SET DEFAULT '', ALTER COLUMN era       SET NOT NULL,
  ALTER COLUMN rec_era   SET DEFAULT '', ALTER COLUMN rec_era   SET NOT NULL,
  ALTER COLUMN rel_era   SET DEFAULT '', ALTER COLUMN rel_era   SET NOT NULL,
  ALTER COLUMN name      SET DEFAULT '', ALTER COLUMN name      SET NOT NULL,
  ALTER COLUMN notes     SET DEFAULT '', ALTER COLUMN notes     SET NOT NULL,
  ALTER COLUMN length    SET DEFAULT '', ALTER COLUMN length    SET NOT NULL,
  ALTER COLUMN file_date SET DEFAULT '', ALTER COLUMN file_date SET NOT NULL,
  ALTER COLUMN leak_date SET DEFAULT '', ALTER COLUMN leak_date SET NOT NULL,
  ALTER COLUMN type      SET DEFAULT '', ALTER COLUMN type      SET NOT NULL,
  ALTER COLUMN portion   SET DEFAULT '', ALTER COLUMN portion   SET NOT NULL,
  ALTER COLUMN quality   SET DEFAULT '', ALTER COLUMN quality   SET NOT NULL;

UPDATE entries SET era = '' WHERE era = 'null';
UPDATE entries SET rec_era = '' WHERE rec_era = 'null';
UPDATE entries SET rel_era = '' WHERE rel_era = 'null';
UPDATE entries SET name = '' WHERE name = 'null';
UPDATE entries SET notes = '' WHERE notes = 'null';
UPDATE entries SET length = '' WHERE length = 'null';
UPDATE entries SET file_date = '' WHERE file_date = 'null';
UPDATE entries SET leak_date = '' WHERE leak_date = 'null';
UPDATE entries SET type = '' WHERE type = 'null';
UPDATE entries SET portion = '' WHERE portion = 'null';
UPDATE entries SET quality = '' WHERE quality = 'null';

-- 2. Stable tracker identity. Must mirror parser.SourceKey in Go.
ALTER TABLE trackers ADD COLUMN IF NOT EXISTS source_key text;

UPDATE trackers SET source_key =
  CASE
    WHEN resource_type = 'spreadsheet' AND resource_id <> ''
      THEN 'spreadsheet:' || resource_id || CASE WHEN gid <> '' THEN ':' || gid ELSE '' END
    WHEN resource_type = 'document' AND resource_id <> ''
      THEN 'document:' || resource_id
    ELSE 'url:' || url
  END || '|' || lower(tracker_name);

-- Rows sharing a source_key are true duplicates (same name, same source):
-- keep the oldest, drop the rest (entries cascade).
DELETE FROM trackers a USING trackers b
  WHERE a.source_key = b.source_key AND a.id > b.id;

ALTER TABLE trackers ALTER COLUMN source_key SET NOT NULL;
ALTER TABLE trackers ADD CONSTRAINT trackers_source_key_key UNIQUE (source_key);

-- hub_row is display order only now; it may legitimately repeat briefly
-- while the hub reshuffles.
ALTER TABLE trackers DROP CONSTRAINT IF EXISTS trackers_hub_row_key;

-- 3. Explicit parse state.
ALTER TABLE trackers
  ADD COLUMN IF NOT EXISTS parse_status text NOT NULL DEFAULT 'never'
    CHECK (parse_status IN ('never','ok','failed','unsupported')),
  ADD COLUMN IF NOT EXISTS last_parse_error text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS last_parsed_at timestamptz,
  ADD COLUMN IF NOT EXISTS last_seen_at timestamptz,
  ADD COLUMN IF NOT EXISTS missing_from_hub boolean NOT NULL DEFAULT false;

UPDATE trackers SET
  last_seen_at = updated_at,
  parse_status = CASE
    WHEN resource_type <> 'spreadsheet' THEN 'unsupported'
    WHEN entry_count > 0 THEN 'ok'
    ELSE 'never'
  END,
  last_parsed_at = CASE WHEN resource_type = 'spreadsheet' AND entry_count > 0 THEN updated_at END;

-- 4. Existing entries may be attached to the wrong tracker (the old
-- positional upserts shifted metadata under them). Queue a full refresh so
-- everything re-parses against the stable keys.
INSERT INTO refresh_jobs(scope, status) VALUES ('global', 'queued');
