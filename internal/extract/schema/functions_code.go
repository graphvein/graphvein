package schema

import (
	"regexp"
	"slices"
	"strings"
)

// Code of a Supabase set that is not read in full (rows SB-F1 and SB-S1): it
// may have dropped or renamed a function, or removed a bucket, unless its
// text shows that it did not.

// functionWord finds the words a statement needs to drop, rename or move a
// function, itself or through its schema, owner, extension or a type.
var functionWord = regexp.MustCompile(`(?i)(^|[^a-z0-9_])(function|routine|procedure|schema|owned|extension|cascade)($|[^a-z0-9_])`)

// harmlessWord finds such words after ON and IN, where they name what a GRANT
// or a comment is about.
var harmlessWord = regexp.MustCompile(`(?i)\b(on|in)\s+(function|routine|procedure|schema)\b`)

// constantWord splits a string constant into words.
var constantWord = regexp.MustCompile(`[\pL_][\pL\pN_$]*`)

// codeScan reads the bodies a statement may run and judges their text.
type codeScan struct {
	s     *state
	queue []*routineBody
	seen  map[*routineBody]bool
	names map[string]bool
	data  bool
	// functions and buckets say that the code may drop or rename one, renames
	// that it may rename a type.
	functions, buckets, renames bool
}

func (s *state) newScan() *codeScan {
	return &codeScan{s: s, seen: map[*routineBody]bool{}, names: map[string]bool{}}
}

func (x *codeScan) unread() { x.functions, x.buckets, x.renames = true, true, true }

// name follows a name to the routines of the set that have it.
func (x *codeScan) name(n string) {
	if x.names[n] {
		return
	}
	x.names[n] = true
	if x.s.code.routines[n] {
		x.unread()
	}
	for _, b := range x.s.code.bodies[n] {
		if !x.seen[b] {
			x.seen[b] = true
			x.queue = append(x.queue, b)
		}
	}
}

// changesRows follows a data statement, which runs the triggers and defaults
// of its table without naming them: every trigger function and every routine
// the set names.
func (x *codeScan) changesRows() {
	if x.data {
		return
	}
	x.data = true
	for n, bodies := range x.s.code.bodies {
		if x.s.code.referenced[n] || slices.ContainsFunc(bodies, func(b *routineBody) bool { return b.trigger }) {
			x.name(n)
		}
	}
	for n := range x.s.code.routines {
		x.name(n)
	}
}

// joinedConstant reads the string constant at toks[i] with the ones joined to it.
func joinedConstant(toks []token, i int, src []byte) (string, bool) {
	text, ok := literalValue(toks[i], src)
	for ; ok && i+2 < len(toks) && toks[i+1].kind == tokOp && toks[i+1].value == "||" && toks[i+2].kind == tokString; i += 2 {
		var next string
		next, ok = literalValue(toks[i+2], src)
		text += next
	}
	return text, ok
}

// words judges the tokens of one statement.
func (x *codeScan) words(toks []token, src []byte) {
	for i, t := range toks {
		switch t.kind {
		case tokIdent, tokQuoted:
			x.name(t.value)
			if t.kind == tokIdent && codeDataWords[t.value] {
				x.changesRows()
			}
			harmless := i > 0 && toks[i-1].kind == tokIdent && (toks[i-1].value == "on" || toks[i-1].value == "in")
			x.functions = x.functions || !harmless && functionWord.MatchString(t.value)
			x.renames = x.renames || t.value == "rename"
			if t.kind == tokIdent && t.value == "execute" && !triggerExecute(toks, i) {
				x.executed(toks[i+1:], src)
			}
		case tokString:
			text, ok := joinedConstant(toks, i, src)
			if !ok {
				x.unread()
				return
			}
			x.functions = x.functions || functionWord.MatchString(harmlessWord.ReplaceAllString(text, " "))
			// The text may be a statement the code runs.
			for _, w := range constantWord.FindAllString(text, -1) {
				lower := strings.ToLower(w)
				x.name(w)
				x.name(lower)
				x.renames = x.renames || lower == "rename"
				if codeDataWords[lower] {
					x.changesRows()
				}
			}
		default:
			continue
		}
		x.buckets = x.buckets || namesABucket(toks, i)
	}
}

// executed judges what follows EXECUTE.
func (x *codeScan) executed(toks []token, src []byte) {
	template, fixed, ok := executedSQL(toks, src)
	if !ok || !fixed && !readTemplate(template) {
		x.unread()
		return
	}
	if !fixed && bucketTarget.MatchString(template) || x.s.functions.path != nil && unqualifiedTarget.MatchString(template) {
		x.buckets = true
	}
}

