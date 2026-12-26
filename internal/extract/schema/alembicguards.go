package schema

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the revision's module constants (row AL-K4), the guard
// conditions of AL-C1 and AL-C2 (direct inspector reads and the
// repository's guard helpers, decided under AL-A1) and try statements
// (AL-C3). T101 unit ALC, ADR 0111 Revision 2.

// --- module constants (AL-K4) -----------------------------------------------

// assignedNames collects every name an upgrade() body assigns anywhere: in
// Python such a name is local to the whole function, so a module constant
// of that name is never what the body reads.
func assignedNames(list []facts.PythonAlembicStmt, out map[string]bool) {
	for _, st := range list {
		if st.Target != "" {
			out[st.Target] = true
			// A tuple target binds each of its names.
			if names, ok := loopTarget(st.Target); ok {
				for _, n := range names {
					out[n] = true
				}
			}
		}
		for _, n := range st.Binds {
			out[n] = true
		}
		assignedNames(st.Body, out)
		assignedNames(st.Else, out)
	}
}

// boundNames lists every name a statement list binds, nested blocks
// included.
func boundNames(list []facts.PythonAlembicStmt) []string {
	names := map[string]bool{}
	assignedNames(list, names)
	return slices.Sorted(maps.Keys(names))
}

// moduleName returns the module's binding of a name the function reads from
// it: one unconditional binding other than an import, not bound by the
// function, while nothing that ran may have rebound it (AL-K4).
func (r *alembicRun) moduleName(name string) (facts.PythonBinding, bool) {
	none := facts.PythonBinding{}
	if r.globalsOpen || strings.Contains(name, ".") || r.bindsLocal(name) {
		return none, false
	}
	if _, star := r.names["*"]; star {
		return none, false
	}
	if p := r.python[r.rev.file]; p != nil {
		if sc := r.upgradeScope(); sc > 0 {
			if _, local := p.Scopes[sc].Bindings[name]; local {
				return none, false
			}
		}
	}
	b, ok := r.names[name]
	return b, ok && b.Import == nil && b.Stable && !b.Guarded && b.Count == 1
}

// bindsLocal reports a name the function being read binds.
func (r *alembicRun) bindsLocal(name string) bool {
	_, bound := r.bound[name]
	return bound || r.shadowed[name] || r.local[name].kind != ""
}

// end forgets the values of names a statement binds: from here on they are
// not literals the pass knows, and not the module's.
func (r *alembicRun) end(names []string) {
	for _, n := range names {
		delete(r.bound, n)
		delete(r.local, n)
		delete(r.batches, n)
		r.shadowed[n] = true
	}
}

// openGlobals records that code the pass does not read ran: for the rest of
// the revision a module constant or function may be rebound, and a list or
// dict it may hold changed.
func (r *alembicRun) openGlobals() {
	r.globalsOpen = true
	for n, v := range r.bound {
		if !immutable(v) {
			delete(r.bound, n)
		}
	}
}

func immutable(e facts.PythonModelExpr) bool {
	return e.Kind == "literal" || e.Kind == "tuple" && !slices.ContainsFunc(e.Args, func(a facts.PythonModelExpr) bool { return !immutable(a) })
}

// writtenRoots are the names whose elements or attributes a statement
// writes.
func writtenRoots(st facts.PythonAlembicStmt) []string {
	var out []string
	for _, w := range st.Writes {
		if i := strings.IndexAny(w, ".[("); i > 0 {
			out = append(out, strings.TrimSpace(w[:i]))
		}
	}
	return out
}

// unreadWrite reports a write to an attribute or an element other than an
// element of a list, dict or set the function itself made: it may change
// anything, module names included (globals()["X"] = ...).
func (r *alembicRun) unreadWrite(st facts.PythonAlembicStmt) string {
	for _, w := range st.Writes {
		root, key, sub := strings.Cut(w, "[")
		if !sub || strings.Contains(key, "].") || strings.Contains(key, "(") || !r.ownContainer(root) {
			return "a write to " + w
		}
	}
	return ""
}

