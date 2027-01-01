package secretclass

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf16"
)

// nameEnds are the last words of a name that says something about a secret,
// for the source view, which shows a value rather than hide an ordinary one.
var nameEnds = regexp.MustCompile(`(?i)(?:type|name|id|count|length|reset|expires|limit|method|methods|delete|storage(?:_?key)?|storage|prefix|suffix|algorithm|alg|algs|header|path|url|uri|endpoint|route|field|label|placeholder|error|message|msg|title|text|hint|status|state|kind|mode|scope|scopes|env|var|supported|enabled|required|file|dir|style|class|icon|selector|template|regex|pattern|format|issuer|audience|short|description|help|usage|input|form|page|button|link|event|action|cookie|table|column|size|version|source|provider|service|role|user|users|secs|seconds|minutes|hours|days|ttl|in|at|digest|sha[0-9]*|commit)s?$`)

// shownSecretName reports a name whose literal the source view hides.
func shownSecretName(name string) bool {
	return SecretWord(name) && (!nameEnds.MatchString(name) || secretID(name))
}

// variableName is the name of an environment variable or setting.
var variableName = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)

// ordinaryValue is a value of a form no credential has: the name of a
// secret (access_token, new-password), a property (limits.password), a
// version, a path, an empty list, and the values of fetch's credentials.
var ordinaryValue = regexp.MustCompile(`(?i)^(?:read|write|none|string|number|boolean|object|undefined|include|same-origin|omit|[~^v]?[0-9]+\.[0-9.]+[0-9a-z.+-]*|[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|\.{0,2}/[A-Za-z0-9_./-]*|[\[{][\]}])$`)

// wordsOnly is a name written with separators.
var wordsOnly = regexp.MustCompile(`^[A-Za-z]+(?:[_-][A-Za-z]+)+$`)

// shownValue reports a value that is no credential, whatever its name: a
// secret word itself, a word in a script no credential is written in, the
// name of a variable, or an ordinaryValue.
func shownValue(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return true
		}
	}
	plain := plainName(value)
	if ordinaryValue.MatchString(value) || wordsOnly.MatchString(value) && NamesSecret(value) || strings.Contains(plain, "abcdefghijk") || secretNames[plain] || plain == "bearer" || variableName.MatchString(value) {
		return true
	}
	for _, r := range secretRoots {
		if plain == r || plain == r+"s" {
			return true
		}
	}
	return false
}

// translationFolder finds the folders that hold nothing but the words of a
// user interface.
var translationFolder = regexp.MustCompile(`(?i)(?:^|/)(?:locales?|i18n|translations?)/`)

// wordFolder finds folders that hold such words or code: a chat has a module
// messages, a compiler a package lang. Only a file named after a language
// counts there.
var wordFolder = regexp.MustCompile(`(?i)(?:^|/)(?:messages?|langs?|languages?)/`)

// languageFile finds a file named after a language: de.json, pt-BR.yml, and
// in a wordFolder also de.ts or de.properties.
var languageFile = regexp.MustCompile(`^(?:.*/)?([A-Za-z]{2})(?:[-_][A-Za-z]{2,4})?\.(json|ya?ml|[cm]?[jt]s|php|py|properties|po)$`)

// languages are the two-letter codes of ISO 639-1. Other names of two letters
// are no languages (ci.yml, db.yml, qa.yml), so their files are read as
// configuration.
var languages = func() map[string]bool {
	out := map[string]bool{}
	for _, code := range strings.Fields(`aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs
		ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv
		ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku
		kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny
		oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv
		sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu`) {
		out[code] = true
	}
	return out
}()

// translation says whether a file holds the words of a user interface, whose
// lines name passwords without holding one. A file in a folder with a leading
// dot (.github, .circleci) never does.
func translation(file string) bool {
	if translationFolder.MatchString(file) {
		return true
	}
	m := languageFile.FindStringSubmatch(file)
	if m == nil || !languages[strings.ToLower(m[1])] || strings.HasPrefix(file, ".") || strings.Contains(file, "/.") {
		return false
	}
	return m[2] == "json" || m[2] == "yaml" || m[2] == "yml" || wordFolder.MatchString(file)
}

// variableLine is a line of a YAML file that gives a name in the form of an
// environment variable a value (DB_PASSWORD: x). A file named after a language
// can still be a deployment file, and translations are not named like this.
var variableLine = regexp.MustCompile(`^\s*(?:-\s+)?["']?[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+["']?\s*:`)

