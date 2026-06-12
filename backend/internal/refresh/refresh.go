package refresh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"tracker/backend/internal/config"
	"tracker/backend/internal/imagefetch"
	"tracker/backend/internal/model"
	"tracker/backend/internal/parser"
	"tracker/backend/internal/safehttp"
	"tracker/backend/internal/store"
)

type Refresher struct {
	store  *store.Store
	cfg    config.Config
	log    *slog.Logger
	client *http.Client
}

func New(store *store.Store, cfg config.Config, log *slog.Logger) *Refresher {
	return &Refresher{
		store:  store,
		cfg:    cfg,
		log:    log,
		client: safehttp.NewClient(cfg.RequestTimeout),
	}
}

func (r *Refresher) EnsureFirstBoot(ctx context.Context) error {
	hasCatalog, err := r.store.HasCatalog(ctx)
	if err != nil {
		return err
	}
	if hasCatalog {
		return nil
	}
	_, err = r.store.EnqueueJob(ctx, "global", nil)
	return err
}

func (r *Refresher) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.RefreshInterval)
	defer ticker.Stop()
	for {
		r.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := r.store.EnqueueJob(ctx, "global", nil); err != nil {
				r.log.Warn("enqueue global refresh", "error", err)
			}
		case <-time.After(2 * time.Second):
		}
	}
}

func (r *Refresher) EnqueueGlobal(ctx context.Context) (model.Job, error) {
	return r.store.EnqueueJob(ctx, "global", nil)
}

func (r *Refresher) EnqueueTracker(ctx context.Context, trackerID int64) (model.Job, error) {
	return r.store.EnqueueJob(ctx, "tracker", &trackerID)
}

