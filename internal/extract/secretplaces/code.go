package secretplaces

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file reads programs (SO-3, SO-4, SO-5, SO-7).

// maxLine is the longest line of a file a person writes; a bundle is read for
// keys and tokens of known services only.
const maxLine = 5000

type codeReader struct {
	*reader
	ts []token
	// used are the literals that gave a place, or were read and gave none.
	used map[int]bool
	// arrow says that name => "text" gives the name a value.
	arrow, markup bool
	// keys says that such a name is a literal: PHP's 'name' => 'text'. A word
	// before => is an arm of a match there.
	keys bool
	php  bool
	// object says that the name read now is a member of an object, as the
	// body of a request has one.
	object bool
	// from is the name read now, for the name that is shown.
	from given
}

// readable is the text without its lines over maxLine. Such a line is left
// blank, so that every offset and line stays.
func (r *reader) readable() string {
	var out []byte
	for start := 0; start < len(r.source); {
		end := strings.IndexByte(r.source[start:], '\n')
		if end < 0 {
			end = len(r.source) - start
		}
		if end > maxLine {
			if out == nil {
				out = []byte(r.source)
				r.part = LongLines
			}
			for i := start; i < start+end; i++ {
				out[i] = ' '
			}
		}
		start += end + 1
	}
	if out == nil {
		return r.source
	}
	return string(out)
}

func (r *reader) code() {
	l := languageOf(r.file)
	ext := strings.ToLower(path.Ext(exampleEnds.ReplaceAllString(r.file, "")))
	c := &codeReader{reader: r, ts: tokenize(r.readable(), l, r.worker.tokens[:0]), used: map[int]bool{}, arrow: ext == ".php" || ext == ".rb" || ext == ".exs" || ext == ".ex", keys: ext == ".php", php: ext == ".php", markup: l.markup}
	r.worker.tokens = c.ts
	if r.hides != nil {
		c.hide(l)
	}
	for i := range c.ts {
		c.environmentCall(i)
		c.environmentMember(i)
	}
	for i := range c.ts {
		c.terraformVariable(i, ext)
		c.object = false
		c.typed(i)
		if ext == ".rb" {
			c.rubyLet(i)
		}
		c.given(i)
	}
	for i, t := range c.ts {
		if t.kind == literal && !c.used[i] {
			c.addressAt(i)
		}
	}
}

func (c *codeReader) at(i int) token {
	if i < 0 || i >= len(c.ts) {
		return token{}
	}
	return c.ts[i]
}

func (c *codeReader) is(i int, texts ...string) bool {
	t := c.at(i)
	if t.kind != sign && t.kind != word {
		return false
	}
	for _, s := range texts {
		if t.text == s {
			return true
		}
	}
	return false
}

// settingReader finds the readers of a setting: a name and the text used when it is not set.
var settingReader = regexp.MustCompile(`^(?:[A-Za-z]*(?:[gG]et|[lL]ookup|[rR]ead|[lL]oad|or|Or)?_?(?:[eE]nv|ENV)(?:ironment)?(?:_?(?:[sS]tr|[sS]tring|[oO]r|[dD]efault|[vV]ar|[wW]ith|[oO]r_?[dD]efault|[wW]ith_?[dD]efault|[oO]r_?[eE]lse))*|config|SetDefault|decouple)$`)

// setsSetting finds the calls that give a variable a value instead of reading
// one: setenv, stubEnv.
var setsSetting = regexp.MustCompile(`(?i)^(?:set|stub|put|mock|with|override)_?env`)

// ownDefault are readers whose second argument is a default by definition.
// Another function of a program may take further names of variables there.
var ownDefault = regexp.MustCompile(`^(?:[gG]etenv|get|getOrDefault|setdefault|fetch|env|config|SetDefault|decouple|.*(?:[oO]r|[dD]efault|[eE]lse).*)$`)

