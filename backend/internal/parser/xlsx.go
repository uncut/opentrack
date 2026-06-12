package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	sheetNS     = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	relNS       = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeRelNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

// Decompression-bomb guards. An .xlsx is a zip, so a few KB of compressed input
// can inflate to gigabytes. These bound a single workbook parse: any one part,
// the sum of all parts, and the number of entries.
const (
	maxDecompressedPerPart = 64 << 20  // 64 MB — any single XML part
	maxDecompressedTotal   = 128 << 20 // 128 MB — sum across all parts read
	maxZipEntries          = 2048      // central-directory entries
)

// zipBudget tracks how many decompressed bytes a workbook parse may still read,
// so many small-but-explosive parts cannot sum past the total cap.
type zipBudget struct {
	remaining int64
}

func newZipBudget() *zipBudget { return &zipBudget{remaining: maxDecompressedTotal} }

// read decompresses one zip part, refusing to exceed the per-part or remaining
// total budget. It reads one byte past each limit so an overrun is detected
// rather than silently truncating (which would corrupt the parse).
func (b *zipBudget) read(file *zip.File) ([]byte, error) {
	if file == nil {
		return nil, fmt.Errorf("missing xlsx part")
	}
	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	limit := min(int64(maxDecompressedPerPart), b.remaining)
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("xlsx part %q exceeds decompression limit (possible zip bomb)", file.Name)
	}
	b.remaining -= int64(len(data))
	return data, nil
}

func ReadInput(ctx context.Context, client *http.Client, source string) ([]Sheet, error) {
	if IsGoogleSheetURL(source) {
		return FetchGoogleSheet(ctx, client, source)
	}
	ext := strings.ToLower(filepath.Ext(source))
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(filepath.Base(source), ext)
	switch ext {
	case ".xlsx":
		return ReadXLSXBytes(data)
	case ".csv":
		return ReadCSVBytes(name, data, ',')
	case ".tsv":
		return ReadCSVBytes(name, data, '\t')
	case ".html", ".htm":
		return ReadHTMLBytes(ctx, client, data)
	default:
		return nil, fmt.Errorf("unsupported spreadsheet type: %s", ext)
	}
}

func ReadCSVBytes(name string, data []byte, delimiter rune) ([]Sheet, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	rows := make([][]Cell, len(records))
	for i, record := range records {
		rows[i] = make([]Cell, len(record))
		for j, value := range record {
			rows[i][j] = Cell{Value: value}
		}
	}
	return []Sheet{{Name: name, Rows: rows}}, nil
}

func ReadXLSXBytes(data []byte) ([]Sheet, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(reader.File) > maxZipEntries {
		return nil, fmt.Errorf("xlsx has too many entries (%d > %d)", len(reader.File), maxZipEntries)
	}
	files := map[string]*zip.File{}
	for _, file := range reader.File {
		files[file.Name] = file
	}
	budget := newZipBudget()
	shared, err := readSharedStrings(files, budget)
	if err != nil {
		return nil, err
	}
	targets, err := sheetTargets(files, budget)
	if err != nil {
		return nil, err
	}
	out := make([]Sheet, 0, len(targets))
	for _, target := range targets {
		data, err := budget.read(files[target.Path])
		if err != nil {
			return nil, err
		}
		rows, err := readSheet(files, target.Path, data, shared, budget)
		if err != nil {
			return nil, err
		}
		rows = attachSheetImages(rows, readSheetImages(files, target.Path, data, budget))
		out = append(out, Sheet{Name: target.Name, Rows: rows})
	}
	return out, nil
}

type workbookSheet struct {
	Name string
	Path string
}

func readSharedStrings(files map[string]*zip.File, budget *zipBudget) ([]string, error) {
	file := files["xl/sharedStrings.xml"]
	if file == nil {
		return nil, nil
	}
	data, err := budget.read(file)
	if err != nil {
		return nil, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	values := []string{}
	var current strings.Builder
	inSI := false
	inT := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch tok := token.(type) {
		case xml.StartElement:
			if tok.Name.Local == "si" {
				inSI = true
				current.Reset()
			}
			if inSI && tok.Name.Local == "t" {
				inT = true
			}
		case xml.CharData:
			if inSI && inT {
				current.WriteString(string(tok))
			}
		case xml.EndElement:
			if tok.Name.Local == "t" {
				inT = false
			}
			if tok.Name.Local == "si" {
				values = append(values, current.String())
				inSI = false
			}
		}
	}
	return values, nil
}

func sheetTargets(files map[string]*zip.File, budget *zipBudget) ([]workbookSheet, error) {
	workbookBytes, err := budget.read(files["xl/workbook.xml"])
	if err != nil {
		return nil, err
	}
	relsBytes, err := budget.read(files["xl/_rels/workbook.xml.rels"])
	if err != nil {
		return nil, err
	}
	var workbook struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(workbookBytes, &workbook); err != nil {
		return nil, err
	}
	if err := xml.Unmarshal(relsBytes, &rels); err != nil {
		return nil, err
	}
	byID := map[string]string{}
	for _, rel := range rels.Rels {
		target := rel.Target
		if !strings.HasPrefix(target, "/") {
			target = filepath.ToSlash(filepath.Clean(filepath.Join("xl", target)))
		} else {
			target = strings.TrimPrefix(target, "/")
		}
		byID[rel.ID] = target
	}
	out := make([]workbookSheet, 0, len(workbook.Sheets))
	for _, sheet := range workbook.Sheets {
		out = append(out, workbookSheet{Name: sheet.Name, Path: byID[sheet.ID]})
	}
	return out, nil
}

