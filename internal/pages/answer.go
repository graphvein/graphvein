package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// Row names one row of docs/contract/claims/overview-page.md and its test.
type Row struct{ ID, Topic, Test string }

// Rows are the rows of the document, in its order.
var Rows = []Row{
	{"OP-1", "form", "TestForm"},
	{"OP-2", "package", "TestUnknownPackage"},
	{"OP-3", "number of places", "TestStatements"},
	{"OP-4", "place", "TestStatements"},
	{"OP-5", "name in code marks", "TestStatements"},
	{"OP-6", "number", "TestStatements"},
	{"OP-7", "length", "TestStatements"},
	{"OP-8", "plain text", "TestStatements"},
	{"OP-9", "says what the places cannot show", "TestStatements"},
	{"OP-10", "credential", "TestStatements"},
	{"OP-D", "everything else", "TestAccepted"},
}

// The limits of an answer.
const (
	// MaxAnswer is the most bytes of an answer that are read.
	MaxAnswer     = 256 << 10
	maxStatements = 8
	maxPurpose    = 3
	maxRefs       = 5
	maxText       = 300
	maxProblems   = 50
)

// Section is one section of the page.
type Section struct{ ID, Heading, Question string }

// Sections are the sections of the page in their order. Only the first is
// required.
var Sections = []Section{
	{"purpose", "What it does", "what the repository does, and for whom (1 to 3 statements)"},
	{"parts", "Parts", "what each part is there for"},
	{"flows", "Main flows", "what happens, step by step, in the two or three most important cases"},
	{"data", "Data", "what is kept, and where"},
	{"outside", "Outside systems", "what it talks to"},
	{"start", "Where to start reading", "which places explain the most"},
}

// Statement is one or two sentences and the numbers of their places.
type Statement struct {
	Text string   `json:"text"`
	Refs []string `json:"refs"`

	// unreadText and unreadRefs say that the field has a problem of row OP-1 already.
	unreadText, unreadRefs bool
}

// Written is one section of an answer.
type Written struct {
	ID         string      `json:"id"`
	Statements []Statement `json:"statements"`
}

// Answer is an answer whose form was read.
type Answer struct {
	Package  string
	Sections []Written
}

// Problem is one thing an answer has to correct, with the row that found it.
type Problem struct {
	Row  string `json:"row"`
	Text string `json:"text"`
}

type problems []Problem

func (p *problems) add(row, format string, args ...any) {
	*p = append(*p, Problem{Row: row, Text: fmt.Sprintf(format, args...)})
}

// shown is a piece of an answer as a message repeats it.
func shown(s string) string {
	s = strings.Join(strings.Fields(visible(s)), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:59]) + "…"
	}
	return secretclass.HideLine(s)
}

// Parse reads the form of an answer (row OP-1). The answer is nil when it is
// no object of the form at all; otherwise it holds what could be read, so that
// the other rows report their problems in the same round.
func Parse(data []byte) (*Answer, []Problem) {
	var out problems
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if len(data) > MaxAnswer {
		out.add("OP-1", "the answer has more than %d KB", MaxAnswer>>10)
		return nil, out
	}
	if !utf8.ValidString(text) {
		out.add("OP-1", "the answer is not UTF-8 text")
		return nil, out
	}
	// Many models put the object in a Markdown code fence.
	if m := fenced.FindStringSubmatch(text); m != nil {
		text = strings.TrimSpace(m[1])
	}
	if !strings.HasPrefix(text, "{") {
		out.add("OP-1", "the answer must be one JSON object and nothing else")
		return nil, out
	}
	dec := json.NewDecoder(strings.NewReader(text))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		out.add("OP-1", "the answer is not valid JSON: %s", jsonError(text, err))
		return nil, out
	}
	if _, err := dec.Token(); err != io.EOF {
		out.add("OP-1", "there is text after the JSON object")
		return nil, out
	}
	a := &Answer{}
	fields := out.object("the answer", raw, "form", "package", "sections")
	if fields == nil {
		return nil, out
	}
	if fields["form"] != nil && string(fields["form"]) != fmt.Sprint(Form) {
		out.add("OP-1", `"form" must be %d`, Form)
	}
	if !stringOf(fields["package"], &a.Package) && fields["package"] != nil {
		out.add("OP-1", `"package" must be the number of the package`)
	}
	var sections []json.RawMessage
	if fields["sections"] == nil {
		return a, out
	}
	if json.Unmarshal(fields["sections"], &sections) != nil || len(sections) == 0 {
		out.add("OP-1", `"sections" must be a list of sections`)
		return a, out
	}
	seen := map[string]bool{}
	for i, raw := range sections {
		out.section(a, seen, i, raw)
	}
	if !seen["purpose"] {
		out.add("OP-1", "the section purpose is missing")
	}
	slices.SortStableFunc(a.Sections, func(x, y Written) int { return sectionAt(x.ID) - sectionAt(y.ID) })
	return a, out
}

