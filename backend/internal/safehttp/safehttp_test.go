package safehttp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIsDisallowedIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},        // loopback
		{"::1", true},              // loopback v6
		{"10.0.0.5", true},         // RFC1918
		{"192.168.1.1", true},      // RFC1918
		{"172.16.0.1", true},       // RFC1918
		{"169.254.169.254", true},  // link-local / cloud metadata
		{"100.64.0.1", true},       // carrier-grade NAT
		{"0.0.0.0", true},          // unspecified
		{"fd00::1", true},          // ULA private v6
		{"::ffff:127.0.0.1", true}, // v4-mapped loopback
		{"8.8.8.8", false},         // public
		{"1.1.1.1", false},         // public
		{"2606:4700:4700::1111", false},
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("could not parse %q", c.ip)
		}
		if got := IsDisallowedIP(ip); got != c.want {
			t.Errorf("IsDisallowedIP(%s) = %v, want %v", c.ip, got, c.want)
		}
	}
}

func TestNewClientRefusesLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	client := NewClient(5 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("expected loopback connection to be refused, got nil error")
	}
}
