package secretclass

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// This file reads the literals of a code expression (ADR 0122, fix round
// 1): text a record keeps as it is written, such as a call's URL
// expression, a middleware or a constant, and a line of the source view. It
// is no parser: it knows string literals, brackets and the few forms that
// join or format literals in the languages Graphvein reads, and it reports
// the ranges of the literals that hold a credential. The literals that are
// joined are read as the one text they build, so a credential is found
// wherever the code cuts it.

// span is a byte range of a text.
type span struct{ start, end int }

// Kinds of token.
const (
	tokenString = 's'
	tokenName   = 'i'
	tokenOther  = 'p'
)

type token struct {
	kind       byte
	start, end int
	// in and out bound a string's content. holes marks a string whose
	// {...} or ${...} the code fills in.
	in, out int
	holes   bool
	// quote is a string's quote character.
	quote byte
}

// stringPrefix are the letters that may stand before a quote.
var stringPrefix = regexp.MustCompile(`(?i)^(?:r|b|f|u|br|rb|fr|rf|t|c)$`)

func nameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c >= 0x80
}

// tokens reads text[lo:hi].
func tokens(text string, lo, hi int) []token {
	var out []token
	for i := lo; i < hi; {
		c := text[i]
		switch {
		case c <= ' ':
			i++
		case c == '"' || c == '\'' || c == '`':
			t, ok := stringToken(text, i, hi)
			if !ok {
				out = append(out, token{kind: tokenOther, start: i, end: i + 1})
				i++
				continue
			}
			if n := len(out); n > 0 && out[n-1].kind == tokenName && out[n-1].end == i && stringPrefix.MatchString(text[out[n-1].start:i]) {
				prefix := strings.ToLower(text[out[n-1].start:i])
				t.start, t.holes = out[n-1].start, strings.Contains(prefix, "f")
				out = out[:n-1]
			} else if i > lo && text[i-1] == '$' && c == '"' {
				t.holes = true
			}
			out = append(out, t)
			i = t.end
		case nameByte(c):
			end := i + 1
			for end < hi && nameByte(text[end]) {
				end++
			}
			out = append(out, token{kind: tokenName, start: i, end: end})
			i = end
		default:
			out = append(out, token{kind: tokenOther, start: i, end: i + 1})
			i++
		}
	}
	return out
}

// stringToken reads the literal whose quote is at i; ok is false when it
// does not end.
func stringToken(text string, i, hi int) (token, bool) {
	q := text[i]
	// A quote escaped in the text around it ends at an escaped one.
	escaped := i > 0 && text[i-1] == '\\'
	if i+2 < hi && text[i+1] == q && text[i+2] == q && q != '`' {
		if end := strings.Index(text[i+3:hi], text[i:i+3]); end >= 0 {
			return token{kind: tokenString, start: i, end: i + 6 + end, in: i + 3, out: i + 3 + end, quote: q}, true
		}
	}
	for j := i + 1; j < hi; j++ {
		switch {
		case text[j] == '\\':
			if j+1 < hi && text[j+1] == q && escaped {
				return token{kind: tokenString, start: i, end: j + 2, in: i + 1, out: j, quote: q}, true
			}
			j++
		case text[j] == q:
			return token{kind: tokenString, start: i, end: j + 1, in: i + 1, out: j, quote: q, holes: q == '`'}, true
		case text[j] == '\n' && q != '`':
			return token{}, false
		case q == '`' && text[j] == '$' && j+1 < hi && text[j+1] == '{':
			if end := templateEnd(text[:hi], j); end > j {
				j = end - 1
			}
		}
	}
	return token{}, false
}

// piece is one character of the text the joined literals build: the bytes
// it is written with, or the code that fills it in (hole).
type piece struct {
	c    byte
	at   span
	hole bool
	// lit numbers the literal the character stands in.
	lit int
}

// reader finds the credentials of one text.
type reader struct {
	text string
	// strict asks for a secret word in the name a literal is given to
	// (the source view); calls masks every literal in a call whose name
	// is secret (middleware, diagnostics).
	strict, calls bool
	found         []span
	depth         int
}

// maxDepth bounds the literals read inside literals.
const maxDepth = 6

