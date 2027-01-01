package secretplaces

import (
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file holds the forms in which a name and its value stand apart from an
// assignment: a header, a call, a table, SQL, a template (HM-2 to HM-4). The rule
// is the same everywhere: where a secret name stands in the place of a name,
// what could be its value is hidden, and hidesValue is the closed list of what
// could not.

// header is a scheme with what it is followed by: Bearer text.
var (
	header = regexp.MustCompile(`(?i)\b(bearer|basic|token|apikey|api-key|ssws|genie-?key)[ \t]+([^\s"'` + "`" + `,;)\]}<>|]+)`)
	// authorizationName is the header that has them.
	authorizationName = regexp.MustCompile(`(?i)authorization[^A-Za-z0-9]*(?:(?:equals?|tobe|header)[^A-Za-z0-9]*)?$`)
	// wholeHeader is a literal that is a scheme and one word.
	wholeHeader = regexp.MustCompile(`(?i)^\s*(?:bearer|basic|token|apikey|ssws)[ \t]+\S+\s*$`)
	// schemeWord follows the name of a scheme in a text: Bearer token.
	schemeWord = regexp.MustCompile(`(?i)^(?:tokens?|auth|authentication|authorization|access|credentials?|scheme|header|format|prefix|realm=?.*|is|was|not|and|or|in|for|has|to|from|expired|invalid|missing|required|error|usage|example|plan|types?|info|information|settings?|setup|support|http|https|only|with|without|the|a)$`)
)

// headers hides the credential of a header in a range: one with a digit or a
// sign, or any word where the line names the header or the literal is one.
func (h *hidden) headers(start, end int) {
	text := h.source[start:end]
	if len(text) > 1<<20 || len(text) < 8 || strings.IndexByte(text, ' ') < 0 && strings.IndexByte(text, '\t') < 0 {
		return
	}
	for _, m := range header.FindAllStringSubmatchIndex(text, -1) {
		v := strings.TrimRight(text[m[4]:m[5]], ".:*")
		if v == "" || strings.IndexByte("{$%<\\", v[0]) >= 0 || schemeWord.MatchString(v) || typeText.MatchString(v) || !hidesValue("password", v) || settingShape.MatchString(v) && !strings.ContainsAny(v, "0123456789") {
			continue
		}
		from := strings.LastIndexByte(h.source[:start+m[0]], '\n') + 1
		named := authorizationName.MatchString(h.source[from : start+m[0]])
		scheme := strings.ToLower(text[m[2]:m[3]])
		if named && (scheme != "token" || !h.prose || mixedText.MatchString(v)) || mixedText.MatchString(v) && len(v) >= 6 && !strings.ContainsAny(v, "()") && (scheme != "token" || secretclass.RandomText(v) || len(v) >= 12) || scheme == "bearer" && len(v) >= 8 && lowerOnly.MatchString(v) && wholeHeader.MatchString(text) {
			h.value(start+m[4], start+m[4]+len(v))
		}
	}
}

// template marks {{ ... }} of a file written for a template engine.
var templateText = regexp.MustCompile(`\{\{[^\n]*?\}\}`)

// withoutTemplates reads a YAML file with templates (Helm) as YAML: every
// {{ ... }} becomes a reference of the same length, and a line of templates
// alone is empty. The texts inside a template on a line with a secret name are
// read on their own: {{ "text" | b64enc }}.
func (h *hidden) withoutTemplates(r *reader) {
	if !strings.Contains(h.source, "{{") {
		return
	}
	plain := []byte(h.source)
	for i := 1; i <= len(r.lineStarts); i++ {
		start, end := r.lineRange(i)
		line := h.source[start:end]
		found := templateText.FindAllStringIndex(line, -1)
		if len(found) == 0 {
			continue
		}
		rest := templateText.ReplaceAllString(line, "")
		inline := strings.ContainsAny(rest, "{[")
		if strings.TrimSpace(rest) == "" {
			for k := start; k < end; k++ {
				plain[k] = ' '
			}
		}
		named := false
		if m := settingLine.FindStringSubmatch(line); m != nil {
			named = hidesName(m[2]) || strings.EqualFold(m[2], "value") && (h.namedEntry(r, i-1) || h.namedEntry(r, i+1))
		}
		if m := templateVar.FindStringSubmatch(line); m != nil && hidesName(m[1]) {
			named = true
		}
		for _, m := range found {
			if m[1]-m[0] >= 5 && plain[start+m[0]] != ' ' {
				reference := "${" + strings.Repeat("x", m[1]-m[0]-3) + "}"
				if inline && (m[0] == 0 || !strings.ContainsRune(`"'`, rune(line[m[0]-1]))) {
					// { name: ${x} } is no YAML, { name: $x } is.
					reference = "$" + strings.Repeat("x", m[1]-m[0]-1)
				}
				copy(plain[start+m[0]:], reference)
			}
			if named && (m[0] == 0 || line[m[0]-1] != '$') {
				h.inTemplate(start+m[0], start+m[1])
			}
		}
	}
	dec := yaml.NewDecoder(strings.NewReader(string(plain)))
	w := &yamlWalker{r: r, lines: strings.Split(string(plain), "\n")}
	for range 1000 {
		var doc yaml.Node
		if dec.Decode(&doc) != nil {
			break
		}
		w.hide(&doc)
	}
}

var (
	// entryLine names an entry whose value stands on the line beside it.
	entryLine = regexp.MustCompile(`^\s*(?:-\s+)?(?:name|key):\s*["']?([\w.-]+)["']?\s*$`)
	// templateVar is a variable of a template: {{- $password := "text" }}.
	templateVar = regexp.MustCompile(`\{\{-?\s*\$(\w+)\s*:?=`)
	// templateBlock is a named template with its text.
	templateBlock = regexp.MustCompile(`(?s)\{\{-?\s*define\s+"([^"]+)"\s*-?\}\}(.*?)\{\{-?\s*end\s*-?\}\}`)
)

func (h *hidden) namedEntry(r *reader, line int) bool {
	if line < 1 || line > len(r.lineStarts) {
		return false
	}
	start, end := r.lineRange(line)
	m := entryLine.FindStringSubmatch(h.source[start:end])
	return m != nil && hidesName(m[1])
}

// templateCall is a function of a template whose text is a name or a message.
var templateCall = regexp.MustCompile(`(?:include|template|lookup|index|get|hasKey|required|fail|printf|tpl|eq|ne|contains|hasPrefix|hasSuffix|env|expandenv)\s*(?:[.$][\w.$]*\s*)?$|[=!]=\s*$`)

func (h *hidden) inTemplate(start, end int) {
	text := h.source[start:end]
	for _, m := range quotedPiece.FindAllStringIndex(text, -1) {
		v := text[m[0]+1 : m[1]-1]
		if !templateCall.MatchString(text[:m[0]]) && hidesValue("password", v) && !strings.HasPrefix(v, "%") {
			h.value(start+m[0]+1, start+m[1]-1)
		}
	}
}

var quotedPiece = regexp.MustCompile("\"[^\"\\n]+\"|'[^'\\n]+'|`[^`\\n]+`")

// Forms that stand in files of any kind.

var (
	insertInto = regexp.MustCompile("(?is)\\b(?:insert|replace)\\s+(?:ignore\\s+)?into\\s+[\\w.\"`\\[\\]]+\\s*\\(([^()]*)\\)\\s*(?:overriding\\s+\\w+\\s+value\\s*)?values\\s*")
	sqlSet     = regexp.MustCompile(`(?i)\b(?:set|,|where|and)\s+"?([a-z_][a-z0-9_.]*)"?\s*(?:=|\bto\b)\s*'([^'\n]*)'`)
	inputTag   = regexp.MustCompile(`(?is)<[a-z][\w.:-]*\s[^<>]*>`)
	tagPart    = regexp.MustCompile(`(?s)([A-Za-z_:][\w:.-]*)\s*=\s*(?:\{\s*)?(?:"([^"]*)"|'([^']*)')`)
	defineLine = regexp.MustCompile(`(?m)^\s*#\s*define\s+(\w+)\s+L?"([^"\n]+)"`)
	secureText = regexp.MustCompile(`(?i)\bConvertTo-SecureString\s+(?:-String\s+)?["']([^"'\n]+)["']`)
	// joinedUser is -uname:text, without a space.
	joinedUser = regexp.MustCompile(`\bcurl\b[^|;\n]*?\s-[a-zA-Z]*u["']?[^\s"':]+:([^\s"'|;&)]+)`)
	// loginFlag is the password of a command that logs in.
	loginFlag = regexp.MustCompile(`\b(?:az|oc|helm|docker|podman|gcloud|vault|cf|skopeo|crane|buildah|nerdctl|npm|kubelogin)\b[^\n|;]*?\blogin\b[^\n|;]*?\s-p\s+["']?([^\s"',;|]+)`)
	// headerFlag is a header of curl or wget: -H "X-Api-Key: text".
	headerFlag  = regexp.MustCompile(`(?:-H|--header)[= ]?\s*["']?([A-Za-z][\w-]*):[ \t]*([^\s"']+)["']`)
	curlOption  = regexp.MustCompile(`CURLOPT_(?:PROXY)?USERPWD\s*,\s*["'][^"':\n]*:([^"'\n]+)["']`)
	rubyLogin   = regexp.MustCompile(`\bbasic_auth\s+["'][^"'\n]*["']\s*,\s*["']([^"'\n]+)["']`)
	fromLiteral = regexp.MustCompile(`--from-literal[= ]["']?[\w.-]+=["']?([^\s"']+)`)
)

func (h *hidden) anywhere(r *reader) {
	source := h.source
	if len(source) > maxSize || noFacts.MatchString(r.file) || wordsFile.MatchString(r.file) {
		return
	}
	if r.kind != kindCode {
		h.headers(0, len(source))
	}
	if strings.Contains(source, "curl") {
		h.texts(0, len(source), joinedUser)
		if r.kind != kindCode {
			for _, form := range []*regexp.Regexp{curlUser, encoded} {
				for _, m := range form.FindAllStringSubmatchIndex(source, -1) {
					if k := strings.IndexByte(source[m[2]:m[3]], ':'); k >= 0 && hidesValue("password", strings.Trim(source[m[2]+k+1:m[3]], `"'`)) {
						h.value(m[2]+k+1, m[3])
					}
				}
			}
		}
	}
	if strings.Contains(source, "{{") && strings.Contains(source, "define") {
		for _, m := range templateBlock.FindAllStringSubmatchIndex(source, -1) {
			if hidesName(source[m[2]:m[3]]) {
				h.inTemplate(m[4], m[5])
				body := strings.TrimSpace(source[m[4]:m[5]])
				if at := m[4] + strings.Index(source[m[4]:m[5]], body); body != "" && !strings.Contains(body, "{{") && hidesValue("password", body) {
					h.value(at, at+len(body)) // the text alone
				}
			}
		}
	}
	if strings.Contains(source, "CURLOPT_") || strings.Contains(source, "basic_auth ") {
		h.texts(0, len(source), curlOption, rubyLogin)
	}
	if strings.Contains(source, "-H") || strings.Contains(source, "--header") {
		for _, m := range headerFlag.FindAllStringSubmatchIndex(source, -1) {
			if name := source[m[2]:m[3]]; hidesName(name) && hidesValue(name, source[m[4]:m[5]]) {
				h.value(m[4], m[5])
			}
		}
	}
	if strings.Contains(source, "login") {
		h.texts(0, len(source), loginFlag)
	}
	if strings.Contains(source, "--from-literal") {
		h.texts(0, len(source), fromLiteral)
	}
	if strings.Contains(source, "SecureString") {
		h.texts(0, len(source), secureText)
	}
	if strings.Contains(source, "#define") || strings.Contains(source, "# define") {
		for _, m := range defineLine.FindAllStringSubmatchIndex(source, -1) {
			if hidesName(source[m[2]:m[3]]) && hidesValue(source[m[2]:m[3]], source[m[4]:m[5]]) {
				h.value(m[4], m[5])
			}
		}
	}
	if strings.Contains(source, "htpasswd") || strings.Contains(source, "useradd") {
		h.texts(0, len(source), accountCommand)
	}
	for _, form := range []struct {
		sign string
		re   *regexp.Regexp
	}{{"resValue", buildValue}, {"buildConfigField", buildValue}, {"set_config", setConfig}} {
		if strings.Contains(source, form.sign) {
			h.named(form.re)
		}
	}
	if namedXML.MatchString(strings.ToLower(r.file)) {
		h.named(namedElement)
	}
	h.beside()
	h.addresses()
	h.sql()
	h.tags()
	if r.kind == kindNone {
		h.tables(r)
		if strings.HasSuffix(strings.ToLower(r.file), ".csv") || strings.HasSuffix(strings.ToLower(r.file), ".tsv") {
			h.columns(r)
		}
	}
	h.exports(r)
}

var (
	accountCommand = regexp.MustCompile(`\bhtpasswd\s+-[a-zA-Z]*b[a-zA-Z]*(?:\s+-\S+)*\s+(?:[^\s"';|&]+\s+)?[^\s"';|&]+\s+["']?([^\s"';|&]+)|\b(?:useradd|usermod)\b[^\n|;&]*?\s-p\s+["']?([^\s"';|&]+)`)
	buildValue     = regexp.MustCompile(`\b(?:resValue|buildConfigField)[ (]+["'][^"'\n]+["']\s*,\s*["']([\w.]+)["']\s*,\s*["']([^"'\n\\]+)["']`)
	setConfig      = regexp.MustCompile(`\bset_config\(\s*'([\w.]+)'\s*,\s*'([^'\n]+)'`)
	namedXML       = regexp.MustCompile(`\.(?:xml|config|props|targets|resx|plist)$`)
	namedElement   = regexp.MustCompile(`<[\w:.-]+\s[^<>]*?\b(?:name|key|id)="([\w.:-]+)"[^<>]*[^/<>]?>([^<>\n]+)</`)
)

// besideForm is a form in which a name and its value stand beside each other,
// with the signs of which a file has one.
type besideForm struct {
	signs []string
	re    *regexp.Regexp
}

func (f besideForm) in(source string) bool {
	for _, s := range f.signs {
		if strings.Contains(source, s) {
			return true
		}
	}
	return false
}

var besideForms = []besideForm{
	{[]string{"Dim ", "dim ", " As String"}, regexp.MustCompile(`(?i)\b(?:dim|private|public|const)\s+(\w+)\s+as\s+\w+\s*=\s*"([^"\n]+)"`)},
	{[]string{"set -", "setx "}, regexp.MustCompile(`(?m)\bset(?:x|(?:[ \t]+-[a-zA-Z]+)+)[ \t]+([A-Za-z_]\w*)[ \t]+["']?([^\s"';]+)`)},
	{[]string{"${1", "${2", "${3", "${@", "${*"}, regexp.MustCompile(`\b([A-Za-z_]\w*)=["']?\$\{[0-9@*]+:?[-=]([^{}"'\n]+)\}`)},
	{[]string{"%q", "%Q", "%w("}, regexp.MustCompile(`\b([A-Za-z_]\w*)\s*(?:\|\|)?=\s*%[qQwW]?[(\[{<|]([^)\]}>|\n]+)[)\]}>|]`)},
	{[]string{"-module(", "{password,", "{secret,", "{token,", "{api_key,"}, regexp.MustCompile(`\{\s*([a-z]\w*)\s*,\s*(?:<<)?"([^"\n]+)"(?:>>)?\s*\}`)},
	{[]string{"dict"}, regexp.MustCompile(`"([\w.-]+)"\s+"([^"\n]+)"`)},
	{[]string{"useState"}, regexp.MustCompile(`\[\s*(\w+)\s*,\s*\w+\s*\]\s*=\s*(?:React\.)?useState(?:<[^>\n]*>)?\(\s*["']([^"'\n]+)["']`)},
	{[]string{"cpy"}, regexp.MustCompile(`\bstrn?l?cpy(?:_s)?\(\s*[\w.>\[\]-]*?(\w+)\s*,\s*"([^"\n]+)"`)},
	{[]string{"ENV.fetch("}, regexp.MustCompile(`\bfetch\(\s*["']([\w.-]+)["']\s*\)\s*\{\s*["']([^"'\n]+)["']`)},
	{[]string{"requirepass"}, regexp.MustCompile(`(?m)^[ \t]*(requirepass)[ \t]+["']?([^\s"'{]+)`)},
	{[]string{"masterauth"}, regexp.MustCompile(`(?m)^[ \t]*(masterauth)[ \t]+["']?([^\s"'{]+)`)},
}

// commandForms are commands and calls that take a password by an option of their
// own.
var commandForms = []besideForm{
	{[]string{"sqlcmd"}, regexp.MustCompile(`\bsqlcmd\b[^\n|;]*?\s-P\s*["']?([^\s"',;|]+)`)},
	{[]string{"ldapsearch", "ldapadd", "ldapmodify", "ldapwhoami", "ldapdelete"}, regexp.MustCompile(`\bldap[a-z]+\b[^\n|;]*?\s-w\s*["']?([^\s"',;|]+)`)},
	{[]string{"smbclient"}, regexp.MustCompile(`\bsmbclient\b[^\n|;]*?\s-U\s*["']?[^\s"'%]+%([^\s"',;|]+)`)},
	{[]string{"http -a", "http --auth", "https -a", "https --auth", "-a "}, regexp.MustCompile(`\bhttps?\s[^\n|;:]*?(?:-a|--auth)[ =]["']?[^\s"':]+:([^\s"',;|]+)`)},
	{[]string{"net user"}, regexp.MustCompile(`(?i)\bnet\s+user\s+["']?[^\s"'/]+["']?\s+["']?([^\s"'/]+)["']?\s+/`)},
	{[]string{"redis-cli"}, regexp.MustCompile(`["']redis-cli["'][^\n\]]*?["']-a["']\s*,\s*["']([^"'\n]+)["']`)},
	{[]string{"NetworkCredential"}, regexp.MustCompile(`\bNetworkCredential\(\s*["'][^"'\n]*["']\s*,\s*["']([^"'\n]+)["']`)},
	{[]string{"basic-auth"}, regexp.MustCompile(`:basic-auth\s*\[\s*"[^"\n]*"\s+"([^"\n]+)"`)},
	{[]string{".bearer("}, regexp.MustCompile(`\.bearer\(\s*["']([^"'\n]+)["']`)},
}

// templatePrintf puts a password into an address: printf "x://u:%s@h" "text".
var templatePrintf = regexp.MustCompile(`\bprintf\s+"[^"\n]*:%s@[^"\n]*"((?:\s+"[^"\n]+")+)`)

func (h *hidden) beside() {
	for _, form := range besideForms {
		if !form.in(h.source) {
			continue
		}
		if form.signs[0] != "dict" {
			h.named(form.re)
			continue
		}
		for _, t := range templateText.FindAllStringIndex(h.source, -1) {
			for _, m := range form.re.FindAllStringSubmatchIndex(h.source[t[0]:t[1]], -1) {
				if name := h.source[t[0]+m[2] : t[0]+m[3]]; hidesName(name) && hidesValue(name, h.source[t[0]+m[4]:t[0]+m[5]]) {
					h.value(t[0]+m[4], t[0]+m[5])
				}
			}
		}
	}
	for _, form := range commandForms {
		if form.in(h.source) {
			h.texts(0, len(h.source), form.re)
		}
	}
	if strings.Contains(h.source, ":%s@") {
		for _, m := range templatePrintf.FindAllStringSubmatchIndex(h.source, -1) {
			h.inTemplate(m[2], m[3])
		}
	}
}

// addresses hides a password that holds a sign which ends the host of an
// address: it goes on to the last "@" before white space or a quote.
func (h *hidden) addresses() {
	for i := 0; ; {
		k := strings.Index(h.source[i:], "://")
		if k < 0 {
			return
		}
		start := i + k + 3
		i = start
		end := start
		for end < len(h.source) && end-start < 1000 && strings.IndexByte(" \t\r\n\"'`<>", h.source[end]) < 0 {
			end++
		}
		text := h.source[start:end]
		at, colon := strings.LastIndexByte(text, '@'), strings.IndexByte(text, ':')
		if colon < 0 || at < colon {
			continue
		}
		first := text[colon+1:]
		if n := strings.IndexAny(first, "/?#"); n >= 0 {
			first = first[:n]
		} else {
			continue // read as any address
		}
		// A user stands before the colon, and no port behind it.
		if strings.ContainsAny(text[:colon], "/?#[@") || number.MatchString(first) || first == "" || strings.IndexByte("$%{*", first[0]) >= 0 {
			continue
		}
		if f := strings.IndexByte(first, '@'); f >= 0 && !strings.ContainsAny(text[colon+1+f+1:at+1], "@") {
			continue
		}
		if f := strings.IndexByte(first, '@'); f >= 0 && strings.Contains(first[f:], ".") {
			continue // the host has its dot: what follows is a path with an "@"
		}
		h.value(start+colon+1, start+at)
	}
}

// named hides the second group of a form whose first is a secret name.
func (h *hidden) named(form *regexp.Regexp) {
	for _, m := range form.FindAllStringSubmatchIndex(h.source, -1) {
		if name := h.source[m[2]:m[3]]; hidesName(name) && hidesValue(name, h.source[m[4]:m[5]]) {
			h.value(m[4], m[5])
		}
	}
}

// sql hides what a statement gives a column with a secret name.
func (h *hidden) sql() {
	if !strings.Contains(h.source, "'") {
		return
	}
	statement := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(h.source, w) || strings.Contains(h.source, strings.ToUpper(w)) || strings.Contains(h.source, strings.ToUpper(w[:1])+w[1:]) {
				return true
			}
		}
		return false
	}
	var inserts [][]int
	if statement("values") && statement("into ") {
		inserts = insertInto.FindAllStringSubmatchIndex(h.source, -1)
	}
	for _, m := range inserts {
		secret := map[int]string{}
		for i, name := range strings.Split(h.source[m[2]:m[3]], ",") {
			if name = strings.Trim(strings.TrimSpace(name), "`\"[]"); hidesName(name) {
				secret[i] = name
			}
		}
		if len(secret) == 0 && !strings.Contains(h.source[m[2]:m[3]], ",") {
			continue
		}
		column, depth, before, beside := 0, 0, "", 0
		for i := m[1]; i < len(h.source); i++ {
			switch c := h.source[i]; {
			case c == '(':
				if depth++; depth == 1 {
					column, before = 0, ""
				}
			case c == ')':
				depth--
			case c == ',' && depth == 1:
				column++
			case c == '\'':
				end := i + 1
				for end < len(h.source) && (h.source[end] != '\'' || end+1 < len(h.source) && h.source[end+1] == '\'') {
					if h.source[end] == '\'' {
						end++
					}
					end++
				}
				name, ok := secret[column]
				if !ok && beside == column-1 && hidesName(before) && envName.MatchString(before) {
					name, ok = before, true // ('api_key', 'text')
				}
				before, beside = h.source[i+1:min(end, len(h.source))], column
				if ok && depth >= 1 && hidesValue(name, h.source[i+1:min(end, len(h.source))]) {
					h.value(i+1, min(end, len(h.source)))
				}
				i = end
			}
			if depth == 0 && i < len(h.source) && (h.source[i] == ';' || h.source[i] != ')' && h.source[i] != ',' && !strings.ContainsRune(" \t\r\n", rune(h.source[i]))) {
				break
			}
		}
	}
	if statement("set ", "where ") && (strings.Contains(h.source, "'") && (strings.Contains(h.source, "='") || strings.Contains(h.source, "= '") || statement(" to '"))) {
		for _, m := range sqlSet.FindAllStringSubmatchIndex(h.source, -1) {
			if hidesName(h.source[m[2]:m[3]]) && hidesValue(h.source[m[2]:m[3]], h.source[m[4]:m[5]]) {
				h.value(m[4], m[5])
			}
		}
	}
}