// bodies judges the bodies that were reached.
func (x *codeScan) bodies() {
	for len(x.queue) > 0 && !(x.functions && x.buckets && x.renames) {
		b := x.queue[0]
		x.queue = x.queue[1:]
		if b.unread != "" || b.lang != "plpgsql" && b.lang != "sql" {
			x.unread()
			return
		}
		chunks, src := []statement{{tokens: b.toks}}, b.src
		if b.toks == nil {
			var failure *lexFailure
			src = []byte(b.text)
			if chunks, failure = lexStatements(src); failure != nil {
				x.unread()
				return
			}
		}
		for _, st := range chunks {
			x.words(st.tokens, src)
		}
	}
}

// unreadCode says whether code that is not read (an unbounded inventory) may
// have dropped or renamed functions, or removed buckets, and whether it may
// have renamed types. It cannot when all the bodies the statement may run are
// SQL or PL/pgSQL, no word or string constant of them names such a statement,
// and every EXECUTE runs a text whose statements and called functions are
// written out (readTemplate).
func (s *state) unreadCode(st statement, a analysis) (functions, buckets, renames bool) {
	x := s.newScan()
	if a.opaqueKind == "do" {
		x.queue = append(x.queue, doBody(st.tokens, s.m.source))
	} else {
		x.words(st.tokens, s.m.source)
		if namesBuckets(st.tokens) {
			// bucketStatement has read what the statement itself does.
			x.buckets = false
		}
		if a.opaqueKind != "call" && a.opaqueKind != "function_call" {
			x.changesRows()
		}
	}
	x.bodies()
	return x.functions, x.buckets, x.renames
}

// storedCode is a view or an event trigger that runs functions of the set: a
// later statement runs them without naming them.
type storedCode struct {
	// view is the view's name, "" for an event trigger.
	view  string
	names []string
}

// storedCode applies the views and event triggers created before a statement
// to it, and records the one it creates.
func (s *state) storedCode(st statement, a analysis) {
	if s.set.tool != toolSupabase || len(st.tokens) == 0 {
		return
	}
	names := identWords(st.tokens)
	runs := a.class == classOpaque && o1Kinds[a.opaqueKind] || a.runsFunction != ""
	for _, code := range s.functions.stored {
		if code.view != "" && !runs && !slices.Contains(names, code.view) {
			continue
		}
		x := s.newScan()
		for _, n := range code.names {
			x.name(n)
		}
		x.bodies()
		if x.functions {
			s.uncertainFunctions("a view or an event trigger of the migrations may run code that changes or drops it", func(*setFunction) bool { return true })
		}
		if x.buckets {
			s.uncertainBuckets(func(*setBucket) bool { return true })
		}
	}
	c := &cursor{toks: st.tokens, src: s.m.source}
	if !c.acceptKw("create") {
		return
	}
	c.acceptKw("or", "replace")
	code := storedCode{names: names}
	if !c.acceptKw("event", "trigger") {
		for c.acceptKw("temporary") || c.acceptKw("temp") || c.acceptKw("recursive") || c.acceptKw("materialized") {
		}
		if !c.acceptKw("view") {
			return
		}
		c.acceptKw("if", "not", "exists")
		q, err := c.name()
		if err != nil {
			return
		}
		code.view = q.name
	}
	uses := func(n string) bool {
		return len(s.code.bodies[n]) > 0 || s.code.routines[n] || slices.ContainsFunc(s.functions.stored, func(o storedCode) bool { return o.view == n })
	}
	if slices.ContainsFunc(names, uses) {
		for _, o := range s.functions.stored {
			if o.view != "" && slices.Contains(names, o.view) {
				code.names = append(code.names, o.names...)
			}
		}
		s.functions.stored = append(s.functions.stored, code)
	}
}

// triggerExecute reports the EXECUTE FUNCTION f() of a CREATE TRIGGER.
func triggerExecute(toks []token, i int) bool {
	return i+1 < len(toks) && toks[i+1].kind == tokIdent && (toks[i+1].value == "function" || toks[i+1].value == "procedure") &&
		slices.ContainsFunc(toks[:i], func(t token) bool { return t.kind == tokIdent && t.value == "trigger" })
}

