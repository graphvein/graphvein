package effectrpc

import (
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// reach says which declarations a server is made of (row EH-S4): the ones that
// code serves, and every declaration these use as a value. A layer that no
// server uses is not served.
type reach struct {
	l *linker
	// production is what production code serves, all what tests serve, too.
	production, all reached
	// replaced are the declarations and places that a layer gives another
	// router than the one that is served.
	replaced reached
	parts    []region
	// declared are the declarations of a file.
	declared map[string][]declaration
	uses     map[string][]facts.EffectUse
	// seen are the declarations that the current walk has been to.
	seen map[string]bool
	// users are the declarations that use one, by what they use.
	users map[string][]user
}

// reached are declarations by file and name. A declaration that only a
// condition leads to is optional.
type reached map[string]standing

type standing int

const (
	absent standing = iota
	optional
	certain
)

// region is a piece of a file.
type region struct {
	file     string
	from, to int
}

func (g region) holds(file string, at int) bool { return g.file == file && at >= g.from && at < g.to }

func (l *linker) emptyReach() *reach {
	return &reach{l: l, production: reached{}, all: reached{}, replaced: reached{}, declared: map[string][]declaration{}, uses: map[string][]facts.EffectUse{}}
}

// optional reports a call that only a condition leads to: the call itself, or
// every place of production code that uses the declaration around it.
func (r *reach) optional(file string, c *facts.ClientCall) bool {
	if c.Guarded {
		return true
	}
	if r.users == nil {
		r.users = map[string][]user{}
		for _, f := range facts.Paths(r.l.in.TypeScript) {
			routes := r.l.in.TypeScript[f].Routes
			if routes == nil || routes.Uses == nil || r.l.test(f) || r.l.copied(f) {
				continue
			}
			for _, d := range append(r.declarations(f), declaration{}) {
				at := region{f, 0, len(r.l.in.Sources[f])}
				if d.name != "" {
					at = region{f, r.l.offset(f, d.span.StartLine, d.span.StartColumn), r.l.offset(f, d.span.EndLine, d.span.EndColumn)}
				}
				for _, u := range r.usesIn(at) {
					if d.name == "" && r.holder(f, r.l.span(f, u.At, u.At+1)) != "" {
						continue
					}
					if of, name, ok := r.behind(f, u); ok && (of != f || name != d.name) {
						r.users[of+"#"+name] = append(r.users[of+"#"+name], user{f + "#" + d.name, u.Conditional > 0})
					}
				}
			}
		}
	}
	var only func(key string, depth int) bool
	only = func(key string, depth int) bool {
		list := r.users[key]
		if len(list) == 0 || depth > 6 || strings.HasSuffix(key, "#") {
			return false
		}
		return !slices.ContainsFunc(list, func(u user) bool { return !u.conditional && !only(u.key, depth+1) })
	}
	return only(file+"#"+r.holder(file, c.Span), 0)
}

// user is a declaration that uses another one.
type user struct {
	key         string
	conditional bool
}

func (l *linker) newReach() *reach {
	r := l.emptyReach()
	// serving are the functions that serve what they are given: a call of one
	// serves its arguments.
	serving := map[string]bool{}
	starts := map[region]string{}
	paths := facts.Paths(l.in.TypeScript)
	for range 4 {
		more := false
		for _, file := range paths {
			f := l.in.TypeScript[file]
			if !l.takesPart(file) && len(serving) == 0 || f.Routes == nil || l.copied(file) {
				continue
			}
			for i := range f.Routes.Clients {
				c := &f.Routes.Clients[i]
				if c.Expression.Kind != "call_expression" || c.Expression.Object == nil || !r.serves(file, c, serving) {
					continue
				}
				holder := r.holder(file, c.Span)
				starts[region{file, c.Expression.Offset, end(c.Expression)}] = holder
				if key := file + "#" + holder; holder != "" && !serving[key] && r.function(file, holder) {
					serving[key], more = true, true
				}
			}
		}
		if !more {
			break
		}
	}
	mark := func(into reached, tests bool) {
		for _, sure := range []bool{true, false} {
			r.seen = map[string]bool{}
			for at, holder := range starts {
				if l.test(at.file) && !tests {
					continue
				}
				// The server is there: only what is a choice inside the call is
				// optional, not the call itself.
				base := 0
				if list := r.usesIn(at); len(list) > 0 {
					base = list[0].Conditional
				}
				r.follow(into, at, sure, base)
				r.visit(into, at.file, holder, sure)
			}
		}
	}
	mark(r.production, false)
	mark(r.all, true)
	r.replacements()
	return r
}

// serves reports a call that starts a server: of the library, also handed on
// as a step, or of a function that serves what it is given.
func (r *reach) serves(file string, c *facts.ClientCall, serving map[string]bool) bool {
	l, e := r.l, c.Expression
	library := func(x facts.RouteExpr) bool {
		if x.Kind != "member_expression" && x.Kind != "identifier" || x.Kind == "member_expression" && x.Name != "serve" && x.Name != "toWebHandler" && x.Name != "toHttpEffect" {
			return false
		}
		name := l.eval(file, c.Scope, x).name
		return routerCall(name, "serve") || routerCall(name, "toWebHandler") || routerCall(name, "toHttpEffect") || name == onBuilder+"serve" || name == onBuilder+"toWebHandler"
	}
	if e.Object.Kind == "member_expression" && e.Object.Name == "asHttpEffect" && e.Object.Object != nil && l.takesPart(file) {
		// The router itself, as an effect that answers a request.
		v := l.eval(file, c.Scope, *e.Object.Object)
		return v.kind == serverPart && v.server.router
	}
	if l.takesPart(file) && (library(*e.Object) || slices.ContainsFunc(e.Args, library)) {
		return true
	}
	if len(serving) == 0 || len(e.Args) == 0 {
		return false
	}
	return r.isServing(file, c.Scope, *e.Object, serving) || slices.ContainsFunc(e.Args, func(a facts.RouteExpr) bool { return r.isServing(file, c.Scope, a, serving) })
}

// isServing reports a function of the repository that serves what it is given.
func (r *reach) isServing(file string, scope int, e facts.RouteExpr, serving map[string]bool) bool {
	head, member := e, ""
	if head.Kind == "member_expression" && head.Object != nil {
		// Runtime.serveApi(...), with import * as Runtime.
		head, member = *head.Object, head.Name
	}
	if head.Kind != "identifier" {
		return false
	}
	at, name, ok := r.origin(file, scope, head.Name, member)
	return ok && serving[at+"#"+name]
}

// origin is the module and the name behind a name, or behind a member of an
// imported module.
func (r *reach) origin(file string, scope int, name, member string) (string, string, bool) {
	b, at, ok := r.l.lexical(file, scope, name)
	if !ok || at != 0 {
		return "", "", false
	}
	if b.Module == "" {
		return file, name, member == ""
	}
	x := r.l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
	if x.Namespace != (member != "") {
		return "", "", false
	}
	if member != "" {
		x = r.l.in.Modules.Export(x.File, member)
	}
	return x.File, x.Name, x.File != "" && !x.External && !x.Ambiguous && !x.Namespace
}

// function reports a declaration that is a function: its body serves what a
// caller gives, not something of its own.
func (r *reach) function(file, name string) bool {
	b, at, ok := r.l.lexical(file, 0, name)
	return ok && at == 0 && b.Value.Kind == "function"
}

// declaration is one name of a module and the lines it is written on.
type declaration struct {
	name string
	span contract.Span
}

// declarations are the names a module declares at its top: its nodes, and the
// constants that are not exported, which have none.
func (r *reach) declarations(file string) []declaration {
	if out, ok := r.declared[file]; ok {
		return out
	}
	var out []declaration
	known := map[string]bool{}
	f := r.l.in.TypeScript[file]
	for _, n := range f.Nodes {
		if n.Span != nil && !strings.Contains(n.QualifiedName, ".") && (n.Kind == "function" || n.Kind == "variable" || n.Kind == "class") {
			out, known[n.QualifiedName] = append(out, declaration{n.QualifiedName, *n.Span}), true
		}
	}
	if f.Routes != nil && len(f.Routes.Scopes) > 0 {
		for name, b := range f.Routes.Scopes[0].Bindings {
			if !known[name] && b.Module == "" && b.Value.Text != "" {
				out = append(out, declaration{name, r.l.span(file, b.Value.Offset, end(b.Value))})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	r.declared[file] = out
	return out
}

// offset is where a line and column of a file are.
func (l *linker) offset(file string, line, column int) int {
	l.span(file, 0, 0)
	starts := l.lineStarts[file]
	if line < 1 || line > len(starts) {
		return len(l.in.Sources[file])
	}
	return starts[line-1] + column
}

// span is where a piece of a file starts and ends.
func (l *linker) span(file string, from, to int) contract.Span {
	starts, ok := l.lineStarts[file]
	if !ok {
		starts = []int{0}
		for i, b := range l.in.Sources[file] {
			if b == '\n' {
				starts = append(starts, i+1)
			}
		}
		if l.lineStarts == nil {
			l.lineStarts = map[string][]int{}
		}
		l.lineStarts[file] = starts
	}
	at := func(offset int) (line, column int) {
		i := sort.SearchInts(starts, max(offset, 0)+1)
		return i, max(offset, 0) - starts[i-1]
	}
	var s contract.Span
	s.StartLine, s.StartColumn = at(from)
	s.EndLine, s.EndColumn = at(to)
	return s
}

// holder is the declaration around a place, "" for the module.
func (r *reach) holder(file string, s contract.Span) string {
	for _, d := range r.declarations(file) {
		if within(s, d.span) {
			return d.name
		}
	}
	return ""
}

func within(inner, outer contract.Span) bool {
	after := inner.StartLine > outer.StartLine || inner.StartLine == outer.StartLine && inner.StartColumn >= outer.StartColumn
	before := inner.EndLine < outer.EndLine || inner.EndLine == outer.EndLine && inner.EndColumn <= outer.EndColumn
	return after && before
}

// served says whether a server uses the code at a place.
func (r *reach) served(file string, s contract.Span, test bool) standing {
	into := r.production
	if test {
		into = r.all
	}
	return into[file+"#"+r.holder(file, s)]
}

// rerouted reports a place whose routes go to a router that the code puts in
// place of the one that is served.
func (r *reach) rerouted(file string, s contract.Span, at int) bool {
	return r.replaced[file+"#"+r.holder(file, s)] != absent || slices.ContainsFunc(r.parts, func(g region) bool { return g.holds(file, at) })
}

// visit marks a declaration and every one it uses. With sure set it leaves out
// what a condition may leave out.
func (r *reach) visit(into reached, file, name string, sure bool) {
	key, now := file+"#"+name, optional
	if sure {
		now = certain
	}
	if name == "" || r.seen[key] {
		return
	}
	r.seen[key], into[key] = true, max(into[key], now)
	for _, d := range r.declarations(file) {
		if d.name == name {
			r.follow(into, region{file, r.l.offset(file, d.span.StartLine, d.span.StartColumn), r.l.offset(file, d.span.EndLine, d.span.EndColumn)}, sure, 0)
		}
	}
}

// follow marks every declaration that a piece of a file uses; the piece itself
// stands under a number of conditions.
func (r *reach) follow(into reached, at region, sure bool, conditions int) {
	for _, u := range r.usesIn(at) {
		if sure && u.Conditional > conditions {
			continue
		}
		if file, name, ok := r.behind(at.file, u); ok {
			r.visit(into, file, name, sure)
		}
	}
}

// behind is the declaration that a use names.
func (r *reach) behind(file string, u facts.EffectUse) (string, string, bool) {
	b, at, ok := r.l.lexical(file, 0, u.Name)
	if !ok || at != 0 {
		return "", "", false
	}
	if b.Module == "" {
		return file, u.Name, true
	}
	x := r.l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
	if x.Namespace && u.Member != "" {
		x = r.l.in.Modules.Export(x.File, u.Member)
	}
	name, _, _ := strings.Cut(x.Name, ".")
	return x.File, name, x.File != "" && !x.External && !x.Ambiguous && !x.Namespace
}

// usesIn are the uses in a piece of a file. A file that imports nothing of the
// library keeps none: there only the names in its calls and constants count.
func (r *reach) usesIn(at region) []facts.EffectUse {
	list, ok := r.uses[at.file]
	if !ok {
		routes := r.l.in.TypeScript[at.file].Routes
		if list = slices.Clone(routes.Uses); list == nil {
			for _, c := range routes.Clients {
				list = usesOf(c.Expression, list)
			}
			if len(routes.Scopes) > 0 {
				for _, b := range routes.Scopes[0].Bindings {
					list = usesOf(b.Value, list)
				}
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].At < list[j].At })
		r.uses[at.file] = list
	}
	from := sort.Search(len(list), func(i int) bool { return list[i].At >= at.from })
	to := sort.Search(len(list), func(i int) bool { return list[i].At >= at.to })
	return list[from:max(from, to)]
}

func usesOf(e facts.RouteExpr, out []facts.EffectUse) []facts.EffectUse {
	switch e.Kind {
	case "identifier":
		return append(out, facts.EffectUse{At: e.Offset, Name: e.Name})
	case "member_expression":
		if e.Object != nil && e.Object.Kind == "identifier" {
			return append(out, facts.EffectUse{At: e.Offset, Name: e.Object.Name, Member: e.Name})
		}
	}
	if e.Object != nil {
		out = usesOf(*e.Object, out)
	}
	for _, a := range e.Args {
		out = usesOf(a, out)
	}
	for _, a := range e.Parts() {
		out = usesOf(a, out)
	}
	for _, a := range e.Properties() {
		out = usesOf(a, out)
	}
	return out
}

// routerTag reports the router's own service, HttpRouter.HttpRouter.
func routerTag(v value) bool {
	return v.kind == external && (v.name == "http.HttpRouter.HttpRouter" || v.name == "http.HttpLayerRouter.HttpRouter")
}

// replacers are the functions that give a service another value; layerProviders put
// a layer below what they are given.
var (
	replacers = map[string]bool{"effect.Layer.effect": true, "effect.Layer.succeed": true, "effect.Layer.sync": true, "effect.Layer.scoped": true, "effect.Layer.suspend": true, "effect.Layer.function": true,
		"effect.Effect.provideService": true, "effect.Effect.provideServiceEffect": true, "effect.Effect.updateService": true, "effect.Layer.updateService": true}
	layerProviders = map[string]bool{"effect.Layer.provide": true, "effect.Layer.provideMerge": true, "effect.Effect.provide": true}
)

// replacements finds the code whose routes go to a router that production code
// puts in place of the served one: a layer that is provided to them, or a
// service that is. What is replaced where nothing was found counts for every
// route.
func (r *reach) replacements() {
	l := r.l
	made := reached{}
	var inline []region
	each := func(run func(file string, c *facts.ClientCall, name string)) {
		for _, file := range facts.Paths(l.in.TypeScript) {
			if !l.takesPart(file) || l.test(file) {
				continue
			}
			for i := range l.in.TypeScript[file].Routes.Clients {
				c := &l.in.TypeScript[file].Routes.Clients[i]
				if e := c.Expression; e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && len(e.Args) > 0 {
					if v := l.eval(file, c.Scope, *e.Object); v.kind == external && (replacers[v.name] || layerProviders[v.name]) {
						run(file, c, v.name)
					}
				}
			}
		}
	}
	each(func(file string, c *facts.ClientCall, name string) {
		if replacers[name] && slices.ContainsFunc(c.Expression.Args[:min(2, len(c.Expression.Args))], func(a facts.RouteExpr) bool { return routerTag(l.eval(file, c.Scope, a)) }) {
			made[file+"#"+r.holder(file, c.Span)] = certain
			inline = append(inline, region{file, c.Expression.Offset, end(c.Expression)})
		}
	})
	if len(inline) == 0 {
		return
	}
	found := false
	each(func(file string, c *facts.ClientCall, name string) {
		e := c.Expression
		at := region{file, e.Offset, end(e)}
		own := slices.Contains(inline, at)
		if replacers[name] && (!own || strings.HasPrefix(name, "effect.Layer.")) {
			return
		}
		if !own {
			// Does the layer that is provided replace the router?
			layer := region{file, e.Args[len(e.Args)-1].Offset, end(e.Args[len(e.Args)-1])}
			to := reached{}
			r.seen = map[string]bool{}
			r.follow(to, layer, false, 0)
			if !slices.ContainsFunc(inline, func(g region) bool { return layer.holds(g.file, g.from) }) {
				hit := false
				for key := range to {
					hit = hit || made[key] != absent
				}
				if !hit {
					return
				}
			}
		}
		// What it is provided to: the first argument, or what stands before the
		// step in a pipe.
		var target region
		if len(e.Args) > 1 && !own || len(e.Args) > 2 {
			target = region{file, e.Args[0].Offset, end(e.Args[0])}
		} else if p, ok := l.index(file).steps[end(e)]; ok {
			target = region{file, p.call.Expression.Offset, e.Offset}
		} else {
			return
		}
		found = true
		r.parts, r.seen = append(r.parts, target), map[string]bool{}
		r.follow(r.replaced, target, false, 0)
	})
	if !found {
		for key := range r.all {
			for name := range made {
				if r.production[name] != absent {
					r.replaced[key] = certain
				}
			}
		}
	}
}
