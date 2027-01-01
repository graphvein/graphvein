package secretplaces

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file decides what a view of a file must not show (ADR 0122, rows HM-1
// to HM-5). It reads the file by the rows a place is found with, so the text
// of a recorded place is always hidden, and by wider ones: values over several
// lines, in lists, in comments and in sentences, and the same text elsewhere
// in the file. Nothing here makes a place.

// Range is a part of a file that is hidden: byte offsets, End exclusive. It
// says where a text stands and nothing else about it.
type Range struct{ Start, End int }

type span struct{ start, end int }

// HideVersion names the rules Ranges reads a file by. Kept ranges of another
// version are not used.
const HideVersion = "hm-4"

const (
	// readLine is how much of a line is read for what secretclass hides; the
	// rest of such a line is hidden from readLine on when nothing else has
	// read it (longLine).
	readLine = 8 << 10
	longLine = 64 << 10
)

// Text is a file as Ranges measures it: LF line ends, no byte order mark.
func Text(data []byte) string {
	text := string(data)
	if strings.IndexByte(text, '\r') >= 0 {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	}
	return strings.TrimPrefix(text, "\uFEFF")
}

// Ranges are the parts of a file (Text) that no answer may show, in order and
// apart from each other: what the rows HM-1 to HM-6 find, and what
// secretclass.HideLines hides line by line.
func Ranges(file, text string) []Range { return new(finder).ranges(file, text) }

// finder finds the ranges of one file after the other, and keeps what helps
// with the next.
type finder struct {
	worker worker
	clean  secretclass.CleanLines
}

func (f *finder) ranges(file, text string) []Range {
	if f.worker.names == nil {
		f.worker.names = map[string]bool{}
	}
	spans := orWhole(text, func() []span { return find(file, text, &f.worker) })
	lines := strings.Split(text, "\n")
	cut := lines
	for i, l := range lines {
		if len(l) > readLine {
			if &cut[0] == &lines[0] {
				cut = append([]string(nil), lines...)
			}
			n := readLine
			for n > 0 && l[n]&0xC0 == 0x80 {
				n--
			}
			cut[i] = l[:n]
		}
	}
	offset := 0
	for i, shown := range f.clean.HideLines(file, cut) {
		if shown != cut[i] {
			for _, s := range starred(cut[i], shown, offset) {
				if !lineNone.MatchString(text[s.start:s.end]) {
					spans = append(spans, s)
				}
			}
		}
		if len(lines[i]) > longLine {
			spans = append(spans, span{offset + len(cut[i]), offset + len(lines[i])})
		}
		offset += len(lines[i]) + 1
	}
	h := hidden{source: text, spans: spans}
	var out []Range
	for _, s := range h.merged() {
		// A range ends at its line, and no white space at its ends is hidden.
		for start := s.start; start < s.end; {
			end := s.end
			if k := strings.IndexByte(text[start:end], '\n'); k >= 0 {
				end = start + k
			}
			part := text[start:end]
			from := start + len(part) - len(strings.TrimLeft(part, " \t"))
			to := start + len(strings.TrimRight(part, " \t\r"))
			if from < to {
				out = append(out, Range{from, to})
			}
			start = end + 1
		}
	}
	return out
}

// lineNone is what the masking of a single line takes for a value and is none:
// << parameters.token >>, workspace:*, #/components/x, inherit.
var lineNone = regexp.MustCompile(`^["']?(?:<<\s*[\w.-]+\s*>>|(?:workspace|catalog|npm|portal|patch|link):[^"'\s]*|#/[\w/.-]+|inherit)["',]*$`)

// starred are the parts of line that shown has "*" for. Both have the same
// length in UTF-16 units.
func starred(line, shown string, offset int) (out []span) {
	k := 0
	open := -1
	for i, c := range line {
		hidden := k < len(shown) && shown[k] == '*' && c != '*'
		n := utf16.RuneLen(c)
		if hidden {
			k += n
		} else {
			k += utf8.RuneLen(c)
		}
		if hidden && open < 0 {
			open = i
		} else if !hidden && open >= 0 && c != '*' {
			out, open = append(out, span{offset + open, offset + i}), -1
		}
	}
	if open >= 0 {
		out = append(out, span{offset + open, offset + len(line)})
	}
	return out
}

// Masked is text with "*" for every byte of its ranges. Every offset stays.
func Masked(text string, ranges []Range) string {
	if len(ranges) == 0 {
		return text
	}
	out := []byte(text)
	for _, r := range ranges {
		for i := r.Start; i < r.End && i < len(out); i++ {
			if out[i] != '\n' {
				out[i] = '*'
			}
		}
	}
	return string(out)
}

// View is a file as it may be shown: "*" for every character of its ranges,
// column for column in UTF-16 units.
type View struct {
	text   string
	ranges []Range
	starts []int
}

// NewView is the view of a file (Text) with its ranges.
func NewView(text string, ranges []Range) *View {
	v := &View{text: text, ranges: ranges, starts: []int{0}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			v.starts = append(v.starts, i+1)
		}
	}
	return v
}

// HideLines returns lines from to to (from 1, inclusive) of a file as they may
// be shown. lines is the whole file.
func HideLines(file string, lines []string, from, to int) []string {
	text := strings.Join(lines, "\n")
	return NewView(text, Ranges(file, text)).Lines(from, to)
}

// Lines returns lines from to to (from 1, inclusive).
func (v *View) Lines(from, to int) []string {
	out := []string{}
	for i := max(1, from); i <= to && i <= len(v.starts); i++ {
		out = append(out, v.Line(i, 0))
	}
	return out
}

// Line is one line (from 1), cut at a character's start when it has more than
// most bytes; most 0 cuts nothing.
func (v *View) Line(i, most int) string {
	start, end := v.starts[i-1], len(v.text)
	if i < len(v.starts) {
		end = v.starts[i] - 1
	}
	if most > 0 && end-start > most {
		end = start + most
		for end > start && v.text[end]&0xC0 == 0x80 {
			end--
		}
	}
	k := sort.Search(len(v.ranges), func(k int) bool { return v.ranges[k].End > start })
	if k == len(v.ranges) || v.ranges[k].Start >= end {
		return v.text[start:end]
	}
	var b strings.Builder
	at := start
	for ; k < len(v.ranges) && v.ranges[k].Start < end; k++ {
		from, to := max(at, v.ranges[k].Start), min(end, v.ranges[k].End)
		b.WriteString(v.text[at:from])
		for _, c := range v.text[from:to] {
			b.WriteString("**"[:max(1, utf16.RuneLen(c))])
		}
		at = to
	}
	b.WriteString(v.text[at:end])
	return b.String()
}

// Hides reports a hidden range in lines from to to.
func (v *View) Hides(from, to int) bool {
	if len(v.ranges) == 0 || from > len(v.starts) {
		return false
	}
	start, end := v.starts[max(1, from)-1], len(v.text)
	if to < len(v.starts) {
		end = v.starts[to]
	}
	k := sort.Search(len(v.ranges), func(k int) bool { return v.ranges[k].End > start })
	return k < len(v.ranges) && v.ranges[k].Start < end
}

// hidden collects the ranges of a source that must not be shown. Its methods
// do nothing without one, as while places are read.
type hidden struct {
	source string
	spans  []span
	// values are the hidden texts, which are looked for in the whole file.
	values map[string]bool
	// literals are the literals and comments of a program, in order: only there
	// a hidden text is looked for.
	literals []span
	// prose is set for a file of no known form, such as Markdown.
	prose bool
	// graph is 0 before schema looked, 1 for no and 2 for yes.
	graph int
}

// orWhole is what find finds, or the whole source when it fails (HM-6): what could
// not be read may hold anything.
func orWhole(source string, find func() []span) (out []span) {
	defer func() {
		// The text of a panic could quote the source, so it is dropped.
		if recover() != nil {
			out = []span{{0, len(source)}}
		}
	}()
	return find()
}

// find are the ranges of a file that must not be shown, in order and without
// overlap.
func find(file, source string, w *worker) []span {
	if noFacts.MatchString(file) && !strings.Contains(source, "PRIVATE KEY") || !mayHide(source) && !loginFile.MatchString(file) {
		return nil
	}
	h := &hidden{source: source, values: map[string]bool{}}
	r := &reader{file: file, source: source, kind: kindOf(file), worker: w, hides: h}
	r.privateKeys()
	r.serviceTokens()
	r.shell = environmentFile(file) || shellFile.MatchString(file)
	switch {
	case noFacts.MatchString(file) || len(source) > maxSize:
	case r.kind == kindYAML:
		r.yaml()
		h.settings(r)
		h.withoutTemplates(r)
	case r.kind == kindLines:
		r.lines()
		h.settings(r)
	case r.kind == kindCode:
		r.code()
		h.hereText()
	case !wordsFile.MatchString(file):
		h.prose = true
		h.loose(0, len(source))
		h.commands()
		h.hereText()
		h.elements()
	}
	h.logins(file)
	h.anywhere(r)
	h.again(r.kind == kindCode)
	return h.merged()
}

