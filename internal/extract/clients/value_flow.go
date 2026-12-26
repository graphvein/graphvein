package clients

import (
	"regexp"
	"strings"
)

// Value flow over masked code (maskCode): where one occurrence of a
// followed value goes. The axios value tracking (row AX-T1, axios_values.go)
// and the dynamic load check (row WO-R2, wrapper_objects.go) follow a set of
// names through a file the same way: each occurrence is a binding site, a
// read (a member, a call, a condition, an operand), a write through it, or a
// value handed on to a name, a function's return, an export, or anywhere
// else (an escape). The reading is textual and conservative: a name is
// followed in the whole file (shadowing makes the set larger, never
// smaller), and every form the reader does not know is an escape.

// flowKind is the outcome of one occurrence.
type flowKind int

const (
	// flowRead: the value is read, called, compared or discarded.
	flowRead flowKind = iota
	// flowName: the value is held by another local name (flow.name).
	flowName
	// flowFactory: the value is returned by the function bound to
	// flow.name, whose calls give the value.
	flowFactory
	// flowExportDefault: the value is the module's anonymous default
	// export.
	flowExportDefault
	// flowProperty: the value is stored as the property flow.name of an
	// object (a literal key, a member assignment, a class field).
	flowProperty
	// flowHolder: the value is the property flow.prop of an object
	// literal held by the local flow.name.
	flowHolder
	// flowArgument: the value (or an object literal holding it as the
	// property flow.prop) is the argument flow.index of a call of
	// flow.name (a name or `namespace.name`).
	flowArgument
	// flowEscape: anything else (a call argument, a stored value, a
	// returned value of an unnamed function, a write the caller refuses).
	flowEscape
)

type flow struct {
	kind   flowKind
	name   string
	reason string
	prop   string
	index  int
	// also are local names assigned the value inside a group on the way
	// (`(cache ??= axios.create())`).
	also []string
	// callStart and callEnd delimit the call of a flowArgument.
	callStart, callEnd int
}

// chainLink is one postfix element after a value: a member `.K` or `?.K`
// (kind '.'), a computed member (kind '['), or a call (kind '(').
type chainLink struct {
	kind       byte
	name       string
	start, end int
}

// postfixChain reads the member, computed member and call chain at offset
// i (TypeScript non-null assertions are skipped). It returns the links and
// the offset after the last one.
func postfixChain(c *codeText, i int) ([]chainLink, int) {
	code := c.code
	var links []chainLink
	for !c.spent() {
		c.spend(1)
		j := c.blankEnd(i)
		if j >= len(code) {
			return links, i
		}
		rest := code[j:]
		switch {
		case rest[0] == '!' && !strings.HasPrefix(rest, "!="):
			i = j + 1
			continue
		case strings.HasPrefix(rest, "?.(") || strings.HasPrefix(rest, "?.["):
			end, ok := c.closeOf(j + 2)
			if !ok {
				return links, i
			}
			links = append(links, chainLink{kind: rest[2], start: j, end: end + 1})
			i = end + 1
		case strings.HasPrefix(rest, "?.") || rest[0] == '.' && !strings.HasPrefix(rest, ".."):
			k := j + 1
			if rest[0] == '?' {
				k = j + 2
			}
			k = c.blankEnd(k)
			name := leadingName(code[k:])
			if name == "" {
				return links, i
			}
			links = append(links, chainLink{kind: '.', name: name, start: k, end: k + len(name)})
			i = k + len(name)
		case rest[0] == '[' || rest[0] == '(':
			end, ok := c.closeOf(j)
			if !ok {
				return links, i
			}
			links = append(links, chainLink{kind: rest[0], start: j, end: end + 1})
			i = end + 1
		default:
			return links, i
		}
	}
	return links, i
}

var assignOps = []string{">>>=", "**=", "<<=", ">>=", "&&=", "||=", "??=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^="}

// assignedAt reports an assignment or update operator at the start of s.
func assignedAt(s string) bool {
	s = strings.TrimLeft(s, " \t\r\n")
	if strings.HasPrefix(s, "++") || strings.HasPrefix(s, "--") {
		return true
	}
	if strings.HasPrefix(s, "=") {
		return !strings.HasPrefix(s, "==") && !strings.HasPrefix(s, "=>")
	}
	for _, op := range assignOps {
		if strings.HasPrefix(s, op) {
			return true
		}
	}
	return false
}

