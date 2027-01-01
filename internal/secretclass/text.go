package secretclass

import (
	"net/url"
	"regexp"
	"strings"
)

// Text written in code (ADR 0122). A URL in source text may carry a
// credential in three places: its user information, a query or fragment
// value, and a path segment. The first two never decide a link, so
// MaskURLText removes them as soon as a pass reads the text; a path
// segment may decide one, so it is masked by MaskPathTokens only once
// every link is made.

// MaskURLText removes the credentials of URL text written in code (a
// call's URL expression, an origin, a message quoting one): the user
// information of a URL is dropped, and the literal value of a secret query
// or fragment parameter, or a random-looking one of any parameter, becomes
// {redacted}. Parts the code fills in at run time (${token}, {token}) are
// no literal and stay; literals that fill a positional placeholder of
// such a part ("https://u:%s@h" % "pw") become {redacted}. Ordinary text
// is returned unchanged, and masked text is not changed again.
func MaskURLText(text string) string {
	text = maskCredentials(text, false)
	if strings.IndexByte(text, '=') < 0 && strings.IndexByte(text, '@') < 0 && !strings.Contains(text, "//") && strings.IndexByte(text, '#') < 0 && !strings.Contains(text, "assword") && !strings.Contains(text, "ASSWORD") && !strings.Contains(text, "${") && !strings.Contains(text, "-u") {
		return text
	}
	text = defaultValue.ReplaceAllStringFunc(text, func(m string) string {
		p := defaultValue.FindStringSubmatch(m)
		if !SecretParameter(p[1]) || NoMaterial("", p[2]) || p[2] == Redacted || strings.ContainsAny(p[2], "'\"`") {
			return m
		}
		return "${" + p[1] + ":" + Redacted + "}"
	})
	positional := -1
	text = maskUserInfo(text, &positional)
	text = maskParameters(text, &positional)
	text = maskConnectionString(text)
	if positional >= 0 {
		text = maskPositional(text, positional)
	}
	return text
}

// maskCredentials replaces the literals of a code expression that hold a
// credential.
func maskCredentials(text string, calls bool) string {
	spans := credentials(text, false, calls)
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, s := range spans {
		b.WriteString(text[last:s.start])
		b.WriteString(Redacted)
		last = s.end
	}
	b.WriteString(text[last:])
	return b.String()
}

// StoredText is a code expression as a record holds it. A declaration in
// graphvein.yaml names an expression by its stored text, so a link pass
// compares it with the stored text of the code's own.
func StoredText(text string) string {
	return MaskPathTokens(MaskTokens(MaskURLText(MaskPair(text))), nil)
}

// MaskCalls is MaskURLText for a text that names calls, such as a route's
// middleware or a diagnostic: every literal in a call whose name holds a
// secret word (basicAuth, requireToken) is masked too.
func MaskCalls(text string) string { return MaskURLText(maskCredentials(text, true)) }

// defaultValue is a placeholder with a default: ${api.token:value}.
var defaultValue = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_.-]*):-?([^{}?+:\[(][^{}]*)\}`)

// concatenation is a break between two adjacent string literals: "a" + "b",
// "a" "b".
var concatenation = regexp.MustCompile("^[\"'`]\\s*\\+?\\s*[A-Za-z]{0,2}[\"'`]")

// placeholder is a part of a literal the code fills in at run time.
var placeholder = regexp.MustCompile(`\$\{[^{}"'` + "`" + `]*\}|\{[^{}"'` + "`" + `]*\}|%\([A-Za-z_][A-Za-z0-9_]*\)[sdr]|%[sdvq]|\$[A-Za-z_][A-Za-z0-9_]*|\$\([^()"'` + "`" + `]*\)|<[A-Za-z_ -]+>`)

// positionalPart is a placeholder that names nothing: the value is an
// argument written after the text.
var positionalPart = regexp.MustCompile(`%[sdvq]|\{[0-9]*\}`)

// templateEnd returns the end of a balanced ${...} or {...} that starts at
// i, or i when none does.
func templateEnd(text string, i int) int {
	j := i
	if text[j] == '$' {
		j++
	}
	if j >= len(text) || text[j] != '{' {
		return i
	}
	depth := 0
	for ; j < len(text); j++ {
		switch text[j] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return j + 1
			}
		}
	}
	return i
}