// otherSigns are texts of which every hidden text without a secret name stands
// beside one: an address, a token of a service, a user with a password.
var otherSigns = []string{"@", "curl", "base64", "mysql", "mariadb", "masterauth", "asicAuth", "asic_auth", "asicauth", "Sequelize", "login(", "logIn(", "signIn(", "authenticate(", "createConnection", "createPool", "getConnection", "PDO", "docker login", "redis-cli", "mongo", "IDENTIFIED", "identified", "earer ", "asic ", "nsert ", "NSERT ", "--from-literal", "SecureString", " login", "earer(", "psk", "sqlcmd", "ldap", "smbclient", "net user", "http -a", "--auth", "basic-auth", "Credential"}

// mayHide reports a text in which something can be hidden. Most files have no
// sign of it, and the text search asks for many.
func mayHide(source string) bool {
	if secretclass.NameSign(source) || servicesIn(source) != 0 {
		return true
	}
	for _, s := range otherSigns {
		if strings.Contains(source, s) {
			return true
		}
	}
	return false
}

func (h *hidden) merged() []span {
	sort.Slice(h.spans, func(i, j int) bool { return h.spans[i].start < h.spans[j].start })
	out := h.spans[:0]
	for _, s := range h.spans {
		if n := len(out); n > 0 && s.start <= out[n-1].end {
			out[n-1].end = max(out[n-1].end, s.end)
			continue
		}
		out = append(out, s)
	}
	return out
}

// add hides a range as it is.
func (h *hidden) add(start, end int) {
	if h != nil && start < end {
		h.spans = append(h.spans, span{start, end})
	}
}

// value hides a range that holds one value, wherever its text stands.
func (h *hidden) value(start, end int) {
	if h == nil || start >= end {
		return
	}
	h.add(start, end)
	h.values[strings.Trim(h.source[start:end], " \t\r\n\"'`,;")] = true
}

// line is the range of a line (from 1) of the source.
func (r *reader) lineRange(line int) (start, end int) {
	r.line(0)
	if line < 1 || line > len(r.lineStarts) {
		return 0, 0
	}
	start, end = r.lineStarts[line-1], len(r.source)
	if line < len(r.lineStarts) {
		end = r.lineStarts[line] - 1
	}
	return start, end
}

// valueSign is what stands between a name and its value.
var valueSign = regexp.MustCompile(`^["'\]]?\s*(?:[:=]>?|\s)\s*`)

// text hides a value on a line that gives it to name. A value that is written
// in another way there, with escapes or over several lines, hides the rest of
// the line behind the name, and the whole line without one.
func (h *hidden) text(r *reader, line int, name, value string) {
	if h == nil || value == "" {
		return
	}
	h.values[value] = true
	start, end := r.lineRange(line)
	text := h.source[start:end]
	from := 0
	if name != "" {
		if k := strings.Index(text, name); k >= 0 {
			from = k + len(name)
		}
	}
	if k := strings.Index(text[from:], value); k >= 0 {
		h.add(start+from+k, start+from+k+len(value))
		return
	}
	from += len(valueSign.FindString(text[from:]))
	h.add(start+from, end)
}

// password hides the password of an address on a line, and the whole line when
// it is written in another way there.
func (h *hidden) password(r *reader, line int, password string) {
	if h == nil {
		return
	}
	h.values[password] = true
	start, end := r.lineRange(line)
	if !h.inAddress(start, end, password) {
		h.add(start, end)
	}
}

// inAddress hides a password where an address or a connection string holds it.
func (h *hidden) inAddress(start, end int, password string) (found bool) {
	text := h.source[start:end]
	for at := 0; ; {
		k := strings.Index(text[at:], password)
		if k < 0 {
			return found
		}
		k += at
		at = k + len(password)
		if before := strings.TrimRight(text[:k], " '"); strings.HasSuffix(before, "=") && (at == len(text) || !wordByte(text[at]) && !strings.HasPrefix(text[at:], "://")) || strings.HasSuffix(before, ":") && strings.HasPrefix(text[at:], "@") {
			h.add(start+k, start+at)
			found = true
		}
	}
}

// Which names and values are hidden.

var (
	// passName ends in the word for a password without a sign before it:
	// requirepass, mailpass.
	passName = regexp.MustCompile(`(?i)(?:pass|passwd|pwd)$`)
	// redisName are the passwords of a Redis configuration.
	redisName = regexp.MustCompile(`(?i)^(?:pw|requirepass|masterauth|(?:wpa_?)?psk|_?preshared_?key|wpa_passphrase|_auth)$`)
	// filler is the part of a text that stands for something else.
	filler = regexp.MustCompile(`\$?\{\{[^}]*\}\}|\$\{[^}]*\}|\$\([^)]*\)|\$(?:[A-Z_][A-Z0-9_]*|[A-Za-z_]+)\b|<[^<>]*>|%\(?[A-Za-z_]*\)?[a-z]\b|\*+|\.{3}|…`)
	// mixed holds a letter beside a digit or a sign people put into passwords.
	mixedText = regexp.MustCompile(`[A-Za-z\x{80}-\x{10FFFF}].*[0-9!@#$%^&*?+~]|[0-9!@#$%^&*?+~].*[A-Za-z\x{80}-\x{10FFFF}]`)
	// sentence is a text for people about a password.
	sentence = regexp.MustCompile(`(?i)^(?-i:[A-Z][a-z]+) .*|\b(?:must|required|your|you|invalid|enter|should|cannot|can't|is|are|at least|characters?|please|not|the|for|of|to)\b`)
	// statement is a text for another program.
	statement = regexp.MustCompile(`(?i)\b(?:select|insert|update|delete|mutation|query|fragment|function|return|create)\b|[{}<>]`)
)

var (
	// member is a variable with its member: $this->password, $env:API_KEY. A
	// variable alone is filler, and $ummer2024 is neither.
	member = regexp.MustCompile(`^\$[A-Za-z_]\w*(?:(?:\.|->|::?)[A-Za-z_]\w*)+(?:\(.*)?$`)
	// typeText is a type a file declares: ApiKey?, Token[].
	typeText = regexp.MustCompile(`^[A-Z][A-Za-z]*(?:\?|\[\])$`)
	// noneText is a decimal number, a word a program or a
	// style sheet fills in (url=%s, var(--x)), a member of a configuration (.plaid.secret), a role, the version or the
	// place another part of the project has (workspace:*, #/components/x), a placeholder ([PASSWORD],
	// your-token, sk-...), or says how something is written (Base64-encoded).
	noneText = regexp.MustCompile(`^(?:\+*[A-Za-z_$][\w$.]*(?:\[[\w.]+\]?)+|\+\+[\w.]+|[a-z]+:(?:read|write|admin|delete|\*)|[\w-]+>>|[0-9]+/[0-9]+|[\w.]+<\w+>|projects/[\w./-]+|\.[A-Za-z_]\w*(?:\.\w+)+|roles/[\w.]+|(?i:\[?redacted\]?)|[\w./-]+\.json;?|<<[^<>]*(?:>>)?|(?:workspace|catalog|npm|portal|patch|link):.*|#/.*|[0-9]+(?:\.[0-9]+)?(?:e-?[0-9]+)|[0-9]+\.[0-9]+|\w*=?%[a-z]|\$\(.*|var\(.*|\[[A-Z][A-Z_ -]*\]?|(?i:your)[-_][A-Za-z_-]*|[A-Za-z0-9_:-]{0,10}\.\.\.|(?i:[a-z0-9]+[- ]?(?:encoded|generated|signed|encrypted|based)))$`)
	// labelText names a field: SMTP Password.
	labelText = regexp.MustCompile(`^(?:[A-Z]\w*\s+){1,3}(?:Password|Passphrase|Token|Secret|Key)$`)
	// typeWord is the type of a field, dateText a date, fileText the name of a
	// file, emptyWord says that there is none.
	typeWord  = regexp.MustCompile(`^(?:Boolean|Float|Int|ID|string|integer|number|boolean|bool|object|array|varchar|str|int|SecretStr|String|undefined)\??$`)
	dateText  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:[T ][0-9:.]+(?:Z|[+-][0-9:]+)?)?$`)
	fileText  = regexp.MustCompile(`^[\w@./-]*[\w-]\.(?:[cm]?[jt]sx?|py|go|rs|java|kt|rb|php|cs|md|mdx|json|ya?ml|toml|sh|css|html?|txt|xml|sql|mp3|png|jpe?g|svg|pdf|csv|lock|vue|svelte)$`)
	emptyWord = regexp.MustCompile(`(?i)^(?:none|keiner?|aucune?|ningun[oa]|nenhum|empty|unset|n/?a|optional|default|not set)$`)
	// schemeText is the scheme before a credential.
	schemeText = regexp.MustCompile(`(?i)^(?:bearer|basic|token|apikey)\s+`)
	// parameter is the name of a parameter of SQL or an annotation: @password,
	// :password, $1.
	parameter = regexp.MustCompile(`^(?:@[A-Za-z_][A-Za-z_.]*|:[A-Za-z_]+|\$[0-9]+|\?)(?:[(,;)].*)?$`)
)

// nameAnswers keeps what hidesName said: a name stands in many files.
var (
	nameAnswers sync.Map
	nameCount   atomic.Int64
)

func hidesName(name string) bool {
	if answer, ok := nameAnswers.Load(name); ok {
		return answer.(bool)
	}
	answer := namesSecret(name)
	if len(name) <= 80 {
		if nameCount.Add(1) > 1<<16 {
			nameAnswers.Clear()
			nameCount.Store(0)
		}
		nameAnswers.Store(strings.Clone(name), answer)
	}
	return answer
}

func namesSecret(name string) bool {
	name = strings.ReplaceAll(strings.TrimSpace(name), " ", "_")
	if k := strings.LastIndexByte(name, '.'); k >= 0 {
		// jwt.secret.key: the last part says only that it is the value.
		if last := strings.ToLower(name[k+1:]); (last == "key" || last == "value") && k > 0 {
			name = name[strings.LastIndexByte(name[:k], '.')+1:k] + "_key"
			if last == "value" {
				name = strings.TrimSuffix(name, "_key")
			}
		} else {
			name = name[k+1:]
		}
	}
	if name == "" || len(name) > 80 {
		return false
	}
	return secretSetting(name) || redisName.MatchString(name) || passName.MatchString(name) && !verbs.MatchString(name)
}

// passwordName is a name whose value can be any word.
func passwordName(name string) bool {
	return passName.MatchString(name) || passwordEnd.MatchString(name) || redisName.MatchString(name)
}

// hidesValue reports a value a view hides when a secret name is given it: all
// but what stands for a value or says something about one.
func hidesValue(name, value string) bool {
	value = schemeText.ReplaceAllString(strings.TrimSpace(value), "")
	if value == "" || noneText.MatchString(value) || labelText.MatchString(value) || strings.HasPrefix(value, "***") || typeWord.MatchString(value) || fileText.MatchString(value) || strings.Trim(value, "()") != value && emptyWord.MatchString(strings.Trim(value, "()")) || parameter.MatchString(value) || settingShape.MatchString(value) && !strings.ContainsAny(value, "0123456789") || strings.IndexByte("[{*&", value[0]) >= 0 && strings.ContainsAny(value, " \t]}") || noValue.MatchString(value) || settingWord.MatchString(value) || reference.MatchString(value) && value[0] != '$' || member.MatchString(value) || pathText.MatchString(value) || duration.MatchString(value) || strings.Contains(value, "://") {
		return false
	}
	if rest := filler.ReplaceAllString(value, ""); rest != value && len(strings.Trim(rest, " \t\"'`;,:/@-_()[]{}|")) < 4 {
		return false
	}
	password := passwordName(name)
	if !password && (typeText.MatchString(value) || value[0] == '@' && identifier.MatchString(strings.ReplaceAll(value[1:], "/", "_")) || plainWord.MatchString(value) || stateWord.MatchString(value) || dateText.MatchString(value) || emailText.MatchString(value)) {
		return false
	}
	if number.MatchString(value) {
		return len(value) > 6 && !countName.MatchString(name) || password && len(value) >= 3
	}
	if keptWord.MatchString(value) || limitText.MatchString(value) {
		return password && !keptWord.MatchString(value)
	}
	ordinary := value
	if ascii := strings.Map(func(c rune) rune {
		if c >= 0x80 {
			return -1
		}
		return c
	}, value); ascii != value {
		if !strings.ContainsAny(value, "0123456789") {
			return false // a word of another language
		}
		ordinary = ascii
	}
	return password || !secretclass.OrdinaryText(ordinary)
}

