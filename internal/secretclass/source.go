package secretclass

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Literal is a piece of a source text that may be a secret: its byte
// range. Strong marks a piece found by its own form (a URL credential, a
// parameter's value, a token); the others are literals near a secret word.
type Literal struct {
	Start, End int
	Strong     bool
}

// minLiteral is the shortest piece SourceLiterals reports: shorter text is
// everywhere in a payload and tells nothing.
const minLiteral = 4

// secretContext are the words that make the literals of their line and of
// the lines around it suspect. The list is wide on purpose: a reported
// literal costs a few bytes in the cache and changes no fact.
var secretContext = []string{"password", "passwd", "passphrase", "pwd", "secret", "token", "credential", "api_key", "api-key", "apikey", "access_key", "accesskey",
	"access-key", "private_key", "privatekey", "auth", "bearer", "dsn", "salt", "signature", "sequelize(", "passcode", "hmac", "jwt", "session", "sid", "-----begin", "hooks.slack.com", "webhooks/", "api.telegram.org", "otp", ".key", "'key'", "\"key\"", "://"}

var (
	sourceUserInfo = regexp.MustCompile("//([^\\s\"'`<>@]+)@")
	sourceQuoted   = []*regexp.Regexp{regexp.MustCompile(`"((?:[^"\\\n]|\\.)*)"`), regexp.MustCompile(`'((?:[^'\\\n]|\\.)*)'`), regexp.MustCompile("`((?:[^`\\\\\\n]|\\\\.)*)`"),
		// What stands between two quotes of any kind, whichever pair up.
		regexp.MustCompile("[^\"'`\n]+")}
)

// escapeText is one escape sequence of a string literal.
var escapeText = regexp.MustCompile(`^\\(?:u\{[0-9A-Fa-f]+\}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8}|x[0-9A-Fa-f]{2}|[0-7]{1,3}|(?s:.))?`)

// contextBefore and contextAfter are how many lines around a line with a
// secret word are read (an option's name and its default often stand on
// lines of their own).
const (
	contextBefore = 1
	contextAfter  = 3
)

// SourceLiterals finds every literal of a source text that may be a
// secret, in order of position. It reads the text, not its syntax, so it
// serves every language the same way, and it reports too much rather than
// too little: its caller replaces the pieces by something it can turn back
// (package secretmask), never by a loss.
func SourceLiterals(source string) []Literal {
	var out []Literal
	add := func(start, end int, strong bool) {
		// An escape is stored decoded: the pieces between escapes are
		// looked for on their own.
		for start < end {
			k := strings.IndexByte(source[start:end], '\\')
			if k < 0 {
				k = end - start
			}
			if k >= minLiteral && utf8.ValidString(source[start:start+k]) {
				out = append(out, Literal{start, start + k, strong})
			}
			start += k
			start += len(escapeText.FindString(source[start:end]))
		}
	}
	if strings.Contains(source, "@") {
		for _, m := range sourceUserInfo.FindAllStringSubmatchIndex(source, -1) {
			add(m[2], m[3], true)
			if k := strings.IndexByte(source[m[2]:m[3]], ':'); k >= 0 {
				add(m[2]+k+1, m[3], true)
			}
		}
		for _, m := range userPasswords(source) {
			add(m.start, m.end, true)
		}
	}
	if strings.Contains(source, "=") {
		for _, m := range parameterValues(source) {
			add(m.start, m.end, true)
		}
	}
	if holdsOne(source, webhookSigns) {
		for _, m := range webhook.FindAllStringSubmatchIndex(source, -1) {
			add(m[4], m[5], true)
		}
	}
	for i := 0; i < len(source); {
		if !pieceChar(source[i]) {
			i++
			continue
		}
		end := i + 1
		for end < len(source) && (pieceChar(source[end]) || source[end] == ':') {
			end++
		}
		if end-i >= minToken && looksSecret(source[i:end]) {
			add(i, end, true)
		}
		i = end
	}
	windows := suspectWindows(source)
	for i, start := 0, 0; i < len(windows); {
		// The literals of whole lines are read, so that a quote always
		// opens a literal; those outside every window are left alone.
		if windows[i].start > start {
			start = strings.LastIndexByte(source[:windows[i].start], '\n') + 1
		}
		end := len(source)
		if k := strings.IndexByte(source[start:], '\n'); k >= 0 {
			end = start + k
		}
		for _, q := range sourceQuoted {
			at := i
			for _, m := range q.FindAllStringSubmatchIndex(source[start:end], -1) {
				from, to := start+m[2*(len(m)/2-1)], start+m[len(m)-1]
				for at < len(windows) && windows[at].end < from {
					at++
				}
				if at < len(windows) && windows[at].start <= to {
					add(from, to, false)
				}
			}
		}
		start = end + 1
		for i < len(windows) && windows[i].end <= start {
			i++
		}
	}
	for _, l := range linesOfLiterals(source, windows) {
		add(l.start, l.end, false)
	}
	out = append(out, besideStrong(source, out)...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End > out[j].End
	})
	return out
}