// ownContainer reports a function-local name that every binding of the
// function gives a new list, dict or set.
func (r *alembicRun) ownContainer(name string) bool {
	if !identifierText.MatchString(name) || slices.Contains(r.params, name) {
		return false
	}
	found := false
	var walk func(list []facts.PythonAlembicStmt) bool
	walk = func(list []facts.PythonAlembicStmt) bool {
		for _, st := range list {
			if slices.Contains(st.Binds, name) {
				return false
			}
			if st.Kind == "assign" && st.Target == name {
				found = true
				fresh := st.Value != nil && (st.Value.Kind == "list" || st.Value.Kind == "dict" || st.Value.Kind == "other" && (strings.HasPrefix(st.Test, "[") || strings.HasPrefix(st.Test, "{")))
				if st.Call != nil && st.Call.Object == nil {
					switch st.Call.Name {
					case "dict", "list", "set":
						fresh = !r.bindsName(st.Call.Name)
					}
				}
				if !fresh {
					return false
				}
			}
			if !walk(st.Body) || !walk(st.Else) {
				return false
			}
		}
		return true
	}
	return walk(r.body) && found
}

// constant returns the value of a module-level name the revision binds
// once, unconditionally and outside a try body, to a str literal, when the
// upgrade() body does not assign the name (row AL-K4).
func (r *alembicRun) constant(name string) (string, bool) {
	b, ok := r.moduleName(name)
	if !ok {
		return "", false
	}
	if b.Value.Kind == "literal" {
		return b.Value.Name, true
	}
	// A module constant bound to an f-string of constants (Revision 4).
	return r.fstringConstant(name)
}

// substitute replaces the module constants an operation's arguments name
// with their literal values (AL-K4), at every depth of the reduced call.
func (r *alembicRun) substitute(e facts.PythonModelExpr) facts.PythonModelExpr {
	if e.Kind == "fstring" {
		// An f-string whose replacement fields are all literals, module
		// constants or bound names reads as its text (Revision 4).
		if v, ok := r.fstringValue(e); ok {
			r.set.rows["AL-K4"]++
			return facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: v}
		}
		return e
	}
	if e.Kind == "name" {
		if v, ok := r.boundValue(e.Name); ok {
			return v
		}
		if v, ok := r.constant(e.Name); ok {
			r.set.rows["AL-K4"]++
			return facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: v}
		}
		return e
	}
	if len(e.Args) == 0 && len(e.Keywords) == 0 {
		return e
	}
	out := e
	if len(e.Args) > 0 {
		out.Args = make([]facts.PythonModelExpr, len(e.Args))
		for i, a := range e.Args {
			out.Args[i] = r.substitute(a)
		}
	}
	if len(e.Keywords) > 0 {
		out.Keywords = make([]facts.PythonModelKeyword, len(e.Keywords))
		for i, k := range e.Keywords {
			out.Keywords[i] = facts.PythonModelKeyword{Name: k.Name, Value: r.substitute(k.Value)}
		}
	}
	return out
}

// --- conditions (AL-C1, AL-C2) -----------------------------------------------

// alembicDecision is what the pass knows of a condition: its value when
// decided, and the assumptions the decision rests on.
type alembicDecision struct {
	value, decided bool
	assumes        []string
}

func undecided() alembicDecision { return alembicDecision{} }

// splitGuard splits text at the top-level occurrences of sep (outside
// brackets and string literals).
func splitGuard(text, sep string) []string {
	var parts []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case depth == 0 && strings.HasPrefix(text[i:], sep):
			parts = append(parts, text[start:i])
			i += len(sep) - 1
			start = i + 1
		}
	}
	return append(parts, text[start:])
}

// balancedInside reports that the opening parenthesis of text closes at its
// last character.
func balancedInside(text string) bool {
	depth := 0
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 && i != len(text)-1 {
				return false
			}
		}
	}
	return depth == 0
}

