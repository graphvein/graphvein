package query

import (
	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
)

// EntryAssumption is one assumption an inferred step of a callers or
// impact path rests on: a step whose end is an inferred CLI command or MCP
// tool (ADR 0103 Revision 4: impact follows inferred edges only as
// inferred steps, with their assumptions; T104 review RG, D1).
type EntryAssumption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// entryAssumptions lists, in path order and without repeats, the
// assumptions of the inferred CLI commands and MCP tools at the ends of
// the path's inferred edges, and of the refinements of the fact records
// there (row EF-18: the inferred edge is the refinement's); EA-2's text
// names the record's release.
func entryAssumptions(path []contract.Edge, node func(string) (contract.Node, bool)) []EntryAssumption {
	var out []EntryAssumption
	seen := map[string]bool{}
	for _, e := range path {
		if e.Provenance != "inferred" {
			continue
		}
		for _, id := range []string{e.Source, e.Target} {
			n, ok := node(id)
			if !ok || n.Kind != entrypoint.KindCommand && n.Kind != entrypoint.KindTool {
				continue
			}
			attrs := n.Attributes
			if t, ok := n.Attributes["tier"]; !ok || t == nil || t == entrypoint.TierFact {
				// A refined fact record (row EF-18): its inferred handler
				// edge holds under the refinement's assumptions.
				r, refined := entrypoint.Refinement(n)
				if !refined {
					continue
				}
				attrs = r
			}
			var releases []string
			if list, ok := attrs["releases_read"].([]any); ok {
				for _, x := range list {
					m, _ := x.(map[string]any)
					lib, _ := m["library"].(string)
					rel, _ := m["release"].(string)
					if lib != "" && rel != "" {
						releases = append(releases, lib+"@"+rel)
					}
				}
			}
			if release, _ := attrs["version_read"].(string); len(releases) == 0 && release != "" {
				releases = []string{release}
			}
			for _, a := range assumesOf(attrs["assumes"]) {
				if seen[a] {
					continue
				}
				seen[a] = true
				texts, known := entrypoint.AssumptionTextsRead(a, releases)
				if !known {
					texts = []string{"not in the assumption list of this version of Graphvein: no meaning claimed"}
				}
				for _, text := range texts {
					out = append(out, EntryAssumption{ID: a, Text: text})
				}
			}
		}
	}
	return out
}

// assumesOf reads a stored assumption id list.
func assumesOf(v any) []string {
	var out []string
	switch list := v.(type) {
	case []string:
		out = append(out, list...)
	case []any:
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
