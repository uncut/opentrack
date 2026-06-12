package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"tracker/backend/internal/model"
)

func (s *Store) ListTrackers(ctx context.Context, limit, offset int) (model.Page[model.Tracker], error) {
	total, err := s.count(ctx, "trackers", "")
	if err != nil {
		return model.Page[model.Tracker]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, source_key, hub_row, tracker_name, tracker_name_raw, flags, credits, credit_url, up_to_date, working_links,
		       url, original_url, resource_type, resource_id, spreadsheet_id, gid, duplicate_of_row,
		       parse_status, last_parse_error, last_parsed_at, last_seen_at, missing_from_hub,
		       image_data, image_mime, entry_count
		FROM trackers t ORDER BY hub_row, t.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return model.Page[model.Tracker]{}, err
	}
	defer rows.Close()
	items, err := scanTrackers(rows)
	return model.Page[model.Tracker]{Items: items, Limit: limit, Offset: offset, Total: total}, err
}

// ListTrackersLookup returns the lean lookup shape for every tracker. Image
// data is intentionally omitted; this endpoint is sized for typeahead UIs.
func (s *Store) ListTrackersLookup(ctx context.Context) ([]model.TrackerLookup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, tracker_name, entry_count,
		       image_data IS NOT NULL AND length(image_data) > 0 AS has_image
		FROM trackers
		ORDER BY hub_row`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TrackerLookup{}
	for rows.Next() {
		var t model.TrackerLookup
		if err := rows.Scan(&t.ID, &t.Name, &t.EntryCount, &t.HasImage); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTracker(ctx context.Context, id int64) (model.Tracker, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, source_key, hub_row, tracker_name, tracker_name_raw, flags, credits, credit_url, up_to_date, working_links,
		       url, original_url, resource_type, resource_id, spreadsheet_id, gid, duplicate_of_row,
		       parse_status, last_parse_error, last_parsed_at, last_seen_at, missing_from_hub,
		       image_data, image_mime, entry_count
		FROM trackers t WHERE t.id=$1`, id)
	if err != nil {
		return model.Tracker{}, err
	}
	defer rows.Close()
	items, err := scanTrackers(rows)
	if err != nil {
		return model.Tracker{}, err
	}
	if len(items) == 0 {
		return model.Tracker{}, pgx.ErrNoRows
	}
	return items[0], nil
}

func (s *Store) ListSheets(ctx context.Context, trackerID int64) ([]model.Sheet, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, tracker_id, name, header_row, columns, entry_count FROM sheets WHERE tracker_id=$1 ORDER BY id", trackerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Sheet{}
	for rows.Next() {
		var sheet model.Sheet
		if err := rows.Scan(&sheet.ID, &sheet.TrackerID, &sheet.Name, &sheet.HeaderRow, &sheet.Columns, &sheet.EntryCount); err != nil {
			return nil, err
		}
		out = append(out, sheet)
	}
	return out, rows.Err()
}

type EntryFilters struct {
	TrackerID int64
	Query     string
	Sheet     string
	Era       string
	Type      string
	Quality   string
	HasLinks  *bool
	// IncludeRaw keeps the per-entry raw/fields maps in the response. They
	// dominate payload size and most clients only need the display fields, so
	// they are stripped unless explicitly requested.
	IncludeRaw bool
	Limit      int
	Offset     int
}

func (s *Store) ListEntries(ctx context.Context, f EntryFilters) (model.Page[model.Entry], error) {
	where, args := entryWhere(f)
	totalSQL := "SELECT count(*) FROM entries e JOIN trackers t ON t.id=e.tracker_id " + where
	var total int64
	if err := s.pool.QueryRow(ctx, totalSQL, args...).Scan(&total); err != nil {
		return model.Page[model.Entry]{}, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.tracker_id, t.tracker_name, t.url, e.sheet_id, e.sheet_name, e.row_number,
		       e.era, e.rec_era, e.rel_era, e.name, e.notes, e.length, e.file_date, e.leak_date,
		       e.type, e.portion, e.quality, e.links, e.raw, e.fields
		FROM entries e JOIN trackers t ON t.id=e.tracker_id `+where+`
		ORDER BY t.hub_row, e.sheet_id, e.row_number LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return model.Page[model.Entry]{}, err
	}
	defer rows.Close()
	items, err := scanEntries(rows)
	if !f.IncludeRaw {
		for i := range items {
			items[i].Raw = nil
			items[i].Fields = nil
		}
	}
	return model.Page[model.Entry]{Items: items, Limit: f.Limit, Offset: f.Offset, Total: total}, err
}

