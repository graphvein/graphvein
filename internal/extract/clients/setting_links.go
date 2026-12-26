package clients

import (
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
)

// The calls below one base decide together whether that base is the server's
// value (row UP-24, T150). A single call that fits a route behind an unread
// value says little: a client of an outside system fits by its shape too.

// withoutValues is m without the paths behind a value.
func (m matcher) withoutValues() matcher {
	out := make(matcher, 0, len(m))
	for _, r := range m {
		r.prefixPaths = slices.DeleteFunc(slices.Clone(r.prefixPaths), prefixPath.behindSetting)
		out = append(out, r)
	}
	return out
}

// valueOf is the value a linked path entry stands on: the one in front of the
// route it links to; ok is false for any other link.
func (m matcher) valueOf(entry map[string]any) (string, bool) {
	ids := stringValues(entry["candidates"])
	if entry["status"] != "linked" || entry["route_prefix"] != "unresolved" || len(ids) != 1 || !containsString(stringValues(entry["assumes"]), "GR-V11") {
		return "", false
	}
	for _, r := range m {
		if r.identity != ids[0] {
			continue
		}
		for _, p := range r.prefixPaths {
			if p.behindSetting() {
				return p.valueName(), true
			}
		}
	}
	return "", false
}

// known reports an address that some route has, whatever its method: from its
// start, below a route's first segments, or behind an unread prefix.
func (m matcher) known(call []string) bool {
	for _, r := range m {
		for _, p := range r.paths {
			route := segments(p.Template)
			for at := range route {
				if v, ok := pathScore(call, route[at:]); ok && v > 0 {
					return true
				}
			}
		}
		for _, p := range r.prefixPaths {
			if literal, _ := matchPrefixed(call, nil, segments(p.Template), true); literal {
				return true
			}
		}
	}
	return false
}

// unsettled are the calls whose link takes their base for a value of the
// server that the other calls below the same base, in the same package, speak
// against: they reach routes behind another value, or name an address that no
// route of the repository has.
func (m matcher) unsettled(program *programs, calls []contract.Node) map[string]bool {
	type group struct {
		values map[string]bool
		linked []string
		apart  bool
	}
	groups := map[[2]string]*group{}
	for _, n := range calls {
		base, _ := n.Attributes["base_expression"].(string)
		if n.Attributes["base"] != "unresolved" || base == "" {
			continue
		}
		key := [2]string{program.packageDir(n.File), base}
		g := groups[key]
		if g == nil {
			g = &group{values: map[string]bool{}}
			groups[key] = g
		}
		for _, p := range objectList(n.Attributes["paths"]) {
			if value, ok := m.valueOf(p); ok {
				g.values[value] = true
				g.linked = append(g.linked, n.Identity)
				continue
			}
			template, _ := p["template"].(string)
			call := segments(template)
			literal := slices.ContainsFunc(call, func(s string) bool { return !param(s) })
			if p["status"] == "unmatched" && literal && n.Attributes["scope"] != "test" && !m.known(call) {
				g.apart = true
			}
		}
	}
	out := map[string]bool{}
	for _, g := range groups {
		if len(g.values) > 1 || g.apart {
			for _, id := range g.linked {
				out[id] = true
			}
		}
	}
	return out
}
