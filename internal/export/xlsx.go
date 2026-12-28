package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of Excel, from its published specifications.
const (
	maxRows  = 1048576
	maxCell  = 32767
	maxTitle = 31
)

// cutNote ends a text that is longer than an Excel cell can hold.
const cutNote = " (cut here: an Excel cell holds at most 32,767 characters)"

// Widths of a column in characters.
const (
	minWidth  = 8
	maxWidth  = 60
	wrapWidth = 70
)

// Styles of xl/styles.xml, by their place in cellXfs.
const (
	// styleDefault is the style of cells that hold nothing.
	styleDefault = iota
	stylePlain
	styleHead
	styleWrap
	// styleQuoted keeps a text that starts like a formula a text when its
	// reader edits the cell, as an apostrophe typed in Excel does.
	styleQuoted
	styleQuotedWrap
)

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

const spreadsheetNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

const stylesXML = xmlHead + `<styleSheet xmlns="` + spreadsheetNS + `">` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font><font><b/><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts>` +
	`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFE8ECF1"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="6">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top"/></xf>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" quotePrefix="1" applyAlignment="1"><alignment vertical="top"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" quotePrefix="1" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

type part struct {
	name string
	data []byte
}

// zipped is a zip of the parts in their order, all with one fixed time.
func zipped(parts []part) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, p := range parts {
		w, err := z.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, fmt.Errorf("adding %s: %w", p.name, err)
		}
		if _, err := w.Write(p.data); err != nil {
			return nil, fmt.Errorf("writing %s: %w", p.name, err)
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("finishing the zip: %w", err)
	}
	return buf.Bytes(), nil
}

