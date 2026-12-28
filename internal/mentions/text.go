package mentions

import (
	"html"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	atx    = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	fence  = regexp.MustCompile("^[ \t]*(?:(?:[-*+]|\\d{1,9}[.)])[ \t]+|>[ \t]?)*(`{3,}|~{3,})(.*)$")
	quoted = regexp.MustCompile(`^(?:[ \t]*>)+[ \t]?`)
	marker = regexp.MustCompile(`^[ \t]*(?:[-+]|\*+|\d{1,9}[.)])[ \t]`)
)

// Blank blanks what names nothing in passing, comments and code blocks, and
// writes links whose address stands elsewhere as ordinary ones. The number of
// lines stays.
func Blank(raw []string, asciidoc bool) []string {
	if asciidoc {
		return blankIndented(blankAdoc(raw))
	}
	return blankIndented(inlineLinks(blankMarkdown(raw)))
}

// blankMarkdown blanks comments and fenced code blocks.
func blankMarkdown(raw []string) []string {
	mark, comment := "", false
	for i, t := range raw {
		if mark != "" {
			raw[i] = ""
			if s := strings.TrimSpace(quoted.ReplaceAllString(t, "")); strings.HasPrefix(s, mark) && strings.Trim(s, mark[:1]) == "" {
				mark = ""
			}
			continue
		}
		var b strings.Builder
		for t != "" {
			if comment {
				_, rest, ok := strings.Cut(t, "-->")
				if !ok {
					break
				}
				t, comment = rest, false
				continue
			}
			at := commentStart(t)
			if at < 0 {
				b.WriteString(t)
				break
			}
			b.WriteString(t[:at])
			t, comment = t[at+len("<!--"):], true
		}
		raw[i] = b.String()
		if m := fence.FindStringSubmatch(raw[i]); m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")) {
			mark, raw[i] = m[1], ""
		}
	}
	return raw
}

// commentStart is the place of the first "<!--" that stands outside code
// marks, or -1.
func commentStart(t string) int {
	var spans [][]int
	for from := 0; ; {
		at := strings.Index(t[from:], "<!--")
		if at < 0 {
			return -1
		}
		at += from
		if spans == nil {
			spans = CodeSpan.FindAllStringIndex(t, -1)
		}
		if !inside(spans, at) {
			return at
		}
		from = at + 1
	}
}

func inside(spans [][]int, at int) bool {
	return slices.ContainsFunc(spans, func(s []int) bool { return s[0] < at && at < s[1] })
}

// Indent is the width of the white space a line starts with.
func Indent(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4 - n%4
		default:
			return n
		}
	}
	return n
}

// blankIndented blanks the code that is marked by four spaces: indented lines
// after an empty line or a heading that belong to no list.
func blankIndented(raw []string) []string {
	list, code, open := false, false, true
	for i, t := range raw {
		if strings.TrimSpace(t) == "" {
			open = true
			continue
		}
		deep := Indent(t) >= 4
		switch {
		case marker.MatchString(t) && (list || !deep):
			list, code = true, false
		case !list && deep && (open || code):
			raw[i], code = "", true
			continue
		default:
			if Indent(t) < 2 && open || atx.MatchString(t) {
				list = false
			}
			code = false
		}
		open = atx.MatchString(t)
	}
	return raw
}

var (
	definition = regexp.MustCompile(`^ {0,3}\[([^\[\]]+)\]:\s*<?([^\s<>]+)>?(?:\s+["'(].*)?\s*$`)
	bracketed  = regexp.MustCompile(`\[([^\[\]]+)\](?:\[([^\[\]]*)\])?`)
)

// inlineLinks writes the links whose address stands elsewhere in the file
// ([text][name] and [name]: address) as ordinary ones and blanks the lines
// that only hold an address.
func inlineLinks(raw []string) []string {
	address := map[string]string{}
	for i, t := range raw {
		if m := definition.FindStringSubmatch(t); m != nil && !strings.HasPrefix(m[1], "^") {
			if name := strings.ToLower(m[1]); address[name] == "" {
				address[name] = m[2]
			}
			raw[i] = ""
		}
	}
	if len(address) == 0 {
		return raw
	}
	for i, t := range raw {
		var b strings.Builder
		at := 0
		for _, m := range bracketed.FindAllStringSubmatchIndex(t, -1) {
			name := t[m[2]:m[3]]
			if m[4] >= 0 && m[5] > m[4] {
				name = t[m[4]:m[5]]
			}
			target := address[strings.ToLower(name)]
			if target == "" || m[1] < len(t) && t[m[1]] == '(' {
				continue
			}
			b.WriteString(t[at:m[0]] + "[" + t[m[2]:m[3]] + "](" + target + ")")
			at = m[1]
		}
		raw[i] = b.String() + t[at:]
	}
	return raw
}

// blankAdoc blanks comments and the blocks AsciiDoc shows verbatim.
func blankAdoc(raw []string) []string {
	mark := ""
	for i, t := range raw {
		s := strings.TrimRight(t, " \t")
		if mark != "" {
			raw[i] = ""
			if s == mark {
				mark = ""
			}
			continue
		}
		if len(s) >= 4 && (strings.Trim(s, "/") == "" || strings.Trim(s, "-") == "" || strings.Trim(s, ".") == "" || strings.Trim(s, "+") == "") {
			mark, raw[i] = s, ""
		} else if strings.HasPrefix(s, "```") {
			mark, raw[i] = "```", ""
		} else if strings.HasPrefix(s, "//") {
			raw[i] = ""
		}
	}
	return raw
}

