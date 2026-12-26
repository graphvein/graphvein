package clients

import (
	"regexp"
	"strings"
)

// The function audit of a request interceptor (row WO-R3): the function
// must be read whole and its body must be a closed list of statements
// that can only add headers or credentials to the config it returns. Every
// other statement refuses. With p the function's one parameter, the
// statements admitted are:
//
//   - `return p;` (the last statement of the body returns), or an
//     expression body that is exactly p; also a copy of the config,
//     `{ ...p, K: E, … }`, the spread of p first and the only one, every K
//     a plain name of keyKeepsURL (shorthand K too) and every E inert;
//   - `const|let NAME = E;` with E inert and NAME not p;
//   - a write `L op E;` (op one of = ??= ||= &&= +=) with E inert, where L
//     is `p.K…` or `(p as T).K…` with K a key of keyKeepsURL (a computed
//     first key is not read), or L names no p at all (a local or module
//     variable or its member);
//   - `delete p.K…;` with K a key of keyKeepsURL;
//   - an expression statement that is an inert expression;
//   - `NAME(…, p, …);` (optionally awaited) where NAME is a function of the
//     same file, or one imported by name from a scanned module (judged in
//     that module), whose body passes this audit for that parameter (one
//     level; its returns are not used and may return anything inert);
//   - `if (E) S [else S]`, `for (const|let X of|in E) S` (X a name or an
//     array pattern of names), `try {…} catch [(e)] {…} [finally {…}]`,
//     `throw E;`, blocks and empty statements, of admitted statements.
//
// An inert expression has no assignment, `++`, `--`, `delete`, function,
// arrow (other than one with plain parameters, none named p, and an inert
// expression body), regex literal, `this`, `eval`, `Function`, `Reflect`,
// `Object.assign`, `defineProperty`, `arguments`, `with`, `import(` or
// `require(`, and names p only as a member read `p.K` (or `(p as T).K`)
// with K a key of keyKeepsURL or one of url, baseURL, method (strings,
// which a callee cannot change), or as the one argument of `A.getUri(p)`
// with A the default import of axios (it merges the config into a new
// object and returns a string).

var inertForbidden = regexp.MustCompile(`=>|\+\+|--|\b(delete|function|this|eval|Function|Reflect|arguments|with|import|require|defineProperty|defineProperties|setPrototypeOf|__proto__)\b|\bObject\s*\.\s*assign\b`)

// interceptorKeepsURL audits the function text fn (masked code) of a
// request interceptor; src is the whole file and code its masked text, for
// helpers, and imported resolves a helper of another module (nil: none).
func interceptorKeepsURL(c *codeText, src, fn string, imported importedText, texts *sourceTexts) bool {
	p, body, ok := functionParts(fn)
	if !ok {
		return false
	}
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") {
		// An expression body is the returned config itself.
		return strings.Trim(trimmed, " ()") == p
	}
	a := interceptorAudit{code: c, src: src, p: p, depth: 1, imported: imported, texts: texts}
	end, ok := closeOf(trimmed, 0)
	if !ok || strings.TrimSpace(trimmed[end+1:]) != "" {
		return false
	}
	stmts, ok := splitStatements(trimmed[1:end])
	if !ok || len(stmts) == 0 || !a.returnsConfig(stmts[len(stmts)-1]) {
		return false
	}
	return a.statements(stmts)
}

// importedText returns the masked text and the source of the module defining a function that a
// name of the audited file imports, and the function's masked text.
type importedText func(name string) (module *codeText, src, text string, ok bool)

type interceptorAudit struct {
	code  *codeText
	src   string
	p     string
	depth int
	// helper marks a helper's body: its returns are not used.
	helper bool
	// imported resolves a helper of another module; nil when none is read.
	imported importedText
	texts    *sourceTexts
}

func (a interceptorAudit) returnsConfig(s string) bool {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), ";"))
	return wordAt(s, "return") && a.config(s[len("return"):])
}

// config reports whether a returned expression is p itself or a copy of it
// that changes only keys that keep the URL.
func (a interceptorAudit) config(e string) bool {
	e = strings.TrimSpace(e)
	if strings.Trim(e, " ()") == a.p {
		return true
	}
	if !strings.HasPrefix(e, "{") {
		return false
	}
	end, ok := closeOf(e, 0)
	if !ok || strings.TrimSpace(e[end+1:]) != "" {
		return false
	}
	parts := splitTopLevel(e[1:end])
	if len(parts) == 0 || strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[0]), "...")) != a.p || !strings.HasPrefix(strings.TrimSpace(parts[0]), "...") {
		return false
	}
	for i, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" && i == len(parts)-2 {
			// A trailing comma.
			continue
		}
		key := leadingName(part)
		if key == "" || !keyKeepsURL(key) {
			return false
		}
		value := strings.TrimSpace(part[len(key):])
		if value == "" {
			value = ":" + key
		}
		if !strings.HasPrefix(value, ":") || !a.inert(value[1:]) {
			return false
		}
	}
	return true
}