// writtenTarget reports whether the expression [start,end) is the target
// of a write: an assignment or update after it, `delete`, `++` or `--`
// before it, a destructuring assignment target, or the binding of a
// for-in/of head.
func writtenTarget(c *codeText, start, end int) bool {
	code := c.code
	if assignedAt(code[end:]) {
		return true
	}
	before := c.before(start)
	if wordBefore(before, "delete") || strings.HasSuffix(before, "++") || strings.HasSuffix(before, "--") {
		return true
	}
	if open := c.enclosingOpen(start); open >= 0 && code[open] == '[' && keyBracket(c, open) {
		// `m[X.k] = v`, `{ [X.k]: v }`: X is read for the key.
		return false
	}
	if enclosingPattern(c, start) {
		return true
	}
	after := c.after(end)
	if wordAt(after, "of") || wordAt(after, "in") {
		open := c.enclosingOpen(start)
		if open >= 0 && code[open] == '(' && wordBefore(c.before(open), "for") {
			return true
		}
	}
	return false
}

// keyBracket reports whether the `[` at open holds a key: an index after a
// value (`m[k]`, `m?.[k]`), or a computed key of an object literal, pattern
// or class body (`{ [k]: v }`, `{ [k]() {} }`).
func keyBracket(c *codeText, open int) bool {
	code := c.code
	head := c.before(open)
	if head == "" {
		return false
	}
	if strings.HasSuffix(head, "?.") || strings.HasSuffix(head, ")") || strings.HasSuffix(head, "]") {
		return true
	}
	if isIdentifierByte(head[len(head)-1]) {
		switch w := lastWord(head); w {
		case "const", "let", "var", "of", "in":
			return false
		default:
			return !groupKeywords[w]
		}
	}
	if !strings.HasSuffix(head, "{") && !strings.HasSuffix(head, ",") {
		return false
	}
	outer := c.enclosingOpen(open)
	end, ok := c.closeOf(open)
	if !ok || outer < 0 || code[outer] != '{' {
		return false
	}
	after := c.after(end + 1)
	return strings.HasPrefix(after, ":") || strings.HasPrefix(after, "(")
}

// skipCasts skips TypeScript `as T`, `satisfies T` and non-null `!` after
// offset i.
func skipCasts(c *codeText, i int) int {
	code := c.code
	for {
		j := c.blankEnd(i)
		rest := code[j:]
		switch {
		case strings.HasPrefix(rest, "!") && !strings.HasPrefix(rest, "!="):
			i = j + 1
			continue
		case wordAt(rest, "as") || wordAt(rest, "satisfies"):
			k := j + 2
			if wordAt(rest, "satisfies") {
				k = j + 9
			}
			i = skipType(c, k)
			continue
		}
		return i
	}
}

// skipType returns the offset after a type expression starting at i: up to
// the first `)`, `]`, `}`, `;`, `,`, `=` (not `=>`), `?`, `:` or `&&`,
// `||`, `??` outside brackets, or a line break that ends a statement.
func skipType(c *codeText, i int) int {
	code := c.code
	level := 0
	for k := i; k < len(code); k++ {
		c.spend(1)
		b := code[k]
		switch b {
		case '(', '[', '{', '<':
			level++
		case ')', ']', '}', '>':
			if b == '>' && k > 0 && code[k-1] == '=' {
				continue
			}
			if level == 0 {
				return k
			}
			level--
		case ';', ',', '?', ':':
			if level == 0 {
				return k
			}
		case '=':
			if level == 0 && !strings.HasPrefix(code[k:], "=>") {
				return k
			}
		case '&', '|':
			if level == 0 && k+1 < len(code) && code[k+1] == b {
				return k
			}
		case '\n':
			if level == 0 && c.endsStatement(i, k) {
				return k
			}
		}
	}
	return len(code)
}

// lastWord returns the identifier at the end of s.
func lastWord(s string) string {
	j := len(s)
	for j > 0 && isIdentifierByte(s[j-1]) {
		j--
	}
	return s[j:]
}

var groupKeywords = map[string]bool{
	"return": true, "typeof": true, "await": true, "void": true, "in": true, "of": true, "case": true,
	"throw": true, "yield": true, "else": true, "do": true, "delete": true, "instanceof": true, "new": true,
}

