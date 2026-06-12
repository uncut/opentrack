package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"tracker/backend/internal/config"
	"tracker/backend/internal/refresh"
	"tracker/backend/internal/store"
)

type API struct {
	store     *store.Store
	refresher *refresh.Refresher
	cfg       config.Config
	log       *slog.Logger
}

func New(store *store.Store, refresher *refresh.Refresher, cfg config.Config, log *slog.Logger) http.Handler {
	api := &API{store: store, refresher: refresher, cfg: cfg, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.health)
	mux.HandleFunc("GET /api/ready", api.ready)
	mux.HandleFunc("GET /api/v1/trackers", api.listTrackers)
	mux.HandleFunc("GET /api/v1/trackers/lookup", api.trackerLookup)
	mux.HandleFunc("GET /api/v1/trackers/{id}", api.getTracker)
	mux.HandleFunc("GET /api/v1/trackers/{id}/sheets", api.listSheets)
	mux.HandleFunc("GET /api/v1/trackers/{id}/entries", api.listTrackerEntries)
	mux.HandleFunc("GET /api/v1/trackers/{id}/eras", api.listEraImages)
	mux.HandleFunc("GET /api/v1/era-images/{id}", api.getEraImage)
	mux.HandleFunc("GET /api/v1/search", api.search)
	mux.HandleFunc("GET /api/v1/stats", api.stats)
	mux.HandleFunc("GET /api/v1/parse-errors", api.admin(api.listParseErrors))
	mux.HandleFunc("POST /api/v1/admin/refresh/global", api.admin(api.refreshGlobal))
	mux.HandleFunc("POST /api/v1/admin/refresh/trackers/{id}", api.admin(api.refreshTracker))
	mux.HandleFunc("GET /api/v1/admin/jobs", api.admin(api.listJobs))
	mux.HandleFunc("GET /api/v1/admin/jobs/{id}", api.admin(api.getJob))
	// Defense-in-depth limiter for direct (non-proxied) access; ~20 req/s with
	// a small burst. Proxy/SSR peers are exempt (see ratelimit.go).
	limiter := newRateLimiter(20, 40)
	return limiter.middleware(withJSON(mux))
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		a.serverError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (a *API) listTrackers(w http.ResponseWriter, r *http.Request) {
	page, err := a.store.ListTrackers(r.Context(), limit(r), offset(r))
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) trackerLookup(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.ListTrackersLookup(r.Context())
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) getTracker(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tracker, err := a.store.GetTracker(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, errors.New("tracker not found"))
		return
	}
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	tracker.LastParseError = publicParseError(tracker.LastParseError)
	writeJSON(w, http.StatusOK, tracker)
}

func (a *API) listSheets(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sheets, err := a.store.ListSheets(r.Context(), id)
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": sheets, "limit": len(sheets), "offset": 0, "total": len(sheets)})
}

func (a *API) listTrackerEntries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f := entryFilters(r)
	f.TrackerID = id
	page, err := a.store.ListEntries(r.Context(), f)
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	f := entryFilters(r)
	f.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	if id := int64Query(r, "tracker_id"); id > 0 {
		f.TrackerID = id
	}
	page, err := a.store.ListEntries(r.Context(), f)
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.store.Stats(r.Context())
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// listEraImages returns era/album artwork metadata for a tracker: which eras
// have an image and where to fetch the bytes.
func (a *API) listEraImages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	images, err := a.store.ListEraImages(r.Context(), id)
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	type eraImageItem struct {
		Era      string `json:"era"`
		EraKey   string `json:"era_key"`
		ImageID  int64  `json:"image_id"`
		ImageURL string `json:"image_url"`
	}
	items := make([]eraImageItem, 0, len(images))
	for _, image := range images {
		items = append(items, eraImageItem{
			Era:      image.Era,
			EraKey:   image.EraKey,
			ImageID:  image.ID,
			ImageURL: "/api/v1/era-images/" + strconv.FormatInt(image.ID, 10),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// getEraImage serves the raw image bytes. Ids are recreated on every
// refresh, so a long immutable cache is safe.
func (a *API) getEraImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	image, err := a.store.GetEraImage(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, errors.New("era image not found"))
		return
	}
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", image.ImageMime)
	w.Header().Set("Content-Length", strconv.Itoa(len(image.ImageData)))
	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(image.ImageData)
}

// listParseErrors is admin-only (the whole admin surface sits behind the
// bearer token). The operator gets the RAW stored errors — no sanitization —
// because they are the one debugging them; the public tracker page still
// serves its sanitized last_parse_error via getTracker.
func (a *API) listParseErrors(w http.ResponseWriter, r *http.Request) {
	page, err := a.store.ListParseErrors(r.Context(), limit(r), offset(r))
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) refreshGlobal(w http.ResponseWriter, r *http.Request) {
	job, err := a.refresher.EnqueueGlobal(r.Context())
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (a *API) refreshTracker(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	job, err := a.refresher.EnqueueTracker(r.Context(), id)
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (a *API) listJobs(w http.ResponseWriter, r *http.Request) {
	page, err := a.store.ListJobs(r.Context(), limit(r), offset(r))
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	job, err := a.store.GetJob(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, errors.New("job not found"))
		return
	}
	if err != nil {
		a.serverError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (a *API) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := "Bearer " + a.cfg.AdminAPIKey
		got := r.Header.Get("Authorization")
		// Constant-time compare so a wrong token cannot be recovered byte by
		// byte via response timing. An empty configured key rejects everything.
		if a.cfg.AdminAPIKey == "" || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, errors.New("missing or invalid bearer token"))
			return
		}
		next(w, r)
	}
}