// otherSetting reports a literal that is the name of a further variable, as
// requireEnv("API_KEY", "ACCESS_KEY") takes one: capitals with underscores that
// name a secret themselves.
func otherSetting(function, v string) bool {
	return !ownDefault.MatchString(function) && settingShape.MatchString(v) && secretSetting(v)
}

// environmentCall is SO-7 in a program: getenv("NAME", "text").
func (c *codeReader) environmentCall(i int) {
	t := &c.ts[i]
	c.from = noMember
	if t.kind != word || !c.is(i+1, "(") {
		return
	}
	if c.php && t.text == "define" && c.at(i+2).kind == literal && c.is(i+3, ",") && c.at(i+4).kind == literal && c.is(i+5, ")", ",") {
		if c.secretName(c.at(i + 2).text) {
			c.fixed(i+4, c.at(i+2).text, false)
		}
		return
	}
	if t.text == "var" && c.is(i-1, "::") && c.is(i-2, "env") {
		c.rustDefault(i)
		return
	}
	// What stands in the call is looked at before the name: most calls differ
	// there already.
	name := c.at(i + 2)
	if name.kind != literal || !c.is(i+3, ",") || !envName.MatchString(name.text) {
		return
	}
	reads := (t.text == "getOrDefault" && c.is(i-1, ".") && (c.is(i-2, "env", "environment") || c.is(i-2, ")") && c.is(i-4, "getenv"))) || t.text == "setdefault" && c.is(i-1, ".") && c.is(i-2, "environ") || settingReader.MatchString(t.text) || t.text == "get" && c.is(i-1, ".") && c.is(i-2, "environ", "env") || t.text == "fetch" && c.is(i-1, ".") && c.is(i-2, "ENV")
	if !reads {
		return
	}
	k := i + 4
	if c.is(k, "default") && c.is(k+1, "=") {
		k += 2
	}
	if v := c.at(k); v.kind == literal && c.is(k+1, ")", ",") {
		if setsSetting.MatchString(t.text) {
			c.used[k] = true
			if c.secretName(name.text) {
				c.fixed(k, name.text, false)
			}
			return
		}
		if otherSetting(t.text, v.text) {
			c.used[k] = true
			return
		}
		c.setting7(k, name.text, name.text)
	}
}

// rustDefault is env::var("NAME").unwrap_or("text"), also behind a closure.
func (c *codeReader) rustDefault(i int) {
	name := c.at(i + 2)
	if name.kind != literal || !c.is(i+3, ")") || !c.is(i+4, ".") || !c.is(i+5, "unwrap_or", "unwrap_or_else") || !c.is(i+6, "(") || !envName.MatchString(name.text) {
		return
	}
	k := i + 7
	for c.is(k, "|", "||", "_") {
		k++
	}
	if at, next, ok := c.unwrap(k); ok && c.is(next, ")") {
		c.setting7(at, name.text, name.text)
	}
}

// terraformVariable is SO-4 for the default of a Terraform variable, which
// stands under the name of the block.
func (c *codeReader) terraformVariable(i int, ext string) {
	if ext != ".tf" || !c.is(i, "variable") || c.at(i+1).kind != literal || !c.is(i+2, "{") || !c.secretName(c.at(i+1).text) {
		return
	}
	depth := 1
	for k := i + 3; depth > 0 && k < len(c.ts); k++ {
		switch {
		case c.is(k, "{", "[", "("):
			depth++
		case c.is(k, "}", "]", ")"):
			depth--
		case depth == 1 && c.is(k, "default") && c.is(k+1, "=") && c.at(k+2).kind == literal:
			c.from = noMember
			c.fixed(k+2, c.at(i+1).text, false)
			return
		}
	}
}

