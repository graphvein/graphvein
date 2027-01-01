package routes

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
)

// Declared route prefixes (ADR 0108, rows HR-15..HR-19 of
// docs/contract/claims/help-read-more.md). graphvein.yaml's
// routes.prefixes states the part an unresolved hop (an unresolved_mounts
// key, the key explorer.path_values uses) adds to the paths below it.
// Unlike a path value it feeds the index: after every route linker ran
// and before any HTTP consumer reads the routes, each route below a
// declared hop gains full "paths" entries, placed as a path value places
// them (JoinMount), each carrying the assumption
// user_declared_route_prefix. The client matcher then compares calls with
// them in its existing tiers; a link through such an entry carries the
// assumption (linkedPathAssumptions), so its tier is at most exact 0.9 and
// it is labelled "declared by you" wherever path assumptions are shown.
//
// A declaration applies to nothing (and a route_prefix_not_used
// diagnostic says why) when no stored route has its hop, the hop's
// registration changed since the answer (the code moved, row HR-12), two
// keys share the hop's registration (the hop is ambiguous, as OG-95), or
// the hop adds nothing Graphvein could not read and the value is not "/".
// A route the linkers withhold a path from (CR-44) has no unresolved
// mount, so no declaration places it (row HR-13).

// Path assumption ids of declared prefixes.
const (
	// AssumeDeclaredPrefix: the hop adds the declared prefix.
	AssumeDeclaredPrefix = "user_declared_route_prefix"
	// AssumeDeclaredPrefixShadowing: the routers beside the hop were not
	// checked against the declared paths (a Go hop whose sibling and
	// shadow checks need the prefix).
	AssumeDeclaredPrefixShadowing = "user_declared_route_prefix_shadowing"
)

// DeclaredPrefixDiagnostic is the code of a declaration that applies to
// nothing.
const DeclaredPrefixDiagnostic = "route_prefix_not_used"

// Reasons a declaration is not used.
const (
	PrefixNoHop       = "no_hop"
	PrefixChanged     = "hop_changed"
	PrefixAmbiguous   = "hop_ambiguous"
	PrefixAddsNothing = "adds_nothing"
)

func init() {
	PathAssumptionText[AssumeDeclaredPrefix] = "declared by you in graphvein.yaml (routes.prefixes): the hop above this route adds the declared prefix; Graphvein did not read it from the code"
	PathAssumptionText[AssumeDeclaredPrefixShadowing] = "another pattern beside the declared hop may answer this path first: Graphvein could not check the routers beside the hop without its prefix"
}

// JoinMount places a path below a hop: the known prefix above the hop,
// then the value ("/" adds nothing), then the path below it. The path ""
// below a hop is the prefix itself; the path "/" is the prefix with a
// trailing slash, except for Express (which ignores it).
func JoinMount(above, value, template string, slash bool, framework string) (string, bool) {
	prefix := strings.TrimSuffix(above, "/")
	if value != "/" {
		prefix += value
	}
	switch template {
	case "":
		if prefix == "" {
			return "/", false
		}
		return prefix, false
	case "/":
		if prefix == "" {
			return "/", false
		}
		return prefix, framework != "express"
	}
	return prefix + template, slash
}

// PrefixUse is what one declaration did in a run.
type PrefixUse struct {
	Hop    string
	Routes int
	Reason string
}

func fitsEntry(kept, key string, entry map[string]any) bool {
	registration, _ := entry["registration"].(string)
	hop, _ := entry["hop"].(string)
	return FitsRegistration(kept, registration, key, hop)
}

