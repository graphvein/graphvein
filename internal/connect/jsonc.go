package connect

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// errNotReadable marks a settings file Graphvein cannot read for certain.
// Such a file is never changed.
var errNotReadable = errors.New("not readable")

// jsonValue is one value of a JSON or JSONC text with its place in it, so a
// change can replace a few bytes and leave comments, order and formatting of
// everything else as they are.
type jsonValue struct {
	start, end int // text[start:end]
	object     bool
	members    []jsonMember
	comma      bool // a comma follows the last member (JSONC)
	last       int  // end of the last member, comma or comment before the closing brace
	decoded    any  // string, float64, bool, nil, []any or map[string]any
}

type jsonMember struct {
	key      string
	keyStart int
	value    *jsonValue
}

func (v *jsonValue) member(key string) *jsonMember {
	for i := range v.members {
		if v.members[i].key == key {
			return &v.members[i]
		}
	}
	return nil
}

// at is the object at path, an empty one when it is not there.
func (v *jsonValue) at(path []string) *jsonValue {
	for _, key := range path {
		m := v.member(key)
		if m == nil {
			return &jsonValue{}
		}
		v = m.value
	}
	return v
}

// jsonParser reads JSON; with lenient set also the comments and trailing
// commas of JSONC.
type jsonParser struct {
	text    []byte
	pos     int
	lenient bool
	token   int // end of the last token or comment read
	depth   int
}

// parseJSON reads the whole text, which must hold one object. A key given
// twice is refused: a change to one of them could have no effect.
func parseJSON(text []byte, lenient bool) (*jsonValue, error) {
	p := &jsonParser{text: text, lenient: lenient}
	if bytes.HasPrefix(text, []byte("\xef\xbb\xbf")) {
		p.pos = 3
	}
	if err := p.space(); err != nil {
		return nil, err
	}
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	if err := p.space(); err != nil {
		return nil, err
	}
	if p.pos != len(text) {
		return nil, p.fail("text after the end")
	}
	if !v.object {
		return nil, p.fail("the file does not hold an object")
	}
	return v, nil
}

func (p *jsonParser) fail(what string) error {
	line := 1 + bytes.Count(p.text[:min(p.pos, len(p.text))], []byte("\n"))
	return fmt.Errorf("line %d: %s: %w", line, what, errNotReadable)
}

// space skips white space and, in JSONC, comments.
func (p *jsonParser) space() error {
	for p.pos < len(p.text) {
		rest := p.text[p.pos:]
		switch {
		case rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\r' || rest[0] == '\n':
			p.pos++
		case bytes.HasPrefix(rest, []byte("//")) && p.lenient:
			if i := bytes.IndexByte(rest, '\n'); i >= 0 {
				p.pos += i
			} else {
				p.pos = len(p.text)
			}
			p.token = p.pos
			if p.token > 0 && p.text[p.token-1] == '\r' {
				p.token--
			}
		case bytes.HasPrefix(rest, []byte("/*")) && p.lenient:
			i := bytes.Index(rest[2:], []byte("*/"))
			if i < 0 {
				return p.fail("a comment does not end")
			}
			p.pos += i + 4
			p.token = p.pos
		default:
			return nil
		}
	}
	return nil
}

func (p *jsonParser) at(c byte) bool { return p.pos < len(p.text) && p.text[p.pos] == c }

func (p *jsonParser) take() {
	p.pos++
	p.token = p.pos
}

func (p *jsonParser) value() (*jsonValue, error) {
	if p.pos >= len(p.text) {
		return nil, p.fail("a value is missing")
	}
	if p.depth++; p.depth > 200 {
		return nil, p.fail("too deeply nested")
	}
	defer func() { p.depth-- }()
	v := &jsonValue{start: p.pos}
	var err error
	switch p.text[p.pos] {
	case '{':
		err = p.objectValue(v)
	case '[':
		err = p.arrayValue(v)
	case '"':
		v.decoded, err = p.stringValue()
	default:
		end := p.pos
		for end < len(p.text) && !strings.ContainsRune(" \t\r\n,]}/", rune(p.text[end])) {
			end++
		}
		if json.Unmarshal(p.text[p.pos:end], &v.decoded) != nil {
			return nil, p.fail("a value is not JSON")
		}
		p.pos = end
		p.token = end
	}
	v.end = p.pos
	return v, err
}