// setting7 adds the default of a setting.
func (c *codeReader) setting7(at int, name, setting string) {
	v := c.at(at)
	c.used[at] = true
	if v.hole {
		return
	}
	if local, replace, ok := c.address(v.text); ok {
		c.hides.literal(c, at, c.secret)
		c.add(Place{Row: "SO-7", Form: Address, Name: name, Line: v.line, Setting: setting, Local: local, ToReplace: replace}, c.from)
		return
	}
	if (secretSetting(name) || secretSetting(setting)) && c.value(setting, v.text, true) {
		c.hides.literal(c, at, "")
		c.add(Place{Row: "SO-7", Form: FixedValue, Name: name, Line: v.line, Setting: setting, ToReplace: toBeReplaced.MatchString(v.text)}, c.from)
	}
}

// environmentMember is SO-7 behind an operator: process.env.NAME || "text".
func (c *codeReader) environmentMember(i int) {
	if !c.is(i, "env", "environ", "ENV", "getenv", "Getenv") {
		return
	}
	var name string
	k := i + 1
	switch {
	case c.is(k, ".", "?.") && c.at(k+1).kind == word:
		name, k = c.at(k+1).text, k+2
		if name == "get" && c.is(k, "(") && c.at(k+1).kind == literal && c.is(k+2, ")") {
			name, k = c.at(k+1).text, k+3
		}
	case c.is(k, "[", "(") && c.at(k+1).kind == literal && c.is(k+2, "]", ")"):
		name, k = c.at(k+1).text, k+3
	default:
		return
	}
	if c.is(k, "!") {
		k++
	}
	if c.is(k, "||", "??", "or", "?:") && c.at(k+1).kind == literal && !c.used[k+1] && envName.MatchString(name) {
		c.setting7(k+1, name, name)
	}
}

// verbs start the name of an action, a message or a question about a secret.
var verbs = regexp.MustCompile(`(?i)^(?:reset|forgot|forgotten|change|update|confirm|create|show|hide|toggle|invalid|missing|wrong|expired|no|has|is|use|enable|disable|require|requires|required|generate|get|set|delete|remove|revoke|verify|validate|check|enter|repeat|incorrect|bad|weak|unknown|unauthorized|add|new|copy|regenerate|rotate|with|without|on|handle|send|request|parse|decode|encode|sign|issue|list|find|fetch|see|view|manage|x)[_-]?(?:[A-Z_-]|$)`)

// otherWords are the secret words a program uses for much else: a private
// member, a check that passes, the salt of a hash.
var otherWords = map[string]bool{"PRIVATE": true, "PASS": true, "SALT": true, "OTP": true, "SIGNATURE": true, "SIGNATURES": true, "JWT": true}

func (c *codeReader) secretName(name string) bool {
	known, ok := c.worker.names[name]
	if !ok {
		known = secretCodeName(name)
		c.worker.names[name] = known
	}
	return known
}

func secretCodeName(name string) bool {
	if k := strings.LastIndexByte(name, '.'); k >= 0 {
		name = name[k+1:]
	}
	return len(name) <= 80 && envName.MatchString(name) && secretSetting(name) && !verbs.MatchString(name)
}

// name is the token at i as a name: PHP writes a variable $name.
func (c *codeReader) name(i int) token {
	t := c.at(i)
	if c.php && t.kind == word {
		t.text = strings.TrimPrefix(t.text, "$")
	}
	return t
}

// member says how the token of a name stands in the program.
func (c *codeReader) member(name token) given {
	return given{pos: int(name.pos), key: name.kind == literal && !settingsMap.MatchString(c.file)}
}

// given is SO-4 and SO-5: a secret name is given a literal.
func (c *codeReader) given(i int) {
	name := c.name(i)
	// Most words are given nothing: the sign is looked at before the name.
	if n := i + 1; name.kind == sign || !c.is(n, "=", ":", ":=", "=>", "]", "?", "!") && !c.is(n+1, "=") {
		return
	}
	if name.kind == sign || !c.secretName(name.text) || name.hole {
		return
	}
	k, ok := c.assigned(i, name)
	if !ok {
		return
	}
	c.from, c.object = c.member(name), c.is(k, ":", "=>") && !settingsMap.MatchString(c.file)
	attribute := c.is(k, "=") && !c.at(k).gap && !c.at(k+1).gap
	c.expression(k+1, name.text, attribute)
}

