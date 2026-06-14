package parser

import (
	"context"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var headerKeywords = []string{"era", "name", "notes", "tracklist", "project", "title", "release", "show", "location", "credited", "artist", "feature", "producer", "engineer", "duration", "category", "length", "date", "type", "portion", "quality", "available", "availability", "availablitity", "streaming", "link", "links", "source", "status"}

// Compiled once at package init; several run per cell over untrusted input.
var (
	wsCollapseRE    = regexp.MustCompile(`\s+`)
	parentheticalRE = regexp.MustCompile(`\([^)]*\)`)
	nameCreditRE    = regexp.MustCompile(`\(([^()]*)\)`)
	creditNameSepRE = regexp.MustCompile(`(?i)\s*(?:,|&|\band\b|\bx\b)\s*`)
	altTitleSepRE   = regexp.MustCompile(`\s*,\s*`)
	nonAlnumRunRE   = regexp.MustCompile(`[^a-z0-9]+`)
	intDotZeroRE    = regexp.MustCompile(`^-?\d+\.0$`)
	sectionStatsRE  = regexp.MustCompile(`^\d+\s+(tracks|songs|leaks|tracklists).*`)
	parenCountRE    = regexp.MustCompile(`\(\s*(bonus\s+)?\d+\s+(tracks?|songs?|leaks?)\s*\)`)
	countedLineRE   = regexp.MustCompile(`^\d+\s+[^\d\s]`)
)

var fieldAliases = []struct {
	Field   string
	Aliases []string
}{
	{"rec_era", []string{"rec era", "recording era"}},
	{"rel_era", []string{"rel era", "release era"}},
	{"era", []string{"era", "project", "time period", "time period worked on"}},
	{"name", []string{"name", "title", "song name", "song title", "account", "main content", "text caption", "project track title", "track title", "event name", "album name", "project title", "show", "location", "person"}},
	{"notes", []string{"notes", "info", "info notes", "full content", "all content", "file details", "caption", "additional information", "description"}},
	{"file_metadata", []string{"file name metadata", "metadata"}},
	{"instrumental_name", []string{"instrumental name"}},
	{"recording_location", []string{"recording location"}},
	{"tracklist", []string{"tracklist", "setlist"}},
	{"length", []string{"track length", "copy length", "full length", "length", "duration"}},
	{"recording_date", []string{"recording date", "record date", "shoot date"}},
	{"file_date", []string{"file date", "date made", "date", "origin date", "release date", "year"}},
	{"first_preview_date", []string{"first preview", "preview date"}},
	{"leak_date", []string{"leak date", "surface date"}},
	{"og_file_leak_date", []string{"og file leak date"}},
	{"type", []string{"type", "art type", "project type", "category"}},
	{"portion", []string{"portion", "available", "currently available", "status", "song status", "availability", "availablitity", "available lenght"}},
	{"quality", []string{"quality"}},
	{"streaming", []string{"streaming", "in circulation", "finished"}},
	{"platform", []string{"platform"}},
	{"artist", []string{"artist", "artists", "credited artist"}},
	{"featured_artist", []string{"feature", "features", "featured artist", "featured artists", "feat", "featuring"}},
	{"producer", []string{"producer", "producers"}},
	{"engineer", []string{"engineer", "engineers"}},
	{"price", []string{"price"}},
	{"source", []string{"source", "sources", "publisher"}},
	{"link", []string{"link", "links", "audio link", "footage link", "song link", "snippet", "download"}},
}

func ParseInput(ctx context.Context, client *http.Client, source string) (ParsedWorkbook, error) {
	sheets, err := ReadInput(ctx, client, source)
	if err != nil {
		return ParsedWorkbook{}, err
	}
	return ParseWorkbook(sheets, source), nil
}

func ParseWorkbook(sheets []Sheet, source string) ParsedWorkbook {
	parsedSheets := []ParsedSheet{}
	allEntries := []ParsedEntry{}
	for _, sheet := range sheets {
		parsed := ParseSheet(sheet)
		parsedSheets = append(parsedSheets, parsed)
		for _, entry := range parsed.Entries {
			withSheet := ParsedEntry{"sheet": parsed.Name}
			maps.Copy(withSheet, entry)
			allEntries = append(allEntries, withSheet)
		}
	}
	return ParsedWorkbook{Source: source, SheetCount: len(parsedSheets), EntryCount: len(allEntries), Sheets: parsedSheets, Entries: allEntries}
}

func ParseSheet(sheet Sheet) ParsedSheet {
	sheetName := cleanSheetName(sheet.Name)
	sourceRows := countContentRows(sheet.Rows)
	headerIndex := findHeaderIndex(sheet.Rows)
	if headerIndex < 0 {
		return ParsedSheet{Name: sheetName, SourceRows: sourceRows}
	}
	header := sheet.Rows[headerIndex]
	columns := make([]string, len(header))
	for i, cell := range header {
		columns[i] = cleanHeader(cell.Value)
	}
	canonical := canonicalColumns(columns)
	// Avicii "Self Released" shape: a song table whose title column has a
	// blank header cell. Without a name column every row would be dropped,
	// so find the unlabeled column that actually holds the titles.
	if !hasAnyCanonical(canonical, "name", "tracklist") && hasUpcomingEntrySignal(canonical) {
		if index := inferNameColumn(sheet.Rows, headerIndex, columns, canonical); index >= 0 {
			canonical[index] = "name"
		}
	}
	eraFallback := ""
	if !hasAnyCanonical(canonical, "era", "rec_era", "rel_era") {
		eraFallback = sheetName
	}
	for i, field := range canonical {
		if columns[i] == "" && field != "" {
			columns[i] = inferredColumnName(field)
		}
	}
	if isFormResponseColumns(columns) {
		return ParsedSheet{Name: sheetName, HeaderRow: headerIndex + 1, Columns: nonEmptyColumns(columns), SourceRows: sourceRows, SkipReason: "form responses sheet"}
	}
	entries := []ParsedEntry{}
	for i := headerIndex + 1; i < len(sheet.Rows); i++ {
		if entry := parseRow(sheet.Rows[i], columns, canonical, i+1, eraFallback); entry != nil {
			entries = append(entries, entry)
		}
	}
	// Era-header rows must be dropped BEFORE the era carry below, or they
	// inherit the PREVIOUS section's era and show up as bogus entries.
	entries = dropEraHeaderRows(entries)
	// Album artwork sits on divider rows of various shapes (blank-era rows,
	// stats-block rows); any non-entry row whose text mentions an upcoming
	// era contributes that era's image. Must run pre-carry, on own eras.
	eraImages := collectEraImages(sheet.Rows, entries)
	carriedEra := any(nil)
	for _, entry := range entries {
		if blankField(entry["era"]) && !blankField(carriedEra) {
			entry["era"] = carriedEra
		}
		if !blankField(entry["era"]) {
			carriedEra = entry["era"]
		}
	}
	fillMissingEraFromSheet(entries, sheetName)
	visibleColumns := nonEmptyColumns(columns)
	return ParsedSheet{Name: sheetName, HeaderRow: headerIndex + 1, Columns: visibleColumns, EntryCount: len(entries), SourceRows: sourceRows, Entries: entries, EraImages: eraImages}
}

func countContentRows(rows [][]Cell) int {
	count := 0
	for _, row := range rows {
		if rowHasContent(row) {
			count++
		}
	}
	return count
}

// zeroEntrySheetMinRows is how many non-empty rows a sheet needs before a
// 0-entry parse is considered suspicious rather than just an empty tab.
const zeroEntrySheetMinRows = 5

// ZeroEntryWarnings flags sheets that clearly contain data but parsed to 0
// entries — the failure mode where header mapping or row filtering silently
// drops everything. These are review items, not hard failures.
func ZeroEntryWarnings(parsed ParsedWorkbook) []string {
	warnings := []string{}
	for _, sheet := range parsed.Sheets {
		if sheet.EntryCount > 0 || sheet.SkipReason != "" || sheet.SourceRows < zeroEntrySheetMinRows {
			continue
		}
		if sheet.HeaderRow > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"sheet %q: found a header at row %d (columns: %s) but parsed 0 entries from %d non-empty rows — needs manual review",
				sheet.Name, sheet.HeaderRow, strings.Join(sheet.Columns, ", "), sheet.SourceRows))
		} else {
			warnings = append(warnings, fmt.Sprintf(
				"sheet %q: no header row recognized in %d non-empty rows — needs manual review",
				sheet.Name, sheet.SourceRows))
		}
	}
	return warnings
}

