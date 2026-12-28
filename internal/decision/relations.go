package decision

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/mentions"
)

// Relation is what a record states about another one.
type Relation struct {
	// Kind is replaces, replaced_by, amends or amended_by, seen from the
	// record that states it.
	Kind string `json:"kind"`
	// Partial is set where the text limits it to a part, or goes on in a way
	// that may; Text is then the statement as the file writes it.
	Partial bool   `json:"partial,omitempty"`
	Text    string `json:"text,omitempty"`
	// Written is the reference as the text writes it.
	Written string `json:"written,omitempty"`
	// Target is the path of the other record, empty with a Reason. Only
	// RecordNotInForce keeps it: the statement is read and has no effect.
	Target string `json:"target,omitempty"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Row    string `json:"row"`
	Reason Reason `json:"reason,omitempty"`
}

// The relation kinds.
const (
	Replaces   = "replaces"
	ReplacedBy = "replaced_by"
	Amends     = "amends"
	AmendedBy  = "amended_by"
)

var (
	relationWord = regexp.MustCompile(`(?i)supersed|superced|replac|remplac|amend|revert|withdr|abandon|annul`)
	passive      = regexp.MustCompile(`(?i)(partially |partly |in part )?(superseded|superceded|replaced|remplacée?|amended|amendée?)( in part| partially| partly| en partie| partiellement)? (?:by|par)(?:\s|:|$)`)
	active       = regexp.MustCompile(`(?i)(partially |partly )?(supersedes|supercedes|replaces|remplace|amends|amende)( in part| partially| partly| en partie| partiellement)?(?:\s|:|$)`)
	reference    = regexp.MustCompile(`(?i)^[\s:]*(?:` + refForm + `)`)
	between      = regexp.MustCompile(`(?i)^\s*(?:,\s*(?:and\s|&|et\s)|,|;|/|and\s|&|et\s)`)
	numberRef    = regexp.MustCompile(`(?i)^\[?(?:(adr|rfc|kep)[-_ #:]{0,2})?(\d{1,5})\]?$`)
	nameRef      = regexp.MustCompile(`(?i)^\[?(?:(?:adr|rfc|kep):\s*)?(` + nameForm + `+)\]?$`)

	// bareNumbers are further numbers after "ADR-2" that mean records too:
	// "ADR-2, 3 and 4". With anything behind them they may count something.
	bareNumbers = regexp.MustCompile(`(?i)((?:^|[^\p{L}\p{N}])(?:adr|rfc|kep)[-_ #:]{0,2})(\d{1,5})((?:` + numberJoin + `\d{1,3})+)(\s*(?:$|[;:)(]|\.(?:\s|$)))`)
	oneNumber   = regexp.MustCompile(`(?i)(` + numberJoin + `)(\d{1,3})`)

	// ending is what may follow the references of a whole replacement: a date
	// or version and where to read more, then nothing or the end of the
	// statement.
	ending = regexp.MustCompile(`(?i)^\s*(?:[,(]?\s*(?:(?:on|in|since|at|le|du|depuis)\s+)?(?:` + dateForm + `|` + versionForm + `)\s*\)?)?` +
		`(?:\s*[,(]?\s*(?:(?:see|cf\.?|voir)\s+(?:also\s+)?(?:(?:the\s+)?` + issueWord + `\s+)?|` + issueWord + `\s+)(?:` + refForm + `|\d+|https?://\S+)\s*\)?)?` +
		`\s*(?:$|[.;:)]|-\s|–|—)`)
	// belongs starts a text that goes on about the references before it:
	// "ADR-2 and ADR-3 in part", not "ADR-2 and ADR-3 builds on it".
	belongs = regexp.MustCompile(`(?i)^\s*(?:[,(§]|(?:in|on|for|as|because|since|with|by|from|at|only|except|partially|partly|en|pour|sauf)(?:[^\p{L}]|$))`)
	// limits are words that limit a replacement to a part, and before a
	// statement of its own.
	limits = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:part|parts|partly|partial|partially|only|section|sections|except|remains?|still|partie|parties|partiellement|seulement|uniquement|sauf)(?:[^\p{L}]|$)|^\W*(?:for|pour)\s|§`)
	// rests are more of them behind a statement, not in a link's text: "REST"
	// and "stays" are ordinary words of a title.
	rests = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:(?:the|its|le) (?-i:[Rr]este?)|stands?|stays?|otherwise|apart from|other than)(?:[^\p{L}]|$)`)
	joint = regexp.MustCompile(`(?i)(?:,\s*)?(?:(?:and|but|et|mais|&)\s*(?:is\s|now\s|est\s)*)?$`)

	// conditional are words that make a statement depend on something or deny
	// it; clauseEnd ends the clause they count for.
	conditional = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:if|unless|until|when|once|pending|not|never|si|quand|dès|jusqu|as soon as|after|future|assuming|provided|should)(?:[^\p{L}]|$)|(?:^|[(,])\s*(?:(?:still|currently|only)\s+(?:a\s+)?)?(?:proposed|draft|planned)(?:[^\p{L}]|$)`)
	// notYet starts a text behind clauseEnd that makes the statement depend on
	// something. A new sentence with "if" or "when" explains it.
	notYet         = regexp.MustCompile(`(?i)^(?:` + notYetForm + `|if|unless|when|si|quand|dès|proposed|draft|planned|as soon as|after|assuming|provided)(?:[^\p{L}]|$)`)
	notYetSentence = regexp.MustCompile(`(?i)^(?:` + notYetForm + `)(?:[^\p{L}]|$)`)
	// struck is a text that was struck out.
	struck    = regexp.MustCompile(`~~[^~]+~~`)
	clauseEnd = regexp.MustCompile(`[.;:)]|\s-\s|–|—`)

	sentenceEnd = regexp.MustCompile(`[.;](?:\s|$)`)
	thisRecord  = regexp.MustCompile(`(?:this|cette|cet|ce)\s+(?:adr|rfc|kep|record|decision|proposal|document|décision|proposition)`)
	// itAlone is a sentence about "it".
	itAlone = regexp.MustCompile(`(?:^|[\s*_(])(?:it|il|elle)\s`)
	written = regexp.MustCompile(dateForm + `|` + versionForm)
)

const (
	numberJoin = `\s*(?:,\s*(?:and|et)\s|,|/|and\s|&|et\s)\s*`
	issueWord  = `(?:pr|pull request|issue|discussion)`
	notYetForm = `until|once|pending|not yet|not (?:in force|in effect|accepted|approved|active)`
)

// before are the words that may stand before a relation phrase in its
// sentence, beside status words, dates and "this record". With any other the
// statement may be about something else, or not hold ("until", "should be").
var before = map[string]bool{
	"and": true, "but": true, "now": true, "then": true, "is": true, "was": true, "has": true, "been": true, "it": true,
	"originally": true, "previously": true, "later": true, "on": true,
	"update": true, "updated": true, "edit": true, "note": true,
	"et": true, "mais": true, "est": true, "a": true, "été": true, "elle": true, "il": true, "maintenant": true, "puis": true, "le": true,
}

// fields are the item labels and YAML keys that name another record.
var fields = map[string]string{
	"supersedes": Replaces, "replaces": Replaces, "remplace": Replaces,
	"superseded by": ReplacedBy, "superseded-by": ReplacedBy, "superseded_by": ReplacedBy, "supersededby": ReplacedBy,
	"replaced by": ReplacedBy, "replaced-by": ReplacedBy, "replaced_by": ReplacedBy, "remplacé par": ReplacedBy, "remplacée par": ReplacedBy,
	"amends": Amends, "amended by": AmendedBy, "amended-by": AmendedBy,
}

// lookup finds the records of a repository by name; names finds the rest.
type lookup struct {
	records  map[string]*document
	copies   map[string]string   // translated copy to its record
	byNumber map[string][]string // record folder + "\x00" + number
	byName   map[string][]string // record folder + "\x00" + file name, with and without extension
	stems    map[string][]string // file name without extension
	names    *mentions.Names
}

func newLookup(in Input, docs []*document, out []LeftOut) *lookup {
	x := &lookup{records: map[string]*document{}, copies: map[string]string{}, byNumber: map[string][]string{}, byName: map[string][]string{}, stems: map[string][]string{}}
	files := make([]string, len(in.Files))
	for i := range in.Files {
		files[i] = in.Files[i].Record.Path
	}
	for _, l := range out {
		if l.Of != "" {
			x.copies[l.Path] = l.Of
		}
	}
	for _, d := range docs {
		x.records[d.path] = d
		base := path.Base(d.path)
		stem := strings.TrimSuffix(base, path.Ext(base))
		for _, name := range []string{base, stem} {
			x.byName[d.folder+"\x00"+name] = append(x.byName[d.folder+"\x00"+name], d.path)
		}
		x.stems[stem] = append(x.stems[stem], d.path)
		if n, err := strconv.Atoi(d.number); err == nil {
			key := d.folder + "\x00" + strconv.Itoa(n)
			x.byNumber[key] = append(x.byNumber[key], d.path)
		}
	}
	x.names = mentions.New(mentions.Input{Files: files, Skipped: in.Skipped, Routes: in.Routes, Services: in.Services, Records: x})
	return x
}

// RecordAt, IsRecord, RecordNamed and Near implement mentions.Records.
func (x *lookup) RecordAt(from, target string) string {
	p, _ := x.recordAt(from, target)
	return p
}

// IsRecord implements mentions.Records.
func (x *lookup) IsRecord(p string) bool { return x.records[p] != nil }

// RecordNamed implements mentions.Records.
func (x *lookup) RecordNamed(name string) string {
	if number, day := nameParts(name); (number != "" || day != "") && len(x.stems[name]) == 1 {
		return x.stems[name][0]
	}
	return ""
}

// Near implements mentions.Records.
func (x *lookup) Near(from string) string { return path.Dir(x.records[from].folder) }

// mentions reads the rows DR-N1 to DR-N7 from the text of a record.
func (x *lookup) mentions(d *document, late func() bool) ([]Mention, bool) {
	lines := make([]string, len(d.lines))
	for i, l := range d.lines {
		lines[i] = l.text
	}
	return x.names.Find(d.path, lines, late)
}

// relations reads the rows DR-R1 to DR-R8.
func (x *lookup) relations(d *document) []Relation {
	var out []Relation
	add := func(list []Relation) {
		for _, r := range list {
			if !slices.ContainsFunc(out, func(o Relation) bool {
				return o.Kind == r.Kind && o.Target == r.Target && (r.Target != "" || o.Written == r.Written)
			}) {
				out = append(out, r)
			}
		}
	}
	// The status, with the further lines of its section.
	switch d.status.Row {
	case "DR-S1":
		add(x.inText(d, true, "", d.front["status"].text, d.path, d.status.Line))
	case "DR-S6":
		add(x.inText(d, true, "", d.kep["status"].text, d.status.File, d.status.Line))
	case "DR-S5":
		alone := true
		for _, it := range d.section {
			if it.box != ' ' {
				add(x.inText(d, alone, it.lead, it.value, d.path, it.line))
			}
			alone = alone && statusOnly(strings.ToLower(it.value))
		}
	case "DR-S2", "DR-S3", "DR-S4":
		for _, it := range d.items {
			if it.line == d.status.Line {
				add(x.inText(d, true, "", it.value, d.path, it.line))
			}
		}
	}
	for _, it := range d.items {
		if kind := fields[strings.ToLower(it.label)]; kind != "" && !nothing(it.value) && !unfilled(it.value) {
			add(x.targets(d, kind, false, it.value, d.path, it.line, "DR-R2"))
		}
	}
	for _, src := range []struct {
		values map[string]yamlValue
		file   string
	}{{d.front, d.path}, {d.kep, path.Join(path.Dir(d.path), "kep.yaml")}} {
		keys := make([]string, 0, len(src.values))
		for k := range src.values {
			if fields[k] != "" {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			for _, v := range src.values[k].list {
				v = struck.ReplaceAllString(v, "")
				if nothing(v) || unfilled(v) {
					continue
				}
				if r := x.follow(d, fields[k], false, v, nil, src.file, src.values[k].line, "DR-R2"); r.Target != "" || named(v) {
					add([]Relation{r})
				}
			}
		}
	}
	if d.status.notInForce() {
		for i := range out {
			if (out[i].Kind == Replaces || out[i].Kind == Amends) && out[i].Target != "" {
				out[i].Reason = RecordNotInForce
			}
		}
	}
	return out
}

// undecided are words of a status without a meaning that say that the record
// is not decided, or was given up.
var undecided = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:provisional|withdrawn|deferred|declined|abandoned|postponed|cancell?ed|wip|work in progress|planned|pending|awaiting|on hold|(?:in|under) (?:review|discussion)|not|never)(?:[^\p{L}]|$)`)

// notInForce says whether a record is not decided or was rejected. What it
// says about another record then changes nothing about that one (row DR-R8).
func (s Status) notInForce() bool {
	if s.Meaning != "" {
		return s.Meaning == Proposed || s.Meaning == Rejected
	}
	first := func(text string) Meaning {
		if m := firstWord.FindStringSubmatch(strings.ToLower(text)); m != nil {
			return words[m[1]]
		}
		return ""
	}
	// Behind "Accepted." a text may speak of a rejected option.
	text := s.Text
	if m := first(text); m == Accepted || m == Superseded || m == Deprecated {
		if end := sentenceEnd.FindStringIndex(text); end != nil {
			text = text[:end[0]]
		}
	} else if hasStatusWord(text, Proposed, Rejected) {
		return true
	}
	return undecided.MatchString(text) || slices.ContainsFunc(s.More, func(more string) bool {
		m := first(more)
		return m == Proposed || m == Rejected || undecided.MatchString(more)
	})
}

// inText finds the relation phrases of a status text (row DR-R1). lead is the
// text that the value stands under; alone says that the lines before it speak
// of nothing but the status.
func (x *lookup) inText(d *document, alone bool, lead, value, file string, line int) []Relation {
	if len(value) > mentions.Widest {
		return nil // no text a person wrote
	}
	text, found := standing(value)
	var out []Relation
	for _, form := range []*regexp.Regexp{passive, active} {
		for _, m := range form.FindAllStringSubmatchIndex(text, -1) {
			if !clauseStart(alone, lead+" "+text[:m[0]]) {
				continue
			}
			verb := strings.ToLower(text[m[4]:m[5]])
			amend := strings.HasPrefix(verb, "amend")
			kind := Replaces
			switch {
			case form == passive && amend:
				kind = AmendedBy
			case form == passive:
				kind = ReplacedBy
			case amend:
				kind = Amends
			}
			links := found[strings.Count(text[:m[1]], "\x01"):]
			out = append(out, x.list(d, kind, m[2] >= 0 || m[6] >= 0, text[m[1]:], value, links, file, line, "DR-R1")...)
		}
	}
	return out
}

// standing is markLinks without what is struck out.
func standing(value string) (string, []mentions.Link) {
	text, found := markLinks(value)
	if !strings.Contains(text, "~~") {
		return text, found
	}
	var b strings.Builder
	var kept []mentions.Link
	at := 0
	keep := func(part string) {
		b.WriteString(part)
		n := strings.Count(part, "\x01")
		kept, found = append(kept, found[:n]...), found[n:]
	}
	for _, m := range struck.FindAllStringIndex(text, -1) {
		keep(text[at:m[0]])
		b.WriteByte(' ')
		found, at = found[strings.Count(text[m[0]:m[1]], "\x01"):], m[1]
	}
	keep(text[at:])
	return b.String(), kept
}

// clauseStart says whether a phrase after text is a statement about this
// record: its sentence holds nothing before it but status words, dates, words
// such as "now" and "this record", and other such statements joined by "and". "It"
// is this record only when the text before the sentence speaks of nothing
// else; alone says so of the lines above it.
func clauseStart(alone bool, text string) bool {
	text = strings.ToLower(text)
	above := ""
	if ends := sentenceEnd.FindAllStringIndex(text, -1); len(ends) > 0 {
		at := ends[len(ends)-1][1]
		above, text = text[:at], text[at:]
	}
	if itAlone.MatchString(text) && !(alone && statusOnly(above)) {
		return false
	}
	text = thisRecord.ReplaceAllString(text, " ")
	if at := joint.FindStringIndex(text); at[0] < len(text) && strings.TrimSpace(text[at[0]:]) != "," {
		for _, form := range []*regexp.Regexp{passive, active} {
			if m := form.FindStringIndex(text[:at[0]]); m != nil && strings.TrimSpace(referencesEnd(text[m[1]:at[0]])) == "" {
				text = text[:m[0]]
				break
			}
		}
	}
	return statusOnly(text)
}

// statusOnly says whether a text holds nothing but status words, dates and the
// words of before.
func statusOnly(text string) bool {
	text = written.ReplaceAllString(text, " ")
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",.;()-–—→>*_~✅✔☑\ufe0f", r)
	}) {
		w = strings.TrimSuffix(w, ":")
		if w != "" && words[w] == "" && !before[w] {
			return false
		}
	}
	return true
}

