package model

import "time"

// Parse statuses a tracker can be in. "unsupported" means the hub links to
// a resource we cannot parse (a doc, a folder) — distinct from "failed",
// which means parsing a spreadsheet broke and needs fixing.
const (
	ParseStatusNever       = "never"
	ParseStatusOK          = "ok"
	ParseStatusFailed      = "failed"
	ParseStatusUnsupported = "unsupported"
)

// Well-known parse_errors.error_type values (others hold Go error type names).
const (
	// ParseErrorTypeZeroEntrySheet flags a sheet that has plenty of source
	// rows but parsed to 0 entries — a review item, not a hard failure.
	ParseErrorTypeZeroEntrySheet = "zero_entry_sheet"
	// ParseErrorTypeHubRowSkipped records a hub row that could not become a
	// tracker, with the reason.
	ParseErrorTypeHubRowSkipped = "hub_row_skipped"
)

type Tracker struct {
	ID int64 `json:"id"`
	// SourceKey is the stable identity: Google resource + artist name.
	// HubRow is display order only and shifts when the hub sheet changes.
	SourceKey      string   `json:"source_key"`
	HubRow         int      `json:"row"`
	Name           string   `json:"tracker_name"`
	NameRaw        string   `json:"tracker_name_raw"`
	Flags          []string `json:"flags"`
	Credits        string   `json:"credits"`
	CreditURL      string   `json:"credit_url"`
	UpToDate       string   `json:"up_to_date"`
	WorkingLinks   string   `json:"working_links"`
	URL            string   `json:"url"`
	OriginalURL    string   `json:"original_url"`
	ResourceType   string   `json:"resource_type"`
	ResourceID     string   `json:"resource_id"`
	SpreadsheetID  string   `json:"spreadsheet_id"`
	GID            string   `json:"gid"`
	DuplicateOfRow *int     `json:"duplicate_of_row"`
	EntryCount     int64    `json:"entry_count,omitempty"`
	CreatedAt      string   `json:"created_at,omitempty"`
	UpdatedAt      string   `json:"updated_at,omitempty"`
	// Parse state — always present so clients can tell the user when the
	// data they are looking at is stale, partial, or absent.
	ParseStatus    string     `json:"parse_status"`
	LastParseError string     `json:"last_parse_error,omitempty"`
	LastParsedAt   *time.Time `json:"last_parsed_at,omitempty"`
	LastSeenAt     *time.Time `json:"last_seen_at,omitempty"`
	MissingFromHub bool       `json:"missing_from_hub"`
	// ImageDataURI is the base64-encoded data URI for the artist image
	// resolved at ingest time. Empty when no image is available.
	ImageDataURI string `json:"image_data_uri,omitempty"`
}

// TrackerLookup is a lean shape used for typeahead / palette UIs — never
// includes images or unnecessary metadata.
type TrackerLookup struct {
	ID         int64  `json:"id"`
	Name       string `json:"tracker_name"`
	EntryCount int64  `json:"entry_count"`
	HasImage   bool   `json:"has_image"`
}

type Sheet struct {
	ID         int64    `json:"id"`
	TrackerID  int64    `json:"tracker_id"`
	Name       string   `json:"name"`
	HeaderRow  int      `json:"header_row"`
	Columns    []string `json:"columns"`
	EntryCount int64    `json:"entry_count"`
}

type Entry struct {
	ID          int64          `json:"id"`
	TrackerID   int64          `json:"tracker_id"`
	TrackerName string         `json:"tracker_name,omitempty"`
	TrackerURL  string         `json:"tracker_url,omitempty"`
	SheetID     int64          `json:"sheet_id"`
	SheetName   string         `json:"sheet_name"`
	RowNumber   int            `json:"row_number"`
	Era         string         `json:"era,omitempty"`
	RecEra      string         `json:"rec_era,omitempty"`
	RelEra      string         `json:"rel_era,omitempty"`
	Name        string         `json:"name,omitempty"`
	Notes       string         `json:"notes,omitempty"`
	Length      string         `json:"length,omitempty"`
	FileDate    string         `json:"file_date,omitempty"`
	LeakDate    string         `json:"leak_date,omitempty"`
	Type        string         `json:"type,omitempty"`
	Portion     string         `json:"portion,omitempty"`
	Quality     string         `json:"quality,omitempty"`
	Links       []string       `json:"links"`
	Raw         map[string]any `json:"raw,omitempty"`
	Fields      map[string]any `json:"fields,omitempty"`
	LessCommon  map[string]any `json:"less_common_fields,omitempty"`
	SearchText  string         `json:"-"`
}

// EraImage is album artwork lifted from an era-divider row of a tracker
// sheet. ImageData is only populated when serving the binary; list shapes
// carry just the metadata.
type EraImage struct {
	ID        int64  `json:"id"`
	TrackerID int64  `json:"tracker_id"`
	SheetID   int64  `json:"sheet_id,omitempty"`
	Era       string `json:"era"`
	EraKey    string `json:"era_key"`
	RowNumber int    `json:"row_number,omitempty"`
	ImageData []byte `json:"-"`
	ImageMime string `json:"image_mime,omitempty"`
}

type Job struct {
	ID          int64      `json:"id"`
	Scope       string     `json:"scope"`
	TrackerID   *int64     `json:"tracker_id"`
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	RequestedAt time.Time  `json:"requested_at"`
}

type ParseError struct {
	ID          int64     `json:"id"`
	TrackerID   *int64    `json:"tracker_id"`
	TrackerName string    `json:"tracker_name"`
	Source      string    `json:"source"`
	ErrorType   string    `json:"error_type"`
	Error       string    `json:"error"`
	CreatedAt   time.Time `json:"created_at"`
}

type Page[T any] struct {
	Items  []T   `json:"items"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Total  int64 `json:"total"`
}
