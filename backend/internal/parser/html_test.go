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
