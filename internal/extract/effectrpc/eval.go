package effectrpc

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// place is an argument of a call.
type place struct {
	call  *facts.ClientCall
	index int
}

// fileIndex finds a file's calls and declared names.
type fileIndex struct {
	effect *facts.EffectSyntax
	// ending maps the offset a call ends at to the call (every call ends at
	// its own closing parenthesis); starting lists the calls that start at
	// an offset.
	ending   map[int]*facts.ClientCall
	starting map[int][]*facts.ClientCall
	// functions maps the start of a function to the argument it is, steps
	// the end of a call to the argument of .pipe(...) it is, scopes the
	// start of a function to its scope.
	functions map[int]place
	steps     map[int]place
	scopes    map[int]int
	// signatures are the functions by their scope.
	signatures map[int]signature
	typed      map[string]facts.EffectType
	// inner are the type names that a function declares.
	inner map[string]bool
	keyed map[string][]facts.EffectKeyed
	// arguments maps the end of a call to the argument it is.
	arguments map[int]place
	parts     map[string]facts.EffectPart
	classes   map[string]facts.RouteExpr
}

// signature is where a function starts and its parameters.
type signature struct {
	start  int
	params []facts.RouteParam
}

// lexical finds the binding of a name that a scope sees, and the scope that
// declares it. The parameters of a generator function expression are found in
// the scope of its body.
func (l *linker) lexical(file string, scope int, name string) (facts.RouteBinding, int, bool) {
	r := l.in.TypeScript[file].Routes
	if r == nil {
		return facts.RouteBinding{}, 0, false
	}
	x := l.index(file)
	for at := scope; at >= 0 && at < len(r.Scopes); at = r.Scopes[at].Parent {
		if b, ok := r.Scopes[at].Bindings[name]; ok {
			return b, at, true
		}
		if !r.Scopes[at].Function {
			if i, _ := parameterOf(x.signatures[at].params, name); i >= 0 {
				return facts.RouteBinding{Value: facts.RouteExpr{Kind: "parameter"}}, at, true
			}
		}
	}
	return facts.RouteBinding{}, 0, false
}

func scoped(scope int, name string) string { return fmt.Sprintf("%d %s", scope, name) }

func end(e facts.RouteExpr) int { return e.Offset + len(e.Text) }

func isFunction(e facts.RouteExpr) bool {
	return e.Kind == "arrow_function" || e.Kind == "function_expression" || e.Kind == "generator_function"
}

func (l *linker) index(file string) *fileIndex {
	if x := l.indexes[file]; x != nil {
		return x
	}
	x := &fileIndex{effect: &facts.EffectSyntax{}, ending: map[int]*facts.ClientCall{}, starting: map[int][]*facts.ClientCall{}, functions: map[int]place{}, steps: map[int]place{},
		scopes: map[int]int{}, typed: map[string]facts.EffectType{}, inner: map[string]bool{}, keyed: map[string][]facts.EffectKeyed{}, classes: map[string]facts.RouteExpr{}}
	l.indexes[file] = x
	r := l.in.TypeScript[file].Routes
	if r == nil {
		return x
	}
	if r.Effect != nil {
		x.effect = r.Effect
	}
	for i := range r.Clients {
		c := &r.Clients[i]
		e := c.Expression
		if e.Kind != "call_expression" {
			continue
		}
		x.ending[end(e)] = c
		x.starting[e.Offset] = append(x.starting[e.Offset], c)
		pipe := e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Name == "pipe"
		for i, a := range e.Args {
			if isFunction(a) {
				x.functions[a.Offset] = place{c, i}
			} else if pipe && a.Kind == "call_expression" {
				x.steps[end(a)] = place{c, i}
			}
		}
	}
	x.signatures = map[int]signature{}
	for i, s := range r.Scopes {
		if s.Function {
			x.scopes[s.Start], x.signatures[i] = i, signature{s.Start, s.Params}
		}
	}
	for start, g := range x.effect.Generators {
		x.scopes[start], x.signatures[g.Scope] = g.Scope, signature{start, g.Params}
	}
	for _, c := range r.Classes {
		if c.Name != "" && c.Extends.Kind != "" {
			x.classes[c.Name] = c.Extends
		}
	}
	for name, e := range x.effect.Supers {
		x.classes[name] = e
	}
	for _, t := range x.effect.Typed {
		x.typed[scoped(t.Scope, t.Name)] = t.Type
	}
	for _, name := range x.effect.Inner {
		x.inner[name] = true
	}
	x.parts = map[string]facts.EffectPart{}
	for _, p := range x.effect.Parts {
		x.parts[scoped(p.Scope, p.Name)] = p
	}
	for _, k := range x.effect.Keyed {
		x.keyed[scoped(k.Scope, k.Name)] = append(x.keyed[scoped(k.Scope, k.Name)], k)
	}
	return x
}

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
		if e.Object == nil || len(e.Parts()) != 1 {
			if chain, ok := rpc.ParseChain(e.Text); ok && chain.Kind != "identifier" {
				return l.eval(file, scope, chain)
			}
			return value{}
		}
		v := l.eval(file, scope, *e.Object)
		if text, _, ok := l.constant(file, scope, e.Parts()[0]); ok {
			return l.member(v, text)
		}
		if v.kind == client {
			v.path, v.dynamic = append(append([]string(nil), v.path...), "*"), true
			return v
		}
	case "non_null_expression", "as_expression", "satisfies_expression":
		if inner, ok := l.unwrap(file, e); ok {
			return l.eval(file, scope, inner)
		}
	case "ternary_expression":
		if l.http && len(e.Args) == 2 {
			return choice(l.eval(file, scope, e.Args[0]), l.eval(file, scope, e.Args[1]))
		}
	case "object":
		return value{kind: object, file: file, scope: scope, expr: e}
	case "arrow_function", "function_expression", "generator_function":
		at, ok := l.index(file).scopes[e.Offset]
		if !ok {
			return value{}
		}
		return value{kind: function, fn: &functionValue{file: file, scope: at, returns: l.index(file).effect.Returns[e.Offset], async: l.in.TypeScript[file].Routes.Scopes[at].Async && e.Kind == "arrow_function"}}
	case "await_expression":
		if e.Object != nil {
			if v := l.eval(file, scope, *e.Object); v.kind == promise {
				return *v.inner
			}
		}
	case "yield_expression":
		if inner, ok := l.yielded(file, e); ok {
			return l.gives(l.eval(file, scope, inner))
		}
	case "call_expression":
		key := fmt.Sprintf("%s:%d", file, end(e))
		if v, ok := l.calls[key]; ok {
			return v
		}
		if l.running[key] || len(l.running) > 200 {
			return value{}
		}
		if c := l.index(file).ending[end(e)]; c != nil {
			e, scope = c.Expression, c.Scope
		}
		l.running[key] = true
		v := l.call(file, scope, e)
		delete(l.running, key)
		l.calls[key] = v
		return v
	}
	return value{}
}