// decide evaluates a guard condition: `or`, `and` and `not` over atoms the
// pass decides (Python's precedence: or, then and, then not).
func (r *alembicRun) decide(text string) alembicDecision {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "(") && balancedInside(text) {
		return r.decide(text[1 : len(text)-1])
	}
	for _, op := range []string{" or ", " and "} {
		parts := splitGuard(text, op)
		if len(parts) == 1 {
			continue
		}
		out := alembicDecision{value: op == " and ", decided: true}
		for _, p := range parts {
			d := r.decide(p)
			if !d.decided {
				return undecided()
			}
			out.assumes = append(out.assumes, d.assumes...)
			if op == " or " {
				out.value = out.value || d.value
			} else {
				out.value = out.value && d.value
			}
		}
		return out
	}
	if rest, ok := strings.CutPrefix(text, "not "); ok {
		d := r.decide(rest)
		d.value = !d.value
		return d
	}
	return r.atom(text)
}

var (
	guardMember   = regexp.MustCompile(`^(['"])([A-Za-z0-9_]+)['"] (not in|in) ([A-Za-z_][A-Za-z0-9_]*)$`)
	guardHasTable = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\.has_table\((['"])([A-Za-z0-9_]+)['"]\)$`)
	guardCall     = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.]*)\((.*)\)$`)
)

// atom decides one condition the contract lists: membership in an
// inspector's table names and has_table (AL-C1, AL-A1), the online mode
// (AL-V6), a guard helper (AL-C2, AL-A1).
func (r *alembicRun) atom(text string) alembicDecision {
	if d, ok := r.reflectAtom(text); ok {
		return d
	}
	if m := guardMember.FindStringSubmatch(text); m != nil {
		l := r.local[m[4]]
		r.touch(m[2])
		if r.contested(m[2]) {
			return undecided()
		}
		if l.kind == "tables" && l.certain && !l.uncertain[m[2]] {
			in := l.tables[m[2]]
			return alembicDecision{value: in == (m[3] == "in"), decided: true, assumes: []string{"AL-A1"}}
		}
		return undecided()
	}
	if m := guardHasTable.FindStringSubmatch(text); m != nil {
		l := r.local[m[1]]
		r.touch(m[3])
		if r.contested(m[3]) {
			return undecided()
		}
		if l.kind == "inspector" && l.certain && !l.uncertain[m[3]] && !r.uncertain[m[3]] && len(r.setReasons) == 0 && l.tables[m[3]] == r.heldNow(m[3]) && !r.views[m[3]] {
			return alembicDecision{value: l.tables[m[3]], decided: true, assumes: []string{"AL-A1"}}
		}
		return undecided()
	}
	norm := strings.ReplaceAll(text, " ", "")
	if head, ok := strings.CutSuffix(norm, ".get_context().as_sql"); ok && r.resolve(head) == "alembic.op" {
		return alembicDecision{value: false, decided: true, assumes: []string{"AL-V6"}}
	}
	if m := guardCall.FindStringSubmatch(text); m != nil {
		return r.helperGuard(m[1], m[2])
	}
	return undecided()
}

// --- guard helpers (AL-C2) ---------------------------------------------------

// alembicHelperForm is a guard helper read as the inspector call it wraps:
// whether a table exists (get_table_names membership or has_table) or a
// column of a table exists (get_columns names), with the parameter
// positions of the table, the column and the connection.
type alembicHelperForm struct {
	kind                string // table, column
	table, column, conn int
}

var (
	helperInspect   = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.]*)\(([A-Za-z_][A-Za-z0-9_]*)\)$`)
	helperTableIn   = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) in (.+)\.get_table_names\(\)$`)
	helperHasTable  = regexp.MustCompile(`^(.+)\.has_table\(([A-Za-z_][A-Za-z0-9_]*)\)$`)
	helperColumnsIn = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) in [\[{] ?([A-Za-z_][A-Za-z0-9_]*)\[(['"])name['"]\] for ([A-Za-z_][A-Za-z0-9_]*) in (.+)\.get_columns\(([A-Za-z_][A-Za-z0-9_]*)\) ?[\]}]$`)
)

