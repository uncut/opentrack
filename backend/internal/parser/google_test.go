package parser

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFetchGoogleSheetTriesWorkbookThenFullHTMLForGIDURL(t *testing.T) {
	requests := []string{}
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.Path+"?"+req.URL.RawQuery)
		if req.URL.Query().Get("format") == "xlsx" {
			return textResponse(http.StatusUnauthorized, ""), nil
		}
		if strings.HasSuffix(req.URL.Path, "/htmlview") {
			return textResponse(http.StatusOK, googleHTMLTable()), nil
		}
		if req.URL.Query().Get("format") == "csv" {
			t.Fatalf("csv fallback should not be requested after htmlview succeeds")
		}
		return textResponse(http.StatusNotFound, ""), nil
	})}

	sheets, err := FetchGoogleSheet(context.Background(), client, "https://docs.google.com/spreadsheets/u/0/d/sheet-id/htmlview#gid=42")
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 1 {
		t.Fatalf("sheet count = %d", len(sheets))
	}
	if got := sheets[0].Rows[1][1].Value; got != "HTML Song" {
		t.Fatalf("html row value = %#v", got)
	}
	want := []string{
		"/spreadsheets/d/sheet-id/export?format=xlsx",
		"/spreadsheets/d/sheet-id/htmlview?",
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s", strings.Join(requests, "\n"))
	}
}

func TestFetchGoogleSheetUsesCSVOnlyAfterWorkbookAndHTMLFail(t *testing.T) {
	requests := []string{}
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.Path+"?"+req.URL.RawQuery)
		switch req.URL.Query().Get("format") {
		case "xlsx":
			return textResponse(http.StatusUnauthorized, ""), nil
		case "csv":
			return textResponse(http.StatusOK, "Era,Name\nCSV Era,CSV Song\n"), nil
		}
		if strings.HasSuffix(req.URL.Path, "/htmlview") {
			return textResponse(http.StatusUnauthorized, ""), nil
		}
		return textResponse(http.StatusNotFound, ""), nil
	})}

	sheets, err := FetchGoogleSheet(context.Background(), client, "https://docs.google.com/spreadsheets/d/sheet-id/edit?gid=42")
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 1 || sheets[0].Name != "gid-42" {
		t.Fatalf("sheets = %#v", sheets)
	}
	if got := sheets[0].Rows[1][1].Value; got != "CSV Song" {
		t.Fatalf("csv row value = %#v", got)
	}
	want := []string{
		"/spreadsheets/d/sheet-id/export?format=xlsx",
		"/spreadsheets/d/sheet-id/htmlview?",
		"/spreadsheets/d/sheet-id/export?format=csv&gid=42",
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s", strings.Join(requests, "\n"))
	}
}

func googleHTMLTable() string {
	return `<html><head><title>HTML Sheet</title></head><body><table class="waffle"><tbody><tr><th>1</th><td>Era</td><td>Name</td></tr><tr><th>2</th><td>HTML Era</td><td>HTML Song</td></tr></tbody></table></body></html>`
}

func textResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
