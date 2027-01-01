package trpc

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// fileIndex finds a file's calls and declared names.
type fileIndex struct {
	// ending maps the offset a call ends at to the call (every call ends at
	// its own closing parenthesis); starting lists the calls that start at
	// an offset.
	ending   map[int]*facts.ClientCall
	starting map[int][]*facts.ClientCall
	typed    map[string]facts.TRPCType
	patterns map[string]facts.TRPCPattern
	// callbacks maps the start of a function to the call that receives it
	// as its first argument.
	callbacks map[int]*facts.ClientCall
}

func scoped(scope int, name string) string { return fmt.Sprintf("%d %s", scope, name) }

func (l *linker) index(file string) *fileIndex {
	if x := l.indexes[file]; x != nil {
		return x
	}
	x := &fileIndex{ending: map[int]*facts.ClientCall{}, starting: map[int][]*facts.ClientCall{}, typed: map[string]facts.TRPCType{}, patterns: map[string]facts.TRPCPattern{}, callbacks: map[int]*facts.ClientCall{}}
	f := l.in.TypeScript[file]
	if f.Routes != nil {
		for i := range f.Routes.Clients {
			c := &f.Routes.Clients[i]
			e := c.Expression
			if e.Kind != "call_expression" {
				continue
			}
			x.ending[end(e)] = c
			x.starting[e.Offset] = append(x.starting[e.Offset], c)
			if len(e.Args) > 0 && isFunction(e.Args[0]) {
				x.callbacks[e.Args[0].Offset] = c
			}
		}
	}
	if f.TRPC != nil {
		for _, t := range f.TRPC.Typed {
			x.typed[scoped(t.Scope, t.Name)] = t.Type
		}
		for _, p := range f.TRPC.Patterns {
			x.patterns[scoped(p.Scope, p.Name)] = p
		}
	}
	l.indexes[file] = x
	return x
}

func isFunction(e facts.RouteExpr) bool {
	return e.Kind == "arrow_function" || e.Kind == "function_expression"
}

func end(e facts.RouteExpr) int { return e.Offset + len(e.Text) }

// eval reads an expression of file in the lexical scope scope.
func (l *linker) eval(file string, scope int, e facts.RouteExpr) value {
	switch e.Kind {
	case "identifier":
		return l.resolve(file, scope, e.Name)
	case "member_expression":
		if e.Object == nil {
			return value{}
		}
		return l.member(l.eval(file, scope, *e.Object), e.Name)
	case "subscript_expression":
		if e.Object != nil {
			if p := e.Parts(); len(p) == 1 && p[0].Kind == "literal" {
				return l.member(l.eval(file, scope, *e.Object), p[0].Name)
			}
			v := l.eval(file, scope, *e.Object)
			if v.kind != client {
				return value{}
			}
			v = l.member(v, "*")
			v.dynamic = true
			return v
		}
		if chain, ok := parseChain(e.Text); ok {
			return l.eval(file, scope, chain)
		}
	case "non_null_expression", "as_expression", "satisfies_expression":
		if t := l.in.TypeScript[file].TRPC; t != nil {
			if object, ok := t.Records[e.Offset]; ok {
				return l.eval(file, scope, object)
			}
		}
		if inner, ok := l.unwrap(file, e); ok {
			return l.eval(file, scope, inner)
		}
	case "await_expression":
		if e.Object == nil {
			return value{}
		}
		v := l.eval(file, scope, *e.Object)
		v.promise = false
		return v
	case "call_expression":
		key := fmt.Sprintf("%s:%d", file, end(e)) + l.frameID()
		if v, ok := l.calls[key]; ok {
			return v
		}
		if l.running[key] || len(l.running) > 200 {
			return value{}
		}
		// The call's own record keeps the entries of its object arguments
		// in order, with spreads and repeats.
		if c := l.index(file).ending[end(e)]; c != nil {
			e = c.Expression
		}
		l.running[key] = true
		v := l.call(file, scope, e)
		delete(l.running, key)
		l.calls[key] = v
		return v
	case "object":
		return value{kind: record, file: file, scope: scope, object: e, frame: l.frame}
	case "ternary_expression":
		return l.either(file, scope, e)
	case "arrow_function", "function_expression":
		return l.entryFunction(file, e)
	}
	return value{}
}

// either reads a conditional expression whose two arms are procedure
// builders of one tRPC instance (row TR-K2). Which one runs is not known, so
// the procedure keeps the middleware of both.
func (l *linker) either(file string, scope int, e facts.RouteExpr) value {
	if len(e.Args) != 2 {
		return value{}
	}
	a, b := l.eval(file, scope, e.Args[0]), l.eval(file, scope, e.Args[1])
	if a.kind != builder || b.kind != builder || a.promise || b.promise || a.root != b.root {
		return value{}
	}
	tag("TR-K2")
	return a.also(b)
}

// entryFunction reads a function written as an entry of a const object, as
// in `{ withRole: (role) => procedure.use(...) }` (row TR-K6).
func (l *linker) entryFunction(file string, e facts.RouteExpr) value {
	f := l.in.TypeScript[file]
	if f.TRPC == nil || len(f.TRPC.Returns[e.Offset]) == 0 {
		return value{}
	}
	for i, s := range f.Routes.Scopes {
		if s.Function && s.Start == e.Offset {
			return value{kind: function, fn: &functionValue{file: file, scope: i, returns: f.TRPC.Returns[e.Offset], async: s.Async}}
		}
	}
	return value{}
}

func (l *linker) frameID() string {
	if l.frame == nil {
		return ""
	}
	return " in " + l.frame.id
}

// within evaluates in the frame f and returns to the current one.
func (l *linker) within(f *frame, do func() value) value {
	current := l.frame
	l.frame = f
	v := do()
	l.frame = current
	return v
}

// entryValue evaluates an entry of a router where it is written.
func (l *linker) entryValue(e entry) value {
	return l.within(e.frame, func() value { return l.eval(e.file, e.scope, e.expr) })
}