// pair hides the value of a name of a settings file (HM-2).
func (h *hidden) pair(r *reader, name, value string, line int) {
	if h != nil && hidesName(name) && hidesValue(name, value) {
		h.text(r, line, name, strings.TrimSpace(value))
	}
}

// The same text elsewhere (HM-5).

// commonValue are words that are a password in one line and an ordinary name
// in the next: they are hidden where they are given only.
var commonValue = regexp.MustCompile(`(?i)^(?:postgres(?:ql)?|mysql|mariadb|mongo(?:db)?|redis|rabbitmq|clickhouse|keycloak|supabase|grafana|elastic(?:search)?|database|localhost|username|administrator|development|production|staging|password|passwords|passphrase|credentials?|changeme|undefined|required|optional|disabled|application|string|default|example)$`)

// shape is where a hidden text stands around its longest word.
type shape struct{ before, length int }

// again hides the values of the file where they stand once more, as whole
// words: in a program only in literals and comments. The file is gone through
// once, word by word, whatever the number of values.
func (h *hidden) again(program bool) {
	shapes := map[string][]shape{}
	for v := range h.values {
		if len(v) < 6 || strings.Contains(v, "\n") || number.MatchString(v) && len(v) < 8 || commonValue.MatchString(v) || lettersOnly(v) && (len(v) < 8 || secretclass.Wordlike(v)) || emailText.MatchString(v) || dateText.MatchString(v) ||
			secretclass.OrdinaryText(v) && !strings.ContainsAny(v, "0123456789") || len(v) < 12 && !holdsSign(v) || !hidesValue("password", v) {
			delete(h.values, v)
			continue
		}
		at, end := longestWord(v)
		if at == end {
			continue
		}
		s, known := shape{at, len(v)}, false
		for _, x := range shapes[v[at:end]] {
			known = known || x == s
		}
		if !known {
			shapes[v[at:end]] = append(shapes[v[at:end]], s)
		}
	}
	if len(shapes) == 0 {
		return
	}
	where := []span{{0, len(h.source)}}
	if program {
		where = h.literals
	}
	// open are the values that stand under a name that is no secret too: there
	// they are ordinary texts of the file.
	open := map[string]bool{}
	type found struct {
		span
		value string
	}
	var places []found
	defer func() {
		for _, p := range places {
			if !open[p.value] {
				h.add(p.start, p.end)
			}
		}
	}()
	given := h.merged()
	h.spans = given
	for _, w := range where {
		for i := w.start; i < w.end; {
			if !wordByte(h.source[i]) {
				i++
				continue
			}
			end := i + 1
			for end < w.end && wordByte(h.source[end]) {
				end++
			}
			for _, s := range shapes[h.source[i:end]] {
				from := i - s.before
				to := from + s.length
				if from < w.start || to > w.end || !h.values[h.source[from:to]] ||
					from > 0 && wordByte(h.source[from-1]) && wordByte(h.source[from]) || to < len(h.source) && wordByte(h.source[to]) && wordByte(h.source[to-1]) {
					continue
				}
				if !program && nameEnd.MatchString(h.source[to:min(len(h.source), to+3)]) && identifier.MatchString(h.source[from:to]) {
					continue // the same word as a name: shop1: ...
				}
				k := sort.Search(len(given), func(k int) bool { return given[k].end > from })
				if k < len(given) && given[k].start <= from && to <= given[k].end {
					continue // hidden where it is given
				}
				value := h.source[from:to]
				if m := givenTo.FindStringSubmatch(h.source[max(0, from-80):from]); m != nil && (!program || from == w.start) && !hidesName(m[1]) && !entryValues[strings.ToLower(m[1])] {
					open[value] = true
				}
				places = append(places, found{span{from, to}, value})
			}
			i = end
		}
	}
}

// givenTo is a name that is given what follows.
var givenTo = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_.-]*)[\"']?\\s*(?:=|:|:=|=>)\\s*[\"'`]?$")

// holdsSign reports a digit or a sign other than those between words.
func holdsSign(v string) bool {
	return strings.IndexFunc(v, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c == ' ')
	}) >= 0
}

// lettersOnly reports a text of letters, dashes and underscores.
func lettersOnly(v string) bool {
	for i := 0; i < len(v); i++ {
		if c := v[i] | 0x20; (c < 'a' || c > 'z') && v[i] != '-' && v[i] != '_' {
			return false
		}
	}
	return true
}

// nameEnd is what stands behind a name that is given a value.
var nameEnd = regexp.MustCompile(`^["']?(?:=|: |:\n)`)

// longestWord is the range of the first of the longest words of a text.
func longestWord(v string) (at, end int) {
	for i := 0; i < len(v); {
		if !wordByte(v[i]) {
			i++
			continue
		}
		k := i + 1
		for k < len(v) && wordByte(v[k]) {
			k++
		}
		if k-i > end-at {
			at, end = i, k
		}
		i = k
	}
	return at, end
}

// Comments, sentences and texts with a name and a value in them (HM-4).

var (
	looseName = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_.-]*)[\"'`*_]{0,3}(?:\\s*(?::=|=>|=)\\s*|:(?:</[a-z]+>)?\\s*|\\s+:\\s+|\\s+(?:is|was)(?:\\s*:)?\\s+)(?:[*_]{1,3}\\s+)?(?:(?i:bearer|basic|token)\\s+)?[\"'`*_]{0,3}([^\\s\"'`]+)")
	// flagValue is an option with its value: --password text, -Dpassword=text.
	flagValue = regexp.MustCompile("(?:^|[\\s\"'`\\[(,])-{1,2}([A-Za-z][A-Za-z0-9_.-]*)(?:[\"']\\s*,\\s*[\"']|=[\"']?|\\s+[\"']?)([^\\s\"'`,\\])]+)")
	// shortFlag is the password MySQL's and sshpass' commands take without a
	// space.
	shortFlag = regexp.MustCompile("\\b(?:mysql[a-z]*|mariadb[a-z-]*|sshpass)\\b[^\\n|;]*?[\\s\"',\\[]-p[\"']?([^\\s\"',;|]+)")
)