var fenced = regexp.MustCompile("(?s)^```[a-zA-Z]*[ \t]*\r?\n(.*?)\r?\n```$")

func sectionAt(id string) int {
	return slices.IndexFunc(Sections, func(s Section) bool { return s.ID == id })
}

func (p *problems) section(a *Answer, seen map[string]bool, i int, raw json.RawMessage) {
	at := fmt.Sprintf("section %d", i+1)
	fields := p.object(at, raw, "id", "statements")
	if fields == nil {
		return
	}
	w := Written{}
	if fields["id"] == nil {
		return
	}
	if !stringOf(fields["id"], &w.ID) || sectionAt(w.ID) < 0 {
		var ids []string
		for _, s := range Sections {
			ids = append(ids, s.ID)
		}
		p.add("OP-1", `%s: "id" must be one of %s`, at, strings.Join(ids, ", "))
		return
	}
	if seen[w.ID] {
		p.add("OP-1", "%s: this section is there twice", w.ID)
		return
	}
	seen[w.ID] = true
	if fields["statements"] == nil {
		return
	}
	var list []json.RawMessage
	most := maxStatements
	if w.ID == "purpose" {
		most = maxPurpose
	}
	if json.Unmarshal(fields["statements"], &list) != nil || len(list) == 0 || len(list) > most {
		p.add("OP-1", `%s: "statements" must be a list of 1 to %d statements`, w.ID, most)
		if len(list) == 0 {
			return
		}
	}
	for n, raw := range list {
		at := fmt.Sprintf("%s, statement %d", w.ID, n+1)
		var s Statement
		// The statement keeps its place, so that later messages count right.
		if fields := p.object(at, raw, "text", "refs"); fields != nil {
			if s.unreadText = !stringOf(fields["text"], &s.Text); s.unreadText && fields["text"] != nil {
				p.add("OP-1", `%s: "text" must be a text`, at)
			}
			if s.unreadRefs = len(fields["refs"]) == 0 || fields["refs"][0] != '[' || json.Unmarshal(fields["refs"], &s.Refs) != nil; s.unreadRefs {
				s.Refs = nil
				if fields["refs"] != nil {
					p.add("OP-1", `%s: "refs" must be a list of places such as "p1"`, at)
				}
			}
		} else {
			s.unreadText, s.unreadRefs = true, true
		}
		w.Statements = append(w.Statements, s)
	}
	a.Sections = append(a.Sections, w)
}

// object reads the fields of an object, which must be exactly names. A field
// given twice is refused: readers disagree on which of the two counts.
func (p *problems) object(at string, raw json.RawMessage, names ...string) map[string]json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		p.add("OP-1", "%s must be a JSON object", at)
		return nil
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		t, err := dec.Token()
		name, ok := t.(string)
		var v json.RawMessage
		if err != nil || !ok || dec.Decode(&v) != nil {
			p.add("OP-1", "%s must be a JSON object", at)
			return nil
		}
		switch {
		case !slices.Contains(names, name):
			p.add("OP-1", `%s: "%s" is not a field of this form`, at, shown(name))
		case out[name] != nil:
			p.add("OP-1", `%s: "%s" is there twice`, at, name)
		default:
			out[name] = v
		}
	}
	for _, name := range names {
		if out[name] == nil {
			p.add("OP-1", `%s: "%s" is missing`, at, name)
		}
	}
	return out
}

func stringOf(raw json.RawMessage, into *string) bool {
	return len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, into) == nil
}

func jsonError(text string, err error) string {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		at := min(int(syntax.Offset), len(text))
		return fmt.Sprintf("line %d, %v", strings.Count(text[:at], "\n")+1, err)
	}
	return "it ends too early"
}

