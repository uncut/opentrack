package parser

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// TestReadXLSXBytesRejectsOversizedPart feeds a part that inflates past the
// per-part decompression cap and asserts the parse is refused rather than
// buffering it all into memory.
func TestReadXLSXBytesRejectsOversizedPart(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("xl/sharedStrings.xml")
	if err != nil {
		t.Fatal(err)
	}
	// Highly compressible payload larger than maxDecompressedPerPart.
	chunk := bytes.Repeat([]byte("A"), 1<<20)
	for written := 0; written <= maxDecompressedPerPart; written += len(chunk) {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = ReadXLSXBytes(buf.Bytes())
	if err == nil || !strings.Contains(err.Error(), "decompression limit") {
		t.Fatalf("expected decompression-limit error, got %v", err)
	}
}

// TestReadXLSXBytesMediaDoesNotConsumeBudget builds a workbook whose anchored
// album art sums past the whole decompression budget (the Joji tracker shape:
// ~480 MB of images). Media must load lazily — the parse must succeed, later
// sheets must still be readable, and the one divider image must still come out.
func TestReadXLSXBytesMediaDoesNotConsumeBudget(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	cell := func(ref, value string) string {
		return `<c r="` + ref + `" t="str"><v>` + value + `</v></c>`
	}
	write("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Unreleased" sheetId="1" r:id="rId1"/><sheet name="Second" sheetId="2" r:id="rId2"/></sheets></workbook>`)
	write("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`)
	write("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheetData>`+
		`<row r="1">`+cell("A1", "Era")+cell("B1", "Name")+cell("C1", "Notes")+cell("D1", "Type")+`</row>`+
		`<row r="2">`+cell("B2", "Album (2017)")+cell("C2", "divider")+`</row>`+
		`<row r="3">`+cell("A3", "Album")+cell("B3", "Song")+cell("C3", "fine")+cell("D3", "Demo")+`</row>`+
		`</sheetData><drawing r:id="rId1"/></worksheet>`)
	write("xl/worksheets/_rels/sheet1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="../drawings/drawing1.xml"/></Relationships>`)
	// One small loadable image on the divider row, plus enough big ones
	// (each under the per-image cap) to blow the total budget if read eagerly.
	bigCount := maxDecompressedTotal/maxImageBytes + 2
	anchors := `<xdr:oneCellAnchor><xdr:from><xdr:col>4</xdr:col><xdr:row>1</xdr:row></xdr:from><xdr:pic><xdr:blipFill><a:blip r:embed="rIdSmall"/></xdr:blipFill></xdr:pic></xdr:oneCellAnchor>`
	rels := `<Relationship Id="rIdSmall" Target="../media/image0.png"/>`
	for i := 1; i <= bigCount; i++ {
		id := "rId" + strconv.Itoa(i)
		row := strconv.Itoa(10 + i)
		anchors += `<xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:row>` + row + `</xdr:row></xdr:from><xdr:pic><xdr:blipFill><a:blip r:embed="` + id + `"/></xdr:blipFill></xdr:pic></xdr:oneCellAnchor>`
		rels += `<Relationship Id="` + id + `" Target="../media/image` + strconv.Itoa(i) + `.png"/>`
	}
	write("xl/drawings/drawing1.xml", `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+anchors+`</xdr:wsDr>`)
	write("xl/drawings/_rels/drawing1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+rels+`</Relationships>`)
	pngMagic := "\x89PNG\r\n\x1a\n"
	write("xl/media/image0.png", pngMagic+strings.Repeat("\x00", 64))
	bigImage := pngMagic + strings.Repeat("\x00", maxImageBytes-len(pngMagic))
	for i := 1; i <= bigCount; i++ {
		write("xl/media/image"+strconv.Itoa(i)+".png", bigImage)
	}
	write("xl/worksheets/sheet2.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
		`<row r="1">`+cell("A1", "Era")+cell("B1", "Name")+cell("C1", "Notes")+cell("D1", "Type")+`</row>`+
		`<row r="2">`+cell("A2", "Era X")+cell("B2", "Later Song")+cell("C2", "fine")+cell("D2", "Demo")+`</row>`+
		`</sheetData></worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	sheets, err := ReadXLSXBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	parsed := ParseWorkbook(sheets, "test")
	if parsed.EntryCount != 2 {
		t.Fatalf("entry count = %d: %+v", parsed.EntryCount, parsed.Sheets)
	}
	if parsed.Sheets[1].EntryCount != 1 {
		t.Fatalf("sheet after media was not parsed: %+v", parsed.Sheets[1])
	}
	images := parsed.Sheets[0].EraImages
	if len(images) != 1 || images[0].Era != "Album" || images[0].Mime != "image/png" || len(images[0].Data) == 0 {
		t.Fatalf("era images = %#v", images)
	}
}

// TestReadXLSXBytesRejectsTooManyEntries asserts the central-directory entry
// cap fires before any decompression work.
func TestReadXLSXBytesRejectsTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i <= maxZipEntries; i++ {
		name := "f" + strconv.Itoa(i) + ".xml"
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := ReadXLSXBytes(buf.Bytes())
	if err == nil || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("expected too-many-entries error, got %v", err)
	}
}
