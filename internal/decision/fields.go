package decision

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/mentions"
)

// readTitle applies the rows DR-T1 to DR-T5; the first that matches wins.
func (d *document) readTitle() Field {
	if v := d.front["title"]; v.text != "" && !unfilled(v.text) {
		return Field{Text: mentions.Plain(v.text), File: d.path, Line: v.line, Row: "DR-T1"}
	}
	for _, it := range d.items {
		switch strings.ToLower(it.label) {
		case "title", "feature name":
			if t := mentions.Plain(it.value); t != "" && !notApplicable(t) && !unfilled(it.value) {
				return Field{Text: t, File: d.path, Line: it.line, Row: "DR-T2"}
			}
		}
	}
	if d.heading >= 0 {
		row := "DR-T3"
		if d.lines[d.heading].level == 2 {
			row = "DR-T4"
		}
		if t := mentions.Plain(d.lines[d.heading].title); t != "" {
			return Field{Text: t, File: d.path, Line: d.heading + 1, Row: row}
		}
	}
	name := path.Base(d.path)
	if d.kep != nil || d.row == "DR-F6" {
		name = path.Base(path.Dir(d.path))
	}
	return Field{Text: name, Row: "DR-T5", Reason: NoTitle}
}

func notApplicable(s string) bool {
	s = strings.ToLower(strings.Trim(s, " ()."))
	return s == "" || s == "-" || s == "n/a" || s == "na" || s == "none" || s == "tbd"
}

// unfilled says whether a value still is the template's text: a choice in
// brackets, a list of the possible values, or the pattern of a date.
func unfilled(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") || onlyTags.MatchString(s) {
		return true
	}
	if strings.HasPrefix(s, "[") && len(mentions.Links(s)) == 0 && strings.HasSuffix(s, "]") {
		return true
	}
	if strings.Contains(s, "YYYY-MM-DD") || strings.Contains(s, "yyyy-mm-dd") {
		return true
	}
	if strings.Count(s, "|") > 1 && !strings.ContainsAny(s, " .") {
		return true
	}
	choices := 0
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '|' || r == '/' }) {
		if words[strings.ToLower(strings.TrimSpace(part))] != "" {
			choices++
		}
	}
	return choices > 1
}

// onlyTags is a choice in angle brackets, or several: "<proposed | accepted>".
var onlyTags = regexp.MustCompile(`^(?:<[^<>]*>[\s|/,]*)+$`)

// unfilledStatus is unfilled for a status, where a bracket alone says nothing:
// "[Accepted]" was filled in.
func unfilledStatus(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") || len(mentions.Links(s)) > 0 {
		return unfilled(s)
	}
	s = strings.Trim(s, "[]")
	return strings.TrimSpace(s) == "" || placeholderWord.MatchString(s) || unfilled(strings.ReplaceAll(strings.ReplaceAll(s, " or ", "/"), ",", "/"))
}

// placeholderWord is a word that only a template's bracket holds.
var placeholderWord = regexp.MustCompile(`(?i)\b(?:status|state|date|name|title|todo|tbd|insert|enter|choose|select|one of|your|e\.g)`)

