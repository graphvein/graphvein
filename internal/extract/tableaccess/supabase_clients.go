package tableaccess

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/supabase"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file follows a Supabase client that is handed on before it is used
// (rows SB-K4 to SB-K8 of docs/extract/supabase.md): as a parameter, in a
// class field, inside an object, or out of a hook. The client is always
// followed to a call of a factory of the Supabase packages; the name or type
// of a variable proves nothing. What a row does not accept leaves the client
// unproven, with the place that decided it.

// maxClientFunctions bounds the functions between a call and the client it
// uses, as maxHandedDepth of the clients extractor does for paths (ADR 0128).
const maxClientFunctions = 4

// clientWalk is how far one proof has come.
type clientWalk struct {
	// depth counts the variables followed since the last function.
	depth int
	// levels counts the functions whose result is followed, steps the calls
	// followed from a parameter to its callers, or into an object a function
	// returns.
	levels, steps int
	// active are the parameters being followed, which ends a recursion.
	active map[string]bool
}

func (w clientWalk) next() clientWalk { w.depth++; return w }

func (w clientWalk) step() clientWalk { w.depth = 0; w.steps++; return w }

// clientOrigin is the factory call that creates a client. address names where
// its address comes from ("" when that is not read); varies marks a call whose
// address is a parameter's value, so that one call may create clients of
// different projects. The key is not read: it decides what the caller may do,
// not which function, table or bucket a call names.
type clientOrigin struct {
	file         string
	offset, line int
	address      string
	varies       bool
}

func (o clientOrigin) place() string { return fmt.Sprintf("%s:%d", o.file, o.line) }

// client proves the receiver of a call. A client that was handed on counts
// only in the Supabase project it was created for.
func (d supabaseFile) client(scope int, recv facts.RouteExpr) supabaseClient {
	c := d.l.supabaseClient(d.file, scope, recv, clientWalk{active: map[string]bool{}})
	if !c.proven || !c.given {
		return c
	}
	if c.recursive {
		return supabaseClient{detail: "the client only comes from the function itself"}
	}
	for _, o := range c.origins {
		if dir := d.l.otherProject(o.file, d.file); dir != "" {
			d.l.in.tag("SB-K4/other project")
			return supabaseClient{detail: "the client is created in " + o.place() + " for another Supabase project (" + dir + ")"}
		}
	}
	return c
}

// otherProject is the directory of the Supabase project a client created in
// file from belongs to, when the file that uses it has another one.
func (l *supabaseLinker) otherProject(from, used string) string {
	if from == used {
		return ""
	}
	a, _ := supabase.ProjectOf(l.in.Supabase, from, l.in.Sources)
	b, _ := supabase.ProjectOf(l.in.Supabase, used, l.in.Sources)
	if a != nil && b != nil && a != b {
		return a.Dir
	}
	return ""
}

// sameClient joins the clients that may arrive at one place: they must have
// one schema, and clients of several creations must read their address from
// the same setting. Clients with different keys belong to one project.
func sameClient(list []supabaseClient) supabaseClient {
	var out supabaseClient
	first := true
	partial := false
	many := 0
	for _, c := range list {
		partial = partial || c.partial || c.recursive
		if c.recursive {
			continue
		}
		many++
		if first {
			out, first = c, false
			out.origins = slices.Clone(c.origins)
			continue
		}
		if c.schema != out.schema {
			return supabaseClient{detail: "it receives clients of different schemas (" + out.schema + ", " + c.schema + ")"}
		}
		out.outside = out.outside || c.outside
		for _, o := range c.origins {
			if !slices.ContainsFunc(out.origins, func(p clientOrigin) bool { return p.file == o.file && p.offset == o.offset }) {
				out.origins = append(out.origins, o)
			}
		}
	}
	if first {
		return supabaseClient{proven: true, given: true, recursive: true}
	}
	out.given, out.partial = true, partial
	if many == 1 {
		return out
	}
	a := out.origins[0]
	for _, o := range out.origins {
		if o.varies || len(out.origins) > 1 && o.address == "" {
			return supabaseClient{detail: "it receives several clients, and the address of the one created in " + o.place() + " could not be read"}
		}
		if o.address != a.address {
			return supabaseClient{detail: "it receives clients with different addresses (" + a.place() + ", " + o.place() + ")"}
		}
	}
	return out
}