// assigned is the sign that gives the name at i a value.
func (c *codeReader) assigned(i int, name token) (k int, ok bool) {
	if c.markup && !name.gap && c.is(i-1, ":", "@", "-") {
		return 0, false // a bound attribute: the text is an expression
	}
	k = i + 1
	if c.is(k, "]") {
		k++
	}
	if c.is(k, "?", "!") && c.is(k+1, ":") {
		k++
	}
	if name.kind == word && !c.is(k, "=", ":", ":=", "=>") && c.at(k).line == name.line && c.is(k+1, "=") && c.is(k, "string", "String", "str") {
		k++ // const name string = "text"
	}
	switch {
	case c.is(k, ":="):
	case c.is(k, "="):
	case c.is(k, "=>") && c.arrow && (!c.keys || name.kind == literal):
	case c.is(k, ":"):
		if c.branch(i) {
			return 0, false
		}
		// A type stands between the name and its value.
		for n := k + 1; n < k+10 && c.at(n).line == name.line && c.at(n).kind != literal; n++ {
			if c.is(n, "=") {
				k = n
				break
			}
			if c.is(n, ",", ";", "(", "{", "}", ")") {
				break
			}
		}
	default:
		return 0, false
	}
	return k, true
}

// branch reports a name that is the first branch of a condition, or a case:
// what stands behind its colon is given to something else.
func (c *codeReader) branch(i int) bool {
	k := i - 1
	for c.is(k, ".", "?.") && c.at(k-1).kind == word {
		k -= 2
	}
	return c.is(k, "?", "case", "when")
}

// ends reports that nothing is added to the literal before token k.
func (c *codeReader) ends(k int, attribute bool) bool {
	t := c.at(k)
	if t.kind == 0 || c.is(k, ",", ";", ")", "}", "]", "as", "satisfies") {
		return true
	}
	if attribute && (t.kind == word && t.gap || c.is(k, ">", "/", ":", "@", "#", "v")) {
		return true
	}
	if t.line == c.at(k-1).line {
		return c.is(k, "'") || c.markup && c.is(k, "<")
	}
	return !c.is(k, "+", ".", "%", "||", "??", "?", ":", "|", "?.", "&&", "&")
}

// unwrap reads a literal, also inside a conversion that changes nothing about
// it: []byte("text"), "text".to_string().
func (c *codeReader) unwrap(k int) (at, next int, ok bool) {
	open := func(n int) (int, int, bool) {
		if c.at(n).kind == literal && c.is(n+1, ")", ",") {
			for c.is(n+1, ",") && c.at(n+2).kind == literal && c.is(n+3, ")") {
				return n, n + 4, true // Buffer.from("text", "utf8")
			}
			if c.is(n+1, ")") {
				return n, n + 2, true
			}
		}
		return 0, 0, false
	}
	switch {
	case c.at(k).kind == literal:
		n := k + 1
		if c.is(n, ".") && c.is(n+1, "to_string", "to_owned", "into", "encode", "getBytes", "toByteArray") && c.is(n+2, "(") {
			for n += 3; !c.is(n, ")") && c.at(n).kind != 0 && n < k+8; n++ {
			}
			n++
		}
		return k, n, true
	case c.is(k, "[") && c.is(k+1, "]") && c.is(k+2, "byte") && c.is(k+3, "("):
		return open(k + 4)
	case c.is(k, "SecretStr") && c.is(k+1, "("):
		return open(k + 2)
	case c.is(k, "String", "Buffer") && c.is(k+1, "::", ".") && c.is(k+2, "from") && c.is(k+3, "("):
		return open(k + 4)
	}
	return 0, 0, false
}