var (
	typeSuffix = regexp.MustCompile(`^\s+(as|satisfies)\s`)
	chainHead  = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\??\.[A-Za-z_$][\w$]*)*`)
	chainStep  = regexp.MustCompile(`^(?:\s*\??\.\s*([A-Za-z_$][\w$]*)|\s*(?:\?\.)?\[\s*(?:"([^"\\]*)"|'([^'\\]*)'|([^\]"'` + "`" + `]*))\s*\])`)
	identifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
)

// unwrap drops a non-null assertion or a type assertion, which change no
// value.
func (l *linker) unwrap(file string, e facts.RouteExpr) (facts.RouteExpr, bool) {
	text := e.Text
	if e.Kind == "non_null_expression" {
		text = strings.TrimSuffix(text, "!")
		if c := l.index(file).ending[e.Offset+len(strings.TrimRight(text, " \t\r\n"))]; c != nil && c.Expression.Offset == e.Offset {
			return c.Expression, true
		}
		return parseChain(text)
	}
	for _, c := range l.index(file).starting[e.Offset] {
		if n := len(c.Expression.Text); n < len(text) && typeSuffix.MatchString(text[n:]) {
			return c.Expression, true
		}
	}
	if head := chainHead.FindString(text); head != "" && typeSuffix.MatchString(text[len(head):]) {
		return parseChain(head)
	}
	return facts.RouteExpr{}, false
}

// parseChain reads `a.b["c"]?.d!` as member accesses; a computed segment is
// a subscript_expression with an Object.
func parseChain(text string) (facts.RouteExpr, bool) {
	head := identifier.FindString(text)
	if head == "" {
		return facts.RouteExpr{}, false
	}
	out := facts.RouteExpr{Kind: "identifier", Name: head, Text: head}
	rest := text[len(head):]
	for rest = strings.TrimLeft(rest, "! \t\r\n"); rest != ""; rest = strings.TrimLeft(rest, "! \t\r\n") {
		m := chainStep.FindStringSubmatch(rest)
		if m == nil {
			return facts.RouteExpr{}, false
		}
		object := out
		switch {
		case m[1] != "":
			out = facts.RouteExpr{Kind: "member_expression", Name: m[1], Object: &object}
		case m[4] != "":
			out = facts.RouteExpr{Kind: "subscript_expression", Object: &object}
		default:
			out = facts.RouteExpr{Kind: "member_expression", Name: m[2] + m[3], Object: &object}
		}
		rest = rest[len(m[0]):]
	}
	return out, true
}

// resolve reads the name name at file and scope.
func (l *linker) resolve(file string, scope int, name string) value {
	b, at, ok := clients.Binding(l.in.TypeScript, file, scope, name)
	if !ok {
		return value{}
	}
	if at == 0 && l.frame != nil {
		// A module-level name has one value, whatever call is being read.
		return l.within(nil, func() value { return l.resolve(file, scope, name) })
	}
	key := file + " " + scoped(at, name) + l.frameID()
	if v, ok := l.names[key]; ok {
		return v
	}
	if l.running[key] {
		return value{}
	}
	l.running[key] = true
	v := l.bound(file, at, name, b)
	delete(l.running, key)
	l.names[key] = v
	return v
}

// bound reads a binding declared in the scope at.
func (l *linker) bound(file string, at int, name string, b facts.RouteBinding) value {
	x := l.index(file)
	if t, ok := x.typed[scoped(at, name)]; ok {
		if v := l.declared(file, at, t); v.kind != unknown {
			tag("TR-C8")
			return v
		}
	}
	if b.Mutable {
		return value{}
	}
	if b.Module != "" {
		if b.Value.Invalid() {
			return value{}
		}
		return l.imported(file, b.Module, b.Export)
	}
	if b.FromCall > 0 {
		// The whole initializer is the longest call that starts there.
		var whole *facts.ClientCall
		for _, c := range x.starting[b.FromCall] {
			if whole == nil || len(c.Expression.Text) > len(whole.Expression.Text) {
				whole = c
			}
		}
		if whole == nil {
			return value{}
		}
		return l.taken(l.eval(file, whole.Scope, whole.Expression), b.FromKey)
	}
	if p, ok := x.patterns[scoped(at, name)]; ok {
		switch {
		case p.Module != "":
			return l.imported(file, p.Module, p.Key)
		case p.Call > 0:
			c := x.ending[p.Call]
			if c == nil {
				return value{}
			}
			v := l.eval(file, c.Scope, c.Expression)
			v.promise = false
			return l.taken(v, p.Key)
		}
		e := facts.RouteExpr{Kind: "identifier", Name: p.Source[0]}
		for _, s := range p.Source[1:] {
			object := e
			e = facts.RouteExpr{Kind: "member_expression", Name: s, Object: &object}
		}
		v := l.eval(file, at, e)
		if v.kind == client {
			tag("TR-C3")
		}
		return l.member(v, p.Key)
	}
	switch b.Value.Kind {
	case "":
		return value{}
	case "function":
		if b.Generator || len(b.Returns) == 0 {
			return value{}
		}
		return value{kind: function, fn: &functionValue{file: file, scope: b.ReturnScope, returns: b.Returns, async: b.Async || l.in.TypeScript[file].Routes.Scopes[b.ReturnScope].Async}}
	case "parameter":
		if f := l.frame; f != nil && f.file == file && f.scope == at {
			return f.params[name]
		}
		return l.callbackParameter(file, at, name)
	}
	v := l.eval(file, at, b.Value)
	if v.kind == record && l.written(file, at, name) {
		return value{}
	}
	if v.kind == builder || v.kind == middlewareValue {
		v.steps = named(v.steps, name)
		v.others = slices.Clone(v.others)
		for i := range v.others {
			v.others[i] = named(v.others[i], name)
		}
	}
	if v.kind == client && (b.Value.Kind != "call_expression" || v.form == formUtils) {
		tag("TR-C3")
	}
	return v
}

// taken reads the name key that an object pattern takes from what a call
// returns: a part of a client, or an entry of the object literal a function
// of the repository returns (row TR-C9).
func (l *linker) taken(v value, key string) value {
	switch {
	case v.promise:
		return value{}
	case v.kind == contextHooks, v.kind == hydration, v.kind == client && v.form == formUtils:
		tag("TR-C3")
		return l.member(v, key)
	case v.kind == record:
		out := l.recordMember(v, key)
		if out.kind == client {
			tag("TR-C9")
		}
		return out
	}
	return value{}
}

