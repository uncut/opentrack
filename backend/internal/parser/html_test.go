package parser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadHTMLTabRefsDecodesGoogleItems(t *testing.T) {
	html := `<script>
var gidMatch = /gid=(-?[0-9]+)/.exec(window.location.hash); var gid = gidMatch ? gidMatch[1] : null;var items = [];
items.push({name: "⭐ Best Of", pageUrl: "https:\/\/docs.google.com\/spreadsheets\/d\/1CMwzf-YO7yoNr5d-dsAOGFfHnYfGwXSFh1glniNlrck\/htmlview\/sheet?headers\x3dtrue&gid=1786593483", gid: "1786593483",initialSheet: ("1786593483" == gid)});
items.push({name: "Art \/ Images", pageUrl: "https:\/\/docs.google.com\/spreadsheets\/d\/1CMwzf-YO7yoNr5d-dsAOGFfHnYfGwXSFh1glniNlrck\/htmlview\/sheet?headers\x3dtrue&gid=538700671", gid: "538700671",initialSheet: ("538700671" == gid)});
</script>`
	refs := readHTMLTabRefs(html)
	if len(refs) != 2 {
		t.Fatalf("refs len = %d", len(refs))
	}
	if refs[0].Name != "⭐ Best Of" {
		t.Fatalf("first name = %q", refs[0].Name)
	}
	if refs[1].Name != "Art / Images" {
		t.Fatalf("second name = %q", refs[1].Name)
	}
	want := "https://docs.google.com/spreadsheets/d/1CMwzf-YO7yoNr5d-dsAOGFfHnYfGwXSFh1glniNlrck/htmlview/sheet?headers=true&gid=1786593483"
	if refs[0].URL != want {
		t.Fatalf("url = %q", refs[0].URL)
	}
}

func TestReadHTMLBytesSkipsBrokenChildTabs(t *testing.T) {
	goodHTML := `<html><head><title>Good</title></head><body><table class="waffle"><tbody><tr><th>1</th><td>Era</td><td>Name</td></tr><tr><th>2</th><td>Era</td><td>Song</td></tr></tbody></table></body></html>`
	badHTML := `<html><title>Bad</title><body>no table</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good":
			_, _ = w.Write([]byte(goodHTML))
		default:
			_, _ = w.Write([]byte(badHTML))
		}
	}))
	defer srv.Close()
	parent := `<script>var items = [];
items.push({name: "Good", pageUrl: "` + srv.URL + `/good", gid: "1"});
items.push({name: "Bad", pageUrl: "` + srv.URL + `/bad", gid: "2"});
</script>`
	sheets, err := ReadHTMLBytes(context.Background(), srv.Client(), []byte(parent))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 1 || sheets[0].Name != "Good" {
		t.Fatalf("sheets = %#v", sheets)
	}
}

func TestReadHTMLBytesKeepsGridChunksInTheirTab(t *testing.T) {
	const chunked = `<table class="waffle no-grid">
		<tr><th>1</th><td>Era</td><td>Name</td><td>Link</td></tr>
		<tr><th>2</th><td>Early</td><td>First</td><td></td></tr>
	</table>
	<div class="grid-chunk" style="contain-intrinsic-size: auto none auto 100px">
		<table class="waffle no-grid"><colgroup></colgroup>
			<tr><th>3</th><td></td><td>Second</td><td><a href="https://example.org/song">Listen</a></td></tr>
		</table>
	</div>
	<div class="grid-chunk"><table class="waffle">
		<tr><th>4</th><td>Late</td><td>Third</td><td></td></tr>
	</table></div>`
	const parent = `<script>
		items.push({name: "Unreleased", pageUrl: "https://example.org/sheet?gid=1"});
		items.push({name: "Released", pageUrl: "https://example.org/sheet?gid=2"});
	</script>`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("gid") == "1" {
			return textResponse(http.StatusOK, chunked), nil
		}
		return textResponse(http.StatusOK, googleHTMLTable()), nil
	})}
	sheets, err := ReadHTMLBytes(context.Background(), client, []byte(parent))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 2 || sheets[0].Name != "Unreleased" || sheets[1].Name != "Released" {
		t.Fatalf("unexpected sheets: %#v", sheets)
	}
	parsed := ParseSheet(sheets[0])
	if parsed.EntryCount != 3 || parsed.Entries[0]["name"] != "First" || parsed.Entries[2]["name"] != "Third" {
		t.Fatalf("unexpected entries: %#v", parsed.Entries)
	}
	second := parsed.Entries[1]
	if second["name"] != "Second" || second["era"] != "Early" || second["row_number"] != 3 {
		t.Fatalf("first entry in continuation: %#v", second)
	}
	if got := sheets[0].Rows[2][2].Hyperlink; got != "https://example.org/song" {
		t.Fatalf("continuation link = %q", got)
	}
}

func TestReadHTMLBytesKeepsIndependentTablesSeparate(t *testing.T) {
	html := `<title>Catalog</title>
		<table class="waffle"><tr><td>First</td></tr></table>
		<div class="grid-chunk visible"><table class="waffle"><tr><td>More</td></tr></table></div>
		<div class="ritz grid-container"><table class="waffle"><tr><td>Second</td></tr></table></div>`
	sheets, err := ReadHTMLBytes(context.Background(), nil, []byte(html))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 2 || sheets[0].Name != "Catalog 1" || sheets[1].Name != "Catalog 2" ||
		len(sheets[0].Rows) != 2 || len(sheets[1].Rows) != 1 || sheets[1].Rows[0][0].Value != "Second" {
		t.Fatalf("unexpected sheets: %#v", sheets)
	}
}