// expression reads what a name is given from token k on.
func (c *codeReader) expression(k int, name string, attribute bool) {
	if at, next, ok := c.unwrap(k); ok {
		if c.ends(next, attribute) {
			c.fixed(at, name, false)
			return
		}
		if !c.is(next, "if", "unless") {
			return // a condition, a comparison or a text in pieces
		}
	}
	depth, asked := 0, false
	for n := k; n < k+80 && n < len(c.ts); n++ {
		t := c.at(n)
		if t.kind == literal {
			if depth != 0 || c.used[n] {
				continue
			}
			switch {
			case c.is(n-1, "?") || c.is(n-1, ":") && asked, c.is(n-1, "||", "??", "or", "else", "?:"), c.is(n+1, "if"):
				if c.is(n+1, "if", "else", ":") || c.ends(n+1, attribute) {
					c.fixed(n, name, true)
				}
			}
			continue
		}
		// A schema's default: z.string().default("text").
		if depth == 0 && c.is(n, "default") && c.is(n-1, ".") && c.is(n+1, "(") && c.at(n+2).kind == literal && c.is(n+3, ")") {
			if !c.used[n+2] {
				c.setting7(n+2, name, name)
			}
			continue
		}
		switch {
		case c.is(n, "(", "[", "{"):
			depth++
		case c.is(n, ")", "]", "}"):
			if depth--; depth < 0 {
				return
			}
		case c.is(n, "?"):
			asked = true
		case depth == 0 && c.is(n, ",", ";", "=", ":=", "=>"):
			return
		}
		if depth == 0 && n > k && c.at(n+1).line != t.line && c.ends(n+1, false) && t.kind != sign {
			return
		}
	}
}

// fixed is SO-4, or SO-5 for one branch of a condition.
func (c *codeReader) fixed(at int, name string, condition bool) {
	v := c.at(at)
	c.used[at] = true
	if v.hole {
		return
	}
	row := "SO-4"
	if condition {
		row = "SO-5"
	}
	if local, replace, ok := c.address(v.text); ok {
		c.hides.literal(c, at, c.secret)
		c.add(Place{Row: "SO-3", Form: Address, Name: name, Line: v.line, Condition: condition, Local: local, ToReplace: replace}, c.from)
		return
	}
	if !(condition && c.saysNone(v.text)) && c.value(name, v.text, false) {
		c.hides.literal(c, at, "")
		c.add(Place{Row: row, Form: FixedValue, Name: name, Line: v.line, Condition: condition, ToReplace: toBeReplaced.MatchString(v.text)}, c.from)
	}
}

// addressName are names of a text people read, which shows a form.
var addressName = regexp.MustCompile(`(?i)(?:placeholder|example|examples|label|description|desc|help|hint|title|text|message|msg|error|comment|summary|usage)$`)

// addressAt is SO-3 for any other literal.
func (c *codeReader) addressAt(i int) {
	v := c.at(i)
	if v.hole && !strings.Contains(v.text, "${") || !strings.ContainsAny(v.text, "@=") {
		return
	}
	local, replace, ok := c.address(v.text)
	if !ok {
		return
	}
	c.hides.literal(c, i, c.secret)
	name, from := "", noMember
	if c.is(i-1, "=", ":", ":=", "=>") {
		k := i - 2
		if c.is(k, "]", "string", "str", "String") {
			k--
		}
		if c.is(k, ":") {
			k--
		}
		if n := c.name(k); n.kind != sign && envName.MatchString(n.text) {
			name, from = n.text, c.member(n)
		}
	}
	if addressName.MatchString(name) {
		return
	}
	c.add(Place{Row: "SO-3", Form: Address, Name: name, Line: v.line, Local: local, ToReplace: replace}, from)
}