// objectBrace reports whether the brace at open starts an object literal
// (not a block, a class body or a pattern).
func objectBrace(c *codeText, open int) bool {
	head := c.before(open)
	if head == "" {
		return false
	}
	if w := lastWord(head); w != "" {
		return w == "return" || w == "default" || w == "typeof" || w == "await" || w == "yield" || w == "case" || w == "in" || w == "of" || w == "throw" || w == "void"
	}
	switch head[len(head)-1] {
	case '=':
		return !strings.HasSuffix(head, "=>")
	case '(', ',', ':', '?', '[', '|', '&', '!', '+', '-', '*', '/', '%', '<', '~', '^':
		return true
	case '.':
		// A spread `...{`.
		return strings.HasSuffix(head, "...")
	}
	return false
}

var classHead = regexp.MustCompile(`\bclass(\s+[A-Za-z_$][\w$]*)?(\s*<[^{]*>)?(\s+(extends|implements)\s[^{]*)?$`)

// classBody reports whether the brace at open starts a class body.
func classBody(c *codeText, open int) bool {
	head := c.before(open)
	start := len(head) - 400
	if start < 0 {
		start = 0
	}
	c.spend(expressionSteps * (len(head) - start))
	return classHead.MatchString(head[start:])
}

// statementStart returns the offset where the statement holding offset at
// starts, at or after from (the block's first offset).
func statementStart(c *codeText, from, at int) int {
	code := c.code
	for i := at - 1; i >= from; i-- {
		c.spend(1)
		switch code[i] {
		case ')', ']', '}':
			open, ok := c.openOf(i)
			if !ok || open < from {
				return from
			}
			i = open
		case '(', '[', '{', ';':
			return i + 1
		case '\n':
			if c.endsStatement(from, i) {
				return i + 1
			}
		}
	}
	return from
}

// topLevelAssign returns the offset and length of the first assignment
// operator of s outside brackets (not a comparison or an arrow), or -1.
func topLevelAssign(s string) (int, int) {
	level := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
		case '=':
			if level != 0 {
				continue
			}
			if strings.HasPrefix(s[i:], "==") {
				i += 2
				continue
			}
			if strings.HasPrefix(s[i:], "=>") {
				i++
				continue
			}
			if i > 0 && strings.IndexByte("!<>", s[i-1]) >= 0 && !(i > 1 && s[i-2] == s[i-1]) {
				continue
			}
			start := i
			for start > 0 && strings.IndexByte("+-*/%&|^?<>", s[start-1]) >= 0 {
				start--
			}
			return start, i + 1 - start
		}
	}
	return -1, 0
}

// topLevelHas reports whether s holds sub outside brackets.
func topLevelHas(s, sub string) bool {
	level := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
		default:
			if level == 0 && strings.HasPrefix(s[i:], sub) {
				return true
			}
		}
	}
	return false
}