// expression is a member of an object, as a program reads one.
var expression = regexp.MustCompile(`^(?:[A-Za-z_$][A-Za-z_$]*\??\.)+[A-Za-z_$][\w$]*!?(?:\(.*)?$`)

// shortened follows the start of a value that is left out.
var shortened = regexp.MustCompile(`^[-_:]?(?:\.{3}|…)`)

// loose hides values in a text for people. There a name stands beside many
// words, so a word alone counts only at the end of its line.
func (h *hidden) loose(start, end int) {
	for start < end {
		stop := end
		if k := strings.IndexByte(h.source[start:end], '\n'); k >= 0 {
			stop = start + k
		}
		h.looseLine(start, stop)
		start = stop + 1
	}
}

var (
	// graphType is a type of GraphQL that says more than its name: ID!, [Key!]!.
	graphType = regexp.MustCompile(`^(?:\[+[A-Z][A-Za-z_]*!?(?:\]!?)+|[A-Z][A-Za-z_]*!)[,):}]*$`)
	// graphSchema opens a type, a query or a part of one.
	graphSchema = regexp.MustCompile(`(?m)(?:^|["'` + "`" + `])\s*(?:extend\s+)?(?:type|input|interface|query|mutation|subscription|fragment)\s+\w[^{}=;]*\{`)
)

// schema reports a file that holds a schema or a query of GraphQL.
func (h *hidden) schema() bool {
	if h.graph == 0 {
		h.graph = 1
		if graphSchema.MatchString(h.source) {
			h.graph = 2
		}
	}
	return h.graph == 2
}

// settingStart is a line that begins with a name as settings write one: token,
// - api_key.
var settingStart = regexp.MustCompile("^\\s*(?:-\\s+)?[`\"']?[a-z][a-z0-9_.-]*$")

// quotedAt reports a word between two equal quotes: `text`.
func quotedAt(line string, from, to int) bool {
	return from > 0 && to < len(line) && strings.IndexByte("`\"'", line[from-1]) >= 0 && line[from-1] == line[to]
}

func (h *hidden) looseLine(start, end int) {
	line := h.source[start:end]
	if len(line) > maxLine {
		return
	}
	for at := 0; at < len(line); {
		m := looseName.FindStringSubmatchIndex(line[at:])
		if m == nil {
			return
		}
		name, from, to := line[at+m[2]:at+m[3]], at+m[4], at+m[5]
		// What stands behind the sign can be a name itself.
		at += m[3]
		if strings.HasSuffix(line[:at-len(name)], "${") {
			for from < to && strings.IndexByte("-?+=", line[from]) >= 0 {
				from++ // ${NAME:-text}
			}
		}
		value := strings.TrimRight(line[from:to], ".,;:)]}*/")
		if k := strings.IndexByte(value, '&'); k >= 0 && at > len(name) && strings.IndexByte("?&;", line[at-len(name)-1]) >= 0 {
			value = value[:k] // a parameter of an address
		}
		if strings.Contains(value, "${") {
			for _, d := range otherDefault.FindAllStringSubmatchIndex(line[from:to], -1) {
				if text := strings.TrimLeft(line[from+d[4]:from+d[5]], "-?+="); hidesName(name) && hidesValue(name, text) {
					h.value(start+from+d[5]-len(text), start+from+d[5])
				}
			}
			continue
		}
		if graphType.MatchString(line[from:to]) && (at > len(name) && line[at-len(name)-1] == '$' || h.schema()) {
			continue // $password: String!
		}
		if value == "" || !hidesName(name) || !hidesValue(name, value) || strings.HasPrefix(value, "{") || strings.HasPrefix(value, "(") {
			continue
		}
		if countName.MatchString(name) && value[0] >= '0' && value[0] <= '9' {
			continue // total_tokens: 10839
		}
		if len(value) <= 10 && shortened.MatchString(line[from+len(value):]) {
			continue // sk-...
		}
		if expression.MatchString(value) {
			continue // process.env.NAME
		}
		if identifier.MatchString(value) && secretclass.NamesSecret(value) && !strings.ContainsAny(value, "0123456789") && !madeUp.MatchString(value) {
			continue // the name of a secret
		}
		rest := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[from+len(value):]), ".,;:)]}*/\"'`-"))
		password := passwordName(name)
		// A word alone is one behind "=" or ": ", not in pass:reset or in "the
		// password is wrong".
		between := line[at:from]
		spaced := strings.Contains(between, "=") || strings.Contains(between, ": ")
		if mixedText.MatchString(value) && !strings.ContainsAny(value, "()<>") || between[strings.IndexAny(between+"=", "=:"):] == "=" && settingShape.MatchString(name) && !stateWord.MatchString(value) || rest == "" && password && spaced && !stateWord.MatchString(value) || secretclass.RandomText(value) ||
			!stateWord.MatchString(value) && !plainWord.MatchString(value) && len(value) >= 6 &&
				(password && quotedAt(line, from, from+len(value)) || h.prose && rest == "" && strings.Contains(between, ": ") && settingStart.MatchString(line[:at])) {
			h.value(start+from, start+from+len(value))
		}
	}
}

var (
	// shortSpaced is the password of a command that takes it behind -p or -a and
	// a space.
	shortSpaced = regexp.MustCompile(`\b(?:sshpass|docker\s+login|podman\s+login|mongo[a-z]*)\b[^\n|;]*?\s-p\s+["']?([^\s"',;|]+)|\bredis-cli\b[^\n|;]*?\s-a\s+["']?([^\s"',;|]+)`)
	// piped is a text a command reads as its password.
	piped = regexp.MustCompile(`\b(?:echo|printf)\s+(?:-n\s+)?["']?([^\s"'|]+)["']?\s*\|[^\n]*(?:--password-stdin|\bsudo\s+-S|\bchpasswd|--stdin)`)
	// identified is the password of a user in MySQL's SQL.
	identified = regexp.MustCompile(`(?i)\bIDENTIFIED\s+(?:WITH\s+\S+\s+)?(?:BY|AS)\s+(?:PASSWORD\s+)?'([^'\n]+)'`)
	// loginFile holds logins in a form of its own.
	loginFile  = regexp.MustCompile(`(?:^|/)[._]?(?:netrc|pgpass(?:\.conf)?|htpasswd)$`)
	netrcLogin = regexp.MustCompile(`\bpassword\s+(\S+)`)
	lastField  = regexp.MustCompile(`(?m)^[^#\n]*:([^:\n]+)$`)
)

// texts hides what the first group that matches holds.
func (h *hidden) texts(start, end int, forms ...*regexp.Regexp) {
	for _, form := range forms {
		for _, m := range form.FindAllStringSubmatchIndex(h.source[start:end], -1) {
			for k := 2; k+1 < len(m); k += 2 {
				if m[k] >= 0 && hidesValue("password", h.source[start+m[k]:start+m[k+1]]) {
					h.value(start+m[k], start+m[k+1])
				}
			}
		}
	}
}

// logins hides the passwords of files that hold logins only.
func (h *hidden) logins(file string) {
	switch {
	case !loginFile.MatchString(file):
	case strings.HasSuffix(file, "netrc"):
		h.texts(0, len(h.source), netrcLogin)
	default:
		for _, m := range lastField.FindAllStringSubmatchIndex(h.source, -1) {
			h.value(m[2], m[3])
		}
	}
}

// joiningWord follows an option in a sentence: "--password is required".
var joiningWord = regexp.MustCompile(`^(?:is|are|and|or|to|for|the|must|with|from|in|on|a|an|if|as|of|not|can|was|flag|option|requires?|required|cannot|may|should|needs?|has|have|instead|when|then|before|after)$`)

// commands hides the values of options in the whole file.
func (h *hidden) commands() {
	for _, m := range flagValue.FindAllStringSubmatchIndex(h.source, -1) {
		name, value := h.source[m[2]:m[3]], h.source[m[4]:m[5]]
		if !strings.HasPrefix(value, "-") && hidesName(name) && hidesValue(name, value) && !joiningWord.MatchString(value) {
			h.value(m[4], m[5])
		}
	}
	h.texts(0, len(h.source), shortFlag, shortSpaced, piped, identified)
}

var (
	// heredoc opens a text of several lines that ends with its own word.
	heredoc = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.-]*)["']?\s*(?:=>|[:=])\s*(?:["']?\$\(\s*cat\s+)?(?:<<<|<<[-~]?)\s*["']?([A-Za-z_][A-Za-z0-9_]*)["']?([^\n]*)\n`)
	// element is an XML element, and attributes one that names a setting.
	element    = regexp.MustCompile(`<([A-Za-z_][A-Za-z0-9_.:-]*)(?:\s[^<>]*)?>([^<>]+)</`)
	attributes = regexp.MustCompile(`(?i)\b(?:key|name|id)\s*=\s*["']([^"'\n]+)["'][^<>]*?\bvalue\s*=\s*["']([^"'\n]+)["']`)
)