// origin reads where a factory call takes its address from.
func (l *supabaseLinker) origin(file string, scope int, module string, e facts.RouteExpr) clientOrigin {
	o := clientOrigin{file: file, offset: e.Offset, line: 1 + strings.Count(string(l.in.Sources[file][:min(e.Offset, len(l.in.Sources[file]))]), "\n")}
	if module == "@supabase/auth-helpers-nextjs" {
		// The helpers read this variable unless an option gives the address.
		for _, a := range e.Args {
			for k := range a.Properties() {
				if k == "supabaseUrl" {
					return o
				}
			}
			if a.Kind != "object" || a.Spread() || a.Invalid() {
				return o
			}
		}
		pkg, _ := npmPackage(file, l.in.Sources)
		o.address = "env:" + pkg + ":NEXT_PUBLIC_SUPABASE_URL"
		return o
	}
	if len(e.Args) < 2 {
		return o
	}
	o.address, o.varies = l.setting(file, scope, e.Args[0], 0)
	return o
}

// environmentRead reads `process.env.NAME`, `import.meta.env.NAME` and
// `Deno.env.get('NAME')`, with or without a type assertion.
var environmentRead = regexp.MustCompile(`^\(?(?:process\.env|import\.meta\.env)(?:\.(\w+)|\[['"](\w+)['"]\])\)?!?(?: as string)?$|^Deno\.env\.get\(['"](\w+)['"]\)!?$`)

// setting names what an address is read from: a text, an environment
// variable of the package, or a constant holding one. It is "" for anything
// else; varies reports a parameter's value.
func (l *supabaseLinker) setting(file string, scope int, e facts.RouteExpr, depth int) (name string, varies bool) {
	if depth > 4 {
		return "", false
	}
	if e.Kind == "literal" {
		return "text:" + e.Name, false
	}
	if m := environmentRead.FindStringSubmatch(e.Text); m != nil {
		pkg, _ := npmPackage(file, l.in.Sources)
		return "env:" + pkg + ":" + m[1] + m[2] + m[3], false
	}
	if e.Kind != "identifier" && e.Kind != "non_null_expression" {
		return "", l.readsParameter(file, scope, e)
	}
	id := strings.TrimSuffix(strings.TrimSpace(e.Text), "!")
	b, at, ok := l.binding(file, scope, id)
	switch {
	case !ok:
		return "", l.readsParameter(file, scope, e)
	case b.Value.Kind == "parameter":
		return "", true
	case b.Module != "":
		if l.in.Modules == nil {
			return "", false
		}
		x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.External || x.File == "" || x.Namespace || x.Ambiguous || l.in.TypeScript[x.File].Routes == nil {
			return "", false
		}
		v, ok := l.in.TypeScript[x.File].Routes.Scopes[0].Bindings[x.Name]
		if !ok || v.Module != "" || !v.ModuleConst || v.Mutable {
			return "", false
		}
		return l.setting(x.File, 0, v.Value, depth+1)
	case b.Mutable || b.Value.Kind == "" || at == 0 && !b.ModuleConst:
		return "", at > 0
	}
	return l.setting(file, at, b.Value, depth+1)
}

// readsParameter reports an expression that names something of a function:
// its value may differ from call to call.
func (l *supabaseLinker) readsParameter(file string, scope int, e facts.RouteExpr) bool {
	for _, name := range identifierWords.FindAllString(e.Text, -1) {
		if _, at, ok := l.binding(file, scope, name); ok && at > 0 {
			return true
		}
	}
	return false
}

var identifierWords = regexp.MustCompile(`[\pL_$][\pL\pN_$]*`)