// credentials reports the literals, or parts of literals, of a code
// expression that hold a credential, in order and apart from each other.
func credentials(text string, strict, calls bool) []span {
	if !strings.ContainsAny(text, "\"'`") || !suspectExpression(text) {
		return nil
	}
	r := &reader{text: text, strict: strict, calls: calls}
	r.read(0, len(text))
	if len(r.found) == 0 {
		return nil
	}
	sort.Slice(r.found, func(i, j int) bool {
		if r.found[i].start != r.found[j].start {
			return r.found[i].start < r.found[j].start
		}
		return r.found[i].end > r.found[j].end
	})
	out := r.found[:1]
	for _, s := range r.found[1:] {
		if last := &out[len(out)-1]; s.start < last.end {
			last.end = max(last.end, s.end)
			continue
		}
		out = append(out, s)
	}
	return out
}

// suspectRoots are the beginnings every secret name holds one of.
var suspectRoots = []string{"pass", "pwd", "tok", "secret", "cred", "key", "auth", "jwt", "hmac", "sid", "session", "otp", "pin", "sig", "salt", "dsn", "private", "bearer", "basic", "cookieparser"}

func suspectExpression(text string) bool {
	if strings.Contains(text, "://") || strings.Contains(text, `:\/`) {
		return true
	}
	lower := strings.ToLower(text)
	for _, r := range suspectRoots {
		if strings.Contains(lower, r) {
			return true
		}
	}
	return false
}

// plainLiterals are what a secret name is given that is no secret: the
// values of fetch's credentials option, and the scheme written before a
// credential.
var plainLiterals = map[string]bool{"include": true, "same-origin": true, "omit": true, "bearer": true, "basic": true, "digest": true, "token": true, "apikey": true}

// mask reports a literal's content, or a part of it.
func (r *reader) mask(start, end int) {
	if start >= end {
		return
	}
	s := r.text[start:end]
	if strings.Contains(s, Redacted) || strings.HasPrefix(s, "<withheld") || NoMaterial("", s) || plainLiterals[strings.ToLower(strings.TrimSpace(s))] {
		return
	}
	if r.strict && shownValue(s) {
		return
	}
	r.found = append(r.found, span{start, end})
}

func (r *reader) is(t token, s string) bool { return r.text[t.start:t.end] == s }

func (r *reader) name(t token) string { return r.text[t.start:t.end] }