// secretDefault finds the default of a parameter, option or column whose
// name stands earlier on the line.
var secretDefault = regexp.MustCompile("(?i)default[a-z_]*[\"']?(?:\\s*[(=:]\\s*|\\s+)(\"[^\"]*\"|'[^']*'|`[^`]*`)")

// secretPair finds the value written after the quoted name it belongs to,
// past the short name of a flag: getenv("API_TOKEN", "x"),
// StringP("token", "t", "x").
var secretPair = regexp.MustCompile("(?i)(?:env|flag|string|option|argument|arg|default|query|param|header|set|get|add)[a-z]*\\s*(?:\\(|\\[|&)*\\s*[\"'`]-{0,2}([A-Za-z_][A-Za-z0-9_-]*)(?: <[^>]*>)?[\"'`]\\s*,\\s*(?:[\"']-?[A-Za-z]?[\"']\\s*,\\s*)?(\"[^\"\\s/]*\"|'[^'\\s/]*'|`[^`\\s/]*`)")

// authCall finds the arguments of a basic or bearer authentication call, and
// a user:password text given as auth.
var authCall = regexp.MustCompile("(?i)(?:(?:basic|bearer)_?auth\\s*\\(|\\bauth\\s*=\\s*\\()([^)]*)\\)|\\bauth\\s*[:=]\\s*(\"[^\":]*:[^\"/]*\"|'[^':]*:[^'/]*')")

var identifierText = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_-]*`)

// configFile finds the files whose lines give a name a value without
// quotes.
var configFile = regexp.MustCompile(`(?i)(?:^|/)(?:\.env[^/]*|[^/]*\.env|[^/]*\.(?:properties|ini|cfg|conf|cnf|toml|ya?ml|npmrc|pypirc|netrc)|(?:[^/]*\.)?(?:docker|container)file(?:\.[^/]*)?|procfile|makefile|\.npmrc|\.pypirc)$`)

var (
	// configValue is a line that gives a name a value: name=value,
	// name: value.
	configValue = regexp.MustCompile(`^\s*(?:-\s+)?(?:(?:export|ENV|ARG|set)\s+)?["']?([A-Za-z_][A-Za-z0-9_.\-\[\]]*)["']?\s*(?:=|:\s|:$)\s*(.*)$`)
	// envPair is a Dockerfile's older form: ENV NAME value.
	envPair = regexp.MustCompile(`(?i)^\s*ENV\s+([A-Za-z_][A-Za-z0-9_]*)[ \t]+(\S.*)$`)
	// configPart is name=value inside a line, such as a command's option.
	configPart = regexp.MustCompile(`(?:^|[\s"'\[,])-{0,2}([A-Za-z_][A-Za-z0-9_.\-]*)=([^\s"',\]]+)`)
	// pemBegin starts a private key; a certificate and a public key are no
	// secrets.
	pemBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
)

// maxBlock is the most lines a block of a key or certificate has.
const maxBlock = 200

// blockLine is a line of such a block, also as code writes it.
var blockLine = regexp.MustCompile("^[A-Za-z0-9+/=\"'`,\\\\:\\s-]*$")

// checksum starts the checksum of a package in a lock file.
var checksum = regexp.MustCompile(`^(?:sha(?:1|256|384|512)-|h1:)`)

// HideLines returns lines from to to (from 1, inclusive) of a source file as
// they may be shown: the characters of a credential the rules of this
// package find become "*". lines may go on after to, so that the end of a
// key's block is seen. Every line keeps its length in UTF-16 units, so
// every column stays right.
func HideLines(file string, lines []string, from, to int) []string {
	out := []string{}
	hideLines(file, lines, to, func(i int) bool { return i >= from }, func(_ int, text string) { out = append(out, text) }, nil)
	return out
}

// CleanLines remembers lines that hold nothing to hide: most lines of a
// repository stand in it many times. The zero value is ready.
type CleanLines struct{ known map[string]bool }

// maxClean bounds the lines remembered.
const maxClean = 1 << 16

// HideLines is HideLines for all lines of a file. It is not safe for two callers at
// once.
func (c *CleanLines) HideLines(file string, lines []string) []string {
	if c.known == nil || len(c.known) >= maxClean {
		c.known = map[string]bool{}
	}
	out := make([]string, 0, len(lines))
	hideLines(file, lines, len(lines), func(int) bool { return true }, func(_ int, text string) { out = append(out, text) }, c.known)
	return out
}