// dropEraHeaderRows removes album/section divider rows. Some trackers
// (e.g. Bladee) separate eras with a row that has a BLANK era cell, the
// album title in the name column ("Working On Dying (2017)"), a description,
// and nothing else; the rows after it carry the matching era ("Working on
// Dying"). Others (Fetty Wap) put a project-type label in the era cell
// ("Mixtape") and the divider title in the name column ("Zoo '16 Era"), often
// with a playlist link alongside. Detection is conservative: the row must
// hold nothing beyond name/notes/links, and either the next explicit era must
// appear inside the row's name or the name must itself be an "... Era" title.
func dropEraHeaderRows(entries []ParsedEntry) []ParsedEntry {
	out := make([]ParsedEntry, 0, len(entries))
	for i, entry := range entries {
		if isEraHeaderRow(entry, entries[i+1:]) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// isEraHeaderRow reports whether the entry is an era divider row introducing
// the section below it rather than describing a song.
func isEraHeaderRow(entry ParsedEntry, following []ParsedEntry) bool {
	if blankField(entry["name"]) {
		return false
	}
	if !blankField(entry["era"]) && !looksLikeSectionLabel(fmt.Sprint(entry["era"])) {
		return false
	}
	for key, value := range entry {
		switch key {
		case "name", "notes", "era", "link", "links", "row_number", "raw", "sheet":
			continue
		default:
			if !blankField(value) {
				return false
			}
		}
	}
	// Sub-section dividers ("Album", "Singles", "Features") carry the label
	// in the NAME column, with at most an instruction note alongside.
	if looksLikeSectionLabel(summarizeName(fmt.Sprint(entry["name"]))) {
		return true
	}
	name := strings.ToLower(fmt.Sprint(entry["name"]))
	for _, next := range following {
		if blankField(next["era"]) {
			continue
		}
		era := strings.TrimSpace(fmt.Sprint(next["era"]))
		if era != "" && strings.Contains(name, strings.ToLower(era)) {
			return true
		}
		break
	}
	// "The Butterfly Effect Era" introducing the era "T.B.E" defeats the
	// containment check, but a sparse name-only row TITLED "... Era" is a
	// divider regardless of how the section below abbreviates it.
	firstLine := summarizeName(fmt.Sprint(entry["name"]))
	return strings.HasSuffix(strings.ToLower(firstLine), " era")
}

// looksLikeSectionLabel reports whether an era cell holds a bare project-type
// label ("Mixtape", "Joint Album") instead of an era name — divider rows of
// the Fetty Wap shape use the era column for the section's release type.
var sectionLabelRE = regexp.MustCompile(`^(?i)(studio |deluxe |joint )?(mixtape|album|ep|single|singles|feature|features|demo|demos|compilation)s?$`)

func looksLikeSectionLabel(value string) bool {
	return sectionLabelRE.MatchString(strings.TrimSpace(value))
}

// maxEraImageLookahead is how many upcoming distinct eras an image row is
// matched against. Nested sections (an album divider immediately followed by
// a "Pre-Signing"-style sub-era) push the album's own era a couple of
// entries down, so matching only the very next era would miss it.
const maxEraImageLookahead = 4

type eraPosition struct {
	Row int
	Era string
}

// collectEraImages finds album artwork on rows that did NOT parse as entries
// (divider rows of any shape) and assigns each image to the first upcoming
// era that the row's own text mentions — the divider for "Before Power Of
// The Dollar" names that era right on the row, whatever else it holds.
func collectEraImages(rows [][]Cell, entries []ParsedEntry) []EraImage {
	keptRows := map[int]bool{}
	upcoming := []eraPosition{}
	for _, entry := range entries {
		rowNumber, _ := entry["row_number"].(int)
		keptRows[rowNumber] = true
		if blankField(entry["era"]) {
			continue
		}
		era := strings.TrimSpace(fmt.Sprint(entry["era"]))
		if len(upcoming) == 0 || !strings.EqualFold(upcoming[len(upcoming)-1].Era, era) {
			upcoming = append(upcoming, eraPosition{Row: rowNumber, Era: era})
		}
	}
	images := []EraImage{}
	seenEras := map[string]bool{}
	for i, row := range rows {
		rowNumber := i + 1
		if keptRows[rowNumber] {
			continue // an entry's own image is not era artwork
		}
		// Match the era BEFORE touching the image: lazy xlsx images only
		// decompress for rows that actually name an upcoming era.
		era := matchUpcomingEra(row, rowNumber, upcoming)
		if era == "" || seenEras[strings.ToLower(era)] {
			continue
		}
		image, ok := rowImage(row)
		if !ok {
			continue
		}
		seenEras[strings.ToLower(era)] = true
		image.Era = era
		image.SourceRow = rowNumber
		images = append(images, image)
	}
	return images
}

func matchUpcomingEra(row []Cell, rowNumber int, upcoming []eraPosition) string {
	checked := 0
	for _, candidate := range upcoming {
		if candidate.Row <= rowNumber {
			continue
		}
		if rowMentionsEra(row, candidate.Era) {
			return candidate.Era
		}
		checked++
		if checked >= maxEraImageLookahead {
			break
		}
	}
	return ""
}

// rowMentionsEra reports whether any cell on the row names the era. Short
// eras (1-2 chars, e.g. "X") must match a cell exactly to avoid accidental
// substring hits.
func rowMentionsEra(row []Cell, era string) bool {
	era = strings.ToLower(strings.TrimSpace(era))
	if era == "" {
		return false
	}
	for _, cell := range row {
		if cell.Value == nil {
			continue
		}
		text := strings.ToLower(fmt.Sprint(cell.Value))
		if len(era) >= 3 {
			if strings.Contains(text, era) {
				return true
			}
		} else if strings.TrimSpace(text) == era {
			return true
		}
	}
	return false
}

// rowImage returns the first image found on a row, loading lazy xlsx images
// on demand (only era-divider rows ever get here, so the cost stays small).
func rowImage(row []Cell) (EraImage, bool) {
	for _, cell := range row {
		if len(cell.ImageData) > 0 {
			return EraImage{Data: cell.ImageData, Mime: cell.ImageMime}, true
		}
		if cell.ImageLoad != nil {
			if data, mime := cell.ImageLoad(); len(data) > 0 {
				return EraImage{Data: data, Mime: mime}, true
			}
		}
		if cell.ImageURL != "" {
			return EraImage{URL: cell.ImageURL}, true
		}
	}
	return EraImage{}, false
}

func fillMissingEraFromSheet(entries []ParsedEntry, sheetName string) {
	if strings.TrimSpace(sheetName) == "" || sheetName == "Sheet" {
		return
	}
	for _, entry := range entries {
		if blankField(entry["era"]) {
			entry["era"] = sheetName
		}
	}
}

// inferNameColumn picks the column holding song titles when no header maps to
// name: among columns with a BLANK header and no canonical field, the one with
// text in the most content rows wins — if it is populated in at least a third
// of them. Returns -1 when nothing is convincingly populated.
func inferNameColumn(rows [][]Cell, headerIndex int, columns []string, canonical []string) int {
	counts := make([]int, len(columns))
	contentRows := 0
	for _, row := range rows[headerIndex+1:] {
		if !rowHasContent(row) {
			continue
		}
		contentRows++
		for i := range columns {
			if columns[i] != "" || canonical[i] != "" || i >= len(row) {
				continue
			}
			// A lone "-" (or similar placeholder) is not a title.
			if text, ok := row[i].Value.(string); ok && len([]rune(strings.TrimSpace(text))) >= 2 {
				counts[i]++
			}
		}
	}
	best, bestCount := -1, 0
	for i, count := range counts {
		if count > bestCount {
			best, bestCount = i, count
		}
	}
	if best >= 0 && bestCount >= 3 && bestCount*3 >= contentRows {
		return best
	}
	return -1
}

func nonEmptyColumns(columns []string) []string {
	out := []string{}
	for _, col := range columns {
		if col != "" {
			out = append(out, col)
		}
	}
	return out
}

func hasAnyCanonical(columns []string, fields ...string) bool {
	for _, field := range fields {
		if slices.Contains(columns, field) {
			return true
		}
	}
	return false
}

func isFormResponseColumns(columns []string) bool {
	hasTimestamp := false
	hasFormSignal := false
	hasEditor := false
	for _, column := range columns {
		norm := normalizeHeader(column)
		if norm == "timestamp" {
			hasTimestamp = true
		}
		if norm == "type of inquiry" || norm == "fix entry" || norm == "new entry" {
			hasFormSignal = true
		}
		if norm == "editor" || norm == "editor name" {
			hasEditor = true
		}
	}
	return hasTimestamp && (hasFormSignal || hasEditor)
}

func inferredColumnName(field string) string {
	if field == "era" {
		return "Era"
	}
	return field
}

func cleanSheetName(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(wsCollapseRE.ReplaceAllString(b.String(), " "))
	if cleaned == "" {
		return "Sheet"
	}
	return cleaned
}

func findHeaderIndex(rows [][]Cell) int {
	bestIndex, bestScore := -1, 0
	limit := min(30, len(rows))
	for i := range limit {
		score := headerScore(rows[i])
		if score > bestScore {
			bestIndex, bestScore = i, score
		}
	}
	if bestScore >= 3 {
		return bestIndex
	}
	return -1
}

func headerScore(row []Cell) int {
	parts := []string{}
	for _, cell := range row {
		if cell.Value != nil && fmt.Sprint(cell.Value) != "" {
			parts = append(parts, normalizeHeader(fmt.Sprint(cell.Value)))
		}
	}
	joined := strings.Join(parts, " ")
	score := 0
	for _, keyword := range headerKeywords {
		if strings.Contains(joined, keyword) {
			score++
		}
	}
	return score
}

func parseRow(row []Cell, columns []string, canonical []string, rowNumber int, eraFallback string) ParsedEntry {
	raw := map[string]any{}
	fields := ParsedEntry{}
	links := []string{}
	for i, column := range columns {
		if column == "" {
			continue
		}
		cell := Cell{}
		if i < len(row) {
			cell = row[i]
		}
		value := cleanValue(cell.Value)
		if value == nil && cell.Hyperlink == "" {
			continue
		}
		raw[column] = value
		field := canonical[i]
		if field != "" {
			fields[field] = coerceField(field, value)
		}
		links = append(links, linksFromCell(value, cell.Hyperlink)...)
	}
	fillDerivedFields(fields, eraFallback)
	if len(raw) == 0 || isNonEntry(fields, raw) {
		return nil
	}
	if len(links) > 0 {
		fields["links"] = dedupe(links)
	}
	fields["row_number"] = rowNumber
	fields["raw"] = raw
	return fields
}

func fillDerivedFields(fields ParsedEntry, eraFallback string) {
	if blankField(fields["name"]) && !blankField(fields["tracklist"]) {
		fields["name"] = summarizeName(fmt.Sprint(fields["tracklist"]))
	}
	fillInlineCredits(fields)
	if blankField(fields["era"]) {
		for _, key := range []string{"rec_era", "rel_era"} {
			if !blankField(fields[key]) {
				fields["era"] = fields[key]
				break
			}
		}
	}
	if blankField(fields["era"]) && strings.TrimSpace(eraFallback) != "" && eraFallback != "Sheet" {
		fields["era"] = eraFallback
	}
}

func fillInlineCredits(fields ParsedEntry) {
	name, ok := fields["name"].(string)
	if !ok {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" || !hasInlineCredit(name) {
		return
	}
	if artist, title, ok := splitLeadingArtist(name); ok {
		if blankField(fields["artist"]) {
			fields["artist"] = artist
		}
		name = title
	}
	cleanedName, featuredArtists, producers, alternateTitles := extractInlineCredits(name)
	if cleanedName != "" {
		fields["name"] = cleanedName
	}
	if len(featuredArtists) > 0 && blankField(fields["featured_artist"]) {
		fields["featured_artist"] = featuredArtists
	}
	if len(producers) > 0 && blankField(fields["producer"]) {
		fields["producer"] = producers
	}
	if len(alternateTitles) > 0 && blankField(fields["alternate_titles"]) {
		fields["alternate_titles"] = alternateTitles
	}
}

func hasInlineCredit(value string) bool {
	for _, match := range nameCreditRE.FindAllStringSubmatch(value, -1) {
		if len(match) < 2 {
			continue
		}
		if _, _, ok := parseCreditLabel(match[1]); ok {
			return true
		}
	}
	return false
}

func splitLeadingArtist(value string) (artist, title string, ok bool) {
	for _, sep := range []string{" – ", " — ", " - "} {
		before, after, found := strings.Cut(value, sep)
		if !found {
			continue
		}
		before = strings.TrimSpace(before)
		after = strings.TrimSpace(after)
		if plausibleLeadingArtist(before) && after != "" {
			return before, after, true
		}
	}
	return "", value, false
}

func plausibleLeadingArtist(value string) bool {
	if value == "" || len([]rune(value)) > 80 {
		return false
	}
	if strings.ContainsAny(value, "\n()[]") {
		return false
	}
	return len(strings.Fields(value)) <= 8
}

func extractInlineCredits(value string) (string, []string, []string, []string) {
	matches := nameCreditRE.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(value), nil, nil, nil
	}
	var b strings.Builder
	last := 0
	featuredArtists := []string{}
	producers := []string{}
	alternateTitles := []string{}
	for _, match := range matches {
		if len(match) < 4 {
			continue
		}
		content := value[match[2]:match[3]]
		kind, names, ok := parseCreditLabel(content)
		if ok {
			switch kind {
			case "featured_artist":
				featuredArtists = append(featuredArtists, splitCreditNames(names)...)
			case "producer":
				producers = append(producers, splitCreditNames(names)...)
			}
		} else {
			alternateTitles = append(alternateTitles, splitAlternateTitles(content)...)
		}
		b.WriteString(value[last:match[0]])
		last = match[1]
	}
	if last == 0 {
		return strings.TrimSpace(value), nil, nil, nil
	}
	b.WriteString(value[last:])
	cleaned := strings.TrimSpace(wsCollapseRE.ReplaceAllString(b.String(), " "))
	return cleaned, dedupe(featuredArtists), dedupe(producers), dedupe(alternateTitles)
}

func parseCreditLabel(value string) (kind, names string, ok bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "", false
	}
	for _, label := range []string{"featured artists", "featured artist", "featuring", "feat.", "feat", "ft.", "ft", "with.", "with", "w/"} {
		if rest, ok := stripCreditLabel(value, label); ok {
			return "featured_artist", rest, rest != ""
		}
	}
	for _, label := range []string{"produced by", "production by", "producers", "producer", "prod. by", "prod by", "prod.", "prod"} {
		if rest, ok := stripCreditLabel(value, label); ok {
			return "producer", rest, rest != ""
		}
	}
	return "", "", false
}