// closing returns the index of the bracket that closes the one at i, or
// len(ts).
func (r *reader) closing(ts []token, i int) int {
	depth := 0
	for ; i < len(ts); i++ {
		if ts[i].kind != tokenOther {
			continue
		}
		switch r.text[ts[i].start] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(ts)
}

// read reads one stretch of code.
func (r *reader) read(lo, hi int) {
	if r.depth >= maxDepth || lo >= hi {
		return
	}
	r.depth++
	defer func() { r.depth-- }()
	ts := tokens(r.text, lo, hi)
	joined := make([]bool, len(ts))
	for i := range ts {
		r.given(ts, i)
		r.userPassword(ts, i)
		if r.calls {
			r.call(ts, i)
		}
		if ts[i].kind == tokenString {
			r.inside(ts[i])
		}
		if joined[i] || ts[i].kind != tokenString && !r.joinedList(ts, i) {
			continue
		}
		c := chain{r: r}
		end := c.expression(ts, i, len(ts))
		if i >= 2 && r.is(ts[i-1], "(") && formatter(r, ts, i-2) {
			// Sprintf("...", a, b): what follows fills the text in.
			c.arguments = ts[min(end, len(ts)):r.closing(ts, i-1)]
			c.formatted = true
		}
		for k := i; k < end && k < len(ts); k++ {
			joined[k] = true
		}
		c.credentials()
	}
}

// inside reads what stands in a literal: the code of its holes, and code or
// JSON written in it.
func (r *reader) inside(t token) {
	content := r.text[t.in:t.out]
	if t.holes {
		for i := t.in; i < t.out; i++ {
			if r.text[i] == '$' || r.text[i] == '{' {
				if end := templateEnd(r.text[:t.out], i); end > i {
					r.read(strings.IndexByte(r.text[i:end], '{')+i+1, end-1)
					i = end - 1
				}
			}
		}
	}
	if m := pairText.FindStringSubmatchIndex(content); m != nil && r.secretName(content[m[2]:m[3]]) {
		r.mask(t.in+m[6], t.in+m[7])
	}
	if strings.ContainsAny(content, "\"'") && strings.ContainsAny(content, ":=") {
		r.read(t.in, t.out)
	}
}

// keyText is the form of a quoted key.
var keyText = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,39}$`)

// secretName reports a name whose literal is a secret.
func (r *reader) secretName(name string) bool {
	if r.strict {
		return shownSecretName(name)
	}
	return (!optionName(name) || secretID(name)) && (SecretWord(name) || SecretParameter(name) && !strings.EqualFold(name, "key"))
}

// given masks the literal a secret name is given: name: "x", name = "x",
// "name": "x", ["name"] = "x", name: Type = "x", and a comparison with it.
func (r *reader) given(ts []token, i int) {
	name := ""
	switch ts[i].kind {
	case tokenName:
		name = r.name(ts[i])
	case tokenString:
		name = r.text[ts[i].in:ts[i].out]
		if !keyText.MatchString(name) || i > 0 && r.is(ts[i-1], "?") {
			return // a sentence, or the first choice of a condition
		}
	default:
		return
	}
	if !r.secretName(name) {
		return
	}
	j := i + 1
	for j < len(ts) && r.is(ts[j], "]") {
		j++
	}
	if j >= len(ts) || ts[j].kind != tokenOther {
		return
	}
	switch r.text[ts[j].start] {
	case '!', '?':
		j++
		if j >= len(ts) || !strings.Contains("=:", r.name(ts[j])) {
			return
		}
	case '<', '>':
		// Only as a comparison: name <> 'x', name >= 'x'.
		if j+1 >= len(ts) || !strings.Contains("=>", r.name(ts[j+1])) || ts[j+1].start != ts[j].end {
			return
		}
	case ':', '=':
	default:
		return
	}
	// The rest of the operator, or a type and its "=".
	k := j + 1
	for k < len(ts) && ts[k].kind == tokenOther && strings.Contains("=>", r.name(ts[k])) && ts[k].start == ts[k-1].end {
		k++
	}
	if k < len(ts) && ts[k].kind != tokenString && r.is(ts[j], ":") && ts[i].kind == tokenName {
		for m := k; m < len(ts) && m < k+12; m++ {
			if ts[m].kind == tokenString || strings.Contains(",;(){}", r.name(ts[m])) {
				break
			}
			if r.is(ts[m], "=") {
				k = m + 1
				break
			}
		}
	}
	r.operand(ts, k, r.operandEnd(ts, k))
}

// operandEnd is the token after the value that starts at i.
func (r *reader) operandEnd(ts []token, i int) int {
	for ; i < len(ts); i++ {
		if ts[i].kind != tokenOther {
			continue
		}
		switch r.text[ts[i].start] {
		case '(', '[', '{':
			i = r.closing(ts, i)
		case ',', ';', ')', ']', '}':
			return i
		}
	}
	return min(i, len(ts))
}

// wrapper finds a call that gives its argument back in another type.
var wrapper = regexp.MustCompile(`(?i)^(?:from|some|str|string|bytes?|text|literal|default|secretstr|to_string|encodeuricomponent|new|sprintf|format|btoa|atob|quote)$`)

// getterWords are the words of a call whose first argument is the name of
// what it reads, and changerWords those of one that makes another text of
// its argument: url.QueryEscape("x"), hashPassword("x").
var (
	getterWords = map[string]bool{"GET": true, "ENV": true, "ITEM": true, "ITEMS": true, "PARAM": true, "PARAMS": true, "COOKIE": true, "COOKIES": true, "HEADER": true, "HEADERS": true, "QUERY": true, "SELECT": true, "REQUIRE": true, "REQUIRED": true, "IMPORT": true,
		"CONFIG": true, "LOOKUP": true, "FIND": true, "READ": true, "LOAD": true, "HAS": true, "T": true, "$T": true, "I18N": true, "TRANSLATE": true}
	changerWords = map[string]bool{"ESCAPE": true, "ENCODE": true, "HASH": true, "DIGEST": true, "SIGN": true, "QUOTE": true}
)

// getter reports a call whose first argument is a name. Names written
// without a break (getenv, getitem) start with "get".
func getter(name string) bool {
	found := false
	for _, w := range KeyWords(name) {
		if changerWords[w] {
			return false
		}
		found = found || getterWords[w] || strings.HasPrefix(w, "GET")
	}
	return found
}

// camelName is a name in camel case without a digit: idToken.
var camelName = regexp.MustCompile(`^[a-z]+(?:[A-Z][a-z]+)+$`)

// ownName reports a literal that is the name of a secret and not one: a
// secret word by itself, or words joined by "-" or "_" (x-api-key).
func ownName(s string) bool {
	plain := plainName(s)
	if len(plain) == len(s) && (secretNames[plain] || secretWords[strings.ToUpper(s)]) {
		return true
	}
	for _, root := range secretRoots {
		if len(plain) == len(s) && (plain == root || plain == root+"s") {
			return true
		}
	}
	return wordsOnly.MatchString(s) && NamesSecret(s)
}

// operand masks the literals of a value: itself, the ones it chooses from,
// and the arguments of the calls it is made with. A key of an object, an
// index and the name a getter reads are no values.
func (r *reader) operand(ts []token, from, to int) { r.literals(ts, from, to, r.strict) }

// literals is operand; strict leaves the arguments of calls that do more
// than give their argument back.
func (r *reader) literals(ts []token, from, to int, strict bool) {
	for i := from; i < to && i < len(ts); i++ {
		if ts[i].kind == tokenOther && r.is(ts[i], "{") && i > from {
			// The members of an object have names of their own.
			i = r.closing(ts, i)
			continue
		}
		if i > from && r.is(ts[i], ">") && r.is(ts[i-1], "=") {
			// What a function gives back is the value, what it passes on is
			// not: () => 'x', (e) => log.warn('...').
			strict = true
		}
		if strict && i > from && r.is(ts[i], "(") && ts[i-1].kind == tokenName && !wrapper.MatchString(r.name(ts[i-1])) {
			i = r.closing(ts, i)
			continue
		}
		if ts[i].kind != tokenString {
			continue
		}
		if i+1 < len(ts) && r.is(ts[i+1], ":") && i > 0 && (r.is(ts[i-1], "{") || r.is(ts[i-1], ",")) {
			continue // an object's key
		}
		if i > 0 && r.is(ts[i-1], "[") && i-1 > from && (ts[i-2].kind == tokenName || r.is(ts[i-2], ")") || r.is(ts[i-2], "]") || r.is(ts[i-2], ".")) {
			continue // an index
		}
		if i >= 2 && r.is(ts[i-1], "(") && ts[i-2].kind == tokenName && getter(r.name(ts[i-2])) {
			continue
		}
		if s := r.text[ts[i].in:ts[i].out]; (ownName(s) || r.strict && SecretWord(s) && (camelName.MatchString(s) || strings.ContainsAny(s, "()[]"))) && i > from && r.is(ts[i-1], "(") {
			continue // the secret's own name: header("X-Api-Key")
		}
		r.literal(ts[i])
	}
}

// literal masks a literal's text and leaves what its holes read.
func (r *reader) literal(t token) {
	start := t.in
	for i := t.in; i < t.out; i++ {
		if t.holes && (r.text[i] == '$' || r.text[i] == '{') {
			if end := templateEnd(r.text[:t.out], i); end > i {
				r.mask(start, i)
				inner := tokens(r.text, strings.IndexByte(r.text[i:end], '{')+i+1, end-1)
				r.operand(inner, 0, len(inner))
				i, start = end-1, end
			}
		}
	}
	r.mask(start, t.out)
}

// functionWord starts a function written in place.
var functionWord = map[string]bool{"function": true, "func": true, "lambda": true, "async": true}

// argumentEnd is the comma or bracket that ends the argument token i stands
// in.
func (r *reader) argumentEnd(ts []token, i, end int) int {
	for ; i < end; i++ {
		if ts[i].kind != tokenOther {
			continue
		}
		switch r.text[ts[i].start] {
		case '(', '[', '{':
			i = r.closing(ts, i)
		case ',', ')', ']', '}':
			return i
		}
	}
	return min(i, end)
}

// secretCall reports a call that takes a credential: a name with a secret
// word (requireToken, verifyApiKey), or one that ends in "auth" (basicAuth).
// isAuthenticated, authorize and passport.authenticate take the names of
// roles and strategies.
func secretCall(name string) bool {
	switch plainName(name) {
	case "cookieparser", "basic", "bearer":
		return true
	case "userpassword":
		return false // read as an expression (userPassword)
	}
	words := KeyWords(name)
	return len(words) > 0 && words[len(words)-1] == "AUTH" || strings.Contains(plainName(name), "basicauth") || SecretWord(name)
}

// optionWords are the last words of a name that says how a credential is
// used: tokenSigningAlg, issuer, headerName.
var optionWords = map[string]bool{"TYPE": true, "NAME": true, "ID": true, "URL": true, "URI": true, "PATH": true, "ISSUER": true, "AUDIENCE": true, "ALG": true, "ALGORITHM": true, "ALGORITHMS": true,
	"REALM": true, "DOMAIN": true, "SCOPE": true, "SCOPES": true, "STRATEGY": true, "ROLE": true, "HEADER": true, "METHOD": true, "MESSAGE": true, "ERROR": true, "STATUS": true, "MODE": true,
	"USER": true, "USERNAME": true, "EXPIRES": true, "FIELD": true, "LOCATION": true}

// optionName reports a name that ends in such a word.
func optionName(name string) bool {
	words := KeyWords(name)
	return len(words) > 0 && optionWords[words[len(words)-1]]
}

// roleWord is a role, a strategy or a right, which middleware is told by
// name: requireAuth('admin').
var roleWord = regexp.MustCompile(`(?i)^(?:admin|administrator|super_?admin|user|users|owner|member|editor|viewer|guest|manager|moderator|staff|customer|any|or|and|all|jwt|local|google|github|facebook|twitter|apple|azure|ldap|saml|oauth2?|oidc|bearer|basic|digest|session|cookie|header|query|body|access|refresh|read|write|[a-z]{2}(?:256|384|512)|eddsa)$`)

// right is a right written with its action, users:read or items.create. In
// a call that takes a credential by its name it may be a user and a
// password.
var (
	right      = regexp.MustCompile(`(?i)^(?:[a-z]+[:.])*(?:read|write|admin|create|update|delete|manage|view|list|all)(?:[:.][a-z]+)*$`)
	credential = regexp.MustCompile(`(?i)basic|token|key|secret`)
)

// userPassword masks the password of Go's url.UserPassword("svc", "x").
func (r *reader) userPassword(ts []token, i int) {
	if ts[i].kind != tokenName || i+1 >= len(ts) || !r.is(ts[i+1], "(") || r.name(ts[i]) != "UserPassword" {
		return
	}
	end := r.closing(ts, i+1)
	if k := r.operandEnd(ts, i+2); k < end && r.is(ts[k], ",") {
		r.operand(ts, k+1, end)
	}
}

// compared masks what a function given to a call that takes a credential
// compares its argument with: func(k string) bool { return k == "x" }.
// Only the comparison it gives back counts; the others are its own work.
func (r *reader) compared(ts []token, from, to int) {
	back := false
	for i := from; i < to; i++ {
		switch {
		case r.is(ts[i], "return"), r.is(ts[i], ">") && i > from && r.is(ts[i-1], "="):
			back = true
			continue
		case ts[i].kind == tokenName && strings.HasPrefix(r.name(ts[i]), "return"):
			back = true // stored without its spaces: returnk=="x"
		case r.is(ts[i], ";"), r.is(ts[i], "}"), r.is(ts[i], "?"), r.is(ts[i], "{"):
			back = false
			continue
		}
		if !back || ts[i].kind != tokenName || i+3 >= to || !r.is(ts[i+1], "=") || !r.is(ts[i+2], "=") || ts[i-1].kind == tokenName && !r.is(ts[i-1], "return") || r.is(ts[i-1], ".") {
			continue
		}
		k := i + 3
		if r.is(ts[k], "=") {
			k++
		}
		if k < to && ts[k].kind == tokenString && !roleWord.MatchString(r.text[ts[k].in:ts[k].out]) {
			r.literal(ts[k])
		}
	}
}

// call masks every literal in a call whose name is secret.
func (r *reader) call(ts []token, i int) {
	if ts[i].kind != tokenName || i+1 >= len(ts) || !r.is(ts[i+1], "(") || !secretCall(r.name(ts[i])) {
		return
	}
	for k, end := i+2, r.closing(ts, i+1); k < end; k++ {
		// A function given to the call, and the arguments of another call,
		// are code of their own.
		if r.is(ts[k], "=") && k+1 < end && r.is(ts[k+1], ">") || ts[k].kind == tokenName && functionWord[r.name(ts[k])] {
			stop := r.argumentEnd(ts, k, end)
			r.compared(ts, k, stop)
			k = stop
			continue
		}
		if r.is(ts[k], "(") && ts[k-1].kind == tokenName && !wrapper.MatchString(r.name(ts[k-1])) {
			k = r.closing(ts, k)
			continue
		}
		if ts[k].kind == tokenString && !(k+1 < end && r.is(ts[k+1], ":")) {
			if k >= 2 && r.is(ts[k-1], ":") && optionName(strings.Trim(r.name(ts[k-2]), "\"'")) {
				continue // issuer: '...', audience: '...'
			}
			if name := plainName(r.name(ts[i])); k == i+2 && k+1 < end && r.is(ts[k+1], ",") && strings.HasSuffix(name, "basicauth") || k+1 == end && strings.HasSuffix(name, "realm") {
				continue // the realm or the user
			}
			if s := r.text[ts[k].in:ts[k].out]; !roleWord.MatchString(s) && !ownName(s) && !(right.MatchString(s) && !credential.MatchString(r.name(ts[i]))) {
				r.literal(ts[k])
			}
		}
	}
}

var formatName = regexp.MustCompile(`(?i)format|printf`)

func formatter(r *reader, ts []token, i int) bool {
	if r.is(ts[i], "!") && i > 0 {
		i--
	}
	return ts[i].kind == tokenName && formatName.MatchString(r.name(ts[i]))
}

// joinedList reports a list at i whose elements are joined to one text.
func (r *reader) joinedList(ts []token, i int) bool {
	if !r.is(ts[i], "[") {
		return false
	}
	end := r.closing(ts, i)
	return end+2 < len(ts) && r.is(ts[end+1], ".") && r.is(ts[end+2], "join")
}

// chain is the text the literals of one expression build.
type chain struct {
	r      *reader
	pieces []piece
	lits   int
	// split marks a text that more than a "+" between two literals makes,
	// or that writes a character with an escape: the plain rules, which
	// read the code as text, do not see it whole.
	split bool
	// arguments fill in the placeholders of a formatted text.
	arguments []token
	formatted bool
}

// expression reads the operands joined from token i on and returns the
// index after them.
func (c *chain) expression(ts []token, i, end int) int {
	for i < end {
		i = c.term(ts, i, end)
		if i < end && c.r.is(ts[i], "+") {
			i++
			continue
		}
		return i
	}
	return i
}

func (c *chain) hole(start, end int) {
	c.pieces = append(c.pieces, piece{at: span{start, end}, hole: true, lit: -1})
}

func (c *chain) term(ts []token, i, end int) int {
	r := c.r
	switch {
	case ts[i].kind == tokenString:
		c.string(ts[i])
		i++
	case r.joinedList(ts, i):
		stop := r.closing(ts, i)
		c.list(ts, i+1, stop)
		i = min(stop+3, end)
		if i < end && r.is(ts[i], "(") {
			i = min(r.closing(ts, i)+1, end)
		}
		return i
	default:
		start := i
		for ; i < end; i++ {
			if ts[i].kind != tokenOther {
				continue
			}
			ch := r.text[ts[i].start]
			if ch == '(' || ch == '[' || ch == '{' {
				i = r.closing(ts, i)
				continue
			}
			if strings.IndexByte("+,;)]}", ch) >= 0 {
				break
			}
		}
		i = min(i, end)
		if i > start {
			c.hole(ts[start].start, ts[i-1].end)
			return i
		}
		return i + 1
	}
	for i < end {
		switch {
		case ts[i].kind == tokenString && ts[i-1].kind == tokenString:
			c.string(ts[i])
			i++
		case r.is(ts[i], ".") && i+2 < end && r.is(ts[i+2], "("):
			stop := r.closing(ts, i+2)
			switch name := r.name(ts[i+1]); {
			case name == "concat":
				c.split = true
				c.list(ts, i+3, stop)
			case name == "join":
				c.split = true
				for k := i + 3; k < stop; k++ {
					if r.is(ts[k], "[") || r.is(ts[k], "(") {
						c.list(ts, k+1, r.closing(ts, k))
						break
					}
				}
			case formatName.MatchString(name):
				c.arguments, c.formatted = ts[i+3:min(stop, len(ts))], true
			}
			i = min(stop+1, end)
		case r.is(ts[i], "%"):
			start := i + 1
			i = min(r.operandEnd(ts, start), end)
			c.arguments, c.formatted = ts[start:i], true
		default:
			return i
		}
	}
	return i
}

// list reads elements separated by commas as one text.
func (c *chain) list(ts []token, i, end int) {
	c.split = true
	for i < end && i < len(ts) {
		next := c.expression(ts, i, end)
		if next <= i {
			next = i + 1
		}
		for next < end && !c.r.is(ts[next], ",") {
			next++
		}
		i = next + 1
	}
}

// string adds a literal's characters.
func (c *chain) string(t token) {
	text := c.r.text
	c.lits++
	for i := t.in; i < t.out; {
		if t.holes && (text[i] == '$' || text[i] == '{') {
			if end := templateEnd(text[:t.out], i); end > i {
				c.hole(i, end)
				i = end
				continue
			}
		}
		if text[i] == '\\' && i+1 < t.out {
			n, ch := escapeOf(text[i:t.out])
			c.pieces = append(c.pieces, piece{c: ch, at: span{i, i + n}, lit: c.lits})
			if ch == '/' || ch == '@' || ch == ':' {
				c.split = true
			}
			i += n
			continue
		}
		c.pieces = append(c.pieces, piece{c: text[i], at: span{i, i + 1}, lit: c.lits})
		i++
	}
}

// escapeOf reads one escape: its length and the character it writes (a
// letter for one beyond ASCII).
func escapeOf(s string) (int, byte) {
	n := len(escapeText.FindString(s))
	if n < 2 {
		return 1, '\\'
	}
	switch s[1] {
	case 'n', 'r', 't':
		return n, ' '
	case 'x', 'u', 'U':
		if v, err := strconv.ParseUint(strings.Trim(s[2:n], "{}"), 16, 32); err == nil && v > ' ' && v < 0x80 {
			return n, byte(v)
		}
		return n, 'x'
	}
	return n, s[1]
}

// holeByte stands for a hole in the built text.
const holeByte = 0x01

func (c *chain) built() string {
	b := make([]byte, len(c.pieces))
	for i, p := range c.pieces {
		b[i] = p.c
		if p.hole {
			b[i] = holeByte
		}
	}
	return string(b)
}

// chainParameter finds a parameter of a built text; the first one may stand
// at its beginning.
var chainParameter = regexp.MustCompile(`(?:^|[?&;#])([A-Za-z_][A-Za-z0-9_.\-\[\]%]*)=`)

func (c *chain) credentials() {
	s := c.built()
	for i := 0; ; {
		k := strings.Index(s[i:], "//")
		if k < 0 {
			break
		}
		start := i + k + 2
		i = start
		if i-3 >= 0 && s[i-3] != ':' {
			continue
		}
		end, at := start, -1
		for end < len(s) && strings.IndexByte("/?# \t\n<>\"'", s[end]) < 0 {
			if s[end] == '@' {
				at = end
			}
			end++
		}
		if at < 0 {
			colon := strings.IndexByte(s[start:end], ':')
			if colon < 0 || end < len(s) || !credentialAfterColon(s[start+colon+1:end]) && !c.quotedHole(start+colon+1, end) {
				continue
			}
			at = end
		}
		from := start
		if colon := strings.IndexByte(s[start:at], ':'); colon >= 0 {
			from += colon + 1
		} else if s[start:at] == "git" {
			continue
		}
		c.zone(from, at, c.cut(start-3, at))
	}
	for _, m := range chainParameter.FindAllStringSubmatchIndex(s, -1) {
		if !SecretParameter(s[m[2]:m[3]]) || m[0] < m[2] && !parameterAt(s, m[0]) {
			continue
		}
		end := m[1]
		for end < len(s) && strings.IndexByte("&;# \t\n<>\"'", s[end]) < 0 {
			end++
		}
		c.zone(m[1], end, c.cut(m[0], m[1]))
	}
}

// quotedHole reports a hole with a literal in it.
func (c *chain) quotedHole(from, to int) bool {
	for _, p := range c.pieces[from:to] {
		if p.hole && strings.ContainsAny(c.r.text[p.at.start:p.at.end], "\"'`") {
			return true
		}
	}
	return false
}

// cut reports that the pieces that make a credential's place known (the
// scheme, a parameter's name) stand in more than one literal.
func (c *chain) cut(from, to int) bool {
	from = max(from, 0)
	if name := strings.IndexByte(c.built()[from:to], ':'); name >= 0 && to-from > 3 {
		to = min(to, from+name+3)
	}
	for i := from + 1; i < to; i++ {
		if c.pieces[i].lit != c.pieces[from].lit {
			return true
		}
	}
	return false
}

// zone masks what stands where a credential does in the built text: its
// literal characters, and the literals the code fills it in with.
func (c *chain) zone(from, to int, cut bool) {
	if from >= to {
		return
	}
	simple := !c.split && !cut
	for _, p := range c.pieces[from:to] {
		simple = simple && !p.hole && p.at.end-p.at.start == 1
	}
	text := make([]byte, 0, to-from)
	for _, p := range c.pieces[from:to] {
		if !p.hole {
			text = append(text, p.c)
		}
	}
	if c.formatted {
		if m := chainPlaceholder.FindStringSubmatch(string(text)); m != nil {
			c.filled(m[1] + m[2])
			return
		}
	}
	if placeholder.MatchString(string(text)) && placeholder.ReplaceAllString(string(text), "") == "" {
		return
	}
	for i := from; i < to; {
		p := c.pieces[i]
		if p.hole {
			inner := tokens(c.r.text, p.at.start, p.at.end)
			if strings.HasPrefix(c.r.text[p.at.start:p.at.end], "${") || strings.HasPrefix(c.r.text[p.at.start:p.at.end], "{") {
				inner = tokens(c.r.text, strings.IndexByte(c.r.text[p.at.start:], '{')+p.at.start+1, p.at.end-1)
			}
			c.r.literals(inner, 0, len(inner), false)
			i++
			continue
		}
		end := i + 1
		for end < to && !c.pieces[end].hole && c.pieces[end].lit == p.lit {
			end++
		}
		if !simple {
			c.r.mask(p.at.start, c.pieces[end-1].at.end)
		}
		i = end
	}
}

// chainPlaceholder is a placeholder of a formatted text, with its name.
var chainPlaceholder = regexp.MustCompile(`%\(([A-Za-z_][A-Za-z0-9_]*)\)[sdr]|%[sdvqr]|\{([A-Za-z_][A-Za-z0-9_]*)?[^{}]*\}`)

// filled masks the literals that fill a placeholder in: the one given to
// its name, or all of them.
func (c *chain) filled(name string) {
	r := c.r
	if name != "" {
		for i := 0; i+2 < len(c.arguments); i++ {
			t := c.arguments[i]
			if r.name(t) == name || t.kind == tokenString && r.text[t.in:t.out] == name {
				if op := r.name(c.arguments[i+1]); op == "=" || op == ":" {
					r.operand(c.arguments, i+2, r.operandEnd(c.arguments, i+2))
					return
				}
			}
		}
	}
	r.operand(c.arguments, 0, len(c.arguments))
}
