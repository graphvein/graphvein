package connect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// tomlStatement is one table header or key of a TOML file with its place, so
// a change can add or cut whole statements and leave the rest untouched.
type tomlStatement struct {
	table      []string // the table the statement opens or stands in
	key        []string // empty for a header
	header     bool
	array      bool // [[header]]
	start, end int  // the statement without a comment behind it
	value      string
}

// parseTOML splits text into statements. It checks the outline (headers, keys,
// strings, brackets), not every rule of TOML; anything it does not know is an
// error, and the file is then left alone.
func parseTOML(text []byte) ([]tomlStatement, error) {
	p := &tomlParser{text: text}
	if bytes.HasPrefix(text, []byte("\xef\xbb\xbf")) {
		p.pos = 3
	}
	var out []tomlStatement
	var table []string
	for {
		p.blank(true)
		if p.pos >= len(text) {
			return out, nil
		}
		s := tomlStatement{start: p.pos}
		if p.at('[') {
			p.pos++
			s.header = true
			if s.array = p.at('['); s.array {
				p.pos++
			}
			var err error
			if table, err = p.key(); err != nil {
				return nil, err
			}
			for range map[bool]int{false: 1, true: 2}[s.array] {
				if !p.at(']') {
					return nil, p.fail("a table header does not end")
				}
				p.pos++
			}
			s.table = table
		} else {
			var err error
			if s.key, err = p.key(); err != nil {
				return nil, err
			}
			if !p.at('=') {
				return nil, p.fail("an equals sign is missing")
			}
			p.pos++
			p.blank(false)
			from := p.pos
			if err := p.value(); err != nil {
				return nil, err
			}
			s.table, s.value = table, string(text[from:p.pos])
		}
		s.end = p.pos
		p.blank(false)
		if p.at('#') {
			p.comment()
		}
		if p.pos < len(text) && !p.at('\n') && !bytes.HasPrefix(text[p.pos:], []byte("\r\n")) {
			return nil, p.fail("text after a value")
		}
		out = append(out, s)
	}
}

type tomlParser struct {
	text []byte
	pos  int
}

func (p *tomlParser) at(c byte) bool { return p.pos < len(p.text) && p.text[p.pos] == c }

func (p *tomlParser) fail(what string) error {
	line := 1 + bytes.Count(p.text[:min(p.pos, len(p.text))], []byte("\n"))
	return fmt.Errorf("line %d: %s: %w", line, what, errNotReadable)
}

func (p *tomlParser) comment() {
	for p.pos < len(p.text) && p.text[p.pos] != '\n' {
		p.pos++
	}
}

// blank skips spaces, and with lines set also line ends and comments.
func (p *tomlParser) blank(lines bool) {
	for p.pos < len(p.text) {
		switch c := p.text[p.pos]; {
		case c == ' ' || c == '\t':
			p.pos++
		case lines && (c == '\n' || c == '\r'):
			p.pos++
		case lines && c == '#':
			p.comment()
		default:
			return
		}
	}
}

// key reads a bare, quoted or dotted key.
func (p *tomlParser) key() ([]string, error) {
	var out []string
	for {
		p.blank(false)
		from := p.pos
		if p.at('"') || p.at('\'') {
			if err := p.str(); err != nil {
				return nil, err
			}
			part, ok := tomlString(string(p.text[from:p.pos]))
			if !ok {
				return nil, p.fail("a quoted key cannot be read")
			}
			out = append(out, part)
		} else {
			for p.pos < len(p.text) && (p.text[p.pos] == '_' || p.text[p.pos] == '-' ||
				p.text[p.pos] >= '0' && p.text[p.pos] <= '9' || p.text[p.pos] >= 'A' && p.text[p.pos] <= 'Z' || p.text[p.pos] >= 'a' && p.text[p.pos] <= 'z') {
				p.pos++
			}
			if p.pos == from {
				return nil, p.fail("a key is missing")
			}
			out = append(out, string(p.text[from:p.pos]))
		}
		p.blank(false)
		if !p.at('.') {
			return out, nil
		}
		p.pos++
	}
}