// helperForm reads a gate AH helper as one of the closed forms of row AL-C2:
//
//	[v = sa.inspect(conn)] return name in v.get_table_names()
//	[v = sa.inspect(conn)] return v.has_table(name)
//	[v = sa.inspect(conn)] return col in [c["name"] for c in v.get_columns(table)]
//
// with v optionally written inline as sa.inspect(conn); names resolve
// through the helper module's own imports. Anything else is no form.
func (r *alembicRun) helperForm(file string, h facts.PythonAlembicHelper) (alembicHelperForm, bool) {
	param := map[string]int{}
	for i, p := range h.Params {
		if p == "?" {
			return alembicHelperForm{}, false
		}
		if _, dup := param[p]; dup {
			return alembicHelperForm{}, false
		}
		param[p] = i
	}
	var module map[string]facts.PythonBinding
	if p := r.python[file]; p != nil && len(p.Scopes) > 0 {
		module = p.Scopes[0].Bindings
	}
	isInspect := func(callee string) bool { return sqlaName(resolveIn(module, callee), "inspect") }
	conn := -1
	inspector := ""
	body := h.Body
	if len(body) == 2 {
		st := body[0]
		if st.Kind != "assign" || st.Call == nil || len(st.Call.Args) != 1 || len(st.Call.Keywords) != 0 || !isInspect(st.Call.Name) || st.Call.Args[0].Kind != "name" {
			return alembicHelperForm{}, false
		}
		i, ok := param[st.Call.Args[0].Name]
		if !ok || hasParam(param, st.Target) {
			return alembicHelperForm{}, false
		}
		conn, inspector = i, st.Target
		body = body[1:]
	}
	if len(body) != 1 || body[0].Kind != "return" {
		return alembicHelperForm{}, false
	}
	// object reads the inspector expression of a return: the bound name, or
	// sa.inspect(<param>) inline.
	object := func(text string) bool {
		if inspector != "" {
			return text == inspector
		}
		m := helperInspect.FindStringSubmatch(text)
		if m == nil || !isInspect(m[1]) {
			return false
		}
		i, ok := param[m[2]]
		if !ok {
			return false
		}
		conn = i
		return true
	}
	ret := body[0].Test
	if m := helperTableIn.FindStringSubmatch(ret); m != nil && object(m[2]) {
		if t, ok := param[m[1]]; ok && t != conn {
			return alembicHelperForm{kind: "table", table: t, column: -1, conn: conn}, true
		}
	}
	if m := helperHasTable.FindStringSubmatch(ret); m != nil && object(m[1]) {
		if t, ok := param[m[2]]; ok && t != conn {
			return alembicHelperForm{kind: "table", table: t, column: -1, conn: conn}, true
		}
	}
	if m := helperColumnsIn.FindStringSubmatch(ret); m != nil && m[2] == m[4] && object(m[5]) {
		c, ok1 := param[m[1]]
		t, ok2 := param[m[6]]
		if ok1 && ok2 && c != t && c != conn && t != conn {
			return alembicHelperForm{kind: "column", table: t, column: c, conn: conn}, true
		}
	}
	return alembicHelperForm{}, false
}

func hasParam(param map[string]int, name string) bool {
	_, ok := param[name]
	return ok
}

// resolveWith is resolve over another module's bindings.
func resolveIn(names map[string]facts.PythonBinding, dotted string) string {
	r := alembicRun{names: names}
	return r.resolve(dotted)
}

