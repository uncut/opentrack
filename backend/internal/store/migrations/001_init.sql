CREATE TABLE IF NOT EXISTS schema_migrations (
  version text PRIMARY KEY,
  applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS trackers (
  id bigserial PRIMARY KEY,
  hub_row integer NOT NULL UNIQUE,
  tracker_name text NOT NULL,
  tracker_name_raw text NOT NULL DEFAULT '',
  flags text[] NOT NULL DEFAULT '{}',
  credits text NOT NULL DEFAULT '',
  credit_url text NOT NULL DEFAULT '',
  up_to_date text NOT NULL DEFAULT '',
  working_links text NOT NULL DEFAULT '',
  url text NOT NULL,
  original_url text NOT NULL DEFAULT '',
  resource_type text NOT NULL DEFAULT '',
  resource_id text NOT NULL DEFAULT '',
  spreadsheet_id text NOT NULL DEFAULT '',
  gid text NOT NULL DEFAULT '',
  duplicate_of_row integer,
  raw jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sheets (
  id bigserial PRIMARY KEY,
  tracker_id bigint NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
  name text NOT NULL,
  header_row integer NOT NULL DEFAULT 0,
  columns text[] NOT NULL DEFAULT '{}',
  entry_count integer NOT NULL DEFAULT 0,
  UNIQUE (tracker_id, name)
);

CREATE TABLE IF NOT EXISTS entries (
  id bigserial PRIMARY KEY,
  tracker_id bigint NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
  sheet_id bigint NOT NULL REFERENCES sheets(id) ON DELETE CASCADE,
  sheet_name text NOT NULL,
  row_number integer NOT NULL,
  era jsonb,
  rec_era jsonb,
  rel_era jsonb,
  name jsonb,
  notes jsonb,
  length jsonb,
  file_date jsonb,
  leak_date jsonb,
  type jsonb,
  portion jsonb,
  quality jsonb,
  links text[] NOT NULL DEFAULT '{}',
  raw jsonb NOT NULL,
  fields jsonb NOT NULL,
  search_text text NOT NULL DEFAULT '',
  UNIQUE (sheet_id, row_number)
);

CREATE TABLE IF NOT EXISTS entry_links (
  id bigserial PRIMARY KEY,
  entry_id bigint NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
  url text NOT NULL
);

CREATE TABLE IF NOT EXISTS refresh_jobs (
  id bigserial PRIMARY KEY,
  scope text NOT NULL CHECK (scope IN ('global','tracker')),
  tracker_id bigint REFERENCES trackers(id) ON DELETE SET NULL,
  status text NOT NULL CHECK (status IN ('queued','running','succeeded','failed')),
  error text NOT NULL DEFAULT '',
  requested_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz
);

CREATE TABLE IF NOT EXISTS parse_errors (
  id bigserial PRIMARY KEY,
  tracker_id bigint REFERENCES trackers(id) ON DELETE SET NULL,
  tracker_name text NOT NULL DEFAULT '',
  source text NOT NULL DEFAULT '',
  error_type text NOT NULL DEFAULT '',
  error text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS trackers_name_idx ON trackers USING gin (to_tsvector('simple', tracker_name));
CREATE INDEX IF NOT EXISTS entries_search_idx ON entries USING gin (to_tsvector('simple', search_text));
CREATE INDEX IF NOT EXISTS entries_tracker_idx ON entries (tracker_id);
CREATE INDEX IF NOT EXISTS entries_filters_idx ON entries (tracker_id, sheet_name, row_number);
CREATE INDEX IF NOT EXISTS entry_links_url_idx ON entry_links (url);
CREATE INDEX IF NOT EXISTS refresh_jobs_status_idx ON refresh_jobs (status, scope, tracker_id);

