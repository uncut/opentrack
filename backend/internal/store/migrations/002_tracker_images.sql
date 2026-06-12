ALTER TABLE trackers ADD COLUMN IF NOT EXISTS image_data bytea;
ALTER TABLE trackers ADD COLUMN IF NOT EXISTS image_mime text NOT NULL DEFAULT '';
ALTER TABLE trackers ADD COLUMN IF NOT EXISTS image_source text NOT NULL DEFAULT '';
ALTER TABLE trackers ADD COLUMN IF NOT EXISTS image_fetched_at timestamptz;