// str skips one string of any of the four forms.
func (p *tomlParser) str() error {
	quote := p.text[p.pos]
	long := strings.Repeat(string(quote), 3)
	if bytes.HasPrefix(p.text[p.pos:], []byte(long)) {
		p.pos += 3
		for p.pos < len(p.text) {
			if quote == '"' && p.at('\\') {
				p.pos += 2
				continue
			}
			if bytes.HasPrefix(p.text[p.pos:], []byte(long)) {
				p.pos += 3
				for n := 0; n < 2 && p.at(quote); n++ { // up to two quotes may end the text itself
					p.pos++
				}
				return nil
			}
			p.pos++
		}
		return p.fail("a string does not end")
	}
	p.pos++
	for p.pos < len(p.text) && p.text[p.pos] != '\n' {
		if quote == '"' && p.at('\\') {
			p.pos += 2
			continue
		}
		if p.at(quote) {
			p.pos++
			return nil
		}
		p.pos++
	}
	return p.fail("a string does not end")
}

func (p *tomlParser) value() error {
	var open []byte
	from := p.pos
	for p.pos < len(p.text) {
		switch c := p.text[p.pos]; c {
		case '"', '\'':
			if err := p.str(); err != nil {
				return err
			}
			if len(open) == 0 {
				return nil
			}
			continue
		case '[', '{':
			open = append(open, c+2) // the closing bracket: '[' + 2 = ']', '{' + 2 = '}'
		case ']', '}':
			if len(open) == 0 || open[len(open)-1] != c {
				return p.fail("brackets do not match")
			}
			if open = open[:len(open)-1]; len(open) == 0 {
				p.pos++
				return nil
			}
		case '#':
			if len(open) == 0 {
				return p.bare(from)
			}
			p.comment()
			continue
		case '\r', '\n':
			if len(open) == 0 {
				return p.bare(from)
			}
		}
		p.pos++
	}
	if len(open) > 0 {
		return p.fail("a bracket is not closed")
	}
	return p.bare(from)
}

// bare ends a number, date or boolean, without the spaces behind it.
func (p *tomlParser) bare(from int) error {
	for p.pos > from && (p.text[p.pos-1] == ' ' || p.text[p.pos-1] == '\t') {
		p.pos--
	}
	if p.pos == from {
		return p.fail("a value is missing")
	}
	return nil
}

// tomlString decodes a one-line string; false for a form it does not know.
func tomlString(raw string) (string, bool) {
	if len(raw) < 2 || strings.HasPrefix(raw, `"""`) || strings.HasPrefix(raw, "'''") {
		return "", false
	}
	if raw[0] == '\'' {
		return raw[1 : len(raw)-1], true
	}
	var s string
	return s, json.Unmarshal([]byte(raw), &s) == nil
}

// tomlStrings decodes an array of one-line strings.
func tomlStrings(raw string) ([]string, bool) {
	p := &tomlParser{text: []byte(raw)}
	if !p.at('[') {
		return nil, false
	}
	p.pos++
	out := []string{}
	for {
		p.blank(true)
		if p.at(']') {
			return out, p.pos == len(raw)-1
		}
		from := p.pos
		if !p.at('"') && !p.at('\'') || p.str() != nil {
			return nil, false
		}
		s, ok := tomlString(raw[from:p.pos])
		if !ok {
			return nil, false
		}
		out = append(out, s)
		p.blank(true)
		if p.at(',') {
			p.pos++
		} else if !p.at(']') {
			return nil, false
		}
	}
}

// tomlEntry is one [table.name] section.
type tomlEntry struct {
	name       string
	statements []tomlStatement // the header first, subtables included
}

func (e *tomlEntry) get(key string) *tomlStatement {
	for i := range e.statements {
		s := &e.statements[i]
		if len(s.table) == 2 && len(s.key) == 1 && s.key[0] == key {
			return s
		}
	}
	return nil
}

