package decision

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/mentions"
	"go.yaml.in/yaml/v3"
)

// line is one line of a record without comments. Code blocks and the front
// matter are blank: neither states anything about the record or names
// anything in passing.
type line struct {
	text  string
	level int // of a heading, 0 for any other line
	title string
}

// item is a "Label: value" of the head.
type item struct {
	label, value string
	line         int
	kind         byte // 'i' list item, 'l' line, 't' table row
	// lead is the text that stands over a line of the status section: the
	// item it is nested in, or a line that ends with a colon.
	lead string
	// box is ' ' or 'x' for a line of the status section with a box.
	box byte
}

// document is one candidate as it is read.
type document struct {
	candidate
	lines []line
	adoc  bool
	front map[string]yamlValue
	kep   map[string]yamlValue
	// badYAML is set when the front matter or the kep.yaml does not parse.
	badYAML bool
	// frontStatus is the line of a status label in front matter that does not
	// parse, 0 without one.
	frontStatus int
	items       []item
	// heading is the index of the title's heading, -1 without one.
	heading int
	// section is the status section (row DR-S5): its line numbers and texts.
	section []item

	title  Field
	status Status
	date   Date
}

var (
	atx      = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	adocHead = regexp.MustCompile(`^(={1,6})[ \t]+(.*?)[ \t]*$`)
	setext1  = regexp.MustCompile(`^ {0,3}=+[ \t]*$`)
	setext2  = regexp.MustCompile(`^ {0,3}-{2,}[ \t]*$`)
	bullet   = regexp.MustCompile(`^\s*(?:[-+]|\*+)\s+(.*)$`)
	numbered = regexp.MustCompile(`^(?:\d+(?:\.\d+)*[.)]?|[IVX]+\.)\s+`)
)

// parse reads a file into lines, its front matter and the items of its head.
func parse(p string, source []byte) *document {
	d := &document{heading: -1, front: map[string]yamlValue{}}
	d.path = p
	d.adoc = strings.HasPrefix(strings.ToLower(path.Ext(p)), ".a")
	raw := strings.Split(strings.TrimPrefix(string(source), "\ufeff"), "\n")
	raw = d.takeFrontMatter(raw)
	raw = mentions.Blank(raw, d.adoc)
	d.lines = make([]line, len(raw))
	for i, t := range raw {
		d.lines[i].text = t
		if m := atx.FindStringSubmatch(t); m != nil {
			d.lines[i].level, d.lines[i].title = len(m[1]), m[2]
		} else if m := adocHead.FindStringSubmatch(t); d.adoc && m != nil {
			d.lines[i].level, d.lines[i].title = len(m[1]), m[2]
		} else if !d.adoc && i > 0 {
			d.setext(i)
		}
	}
	d.readHead()
	return d
}

// setext reads a heading that is underlined with = or -. A labelled line
// above a rule is a field, not a heading.
func (d *document) setext(i int) {
	above := &d.lines[i-1]
	if above.level > 0 || strings.TrimSpace(above.text) == "" || i > 1 && strings.TrimSpace(d.lines[i-2].text) != "" && d.lines[i-2].level == 0 {
		return
	}
	level := 0
	switch {
	case setext1.MatchString(d.lines[i].text):
		level = 1
	case setext2.MatchString(d.lines[i].text):
		level = 2
	}
	if _, _, labelled := splitLabel(above.text); level == 0 || labelled || bullet.MatchString(above.text) || strings.HasPrefix(strings.TrimSpace(above.text), "|") {
		return
	}
	above.level, above.title = level, strings.TrimSpace(above.text)
	d.lines[i].text = ""
}

// takeFrontMatter reads the YAML between two --- lines at the top and blanks
// it.
func (d *document) takeFrontMatter(raw []string) []string {
	if len(raw) == 0 || strings.TrimRight(raw[0], " \t") != "---" {
		return raw
	}
	for i := 1; i < len(raw); i++ {
		if t := strings.TrimRight(raw[i], " \t"); t == "---" || t == "..." {
			var ok bool
			if d.front, ok = yamlFields([]byte(strings.Join(raw[1:i], "\n")), 1); !ok {
				d.badYAML = true
				for j := 1; j < i && d.frontStatus == 0; j++ {
					if label, _, found := strings.Cut(strings.ToLower(raw[j]), ":"); found && statusNames[label] {
						d.frontStatus = j + 1
					}
				}
			}
			for j := 0; j <= i; j++ {
				raw[j] = ""
			}
			return raw
		}
	}
	return raw
}

// sections are headings that name a part of a record, never the record.
var sections = map[string]bool{
	"summary": true, "abstract": true, "context": true, "context and problem statement": true, "problem": true,
	"problem statement": true, "motivation": true, "status": true, "decision": true, "decisions": true, "overview": true,
	"introduction": true, "background": true, "goals": true, "consequences": true, "table of contents": true, "toc": true,
	"contents": true, "metadata": true, "proposal": true, "tl;dr": true, "release signoff checklist": true, "date": true,
	"résumé": true, "contexte": true, "état": true, "etat": true, "statut": true, "décision": true, "conséquences": true,
}