// readStatus applies the rows DR-S1 to DR-S9. A proposal with a kep.yaml
// states its status there and nowhere else.
func (d *document) readStatus() Status {
	if v, ok := d.kep["status"]; ok {
		return d.statusOf(v.text, path.Join(path.Dir(d.path), "kep.yaml"), v.line, "DR-S6", !v.scalar)
	}
	if d.badYAML && (d.kep != nil || d.frontStatus > 0) {
		return Status{Field: Field{File: d.path, Line: d.frontStatus, Row: "DR-S9", Reason: StatusBadYAML}}
	}
	var stated []Status
	if v, ok := d.front["status"]; ok {
		stated = append(stated, d.statusOf(v.text, d.path, v.line, "DR-S1", !v.scalar))
	}
	for _, r := range []struct {
		kind byte
		row  string
	}{{'i', "DR-S2"}, {'l', "DR-S3"}, {'t', "DR-S4"}} {
		for _, it := range d.items {
			if it.kind == r.kind && statusNames[strings.ToLower(it.label)] {
				stated = append(stated, d.statusOf(it.value, d.path, it.line, r.row, false))
			}
		}
	}
	if len(d.section) > 0 {
		stated = append(stated, d.sectionStatus())
	}
	if len(stated) == 0 {
		s := Status{Field: Field{Row: "DR-S8", Reason: NoStatus}}
		if d.badYAML {
			s.Row, s.Reason = "DR-S9", StatusBadYAML
		}
		return s
	}
	// The first counts. Another one that says something else takes its
	// meaning away (row DR-M5).
	s := stated[0]
	for _, o := range stated[1:] {
		if o.Text == "" || s.Text == "" || o.Meaning == s.Meaning {
			continue
		}
		s.More = append(s.More, o.Text)
		s.Meaning, s.MeaningRow, s.Reason = "", "DR-M5", StatusTwice
	}
	return s
}

// sectionStatus reads the status section: its first line, or of a list of
// boxes the only one that is ticked.
func (d *document) sectionStatus() Status {
	first, boxes, ticked := 0, 0, 0
	for i, it := range d.section {
		if it.box != 0 {
			boxes++
		}
		if it.box == 'x' {
			first = i
			ticked++
		}
	}
	at := d.section[first]
	if boxes > 0 && ticked != 1 {
		return Status{Field: Field{File: d.path, Line: d.section[0].line, Row: "DR-S7", Reason: StatusUnfilled}}
	}
	s := d.statusOf(at.value, d.path, at.line, "DR-S5", false)
	for i, it := range d.section {
		if i == first || boxes > 0 && it.box == ' ' {
			continue
		}
		s.More = append(s.More, mentions.Plain(it.value))
		if s.Meaning != "" && saysMore(it.value) {
			s.Meaning, s.MeaningRow, s.Reason = "", "DR-M3", StatusSaysMore
		}
	}
	return s
}

func (d *document) statusOf(value, file string, line int, row string, other bool) Status {
	s := Status{Field: Field{File: file, Line: line, Row: row}}
	switch {
	case other || unfilledStatus(value):
		s.Row, s.Reason = "DR-S7", StatusUnfilled
		return s
	case mentions.Plain(value) == "":
		s.Row, s.Reason = "DR-S7", StatusEmpty
		return s
	}
	s.Text = mentions.Plain(value)
	if s.Meaning, s.MeaningRow = meaning(value); s.Meaning == "" {
		s.Reason = StatusOwnWords
	}
	return s
}

// words are the status words with one agreed meaning, in English and French.
var words = map[string]Meaning{
	"proposed": Proposed, "draft": Proposed, "accepted": Accepted, "approved": Accepted, "rejected": Rejected,
	"deprecated": Deprecated, "superseded": Superseded, "superceded": Superseded,
	"proposé": Proposed, "proposée": Proposed, "brouillon": Proposed, "accepté": Accepted, "acceptée": Accepted,
	"approuvé": Accepted, "approuvée": Accepted, "validé": Accepted, "validée": Accepted,
	"rejeté": Rejected, "rejetée": Rejected, "refusé": Rejected, "refusée": Rejected,
	"déprécié": Deprecated, "dépréciée": Deprecated, "obsolète": Deprecated,
	"remplacé": Superseded, "remplacée": Superseded,
}