var (
	lowerOnly  = regexp.MustCompile(`^[a-z]+$`)
	wordsOnly  = regexp.MustCompile(`^[A-Za-z]+(?:[-_.:/ ]+[A-Za-z]+)*$`)
	identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// typeName is the name of a type or a part of a program.
	typeName = regexp.MustCompile(`^[A-Z][A-Za-z]+(?:Response|Request|Type|Schema|Dto|DTO|Model|Resource|Controller|Service|Provider|Factory|Handler|Middleware|Guard|Error|Exception)$`)
	// numbered is the name of a thing with a version: app_access_token_v2.
	numbered = regexp.MustCompile(`^([A-Za-z_@][A-Za-z0-9_:.@/-]*)[-_:.]v?[0-9]{1,2}$`)
	// madeUp are the words people build a stand-in secret from.
	madeUp = regexp.MustCompile(`(?i)change[-_ ]?(?:me|this|it|in|before)|replace[-_ ]?(?:me|this|with)|super[-_]?(?:secret|secure|strong|user)|very[-_]?(?:secret|secure|strong|long)|insecure|unsafe|do[-_]?not|admin|root|qwerty|letmein|^my[-_a-z]*(?:secret|password|key)|(?:^|[-_])(?:dev|local|default|temp|demo|prod|test)(?:[-_]|$)|(?:dev|local|default|temp|demo|test)(?:secret|password|pass|key|token)`)
	// stateWord says what a field is or how it is kept: password: 'hashed'.
	stateWord = regexp.MustCompile(`(?i)^(?:hashed|encrypted|replaced|masked|hidden|visible|plain(?:text)?|opaque|text|bearer|basic|digest|cookie|session|header|query|body|form|local|remote|public|private|internal|external|static|dynamic|custom|generic|single|shared|users?|email|phone|sms|totp|array|nullable|datetime|integer|binary|varchar|sensitive|unknown|missing|invalid|expired|revoked|active)$`)
	// codeText is a selector, an expression or a format.
	codeText   = regexp.MustCompile("^[#.^/\\\\]|\\$$|[<>{}()\\[\\]`]|\\s|^[a-z]+/[a-z]+$|^x-|^X-|^--|\\\\")
	uuidText   = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	emailText  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[a-z]{2,}$`)
	passwordIn = regexp.MustCompile(`(?i)password|passwd|passphrase|pwd|pass$|secret`)
)

// androidDebug is the password of the key every Android tool signs debug builds
// with. It is the same everywhere and public.
const androidDebug = "android"

var (
	gradleFile = regexp.MustCompile(`\.gradle(?:\.kts)?$`)
	// mediaType is a media type with a structured suffix: at+jwt.
	mediaType = regexp.MustCompile(`^[a-z0-9]+(?:[-./][a-z0-9]+)*\+(?:jwt|json|xml|cbor|cwt|zip|yaml|sd-jwt)$`)
	// capitals is a text written like a constant or a setting: words joined by
	// underscores. ACME2024SECRET is none, and may be a password.
	capitals = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*_(?:SECRET|TOKEN|KEY|PASSWORD|CREDENTIALS?)$`)
	// scheme is a word that says which algorithm or version a key is of.
	scheme = regexp.MustCompile(`^(?:[A-Z]+|ED25519|X25519|ED448|[EPRH]S?(?:256|384|512)|SHA(?:1|256|512)|AES(?:128|256)?|RSA(?:2048|4096)?|SECP256K1|V[0-9]{1,2})$`)
)

// namesEntry reports a value that is a name and no secret: a media type, the
// name of a setting, the name under which a key is stored (CLOUD_PRIVATE_KEY =
// "cloud-ed25519-private-key"), or one word where a header has a scheme and a
// login.
func namesEntry(name string, words []string, v string) bool {
	last := words[len(words)-1]
	switch {
	case mediaType.MatchString(v):
		return true
	case passwordEnd.MatchString(name) || madeUp.MatchString(v):
		return last == "AUTHORIZATION" && lowerOnly.MatchString(v)
	case capitals.MatchString(v) && !secretclass.RandomText(v):
		return true
	case last != "KEY" && last != "TOKEN" || !strings.ContainsAny(v, "-_.:/"):
		return false
	}
	// Every word of the name stands in the value in its order, and what
	// stands beside them is a word or an algorithm.
	i := 0
	for _, w := range secretclass.KeyWords(v) {
		if i < len(words) && w == words[i] {
			i++
		} else if !scheme.MatchString(w) || secretclass.RandomText(strings.ToLower(w)) {
			return false
		}
	}
	return i == len(words) && len(words) > 1
}