// recordMember reads the entry key of an object literal: the last one of
// that name, unless a spread, a computed key or an accessor after it may
// replace it.
func (l *linker) recordMember(v value, key string) value {
	list, ok := members(v.object)
	if !ok {
		return value{}
	}
	var found *facts.RouteExpr
	for i := range list {
		switch p := &list[i]; {
		case p.key == key:
			found = &p.value
		case p.key == "":
			found = nil
		}
	}
	if found == nil {
		return value{}
	}
	return l.within(v.frame, func() value { return l.eval(v.file, v.scope, *found) })
}

// written reports a const object some statement of its module changes, or
// one declared inside a function, whose writes the cache does not list.
func (l *linker) written(file string, at int, name string) bool {
	r := l.in.TypeScript[file].Routes
	if at != 0 || len(r.URLScopes) == 0 {
		return true
	}
	b, ok := r.URLScopes[0].Bindings[name]
	return !ok || b.Evaluation == nil || b.Evaluation.Mutated || !b.Evaluation.Constant || l.handed(file, name)
}

// handed reports a module-level const that is an argument of a call other than
// <t>.router(...) or an adapter: the function may change the object.
func (l *linker) handed(file, name string) bool {
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		e := c.Expression
		if e.Object == nil || !slices.ContainsFunc(e.Args, func(a facts.RouteExpr) bool { return a.Kind == "identifier" && a.Name == name }) {
			continue
		}
		if _, at, ok := clients.Binding(l.in.TypeScript, file, c.Scope, name); !ok || at != 0 {
			continue
		}
		if v := l.eval(file, c.Scope, *e.Object); (v.kind != rootMember || v.name != "router") && !servesRouters(v) {
			return true
		}
	}
	return false
}

// callbackParameter reads the parameter of the function passed to useQueries
// (row TR-C5): a proxy whose whole path is a query's path.
func (l *linker) callbackParameter(file string, scope int, name string) value {
	s := l.in.TypeScript[file].Routes.Scopes[scope]
	if !s.Function || len(s.Params) == 0 || s.Params[0].Name != name {
		return value{}
	}
	c := l.index(file).callbacks[s.Start]
	if c == nil || c.Expression.Object == nil {
		return value{}
	}
	v := l.eval(file, c.Scope, *c.Expression.Object)
	if v.kind != client || v.form != formHook || len(v.path) != 1 || v.path[0] != "useQueries" && v.path[0] != "useSuspenseQueries" {
		return value{}
	}
	return value{kind: client, form: formQueries, client: v.client}
}

// imported reads an import binding through the module resolver.
func (l *linker) imported(file, module, export string) value {
	b := l.in.Modules.ImportBinding(file, module, export, "")
	if b.External {
		module, export = b.File, b.Name
	}
	if b.File == "" && !b.Ambiguous && !b.External {
		if target := l.in.Modules.Resolve(file, module); target.File != "" {
			return l.patternExport(target.File, export, map[string]bool{})
		}
	}
	return l.binding(b, module, export)
}

// patternExport reads an export the module resolver does not know: a name
// bound by an object pattern, as in `export const { useTRPC } =
// createTRPCContext<AppRouter>()`, also through re-exports.
func (l *linker) patternExport(file, name string, seen map[string]bool) value {
	key := file + " " + name
	f := l.in.TypeScript[file]
	if seen[key] {
		return value{}
	}
	seen[key] = true
	follow := func(module, name string) value {
		if target := l.in.Modules.Resolve(file, module); target.File != "" {
			return l.patternExport(target.File, name, seen)
		}
		return value{}
	}
	for _, c := range f.ExportClauses {
		if c.Star || c.Namespace || c.TypeOnly || c.Alias != name {
			continue
		}
		if c.Module != "" {
			return follow(c.Module, c.Name)
		}
		name = c.Name
		break
	}
	if f.Routes != nil && len(f.Routes.Scopes) > 0 {
		b, bound := f.Routes.Scopes[0].Bindings[name]
		if _, pattern := l.index(file).patterns[scoped(0, name)]; bound && (pattern || b.FromCall > 0) {
			return l.resolve(file, 0, name)
		}
	}
	var found value
	for _, c := range f.ExportClauses {
		if !c.Star || c.Namespace || c.TypeOnly {
			continue
		}
		v := follow(c.Module, name)
		if packageFunctions[[2]string{c.Module, name}] && l.in.Modules.Resolve(file, c.Module).Package() {
			v = value{kind: external, module: c.Module, name: name}
		}
		if v.kind == unknown {
			continue
		}
		if found.kind != unknown {
			return value{}
		}
		found = v
	}
	return found
}

func (l *linker) binding(b typescript.ExportBinding, module, export string) value {
	switch {
	case b.Ambiguous:
		return value{}
	case b.External:
		if module == "@trpc/server" && export == "initTRPC" {
			return value{kind: initChain}
		}
		return value{kind: external, module: module, name: export}
	case b.File == "":
		return value{}
	case b.Namespace:
		return value{kind: namespace, file: b.File}
	}
	parts := strings.Split(b.Name, ".")
	v := l.resolve(b.File, 0, parts[0])
	for _, p := range parts[1:] {
		v = l.member(v, p)
	}
	return v
}

// builderSteps are the builder methods that return a builder.
var builderSteps = map[string]bool{"use": true, "input": true, "output": true, "meta": true, "concat": true, "unstable_concat": true, "experimental_caller": true}

var procedureKinds = map[string]bool{"query": true, "mutation": true, "subscription": true}

