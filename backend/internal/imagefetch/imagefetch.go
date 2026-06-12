package imagefetch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const userAgent = "TrackerIndex/0.1 (catalog browser)"
const maxBytes = 5 << 20 // 5MB safety cap
const targetWidth = 240  // resize width in px before storing
const jpegQuality = 78

type Result struct {
	Data   []byte
	Mime   string
	Source string
}

// Fetch resolves an artist image. Deezer's artist search is tried first — it
// is music-specific and keyless — and a candidate is only accepted when its
// name matches the tracker name exactly (after normalization). Wikipedia is
// the fallback, and only pages whose summary describes a music act are
// accepted. Returns nil, nil when nothing trustworthy is found — a missing
// image beats the wrong artist's face.
func Fetch(ctx context.Context, client *http.Client, name string) (*Result, error) {
	if strings.TrimSpace(name) == "" {
		return nil, nil
	}
	if result := fetchDeezer(ctx, client, name); result != nil {
		return result, nil
	}
	return fetchWikipedia(ctx, client, name)
}

type deezerArtist struct {
	Name       string `json:"name"`
	PictureXL  string `json:"picture_xl"`
	PictureBig string `json:"picture_big"`
}

type deezerResponse struct {
	Data []deezerArtist `json:"data"`
}

func fetchDeezer(ctx context.Context, client *http.Client, name string) *Result {
	endpoint := "https://api.deezer.com/search/artist?limit=10&q=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	var dr deezerResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBytes)).Decode(&dr); err != nil {
		return nil
	}
	want := normalizeName(name)
	for _, candidate := range dr.Data {
		if normalizeName(candidate.Name) != want {
			continue
		}
		src := candidate.PictureXL
		if !usableDeezerPicture(src) {
			src = candidate.PictureBig
		}
		if !usableDeezerPicture(src) {
			continue
		}
		if result := fetchImage(ctx, client, src); result != nil {
			return result
		}
	}
	return nil
}

// fetchImage downloads src and resizes it for storage, keeping the original
// bytes when decoding fails. Returns nil when nothing usable came back.
func fetchImage(ctx context.Context, client *http.Client, src string) *Result {
	data, mime, err := download(ctx, client, src)
	if err != nil || len(data) == 0 {
		return nil
	}
	if resized, rmime, rerr := resize(data); rerr == nil {
		data, mime = resized, rmime
	}
	return &Result{Data: data, Mime: mime, Source: src}
}

// usableDeezerPicture rejects Deezer's placeholder image, which is served
// from a URL with an empty artist hash ("/images/artist//...").
func usableDeezerPicture(src string) bool {
	return src != "" && !strings.Contains(src, "/artist//")
}

// normalizeName lowercases and strips everything but letters and digits so
// that "Tame Impala" == "tame impala" == "Tame-Impala".
func normalizeName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type summary struct {
	Type          string   `json:"type"`
	Description   string   `json:"description"`
	Extract       string   `json:"extract"`
	Thumbnail     *wikiImg `json:"thumbnail"`
	OriginalImage *wikiImg `json:"originalimage"`
}

type wikiImg struct {
	Source string `json:"source"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func slugs(name string) []string {
	n := strings.TrimSpace(name)
	if n == "" {
		return nil
	}
	base := strings.ReplaceAll(n, " ", "_")
	return []string{base, base + "_(rapper)", base + "_(musician)", base + "_(singer)", base + "_(band)"}
}

var musicTerms = []string{
	"singer", "rapper", "musician", "band", "songwriter", "record producer",
	"music producer", "dj", "music group", "musical group", "musical duo",
	"vocalist", "composer", "recording artist", "hip hop", "hip-hop",
}

// describesMusicAct reports whether a Wikipedia summary plausibly belongs to
// an artist rather than an unrelated page that happens to share the name.
func describesMusicAct(s *summary) bool {
	text := strings.ToLower(s.Description + " " + s.Extract)
	for _, term := range musicTerms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func fetchWikipedia(ctx context.Context, client *http.Client, name string) (*Result, error) {
	for _, slug := range slugs(name) {
		s, err := fetchSummary(ctx, client, slug)
		if err != nil {
			continue
		}
		if s == nil || s.Type == "disambiguation" || !describesMusicAct(s) {
			continue
		}
		img := s.Thumbnail
		if img == nil || img.Source == "" {
			img = s.OriginalImage
		}
		if img == nil || img.Source == "" {
			continue
		}
		if result := fetchImage(ctx, client, img.Source); result != nil {
			return result, nil
		}
	}
	return nil, nil
}

// resize decodes the source bytes, scales to targetWidth preserving aspect
// ratio (never upscales), and re-encodes as JPEG. Falls back to returning an
// error so the caller can keep the original bytes if decoding fails.
func resize(data []byte) ([]byte, string, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw == 0 || sh == 0 {
		return nil, "", fmt.Errorf("empty image")
	}
	tw, th := sw, sh
	if sw > targetWidth {
		tw = targetWidth
		th = sh * targetWidth / sw
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	// Flatten any source alpha to white so transparent PNGs don't go black.
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

func fetchSummary(ctx context.Context, client *http.Client, slug string) (*summary, error) {
	endpoint := "https://en.wikipedia.org/api/rest_v1/page/summary/" + url.PathEscape(slug) + "?redirect=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikipedia summary %s: %d", slug, res.StatusCode)
	}
	var s summary
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

func download(ctx context.Context, client *http.Client, src string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("download %s: %d", src, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes))
	if err != nil {
		return nil, "", err
	}
	mime := res.Header.Get("Content-Type")
	if mime == "" {
		mime = http.DetectContentType(data)
	} else if i := strings.Index(mime, ";"); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	return data, mime, nil
}