// tags hides the value of a field or setting that markup names as a secret:
// <input type="password" value="text">.
func (h *hidden) tags() {
	if !strings.Contains(h.source, "<") || !strings.Contains(h.source, "alue") {
		return
	}
	for _, t := range inputTag.FindAllStringIndex(h.source, -1) {
		text := h.source[t[0]:t[1]]
		if !strings.Contains(text, "alue") {
			continue
		}
		name := ""
		var values [][2]int
		for _, m := range tagPart.FindAllStringSubmatchIndex(text, -1) {
			from, to := m[4], m[5]
			if from < 0 {
				from, to = m[6], m[7]
			}
			switch strings.ToLower(text[m[2]:m[3]]) {
			case "type", "name", "id", "key":
				if n := text[from:to]; hidesName(n) {
					name = n
				}
			case "value", "defaultvalue":
				values = append(values, [2]int{from, to})
			}
		}
		for _, v := range values {
			if name != "" && hidesValue(name, text[v[0]:v[1]]) {
				h.value(t[0]+v[0], t[0]+v[1])
			}
		}
	}
}

// ruler is the line below the head of a table in Markdown.
var ruler = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(?:\|\s*:?-{2,}:?\s*)*\|?\s*$`)

type cell struct{ start, end int }

// cells are the parts of a line between its signs, without white space, quotes
// and the signs of Markdown around them.
func (h *hidden) cells(start, end int, sign byte) (out []cell) {
	from := start
	for i := start; i <= end; i++ {
		if i < end && h.source[i] != sign {
			continue
		}
		a, b := from, i
		for a < b && strings.IndexByte(" \t\"'`*_", h.source[a]) >= 0 {
			a++
		}
		for b > a && strings.IndexByte(" \t\r\"'`*_", h.source[b-1]) >= 0 {
			b--
		}
		out, from = append(out, cell{a, b}), i+1
	}
	return out
}

