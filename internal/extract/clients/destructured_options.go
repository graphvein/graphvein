package clients

import (
	"slices"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// DestructuredOptionsRows are the rows of the destructured options wrapper
// claim contract (docs/extract/clients.md, "Destructured options wrappers
// (T125 DO)") in table order; DO-D is the single default branch and comes
// last. Every branch that decides one of these rows reports it through
// destructuredTag, so TestDOContract can check that the code, the table
// and the fixture stay 1:1.
var DestructuredOptionsRows = []string{"DO-1", "DO-2", "DO-3", "DO-4", "DO-D"}

var destructuredTagHook func(row string)

// SetDestructuredTagHook installs (or, with nil, removes) the hook every
// destructured options branch reports its row to. Tests only; linking is
// single-threaded.
func SetDestructuredTagHook(hook func(row string)) {
	destructuredTagHook = hook
}

func destructuredTag(row string) {
	if destructuredTagHook != nil {
		destructuredTagHook(row)
	}
}

// builtDepth bounds the built objects read through write values (row
// DO-3): an init object and the objects its writes store.
const builtDepth = 2

// destructuredInit applies rows DO-2 to DO-4 to the init argument of an
// HTTP client wrapper's own fetch: an identifier bound to a built object
// of the wrapper's function becomes the object the fetch receives (the
// initializer with every write applied under its guards), with each name
// that row DO-1 binds replaced by its pattern property of the options
// parameter and every other name frozen where the write reads it. Any
// form the rows do not admit returns false (row DO-D: the existing rules,
// which keep a wrapper's init identifier unread, row FI-4).
func (r *resolver) destructuredInit(file string, c facts.ClientCall, config expr, params []facts.ClientParameter) (expr, bool) {
	if config.Kind != "identifier" {
		return expr{}, false
	}
	d := r.files[file].Routes
	if d == nil {
		return expr{}, false
	}
	function := r.functionScope(file, c.URLScope)
	if function <= 0 {
		destructuredTag("DO-D")
		return expr{}, false
	}
	b, at, ok, _ := newEvaluation(r).binding(evaluationContext{file: file, scope: c.URLScope}, config.Name)
	if !ok || b.Evaluation == nil || !b.Evaluation.Built || b.Evaluation.BuiltFetches != 1 || b.Evaluation.BuiltValues != 0 || r.functionScope(file, at) != function {
		destructuredTag("DO-D")
		return expr{}, false
	}
	// The family's form: the init's own method is a row DO-1 name. Any
	// other built init (a literal method, none) keeps row FI-4.
	method, has := b.Evaluation.Value.Properties()["method"]
	if !has || method.Kind != "identifier" {
		destructuredTag("DO-D")
		return expr{}, false
	}
	if p, _, bound, _ := newEvaluation(r).binding(evaluationContext{file: file, scope: at}, method.Name); !bound || p.Pattern == nil {
		destructuredTag("DO-D")
		return expr{}, false
	}
	object, ok := r.builtObject(file, c, b.Evaluation, at, function, params, builtDepth, true)
	if !ok {
		destructuredTag("DO-D")
		return expr{}, false
	}
	destructuredTag("DO-2")
	return object, true
}

// functionScope is the innermost function URL scope enclosing scope, or 0
// at the top level.
func (r *resolver) functionScope(file string, scope int) int {
	d := r.files[file].Routes
	for at := scope; at > 0 && at < len(d.URLScopes); at = d.URLScopes[at].Parent {
		if d.URLScopes[at].Function {
			return at
		}
	}
	return 0
}

// builtObject is the object a built binding holds at the fetch call c
// (rows DO-2 and DO-3): its object literal initializer (data entries
// only) with every write, all before the call, applied in source order;
// a guarded write gives `guard ? value : previous` (the evaluator folds a
// known guard). init marks the fetch's own init object, whose writes may
// not touch `method` (the method row DO-1 reads stays the initializer's).
func (r *resolver) builtObject(file string, c facts.ClientCall, v *facts.URLBinding, at, function int, params []facts.ClientParameter, depth int, init bool) (expr, bool) {
	initial := v.Value
	if initial.Kind != "object" || initial.Invalid() || initial.Spread() || v.Offset >= c.Expression.Offset {
		return expr{}, false
	}
	keys := append([]string(nil), initial.Keys()...)
	properties := map[string]expr{}
	for _, key := range keys {
		if key == "__proto__" {
			return expr{}, false
		}
		value, ok := r.builtValue(file, c, initial.Properties()[key], at, function, params, depth)
		if !ok {
			return expr{}, false
		}
		properties[key] = value
	}
	if init {
		if _, ok := properties["method"]; ok {
			destructuredTag("DO-1")
		}
	}
	for _, w := range v.BuiltWrites {
		if w.Offset >= c.Expression.Offset || w.Offset <= v.Offset {
			// A write after the fetch (or before the declaration) is
			// outside the rows.
			return expr{}, false
		}
		key := w.Key
		if w.KeyExpr != nil {
			// Row DO-4: a computed key that one known string proves.
			values := newEvaluation(r).expression(evaluationContext{file: file, scope: w.Scope}, *w.KeyExpr)
			if len(values) != 1 || !values[0].known() || values[0].kind != "string" || values[0].conditional {
				return expr{}, false
			}
			key = values[0].text
			destructuredTag("DO-4")
		}
		if key == "" || key == "__proto__" || init && key == "method" {
			return expr{}, false
		}
		value, ok := r.builtValue(file, c, w.Value, w.Scope, function, params, depth)
		if !ok {
			return expr{}, false
		}
		previous, had := properties[key]
		if !had {
			previous = expr{Kind: "fetch_undefined", Text: "undefined"}
			keys = append(keys, key)
		}
		for i := len(w.Guards) - 1; i >= 0; i-- {
			guard, ok := r.builtValue(file, c, w.Guards[i], w.Scope, function, params, depth)
			if !ok {
				return expr{}, false
			}
			value = expr{Kind: "ternary_expression", Text: value.Text}.WithParts([]expr{guard, value, previous})
		}
		properties[key] = value
	}
	object := expr{Kind: "object", Text: v.Value.Text}
	object.SetKeys(keys)
	object.SetProperties(properties)
	entries := make([]facts.RouteKeyword, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, facts.RouteKeyword{Name: key})
	}
	object.SetKeywords(entries)
	return object, true
}