// ApplyDeclaredPrefixes adds the declared full paths to the route nodes
// (in place) and returns one use per declaration, in file order, and a
// diagnostic per declaration that applies to nothing.
func ApplyDeclaredPrefixes(nodes []contract.Node, prefixes []config.RoutePrefix) ([]PrefixUse, []contract.Diagnostic) {
	if len(prefixes) == 0 {
		return nil, nil
	}
	type found struct {
		node  int
		entry map[string]any
	}
	byKey := map[string][]found{}
	keysByRegistration := map[string]map[string]bool{}
	for i, n := range nodes {
		if n.Kind != "route" || n.Attributes[MountAttribute] == nil {
			continue
		}
		for _, m := range storedObjects(n.Attributes[MountAttribute]) {
			key, _ := m["key"].(string)
			reg, _ := m["registration"].(string)
			if key == "" {
				continue
			}
			byKey[key] = append(byKey[key], found{i, m})
			if keysByRegistration[reg] == nil {
				keysByRegistration[reg] = map[string]bool{}
			}
			keysByRegistration[reg][key] = true
		}
	}
	var uses []PrefixUse
	var diagnostics []contract.Diagnostic
	for _, p := range prefixes {
		use := PrefixUse{Hop: p.Hop}
		hits := byKey[p.Hop]
		switch {
		case len(hits) == 0:
			use.Reason = PrefixNoHop
		case !fitsEntry(p.Registration, p.Hop, hits[0].entry):
			use.Reason = PrefixChanged
		case len(keysByRegistration[fmt.Sprint(hits[0].entry["registration"])]) > 1:
			use.Reason = PrefixAmbiguous
		case hits[0].entry["value_covers"] == MountCoversNothing && p.Value != "/":
			use.Reason = PrefixAddsNothing
		}
		if use.Reason != "" {
			uses = append(uses, use)
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: config.File, Severity: "info", Code: DeclaredPrefixDiagnostic,
				Message: fmt.Sprintf("routes.prefixes line %d (%s) is not used: %s", p.Line, p.Hop, DeclaredPrefixReasonText(use.Reason))})
			continue
		}
		for _, h := range hits {
			n := &nodes[h.node]
			framework, _ := n.Attributes["framework"].(string)
			shadowing := h.entry["shadowing"] == "not_checked"
			paths := storedObjects(n.Attributes["paths"])
			added := false
			for _, e := range storedObjects(h.entry["paths"]) {
				template, ok := e["template"].(string)
				if !ok {
					continue
				}
				above, _ := e["above"].(string)
				slash, _ := e["trailing_slash"].(bool)
				full, fullSlash := JoinMount(above, p.Value, template, slash, framework)
				entry := map[string]any{}
				for k, v := range e {
					entry[k] = v
				}
				delete(entry, "above")
				delete(entry, "hop")
				delete(entry, "prefix")
				delete(entry, "prefix_reason")
				entry["template"] = full
				entry["declared_prefix"] = p.Hop
				if fullSlash {
					entry["trailing_slash"] = true
				} else {
					delete(entry, "trailing_slash")
				}
				// The declared value is a path (row HR-17): nothing is left
				// to assume about the value in the code.
				ids := slices.DeleteFunc(storedStringList(entry["assumptions"]), func(id string) bool { return id == goBaseAssumption })
				ids = append(ids, AssumeDeclaredPrefix)
				if shadowing {
					ids = append(ids, AssumeDeclaredPrefixShadowing)
				}
				entry["assumptions"] = slices.Compact(ids)
				if duplicatePath(paths, entry) {
					continue
				}
				paths = append(paths, entry)
				added = true
			}
			if added {
				sort.SliceStable(paths, func(i, j int) bool {
					a, _ := paths[i]["template"].(string)
					b, _ := paths[j]["template"].(string)
					return a < b
				})
				n.Attributes["paths"] = paths
				use.Routes++
			}
		}
		uses = append(uses, use)
	}
	return uses, diagnostics
}

// DeclaredPrefixReasonText words a reason a declaration is not used.
func DeclaredPrefixReasonText(reason string) string {
	switch reason {
	case PrefixNoHop:
		return "no route is behind this place in the code any more"
	case PrefixChanged:
		return "the code at this place changed since the answer"
	case PrefixAmbiguous:
		return "two places in the code look the same, so the answer does not say which one it is for"
	case PrefixAddsNothing:
		return "the code adds nothing here that Graphvein could not read; only / is accepted"
	}
	return reason
}

func duplicatePath(paths []map[string]any, e map[string]any) bool {
	for _, p := range paths {
		if p["template"] == e["template"] && (p["trailing_slash"] == true) == (e["trailing_slash"] == true) {
			return true
		}
	}
	return false
}

// storedObjects reads a list of objects, typed or decoded from JSON, as
// fresh maps.
func storedObjects(v any) []map[string]any {
	if v == nil {
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []map[string]any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

func storedStringList(v any) []string {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []string
	_ = json.Unmarshal(data, &out)
	return out
}