// hereText hides the texts of several lines a secret name is given.
func (h *hidden) hereText() {
	if !strings.Contains(h.source, "<<") {
		return
	}
	// ends are the lines that are one word, by that word: where a text can end.
	var ends map[string][]int
	for from := 0; from < len(h.source); {
		m := heredoc.FindStringSubmatchIndex(h.source[from:])
		if m == nil {
			return
		}
		for i := range m {
			m[i] += from
		}
		from = m[1]
		if !hidesName(h.source[m[2]:m[3]]) || strings.Contains(h.source[m[5]:m[7]], ">>") {
			continue
		}
		if ends == nil {
			ends = wordLines(h.source)
		}
		// Without its closing word it is no such text: << parameters.token >>.
		list := ends[h.source[m[4]:m[5]]]
		k := sort.SearchInts(list, m[1])
		if k == len(list) {
			continue
		}
		for at := m[1]; at < list[k]; {
			end := at + strings.IndexByte(h.source[at:], '\n')
			h.value(at, end)
			at = end + 1
		}
		from = list[k]
	}
}

// wordLines are the starts of the lines that hold one word, by the word.
func wordLines(source string) map[string][]int {
	out := map[string][]int{}
	for at := 0; at < len(source); {
		end := at + strings.IndexByte(source[at:], '\n')
		if end < at {
			end = len(source)
		}
		if w := strings.TrimRight(strings.TrimSpace(source[at:end]), ";,)"); w != "" && identifier.MatchString(w) {
			out[w] = append(out[w], at)
		}
		at = end + 1
	}
	return out
}

func (h *hidden) elements() {
	for _, form := range []*regexp.Regexp{element, attributes} {
		for _, m := range form.FindAllStringSubmatchIndex(h.source, -1) {
			name := h.source[m[2]:m[3]]
			if hidesName(name[strings.LastIndexByte(name, ':')+1:]) && hidesValue(name, h.source[m[4]:m[5]]) {
				h.value(m[4], m[5])
			}
		}
	}
}

// Settings files (HM-2).

var (
	// settingLine is a line that gives a name a value.
	settingLine = regexp.MustCompile(`^(\s*(?:- )*\s*(?:(?:export|set|local|readonly)\s+)?["']?)([A-Za-z_][A-Za-z0-9_.-]*)["']?\s*(?:[:?+]?=|:(?:\s|$))[ \t]*(.*)$`)
	// spacePair is the form of a properties file with a space.
	spacePair = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_.-]*)[ \t]+(\S.*)$`)
	// commentLine is a line that is a comment as a whole.
	commentLine = regexp.MustCompile(`^\s*(?:#|;|//|!)+\s*(.*)$`)
	// memberLine is a line that names a value of its own, with any key.
	memberLine = regexp.MustCompile(`^["']?[A-Za-z0-9_.$/-]+["']?\s*:(?:\s|$)`)
	// directive is a name, a value and nothing between them, at the end of a
	// line: proxy_set_header X-Api-Key text;
	directive  = regexp.MustCompile(`(?:^|\s)([A-Za-z][A-Za-z0-9_-]*)[ \t]+("[^"\n]*"|'[^'\n]*'|[^\s;"']+)(?:[ \t]+always)?;?\s*$`)
	blockValue = regexp.MustCompile(`^(?:[&!]\S+\s+)*[|>][-+0-9]*\s*(?:#.*)?$`)
	itemText   = regexp.MustCompile(`"[^"\n]*"|'[^'\n]*'|[^\s,\[\]{}"']+`)
)

// addressPath is the path of an address.
var addressPath = regexp.MustCompile(`://[^\s/"'?#]+(/[^\s"'?#]*)`)

// shortTokens hides the tokens in the paths of addresses, such as that of a
// webhook, which are too short to be told from a name anywhere else.
func (h *hidden) shortTokens() {
	for _, m := range addressPath.FindAllStringSubmatchIndex(h.source, -1) {
		at := m[2]
		for _, part := range strings.Split(h.source[m[2]:m[3]], "/") {
			if secretclass.ShortToken(part) {
				h.value(at, at+len(part))
			}
			at += len(part) + 1
		}
	}
}

// settings reads the lines of a settings file once more: values that go on
// below their line, lists of values, and comments.
func (h *hidden) settings(r *reader) {
	h.commands()
	h.hereText()
	h.shortTokens()
	lower := strings.ToLower(r.file)
	properties := strings.HasSuffix(lower, ".properties")
	joined := strings.Contains(lower, "dockerfile") || strings.Contains(lower, "containerfile") || shellFile.MatchString(r.file)
	r.line(0)
	lines := len(r.lineStarts)
	for i := 1; i <= lines; i++ {
		start, end := r.lineRange(i)
		line := h.source[start:end]
		if len(line) > maxLine {
			continue
		}
		h.looseLine(start, end)
		if m := commentLine.FindStringSubmatchIndex(line); m != nil {
			// A value taken out of use is one still.
			if p := settingLine.FindStringSubmatchIndex(line[m[2]:]); p != nil {
				h.outOfUse(start+m[2], line[m[2]:], p)
			}
			continue
		}
		m := settingLine.FindStringSubmatchIndex(line)
		if m == nil {
			if p := spacePair.FindStringSubmatchIndex(line); properties && p != nil && hidesName(line[p[2]:p[3]]) {
				h.value(start+p[4], start+p[5])
			} else if p := directive.FindStringSubmatchIndex(line); p != nil && r.kind == kindLines && !joined && hidesName(line[p[2]:p[3]]) {
				if v := strings.Trim(line[p[4]:p[5]], `"'`); hidesValue(line[p[2]:p[3]], v) {
					h.value(start+p[4], start+p[5])
				}
			}
			continue
		}
		if !hidesName(line[m[4]:m[5]]) {
			continue
		}
		name, value, at := line[m[4]:m[5]], strings.TrimRight(line[m[6]:m[7]], " \t\r"), start+m[6]
		indent := m[4]
		switch {
		case r.kind == kindYAML && blockValue.MatchString(value):
			i = h.below(r, i, indent, func(from, to int, _ string) bool { h.value(from, to); return true })
		case value == "" && r.kind == kindYAML:
			// A mapping below names its own values.
			h.below(r, i, indent-1, func(from, to int, text string) bool {
				text = strings.TrimSpace(text)
				item := strings.HasPrefix(text, "- ")
				if own := strings.TrimPrefix(text, "- "); memberLine.MatchString(own) || text == "-" || strings.HasPrefix(text, "#") {
					return !memberLine.MatchString(own)
				}
				if item {
					from += strings.Index(h.source[from:to], "- ") + 2
				} else if from == at {
					return true
				}
				if v := strings.Trim(strings.TrimSpace(h.source[from:to]), `"'`); hidesValue(name, v) && !(item && strings.EqualFold(name, "secrets") && !mixedText.MatchString(v)) {
					h.value(from, to)
				}
				return true
			})
		case strings.HasPrefix(value, `"""`) || strings.HasPrefix(value, "'''"):
			if k := strings.Index(h.source[at+3:], value[:3]); k >= 0 {
				h.value(at+3, at+3+k)
			} else {
				h.value(at+3, end)
			}
		case value != "" && (value[0] == '"' || value[0] == '\'') && closing(value) < 0:
			if k := closing(h.source[at:min(len(h.source), at+maxKey)]); k >= 0 && r.kind == kindLines && runningText(h.source[at+1:at+k]) {
				break // the text of a program in a script
			} else if k >= 0 {
				h.value(at+1, at+k)
			} else {
				h.value(at+1, end)
			}
		case strings.HasPrefix(value, "["):
			stop := strings.IndexByte(h.source[at:], ']')
			if stop < 0 {
				stop = len(value)
			}
			for _, l := range itemText.FindAllStringIndex(h.source[at:at+stop], -1) {
				if hidesValue(name, strings.Trim(h.source[at+l[0]:at+l[1]], `"'`)) {
					h.value(at+l[0], at+l[1])
				}
			}
		case strings.HasSuffix(value, `\`) && !joined:
			for ; i < lines && strings.HasSuffix(strings.TrimRight(line, " \t\r"), `\`); i++ {
				h.value(start+m[6], end)
				start, end = r.lineRange(i + 1)
				line, m[6] = h.source[start:end], 0
			}
			h.value(start, end)
		case r.kind == kindLines && value != "":
			// One value on its line: quoted, a word of a script, or the rest.
			from, to := 0, len(value)
			if value[0] == '"' || value[0] == '\'' {
				from, to = 1, closing(value)
			} else if k := strings.IndexAny(value, " \t;"); k >= 0 && joined {
				to = k
			} else if k := strings.Index(value, " #"); k >= 0 {
				to = k
			}
			if v := value[from:to]; hidesValue(name, v) && !(from == 0 && strings.ContainsAny(v, "()[")) || value[0] == '\'' && strings.HasPrefix(v, "$") && !strings.Contains(v, "{") && mixedText.MatchString(v[1:]+"a") {
				h.value(at+from, at+to)
			}
		}
	}
}

// outOfUse hides the value of a commented line. A sentence behind a colon is
// no value.
func (h *hidden) outOfUse(start int, line string, m []int) {
	name, value := line[m[4]:m[5]], strings.TrimSpace(line[m[6]:m[7]])
	if m[0] == 0 && m[2] == 0 && hidesName(name) && hidesValue(name, value) && (!strings.Contains(value, " ") || mixedText.MatchString(value)) {
		h.value(start+m[6], start+m[7])
	}
}

// below calls do for each line under line that is indented by more than
// indent, until do says no, and returns the last line it looked at.
func (h *hidden) below(r *reader, line, indent int, do func(from, to int, text string) bool) int {
	for i := line + 1; i <= len(r.lineStarts); i++ {
		start, end := r.lineRange(i)
		text := h.source[start:end]
		trimmed := strings.TrimLeft(text, " \t")
		if strings.TrimSpace(text) == "" {
			continue
		}
		if own := len(text) - len(trimmed); own < indent+1 && !(own == indent+1) {
			return i - 1
		}
		if !do(start+len(text)-len(trimmed), end, text) {
			return i - 1
		}
	}
	return len(r.lineStarts)
}

// closing is the offset of the quote that ends the text a quote starts, -1
// without one.
func closing(text string) int {
	for i := 1; i < len(text); i++ {
		switch {
		case text[i] == '\\' && text[0] == '"':
			i++
		case text[i] == text[0]:
			return i
		}
	}
	return -1
}

// YAML as its parser reads it (HM-2).

var (
	manyNames = regexp.MustCompile(`(?i)(?:passwords|secrets|tokens|keys|credentials)$`)
	// ownFlag is an option whose value is the next entry of a list.
	ownFlag = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9_.-]*$`)
)

func (w *yamlWalker) hide(n *yaml.Node) { w.hideUnder(n, "") }

// hideUnder hides the values of n, which stands under a key.
func (w *yamlWalker) hideUnder(n *yaml.Node, under string) {
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			w.hide(c)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if i > 0 && c.Kind == yaml.ScalarNode && ownFlag.MatchString(n.Content[i-1].Value) && !strings.HasPrefix(c.Value, "-") {
				w.hideScalar(strings.TrimLeft(n.Content[i-1].Value, "-"), c)
			}
			w.hide(c)
		}
	case yaml.MappingNode:
		var kind, name, value string
		var given *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			switch strings.ToLower(k.Value) {
			case "kind":
				kind = v.Value
			case "name", "key":
				name = v.Value
			case "value", "default":
				value, given = v.Value, v
			}
		}
		if given != nil && value != "" {
			w.hideScalar(name, given)
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if v.Kind == yaml.AliasNode && v.Alias != nil {
				v = v.Alias
			}
			w.hideScalar(k.Value, v)
			if own := strings.ToLower(k.Value); (own == "key" || own == "value") && hidesName(under+"."+own) && !strings.EqualFold(under, "secrets") && (mixedText.MatchString(v.Value) || secretclass.RandomText(v.Value)) {
				w.hideScalar(under+"."+own, v) // secret: {key: text}
			}
			if v.Kind != yaml.MappingNode && v.Kind != yaml.SequenceNode {
				continue
			}
			secret := kind == "Secret" && (k.Value == "data" || k.Value == "stringData")
			if secret || manyNames.MatchString(k.Value) && hidesName(k.Value) {
				w.hideMembers(k.Value, v, secret)
			}
			if n.Content[i+1].Kind != yaml.AliasNode {
				w.hideUnder(v, k.Value)
			}
		}
	}
}