var statusNames = map[string]bool{"status": true, "statut": true, "état": true, "etat": true}

// sectionName is a heading's text as the lists above write it.
func sectionName(title string) string {
	return strings.ToLower(strings.Trim(numbered.ReplaceAllString(mentions.Plain(title), ""), " :"))
}

// readHead finds the title's heading, the items between it and the next
// heading, and the status section when that is the next heading.
func (d *document) readHead() {
	first := -1
	for i, l := range d.lines {
		if l.level > 0 && first < 0 {
			first = i
		}
		if l.level == 1 {
			if !sections[sectionName(l.title)] {
				d.heading = i
			}
			break
		}
	}
	if d.heading < 0 && first >= 0 && d.lines[first].level == 2 && !sections[sectionName(d.lines[first].title)] {
		d.heading = first
	}
	next := d.heading + 1
	for ; next < len(d.lines) && d.lines[next].level == 0; next++ {
	}
	if d.heading == first && first > 0 {
		d.readItems(0, first)
	}
	d.readItems(d.heading+1, next)
	if next == len(d.lines) || !statusNames[sectionName(d.lines[next].title)] {
		return
	}
	d.readSection(next + 1)
}

// longest is the number of lines one item may go on: more is no field of a
// record.
const longest = 100

// box is a line of a list of choices.
var box = regexp.MustCompile(`^\[([ xX])\]\s+(.*)$`)

// readSection reads the lines of the status section that starts at start.
func (d *document) readSection(start int) {
	type parent struct {
		indent int
		text   string
	}
	var above []parent
	intro, follows, joined := "", false, 0
	for i := start; i < len(d.lines) && d.lines[i].level == 0; i++ {
		raw := d.lines[i].text
		text := strings.TrimSpace(raw)
		if text == "" {
			follows = false
			continue
		}
		m, deep := bullet.FindStringSubmatch(raw), mentions.Indent(raw)
		if m == nil && follows && goesOn(text) {
			if last := &d.section[len(d.section)-1]; joined < longest {
				last.value = cleanValue(last.value + " " + text)
				joined++
			}
			continue
		}
		follows, joined = true, 0
		it := item{line: i + 1}
		if m != nil {
			text = m[1]
			for len(above) > 0 && above[len(above)-1].indent >= deep {
				above = above[:len(above)-1]
			}
			if b := box.FindStringSubmatch(text); b != nil {
				it.box, text = strings.ToLower(b[1])[0], b[2]
			}
		} else if deep < 2 {
			above, intro = nil, ""
		}
		it.lead = intro
		if len(above) > 0 {
			it.lead = above[len(above)-1].text
		}
		it.value = cleanValue(text)
		if m != nil {
			above = append(above, parent{deep, text})
		} else if strings.HasSuffix(text, ":") {
			intro = text
		}
		d.section = append(d.section, it)
	}
}

// goesOn says whether a line carries on the sentence of the line above it.
func goesOn(text string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(text, "*_[`"))
	return r == '(' || unicode.IsLower(r)
}

// readItems reads the "Label: value" forms of the lines from start to end. Of
// a list only the first level counts: an item inside another one describes
// that one.
func (d *document) readItems(start, end int) {
	list, open := false, true
	for i := start; i < end; i++ {
		text, at := d.lines[i].text, i+1
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			open = true
			continue
		}
		deep := mentions.Indent(text)
		if strings.HasPrefix(trimmed, "|") {
			d.readTableRow(i, end)
			continue
		}
		kind := byte('l')
		if m := bullet.FindStringSubmatch(text); m != nil {
			if list && deep >= 2 {
				continue
			}
			kind, trimmed, list = 'i', m[1], true
		} else if list && deep >= 2 {
			continue // a further paragraph of the item above
		} else if open {
			list = false
		}
		open = false
		label, value, ok := splitLabel(trimmed)
		own := ok && (statusNames[strings.ToLower(label)] || fields[strings.ToLower(label)] != "")
		// The rest of an item stands on indented lines below it. The text of
		// a status or a replacement goes on to every line that starts nothing
		// of its own.
		more := []string{trimmed}
		for i+1 < end {
			below := d.lines[i+1].text
			indented := kind == 'i' && mentions.Indent(below) > 0
			if strings.TrimSpace(below) == "" || bullet.MatchString(below) || !indented && (!own || startsAnew(below)) {
				break
			}
			if len(more) < longest {
				more = append(more, strings.TrimSpace(below))
			}
			i++
		}
		if len(more) > 1 {
			label, value, ok = splitLabel(strings.Join(more, " "))
		}
		if ok {
			d.items = append(d.items, item{label: label, value: value, line: at, kind: kind})
		}
	}
}

