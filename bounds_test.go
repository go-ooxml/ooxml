package ooxml

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-ooxml/opc"
	"github.com/go-richdoc/richdoc"
)

// wideSheet is one cell in the last column followed by empty rows: the smallest
// way to ask for a wide and tall rectangle.
func wideSheet(rows int) string {
	return `<?xml version="1.0"?><worksheet xmlns="x"><sheetData><row><c r="XFD1"><v>1</v></c></row>` +
		strings.Repeat("<row/>", rows-1) + `</sheetData></worksheet>`
}

func wideBook(t *testing.T, sheets, rows int) []byte {
	t.Helper()
	list := strings.Repeat(`<sheet name="s" sheetId="1" r:id="rId1"/>`, sheets)
	return xlsxOf(t, map[string]string{"xl/worksheets/sheet1.xml": wideSheet(rows)},
		list, map[string]string{"rId1": "worksheets/sheet1.xml"})
}

func wantTooLarge(t *testing.T, err error, limit int) {
	t.Helper()
	var le *LimitError
	if !errors.As(err, &le) || !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want a *LimitError matching ErrTooLarge", err)
	}
	if le.Limit != limit {
		t.Errorf("Limit = %d, want %d", le.Limit, limit)
	}
}

func TestPaddingASheetToAHugeRectangleIsRefused(t *testing.T) {
	// 2 000 × 16 384 = 32 768 000 cells from under two kilobytes. A literal,
	// so that raising the constant cannot raise the assertion with it.
	_, err := ParseWorkbook(wideBook(t, 1, 2000), opc.Limits{})
	wantTooLarge(t, err, 4194304)
	if !strings.Contains(err.Error(), "4194304 table cells") {
		t.Errorf("err = %v", err)
	}
}

func TestTheCellBudgetIsSharedByTheSheets(t *testing.T) {
	// Each sheet is 2 × 16 384 cells; the second one does not fit.
	const one = 2 * 16384
	book := wideBook(t, 2, 2)
	_, err := ParseWorkbookContext(context.Background(), book, opc.Limits{}, Options{MaxCells: 2*one - 1})
	wantTooLarge(t, err, 2*one-1)

	doc, err := ParseWorkbookContext(context.Background(), book, opc.Limits{}, Options{MaxCells: 2 * one})
	if err != nil {
		t.Fatalf("a workbook exactly at the budget: %v", err)
	}
	tables := 0
	for _, b := range doc.Blocks {
		if tb, ok := b.(richdoc.Table); ok {
			tables++
			if len(tb.Rows) != 2 || len(tb.Rows[1]) != 16384 {
				t.Errorf("table is %d × %d", len(tb.Rows), len(tb.Rows[1]))
			}
		}
	}
	if tables != 2 {
		t.Errorf("tables = %d", tables)
	}
}

// doneAfter is a context whose Err turns into Canceled on the nth call.
type doneAfter struct {
	context.Context
	n int
}

func (c *doneAfter) Err() error {
	if c.n--; c.n < 0 {
		return context.Canceled
	}
	return nil
}

func TestParseWorkbookStopsWhenItsContextIsDone(t *testing.T) {
	book := xlsxOf(t, map[string]string{
		"xl/worksheets/sheet1.xml": wideSheet(3),
		"xl/sharedStrings.xml":     `<?xml version="1.0"?><sst xmlns="x"><si><t>a</t></si></sst>`,
	}, `<sheet name="s" sheetId="1" r:id="rId1"/>`,
		map[string]string{"rId1": "worksheets/sheet1.xml", "rId2": "sharedStrings.xml"})
	// The looks, in order: on entry, at the shared string, before the sheet, at
	// each of 3 rows. The error names the part being read when it was noticed,
	// which is what tells one look from the next; a look between parts names
	// none.
	const sheet = "xl/worksheets/sheet1.xml"
	for n, part := range []string{"", "xl/sharedStrings.xml", "", sheet, sheet, sheet} {
		_, err := ParseWorkbookContext(&doneAfter{context.Background(), n}, book, opc.Limits{}, Options{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled at look %d: err = %v", n+1, err)
		}
		if part == "" && err != context.Canceled {
			t.Errorf("cancelled at look %d: err = %v, want it unwrapped", n+1, err)
		}
		if !strings.Contains(err.Error(), part) {
			t.Errorf("cancelled at look %d: err = %v, want it from %s", n+1, err, part)
		}
	}
	if _, err := ParseWorkbookContext(&doneAfter{context.Background(), 6}, book, opc.Limits{}, Options{}); err != nil {
		t.Errorf("never cancelled: %v", err)
	}
}

// A sheet with no row is still opened, so it is still a place to stop.
func TestEverySheetIsALookAtTheContext(t *testing.T) {
	const sheets = 4000
	book := xlsxOf(t, map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData/></worksheet>`},
		strings.Repeat(`<sheet name="s" sheetId="1" r:id="rId1"/>`, sheets),
		map[string]string{"rId1": "worksheets/sheet1.xml"})
	const budget = 1 << 30
	c := &doneAfter{context.Background(), budget}
	if _, err := ParseWorkbookContext(c, book, opc.Limits{}, Options{}); err != nil {
		t.Fatal(err)
	}
	if looks := budget - c.n; looks != sheets+1 {
		t.Errorf("%d looks, want one on entry and one before each of %d sheets", looks, sheets)
	}
}

// FuzzSheetRows: whatever the worksheet says, the result is an error or a
// rectangle no larger than the budget.
func FuzzSheetRows(f *testing.F) {
	f.Add([]byte(wideSheet(3)))
	f.Add([]byte(`<worksheet><sheetData><row><c r="B1" t="s"><v>0</v></c></row><row><c/></row></sheetData></worksheet>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		const budget = 1 << 16
		rows, err := sheetRows(context.Background(), data, []string{"a"}, budget)
		if err != nil || len(rows) == 0 {
			return
		}
		for _, r := range rows {
			if len(r) != len(rows[0]) {
				t.Fatalf("ragged: %d and %d", len(r), len(rows[0]))
			}
		}
		if n := len(rows) * len(rows[0]); n > budget {
			t.Fatalf("%d cells, budget %d", n, budget)
		}
	})
}