func (x *lookup) targets(d *document, kind string, partial bool, value, file string, line int, row string) []Relation {
	text, found := standing(value)
	return x.list(d, kind, partial, text, value, found, file, line, row)
}

// nextReference splits a text into the reference it starts with, "" without
// one, and the rest. The dot that ends a sentence belongs to the rest.
func nextReference(text string) (string, string) {
	m := reference.FindString(text)
	if m == "" {
		return "", text
	}
	rest := text[len(m):]
	if strings.HasSuffix(m, ".") {
		rest = "." + rest
	}
	return strings.TrimRight(strings.TrimLeft(m, " \t:"), "."), rest
}

// referencesEnd is the text after the references it starts with.
func referencesEnd(text string) string {
	ref, rest := nextReference(text)
	for ref != "" {
		text = rest
		sep := between.FindString(rest)
		if sep == "" {
			break
		}
		ref, rest = nextReference(rest[len(sep):])
	}
	return text
}

// whole says whether a replacement holds for all of a record: rest, the text
// after its references, is empty or ends the statement, and says nothing of a
// part.
func whole(rest string) bool {
	next := len(rest)
	for _, form := range []*regexp.Regexp{passive, active} {
		if m := form.FindStringIndex(rest); m != nil && m[0] < next {
			next = m[0]
		}
	}
	if next < len(rest) {
		rest = rest[:next]
		rest = rest[:joint.FindStringIndex(rest)[0]]
	}
	if !ending.MatchString(rest) {
		return false
	}
	// The sentence behind the mark that ends the statement may limit it; the
	// ones after that explain the decision.
	said := strings.TrimLeft(rest, " .;:)-–—")
	if m := sentenceEnd.FindStringIndex(said); m != nil {
		said = said[:m[0]]
	}
	return !limits.MatchString(said) && !rests.MatchString(said)
}