func (a interceptorAudit) statements(stmts []string) bool {
	for _, s := range stmts {
		a.code.spend(len(s))
		if a.code.spent() || !a.statement(strings.TrimSpace(s)) {
			return false
		}
	}
	return true
}

func (a interceptorAudit) block(s string) bool {
	a.code.spend(2 * len(s))
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") {
		return a.statement(s)
	}
	end, ok := closeOf(s, 0)
	if !ok || strings.TrimSpace(s[end+1:]) != "" && strings.TrimSpace(s[end+1:]) != ";" {
		return false
	}
	stmts, ok := splitStatements(s[1:end])
	return ok && a.statements(stmts)
}

// statement audits one statement (without a trailing newline).
func (a interceptorAudit) statement(s string) bool {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimSuffix(s, ";"))
	switch {
	case s == "":
		return true
	case strings.HasPrefix(s, "{"):
		return a.block(s)
	case wordAt(s, "return"):
		rest := strings.TrimSpace(s[len("return"):])
		if a.helper {
			return rest == "" || a.inert(rest)
		}
		return a.config(rest)
	case wordAt(s, "throw"):
		return a.inert(strings.TrimSpace(s[len("throw"):]))
	case wordAt(s, "const") || wordAt(s, "let"):
		rest := strings.TrimSpace(s[strings.IndexAny(s, " \t\n"):])
		name := leadingName(rest)
		if name == "" || name == a.p {
			return false
		}
		rest = strings.TrimSpace(rest[len(name):])
		if strings.HasPrefix(rest, ":") {
			eq := topLevelIndex(rest, "=")
			if eq < 0 {
				// `let NAME: T;` declares an undefined local.
				return wordAt(s, "let")
			}
			rest = rest[eq:]
		}
		if rest == "" && wordAt(s, "let") {
			return true
		}
		if !strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "==") {
			return false
		}
		return a.inert(strings.TrimSpace(rest[1:]))
	case wordAt(s, "if"):
		cond, rest, ok := parenthesized(strings.TrimSpace(s[2:]))
		if !ok || !a.inert(cond) {
			return false
		}
		then, other, ok := splitElse(rest)
		if !ok || !a.block(then) {
			return false
		}
		return other == "" || a.block(other)
	case wordAt(s, "for"):
		head, rest, ok := parenthesized(strings.TrimSpace(s[3:]))
		if !ok || !a.forHead(head) {
			return false
		}
		return a.block(rest)
	case wordAt(s, "try"):
		return a.tryStatement(strings.TrimSpace(s[3:]))
	case wordAt(s, "delete"):
		return a.target(strings.TrimSpace(s[len("delete"):]), true)
	}
	if call, ok := a.helperCall(s); ok {
		return call
	}
	if lhs, rhs, ok := assignment(s); ok {
		return a.target(lhs, false) && a.inert(rhs)
	}
	return a.inert(s)
}

var forHead = regexp.MustCompile(`^(?:const|let)\s+([A-Za-z_$][\w$]*|\[\s*[A-Za-z_$][\w$]*(?:\s*,\s*[A-Za-z_$][\w$]*)*\s*\])\s+(of|in)\s+([\s\S]+)$`)

func (a interceptorAudit) forHead(head string) bool {
	m := forHead.FindStringSubmatch(strings.TrimSpace(head))
	if m == nil || regexp.MustCompile(`\b`+regexp.QuoteMeta(a.p)+`\b`).MatchString(m[1]) {
		return false
	}
	return a.inert(m[3])
}

func (a interceptorAudit) tryStatement(s string) bool {
	if !strings.HasPrefix(s, "{") {
		return false
	}
	end, ok := closeOf(s, 0)
	if !ok || !a.block(s[:end+1]) {
		return false
	}
	rest := strings.TrimSpace(s[end+1:])
	if wordAt(rest, "catch") {
		rest = strings.TrimSpace(rest[5:])
		if strings.HasPrefix(rest, "(") {
			param, after, ok := parenthesized(rest)
			name := leadingName(strings.TrimSpace(param))
			if !ok || name == "" || name == a.p || strings.TrimSpace(param) != name {
				return false
			}
			rest = strings.TrimSpace(after)
		}
		if !strings.HasPrefix(rest, "{") {
			return false
		}
		end, ok := closeOf(rest, 0)
		if !ok || !a.block(rest[:end+1]) {
			return false
		}
		rest = strings.TrimSpace(rest[end+1:])
	}
	if wordAt(rest, "finally") {
		rest = strings.TrimSpace(rest[7:])
		if !strings.HasPrefix(rest, "{") {
			return false
		}
		end, ok := closeOf(rest, 0)
		if !ok || !a.block(rest[:end+1]) {
			return false
		}
		rest = strings.TrimSpace(rest[end+1:])
	}
	return rest == ""
}

