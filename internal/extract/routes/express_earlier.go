package routes

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks that an Express route meets on its way without a `use` of its
// own chain (row LC-5): an earlier route layer that passes the request on
// (app.all("*", requireAuth)), and the middleware of a router that is mounted
// earlier at a path that covers the route. mounted_middleware_unknown names
// both only as something that may run first.

// earlierStep is one of them: the functions of one layer in their order.
type earlierStep struct {
	file  string
	scope int
	span  contract.Span
	exprs []facts.RouteExpr
	// layer marks a route layer, the others are middleware.
	layer bool
	// cause is why it may not run for the route; "" when it does.
	cause logincheck.Cause
}

// earlierKey is how LinkWithResolver leaves them for LinkShapes, by route.
const earlierKey = "express earlier steps"

// earlierSteps lists the steps of one registration. A step runs for certain
// when it does on every mount chain.
func (x *expressAuth) earlierSteps(file string, c facts.RouteCall, object, method, pattern string, step chainStep) []earlierStep {
	group := step.group
	if group == "" {
		group = chainKey(file, c)
	}
	chains, _ := x.servedChains(object, anchor{file: file, scope: c.Scope, span: c.Span}, pattern)
	defer func() { x.served = false }()
	if len(chains) == 0 {
		chains = [][]level{{{object: object, at: anchor{file: file, scope: c.Scope, span: c.Span}, path: pattern}}}
	}
	type found struct {
		step  earlierStep
		count int
	}
	all := map[string]*found{}
	var order []string
	for _, chain := range chains {
		local := map[string]bool{}
		add := func(s earlierStep) {
			key := fmt.Sprintf("%s%v%t", s.file, s.span, s.layer)
			f := all[key]
			if f == nil {
				f = &found{step: s}
				all[key] = f
				order = append(order, key)
			}
			if f.step.cause == "" {
				f.step.cause = s.cause
			}
			if !local[key] {
				local[key] = true
				f.count++
			}
		}
		for i := len(chain) - 1; i >= 0; i-- {
			lv := chain[i]
			var layers []*routeLayer
			var events []*expressEvent
			for _, object := range x.levelStack(chain, i) {
				layers = append(layers, x.routes[object]...)
				events = append(events, x.events[object]...)
			}
			objectFile := x.r.objectFiles[lv.object]
			for _, rl := range layers {
				if x.leftOut(rl.file) || i == 0 && rl.group == group || !methodMayRun(rl.method, method) {
					continue
				}
				if at := x.orderAt(rl.file, rl.scope, rl.span, lv.at, objectFile); at != "after" {
					x.earlierLayer(rl, "/", lv.path, at == "before", add)
				}
			}
			for _, ev := range events {
				at := x.order(ev, lv.at, objectFile)
				if x.leftOut(ev.site()) || at == "after" || ev.escape != "" {
					continue
				}
				for _, a := range ev.args {
					if at == "same" && a.index >= lv.at.arg {
						break
					}
					if a.mount == "" || a.mount == chainObject(chain, i-1) {
						continue
					}
					cause := logincheck.Cause("")
					switch {
					case at == "unknown":
						cause = logincheck.CauseOrder
					case ev.conditional:
						cause = logincheck.CauseCondition
					case ev.prefixState != "":
						cause = logincheck.CausePath
					}
					x.earlierRouter(a.mount, ev.prefix, lv.path, method, cause, map[string]bool{}, add)
				}
			}
		}
	}
	var out []earlierStep
	for _, key := range order {
		f := all[key]
		if f.step.cause == "" && f.count < len(chains) {
			f.step.cause = logincheck.CauseSomeWays
		}
		out = append(out, f.step)
	}
	return out
}