// value decides a literal of a program (SO-4). A program names many texts by
// a secret word that are none: a field, a message key, a header, a selector.
// setting says that the name is a setting's: there the text is the value the
// program runs with.
func (c *codeReader) value(name, v string, setting bool) bool {
	if len(v) < 4 || !strings.ContainsAny(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
		return false
	}
	if isMarker(v) || noValue.MatchString(v) || reference.MatchString(v) || hashText.MatchString(v) || pathText.MatchString(v) || settingWord.MatchString(v) || strings.Contains(v, "://") || codeText.MatchString(v) || c.toFillIn(v) || c.pretendValue(name, v) || setting && c.saysNone(v) {
		return false
	}
	if limitText.MatchString(v) || keptWord.MatchString(v) && !passwordEnd.MatchString(name) || connection(v) {
		return false
	}
	if words := secretclass.KeyWords(name); len(words) > 0 && words[len(words)-1] == "TOKEN" && syntaxClass.MatchString(v) {
		return false
	}
	if duration.MatchString(v) || number.MatchString(v) && countName.MatchString(name) {
		return false
	}
	if number.MatchString(v) && !(passwordEnd.MatchString(name) && len(v) >= 4) {
		return false
	}
	if setting {
		for i := 0; i < len(v); i++ {
			if v[i] >= 0x80 {
				return false
			}
		}
		return true
	}
	words := secretclass.KeyWords(name)
	if len(words) == 0 || namesEntry(name, words, v) || v == androidDebug && gradleFile.MatchString(c.file) {
		return false
	}
	if otherWords[words[len(words)-1]] && !secretclass.RandomText(v) && !(words[len(words)-1] == "PASS" && strings.ContainsAny(v, "0123456789!@#%")) {
		return false
	}
	plain := func(s string) string {
		return strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "", " ", "", ":", "", "/", "").Replace(s))
	}
	if typeName.MatchString(v) || stateWord.MatchString(v) || plain(v) == plain(name) || secretclass.OrdinaryText(v) || strings.HasPrefix(plain(name), plain(v)) {
		return false
	}
	if emailText.MatchString(v) && !passwordEnd.MatchString(name) {
		return false
	}
	if uuidText.MatchString(v) {
		// One identifier under a plural is the one of a product or a list of
		// that name: ApplePasswords.
		return words[len(words)-1] != "PASSWORDS"
	}
	if wordsOnly.MatchString(v) {
		// Words alone: a password, when it is given to one or built from the
		// words of a stand-in; else a label or a name.
		if madeUp.MatchString(v) && !strings.ContainsAny(v, " :") {
			return true
		}
		if words[len(words)-1] == "SECRET" && len(v) < 6 {
			return false
		}
		if c.object && c.group != GroupTest && c.hides == nil && !passwordEnd.MatchString(name) && !settingShape.MatchString(name) {
			return false // a word a request sends; the made-up secret of a test is one
		}
		return (passwordEnd.MatchString(name) || words[len(words)-1] == "SECRET") && lowerOnly.MatchString(v) && !secretclass.NamesSecret(v)
	}
	if identifier.MatchString(v) && secretclass.NamesSecret(v) && !madeUp.MatchString(v) && !strings.ContainsAny(v, "0123456789") {
		return false
	}
	if m := numbered.FindStringSubmatch(v); m != nil && !strings.ContainsAny(m[1], "0123456789") && secretclass.NamesSecret(m[1]) && !madeUp.MatchString(v) && !passwordIn.MatchString(name) {
		return false
	}
	if passwordIn.MatchString(name) {
		return true
	}
	// A token or a key of words and a number is a name: token_v2.
	return secretclass.RandomText(v) || madeUp.MatchString(v) || len(v) >= 16 && strings.ContainsAny(v, "0123456789")
}