// builtValue rewrites an expression of a built object (its initializer's
// entry, a write's value or guard, read at scope): a name row DO-1 binds
// becomes its pattern property of the options parameter (row DO-1), a
// name bound to another built object of the function whose only value
// reference is a write becomes that object (row DO-3), a parameter of the
// wrapper stays (substituted per invocation), and every other name is
// frozen at scope as a wrapper's init member is (freezeFetchConfigContext).
func (r *resolver) builtValue(file string, c facts.ClientCall, e expr, scope, function int, params []facts.ClientParameter, depth int) (expr, bool) {
	ok := true
	var rewrite func(expr) expr
	rewrite = func(e expr) expr {
		if !ok {
			return e
		}
		if e.Kind == "identifier" {
			if slices.ContainsFunc(params, func(p facts.ClientParameter) bool { return p.Name == e.Name }) {
				return e
			}
			b, at, bound, _ := newEvaluation(r).binding(evaluationContext{file: file, scope: scope}, e.Name)
			if !bound || r.functionScope(file, at) != function {
				return r.freezeFetchConfigContext(evaluationContext{file: file, scope: scope}, e, params)
			}
			if p := b.Pattern; p != nil {
				if property, admitted := r.patternProperty(file, at, function, p, params); admitted {
					return property
				}
				return expr{Kind: "dynamic", Text: e.Text}
			}
			if v := b.Evaluation; v != nil && v.Built && v.BuiltValues == 1 && v.BuiltFetches == 0 {
				if depth <= 1 {
					ok = false
					return e
				}
				object, admitted := r.builtObject(file, c, v, at, function, params, depth-1, false)
				if !admitted {
					ok = false
					return e
				}
				destructuredTag("DO-3")
				return object
			}
			return r.freezeFetchConfigContext(evaluationContext{file: file, scope: scope}, e, params)
		}
		if e.Object != nil {
			object := rewrite(*e.Object)
			e.Object = &object
		}
		if len(e.Args) > 0 {
			args := make([]expr, len(e.Args))
			for i, a := range e.Args {
				args[i] = rewrite(a)
			}
			e.Args = args
		}
		if len(e.Parts()) > 0 {
			parts := make([]expr, len(e.Parts()))
			for i, p := range e.Parts() {
				parts[i] = rewrite(p)
			}
			e.SetParts(parts)
		}
		if len(e.Keywords()) > 0 {
			entries := append([]facts.RouteKeyword(nil), e.Keywords()...)
			for i := range entries {
				entries[i].Value = rewrite(entries[i].Value)
			}
			e.SetKeywords(entries)
		}
		if e.Properties() != nil {
			properties := map[string]expr{}
			for k, v := range e.Properties() {
				properties[k] = rewrite(v)
			}
			e.SetProperties(properties)
		}
		return e
	}
	out := rewrite(e)
	return out, ok
}