var (
	declarationHead = regexp.MustCompile(`^(?:export\s+)?(?:declare\s+)?(?:const|let|var|import)\s+`)
	labelHead       = regexp.MustCompile(`^(?:case\b[^:]*|default\s*):`)
	typedName       = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*(?:!\s*)?(?::.*)?$`)
)

// valueFlow decides where the value of the expression [s,e) goes: it
// climbs out of grouping parentheses (a group whose prefix holds an arrow
// makes the value a function's return), reads a computed key or a
// condition as a read, an argument, array element or object property as an
// escape, and at the statement level reads the statement's head. after is
// called on the postfix chain after a group and reports whether the chain
// consumed the value (a member read or call) and whether that escapes.
func valueFlow(c *codeText, s, e int, chain func(s int, links []chainLink, end int) (consumed bool, escape string)) flow {
	fl := valueFlowAt(c, s, e, chain, nil)
	return fl
}

func valueFlowAt(c *codeText, s, e int, chain func(s int, links []chainLink, end int) (consumed bool, escape string), also []string) flow {
	code := c.code
	factory := false
	for {
		if c.spent() {
			return flow{kind: flowEscape, reason: "not followed"}
		}
		e = skipCasts(c, e)
		open := c.enclosingOpen(s)
		blockStart := 0
		if open >= 0 {
			switch code[open] {
			case '(':
				head := c.before(open)
				w := lastWord(head)
				switch {
				case w == "if" || w == "while" || w == "switch":
					return flow{kind: flowRead}
				case w != "" && !groupKeywords[w] || strings.HasSuffix(head, ")") || strings.HasSuffix(head, "]") || strings.HasSuffix(head, ">") && !strings.HasSuffix(head, "=>"):
					if factory {
						return flow{kind: flowEscape, reason: "function passed as an argument"}
					}
					return argumentFlow(c, open, s, e, also)
				}
				close, ok := c.closeOf(open)
				if !ok {
					return flow{kind: flowEscape, reason: "unbalanced"}
				}
				c.spend(2 * (s - open))
				if at, n := topLevelAssign(code[open+1 : s]); at >= 0 {
					// `(NAME = value)`, `(NAME ??= value)`: NAME holds it
					// too.
					target := strings.TrimSpace(code[open+1 : open+1+at])
					op := code[open+1+at : open+1+at+n]
					if leadingName(target) != target || !(op == "=" || op == "??=" || op == "||=" || op == "&&=") || strings.TrimSpace(code[open+1+at+n:s]) != "" {
						return flow{kind: flowEscape, reason: "assigned inside an expression"}
					}
					also = append(also, target)
				} else if topLevelHas(code[open+1:s], "=>") {
					if factory {
						return flow{kind: flowEscape, reason: "function returning a function"}
					}
					factory = true
				}
				s, e = open, close+1
				links, end := postfixChain(c, e)
				if len(links) > 0 {
					if factory {
						return flow{kind: flowEscape, reason: "function value used"}
					}
					consumed, escape := chain(s, links, end)
					if escape != "" {
						return flow{kind: flowEscape, reason: escape}
					}
					if consumed {
						return flow{kind: flowRead}
					}
					e = end
				}
				continue
			case '[':
				if keyBracket(c, open) {
					return flow{kind: flowRead}
				}
				return flow{kind: flowEscape, reason: "array element"}
			case '{':
				if open > 0 && code[open-1] == '$' {
					if taggedTemplate(c, open-1) {
						return flow{kind: flowEscape, reason: "template tag"}
					}
					return flow{kind: flowRead}
				}
				if objectBrace(c, open) {
					if factory {
						return flow{kind: flowEscape, reason: "function stored in an object"}
					}
					key := literalKeyOf(c, open, s, e)
					if key == "" {
						return flow{kind: flowEscape, reason: "object property"}
					}
					close, ok := c.closeOf(open)
					if !ok {
						return flow{kind: flowEscape, reason: "unbalanced"}
					}
					// Where the literal goes: a local, or an argument.
					lf := valueFlowAt(c, open, close+1, func(int, []chainLink, int) (bool, string) {
						return false, "member of a literal"
					}, nil)
					switch {
					case lf.kind == flowName && len(lf.also) == 0:
						return flow{kind: flowHolder, name: lf.name, prop: key, also: also}
					case lf.kind == flowArgument && lf.prop == "" && len(lf.also) == 0:
						return flow{kind: flowArgument, name: lf.name, index: lf.index, prop: key, also: also, callStart: lf.callStart, callEnd: lf.callEnd}
					}
					return flow{kind: flowProperty, name: key, also: also}
				}
				if classBody(c, open) {
					if !factory {
						if key := classFieldOf(c, open, s); key != "" {
							return flow{kind: flowProperty, name: key}
						}
					}
					return flow{kind: flowEscape, reason: "class field"}
				}
				blockStart = open + 1
			}
		}
		fl := statementFlow(c, blockStart, s, factory)
		fl.also = append(fl.also, also...)
		return fl
	}
}

// taggedTemplate reports whether the template literal holding the `$` of a
// substitution at offset at is tagged: the tag receives the value.
func taggedTemplate(c *codeText, at int) bool {
	code := c.code
	for i := at - 1; i >= 0; i-- {
		c.spend(1)
		switch code[i] {
		case '}':
			open, ok := c.openOf(i)
			if !ok {
				return true
			}
			i = open
		case '`':
			head := c.before(i)
			if head == "" {
				return false
			}
			if w := lastWord(head); w != "" {
				return !groupKeywords[w] && w != "default"
			}
			c := head[len(head)-1]
			return c == ')' || c == ']' || c == '>'
		}
	}
	return true
}

