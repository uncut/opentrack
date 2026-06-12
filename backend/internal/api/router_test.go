package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"tracker/backend/internal/config"
)

// TestAdminGatedRoutes asserts every admin surface — including parse-errors,
// which used to be public — rejects requests without the bearer token. Using
// the full router proves the routes are actually wired through the middleware
// (the handler never runs, so the nil store is never touched).
func TestAdminGatedRoutes(t *testing.T) {
	handler := New(nil, nil, config.Config{AdminAPIKey: "secret"}, slog.Default())
	paths := []struct{ method, path string }{
		{"GET", "/api/v1/parse-errors"},
		{"GET", "/api/v1/admin/jobs"},
		{"GET", "/api/v1/admin/jobs/1"},
		{"POST", "/api/v1/admin/refresh/global"},
		{"POST", "/api/v1/admin/refresh/trackers/1"},
	}
	for _, c := range paths {
		for _, auth := range []string{"", "Bearer wrong"} {
			req := httptest.NewRequest(c.method, c.path, nil)
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with auth %q = %d, want 401", c.method, c.path, auth, rec.Code)
			}
		}
	}
}

// TestAdminMiddlewareAcceptsValidToken proves a correct bearer token reaches
// the wrapped handler.
func TestAdminMiddlewareAcceptsValidToken(t *testing.T) {
	a := &API{cfg: config.Config{AdminAPIKey: "secret"}, log: slog.Default()}
	called := false
	wrapped := a.admin(func(w http.ResponseWriter, r *http.Request) { called = true })
	req := httptest.NewRequest("GET", "/api/v1/parse-errors", nil)
	req.Header.Set("Authorization", "Bearer secret")
	wrapped(httptest.NewRecorder(), req)
	if !called {
		t.Fatal("valid token did not reach the handler")
	}
}

func TestPublicParseError(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"keeps friendly parser message",
			"could not find an 'Artists' sheet in the workbook",
			"could not find an 'Artists' sheet in the workbook"},
		{"keeps http status message",
			"download failed with HTTP 403",
			"download failed with HTTP 403"},
		{"collapses safehttp internal-IP leak",
			"safehttp: refusing to connect to non-public address 169.254.169.254",
			"internal error while parsing this source"},
		{"collapses database error",
			"failed to query: pgconn: connection refused",
			"internal error while parsing this source"},
		{"strips a stray ip address",
			"could not reach host at 10.1.2.3 for parsing",
			"could not reach host at [redacted] for parsing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := publicParseError(c.in); got != c.want {
				t.Errorf("publicParseError(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