// Check applies the rows OP-3 to OP-10 to the statements of an answer. places
// are those of the package the answer names.
func Check(a *Answer, places map[string]Place) []Problem {
	var out problems
	for _, s := range a.Sections {
		for n, st := range s.Statements {
			out.statement(fmt.Sprintf("%s, statement %d", s.ID, n+1), a.Package, st, places)
		}
	}
	return out
}

var (
	codeMark = regexp.MustCompile("`([^`]*)`")
	address  = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://|//[a-z0-9-]+\.|\bwww\.|\bmailto:|\b(?:javascript|data|vscode|file):\S|[^\s@]+@[^\s@]+\.[a-z]{2,}`)
	webHost  = regexp.MustCompile(`(?i)[\p{L}\p{N}-]+(?:\[?\.\]?[\p{L}\p{N}-]+)*\[?\.\]?\p{L}{2,}[/?]\S`)
	marked   = regexp.MustCompile(`(?i)<[a-z/!?]|\]\(|\]\[|\]:|\*\*|__|~~|&(?:[a-z]+|#x?[0-9a-f]+);|^\s*(?:#{1,6}|[-*+>|])\s|^\s*\d+[.)]\s`)
	// codeName is a word that only code has: with (), with _ between letters,
	// or a path to a file. Capitals alone prove nothing (GitHub, PostgreSQL).
	codeName = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}_.]*\(\)|\p{L}[\p{L}\p{N}]*(?:_+[\p{L}\p{N}]+)+|(?:[\p{L}\p{N}_@.-]+/)+[\p{L}\p{N}_-][\p{L}\p{N}_.-]*\.\p{L}[\p{L}\p{N}]{0,4}\b`)
)

const (
	beingIs   = `(?:is|are|was|were|be|been|isn['’]t|aren['’]t|looks?|seems?|appears?|stays?|remains?)`
	adverb    = `(?: (?:\w+ly|not|now|still|also|just|well|very|quite|known|to be|an?|the))*`
	loginWord = `(?:log-?ins?|logged in|sign-?ins?|signed in|authentication|authorization|auth|access control|permission checks?|authenticated|authorized)`
)

// The closed lists of row OP-9. A word such as "unused" counts where the
// sentence says it of something, not in "removes unused images".
var (
	unused = regexp.MustCompile(`(?i)\b(?:` +
		beingIs + adverb + ` (?:unused|unreferenced|uncalled|dead code|obsolete|not in use)|(?:not|no longer) in use|` +
		`(?:unused|dead)(?: code| function| method| class| table| route)?:? ` + mark + `|` +
		`(?:no|zero|without)(?: \w+)? (?:callers?|references|usages?)|` +
		`(?:nothing|nobody|no one|no code) (?:\w+ )?(?:uses|calls|references|refers to|imports|reads)|` +
		`(?:not|never|no longer|isn['’]t|aren['’]t|wasn['’]t)(?: \w+)?(?: \w+)? (?:used|called|referenced|invoked|imported)|` +
		`(?:used|called|referenced|invoked|imported) nowhere|safely (?:be )?(?:deleted|removed)|(?:deleted|removed) safely)`)
	unshown = regexp.MustCompile(`(?i)\b(?:` +
		beingIs + adverb + ` (?:(?:in)?secured?|(?:un)?safe|securely|(?:un)?protected|hardened|audited|vulnerable|(?:un)?tested|covered by(?: \w+)? tests|unauthenticated|certified)|` +
		`passe[sd] (?:an?|the|its) (?:security )?(?:audit|review)|no (?:known )?(?:vulnerabilit(?:y|ies)|security (?:issues?|holes?|problems?))|` +
		`untested|well[- ]tested|(?:no|without|lacks?|missing)(?: \w+)?(?: \w+)? tests?(?: coverage)?|` +
		`(?:no|without|lacks?|missing)(?: \w+)?(?: \w+)? ` + loginWord + `|` +
		`(?:not|never|\w+n['’]t)(?: \w+)? (?:requires?|needs?|checks?|verify|verifies|ask for|enforces?|have|has)(?: \w+)?(?: \w+)?(?: \w+)? ` + loginWord + `|` +
		`(?:every|all|each|any)(?: \w+)?(?: \w+)? (?:checks?|requires?|needs?|verify|verifies|enforces?|has|have|is|are)(?: \w+)?(?: \w+)?(?: \w+)? ` + loginWord + `)\b`)
	forGraphvein = regexp.MustCompile(`(?i)\bgraphvein\b`)
	vouches      = regexp.MustCompile(`(?i)\bgraphvein(?: \w+)? (?:verif|check|confirm|prove|guarantee|certif|ensure|audit)`)
)

// mark stands for a code mark in a sentence whose marks are taken out.
const mark = "\x01"

func (p *problems) statement(at, pack string, st Statement, places map[string]Place) {
	refs := distinctRefs(st.Refs)
	if !st.unreadRefs && (len(refs) < 1 || len(refs) > maxRefs) {
		p.add("OP-3", `%s: name 1 to %d places in "refs"`, at, maxRefs)
	}
	var cited, numbers []string
	for _, r := range refs {
		place, ok := places[r]
		if !ok {
			p.add("OP-4", "%s: there is no place %s in package %s", at, shown(r), pack)
			continue
		}
		cited, numbers = append(cited, place.text()), append(numbers, place.numbers())
	}
	all, digits := strings.Join(cited, "\n"), strings.Join(numbers, "\n")
	for _, m := range codeMark.FindAllStringSubmatch(st.Text, -1) {
		if len(cited) > 0 && strings.TrimSpace(m[1]) != "" && !stands(all, m[1]) {
			p.add("OP-5", "%s: `%s` does not stand in %s", at, shown(m[1]), standsIn(refs))
		}
	}
	plain := codeMark.ReplaceAllString(st.Text, mark)
	// The parts of an address or a credential are no names and numbers of the
	// code: they are not told a second time.
	parts := len(cited) > 0 && secretclass.HideLine(st.Text) == st.Text
	isAddress := func(s string) bool {
		return address.MatchString(s) || webHost.MatchString(s) && !stands(all, strings.Trim(s, ".,;:"))
	}
	spoken := strings.Join(slices.DeleteFunc(strings.Fields(plain), isAddress), " ")
	outside := plain // without the names that stand in a cited place
	for _, name := range codeName.FindAllString(spoken, -1) {
		if stands(all, name) {
			outside = strings.Replace(outside, name, mark, 1)
		} else if parts {
			p.add("OP-5", "%s: %s does not stand in %s", at, shown(name), standsIn(refs))
		}
	}
	if parts {
		for _, n := range numbersIn(spoken) {
			if !hasNumber(digits, n) {
				p.add("OP-6", "%s: the number %s does not stand in %s", at, shown(n), standsIn(refs))
			}
		}
	}
	if st.unreadText {
		return
	}
	if n := utf8.RuneCountInString(st.Text); strings.TrimSpace(st.Text) == "" {
		p.add("OP-7", "%s: the text is empty", at)
	} else if n > maxText {
		p.add("OP-7", "%s: %d characters, at most %d", at, n, maxText)
	}
	switch {
	case strings.ContainsFunc(st.Text, hidden) || manyMarks(st.Text):
		p.add("OP-8", "%s: holds a line break or a character that does not show", at)
	case address.MatchString(st.Text) || webHost.MatchString(outside) || marked.MatchString(outside):
		p.add("OP-8", "%s: no addresses or markup, only plain text and code marks", at)
	case strings.Count(st.Text, "`")%2 != 0 || strings.Contains(st.Text, "``"):
		p.add("OP-8", "%s: a code mark is empty or not closed", at)
	}
	switch {
	case unused.MatchString(plain):
		p.add("OP-9", "%s: do not say that something is unused; Graphvein does not see every caller", at)
	case unshown.MatchString(plain):
		p.add("OP-9", "%s: do not say whether something is safe, tested or checks a login; the places are only a selection", at)
	case vouches.MatchString(plain) || forGraphvein.MatchString(plain) && len(cited) > 0 && !forGraphvein.MatchString(all):
		p.add("OP-9", "%s: do not say what Graphvein checked or found", at)
	}
	if secretclass.HideLine(st.Text) != st.Text {
		p.add("OP-10", "%s: holds what looks like a credential", at)
	}
}

// standsIn names the places of a statement in a message.
func standsIn(refs []string) string {
	switch {
	case len(refs) == 1:
		return shown(refs[0]) + ", the only place this statement names"
	case len(refs) > maxRefs:
		return "any of the places this statement names"
	}
	return "any of the places this statement names: " + shown(strings.Join(refs, ", "))
}

func distinctRefs(list []string) []string {
	var out []string
	for _, r := range list {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// stands says whether a name stands in a text as a whole: "save" does not
// stand in "saved".
func stands(text, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if bounded(text, name, wordRune) {
		return true
	}
	bare := strings.TrimSuffix(name, "()")
	return bare != "" && bare != name && bounded(text, bare, wordRune)
}

// bounded says whether name stands in text without a character of its own kind
// right before or after it.
func bounded(text, name string, inside func(rune) bool) bool {
	first, _ := utf8.DecodeRuneInString(name)
	last, _ := utf8.DecodeLastRuneInString(name)
	for from := 0; ; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(name):])
		if !(inside(first) && i > 0 && inside(before)) && !(inside(last) && i+len(name) < len(text) && inside(after)) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		from = i + size
	}
}