// member reads a property of a value.
func (l *linker) member(v value, name string) value {
	if v.promise {
		return value{}
	}
	switch v.kind {
	case external:
		if v.name == "*" || v.name == "default" {
			if v.module == "@trpc/server" && name == "initTRPC" {
				return value{kind: initChain}
			}
			return value{kind: external, module: v.module, name: name}
		}
	case namespace:
		return l.binding(l.in.Modules.Export(v.file, name), "", "")
	case initChain:
		if v.name == "" {
			return value{kind: initChain, name: name}
		}
	case builderRoot:
		switch name {
		case "router", "mergeRouters", "createCallerFactory":
			return value{kind: rootMember, name: name, root: v.root}
		case "procedure":
			return value{kind: builder, root: v.root}
		case "middleware":
			return value{kind: rootMember, name: name, root: v.root}
		}
	case builder:
		return value{kind: builderMember, name: name, root: v.root, steps: v.steps, others: v.others, unsure: v.unsure}
	case middlewareValue:
		if name == "unstable_pipe" {
			return value{kind: middlewareMember, name: name, root: v.root, steps: v.steps}
		}
	case routerValue:
		if name == "createCaller" {
			return value{kind: routerCaller, router: v.router}
		}
		if v.router.refused != "" || v.router.open {
			return value{}
		}
		for _, e := range v.router.entries {
			if e.key == name && !e.nested {
				return l.entryValue(e)
			}
		}
	case client:
		if v.form == formUtils && len(v.path) == 0 && name == "client" {
			return value{kind: client, form: formVanilla, client: v.client}
		}
		v.path = append(append([]string(nil), v.path...), name)
		return v
	case contextHooks:
		if name == "useTRPC" || name == "useTRPCClient" {
			return value{kind: hookOf, name: name, client: v.client}
		}
	case hydration:
		if name == "trpc" {
			return value{kind: client, form: formHydrated, client: v.client}
		}
	case record:
		// Builders and the functions that make them, kept in one object.
		if out := l.recordMember(v, name); out.kind == builder || out.kind == function {
			return out
		}
	}
	return value{}
}

// call reads the result of a call.
func (l *linker) call(file string, scope int, e facts.RouteExpr) value {
	if e.Object == nil {
		return value{}
	}
	callee := *e.Object
	// The grammar attaches await to the callee of a call with type
	// arguments.
	awaited := callee.Kind == "await_expression"
	if awaited {
		if callee.Object == nil {
			return value{}
		}
		callee = *callee.Object
	}
	v := l.result(l.eval(file, scope, callee), file, scope, e)
	if awaited {
		v.promise = false
	}
	return v
}

func (l *linker) result(v value, file string, scope int, e facts.RouteExpr) value {
	if v.promise {
		return value{}
	}
	switch v.kind {
	case external:
		return l.packageCall(v, file, scope, e)
	case initChain:
		switch v.name {
		case "context", "meta":
			return value{kind: initChain}
		case "create":
			r := &root{version: l.version(file), separator: "."}
			if !r.version.read {
				return value{}
			}
			if len(e.Args) > 0 {
				if s, ok := e.Args[0].Properties()["pathSeparator"]; ok && s.Kind == "literal" && s.Name != "" {
					r.separator = s.Name
				}
			}
			return value{kind: builderRoot, root: r}
		}
	case rootMember:
		switch v.name {
		case "router":
			return value{kind: routerValue, router: l.literal(file, scope, e, v.root)}
		case "mergeRouters":
			return value{kind: routerValue, router: l.merged(file, scope, e, v.root)}
		case "middleware":
			if len(e.Args) == 1 {
				return value{kind: middlewareValue, root: v.root, steps: l.step(file, scope, e.Args[0])}
			}
		case "createCallerFactory":
			if len(e.Args) == 1 {
				if r := l.eval(file, scope, e.Args[0]); r.kind == routerValue {
					return value{kind: callerFactory, router: r.router}
				}
			}
		}
	case builderMember:
		if builderSteps[v.name] {
			out := value{kind: builder, root: v.root, steps: v.steps, others: v.others, unsure: v.unsure}
			switch v.name {
			case "use":
				for _, a := range e.Args {
					out = out.then(value{steps: l.step(file, scope, a)})
				}
			case "concat", "unstable_concat":
				for _, a := range e.Args {
					if o := l.eval(file, scope, a); o.kind == builder && !o.promise {
						out = out.then(o)
						continue
					}
					out = out.then(value{steps: []logincheck.ProcedureStep{{Name: stepName(a), File: file, Line: l.spanAt(file, a.Offset, end(a)).StartLine, Expression: a, Scope: scope, Unread: true}}})
				}
			}
			return out
		}
		if procedureKinds[v.name] {
			p := &procedure{file: file, end: end(e), kind: v.name, root: v.root, scope: scope, steps: v.steps, others: v.others, unsure: v.unsure}
			if len(e.Args) > 0 {
				p.resolver = &e.Args[0]
			}
			// The value keeps the steps of this call's builder: place may give
			// the procedure that an earlier call made.
			return value{kind: procedureValue, procedure: l.place(p), made: l.frameID(), steps: p.steps, others: p.others, unsure: p.unsure}
		}
	case middlewareMember:
		steps := slices.Clone(v.steps)
		for _, a := range e.Args {
			steps = append(steps, l.step(file, scope, a)...)
		}
		return value{kind: middlewareValue, root: v.root, steps: steps}
	case routerCaller, callerFactory:
		return value{kind: client, form: formCaller, client: &clientValue{router: v.router}}
	case hookOf:
		if v.name == "useTRPC" {
			return value{kind: client, form: formOptions, client: v.client}
		}
		return value{kind: client, form: formVanilla, client: v.client}
	case client:
		if v.form == formHook && len(v.path) == 1 && !v.dynamic && (v.path[0] == "useUtils" || v.path[0] == "useContext") {
			return value{kind: client, form: formUtils, client: v.client}
		}
	case function:
		return l.returned(v.fn, file, scope, e)
	}
	return value{}
}

// maxFrames bounds calls inside calls.
const maxFrames = 8

