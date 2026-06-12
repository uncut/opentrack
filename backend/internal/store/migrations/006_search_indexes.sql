-- Search runs ILIKE '%q%' (queries.go entryWhere), which cannot use the
-- to_tsvector GIN indexes from 001 — every search seq-scanned entries, twice
-- per request (count + page). Trigram GIN indexes are the matching index type
-- for substring ILIKE.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS entries_search_trgm_idx
  ON entries USING gin (search_text gin_trgm_ops);
CREATE INDEX IF NOT EXISTS trackers_name_trgm_idx
  ON trackers USING gin (tracker_name gin_trgm_ops);

-- The tsvector indexes were never queried; drop the write overhead.
DROP INDEX IF EXISTS entries_search_idx;
DROP INDEX IF EXISTS trackers_name_idx;

-- The era/type/quality filters are also ILIKE substring matches.
CREATE INDEX IF NOT EXISTS entries_era_trgm_idx
  ON entries USING gin (era gin_trgm_ops);
CREATE INDEX IF NOT EXISTS entries_type_trgm_idx
  ON entries USING gin (type gin_trgm_ops);
CREATE INDEX IF NOT EXISTS entries_quality_trgm_idx
  ON entries USING gin (quality gin_trgm_ops);

-- Unindexed foreign keys: cascade deletes during refresh seq-scan the child
-- table once per deleted parent row.
CREATE INDEX IF NOT EXISTS entry_links_entry_idx ON entry_links (entry_id);
CREATE INDEX IF NOT EXISTS era_images_sheet_idx ON era_images (sheet_id);
CREATE INDEX IF NOT EXISTS parse_errors_tracker_idx ON parse_errors (tracker_id);
