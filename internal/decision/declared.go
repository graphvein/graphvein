package decision

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/mentions"
)

// labels are the names of a status field, also in languages whose status words
// are not known: the field alone says that the file states one.
const labels = `status|statut|état|etat|estado|stato|статус|状态|狀態|ステータス|상태`

// statusKeys are the front matter keys, beside these labels, that say
// something about a record's status.
var statusKeys = map[string]bool{"state": true, "stage": true, "deprecated": true, "superseded": true, "rejected": true, "withdrawn": true,
	"estado": true, "stato": true, "статус": true, "状态": true, "狀態": true, "ステータス": true, "상태": true}

var (
	tag = regexp.MustCompile(`<[^<>]*>`)
	// label is a status label at the start of a line, heading, item, quote,
	// cell or attribute, whatever stands before it.
	label = regexp.MustCompile(`(?i)^[^\p{L}]*(?:` + labels + `)(?:[^\p{L}]|$)`)
	// labelInside is one inside a line: "Decision status: rejected".
	labelInside = regexp.MustCompile(`(?i)(?:(?:^|[^\p{L}])(?:` + labels + `)|状态|狀態|ステータス|상태)[*_]*\s*[:=：]`)
	// otherStatus is a text about another status.
	otherStatus = regexp.MustCompile(`(?i)^[^\p{L}]*status\s+(?:quo|codes?)(?:[^\p{L}]|$)`)
	// ended are the forms that say that something is over.
	ended = regexp.MustCompile(`(?i)(?:superseded|superceded|replaced|amended|reverted|withdrawn|abandoned|retired|rejected|deprecated|obsoleted?|outdated|remplacée?|annulée?|abrogée?|obsolète|rejetée?|refusée?|dépréciée?)(?:[^\p{L}]|$)|no longer|on hold|not (?:in force|valid|accepted|approved)|n['’]est plus|(?:supersedes?|supercedes?|replaces?|amends?|reverts?|withdraws?|remplace)\s+(?:this|the present|cette|cet|ce)(?:[^\p{L}]|$)`)
	// open are the forms that say in the head that nothing is decided yet.
	open = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:drafts?|(?:still|only|just) (?:a )?proposal|wip|work in progress|under discussion|open for comments?|not yet|to be decided|brouillon)(?:[^\p{L}]|$)|(?:^\W*|[.;:]\s+|(?:is|are|was|still|currently|only)\s+)(?:proposed|proposée?)\W*(?:$|[.,;:]|(?:by|on|in|for|par|le|\d))`)
	// draftOf is a draft of something else.
	draftOf = regexp.MustCompile(`(?i)draft (?:pr|pull request|issue)(?:[^\p{L}]|$)`)
	// over is a heading that says so of the record, choices one about the
	// options that were looked at.
	over    = regexp.MustCompile(`(?i)(?:superseded|superceded|replaced|amended|reverted|withdrawn|abandoned|retired|rejected|deprecated|obsoleted?|outdated|remplacée?|annulée?|abrogée?|obsolète|rejetée?|refusée?|dépréciée?)(?:\s+(?:by|par)\s|[^\p{L}]*$)`)
	choices = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:alternatives?|options?|approach(?:es)?|ideas?)(?:[^\p{L}]|$)`)
	// itself is a reference to this record in its own text.
	itself = regexp.MustCompile(`(?i)(?:this|cette|cet|ce)\s+(?:adr|rfc|kep|record|decision|proposal|document|décision|proposition)`)
)

// speaksOfStatus says whether a record without a status that a row reads says
// something about its status in any other form (row DR-A4): a label, a title or
// a sentence. A declared folder then says nothing about it.
func (d *document) speaksOfStatus() bool {
	if d.badYAML {
		return true
	}
	for _, keys := range []map[string]yamlValue{d.front, d.kep} {
		for k := range keys {
			if statusKeys[k] || statusNames[k] {
				return true
			}
		}
	}
	base := path.Base(d.path)
	for _, title := range []string{d.title.Text, separators.ReplaceAllString(strings.TrimSuffix(base, path.Ext(base)), " ")} {
		if ended.MatchString(title) || hasStatusWord(title) {
			return true
		}
	}
	// The head and the first section are about the record itself; further
	// down only a sentence that names this record or another one counts.
	headings, paragraph := 0, ""
	speaks := func() bool {
		p := paragraph
		paragraph = ""
		if headings == 0 && open.MatchString(draftOf.ReplaceAllString(p, " ")) {
			return true
		}
		if p == "" || !ended.MatchString(p) {
			return false
		}
		text, _ := markLinks(p)
		return headings <= 1 || itself.MatchString(p) || strings.Contains(text, "\x01") || recordName.MatchString(text)
	}
	for i, l := range d.lines {
		if i == d.heading {
			continue
		}
		for _, cell := range strings.Split(tag.ReplaceAllString(l.text, "|"), "|") {
			if label.MatchString(cell) && !otherStatus.MatchString(cell) || labelInside.MatchString(cell) {
				return true
			}
		}
		if l.level > 0 {
			if speaks() {
				return true
			}
			if m, _ := meaning(l.title); m != "" || over.MatchString(l.title) && !choices.MatchString(l.title) {
				return true
			}
			headings++
			continue
		}
		if strings.TrimSpace(l.text) == "" {
			if speaks() {
				return true
			}
			continue
		}
		if len(paragraph) > mentions.Widest {
			return true // no text a person wrote: nothing is said for certain
		}
		paragraph += " " + strings.TrimSpace(l.text)
	}
	return speaks()
}

// recordName is a reference to another record by name.
var recordName = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:(?:adr|rfc|kep)[-_ #:]{0,2}\d|(?:another|a newer|a later|the new) (?:adr|rfc|kep|record|decision|proposal))`)

// hasStatusWord says whether a text holds a status word, of one of the
// meanings when some are given.
func hasStatusWord(s string, of ...Meaning) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if m := words[w]; m != "" && (len(of) == 0 || slices.Contains(of, m)) {
			return true
		}
	}
	return false
}