// hideMembers hides the texts directly in a list or map of secrets, and the
// keys that are tokens themselves. all says that every one is a secret, as in a
// Secret of Kubernetes.
func (w *yamlWalker) hideMembers(name string, n *yaml.Node, all bool) {
	step := 1
	if n.Kind == yaml.MappingNode {
		step = 2
		for i := 1; i < len(n.Content) && !all; i += 2 {
			if len(strings.Fields(n.Content[i].Value)) >= 4 {
				return // it describes something: docs: Get all keys of a project
			}
		}
	}
	for i := 0; i+step <= len(n.Content); i += step {
		v := n.Content[i+step-1]
		if step == 2 && secretclass.RandomText(n.Content[i].Value) {
			w.node(n.Content[i])
		}
		switch {
		case v.Kind != yaml.ScalarNode:
		case all && strings.Trim(filler.ReplaceAllString(v.Value, ""), " \t\"'-_/.:") != "":
			w.node(v)
		case all:
			start, end := w.r.lineRange(v.Line)
			w.r.hides.inTemplate(start, end) // other: {{ "text" | b64enc }}
		case strings.EqualFold(name, "secrets") && !mixedText.MatchString(v.Value):
		default:
			w.hideScalar(name, v)
		}
	}
}

func (w *yamlWalker) hideScalar(name string, v *yaml.Node) {
	if v.Kind == yaml.ScalarNode && v.Tag != "!!null" && hidesName(name) && hidesValue(name, v.Value) {
		w.node(v)
	}
}

// node hides a scalar where it is written, over all its lines.
func (w *yamlWalker) node(v *yaml.Node) {
	h, r := w.r.hides, w.r
	start, end := r.lineRange(v.Line)
	if start == end {
		return
	}
	at := start
	for n, line := 1, h.source[start:end]; n < v.Column && at < end; n++ {
		at += len(string([]rune(line[at-start:])[:1]))
	}
	switch {
	case v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		own := -1
		h.below(r, v.Line, -1, func(from, to int, text string) bool {
			indent := len(text) - len(strings.TrimLeft(text, " "))
			if own < 0 {
				own = indent
			}
			if indent < own {
				return false
			}
			h.value(from, to)
			return true
		})
	case v.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0:
		k := strings.IndexAny(h.source[at:], `"'`)
		if k < 0 {
			h.add(at, end)
			return
		}
		if stop := closing(h.source[at+k:]); stop > 0 {
			h.value(at+k+1, at+k+stop)
		} else {
			h.add(at, end)
		}
	default:
		// The words of a plain text stand in their order, with the line breaks
		// between them that the value does not have.
		for _, word := range strings.Fields(v.Value) {
			k := strings.Index(h.source[at:], word)
			if k < 0 || k > maxKey {
				h.add(at, end)
				return
			}
			h.add(at+k, at+k+len(word))
			at += k + len(word)
		}
		h.values[v.Value] = true
	}
}

// Programs (HM-3).

// literal hides the literal at i, or only part of it where part stands in it.
func (h *hidden) literal(c *codeReader, i int, part string) {
	if h == nil {
		return
	}
	start, end := c.contents(i)
	if part != "" {
		h.values[part] = true
		if !h.inAddress(start, end, part) {
			h.add(start, end)
		}
		return
	}
	if text := h.source[start:end]; wholeHeader.MatchString(text) {
		// The scheme stays: Bearer ***.
		start += len(text) - len(strings.TrimLeft(text, " \t\n"))
		start += len(schemeText.FindString(h.source[start:end]))
	}
	h.value(start, end)
}

// contents is the range of a literal's text between its quotes.
func (c *codeReader) contents(i int) (start, end int) {
	at := int(c.at(i).pos)
	rest := c.source[at:]
	for _, quote := range []string{`"""`, "'''"} {
		if strings.HasPrefix(rest, quote) && languageOf(c.file).triple {
			if k := strings.Index(rest[3:], quote); k >= 0 {
				return at + 3, at + 3 + k
			}
			return at + 3, len(c.source)
		}
	}
	if rest[0] == '`' {
		stop, _ := template(c.source, at)
		return at + 1, max(at+1, stop-1)
	}
	if stop := quoteEnd(c.source, at); stop > 0 {
		return at + 1, stop - 1
	}
	return at + 1, at + 1
}

// tokenEnd is the offset behind a token.
func (c *codeReader) tokenEnd(i int) int {
	t := c.at(i)
	if t.kind != literal {
		return int(t.pos) + len(t.text)
	}
	_, end := c.contents(i)
	if strings.HasPrefix(c.source[t.pos:], `"""`) || strings.HasPrefix(c.source[t.pos:], "'''") {
		if languageOf(c.file).triple {
			return min(len(c.source), end+3)
		}
	}
	return min(len(c.source), end+1)
}