// helperCall audits `[await] NAME(args);` where an argument is exactly p:
// (true, true) admitted, (false, true) refused, (_, false) not this form.
func (a interceptorAudit) helperCall(s string) (bool, bool) {
	s = strings.TrimSpace(s)
	if wordAt(s, "await") {
		s = strings.TrimSpace(s[5:])
	}
	name := leadingName(s)
	if name == "" {
		return false, false
	}
	rest := strings.TrimSpace(s[len(name):])
	if !strings.HasPrefix(rest, "(") {
		return false, false
	}
	end, ok := closeOf(rest, 0)
	if !ok || strings.TrimSpace(rest[end+1:]) != "" {
		return false, false
	}
	args := splitTopLevel(rest[1:end])
	index := -1
	for i, arg := range args {
		if strings.TrimSpace(arg) == a.p {
			if index >= 0 {
				return false, true
			}
			index = i
		} else if !a.inert(arg) {
			return false, true
		}
	}
	if index < 0 {
		return false, false
	}
	if a.depth == 0 {
		return false, true
	}
	code, src := a.code, a.src
	text, ok := functionText(code, name)
	if !ok {
		if a.imported == nil || !onlyImported(a.code, a.src, name, a.texts) {
			return false, true
		}
		if code, src, text, ok = a.imported(name); !ok {
			return false, true
		}
	}
	param, body, ok := functionParam(text, index)
	if !ok {
		return false, true
	}
	b := strings.TrimSpace(body)
	if !strings.HasPrefix(b, "{") {
		return false, true
	}
	helper := interceptorAudit{code: code, src: src, p: param, depth: a.depth - 1, helper: true, texts: a.texts}
	return helper.block(b), true
}

// functionParam returns the name of the parameter at index of a function
// text and its body.
func functionParam(fn string, index int) (string, string, bool) {
	s := strings.TrimSpace(fn)
	s = strings.TrimSpace(strings.TrimPrefix(s, "async"))
	s = strings.TrimSpace(strings.TrimPrefix(s, "function"))
	open := strings.Index(s, "(")
	if open < 0 {
		return "", "", false
	}
	end, ok := closeOf(s, open)
	if !ok {
		return "", "", false
	}
	params := splitTopLevel(s[open+1 : end])
	if index >= len(params) {
		return "", "", false
	}
	name := leadingName(strings.TrimSpace(params[index]))
	if name == "" {
		return "", "", false
	}
	rest := strings.TrimSpace(s[end+1:])
	if strings.HasPrefix(rest, ":") {
		k := strings.Index(rest, "{")
		if arrow := strings.Index(rest, "=>"); arrow >= 0 && (k < 0 || arrow < k) {
			k = arrow
		}
		if k < 0 {
			return "", "", false
		}
		rest = rest[k:]
	}
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "=>"))
	return name, rest, true
}

// target audits a write or delete target: a member path of p whose first
// key keeps the URL, or a target that names no p.
func (a interceptorAudit) target(lhs string, del bool) bool {
	lhs = strings.TrimSpace(lhs)
	root, rest := a.paramRoot(lhs)
	if root {
		key, _, ok := firstKey(rest)
		return ok && keyKeepsURL(key)
	}
	if del {
		return !a.namesParam(lhs) && a.inert(lhs)
	}
	// A local or module variable, or a member of one.
	name := leadingName(lhs)
	return name != "" && name != a.p && !a.namesParam(lhs) && a.inert(lhs)
}

// paramRoot reports whether s starts with p, `(p as T)` or `(<T>p)`, and
// returns the rest.
func (a interceptorAudit) paramRoot(s string) (bool, string) {
	if strings.HasPrefix(s, "(") {
		end, ok := closeOf(s, 0)
		if !ok {
			return false, ""
		}
		inner := strings.TrimSpace(s[1:end])
		if wordAt(inner, a.p) && (strings.TrimSpace(inner[len(a.p):]) == "" || wordAt(strings.TrimSpace(inner[len(a.p):]), "as")) {
			return true, strings.TrimSpace(s[end+1:])
		}
		return false, ""
	}
	if wordAt(s, a.p) {
		return true, strings.TrimSpace(s[len(a.p):])
	}
	return false, ""
}