// returned reads what the call e of a function gives: its only return, or a
// procedure builder when every return is one (rows TR-K6 and TR-C9). A
// procedure is the call's own: each call makes a new one.
func (l *linker) returned(f *functionValue, file string, scope int, e facts.RouteExpr) value {
	inner := &frame{id: fmt.Sprintf("%s:%d%s", file, end(e), l.frameID()), file: f.file, scope: f.scope, params: map[string]value{}}
	if l.frame != nil {
		inner.depth = l.frame.depth + 1
	}
	if inner.depth > maxFrames {
		return value{}
	}
	for i, p := range l.in.TypeScript[f.file].Routes.Scopes[f.scope].Params {
		if p.Name != "" && !p.Default && !p.Rest && i < len(e.Args) {
			inner.params[p.Name] = l.eval(file, scope, e.Args[i])
		}
	}
	var out value
	for i, r := range f.returns {
		v := l.within(inner, func() value { return l.eval(f.file, f.scope, r) })
		if v.kind == unknown || v.promise && len(f.returns) > 1 || i > 0 && (v.kind != builder || out.kind != builder) {
			return value{}
		}
		if i > 0 {
			v = out.also(v)
		}
		out = v
	}
	switch out.kind {
	case builder, routerValue, record:
		tag("TR-K6")
	case procedureValue:
		tag("TR-K6")
		p := *out.procedure
		p.steps, p.others, p.unsure = out.steps, out.others, out.unsure
		p.resolver, p.within = l.passedResolver(f, out.procedure, e.Args), l.withinHelper(f, out.procedure, file, scope, e.Args)
		p.file, p.end, p.scope = file, end(e), scope
		p.identity, p.key, p.paths = "", "", nil
		out.procedure, out.made = l.place(&p), l.frameID()
	case client:
		tag("TR-C9")
	}
	// An await of the result also awaits a promise the function returns.
	out.promise = out.promise || f.async
	return out
}

// place keeps one procedure for each place of the source, so a router literal
// that several calls of a function make has one node for each of its
// procedures.
func (l *linker) place(p *procedure) *procedure {
	key := fmt.Sprintf("%s:%d %s", p.file, p.end, p.kind)
	if known := l.places[key]; known != nil {
		// Two calls of a function may give the procedure another builder.
		more := false
		known.steps, known.others, more = distinct(slices.Concat([][]logincheck.ProcedureStep{known.steps}, known.others, [][]logincheck.ProcedureStep{p.steps}, p.others))
		known.unsure = known.unsure || p.unsure || more
		return known
	}
	l.places[key] = p
	return p
}

// withinHelper is the function that the procedure p of the helper f runs,
// written in f, with what this call of f gives the names it reads. nil when p
// runs one of the arguments itself.
func (l *linker) withinHelper(f *functionValue, p *procedure, file string, scope int, args []facts.RouteExpr) *logincheck.Within {
	given := map[string]logincheck.Argument{}
	for i, param := range l.in.TypeScript[f.file].Routes.Scopes[f.scope].Params {
		if param.Name != "" && !param.Default && !param.Rest && i < len(args) {
			given[param.Name] = logincheck.Argument{File: file, Scope: scope, Expression: args[i]}
		}
	}
	if p.within != nil {
		// f hands its own parameters on to another helper.
		w := *p.within
		w.Arguments = map[string]logincheck.Argument{}
		for name, a := range p.within.Arguments {
			if e := a.Expression; e.Kind == "identifier" && a.File == f.file {
				if _, at, ok := clients.Binding(l.in.TypeScript, a.File, a.Scope, e.Name); ok && at == f.scope {
					a = given[e.Name]
				}
			}
			w.Arguments[name] = a
		}
		return &w
	}
	if r := p.resolver; r != nil && isFunction(*r) && p.file == f.file {
		return &logincheck.Within{File: f.file, Scope: p.scope, Expression: *r, Arguments: given}
	}
	return nil
}

// passedResolver is the argument that the procedure p of the function f runs:
// the one p's resolver names, or the only function argument that p's resolver
// calls by name. nil when the function does something else with its arguments.
func (l *linker) passedResolver(f *functionValue, p *procedure, args []facts.RouteExpr) *facts.RouteExpr {
	r := p.resolver
	if r == nil || p.file != f.file {
		return nil
	}
	parameter := func(scope int, name string) bool {
		_, at, ok := clients.Binding(l.in.TypeScript, f.file, scope, name)
		return ok && at == f.scope
	}
	var called *facts.RouteExpr
	for i, param := range l.in.TypeScript[f.file].Routes.Scopes[f.scope].Params {
		if param.Name == "" || param.Default || param.Rest || i >= len(args) {
			continue
		}
		if r.Kind == "identifier" {
			if r.Name == param.Name && parameter(p.scope, r.Name) {
				return &args[i]
			}
			continue
		}
		if !isFunction(*r) || !isFunction(args[i]) && args[i].Kind != "identifier" {
			continue
		}
		for _, c := range l.in.TypeScript[f.file].Routes.Clients {
			e := c.Expression
			if e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "identifier" && e.Object.Name == param.Name &&
				e.Offset >= r.Offset && end(e) <= end(*r) && parameter(c.Scope, param.Name) {
				if called != nil {
					return nil
				}
				called = &args[i]
				break
			}
		}
	}
	return called
}

// parameter reports the name of a function's parameter that is read outside
// a call of the function, where it has no value yet.
func (l *linker) parameter(file string, scope int, e facts.RouteExpr) bool {
	if l.frame != nil || e.Kind != "identifier" {
		return false
	}
	b, _, ok := clients.Binding(l.in.TypeScript, file, scope, e.Name)
	return ok && b.Value.Kind == "parameter"
}

// lazyLoader is the loader of lazy() in the two forms row TR-K5 reads.
var lazyLoader = regexp.MustCompile(`^(?:async)?\(\)=>import\((?:"([^"\\]+)"|'([^'\\]+)')\)(?:\.then\(\(?([A-Za-z_$][\w$]*)\)?=>([A-Za-z_$][\w$]*)\.([A-Za-z_$][\w$]*)\))?$`)

// clientMakers are the functions of the tRPC packages that make a client,
// with the form of what they return (row TR-C1).
var clientMakers = map[[2]string]string{
	{"@trpc/client", "createTRPCClient"}:                     formVanilla,
	{"@trpc/client", "createTRPCProxyClient"}:                formVanilla,
	{"@trpc/react-query", "createTRPCClient"}:                formVanilla,
	{"@trpc/react-query", "createTRPCProxyClient"}:           formVanilla,
	{"@trpc/react-query", "createTRPCReact"}:                 formHook,
	{"@trpc/react-query", "createTRPCQueryUtils"}:            formUtils,
	{"@trpc/next", "createTRPCNext"}:                         formHook,
	{"@trpc/tanstack-react-query", "createTRPCOptionsProxy"}: formOptions,
	{"@trpc/react-query/server", "createServerSideHelpers"}:  formUtils,
	{"@trpc/react-query/server", "createProxySSGHelpers"}:    formUtils,
	{"@trpc/react-query/ssg", "createProxySSGHelpers"}:       formUtils,
}

