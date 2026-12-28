package query

import (
	"encoding/json"
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// assumedFiles are the identities of the files whose sites the path's
// inferred imports and calls edges come from: their nodes carry what those
// edges rest on (attribute edge_assumptions).
func assumedFiles(path []contract.Edge) []string {
	var out []string
	for _, e := range path {
		if e.Provenance != "inferred" || e.Kind != "imports" && e.Kind != "calls" {
			continue
		}
		for _, v := range e.Evidence {
			if id := fileIdentity(v.File); !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// edgeAssumptions lists, in path order and without repeats, the
// assumptions of the path's inferred imports and calls edges: those the
// file node names for a line of the edge's evidence (rows MA-3, WS-3 and
// WS-4 of docs/lang/typescript-structure.md, row PS-I8 of
// docs/lang/python-structure.md).
func edgeAssumptions(path []contract.Edge, node func(string) (contract.Node, bool)) []EntryAssumption {
	var out []EntryAssumption
	for _, e := range path {
		if len(assumedFiles([]contract.Edge{e})) == 0 {
			continue
		}
		for _, v := range e.Evidence {
			n, ok := node(fileIdentity(v.File))
			if !ok || n.Attributes[facts.EdgeAssumptionsAttribute] == nil {
				continue
			}
			var list []facts.EdgeAssumption
			data, err := json.Marshal(n.Attributes[facts.EdgeAssumptionsAttribute])
			if err != nil || json.Unmarshal(data, &list) != nil {
				continue
			}
			for _, a := range list {
				got := EntryAssumption{ID: a.ID, Text: a.Text}
				if slices.Contains(a.Lines, v.Span.StartLine) && !slices.Contains(out, got) {
					out = append(out, got)
				}
			}
		}
	}
	return out
}
