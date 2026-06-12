package imagefetch

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"Tame Impala":    "tameimpala",
		"Tame-Impala":    "tameimpala",
		"JPEGMAFIA":      "jpegmafia",
		"A$AP Rocky":     "aaprocky",
		"Destroy Lonely": "destroylonely",
	}
	for in, want := range cases {
		if got := normalizeName(in); got != want {
			t.Errorf("normalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUsableDeezerPicture(t *testing.T) {
	if usableDeezerPicture("https://cdn-images.dzcdn.net/images/artist//1000x1000-000000-80-0-0.jpg") {
		t.Error("placeholder URL should be rejected")
	}
	if usableDeezerPicture("") {
		t.Error("empty URL should be rejected")
	}
	if !usableDeezerPicture("https://cdn-images.dzcdn.net/images/artist/abc123/1000x1000-000000-80-0-0.jpg") {
		t.Error("real URL should be accepted")
	}
}

// TestFetchLive hits Deezer and Wikipedia for real. Run with
// IMAGEFETCH_LIVE=1 go test ./internal/imagefetch/ -run TestFetchLive -v
func TestFetchLive(t *testing.T) {
	if os.Getenv("IMAGEFETCH_LIVE") == "" {
		t.Skip("set IMAGEFETCH_LIVE=1 to run network test")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	for _, name := range []string{"Drake", "Radiohead", "Tame Impala", "Destroy Lonely"} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		result, err := Fetch(ctx, client, name)
		cancel()
		if err != nil || result == nil {
			t.Errorf("%s: expected image, got result=%v err=%v", name, result, err)
			continue
		}
		t.Logf("%s -> %s (%d bytes, %s)", name, result.Source, len(result.Data), result.Mime)
	}
	// A name that matches no artist must return nothing, not a wrong picture.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := Fetch(ctx, client, "Zxqv Nonexistent Artist 9931")
	if err != nil || result != nil {
		t.Errorf("nonexistent artist: expected nil, nil; got result=%v err=%v", result, err)
	}
}