// HideLinesAt is HideLines for single lines: at holds their numbers (from
// 1) in ascending order. The text search masks the lines it may show this
// way, without masking the whole file.
func HideLinesAt(file string, lines []string, at []int) []string {
	out := make([]string, 0, len(at))
	if len(at) == 0 {
		return out
	}
	hideLines(file, lines, at[len(at)-1], func(i int) bool { return len(out) < len(at) && at[len(out)] == i }, func(_ int, text string) { out = append(out, text) }, nil)
	return out
}

// hideLines walks lines 1 to to, which it reads to know where the block of
// a key starts and ends, and gives the masked text of each line wanted.
func hideLines(file string, lines []string, to int, wanted func(i int) bool, give func(i int, text string), clean map[string]bool) {
	config, words := configFile.MatchString(file), translation(file)
	pem, certificate := false, false
	// A header alone, as code that writes or checks one holds it, starts no
	// block.
	block := func(i int) bool {
		for k := i; k < len(lines) && k < i+maxBlock; k++ {
			if strings.Contains(lines[k], "-----END ") {
				return true
			}
		}
		return false
	}
	for i := 1; i <= to && i <= len(lines); i++ {
		line := lines[i-1]
		if (pem || certificate) && !blockLine.MatchString(line) {
			pem, certificate = false, false
		}
		begins := strings.Contains(line, "-----BEGIN ") && pemBegin.MatchString(line)
		ends := strings.Contains(line, "-----END ")
		if wanted(i) {
			switch {
			case certificate:
				give(i, line)
			case pem && !ends && !begins:
				give(i, hideSpans(line, []span{{len(line) - len(strings.TrimLeft(line, " \t")), len(line)}}))
			case words && !(config && variableLine.MatchString(line)):
				give(i, hideLine(line, false))
			case config:
				give(i, HideLine(hideConfig(line)))
			case clean[line]:
				give(i, line)
			default:
				text := HideLine(line)
				if clean != nil && text == line && len(clean) < maxClean {
					clean[strings.Clone(line)] = true
				}
				give(i, text)
			}
		}
		if strings.Contains(line, "-----BEGIN CERTIFICATE-----") || strings.Contains(line, "-----BEGIN PUBLIC KEY-----") {
			certificate = block(i)
		}
		if ends {
			certificate = false
		}
		if begins || ends {
			pem = begins && !ends && block(i)
		}
	}
}

// hideConfig hides the value a line of a configuration file gives a secret
// name, to the end of the line.
func hideConfig(line string) string {
	secret := func(name string) bool {
		if k := strings.LastIndexByte(name, '.'); k >= 0 {
			name = name[k+1:]
		}
		return shownSecretName(name) && !strings.HasSuffix(strings.ToLower(name), "auth")
	}
	shown := func(value string) bool {
		value = strings.Trim(value, "\"'")
		return value == "" || value == "|" || value == ">" || value[0] == '[' || value[0] == '{' || value[0] == '*' || value[0] == '&' || value[0] == '!' && strings.Contains(value, " ") ||
			strings.Contains(value, "{{") || NoMaterial("", value) || shownValue(value) || placeholder.ReplaceAllString(value, "") == ""
	}
	var found []span
	m := configValue.FindStringSubmatchIndex(line)
	if m == nil {
		m = envPair.FindStringSubmatchIndex(line)
	}
	if m != nil && secret(line[m[2]:m[3]]) {
		value := strings.TrimRight(line[m[4]:m[5]], " \t\r")
		if !shown(value) {
			found = append(found, span{m[4], m[4] + len(value)})
		}
	}
	for _, m := range configPart.FindAllStringSubmatchIndex(line, -1) {
		if value := line[m[4]:m[5]]; secret(line[m[2]:m[3]]) && !shown(value) {
			found = append(found, span{m[4], m[5]})
		}
	}
	return hideSpans(line, found)
}

func hideSpans(line string, spans []span) string {
	if len(spans) == 0 {
		return line
	}
	var b strings.Builder
	for i, r := range line {
		hidden := false
		for _, s := range spans {
			hidden = hidden || i >= s.start && i < s.end
		}
		if !hidden {
			b.WriteRune(r)
			continue
		}
		b.WriteString(strings.Repeat("*", max(1, utf16.RuneLen(r))))
	}
	return b.String()
}

// sqlKey is the start of a key clause: KEY (`id`.
var sqlKey = regexp.MustCompile("(?i)\\bkey\\s*[A-Za-z0-9_`\"]*\\s*\\([^)]*$")