// startsAnew says whether a line below a field is no part of its text: a rule,
// a table row, a quote or another "Label:".
func startsAnew(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "|") || strings.HasPrefix(s, ">") || strings.Trim(s, "-*_= ") == "" {
		return true
	}
	label, _, ok := splitLabel(s)
	if !ok {
		return false
	}
	words := strings.Fields(label)
	r, _ := utf8.DecodeRuneInString(label)
	return !carriesOn[strings.ToLower(label)] && (len(words) == 1 || len(words) <= 4 && unicode.IsUpper(r))
}

// carriesOn are words before a colon that carry on the text above.
var carriesOn = map[string]bool{"but": true, "until": true, "except": true, "only": true, "however": true, "unless": true, "note": true, "mais": true, "sauf": true}

// readTableRow reads a row of two cells. The header row of a table names its
// columns, so there it counts only when the second cell is a status.
func (d *document) readTableRow(i, end int) {
	cells := strings.Split(strings.Trim(strings.TrimSpace(d.lines[i].text), "|"), "|")
	if len(cells) != 2 {
		return
	}
	label, value := strings.Trim(mentions.Plain(strings.TrimSpace(cells[0])), " :"), cleanValue(cells[1])
	if i+1 < end && delimiterRow(d.lines[i+1].text) {
		if m, _ := meaning(value); m == "" {
			return
		}
	}
	d.items = append(d.items, item{label: label, value: value, line: i + 1, kind: 't'})
}

func delimiterRow(s string) bool {
	s = strings.TrimSpace(s)
	return strings.Contains(s, "--") && strings.Trim(s, "|-: \t") == ""
}

// splitLabel reads "Label: value", with the label in bold or not.
func splitLabel(s string) (label, value string, ok bool) {
	s = strings.TrimSpace(s)
	open := s[:len(s)-len(strings.TrimLeft(s, "*_"))]
	at := strings.Index(s, ":")
	if at <= 0 || at > 48 {
		return "", "", false
	}
	label, value = strings.Trim(s[:at], "*_ \t\u00a0"), s[at+1:]
	if label == "" || strings.ContainsAny(label, "`[]()|<>") {
		return "", "", false
	}
	// **Status:** closes the emphasis after the colon.
	if open != "" && strings.HasPrefix(value, open) {
		value = value[len(open):]
	}
	return label, cleanValue(strings.TrimPrefix(value, ":")), true
}

// cleanValue drops what only shapes a value on the page: a line break, a
// closing backslash and emphasis around the whole value.
func cleanValue(s string) string {
	s = strings.TrimSpace(s)
	for _, end := range []string{"\\", "<br>", "<br/>", "<br />"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, end))
	}
	if strings.Contains(s, "</") {
		s = strings.TrimSpace(strikes.ReplaceAllString(shapes.ReplaceAllString(s, ""), "~~"))
	}
	return unwrap(s)
}

var (
	// shapes are the tags that only shape a text, strikes the ones that
	// strike it out: they become the marks Markdown has for that.
	shapes  = regexp.MustCompile(`(?i)</?(?:span|font|strong|b|em|i|u|mark|code|small|sup|sub)(?:\s[^<>]*)?>`)
	strikes = regexp.MustCompile(`(?i)</?(?:del|s|strike)(?:\s[^<>]*)?>`)
)

func unwrap(s string) string {
	for _, m := range []string{"**", "__", "*", "_", "`"} {
		if len(s) > 2*len(m) && strings.HasPrefix(s, m) && strings.HasSuffix(s, m) && !strings.Contains(s[len(m):len(s)-len(m)], m) {
			return unwrap(strings.TrimSpace(s[len(m) : len(s)-len(m)]))
		}
	}
	return s
}

// yamlValue is a value of a YAML mapping with its line.
type yamlValue struct {
	text   string
	list   []string
	scalar bool
	line   int
}

// yamlFields reads the top-level keys of a YAML mapping in lower case. Texts
// stay as written: a date is not turned into a time. A file that does not
// parse has no fields, and the answer is false.
func yamlFields(data []byte, offset int) (map[string]yamlValue, bool) {
	out := map[string]yamlValue{}
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil {
		return out, false
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return out, true
	}
	m := root.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		y := yamlValue{line: k.Line + offset, scalar: v.Kind == yaml.ScalarNode}
		if y.scalar && v.Tag != "!!null" {
			y.text = strings.TrimSpace(v.Value)
			y.list = []string{y.text}
		}
		if v.Kind == yaml.SequenceNode {
			for _, n := range v.Content {
				if n.Kind == yaml.ScalarNode && n.Tag != "!!null" {
					y.list = append(y.list, strings.TrimSpace(n.Value))
				}
			}
			// A list of one text is that text.
			if len(v.Content) == 1 && len(y.list) == 1 {
				y.text, y.scalar = y.list[0], true
			}
		}
		out[strings.ToLower(k.Value)] = y
	}
	return out, true
}
