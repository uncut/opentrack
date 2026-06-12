package parser

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

// Bounds for embedded workbook images. Era artwork is small; anything huge
// is either decoration or abuse and gets skipped.
const (
	maxImageBytes    = 8 << 20 // 8 MB per image
	maxImagesPerPart = 256     // anchors honored per sheet
)

type anchorKey struct {
	Row int // 1-based, matching Sheet.Rows indexing + 1
	Col int // 0-based
}

type sheetImage struct {
	Load func() (data []byte, mime string)
}

// readSheetImages finds images embedded in a worksheet's drawing part and
// returns LAZY loaders keyed by the anchor cell. Media bytes are NOT charged
// to the workbook decompression budget: real trackers carry hundreds of MB of
// album art, and reading it eagerly starved the budget before later sheets
// could even be parsed. Only images that become era artwork are ever loaded,
// each individually capped. Failures return an empty map — images are an
// enhancement and must never fail a parse.
func readSheetImages(files map[string]*zip.File, sheetPath string, sheetXML []byte, budget *zipBudget) map[anchorKey]sheetImage {
	out := map[anchorKey]sheetImage{}
	sheetRels := readRelTargets(files, sheetPath, budget)
	var sheet struct {
		Drawings []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"drawing"`
	}
	if err := xml.Unmarshal(sheetXML, &sheet); err != nil {
		return out
	}
	for _, ref := range sheet.Drawings {
		drawingPath := resolveRelTarget(sheetPath, sheetRels[ref.ID])
		if drawingPath == "" {
			continue
		}
		drawingXML, err := budget.read(files[drawingPath])
		if err != nil {
			continue
		}
		drawingRels := readRelTargets(files, drawingPath, budget)
		var drawing struct {
			OneCell []xlsxAnchor `xml:"oneCellAnchor"`
			TwoCell []xlsxAnchor `xml:"twoCellAnchor"`
		}
		if err := xml.Unmarshal(drawingXML, &drawing); err != nil {
			continue
		}
		anchors := append(drawing.OneCell, drawing.TwoCell...)
		if len(anchors) > maxImagesPerPart {
			anchors = anchors[:maxImagesPerPart]
		}
		for _, anchor := range anchors {
			embed := anchor.Pic.BlipFill.Blip.Embed
			if embed == "" {
				continue
			}
			mediaPath := resolveRelTarget(drawingPath, drawingRels[embed])
			if mediaPath == "" {
				continue
			}
			file := files[mediaPath]
			if file == nil || file.UncompressedSize64 == 0 || file.UncompressedSize64 > maxImageBytes {
				continue
			}
			key := anchorKey{Row: anchor.From.Row + 1, Col: anchor.From.Col}
			if _, exists := out[key]; !exists {
				out[key] = sheetImage{Load: imageLoader(file)}
			}
		}
	}
	return out
}

// imageLoader returns a closure that decompresses one media part on demand,
// enforcing the per-image cap even if the zip header lied about the size.
func imageLoader(file *zip.File) func() ([]byte, string) {
	return func() ([]byte, string) {
		rc, err := file.Open()
		if err != nil {
			return nil, ""
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, maxImageBytes+1))
		if err != nil || len(data) == 0 || len(data) > maxImageBytes {
			return nil, ""
		}
		mime := http.DetectContentType(data)
		if !strings.HasPrefix(mime, "image/") || mime == "image/svg+xml" {
			return nil, ""
		}
		return data, mime
	}
}

type xlsxAnchor struct {
	From struct {
		Col int `xml:"col"`
		Row int `xml:"row"`
	} `xml:"from"`
	Pic struct {
		BlipFill struct {
			Blip struct {
				Embed string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships embed,attr"`
			} `xml:"blip"`
		} `xml:"blipFill"`
	} `xml:"pic"`
}

// attachSheetImages places extracted images onto their anchor cells, growing
// rows as needed (an image can be anchored past the last data cell).
func attachSheetImages(rows [][]Cell, images map[anchorKey]sheetImage) [][]Cell {
	for key, image := range images {
		rowIndex := key.Row - 1
		if rowIndex < 0 || key.Col < 0 || key.Col > 1024 || rowIndex >= len(rows)+maxRowGap {
			continue
		}
		for len(rows) <= rowIndex {
			rows = append(rows, nil)
		}
		for len(rows[rowIndex]) <= key.Col {
			rows[rowIndex] = append(rows[rowIndex], Cell{})
		}
		rows[rowIndex][key.Col].ImageLoad = image.Load
	}
	return rows
}

// readRelTargets loads the .rels part for an xlsx part and returns its
// relationship id -> raw target map.
func readRelTargets(files map[string]*zip.File, partPath string, budget *zipBudget) map[string]string {
	relPath := filepath.ToSlash(filepath.Join(filepath.Dir(partPath), "_rels", filepath.Base(partPath)+".rels"))
	out := map[string]string{}
	file := files[relPath]
	if file == nil {
		return out
	}
	data, err := budget.read(file)
	if err != nil {
		return out
	}
	var rels struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(data, &rels); err != nil {
		return out
	}
	for _, rel := range rels.Rels {
		out[rel.ID] = rel.Target
	}
	return out
}

// resolveRelTarget resolves a relationship target (usually relative, e.g.
// "../media/image1.jpg") against the part that referenced it, refusing paths
// that escape the archive root.
func resolveRelTarget(fromPart, target string) string {
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "/") {
		target = strings.TrimPrefix(target, "/")
	} else {
		target = filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(fromPart), target)))
	}
	if strings.HasPrefix(target, "..") {
		return ""
	}
	return target
}