// goPseudoVersion is a version of a Go module without a tag.
var goPseudoVersion = regexp.MustCompile(`-(?:0\.)?[0-9]{14}-[0-9a-f]{12}$`)

// HideLine is HideLines for one line of a program.
func HideLine(line string) string { return hideLine(line, true) }

// signs are what a line must hold for a rule of hideLine to find anything in
// it. They rule out most expressions on most lines at a tenth of their cost:
// the text search masks every line it may show.
type signs struct {
	parameter bool // an "=" and what starts a parameter of an address
	// equals, comma, placeholder ("${") and userAt ("@" and "(") are characters of the line.
	equals, comma, placeholder, userAt bool
	// webhook and token say that the beginning of a webhook's address or of a
	// known token stands in the line.
	webhook, token bool
	// password says that the line holds password, passwd or pwd, secretName
	// that it may hold a secret name, both with separators and case ignored.
	password, secretName bool
	// auth says that it holds auth.
	auth bool
}

// webhookSigns and tokenSigns are texts of which every match of webhook and
// of tokenText holds one.
var (
	webhookSigns = []string{"hooks.slack.com/", "/webhooks/", "/services/", "/bot", "api.telegram.org/"}
	tokenSigns   = []string{"sk-", "sk_", "pk_live_", "rk_live_", "whsec_", "ghp_", "gho_", "ghs_", "github_pat_", "glpat-", "xox", "AKIA", "ASIA", "AIza", "ya29.", "eyJ"}
	// nameSigns hold a part of every name SecretWord takes: secretRoots,
	// secretWords and the keys of keyQualifiers.
	nameSigns = []string{"pass", "pwd", "secret", "token", "credential", "signature", "hmac", "jwt", "apikey", "accesskey", "private", "authkey", "appkey", "licensekey", "subscriptionkey",
		"signingkey", "encryptionkey", "sessionkey", "masterkey", "authorization", "dsn", "salt", "otp"}
)