func (r *Refresher) drain(ctx context.Context) {
	for {
		job, err := r.store.NextQueuedJob(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		if err != nil {
			r.log.Warn("next refresh job", "error", err)
			return
		}
		r.runJob(ctx, job)
	}
}

func (r *Refresher) runJob(ctx context.Context, job model.Job) {
	defer func() {
		if recovered := recover(); recovered != nil {
			// Log the full stack server-side; persist only a generic message so
			// stack traces don't surface through the job API.
			r.log.Error("refresh job panicked", "id", job.ID, "panic", recovered, "stack", string(debug.Stack()))
			_ = r.store.FinishJob(context.Background(), job.ID, "failed", "internal error during refresh")
		}
	}()
	r.log.Info("refresh job started", "id", job.ID, "scope", job.Scope, "tracker_id", job.TrackerID)
	var err error
	switch job.Scope {
	case "global":
		err = r.refreshGlobal(ctx)
	case "tracker":
		if job.TrackerID == nil {
			err = fmt.Errorf("tracker refresh job missing tracker_id")
		} else {
			err = r.refreshOne(ctx, *job.TrackerID)
		}
	default:
		err = fmt.Errorf("unknown refresh scope %q", job.Scope)
	}
	if err != nil {
		r.log.Warn("refresh job failed", "id", job.ID, "error", err)
		_ = r.store.FinishJob(ctx, job.ID, "failed", err.Error())
		return
	}
	_ = r.store.FinishJob(ctx, job.ID, "succeeded", "")
}

func (r *Refresher) refreshGlobal(ctx context.Context) error {
	data, err := parser.DownloadGoogleXLSX(ctx, r.client, r.cfg.TrackerHubURL)
	if err != nil {
		return err
	}
	hub, err := parser.ExtractHub(data, r.cfg.TrackerHubURL)
	if err != nil {
		return err
	}
	// Re-evaluate hub-row skips from scratch each refresh: every skipped row
	// is recorded with its reason so misformatted rows are fixable instead of
	// silently vanishing from the index.
	if err := r.store.ClearHubParseErrors(ctx); err != nil {
		return err
	}
	for _, skip := range hub.Skipped {
		_ = r.store.AddParseError(ctx, model.ParseError{
			TrackerName: skip.Name,
			Source:      "hub",
			ErrorType:   model.ParseErrorTypeHubRowSkipped,
			Error:       fmt.Sprintf("hub row %d skipped: %s", skip.Row, skip.Reason),
		})
	}
	type task struct {
		id     int64
		name   string
		source string
		hubRow int
	}
	tasks := []task{}
	seenIDs := []int64{}
	for _, hubTracker := range hub.Trackers {
		tracker, raw := trackerFromHub(hubTracker)
		id, err := r.store.UpsertTracker(ctx, tracker, raw)
		if err != nil {
			return fmt.Errorf("upsert tracker %q (hub row %d): %w", hubTracker.TrackerName, hubTracker.Row, err)
		}
		seenIDs = append(seenIDs, id)
		if hubTracker.ResourceType != "spreadsheet" {
			_ = r.store.SetParseStatus(ctx, id, model.ParseStatusUnsupported,
				fmt.Sprintf("hub links to a %s, not a spreadsheet — cannot parse entries", hubTracker.ResourceType))
			continue
		}
		tasks = append(tasks, task{id: id, name: hubTracker.TrackerName, source: hubTracker.URL, hubRow: hubTracker.Row})
	}
	// Flag trackers the hub no longer lists. They keep their data and ids
	// (deep links still resolve) but the UI can say they are orphaned.
	if err := r.store.MarkMissingFromHub(ctx, seenIDs); err != nil {
		return err
	}

	workerCount := r.cfg.RefreshWorkers
	if workerCount < 1 {
		workerCount = 8
	}
	if workerCount > len(tasks) && len(tasks) > 0 {
		workerCount = len(tasks)
	}
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	taskCh := make(chan task)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	parseErrorCount := 0
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range taskCh {
				if workCtx.Err() != nil {
					continue
				}
				if warnings, err := r.parseAndStore(workCtx, item.id, item.source); err != nil {
					r.recordParseFailure(ctx, item.id, item.name, item.source, err)
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					parseErrorCount++
					mu.Unlock()
					if r.cfg.FailFastRefresh {
						cancel()
					}
				} else {
					r.recordParseSuccess(ctx, item.id, item.name, item.source, warnings)
				}
				r.fetchImageIfNeeded(workCtx, item.id, item.name)
			}
		}()
	}
	for _, item := range tasks {
		if workCtx.Err() != nil {
			break
		}
		taskCh <- item
	}
	close(taskCh)
	wg.Wait()
	if firstErr != nil {
		if r.cfg.FailFastRefresh {
			return firstErr
		}
		r.log.Warn("global refresh completed with parse errors", "count", parseErrorCount)
	}
	return nil
}

func (r *Refresher) refreshOne(ctx context.Context, trackerID int64) error {
	tracker, err := r.store.GetTracker(ctx, trackerID)
	if err != nil {
		return err
	}
	if tracker.ResourceType != "spreadsheet" {
		return fmt.Errorf("tracker %q links to a %s, not a spreadsheet — nothing to parse", tracker.Name, tracker.ResourceType)
	}
	warnings, err := r.parseAndStore(ctx, tracker.ID, tracker.URL)
	if err != nil {
		r.recordParseFailure(ctx, tracker.ID, tracker.Name, tracker.URL, err)
		return err
	}
	r.recordParseSuccess(ctx, tracker.ID, tracker.Name, tracker.URL, warnings)
	r.fetchImageIfNeeded(ctx, tracker.ID, tracker.Name)
	return nil
}