// valueAt proves the client an expression holds under a path of members;
// with an empty path, the expression itself. absent marks an object without
// the member.
func (l *supabaseLinker) valueAt(file string, scope int, e facts.RouteExpr, members []string, w clientWalk) supabaseClient {
	if len(members) == 0 {
		return l.supabaseClient(file, scope, e, w)
	}
	unread := supabaseClient{unread: true, detail: "the object that holds `" + strings.Join(members, ".") + "` could not be read"}
	if w.depth > 8 {
		return unread
	}
	switch e.Kind {
	case "member_expression":
		if e.Object == nil {
			return unread
		}
		if e.Object.Kind == "this" {
			return l.fieldClient(file, e, members, w)
		}
		return l.valueAt(file, scope, *e.Object, append([]string{e.Name}, members...), w.next())
	case "object":
		if e.Spread() || e.Invalid() {
			return unread
		}
		v, ok := e.Properties()[members[0]]
		if !ok {
			return supabaseClient{absent: true, detail: "the object has no `" + members[0] + "`"}
		}
		if v.Offset == 0 {
			// A shorthand property has no place of its own.
			v.Offset = e.Offset
		}
		return l.valueAt(file, scope, v, members[1:], w.next())
	case "as_expression", "satisfies_expression", "non_null_expression":
		if v, ok := l.unasserted(file, e); ok {
			return l.valueAt(file, scope, v, members, w.next())
		}
	case "null", "undefined":
		return supabaseClient{absent: true, detail: "the object is " + e.Kind}
	case "await_expression":
		if e.Object != nil && e.Object.Kind == "call_expression" {
			return l.returnedObject(file, scope, *e.Object, members, w, true)
		}
	case "call_expression":
		return l.returnedObject(file, scope, e, members, w, false)
	case "identifier":
		b, at, ok := l.binding(file, scope, e.Name)
		if e.Name == "undefined" && !ok {
			return supabaseClient{absent: true, detail: "the object is undefined"}
		}
		if !ok || at == 0 || b.Module != "" || b.Mutable {
			return unread
		}
		if where := l.memberWritten(members); where != "" {
			if b.Value.Kind == "parameter" {
				l.in.tag("SB-K6/given another value")
			} else {
				l.in.tag("SB-K8/written member")
			}
			return supabaseClient{detail: "`" + members[len(members)-1] + "` of an object is given a value in " + where}
		}
		switch b.Value.Kind {
		case "parameter":
			return l.parameterClient(file, at, e.Name, members, w)
		case "":
			return l.destructured(file, at, e, members, w)
		case "function", "ambiguous":
			return unread
		}
		return l.valueAt(file, at, b.Value, members, w.next())
	}
	return unread
}

// unasserted is the expression a type assertion is written around.
func (l *supabaseLinker) unasserted(file string, e facts.RouteExpr) (facts.RouteExpr, bool) {
	t := l.tree(file)
	if t == nil {
		return e, false
	}
	n := t.at(e.Offset, e.Kind)
	if n == nil {
		return e, false
	}
	v := typescript.RouteSyntax(n)
	return v, v.Kind != e.Kind
}

// memberWritten names a place in production code that writes one of the
// members on an object other than `this`: the object followed may be the
// same one under another name.
func (l *supabaseLinker) memberWritten(members []string) string {
	l.indexWrites()
	for _, m := range members {
		if where := l.writes[m]; where != "" {
			return where
		}
	}
	return ""
}

// indexWrites lists the members that production code writes.
func (l *supabaseLinker) indexWrites() {
	if l.writes != nil {
		return
	}
	l.writes, l.below = map[string]string{}, map[string]bool{}
	for _, file := range facts.Paths(l.in.TypeScript) {
		r := l.in.TypeScript[file].Routes
		if r == nil || l.tests(file) {
			continue
		}
		for _, c := range r.Classes {
			if c.Extends.Kind != "" {
				l.below[c.Extends.Name] = true
			}
		}
		for _, c := range r.Clients {
			e := c.Expression
			if e.Kind != "config_mutation" || len(e.Parts()) == 0 {
				continue
			}
			if t := e.Parts()[0]; t.Object != nil && t.Object.Kind != "this" && l.writes[t.Name] == "" {
				l.writes[t.Name] = fmt.Sprintf("%s:%d", file, c.Span.StartLine)
			}
		}
	}
}

func (l *supabaseLinker) tests(file string) bool {
	return testscope.Classify(file, l.in.Tests) == testscope.Test
}