// list follows the references at the start of a text; value is the statement
// they stand in.
func (x *lookup) list(d *document, kind string, partial bool, text, value string, found []mentions.Link, file string, line int, row string) []Relation {
	var out []Relation
	end := referencesEnd(text)
	// "superseded by ADR-2 once that is accepted" states nothing yet.
	clause := end
	if m := clauseEnd.FindStringIndex(end); m != nil {
		clause = end[:m[0]]
	}
	if conditional.MatchString(clause) {
		return nil
	}
	behind := strings.TrimLeft(end[len(clause):], " .;:)-–—")
	if mark := end[len(clause) : len(end)-len(behind)]; notYetSentence.MatchString(behind) || !strings.Contains(mark, ".") && notYet.MatchString(behind) {
		return nil
	}
	replacement := kind == Replaces || kind == ReplacedBy
	partial = partial || replacement && !whole(end)
	last := ""
	for {
		written, rest := nextReference(text)
		if written == "" {
			break
		}
		text = rest
		var l *mentions.Link
		part := partial
		if written == "\x01" && len(found) > 0 {
			l, found = &found[0], found[1:]
			written = l.Text
			// "[section 2 of ADR-7](...)" or a link to a section of it.
			_, section, _ := strings.Cut(l.Target, "#")
			part = part || replacement && (section != "" || limits.MatchString(l.Text))
		}
		r := x.follow(d, kind, part, written, l, file, line, row)
		if part {
			r.Text = statement(value)
		}
		out = append(out, r)
		sep := between.FindString(text)
		if sep == "" {
			break
		}
		text, last = text[len(sep):], strings.TrimSpace(sep)
		if ref, _ := nextReference(text); ref == "" {
			break
		}
	}
	// "ADR-2, ADR-3 is not affected", "ADR-2 and ADR-3 builds on it": in a
	// sentence, the last reference may begin a statement of its own.
	if row == "DR-R1" && len(out) > 1 && !ending.MatchString(end) && (last == "," || last == ";" || !belongs.MatchString(end)) {
		out = out[:len(out)-1]
	}
	if len(out) == 0 && !nothing(strings.Trim(text, " :")) && (row != "DR-R2" || named(text)) {
		out = append(out, Relation{Kind: kind, File: file, Line: line, Row: row, Reason: NoReference})
	}
	return out
}