// executedSQL reads the text EXECUTE runs: one string constant (fixed), a
// format('<constant>', ...), or constants joined with quote_ident(...) and
// quote_literal(...), alone or as the result of (SELECT ... FROM ...). The
// result is written as format's template.
func executedSQL(toks []token, src []byte) (template string, fixed, ok bool) {
	c := &cursor{toks: toks, src: src}
	ends := func() bool {
		return c.done() || c.peekKw("into") || c.peekKw("using") || c.peekKw("loop") || c.isPunct(";")
	}
	if c.peekKw("format") {
		c.i++
		end, err := c.group()
		if !c.isPunct("(") || err != nil || c.i+1 >= end || c.toks[c.i+1].kind != tokString {
			return "", false, false
		}
		if after := c.toks[c.i+2]; after.value != "," && after.value != ")" {
			return "", false, false
		}
		text, ok := literalValue(c.toks[c.i+1], src)
		c.i = end
		return text, false, ok && ends()
	}
	inner := c.acceptPunct("(")
	if inner {
		c.acceptKw("select")
	}
	fixed = true
	for {
		switch {
		case c.done():
			return "", false, false
		case c.toks[c.i].kind == tokString:
			text, ok := literalValue(c.toks[c.i], src)
			if !ok {
				return "", false, false
			}
			template += strings.ReplaceAll(text, "%", "%%")
			c.i++
		case c.peekKw("quote_ident") || c.peekKw("quote_literal"):
			fixed = false
			if c.peekKw("quote_ident") {
				template += "%I"
			} else {
				template += "%L"
			}
			c.i++
			end, err := c.group()
			if !c.isPunct("(") || err != nil {
				return "", false, false
			}
			c.i = end
		default:
			return "", false, false
		}
		if c.done() || c.toks[c.i].kind != tokOp || c.toks[c.i].value != "||" {
			break
		}
		c.i++
	}
	if inner {
		return template, fixed, c.isPunct(")") && c.i+1 == len(toks) || c.peekKw("from")
	}
	return template, fixed, ends()
}

var (
	// statementHead is the start of a statement a template writes out: its
	// first word, and the second one where the first does not say what it
	// changes.
	statementHead = regexp.MustCompile(`(?i)^\s*(?:(?:drop|alter|create)\s+[a-z]+(?:\s|$)|(?:select|insert|update|delete|grant|revoke|comment|truncate|refresh|analyze)\s)`)
	// placeholder is one of format's, or a percent sign.
	placeholder = regexp.MustCompile(`%(?:\d+\$)?-?(?:\d+|\*(?:\d+\$)?)?([sIL%])`)
	// namePlace is the text before a place where SQL has the name of an
	// object, relationPlace before the name of a table a column list may
	// follow.
	namePlace     = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_])(?:table|only|on|exists|into|from|update|join|policy|trigger|constraint|index|column|view|sequence|publication|to|type|truncate|analyze|references|function)\s+(?:(?:"?[a-z_][a-z0-9_]*"?|%(?:\d+\$)?[Is])\s*\.\s*)?"?$`)
	relationPlace = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_])(?:table|only|on|exists|into|references)\s+(?:(?:"?[a-z_][a-z0-9_]*"?|%(?:\d+\$)?[Is])\s*\.\s*)?"?$`)
	// bucketTarget is a data statement on a table that may be
	// storage.buckets: its name, or its schema, is a value.
	bucketTarget = regexp.MustCompile(`(?i)(?:delete\s+from|truncate(?:\s+table)?|update|merge\s+into)\s+(?:only\s+)?(?:"?storage"?\s*\.\s*"?%|"?%(?:\d+\$)?I"?\s*\.|"?%(?:\d+\$)?s)`)
	// unqualifiedTarget is one on a table without a schema.
	unqualifiedTarget = regexp.MustCompile(`(?i)(?:delete\s+from|truncate(?:\s+table)?|update|merge\s+into)\s+(?:only\s+)?"?%`)
)

// readTemplate reports a template whose placeholders cannot change what its
// statements do: each statement starts with words of its own, no word is put
// together from a constant and a value, a text (%s) stands only where SQL has
// the name of an object, and no called function is a value.
func readTemplate(text string) bool {
	for _, part := range strings.Split(text, ";") {
		if strings.TrimSpace(part) != "" && !statementHead.MatchString(part) {
			return false
		}
	}
	letter := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b >= 0x80
	}
	for _, m := range placeholder.FindAllStringSubmatchIndex(text, -1) {
		before, after, kind := text[:m[0]], text[m[1]:], text[m[2]]
		if kind == '%' {
			continue
		}
		if before != "" && letter(before[len(before)-1]) || after != "" && letter(after[0]) {
			return false
		}
		glued := strings.HasSuffix(before, "_") || strings.HasPrefix(after, "_") || strings.HasSuffix(before, "'")
		if kind == 's' && !glued && !namePlace.MatchString(before) {
			return false
		}
		if kind != 'L' && strings.HasPrefix(strings.TrimLeft(strings.TrimPrefix(after, `"`), " \t\r\n"), "(") && !relationPlace.MatchString(before) {
			return false
		}
	}
	return true
}