// tables reads the tables of Markdown: a column whose head is a secret name, and
// a row whose first cell is one.
func (h *hidden) tables(r *reader) {
	if !strings.Contains(h.source, "|") {
		return
	}
	r.line(0)
	var head []cell
	inside := false
	for i := 1; i <= len(r.lineStarts); i++ {
		start, end := r.lineRange(i)
		line := h.source[start:end]
		if !strings.Contains(line, "|") {
			head, inside = nil, false
			continue
		}
		if ruler.MatchString(line) {
			inside = head != nil
			continue
		}
		row := h.cells(start, end, '|')
		if !inside {
			head = row
			continue
		}
		label := ""
		for k, c := range row {
			v := h.source[c.start:c.end]
			if v == "" {
				continue
			}
			name := label
			if k < len(head) && hidesName(labelOf(h.source[head[k].start:head[k].end])) {
				name = labelOf(h.source[head[k].start:head[k].end])
			}
			if label == "" {
				label = labelOf(v)
			}
			if hidesName(name) && !strings.Contains(v, " ") && hidesValue(name, v) && !(secretclass.NamesSecret(v) && identifier.MatchString(v)) && !stateWord.MatchString(v) && !plainWord.MatchString(v) && !strings.HasPrefix(v, "--") {
				h.value(c.start, c.end)
			}
		}
	}
}

