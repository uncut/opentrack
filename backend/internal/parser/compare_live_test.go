package parser

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

// Live regression sweep: parses a sample of real hub trackers with BOTH the
// current parser and a replica of the pre-change behavior (no era-header-row
// dropping, prefix-only "track title" mapping) and reports every difference.
// Network-heavy; runs only when COMPARE_LIVE=1.
//
//	$env:COMPARE_LIVE='1'; go test ./internal/parser -run TestCompareOldVsNewLive -v -timeout 15m
func TestCompareOldVsNewLive(t *testing.T) {
	if os.Getenv("COMPARE_LIVE") == "" {
		t.Skip("set COMPARE_LIVE=1 to run the live comparison sweep")
	}
	hubURL := "https://docs.google.com/spreadsheets/d/1Z8aANbxXbnUGoZPRvJfWL3gz6jrzPPrwVt3d0c1iJ_4/edit?gid=1884837542"
	client := &http.Client{Timeout: 60 * time.Second}
	ctx := context.Background()

	data, err := DownloadGoogleXLSX(ctx, client, hubURL)
	if err != nil {
		t.Fatalf("download hub: %v", err)
	}
	hub, err := ExtractHub(data, hubURL)
	if err != nil {
		t.Fatalf("extract hub: %v", err)
	}
	candidates := []HubTracker{}
	for _, tracker := range hub.Trackers {
		if tracker.ResourceType == "spreadsheet" && tracker.DuplicateOfRow == nil {
			candidates = append(candidates, tracker)
		}
	}
	const sampleSize = 35
	step := len(candidates) / sampleSize
	if step < 1 {
		step = 1
	}
	sample := []HubTracker{}
	for i := 0; i < len(candidates) && len(sample) < sampleSize; i += step {
		sample = append(sample, candidates[i])
	}
	t.Logf("hub has %d spreadsheet trackers; comparing %d", len(candidates), len(sample))

	identical, changed, failed := 0, 0, 0
	for _, tracker := range sample {
		sheets, err := FetchGoogleSheet(ctx, client, tracker.URL)
		if err != nil {
			failed++
			t.Logf("SKIP %-28s fetch failed: %v", tracker.TrackerName, err)
			continue
		}
		diffs := []string{}
		for _, sheet := range sheets {
			newParsed := ParseSheet(sheet)
			oldParsed := oldParseSheet(sheet)
			diffs = append(diffs, diffSheets(sheet.Name, oldParsed, newParsed)...)
		}
		if len(diffs) == 0 {
			identical++
			continue
		}
		changed++
		t.Logf("CHANGED %s:", tracker.TrackerName)
		for _, diff := range diffs {
			t.Logf("    %s", diff)
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Logf("summary: %d identical, %d changed, %d fetch failures", identical, changed, failed)
}

func diffSheets(sheetName string, old, new ParsedSheet) []string {
	oldByRow := entriesByRow(old)
	newByRow := entriesByRow(new)
	diffs := []string{}
	rows := []int{}
	for row := range oldByRow {
		rows = append(rows, row)
	}
	for row := range newByRow {
		if _, ok := oldByRow[row]; !ok {
			rows = append(rows, row)
		}
	}
	sort.Ints(rows)
	for _, row := range rows {
		oldEntry, inOld := oldByRow[row]
		newEntry, inNew := newByRow[row]
		switch {
		case inOld && !inNew:
			diffs = append(diffs, fmt.Sprintf("%s row %d REMOVED: name=%q era=%q", sheetName, row, field(oldEntry, "name"), field(oldEntry, "era")))
		case !inOld && inNew:
			diffs = append(diffs, fmt.Sprintf("%s row %d ADDED: name=%q era=%q", sheetName, row, field(newEntry, "name"), field(newEntry, "era")))
		default:
			for _, key := range []string{"name", "era"} {
				if field(oldEntry, key) != field(newEntry, key) {
					diffs = append(diffs, fmt.Sprintf("%s row %d %s CHANGED: %q -> %q", sheetName, row, key, field(oldEntry, key), field(newEntry, key)))
				}
			}
		}
	}
	return diffs
}

func entriesByRow(sheet ParsedSheet) map[int]ParsedEntry {
	out := map[int]ParsedEntry{}
	for _, entry := range sheet.Entries {
		if row, ok := entry["row_number"].(int); ok {
			out[row] = entry
		}
	}
	return out
}

func field(entry ParsedEntry, key string) string {
	if entry[key] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(entry[key]))
}

// --- replicas of the pre-change parser ---

func oldParseSheet(sheet Sheet) ParsedSheet {
	sheetName := cleanSheetName(sheet.Name)
	headerIndex := findHeaderIndex(sheet.Rows)
	if headerIndex < 0 {
		return ParsedSheet{Name: sheetName}
	}
	header := sheet.Rows[headerIndex]
	columns := make([]string, len(header))
	for i, cell := range header {
		columns[i] = cleanHeader(cell.Value)
	}
	canonical := oldCanonicalColumns(columns)
	eraFallback := ""
	if !hasAnyCanonical(canonical, "era", "rec_era", "rel_era") {
		eraFallback = sheetName
	}
	for i, fieldName := range canonical {
		if columns[i] == "" && fieldName != "" {
			columns[i] = inferredColumnName(fieldName)
		}
	}
	if isFormResponseColumns(columns) {
		return ParsedSheet{Name: sheetName, HeaderRow: headerIndex + 1, Columns: nonEmptyColumns(columns)}
	}
	entries := []ParsedEntry{}
	carriedEra := any(nil)
	for i := headerIndex + 1; i < len(sheet.Rows); i++ {
		if entry := parseRow(sheet.Rows[i], columns, canonical, i+1, eraFallback); entry != nil {
			if blankField(entry["era"]) && !blankField(carriedEra) {
				entry["era"] = carriedEra
			}
			if !blankField(entry["era"]) {
				carriedEra = entry["era"]
			}
			entries = append(entries, entry)
		}
	}
	fillMissingEraFromSheet(entries, sheetName)
	return ParsedSheet{Name: sheetName, HeaderRow: headerIndex + 1, Columns: nonEmptyColumns(columns), EntryCount: len(entries), Entries: entries}
}

func oldCanonicalColumns(columns []string) []string {
	out := make([]string, len(columns))
	for i, col := range columns {
		out[i] = oldCanonicalField(col)
	}
	if len(out) > 1 && out[0] == "" && out[1] == "name" && hasUpcomingEntrySignal(out[2:]) {
		out[0] = "era"
	}
	for i, fieldName := range out {
		if fieldName != "" {
			continue
		}
		previousName := false
		upcomingSignal := false
		for _, item := range out[:i] {
			if item == "name" {
				previousName = true
			}
		}
		for _, item := range out[i+1:] {
			if item == "length" || item == "file_date" || item == "recording_date" || item == "leak_date" || item == "type" {
				upcomingSignal = true
			}
		}
		if previousName && upcomingSignal {
			out[i] = "notes"
		}
	}
	return out
}

func oldCanonicalField(header string) string {
	norm := normalizeHeader(header)
	if norm == "" {
		return ""
	}
	switch norm {
	case "release":
		return "name"
	}
	if strings.HasPrefix(norm, "project track title") || strings.HasPrefix(norm, "track title") {
		return "name"
	}
	switch norm {
	case "cover", "image", "artwork", "flyer", "upload":
		return ""
	}
	for _, item := range fieldAliases {
		for _, alias := range item.Aliases {
			if norm == alias || strings.HasPrefix(norm, alias+" ") {
				return item.Field
			}
		}
	}
	return ""
}