// helper finds the gate AH helper a revision's callee names: a function its
// own module defines once, or one a stable import names, resolved by the
// structural import rules; the file is where the helper is defined.
func (r *alembicRun) helper(callee string) (facts.PythonAlembicHelper, string, bool) {
	file, name := "", ""
	first, _, _ := strings.Cut(callee, ".")
	if r.globalsOpen || r.shadowed[first] && !r.sameImport(first, r.names[first]) {
		return facts.PythonAlembicHelper{}, "", false
	}
	if r.modules != nil {
		b := r.modules.Callable(r.rev.file, r.upgradeScope(), callee)
		if b.External || b.File == "" || b.Scope != 0 || b.ViaAssignment || b.Syntax.Count != 1 || !b.Syntax.Stable || b.Syntax.Guarded {
			return facts.PythonAlembicHelper{}, "", false
		}
		file, name = b.File, b.Name
	} else if !strings.Contains(callee, ".") {
		b, ok := r.names[callee]
		if !ok || b.Import != nil || b.Count != 1 || !b.Stable || b.Guarded {
			return facts.PythonAlembicHelper{}, "", false
		}
		file, name = r.rev.file, callee
	} else {
		return facts.PythonAlembicHelper{}, "", false
	}
	p := r.python[file]
	if p == nil || p.Alembic == nil {
		return facts.PythonAlembicHelper{}, "", false
	}
	var found []facts.PythonAlembicHelper
	for _, h := range p.Alembic.Helpers {
		if h.Name == name {
			found = append(found, h)
		}
	}
	if len(found) != 1 {
		return facts.PythonAlembicHelper{}, "", false
	}
	return found[0], file, true
}

// upgradeScope is the lexical scope of the revision's module-level
// upgrade() (an import inside the body binds there), or the module scope.
func (r *alembicRun) upgradeScope() int {
	p := r.python[r.rev.file]
	if p == nil {
		return 0
	}
	fn := r.fnName
	if fn == "" {
		fn = "upgrade"
	}
	found := 0
	for i, s := range p.Scopes {
		if i > 0 && s.Parent == 0 && s.Name == fn && !s.Class {
			if found != 0 {
				return 0
			}
			found = i
		}
	}
	return found
}

// importStmt reports an import statement: it binds names and changes no
// schema (AL-K2).
func importStmt(st facts.PythonAlembicStmt) bool {
	return st.Kind == "other" && (st.Detail == "import_statement" || st.Detail == "import_from_statement")
}

// callArgs splits a call's argument text into positional values and
// keyword values; ok is false for a starred argument or text the split
// cannot read.
func callArgs(text string) (pos []string, kw map[string]string, ok bool) {
	kw = map[string]string{}
	if strings.TrimSpace(text) == "" {
		return nil, kw, true
	}
	for _, part := range splitGuard(text, ",") {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "*") {
			return nil, nil, false
		}
		if i := strings.Index(part, "="); i > 0 && identifierText.MatchString(strings.TrimSpace(part[:i])) && !strings.HasPrefix(part[i:], "==") {
			kw[strings.TrimSpace(part[:i])] = strings.TrimSpace(part[i+1:])
			continue
		}
		if len(kw) > 0 {
			return nil, nil, false
		}
		pos = append(pos, part)
	}
	return pos, kw, true
}