// packageFunctions are the functions of the tRPC packages that the rows read
// by name, which is what an `export * from "@trpc/client"` of the repository
// is known to pass on.
var packageFunctions = func() map[[2]string]bool {
	out := map[[2]string]bool{
		{"@trpc/tanstack-react-query", "createTRPCContext"}: true,
		{"@trpc/react-query/rsc", "createHydrationHelpers"}: true,
		{"@trpc/server", "initTRPC"}:                        true,
		{"@trpc/server", "lazy"}:                            true,
		{"@trpc/client", "routerType"}:                      true,
	}
	for name := range clientMakers {
		out[name] = true
	}
	return out
}()

// packageCall reads a call of a tRPC package's function.
func (l *linker) packageCall(v value, file string, scope int, e facts.RouteExpr) value {
	name := [2]string{v.module, v.name}
	if form := clientMakers[name]; form != "" {
		return value{kind: client, form: form, client: l.clientOf(file, scope, e)}
	}
	switch name {
	case [2]string{"@trpc/tanstack-react-query", "createTRPCContext"}:
		return value{kind: contextHooks, client: l.clientOf(file, scope, e)}
	case [2]string{"@trpc/react-query/rsc", "createHydrationHelpers"}:
		if len(e.Args) > 0 {
			if c := l.eval(file, scope, e.Args[0]); c.kind == client && c.form == formCaller && len(c.path) == 0 && !c.promise {
				tag("TR-C7")
				return value{kind: hydration, client: c.client}
			}
		}
		return value{kind: hydration, client: l.clientOf(file, scope, e)}
	case [2]string{"@trpc/server", "lazy"}:
		return l.lazy(file, e)
	case [2]string{"@trpc/client", "createTRPCUntypedClient"}:
		tag("TR-U2")
	}
	return value{}
}

// clientOf finds the router a client is made for: the router or the client
// passed to it, else its first type argument.
func (l *linker) clientOf(file string, scope int, e facts.RouteExpr) *clientValue {
	if len(e.Args) > 0 && !e.Args[0].Spread() {
		p := e.Args[0].Properties()
		if r, ok := p["router"]; ok {
			if t := l.routerTypeArgument(file, scope, r); t != nil {
				tag("TR-C1")
				return l.typedClient(file, *t)
			}
			if v := l.eval(file, scope, r); v.kind == routerValue {
				tag("TR-C7")
				return &clientValue{router: v.router}
			}
		}
		if c, ok := p["client"]; ok {
			if v := l.eval(file, scope, c); v.kind == client && v.form == formVanilla && len(v.path) == 0 && v.client.router != nil {
				tag("TR-C7")
				return v.client
			}
		}
	}
	tag("TR-C1")
	f := l.in.TypeScript[file]
	if f.TRPC == nil {
		return &clientValue{}
	}
	if args := f.TRPC.TypeArgs[end(e)]; len(args) > 0 {
		return l.typedClient(file, args[0])
	}
	return &clientValue{}
}

// routerTypeArgument is R in `router: routerType<R>()`, which hands a client
// the type of its router (row TR-C1).
func (l *linker) routerTypeArgument(file string, scope int, e facts.RouteExpr) *facts.TRPCType {
	s := l.in.TypeScript[file].TRPC
	if e.Kind != "call_expression" || e.Object == nil || s == nil || len(s.TypeArgs[end(e)]) == 0 {
		return nil
	}
	if v := l.eval(file, scope, *e.Object); v.kind != external || v.module != "@trpc/client" || v.name != "routerType" {
		return nil
	}
	return &s.TypeArgs[end(e)][0]
}

// lazy reads lazy(() => import("...")) (row TR-K5).
func (l *linker) lazy(file string, e facts.RouteExpr) value {
	if len(e.Args) != 1 {
		return value{}
	}
	m := lazyLoader.FindStringSubmatch(clients.Compact(e.Args[0].Text))
	if m == nil || m[3] != m[4] {
		return value{}
	}
	module := m[1] + m[2]
	if m[5] != "" {
		if v := l.imported(file, module, m[5]); v.kind == routerValue {
			tag("TR-K5")
			v.lazy = true
			return v
		}
		return value{}
	}
	target := l.in.Modules.Resolve(file, module)
	if target.File == "" {
		return value{}
	}
	f := l.in.TypeScript[target.File]
	if f.Routes == nil || len(f.Routes.Exports) != 1 {
		return value{}
	}
	for _, c := range f.ExportClauses {
		if !c.TypeOnly && (c.Star || c.Module != "") {
			return value{}
		}
	}
	for name := range f.Routes.Exports {
		if v := l.binding(l.in.Modules.Export(target.File, name), "", ""); v.kind == routerValue {
			tag("TR-K5")
			v.lazy = true
			return v
		}
	}
	return value{}
}

// literal reads t.router({...}) (rows TR-K1 to TR-K4, TR-P1 to TR-P3).
func (l *linker) literal(file string, scope int, e facts.RouteExpr, t *root) *router {
	key := fmt.Sprintf("%s:%d", file, end(e)) + l.frameID()
	if r := l.routers[key]; r != nil {
		return r
	}
	r := &router{file: file, end: end(e), key: key, root: t}
	l.routers[key] = r
	tag("TR-K1")
	if len(e.Args) == 1 {
		if v := l.eval(file, scope, e.Args[0]); v.kind == record && !v.promise {
			r.entries, r.open = l.entries(r, v, true)
			return r
		}
	}
	r.refused = "its entries are not written as an object literal"
	if len(e.Args) == 1 && l.parameter(file, scope, e.Args[0]) {
		return r
	}
	l.diagnose(file, "trpc_router_unproven", "info", l.callSpan(file, e), "The entries of this router are not written as an object literal, so its procedures are not read.")
	return r
}