// labelOf is a label of one or two words as a name: "Admin password:".
func labelOf(v string) string {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), ":"))
	if strings.Count(v, " ") > 2 || strings.Contains(v, "`") {
		return ""
	}
	return v
}

// columns reads a file of comma or tab separated values.
func (h *hidden) columns(r *reader) {
	r.line(0)
	start, end := r.lineRange(1)
	sign := byte(',')
	for _, s := range []byte("\t;") {
		if strings.Count(h.source[start:end], string(s)) > strings.Count(h.source[start:end], string(sign)) {
			sign = s
		}
	}
	secret := map[int]string{}
	for k, c := range h.cells(start, end, sign) {
		if name := h.source[c.start:c.end]; hidesName(name) {
			secret[k] = name
		}
	}
	for i := 2; i <= len(r.lineStarts) && len(secret) > 0; i++ {
		start, end := r.lineRange(i)
		row := h.cells(start, end, sign)
		for k, name := range secret {
			if k < len(row) && hidesValue(name, h.source[row[k].start:row[k].end]) {
				h.value(row[k].start, row[k].end)
			}
		}
	}
}

// exportLine is a line of a script, also inside the text of a program.
var exportLine = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+|set[ \t]+|-e[ \t]+)?([A-Z][A-Z0-9_]*)=("[^"\n]*"|'[^'\n]*'|[^\s"'` + "`" + `;&|\\]+)`)

