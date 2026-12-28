package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

// Harmless is a text that no spreadsheet runs as a formula when it opens a CSV
// file: one that starts with =, +, -, @, a tab or a line end gets an
// apostrophe in front.
func Harmless(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r\n", rune(s[0])) {
		return "'" + s
	}
	return s
}

// BOM is the UTF-8 byte order mark. A CSV file that is saved starts with it, so
// that Excel on Windows shows "…" and quotation marks as they are. Text for the
// terminal or the clipboard has none.
const BOM = "\ufeff"

// WriteCSV is the sheet as CSV without a byte order mark: the columns' keys,
// then the rows.
func (s Sheet) WriteCSV() ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	rec := make([]string, len(s.Columns))
	for i, c := range s.Columns {
		rec[i] = c.Key
	}
	if err := w.Write(rec); err != nil {
		return nil, fmt.Errorf("writing the header of %s: %w", s.Key, err)
	}
	for _, row := range s.Rows {
		for i, v := range row {
			rec[i] = plain(Text(v))
			if _, text := v.(string); text {
				rec[i] = Harmless(rec[i])
			}
		}
		if err := w.Write(rec); err != nil {
			return nil, fmt.Errorf("writing a row of %s: %w", s.Key, err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("writing %s: %w", s.Key, err)
	}
	return buf.Bytes(), nil
}

// csvZip is a zip with one CSV file per sheet, numbered in their order.
func (b *Book) csvZip() ([]byte, error) {
	var parts []part
	for i, s := range b.Sheets {
		data, err := s.WriteCSV()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part{fmt.Sprintf("%d-%s.csv", i+1, s.Key), append([]byte(BOM), data...)})
	}
	return zipped(parts)
}

// json is an object with one list of rows per sheet. The keys keep the order
// of the sheets and columns, and numbers and yes or no keep their type.
func (b *Book) json() ([]byte, error) {
	var buf bytes.Buffer
	value := func(v any) error {
		if s, ok := v.(string); ok {
			v = plain(s)
		}
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return fmt.Errorf("writing a value: %w", err)
		}
		buf.Truncate(buf.Len() - 1) // Encode ends with a line end.
		return nil
	}
	buf.WriteString("{")
	for n, s := range b.Sheets {
		if n > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString("\n  ")
		if err := value(s.Key); err != nil {
			return nil, err
		}
		buf.WriteString(": [")
		for i, row := range s.Rows {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString("\n    {")
			for j, v := range row {
				if j > 0 {
					buf.WriteString(", ")
				}
				if err := value(s.Columns[j].Key); err != nil {
					return nil, err
				}
				buf.WriteString(": ")
				if err := value(v); err != nil {
					return nil, err
				}
			}
			buf.WriteByte('}')
		}
		if len(s.Rows) > 0 {
			buf.WriteString("\n  ")
		}
		buf.WriteByte(']')
	}
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}
