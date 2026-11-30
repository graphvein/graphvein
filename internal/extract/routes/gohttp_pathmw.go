package routes

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Path middleware (task T108): middleware that rewrites or redirects the
// request path before the router picks a route. echo runs `Pre` before
// routing (row GE-C3); chi routes the path middleware.StripSlashes left,
// and middleware.RedirectSlashes answers a trailing-slash path with a
// redirect (row GR-P2's refusal). A template such middleware never lets
// through gets no path (path_middleware).

// Path middleware modes: what a middleware does to a request path.
const (
	goSlashRemove = "remove" // a trailing slash is removed or redirected away (not from "/")
	goSlashAdd    = "add"    // a trailing slash is added
	goSlashAddCfg = "addcfg" // added, or a redirect to the slash form (a config): a final {*} too
	goPathOther   = "other"  // anything else: the routed path is not known
)

// goEchoMiddleware is echo v4's middleware package.
const goEchoMiddleware = "github.com/labstack/echo/v4/middleware"

// goEchoPre is one echo Pre call on proven echo objects.
type goEchoPre struct {
	objects []string
	modes   []string
}

// recordPre reads e.Pre(mw...) (GE-C3): each argument's mode.
func (l *goLinker) recordPre(at goAt, e *facts.GoExpr, recv goValue) {
	span := l.callSpan(at, e)
	key := fmt.Sprintf("pre %s:%d:%d", at.rec.file, span.StartLine, span.StartColumn)
	if l.seenOnce(key) {
		return
	}
	p := goEchoPre{objects: append([]string(nil), recv.objects...)}
	for i := range e.Args {
		p.modes = append(p.modes, l.echoPreMode(at, &e.Args[i]))
	}
	l.echoPres = append(l.echoPres, p)
}

// echoPreMode is the mode of one Pre argument: echo's trailing-slash
// middleware by their constructor calls; anything else is other.
func (l *goLinker) echoPreMode(at goAt, a *facts.GoExpr) string {
	if a.Kind != facts.GoCall || a.Callee == nil || a.Callee.Kind != facts.GoSelector {
		return goPathOther
	}
	imp, ok := l.importOf(at, a.Callee.Object)
	if !ok || imp.path != goEchoMiddleware {
		return goPathOther
	}
	switch a.Callee.Name {
	case "RemoveTrailingSlash", "RemoveTrailingSlashWithConfig":
		return goSlashRemove
	case "AddTrailingSlash":
		return goSlashAdd
	case "AddTrailingSlashWithConfig":
		// RedirectCode answers a path without the slash with a
		// redirect, so a final wildcard keeps no path either.
		return goSlashAddCfg
	}
	return goPathOther
}

// seenOnce reports key seen before, recording it.
func (l *goLinker) seenOnce(key string) bool {
	if l.opaqueSeen == nil {
		l.opaqueSeen = map[string]bool{}
	}
	if l.opaqueSeen[key] {
		return true
	}
	l.opaqueSeen[key] = true
	return false
}

// goSlashDrops reports a template the mode never routes to.
func goSlashDrops(mode, template string, slash bool) bool {
	switch mode {
	case goSlashRemove:
		return slash && template != "/"
	case goSlashAdd:
		return !slash && template != "/" && !strings.HasSuffix(template, "{*}")
	case goSlashAddCfg:
		return !slash && template != "/"
	}
	return true
}

// ctors are the constructor objects an object is made from (parents and
// parameter bindings).
func (l *goLinker) ctors(ids []string, seen map[string]bool, out map[string]bool) {
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		o := l.objects[id]
		switch {
		case o == nil:
		case o.kind == "ctor":
			out[id] = true
		case o.kind == "param":
			for _, b := range l.bindings {
				if b.param == id {
					l.ctors([]string{b.object}, seen, out)
				}
			}
		case o.parent != "":
			l.ctors([]string{o.parent}, seen, out)
		}
	}
}

