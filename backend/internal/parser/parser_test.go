package parser

import (
	"slices"
	"strings"
	"testing"
)

func TestParseGoogleSheetURL(t *testing.T) {
	ref, err := ParseGoogleSheetURL("https://docs.google.com/spreadsheets/d/abc-123_edit/edit?gid=42#gid=99")
	if err != nil {
		t.Fatal(err)
	}
	if ref.SpreadsheetID != "abc-123_edit" {
		t.Fatalf("spreadsheet id = %q", ref.SpreadsheetID)
	}
	if ref.GID != "42" {
		t.Fatalf("gid = %q", ref.GID)
	}

	ref, err = ParseGoogleSheetURL("https://docs.google.com/spreadsheets/d/sheetid/edit#gid=777")
	if err != nil {
		t.Fatal(err)
	}
	if ref.GID != "777" {
		t.Fatalf("fragment gid = %q", ref.GID)
	}
}

func TestCleanTrackerName(t *testing.T) {
	name, flags := CleanTrackerName("⭐ 🚧 50 Cent")
	if name != "50 Cent" {
		t.Fatalf("name = %q", name)
	}
	if len(flags) != 2 || !hasTestFlag(flags, "best_of") || !hasTestFlag(flags, "work_in_progress") {
		t.Fatalf("flags = %#v", flags)
	}
}

