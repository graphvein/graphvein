package effectrpc

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// send is one call a function makes of the procedure that a parameter names:
// the parameter itself, or its property prop.
type send struct {
	param int
	prop  string
	// client is what is called; a client that was not read is nil.
	client *clientValue
	guards []guard
}

// guard is a condition on the way to a send: with prop it holds when the
// caller's argument number param has no property prop, else it is not known.
type guard struct {
	param int
	prop  string
}

func (s send) key() string {
	g := ""
	if s.client != nil {
		g = fmt.Sprintf("%p", s.client.group.root())
	}
	return fmt.Sprintf("%d %s %s %v", s.param, s.prop, g, s.guards)
}

func functionKey(f *functionValue) string { return fmt.Sprintf("%s %d", f.file, f.scope) }

// parameterRoot reads an expression that is a parameter or a property of
// one, of a function around scope. at is the function's scope.
func (l *linker) parameterRoot(file string, scope int, e facts.RouteExpr) (at, param int, prop string, ok bool) {
	if e.Kind == "member_expression" && e.Object != nil && e.Object.Kind == "identifier" {
		at, param, prop, ok = l.parameterRoot(file, scope, *e.Object)
		if !ok || prop != "" {
			return 0, 0, "", false
		}
		return at, param, e.Name, true
	}
	if e.Kind != "identifier" {
		return 0, 0, "", false
	}
	b, at, found := l.lexical(file, scope, e.Name)
	if !found || b.Value.Kind != "parameter" || b.Mutable {
		return 0, 0, "", false
	}
	param, prop = parameterOf(l.index(file).signatures[at].params, e.Name)
	return at, param, prop, param >= 0
}

// clientName matches the names a client that was not read is known by.
var clientName = regexp.MustCompile(`(?i)(client|rpc)$`)

