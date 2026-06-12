package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimiterAllowThenBlock(t *testing.T) {
	rl := newRateLimiter(1, 3) // 3 burst, refill 1/s
	const ip = "203.0.113.7"
	allowed := 0
	for i := 0; i < 10; i++ {
		if rl.allow(ip) {
			allowed++
		}
	}
	if allowed != 3 {
		t.Fatalf("allowed %d requests, want 3 (burst)", allowed)
	}
}

func TestRateLimiterExemptsPrivatePeers(t *testing.T) {
	rl := newRateLimiter(1, 1)
	handler := rl.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	// Loopback peer (reverse proxy / SSR): never limited.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/trackers", nil)
		req.RemoteAddr = "127.0.0.1:5555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("loopback peer got %d on request %d, want 200", rec.Code, i)
		}
	}
}

func TestRateLimiterBlocksPublicPeer(t *testing.T) {
	rl := newRateLimiter(0.01, 1)
	handler := rl.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	codes := make([]int, 0, 3)
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/trackers", nil)
		req.RemoteAddr = "203.0.113.10:4444"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] != http.StatusOK {
		t.Fatalf("first public request got %d, want 200", codes[0])
	}
	if codes[2] != http.StatusTooManyRequests {
		t.Fatalf("third public request got %d, want 429", codes[2])
	}
}