// exports hides NAME=text at the start of a line of any text: a heredoc, a
// block of Markdown, a literal over several lines.
func (h *hidden) exports(r *reader) {
	if r.kind == kindLines || !strings.Contains(h.source, "=") {
		return
	}
	for start := 0; start < len(h.source); {
		end := start + strings.IndexByte(h.source[start:], '\n')
		if end < start {
			end = len(h.source)
		}
		from := start
		start = end + 1
		// A line that begins as none of these is most of a file.
		text := strings.TrimLeft(h.source[from:end], " \t")
		if text == "" || !(text[0] >= 'A' && text[0] <= 'Z' || strings.HasPrefix(text, "export") || strings.HasPrefix(text, "set") || strings.HasPrefix(text, "-e")) || strings.IndexByte(text, '=') < 0 {
			continue
		}
		m := exportLine.FindStringSubmatchIndex(h.source[from:end])
		if m == nil {
			continue
		}
		for i := range m {
			if m[i] >= 0 {
				m[i] += from
			}
		}
		name, value := h.source[m[2]:m[3]], strings.Trim(h.source[m[4]:m[5]], `"'`)
		if r.kind == kindCode && !h.inLiteral(m[4]) && !strings.HasPrefix(strings.TrimSpace(h.source[m[0]:m[2]]), "export") {
			continue
		}
		if hidesName(name) && hidesValue(name, value) && !(len(value) <= 10 && strings.HasPrefix(h.source[m[5]:], "...")) {
			h.value(m[4], m[5])
		}
	}
}

