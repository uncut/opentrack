package api

import (
	"net"
	"net/http"
	"sync"
	"time"

	"tracker/backend/internal/safehttp"
)

// rateLimiter is a per-IP token bucket. It exists as defense-in-depth for the
// case where the app port is exposed directly: in the normal deployment the
// reverse proxy (and the SSR frontend) connect from loopback/private addresses,
// which are exempt, and per-client rate limiting is enforced at the edge by
// nginx. Limiting those proxy peers here would throttle every user as one
// client, so we deliberately skip them.
type rateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	rate     float64 // tokens refilled per second
	burst    float64 // bucket capacity
}

type visitor struct {
	tokens   float64
	lastSeen time.Time
}

func newRateLimiter(ratePerSec, burst float64) *rateLimiter {
	rl := &rateLimiter{
		visitors: make(map[string]*visitor),
		rate:     ratePerSec,
		burst:    burst,
	}
	go rl.janitor()
	return rl
}

// janitor evicts idle buckets so the map cannot grow without bound.
func (rl *rateLimiter) janitor() {
	ticker := time.NewTicker(time.Minute)
	for range ticker.C {
		rl.mu.Lock()
		for ip, v := range rl.visitors {
			if time.Since(v.lastSeen) > 3*time.Minute {
				delete(rl.visitors, ip)
			}
		}
		rl.mu.Unlock()
	}
}

func (rl *rateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	v, ok := rl.visitors[ip]
	if !ok {
		rl.visitors[ip] = &visitor{tokens: rl.burst - 1, lastSeen: now}
		return true
	}
	v.tokens += now.Sub(v.lastSeen).Seconds() * rl.rate
	if v.tokens > rl.burst {
		v.tokens = rl.burst
	}
	v.lastSeen = now
	if v.tokens < 1 {
		return false
	}
	v.tokens--
	return true
}

func (rl *rateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := peerIP(r)
		// Skip the reverse proxy / SSR frontend (loopback & private peers).
		if parsed := net.ParseIP(ip); parsed == nil || safehttp.IsDisallowedIP(parsed) {
			next.ServeHTTP(w, r)
			return
		}
		if !rl.allow(ip) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// peerIP returns the TCP peer address (not X-Forwarded-For, which is
// client-spoofable). That is exactly what we want here: the limiter targets
// direct connections to the app, while trusted proxies front real clients.
func peerIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