func readSheet(files map[string]*zip.File, path string, data []byte, shared []string, budget *zipBudget) ([][]Cell, error) {
	links := readXLSXHyperlinks(files, path, data, budget)
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]Cell
	var current []Cell
	inRow := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch tok := token.(type) {
		case xml.StartElement:
			if tok.Name.Local == "row" {
				inRow = true
				current = nil
				// Honor the absolute row position: writers may omit empty
				// rows, and drawing anchors (era images) reference absolute
				// row indices — appending blindly would shift everything.
				if rowNum, err := strconv.Atoi(attr(tok, "r")); err == nil && rowNum > len(rows) && rowNum <= len(rows)+maxRowGap {
					for len(rows) < rowNum-1 {
						rows = append(rows, nil)
					}
				}
			}
			if inRow && tok.Name.Local == "c" {
				ref, typ := attr(tok, "r"), attr(tok, "t")
				index := columnIndex(ref)
				for len(current) <= index {
					current = append(current, Cell{})
				}
				value, err := readCell(decoder, typ, shared)
				if err != nil {
					return nil, err
				}
				current[index] = Cell{Value: value, Hyperlink: links[ref]}
			}
		case xml.EndElement:
			if tok.Name.Local == "row" {
				rows = append(rows, current)
				inRow = false
			}
		}
	}
	return rows, nil
}

// maxRowGap bounds how many missing rows are back-filled when a sheet skips
// row numbers, so a hostile r="1000000000" cannot balloon memory.
const maxRowGap = 50_000

func readCell(decoder *xml.Decoder, typ string, shared []string) (any, error) {
	var raw strings.Builder
	capturingValue := false
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch tok := token.(type) {
		case xml.StartElement:
			if tok.Name.Local == "v" || tok.Name.Local == "t" {
				capturingValue = true
			}
		case xml.CharData:
			if capturingValue {
				raw.WriteString(string(tok))
			}
		case xml.EndElement:
			if tok.Name.Local == "v" || tok.Name.Local == "t" {
				capturingValue = false
			}
			if tok.Name.Local == "c" {
				value := strings.TrimSpace(raw.String())
				if value == "" {
					return nil, nil
				}
				if typ == "s" {
					index, _ := strconv.Atoi(value)
					if index >= 0 && index < len(shared) {
						return shared[index], nil
					}
				}
				if typ == "b" {
					return value == "1", nil
				}
				return value, nil
			}
		}
	}
}

func readXLSXHyperlinks(files map[string]*zip.File, path string, sheetXML []byte, budget *zipBudget) map[string]string {
	relPath := filepath.ToSlash(filepath.Join(filepath.Dir(path), "_rels", filepath.Base(path)+".rels"))
	relTargets := map[string]string{}
	if file := files[relPath]; file != nil {
		if data, err := budget.read(file); err == nil {
			var rels struct {
				Rels []struct {
					ID     string `xml:"Id,attr"`
					Target string `xml:"Target,attr"`
				} `xml:"Relationship"`
			}
			_ = xml.Unmarshal(data, &rels)
			for _, rel := range rels.Rels {
				relTargets[rel.ID] = rel.Target
			}
		}
	}
	var root struct {
		Links []struct {
			Ref      string `xml:"ref,attr"`
			ID       string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			Location string `xml:"location,attr"`
		} `xml:"hyperlinks>hyperlink"`
	}
	_ = xml.Unmarshal(sheetXML, &root)
	links := map[string]string{}
	for _, link := range root.Links {
		target := relTargets[link.ID]
		if link.Location != "" && target != "" {
			target += "#" + link.Location
		} else if link.Location != "" {
			target = "#" + link.Location
		}
		if target == "" {
			continue
		}
		for _, cell := range expandRef(link.Ref) {
			links[cell] = target
		}
	}
	return links
}

func attr(el xml.StartElement, name string) string {
	for _, attr := range el.Attr {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

var colLettersRE = regexp.MustCompile(`[^A-Za-z]`)
var colDigitsRE = regexp.MustCompile(`[^0-9]`)

func columnIndex(ref string) int {
	letters := colLettersRE.ReplaceAllString(ref, "")
	index := 0
	for _, r := range letters {
		index = index*26 + int(r&^32) - 64
	}
	if index == 0 {
		return 0
	}
	return index - 1
}

func expandRef(ref string) []string {
	if !strings.Contains(ref, ":") {
		return []string{ref}
	}
	parts := strings.SplitN(ref, ":", 2)
	startCol, startRow := splitRef(parts[0])
	endCol, endRow := splitRef(parts[1])
	if startRow != endRow {
		return []string{parts[0]}
	}
	out := []string{}
	for col := startCol; col <= endCol; col++ {
		out = append(out, joinRef(col, startRow))
	}
	return out
}

func splitRef(ref string) (int, int) {
	row, _ := strconv.Atoi(colDigitsRE.ReplaceAllString(ref, ""))
	return columnIndex(ref), row
}

func joinRef(col, row int) string {
	col++
	var letters string
	for col > 0 {
		rem := (col - 1) % 26
		letters = string(rune('A'+rem)) + letters
		col = (col - 1) / 26
	}
	return fmt.Sprintf("%s%d", letters, row)
}