func holdsOne(text string, of []string) bool {
	for _, s := range of {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// signsByStart are nameSigns by their first letter.
var signsByStart = func() (out [256][]string) {
	for _, s := range nameSigns {
		out[s[0]] = append(out[s[0]], s)
	}
	return out
}()

// holdsNameSign is holdsOne for nameSigns, in one pass.
func holdsNameSign(text []byte) bool {
	for i := 0; i+2 < len(text); i++ {
		for _, s := range signsByStart[text[i]] {
			if text[i+1] == s[1] && len(text)-i >= len(s) && string(text[i:i+len(s)]) == s {
				return true
			}
		}
	}
	return false
}

func lineSigns(line string) signs {
	if strings.Contains(line, "\u017f") || strings.Contains(line, "\u212a") {
		// The two letters that case folding makes equal to s and k.
		return signs{true, true, true, true, true, true, true, true, true, true}
	}
	var room [256]byte
	plain := plainText(room[:0], line)
	return signs{
		equals: strings.IndexByte(line, '=') >= 0, parameter: strings.IndexByte(line, '=') >= 0 && strings.ContainsAny(line, "?&;#\\"), comma: strings.IndexByte(line, ',') >= 0, placeholder: strings.Contains(line, "${"),
		userAt:  strings.IndexByte(line, '@') >= 0 && strings.IndexByte(line, '(') >= 0,
		webhook: holdsOne(line, webhookSigns), token: holdsOne(line, tokenSigns),
		password: bytes.Contains(plain, []byte("passw")) || bytes.Contains(plain, []byte("pwd")), secretName: holdsNameSign(plain), auth: bytes.Contains(plain, []byte("auth")),
	}
}

// CallCredentials are the byte ranges of the literals a line gives to a call
// that takes a credential by its name: requireToken("x"), basicAuth(...).
// Roles, rights and names are none.
func CallCredentials(line string) [][2]int {
	var out [][2]int
	for _, s := range credentials(line, true, true) {
		out = append(out, [2]int{s.start, s.end})
	}
	return out
}

// Wordlike reports a text of letters that follow each other as in words.
func Wordlike(text string) bool { return words(text) }

// NameSign reports a text that may hold a name SecretWord takes; every other
// text holds none.
func NameSign(text string) bool { return lineSigns(text).secretName }

// plainText is plainName without the decoding: the letters and digits of a
// line in lower case.
func plainText(out []byte, line string) []byte {
	for i := 0; i < len(line); i++ {
		if c := line[i] | 0x20; c >= 'a' && c <= 'z' || line[i] >= '0' && line[i] <= '9' {
			out = append(out, c)
		}
	}
	return out
}

// all are the matches of a rule in a line, none when its sign is missing.
func (signs) all(sign bool, rule *regexp.Regexp, line string) [][]int {
	if !sign {
		return nil
	}
	return rule.FindAllStringSubmatchIndex(line, -1)
}

// hideLine hides the credentials of a line; names says whether a literal
// counts because of the name it is given to.
func hideLine(line string, names bool) string {
	if len(line) < minToken && !strings.ContainsAny(line, "=:\"'`@/") {
		return line // no name is given a value, and no token is this short
	}
	var hidden []bool
	hide := func(start, end int) {
		if start >= end {
			return
		}
		if hidden == nil {
			hidden = make([]bool, len(line))
		}
		keep := placeholder.FindAllStringIndex(line[start:end], -1)
		for i := start; i < end; i++ {
			for len(keep) > 0 && start+keep[0][1] <= i {
				keep = keep[1:]
			}
			if len(keep) > 0 && start+keep[0][0] <= i || strings.IndexByte("\"'`+ \t", line[i]) >= 0 {
				continue
			}
			hidden[i] = true
		}
	}
	inner := func(start, end int) {
		if end-start > 2 && !NoMaterial("", line[start+1:end-1]) && !shownValue(line[start+1:end-1]) {
			hide(start+1, end-1)
		}
	}
	after := -1
	for i := 0; ; {
		k := strings.Index(line[i:], "//")
		if k < 0 {
			break
		}
		start := i + k + 2
		i = start
		if start < 3 || line[start-3] != ':' {
			continue // a comment (//go:build), or a path
		}
		end, at := authorityEnd(line, start, false)
		if at < 0 {
			if colon := strings.IndexByte(line[start:end], ':'); colon >= 0 && credentialAfterColon(line[start+colon+1:end]) {
				if _, at = authorityEnd(line, start, true); at < 0 {
					at = end
				}
			}
		}
		if at < 0 || line[start:at] == "git" {
			continue
		}
		from := start
		if colon := strings.IndexByte(line[start:at], ':'); colon >= 0 {
			from += colon + 1
		}
		if positionalPart.MatchString(line[from:at]) {
			if k := strings.IndexAny(line[end:], "\"'`"); k >= 0 {
				after = end + k + 1
			}
		}
		hide(from, at)
	}
	has := lineSigns(line)
	for _, m := range has.all(has.parameter, parameterStart, line) {
		if !parameterAt(line, m[0]) {
			continue
		}
		end := m[1]
		for end < len(line) && strings.IndexByte("&;#<>\\ \t", line[end]) < 0 {
			if line[end] == '"' || line[end] == '\'' || line[end] == '`' {
				join := concatenation.FindString(line[end:])
				if join == "" {
					break
				}
				end += len(join)
				continue
			}
			end++
		}
		value := line[m[1]:end]
		if SecretParameter(line[m[2]:m[3]]) && !NoMaterial("", value) || looksSecret(value) {
			hide(m[1], end)
		}
	}
	for _, m := range has.all(has.placeholder, defaultValue, line) {
		if value := line[m[4]:m[5]]; shownSecretName(line[m[2]:m[3]]) && !shownValue(value) && !strings.ContainsAny(value, "\"'`") {
			hide(m[4], m[5])
		}
	}
	for _, m := range has.all(has.webhook, webhook, line) {
		if m[5] == len(line) || line[m[5]] != '/' || strings.Contains(line[m[2]:m[3]], "bot") {
			hide(m[4], m[5])
		}
	}
	PathTokens(line, func(start, end int) {
		if strings.Contains(line[:start], "files.pythonhosted.org/") {
			return // the digest of a package
		}
		if len(line[start:end]) >= longHex && hexText.MatchString(line[start:end]) && strings.LastIndexAny(line[:start], "\"'`") > strings.LastIndexByte(line[:start], ' ') {
			hide(start, end)
		}
	})
	if has.equals && has.password && connectionPart.MatchString(line) {
		for _, m := range connectionPassword.FindAllStringSubmatchIndex(line, -1) {
			if !strings.HasSuffix(line[m[6]:m[7]], ",") && !strings.HasSuffix(line[m[6]:m[7]], ")") {
				hide(m[6], m[7])
			}
		}
	}
	for _, m := range has.all(has.userAt, connectionUser, line) {
		hide(m[0]+strings.IndexByte(line[m[0]:], ':')+1, m[0]+strings.LastIndexByte(line[m[0]:m[1]], '@'))
	}
	for _, m := range has.all(has.password, sqlPassword, line) {
		inner(m[0]+strings.IndexByte(line[m[0]:], '\''), m[1])
	}
	for _, m := range has.all(has.token, tokenText, line) {
		if knownToken(line[m[0]:m[1]]) {
			hide(m[0], m[1])
		}
	}
	for i := 0; i < len(line); {
		end := i
		if (line[i] == 's' || line[i] == 'h') && checksum.MatchString(line[i:]) {
			for end < len(line) && (pieceChar(line[end]) || line[end] == '/' || line[end] == ':') {
				end++
			}
			i = end + 1
			continue
		}
		for end < len(line) && (pieceChar(line[end]) || line[end] == ':') {
			end++
		}
		if end-i >= minToken && !strings.HasPrefix(line[i:end], "sha") && !strings.HasPrefix(line[i:end], "h1:") && !strings.HasPrefix(line[i:end], "0x") && !goPseudoVersion.MatchString(line[i:end]) && !contentHash(line, i, end) && !strings.Contains(strings.ToLower(line[i:end]), "abcdefghijk") && looksRandom(line[i:end]) {
			hide(i, end)
		}
		i = end + 1
	}
	for _, f := range credentials(line, true, false) {
		if !names {
			break
		}
		if text := line[f.start:f.end]; strings.ContainsAny(text, " \t/") || sqlKey.MatchString(line[:f.start]) {
			continue // a sentence, a path or a column of a key
		}
		hide(f.start, f.end)
	}
	if !names {
		return hideSpans(line, hiddenSpans(hidden))
	}
	for _, m := range has.all(has.secretName, secretDefault, line) {
		for _, name := range identifierText.FindAllString(line[:m[0]], -1) {
			if shownSecretName(strings.TrimLeft(name, "-")) {
				inner(m[2], m[3])
				break
			}
		}
	}
	for _, m := range has.all(has.secretName && has.comma, secretPair, line) {
		if shownSecretName(line[m[2]:m[3]]) && !shownValue(line[m[4]+1:m[5]-1]) {
			inner(m[4], m[5])
		}
	}
	for _, m := range has.all(has.auth, authCall, line) {
		if m[2] < 0 {
			inner(m[4]+strings.IndexByte(line[m[4]:], ':'), m[5])
		} else if literals := quotedLiteral.FindAllStringIndex(line[m[2]:m[3]], -1); len(literals) > 0 {
			for k, l := range literals {
				before := strings.TrimRight(line[m[2]:m[2]+l[0]], " \t")
				named := strings.HasSuffix(before, ":")
				if named && optionName(strings.Trim(before[strings.LastIndexAny(before, " \t{,(")+1:len(before)-1], "\"'`")) {
					continue
				}
				if named || k == len(literals)-1 {
					inner(m[2]+l[0], m[2]+l[1])
				}
			}
		}
	}
	if after >= 0 {
		for _, m := range quotedLiteral.FindAllStringIndex(line[after:], -1) {
			inner(after+m[0], after+m[1])
		}
	}
	return hideSpans(line, hiddenSpans(hidden))
}

// hiddenSpans turns marked bytes into ranges.
func hiddenSpans(hidden []bool) []span {
	var out []span
	for i := 0; i < len(hidden); i++ {
		if !hidden[i] {
			continue
		}
		start := i
		for i < len(hidden) && hidden[i] {
			i++
		}
		out = append(out, span{start, i})
	}
	return out
}

// looksRandom is looksSecret for a line of source, where a text stands
// without the address that would say what it is: a hash and a name without a
// digit are shown.
func looksRandom(s string) bool {
	return strings.ContainsAny(s, "0123456789") && !hexOnly.MatchString(s) && looksSecret(s)
}

// hexOnly is a text of hexadecimal characters alone, or behind a name.
var hexOnly = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+[-_:=])?(?:sha[0-9]+:)?(?:[0-9a-f]+|[0-9A-F]+)$`)

// GivenName reports a name whose literal is a credential, as the source view
// decides: a secret word, unless the name says something about the secret
// (token_type, passwordField). The security facts (package secretplaces) read
// names by the same rule.
func GivenName(name string) bool { return shownSecretName(name) }

// OrdinaryText reports a value of a form no credential in code has: the name
// of a secret, a property, a version, a path or a word of another script.
func OrdinaryText(value string) bool { return shownValue(value) }

// RandomText reports a text that is not made of words (SEC-4, or a long
// hexadecimal text).
func RandomText(value string) bool { return looksSecret(value) }
