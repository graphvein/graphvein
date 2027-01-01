package routes

import (
	"maps"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Login checks by path (row LC-53). A route that several mounts lead to is
// judged once for all of them, and once for each of its paths when they differ:
// with the mount chains that make this path alone.

// samePath compares two paths as they are written in a chain and stored: the
// names of parameters and doubled slashes say nothing.
func samePath(a, b string) bool { return bareShape(a) == bareShape(b) }

func bareShape(p string) string {
	parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
	for i, s := range parts {
		if strings.ContainsAny(s, ":{*<(") {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

// severalPaths are the different paths outside tests of stored entries.
func severalPaths(entries []pathEntry) []string {
	var out []string
	for _, p := range entries {
		if p.Scope != testscope.Test && !goHas(out, p.Template) {
			out = append(out, p.Template)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// someMountChains is the reason of middleware that only some mounts of a route run.
const someMountChains = "declared on some mount chains only"

// mountedByPath holds, until the login checks are read, the middleware that runs
// for each path of an Express route.
const mountedByPath = "mounted_by_path"

type mountedPath struct {
	path             string
	mounted, unknown []map[string]any
}

// loginByPath stores the login check of each path of an Express route.
func (l *shapeLinker) loginByPath(n *contract.Node, framework string) {
	by, ok := n.Attributes[mountedByPath].([]mountedPath)
	if !ok {
		return
	}
	delete(n.Attributes, mountedByPath)
	var each []logincheck.PathResult
	for _, p := range by {
		one := *n
		one.Attributes = maps.Clone(n.Attributes)
		delete(one.Attributes, "mounted_middleware")
		delete(one.Attributes, "mounted_middleware_unknown")
		if len(p.mounted) > 0 {
			one.Attributes["mounted_middleware"] = p.mounted
		}
		if len(p.unknown) > 0 {
			one.Attributes["mounted_middleware_unknown"] = p.unknown
		}
		check, _ := l.loginOf(&one, framework)
		each = append(each, logincheck.PathResult{Path: p.path, Check: check})
	}
	logincheck.StoreByPath(n.Attributes, each)
}