// property is one member of an object literal in source order: a key with
// its value, or a spread; neither for a computed key, a method or an
// accessor.
type property struct {
	key    string
	value  facts.RouteExpr
	spread *facts.RouteExpr
}

// members lists an object literal's members. The two ways the cache keeps a
// literal differ: a call's own record has every member in order, a binding's
// value has the last value of each key. ok is false when the order of a
// binding's members cannot be told.
func members(object facts.RouteExpr) (out []property, ok bool) {
	if list := object.Keywords(); list != nil {
		for _, k := range list {
			switch {
			case k.Name != "":
				out = append(out, property{key: k.Name, value: object.Properties()[k.Name]})
			case k.Value.Kind == "spread_element" && len(k.Value.Parts()) == 1:
				out = append(out, property{spread: &k.Value.Parts()[0]})
			default:
				out = append(out, property{})
			}
		}
		return out, true
	}
	if accessor.MatchString(object.Text) {
		return nil, false
	}
	type placed struct {
		at int
		p  property
	}
	var list []placed
	unplaced := false
	for k, v := range object.Properties() {
		switch {
		case strings.HasPrefix(k, "["), v.Kind == "method_definition":
			list = append(list, placed{v.Offset, property{}})
		default:
			unplaced = unplaced || v.Offset == 0
			list = append(list, placed{v.Offset, property{key: k, value: v}})
		}
	}
	for i := range object.Args {
		if a := object.Args[i]; a.Kind == "spread_element" {
			list = append(list, placed{a.Offset, property{spread: a.Object}})
		}
	}
	if unplaced && object.Spread() {
		return nil, false
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].at != list[j].at {
			return list[i].at < list[j].at
		}
		return list[i].p.key < list[j].p.key
	})
	for _, x := range list {
		out = append(out, x.p)
	}
	return out, true
}

// accessor finds what a binding's value does not keep: a getter or setter.
var accessor = regexp.MustCompile(`(?m)(^|[{,])\s*(static\s+)?(get|set)\s+[\w$"'\[]`)

// entries reads the entries a record gives a router. A spread of another
// record that is read adds its entries; any other spread, a computed key, a
// method or an accessor may add or replace keys (open): only the keys
// written after the last of them are certain.
func (l *linker) entries(r *router, v value, top bool) (out []entry, open bool) {
	file, scope, object := v.file, v.scope, v.object
	where := l.spanAt(file, object.Offset, end(object))
	put := func(e entry) {
		out = append(slices.DeleteFunc(out, func(x entry) bool { return x.key == e.key }), e)
	}
	unread := func() {
		open = true
		for i := range out {
			out[i].uncertain = true
		}
	}
	list, ok := members(object)
	if !ok {
		unread()
	}
	written := map[string]bool{}
	for _, p := range list {
		if p.key == "" {
			if p.spread != nil {
				s := l.within(v.frame, func() value { return l.eval(file, scope, *p.spread) })
				if s.kind == record && !s.promise && len(l.spreading) < maxFrames {
					l.spreading = append(l.spreading, object.Offset)
					more, moreOpen := l.entries(r, s, top)
					l.spreading = l.spreading[:len(l.spreading)-1]
					if moreOpen {
						unread()
					}
					for _, e := range more {
						put(e)
					}
					continue
				}
			}
			unread()
			continue
		}
		if written[p.key] {
			tag("TR-P1")
			l.diagnose(file, "trpc_duplicate_key", "warning", l.valueSpan(file, p.value), fmt.Sprintf("The key %s is written twice in this router. JavaScript keeps the last one.", p.key))
		}
		written[p.key] = true
		if top && (p.key == "then" || r.root.version.major >= 11 && (p.key == "call" || p.key == "apply")) {
			tag("TR-P2")
			r.refused = "it uses the reserved key " + p.key
			l.diagnose(file, "trpc_reserved_key", "warning", l.valueSpan(file, p.value), fmt.Sprintf("tRPC refuses the key %s in a router and stops when the server starts.", p.key))
		}
		if r.root.separator != "." && strings.Contains(p.key, r.root.separator) {
			tag("TR-P3")
			r.refused = "a key contains the path separator"
			l.diagnose(file, "trpc_separator_key", "warning", l.valueSpan(file, p.value), fmt.Sprintf("The key %s contains the path separator %q, so tRPC stops when the server starts.", p.key, r.root.separator))
		}
		item := entry{key: p.key, expr: p.value, file: file, scope: scope, frame: v.frame, span: l.valueSpan(file, p.value)}
		if n := l.entryValue(item); n.kind == record && !n.promise && len(l.spreading) < maxFrames {
			tag("TR-K3")
			if r.root.version.major < 11 {
				r.refused = "tRPC 10 reads no nested objects"
				l.diagnose(file, "trpc_router_unproven", "info", item.span, fmt.Sprintf("The key %s holds a plain object. tRPC 10 accepts only procedures and routers here, so this router is not read.", p.key))
			}
			item.nested = true
			l.spreading = append(l.spreading, object.Offset)
			item.record, item.open = l.entries(r, n, false)
			l.spreading = l.spreading[:len(l.spreading)-1]
		}
		put(item)
	}
	if open {
		l.diagnose(file, "trpc_router_unproven", "info", where, "This router has a spread, a computed key or a method that is not read, so it may have more procedures.")
	}
	return out, open
}

// valueSpan is the whole property a value is written in.
func (l *linker) valueSpan(file string, v facts.RouteExpr) contract.Span {
	if s := v.Span(); s != nil {
		return *s
	}
	return l.spanAt(file, v.Offset, end(v))
}