// Link is a link in a text; Start and End are its bytes.
type Link struct {
	Text, Target string
	Start, End   int
}

var (
	mdLink   = regexp.MustCompile(`(!?)\[((?:[^\[\]]|\[[^\[\]]*\])*)\]\(\s*<?([^()\s>]*(?:\([^()\s]*\)[^()\s>]*)*)>?(?:\s+["'][^"']*["'])?\s*\)`)
	adocLink = regexp.MustCompile(`(?:link:|xref:)([^\s\[\]]+)\[([^\]]*)\]|<<([^,<>]+)(?:,([^<>]*))?>>`)
	emphasis = regexp.MustCompile(`(^|[\s("'])_([^_\s](?:[^_]*[^_\s])?)_($|[\s)"'.,;:!?])`)
	bold     = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
)

// Widest is the longest line links are searched in: a longer one is data.
const Widest = 20_000

// Links finds the links of a line in both notations. Pictures are not links,
// nor is what stands inside code marks.
func Links(s string) []Link {
	found := anyLinks(s)
	if len(found) > 0 && strings.Contains(s, "`") {
		spans := CodeSpan.FindAllStringIndex(s, -1)
		found = slices.DeleteFunc(found, func(l Link) bool { return inside(spans, l.Start) })
	}
	return found
}

func anyLinks(s string) []Link {
	var out []Link
	if len(s) > Widest || !strings.Contains(s, "](") && !strings.Contains(s, "link:") && !strings.Contains(s, "xref:") && !strings.Contains(s, "<<") {
		return nil
	}
	for _, m := range mdLink.FindAllStringSubmatchIndex(s, -1) {
		if m[2] != m[3] {
			continue
		}
		out = append(out, Link{Text: s[m[4]:m[5]], Target: s[m[6]:m[7]], Start: m[0], End: m[1]})
	}
	if len(out) > 0 {
		return out
	}
	for _, m := range adocLink.FindAllStringSubmatchIndex(s, -1) {
		l := Link{Start: m[0], End: m[1]}
		if m[2] >= 0 {
			l.Target, l.Text = s[m[2]:m[3]], s[m[4]:m[5]]
		} else {
			l.Target = s[m[6]:m[7]]
			if m[8] >= 0 {
				l.Text = strings.TrimSpace(s[m[8]:m[9]])
			}
		}
		if l.Text == "" {
			l.Text = l.Target
		}
		out = append(out, l)
	}
	return out
}

// Plain is a text without its markup: links by their text, no marks of
// emphasis and code.
func Plain(s string) string {
	var b strings.Builder
	at := 0
	for _, l := range Links(s) {
		b.WriteString(s[at:l.Start])
		b.WriteString(l.Text)
		at = l.End
	}
	b.WriteString(s[at:])
	t := emphasis.ReplaceAllString(bold.ReplaceAllString(b.String(), "$1$2"), "$1$2$3")
	return strings.TrimSpace(html.UnescapeString(strings.ReplaceAll(t, "`", "")))
}

// escaped is a sign with the backslash that keeps Markdown from reading it.
var escaped = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

// External says whether a link leads out of the repository.
func External(target string) bool {
	return strings.Contains(target, "://") || strings.HasPrefix(target, "//") || strings.HasPrefix(target, "mailto:")
}

// LinkPaths are the repository paths a link can mean: from the document's
// folder, or from the root when it starts with /.
func LinkPaths(from, target string) []string {
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		target = target[:i]
	}
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	target = escaped.ReplaceAllString(target, "$1")
	if target == "" || External(target) {
		return nil
	}
	p := path.Join(path.Dir(from), target)
	if strings.HasPrefix(target, "/") {
		p = strings.TrimPrefix(path.Clean(target), "/")
	}
	if p == "" || p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return nil
	}
	return []string{p}
}

var testData = map[string]bool{"testdata": true, "fixture": true, "fixtures": true, "__fixtures__": true}

// InTestData says whether a path is below a folder of test data.
func InTestData(p string) bool {
	return slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return testData[strings.ToLower(s)] })
}

var locale = regexp.MustCompile(`^([a-z]{2})(?:[-_](?:[A-Za-z]{2}|[A-Z][a-z]{3}))?$`)

// languages are the languages documentation is commonly translated into.
// Codes that also name a part of a system (be, hr, id, io, ml, no) are not
// among them: two teams' folders may hold a record of the same name.
var languages = map[string]bool{
	"ar": true, "bn": true, "cs": true, "de": true, "el": true, "es": true, "fa": true,
	"fr": true, "he": true, "hi": true, "hu": true, "it": true, "ja": true, "ko": true,
	"nl": true, "pl": true, "pt": true, "ro": true, "ru": true, "sv": true, "th": true,
	"tr": true, "uk": true, "vi": true, "zh": true,
}

// Translated says whether a folder or a name part is the code of a language
// other than English that documentation is translated into.
func Translated(name string) bool {
	m := locale.FindStringSubmatch(name)
	return m != nil && languages[m[1]]
}
