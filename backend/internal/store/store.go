package store

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tracker/backend/internal/model"
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
		  version text PRIMARY KEY,
		  applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		version := strings.TrimSuffix(name, filepath.Ext(name))
		var exists bool
		_ = s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=$1)", version).Scan(&exists)
		if exists {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES($1)", version); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) HasCatalog(ctx context.Context) (bool, error) {
	var count int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM trackers").Scan(&count)
	return count > 0, err
}

// UpsertTracker matches on source_key — the stable resource+name identity —
// never on hub_row, which is just the tracker's current position in the hub
// sheet and shifts when rows are added or removed.
func (s *Store) UpsertTracker(ctx context.Context, tracker model.Tracker, raw map[string]any) (int64, error) {
	if tracker.SourceKey == "" {
		return 0, fmt.Errorf("tracker %q has empty source_key", tracker.Name)
	}
	rawJSON, err := json.Marshal(raw)
	if err != nil {
		return 0, fmt.Errorf("marshal tracker raw for %q: %w", tracker.Name, err)
	}
	var id int64
	err = s.pool.QueryRow(ctx, `
		INSERT INTO trackers (
		  source_key, hub_row, tracker_name, tracker_name_raw, flags, credits, credit_url, up_to_date, working_links,
		  url, original_url, resource_type, resource_id, spreadsheet_id, gid, duplicate_of_row, raw,
		  last_seen_at, missing_from_hub, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now(),false,now())
		ON CONFLICT (source_key) DO UPDATE SET
		  hub_row=EXCLUDED.hub_row, tracker_name=EXCLUDED.tracker_name, tracker_name_raw=EXCLUDED.tracker_name_raw,
		  flags=EXCLUDED.flags, credits=EXCLUDED.credits, credit_url=EXCLUDED.credit_url, up_to_date=EXCLUDED.up_to_date,
		  working_links=EXCLUDED.working_links, url=EXCLUDED.url, original_url=EXCLUDED.original_url,
		  resource_type=EXCLUDED.resource_type, resource_id=EXCLUDED.resource_id, spreadsheet_id=EXCLUDED.spreadsheet_id,
		  gid=EXCLUDED.gid, duplicate_of_row=EXCLUDED.duplicate_of_row, raw=EXCLUDED.raw,
		  last_seen_at=now(), missing_from_hub=false, updated_at=now()
		RETURNING id`,
		tracker.SourceKey, tracker.HubRow, tracker.Name, tracker.NameRaw, tracker.Flags, tracker.Credits,
		tracker.CreditURL, tracker.UpToDate, tracker.WorkingLinks, tracker.URL, tracker.OriginalURL,
		tracker.ResourceType, tracker.ResourceID, tracker.SpreadsheetID, tracker.GID, tracker.DuplicateOfRow, rawJSON,
	).Scan(&id)
	return id, err
}

// MarkMissingFromHub flags every tracker NOT in seenIDs as gone from the hub
// sheet. Such trackers keep their data (deep links still work) but the UI
// can say the hub no longer lists them.
func (s *Store) MarkMissingFromHub(ctx context.Context, seenIDs []int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE trackers SET missing_from_hub = NOT (id = ANY($1))
		WHERE missing_from_hub <> (NOT (id = ANY($1)))`, seenIDs)
	return err
}

// SetParseStatus records the outcome of the latest parse attempt for a
// tracker so failures are visible instead of silently serving stale data.
func (s *Store) SetParseStatus(ctx context.Context, id int64, status, parseErr string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE trackers SET parse_status=$2, last_parse_error=$3,
		  last_parsed_at = CASE WHEN $2 IN ('ok','failed') THEN now() ELSE last_parsed_at END
		WHERE id=$1`, id, status, parseErr)
	return err
}