// returnedObject is row SB-K8's branch: the member of an object that a
// function of the repository returns, awaited when the function is async.
func (l *supabaseLinker) returnedObject(file string, scope int, e facts.RouteExpr, members []string, w clientWalk, awaited bool) supabaseClient {
	if e.Object == nil || e.Object.Kind != "identifier" {
		return supabaseClient{detail: "the result of a call that holds `" + strings.Join(members, ".") + "` is not known here"}
	}
	name := e.Object.Name
	in, fn, ok := l.function(file, scope, name)
	if !ok || fn.Value.Kind != "function" || fn.Mutable || fn.Generator {
		return supabaseClient{detail: "`" + name + "` is no function whose result can be followed"}
	}
	if w.steps >= maxClientFunctions {
		l.in.tag("SB-K8/too many functions")
		return supabaseClient{detail: tooManyFunctions}
	}
	if fn.Async && !awaited {
		return supabaseClient{detail: "`" + name + "()` is async and the call does not await it"}
	}
	if len(fn.Returns) == 0 {
		return supabaseClient{detail: "not every result of `" + name + "()` could be read"}
	}
	var list []supabaseClient
	for _, ret := range fn.Returns {
		if ret.Kind == "call_expression" && awaited {
			// The await of the caller also resolves a promise that is returned.
			ret = awaitedCall(ret)
		}
		c := supabaseClient{detail: "a name of the result is declared in an inner block"}
		if !l.declaredInside(in, fn.ReturnScope, ret) {
			c = l.valueAt(in, fn.ReturnScope, ret, members, w.step())
		}
		if c.absent {
			// The member is undefined, so a call on it reaches nothing.
			continue
		}
		if !c.proven {
			l.in.tag("SB-K8/another result")
			return supabaseClient{detail: "`" + name + "()` may return something else: " + c.detail}
		}
		list = append(list, c)
	}
	if len(list) == 0 {
		return supabaseClient{absent: true, detail: "`" + name + "()` returns no `" + strings.Join(members, ".") + "`"}
	}
	out := sameClient(list)
	if out.proven {
		l.in.tag("SB-K8/returned object")
	}
	return out
}

// awaitedCall is `await` before a call.
func awaitedCall(call facts.RouteExpr) facts.RouteExpr {
	return facts.RouteExpr{Kind: "await_expression", Text: call.Text, Offset: call.Offset, Object: &call}
}

const tooManyFunctions = "the client passes through more than four functions"

// function resolves a name to the function of the repository it is bound to.
func (l *supabaseLinker) function(file string, scope int, name string) (string, facts.RouteBinding, bool) {
	b, _, ok := l.binding(file, scope, name)
	if !ok || b.Module == "" {
		return file, b, ok
	}
	if l.in.Modules == nil {
		return "", b, false
	}
	x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
	if x.External || x.File == "" || x.Namespace || x.Ambiguous {
		return "", b, false
	}
	r := l.in.TypeScript[x.File].Routes
	if r == nil || len(r.Scopes) == 0 {
		return "", b, false
	}
	fn, ok := r.Scopes[0].Bindings[x.Name]
	return x.File, fn, ok && fn.Module == ""
}

// packageFunction names the export of an npm package a callee is: `useMemo`,
// or `React.useMemo`.
func (l *supabaseLinker) packageFunction(file string, scope int, callee facts.RouteExpr, module string) string {
	name, member := callee.Name, ""
	if callee.Kind == "member_expression" && callee.Object != nil && callee.Object.Kind == "identifier" {
		name, member = callee.Object.Name, callee.Name
	} else if callee.Kind != "identifier" {
		return ""
	}
	b, _, ok := l.binding(file, scope, name)
	if !ok || b.Module != module {
		return ""
	}
	if member != "" {
		if b.Export != "*" && b.Export != "default" {
			return ""
		}
		return member
	}
	return b.Export
}

// lazyClient reads the client a function written in place returns: the
// argument of React's useMemo, useState or cache.
func (l *supabaseLinker) lazyClient(file string, fn facts.RouteExpr, w clientWalk, awaited bool) supabaseClient {
	unread := supabaseClient{detail: "the function that creates the client could not be read"}
	if fn.Kind != "arrow_function" && fn.Kind != "function_expression" {
		return unread
	}
	t := l.tree(file)
	if t == nil {
		return unread
	}
	n := t.at(fn.Offset, fn.Kind)
	at := l.functionScope(file, fn.Offset)
	if n == nil || at < 0 {
		return unread
	}
	if slices.Contains(n.Tokens, "async") && !awaited {
		return unread
	}
	returns, ok := returnedBy(n)
	if !ok {
		return unread
	}
	var list []supabaseClient
	for _, v := range returns {
		e := typescript.RouteSyntax(v)
		if e.Kind == "call_expression" && awaited {
			e = awaitedCall(e)
		}
		if l.declaredInside(file, at, e) {
			return unread
		}
		c := l.supabaseClient(file, at, e, w.next())
		if !c.proven {
			return c
		}
		list = append(list, c)
	}
	return sameClient(list)
}