// pathMiddleware drops the paths path middleware never routes to (GE-C3
// for echo Pre, GR-P2's refusal for chi's slash middleware); l.pathMW
// keeps each affected route's modes for its unknown-prefix entries.
func (l *goLinker) pathMiddleware(g *goGraph, allPaths [][]goPathEntry) {
	if g == nil {
		return
	}
	preCtors := map[string][]string{}
	for _, p := range l.echoPres {
		out := map[string]bool{}
		l.ctors(p.objects, map[string]bool{}, out)
		for id := range out {
			preCtors[id] = append(preCtors[id], p.modes...)
		}
	}
	chiSlash := l.chiSlashUsed()
	for i := range l.registrations {
		reg := &l.registrations[i]
		var modes []string
		switch {
		case reg.framework == goEcho && len(preCtors) > 0:
			out := map[string]bool{}
			l.ctors(reg.objects, map[string]bool{}, out)
			for id := range out {
				modes = append(modes, preCtors[id]...)
			}
			if len(modes) > 0 {
				l.tag("GE-C3")
			}
		case reg.framework == goChi && chiSlash && reg.noPath == "" && reg.identity != "":
			modes = l.chiSlashModes(g, reg)
		}
		if len(modes) == 0 {
			continue
		}
		l.pathMW[reg.identity] = modes
		kept := allPaths[i][:0:0]
		for _, e := range allPaths[i] {
			if !goSlashDropsAny(modes, e.Template, e.TrailingSlash) {
				kept = append(kept, e)
			}
		}
		if len(kept) == len(allPaths[i]) && !goSlashDropsAny(modes, "", false) {
			continue
		}
		l.count(reg.file, reg.site, goPathMiddleware)
		if len(kept) == 0 && len(allPaths[i]) > 0 && l.refusedWhy[reg.identity] == "" {
			l.refusedWhy[reg.identity] = "middleware that runs before routing rewrites or redirects this path"
		}
		allPaths[i] = kept
	}
}

// goSlashDropsAny reports a template one of the modes never routes to; a
// probe with template "" asks whether a mode drops every template.
func goSlashDropsAny(modes []string, template string, slash bool) bool {
	for _, m := range modes {
		if template == "" {
			if m == goPathOther {
				return true
			}
			continue
		}
		if goSlashDrops(m, template, slash) {
			return true
		}
	}
	return false
}

// goChiSlash names chi's slash middleware by its last selector.
func goChiSlash(text string) bool {
	name := text[strings.LastIndex(text, ".")+1:]
	return name == "StripSlashes" || name == "RedirectSlashes"
}

// chiSlashUsed reports any chi Use or With argument naming a slash
// middleware (the check per route runs only then).
func (l *goLinker) chiSlashUsed() bool {
	for _, u := range l.groupMW.uses {
		for _, m := range u.mw {
			if goChiSlash(m.text) {
				return true
			}
		}
	}
	for _, o := range l.objects {
		if o.kind != "with" {
			continue
		}
		for _, m := range o.middleware {
			if goChiSlash(m) {
				return true
			}
		}
	}
	return false
}

// chiSlashModes is remove when a chi slash middleware may run before the
// route: its With chain, router middleware proven on every chain or
// unknown (SH-S18's reading).
func (l *goLinker) chiSlashModes(g *goGraph, reg *goRegistration) []string {
	group, unknown := l.safeRouteMiddleware(g, reg)
	var texts []string
	for _, m := range l.groupMW.byRoute[reg.identity].route {
		texts = append(texts, m.text)
	}
	for _, m := range group {
		if s, ok := m["name"].(string); ok {
			texts = append(texts, s)
		}
	}
	for _, m := range unknown {
		if s, ok := m["expression"].(string); ok {
			texts = append(texts, s)
		}
	}
	for _, t := range texts {
		if goChiSlash(t) {
			l.tag("GR-P2")
			return []string{goSlashRemove}
		}
	}
	return nil
}

// goKeepRouted drops the unknown-prefix entries the modes never route to.
func goKeepRouted(modes []string, entries []unknownPrefixEntry) []unknownPrefixEntry {
	if len(modes) == 0 {
		return entries
	}
	var out []unknownPrefixEntry
	for _, e := range entries {
		if !goSlashDropsAny(modes, e.Template, e.TrailingSlash) {
			out = append(out, e)
		}
	}
	return out
}