// inLiteral reports an offset inside a literal or a comment of a program.
func (h *hidden) inLiteral(at int) bool {
	lo, hi := 0, len(h.literals)
	for lo < hi {
		if mid := (lo + hi) / 2; h.literals[mid].end <= at {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(h.literals) && h.literals[lo].start <= at
}

// Programs: a secret name and its value beside each other.

var (
	// schemeAlone is a scheme whose credential is a literal of its own, and
	// authCall what takes both.
	schemeAlone = regexp.MustCompile(`(?i)^(?:bearer|basic|token)\s*$`)
	authCall    = regexp.MustCompile(`(?i)auth|header|credential`)
	// notAsName is a literal with a word of a secret that names something else in
	// a list of arguments: big_test_private_4.
	notAsName = regexp.MustCompile(`(?i)(?:^|_)private(?:_?[0-9]+)?$|_[0-9]+$`)
	// pairless are calls whose arguments are names, messages or tests.
	pairless = regexp.MustCompile(`(?i)^(?:(?:add|remove|rename|change|drop)column|t|i18n|translate|pick|omit|only|except|select|includes?|contains|has|get(?:item|attribute|header|parameter|elementbyid|bylabel(?:text)?|byrole|bytestid)?|find[a-z]*|query[a-z]*|describe|it|test|expect|equals?|assert[a-z]*|replace(?:all)?|split|join|startswith|endswith|indexof|match|validate|required|label|error|errorf|warn|info|debug|log|print[a-z]*|sprintf|format|column|field|index|unique|references|import|require|route|path)$`)
	// setterCall are calls that keep a text under a name, where a word alone
	// is one too.
	setterCall = regexp.MustCompile(`(?i)^(?:put|set|append|add|define|store|save|write|create|register|insert|with|env|setenv|header|config|get|getordefault|option|constant)`)
	// plainWord is a word that says what a field is, in any place.
	plainWord = regexp.MustCompile(`(?i)^(?:email|e-?mail|username|user_?name|user|login|name|first_?name|last_?name|id|text|last|string|str|number|int|integer|bool|boolean|date|url|uri|phone|address|title|label|type|value|key|token|secret|password|passwd|varchar|char|byte|bytes|blob|json|object|array|submit|button|input|textarea|header|cookie|query|body|form|env|file|vault|asc|desc|utf-?8|ascii|latin1|hex|base64|binary|sha-?(?:1|256|384|512)|md5|hs(?:256|384|512)|rs(?:256|384|512)|es(?:256|384|512)|argon2(?:id|i|d)?|bcrypt|scrypt|pbkdf2|get|post|put|patch|delete|admin|content|aes(?:-[a-z0-9-]+)?|ed25519|x25519|ecdsa|openai|anthropic|google|github|gitlab|facebook|twitter|microsoft|azure|aws|gcp|slack|stripe|discord)$`)
)

// hideNext reads the literal at i that is itself a secret name, and the text
// that stands behind it: put("password", "text"), ENV["X"] ||= "text", and a
// secret name directly before a literal or in front of {"text"}.
func (c *codeReader) hideNext(i int) {
	h := c.hides
	start, end := c.contents(i)
	h.headers(start, end)
	call := "" // the call both stand in
	hide := func(k int, name string) {
		if v := c.at(k); v.kind == literal && (c.hidesLiteral(name, v) || strings.Contains(name, "-") && !strings.ContainsAny(v.text, " \t\n") && hidesValue(name, v.text) && !stateWord.MatchString(v.text) && !typeName.MatchString(v.text)) && (call == "" || setterCall.MatchString(call) || mixedText.MatchString(v.text)) && !plainWord.MatchString(strings.TrimSpace(v.text)) {
			h.literal(c, k, "")
		}
	}
	if schemeAlone.MatchString(c.at(i).text) && c.is(i+1, "+", ",", ".", "..") {
		// "Bearer " + "text", AuthenticationHeaderValue("Bearer", "text")
		if v := c.at(i + 2); v.kind == literal && (!c.is(i+1, ",") || authCall.MatchString(c.at(i-2).text)) && hidesValue("password", v.text) && !strings.ContainsAny(strings.TrimSpace(v.text), " \t") {
			h.literal(c, i+2, "")
		}
	}
	name := c.at(i).text
	if c.is(i-1, "[", "(") && c.is(i+1, ",") && c.is(i+3, "]", ")") && c.is(i-2, "[", ",", "(") && c.at(i+2).kind == literal && hidesName(name) && hidesValue(name, c.at(i+2).text) && mixedText.MatchString(c.at(i+2).text) {
		h.literal(c, i+2, "") // ["X-Api-Key", "text"] in a list of pairs
	}
	if len(name) <= 80 && envName.MatchString(name) && hidesName(name) && !notAsName.MatchString(name) && (!verbs.MatchString(name) || strings.HasPrefix(strings.ToLower(name), "x-")) {
		switch {
		case c.is(i+1, ",") && c.at(i+2).kind == literal && c.is(i+3, ")", ",", "}") && (c.is(i-1, "(") || c.is(i-1, ",")):
			open := i - 1
			for depth := 0; open > 0 && open > i-40; open-- {
				if c.is(open, ")", "]", "}") {
					depth++
				} else if c.is(open, "(", "[", "{") {
					if depth == 0 {
						break
					}
					depth--
				}
			}
			if call = c.at(open - 1).text; c.is(open, "(") && call != "" && (!pairless.MatchString(call) || call == "get" && mixedText.MatchString(c.at(i+2).text)) {
				hide(i+2, name)
			}
		case c.is(i+1, "]") && c.is(i+2, "||=", "??="):
			hide(i+3, name)
		case c.is(i+1, "]") && c.is(i+2, "|", "?") && c.is(i+3, "|", "?") && c.is(i+4, "="):
			hide(i+5, name)
		}
	}
	// The name before the literal.
	if p := c.name(i - 1); p.kind == word && p.line == c.at(i).line && c.at(i).gap && hidesName(p.text) && !verbs.MatchString(p.text) && !c.is(i-2, ".", "->") && !strings.Contains(c.at(i).text, "/") {
		hide(i, p.text)
	}
	if c.is(i-1, "{") && c.is(i+1, "}") {
		if p := c.name(i - 2); p.kind == word && hidesName(p.text) && !verbs.MatchString(p.text) {
			hide(i, p.text)
		}
	}
}
