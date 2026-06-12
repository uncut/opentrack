-- Album artwork found on era-divider rows in tracker sheets. Replaced on
-- every refresh via the sheets cascade (sheet rows are deleted and
-- re-inserted, taking their images with them).
CREATE TABLE IF NOT EXISTS era_images (
  id bigserial PRIMARY KEY,
  tracker_id bigint NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
  sheet_id bigint NOT NULL REFERENCES sheets(id) ON DELETE CASCADE,
  era text NOT NULL,
  -- era_key is the lowercased era used for grouping; matches how the
  -- frontend groups entries into era sections.
  era_key text NOT NULL,
  row_number integer NOT NULL DEFAULT 0,
  image_data bytea NOT NULL,
  image_mime text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS era_images_tracker_idx ON era_images (tracker_id, era_key);