// byteSet is a set of bytes.
type byteSet [256]bool

func bytesOf(ranges string, others string) (set byteSet) {
	for i := 0; i+1 < len(ranges); i += 2 {
		for c := int(ranges[i]); c <= int(ranges[i+1]); c++ {
			set[c] = true
		}
	}
	for i := range len(others) {
		set[others[i]] = true
	}
	return set
}

var (
	addressStart = bytesOf("", "?&;#\\")
	nameStart    = bytesOf("AZaz", "_")
	namePart     = bytesOf("AZaz09", "_.-[]")
	valueEnd     = bytesOf("", " \t\n\f\r\"'`&;#<>\\")
	userEnd      = bytesOf("", " \t\n\f\r\"'`@/")
)

// parameterValues finds the values of the parameters of an address or a
// connection string: what the group of
//
//	(?:[?&;#]|\\u0026|&amp;)[A-Za-z_][A-Za-z0-9_.\-\[\]]*=([^\s"'`&;#<>\\]+)
//
// holds in each match. It is written out because every source with an equals
// sign is read, and the expression costs many times as much.
func parameterValues(source string) []span {
	var out []span
	// value is where the value of a parameter named at i stands.
	value := func(i int) (span, bool) {
		if i >= len(source) || !nameStart[source[i]] {
			return span{}, false
		}
		for i++; i < len(source) && namePart[source[i]]; i++ {
		}
		if i >= len(source) || source[i] != '=' {
			return span{}, false
		}
		start := i + 1
		for i = start; i < len(source) && !valueEnd[source[i]]; i++ {
		}
		return span{start, i}, i > start
	}
	for i := 0; i < len(source); i++ {
		if !addressStart[source[i]] {
			continue
		}
		var v span
		found := false
		if source[i] == '\\' {
			if strings.HasPrefix(source[i:], `\u0026`) {
				v, found = value(i + len(`\u0026`))
			}
		} else if v, found = value(i + 1); !found && strings.HasPrefix(source[i:], "&amp;") {
			v, found = value(i + len("&amp;"))
		}
		if found {
			out = append(out, v)
			i = v.end - 1
		}
	}
	return out
}

// userPasswords finds the passwords of "user:password@": what the group of
//
//	[^\s"'`@/:]+:([^\s"'`@/]+)@
//
// holds in each match, read back from each "@".
func userPasswords(source string) []span {
	var out []span
	for from := 0; ; {
		k := strings.IndexByte(source[from:], '@')
		if k < 0 {
			return out
		}
		at := from + k
		start := at
		for start > from && !userEnd[source[start-1]] {
			start--
		}
		for start < at && source[start] == ':' {
			start++
		}
		if colon := strings.IndexByte(source[start:at], ':'); colon >= 0 && start+colon+1 < at {
			out = append(out, span{start + colon + 1, at})
		}
		from = at + 1
	}
}

// window is a byte range whose literals are suspect.
type window struct{ start, end int }

// windowBytes bounds a window on each side of its word: the lines of a
// bundled file are too long to say anything about each other.
const windowBytes = 600

// suspectWindows are the ranges around the secret words of a source, in
// order and apart from each other.
func suspectWindows(source string) []window {
	lower := strings.ToLower(source)
	if len(lower) != len(source) {
		// A letter whose lower case has another length: offsets would not
		// fit, so only the lower-case words are found.
		lower = source
	}
	var hits []int
	for _, w := range secretContext {
		for i := 0; ; {
			k := strings.Index(lower[i:], w)
			if k < 0 {
				break
			}
			if w != "://" || authorityWithout(lower[i+k+3:]) {
				hits = append(hits, i+k)
			}
			i += k + len(w)
		}
	}
	sort.Ints(hits)
	var out []window
	for _, h := range hits {
		start, end := h, h
		for lines := 0; start > 0 && start > h-windowBytes; start-- {
			if source[start-1] == '\n' {
				if lines++; lines > contextBefore {
					break
				}
			}
		}
		for lines := 0; end < len(source) && end < h+windowBytes; end++ {
			if source[end] == '\n' {
				if lines++; lines > contextAfter {
					break
				}
			}
		}
		if n := len(out); n > 0 && start <= out[n-1].end {
			out[n-1].end = max(out[n-1].end, end)
			continue
		}
		out = append(out, window{start, end})
	}
	return out
}