// returnedBy lists what a function returns; ok is false when it may end
// without a value.
func returnedBy(fn *parse.Node) ([]*parse.Node, bool) {
	body := fn.Fields["body"]
	if body == nil {
		return nil, false
	}
	if body.Kind != "statement_block" {
		return []*parse.Node{body}, true
	}
	var last *parse.Node
	for _, c := range body.Children {
		if c.Kind != "comment" {
			last = c
		}
	}
	if last == nil || last.Kind != "return_statement" {
		return nil, false
	}
	out, whole := returnValues(body)
	return out, whole && len(out) > 0
}

// returnValues are the values of the return statements of a function's own
// body; whole is false when one has no value.
func returnValues(body *parse.Node) (out []*parse.Node, whole bool) {
	whole = true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if functionNode(n) || strings.HasPrefix(n.Kind, "class") {
			return
		}
		if n.Kind == "return_statement" {
			for _, c := range n.Children {
				if c.Kind != "comment" {
					out = append(out, c)
					return
				}
			}
			whole = false
			return
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(body)
	return out, whole
}

func functionNode(n *parse.Node) bool {
	switch n.Kind {
	case "function_declaration", "generator_function_declaration", "function_expression", "generator_function", "arrow_function", "method_definition":
		return true
	}
	return false
}

// destructured follows a name that a `const` takes out of an object
// (`const { supabase } = ctx`), or the state of React's useState.
func (l *supabaseLinker) destructured(file string, at int, e facts.RouteExpr, members []string, w clientWalk) supabaseClient {
	l.in.tag("SB-K1/destructuring")
	refused := supabaseClient{detail: "`" + e.Name + "` is destructured or also given another value"}
	if e.Offset == 0 || w.depth > 8 {
		return refused
	}
	t := l.tree(file)
	if t == nil {
		return refused
	}
	pattern, value := t.declaration(e.Offset, e.Name)
	if pattern == nil || value == nil {
		return refused
	}
	source := typescript.RouteSyntax(value)
	if pattern.Kind == "array_pattern" {
		if items := uncommented(pattern); len(items) != 1 || items[0].Kind != "identifier" || source.Kind != "call_expression" || source.Object == nil || len(source.Args) != 1 || l.packageFunction(file, at, *source.Object, "react") != "useState" || len(members) > 0 {
			return refused
		}
		c := l.lazyClient(file, source.Args[0], w, false)
		if c.proven {
			c.given = true
			l.in.tag("SB-K7/useState")
		}
		return c
	}
	key := ""
	for _, c := range uncommented(pattern) {
		switch c.Kind {
		case "shorthand_property_identifier_pattern":
			if c.Text == e.Name {
				key = c.Text
			}
		case "pair_pattern":
			k, v := c.Fields["key"], c.Fields["value"]
			if k != nil && v != nil && k.Kind == "property_identifier" && v.Kind == "identifier" && v.Text == e.Name {
				key = k.Text
			}
		}
	}
	if key == "" {
		return refused
	}
	c := l.valueAt(file, at, source, append([]string{key}, members...), w.next())
	if c.proven {
		c.given = true
		l.in.tag("SB-K8/destructured")
	}
	return c
}

// declaredInside reports a name of an expression that a block between it and
// the function around it declares: the facts resolve the names of a returned
// expression in the function's outer block only.
func (l *supabaseLinker) declaredInside(file string, scope int, e facts.RouteExpr) bool {
	t := l.tree(file)
	if t == nil {
		return true
	}
	start := l.in.TypeScript[file].Routes.Scopes[scope].Start
	for _, name := range identifierWords.FindAllString(e.Text, -1) {
		if t.innerDeclaration(e.Offset, start, name) {
			return true
		}
	}
	return false
}

// functionScope is the route scope of the function that starts at an offset,
// -1 when there is none.
func (l *supabaseLinker) functionScope(file string, start int) int {
	return slices.IndexFunc(l.in.TypeScript[file].Routes.Scopes, func(s facts.RouteScope) bool { return s.Function && s.Start == start })
}

// parameterClient is the branch of rows SB-K4 and SB-K6: a parameter, or a
// member of an object handed as one, is a client when every call outside
// tests passes one.
func (l *supabaseLinker) parameterClient(file string, at int, name string, members []string, w clientWalk) supabaseClient {
	r := l.in.TypeScript[file].Routes
	unknown := supabaseClient{detail: "`" + name + "` is a parameter; the client it receives is not known here"}
	if at >= len(r.Scopes) || !r.Scopes[at].Function {
		return unknown
	}
	index, key := -1, ""
	for i, p := range r.Scopes[at].Params {
		if p.Name == "this" || p.Rest && index < 0 {
			return unknown
		}
		if p.Name == name {
			index = i
		}
		for _, k := range sortedKeys(p.Props) {
			if p.Props[k] == name {
				index, key = i, k
			}
		}
		if index >= 0 {
			break
		}
	}
	if index < 0 {
		return unknown
	}
	if key != "" {
		members = append([]string{key}, members...)
	}
	id := fmt.Sprintf("%s\x00%d\x00%d\x00%s", file, at, index, strings.Join(members, "."))
	if w.active[id] {
		return supabaseClient{proven: true, given: true, recursive: true}
	}
	if w.steps >= maxClientFunctions {
		l.in.tag("SB-K4/too many functions")
		return supabaseClient{detail: tooManyFunctions}
	}
	memo := fmt.Sprintf("%s\x00%d\x00%d", id, w.steps, w.levels)
	if c, ok := l.parameters[memo]; ok {
		return c
	}
	outer := len(w.active) == 0
	w.active[id] = true
	c := l.receivedClient(file, at, index, name, members, w)
	delete(w.active, id)
	if outer {
		c.partial = false
	}
	if outer || c.proven && !c.recursive && !c.partial {
		l.parameters[memo] = c
	}
	return c
}

func (l *supabaseLinker) receivedClient(file string, at, index int, name string, members []string, w clientWalk) supabaseClient {
	row := "SB-K4"
	if len(members) > 0 {
		row = "SB-K6"
	}
	refuse := func(form, why string) supabaseClient {
		l.in.tag(row + "/" + form)
		return supabaseClient{detail: why}
	}
	calls := l.callers(file, at)
	if calls.refused != "" {
		return refuse(calls.form, "`"+name+"` is a parameter, and "+calls.refused)
	}
	if len(calls.sites) == 0 {
		return refuse("no call", "`"+name+"` is a parameter; the client it receives is not known here")
	}
	t := l.tree(file)
	if t == nil || t.written(l.in.TypeScript[file].Routes.Scopes[at].Start, name) {
		return refuse("given another value", "`"+name+"` is a parameter that the function gives another value")
	}
	if where := l.memberWritten(members); where != "" {
		// A name of the parameter's own pattern: valueAt checked the others.
		return refuse("given another value", "`"+members[len(members)-1]+"` of an object is given a value in "+where)
	}
	params := l.in.TypeScript[file].Routes.Scopes[at].Params
	var list []supabaseClient
	for _, s := range calls.sites {
		place := fmt.Sprintf("%s:%d", s.file, s.line)
		var c supabaseClient
		spread := slices.IndexFunc(s.args, func(a facts.RouteExpr) bool { return a.Kind == "spread_element" })
		switch {
		case spread >= 0 && spread <= index:
			return refuse("spread", "`"+name+"` is a parameter, and the call in "+place+" spreads its arguments")
		case index >= len(s.args) || s.args[index].Text == "undefined":
			value := t.defaultValue(l.in.TypeScript[file].Routes.Scopes[at].Start, index)
			if !params[index].Default || len(members) > 0 || value == nil {
				return refuse("another argument", "`"+name+"` is a parameter, and the call in "+place+" passes nothing for it")
			}
			l.in.tag(row + "/default value")
			c = l.supabaseClient(file, at, typescript.RouteSyntax(value), w.step())
		default:
			c = l.valueAt(s.file, s.scope, s.args[index], members, w.step())
		}
		if !c.proven {
			if c.deep {
				return c
			}
			c = refuse("another argument", "`"+name+"` is a parameter, and the call in "+place+" does not pass a client that is known: "+c.detail)
			c.deep = true
			return c
		}
		list = append(list, c)
	}
	out := sameClient(list)
	if !out.proven {
		return refuse("different clients", "`"+name+"` is a parameter, and "+out.detail)
	}
	if calls.exported && l.published(file) {
		l.in.tag(row + "/published package")
		out.outside = true
	}
	if len(members) > 0 {
		l.in.tag("SB-K6/object at the call")
	} else {
		l.in.tag("SB-K4/parameter")
	}
	return out
}

// published reports a file of an npm package that others can install: its
// package.json is not private and names what it gives to an importer.
func (l *supabaseLinker) published(file string) bool {
	dir, ok := npmPackage(file, l.in.Sources)
	if !ok {
		return false
	}
	var m map[string]any
	if json.Unmarshal(l.in.Sources[path.Join(dir, "package.json")], &m) != nil {
		return true
	}
	if m["private"] == true {
		return false
	}
	for _, k := range []string{"main", "module", "exports", "types", "typings", "files", "publishConfig"} {
		if m[k] != nil {
			return true
		}
	}
	return false
}

// fieldClient is row SB-K5's branch: `this.K` of a class that gives the field
// one client and nothing else but null or undefined.
func (l *supabaseLinker) fieldClient(file string, e facts.RouteExpr, members []string, w clientWalk) supabaseClient {
	name := e.Name
	refuse := func(form, why string) supabaseClient {
		l.in.tag("SB-K5/" + form)
		return supabaseClient{detail: "`this." + name + "` " + why}
	}
	t := l.tree(file)
	if t == nil {
		return refuse("not read", "is a class field; the client it holds is not known here")
	}
	body := t.instanceClass(e.Offset)
	if body == nil {
		return refuse("not read", "is a class field; the client it holds is not known here")
	}
	class := t.parents[body]
	hidden := strings.HasPrefix(name, "#")
	l.indexWrites()
	if className := class.Fields["name"]; !hidden && (extends(class) || className == nil || l.below[className.Text]) {
		return refuse("related class", "belongs to a class with a superclass or a subclass, which may give it another value")
	}
	if where := l.writes[name]; where != "" && !hidden {
		return refuse("given another value", "is given a value from outside the class ("+where+")")
	}
	value, ok := t.fieldValue(body, name)
	if !ok {
		return refuse("given another value", "is given more than one value")
	}
	if value == nil {
		return refuse("not read", "is a class field that this class gives no value")
	}
	var c supabaseClient
	if p := t.parents[value]; value.Kind == "identifier" && (p.Kind == "required_parameter" || p.Kind == "optional_parameter") {
		fn := t.parents[t.parents[p]]
		at := l.functionScope(file, int(fn.Start))
		if at < 0 {
			return refuse("not read", "is a class field; the client it holds is not known here")
		}
		c = l.valueAt(file, at, typescript.RouteSyntax(value), members, w.next())
	} else {
		v := typescript.RouteSyntax(value)
		scope, ok := l.scopeOf(file, t, value, v)
		if !ok {
			return refuse("not read", "is a class field; the client it holds is not known here")
		}
		c = l.valueAt(file, scope, v, members, w.next())
	}
	if !c.proven {
		l.in.tag("SB-K5/another value")
		if !c.deep {
			c.detail = "`this." + name + "` holds something else: " + c.detail
		}
		return c
	}
	c.given = true
	l.in.tag("SB-K5/class field")
	return c
}

// scopeOf is the route scope a value of a class field is read in: that of
// its call, or of the function around it when no inner block declares one of
// its names.
func (l *supabaseLinker) scopeOf(file string, t *clientTree, n *parse.Node, e facts.RouteExpr) (int, bool) {
	call := e
	if call.Kind == "await_expression" && call.Object != nil {
		call = *call.Object
	}
	if call.Kind == "call_expression" {
		if c, ok := l.clientAt(file, call.Offset, len(call.Text)); ok {
			return c.Scope, true
		}
		return 0, false
	}
	for p := t.parents[n]; p != nil; p = t.parents[p] {
		if functionNode(p) {
			at := l.functionScope(file, int(p.Start))
			return at, at >= 0 && !l.declaredInside(file, at, e)
		}
	}
	return 0, false
}

// clientAt finds a call's record by its place.
func (l *supabaseLinker) clientAt(file string, offset, length int) (facts.ClientCall, bool) {
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		if e := c.Expression; e.Kind == "call_expression" && e.Offset == offset && len(e.Text) == length {
			return c, true
		}
	}
	return facts.ClientCall{}, false
}

