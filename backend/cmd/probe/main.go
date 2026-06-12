// Probe: run the production parse chain (ParseInput -> FetchGoogleSheet)
// against a single tracker URL and report what happens at each stage.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"tracker/backend/internal/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: probe URL")
		os.Exit(2)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	start := time.Now()
	parsed, err := parser.ParseInput(context.Background(), client, os.Args[1])
	if err != nil {
		fmt.Printf("FAILED after %s: %v\n", time.Since(start).Round(time.Millisecond), err)
		os.Exit(1)
	}
	fmt.Printf("OK after %s: %d sheets, %d entries\n", time.Since(start).Round(time.Millisecond), parsed.SheetCount, parsed.EntryCount)
	for _, sheet := range parsed.Sheets {
		fmt.Printf("  %-30s header_row=%-3d rows=%-5d entries=%d\n", sheet.Name, sheet.HeaderRow, sheet.SourceRows, sheet.EntryCount)
		for _, image := range sheet.EraImages {
			source := fmt.Sprintf("%d bytes %s", len(image.Data), image.Mime)
			if image.URL != "" {
				source = image.URL
			}
			fmt.Printf("    ERA IMAGE %-30q row=%-5d %s\n", image.Era, image.SourceRow, source)
		}
	}
	for _, warning := range parser.ZeroEntryWarnings(parsed) {
		fmt.Printf("  REVIEW: %s\n", warning)
	}
}
