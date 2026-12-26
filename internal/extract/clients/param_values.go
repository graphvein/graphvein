package clients

import (
	"fmt"
	"slices"
	"sort"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds row CP-12 of docs/extract/clients.md ("Client precision
// corrections (T081)"): a URL piece that is a parameter of the function
// enclosing the request stands for whatever the function's callers pass.
// When a resolved call site passes a literal whose request the parameter
// route does not serve alone, the alternative is not linked to that route.
// It reads only data the link pass already has: the stored `calls` edges
// (the call sites of the function), the cached call arguments and the
// bounded evaluator. It removes links and adds no claim.

// callSite is one call in the repository whose stored `calls` edge
// targets a function: the invocation's file and cached call.
type callSite struct {
	file string
	call facts.ClientCall
}

// siteIndex groups the calls of every file by the callable identity their
// stored `calls` edge targets.
func siteIndex(files map[string]facts.Facts, targets map[string]string) map[string][]callSite {
	out := map[string][]callSite{}
	for _, file := range facts.Paths(files) {
		d := files[file].Routes
		if d == nil {
			continue
		}
		for _, c := range d.Clients {
			if target := targets[siteKey(file, c.Span)]; target != "" {
				out[target] = append(out[target], callSite{file, c})
			}
		}
	}
	return out
}

// parameterValue is one literal a resolved call site passes for a
// parameter that is a piece of the request's URL.
type parameterValue struct {
	parameter, value, file string
	line                   int
}

// urlPieceNames returns the plain identifiers that are pieces of a URL
// expression as written at the request: the expression itself, a template
// substitution or an operand of `+`, recursively. Other forms (a member, a
// call such as encodeURIComponent(p), a conditional, a local const holding
// the text) are not read by row CP-12.
func urlPieceNames(e expr, out []string) []string {
	switch e.Kind {
	case "identifier":
		return append(out, e.Name)
	case "template_string":
		for _, p := range e.Parts() {
			out = urlPieceNames(p, out)
		}
	case "binary_expression":
		if e.Operator() == "+" {
			for _, p := range e.Parts() {
				out = urlPieceNames(p, out)
			}
		}
	}
	return out
}

// parameterValues collects, for each URL piece of request q at call c that
// is a named parameter of c's enclosing function, unwritten there (rows
// PW-1..PW-10, PW-U), the string values the resolved call sites of that
// function pass for it (row CP-12). A site is an invocation through the
// function's own binding (row LF-3); its argument counts only when the
// bounded evaluator proves every value it may have a string (a literal, a
// const, a folded conditional). Sites that pass anything else, and calls
// through a value the resolver does not see, add nothing: the row only
// refuses on what a proven literal shows.
func (r *resolver) parameterValues(file string, c facts.ClientCall, q request, sites map[string][]callSite) []parameterValue {
	d := r.files[file].Routes
	if d == nil {
		return nil
	}
	params, ok := d.Parameters[c.Owner]
	if !ok || len(sites[c.Owner]) == 0 {
		return nil
	}
	scope, ok := d.ParameterScopes[c.Owner]
	if !ok {
		return nil
	}
	var out []parameterValue
	seen := map[string]bool{}
	built := map[string]bool{}
	r.destructuredNames(file, c.URLScope, q.url, built)
	for _, name := range r.builderPieceNames(file, c.URLScope, q.url, nil) {
		if seen[name] {
			continue
		}
		seen[name] = true
		index := -1
		for i, p := range params {
			if p.Name == name && !p.Written {
				index = i
			}
		}
		if index < 0 {
			continue
		}
		b, at, bound := r.binding(file, c.Scope, name)
		if !bound || b.Value.Kind != "parameter" || at != scope {
			continue
		}
		for _, s := range sites[c.Owner] {
			if !r.invokes(s.file, s.call, wrapper{file: file, scope: c.Scope}) {
				continue
			}
			args := s.call.Expression.Args
			if index >= len(args) {
				// An omitted argument of a value a row UB-3 helper tests
				// takes the branch of an empty one.
				if built[name] && params[index].Default.Kind == "" && !slices.ContainsFunc(args, func(a expr) bool { return a.Kind == "spread_element" }) {
					out = append(out, parameterValue{parameter: name, file: s.file, line: s.call.Span.StartLine})
				}
				continue
			}
			spread := false
			for _, a := range args[:index+1] {
				spread = spread || a.Kind == "spread_element"
			}
			if spread {
				continue
			}
			ev := newEvaluation(r)
			values := ev.expression(evaluationContext{file: s.file, scope: s.call.URLScope}, args[index])
			if ev.exhausted || len(values) == 0 {
				continue
			}
			proven := true
			for i, v := range values {
				if built[name] && params[index].Default.Kind == "" && (v.kind == "undefined" || v.kind == "null") {
					values[i] = stringValue("")
					continue
				}
				proven = proven && v.kind == "string" && allLiteral(v.pieces)
			}
			if !proven {
				continue
			}
			for _, v := range values {
				out = append(out, parameterValue{parameter: name, value: v.text, file: s.file, line: s.call.Span.StartLine})
			}
		}
	}
	return out
}

// parameterCheck is row CP-12's check of one call alternative before the
// matcher links it: it reports true, with the entry marked, when the
// alternative must not be linked.
type parameterCheck func(entry map[string]any) bool

// parameterRefusal builds row CP-12's check for call c (request q) from
// the values its callers pass. expand evaluates the request with one
// parameter replaced by one literal value and returns its alternatives
// with the evaluation that holds their bases.
func (m matcher) parameterRefusal(identity, file string, span contract.Span, values []parameterValue, expand func(parameter, value string) (map[string]any, *evaluation)) parameterCheck {
	return func(entry map[string]any) bool {
		if len(values) == 0 || entry["template"] == nil {
			precisionTag("CP-U")
			return false
		}
		probe := copyEntry(entry)
		links := m.link(identity, file, span, probe)
		if len(links) != 1 {
			precisionTag("CP-U")
			return false
		}
		winner := links[0].Target
		type key struct{ parameter, value string }
		decided := map[key][]string{}
		templates := map[key]any{}
		refusing := map[key]bool{}
		var order []key
		for _, v := range values {
			k := key{v.parameter, v.value}
			if _, done := decided[k]; done {
				continue
			}
			decided[k] = nil
			order = append(order, k)
			attrs, ev := expand(v.parameter, v.value)
			paths, _ := attrs["paths"].([]map[string]any)
			if len(paths) != 1 || paths[0]["template"] == nil {
				// The value gives no single request path: nothing is shown.
				continue
			}
			e := copyEntry(paths[0])
			e["scope"] = entry["scope"]
			e["method"] = entry["method"]
			e["base"] = ev.baseOf(e)
			e["path_template"] = e["template"]
			var candidates []string
			switch got := m.link(identity, file, span, e); {
			case len(got) == 1:
				candidates = []string{got[0].Target}
			case e["status"] == "ambiguous" || e["status"] == "test_only":
				candidates, _ = e["candidates"].([]string)
			case e["status"] == "unmatched":
			default:
				// dynamic or unplaced: the request is not placed at all.
				continue
			}
			if len(candidates) == 1 && candidates[0] == winner {
				continue
			}
			decided[k] = candidates
			templates[k] = e["template"]
			refusing[k] = true
		}
		if len(refusing) == 0 {
			precisionTag("CP-U")
			return false
		}
		precisionTag("CP-12")
		set := map[string]bool{winner: true}
		var shown []map[string]any
		for _, k := range order {
			if !refusing[k] {
				continue
			}
			for _, id := range decided[k] {
				set[id] = true
			}
			var sites []map[string]any
			for _, v := range values {
				if v.parameter == k.parameter && v.value == k.value && len(sites) < 10 {
					sites = append(sites, map[string]any{"file": v.file, "line": v.line})
				}
			}
			candidates := append([]string{}, decided[k]...)
			if len(candidates) > 10 {
				candidates = candidates[:10]
			}
			shown = append(shown, map[string]any{"parameter": k.parameter, "value": k.value, "template": templates[k], "sites": sites, "candidates": candidates})
		}
		if len(shown) > 10 {
			shown = shown[:10]
		}
		ids := make([]string, 0, len(set))
		for id := range set {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		entry["parameter_values"] = shown
		if len(ids) == 1 {
			entry["status"] = "unmatched"
			entry["candidates"] = []string{}
			entry["candidate_count"] = 0
			return true
		}
		entry["status"] = "ambiguous"
		entry["candidate_count"] = len(ids)
		if len(ids) > 10 {
			ids = ids[:10]
		}
		entry["candidates"] = ids
		return true
	}
}

// copyEntry copies a path entry's top level, so a probe match leaves the
// stored entry untouched.
func copyEntry(entry map[string]any) map[string]any {
	out := make(map[string]any, len(entry))
	for k, v := range entry {
		out[k] = v
	}
	return out
}

// sprintKey is the key of an entry's base in evaluation.bases, as
// linkPaths reads it.
func sprintKey(entry map[string]any) string {
	return fmt.Sprint(entry["template"], entry["trailing_slash"])
}

// parameterExpansion returns the evaluation of request q at call c with
// one parameter replaced by one literal value, its base settled as the
// call's own (clients.base_paths, clients.env_bases).
func (r *resolver) parameterExpansion(file string, c facts.ClientCall, q request, method string, static bool, basePaths map[string]string, envBases map[string]config.EnvBase) func(parameter, value string) (map[string]any, *evaluation) {
	return func(parameter, value string) (map[string]any, *evaluation) {
		expanded := q
		expanded.url = r.substituteBuilders(file, c.URLScope, q.url, map[string]expr{parameter: {Kind: "literal", Name: value, Text: value}})
		attrs, ev := r.pathAttributes(file, c.Scope, c.URLScope, expanded, method, static, basePaths)
		applyEnvBase(attrs, ev, envBases)
		return attrs, ev
	}
}

// builderPieceNames is urlPieceNames that also reads, through a call of a
// builder member of a plain object (row UB-2, `O.k(p)`), the pieces of its
// arguments: the builder places each argument in its template, so a
// parameter passed to it is a piece of the request's URL as much as one
// written in the template at the request.
func (r *resolver) builderPieceNames(file string, scope int, e expr, out []string) []string {
	switch e.Kind {
	case "identifier":
		return append(out, e.Name)
	case "template_string":
		for _, p := range e.Parts() {
			out = r.builderPieceNames(file, scope, p, out)
		}
	case "binary_expression":
		if e.Operator() == "+" {
			for _, p := range e.Parts() {
				out = r.builderPieceNames(file, scope, p, out)
			}
		}
	case "call_expression":
		if r.builderCall(file, scope, e) {
			for _, a := range e.Args {
				if a.Kind != "object" {
					out = r.builderPieceNames(file, scope, a, out)
					continue
				}
				// The object argument of a row UB-3 helper: its property
				// values are its pieces.
				if !a.Invalid() && !a.Spread() {
					for _, key := range a.Keys() {
						out = r.builderPieceNames(file, scope, a.Properties()[key], out)
					}
				}
			}
		}
	}
	return out
}

// destructuredNames collects the plain names passed as the properties or
// arguments of a row UB-3 helper call that is a piece of a URL expression.
func (r *resolver) destructuredNames(file string, scope int, e expr, out map[string]bool) {
	switch e.Kind {
	case "template_string", "binary_expression":
		for _, p := range e.Parts() {
			r.destructuredNames(file, scope, p, out)
		}
	case "call_expression":
		if e.Object == nil || !newEvaluation(r).destructuredHelper(evaluationContext{file: file, scope: scope}, *e.Object) {
			return
		}
		for _, a := range e.Args {
			if a.Kind == "identifier" {
				out[a.Name] = true
			}
			if a.Kind == "object" && !a.Invalid() && !a.Spread() {
				for _, key := range a.Keys() {
					if p := a.Properties()[key]; p.Kind == "identifier" {
						out[p.Name] = true
					}
				}
			}
		}
	}
}

// builderCall reports whether e calls a builder member row UB-2 reads or
// a helper row UB-3 reads.
func (r *resolver) builderCall(file string, scope int, e expr) bool {
	if e.Kind != "call_expression" || e.Object == nil {
		return false
	}
	ev := newEvaluation(r)
	c := evaluationContext{file: file, scope: scope}
	if _, _, ok := ev.memberBuilder(c, *e.Object); ok {
		return true
	}
	return ev.destructuredHelper(c, *e.Object)
}

// substituteBuilders is substitute that also replaces the names in the
// arguments of row UB-2 builder calls (builderPieceNames).
func (r *resolver) substituteBuilders(file string, scope int, e expr, values map[string]expr) expr {
	e = substitute(e, values)
	var walk func(e expr) expr
	walk = func(e expr) expr {
		if r.builderCall(file, scope, e) {
			args := make([]expr, len(e.Args))
			for i, a := range e.Args {
				args[i] = walk(substitute(a, values))
			}
			e.Args = args
			return e
		}
		if len(e.Parts()) > 0 && (e.Kind == "template_string" || e.Kind == "binary_expression") {
			parts := make([]expr, len(e.Parts()))
			for i, p := range e.Parts() {
				parts[i] = walk(p)
			}
			e.SetParts(parts)
		}
		return e
	}
	return walk(e)
}