func (p *jsonParser) stringValue() (string, error) {
	end := p.pos + 1
	for end < len(p.text) && p.text[end] != '"' {
		if p.text[end] == '\\' {
			end++
		}
		end++
	}
	var s string
	if end >= len(p.text) || json.Unmarshal(p.text[p.pos:end+1], &s) != nil {
		return "", p.fail("a string is not JSON")
	}
	p.pos = end + 1
	p.token = p.pos
	return s, nil
}

func (p *jsonParser) objectValue(v *jsonValue) error {
	v.object = true
	decoded := map[string]any{}
	v.decoded = decoded
	p.take()
	for {
		if err := p.space(); err != nil {
			return err
		}
		if p.at('}') && (len(v.members) == 0 || !v.comma || p.lenient) {
			v.last = p.token
			p.take()
			return nil
		}
		if len(v.members) > 0 && !v.comma || !p.at('"') {
			return p.fail("a name or } is missing")
		}
		m := jsonMember{keyStart: p.pos}
		var err error
		if m.key, err = p.stringValue(); err != nil {
			return err
		}
		if _, twice := decoded[m.key]; twice {
			return p.fail(fmt.Sprintf("%q is given twice", m.key))
		}
		if err := p.space(); err != nil {
			return err
		}
		if !p.at(':') {
			return p.fail("a colon is missing")
		}
		p.take()
		if err := p.space(); err != nil {
			return err
		}
		if m.value, err = p.value(); err != nil {
			return err
		}
		v.members = append(v.members, m)
		decoded[m.key] = m.value.decoded
		if err := p.space(); err != nil {
			return err
		}
		if v.comma = p.at(','); v.comma {
			p.take()
		}
	}
}

func (p *jsonParser) arrayValue(v *jsonValue) error {
	list := []any{}
	comma := true
	p.take()
	for {
		if err := p.space(); err != nil {
			return err
		}
		if p.at(']') && (len(list) == 0 || !comma || p.lenient) {
			v.decoded = list
			p.take()
			return nil
		}
		if !comma {
			return p.fail("a comma or ] is missing")
		}
		item, err := p.value()
		if err != nil {
			return err
		}
		list = append(list, item.decoded)
		if err := p.space(); err != nil {
			return err
		}
		if comma = p.at(','); comma {
			p.take()
		}
	}
}

// field is one member of a rendered object, in the order it is written.
type field struct {
	key   string
	value any // string, bool, []string or []field
}