func entryFilters(r *http.Request) store.EntryFilters {
	f := store.EntryFilters{
		Sheet:      strings.TrimSpace(r.URL.Query().Get("sheet")),
		Era:        strings.TrimSpace(r.URL.Query().Get("era")),
		Type:       strings.TrimSpace(r.URL.Query().Get("type")),
		Quality:    strings.TrimSpace(r.URL.Query().Get("quality")),
		IncludeRaw: r.URL.Query().Get("include") == "raw",
		Limit:      limit(r),
		Offset:     offset(r),
	}
	if value := r.URL.Query().Get("has_links"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err == nil {
			f.HasLinks = &parsed
		}
	}
	return f
}

func limit(r *http.Request) int {
	value := intQuery(r, "limit")
	if value <= 0 {
		return 50
	}
	if value > 500 {
		return 500
	}
	return value
}

func offset(r *http.Request) int {
	value := intQuery(r, "offset")
	if value < 0 {
		return 0
	}
	return value
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("invalid id"))
		return 0, false
	}
	return id, true
}

func intQuery(r *http.Request, key string) int {
	value, _ := strconv.Atoi(r.URL.Query().Get(key))
	return value
}

func int64Query(r *http.Request, key string) int64 {
	value, _ := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	return value
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeError returns a client-facing error. It is for 4xx responses whose
// message is a fixed, safe literal we control. Never pass a raw database,
// network, or filesystem error here — use (*API).serverError so the detail is
// logged server-side and not echoed to the client.
func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// serverError logs the underlying error and returns a generic message, so
// internal details (DB errors, internal hostnames/IPs, SQL fragments) never
// reach the client.
func (a *API) serverError(w http.ResponseWriter, status int, err error) {
	a.log.Error("request failed", "status", status, "error", err)
	msg := "internal server error"
	if status == http.StatusServiceUnavailable {
		msg = "service unavailable"
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

var ipAddrRE = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b|\b[0-9a-fA-F:]{2,}:[0-9a-fA-F:]+\b`)

// internalErrorMarkers flag low-level errors that must never be shown verbatim
// on a public endpoint. Parser errors that don't match (e.g. "could not find an
// 'Artists' sheet", "download failed with HTTP 403") stay readable.
var internalErrorMarkers = []string{
	"safehttp:", "pgx", "pgconn", "sqlstate", "dial tcp", "connection refused",
	"no such host", "x509:", "/etc/", "panic", "goroutine",
}

// publicParseError sanitizes a stored parse-error message for public display:
// internal/low-level errors collapse to a generic phrase, and any leftover
// IP addresses are stripped.
func publicParseError(msg string) string {
	lower := strings.ToLower(msg)
	for _, marker := range internalErrorMarkers {
		if strings.Contains(lower, marker) {
			return "internal error while parsing this source"
		}
	}
	return ipAddrRE.ReplaceAllString(msg, "[redacted]")
}