// hide reads a program for what must not be shown.
func (c *codeReader) hide(l language) {
	h := c.hides
	end := 0
	for i := 0; i <= len(c.ts); i++ {
		// What the reader left out between two tokens is a comment.
		next := len(c.source)
		if i < len(c.ts) {
			next = int(c.ts[i].pos)
		}
		if gap := strings.TrimSpace(c.source[min(end, next):next]); l.slash && strings.HasPrefix(gap, "/") || l.hash && strings.HasPrefix(gap, "#") || l.markup && strings.HasPrefix(gap, "<") {
			h.literals = append(h.literals, span{end, next})
			h.loose(end, next)
		}
		if i == len(c.ts) {
			break
		}
		end = c.tokenEnd(i)
		t := c.name(i)
		c.hideArgument(i)
		if t.kind == literal {
			from, to := c.contents(i)
			h.literals = append(h.literals, span{from, to})
			c.hideInside(i)
			c.hideEntry(i)
			c.hideNext(i)
		}
		if t.kind == sign || t.hole || !c.is(i+1, "=", ":", ":=", "=>", "]", "?", "!") && !c.is(i+2, "=") && c.signBehind(i) == 0 || !hidesName(t.text) || verbs.MatchString(t.text) {
			continue
		}
		if k, ok := c.assigned(i, t); ok {
			c.hideGiven(k+1, t.text)
		} else if k := c.signBehind(i); k > 0 {
			c.hideGiven(k+1, t.text)
		}
	}
	if l.markup {
		h.elements()
	}
	for start := 0; start < len(c.source); {
		stop := start + strings.IndexByte(c.source[start:], '\n')
		if stop < start {
			stop = len(c.source)
		}
		if line := c.source[start:stop]; len(line) <= maxLine && guards(line) && guardCall.MatchString(line) {
			for _, m := range secretclass.CallCredentials(line) {
				if v := line[m[0]:m[1]]; hidesValue("token", v) && !strings.ContainsAny(v, " \t/<>[]()") && !typeName.MatchString(v) && (!lettersOnly(v) || firstArgument.MatchString(line[:m[0]]) || basicCall.MatchString(line)) {
					h.add(start+m[0], start+m[1])
				}
			}
		}
		start = stop + 1
	}
}

var (
	// guardCall is a line with a call that asks a request for a fixed token.
	guardCall = regexp.MustCompile(`(?i)\b(?:(?:require|verify|check|validate)_?(?:token|api_?key|key|secret|password)|(?:basic|bearer|api_?key|key|token)_?(?:auth|guard)|http_?basic_?auth|auth\.basic|require_?auth|cookie_?parser)\s*\(|layer::bearer\(`)
	// firstArgument ends where the first argument of a call starts, or in a list
	// or object that is it: checkApiKey(key, "OpenAI") names a service behind it.
	// basicCall takes a user and a password.
	firstArgument = regexp.MustCompile("\\([\\s\\[{]*(?:[A-Za-z]+:[\\s\\[{]*)?(?:(?:\"[^\"]*\"|'[^']*')\\s*,\\s*)*[\"'`][^\"'`,]*$|===?\\s*[\"'`]$")
	basicCall     = regexp.MustCompile(`(?i)basic`)
	// logsIn are the calls that take a user and a password by position.
	logsIn = regexp.MustCompile(`^(?:Sequelize|createConnection|createPool|getConnection|login|logIn|signIn|authenticate|PDO|mysqli|mysqli_connect|SetBasicAuth|PlainAuth|HTTPBasicAuth|PasswordCredentials|NetworkCredential|UsernamePasswordCredentials|UsernamePasswordAuthenticationToken)$`)
	// logsInUser are those whose second argument can be anything else.
	logsInUser = regexp.MustCompile(`^(?:login|logIn|signIn|authenticate)$`)
	// usersCall takes a map of users with their passwords, callOption are its
	// other members.
	usersCall  = regexp.MustCompile(`(?i)^(?:http_?)?basic_?auth(?:entication|_?middleware)?$`)
	callOption = regexp.MustCompile(`(?i)^(?:realm|challenge|type|scheme|message|title|path|prefix|charset|user(?:name)?|name|header|unauthorized[a-z]*)$`)
	// setter is what a builder writes before the name.
	setter = regexp.MustCompile(`^(?:set|with)_?`)
	// tokenLibrary are the usual names of a library for signed tokens.
	tokenLibrary = regexp.MustCompile(`(?i)^_?(?:jwt|jsonwebtoken|jws|jose)$`)
	// optionFlag is an option as a library for commands writes it.
	optionFlag = regexp.MustCompile(`(?:^|\s)--([A-Za-z][A-Za-z0-9-]*)`)
)

// signBehind is the sign that gives the name at i its value when more than the
// name stands before it: a type, brackets (password[32] =), accessors
// ({ get; set; } =), or a sign of several characters (||=, ??=, <-). 0 without.
func (c *codeReader) signBehind(i int) int {
	line, depth := c.at(i).line, 0
	for k := i + 1; k < i+14 && c.at(k).line == line; k++ {
		switch t := c.at(k); {
		case c.is(k, "=", ":=", "||=", "??=", "<-") && depth == 0:
			if c.is(k+1, "=", ">") && c.at(k).text == "=" || c.is(k-1, "!", "=", ">") || c.is(k-1, "<") {
				return 0 // a comparison
			}
			return k
		case c.is(k, "[", "{"):
			depth++
		case c.is(k, "]", "}"):
			if depth--; depth < 0 {
				return 0
			}
		case depth > 0 && (c.is(k, "get", "set", "init", "private", "protected", "internal", ";") || number.MatchString(t.text)):
		case depth == 0 && (c.is(k, "|", "?") || t.kind == word && k <= i+3 && (c.is(k, "PROGMEM", "by", "lazy", "As", "as") || typeWord.MatchString(t.text) || k == i+2 && c.is(i+1, "As", "as"))):
			if c.is(k, "lazy") && c.is(k+1, "{", "(") {
				return k - 1 // by lazy { "text" }
			}
		default:
			return 0
		}
	}
	return 0
}

// guards is a cheap look for what guardCall finds: a bracket behind a word that
// ends as one of its calls does.
func guards(line string) bool {
	for i := strings.IndexByte(line, '('); i >= 0; {
		word := strings.TrimRight(line[:i], " \t")
		word = strings.ToLower(word[max(0, len(word)-8):])
		for _, end := range []string{"auth", "token", "key", "guard", "secret", "password", "parser", "basic", "bearer"} {
			if strings.HasSuffix(word, end) {
				return true
			}
		}
		k := strings.IndexByte(line[i+1:], '(')
		if k < 0 {
			return false
		}
		i += k + 1
	}
	return false
}

// hideArgument hides a password no name is given to: one in a call that takes
// it by position, the default of an option or a parameter, and a member of a
// Gradle file.
func (c *codeReader) hideArgument(i int) {
	t := c.at(i)
	if t.kind != word {
		return
	}
	hide := func(k int, name string) {
		if v := c.at(k); v.kind == literal && !v.hole && c.hidesLiteral(name, v) {
			c.hides.literal(c, k, "")
		}
	}
	switch {
	case gradleFile.MatchString(c.file) && c.at(i+1).kind == literal && hidesName(t.text):
		hide(i+1, t.text)
	case c.is(i+1, "(") && c.at(i+2).kind == literal && c.is(i+3, ")") && c.is(i-1, ".") && hidesName(setter.ReplaceAllString(t.text, "")):
		// A builder: .password("text").
		hide(i+2, setter.ReplaceAllString(t.text, ""))
	case (t.text == "sign" || t.text == "verify" || t.text == "encode" || t.text == "decode") && c.is(i-1, ".") && tokenLibrary.MatchString(c.at(i-2).text), t.text == "createHmac":
		// The key is the second argument.
		for k, depth := i+2, 0; c.is(i+1, "(") && k < i+60 && k < len(c.ts); k++ {
			if c.is(k, "(", "[", "{") {
				depth++
			} else if c.is(k, ")", "]", "}") {
				if depth--; depth < 0 {
					return
				}
			} else if depth == 0 && c.is(k, ",") {
				hide(k+1, "password")
				return
			}
		}
	case usersCall.MatchString(t.text) && c.is(i+1, "("):
		// The members of a map of users are passwords.
		for k, depth := i+2, 1; depth > 0 && k < i+200 && k < len(c.ts); k++ {
			switch {
			case c.is(k, "(", "[", "{"):
				depth++
			case c.is(k, ")", "]", "}"):
				depth--
			case c.at(k).kind == literal && c.is(k-1, ":", "=>") && !callOption.MatchString(c.at(k-2).text):
				hide(k, "password")
			}
		}
	case logsIn.MatchString(t.text) && c.is(i+1, "("):
		depth, comma := 0, 0
		for k := i + 2; k < i+40 && k < len(c.ts); k++ {
			switch {
			case c.is(k, "(", "[", "{"):
				depth++
			case c.is(k, ")", "]", "}"):
				if depth--; depth < 0 {
					return
				}
			case depth == 0 && c.is(k, ","):
				comma++
			case depth == 0 && comma > 0 && c.is(k-1, ",") && c.is(k+1, ",", ")") && (!logsInUser.MatchString(t.text) || mixedText.MatchString(c.at(k).text) && !emailText.MatchString(c.at(k).text)):
				hide(k, "password")
			}
		}
	case (t.text == "option" || t.text == "Option" || t.text == "add_option" || t.text == "add_argument") && c.is(i+1, "(") && c.at(i+2).kind == literal:
		if m := optionFlag.FindStringSubmatch(c.at(i + 2).text); m != nil && hidesName(m[1]) && c.is(i+3, ",") && c.at(i+4).kind == literal && c.is(i+5, ",") {
			hide(i+6, m[1])
		}
	case (t.text == "default_value" || t.text == "defaultValue") && c.is(i+1, "=") && c.at(i+2).kind == literal:
		// The parameter stands behind its annotation.
		for k, words := i+3, 0; words < 4 && !c.is(k, "{", "}", ";", "(") && k < len(c.ts); k++ {
			if n := c.at(k); n.kind == word {
				if words++; hidesName(n.text) {
					hide(i+2, n.text)
					return
				}
			}
		}
	}
}

