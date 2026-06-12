// Package safehttp builds an *http.Client hardened against server-side request
// forgery (SSRF). It is meant for fetching attacker-influenced URLs — Google
// Sheets links and the page URLs scraped out of their HTML, both of which
// originate from a community-editable spreadsheet.
//
// The core defense is a dialer Control hook that inspects the concrete IP the
// connection is about to use and refuses private, loopback, link-local, and
// other non-public ranges. Because Control runs after DNS resolution on every
// dial — including each hop of a redirect chain — it also defeats DNS
// rebinding and redirect-based SSRF, which a one-shot host allowlist would not.
package safehttp

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

const maxRedirects = 10

// NewClient returns an http.Client that refuses to connect to non-public IPs.
// timeout bounds the whole request (including redirects); zero means no overall
// deadline, so callers should always pass a sensible value.
func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   safeControl,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("safehttp: stopped after %d redirects", maxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("safehttp: refusing redirect to scheme %q", req.URL.Scheme)
			}
			return nil
		},
	}
}

// safeControl runs for every dial with the resolved ip:port the socket is about
// to connect to. Rejecting here is what makes redirects and DNS rebinding safe.
func safeControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("safehttp: malformed dial address %q: %w", address, err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("safehttp: could not parse dial IP %q", host)
	}
	if IsDisallowedIP(ip) {
		return fmt.Errorf("safehttp: refusing to connect to non-public address %s", ip)
	}
	return nil
}

// IsDisallowedIP reports whether ip is in a range we never want an
// attacker-influenced URL to reach: loopback, RFC1918/ULA private space,
// link-local (incl. the 169.254.169.254 cloud-metadata endpoint), unspecified,
// multicast, and carrier-grade NAT.
func IsDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	// Carrier-grade NAT: 100.64.0.0/10 (RFC 6598).
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}
