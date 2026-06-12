package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tracker/backend/internal/parser"
)

type issue struct {
	File               string   `json:"file"`
	Sheet              string   `json:"sheet"`
	HeaderRow          int      `json:"header_row"`
	Columns            []string `json:"columns"`
	Entries            int      `json:"entries"`
	MissingName        int      `json:"missing_name"`
	MissingEra         int      `json:"missing_era"`
	MissingNameSamples []int    `json:"missing_name_samples,omitempty"`
	MissingEraSamples  []int    `json:"missing_era_samples,omitempty"`
	Error              string   `json:"error,omitempty"`
}

func main() {
	dir := flag.String("dir", "", "directory of downloaded tracker files")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "usage: compat -dir PATH")
		os.Exit(2)
	}

	files, err := collect(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	ctx := context.Background()
	issues := []issue{}
	totalEntries := 0
	for _, file := range files {
		parsed, err := parser.ParseInput(ctx, client, file)
		if err != nil {
			issues = append(issues, issue{File: file, Error: err.Error()})
			continue
		}
		for _, sheet := range parsed.Sheets {
			totalEntries += sheet.EntryCount
			item := issue{
				File:      file,
				Sheet:     sheet.Name,
				HeaderRow: sheet.HeaderRow,
				Columns:   sheet.Columns,
				Entries:   sheet.EntryCount,
			}
			for _, entry := range sheet.Entries {
				row, _ := entry["row_number"].(int)
				if blank(entry["name"]) {
					item.MissingName++
					if len(item.MissingNameSamples) < 5 {
						item.MissingNameSamples = append(item.MissingNameSamples, row)
					}
				}
				if blank(entry["era"]) {
					item.MissingEra++
					if len(item.MissingEraSamples) < 5 {
						item.MissingEraSamples = append(item.MissingEraSamples, row)
					}
				}
			}
			if item.MissingName > 0 || item.MissingEra > 0 {
				issues = append(issues, item)
			}
		}
	}
	report := map[string]any{
		"files":         len(files),
		"total_entries": totalEntries,
		"issues":        issues,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)
	if len(issues) > 0 {
		os.Exit(1)
	}
}

func collect(root string) ([]string, error) {
	files := []string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasSuffix(d.Name(), "-tabs") {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".xlsx", ".csv", ".tsv", ".html", ".htm":
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func blank(value any) bool {
	if value == nil {
		return true
	}
	return strings.TrimSpace(fmt.Sprint(value)) == ""
}
