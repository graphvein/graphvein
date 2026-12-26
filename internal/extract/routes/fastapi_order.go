package routes

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// routeShadowed names a path a composed chain reaches but an earlier
// Starlette mount takes (mount_order.go): the path is not
// stored.
const routeShadowed = "route_shadowed"

// ShadowedAttribute is the route attribute naming the composed paths an
// earlier Starlette mount takes (route_shadowed): each a shadowedPath. A
// route whose every path is withheld this way is mounted, not unmounted.
const ShadowedAttribute = "shadowed_paths"

// shadowedPath is one withheld path and the mount that takes it.
type shadowedPath struct {
	Path string `json:"path"`
	By   string `json:"by"`
}

// sortedStringKeys returns a map's keys in order.
func sortedStringKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// fastapiShownTemplate is a raw template normalized as stored, with its
// trailing slash written out (a path entry's trailing_slash).
func fastapiShownTemplate(raw string) string {
	t := pythonNormalize(raw)
	if strings.HasSuffix(raw, "/") && t != "/" {
		t += "/"
	}
	return t
}

// routerMountVersion is the FastAPI release whose include_router serves
// a Starlette mount added to the included APIRouter (0.137.0: lazy
// included routers, `_IncludedRouter`). 0.136.3 and earlier copy only
// the router's API routes and drop its mounts (checked with
// 0.121.1, 0.136.3, 0.137.0 and 0.165.0).
var routerMountVersion = python.Version{0, 137, 0}

// fastapiShadow is one Starlette mount on an object: it takes every
// request below prefix (valid: the prefix is read) from the entries added
// after it.
type fastapiShadow struct {
	site   entrySite
	prefix string
	valid  bool
	text   string
	// conditional marks a mount written under a condition (or in a helper
	// called under one): it may not be made.
	conditional bool
	// exits are the bodies on the way to the mount that may have returned
	// before it: only what the same run of such a body adds afterwards is
	// sure to come after a made mount.
	exits []entryCall
}

// certain reports a mount that is made whenever entry, added after it, is.
func (sh fastapiShadow) certain(entry entrySite) bool {
	if sh.conditional {
		return false
	}
	at := entry.at()
	for _, x := range sh.exits {
		if !slices.ContainsFunc(at, func(y entryCall) bool {
			return x.file == y.file && x.domain == y.domain && x.context == y.context
		}) {
			return false
		}
	}
	return true
}

// mountShadow is a mount call's shadow: written says that a condition
// stands around it.
func mountShadow(file string, syntax facts.PythonRoute, in helperInstance, written bool, prefix string, valid bool) fastapiShadow {
	sh := fastapiShadow{site: helperSite(file, syntax, in), prefix: prefix, valid: valid, text: facts.CompactPython(syntax.Expression.Text),
		conditional: written || in.conditional || in.guarded || syntax.Skip == facts.PythonSkipTry, exits: in.exits}
	if syntax.Skip == facts.PythonSkipExit {
		sh.exits = append(slices.Clone(in.exits), entryCall{file, syntax.Call.Scope, in.context, 0})
	}
	return sh
}

// listShadow records a Mount(...) written in the routes= list literal of
// a proven FastAPI or APIRouter constructor: the list's routes come
// before every call on the object.
func (r *fastapiResolver) listShadow(file string, syntax facts.PythonRoute, shadows map[string][]fastapiShadow) {
	if !syntax.InRoutesList || r.context != "" {
		return
	}
	owner := r.objects[fmt.Sprintf("%s:%d", file, syntax.RoutesCall)]
	if owner.kind == "" {
		return
	}
	e := syntax.Expression
	if e.Object == nil {
		return
	}
	if b := r.modules.Expression(file, syntax.Call.Scope, *e.Object); !b.External || !starletteMountNames[fullName(b)] {
		return
	}
	prefix, found := argument(e, "path", 0)
	value, valid := "", false
	if found {
		value, _, valid = r.modules.Prefix(file, syntax.Call.Scope, prefix)
	}
	c := syntax.Call
	shadows[owner.key] = append(shadows[owner.key], fastapiShadow{site: entrySite{file: file, first: true, line: c.Span.StartLine, column: c.Span.StartColumn}, prefix: value, valid: valid, text: facts.CompactPython(e.Text)})
}