// assignsPlainLiterals reports whether every argument after the first of
// the call whose parentheses are [open, close] is an object literal
// without a spread, a computed key, or a `defaults` or `interceptors` key.
func assignsPlainLiterals(c *codeText, open, close int) bool {
	code := c.code
	c.spend(3 * (close - open))
	args := splitTopLevel(code[open+1 : close])
	if len(args) == 0 {
		return false
	}
	for _, arg := range args[1:] {
		arg = strings.TrimSpace(arg)
		if !strings.HasPrefix(arg, "{") || !strings.HasSuffix(arg, "}") {
			return false
		}
		for _, part := range splitTopLevel(arg[1 : len(arg)-1]) {
			part = strings.TrimSpace(part)
			key := leadingName(part)
			if part != "" && (key == "" || key == "defaults" || key == "interceptors" || key == "__proto__") {
				return false
			}
		}
	}
	return len(args) > 1
}

// calleeStart is an offset of head from which calleeName matches as from its
// start: one character before the last `name` or `name . name`. The
// expression reads everything it is given, and head is the file up to the
// call, once per argument looked at.
func calleeStart(head string) int {
	i := len(head)
	word := func() {
		for i > 0 && isIdentifierByte(head[i-1]) {
			i--
		}
	}
	space := func() {
		for i > 0 && strings.IndexByte(" \t\r\n\f", head[i-1]) >= 0 {
			i--
		}
	}
	word()
	space()
	if i > 0 && head[i-1] == '.' {
		i--
		space()
		word()
	}
	return max(i-1, 0)
}

var calleeName = regexp.MustCompile(`(?:^|[^\w$.])((?:[A-Za-z_$][\w$]*\s*\.\s*)?[A-Za-z_$][\w$]*)$`)

// argumentFlow reads a value inside the parentheses opened at open: the
// whole argument number i of a call of a name or `namespace.name`, or an
// escape.
func argumentFlow(c *codeText, open, s, e int, also []string) flow {
	code := c.code
	close, ok := c.closeOf(open)
	if !ok {
		return flow{kind: flowEscape, reason: "unbalanced"}
	}
	head := c.before(open)
	c.spend(64 * expressionSteps)
	m := calleeName.FindStringSubmatch(head[calleeStart(head):])
	if m == nil || wordBefore(strings.TrimRight(head[:len(head)-len(m[1])], " \t\r\n"), "new") {
		return flow{kind: flowEscape, reason: "call argument"}
	}
	callee := strings.Join(strings.Fields(strings.ReplaceAll(m[1], ".", " . ")), "")
	if callee == "Object.assign" && strings.TrimSpace(code[open+1:s]) == "" && assignsPlainLiterals(c, open, close) {
		// Object.assign(V, { … }) returns V; the literals add no
		// defaults, interceptors or spread members (row AX-G2 judges the
		// request members).
		return valueFlowAt(c, c.blankEnd(len(head)-len(m[1])), close+1, func(int, []chainLink, int) (bool, string) {
			return false, "member of Object.assign"
		}, also)
	}
	index, start := 0, open+1
	for i := open + 1; i < s; i++ {
		c.spend(1)
		switch code[i] {
		case '(', '[', '{':
			i, _ = c.closeOf(i)
		case ',':
			index++
			start = i + 1
		}
	}
	// The type of a cast may hold commas (`x as Record<string, unknown>`).
	after := skipCasts(c, e)
	if after > close {
		return flow{kind: flowEscape, reason: "call argument"}
	}
	end := close
	for i := after; i < end; i++ {
		c.spend(1)
		switch code[i] {
		case '(', '[', '{':
			i, _ = c.closeOf(i)
		case ',':
			end = i
		}
	}
	if strings.TrimSpace(code[start:s]) != "" || strings.TrimSpace(code[after:end]) != "" {
		return flow{kind: flowEscape, reason: "call argument"}
	}
	return flow{kind: flowArgument, name: callee, index: index, also: also, callStart: len(head) - len(m[1]), callEnd: close + 1}
}

