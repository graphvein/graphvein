package clientsnotread

import (
	"regexp"
	"sort"
	"strings"
)

// sourceText is one file's text with what the rows look up in it, each
// computed once, so the time a file takes grows with its size and not with
// its size times its requests.
type sourceText struct {
	text  string
	lines []int // the offset of every line
	names map[string]*nameUse
	// comments holds, per line looked at, where its comment begins: 0 for
	// a comment line, the length of the text for none.
	comments map[int]int
}

// nameUse is how a file declares and writes a name.
type nameUse struct {
	declarations, writes int
	at, value            int // the first declaration and its value
}

func newSourceText(text string) *sourceText {
	s := &sourceText{text: text, lines: []int{0}, comments: map[int]int{}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			s.lines = append(s.lines, i+1)
		}
	}
	return s
}

// place is the line (from 1) and the byte column (from 0) of an offset, as
// spans count them.
func (s *sourceText) place(at int) (line, column int) {
	line = sort.SearchInts(s.lines, at+1)
	return line, at - s.lines[line-1]
}

// commented reports a line comment that starts before at on its line. A
// "//" after a colon is a URL's.
func (s *sourceText) commented(at int) bool {
	line, _ := s.place(at)
	from, known := s.comments[line]
	if !known {
		start, end := s.lines[line-1], len(s.text)
		if line < len(s.lines) {
			end = s.lines[line]
		}
		text := s.text[start:end]
		trimmed := strings.TrimSpace(text)
		from = len(s.text)
		if strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "#") {
			from = 0
		} else if i := strings.Index(text, "//"); i == 0 || i > 0 && text[i-1] != ':' {
			from = start + i
		}
		s.comments[line] = from
	}
	return from < at
}

var (
	textName  = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*[,)]`)
	textQuote = regexp.MustCompile("^(?:'([^'\\n]*)'|\"([^\"\\n]*)\"|`([^`]*)`)\\s*([,);\\n]|$)?")
	declared  = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=\n]*)?=\s*`)
	written   = regexp.MustCompile(`(?:^|[^\w$.])([A-Za-z_$][\w$]*)\s*[+]?=[^=>]`)
)

// maxValue bounds the text one address may take.
const maxValue = 4096

func (s *sourceText) rest(at int) string {
	if len(s.text)-at > maxValue {
		return s.text[at : at+maxValue]
	}
	return s.text[at:]
}

// value renders the argument at offset at of a call that starts at before:
// a string or template literal that is the whole argument, or a name the
// file declares once above the call with one. Everything else is a hole.
func (s *sourceText) value(at, before int) string {
	rest := s.rest(at)
	if m := textQuote.FindStringSubmatchIndex(rest); m != nil && m[8] >= 0 {
		return literalText(rest, m)
	}
	name := textName.FindStringSubmatch(rest)
	if name == nil {
		return hole
	}
	if s.names == nil {
		s.readNames()
	}
	use := s.names[name[1]]
	if use == nil || use.declarations != 1 || use.at > before || use.writes > 1 {
		return hole
	}
	rest = s.rest(use.value)
	if m := textQuote.FindStringSubmatchIndex(rest); m != nil && m[8] >= 0 {
		return literalText(rest, m)
	}
	return hole
}

func (s *sourceText) readNames() {
	s.names = map[string]*nameUse{}
	use := func(name string) *nameUse {
		u := s.names[name]
		if u == nil {
			u = &nameUse{}
			s.names[name] = u
		}
		return u
	}
	for _, m := range declared.FindAllStringSubmatchIndex(s.text, -1) {
		u := use(s.text[m[2]:m[3]])
		if u.declarations == 0 {
			u.at, u.value = m[0], m[1]
		}
		u.declarations++
	}
	// The search goes on behind the name, not the match: in `a = b = c` the
	// character that ends the first write begins the second.
	for at := 0; at < len(s.text); {
		m := written.FindStringSubmatchIndex(s.text[at:])
		if m == nil {
			break
		}
		use(s.text[at+m[2]:at+m[3]]).writes++
		at += m[3]
	}
}

func literalText(s string, m []int) string {
	for i := 2; i <= 6; i += 2 {
		if m[i] >= 0 {
			v := s[m[i]:m[i+1]]
			if i == 6 {
				v = replaceTemplates(v, func(string) string { return hole })
			}
			return v
		}
	}
	return hole
}