var (
	typeSuffix = regexp.MustCompile(`^\s+(as|satisfies)\s`)
	chainHead  = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\??\.[A-Za-z_$][\w$]*)*`)
	yieldStar  = regexp.MustCompile(`^yield\s*\*\s*`)
)

// unwrap drops a non-null assertion or a type assertion, which change no
// value.
func (l *linker) unwrap(file string, e facts.RouteExpr) (facts.RouteExpr, bool) {
	text := e.Text
	if e.Kind == "non_null_expression" {
		text = strings.TrimRight(strings.TrimSuffix(text, "!"), " \t\r\n")
		if c := l.index(file).ending[e.Offset+len(text)]; c != nil && c.Expression.Offset == e.Offset {
			return c.Expression, true
		}
		return rpc.ParseChain(text)
	}
	if strings.HasPrefix(text, "{") && l.index(file).effect.Objects[e.Offset] != nil {
		return facts.RouteExpr{Kind: "object", Offset: e.Offset, Text: text}, true
	}
	for _, c := range l.index(file).starting[e.Offset] {
		if n := len(c.Expression.Text); n < len(text) && typeSuffix.MatchString(text[n:]) {
			return c.Expression, true
		}
	}
	if head := chainHead.FindString(text); head != "" && typeSuffix.MatchString(text[len(head):]) {
		return rpc.ParseChain(head)
	}
	return facts.RouteExpr{}, false
}

// yielded is the operand of `yield* operand`.
func (l *linker) yielded(file string, e facts.RouteExpr) (facts.RouteExpr, bool) {
	head := yieldStar.FindString(e.Text)
	if head == "" {
		return facts.RouteExpr{}, false
	}
	if c := l.index(file).ending[end(e)]; c != nil && c.Expression.Offset == e.Offset+len(head) {
		return c.Expression, true
	}
	return rpc.ParseChain(e.Text[len(head):])
}

// constant reads the text of a string constant: a literal, a constant, or a
// member of a constant object, also imported. origin names the constant, ""
// for a literal.
func (l *linker) constant(file string, scope int, e facts.RouteExpr) (text, origin string, ok bool) {
	if e.Kind == "literal" {
		return e.Name, "", true
	}
	if e.Kind == "as_expression" || e.Kind == "satisfies_expression" || e.Kind == "non_null_expression" {
		inner, ok := l.unwrap(file, e)
		if !ok {
			return "", "", false
		}
		return l.constant(file, scope, inner)
	}
	var members []string
	head := e
	for head.Kind == "member_expression" && head.Object != nil {
		members = append(members, head.Name)
		head = *head.Object
	}
	if head.Kind != "identifier" {
		return "", "", false
	}
	slices.Reverse(members)
	b, at, found := l.lexical(file, scope, head.Name)
	if !found {
		return "", "", false
	}
	name := head.Name
	switch {
	case b.Module != "":
		x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.External || x.Ambiguous || x.File == "" {
			return "", "", false
		}
		if x.Namespace {
			if len(members) == 0 {
				return "", "", false
			}
			x, members = l.in.Modules.Export(x.File, members[0]), members[1:]
			if x.External || x.Ambiguous || x.Namespace || x.File == "" {
				return "", "", false
			}
		}
		parts := strings.Split(x.Name, ".")
		file, name, members = x.File, parts[0], append(parts[1:], members...)
	case at != 0:
		if b.Mutable || b.Value.Kind != "literal" || len(members) > 0 {
			return "", "", false
		}
		return b.Value.Name, fmt.Sprintf("%s#%d.%s", file, at, name), true
	}
	origin = file + "#" + strings.Join(append([]string{name}, members...), ".")
	if c, ok := l.constants[origin]; ok {
		return c.text, origin, c.ok
	}
	chain := facts.RouteExpr{Kind: "identifier", Name: name, Text: name}
	for _, m := range members {
		object := chain
		chain = facts.RouteExpr{Kind: "member_expression", Name: m, Text: object.Text + "." + m, Object: &object}
	}
	var c constantText
	if values := clients.Evaluate(l.in.TypeScript, l.in.Modules, file, 0, chain); len(values) == 1 && values[0].Known && !values[0].Conditional {
		c = constantText{values[0].Text, true}
	}
	l.constants[origin] = c
	return c.text, origin, c.ok
}

type constantText struct {
	text string
	ok   bool
}

// resolve reads the name name at file and scope.
func (l *linker) resolve(file string, scope int, name string) value {
	b, at, ok := l.lexical(file, scope, name)
	if !ok {
		return value{}
	}
	key := file + " " + scoped(at, name)
	if v, ok := l.names[key]; ok {
		return v
	}
	if l.running[key] {
		return value{}
	}
	l.running[key] = true
	v := l.bound(file, at, name, b)
	if l.http {
		v = l.httpBound(file, at, name, b, v)
	}
	delete(l.running, key)
	l.names[key] = v
	return v
}

// bound reads a binding declared in the scope at.
func (l *linker) bound(file string, at int, name string, b facts.RouteBinding) value {
	x := l.index(file)
	if t, ok := x.typed[scoped(at, name)]; ok {
		if v := l.evalType(file, at, t); v.kind != unknown {
			tag("ER-C6")
			if b.Mutable || b.Module != "" {
				return v.byType()
			}
			// What the value leads back to sees the declared one.
			l.names[file+" "+scoped(at, name)] = v.byType()
			return supported(v, l.held(file, at, name, b))
		}
	}
	return l.held(file, at, name, b)
}

// held reads the value of a binding, whatever its declared type.
func (l *linker) held(file string, at int, name string, b facts.RouteBinding) value {
	x := l.index(file)
	if b.Mutable {
		return value{}
	}
	if b.Module != "" {
		return l.imported(file, b.Module, b.Export)
	}
	identity := fmt.Sprintf("%s#%d.%s", file, at, name)
	if super, ok := x.classes[name]; ok && at == 0 && b.Value.Kind != "function" {
		switch v := l.eval(file, 0, super); v.kind {
		case definition, groupValue, serverPart:
			return v
		case maker:
			return l.service(identity, v, x.effect.Shapes[name], file)
		}
		return value{}
	}
	switch b.Value.Kind {
	case "":
		if p, ok := x.parts[scoped(at, name)]; ok && l.http {
			return l.member(l.eval(file, at, p.Source), p.Key)
		}
		return value{}
	case "function":
		if b.Generator {
			return value{}
		}
		return value{kind: function, fn: &functionValue{name: name, file: file, scope: b.ReturnScope, returns: b.Returns, async: b.Async || l.in.TypeScript[file].Routes.Scopes[b.ReturnScope].Async}}
	case "parameter":
		return l.parameter(file, at, name)
	}
	v := l.eval(file, at, b.Value)
	switch v.kind {
	case maker:
		return l.service(identity, v, nil, file)
	case function:
		if v.fn.name == "" {
			f := *v.fn
			f.name = name
			v.fn = &f
		}
	case object:
		if l.changed(file, at, name) {
			return value{}
		}
	}
	return v
}

// changed reports a constant object that a statement of its file writes to:
// handlers.Save = other.
func (l *linker) changed(file string, at int, name string) bool {
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		if c.Expression.Kind != "config_mutation" {
			continue
		}
		for _, left := range c.Expression.Parts() {
			for left.Object != nil {
				left = *left.Object
			}
			if left.Kind == "identifier" && left.Name == name {
				if _, scope, ok := l.lexical(file, c.Scope, name); ok && scope == at {
					return true
				}
			}
		}
	}
	return false
}

// service records a service class or constant with what its own options and
// type arguments say about its implementation (rows ER-C4 and ER-C6).
func (l *linker) service(identity string, m value, shapes []facts.EffectType, file string) value {
	if _, ok := l.services[identity]; !ok {
		s := &serviceValue{}
		l.services[identity] = s
		if m.expr.Kind == "object" {
			s.accessors = m.expr.Properties()["accessors"].Kind == "true"
			for _, option := range []string{"scoped", "effect", "make", "succeed", "sync"} {
				if e, ok := m.expr.Properties()[option]; ok {
					s.implementations = append(s.implementations, site{m.file, m.scope, e, l.line(m.file, m.expr.Offset), option != "succeed" && option != "sync"})
				}
			}
		}
		if len(shapes) > 0 {
			s.shape, s.shapeFile = &shapes[len(shapes)-1], file
		}
	}
	return value{kind: service, service: identity}
}

// serviceValue is a service: the effects that build it, and its shape when a
// type argument names it.
type serviceValue struct {
	implementations []site
	shape           *facts.EffectType
	shapeFile       string
	// accessors marks a class whose option gives it the members of the
	// service as its own.
	accessors bool
}

type site struct {
	file  string
	scope int
	expr  facts.RouteExpr
	line  int
	// effectful marks an effect that makes the service, not its value.
	effectful bool
}

func (s site) at() string { return fmt.Sprintf("%s:%d", s.file, s.line) }

// line is the line of an offset of a file.
func (l *linker) line(file string, offset int) int {
	source := l.in.Sources[file]
	return 1 + strings.Count(string(source[:min(max(offset, 0), len(source))]), "\n")
}

// shape is the value a service gives: the client every implementation that
// was read agrees on, the object the only one that makes one returns, else what
// its type argument names. Another implementation that is no client of the
// group makes it rest on an assumption (row ER-A3).
func (l *linker) shape(identity string) value {
	s := l.services[identity]
	if s == nil || l.running["shape "+identity] {
		return value{}
	}
	l.running["shape "+identity] = true
	defer delete(l.running, "shape "+identity)
	name := identity[strings.LastIndexAny(identity, "#.")+1:]
	var out value
	var read, other *site
	objects := 0
	for n := range s.implementations {
		i := &s.implementations[n]
		v := l.provided(i)
		switch {
		case v.kind == client && out.kind == client && !out.client.group.same(v.client.group):
			return value{}
		case v.kind == client:
			out, read = v, i
		case v.kind == httpClient && out.kind == httpClient && !out.http.address.same(v.http.address):
			return value{}
		case v.kind == httpClient:
			out, read = v, i
		case v.kind == apiClient && len(s.implementations) == 1:
			out, read = v, i
		case (v.kind == object || v.kind == either) && i.effectful && out.kind != client:
			objects++
			out, read = v, i
		}
	}
	if objects > 1 && (out.kind == object || out.kind == either) {
		return value{}
	}
	for n := range s.implementations {
		i := &s.implementations[n]
		if i != read && (out.kind != client && out.kind != httpClient && out.kind != apiClient || l.provided(i).kind != out.kind) {
			other = i
			break
		}
	}
	switch {
	case out.kind != unknown:
		tag("ER-C4")
		if other != nil {
			tag("ER-A3")
			out = out.resting([]assumption{assumeService(name, read.at(), other.at())})
		}
	case s.shape != nil:
		if out = l.evalType(s.shapeFile, 0, *s.shape); out.kind == unknown {
			return out
		}
		tag("ER-C6")
		if other != nil {
			tag("ER-A3")
			return out.resting([]assumption{assumeTypedService(name, other.at())})
		}
		out = out.byType()
	}
	return out
}

// provided is the value one implementation gives a service.
func (l *linker) provided(i *site) value {
	v := l.eval(i.file, i.scope, i.expr)
	switch {
	case i.effectful:
		return l.gives(v)
	case v.kind == function:
		return l.returned(v.fn)
	}
	return v
}

// imported reads an import binding: a name of an Effect package by the
// module the import names, any other through the module resolver.
func (l *linker) imported(file, module, export string) value {
	if path, nested, ok := libraryName(module, export); ok {
		return value{kind: external, name: path, nested: nested}
	}
	b := l.in.Modules.ImportBinding(file, module, export, "")
	if b.File == "" && !b.Ambiguous && !b.External {
		if target := l.in.Modules.Resolve(file, module); target.File != "" {
			return l.passedOn(target.File, export)
		}
	}
	return l.binding(b)
}

// passedOn reads a name that a module of the repository only has from an
// `export * from "effect/rpc/RpcClient"`: with one star of an Effect package
// and no other of a package, the name is the library's (row ER-L1).
func (l *linker) passedOn(file, name string) value {
	var out value
	for _, c := range l.in.TypeScript[file].ExportClauses {
		if !c.Star || c.Namespace || c.TypeOnly {
			continue
		}
		path, nested, ok := libraryName(c.Module, "*")
		switch {
		case ok && out.kind == unknown:
			out = value{kind: external, name: path + "." + name, nested: nested}
		case ok || l.in.Modules.Resolve(file, c.Module).File == "":
			return value{}
		}
	}
	if out.kind != unknown {
		tag("ER-L1")
	}
	return out
}

func (l *linker) binding(b typescript.ExportBinding) value {
	switch {
	case b.Ambiguous:
		return value{}
	case b.External:
		if path, nested, ok := libraryName(b.File, b.Name); ok {
			return value{kind: external, name: path, nested: nested}
		}
		return value{}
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

// member reads a property of a value.
func (l *linker) member(v value, name string) value {
	switch v.kind {
	case external:
		return value{kind: external, name: v.name + "." + name, nested: v.nested}
	case namespace:
		b := l.in.Modules.Export(v.file, name)
		if b.File == "" && !b.Ambiguous && !b.External {
			return l.passedOn(v.file, name)
		}
		return l.binding(b)
	case service:
		if s := l.services[v.service]; name != "of" && s != nil && s.accessors {
			// The class has each member of the service as an effect.
			inner := l.gives(v)
			if inner = l.member(inner, name); inner.kind == client {
				tag("ER-C4")
				return inner.effect()
			}
			return value{}
		}
		if name == "of" {
			inner := v
			return value{kind: method, name: name, inner: &inner}
		}
	case definition, groupValue, runtime:
		v.expr, v.name = facts.RouteExpr{}, name
		if v.kind == runtime {
			return value{kind: method, name: name}
		}
		inner := v
		return value{kind: method, name: name, inner: &inner}
	case client:
		v.path = append(append([]string(nil), v.path...), name)
		return v
	case passedIn:
		if serverKeepers[name] || name == "middleware" {
			inner := v
			return value{kind: method, name: name, inner: &inner}
		}
	case either:
		all := make([]value, len(v.either))
		for i, one := range v.either {
			all[i] = l.member(one, name)
		}
		return choice(all...)
	case apiClient:
		return v.api.member(name)
	case method:
		if v.inner != nil && v.inner.kind == serverPart {
			return v.inner.server.part(v.name, name)
		}
	case httpClient, serverPart, toolValue, toolkitValue:
		inner := v
		return value{kind: method, name: name, inner: &inner}
	case typed:
		if l.http && v.inner != nil {
			// The type says nothing about an address; the value does.
			if out := l.member(*v.inner, name); out.kind != unknown {
				return out
			}
		}
		if t, ok := v.typ.Props[name]; ok {
			out := l.evalType(v.file, v.scope, t)
			switch {
			case out.kind == unknown:
				return out
			case v.inner != nil:
				out = supported(out, l.member(*v.inner, name))
			default:
				out = out.byType()
			}
			return out.resting(v.assumes)
		}
	case object:
		var out value
		for _, e := range l.index(v.file).effect.Objects[v.expr.Offset] {
			if e.Spread {
				return value{}
			}
			if e.Key == name {
				out = l.eval(v.file, v.scope, e.Value)
			}
		}
		if v.declared {
			out = out.byType()
		}
		return out.resting(v.assumes)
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
	awaited := callee.Kind == "await_expression" && callee.Object != nil
	if awaited {
		callee = *callee.Object
	}
	var v value
	if callee.Kind == "member_expression" && callee.Name == "pipe" && callee.Object != nil {
		v = l.piped(l.eval(file, scope, *callee.Object), file, scope, e.Args)
	} else {
		v = l.result(l.eval(file, scope, callee), file, scope, e)
	}
	if awaited {
		if v.kind != promise {
			return value{}
		}
		return *v.inner
	}
	return v
}

func (l *linker) result(v value, file string, scope int, e facts.RouteExpr) value {
	switch v.kind {
	case external:
		return l.library(v, file, scope, e)
	case method:
		if v.inner == nil {
			return l.run(v.name, file, scope, e)
		}
		if v.inner.kind == httpClient {
			return value{}
		}
		if v.inner.kind == passedIn {
			// endpoint.addError(...) of a function's parameter is still what
			// the caller gives, for the path and the name.
			out := *v.inner
			if v.name == "middleware" && len(e.Args) == 1 {
				h := *out.http
				h.middleware = append(slices.Clone(h.middleware), clients.Compact(e.Args[0].Text))
				out.http = &h
			}
			if v.name == "annotate" && len(e.Args) == 2 && l.eval(file, scope, e.Args[0]).name == enabledWhen {
				h := *out.http
				h.filtered, out.http = true, &h
			}
			return out
		}
		if v.inner.kind == toolValue || v.inner.kind == toolkitValue {
			return l.toolStep(*v.inner, v.name, file, scope, e)
		}
		if v.inner.kind == serverPart {
			return l.serverStep(*v.inner, v.name, file, scope, e)
		}
		if v.inner.kind == service {
			if len(e.Args) != 1 {
				return value{}
			}
			return l.eval(file, scope, e.Args[0])
		}
		if v.inner.kind == definition {
			return l.definitionStep(*v.inner, v.name, file, scope, e)
		}
		return l.groupStep(*v.inner, v.name, file, scope, e)
	case maker:
		// Context.Tag("id")<Self, Shape>() and Effect.Service<Self>()("id",
		// { ... }): the last call has the options.
		if n := len(e.Args); n > 0 && e.Args[n-1].Kind == "object" {
			return value{kind: maker, file: file, scope: scope, expr: e.Args[n-1]}
		}
		return v
	case serverPart:
		if v.server.endpoint != nil && v.server.endpoint.pathless {
			return l.tagged(*v.server.endpoint, file, scope, e.Args)
		}
	case fnMaker:
		return l.effectFunction(file, scope, e.Args)
	case requestMaker:
		if len(e.Args) > 0 {
			return value{kind: httpRequest, http: &httpValue{root: siteOf(file, e)}}
		}
	case httpStep:
		if len(e.Args) == 1 {
			return l.applied(v.step, l.eval(file, scope, e.Args[0]))
		}
	case function:
		if p := l.definitions[fmt.Sprintf("%s:%d", file, end(e))]; p != nil {
			return value{kind: definition, def: p}
		}
		out := l.built(l.returned(v.fn), file, scope, e)
		if l.http {
			args := make([]value, len(e.Args))
			for i, a := range e.Args {
				args[i] = l.eval(file, scope, a)
			}
			out = l.given(v.fn, args, out)
		}
		if v.declared {
			out = out.byType()
		}
		return out.resting(v.assumes)
	}
	return value{}
}

// returned reads what a function gives: its only return (row ER-C7).
func (l *linker) returned(f *functionValue) value {
	if len(f.returns) != 1 {
		return value{}
	}
	v := l.eval(f.file, f.scope, f.returns[0])
	if v.kind == unknown {
		return v
	}
	if v.kind == client || v.kind == effect && v.inner.kind == client {
		tag("ER-C7")
	}
	switch {
	case f.effectful:
		return v.effect()
	case f.async && v.kind != promise:
		return value{kind: promise, inner: &v}
	}
	return v
}

// effectFunction reads Effect.fn(...)(function* ...) and
// Effect.fnUntraced(function* ...).
func (l *linker) effectFunction(file string, scope int, args []facts.RouteExpr) value {
	if len(args) == 0 || !isFunction(args[0]) {
		return value{}
	}
	v := l.eval(file, scope, args[0])
	if v.kind != function {
		return value{}
	}
	f := *v.fn
	f.effectful, f.async = true, false
	for _, step := range args[1:] {
		if !l.keeps(file, scope, step) {
			f.returns = nil
		}
	}
	return value{kind: function, fn: &f}
}

// run reads runSync and runPromise of a runtime or of Effect.
func (l *linker) run(name, file string, scope int, e facts.RouteExpr) value {
	if len(e.Args) == 0 || name != "runSync" && name != "runPromise" {
		return value{}
	}
	v := l.gives(l.eval(file, scope, e.Args[0]))
	if v.kind == unknown {
		return v
	}
	if name == "runPromise" {
		return value{kind: promise, inner: &v}
	}
	return v
}

// keepers are the functions of Effect whose result gives what the effect
// they get gives.
var keepers = map[string]bool{}

func init() {
	for _, name := range strings.Fields(`provide provideService provideServiceEffect provideServices provideContext scoped orDie mapError tap tapError tapErrorCause tapErrorTag tapCause
		withSpan withLogSpan annotateLogs annotateSpans annotateCurrentSpan retry timeout timeoutFail interruptible uninterruptible ensuring onError onExit onInterrupt withRequestCaching withConcurrency`) {
		keepers["effect.Effect."+name] = true
	}
	keepers["effect.Scope.provide"] = true
	keepers["effect.Scope.extend"] = true
}

// services are the constructors of a service.
var makers = map[string]bool{"effect.Effect.Service": true, "effect.Effect.Tag": true, "effect.Context.Tag": true, "effect.Context.GenericTag": true, "effect.Context.Service": true,
	"effect.Context.Reference": true, "effect.ServiceMap.Service": true, "effect.ServiceMap.Reference": true}

// keeps reports a step of .pipe(...) that keeps the value.
func (l *linker) keeps(file string, scope int, step facts.RouteExpr) bool {
	if step.Kind == "call_expression" {
		if step.Object == nil {
			return false
		}
		step = *step.Object
	}
	v := l.eval(file, scope, step)
	return v.kind == external && keepers[v.name]
}

// piped reads base.pipe(steps...).
func (l *linker) piped(base value, file string, scope int, steps []facts.RouteExpr) value {
	if l.http {
		if v, ok := l.httpPiped(base, file, scope, steps); ok {
			return v
		}
	}
	v := base
	if v.kind != effect && v.kind != service {
		return value{}
	}
	for _, s := range steps {
		if l.keeps(file, scope, s) {
			v = l.gives(v).effect()
			continue
		}
		step := s
		if step.Kind == "call_expression" && step.Object != nil {
			step = *step.Object
		}
		if name := l.eval(file, scope, step).name; name == "effect.Effect.cached" || name == "effect.Effect.cachedWithTTL" {
			v = l.gives(v).effect().effect()
			continue
		}
		if s.Kind != "call_expression" || s.Object == nil || len(s.Args) != 1 {
			return value{}
		}
		if v = l.mapped(l.eval(file, scope, *s.Object).name, file, scope, s.Args[0]); v.kind == unknown {
			return v
		}
	}
	return v
}

// mapped reads Effect.map, flatMap and andThen with a function.
func (l *linker) mapped(name, file string, scope int, f facts.RouteExpr) value {
	if name != "effect.Effect.map" && name != "effect.Effect.flatMap" && name != "effect.Effect.andThen" {
		return value{}
	}
	fn := l.eval(file, scope, f)
	if fn.kind != function {
		return value{}
	}
	v := l.returned(fn.fn)
	if v.kind == unknown || v.kind == effect || v.kind == service {
		return v
	}
	return v.effect()
}

// library reads a call of a function of an Effect package.
func (l *linker) library(v value, file string, scope int, e facts.RouteExpr) value {
	args := e.Args
	if l.http {
		if out, ok := l.httpCall(v, file, scope, e); ok {
			return out
		}
	}
	switch v.name {
	case "rpc.Rpc.make", "rpc.Rpc.fromTaggedRequest":
		if p := l.definitions[fmt.Sprintf("%s:%d", file, end(e))]; p != nil && p.tag != "" {
			return value{kind: definition, def: p}
		}
		return value{}
	case "rpc.RpcGroup.make":
		return value{kind: groupValue, group: l.group(file, scope, e, nil, args)}
	case "rpc.RpcClient.make", "rpc.RpcTest.makeClient":
		if len(args) == 0 {
			return value{}
		}
		g := l.eval(file, scope, args[0])
		if g.kind != groupValue {
			return value{}
		}
		c := &clientValue{group: g.group, nested: v.nested}
		if len(args) > 1 {
			flat, ok := args[1].Properties()["flatten"]
			if args[1].Kind != "object" || args[1].Spread() || ok && flat.Kind != "true" && flat.Kind != "false" {
				return value{}
			}
			c.flat = ok && flat.Kind == "true"
		}
		tag("ER-C1")
		return value{kind: client, client: c}.effect()
	case "effect.Effect.gen":
		if len(args) == 0 {
			return value{}
		}
		f := l.eval(file, scope, args[len(args)-1])
		if f.kind != function {
			return value{}
		}
		if out := l.returned(f.fn); out.kind != unknown {
			return out.effect()
		}
		return value{}
	case "effect.Effect.succeed":
		if len(args) == 1 {
			if out := l.eval(file, scope, args[0]); out.kind != unknown {
				return out.effect()
			}
		}
		return value{}
	case "effect.Effect.sync", "effect.Effect.suspend":
		if len(args) == 1 {
			if f := l.eval(file, scope, args[0]); f.kind == function {
				if out := l.returned(f.fn); out.kind != unknown && v.name == "effect.Effect.sync" {
					return out.effect()
				} else if out.kind == effect || out.kind == service {
					return out
				}
			}
		}
		return value{}
	case "effect.Effect.cached", "effect.Effect.cachedWithTTL":
		// An effect that gives the effect to run.
		if len(args) > 0 {
			if out := l.gives(l.eval(file, scope, args[0])); out.kind != unknown {
				return out.effect().effect()
			}
		}
		return value{}
	case "effect.Effect.fn", "effect.Effect.fnUntraced":
		if len(args) > 0 && isFunction(args[0]) {
			return l.effectFunction(file, scope, args)
		}
		return value{kind: fnMaker}
	case "effect.Effect.runSync", "effect.Effect.runPromise":
		return l.run(strings.TrimPrefix(v.name, "effect.Effect."), file, scope, e)
	case "effect.ManagedRuntime.make":
		return value{kind: runtime}
	}
	if makers[v.name] {
		m := value{kind: maker, file: file, scope: scope}
		if n := len(args); n > 0 && args[n-1].Kind == "object" {
			m.expr = args[n-1]
		}
		return m
	}
	if keepers[v.name] && len(args) > 0 {
		if out := l.gives(l.eval(file, scope, args[0])); out.kind != unknown {
			return out.effect()
		}
	}
	if len(args) == 2 {
		if l.gives(l.eval(file, scope, args[0])).kind != unknown {
			return l.mapped(v.name, file, scope, args[1])
		}
	}
	return value{}
}

// parameter reads a parameter of a function that is handed to a call (row
// ER-C5).
func (l *linker) parameter(file string, at int, name string) value {
	s, found := l.index(file).signatures[at]
	if !found {
		return value{}
	}
	index, key := parameterOf(s.params, name)
	p, ok := l.index(file).functions[s.start]
	if index < 0 || !ok {
		return value{}
	}
	v := l.received(file, p, index, 0)
	if key != "" {
		v = l.member(v, key)
	}
	if v.kind == client {
		tag("ER-C5")
	}
	return v
}

// parameterOf finds the parameter that binds a name, and the property it
// takes from it.
func parameterOf(params []facts.RouteParam, name string) (index int, key string) {
	for i, p := range params {
		if p.Name == name && !p.Rest {
			return i, ""
		}
		for k, local := range p.Props {
			if local == name {
				return i, k
			}
		}
	}
	return -1, ""
}

// received is what a call gives the function it gets at p as that
// function's argument number index.
func (l *linker) received(file string, p place, index, depth int) value {
	e := p.call.Expression
	if e.Object == nil || depth > 4 {
		return value{}
	}
	if callee := *e.Object; callee.Kind == "member_expression" && callee.Object != nil && (callee.Name == "use" || callee.Name == "useSync") && index == 0 {
		if v := l.eval(file, p.call.Scope, *callee.Object); v.kind == service {
			return l.shape(v.service)
		}
	}
	v := l.eval(file, p.call.Scope, *e.Object)
	switch v.kind {
	case external:
		switch v.name {
		case "effect.Effect.map", "effect.Effect.flatMap", "effect.Effect.andThen", "effect.Effect.tap":
		default:
			return value{}
		}
		if index != 0 {
			return value{}
		}
		if p.index == 1 {
			return l.gives(l.eval(file, p.call.Scope, e.Args[0]))
		}
		if outer, ok := l.index(file).steps[end(e)]; ok && outer.call.Expression.Object.Object != nil {
			base := l.eval(file, outer.call.Scope, *outer.call.Expression.Object.Object)
			return l.gives(l.piped(base, file, outer.call.Scope, outer.call.Expression.Args[:outer.index]))
		}
	case function:
		return l.handed(v.fn, p.index, index, depth)
	}
	return value{}
}

// handed is what the function f gives its parameter number parameter, which
// it calls, as argument number index.
func (l *linker) handed(f *functionValue, parameter, index, depth int) value {
	params := l.index(f.file).signatures[f.scope].params
	if parameter >= len(params) || params[parameter].Name == "" || params[parameter].Rest {
		return value{}
	}
	name := params[parameter].Name
	if t, ok := l.index(f.file).typed[scoped(f.scope, name)]; ok && t.Function && index < len(t.Params) {
		if v := l.evalType(f.file, f.scope, t.Params[index]); v.kind != unknown {
			tag("ER-C6")
			return supported(v, l.passed(f, name, index, depth))
		}
	}
	return l.passed(f, name, index, depth)
}

// passed is what every call of the parameter name of f gives it.
func (l *linker) passed(f *functionValue, name string, index, depth int) value {
	r := l.in.TypeScript[f.file].Routes
	mine := func(c *facts.ClientCall, e facts.RouteExpr) bool {
		if e.Kind != "identifier" || e.Name != name {
			return false
		}
		_, at, ok := l.lexical(f.file, c.Scope, name)
		return ok && at == f.scope
	}
	// Every call of the parameter has to give it the same.
	var out value
	agree := func(v value) bool {
		if out.kind == unknown {
			out = v
		}
		return v.kind != unknown && v.kind == out.kind && (v.kind != client || v.client.group.same(out.client.group) && slices.Equal(v.path, out.path))
	}
	for i := range r.Clients {
		c := &r.Clients[i]
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil {
			continue
		}
		if mine(c, *e.Object) {
			if index >= len(e.Args) || !agree(l.eval(f.file, c.Scope, e.Args[index])) {
				return value{}
			}
			continue
		}
		for j, a := range e.Args {
			if mine(c, a) && !agree(l.received(f.file, place{c, j}, index, depth+1)) {
				return value{}
			}
		}
	}
	return out
}