// optionalCall matches the left side of `options.execute?.(input) ?? ...`.
var optionalCall = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\??\.([A-Za-z_$][\w$]*)(?:\s*\?\.\s*\(|$)`)

// guardsOf are the conditions between a function and a call in it.
func (l *linker) guardsOf(file string, c *facts.ClientCall, at int) []guard {
	start := l.index(file).signatures[at].start
	var out []guard
	for _, g := range l.index(file).effect.Guards[end(c.Expression)] {
		if g.At <= start {
			continue
		}
		read := guard{param: -1}
		if g.Left != nil {
			if m := optionalCall.FindStringSubmatch(g.Left.Text); m != nil {
				if scope, param, prop, ok := l.parameterRoot(file, c.Scope, facts.RouteExpr{Kind: "identifier", Name: m[1]}); ok && scope == at && prop == "" {
					read = guard{param, m[2]}
				}
			}
		}
		if !slices.Contains(out, read) {
			out = append(out, read)
		}
	}
	return out
}

func (l *linker) addSend(file string, at int, s send) bool {
	key := fmt.Sprintf("%s %d", file, at)
	for _, have := range l.sends[key] {
		if have.key() == s.key() {
			return false
		}
	}
	l.sends[key] = append(l.sends[key], s)
	return true
}

// keyedCall lists the member reads with a computed key a call runs.
func (l *linker) keyedCall(file string, c *facts.ClientCall) []facts.EffectKeyed {
	callee := *c.Expression.Object
	switch callee.Kind {
	case "subscript_expression":
		if chain, ok := rpc.ParseChain(callee.Text); ok && len(callee.Parts()) != 1 {
			callee = chain
		}
		if callee.Object != nil && len(callee.Parts()) == 1 {
			return []facts.EffectKeyed{{Scope: c.Scope, Object: *callee.Object, Key: callee.Parts()[0]}}
		}
	case "identifier":
		if _, at, ok := l.lexical(file, c.Scope, callee.Name); ok {
			return l.index(file).keyed[scoped(at, callee.Name)]
		}
	}
	return nil
}

// helpers finds the functions that call the procedure a parameter names
// (rows ER-F1 to ER-F3), through up to four functions.
func (l *linker) helpers(paths []string) {
	type candidate struct {
		file string
		call *facts.ClientCall
	}
	var candidates []candidate
	for _, file := range paths {
		if !l.takesPart(file) {
			continue
		}
		r := l.in.TypeScript[file].Routes
		for i := range r.Clients {
			c := &r.Clients[i]
			if c.Expression.Kind != "call_expression" || c.Expression.Object == nil {
				continue
			}
			for _, k := range l.keyedCall(file, c) {
				at, param, prop, ok := l.parameterRoot(file, k.Scope, k.Key)
				if !ok {
					continue
				}
				s := send{param: param, prop: prop, guards: l.guardsOf(file, c, at)}
				if k.Conditional {
					s.guards = append(s.guards, guard{param: -1})
				}
				if v := l.eval(file, k.Scope, k.Object); v.kind == client && len(v.path) == 0 && !v.client.flat {
					s.client = v.client
				} else if v.kind != unknown || !clientName.MatchString(k.Object.Name) {
					// A table of functions is read by the same syntax.
					continue
				}
				l.addSend(file, at, s)
			}
			// A flat client is itself called with the tag.
			if len(c.Expression.Args) > 0 {
				if at, param, prop, ok := l.parameterRoot(file, c.Scope, c.Expression.Args[0]); ok {
					if v := l.eval(file, c.Scope, *c.Expression.Object); v.kind == client && v.client.flat && len(v.path) == 0 {
						l.addSend(file, at, send{param: param, prop: prop, client: v.client, guards: l.guardsOf(file, c, at)})
					}
				}
			}
			if len(c.Expression.Args) > 0 {
				candidates = append(candidates, candidate{file, c})
			}
		}
	}
	if len(l.sends) == 0 {
		return
	}
	for range 4 {
		grew := false
		for _, x := range candidates {
			f := l.eval(x.file, x.call.Scope, *x.call.Expression.Object)
			if f.kind != function {
				continue
			}
			for _, s := range slices.Clone(l.sends[functionKey(f.fn)]) {
				if l.forward(x.file, x.call, s) {
					grew = true
				}
			}
		}
		if !grew {
			break
		}
	}
}

// argument is what a call gives the parameter a send reads: the argument, or
// its property. whole reports that the argument itself is handed on and the
// property is still to be read from it.
func argument(c *facts.ClientCall, param int, prop string) (e facts.RouteExpr, whole, ok bool) {
	args := c.Expression.Args
	for i, a := range args {
		if a.Kind == "spread_element" && i <= param {
			return facts.RouteExpr{}, false, false
		}
	}
	if param >= len(args) {
		return facts.RouteExpr{}, false, false
	}
	a := args[param]
	if prop == "" {
		return a, false, true
	}
	if a.Kind != "object" {
		return a, true, true
	}
	if a.Spread() {
		// The entries after the last spread that may hold the property are
		// the ones that count.
		found := false
		for _, k := range a.Keywords() {
			if k.Name == "" {
				found = found && !mayAdd(k.Value, prop)
			} else if k.Name == prop {
				e, found = k.Value, true
			}
		}
		return e, false, found
	}
	e, ok = a.Properties()[prop]
	return e, false, ok
}

// mayAdd reports whether an entry of an object literal that is no pair may
// give the object the property prop. A spread of an object literal, also behind a condition
// (`...(x === undefined ? {} : { x })`, `...(x && { x })`), adds the keys that
// are written in it and no others.
func mayAdd(e facts.RouteExpr, prop string) bool {
	if list, ok := spreadOf(e); ok {
		return mayHold(list, prop)
	}
	return true
}

func mayHold(e facts.RouteExpr, prop string) bool {
	switch parts := e.Parts(); {
	case e.Kind == "ternary_expression" && len(parts) == 3:
		return mayHold(parts[1], prop) || mayHold(parts[2], prop)
	case e.Kind == "binary_expression" && e.Operator() == "&&" && len(parts) == 2:
		return mayHold(parts[1], prop)
	case e.Kind != "object":
		return true
	}
	if _, ok := e.Properties()[prop]; ok {
		return true
	}
	return slices.ContainsFunc(e.Keywords(), func(k facts.RouteKeyword) bool { return k.Name == "" && mayAdd(k.Value, prop) })
}

// forward records that the function around a call hands one of its own
// parameters to the send s of the function it calls.
func (l *linker) forward(file string, c *facts.ClientCall, s send) bool {
	e, whole, ok := argument(c, s.param, s.prop)
	if !ok {
		return false
	}
	at, param, prop, ok := l.parameterRoot(file, c.Scope, e)
	if !ok || whole && prop != "" {
		return false
	}
	if whole {
		prop = s.prop
	}
	out := send{param: param, prop: prop, client: s.client, guards: l.guardsOf(file, c, at)}
	for _, g := range s.guards {
		read, answer := l.carried(file, c, g)
		if answer == excluded {
			return false
		}
		if answer == met {
			continue
		}
		if read.param >= 0 {
			// The argument is handed on whole.
			scope, own, ownProp, ok := l.parameterRoot(file, c.Scope, c.Expression.Args[g.param])
			if !ok || scope != at || ownProp != "" {
				read = guard{param: -1}
			} else {
				read.param = own
			}
		}
		if !slices.Contains(out.guards, read) {
			out.guards = append(out.guards, read)
		}
	}
	return l.addSend(file, at, out)
}

// Answers of a condition at a call.
const (
	// undecided: the call's text does not decide it.
	undecided = iota
	// met: the send runs; excluded: it does not.
	met
	excluded
)

// carried reads a condition of a function at a call of it. An undecided one
// comes with the condition as the caller sees it.
func (l *linker) carried(file string, c *facts.ClientCall, g guard) (out guard, answer int) {
	if g.param < 0 {
		return g, undecided
	}
	if g.param >= len(c.Expression.Args) {
		return guard{}, met
	}
	switch a := c.Expression.Args[g.param]; {
	case a.Kind == "object":
		// An option the caller writes counts beside a spread, too. Only the
		// entries of the Effect syntax hold methods and computed keys.
		_, given := a.Properties()[g.prop]
		computed := false
		for _, x := range l.index(file).effect.Objects[a.Offset] {
			given, computed = given || x.Key == g.prop, computed || x.Computed != nil
		}
		if given {
			return guard{}, excluded
		}
		added := slices.ContainsFunc(a.Keywords(), func(k facts.RouteKeyword) bool { return k.Name == "" && mayAdd(k.Value, g.prop) })
		if !computed && (!a.Spread() || !added) {
			return guard{}, met
		}
	case a.Kind == "identifier":
		return g, undecided
	}
	return guard{param: -1}, undecided
}