// noRecord are the ways to fill in a field when there is no other record.
var noRecord = regexp.MustCompile(`(?i)^[\s(]*(?:$|[-–—]+[\s.)]*$|(?:no|nil|na|tbd|nothing|aucune?)[\s.)]*$|(?:none|n/a|not)(?:[^\p{L}]|$))`)

// nothing says whether the value of a relation names no record.
func nothing(s string) bool { return noRecord.MatchString(s) }

// named says whether a value may name a record: it holds a link, a number or a
// file name. A word alone ("ADR-XXXX") is the template's or says nothing.
func named(s string) bool {
	return strings.ContainsAny(s, "\x010123456789") || len(mentions.Links(s)) > 0 || strings.Contains(s, ".md") || strings.Contains(s, ".adoc") || strings.Contains(s, "://")
}

// statement is the text of a relation as it is shown.
func statement(value string) string {
	s := []rune(mentions.Plain(value))
	if len(s) > 300 {
		return string(s[:300]) + "…"
	}
	return string(s)
}

// follow finds the record a reference names: by its link (DR-R3), its file
// name (DR-R4) or a number that one other record of the folder has (DR-R5).
func (x *lookup) follow(d *document, kind string, partial bool, written string, l *mentions.Link, file string, line int, row string) Relation {
	r := Relation{Kind: kind, Partial: partial, Written: written, File: file, Line: line, Row: row}
	if l != nil {
		if mentions.External(l.Target) {
			r.Reason = ReferenceOutside
			return r
		}
		r.Target, r.Reason = x.recordAt(d.path, l.Target)
		if r.Target == "" {
			r.Written = l.Target
		}
	} else if m := numberRef.FindStringSubmatch(written); m != nil {
		n, _ := strconv.Atoi(m[2])
		same := x.byNumber[d.folder+"\x00"+strconv.Itoa(n)]
		if m[1] != "" && !sameSeries(strings.ToLower(m[1]), d.folder, d.path, same) {
			r.Reason = ReferenceSeries
		} else {
			r.Target, r.Reason = one(same)
		}
	} else if strings.Contains(written, "/") {
		if mentions.External(written) {
			r.Reason = ReferenceOutside
			return r
		}
		r.Target, r.Reason = x.recordAt(d.path, written)
	} else if m := nameRef.FindStringSubmatch(written); m != nil {
		r.Target, r.Reason = one(x.byName[d.folder+"\x00"+m[1]])
	} else {
		r.Reason = ReferenceUnread
	}
	if r.Target == d.path {
		r.Target, r.Reason = "", ReferenceItself
	}
	return r
}

