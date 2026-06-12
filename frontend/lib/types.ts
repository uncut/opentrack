export type Paginated<T> = {
  items: T[];
  limit: number;
  offset: number;
  total: number;
};

export type TrackerLookup = {
  id: number;
  tracker_name: string;
  entry_count: number;
  has_image: boolean;
};

export type ParseStatus = "never" | "ok" | "failed" | "unsupported";

export type Tracker = {
  id: number;
  /** Stable identity (Google resource + name). `row` is display order only. */
  source_key?: string;
  row?: number;
  tracker_name: string;
  tracker_name_raw?: string;
  flags?: string[] | null;
  credits?: string;
  credit_url?: string;
  up_to_date?: string;
  working_links?: string;
  url?: string;
  original_url?: string;
  resource_type?: string;
  resource_id?: string;
  spreadsheet_id?: string;
  gid?: string;
  duplicate_of_row?: number | null;
  entry_count?: number;
  parse_status: ParseStatus;
  last_parse_error?: string;
  last_parsed_at?: string;
  last_seen_at?: string;
  missing_from_hub: boolean;
  image_data_uri?: string;
};

export type Sheet = {
  id: number;
  tracker_id: number;
  name: string;
  header_row?: number;
  columns?: string[] | null;
  entry_count?: number;
};

// Display fields are normalized to plain strings at ingest time by the
// backend (data format v2) — no more guessing what type a cell holds. The
// original cell values are preserved in `raw`.
export type Entry = {
  id: number;
  tracker_id: number;
  tracker_name?: string;
  tracker_url?: string;
  sheet_id?: number;
  sheet_name?: string;
  row_number?: number;
  era?: string;
  rec_era?: string;
  rel_era?: string;
  name?: string;
  notes?: string;
  length?: string;
  file_date?: string;
  leak_date?: string;
  type?: string;
  portion?: string;
  quality?: string;
  links?: string[] | null;
  /** Only present with `include=raw`; list endpoints omit these by default. */
  raw?: Record<string, unknown>;
  fields?: Record<string, unknown>;
  less_common_fields?: Record<string, unknown> | null;
};

export type Stats = {
  trackers?: number;
  sheets?: number;
  entries?: number;
  parse_errors?: number;
  failed_trackers?: number;
  never_parsed?: number;
  missing_from_hub?: number;
};

// Album artwork lifted from an era-divider row of a tracker sheet.
export type EraImage = {
  era: string;
  /** Lowercased era — match against entry eras lowercased. */
  era_key: string;
  image_id: number;
  image_url: string;
};

export type ParseError = {
  id: number;
  tracker_id: number | null;
  tracker_name: string;
  source: string;
  error_type: string;
  error: string;
  created_at: string;
};

export type JobStatus = "queued" | "running" | "succeeded" | "failed";
export type JobScope = "global" | "tracker";

export type Job = {
  id: number;
  scope: JobScope;
  tracker_id: number | null;
  status: JobStatus;
  error?: string;
  requested_at: string;
  started_at?: string;
  finished_at?: string;
};

export type EntryFilters = {
  q?: string;
  tracker_id?: number;
  /** Exact sheet name within a tracker. */
  sheet?: string;
  era?: string;
  type?: string;
  quality?: string;
  has_links?: boolean;
  limit?: number;
  offset?: number;
};