// statementFlow reads the head of the statement holding the value at s.
func statementFlow(c *codeText, blockStart, s int, factory bool) flow {
	code := c.code
	st := statementStart(c, blockStart, s)
	c.spend(4 * expressionSteps * (s - st))
	prefix := strings.TrimSpace(code[st:s])
	if m := labelHead.FindString(prefix); m != "" {
		prefix = strings.TrimSpace(prefix[len(m):])
	}
	if at, n := topLevelAssign(prefix); at >= 0 {
		lhs := strings.TrimSpace(prefix[:at])
		rhs := prefix[at+n:]
		declared := false
		if m := declarationHead.FindString(lhs); m != "" {
			lhs = strings.TrimSpace(lhs[len(m):])
			declared = true
		}
		if topLevelHas(rhs, ",") || topLevelAssignAny(rhs) {
			return flow{kind: flowEscape, reason: "several targets"}
		}
		m := typedName.FindStringSubmatch(lhs)
		if m == nil || !declared && strings.Contains(lhs, ":") {
			if strings.HasPrefix(lhs, "{") || strings.HasPrefix(lhs, "[") {
				return flow{kind: flowEscape, reason: "destructuring"}
			}
			if key := storedMember(lhs); key != "" && !factory && !declared && prefix[at:at+n] == "=" && strings.TrimSpace(rhs) == "" {
				return flow{kind: flowProperty, name: key}
			}
			return flow{kind: flowEscape, reason: "stored in " + compactText(lhs)}
		}
		if topLevelHas(rhs, "=>") {
			if factory {
				return flow{kind: flowEscape, reason: "function returning a function"}
			}
			return flow{kind: flowFactory, name: m[1]}
		}
		if factory {
			return flow{kind: flowFactory, name: m[1]}
		}
		if !declared && !declaredLocal(c, m[1]) {
			return flow{kind: flowEscape, reason: "assigned to the global " + m[1]}
		}
		return flow{kind: flowName, name: m[1]}
	}
	if factory {
		// A function value outside a declaration.
		return flow{kind: flowEscape, reason: "function value"}
	}
	switch {
	case wordAt(prefix, "return"):
		if topLevelHas(prefix, "=>") {
			return flow{kind: flowEscape, reason: "returned in a function"}
		}
		if name := returningFunction(c, st); name != "" {
			return flow{kind: flowFactory, name: name}
		}
		return flow{kind: flowEscape, reason: "returned"}
	case strings.HasPrefix(prefix, "export") && wordAt(strings.TrimSpace(strings.TrimPrefix(prefix, "export")), "default"):
		if topLevelHas(prefix, "=>") {
			return flow{kind: flowEscape, reason: "default export function"}
		}
		return flow{kind: flowExportDefault}
	case wordAt(prefix, "throw"), wordAt(prefix, "yield"), wordAt(prefix, "export"), wordAt(prefix, "module"), wordAt(prefix, "exports"):
		return flow{kind: flowEscape, reason: "statement " + compactText(prefix)}
	case topLevelHas(prefix, "=>"):
		return flow{kind: flowEscape, reason: "returned by an arrow"}
	}
	return flow{kind: flowRead}
}

var memberTarget = regexp.MustCompile(`^(?:[A-Za-z_$][\w$]*)(?:\s*\??\.\s*[A-Za-z_$][\w$]*)*\s*\??\.\s*([A-Za-z_$][\w$]*)$`)

// storedMember returns P of a member target `X.P` (a chain of names; not
// `module.exports`, whose value is what a require returns).
func storedMember(lhs string) string {
	m := memberTarget.FindStringSubmatch(lhs)
	if m == nil || m[1] == "exports" || m[1] == "prototype" || m[1] == "__proto__" {
		return ""
	}
	return m[1]
}

// literalKeyOf returns the key P when the value [s,e) is the whole value of
// a property `P: value` or a shorthand `{ P }` of the object literal
// opened at open; "" for a computed, quoted or spread key.
func literalKeyOf(c *codeText, open, s, e int) string {
	code := c.code
	start := open + 1
	for i := s - 1; i > open; i-- {
		c.spend(1)
		switch code[i] {
		case ')', ']', '}':
			i, _ = c.openOf(i)
		case ',':
			start = i + 1
			i = open
		}
	}
	head := strings.TrimSpace(code[start:s])
	after := c.after(e)
	if !strings.HasPrefix(after, ",") && !strings.HasPrefix(after, "}") {
		return ""
	}
	if head == "" {
		// A shorthand property: the value is a name.
		name := strings.TrimSpace(code[s:e])
		if leadingName(name) == name {
			return name
		}
		return ""
	}
	if !strings.HasSuffix(head, ":") {
		return ""
	}
	key := strings.TrimSpace(strings.TrimSuffix(head, ":"))
	if leadingName(key) != key || key == "__proto__" {
		return ""
	}
	return key
}

