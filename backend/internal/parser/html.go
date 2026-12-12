package parser

import (
	"bytes"
	"context"
	"fmt"
	stdhtml "html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

type htmlTabRef struct {
	Name string
	URL  string
}

// maxHTMLBytes caps the HTML we will regex-parse. The htmlview path is only a
// fallback (xlsx export is tried first), so a multi-MB cap is ample for real
// sheets while keeping regex work over untrusted input bounded.
const maxHTMLBytes = 32 << 20

// Google wraps continuation tables in div.grid-chunk. Capture the wrapper
// separately so a plain waffle table still starts a new sheet.
const gridChunkPrefix = `(<div\b[^>]*\sclass="(?:[^"]*\s)?grid-chunk(?:\s[^"]*)?"[^>]*>\s*)?`

// Patterns are compiled once at package init rather than per call (some were
// previously recompiled per table cell over untrusted, unbounded input).
var (
	titleRE     = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	waffleTblRE = regexp.MustCompile(`(?is)` + gridChunkPrefix + `<table\b[^>]*class="[^"]*\bwaffle\b[^"]*"[^>]*>(.*?)</table>`)
	trRE        = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	cellRE      = regexp.MustCompile(`(?is)<(td|th)\b([^>]*)>(.*?)</(?:td|th)>`)
	anchorRE    = regexp.MustCompile(`(?is)<a\b[^>]*href="([^"]+)"`)
	imgSrcRE    = regexp.MustCompile(`(?is)<img\b[^>]*src="([^"]+)"`)
	brRE        = regexp.MustCompile(`(?is)<br\s*/?>`)
	colspanRE   = regexp.MustCompile(`(?is)\bcolspan="([^"]+)"`)
	itemsRE     = regexp.MustCompile(`(?is)items\.push\(\{(.*?)\}\);`)
	jsNameRE    = regexp.MustCompile(`name:\s*"((?:\\.|[^"])*)"`)
	jsURLRE     = regexp.MustCompile(`pageUrl:\s*"((?:\\.|[^"])*)"`)
	tagRE       = regexp.MustCompile(`(?is)<[^>]+>`)
	wsRunRE     = regexp.MustCompile(`[ \t\f\v]+`)
	nlTrimRE    = regexp.MustCompile(` *\n *`)
	hexEscRE    = regexp.MustCompile(`\\x([0-9a-fA-F]{2})`)
)

func ReadHTMLBytes(ctx context.Context, client *http.Client, data []byte) ([]Sheet, error) {
	return readHTMLBytes(ctx, client, data, true)
}

func readHTMLBytes(ctx context.Context, client *http.Client, data []byte, fetchTabs bool) ([]Sheet, error) {
	if len(data) > maxHTMLBytes {
		return nil, fmt.Errorf("html too large to parse (%d bytes)", len(data))
	}
	text := string(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	title := cleanText(stripTags(firstMatch(titleRE, text)))
	if title == "" {
		title = "html"
	}
	tables := parseWaffleTables(text)
	if len(tables) > 0 {
		out := make([]Sheet, 0, len(tables))
		for i, rows := range tables {
			name := title
			if len(tables) > 1 {
				name = fmt.Sprintf("%s %d", title, i+1)
			}
			out = append(out, Sheet{Name: name, Rows: rows})
		}
		return out, nil
	}
	refs := readHTMLTabRefs(text)
	if !fetchTabs || len(refs) == 0 {
		return nil, fmt.Errorf("could not find a Google Sheets htmlview table in the HTML file")
	}
	out := []Sheet{}
	var firstErr error
	for _, ref := range refs {
		child, err := download(ctx, client, ref.URL, sheetParserUA)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		sheets, err := readHTMLBytes(ctx, client, child, false)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if len(sheets) == 1 {
			out = append(out, Sheet{Name: ref.Name, Rows: sheets[0].Rows})
		} else {
			for i, sheet := range sheets {
				out = append(out, Sheet{Name: fmt.Sprintf("%s %d", ref.Name, i+1), Rows: sheet.Rows})
			}
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func parseWaffleTables(text string) [][][]Cell {
	out := [][][]Cell{}
	var rows [][]Cell
	for _, tableMatch := range waffleTblRE.FindAllStringSubmatch(text, -1) {
		chunk, tableBody := tableMatch[1], tableMatch[2]
		if chunk == "" && len(rows) > 0 {
			out = append(out, rows)
			rows = nil
		}
		for _, rowMatch := range trRE.FindAllStringSubmatch(tableBody, -1) {
			row := []Cell{}
			for _, cellMatch := range cellRE.FindAllStringSubmatch(rowMatch[1], -1) {
				tag, attrs, body := strings.ToLower(cellMatch[1]), cellMatch[2], cellMatch[3]
				if tag == "th" || strings.Contains(attrs, "freezebar-cell") {
					continue
				}
				href := firstMatch(anchorRE, body)
				imgSrc := stdhtml.UnescapeString(firstMatch(imgSrcRE, body))
				if !strings.HasPrefix(imgSrc, "http://") && !strings.HasPrefix(imgSrc, "https://") {
					imgSrc = ""
				}
				body = brRE.ReplaceAllString(body, "\n")
				value := cleanText(stripTags(body))
				cell := Cell{Hyperlink: stdhtml.UnescapeString(href), ImageURL: imgSrc}
				if value != "" {
					cell.Value = value
				}
				row = append(row, cell)
				colspan := positiveInt(firstMatch(colspanRE, attrs), 1)
				for i := 1; i < colspan; i++ {
					row = append(row, Cell{})
				}
			}
			if rowHasContent(row) {
				rows = append(rows, row)
			}
		}
	}
	if len(rows) > 0 {
		out = append(out, rows)
	}
	return out
}

func readHTMLTabRefs(text string) []htmlTabRef {
	refs := []htmlTabRef{}
	for _, block := range itemsRE.FindAllStringSubmatch(text, -1) {
		nameMatch := jsNameRE.FindStringSubmatch(block[1])
		urlMatch := jsURLRE.FindStringSubmatch(block[1])
		if len(nameMatch) < 2 || len(urlMatch) < 2 {
			continue
		}
		refs = append(refs, htmlTabRef{Name: decodeJSString(nameMatch[1]), URL: decodeJSString(urlMatch[1])})
	}
	return refs
}

func firstMatch(re *regexp.Regexp, text string) string {
	match := re.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func stripTags(value string) string {
	return tagRE.ReplaceAllString(value, "")
}

func cleanText(value string) string {
	value = stdhtml.UnescapeString(value)
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = wsRunRE.ReplaceAllString(value, " ")
	value = nlTrimRE.ReplaceAllString(value, "\n")
	return strings.TrimSpace(value)
}

func positiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func rowHasContent(row []Cell) bool {
	for _, cell := range row {
		if cell.Value != nil || cell.Hyperlink != "" || cell.ImageURL != "" || len(cell.ImageData) > 0 || cell.ImageLoad != nil {
			return true
		}
	}
	return false
}

func decodeJSString(value string) string {
	value = strings.ReplaceAll(value, `\/`, `/`)
	value = strings.ReplaceAll(value, `\"`, `"`)
	value = decodeHexEscapes(value)
	value = strings.ReplaceAll(value, `\\`, `\`)
	return stdhtml.UnescapeString(value)
}

func decodeHexEscapes(value string) string {
	return hexEscRE.ReplaceAllStringFunc(value, func(match string) string {
		parsed, err := strconv.ParseInt(match[2:], 16, 32)
		if err != nil {
			return match
		}
		return string(rune(parsed))
	})
}