// fetchImageIfNeeded looks up an artist image and stores it on the tracker.
// Network and parse failures are swallowed — a missing image must never block
// a refresh job.
func (r *Refresher) fetchImageIfNeeded(ctx context.Context, id int64, name string) {
	if name == "" {
		return
	}
	needs, err := r.store.TrackerNeedsImage(ctx, id, 30*24*time.Hour)
	if err != nil || !needs {
		return
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	result, err := imagefetch.Fetch(fetchCtx, r.client, name)
	if err != nil {
		r.log.Debug("image fetch failed", "tracker", name, "error", err)
	}
	if err != nil || result == nil {
		// Mark the row as attempted so we don't retry every refresh.
		_ = r.store.SetTrackerImage(ctx, id, nil, "", "")
		return
	}
	if err := r.store.SetTrackerImage(ctx, id, result.Data, result.Mime, result.Source); err != nil {
		r.log.Warn("store tracker image", "tracker", name, "error", err)
	}
}

// parseAndStore parses a tracker and replaces its stored sheets/entries.
// On success it also returns review warnings — sheets that clearly contain
// data yet parsed to 0 entries.
func (r *Refresher) parseAndStore(ctx context.Context, trackerID int64, source string) ([]string, error) {
	if err := parser.RequireRemoteSource(source); err != nil {
		return nil, err
	}
	parsed, err := parser.ParseInput(ctx, r.client, source)
	if err != nil {
		return nil, err
	}
	sheets := make([]model.Sheet, 0, len(parsed.Sheets))
	entriesBySheet := map[string][]model.Entry{}
	eraImagesBySheet := map[string][]model.EraImage{}
	seenSheetNames := map[string]int{}
	imageDownloadsLeft := maxEraImageDownloads
	for _, parsedSheet := range parsed.Sheets {
		sheetName := uniqueSheetName(parsedSheet.Name, seenSheetNames)
		sheets = append(sheets, model.Sheet{Name: sheetName, HeaderRow: parsedSheet.HeaderRow, Columns: parsedSheet.Columns})
		for _, parsedEntry := range parsedSheet.Entries {
			entriesBySheet[sheetName] = append(entriesBySheet[sheetName], entryFromParsed(parsedEntry))
		}
		for _, eraImage := range parsedSheet.EraImages {
			image := r.resolveEraImage(ctx, eraImage, &imageDownloadsLeft)
			if image == nil {
				continue
			}
			eraImagesBySheet[sheetName] = append(eraImagesBySheet[sheetName], *image)
		}
	}
	if err := r.store.ReplaceParsedTracker(ctx, trackerID, sheets, entriesBySheet, eraImagesBySheet); err != nil {
		return nil, err
	}
	return parser.ZeroEntryWarnings(parsed), nil
}

const (
	// maxEraImageDownloads bounds htmlview image fetches per tracker parse;
	// xlsx-embedded images cost nothing extra and are not counted.
	maxEraImageDownloads = 100
	maxEraImageBytes     = 8 << 20
)

// resolveEraImage turns a parsed era image into a storable one, downloading
// htmlview-sourced URLs. Failures return nil — artwork is an enhancement and
// must never fail a refresh.
func (r *Refresher) resolveEraImage(ctx context.Context, image parser.EraImage, downloadsLeft *int) *model.EraImage {
	data, mime := image.Data, image.Mime
	if len(data) == 0 && image.URL != "" {
		if *downloadsLeft <= 0 {
			return nil
		}
		*downloadsLeft--
		downloaded, err := r.downloadEraImage(ctx, image.URL)
		if err != nil {
			r.log.Debug("era image download failed", "era", image.Era, "url", image.URL, "error", err)
			return nil
		}
		data = downloaded
	}
	if len(data) == 0 || len(data) > maxEraImageBytes {
		return nil
	}
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	// SVG can carry scripts; everything else raster is fine to re-serve.
	if !strings.HasPrefix(mime, "image/") || mime == "image/svg+xml" {
		return nil
	}
	return &model.EraImage{Era: image.Era, RowNumber: image.SourceRow, ImageData: data, ImageMime: mime}
}

func (r *Refresher) downloadEraImage(ctx context.Context, url string) ([]byte, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEraImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxEraImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxEraImageBytes)
	}
	return data, nil
}

// recordParseFailure logs a failed parse and records it on the tracker so the
// failure is visible instead of silently serving stale data.
func (r *Refresher) recordParseFailure(ctx context.Context, trackerID int64, trackerName, source string, err error) {
	r.log.Warn("parse tracker failed", "tracker", trackerName, "source", source, "error", err)
	_ = r.store.AddParseError(ctx, model.ParseError{
		TrackerID:   &trackerID,
		TrackerName: trackerName,
		Source:      source,
		ErrorType:   fmt.Sprintf("%T", err),
		Error:       err.Error(),
	})
	_ = r.store.SetParseStatus(ctx, trackerID, model.ParseStatusFailed, err.Error())
}