// tomlEntries lists the sections [parent.NAME] in file order. A parent
// written in another form (an inline table, dotted keys, an array of tables)
// is refused: adding a section to it could break the file.
func tomlEntries(text []byte, parent string) ([]tomlEntry, error) {
	statements, err := parseTOML(text)
	if err != nil {
		return nil, err
	}
	var out []tomlEntry
	for _, s := range statements {
		if len(s.table) == 0 {
			if len(s.key) > 0 && s.key[0] == parent {
				return nil, fmt.Errorf("%s is not written as [%s.NAME] sections: %w", parent, parent, errNotReadable)
			}
			continue
		}
		if s.table[0] != parent {
			continue
		}
		if s.array || len(s.table) == 1 && !s.header {
			return nil, fmt.Errorf("%s is not written as [%s.NAME] sections: %w", parent, parent, errNotReadable)
		}
		if len(s.table) == 1 {
			continue
		}
		name := s.table[1]
		i := slices.IndexFunc(out, func(e tomlEntry) bool { return e.name == name })
		if i < 0 {
			out = append(out, tomlEntry{name: name})
			i = len(out) - 1
		}
		out[i].statements = append(out[i].statements, s)
	}
	return out, nil
}

func renderTOML(table []string, fields []field, newline string) string {
	var b strings.Builder
	b.WriteString("[" + strings.Join(table, ".") + "]" + newline)
	for _, f := range fields {
		// A JSON string or array of strings is also TOML.
		b.WriteString(f.key + " = " + renderJSON(f.value, "", "", newline) + newline)
	}
	return b.String()
}

// addTOML appends a section to the end of the file.
func addTOML(text []byte, table []string, fields []field) []byte {
	newline := newlineOf(text)
	out := bytes.Clone(text)
	if len(bytes.TrimSpace(text)) > 0 {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, newline...)
		}
		out = append(out, newline...)
	}
	return append(out, renderTOML(table, fields, newline)...)
}

// setTOML replaces the values of an entry's keys, and adds a key it does not
// have after the header.
func setTOML(text []byte, e *tomlEntry, fields []field) []byte {
	newline := newlineOf(text)
	type edit struct {
		start, end int
		with       string
	}
	var edits []edit
	header := e.statements[0]
	added := ""
	for _, f := range fields {
		value := renderJSON(f.value, "", "", newline)
		if s := e.get(f.key); s != nil {
			edits = append(edits, edit{s.end - len(s.value), s.end, value})
		} else {
			added += newline + f.key + " = " + value
		}
	}
	if added != "" {
		at := header.end
		for at < len(text) && text[at] != '\n' && text[at] != '\r' {
			at++ // behind a comment on the header's line
		}
		edits = append(edits, edit{at, at, added})
	}
	slices.SortFunc(edits, func(a, b edit) int { return b.start - a.start })
	for _, x := range edits {
		text = splice(text, x.start, x.end, x.with)
	}
	return text
}

// removeTOML cuts an entry's sections. A comment before the next section
// stays.
func removeTOML(text []byte, e *tomlEntry) ([]byte, error) {
	all, err := parseTOML(text)
	if err != nil {
		return nil, err
	}
	for i := len(all) - 1; i >= 0; i-- {
		s := all[i]
		if !s.header || !slices.ContainsFunc(e.statements, func(x tomlStatement) bool { return x.start == s.start }) {
			continue
		}
		last := s
		for _, next := range all[i+1:] {
			if next.header {
				break
			}
			last = next
		}
		end := last.end
		for end < len(text) && text[end] != '\n' {
			end++
		}
		if end < len(text) {
			end++
		}
		start := bytes.LastIndexByte(text[:s.start], '\n') + 1
		// One empty line before the section goes with it.
		if before, ok := bytes.CutSuffix(text[:start], []byte("\n")); ok {
			before = bytes.TrimSuffix(before, []byte("\r"))
			if len(before) == 0 || before[len(before)-1] == '\n' {
				start = len(before)
			}
		}
		text = splice(text, start, end, "")
	}
	return text, nil
}