func stripCreditLabel(value, label string) (string, bool) {
	lowered := strings.ToLower(value)
	if !strings.HasPrefix(lowered, label) {
		return "", false
	}
	rest := value[len(label):]
	if rest == "" {
		return "", false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	if first != utf8.RuneError && !isCreditLabelSeparator(first) {
		return "", false
	}
	rest = strings.TrimLeft(rest, " \t\r\n:.-–—")
	return strings.TrimSpace(rest), true
}

func isCreditLabelSeparator(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == ':' || r == '.' || r == '-' || r == '–' || r == '—'
}

func splitCreditNames(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	parts := []string{}
	for _, part := range creditNameSepRE.Split(value, -1) {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func splitAlternateTitles(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	parts := []string{}
	for _, part := range altTitleSepRE.Split(value, -1) {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func blankField(value any) bool {
	return value == nil || strings.TrimSpace(fmt.Sprint(value)) == ""
}

func summarizeName(value string) string {
	for _, line := range splitLines(value) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 160 {
			return strings.TrimSpace(string(runes[:160]))
		}
		return line
	}
	return ""
}

func cleanHeader(value any) string {
	if value == nil {
		return ""
	}
	text := strings.ReplaceAll(fmt.Sprint(value), "\r", "\n")
	parts := []string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lowered := strings.ToLower(line)
		if strings.HasPrefix(lowered, "join ") || strings.HasPrefix(lowered, "check out ") || strings.HasPrefix(lowered, "report ") || strings.HasPrefix(lowered, "request ") {
			continue
		}
		if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
			continue
		}
		parts = append(parts, line)
	}
	return wsCollapseRE.ReplaceAllString(strings.TrimSpace(strings.Join(parts, " ")), " ")
}

func normalizeHeader(value string) string {
	value = strings.ToLower(strings.ReplaceAll(value, "&", " and "))
	value = parentheticalRE.ReplaceAllString(value, " ")
	value = nonAlnumRunRE.ReplaceAllString(value, " ")
	return strings.TrimSpace(wsCollapseRE.ReplaceAllString(value, " "))
}

func canonicalColumns(columns []string) []string {
	out := make([]string, len(columns))
	for i, col := range columns {
		out[i] = canonicalField(col)
	}
	if len(out) > 1 && out[0] == "" && out[1] == "name" && hasUpcomingEntrySignal(out[2:]) {
		out[0] = "era"
	}
	for i, field := range out {
		if field != "" {
			continue
		}
		previousName := slices.Contains(out[:i], "name")
		upcomingSignal := slices.ContainsFunc(out[i+1:], func(item string) bool {
			return item == "length" || item == "file_date" || item == "recording_date" || item == "leak_date" || item == "type"
		})
		if previousName && upcomingSignal {
			out[i] = "notes"
		}
	}
	return out
}

func hasUpcomingEntrySignal(fields []string) bool {
	for _, field := range fields {
		if field == "length" || field == "file_date" || field == "recording_date" || field == "leak_date" || field == "type" || field == "portion" || field == "quality" {
			return true
		}
	}
	return false
}

func canonicalField(header string) string {
	norm := normalizeHeader(header)
	if norm == "" {
		return ""
	}
	switch norm {
	case "release":
		return "name"
	// "track" must match exactly: as a regular alias its prefix rule would
	// swallow "track length" before the length aliases get a look.
	case "track":
		return "name"
	}
	// Stacked headers like "ERA\n| Track Title(s):" flatten to one cell text
	// ("era track title"). The era alias would prefix-match first and leave
	// the sheet with no name column at all, dropping every row — so any
	// header mentioning a track title is the name column. Same for project
	// index sheets ("Project | ERA Title(s):"): the era's full title is the
	// entry name there.
	if strings.Contains(norm, "track title") || strings.Contains(norm, "era title") {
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

func cleanValue(value any) any {
	if value == nil {
		return nil
	}
	if text, ok := value.(string); ok {
		text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
		if text == "" {
			return nil
		}
		return text
	}
	return value
}

func coerceField(field string, value any) any {
	if value == nil {
		return nil
	}
	text, isString := value.(string)
	if strings.HasSuffix(field, "_date") {
		return coerceDate(value)
	}
	if field == "length" {
		return coerceLength(value)
	}
	if field == "link" {
		if !isString {
			return value
		}
		return normalizeLinkLines(text)
	}
	if isString {
		return normalizeNumberString(text)
	}
	return value
}

// coerceLength converts an Excel time serial back to clock text. Lengths
// typed as "6:15" are parsed by Sheets as 6h15m and stored as a fraction of a
// day (0.2604...), which leaks through as an opaque decimal. The typist meant
// minutes:seconds, so a serial with zero seconds reads its hours:minutes as
// m:ss; one with seconds (typed "0:03:19") reads minutes:seconds directly.
func coerceLength(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || number <= 0 || number >= 1 {
		return value
	}
	total := int(math.Round(number * 86400))
	hours, minutes, seconds := total/3600, total/60%60, total%60
	switch {
	case seconds == 0:
		return fmt.Sprintf("%d:%02d", hours, minutes)
	case hours == 0:
		return fmt.Sprintf("%d:%02d", minutes, seconds)
	default:
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
}

func coerceDate(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	text = strings.TrimSpace(text)
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return text
	}
	if number >= 10000 && number <= 80000 {
		date := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(number))
		return date.Format("2006-01-02")
	}
	if number == float64(int64(number)) {
		return strconv.FormatInt(int64(number), 10)
	}
	return text
}

func normalizeNumberString(value string) string {
	number, err := strconv.ParseFloat(value, 64)
	if err == nil && number == float64(int64(number)) && intDotZeroRE.MatchString(strings.TrimSpace(value)) {
		return strconv.FormatInt(int64(number), 10)
	}
	return value
}

func linksFromCell(value any, hyperlink string) []string {
	links := []string{}
	if normalized, ok := normalizeExternalLink(hyperlink); ok {
		links = append(links, normalized)
	}
	if text, ok := value.(string); ok {
		for _, part := range splitLines(text) {
			if normalized, ok := normalizeExternalLink(part); ok {
				links = append(links, normalized)
			}
		}
	}
	return links
}

func normalizeLinkLines(value string) []string {
	out := []string{}
	for _, part := range splitLines(value) {
		if normalized, ok := normalizeExternalLink(part); ok {
			out = append(out, normalized)
		} else {
			out = append(out, part)
		}
	}
	return out
}

func normalizeExternalLink(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if unwrapped, ok := unwrapGoogleRedirect(value); ok {
		value = unwrapped
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value, true
	}
	return "", false
}

func unwrapGoogleRedirect(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "google.com" && host != "www.google.com" {
		return "", false
	}
	if parsed.EscapedPath() != "/url" {
		return "", false
	}
	target := parsed.Query().Get("q")
	if target == "" {
		target = parsed.Query().Get("url")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "", false
	}
	return target, true
}

func splitLines(value string) []string {
	out := []string{}
	for part := range strings.SplitSeq(value, "\n") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func isNonEntry(fields ParsedEntry, raw map[string]any) bool {
	name := ""
	if fields["name"] != nil {
		name = strings.TrimSpace(fmt.Sprint(fields["name"]))
	}
	eraValues := []string{}
	for _, key := range []string{"era", "rec_era", "rel_era"} {
		if fields[key] != nil {
			eraValues = append(eraValues, strings.TrimSpace(fmt.Sprint(fields[key])))
		}
	}
	era := ""
	for _, value := range eraValues {
		if value != "" {
			era = value
			break
		}
	}
	rawParts := []string{}
	for _, value := range raw {
		rawParts = append(rawParts, strings.ToLower(fmt.Sprint(value)))
	}
	rawText := strings.TrimSpace(strings.Join(rawParts, " "))
	if name == "" && fields["tracklist"] == nil {
		return true
	}
	if slices.ContainsFunc(eraValues, looksLikeSectionStats) {
		return true
	}
	if strings.HasPrefix(rawText, "skip to ") || strings.Contains(rawText, "want to contribute") || strings.Contains(rawText, "click to view this tracker") {
		return true
	}
	lowerName := strings.ToLower(name)
	if lowerName == "name of era" || lowerName == "name of sub-era" {
		return true
	}
	if era == "" && (lowerName == "music videos" || lowerName == "video appearances") {
		return true
	}
	useful := 0
	for key := range fields {
		if key != "name" && key != "row_number" && key != "raw" {
			useful++
		}
	}
	return era == "" && useful == 0 && len(raw) <= 2
}

func looksLikeSectionStats(value string) bool {
	lowered := strings.ToLower(value)
	if sectionStatsRE.MatchString(lowered) {
		return true
	}
	// "Mixtape (12 Tracks)", "Singles (19 Tracks) Features (3 Tracks)" — the
	// era column of a divider row describing the section, not an era name.
	if parenCountRE.MatchString(lowered) {
		return true
	}
	// Carti-style stats blocks ("0 Steaming\n2 Not on Streaming\n1 Exclusive",
	// "1 Fake Leaks\n0 Fake Rumor\n0 Other") vary in vocabulary, but their
	// shape is constant: multiple lines, each opening with a count.
	countedLines := 0
	for _, line := range splitLines(lowered) {
		if countedLineRE.MatchString(line) {
			countedLines++
		}
	}
	if countedLines >= 2 {
		return true
	}
	markers := []string{"total full", "og file", "snippet", "unavailable", "album track", "ep track", "single", "throwaway"}
	count := 0
	for _, marker := range markers {
		if strings.Contains(lowered, marker) {
			count++
		}
	}
	return strings.Contains(lowered, "\n") && count >= 2
}