// loadedModule names the package a constant holds that the code loads when
// it runs: `await import('p')`, or a function of the repository that returns
// what the loader handed to it gives (`await load(() => import('p'))`).
func (l *supabaseLinker) loadedModule(file string, scope int, name string) string {
	b, at, ok := l.binding(file, scope, name)
	if !ok || b.Module != "" || b.Mutable || b.Value.Kind != "await_expression" || b.Value.Object == nil || b.Value.Object.Kind != "call_expression" {
		return ""
	}
	call := *b.Value.Object
	if call.Object == nil {
		return ""
	}
	if call.Object.Kind == "import" {
		if len(call.Args) == 0 || call.Args[0].Kind != "literal" {
			return ""
		}
		return call.Args[0].Name
	}
	if call.Object.Kind != "identifier" {
		return ""
	}
	in, fn, ok := l.function(file, at, call.Object.Name)
	if !ok || fn.Value.Kind != "function" || fn.Mutable {
		return ""
	}
	t, own := l.tree(in), l.tree(file)
	if t == nil || own == nil {
		return ""
	}
	start := l.in.TypeScript[in].Routes.Scopes[fn.ReturnScope].Start
	n := t.function(start)
	if n == nil || n.Fields["body"] == nil {
		return ""
	}
	returns, whole := returnValues(n.Fields["body"])
	if n.Fields["body"].Kind != "statement_block" {
		returns = []*parse.Node{n.Fields["body"]}
	}
	if !whole || len(returns) != 1 {
		return ""
	}
	v := typescript.RouteSyntax(returns[0])
	if v.Kind == "await_expression" && v.Object != nil {
		v = *v.Object
	}
	if v.Kind != "call_expression" || v.Object == nil || v.Object.Kind != "identifier" || len(v.Args) > 0 || t.written(start, v.Object.Name) {
		return ""
	}
	index := slices.IndexFunc(l.in.TypeScript[in].Routes.Scopes[fn.ReturnScope].Params, func(p facts.RouteParam) bool { return p.Name == v.Object.Name && !p.Rest })
	if index < 0 || index >= len(call.Args) || slices.ContainsFunc(call.Args, func(a facts.RouteExpr) bool { return a.Kind == "spread_element" }) {
		return ""
	}
	loader := own.at(call.Args[index].Offset, "arrow_function")
	if loader == nil {
		return ""
	}
	load := typescript.RouteSyntax(loader.Fields["body"])
	if load.Kind != "call_expression" || load.Object == nil || load.Object.Kind != "import" || len(load.Args) == 0 || load.Args[0].Kind != "literal" {
		return ""
	}
	return load.Args[0].Name
}