// hideInside hides values that stand with their name in one literal.
func (c *codeReader) hideInside(i int) {
	start, end := c.contents(i)
	if end-start < 6 || !strings.ContainsAny(c.source[start:end], ":= ") {
		return
	}
	h := c.hides
	text := c.source[start:end]
	if strings.ContainsAny(text, ":=") || strings.Contains(text, " is ") || strings.Contains(text, " was ") {
		h.loose(start, end)
	}
	if strings.IndexByte(text, '-') < 0 && strings.IndexByte(text, '|') < 0 && !strings.Contains(text, "IDENTIFIED") && !strings.Contains(text, "dentified") {
		return
	}
	for _, m := range flagValue.FindAllStringSubmatchIndex(text, -1) {
		if name, value := text[m[2]:m[3]], text[m[4]:m[5]]; !strings.HasPrefix(value, "-") && hidesName(name) && hidesValue(name, value) && !joiningWord.MatchString(value) && !statement.MatchString(value) {
			h.value(start+m[4], start+m[5])
		}
	}
	h.texts(start, end, shortFlag, shortSpaced, piped, identified)
	for _, form := range []*regexp.Regexp{curlUser, encoded} {
		for _, m := range form.FindAllStringSubmatchIndex(text, -1) {
			if k := strings.IndexByte(text[m[2]:m[3]], ':'); k >= 0 {
				h.value(start+m[2]+k+1, start+m[3])
			}
		}
	}
}

// hideEntry hides the value of {"name": "DB_PASSWORD", "value": "text"}, in
// either order, and the entry after an option in a list of arguments.
func (c *codeReader) hideEntry(i int) {
	t := c.at(i)
	if len(t.text) > 100 {
		return
	}
	if ownFlag.MatchString(t.text) && c.is(i+1, ",") && c.at(i+2).kind == literal && !strings.HasPrefix(c.at(i+2).text, "-") {
		if name := strings.TrimLeft(t.text, "-"); hidesName(name) && hidesValue(name, c.at(i+2).text) {
			c.hides.literal(c, i+2, "")
		}
	}
	if !c.is(i-1, ":", "=") || !entryName(c.at(i-2)) || !hidesName(t.text) {
		return
	}
	for _, step := range []int{1, -1} {
		for k := i + step; k > i-24 && k < i+24 && !c.is(k, "{", "}", "(", ")", "<", ">"); k += step {
			if entryValue(c.at(k)) && c.is(k+1, ":", "=") && c.at(k+2).kind == literal && hidesValue(t.text, c.at(k+2).text) {
				c.hides.literal(c, k+2, "")
			}
		}
	}
}

func entryName(t token) bool {
	return t.kind != sign && (entryNames[strings.ToLower(t.text)])
}

func entryValue(t token) bool {
	return t.kind != sign && (entryValues[strings.ToLower(t.text)])
}

// entryNames and entryValues are the members of an entry that has a name and a
// value: {"name": ..., "value": ...}, Field(default=..., alias=...).
var (
	entryNames  = map[string]bool{"name": true, "key": true, "alias": true, "env": true, "env_var": true, "envvar": true, "dest": true, "field": true, "header": true}
	entryValues = map[string]bool{"value": true, "default": true, "default_value": true, "defaultvalue": true}
)

// wrapper is a call or a block that only holds the value: by lazy { "text" }.
var wrapper = regexp.MustCompile(`^(?:lazy|Field|Optional|Some|Just|SecretStr|SecureString|String|str|bytes|fromString|of|from)$`)

// memberKept is a member of credentials that is none itself: project_id.
var memberKept = regexp.MustCompile(`(?:^|_)(?i:id|type|kind|project|region|email|ur[il]|name|user|username|host|port|label|description|scopes?|provider)$|[a-z](?:Id|Type|Region|Email|Ur[il]|Name|Host|Port)$`)

// hideGiven hides the literals an expression from token k on is made of: one,
// several that are joined, the branches of a condition, and the entries of a
// list of secrets. What a call is given is no part of it.
func (c *codeReader) hideGiven(k int, name string) {
	many := manyNames.MatchString(name)
	calls := 0 // brackets of calls and objects
	var open []bool
	for n := k; n < k+400 && n < len(c.ts); n++ {
		t := c.at(n)
		switch {
		case c.is(n, "(", "[", "{"):
			group := n > k && wrapper.MatchString(c.at(n-1).text) && c.at(n+1).kind == literal && c.is(n+2, ")", "}", ",") || c.is(n, "(") && c.at(n-1).kind == sign && !c.is(n-1, ")", "]") || many && (c.is(n, "[") || c.is(n, "{") && (n == k || !c.is(n-1, "[", ",") && (len(open) > 0 || !c.is(n-1, "="))))
			open = append(open, group)
			if !group {
				calls++
			}
		case c.is(n, ")", "]", "}"):
			if len(open) == 0 {
				return
			}
			if !open[len(open)-1] {
				calls--
			}
			if open = open[:len(open)-1]; len(open) == 0 && c.at(n+1).line != t.line && !c.joins(n+1) {
				return // the statement ends with its bracket
			}
		case len(open) == 0 && c.is(n, ",", ";"):
			return
		case t.kind == literal && many && calls == 0 && c.is(n+1, ":", "=>") && mixedText.MatchString(t.text) && (len(t.text) >= 8 || !c.is(n+2, "{")) && !settingShape.MatchString(t.text) && !severalWords.MatchString(t.text) && !number.MatchString(c.at(n+2).text) && !fieldNames[plainText(t.text)]:
			// The key of a map of tokens is the token (SO-20).
			if c.hidesLiteral("password", t) {
				c.hides.literal(c, n, "")
			}
		case t.kind == literal && calls == 0 && (!c.is(n+1, ":", "=>") || c.is(n-1, "?")):
			if n > k && c.at(n-1).kind != literal && !c.is(n-1, "+", "?", ":", "||", "??", "?:", "or", "else", "%", "&", "|", "(") && !(many && len(open) > 0 && c.is(n-1, "=")) && !(len(open) > 0 && open[len(open)-1] && c.is(n-1, "{")) && !(c.php && c.is(n-1, ".")) && !(many && c.is(n-1, "[", "{", ",")) {
				break // compared with, a key, or no part of the value
			}
			if many && len(open) > 0 && c.is(n-1, ":", "=") && memberKept.MatchString(c.at(n-2).text) {
				break
			}
			if c.hidesLiteral(name, t) {
				c.hides.literal(c, n, "")
			}
		}
		if n == k && t.kind == word && number.MatchString(t.text) && c.is(k-1, ":", "=") && hidesValue(name, t.text) {
			h := c.hides
			h.value(int(t.pos), int(t.pos)+len(t.text)) // "password": 48219377
		}
		if len(open) == 0 && n > k && t.kind != sign && c.at(n+1).line != t.line && !c.joins(n+1) {
			return
		}
		if len(open) == 0 && n == k && t.kind != sign && c.at(n+1).line > t.line+strings.Count(t.text, "\n") && !c.joins(n+1) {
			return
		}
	}
}

// joins reports a token that goes on with the expression of the line before.
func (c *codeReader) joins(k int) bool {
	return c.is(k, "+", ".", "%", "||", "??", "?", ":", "|", "?.", "&&", "&") || c.at(k).kind == literal && c.is(k-2, "=", ":", "+") && !c.is(k+1, ":", "=>", "=")
}

// structured is a line that names a value of its own.
var structured = regexp.MustCompile(`(?m)^\s*(?:- )?["']?[A-Za-z_][\w.-]*["']?\s*:(?:\s|$)`)

// runningText reports a text of several lines that is one for people, or a
// document with names of its own: no value has a line of four words.
func runningText(v string) bool {
	for _, line := range strings.Split(v, "\n") {
		if len(strings.Fields(line)) >= 4 {
			return true
		}
	}
	return len(structured.FindAllStringIndex(v, 2)) == 2
}

func (c *codeReader) hidesLiteral(name string, t token) bool {
	v := strings.TrimSpace(t.text)
	if wholeHeader.MatchString(v) {
		v = schemeText.ReplaceAllString(v, "")
	}
	if !hidesValue(name, v) {
		return false
	}
	if strings.Contains(v, "\n") {
		return !statement.MatchString(v) && !runningText(v)
	}
	password := passwordName(name)
	if strings.ContainsAny(v, " \t") {
		return password && !sentence.MatchString(v) && !statement.MatchString(v)
	}
	if mixedText.MatchString(v) {
		return !codeText.MatchString(v) && (password || secretCodeName(name) || secretclass.RandomText(v)) && !typeName.MatchString(v) && !mediaType.MatchString(v)
	}
	return c.value(name, v, false)
}