func (s *Store) Stats(ctx context.Context) (map[string]any, error) {
	var trackers, sheets, entries, parseErrors, failed, neverParsed, missing int64
	err := s.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM trackers),
		  (SELECT count(*) FROM sheets),
		  (SELECT count(*) FROM entries),
		  (SELECT count(*) FROM parse_errors),
		  (SELECT count(*) FROM trackers WHERE parse_status='failed'),
		  (SELECT count(*) FROM trackers WHERE parse_status='never' AND resource_type='spreadsheet'),
		  (SELECT count(*) FROM trackers WHERE missing_from_hub)`).
		Scan(&trackers, &sheets, &entries, &parseErrors, &failed, &neverParsed, &missing)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"trackers":         trackers,
		"sheets":           sheets,
		"entries":          entries,
		"parse_errors":     parseErrors,
		"failed_trackers":  failed,
		"never_parsed":     neverParsed,
		"missing_from_hub": missing,
	}, nil
}

func entryWhere(f EntryFilters) (string, []any) {
	clauses := []string{"1=1"}
	args := []any{}
	add := func(sql string, value any) {
		args = append(args, value)
		placeholder := len(args)
		count := strings.Count(sql, "%d")
		pls := make([]any, count)
		for i := range pls {
			pls[i] = placeholder
		}
		clauses = append(clauses, fmt.Sprintf(sql, pls...))
	}
	if f.TrackerID > 0 {
		add("e.tracker_id=$%d", f.TrackerID)
	}
	if f.Sheet != "" {
		add("e.sheet_name=$%d", f.Sheet)
	}
	if f.Query != "" {
		add("(e.search_text ILIKE '%%' || $%d || '%%' OR t.tracker_name ILIKE '%%' || $%d || '%%')", f.Query)
	}
	if f.Era != "" {
		add("e.era ILIKE '%%' || $%d || '%%'", f.Era)
	}
	if f.Type != "" {
		add("e.type ILIKE '%%' || $%d || '%%'", f.Type)
	}
	if f.Quality != "" {
		add("e.quality ILIKE '%%' || $%d || '%%'", f.Quality)
	}
	if f.HasLinks != nil {
		if *f.HasLinks {
			clauses = append(clauses, "array_length(e.links, 1) > 0")
		} else {
			clauses = append(clauses, "COALESCE(array_length(e.links, 1), 0) = 0")
		}
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func scanTrackers(rows pgx.Rows) ([]model.Tracker, error) {
	out := []model.Tracker{}
	for rows.Next() {
		var t model.Tracker
		var imageData []byte
		var imageMime string
		if err := rows.Scan(&t.ID, &t.SourceKey, &t.HubRow, &t.Name, &t.NameRaw, &t.Flags, &t.Credits, &t.CreditURL, &t.UpToDate, &t.WorkingLinks, &t.URL, &t.OriginalURL, &t.ResourceType, &t.ResourceID, &t.SpreadsheetID, &t.GID, &t.DuplicateOfRow, &t.ParseStatus, &t.LastParseError, &t.LastParsedAt, &t.LastSeenAt, &t.MissingFromHub, &imageData, &imageMime, &t.EntryCount); err != nil {
			return nil, err
		}
		if len(imageData) > 0 && imageMime != "" {
			t.ImageDataURI = "data:" + imageMime + ";base64," + base64.StdEncoding.EncodeToString(imageData)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetTrackerImage stores the resolved artist image. Pass nil/empty values to
// clear it.
func (s *Store) SetTrackerImage(ctx context.Context, id int64, data []byte, mime, source string) error {
	if data == nil {
		data = []byte{}
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE trackers
		SET image_data=$2, image_mime=$3, image_source=$4, image_fetched_at=now()
		WHERE id=$1`, id, data, mime, source)
	return err
}

// TrackerNeedsImage reports whether a tracker should be (re-)fetched. A
// tracker needs an image if it has never been fetched, or if the last fetch
// returned nothing AND maxAge has elapsed.
func (s *Store) TrackerNeedsImage(ctx context.Context, id int64, maxAge time.Duration) (bool, error) {
	var fetchedAt *time.Time
	var hasData bool
	err := s.pool.QueryRow(ctx, `
		SELECT image_fetched_at, image_data IS NOT NULL AND length(image_data) > 0
		FROM trackers WHERE id=$1`, id).Scan(&fetchedAt, &hasData)
	if err != nil {
		return false, err
	}
	if hasData {
		return false, nil
	}
	if fetchedAt == nil {
		return true, nil
	}
	return time.Since(*fetchedAt) > maxAge, nil
}

func scanEntries(rows pgx.Rows) ([]model.Entry, error) {
	out := []model.Entry{}
	for rows.Next() {
		var e model.Entry
		var raw, fields []byte
		if err := rows.Scan(&e.ID, &e.TrackerID, &e.TrackerName, &e.TrackerURL, &e.SheetID, &e.SheetName, &e.RowNumber, &e.Era, &e.RecEra, &e.RelEra, &e.Name, &e.Notes, &e.Length, &e.FileDate, &e.LeakDate, &e.Type, &e.Portion, &e.Quality, &e.Links, &raw, &fields); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &e.Raw); err != nil {
			return nil, fmt.Errorf("entry %d: corrupt raw json: %w", e.ID, err)
		}
		if err := json.Unmarshal(fields, &e.Fields); err != nil {
			return nil, fmt.Errorf("entry %d: corrupt fields json: %w", e.ID, err)
		}
		e.LessCommon = map[string]any{}
		for key, value := range e.Fields {
			if !canonicalEntryField(key) {
				e.LessCommon[key] = value
			}
		}
		if len(e.LessCommon) == 0 {
			e.LessCommon = nil
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func canonicalEntryField(key string) bool {
	switch key {
	case "era", "rec_era", "rel_era", "name", "notes", "length", "file_date", "leak_date", "type", "portion", "quality", "links", "raw", "row_number":
		return true
	default:
		return false
	}
}

func (s *Store) count(ctx context.Context, table, where string) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" "+where).Scan(&total)
	return total, err
}