// memberClient reads a client that is a member: `this.K` (row SB-K5), or a
// member of an object a parameter or a function gives (rows SB-K6, SB-K8).
func (l *supabaseLinker) memberClient(file string, scope int, e facts.RouteExpr, w clientWalk) supabaseClient {
	if e.Object == nil {
		return supabaseClient{}
	}
	var c supabaseClient
	if e.Object.Kind == "this" {
		c = l.fieldClient(file, e, nil, w)
		c.deep = true
		return c
	}
	c = l.valueAt(file, scope, *e.Object, []string{e.Name}, w.next())
	c.given = true
	if !c.proven && !c.unread && !c.deep {
		c.detail, c.deep = "`"+firstLine(e.Text)+"` is a property, and "+c.detail, true
	}
	return c
}

// hookClient is row SB-K7's branch: the client that the function handed to
// React's useMemo creates. ok is false for any other call.
func (l *supabaseLinker) hookClient(file string, scope int, callee, e facts.RouteExpr, w clientWalk) (supabaseClient, bool) {
	if len(e.Args) == 0 || l.packageFunction(file, scope, callee, "react") != "useMemo" {
		return supabaseClient{}, false
	}
	c := l.lazyClient(file, e.Args[0], w, false)
	if c.proven {
		c.given = true
		l.in.tag("SB-K7/useMemo")
	}
	return c, true
}

// cachedClient reads a call of a constant that React's cache made of a
// function (`const getClient = cache(() => createClient(...))`).
func (l *supabaseLinker) cachedClient(file string, fn facts.RouteBinding, w clientWalk, awaited bool) (supabaseClient, bool) {
	v := fn.Value
	if v.Kind != "call_expression" || v.Object == nil || len(v.Args) != 1 || fn.Mutable || !fn.ModuleConst || l.packageFunction(file, 0, *v.Object, "react") != "cache" {
		return supabaseClient{}, false
	}
	if w.levels >= maxClientFunctions {
		return supabaseClient{detail: tooManyFunctions}, true
	}
	w.levels++
	c := l.lazyClient(file, v.Args[0], w, awaited)
	if c.proven {
		c.given = true
		l.in.tag("SB-K7/cache")
	}
	return c, true
}

// assumptions adds what a client that outside code may hand over rests on.
func (c supabaseClient) assumptions(list []string) []string {
	if c.outside {
		return append(slices.Clone(list), "SB-V10")
	}
	return list
}