var classField = regexp.MustCompile(`^(?:(?:public|private|protected|readonly|static|declare|override|accessor)\s+)*#?([A-Za-z_$][\w$]*)\s*[!?]?\s*(?::[^=]*)?=$`)

// classFieldOf returns P of a class field `P = value` (with modifiers and
// a type) whose whole initializer is the value at s.
func classFieldOf(c *codeText, open, s int) string {
	code := c.code
	st := statementStart(c, open+1, s)
	c.spend(expressionSteps * (s - st))
	m := classField.FindStringSubmatch(strings.TrimSpace(code[st:s]))
	if m == nil {
		return ""
	}
	return m[1]
}

func topLevelAssignAny(s string) bool {
	at, _ := topLevelAssign(s)
	return at >= 0
}

func compactText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

// declaredLocal reports a `let NAME` or `var NAME` declaration in the file.
func declaredLocal(c *codeText, name string) bool {
	for _, at := range c.occurrences(name) {
		if c.declaredAt(at[0], "let", "var") {
			return true
		}
	}
	return false
}

var (
	functionDeclaration = regexp.MustCompile(`(?:^|[^\w$.])(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)\s*(?:<[^>(]*>)?\s*$`)
	arrowDeclaration    = regexp.MustCompile(`(?:^|[;{}\n])\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=;]*)?=\s*(?:async\s*)?$`)
	functionExpression  = regexp.MustCompile(`(?:^|[;{}\n])\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=;]*)?=\s*(?:async\s+)?function\s*\*?\s*(?:[A-Za-z_$][\w$]*)?\s*(?:<[^>(]*>)?\s*$`)
)

// returningFunction returns the name a `return` statement at st returns
// from: a function declaration, or a const/let/var bound directly to an
// arrow or function expression, climbing through control blocks; "" for a
// method, a callback or anything else.
func returningFunction(c *codeText, st int) string {
	code := c.code
	b := c.enclosingOpen(st)
	for depth := 0; b >= 0 && depth < 32; depth++ {
		if code[b] != '{' {
			return ""
		}
		head := c.before(b)
		switch w := lastWord(head); {
		case w == "else" || w == "try" || w == "finally" || w == "do":
			b = c.enclosingOpen(b)
			continue
		case strings.HasSuffix(head, "=>"):
			params := strings.TrimRight(strings.TrimSuffix(head, "=>"), " \t\r\n")
			var start int
			if strings.HasSuffix(params, ")") {
				open, ok := c.openOf(len(params) - 1)
				if !ok {
					return ""
				}
				start = open
			} else if w := lastWord(params); w != "" {
				start = len(params) - len(w)
			} else {
				// A return type between the parameters and the arrow.
				return ""
			}
			if m := arrowDeclaration.FindStringSubmatch(code[max(0, start-300):start]); m != nil {
				return m[1]
			}
			return ""
		case strings.HasSuffix(head, ")") || strings.Contains(head[max(0, len(head)-200):], ")"):
			close := strings.LastIndex(head, ")")
			if strings.TrimSpace(head[close+1:]) != "" && !strings.HasPrefix(strings.TrimSpace(head[close+1:]), ":") {
				return ""
			}
			open, ok := c.openOf(close)
			if !ok {
				return ""
			}
			before := c.before(open)
			switch lastWord(before) {
			case "if", "for", "while", "switch", "catch", "with":
				b = c.enclosingOpen(b)
				continue
			}
			window := before[max(0, len(before)-300):]
			c.spend(2 * expressionSteps * len(window))
			if m := functionExpression.FindStringSubmatch(window); m != nil {
				return m[1]
			}
			if m := functionDeclaration.FindStringSubmatch(window); m != nil {
				return m[1]
			}
			return ""
		}
		return ""
	}
	return ""
}