// merged reads t.mergeRouters(a, b) (row TR-K7).
func (l *linker) merged(file string, scope int, e facts.RouteExpr, t *root) *router {
	key := fmt.Sprintf("%s:%d", file, end(e)) + l.frameID()
	if r := l.routers[key]; r != nil {
		return r
	}
	r := &router{file: file, end: end(e), key: key, root: t}
	l.routers[key] = r
	tag("TR-K7")
	from := map[string]entry{}
	for _, a := range e.Args {
		v := l.eval(file, scope, a)
		if v.kind != routerValue || v.router.refused != "" {
			r.refused = "one of the merged routers is not read"
			if !l.parameter(file, scope, a) {
				l.diagnose(file, "trpc_router_unproven", "info", l.callSpan(file, e), fmt.Sprintf("%s is not read as a router, so the merged router is not read.", clients.Compact(a.Text)))
			}
			return r
		}
		for _, item := range v.router.entries {
			first, again := from[item.key]
			if !again {
				from[item.key] = item
				r.entries = append(r.entries, item)
				continue
			}
			// tRPC accepts the same procedure from two routers and
			// refuses two different values.
			one, two := l.entryValue(first), l.entryValue(item)
			switch {
			case first.uncertain || item.uncertain || one.kind == unknown || two.kind == unknown:
				r.refused = "a key of two merged routers repeats"
				l.diagnose(file, "trpc_router_unproven", "info", l.callSpan(file, e), fmt.Sprintf("Two of the merged routers have the key %s and one of its values is not read, so the merged router is not read.", item.key))
				return r
			case one.kind != procedureValue || two.kind != procedureValue || one.procedure != two.procedure || one.made != two.made:
				tag("TR-P1")
				r.refused = "a key of two merged routers repeats"
				l.diagnose(file, "trpc_duplicate_key", "warning", l.callSpan(file, e), fmt.Sprintf("Two of the merged routers have the key %s, so tRPC stops when the server starts.", item.key))
				return r
			}
		}
		r.open = r.open || v.router.open
		r.inputs = append(r.inputs, v.router)
	}
	return r
}

// flatten composes the paths of a router's procedures (row TR-K4).
func (l *linker) flatten(r *router) *flat {
	if r.flat != nil {
		return r.flat
	}
	if l.flattening[r] {
		return &flat{unread: []string{""}}
	}
	l.flattening[r] = true
	out := &flat{procedures: map[string]*procedure{}, builders: map[string]logincheck.Builders{}, mounted: map[*router]bool{}}
	broken := false
	set := func(path string, p *procedure, b logincheck.Builders, at entry) {
		if _, again := out.procedures[path]; again {
			tag("TR-P1")
			broken = true
			l.diagnose(at.file, "trpc_duplicate_key", "warning", at.span, fmt.Sprintf("Two procedures have the path %s, so tRPC stops when the server starts.", path))
			return
		}
		out.procedures[path], out.builders[path] = p, b
	}
	var add func(prefix string, entries []entry)
	add = func(prefix string, entries []entry) {
		for _, e := range entries {
			path := prefix + e.key
			if e.uncertain {
				out.unread = append(out.unread, path)
				continue
			}
			if e.nested {
				if e.open {
					out.unread = append(out.unread, path)
				}
				add(path+".", e.record)
				continue
			}
			switch v := l.entryValue(e); {
			case v.kind == procedureValue && !v.promise:
				set(path, v.procedure, logincheck.Builders{Steps: v.steps, Others: v.others, Unsure: v.unsure}, e)
			case v.kind == routerValue && !v.promise:
				tag("TR-K4")
				child := l.mountable(v.router)
				if v.lazy {
					// The router that lazy() loads brings its own lazy
					// routers along, in every release of tRPC 11.
					child = l.flatten(v.router)
				}
				for _, p := range child.loaded {
					out.loaded = append(out.loaded, path+"."+p)
				}
				if v.lazy {
					out.loaded = append(out.loaded, path)
				}
				out.mounted[v.router] = true
				for m := range child.mounted {
					out.mounted[m] = true
				}
				for _, k := range sortedPaths(child.procedures) {
					set(path+"."+k, child.procedures[k], child.builders[k], e)
				}
				for _, u := range child.unread {
					if u == "" {
						out.unread = append(out.unread, path)
					} else {
						out.unread = append(out.unread, path+"."+u)
					}
				}
			default:
				out.unread = append(out.unread, path)
			}
		}
	}
	for _, i := range r.inputs {
		out.mounted[i] = true
	}
	if r.refused != "" {
		out.unread = []string{""}
	} else {
		if r.open {
			out.unread = append(out.unread, "")
		}
		add("", r.entries)
	}
	if len(r.inputs) > 0 && !r.root.version.nestsLazy && len(out.loaded) > 0 {
		// The entries of the merged routers keep no lazy router either.
		merged := out.loaded
		out.loaded = nil
		for path := range out.procedures {
			if slices.ContainsFunc(merged, func(prefix string) bool { return within(prefix, path) }) {
				delete(out.procedures, path)
			}
		}
		out.unread = append(out.unread, merged...)
	}
	if broken {
		// The server never starts: no path of the router is claimed.
		out.procedures, out.unread = map[string]*procedure{}, []string{""}
	}
	delete(l.flattening, r)
	r.flat = out
	return out
}

// mountable is flatten for a router below another one: a release that drops
// lazy routers there leaves their paths unread.
func (l *linker) mountable(r *router) *flat {
	f := l.flatten(r)
	if len(f.loaded) == 0 || r.root.version.nestsLazy {
		return f
	}
	out := &flat{procedures: map[string]*procedure{}, unread: append(append([]string(nil), f.unread...), f.loaded...), mounted: f.mounted}
	for path, p := range f.procedures {
		if !slices.ContainsFunc(f.loaded, func(prefix string) bool { return within(prefix, path) }) {
			out.procedures[path] = p
		}
	}
	return out
}

func sortedPaths(m map[string]*procedure) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (l *linker) callSpan(file string, e facts.RouteExpr) contract.Span {
	if c := l.index(file).ending[end(e)]; c != nil {
		return c.Span
	}
	return l.spanAt(file, e.Offset, end(e))
}

// spanAt converts byte offsets of a file to a source span.
func (l *linker) spanAt(file string, from, to int) contract.Span {
	source := l.in.Sources[file]
	if from < 0 || to > len(source) || from > to {
		return contract.Span{StartLine: 1, EndLine: 1}
	}
	position := func(at int) (line, column int) {
		text := source[:at]
		line = 1 + strings.Count(string(text), "\n")
		return line, at - (strings.LastIndex(string(text), "\n") + 1)
	}
	var s contract.Span
	s.StartLine, s.StartColumn = position(from)
	s.EndLine, s.EndColumn = position(to)
	return s
}