func quoteJSON(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // a string always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// renderJSON writes a value; the lines after the first start with indent.
func renderJSON(v any, indent, unit, newline string) string {
	switch v := v.(type) {
	case string:
		return quoteJSON(v)
	case bool:
		return fmt.Sprint(v)
	case []string:
		quoted := make([]string, len(v))
		for i, s := range v {
			quoted[i] = quoteJSON(s)
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	case []field:
		var b strings.Builder
		b.WriteString("{")
		for i, f := range v {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(newline + indent + unit + quoteJSON(f.key) + ": " + renderJSON(f.value, indent+unit, unit, newline))
		}
		b.WriteString(newline + indent + "}")
		return b.String()
	}
	return "null"
}

func newlineOf(text []byte) string {
	if bytes.Contains(text, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// lineIndent is the white space the line of pos starts with.
func lineIndent(text []byte, pos int) string {
	start := bytes.LastIndexByte(text[:pos], '\n') + 1
	end := start
	for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
		end++
	}
	return string(text[start:end])
}

// indentUnit is one level of the file's own indentation, two spaces when it
// shows none.
func indentUnit(text []byte, root *jsonValue) string {
	if len(root.members) > 0 {
		unit := lineIndent(text, root.members[0].keyStart)
		if unit != "" && len(unit) <= 8 {
			return unit
		}
	}
	return "  "
}

// setJSON returns text with the member at path set to value: replaced when it
// exists, else added as the last member, together with the objects on the way
// that are missing. An empty text gives a new file.
func setJSON(text []byte, lenient bool, path []string, value any) ([]byte, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		for i := len(path) - 1; i >= 0; i-- {
			value = []field{{path[i], value}}
		}
		return []byte(renderJSON(value, "", "  ", "\n") + "\n"), nil
	}
	root, err := parseJSON(text, lenient)
	if err != nil {
		return nil, err
	}
	newline, unit := newlineOf(text), indentUnit(text, root)
	object := root
	for i, key := range path {
		m := object.member(key)
		if m == nil {
			for j := len(path) - 1; j > i; j-- {
				value = []field{{path[j], value}}
			}
			return addMember(text, object, key, value, unit, newline), nil
		}
		if i == len(path)-1 {
			rendered := renderJSON(value, lineIndent(text, m.keyStart), unit, newline)
			return splice(text, m.value.start, m.value.end, rendered), nil
		}
		if !m.value.object {
			return nil, fmt.Errorf("%q is not an object: %w", key, errNotReadable)
		}
		object = m.value
	}
	return text, nil
}

func addMember(text []byte, object *jsonValue, key string, value any, unit, newline string) []byte {
	outer := lineIndent(text, object.start)
	indent := outer + unit
	if len(object.members) > 0 {
		first := object.members[0].keyStart
		if own := lineIndent(text, first); len(bytes.TrimSpace(text[bytes.LastIndexByte(text[:first], '\n')+1:first])) == 0 {
			indent = own
		}
	}
	added := newline + indent + quoteJSON(key) + ": " + renderJSON(value, indent, unit, newline)
	if object.comma {
		added += ","
	}
	tail := string(text[object.last : object.end-1])
	if !strings.Contains(tail, "\n") {
		tail = newline + outer // a one-line object, or an empty one
	}
	out := splice(text, object.last, object.end-1, added+tail)
	if n := len(object.members); n > 0 && !object.comma {
		at := object.members[n-1].value.end
		out = splice(out, at, at, ",")
	}
	return out
}

// removeJSON returns text without the member at path; false when it is not
// there.
func removeJSON(text []byte, lenient bool, path []string) ([]byte, bool, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		return text, false, nil
	}
	object, err := parseJSON(text, lenient)
	if err != nil {
		return nil, false, err
	}
	for i, key := range path {
		m := object.member(key)
		if m == nil {
			return text, false, nil
		}
		if i < len(path)-1 {
			if !m.value.object {
				return nil, false, fmt.Errorf("%q is not an object: %w", key, errNotReadable)
			}
			object = m.value
			continue
		}
		n := 0
		for object.members[n].key != key {
			n++
		}
		start, end := m.keyStart, m.value.end
		if last := n == len(object.members)-1; !last || object.comma {
			end = commaAfter(text, end, lenient) + 1
		} else if n > 0 {
			// The comma before the last member goes with it.
			at := commaAfter(text, object.members[n-1].value.end, lenient)
			text = splice(text, at, at+1, "")
			start, end = start-1, end-1
		}
		// The whole line, when the member stands alone on its lines.
		lineStart := start
		for lineStart > 0 && (text[lineStart-1] == ' ' || text[lineStart-1] == '\t') {
			lineStart--
		}
		lineEnd := end
		for lineEnd < len(text) && (text[lineEnd] == ' ' || text[lineEnd] == '\t' || text[lineEnd] == '\r') {
			lineEnd++
		}
		if lineStart > 0 && text[lineStart-1] == '\n' && lineEnd < len(text) && text[lineEnd] == '\n' {
			start, end = lineStart, lineEnd+1
		}
		text = splice(text, start, end, "")
		if len(object.members) == 1 {
			// An object with nothing left in it is written {}.
			open := object.start + 1
			stop := open + len(text[open:]) - len(bytes.TrimLeft(text[open:], " \t\r\n"))
			if text[stop] == '}' {
				text = splice(text, open, stop, "")
			}
		}
		return text, true, nil
	}
	return text, false, nil
}

// commaAfter is the place of the comma that follows the member ending at pos.
// The text was parsed before, so there is one.
func commaAfter(text []byte, pos int, lenient bool) int {
	p := &jsonParser{text: text, pos: pos, lenient: lenient}
	_ = p.space()
	return p.pos
}

func splice(text []byte, start, end int, with string) []byte {
	out := make([]byte, 0, len(text)-(end-start)+len(with))
	out = append(out, text[:start]...)
	out = append(out, with...)
	return append(out, text[end:]...)
}