// firstKey reads `.K` or `?.K` (a masked string keeps its quotes but not
// its text, so a computed key is never read).
func firstKey(s string) (string, string, bool) {
	if name, rest, ok := memberName(s); ok {
		return name, rest, true
	}
	return "", "", false
}

func (a interceptorAudit) namesParam(s string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(a.p) + `\b`).MatchString(s)
}

// plainArrow is the head of an arrow function with plain parameters and an
// expression body.
var plainArrow = regexp.MustCompile(`(?:\(\s*(?:[A-Za-z_$][\w$]*(?:\s*,\s*[A-Za-z_$][\w$]*)*)?\s*\)|[A-Za-z_$][\w$]*)\s*=>\s*`)

// withoutArrows removes the heads of plain arrows from an expression, so
// that their bodies are judged in place; an arrow with a block body, or
// with a parameter that hides p, stays (and refuses).
func (a interceptorAudit) withoutArrows(e string) string {
	var b strings.Builder
	last := 0
	for _, m := range plainArrow.FindAllStringIndex(e, -1) {
		if strings.HasPrefix(e[m[1]:], "{") || a.namesParam(e[m[0]:m[1]]) {
			continue
		}
		b.WriteString(e[last:m[0]])
		last = m[1]
	}
	return b.String() + e[last:]
}

var getURICall = regexp.MustCompile(`(?:^|[^\w$.])([A-Za-z_$][\w$]*)\s*\.\s*getUri\s*\($`)

// inert audits an expression (see the list above).
func (a interceptorAudit) inert(e string) bool {
	a.code.spend(4 * expressionSteps * len(e))
	e = strings.TrimSpace(a.withoutArrows(e))
	if e == "" || inertForbidden.MatchString(e) || hasAssignment(e) || hasRegexSlash(e) {
		return false
	}
	uses := regexp.MustCompile(`\b`+regexp.QuoteMeta(a.p)+`\b`).FindAllStringIndex(e, -1)
	for _, u := range uses {
		if u[0] > 0 && (e[u[0]-1] == '$' || e[u[0]-1] == '.' && !(u[0] > 1 && e[u[0]-2] == '.')) {
			// A property of another object that has p's name.
			continue
		}
		if u[1] < len(e) && e[u[1]] == '$' {
			continue
		}
		after := strings.TrimLeft(e[u[1]:], " \t\r\n")
		before := strings.TrimRight(e[:u[0]], " \t\r\n")
		if m := getURICall.FindStringSubmatch(before); m != nil && strings.HasPrefix(after, ")") && axiosDefaultImport(a.code, a.src, m[1], a.texts) {
			continue
		}
		if strings.HasSuffix(before, "(") && wordAt(after, "as") {
			// `(p as T).K`: the key follows the closing parenthesis.
			close := strings.Index(after, ")")
			if close < 0 {
				return false
			}
			after = strings.TrimLeft(after[close+1:], " \t\r\n")
		}
		key, _, ok := firstKey(after)
		if !ok || !(keyKeepsURL(key) || key == "url" || key == "baseURL" || key == "method") {
			return false
		}
		if key == "url" || key == "baseURL" || key == "method" {
			// A string read, not a call on it that could see the object.
			_, rest, _ := firstKey(after)
			if strings.HasPrefix(rest, "(") {
				return false
			}
		}
	}
	return true
}