func (s *Store) ReplaceParsedTracker(ctx context.Context, trackerID int64, sheets []model.Sheet, entriesBySheet map[string][]model.Entry, eraImagesBySheet map[string][]model.EraImage) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// era_images cascade from sheets, so this clears them too.
	if _, err := tx.Exec(ctx, "DELETE FROM sheets WHERE tracker_id=$1", trackerID); err != nil {
		return err
	}
	totalEntries := 0
	for _, sheet := range sheets {
		var sheetID int64
		columns := sheet.Columns
		if columns == nil {
			columns = []string{}
		}
		count := len(entriesBySheet[sheet.Name])
		totalEntries += count
		if err := tx.QueryRow(ctx, `
			INSERT INTO sheets (tracker_id, name, header_row, columns, entry_count)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			trackerID, sheet.Name, sheet.HeaderRow, columns, count,
		).Scan(&sheetID); err != nil {
			return err
		}
		if err := insertEntries(ctx, tx, trackerID, sheetID, sheet.Name, entriesBySheet[sheet.Name]); err != nil {
			return err
		}
		for _, image := range eraImagesBySheet[sheet.Name] {
			if len(image.ImageData) == 0 || image.ImageMime == "" || image.Era == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO era_images (tracker_id, sheet_id, era, era_key, row_number, image_data, image_mime)
				VALUES ($1,$2,$3,$4,$5,$6,$7)`,
				trackerID, sheetID, image.Era, strings.ToLower(strings.TrimSpace(image.Era)), image.RowNumber, image.ImageData, image.ImageMime,
			); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE trackers SET entry_count=$1 WHERE id=$2", totalEntries, trackerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListEraImages returns era artwork metadata for a tracker (no image bytes).
// One image per era_key: the first sheet/row that defined it wins.
func (s *Store) ListEraImages(ctx context.Context, trackerID int64) ([]model.EraImage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (era_key) id, tracker_id, sheet_id, era, era_key, row_number, image_mime
		FROM era_images WHERE tracker_id=$1
		ORDER BY era_key, id`, trackerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.EraImage{}
	for rows.Next() {
		var image model.EraImage
		if err := rows.Scan(&image.ID, &image.TrackerID, &image.SheetID, &image.Era, &image.EraKey, &image.RowNumber, &image.ImageMime); err != nil {
			return nil, err
		}
		out = append(out, image)
	}
	return out, rows.Err()
}

// GetEraImage returns one era image including its bytes.
func (s *Store) GetEraImage(ctx context.Context, id int64) (model.EraImage, error) {
	var image model.EraImage
	err := s.pool.QueryRow(ctx, `
		SELECT id, tracker_id, era, era_key, image_data, image_mime
		FROM era_images WHERE id=$1`, id).
		Scan(&image.ID, &image.TrackerID, &image.Era, &image.EraKey, &image.ImageData, &image.ImageMime)
	return image, err
}

func insertEntries(ctx context.Context, tx pgx.Tx, trackerID, sheetID int64, sheetName string, entries []model.Entry) error {
	if len(entries) == 0 {
		return nil
	}
	rows := make([][]any, 0, len(entries))
	for _, entry := range entries {
		row, err := entryCopyRow(trackerID, sheetID, sheetName, entry)
		if err != nil {
			return fmt.Errorf("sheet %q row %d: %w", sheetName, entry.RowNumber, err)
		}
		rows = append(rows, row)
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"entries"}, []string{
		"tracker_id", "sheet_id", "sheet_name", "row_number", "era", "rec_era", "rel_era", "name", "notes", "length",
		"file_date", "leak_date", "type", "portion", "quality", "links", "raw", "fields", "search_text",
	}, pgx.CopyFromRows(rows))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO entry_links(entry_id, url)
		SELECT e.id, link.url
		FROM entries e
		CROSS JOIN LATERAL unnest(e.links) AS link(url)
		WHERE e.sheet_id=$1`, sheetID)
	return err
}

func entryCopyRow(trackerID, sheetID int64, sheetName string, entry model.Entry) ([]any, error) {
	links := entry.Links
	if links == nil {
		links = []string{}
	}
	if entry.Raw == nil {
		entry.Raw = map[string]any{}
	}
	if entry.Fields == nil {
		entry.Fields = map[string]any{}
	}
	rawJSON, err := json.Marshal(entry.Raw)
	if err != nil {
		return nil, fmt.Errorf("marshal raw: %w", err)
	}
	fieldsJSON, err := json.Marshal(entry.Fields)
	if err != nil {
		return nil, fmt.Errorf("marshal fields: %w", err)
	}
	return []any{
		trackerID, sheetID, sheetName, entry.RowNumber,
		entry.Era, entry.RecEra, entry.RelEra, entry.Name,
		entry.Notes, entry.Length, entry.FileDate, entry.LeakDate,
		entry.Type, entry.Portion, entry.Quality, links,
		string(rawJSON), string(fieldsJSON), buildSearchText(entry),
	}, nil
}

func buildSearchText(entry model.Entry) string {
	parts := []string{}
	for _, value := range entry.Fields {
		switch v := value.(type) {
		case string:
			parts = append(parts, v)
		case []string:
			parts = append(parts, strings.Join(v, " "))
		}
	}
	for key, value := range entry.Raw {
		parts = append(parts, key, fmt.Sprint(value))
	}
	return strings.Join(parts, " ")
}