// xlsx is the book as an Excel workbook: text cells are inline strings, so
// nothing in it is a formula, and it has no macro and no link to another file.
func (b *Book) xlsx() ([]byte, error) {
	if len(b.Sheets) == 0 {
		return nil, fmt.Errorf("a workbook needs a sheet")
	}
	var types, sheets, rels, names strings.Builder
	var parts []part
	taken := map[string]bool{}
	for i, s := range b.Sheets {
		if len(s.Rows)+1 > maxRows {
			return nil, fmt.Errorf("%s has %d rows: %w", s.Title, len(s.Rows), ErrTooManyRows)
		}
		n := i + 1
		title := sheetTitle(s.Title, taken)
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&sheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escaped(title), n, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		// Excel keeps the range of a filter under this name.
		fmt.Fprintf(&names, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">%s!$A$1:$%s$%d</definedName>`, i, escaped("'"+strings.ReplaceAll(title, "'", "''")+"'"), columnName(len(s.Columns)-1), len(s.Rows)+1)
		parts = append(parts, part{fmt.Sprintf("xl/worksheets/sheet%d.xml", n), s.xml(i == 0)})
	}
	styles := len(b.Sheets) + 1
	head := []part{
		{"[Content_Types].xml", []byte(xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + types.String() + `<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`)},
		{"_rels/.rels", []byte(xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`)},
		{"docProps/core.xml", []byte(b.core())},
		{"xl/workbook.xml", []byte(xmlHead + `<workbook xmlns="` + spreadsheetNS + `" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><bookViews><workbookView activeTab="0"/></bookViews><sheets>` + sheets.String() + `</sheets><definedNames>` + names.String() + `</definedNames></workbook>`)},
		{"xl/_rels/workbook.xml.rels", []byte(xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, styles) + `</Relationships>`)},
		{"xl/styles.xml", []byte(stylesXML)},
	}
	return zipped(append(head, parts...))
}

// core is the file's own properties. It names no user, and the time is that
// of the data.
func (b *Book) core() string {
	created := ""
	if t, err := time.Parse(time.RFC3339Nano, b.Created); err == nil {
		created = `<dcterms:created xsi:type="dcterms:W3CDTF">` + t.UTC().Format("2006-01-02T15:04:05Z") + `</dcterms:created>`
	}
	return xmlHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>` + escaped(b.Title) + `</dc:title><dc:creator>Graphvein</dc:creator>` + created + `</cp:coreProperties>`
}

// xml is the sheet's part: the first row fixed, a filter over all columns and
// widths that fit the cells.
func (s Sheet) xml(selected bool) []byte {
	var b bytes.Buffer
	last := columnName(len(s.Columns)-1) + strconv.Itoa(len(s.Rows)+1)
	b.WriteString(xmlHead + `<worksheet xmlns="` + spreadsheetNS + `"><dimension ref="A1:` + last + `"/><sheetViews><sheetView `)
	if selected {
		b.WriteString(`tabSelected="1" `)
	}
	b.WriteString(`workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft" activeCell="A2" sqref="A2"/></sheetView></sheetViews><sheetFormatPr defaultRowHeight="15"/><cols>`)
	for i, c := range s.Columns {
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, s.width(i, c))
	}
	b.WriteString(`</cols><sheetData><row r="1" ht="20" customHeight="1">`)
	for i, c := range s.Columns {
		textCell(&b, columnName(i)+"1", styleHead, c.Title)
	}
	b.WriteString(`</row>`)
	for i, row := range s.Rows {
		at := strconv.Itoa(i + 2)
		b.WriteString(`<row r="` + at + `">`)
		for j, v := range row {
			ref := columnName(j) + at
			switch v := v.(type) {
			case nil:
			case int, float64:
				b.WriteString(`<c r="` + ref + `" s="` + strconv.Itoa(stylePlain) + `"><v>` + Text(v) + `</v></c>`)
			default:
				text := plain(Text(v))
				if text == "" {
					continue
				}
				style, quoted := stylePlain, styleQuoted
				if s.Columns[j].Wrap {
					style, quoted = styleWrap, styleQuotedWrap
				}
				if Harmless(text) != text {
					style = quoted
				}
				textCell(&b, ref, style, text)
			}
		}
		b.WriteString(`</row>`)
	}
	// Excel marks a text such as "0042" as a mistake unless it is told not to.
	b.WriteString(`</sheetData><autoFilter ref="A1:` + last + `"/><pageMargins left="0.5" right="0.5" top="0.75" bottom="0.75" header="0.3" footer="0.3"/><pageSetup orientation="landscape"/><ignoredErrors><ignoredError sqref="A1:` + last + `" numberStoredAsText="1"/></ignoredErrors></worksheet>`)
	return b.Bytes()
}

func textCell(b *bytes.Buffer, ref string, style int, text string) {
	b.WriteString(`<c r="` + ref + `" s="` + strconv.Itoa(style) + `" t="inlineStr"><is><t xml:space="preserve">` + escaped(cellText(text)) + `</t></is></c>`)
}

// escapeText finds what Excel reads as an escaped character inside a text.
var escapeText = regexp.MustCompile(`_x[0-9A-Fa-f]{4}_`)

// cellText is a text as an Excel cell holds it: at most maxCell characters,
// counted as Excel counts them (UTF-16), and none read as an escape.
func cellText(s string) string {
	if n := utf16Len(s); n > maxCell {
		room, end := maxCell-utf16Len(cutNote), 0
		for i, r := range s {
			if room -= utf16Of(r); room < 0 {
				break
			}
			end = i + utf8.RuneLen(r)
		}
		s = s[:end] + cutNote
	}
	return escapeText.ReplaceAllStringFunc(s, func(m string) string { return "_x005F" + m })
}

func utf16Of(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}

func utf16Len(s string) int {
	if len(s) <= maxCell {
		return len(s) // never more than its bytes; only the limit matters
	}
	n := 0
	for _, r := range s {
		n += utf16Of(r)
	}
	return n
}

func escaped(s string) string {
	var b strings.Builder
	// A strings.Builder never fails.
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// width fits a column to its longest line within bounds.
func (s Sheet) width(i int, c Column) int {
	// The filter's button covers the end of a heading.
	w := utf8.RuneCountInString(c.Title) + 4
	most := maxWidth
	if c.Wrap {
		most = wrapWidth
	}
	for _, row := range s.Rows {
		if w >= most {
			break
		}
		for line := range strings.SplitSeq(Text(row[i]), "\n") {
			w = max(w, utf8.RuneCountInString(line)+2)
		}
	}
	return min(max(w, minWidth), most)
}

// columnName is the letters of a column, 0 being A.
func columnName(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

// sheetTitle is a title Excel accepts, and that no earlier sheet has.
func sheetTitle(title string, taken map[string]bool) string {
	clean := strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) || control(r) {
			return ' '
		}
		return r
	}, title), " '")
	if clean == "" {
		clean = "Sheet"
	}
	out := cutRunes(clean, maxTitle)
	for n := 2; taken[strings.ToLower(out)]; n++ {
		end := fmt.Sprintf(" (%d)", n)
		out = cutRunes(clean, maxTitle-len(end)) + end
	}
	taken[strings.ToLower(out)] = true
	return out
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