func TestParseSheetCanonicalFields(t *testing.T) {
	sheet := Sheet{
		Name: "🎤 gid-1",
		Rows: [][]Cell{
			{{Value: "banner"}},
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Track Length"}, {Value: "Origin Date"}, {Value: "Leak Date"}, {Value: "Type"}, {Value: "Portion"}, {Value: "Quality"}, {Value: "Link(s)"}},
			{
				{Value: "Before Power"}, {Value: "Song"}, {Value: "Details"}, {Value: "3:12"},
				{Value: "45292"}, {Value: "2020"}, {Value: "Demo"}, {Value: "Full"}, {Value: "CD Quality"},
				{Value: "https://example.com/file", Hyperlink: "https://mirror.example/file"},
			},
			{{Value: ""}, {Value: "Name of Era"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.HeaderRow != 2 {
		t.Fatalf("header row = %d", parsed.HeaderRow)
	}
	if parsed.Name != "gid-1" {
		t.Fatalf("sheet name = %q", parsed.Name)
	}
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["era"] != "Before Power" || entry["name"] != "Song" || entry["length"] != "3:12" {
		t.Fatalf("entry = %#v", entry)
	}
	if entry["file_date"] != "2024-01-01" {
		t.Fatalf("file_date = %#v", entry["file_date"])
	}
	if links, ok := entry["links"].([]string); !ok || len(links) != 2 || links[0] != "https://mirror.example/file" || links[1] != "https://example.com/file" {
		t.Fatalf("links = %#v", entry["links"])
	}
}

func TestParseSheetDerivesInlineCreditsFromName(t *testing.T) {
	originalName := "Future – Chrome Heart Cross (feat. Gunna) (prod. Wheezy) (Birkin Bags & G Wagons, Chrome Heart Goggles)"
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Quality"}},
			{{Value: "Mixtape Pluto"}, {Value: originalName}, {Value: "CDQ"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	wantName := "Chrome Heart Cross"
	if entry["name"] != wantName {
		t.Fatalf("name = %#v, want %q", entry["name"], wantName)
	}
	if entry["artist"] != "Future" {
		t.Fatalf("artist = %#v", entry["artist"])
	}
	if got, ok := entry["featured_artist"].([]string); !ok || !slices.Equal(got, []string{"Gunna"}) {
		t.Fatalf("featured_artist = %#v", entry["featured_artist"])
	}
	if got, ok := entry["producer"].([]string); !ok || !slices.Equal(got, []string{"Wheezy"}) {
		t.Fatalf("producer = %#v", entry["producer"])
	}
	if got, ok := entry["alternate_titles"].([]string); !ok || !slices.Equal(got, []string{"Birkin Bags & G Wagons", "Chrome Heart Goggles"}) {
		t.Fatalf("alternate_titles = %#v", entry["alternate_titles"])
	}
	if raw, ok := entry["raw"].(map[string]any); !ok || raw["Name"] != originalName {
		t.Fatalf("raw name = %#v", entry["raw"])
	}
}

func TestParseSheetDerivesWithCreditAsFeature(t *testing.T) {
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Quality"}},
			{{Value: "Mixtape Pluto"}, {Value: "Future - Chrome Heart Cross (with. Gunna) (prod. Wheezy)"}, {Value: "CDQ"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "Chrome Heart Cross" || entry["artist"] != "Future" {
		t.Fatalf("entry = %#v", entry)
	}
	if got, ok := entry["featured_artist"].([]string); !ok || !slices.Equal(got, []string{"Gunna"}) {
		t.Fatalf("featured_artist = %#v", entry["featured_artist"])
	}
}

func TestParseSheetFeaturesColumnAlias(t *testing.T) {
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Features"}, {Value: "Producers"}},
			{{Value: "Album"}, {Value: "Song"}, {Value: "Gunna"}, {Value: "Wheezy"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["featured_artist"] != "Gunna" || entry["producer"] != "Wheezy" {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestParseSheetInfersNotesColumn(t *testing.T) {
	sheet := Sheet{
		Name: "notes",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Unlabeled"}, {Value: "Length"}, {Value: "Type"}},
			{{Value: "Era"}, {Value: "Song"}, {Value: "inferred notes"}, {Value: "1:00"}, {Value: "Leak"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	if parsed.Entries[0]["notes"] != "inferred notes" {
		t.Fatalf("notes = %#v", parsed.Entries[0]["notes"])
	}
}

func TestParseSheetDojaStyleHeaders(t *testing.T) {
	sheet := Sheet{
		Name: "Deleted SoundCloud Songs",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Title"}, {Value: "Info/Notes"}, {Value: "Track Length"}, {Value: "Leak Date"}, {Value: "Type"}, {Value: "Availability"}, {Value: "Quality"}, {Value: "Links"}},
			{{Value: "SoundCloud"}, {Value: "BETTER LUCK NECKS TIME"}, {Value: "Uploaded to SoundCloud"}, {Value: "0.11875"}, {Value: "2012.0"}, {Value: "Deleted"}, {Value: "Full"}, {Value: "Lossless"}, {Value: "https://example.com"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "BETTER LUCK NECKS TIME" {
		t.Fatalf("name = %#v", entry["name"])
	}
	if entry["notes"] != "Uploaded to SoundCloud" {
		t.Fatalf("notes = %#v", entry["notes"])
	}
	if entry["leak_date"] != "2012" {
		t.Fatalf("leak_date = %#v", entry["leak_date"])
	}
}

func TestParseSheetInfersBlankLeadingEraColumn(t *testing.T) {
	sheet := Sheet{
		Name: "🎤 Unreleased",
		Rows: [][]Cell{
			{{Value: " "}, {Value: "Name | (Check Out The Tracker Website!)"}, {Value: "Notes"}, {Value: "Track Length"}, {Value: "File | Date"}, {Value: "Leak | Date"}, {Value: "Available Length"}, {Value: "Quality"}, {Value: "Link(s)"}},
			{{Value: "Before Space Age Pimping"}, {Value: "BetYouKnowThat"}, {Value: "Released on January 12, 2014"}, {}, {}, {}, {Value: "Confirmed"}, {Value: "Not Available"}, {}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.Name != "Unreleased" {
		t.Fatalf("sheet name = %q", parsed.Name)
	}
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["era"] != "Before Space Age Pimping" {
		t.Fatalf("era = %#v", entry["era"])
	}
	if entry["name"] != "BetYouKnowThat" {
		t.Fatalf("name = %#v", entry["name"])
	}
}

func TestParseSheetUsesRecEraAsEraFallback(t *testing.T) {
	sheet := Sheet{
		Name: "Released",
		Rows: [][]Cell{
			{{Value: "Rec. Era"}, {Value: "Rel. Era"}, {Value: "Name"}, {Value: "Date"}, {Value: "Link(s)"}},
			{{Value: "2019 Sessions"}, {Value: "Album Cycle"}, {Value: "Released Song"}, {Value: "2020"}, {Value: "https://example.com"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["rec_era"] != "2019 Sessions" || entry["rel_era"] != "Album Cycle" {
		t.Fatalf("entry = %#v", entry)
	}
	if entry["era"] != "2019 Sessions" {
		t.Fatalf("era fallback = %#v", entry["era"])
	}
}

func TestParseSheetUsesSheetNameAsEraFallback(t *testing.T) {
	sheet := Sheet{
		Name: "đź“ Unreleased",
		Rows: [][]Cell{
			{{Value: "Name"}, {Value: "Notes"}, {Value: "Link"}},
			{{Value: "Loose Song"}, {Value: "No era column here"}, {Value: "https://example.com"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	if parsed.Entries[0]["era"] != "Unreleased" {
		t.Fatalf("era = %#v", parsed.Entries[0]["era"])
	}
}

func TestParseSheetCarriesEraForward(t *testing.T) {
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Link(s)"}},
			{{Value: "Album Cycle"}, {Value: "First Song"}, {Value: "Sets the era"}, {Value: "https://example.com/1"}},
			{{}, {Value: "Second Song"}, {Value: "Visually merged era cell"}, {Value: "https://example.com/2"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 2 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	if parsed.Entries[1]["era"] != "Album Cycle" {
		t.Fatalf("carried era = %#v", parsed.Entries[1]["era"])
	}
}

func TestParseSheetUsesSheetNameWhenEraColumnIsBlank(t *testing.T) {
	sheet := Sheet{
		Name: "Videos",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Date"}, {Value: "Link"}},
			{{}, {Value: "Clip"}, {Value: "2024"}, {Value: "https://example.com"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	if parsed.Entries[0]["era"] != "Videos" {
		t.Fatalf("era = %#v", parsed.Entries[0]["era"])
	}
}

func TestParseSheetTracklistAndLiveShowAliases(t *testing.T) {
	sheet := Sheet{
		Name: "Live Shows",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Show"}, {Value: "Setlist"}, {Value: "Audio Link(s)"}},
			{{Value: "Tour"}, {Value: "Warsaw"}, {Value: "Song 1\nSong 2"}, {Value: "https://example.com/audio"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "Warsaw" {
		t.Fatalf("name = %#v", entry["name"])
	}
	if links, ok := entry["link"].([]string); !ok || len(links) != 1 || links[0] != "https://example.com/audio" {
		t.Fatalf("link field = %#v", entry["link"])
	}
}

func TestParseSheetUnwrapsGoogleRedirectLinks(t *testing.T) {
	wrapped := "https://www.google.com/url?q=http://music.froste.lol/song/71cc9b42a5ebf8f08acb20e0492ef284/play&sa=D&source=editors&ust=1778520519962627&usg=AOvVaw37NdqVFt7bMynG-SpzbrTe"
	target := "http://music.froste.lol/song/71cc9b42a5ebf8f08acb20e0492ef284/play"
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Link(s)"}},
			{{Value: "Era"}, {Value: "Song"}, {Value: target, Hyperlink: wrapped}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	entry := parsed.Entries[0]
	if links, ok := entry["links"].([]string); !ok || len(links) != 1 || links[0] != target {
		t.Fatalf("links = %#v", entry["links"])
	}
	if fieldLinks, ok := entry["link"].([]string); !ok || len(fieldLinks) != 1 || fieldLinks[0] != target {
		t.Fatalf("link field = %#v", entry["link"])
	}
}

func TestParseSheetUsesTracklistAsNameWhenNoNameColumn(t *testing.T) {
	sheet := Sheet{
		Name: "Tracklists",
		Rows: [][]Cell{
			{{Value: "ERA"}, {Value: "TRACKLIST"}, {Value: "NOTES"}},
			{{Value: "Album"}, {Value: "First line\nSecond line"}, {Value: "Possible tracklist"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
	if parsed.Entries[0]["name"] != "First line" {
		t.Fatalf("name = %#v", parsed.Entries[0]["name"])
	}
}

func TestParseSheetSkipsFormResponses(t *testing.T) {
	sheet := Sheet{
		Name: "Form Responses",
		Rows: [][]Cell{
			{{Value: "Timestamp"}, {Value: "Type of Inquiry"}, {Value: "Song Name (Link)"}, {Value: "Song Link"}, {Value: "Fix Entry"}, {Value: "New Entry"}},
			{{Value: "2026-01-01"}, {Value: "Fix"}, {Value: "Song"}, {Value: "https://example.com"}, {Value: "Yes"}, {Value: ""}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 0 {
		t.Fatalf("entry count = %d", parsed.EntryCount)
	}
}

func TestParseSheetStackedEraTrackTitleHeader(t *testing.T) {
	// Darthh's Juice WRLD tracker stacks "ERA" and "| Track Title(s):" in one
	// header cell. That must map to name — when it mapped to era, the sheet
	// had no name column and every row was dropped as a non-entry.
	sheet := Sheet{
		Name: "Unreleased Discography",
		Rows: [][]Cell{
			{{Value: "ERA:"}, {Value: "#:"}, {Value: "ERA\n| Track Title(s):"}, {Value: "Credited Artist(s):"}, {Value: "Producer(s):"}, {Value: "Record Date(s):"}, {Value: "Duration:"}, {Value: "Category:"}},
			{{Value: "JUTE"}, {Value: "3"}, {Value: "Aye Aye"}, {Value: "JuiceTheKidd"}, {Value: "Dez Wright"}, {Value: "2014"}, {Value: "2:31"}, {Value: "Throwaway"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d (columns=%#v)", parsed.EntryCount, parsed.Columns)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "Aye Aye" {
		t.Fatalf("name = %#v", entry["name"])
	}
	if entry["era"] != "JUTE" {
		t.Fatalf("era = %#v", entry["era"])
	}
}

func TestParseSheetDropsEraHeaderRows(t *testing.T) {
	// Bladee-tracker pattern: album divider rows have a blank era cell, the
	// album title (with year) in the name column, a description, and nothing
	// else. They must not become entries under the PREVIOUS era.
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Title"}, {Value: "Description"}, {Value: "Availability"}, {Value: "Quality"}, {Value: "Link"}},
			{{Value: "D&G"}, {Value: "1s (OG/REMIX)"}, {Value: "Song released during D&G era"}, {Value: "N/A"}, {Value: "N/A"}, {Value: "https://example.com/1s"}},
			{{}, {Value: "Working On Dying (2017)"}, {Value: "This is a collaborative mixtape with producer collective Working on Dying."}, {}, {}, {}},
			{{Value: "Working On Dying"}, {Value: "Sleepwalk to The Jeweler"}, {Value: "First previewed on IG live"}, {Value: "FULL"}, {Value: "High Quality"}, {Value: "https://example.com/sleepwalk"}},
			{{Value: "Working on Dying"}, {Value: "Anywhere (V1)"}, {Value: "Unreleased demo"}, {Value: "FULL"}, {Value: "High Quality"}, {Value: "https://example.com/anywhere"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 3 {
		t.Fatalf("entry count = %d: %#v", parsed.EntryCount, parsed.Entries)
	}
	for _, entry := range parsed.Entries {
		if entry["name"] == "Working On Dying (2017)" {
			t.Fatalf("era header row kept as entry: %#v", entry)
		}
	}
	if parsed.Entries[1]["era"] != "Working On Dying" || parsed.Entries[1]["name"] != "Sleepwalk to The Jeweler" {
		t.Fatalf("entry after header = %#v", parsed.Entries[1])
	}
}

func TestParseSheetLiftsEraImagesFromDividerRows(t *testing.T) {
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 16)...)
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Title"}, {Value: "Description"}, {Value: "Quality"}, {Value: "Link"}},
			// divider with an embedded image (xlsx path)
			{{ImageData: jpeg, ImageMime: "image/jpeg"}, {Value: "Working On Dying (2017)"}, {Value: "Collab mixtape."}, {}, {}},
			{{Value: "Working On Dying"}, {Value: "Sleepwalk"}, {Value: "fine"}, {Value: "High Quality"}, {Value: "https://example.com/1"}},
			// divider with an htmlview image URL
			{{ImageURL: "https://lh3.example.com/cover.png"}, {Value: "Red Light (2018)"}, {Value: "Second studio album."}, {}, {}},
			{{Value: "Red Light"}, {Value: "Red Light (Demo)"}, {Value: "fine"}, {Value: "High Quality"}, {Value: "https://example.com/2"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 2 {
		t.Fatalf("entry count = %d: %#v", parsed.EntryCount, parsed.Entries)
	}
	if len(parsed.EraImages) != 2 {
		t.Fatalf("era images = %#v", parsed.EraImages)
	}
	first, second := parsed.EraImages[0], parsed.EraImages[1]
	if first.Era != "Working On Dying" || len(first.Data) == 0 || first.Mime != "image/jpeg" || first.SourceRow != 2 {
		t.Fatalf("first era image = %#v", first)
	}
	if second.Era != "Red Light" || second.URL != "https://lh3.example.com/cover.png" {
		t.Fatalf("second era image = %#v", second)
	}
}

func TestParseSheetLiftsEraImagesFromStatsDividerRows(t *testing.T) {
	// 50 Cent-style divider: the era column holds a stats block (which gets
	// the row dropped as a non-entry), the name column holds the era title,
	// and the image sits in a later column. The image must still become the
	// era's artwork because the row mentions the upcoming era.
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 16)...)
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Type"}, {Value: "Portion"}, {Value: "Quality"}, {Value: "Link(s)"}},
			{{Value: "2 Full\n0 Tagged\n0 Partial\n0 Snippet(s)\n0 OG File(s)\n2 Unavailable"}, {Value: "Before Power Of The Dollar"}, {Value: "(07/06/1975) (Curtis Jackson is born)"}, {}, {}, {ImageData: jpeg, ImageMime: "image/jpeg"}, {}},
			{{Value: "Before Power Of The Dollar"}, {Value: "Rap Game/Crack Game"}, {Value: "Recorded for the demo."}, {Value: "Throwaway"}, {Value: "Confirmed"}, {Value: "Not Available"}, {Value: "https://example.com/1"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d: %#v", parsed.EntryCount, parsed.Entries)
	}
	if len(parsed.EraImages) != 1 {
		t.Fatalf("era images = %#v", parsed.EraImages)
	}
	image := parsed.EraImages[0]
	if image.Era != "Before Power Of The Dollar" || len(image.Data) == 0 || image.SourceRow != 2 {
		t.Fatalf("era image = %#v", image)
	}
}

func TestParseSheetDropsFettyStyleDividerRows(t *testing.T) {
	// Fetty Wap-tracker pattern: divider rows hold the section's release type
	// in the era column ("Mixtape (12 Tracks)" or just "Mixtape"), the divider
	// title in the name column ("Up Next Era"), timeline notes, and sometimes
	// a playlist link. Sub-sections add bare-label rows ("Album"). None of
	// these are entries, and the divider image is the era's artwork.
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 16)...)
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Length"}, {Value: "Date"}, {Value: "Type"}, {Value: "Quality"}, {Value: "Link(s)"}},
			{{Value: "Mixtape (12 Tracks)"}, {Value: "Up Next Era", ImageData: jpeg, ImageMime: "image/jpeg"}, {Value: "(July 31, 2014) (Fetty Wap Drops Up Next)"}, {}, {}, {}, {}, {Value: "(Insert All Streaming Songs Playlist Here)"}},
			{{}, {Value: "Album"}, {Value: "(Put Album OGs and Versions In Album category)"}, {}, {}, {}, {}, {}},
			{{Value: "Up Next"}, {Value: "Addicted Pt.2"}, {Value: "Leaked Aug 31st, 2024."}, {Value: "0.2604166666666667"}, {Value: "2014"}, {Value: "Throwaway"}, {Value: "LQ"}, {}},
			{{Value: "Mixtape"}, {Value: "Zoo '16 Era"}, {Value: "(February 2, 2016) (Fetty Waps Drops Zoo '16)"}, {}, {}, {}, {}, {}},
			{{Value: "Zoo '16"}, {Value: "Came Up"}, {Value: "fine"}, {Value: "3:19"}, {Value: "2016"}, {Value: "Throwaway"}, {Value: "HQ"}, {}},
			// abbreviated section: the divider title never contains "T.B.E"
			{{}, {Value: "The Butterfly Effect Era"}, {Value: "(October, 22, 2021) (Fetty Wap Drops The Butterfly Effect)"}, {}, {}, {}, {}, {}},
			{{Value: "T.B.E"}, {Value: "Mona Lisa"}, {Value: "fine"}, {}, {Value: "2021"}, {Value: "Throwaway"}, {Value: "HQ"}, {}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 3 {
		t.Fatalf("entry count = %d: %#v", parsed.EntryCount, parsed.Entries)
	}
	for i, want := range []struct{ name, era any }{
		{"Addicted Pt.2", "Up Next"}, {"Came Up", "Zoo '16"}, {"Mona Lisa", "T.B.E"},
	} {
		if parsed.Entries[i]["name"] != want.name || parsed.Entries[i]["era"] != want.era {
			t.Fatalf("entry %d = %#v", i, parsed.Entries[i])
		}
	}
	if parsed.Entries[0]["length"] != "6:15" {
		t.Fatalf("time-serial length = %#v", parsed.Entries[0]["length"])
	}
	if len(parsed.EraImages) != 1 || parsed.EraImages[0].Era != "Up Next" || parsed.EraImages[0].SourceRow != 2 {
		t.Fatalf("era images = %#v", parsed.EraImages)
	}
}

func TestLooksLikeSectionStats(t *testing.T) {
	stats := []string{
		"12 Tracks (3 OG Files)",
		"0 Steaming\n2 Not on Streaming\n1 Exclusive",              // Carti Released dividers
		"1 Fake Leaks\n0 Fake Rumor\n0 Other\n0 Remix",             // Carti Fakes dividers
		"2 Full\n0 Tagged\n0 Partial\n0 Snippet(s)\n2 Unavailable", // 50 Cent dividers
		"Mixtape (12 Tracks)",
	}
	for _, value := range stats {
		if !looksLikeSectionStats(value) {
			t.Fatalf("looksLikeSectionStats(%q) = false", value)
		}
	}
	eras := []string{"Whole Lotta Red [V1]", "16*29", "Zoo '16", "death in tune", "2014 Demos"}
	for _, value := range eras {
		if looksLikeSectionStats(value) {
			t.Fatalf("looksLikeSectionStats(%q) = true", value)
		}
	}
}

func TestCoerceLength(t *testing.T) {
	cases := []struct {
		in   any
		want any
	}{
		{"0.2604166666666667", "6:15"},    // typed "6:15", stored as 6h15m
		{"0.08125", "1:57"},               // typed "1:57", stored as 1h57m
		{"0.0023032407407407407", "3:19"}, // typed "0:03:19", stored as 3m19s
		{"3:19", "3:19"},                  // already text
		{"2014", "2014"},                  // not a fraction of a day
		{nil, nil},
	}
	for _, c := range cases {
		if got := coerceLength(c.in); got != c.want {
			t.Fatalf("coerceLength(%#v) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestParseSheetAviciiStyleHeaders(t *testing.T) {
	// Avicii tracker: "Song Title" for the name, "Year" for the date, and a
	// "Download" column whose cells carry the file link. None of these mapped,
	// so every sheet parsed to 0 entries.
	sheet := Sheet{
		Name: "Avicii Leaks",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Year"}, {Value: "Song Title"}, {Value: "Length"}, {Value: "Leak Date"}, {Value: "Download"}, {Value: "Type"}, {Value: "Notes/facts"}, {Value: "Keywords"}},
			{{Value: "Early"}, {Value: "2008"}, {Value: "I Did A Bad Bad Thing"}, {Value: "6:10"}, {Value: "2007"}, {Value: "WAV", Hyperlink: "https://example.com/file.wav"}, {Value: "Track, finished"}, {Value: "First leak"}, {Value: "Avicii"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d (columns=%#v)", parsed.EntryCount, parsed.Columns)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "I Did A Bad Bad Thing" || entry["era"] != "Early" || entry["file_date"] != "2008" {
		t.Fatalf("entry = %#v", entry)
	}
	if links, ok := entry["links"].([]string); !ok || len(links) != 1 || links[0] != "https://example.com/file.wav" {
		t.Fatalf("links = %#v", entry["links"])
	}
}

func TestParseSheetTrackHeaderMapsToName(t *testing.T) {
	// Joji tracker: "Track" is the name column. It must match exactly —
	// as a prefix alias it would swallow "Track Length" too.
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Track"}, {Value: "Notes"}, {Value: "Track Length"}, {Value: "Surface Date"}, {Value: "Type"}, {Value: "Available"}},
			{{Value: "Nectar"}, {Value: "Mr. Hollywood (V1)"}, {Value: "fine"}, {Value: "3:01"}, {Value: "2020"}, {Value: "Demo"}, {Value: "Full"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 1 {
		t.Fatalf("entry count = %d (columns=%#v)", parsed.EntryCount, parsed.Columns)
	}
	entry := parsed.Entries[0]
	if entry["name"] != "Mr. Hollywood (V1)" || entry["length"] != "3:01" || entry["leak_date"] != "2020" || entry["portion"] != "Full" {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestParseSheetInfersUnlabeledNameColumn(t *testing.T) {
	// Avicii "Self Released": the title column's header cell is blank, so no
	// column maps to name and the whole sheet parses to 0 entries. The most
	// consistently populated unlabeled column must be inferred as the name.
	sheet := Sheet{
		Name: "Self Released",
		Rows: [][]Cell{
			{{Value: "Era"}, {}, {Value: "Year"}, {}, {Value: "Length"}, {Value: "Leak Date"}, {Value: "Type"}},
			{{Value: "Early"}, {}, {Value: "2006"}, {Value: "L_t_1"}, {Value: "3:37"}, {Value: "2006"}, {Value: "Demo"}},
			{{Value: "Early"}, {}, {Value: "2006"}, {Value: "Brain [V1]"}, {Value: "4:01"}, {Value: "2006"}, {Value: "Demo"}},
			{{Value: "Early"}, {}, {Value: "2006"}, {Value: "Brain [V2]"}, {Value: "4:18"}, {Value: "2006"}, {Value: "Demo"}},
			{{Value: "Early"}, {}, {Value: "2006"}, {Value: "Exhibit A"}, {Value: "4:03"}, {Value: "2006"}, {Value: "Demo"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 4 {
		t.Fatalf("entry count = %d (columns=%#v)", parsed.EntryCount, parsed.Columns)
	}
	if parsed.Entries[0]["name"] != "L_t_1" || parsed.Entries[3]["name"] != "Exhibit A" {
		t.Fatalf("entries = %#v", parsed.Entries)
	}
}

func TestParseSheetKeepsSparseRowsThatAreNotEraHeaders(t *testing.T) {
	// A name-only row whose name does NOT contain the next era is a real
	// (if sparse) entry and must survive, inheriting the carried era.
	sheet := Sheet{
		Name: "Unreleased",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Title"}, {Value: "Description"}, {Value: "Quality"}, {Value: "Link"}},
			{{Value: "Red Light"}, {Value: "Cover Up (V1)"}, {Value: "fine"}, {Value: "High Quality"}, {Value: "https://example.com/1"}},
			{{}, {Value: "Mystery Song"}, {Value: "only a name and notes"}, {}, {}},
			{{Value: "Icedancer"}, {Value: "Frostbite"}, {Value: "fine"}, {Value: "High Quality"}, {Value: "https://example.com/2"}},
		},
	}
	parsed := ParseSheet(sheet)
	if parsed.EntryCount != 3 {
		t.Fatalf("entry count = %d: %#v", parsed.EntryCount, parsed.Entries)
	}
	if parsed.Entries[1]["name"] != "Mystery Song" || parsed.Entries[1]["era"] != "Red Light" {
		t.Fatalf("sparse row = %#v", parsed.Entries[1])
	}
}

func TestZeroEntryWarnings(t *testing.T) {
	junkRow := []Cell{{Value: "no name here"}, {}, {Value: "stray text"}}
	suspicious := Sheet{
		Name: "Unreleased",
		// A recognizable header followed by rows that all fail entry
		// filtering (no name) — content went in, nothing came out.
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Type"}, {Value: "Quality"}},
			junkRow, junkRow, junkRow, junkRow, junkRow,
		},
	}
	healthy := Sheet{
		Name: "Healthy",
		Rows: [][]Cell{
			{{Value: "Era"}, {Value: "Name"}, {Value: "Notes"}, {Value: "Link"}},
			{{Value: "Album"}, {Value: "Song"}, {Value: "fine"}, {Value: "https://example.com"}},
		},
	}
	form := Sheet{
		Name: "Form Responses",
		Rows: [][]Cell{
			{{Value: "Timestamp"}, {Value: "Type of Inquiry"}, {Value: "Song Name (Link)"}, {Value: "Song Link"}, {Value: "Fix Entry"}, {Value: "New Entry"}},
			junkRow, junkRow, junkRow, junkRow, junkRow,
		},
	}
	tiny := Sheet{
		Name: "Tiny",
		Rows: [][]Cell{{{Value: "just a note"}}, {{Value: "another"}}},
	}
	warnings := ZeroEntryWarnings(ParseWorkbook([]Sheet{suspicious, healthy, form, tiny}, "test"))
	if len(warnings) != 1 {
		t.Fatalf("warnings = %#v", warnings)
	}
	if !strings.Contains(warnings[0], `"Unreleased"`) || !strings.Contains(warnings[0], "manual review") {
		t.Fatalf("warning = %q", warnings[0])
	}
	if !strings.Contains(warnings[0], "0 entries from 6 non-empty rows") {
		t.Fatalf("warning row count = %q", warnings[0])
	}
}

func TestSourceKeyIsStableAndPositionFree(t *testing.T) {
	url := "https://docs.google.com/spreadsheets/d/abc123/edit?gid=42"
	key := SourceKey("spreadsheet", "abc123", "42", url, "50 Cent")
	if key != "spreadsheet:abc123:42|50 cent" {
		t.Fatalf("spreadsheet key = %q", key)
	}
	if key != SourceKey("spreadsheet", "abc123", "42", url, "50 cent") {
		t.Fatal("source key must be case-insensitive on name")
	}
	if SourceKey("document", "doc9", "", "u", "A") != "document:doc9|a" {
		t.Fatalf("document key = %q", SourceKey("document", "doc9", "", "u", "A"))
	}
	if SourceKey("other", "", "", "https://example.com/x", "A") != "url:https://example.com/x|a" {
		t.Fatalf("url key = %q", SourceKey("other", "", "", "https://example.com/x", "A"))
	}
}

func TestExtractHubReportsSkippedRows(t *testing.T) {
	rows := [][]Cell{
		nil, nil, nil, // header area, rows 1-3 are always ignored
		{{Value: "No Link Artist"}, {}, {Value: "Yes"}, {Value: "Yes"}},
		{{Value: "Weird Status", Hyperlink: "https://docs.google.com/spreadsheets/d/zzz/edit"}, {}, {Value: "?"}, {Value: "?"}},
		{{Value: "Good Artist", Hyperlink: "https://docs.google.com/spreadsheets/d/abc/edit?gid=1"}, {}, {Value: "Yes"}, {Value: "Yes"}},
		{}, // blank spacer — must NOT be reported
	}
	result := extractHubRows(rows)
	if len(result.Trackers) != 1 {
		t.Fatalf("trackers = %#v", result.Trackers)
	}
	if result.Trackers[0].SourceKey != "spreadsheet:abc:1|good artist" {
		t.Fatalf("source key = %q", result.Trackers[0].SourceKey)
	}
	if len(result.Skipped) != 2 {
		t.Fatalf("skipped = %#v", result.Skipped)
	}
	if result.Skipped[0].Row != 4 || result.Skipped[0].Name != "No Link Artist" {
		t.Fatalf("skip[0] = %#v", result.Skipped[0])
	}
	if result.Skipped[1].Row != 5 || result.Skipped[1].Reason == "" {
		t.Fatalf("skip[1] = %#v", result.Skipped[1])
	}
}

func hasTestFlag(flags []string, needle string) bool {
	for _, flag := range flags {
		if flag == needle {
			return true
		}
	}
	return false
}