var (
	plainString    = regexp.MustCompile(`^(['"])([A-Za-z0-9_]+)['"]$`)
	identifierText = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// stringValue reads a guard argument: a plain str literal or a module
// constant (AL-K4).
func (r *alembicRun) stringValue(text string) (string, bool) {
	if m := plainString.FindStringSubmatch(text); m != nil {
		return m[2], true
	}
	if identifierText.MatchString(text) {
		if v, ok := r.boundValue(text); ok {
			return litStr(v)
		}
		return r.constant(text)
	}
	return "", false
}

// bindText reports a guard argument that is the migration's connection:
// op.get_bind() or a local bound to it.
func (r *alembicRun) bindText(text string) bool {
	if r.local[text].kind == "bind" {
		return true
	}
	head, ok := strings.CutSuffix(strings.ReplaceAll(text, " ", ""), ".get_bind()")
	return ok && r.resolve(head) == "alembic.op"
}

// helperGuard decides a call of a guard helper (AL-C2) from the state now:
// the helper builds a fresh inspector on each call, so it reads the
// database as the earlier operations left it (AL-A1).
func (r *alembicRun) helperGuard(callee, argText string) alembicDecision {
	h, file, ok := r.helper(callee)
	if !ok {
		return undecided()
	}
	form, ok := r.helperForm(file, h)
	if !ok {
		return undecided()
	}
	pos, kw, ok := callArgs(argText)
	if !ok || len(pos)+len(kw) != len(h.Params) {
		return undecided()
	}
	values := make([]string, len(h.Params))
	for i, v := range pos {
		values[i] = v
	}
	for name, v := range kw {
		i := -1
		for j, p := range h.Params {
			if p == name {
				i = j
			}
		}
		if i < 0 || values[i] != "" {
			return undecided()
		}
		values[i] = v
	}
	if !r.bindText(values[form.conn]) {
		return undecided()
	}
	name, ok := r.stringValue(values[form.table])
	if !ok || len(r.setReasons) > 0 || r.uncertain[name] || r.views[name] {
		return undecided()
	}
	r.touch(name)
	if r.contested(name) {
		return undecided()
	}
	t := r.table(name, nil)
	r.set.rows["AL-C2"]++
	if form.kind == "table" {
		return alembicDecision{value: t != nil, decided: true, assumes: []string{"AL-A1"}}
	}
	col, ok := r.stringValue(values[form.column])
	if !ok || t == nil || !r.columnsKnown(t) {
		return undecided()
	}
	return alembicDecision{value: t.column(col) != nil, decided: true, assumes: []string{"AL-A1"}}
}

// --- try statements (AL-C3) --------------------------------------------------

// neutral reports a handler statement that changes no schema: pass, a
// docstring, print, a logging call, a call of a module-level logger or of
// the module's imported logger.
func (r *alembicRun) neutral(st facts.PythonAlembicStmt) bool {
	switch st.Kind {
	case "pass", "docstring":
		return true
	case "call":
		if st.Call == nil {
			return false
		}
		c := *st.Call
		if c.Name == "print" {
			_, rebound := r.names["print"]
			return !rebound
		}
		if strings.HasPrefix(r.resolve(c.Name), "logging.") {
			return true
		}
		// A module-level logging.getLogger(...) logger, or the module's
		// import of a name logger (Revision 4).
		return r.moduleLoggerCall(c)
	}
	return false
}

var logMethods = map[string]bool{"debug": true, "info": true, "warning": true, "warn": true, "error": true, "exception": true, "critical": true, "log": true}

// loggerCall reports a module binding whose value is logging.getLogger(...).
func loggerCall(r *alembicRun, v facts.RouteExpr) bool {
	return v.Object != nil && r.resolve(routeDotted(*v.Object)) == "logging.getLogger"
}

// routeDotted spells an identifier or attribute chain ("" otherwise).
func routeDotted(e facts.RouteExpr) string {
	switch e.Kind {
	case "identifier":
		return e.Name
	case "attribute":
		if e.Object == nil {
			return ""
		}
		if base := routeDotted(*e.Object); base != "" {
			return base + "." + e.Name
		}
	}
	return ""
}

// tryStmt applies AL-C3. Under AL-V2 the upgrade completed, so an error
// that reaches Alembic did not happen: a try whose handlers re-raise (or
// that has none, only finally) ran its body to the end, then its finally
// block; the body and the finally block are read as plain statements. A try
// whose handlers only log or pass may have swallowed an error part-way:
// its body, else and finally blocks are read as inferred records under
// AL-A2 (approved by the developer 2026-12-20).
func (r *alembicRun) tryStmt(st facts.PythonAlembicStmt, batch string) {
	var finally, elseBody []facts.PythonAlembicStmt
	excepts := 0
	reraise, swallow := true, true
	for _, c := range st.Clauses {
		switch c.Kind {
		case "finally":
			finally = append(finally, c.Body...)
		case "else":
			elseBody = append(elseBody, c.Body...)
		case "except":
			excepts++
			body := c.Body
			last := len(body) - 1
			raises := last >= 0 && body[last].Kind == "other" && body[last].Detail == "raise_statement"
			for i, h := range body {
				if i == last && raises {
					continue
				}
				if !r.neutral(h) {
					reraise, swallow = false, false
				}
			}
			if !raises {
				reraise = false
			}
			if raises {
				swallow = false
			}
		}
	}
	if len(st.Clauses) == 0 && len(st.Else) > 0 {
		r.refuse(st, batch, "a try statement the payload does not split into clauses")
		return
	}
	read := func() {
		r.stmts(st.Body, batch)
		r.stmts(elseBody, batch)
		// The finally block runs also after a return in the body.
		stopped := r.stopped
		r.stopped = false
		r.stmts(finally, batch)
		r.stopped = r.stopped || stopped
	}
	switch {
	case excepts == 0 || reraise:
		r.row = "AL-C3"
		r.set.rows["AL-C3"]++
		read()
		r.end(st.Binds)
	case swallow:
		r.row = "AL-C3"
		r.set.rows["AL-C3"]++
		r.tryAt = append(r.tryAt, fmt.Sprintf("%s:%d", r.m.file, st.Line))
		r.inferring("AL-A2", read)
		r.end(boundNames([]facts.PythonAlembicStmt{st}))
	default:
		r.refuse(st, batch, "a try statement whose except clauses may swallow an error part-way")
	}
}

// exits reports a return statement anywhere in a block: a block that may
// end upgrade() early. A raise is not one: under AL-V2 no error ended the
// upgrade, so a raise in a block was not reached.
func exits(list []facts.PythonAlembicStmt) bool {
	for _, st := range list {
		if st.Kind == "return" || exits(st.Body) || exits(st.Else) {
			return true
		}
	}
	return false
}

// --- a base schema outside the set (AL-K5) -----------------------------------

// baseOutside applies AL-K5: in a root revision, before the set holds any
// table, an operation other than create_table names a table no revision
// created. Such a set starts from tables made outside its revisions (an
// application's create_all, then stamp): AL-V2 does not hold, so this is
// no provable failure, and no table of the set is a fact.
func (r *alembicRun) baseOutside(names []string) bool {
	if len(r.rev.parents) > 0 || len(r.tables) > 0 || len(r.setReasons) > 0 || len(names) == 0 || r.outside {
		return false
	}
	var absent []string
	for _, n := range names {
		if !r.uncertain[n] && !r.views[n] {
			absent = append(absent, n)
		}
	}
	if len(absent) == 0 {
		return false
	}
	r.outside = true
	was := r.row
	r.row = "AL-K5"
	r.set.rows["AL-K5"]++
	models := ""
	if r.targetMetadata != "" {
		models = "; env.py passes target_metadata=" + r.targetMetadata + " to context.configure: those models, which the SQLAlchemy model front end reads, are the base"
	}
	r.setPartial("the set starts from tables its revisions do not create (" + strings.Join(absent, ", ") + "): its base schema comes from outside the revisions (an application's create_all, then stamp), so AL-V2 does not hold" + models)
	r.row = was
	return true
}

// alteredNames collects the literal table names the operations of a block
// name other than create_table: the tables the block expects to exist.
func (r *alembicRun) alteredNames(list []facts.PythonAlembicStmt, batch string) []string {
	var out []string
	aliases := map[string]string{}
	if b, ok := r.batches[batch]; ok {
		aliases[batch] = b.table
	}
	var walk func(list []facts.PythonAlembicStmt, batch string)
	walk = func(list []facts.PythonAlembicStmt, batch string) {
		for _, st := range list {
			inner := batch
			if st.Call != nil {
				c := r.substitute(*st.Call)
				full := r.resolve(c.Name)
				first, method, _ := strings.Cut(c.Name, ".")
				switch {
				case full == "alembic.op.batch_alter_table":
					if n, _, ok := r.tableArg(c, 0, "table_name"); ok && st.Kind == "with" {
						inner = st.Target
						aliases[inner] = n
						out = append(out, n)
					}
				case full == "alembic.op.create_table":
				case strings.HasPrefix(full, "alembic.op."):
					if n, ok := r.opTable(strings.TrimPrefix(full, "alembic.op."), c); ok && n != "" {
						out = append(out, n)
					}
				case batch != "" && first == batch && method != "":
					out = append(out, aliases[batch])
				}
			}
			walk(st.Body, inner)
			walk(st.Else, inner)
		}
	}
	walk(list, batch)
	return out
}