// token is a number and where it stands.
type token struct{ from, to int }

// numberTokens are the numbers of a text: "1,200", "3.5", and the digits of a
// word that starts with them ("30s"). A word that starts with a letter ("v2",
// "S3") and an ordinal ("2nd") hold none.
func numberTokens(r []rune) []token {
	var out []token
	for i := 0; i < len(r); i++ {
		if !unicode.IsNumber(r[i]) {
			continue
		}
		start := i
		for i+1 < len(r) && (unicode.IsNumber(r[i+1]) || (r[i+1] == '.' || r[i+1] == ',') && i+2 < len(r) && unicode.IsNumber(r[i+2])) {
			i++
		}
		end := i + 1
		for i+1 < len(r) && wordRune(r[i+1]) {
			i++
		}
		if start > 0 && (wordRune(r[start-1]) || r[start-1] == '.' && start > 1 && wordRune(r[start-2])) {
			continue
		}
		switch strings.ToLower(string(r[end : i+1])) {
		case "st", "nd", "rd", "th":
			continue
		}
		out = append(out, token{start, end})
	}
	return out
}

func numbersIn(s string) []string {
	r := []rune(s)
	var out []string
	for _, t := range numberTokens(r) {
		out = append(out, string(r[t.from:t.to]))
	}
	return out
}