const (
	dateForm    = `(?:\d{4}-\d{2}-\d{2}|\d{1,2}[./]\d{1,2}[./]\d{4})`
	versionForm = `v?\d+(?:\.\d+)+`
	// refForm is a reference to another record or an issue; \x01 stands for a
	// link.
	nameForm = `[\p{L}\p{M}\p{N}_.\-]`
	refForm  = `(?:\x01|\[?(?:adr|rfc|kep)[-_ #:]{0,2}` + nameForm + `*\d` + nameForm + `*\]?|#\d+|` + nameForm + `+\.(?:md|adoc)|0\d{2,4}(?:-` + nameForm + `+)?)`
	// plainForm may follow a status word directly: a date, a version, an issue
	// or, as \x02, a link that leads outside the repository. A bare reference
	// to another record leaves open which of the two the word is about.
	plainForm  = `(?:(?:on|in|since|at|le|du|released in)\s+)?(?:` + dateForm + `|` + versionForm + `)|#\d+|\x02`
	reviewForm = `(?:delegated|lazy|team|peer)\s+review`
	// bracketReview is a finished review in brackets. The words before it are
	// named one by one: "pending", "no" or "after" would turn it round. The
	// name of a topic needs its date, as such a review may be still to come.
	reviewer      = `(?:developer|maintainer|owner|architect|architecture|engineering|technical|tech|lead|team|peer|committee|board|community|delegated|lazy|independent)`
	reviewTopic   = `(?:security|design|code|privacy|legal)`
	reviewDate    = `\s*,?\s*(?:on\s+)?` + dateForm
	bracketReview = `(?:` + reviewer + `\s+){1,3}review(?:` + reviewDate + `)?|(?:(?:` + reviewer + `|` + reviewTopic + `)\s+){1,3}review` + reviewDate
	partForm      = bracketReview + `|(?:(?:on|in|since|at|le|du|released in|by|par)\s+)?(?:` + dateForm + `|` + refForm + `|\x02|` + versionForm + `)`
)

// tail is what may follow a status word without changing what it says: a
// date, a version, an issue or a finished review, and in brackets also a
// reference; for a replaced or deprecated record the reference to its
// successor.
var tail = regexp.MustCompile(`^(?:\s+(?:by|par)\s+(?:` + refForm + `|\x02)(?:\s*(?:,\s*and|,\s*et|,|and|&|et)\s*` + refForm + `)*)?` +
	`(?:\s*[-–—,:]?\s*(?:` + plainForm + `|` + reviewForm + `)|\s*\(\s*(?:` + partForm + `)(?:\s*[,;]\s*(?:` + partForm + `))*\s*\))?\s*\.?$`)

// firstWord skips spaces, emphasis and a check mark. A cross, a box or any
// other sign before the word may change it.
var firstWord = regexp.MustCompile(`^[\s*_✅✔☑\x{fe0f}]*(\p{L}+)`)

// meaning reads the rows DR-M1, DR-M2 and DR-M4. Any text the closed form of
// tail does not cover ("accepted, with one part replaced") has no meaning of
// its own: the status is shown as written.
func meaning(value string) (Meaning, string) {
	text, found := markLinks(value)
	text = strings.ToLower(strings.TrimSpace(text))
	for _, l := range found {
		sign := "\x03"
		if mentions.External(l.Target) {
			sign = "\x02"
		}
		text = strings.Replace(text, "\x01", sign, 1)
	}
	text = strings.ReplaceAll(text, "\x03", "\x01")
	m := firstWord.FindStringSubmatchIndex(text)
	if m == nil {
		return "", "DR-M4"
	}
	word := words[text[m[2]:m[3]]]
	rest := text[m[3]:]
	switch {
	case word == "":
		return "", "DR-M4"
	case strings.Trim(rest, " .") == "":
		return word, "DR-M1"
	case tail.MatchString(rest) && !(word == Superseded && bareIssue.MatchString(rest)):
		return word, "DR-M2"
	}
	return "", "DR-M4"
}

// bareIssue is an issue or address directly after the word: "superseded #12"
// does not say which replaces which.
var bareIssue = regexp.MustCompile(`^\s*[-–—,:]?\s*[#\x02]`)