// earlierLayer adds a route layer below prefix when it may take a request of
// path.
func (x *expressAuth) earlierLayer(rl *routeLayer, prefix, path string, ordered bool, add func(earlierStep)) {
	full := strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(rl.pattern, "/")
	if !rl.dynamic && routeDisjoint(full, path) {
		return
	}
	s := earlierStep{file: rl.file, scope: rl.scope, span: rl.span, exprs: rl.handlers, layer: true}
	switch {
	case !ordered:
		s.cause = logincheck.CauseOrder
	case rl.conditional:
		s.cause = logincheck.CauseCondition
	case rl.dynamic || !layerCovers(full, path):
		s.cause = logincheck.CausePath
	}
	add(s)
}

// earlierRouter adds the middleware and route layers of a router or app that
// is mounted earlier at prefix, and of those mounted below it.
func (x *expressAuth) earlierRouter(object, prefix, path, method string, cause logincheck.Cause, seen map[string]bool, add func(earlierStep)) {
	if seen[object] || len(seen) > 40 {
		return
	}
	seen[object] = true
	at := func(more string) string {
		return strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(more, "/")
	}
	if cause == "" || cause == logincheck.CausePath {
		switch m := useMatch(prefix, path); {
		case m == "no" || literalExcluded(prefix, path):
			return
		case m != "yes":
			cause = logincheck.CausePath
		}
	}
	if made := x.r.madeFrom[object]; made != "" {
		// What the factory's body mounts on the router runs too (row EF-5).
		x.earlierRouter(made, prefix, path, method, cause, seen, add)
	}
	for _, ev := range x.events[object] {
		if x.leftOut(ev.site()) {
			continue
		}
		why := cause
		if ev.prefixState == "" {
			switch m := useMatch(at(ev.prefix), path); {
			case m == "no" || literalExcluded(at(ev.prefix), path):
				continue
			case m != "yes" && why == "":
				why = logincheck.CausePath
			}
		} else if why == "" {
			why = logincheck.CausePath
		}
		if ev.conditional && why == "" {
			why = logincheck.CauseCondition
		}
		if ev.escape != "" {
			// Another function may add middleware to the router.
			add(earlierStep{file: ev.file, scope: ev.scope, span: ev.span, exprs: []facts.RouteExpr{{Kind: "identifier", Name: ev.escape, Text: ev.escape}}, cause: logincheck.CauseReceivesApp})
			continue
		}
		var list []facts.RouteExpr
		for _, a := range ev.args {
			if a.mount != "" {
				x.earlierRouter(a.mount, at(ev.prefix), path, method, why, seen, add)
				continue
			}
			if x.arity(ev.file, ev.scope, a.expr, 0) < 4 {
				list = append(list, a.expr)
			}
		}
		if len(list) > 0 {
			add(earlierStep{file: ev.file, scope: ev.scope, span: ev.span, exprs: list, cause: why})
		}
	}
	for _, rl := range x.routes[object] {
		if x.leftOut(rl.file) || !methodMayRun(rl.method, method) {
			continue
		}
		x.earlierLayer(rl, prefix, path, true, func(s earlierStep) {
			if cause != "" {
				s.cause = cause
			}
			add(s)
		})
	}
}

// everyPath matches the patterns that take every path: "*", "/*", "/*rest"
// of Express 5 and "/(.*)".
var everyPath = regexp.MustCompile(`^/?(\*[A-Za-z0-9_$]*|\{\*[A-Za-z0-9_$]+\}|\(\.\*\))$`)

// layerCovers reports a route pattern that takes every request of path: one
// for every path, such a wildcard below a prefix of path, or path itself.
func layerCovers(pattern, path string) bool {
	pattern = "/" + strings.Join(segments(pattern), "/")
	path = "/" + strings.Join(segments(path), "/")
	if everyPath.MatchString(pattern) {
		return true
	}
	if pattern == path && !special(path) {
		return true
	}
	at := strings.LastIndex(pattern, "/")
	base := pattern[:at]
	return base != "" && everyPath.MatchString(pattern[at:]) && useMatch(base, path) == "yes" && len(segments(path)) > len(segments(base))
}