// hasNumber says whether a number stands in a text as a whole: 200 does not
// stand in "1,200", and 3 stands in "S3".
func hasNumber(text, n string) bool {
	digit := func(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }
	for from := 0; ; {
		i := strings.Index(text[from:], n)
		if i < 0 {
			return false
		}
		i += from
		before, after := text[:i], text[i+len(n):]
		inside := func(sep, next string) bool { return digit(sep) || (sep == "." || sep == ",") && digit(next) }
		b1, b2, a1, a2 := "", "", "", ""
		if i > 0 {
			b1 = before[i-1:]
		}
		if i > 1 {
			b2 = before[i-2 : i-1]
		}
		if len(after) > 0 {
			a1 = after[:1]
		}
		if len(after) > 1 {
			a2 = after[1:2]
		}
		if !inside(b1, b2) && !inside(a1, a2) {
			return true
		}
		from = i + len(n)
	}
}

// Verify checks a stored page again when it is read: the file may have been
// changed by hand or come from somewhere else. It applies the rows that need no
// package, OP-1, OP-3 and OP-7 to OP-10, and that every place is there.
func (p *Page) Verify() bool {
	seen := map[string]bool{}
	for _, s := range p.Sections {
		most := maxStatements
		if s.ID == "purpose" {
			most = maxPurpose
		}
		if sectionAt(s.ID) < 0 || seen[s.ID] || len(s.Statements) == 0 || len(s.Statements) > most {
			return false
		}
		seen[s.ID] = true
	}
	for _, name := range []string{p.Agent, p.Model} {
		if got, ok := ReportedName(name); !ok || got != name {
			return false
		}
	}
	for _, place := range p.Places {
		for _, s := range append([]string{place.Word, place.Name, place.File, place.Note}, place.Facts...) {
			if field(s) != s && s != place.File || strings.ContainsFunc(s, hidden) {
				return false
			}
		}
		for _, a := range place.Anchors {
			if strings.ContainsFunc(a.Name+a.File, hidden) {
				return false
			}
		}
		if place.Kind == KindDocument && place.Excerpt == nil || place.Line < 0 {
			return false
		}
	}
	for _, x := range Check(&Answer{Package: p.Package, Sections: p.Sections}, p.Places) {
		// The names and numbers may stand in the text of an excerpt, which
		// a stored page does not keep.
		if x.Row != "OP-5" && x.Row != "OP-6" && !(x.Row == "OP-9" && strings.HasSuffix(x.Text, "what Graphvein checked or found")) {
			return false
		}
	}
	return seen["purpose"]
}
