package changes

import (
	"fmt"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/rpc"
)

// This file holds the two tiers of CLI commands and MCP tools in change
// impact (T104 design record D2, Revision 10 of the contract): a step of
// relation I17, I18 or I19 that rests on an inferred record is inferred,
// says "may" and carries the record's assumptions with their texts, as
// I8 does for inferred table access (ADR 0056).

// EntryAssumption is one assumption an inferred CLI or MCP step holds
// under (entrypoint.Assumptions), with the text users see.
type EntryAssumption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// entryRelations are the relations whose steps can rest on an inferred
// command or tool, with the wording of an inferred step.
var entryRelations = map[string]string{
	"I17": "may be handled by the changed code",
	"I18": "may be handled by the changed code",
	"I19": "may have this subcommand",
}

// unknownEntryAssumption is the text of an assumption id this version
// does not list: its meaning is not claimed.
const unknownEntryAssumption = "not in the assumption list of this version of Graphvein: no meaning claimed"

// entryAssumptionsOf gives each id its text, in the order of the list.
func entryAssumptionsOf(ids []string) []EntryAssumption {
	out := make([]EntryAssumption, 0, len(ids))
	for _, id := range ids {
		text, ok := entrypoint.AssumptionText(id)
		if !ok {
			text = unknownEntryAssumption
		}
		out = append(out, EntryAssumption{ID: id, Text: text})
	}
	return out
}

// stringsOf reads a stored string list.
func stringsOf(v any) []string {
	var out []string
	switch list := v.(type) {
	case []any:
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, list...)
	}
	return out
}

// entryInferred reports whether a CLI command or MCP tool is inferred
// (any stored tier but fact; no tier is a fact) and its assumption ids.
func entryInferred(n contract.Node) (bool, []string) {
	v, ok := n.Attributes["tier"]
	if !ok || v == nil || v == entrypoint.TierFact {
		return false, nil
	}
	var ids []string
	switch list := n.Attributes["assumes"].(type) {
	case []any:
		for _, x := range list {
			if s, ok := x.(string); ok {
				ids = append(ids, s)
			}
		}
	case []string:
		ids = append(ids, list...)
	}
	return true, ids
}