// hasAssignment reports an assignment operator outside comparisons.
func hasAssignment(e string) bool {
	for i := 0; i < len(e); i++ {
		if e[i] != '=' {
			continue
		}
		next := byte(0)
		if i+1 < len(e) {
			next = e[i+1]
		}
		if next == '=' || next == '>' {
			i++
			for i+1 < len(e) && e[i+1] == '=' {
				i++
			}
			continue
		}
		if i == 0 {
			return true
		}
		switch e[i-1] {
		case '!':
			continue
		case '<', '>':
			if i >= 2 && e[i-2] == e[i-1] {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// hasRegexSlash reports a slash that may start a regex literal (masked
// regex bodies are blank, but the slashes stay).
func hasRegexSlash(e string) bool {
	return strings.HasPrefix(strings.TrimSpace(e), "/") || regexStart.MatchString(e)
}

// assignment splits `L op E` at its top-level assignment operator.
func assignment(s string) (string, string, bool) {
	level := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
		case '=':
			if level != 0 {
				continue
			}
			if i+1 < len(s) && (s[i+1] == '=' || s[i+1] == '>') {
				i++
				continue
			}
			j := i
			for j > 0 && strings.IndexByte("?|&+", s[j-1]) >= 0 {
				j--
			}
			if j < i && i-j > 2 || j > 0 && strings.IndexByte("!<>=-*/%^", s[j-1]) >= 0 {
				return "", "", false
			}
			op := s[j : i+1]
			switch op {
			case "=", "??=", "||=", "&&=", "+=":
				return strings.TrimSpace(s[:j]), strings.TrimSpace(s[i+1:]), true
			}
			return "", "", false
		}
	}
	return "", "", false
}

func topLevelIndex(s, sub string) int {
	level := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			level++
		case ')', ']', '}', '>':
			level--
		}
		if level == 0 && strings.HasPrefix(s[i:], sub) && !strings.HasPrefix(s[i:], "==") && !strings.HasPrefix(s[i:], "=>") {
			return i
		}
	}
	return -1
}

// parenthesized splits `( inner ) rest`.
func parenthesized(s string) (string, string, bool) {
	if !strings.HasPrefix(s, "(") {
		return "", "", false
	}
	end, ok := closeOf(s, 0)
	if !ok {
		return "", "", false
	}
	return s[1:end], strings.TrimSpace(s[end+1:]), true
}

// splitElse splits the statement after an if condition into its
// consequence and the text after a top-level `else`.
func splitElse(s string) (string, string, bool) {
	s = strings.TrimSpace(s)
	var then string
	if strings.HasPrefix(s, "{") {
		end, ok := closeOf(s, 0)
		if !ok {
			return "", "", false
		}
		then = s[:end+1]
		s = strings.TrimSpace(s[end+1:])
	} else {
		stmts, ok := splitStatements(s)
		if !ok || len(stmts) == 0 {
			return "", "", false
		}
		then = stmts[0]
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s[len(stmts[0]):]), ";"))
		// splitStatements keeps the text; recompute the rest.
	}
	if s == "" {
		return then, "", true
	}
	if !wordAt(s, "else") {
		return "", "", false
	}
	return then, strings.TrimSpace(s[4:]), true
}

// splitStatements splits a block body into top-level statements: at `;`,
// after a braced block that ends an if/for/try statement, and at line
// ends where automatic semicolon insertion applies.
func splitStatements(body string) ([]string, bool) {
	var out []string
	start := 0
	level := 0
	for i := 0; i < len(body); i++ {
		switch c := body[i]; c {
		case '(', '[', '{':
			level++
		case ')', ']':
			level--
		case '}':
			level--
			if level == 0 {
				// A block statement ends here unless else/catch/finally or
				// an operator continues it.
				rest := strings.TrimLeft(body[i+1:], " \t\r\n")
				cur := strings.TrimSpace(body[start : i+1])
				if blockStatement(cur) && !wordAt(rest, "else") && !wordAt(rest, "catch") && !wordAt(rest, "finally") && !strings.HasPrefix(rest, ";") {
					out = append(out, cur)
					start = i + 1
				}
			}
		case ';':
			if level == 0 {
				out = append(out, body[start:i])
				start = i + 1
			}
		case '\n':
			if level == 0 && strings.TrimSpace(body[start:i]) != "" && asiBreak(body[start:i], body[i+1:]) && !blockHead(strings.TrimSpace(body[start:i])) {
				out = append(out, body[start:i])
				start = i + 1
			}
		}
		if level < 0 {
			return nil, false
		}
	}
	if level != 0 {
		return nil, false
	}
	if strings.TrimSpace(body[start:]) != "" {
		out = append(out, body[start:])
	}
	var kept []string
	for _, s := range out {
		if strings.TrimSpace(s) != "" {
			kept = append(kept, s)
		}
	}
	return kept, true
}

// blockStatement reports a statement text that may end with a block:
// if/else, for, try/catch/finally, or a bare block.
func blockStatement(s string) bool {
	return strings.HasPrefix(s, "{") || wordAt(s, "if") || wordAt(s, "for") || wordAt(s, "try") || wordAt(s, "else")
}

// blockHead reports a statement head whose body follows on the next line
// (`if (x)`, `else`, `for (...)`).
func blockHead(s string) bool {
	if s == "else" || strings.HasSuffix(s, " else") {
		return true
	}
	if wordAt(s, "if") || wordAt(s, "for") {
		_, rest, ok := parenthesized(strings.TrimSpace(s[strings.IndexAny(s, "("):]))
		return ok && rest == ""
	}
	return false
}