// authorityWithout reports a URL whose authority is cut by the end of its
// literal after a colon, or takes user information from a placeholder: the
// credential stands in another literal of the line.
func authorityWithout(rest string) bool {
	end := strings.IndexAny(rest, "/?# \t\n\"'`")
	if end < 0 {
		return false
	}
	authority := rest[:end]
	return strings.HasSuffix(authority, ":") || strings.Contains(authority, ":$") || strings.Contains(authority, ":{") || strings.Contains(authority, ":%") || strings.Contains(authority, "@") && placeholder.MatchString(authority)
}

var (
	// multiLine finds the literals that may run over several lines: three
	// quotes, backticks and Rust's raw strings.
	multiLine = []*regexp.Regexp{regexp.MustCompile(`(?s)"""(.*?)"""`), regexp.MustCompile(`(?s)\'\'\'(.*?)\'\'\'`), regexp.MustCompile("(?s)`((?:[^`\\\\]|\\\\.)*)`"), regexp.MustCompile("(?s)`([^`]*)`"),
		regexp.MustCompile(`(?s)r#+"(.*?)"#`), regexp.MustCompile(`(?s)@"((?:[^"]|"")*)"`)}
	// keyBlock is a key or certificate in PEM form.
	keyBlock = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----(.*?)(?:-----END|\z)`)
	// valueToEnd is what a line gives a secret name without quotes.
	valueToEnd = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.\-]*)["']?[ \t]*[:=][ \t]*([^\r\n]+)`)
)

// linesOfLiterals finds what a quoted literal of one line does not hold: the
// lines of a multi-line literal that a window touches, the lines of a PEM
// block, and in a window the text after a secret name to the end of its
// line.
func linesOfLiterals(source string, windows []window) []span {
	var out []span
	lines := func(from, to int) {
		for from < to {
			end := to
			if k := strings.IndexByte(source[from:to], '\n'); k >= 0 {
				end = from + k
			}
			line := source[from:end]
			start := from + len(line) - len(strings.TrimLeft(line, " \t\r"))
			if stop := from + len(strings.TrimRight(line, " \t\r")); stop > start {
				out = append(out, span{start, stop})
			}
			from = end + 1
		}
	}
	for _, m := range keyBlock.FindAllStringSubmatchIndex(source, -1) {
		lines(m[2], m[3])
	}
	if len(windows) == 0 {
		return out
	}
	touched := func(from, to int) bool {
		i := sort.Search(len(windows), func(i int) bool { return windows[i].end >= from })
		return i < len(windows) && windows[i].start <= to
	}
	for _, q := range multiLine {
		for _, m := range q.FindAllStringSubmatchIndex(source, -1) {
			if touched(m[2], m[3]) && strings.IndexByte(source[m[2]:m[3]], '\n') >= 0 {
				lines(m[2], m[3])
			}
		}
	}
	for _, w := range windows {
		for _, m := range valueToEnd.FindAllStringSubmatchIndex(source[w.start:w.end], -1) {
			if SecretParameter(source[w.start+m[2] : w.start+m[3]]) {
				value := source[w.start+m[4] : w.start+m[5]]
				out = append(out, span{w.start + m[4], w.start + m[4] + len(strings.TrimRight(value, " \t\r"))})
				inner := strings.TrimLeft(value, "\"'` ")
				from := w.start + m[5] - len(inner)
				out = append(out, span{from, from + len(strings.TrimRight(inner, "\"'`;,)}] \t\r"))})
			}
		}
	}
	return out
}

// besideStrong gives what is left of a weak literal beside the strong ones
// inside it: they are replaced first, and the rest is then no whole literal
// any more.
func besideStrong(source string, all []Literal) []Literal {
	var strong, out []Literal
	for _, l := range all {
		if l.Strong {
			strong = append(strong, l)
		}
	}
	if len(strong) == 0 {
		return nil
	}
	sort.Slice(strong, func(i, j int) bool { return strong[i].Start < strong[j].Start })
	for _, l := range all {
		if l.Strong {
			continue
		}
		from, cut := l.Start, false
		for i := sort.Search(len(strong), func(i int) bool { return strong[i].Start >= l.Start }); i < len(strong) && strong[i].Start < l.End; i++ {
			if strong[i].Start-from >= minLiteral {
				out = append(out, Literal{Start: from, End: strong[i].Start})
			}
			from, cut = max(from, strong[i].End), true
		}
		if cut && l.End-from >= minLiteral {
			out = append(out, Literal{Start: from, End: l.End})
		}
	}
	return out
}