// entrySteps marks every I17..I19 step of the reached paths that rests on
// an inferred command or tool (either end, read from the graph the step
// was read from, the other side's graph when that one no longer holds
// it): the step becomes inferred (its stored edge already is when the
// family wrote it so; a fact edge to an inferred end is not trusted) and
// carries the assumptions of both ends. It runs before the paths' claims
// are decided, so such a path says "may depend on".
func (t *traversal) entrySteps() error {
	ids := map[string]bool{}
	for _, r := range t.visited {
		for _, s := range r.path.Steps {
			if _, ok := entryRelations[s.Relation]; !ok {
				continue
			}
			for _, id := range []string{s.Source, s.Target} {
				if k := identityKind(id); k == entrypoint.KindCommand || k == entrypoint.KindTool {
					ids[id] = true
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	nodes, err := t.readEntryNodes(ids)
	if err != nil {
		return err
	}
	inferred := map[string][]string{}
	refined := map[string][]string{}
	for id, n := range nodes {
		if yes, a := entryInferred(n); yes {
			inferred[id] = a
		} else if r, ok := entrypoint.Refinement(n); ok {
			// A refined fact record (row EF-18) is a fact: only a step
			// whose stored edge is inferred (the refinement's handler
			// edge) rests on the refinement's assumptions.
			refined[id] = stringsOf(r["assumes"])
		}
	}
	for _, r := range t.visited {
		for j := range r.path.Steps {
			s := &r.path.Steps[j]
			if _, ok := entryRelations[s.Relation]; !ok {
				continue
			}
			var list []string
			hit := false
			for _, id := range []string{s.Source, s.Target} {
				a, ok := inferred[id]
				if !ok && s.Provenance == "inferred" {
					a, ok = refined[id]
				}
				if ok {
					hit = true
					for _, x := range a {
						if !inList(list, x) {
							list = append(list, x)
						}
					}
				}
			}
			if !hit {
				continue
			}
			s.Provenance = "inferred"
			s.EntryAssumptions = entryAssumptionsOf(list)
		}
	}
	return nil
}

// readEntryNodes reads CLI commands and MCP tools of the walk: each from
// the graph the walk read it from (the head's for a seed), else from the
// other side's graph (a node one side no longer holds).
func (t *traversal) readEntryNodes(ids map[string]bool) (map[string]contract.Node, error) {
	out := map[string]contract.Node{}
	other := map[string]string{t.c.graph[head]: t.c.graph[base], t.c.graph[base]: t.c.graph[head]}
	byGraph := map[string][]string{}
	for _, id := range sortedKeys(ids) {
		g := t.graphs[id]
		if g == "" {
			g = t.c.graph[head]
		}
		byGraph[g] = append(byGraph[g], id)
	}
	read := func(g string, list []string) (missing []string, err error) {
		nodes, err := t.s.NodesByIdentity(t.ctx, g, list)
		if err != nil {
			return nil, fmt.Errorf("reading the commands and tools of reached steps: %w", err)
		}
		for _, n := range nodes {
			out[n.Identity] = n
		}
		for _, id := range list {
			if _, ok := out[id]; !ok {
				missing = append(missing, id)
			}
		}
		return missing, nil
	}
	for _, g := range sortedStringKeys(byGraph) {
		missing, err := read(g, byGraph[g])
		if err != nil {
			return nil, err
		}
		if o := other[g]; o != "" && o != g && len(missing) > 0 {
			if _, err := read(o, missing); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// entryLabels gives every path that reaches a CLI command or MCP tool the
// record's name as the user types or sees it (entrypoint.DisplayName) and
// its own tier, so row G9's list and the paths never show the node's
// internal name ("CLI docs find") and mark only an inferred record as
// one.
func (t *traversal) entryLabels(out *ImpactResult) error {
	ids := map[string]bool{}
	for _, p := range out.Paths {
		if p.Kind == entrypoint.KindCommand || p.Kind == entrypoint.KindTool {
			ids[p.Node] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	nodes, err := t.readEntryNodes(ids)
	if err != nil {
		return err
	}
	for i := range out.Paths {
		p := &out.Paths[i]
		n, ok := nodes[p.Node]
		if !ok || (p.Kind != entrypoint.KindCommand && p.Kind != entrypoint.KindTool) {
			continue
		}
		p.Label = entrypoint.DisplayName(n)
		p.RecordTier = entrypoint.TierFact
		if yes, _ := entryInferred(n); yes {
			p.RecordTier = entrypoint.TierInferred
		}
	}
	return nil
}

func sortedStringKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// entryKinds are the entry point kinds of row G9, in its order.
var entryKinds = []string{"route", "ipc_command", "server_action", rpc.KindProcedure, "edge_function", entrypoint.KindCommand, entrypoint.KindTool}

// ReachedEntry is one entry point an impact reaches (row G9): its path's
// node, kind, distance, claim, wording, provenance and confidence, and
// the assumptions of its steps (project link, link and entry
// assumptions), so a reader sees every route, command and tool a change
// reaches in one place.
type ReachedEntry struct {
	Node        string            `json:"node"`
	Kind        string            `json:"kind"`
	Distance    int               `json:"distance"`
	Claim       string            `json:"claim"`
	Wording     string            `json:"wording"`
	Provenance  string            `json:"provenance"`
	Confidence  *float64          `json:"confidence"`
	Repository  string            `json:"repository,omitempty"`
	Assumptions []EntryAssumption `json:"assumptions,omitempty"`
	// Label and RecordTier (CLI commands and MCP tools): the name the
	// user types or sees and the record's own tier, from the path.
	Label      string `json:"label,omitempty"`
	RecordTier string `json:"record_tier,omitempty"`
}

// entryPointsOf builds row G9's list from the paths.
func entryPointsOf(paths []Path) []ReachedEntry {
	rank := map[string]int{}
	for i, k := range entryKinds {
		rank[k] = i + 1
	}
	out := []ReachedEntry{}
	for _, p := range paths {
		if rank[p.Kind] == 0 {
			continue
		}
		r := ReachedEntry{Node: p.Node, Kind: p.Kind, Distance: p.Distance, Claim: p.Claim, Wording: p.Wording, Provenance: p.Provenance,
			Confidence: p.Confidence, Repository: p.Repository, Label: p.Label, RecordTier: p.RecordTier}
		seen := map[string]bool{}
		add := func(a EntryAssumption) {
			if key := a.ID + "\x00" + a.Text; !seen[key] {
				seen[key] = true
				r.Assumptions = append(r.Assumptions, a)
			}
		}
		for _, s := range p.Steps {
			for _, a := range s.EntryAssumptions {
				add(a)
			}
			for _, a := range s.LinkAssumptions {
				add(EntryAssumption{ID: a.ID, Text: a.Text})
			}
			if s.Assumption != "" {
				add(EntryAssumption{ID: "project_link", Text: s.Assumption})
			}
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if rank[a.Kind] != rank[b.Kind] {
			return rank[a.Kind] < rank[b.Kind]
		}
		if a.Distance != b.Distance {
			return a.Distance < b.Distance
		}
		if a.Node != b.Node {
			return a.Node < b.Node
		}
		return a.Repository < b.Repository
	})
	return out
}