// fastapiTakenBy names the mount that takes every request of raw (a
// registration's raw composed template, its chain via, the registration
// at reg) before the route: a mount on an object of the chain added
// before the chain's entry on that object, whose read prefix takes the
// path. "" when none does. held names the assumptions the path is kept
// under otherwise, with what they name:
//   - RO-V1: an earlier mount whose prefix is not read: it may take the
//     path or not (a mount at a configured URL before the routes is a
//     common layout; dropping every later path for it would lose the whole
//     app);
//   - RO-V3: a mount whose read prefix takes the path, in an order no rule
//     proves;
//   - RO-V4: an earlier mount whose read prefix takes the path, made only
//     under a condition.
//
// The path is then conditional.
func fastapiTakenBy(shadows map[string][]fastapiShadow, via []viaStep, reg entrySite, raw string) (taken string, held heldPath) {
	for _, step := range via {
		entry := reg
		if step.site != nil {
			entry = *step.site
		}
		for _, sh := range shadows[step.object] {
			before, known := entryOrder(sh.site, entry)
			if sh.site == entry || known && !before {
				continue
			}
			text := fmt.Sprintf("%s (%s:%d)", sh.text, sh.site.file, sh.site.line)
			switch {
			case !sh.valid:
				held.add(mountAssumption, "", text)
			case starletteMountTakes(step.base+sh.prefix, raw):
				if known && sh.certain(entry) {
					return text, heldPath{}
				}
				at := step.base + sh.prefix
				if at == "" {
					at = "/"
				}
				if known {
					held.add(conditionAssumption, fmt.Sprintf("the app runs without the mount at `%s`, which is made only under a condition and would take this path", at), text)
				} else {
					held.add(orderAssumption, fmt.Sprintf("this route is added before the mount at `%s`, which would otherwise take its path", at), text)
				}
			}
		}
	}
	return "", held
}

// heldPath is what a path kept beside a mount that may take it rests on:
// the assumptions, the text of each that names its mount, and the mounts.
type heldPath struct {
	ids, mounts []string
	texts       map[string]string
}

func (h *heldPath) add(id, text, mount string) {
	if !slices.Contains(h.ids, id) {
		h.ids = append(h.ids, id)
		if text != "" {
			if h.texts == nil {
				h.texts = map[string]string{}
			}
			h.texts[id] = text
		}
	}
	h.mounts = append(h.mounts, mount)
}

// mountAssumption is the assumption a path below an earlier mount whose
// prefix is not read rests on (row RO-V1): that mount does not take it.
const mountAssumption = "RO-V1"

// orderAssumption is the assumption a path below a mount added in an
// order the code does not show rests on (row RO-V3): the route comes
// first.
const orderAssumption = "RO-V3"

// conditionAssumption is the assumption a path below an earlier mount made
// under a condition rests on (row RO-V4): the mount is not made.
const conditionAssumption = "RO-V4"

// catchAllAssumption is the assumption a later Express path below an
// earlier mounted app or router with middleware rests on (row RO-V2): its
// middleware passes the request on.
const catchAllAssumption = "RO-V2"

// fastapiUvicornRun are the callees that serve their app argument at its
// own root.
var fastapiUvicornRun = map[string]bool{"uvicorn.run": true, "uvicorn.main.run": true}

// servedApps lists the FastAPI apps a serving form proves are served at
// their own root, each with whether every such form is
// conditional. The closed list: `uvicorn.run(x, ...)` (or `app=x`) with x
// a proven app (conditional when the call is under a branch or loop, the
// `if __name__ == "__main__":` guard included, or inside a function), and
// the `[tool.fastapi] entrypoint` of a committed pyproject.toml naming a
// module-level binding of a proven app (fastapi-cli's `fastapi run`).
// A form in a test-scope file serves only a test-scope app.
func (r *fastapiResolver) servedApps(files map[string]facts.Facts, rules testscope.Rules) map[string]bool {
	served := map[string]bool{}
	serve := func(file string, o pythonObject, conditional bool) {
		if o.kind != "app" {
			return
		}
		if testscope.Classify(file, rules) == testscope.Test && o.scopeLabel != testscope.Test {
			return
		}
		if old, seen := served[o.key]; seen {
			conditional = conditional && old
		}
		served[o.key] = conditional
	}
	r.peek = true
	defer func() { r.peek = false }()
	for _, file := range facts.Paths(files) {
		p := files[file].Python
		if p == nil {
			continue
		}
		for _, call := range p.HelperCalls {
			e := call.Expression
			if e.Object == nil {
				continue
			}
			if b := r.modules.Expression(file, call.Scope, *e.Object); !b.External || !fastapiUvicornRun[fullName(b)] {
				continue
			}
			arg, ok := argument(e, "app", 0)
			if !ok {
				continue
			}
			serve(file, r.object(file, call.Scope, arg, map[string]bool{}), call.Conditional || call.Scope != 0)
		}
	}
	for _, ep := range r.modules.FastAPIEntrypoints() {
		serve(ep.File, r.object(ep.File, 0, facts.RouteExpr{Kind: "identifier", Name: ep.Name, Text: ep.Name}, map[string]bool{}), false)
	}
	return served
}
