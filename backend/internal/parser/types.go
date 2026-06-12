package parser

type Cell struct {
	Value     any
	Hyperlink string
	// ImageData/ImageMime hold an image anchored to this cell (xlsx path,
	// extracted from the workbook's drawing parts). ImageURL holds the
	// <img src> when the sheet was scraped from htmlview instead.
	ImageData []byte
	ImageMime string
	ImageURL  string
	// ImageLoad lazily decompresses an image anchored to this cell. Workbooks
	// stuffed with album art (hundreds of MB across a tracker) must not be
	// read up front — only the handful that become era artwork get loaded.
	// Returns nil data when the bytes turn out not to be a usable image.
	ImageLoad func() (data []byte, mime string)
}

type Sheet struct {
	Name string
	Rows [][]Cell
}

type ParsedWorkbook struct {
	Source     string        `json:"source"`
	SheetCount int           `json:"sheet_count"`
	EntryCount int           `json:"entry_count"`
	Sheets     []ParsedSheet `json:"sheets"`
	Entries    []ParsedEntry `json:"entries"`
}

type ParsedSheet struct {
	Name       string   `json:"name"`
	HeaderRow  int      `json:"header_row"`
	Columns    []string `json:"columns"`
	EntryCount int      `json:"entry_count"`
	// SourceRows is the number of non-empty rows in the source sheet —
	// kept so a sheet that clearly has content but parsed to 0 entries can
	// be flagged for review instead of silently vanishing.
	SourceRows int `json:"source_rows"`
	// SkipReason is set when the sheet was skipped on purpose (e.g. form
	// responses); such sheets are not parse failures.
	SkipReason string        `json:"skip_reason,omitempty"`
	Entries    []ParsedEntry `json:"entries"`
	// EraImages are album covers found on era-divider rows: the divider is
	// dropped as an entry, but its image becomes the era's artwork.
	EraImages []EraImage `json:"era_images,omitempty"`
}

// EraImage is an image found on an era/album divider row, keyed by the era
// its section uses. Exactly one of Data or URL is set: Data when the image
// was embedded in the workbook (xlsx), URL when it came from htmlview and
// still needs downloading.
type EraImage struct {
	Era       string `json:"era"`
	SourceRow int    `json:"source_row"`
	Mime      string `json:"mime,omitempty"`
	URL       string `json:"url,omitempty"`
	Data      []byte `json:"-"`
}

type ParsedEntry map[string]any

type HubResult struct {
	Source   map[string]any `json:"source"`
	Counts   map[string]int `json:"counts"`
	Trackers []HubTracker   `json:"trackers"`
	Skipped  []HubSkip      `json:"skipped"`
}

// HubSkip is a hub row that was not turned into a tracker, with the reason
// why — so misformatted rows surface instead of vanishing.
type HubSkip struct {
	Row    int    `json:"row"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type HubTracker struct {
	Row            int      `json:"row"`
	SourceKey      string   `json:"source_key"`
	TrackerName    string   `json:"tracker_name"`
	TrackerNameRaw string   `json:"tracker_name_raw"`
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
}