// authorityEnd scans the authority that starts at i: end is where it ends,
// at the offset of its last "@" (-1 for none). Adjacent literals joined in
// the text are read as one; with loose, a slash, "?" or "#" does not end it
// (a password written unescaped).
func authorityEnd(text string, i int, loose bool) (end, at int) {
	at = -1
	for i < len(text) {
		c := text[i]
		if c == '$' || c == '{' {
			if e := templateEnd(text, i); e > i {
				i = e
				continue
			}
		}
		if c == '@' {
			at = i
		}
		if c == '"' || c == '\'' || c == '`' {
			m := concatenation.FindString(text[i:])
			if m == "" {
				break
			}
			i += len(m)
			continue
		}
		if c <= ' ' || c == '<' || c == '>' || c == '\\' || !loose && (c == '/' || c == '?' || c == '#') {
			break
		}
		i++
	}
	return i, at
}

// maskUserInfo drops the user information of every URL in the text.
func maskUserInfo(text string, positional *int) string {
	if !strings.Contains(text, "//") {
		return text
	}
	var b strings.Builder
	last := 0
	for i := 0; ; {
		k := strings.Index(text[i:], "//")
		if k < 0 {
			break
		}
		start := i + k + 2
		schemed := i+k > 0 && text[i+k-1] == ':'
		i = start
		if !schemed && i-2 > 0 && !strings.ContainsRune("\"'`(= ", rune(text[i-3])) {
			continue
		}
		end, at := authorityEnd(text, start, false)
		if at < 0 && schemed {
			colon := strings.IndexByte(text[start:end], ':')
			if colon < 0 || !credentialAfterColon(text[start+colon+1:end]) {
				continue
			}
			// A password holding a raw "/", "?" or "#" ends the
			// authority early; the "@" after it still marks user
			// information.
			if _, at = authorityEnd(text, start, true); at < 0 {
				// The "@" stands in another literal or is not written:
				// the text after the colon is no port.
				b.WriteString(text[last : start+colon+1])
				b.WriteString(Redacted)
				last, i = end, end
				continue
			}
		}
		if at < 0 || !schemed && !strings.Contains(text[start:at], ":") {
			continue
		}
		info := text[start:at]
		if info == Redacted {
			// As earlier versions stored it. What the user information
			// was is lost: it may have held a placeholder.
			if *positional < 0 && (formatted.MatchString(text[at:]) || strings.Contains(text[:start], "Sprintf(") || strings.Contains(text[:start], "format!(")) {
				*positional = b.Len() + start - last
			}
		} else if filledIn(info) {
			if positionalPart.MatchString(info) && *positional < 0 {
				*positional = b.Len() + at - last
			}
			i = at
			continue
		}
		b.WriteString(text[last:start])
		last, i = at+1, at+1
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// formatted finds a literal that is formatted with the values after it.
var formatted = regexp.MustCompile("^[^\"'`]*[\"'`]\\s*(?:%|\\.format\\()")

// credentialAfterColon reports text after an authority's colon that is
// neither a port nor filled in by the code.
func credentialAfterColon(s string) bool {
	// Some drivers write parameters after the port (db:1433;user=app).
	s, _, _ = strings.Cut(s, ";")
	// A port ends where no character of a password follows, such as a word
	// in another script.
	if n := len(s) - len(strings.TrimLeft(s, "0123456789")); n > 0 && n < len(s) && strings.IndexByte("-._~%!$&'()*+,;=@", s[n]) < 0 && (s[n] >= 0x80 || !isLetter(s[n])) {
		return false
	}
	if s == "" || strings.Trim(s, "0123456789") == "" || strings.Contains(strings.ToLower(s), "port") || s[0] == ':' {
		return false
	}
	return !strings.ContainsAny(s, "\"'`${}%*[]():,+")
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// filledIn reports user information without a literal secret: placeholders
// only, or the fixed user of Git's SSH addresses.
func filledIn(info string) bool {
	if info == "git" {
		return true
	}
	rest := placeholder.ReplaceAllString(info, "")
	if rest == info {
		return false
	}
	user, password, _ := strings.Cut(rest, ":")
	// A literal user name before a filled-in password is no secret.
	return password == "" && !strings.ContainsAny(user, "\"'`") && !looksSecret(user)
}

// parameterStart finds "?name=", "&name=", ";name=" and "#name=", with "&"
// also as JSON and HTML write it.
var parameterStart = regexp.MustCompile(`(?:[?&;#]|\\u0026|&amp;)([A-Za-z_][A-Za-z0-9_.\-\[\]%]*)=`)

// queryStart finds the first parameter of a query.
var queryStart = regexp.MustCompile(`\?[A-Za-z_][A-Za-z0-9_.\-\[\]]*=`)

// pathBefore is a URL path before a parameter of a segment (/api;token=x).
var pathBefore = regexp.MustCompile(`^/[^\s(){}=]*$`)

// parameterAt reports that the separator at i stands in a URL or a
// connection string: ";name=" and "&&name=" are also what assignments in
// code without spaces look like.
func parameterAt(text string, i int) bool {
	switch text[i] {
	case '&':
		return i == 0 || text[i-1] != '&'
	case ';':
		before := text[strings.LastIndexAny(text[:i], "\"'`")+1 : i]
		return strings.Contains(before, "://") || pathBefore.MatchString(before) || queryStart.MatchString(before) || connectionPart.MatchString(before)
	}
	return true
}

// secretRoots are the texts that make a name secret wherever they stand in
// it, with separators, brackets and case ignored (SEC-5).
var secretRoots = []string{"password", "passwd", "passcode", "passphrase", "pwd", "secret", "token", "credential", "signature", "hmac", "jwt",
	"apikey", "accesskey", "privatekey", "authkey", "appkey", "licensekey", "subscriptionkey"}

// secretNames are the names that are secret as a whole.
var secretNames = map[string]bool{"auth": true, "authorization": true, "sid": true, "sessionid": true, "sig": true, "key": true, "otp": true, "pin": true}

// plainEnds are the last words of a name that says something about a
// secret and holds none: token_type, password_reset.
var plainEnds = map[string]bool{"TYPE": true, "NAME": true, "ID": true, "COUNT": true, "LENGTH": true, "RESET": true, "EXPIRES": true, "LIMIT": true}

// SecretParameter reports the name of a query, fragment or connection
// string parameter, a column or an option whose value is a secret (SEC-5,
// and the secret words of SEC-1).
func SecretParameter(name string) bool {
	if secretNames[plainName(name)] {
		return true
	}
	if m := lastBracket.FindStringSubmatch(name); m != nil && SecretParameter(m[1]) {
		return true
	}
	return SecretWord(name)
}

// lastBracket is the last part of a name in brackets: user[pin].
var lastBracket = regexp.MustCompile(`(?i)(?:\[|%5B)([A-Za-z0-9_-]+)(?:\]|%5D)$`)

// secretID reports the name of HashiCorp Vault's credential, secret_id. AWS
// calls the name of a secret SecretId.
func secretID(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, "secret_id") || strings.HasSuffix(name, "secret-id")
}

// tokenizer finds the words of text analysis in a name.
var tokenizer = regexp.MustCompile(`tokeni[sz](?:er|ers|e|ed|ing|ation)?`)

// SecretWord reports a name that holds a secret word: SecretParameter
// without the short names that mean many things (key, pin, auth).
func SecretWord(name string) bool {
	plain := plainName(name)
	if plain == "authorization" || secretID(name) {
		return true
	}
	if strings.Contains(plain, "tokeni") {
		plain = tokenizer.ReplaceAllString(plain, " ")
	}
	words := KeyWords(strings.TrimRight(name, "[]"))
	if n := len(words); n > 0 && plainEnds[words[n-1]] {
		return false
	}
	for _, r := range secretRoots {
		if strings.Contains(plain, r) {
			return true
		}
	}
	for i, w := range words {
		if secretWords[w] || (w == "KEY" || w == "KEYS") && i > 0 && keyQualifiers[words[i-1]] {
			return true
		}
	}
	return false
}

// nameParts are the words that stand before or behind a secret word in a name
// written without a break: dbpassword, accesstoken.
var nameParts = []string{"access", "account", "admin", "api", "app", "auth", "aws", "bearer", "bot", "client", "csrf", "database", "db", "default", "github", "id",
	"key", "login", "master", "mysql", "new", "oauth", "old", "password", "postgres", "private", "public", "redis", "refresh", "root", "service", "session",
	"shared", "signing", "smtp", "user", "webhook", "xsrf", "your"}

// NamesSecret reports a value that is the name of a secret and not one: a
// secret word is a word of its own in it (jwt-secret, accessToken, dbpassword).
// Letters that only hold one say nothing (summertokenrain, gojwtcfjq): that is
// how a password can look.
func NamesSecret(value string) bool {
	if !SecretWord(value) {
		return false
	}
	words := KeyWords(value)
	for i, w := range words {
		if secretWords[w] || w == "KEY" || w == "KEYS" || namesAlone(strings.ToLower(w)) || i > 0 && namesAlone(strings.ToLower(words[i-1]+w)) {
			return true
		}
	}
	return false
}

// namesAlone reports letters that are secret words and nameParts from the first
// to the last, one secret word at least.
func namesAlone(word string) bool {
	if len(word) > 40 {
		return false
	}
	// at[i] is 1 where word[:i] is made of such parts, 2 with a secret word.
	at := make([]int, len(word)+1)
	at[0] = 1
	for i := range word {
		if at[i] == 0 {
			continue
		}
		for _, r := range secretRoots {
			if strings.HasPrefix(word[i:], r) {
				at[i+len(r)] = 2
				if strings.HasPrefix(word[i+len(r):], "s") {
					at[i+len(r)+1] = 2
				}
			}
		}
		for _, n := range nameParts {
			if strings.HasPrefix(word[i:], n) {
				at[i+len(n)] = max(at[i+len(n)], at[i])
			}
		}
	}
	return at[len(word)] == 2
}

// plainName is a name in lower case without separators and brackets.
func plainName(name string) string {
	if strings.IndexByte(name, '%') >= 0 {
		if decoded, err := url.QueryUnescape(name); err == nil {
			name = decoded
		}
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if c := name[i] | 0x20; c >= 'a' && c <= 'z' || name[i] >= '0' && name[i] <= '9' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// maskParameters masks the literal value of secret parameters, and a
// random-looking value of any parameter.
func maskParameters(text string, positional *int) string {
	if strings.IndexByte(text, '=') < 0 && strings.IndexByte(text, '#') < 0 || !strings.ContainsAny(text, "?&;#") && !strings.Contains(text, "u0026") {
		return text
	}
	starts := parameterStart.FindAllStringSubmatchIndex(text, -1)
	var b strings.Builder
	last := 0
	for _, m := range starts {
		if m[1] < last || !parameterAt(text, m[0]) {
			continue
		}
		secret := SecretParameter(text[m[2]:m[3]])
		at := m[1]
		value := func(end int) {
			raw := text[at:end]
			if raw == "" || raw == Redacted || !secret && !looksSecret(raw) || NoMaterial("", raw) {
				return
			}
			b.WriteString(text[last:at])
			b.WriteString(Redacted)
			last = end
		}
		i := at
	scan:
		for i < len(text) {
			c := text[i]
			if c == '$' || c == '{' {
				if e := templateEnd(text, i); e > i {
					value(i)
					if secret && *positional < 0 && positionalPart.MatchString(text[i:e]) && text[i] == '{' {
						*positional = b.Len() + i - last
					}
					i, at = e, e
					continue
				}
			}
			switch {
			case c == '%' && i+1 < len(text) && strings.IndexByte("sdvq", text[i+1]) >= 0 && (i+2 == len(text) || !isHex(text[i+1]) || !isHex(text[i+2])):
				value(i)
				if secret && *positional < 0 {
					*positional = b.Len() + i - last
				}
				i += 2
				at = i
				continue
			case c == '"' || c == '\'' || c == '`':
				value(i)
				join := concatenation.FindString(text[i:])
				if join == "" {
					at = i
					break scan
				}
				i += len(join)
				at = i
				continue
			case c <= ' ' || c == '&' || c == ';' || c == '#' || c == '<' || c == '>' || c == '\\':
				value(i)
				at = i
				break scan
			}
			i++
		}
		if i == len(text) {
			value(i)
		}
	}
	// A fragment that is one random-looking token.
	if last > 0 {
		b.WriteString(text[last:])
		text = b.String()
	}
	if strings.IndexByte(text, '#') < 0 {
		return text
	}
	return fragment.ReplaceAllStringFunc(text, func(m string) string {
		if looksSecret(m[1:]) {
			return "#" + Redacted
		}
		return m
	})
}

var fragment = regexp.MustCompile(`#[A-Za-z0-9+/=_%.-]{20,}`)

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

var (
	// connectionPassword and connectionPart read a key=value connection
	// string ("host=db user=app password=..."), connectionUser a driver's
	// user:password@tcp(host) form.
	connectionPassword = regexp.MustCompile(`(?i)\b(password|passwd|pwd)(\s*=\s*)('[^']*'|[^\s;"'` + "`" + `]+)`)
	connectionPart     = regexp.MustCompile(`(?i)(?:^|[\s;"'` + "`" + `])(host|hostaddr|user|user id|uid|username|dbname|database|server|data source|port|sslmode|initial catalog)\s*=`)
	connectionUser     = regexp.MustCompile("[^\\s\"'`@/:]+:[^\\s\"'`@/]+@(tcp|udp|unix)\\(")
	// sqlPassword is the literal of a SQL PASSWORD clause.
	sqlPassword = regexp.MustCompile(`(?i)\b(password\s+)'(?:[^']|'')+'`)
	// userOption is the user:password argument of curl's -u option.
	userOption = regexp.MustCompile(`((?:^|\s)(?:-u|--user)[\s=]+["']?[^\s:"'@/]+:)([^\s"'{}$]+)`)
	bearer     = regexp.MustCompile(`(?i)\b(bearer\s+)([A-Za-z0-9._~+/=-]{16,})`)
)

// maskConnectionString masks the password of a connection string that is
// no URL, of a SQL PASSWORD clause and of a bearer header.
func maskConnectionString(text string) string {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "pass") || strings.Contains(lower, "pwd") {
		if connectionPart.MatchString(text) {
			text = connectionPassword.ReplaceAllStringFunc(text, func(m string) string {
				p := connectionPassword.FindStringSubmatch(m)
				if placeholder.MatchString(p[3]) || strings.HasSuffix(p[3], ",") || strings.HasSuffix(p[3], ")") {
					// Filled in by the code, or an argument of a call.
					return m
				}
				return p[1] + p[2] + Redacted
			})
		}
		text = sqlPassword.ReplaceAllString(text, "${1}'"+Redacted+"'")
	}
	if strings.Contains(text, "@tcp(") || strings.Contains(text, "@unix(") || strings.Contains(text, "@udp(") {
		text = connectionUser.ReplaceAllStringFunc(text, func(m string) string {
			at := strings.LastIndexByte(m, '@')
			if filledIn(m[:at]) {
				return m
			}
			return m[at+1:]
		})
	}
	if strings.Contains(text, "-u") {
		text = userOption.ReplaceAllString(text, "${1}"+Redacted)
	}
	if strings.Contains(lower, "bearer") {
		text = bearer.ReplaceAllStringFunc(text, func(m string) string {
			p := bearer.FindStringSubmatch(m)
			if !strings.ContainsAny(p[2], "0123456789") {
				return m
			}
			return p[1] + Redacted
		})
	}
	return text
}

// pairText is a text that is one name=value pair and nothing else, as the
// params and headers conditions of a Spring mapping are written.
var pairText = regexp.MustCompile("^([A-Za-z_][A-Za-z0-9_.-]*)(!?=)([^\\s\"'`(){}$]+)$")

// MaskPair masks the value of a text that is one name=value pair whose
// name is secret.
func MaskPair(text string) string {
	if strings.IndexByte(text, '=') <= 0 {
		return text
	}
	m := pairText.FindStringSubmatch(text)
	if m == nil || !SecretParameter(m[1]) || NoMaterial(m[1], m[3]) {
		return text
	}
	return m[1] + m[2] + Redacted
}

var quotedLiteral = regexp.MustCompile("\"[^\"\\n]+\"|'[^'\\n]+'|`[^`\\n]+`")

// maskPositional masks the literals written after the text whose
// positional placeholder at offset i holds a secret.
func maskPositional(text string, i int) string {
	k := strings.IndexAny(text[i:], "\"'`")
	if k < 0 {
		return text
	}
	i += k + 1
	return text[:i] + quotedLiteral.ReplaceAllStringFunc(text[i:], func(m string) string { return m[:1] + Redacted + m[len(m)-1:] })
}

// MaskPathTokens masks the path segments of URL text that are secrets by
// their look (SEC-3, or SEC-4 as looksSecret reads it) as {redacted}. A
// segment keep holds stays: it stands in a route of the same repository.
// Links are made before it runs, on the segment as written; a later match
// of masked text reads {redacted} as a literal segment equal to no other.
func MaskPathTokens(text string, keep map[string]bool) string {
	text = maskWebhooks(text, keep)
	if len(text) < minToken || strings.IndexByte(text, '/') < 0 {
		return text
	}
	var b strings.Builder
	last := 0
	PathTokens(text, func(start, end int) {
		if !keep[text[start:end]] {
			b.WriteString(text[last:start])
			b.WriteString(Redacted)
			last = end
		}
	})
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// shortToken is a path segment of 16 to 19 characters.
var shortToken = regexp.MustCompile(`^[A-Za-z0-9_-]{16,19}$`)

// ShortToken reports a path segment that is a token shorter than SEC-4
// asks for. Text of this length is often a name, so only the address in an
// environment value is read with it.
func ShortToken(s string) bool {
	digits := strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	return shortToken.MatchString(s) && strings.ContainsAny(s, "0123456789") && strings.IndexFunc(s, func(r rune) bool { return r < 0x80 && isLetter(byte(r)) }) >= 0 &&
		!mixedHex.MatchString(digits) && random(s)
}

var mixedHex = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// MaskSegments masks the path segments of a text that mask chooses.
func MaskSegments(text string, mask func(string) bool) string {
	if strings.IndexByte(text, '/') < 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for i := 0; i < len(text); i++ {
		if text[i] != '/' {
			continue
		}
		end := i + 1
		for end < len(text) && pieceChar(text[end]) {
			end++
		}
		if mask(text[i+1 : end]) {
			b.WriteString(text[last : i+1])
			b.WriteString(Redacted)
			last = end
		}
		i = end - 1
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// webhook finds the address of a service whose last path segment is the
// credential, whatever it looks like.
var webhook = regexp.MustCompile(`(hooks\.slack\.com/(?:services|workflows|triggers)/(?:[A-Za-z0-9${}._]+/)*|discord(?:app)?\.com/api/(?:v[0-9]+/)?webhooks/[0-9]+/|api\.telegram\.org/(?:file/)?bot|/services/(?:T[A-Z0-9]{2,}/(?:B[A-Z0-9]{2,}|\$?\{[^/{}]*\})|\$?\{[^/{}]*\}/B[A-Z0-9]{2,})/|/webhooks/[0-9]{6,}/|/bot[0-9]{6,}:)([A-Za-z0-9:_-]{8,})`)

func maskWebhooks(text string, keep map[string]bool) string {
	if !strings.Contains(text, "hooks.slack.com/") && !strings.Contains(text, "/services/") && !strings.Contains(text, "/webhooks/") && !strings.Contains(text, "/bot") {
		return text
	}
	var b strings.Builder
	last := 0
	for _, m := range webhook.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[4], m[5]
		// The credential is the last segment; only a bot's is followed by
		// the method it calls.
		if end < len(text) && (text[end] == '/' && !strings.Contains(text[m[2]:m[3]], "bot") || strings.HasPrefix(text[end:], Redacted)) || keep[text[start:end]] || keep[text[strings.LastIndexByte(text[:start], '/')+1:end]] {
			continue
		}
		b.WriteString(text[last:start])
		b.WriteString(Redacted)
		last = end
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// PathTokens reports every path segment of the text that looks secret.
func PathTokens(text string, found func(start, end int)) {
	for i := 0; i < len(text); {
		if text[i] != '/' {
			i++
			continue
		}
		i++
		end := i
		for end < len(text) && (pieceChar(text[end]) || text[end] == ':') {
			end++
		}
		if end-i >= minToken && looksSecret(text[i:end]) && !contentHash(text, i, end) {
			found(i, end)
		}
		i = end
	}
}

func pieceChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '=' || c == '_' || c == '-' || c == '%' || c == '.'
}

// minToken is the shortest text SEC-3 and SEC-4 judge in code.
const minToken = 16

var (
	uuidText = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// hashText is a Git commit or a SHA-256 digest by its length. Many
	// secrets look the same, so only its place says which it is
	// (contentHash).
	hashText = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	// mixedLetters is a text without a digit in both cases, for which
	// SEC-4 has no rule: one in sixty tokens of 24 characters.
	mixedLetters = regexp.MustCompile(`^[A-Za-z]*(?:[a-z][A-Z]|[A-Z][a-z])[A-Za-z]*$`)
	hexText      = regexp.MustCompile(`^(?:[0-9a-f]+|[0-9A-F]+)$`)
	// hashPlace is what stands before the name of public content: a
	// digest's algorithm, or the path segment of a repository's address.
	hashPlace = regexp.MustCompile(`(?:sha256:|(?:^|/)(?:commits?|tree|blob|raw|archive|digest)/)$`)
	// fileName is a name with a short extension (main.3f2a....js).
	fileName = regexp.MustCompile(`\.[A-Za-z][A-Za-z0-9]{0,5}$`)
)

// contentHash reports that text[start:end] names public content: a commit
// or a digest, by its length and by what stands before it.
func contentHash(text string, start, end int) bool {
	return hashText.MatchString(text[start:end]) && hashPlace.MatchString(text[max(0, start-16):start])
}

// looksSecret reports a literal piece of a URL that is a secret by its
// look: a known token prefix (SEC-3) followed by a token, or SEC-4 for a
// text that is not made of words (random). A UUID and a file name with a
// hash in it are no secrets.
func looksSecret(s string) bool {
	if len(s) < minToken {
		return false
	}
	if decoded, err := url.PathUnescape(s); err == nil {
		s = decoded
	}
	// One in 64 base64url tokens starts with "-"; more of them are the
	// boundary of a message.
	s = strings.TrimPrefix(s, "-")
	if tokenPrefix(s) && knownToken(s) {
		return true
	}
	if strings.HasPrefix(s, "sha256:") && hashText.MatchString(s[len("sha256:"):]) {
		return false
	}
	if uuidText.MatchString(s) || fileName.MatchString(s) {
		return false
	}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ':' || r == '.' }) {
		if len(part) >= longHex && hexText.MatchString(part) && strings.ContainsAny(part, "0123456789") {
			return true
		}
		if len(part) >= 20 && mixedLetters.MatchString(part) && random(part) {
			return true
		}
		if highEntropy(part) && !uuidText.MatchString(part) && random(part) {
			return true
		}
	}
	return false
}

// knownToken reports that a text with a known token prefix is a token:
// only "sk-" also starts ordinary names (sk-fading-circle12).
func knownToken(s string) bool {
	return strings.ContainsAny(s, "0123456789") && !(strings.HasPrefix(s, "sk-") && !random(s[len("sk-"):]))
}

// commonPairs are the 200 commonest pairs of neighbouring letters in the
// words of 35 open-source projects.
const commonPairs = "" +
	"aa ab ac ad ag ai al am an ap ar as at au ay ba bb bc be bl bo bu ca ce ch " +
	"ci ck cl co cr ct cu da dd de di do dr ds du ea eb ec ed ee ef eg el em en " +
	"ep eq er es et ev ew ex fa fe ff fi fl fo ge gi gr ha he hi ho ia ib ic id " +
	"ie if ig il im in io ip ir is it iv iz ke ki ks la ld le li ll lo ls lt lu " +
	"ma me mi mo mp na nc nd ne ng ni no ns nt nu oa oc od og ok ol om on oo op " +
	"oq or os ot ou ov ow pa pe pi pl po pp pr ps pt pu qu ra rc rd re rg ri rk " +
	"rm ro rr rs rt ru ry sa sc se sh si sl so sp ss st su ta tc te th ti to tr " +
	"ts tt tu ty ub uc ue ul um un up ur us ut va ve vi wa we wi wo xp xt xx yp "

var commonPair = func() map[string]bool {
	out := map[string]bool{}
	for _, p := range strings.Fields(commonPairs) {
		out[p] = true
	}
	return out
}()

const (
	// minPart is the shortest part of a text random judges: a shorter one
	// says too little.
	minPart = 10
	// minHex is the shortest hexadecimal part that is a token by itself.
	minHex = 20
	// longHex is the length from which hexadecimal text is a token even
	// where its 16 characters fall short of SEC-4's entropy.
	longHex = 32
	// wordPairs is the share of a word's pairs that are common ones, and
	// wordLetters the share of pairs in a text of words.
	wordPairs, wordLetters = 0.70, 0.35
)

// random reports a text with a part that is not made of words. The letters
// of a name follow each other as in other words; in a random text about a
// third of the pairs are common ones. A part of digits, and a short
// hexadecimal one, is a number or an abbreviated hash.
func random(s string) bool {
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("-_+/= .:", r) }) {
		if len(part) >= minPart && !words(part) {
			return true
		}
	}
	return false
}

func words(part string) bool {
	if strings.Trim(part, "0123456789") == "" || len(part) < minHex && hexText.MatchString(part) {
		return true
	}
	if nameText.MatchString(part) {
		return true
	}
	lower := strings.ToLower(part)
	pairs, common := 0, 0
	for i := 0; i+1 < len(lower); i++ {
		if lower[i] >= 'a' && lower[i] <= 'z' && lower[i+1] >= 'a' && lower[i+1] <= 'z' {
			pairs++
			if commonPair[lower[i:i+2]] {
				common++
			}
		}
	}
	return float64(pairs) >= wordLetters*float64(len(part)) && float64(common) >= wordPairs*float64(pairs)
}

// nameText is a name as code writes one: words in one case or in camel case,
// with at most one number (zigbee2mqtt, base64url, testBinaryToHexDigit4).
// Random text of ten characters or more hardly ever has this form.
var nameText = regexp.MustCompile(`^(?:[A-Z]?[a-z]{2,}|[A-Z]{2,})(?:[A-Z][a-z]{2,}|[A-Z]{2,})*(?:[0-9]{1,4}(?:[A-Z]?[a-z]{2,}|[A-Z]{2,})?(?:[A-Z][a-z]{2,})*)?$`)

// tokenText finds the known token prefixes inside any text.
var tokenText = regexp.MustCompile(`\b(?:sk-|sk_live_|sk_test_|pk_live_|rk_live_|whsec_|ghp_|gho_|ghs_|github_pat_|glpat-|xox[abpr]-|AKIA|ASIA|AIza|ya29\.|eyJ)[A-Za-z0-9_./+=-]{12,}`)

// MaskTokens masks every known token (SEC-3) inside a text, whatever the
// text is.
func MaskTokens(text string) string {
	if len(text) < minToken || !tokenText.MatchString(text) {
		return text
	}
	return tokenText.ReplaceAllStringFunc(text, func(m string) string {
		if !knownToken(m) {
			return m
		}
		return Redacted
	})
}

var callText = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*(\(|$)`)

// MaskDefault masks the default value of a parameter, option or column
// whose name looks secret: the literals of an expression, or the whole
// text when it is no expression.
func MaskDefault(name, value string) string {
	if !SecretParameter(name) || NoMaterial(name, value) || HasRedacted(value) {
		return value
	}
	switch strings.ToLower(value) {
	case "null", "none", "nil", "undefined", "''", `""`:
		return value
	}
	if quotedLiteral.MatchString(value) {
		return quotedLiteral.ReplaceAllStringFunc(value, func(m string) string { return m[:1] + Redacted + m[len(m)-1:] })
	}
	if m := callText.FindString(value); strings.HasSuffix(m, "(") {
		return value
	}
	return Redacted
}