// endWords are the words of a further line that may end or limit what the
// first line states.
var endWords = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:no longer|not|never|cannot|\p{L}+n['’]t|obsolete|until|unless|expire[sd]?|expiring|on hold|paused|pending|postponed|deferred|suspended|retired|cancell?ed|withdrawn|void|invalid|inactive|outdated|discontinued|ended|stopped|removed|dropped|only|if|pas|plus|jusqu\p{L}*|rolled back|revoked|rescinded|reopened|under (?:review|discussion)|nicht mehr|abgelöst|ersetzt|aufgehoben|veraltet|suspendue?|caduque?|caduc|abrogée?|seulement|sauf|si)(?:[^\p{L}]|$)`)

// saysMore says whether a further line of a status section may change the
// first: it holds a status word, one that ends or limits a decision, or says
// that another record takes part. A line that only says what this record
// replaces or amends changes nothing about it.
func saysMore(s string) bool {
	text, found := markLinks(s)
	if m := active.FindStringIndex(text); m != nil && strings.Trim(text[:m[0]], " *_") == "" {
		if rest := referencesEnd(text[m[1]:]); rest != text[m[1]:] && strings.Trim(rest, " .") == "" {
			return false
		}
	}
	return hasStatusWord(text) || relationWord.MatchString(text) || endWords.MatchString(text) || !alongside.MatchString(text) &&
		(recordName.MatchString(text) || slices.ContainsFunc(found, func(l mentions.Link) bool { return !mentions.External(l.Target) && !strings.HasPrefix(l.Target, "#") }))
}

// alongside starts a line that names another record without a word about what
// becomes of this one. In any other line, also of a language no row reads, the
// other record may end it.
var alongside = regexp.MustCompile(`(?i)^[\s*_(]*(?:(?:also )?see|related|relates|extended|complemented|implemented|builds on|based on|depends on|extends|refines|follows|complements|implements|discussed|described|details|voir|cf)(?:[^\p{L}]|$)`)

// markLinks replaces each link by \x01.
func markLinks(s string) (string, []mentions.Link) {
	found := mentions.Links(s)
	var b strings.Builder
	at := 0
	for _, l := range found {
		b.WriteString(s[at:l.Start])
		b.WriteByte(1)
		at = l.End
	}
	b.WriteString(s[at:])
	text := strings.NewReplacer("**", "", "__", "", "`", "").Replace(b.String())
	// "ADR-2, 3 and 4" names three records.
	return bareNumbers.ReplaceAllStringFunc(text, func(s string) string {
		m := bareNumbers.FindStringSubmatch(s)
		series := strings.TrimLeftFunc(m[1], func(r rune) bool { return !unicode.IsLetter(r) })
		return m[1] + m[2] + oneNumber.ReplaceAllString(m[3], "${1}"+series+"${2}") + m[4]
	}), found
}

// readDate applies the rows DR-D1 to DR-D7.
func (d *document) readDate() Date {
	if v := d.kep["creation-date"]; v.text != "" && !unfilled(v.text) {
		return dateOf(v.text, "creation-date", path.Join(path.Dir(d.path), "kep.yaml"), v.line, "DR-D4")
	}
	for _, k := range []string{"date", "creation-date"} {
		if v := d.front[k]; v.text != "" && !unfilled(v.text) {
			return dateOf(v.text, k, d.path, v.line, "DR-D1")
		}
	}
	for _, r := range []struct {
		kind byte
		row  string
	}{{'i', "DR-D2"}, {'l', "DR-D3"}} {
		for _, it := range d.items {
			label := strings.ToLower(it.label)
			if it.kind == r.kind && (label == "date" || r.kind == 'i' && label == "start date") && mentions.Plain(it.value) != "" && !notApplicable(it.value) && !unfilled(it.value) {
				return dateOf(mentions.Plain(it.value), it.label, d.path, it.line, r.row)
			}
		}
	}
	if d.day != "" {
		return Date{Field: Field{Text: d.day, File: d.path, Row: "DR-D5", Reason: DateFromName}, Day: d.day}
	}
	return Date{Field: Field{Row: "DR-D7", Reason: NoDate}}
}

func dateOf(text, label, file string, line int, row string) Date {
	out := Date{Field: Field{Text: text, Label: label, File: file, Line: line, Row: row}}
	if validDay(text) {
		out.Day = text
	} else {
		out.Reason = DateOtherForm
	}
	return out
}