func one(found []string) (string, Reason) {
	switch len(found) {
	case 0:
		return "", ReferenceMissing
	case 1:
		return found[0], ""
	}
	return "", ReferenceSeveral
}

// series are the record folders by the kind of record they hold.
var series = map[string]string{
	"adr": "adr", "adrs": "adr", "decisions": "adr", "architecture-decisions": "adr", "architecture_decisions": "adr",
	"architecture-decision-records": "adr", "rfc": "rfc", "rfcs": "rfc", "text": "rfc", "keps": "kep",
}

var prefix = regexp.MustCompile(`^(?i:(adr|rfc|kep|bep|otep)[-_ ]?\d)`)

// sameSeries says whether "RFC-2" can mean a record of this folder: the
// folder holds that kind of record, or the file names say so. A file name says
// more than the folder's.
func sameSeries(kind, folder, from string, found []string) bool {
	own := series[strings.ToLower(path.Base(folder))]
	for _, p := range append([]string{from}, found...) {
		if m := prefix.FindStringSubmatch(path.Base(p)); m != nil {
			own = strings.ToLower(m[1])
		}
	}
	return own == kind
}

// recordAt is the record a link in the file from leads to; a link to a translated copy
// leads to its record.
func (x *lookup) recordAt(from, target string) (string, Reason) {
	for _, p := range mentions.LinkPaths(from, target) {
		for _, full := range []string{p, p + ".md", p + ".adoc", p + ".mdx", path.Join(p, "README.md"), path.Join(p, "decision.md")} {
			if x.records[full] != nil {
				return full, ""
			}
			if of := x.copies[full]; x.records[of] != nil {
				return of, ""
			}
		}
	}
	return "", ReferenceMissing
}
