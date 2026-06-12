package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

var flagLabels = map[string]string{
	"â­":  "best_of",
	"đź—‘": "worst_of",
	"đźš©": "needs_work_or_abandoned",
	"đź¤–": "ai",
	"đźŽą": "edits",
	"đźŽ­": "misc",
	"đźš§": "work_in_progress",
	"⭐":    "best_of",
	"🗑":    "worst_of",
	"🚩":    "needs_work_or_abandoned",
	"🤖":    "ai",
	"🎱":    "edits",
	"🎭":    "misc",
	"🚧":    "work_in_progress",
}

func ExtractHub(data []byte, sourceURL string) (HubResult, error) {
	sheets, err := ReadXLSXBytes(data)
	if err != nil {
		return HubResult{}, err
	}
	var artists *Sheet
	for i := range sheets {
		if sheets[i].Name == "Artists" {
			artists = &sheets[i]
			break
		}
	}
	if artists == nil {
		return HubResult{}, fmt.Errorf("could not find an 'Artists' sheet in the workbook")
	}
	result := extractHubRows(artists.Rows)
	source := map[string]any{
		"sha256":       sha256Hex(data),
		"sheet":        "Artists",
		"extracted_at": time.Now().UTC().Format(time.RFC3339),
	}
	if sourceURL != "" {
		ref, _ := ParseGoogleSheetURL(sourceURL)
		source["source_url"] = sourceURL
		source["source_spreadsheet_id"] = ref.SpreadsheetID
		source["export_url"] = fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=xlsx", ref.SpreadsheetID)
	}
	result.Source = source
	return result, nil
}

// extractHubRows turns the rows of the hub's Artists sheet into trackers,
// reporting every non-blank row it could not use along with the reason.
func extractHubRows(rows [][]Cell) HubResult {
	trackers := []HubTracker{}
	skipped := []HubSkip{}
	seen := map[string]int{}
	for rowIndex, row := range rows {
		rowNum := rowIndex + 1
		if rowNum < 4 {
			continue
		}
		nameRaw := cellString(row, 0)
		link := cellHyperlink(row, 0)
		if nameRaw == "" && link == "" {
			continue // blank spacer row, not worth reporting
		}
		if link == "" {
			skipped = append(skipped, HubSkip{Row: rowNum, Name: nameRaw, Reason: "artist cell has no hyperlink"})
			continue
		}
		if nameRaw == "" {
			skipped = append(skipped, HubSkip{Row: rowNum, Reason: fmt.Sprintf("hyperlink %q has no artist name", link)})
			continue
		}
		upToDate, working := cellString(row, 2), cellString(row, 3)
		if !yesNoMostly(upToDate) && !yesNoMostly(working) {
			skipped = append(skipped, HubSkip{Row: rowNum, Name: nameRaw, Reason: fmt.Sprintf("status columns not Yes/No/Mostly (up_to_date=%q, working_links=%q)", upToDate, working)})
			continue
		}
		normalized := normalizeTrackerURL(link)
		name, flags := CleanTrackerName(nameRaw)
		resourceType, resourceID := ExtractGoogleResource(normalized)
		var duplicate *int
		if row, ok := seen[normalized]; ok {
			duplicate = &row
		} else {
			seen[normalized] = rowNum
		}
		trackers = append(trackers, HubTracker{
			Row: rowNum, SourceKey: SourceKey(resourceType, resourceID, ExtractGID(normalized), normalized, name),
			TrackerName: name, TrackerNameRaw: nameRaw, Flags: flags,
			Credits: cellString(row, 1), CreditURL: cellHyperlink(row, 1),
			UpToDate: upToDate, WorkingLinks: working,
			URL: normalized, OriginalURL: link, ResourceType: resourceType, ResourceID: resourceID,
			SpreadsheetID: ExtractSheetID(normalized), GID: ExtractGID(normalized), DuplicateOfRow: duplicate,
		})
	}
	return HubResult{
		Counts: map[string]int{
			"trackers":       len(trackers),
			"unique_urls":    len(seen),
			"duplicate_urls": len(trackers) - len(seen),
			"skipped":        len(skipped),
		},
		Trackers: trackers,
		Skipped:  skipped,
	}
}

// SourceKey is the stable identity of a tracker: the Google resource it
// points at plus the artist name. It must NOT depend on the tracker's row
// position in the hub — rows shift when artists are added or removed, and
// keying on position reassigns ids to different artists.
// Mirrored in SQL by migration 004_stable_identity.sql.
func SourceKey(resourceType, resourceID, gid, normalizedURL, name string) string {
	base := ""
	switch {
	case resourceType == "spreadsheet" && resourceID != "":
		base = "spreadsheet:" + resourceID
		if gid != "" {
			base += ":" + gid
		}
	case resourceType == "document" && resourceID != "":
		base = "document:" + resourceID
	default:
		base = "url:" + normalizedURL
	}
	return base + "|" + strings.ToLower(name)
}

func cellString(row []Cell, index int) string {
	if index >= len(row) || row[index].Value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(row[index].Value))
}

func cellHyperlink(row []Cell, index int) string {
	if index >= len(row) {
		return ""
	}
	return row[index].Hyperlink
}

func yesNoMostly(value string) bool {
	return value == "Yes" || value == "No" || value == "Mostly"
}

func normalizeTrackerURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if parsed.Fragment != "" {
		if values, err := url.ParseQuery(parsed.Fragment); err == nil && values.Get("gid") != "" {
			query := parsed.Query()
			if query.Get("gid") == "" {
				query.Set("gid", values.Get("gid"))
				parsed.RawQuery = query.Encode()
			}
		}
	}
	return parsed.String()
}

func ExtractSheetID(raw string) string {
	match := sheetIDRE.FindStringSubmatch(raw)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

var documentIDRE = regexp.MustCompile(`/document/d/(?:e/)?([^/]+)`)

func ExtractGoogleResource(raw string) (string, string) {
	if id := ExtractSheetID(raw); id != "" {
		return "spreadsheet", id
	}
	if match := documentIDRE.FindStringSubmatch(raw); len(match) >= 2 {
		return "document", match[1]
	}
	return "other", ""
}

func ExtractGID(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Query().Get("gid")
}

// flagSymbols holds flagLabels keys longest-first, so multi-byte mojibake
// symbols are stripped before their shorter prefixes.
var flagSymbols = func() []string {
	keys := make([]string, 0, len(flagLabels))
	for key := range flagLabels {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	return keys
}()

func CleanTrackerName(raw string) (string, []string) {
	flags := []string{}
	cleaned := raw
	for _, symbol := range flagSymbols {
		if strings.Contains(raw, symbol) {
			label := flagLabels[symbol]
			if !slices.Contains(flags, label) {
				flags = append(flags, label)
			}
		}
		cleaned = strings.ReplaceAll(cleaned, symbol, "")
	}
	cleaned = strings.ReplaceAll(cleaned, "\ufe0f", "")
	cleaned = wsCollapseRE.ReplaceAllString(cleaned, " ")
	cleaned = strings.Trim(cleaned, " -")
	return cleaned, flags
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
