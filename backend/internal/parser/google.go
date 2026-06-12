package parser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var sheetIDRE = regexp.MustCompile(`/spreadsheets/(?:u/\d+/)?d/([A-Za-z0-9-_]+)`)

const sheetParserUA = "sub-sheet-parser/0.1"

type GoogleRef struct {
	SpreadsheetID string
	GID           string
}

func IsGoogleSheetURL(value string) bool {
	return strings.Contains(value, "docs.google.com/spreadsheets/")
}

// RequireRemoteSource rejects any source that is not a plain http(s) URL. The
// refresh pipeline feeds tracker links (drawn from a community-editable hub
// spreadsheet) straight into ReadInput, whose non-Google branch falls back to
// os.ReadFile. Without this guard a hub link like a file:// URL, a UNC path,
// or a bare local path could turn that fallback into a local file read.
func RequireRemoteSource(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid source URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("source must be an http(s) URL, got scheme %q", u.Scheme)
	}
	return nil
}

func ParseGoogleSheetURL(raw string) (GoogleRef, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return GoogleRef{}, err
	}
	match := sheetIDRE.FindStringSubmatch(parsed.Path)
	if len(match) < 2 {
		return GoogleRef{}, fmt.Errorf("could not find Google Sheets spreadsheet id in URL")
	}
	gid := parsed.Query().Get("gid")
	if gid == "" {
		if fragmentValues, err := url.ParseQuery(parsed.Fragment); err == nil {
			gid = fragmentValues.Get("gid")
		}
	}
	return GoogleRef{SpreadsheetID: match[1], GID: gid}, nil
}

func FetchGoogleSheet(ctx context.Context, client *http.Client, raw string) ([]Sheet, error) {
	ref, err := ParseGoogleSheetURL(raw)
	if err != nil {
		return nil, err
	}
	var xlsxErr error
	if xlsxData, err := download(ctx, client, xlsxExportURL(ref), sheetParserUA); err != nil {
		xlsxErr = err
	} else if sheets, err := ReadXLSXBytes(xlsxData); err != nil {
		xlsxErr = err
	} else {
		return sheets, nil
	}

	var htmlErr error
	if htmlData, err := download(ctx, client, htmlViewURL(ref), sheetParserUA); err != nil {
		htmlErr = err
	} else if sheets, err := ReadHTMLBytes(ctx, client, htmlData); err != nil {
		htmlErr = err
	} else {
		return sheets, nil
	}

	if ref.GID != "" {
		data, err := download(ctx, client, csvExportURL(ref), sheetParserUA)
		if err == nil {
			return ReadCSVBytes("gid-"+ref.GID, data, ',')
		}
		return nil, fmt.Errorf("google sheet fetch failed: xlsx: %v; htmlview: %v; csv: %v", xlsxErr, htmlErr, err)
	}
	return nil, fmt.Errorf("google sheet fetch failed: xlsx: %v; htmlview: %v", xlsxErr, htmlErr)
}

func DownloadGoogleXLSX(ctx context.Context, client *http.Client, raw string) ([]byte, error) {
	ref, err := ParseGoogleSheetURL(raw)
	if err != nil {
		return nil, err
	}
	return download(ctx, client, xlsxExportURL(ref), "trackerhub-parser/0.1")
}

func xlsxExportURL(ref GoogleRef) string {
	return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=xlsx", ref.SpreadsheetID)
}

func csvExportURL(ref GoogleRef) string {
	return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=csv&gid=%s", ref.SpreadsheetID, ref.GID)
}

func htmlViewURL(ref GoogleRef) string {
	return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/htmlview", ref.SpreadsheetID)
}

// maxDownloadBytes caps a single remote fetch. Sheet exports are normally a few
// MB; this leaves generous headroom while preventing an internal endpoint or a
// hostile sheet from streaming unbounded data into memory.
const maxDownloadBytes = 64 << 20

func download(ctx context.Context, client *http.Client, raw, ua string) ([]byte, error) {
	// Only ever speak http(s). This rejects file://, gopher://, and friends —
	// raw can be a pageUrl scraped from untrusted sheet HTML, so a file:// here
	// would otherwise become an arbitrary local file read.
	if u, err := url.Parse(raw); err != nil {
		return nil, err
	} else if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
	var last error
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", ua)
		resp, err := client.Do(req)
		if err != nil {
			last = err
		} else {
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
				_ = resp.Body.Close()
				return nil, fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
			}
			if resp.StatusCode >= 300 {
				last = fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
			} else if data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1)); readErr != nil {
				last = readErr
			} else if int64(len(data)) > maxDownloadBytes {
				last = fmt.Errorf("download exceeded %d bytes", maxDownloadBytes)
			} else {
				_ = resp.Body.Close()
				return data, nil
			}
			_ = resp.Body.Close()
		}
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}
	return nil, last
}
