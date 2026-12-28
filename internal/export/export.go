// Package export writes tables to files for a reader who has neither
// Graphvein nor the repository (ADR 0143): an Excel workbook, a zip of CSV
// files or JSON. It knows sheets, columns and cells, and nothing of what
// they say. The standard library is all it uses, and the same book gives the
// same bytes.
package export

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Format is a file format.
type Format string

// The formats a book can be written in.
const (
	XLSX Format = "xlsx"
	CSV  Format = "csv"
	JSON Format = "json"
)

// Formats are the formats in the order a user chooses from.
var Formats = []Format{XLSX, CSV, JSON}

// ParseFormat reads a format as a user writes it.
func ParseFormat(s string) (Format, error) {
	if f := Format(s); slices.Contains(Formats, f) {
		return f, nil
	}
	return "", fmt.Errorf("format must be xlsx, csv or json, not %q", s)
}

// Column is one column of a sheet.
type Column struct {
	// Key names the column in CSV and JSON, for a program that reads them.
	Key string
	// Title is the column's heading in Excel and in the preview.
	Title string
	// Number says that the cells are numbers; the others are text.
	Number bool
	// Wrap breaks long text into lines instead of cutting it at the next cell.
	Wrap bool
	// Exact marks text that stands in the file as the code has it, such as the
	// path of a route: a check for folders of the computer would misread it.
	Exact bool
	// Optional leaves the column out when no row has a value in it.
	Optional bool
}

// Sheet is one table. A cell is a string, an int, a float64, a bool or nil,
// which is an empty cell.
type Sheet struct {
	Key, Title string
	Columns    []Column
	Rows       [][]any
}

// Book is a file with one or more sheets.
type Book struct {
	Title string
	// Created is the time of the data (RFC 3339), never that of the export:
	// the same data gives the same bytes.
	Created string
	Sheets  []Sheet
}

// ErrTooManyRows says that a sheet has more rows than Excel can hold.
var ErrTooManyRows = errors.New("more rows than an Excel sheet can hold")

// Check reports a book that no format could write as it is meant: a row with
// another number of cells than its sheet has columns, or a cell of a type
// that its column does not hold.
func (b *Book) Check() error {
	keys := map[string]bool{}
	for _, s := range b.Sheets {
		if s.Key == "" || keys[s.Key] {
			return fmt.Errorf("sheet %q: every sheet needs a key of its own", s.Key)
		}
		keys[s.Key] = true
		for i, row := range s.Rows {
			if len(row) != len(s.Columns) {
				return fmt.Errorf("sheet %s, row %d: %d cells for %d columns", s.Key, i+1, len(row), len(s.Columns))
			}
			for j, v := range row {
				ok := v == nil
				switch v.(type) {
				case int, float64:
					ok = s.Columns[j].Number
				case string, bool:
					ok = !s.Columns[j].Number
				}
				if !ok {
					return fmt.Errorf("sheet %s, row %d: column %s cannot hold %T", s.Key, i+1, s.Columns[j].Key, v)
				}
			}
		}
	}
	return nil
}

// Trim takes out the optional columns without a value.
func (b *Book) Trim() {
	for n := range b.Sheets {
		s := &b.Sheets[n]
		for j := len(s.Columns) - 1; j >= 0; j-- {
			if !s.Columns[j].Optional || slices.ContainsFunc(s.Rows, func(r []any) bool { return r[j] != nil && r[j] != "" }) {
				continue
			}
			s.Columns = slices.Delete(slices.Clone(s.Columns), j, j+1)
			for i := range s.Rows {
				s.Rows[i] = slices.Delete(slices.Clone(s.Rows[i]), j, j+1)
			}
		}
	}
}

// Rewrite replaces every text cell by what f makes of it. It is the one place
// every text passes on its way into a file.
func (b *Book) Rewrite(f func(c Column, text string) string) {
	for n := range b.Sheets {
		s := &b.Sheets[n]
		for _, row := range s.Rows {
			for j, v := range row {
				if t, ok := v.(string); ok {
					row[j] = f(s.Columns[j], t)
				}
			}
		}
	}
}

// Text is a cell as text: "yes" and "no" for a bool, "" for an empty cell.
func Text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// plain is a text without what no table can hold: line ends are \n, and a
// control character or a byte that is no UTF-8 is a replacement character.
func plain(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	clean := utf8.ValidString(s) && strings.IndexFunc(s, control) < 0
	if clean {
		return s
	}
	return strings.Map(func(r rune) rune {
		if control(r) {
			return utf8.RuneError
		}
		return r
	}, s)
}

// control reports a character that XML 1.0 cannot hold.
func control(r rune) bool {
	return r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF
}

// FileName is the name a book is saved as. A CSV file holds one table, so a
// book is a zip of them.
func FileName(project, book string, f Format) string {
	base := strings.Trim(strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf && (r == '.' || r == '-' || r == '_' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z') {
			return r
		}
		return '-'
	}, project), "-.")
	if base == "" {
		base = "repository"
	}
	if f == CSV {
		return base + "-" + book + "-csv.zip"
	}
	return base + "-" + book + "." + string(f)
}

// ContentType is the media type of a file of the format.
func ContentType(f Format) string {
	switch f {
	case XLSX:
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case CSV:
		return "application/zip"
	}
	return "application/json"
}

// Write is the book as a file of the format.
func (b *Book) Write(f Format) ([]byte, error) {
	if err := b.Check(); err != nil {
		return nil, err
	}
	switch f {
	case XLSX:
		return b.xlsx()
	case CSV:
		return b.csvZip()
	case JSON:
		return b.json()
	}
	return nil, fmt.Errorf("no such format: %q", f)
}
