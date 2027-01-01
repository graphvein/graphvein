package trpc

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// serve is an adapter with the router it serves.
type serve struct {
	logincheck.Served
	router *router
}

// step reads one argument of .use(), .middleware() or .unstable_pipe(): a
// middleware's own steps, or the function as written.
func (l *linker) step(file string, scope int, e facts.RouteExpr) []logincheck.ProcedureStep {
	v := l.eval(file, scope, e)
	if v.kind == middlewareValue && !v.promise {
		steps := slices.Clone(v.steps)
		if name := stepName(e); name != "" && len(steps) == 1 {
			steps[0].Name = name
		}
		return steps
	}
	s := logincheck.ProcedureStep{Name: stepName(e), File: file, Line: l.spanAt(file, e.Offset, end(e)).StartLine, Expression: e, Scope: scope}
	s.Unread = l.parameter(file, scope, e) || l.frame != nil && e.Kind == "identifier" && l.frame.params[e.Name].kind == unknown && l.ofFrame(file, scope, e.Name)
	return []logincheck.ProcedureStep{s}
}

// ofFrame reports a name that is a parameter of the function being read.
func (l *linker) ofFrame(file string, scope int, name string) bool {
	b, at, ok := clients.Binding(l.in.TypeScript, file, scope, name)
	return ok && b.Value.Kind == "parameter" && l.frame.file == file && l.frame.scope == at
}

func stepName(e facts.RouteExpr) string {
	if e.Kind == "identifier" || e.Kind == "member_expression" {
		return strings.TrimSpace(e.Text)
	}
	return ""
}

// named gives the steps without a name that of the builder they belong to.
func named(steps []logincheck.ProcedureStep, name string) []logincheck.ProcedureStep {
	if !slices.ContainsFunc(steps, func(s logincheck.ProcedureStep) bool { return s.Name == "" }) {
		return steps
	}
	steps = slices.Clone(steps)
	for i := range steps {
		if steps[i].Name == "" {
			steps[i].Name = name
		}
	}
	return steps
}

// sameSteps reports two builders that run the same functions.
func sameSteps(a, b []logincheck.ProcedureStep) bool {
	return slices.EqualFunc(a, b, func(x, y logincheck.ProcedureStep) bool {
		return x.File == y.File && x.Expression.Offset == y.Expression.Offset && x.Unread == y.Unread
	})
}

// maxWays bounds the ways in which one procedure's builder is made.
const maxWays = 8

// ways are the middleware of every way in which the code makes the builder.
func (v value) ways() [][]logincheck.ProcedureStep {
	return append([][]logincheck.ProcedureStep{v.steps}, v.others...)
}

// distinct gives each of the ways once, the first of them apart. more says
// that there are more than are kept.
func distinct(ways [][]logincheck.ProcedureStep) (first []logincheck.ProcedureStep, others [][]logincheck.ProcedureStep, more bool) {
	first = ways[0]
	for _, w := range ways[1:] {
		if sameSteps(first, w) || slices.ContainsFunc(others, func(o []logincheck.ProcedureStep) bool { return sameSteps(o, w) }) {
			continue
		}
		if len(others) == maxWays-1 {
			return first, others, true
		}
		others = append(others, w)
	}
	return first, others, false
}

// also gives the builder v the ways of o beside its own.
func (v value) also(o value) value {
	more := false
	v.steps, v.others, more = distinct(append(v.ways(), o.ways()...))
	v.unsure = v.unsure || o.unsure || more
	return v
}

// then adds what every way of o runs after what every way of v runs.
func (v value) then(o value) value {
	var ways [][]logincheck.ProcedureStep
	for _, a := range v.ways() {
		for _, b := range o.ways() {
			ways = append(ways, append(slices.Clone(a), b...))
		}
	}
	more := false
	v.steps, v.others, more = distinct(ways)
	v.unsure = v.unsure || o.unsure || more
	return v
}

// serves records an adapter call that serves a router.
func (l *linker) serves(file string, scope int, call facts.RouteExpr, callee value, options facts.RouteExpr, r *router) {
	s := logincheck.Served{Module: callee.module, Adapter: callee.name, File: file, Line: l.spanAt(file, call.Offset, end(call)).StartLine, Scope: scope, Call: call, Options: map[string]facts.RouteExpr{}}
	if options.Kind != "object" {
		if v := l.eval(file, scope, options); v.kind == record {
			options, s.Scope = v.object, v.scope
		}
	}
	if list, ok := members(options); ok {
		s.OptionsRead = true
		for _, p := range list {
			if p.key == "" {
				s.OptionsRead = false
				continue
			}
			s.Options[p.key] = p.value
		}
	}
	l.adapterCalls = append(l.adapterCalls, serve{s, r})
}

// servedProcedures lists every procedure with what runs for it.
func (l *linker) servedProcedures() []logincheck.Procedure {
	var out []logincheck.Procedure
	for _, p := range l.procedures {
		q := logincheck.Procedure{Identity: p.identity, File: p.file, Line: p.at.StartLine, Steps: p.steps, Others: p.others, Unsure: p.unsure, Resolver: p.resolver, Scope: p.scope, Within: p.within}
		if len(p.others) > 0 && len(p.builders) > 1 {
			q.Paths = p.builders
		}
		for _, s := range l.adapterCalls {
			for _, x := range l.flatten(s.router).procedures {
				if x == p {
					q.Served = append(q.Served, s.Served)
					break
				}
			}
		}
		out = append(out, q)
	}
	return out
}

// Result is what Read finds.
type Result struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	// Procedures are the rpc_procedure nodes with what runs for each.
	Procedures []logincheck.Procedure
}
