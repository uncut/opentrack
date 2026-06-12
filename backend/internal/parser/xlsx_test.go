package parser

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestReadCellFormulaUsesCachedValue(t *testing.T) {
	value := readTestCell(t, `<c r="A1" t="str"><f>IFERROR(__xludf.DUMMYFUNCTION("COUNTIFS(A:A, INDIRECT(ADDRESS(ROW()+2, COLUMN())))"),"2 Total&#10;2 Feature(s)")</f><v>2 Total&#10;2 Feature(s)</v></c>`, "str", nil)
	if value != "2 Total\n2 Feature(s)" {
		t.Fatalf("value = %#v", value)
	}
}

func TestReadCellFormulaWithoutCachedValueIsBlank(t *testing.T) {
	value := readTestCell(t, `<c r="A1" t="str"><f>IFERROR(__xludf.DUMMYFUNCTION("COUNTIFS(A:A, A2)"),"2 Total")</f></c>`, "str", nil)
	if value != nil {
		t.Fatalf("value = %#v", value)
	}
}

func TestReadCellSharedStringStillWorks(t *testing.T) {
	value := readTestCell(t, `<c r="A1" t="s"><v>1</v></c>`, "s", []string{"zero", "one"})
	if value != "one" {
		t.Fatalf("value = %#v", value)
	}
}

func readTestCell(t *testing.T, cellXML, typ string, shared []string) any {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(cellXML))
	for {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "c" {
			value, err := readCell(decoder, typ, shared)
			if err != nil {
				t.Fatal(err)
			}
			return value
		}
	}
}