// recordParseSuccess resets a tracker's error state and files any zero-entry
// sheet warnings for manual review on the admin panel.
func (r *Refresher) recordParseSuccess(ctx context.Context, trackerID int64, trackerName, source string, warnings []string) {
	_ = r.store.ClearParseErrorsForTracker(ctx, trackerID)
	_ = r.store.SetParseStatus(ctx, trackerID, model.ParseStatusOK, "")
	for _, warning := range warnings {
		_ = r.store.AddParseError(ctx, model.ParseError{
			TrackerID:   &trackerID,
			TrackerName: trackerName,
			Source:      source,
			ErrorType:   model.ParseErrorTypeZeroEntrySheet,
			Error:       warning,
		})
	}
}

func uniqueSheetName(name string, seen map[string]int) string {
	if name == "" {
		name = "Sheet"
	}
	seen[name]++
	if seen[name] == 1 {
		return name
	}
	return fmt.Sprintf("%s %d", name, seen[name])
}

func trackerFromHub(h parser.HubTracker) (model.Tracker, map[string]any) {
	raw := map[string]any{
		"source_key": h.SourceKey,
		"row":        h.Row, "tracker_name": h.TrackerName, "tracker_name_raw": h.TrackerNameRaw, "flags": h.Flags,
		"credits": h.Credits, "credit_url": h.CreditURL, "up_to_date": h.UpToDate, "working_links": h.WorkingLinks,
		"url": h.URL, "original_url": h.OriginalURL, "resource_type": h.ResourceType, "resource_id": h.ResourceID,
		"spreadsheet_id": h.SpreadsheetID, "gid": h.GID, "duplicate_of_row": h.DuplicateOfRow,
	}
	return model.Tracker{
		SourceKey: h.SourceKey,
		HubRow:    h.Row, Name: h.TrackerName, NameRaw: h.TrackerNameRaw, Flags: h.Flags, Credits: h.Credits,
		CreditURL: h.CreditURL, UpToDate: h.UpToDate, WorkingLinks: h.WorkingLinks, URL: h.URL,
		OriginalURL: h.OriginalURL, ResourceType: h.ResourceType, ResourceID: h.ResourceID,
		SpreadsheetID: h.SpreadsheetID, GID: h.GID, DuplicateOfRow: h.DuplicateOfRow,
	}, raw
}

func entryFromParsed(parsed parser.ParsedEntry) model.Entry {
	entry := model.Entry{Fields: map[string]any{}, Raw: map[string]any{}, Links: []string{}}
	for key, value := range parsed {
		entry.Fields[key] = value
		switch key {
		case "row_number":
			if number, ok := value.(int); ok {
				entry.RowNumber = number
			}
		case "raw":
			if raw, ok := value.(map[string]any); ok {
				entry.Raw = raw
			}
		case "links":
			entry.Links = stringSlice(value)
		case "era":
			entry.Era = fieldText(value)
		case "rec_era":
			entry.RecEra = fieldText(value)
		case "rel_era":
			entry.RelEra = fieldText(value)
		case "name":
			entry.Name = fieldText(value)
		case "notes":
			entry.Notes = fieldText(value)
		case "length":
			entry.Length = fieldText(value)
		case "file_date":
			entry.FileDate = fieldText(value)
		case "leak_date":
			entry.LeakDate = fieldText(value)
		case "type":
			entry.Type = fieldText(value)
		case "portion":
			entry.Portion = fieldText(value)
		case "quality":
			entry.Quality = fieldText(value)
		}
	}
	return entry
}

// fieldText normalizes a parsed cell value to display text at ingest time,
// so the API and frontend always see plain strings instead of guessing what
// type a jsonb column holds.
func fieldText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case []string:
		return strings.TrimSpace(strings.Join(v, "\n"))
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if text := fieldText(item); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n")
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func stringSlice(value any) []string {
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, fmt.Sprint(item))
		}
		return out
	default:
		return nil
	}
}
