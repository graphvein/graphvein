package export

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func book(rows ...[]any) *Book {
	return &Book{Title: "shop: Routes", Created: "2026-12-27T20:58:28.697367209Z", Sheets: []Sheet{
		{Key: "about", Title: "About", Columns: []Column{{Key: "text", Title: "Explanation", Wrap: true}}, Rows: [][]any{{"A sheet that explains."}}},
		{Key: "routes", Title: "Routes", Columns: []Column{{Key: "path", Title: "Path"}, {Key: "line", Title: "Line", Number: true}, {Key: "open", Title: "Open"}}, Rows: rows},
	}}
}

// parts reads a zip back.
func parts(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		if !f.Modified.Equal(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%s has the time %s", f.Name, f.Modified)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if out[f.Name], err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
		r.Close()
	}
	return out
}

func write(t *testing.T, b *Book, f Format) []byte {
	t.Helper()
	data, err := b.Write(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type sheetXML struct {
	Pane struct {
		State string `xml:"state,attr"`
		Split string `xml:"ySplit,attr"`
	} `xml:"sheetViews>sheetView>pane"`
	Cols []struct {
		Width float64 `xml:"width,attr"`
	} `xml:"cols>col"`
	Rows []struct {
		Cells []struct {
			Ref     string  `xml:"r,attr"`
			Type    string  `xml:"t,attr"`
			Style   string  `xml:"s,attr"`
			Value   *string `xml:"v"`
			Formula *string `xml:"f"`
			Text    *string `xml:"is>t"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
	Filter struct {
		Ref string `xml:"ref,attr"`
	} `xml:"autoFilter"`
}

func sheetOf(t *testing.T, data []byte, name string) sheetXML {
	t.Helper()
	var out sheetXML
	if err := xml.Unmarshal(parts(t, data)["xl/worksheets/"+name], &out); err != nil {
		t.Fatal(err)
	}
	return out
}

var dangerous = []string{"=1+1", "+1", "-1", "@SUM(A1)", "\t=1", "\r=1", "\n=1"}

// TestXLSX checks what a reader relies on: text is text, numbers are numbers,
// the header is fixed, a filter is on, and every part is well-formed XML.
func TestXLSX(t *testing.T) {
	rows := [][]any{{"/a", 12, true}, {"<b> & \"c\"", nil, false}, {"  spaces  ", 0, nil}}
	for _, s := range dangerous {
		rows = append(rows, []any{s, nil, nil})
	}
	data := write(t, book(rows...), XLSX)
	if again := write(t, book(rows...), XLSX); !bytes.Equal(data, again) {
		t.Error("the same book gives other bytes")
	}
	names := map[string]bool{}
	for name, part := range parts(t, data) {
		names[name] = true
		d := xml.NewDecoder(bytes.NewReader(part))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Errorf("%s: %v", name, err)
				break
			}
		}
		for _, no := range []string{"<f>", "externalLink", "vbaProject", "hyperlink"} {
			if bytes.Contains(part, []byte(no)) {
				t.Errorf("%s holds %s", name, no)
			}
		}
	}
	for _, want := range []string{"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml"} {
		if !names[want] {
			t.Errorf("no part %s", want)
		}
	}
	s := sheetOf(t, data, "sheet2.xml")
	if s.Pane.State != "frozen" || s.Pane.Split != "1" || s.Filter.Ref != "A1:C11" || len(s.Cols) != 3 {
		t.Errorf("pane %+v, filter %+v, %d widths", s.Pane, s.Filter, len(s.Cols))
	}
	if c := s.Rows[1].Cells; c[0].Type != "inlineStr" || *c[0].Text != "/a" || c[1].Type != "" || *c[1].Value != "12" || *c[2].Text != "yes" {
		t.Errorf("first row %+v", c)
	}
	if c := s.Rows[2].Cells; len(c) != 2 || *c[0].Text != rows[1][0] || c[1].Ref != "C3" || *c[1].Text != "no" {
		t.Errorf("an empty cell: %+v", c)
	}
	if got := *s.Rows[3].Cells[0].Text; got != "  spaces  " {
		t.Errorf("spaces: %q", got)
	}
	for i := range dangerous {
		c := s.Rows[4+i].Cells[0]
		if c.Type != "inlineStr" || c.Formula != nil || c.Style != "4" {
			t.Errorf("%q is %+v", dangerous[i], c)
		}
	}
}

// TestXLSXLimits checks what Excel would refuse or read as something else.
func TestXLSXLimits(t *testing.T) {
	long := strings.Repeat("ü😀", 20000)
	b := book([]any{long, nil, nil}, []any{"_x000D_", nil, nil}, []any{"a\x00b\x1fc\r\nd", nil, nil}, []any{"\xff", nil, nil})
	b.Sheets[0].Title = "Who [reads] this: a/very*long?title of a sheet"
	b.Sheets[1].Title = "who  reads  this  a very long title of another"
	data := write(t, b, XLSX)
	s := sheetOf(t, data, "sheet2.xml")
	if got := *s.Rows[1].Cells[0].Text; len(utf16.Encode([]rune(got))) > 32767 || !strings.HasSuffix(got, cutNote) || !strings.HasPrefix(got, "ü😀ü") {
		t.Errorf("a long cell has %d characters", len(utf16.Encode([]rune(got))))
	}
	if got := *s.Rows[2].Cells[0].Text; got != "_x005F_x000D_" {
		t.Errorf("an escape: %q", got)
	}
	if got := *s.Rows[3].Cells[0].Text; got != "a�b�c\nd" {
		t.Errorf("control characters: %q", got)
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(parts(t, data)["xl/workbook.xml"], &wb); err != nil {
		t.Fatal(err)
	}
	for _, s := range wb.Sheets {
		if len([]rune(s.Name)) > 31 || strings.ContainsAny(s.Name, `[]:*?/\`) {
			t.Errorf("title %q", s.Name)
		}
	}
	if len(wb.Sheets) != 2 || strings.EqualFold(wb.Sheets[0].Name, wb.Sheets[1].Name) {
		t.Errorf("titles %+v", wb.Sheets)
	}
	many := &Book{Sheets: []Sheet{{Key: "a", Title: "A", Columns: []Column{{Key: "x"}}, Rows: slices.Repeat([][]any{{nil}}, maxRows)}}}
	if _, err := many.Write(XLSX); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("too many rows: %v", err)
	}
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA"} {
		if got := columnName(i); got != want {
			t.Errorf("column %d is %s, want %s", i, got, want)
		}
	}
}

// TestCSV checks that no cell runs as a formula and that the values stay.
func TestCSV(t *testing.T) {
	rows := [][]any{{"a,\"b\"\nc", -3, false}}
	for _, s := range dangerous {
		rows = append(rows, []any{s, nil, nil})
	}
	data := write(t, book(rows...), CSV)
	files := parts(t, data)
	if len(files) != 2 || files["1-about.csv"] == nil {
		t.Fatalf("files %v", files)
	}
	routes, marked := bytes.CutPrefix(files["2-routes.csv"], []byte(BOM))
	if !marked {
		t.Error("the file does not start with a byte order mark")
	}
	got, err := csv.NewReader(bytes.NewReader(routes)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got[0], []string{"path", "line", "open"}) || !slices.Equal(got[1], []string{"a,\"b\"\nc", "-3", "no"}) {
		t.Errorf("rows %q", got[:2])
	}
	for i, s := range dangerous {
		if cell := got[2+i][0]; cell != "'"+plain(s) {
			t.Errorf("%q is %q", s, cell)
		}
	}
}

func TestJSON(t *testing.T) {
	data := write(t, book([]any{"<=>", 12, true}, []any{"/b", nil, nil}), JSON)
	want := "{\n  \"about\": [\n    {\"text\": \"A sheet that explains.\"}\n  ],\n  \"routes\": [\n    {\"path\": \"<=>\", \"line\": 12, \"open\": true},\n    {\"path\": \"/b\", \"line\": null, \"open\": null}\n  ]\n}\n"
	if string(data) != want {
		t.Errorf("got %s", data)
	}
	if !json.Valid(data) || !json.Valid(write(t, book(), JSON)) {
		t.Error("no JSON")
	}
}

func TestBook(t *testing.T) {
	b := book([]any{"/a", 1, nil})
	b.Sheets[1].Columns[2].Optional = true
	b.Trim()
	if len(b.Sheets[1].Columns) != 2 || len(b.Sheets[1].Rows[0]) != 2 {
		t.Errorf("an empty optional column stays: %+v", b.Sheets[1])
	}
	b.Rewrite(func(c Column, s string) string { return c.Key + ":" + s })
	if b.Sheets[1].Rows[0][0] != "path:/a" || b.Sheets[1].Rows[0][1] != 1 {
		t.Errorf("rewritten: %v", b.Sheets[1].Rows[0])
	}
	for name, bad := range map[string]*Book{
		"a missing cell":      book([]any{"/a", 1}),
		"text for a number":   book([]any{"/a", "1", nil}),
		"a number for text":   book([]any{1, 1, nil}),
		"another type":        book([]any{[]string{"a"}, 1, nil}),
		"two sheets the same": {Sheets: []Sheet{{Key: "a"}, {Key: "a"}}},
	} {
		if _, err := bad.Write(JSON); err == nil {
			t.Errorf("%s is written", name)
		}
	}
	if _, err := book().Write("pdf"); err == nil {
		t.Error("pdf is written")
	}
	for in, want := range map[string]string{"acme/shop": "acme-shop-routes.xlsx", "": "repository-routes.xlsx", "../x": "x-routes.xlsx", "é": "repository-routes.xlsx"} {
		if got := FileName(in, "routes", XLSX); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
	if got := FileName("shop", "routes", CSV); got != "shop-routes-csv.zip" {
		t.Errorf("the name of a CSV file: %s", got)
	}
	if _, err := ParseFormat("xls"); err == nil {
		t.Error("xls is a format")
	}
}