// patternProperty is row DO-1's reading of a destructured name: the
// pattern's initializer is the wrapper's own options parameter P (one the
// wrapper never writes), alone or as `P || {}` or `P ?? {}`, through
// parentheses and type assertions; the default, if any, is frozen where
// the pattern is. Any other initializer is no proof (the name stays an
// opaque pattern binding).
func (r *resolver) patternProperty(file string, at, function int, p *facts.PatternProperty, params []facts.ClientParameter) (expr, bool) {
	source := p.Source
	if source.Kind == "binary_expression" && len(source.Parts()) == 2 && (source.Operator() == "||" || source.Operator() == "??") {
		fallback := source.Parts()[1]
		if fallback.Kind != "object" || len(fallback.Keys()) != 0 || len(fallback.Keywords()) != 0 || fallback.Spread() || fallback.Invalid() {
			return expr{}, false
		}
		source = source.Parts()[0]
	} else {
		// A bare parameter throws for an undefined argument: only the
		// fallback forms are read.
		return expr{}, false
	}
	if source.Kind != "identifier" {
		return expr{}, false
	}
	param := slices.IndexFunc(params, func(q facts.ClientParameter) bool { return q.Name == source.Name })
	if param < 0 || params[param].Written {
		return expr{}, false
	}
	b, bindingAt, bound, _ := newEvaluation(r).binding(evaluationContext{file: file, scope: at}, source.Name)
	if !bound || b.Value.Kind != "parameter" || bindingAt != function {
		return expr{}, false
	}
	property := expr{Kind: "pattern_property", Name: p.Key, Text: p.Key, Object: &source}
	if p.Default != nil {
		def := r.freezeFetchConfigContext(evaluationContext{file: file, scope: at}, *p.Default, params)
		property = property.WithParts([]expr{def})
	}
	return property, true
}

// patternValues evaluates row DO-1's pattern property at an invocation,
// after the options parameter was substituted with the caller's argument:
// the property is read as the Request constructor reads an init member
// (own entries and proven spreads in source order) from an object
// argument, a missing, undefined or null argument reads as the `{}`
// fallback, and the default replaces an absent or undefined value (a
// destructuring default applies to undefined only). Any other argument is
// unknown.
func (ev *evaluation) patternValues(c evaluationContext, e expr) valueSet {
	dynamic := valueSet{unknownValue(e)}
	defaults := func() valueSet {
		if len(e.Parts()) == 1 {
			return ev.expression(c, e.Parts()[0])
		}
		return valueSet{{kind: "undefined", text: "undefined"}}
	}
	source := expr{}
	if e.Object != nil {
		source = *e.Object
	}
	var entry fetchMethodValue
	switch source.Kind {
	case "", "fetch_undefined", "fetch_null", "null":
	case "object":
		entry = ev.fetchObjectEntry(c, source, e.Name)
	default:
		values := ev.expression(c, source)
		if len(values) == 0 {
			return dynamic
		}
		for _, v := range values {
			if v.kind != "undefined" && v.kind != "null" {
				return dynamic
			}
		}
	}
	if !entry.present {
		return defaults()
	}
	var out valueSet
	for _, v := range ev.expression(c, entry.value) {
		if v.known() && v.kind == "undefined" {
			out = append(out, defaults()...)
			continue
		}
		out = append(out, v)
	}
	return out
}
