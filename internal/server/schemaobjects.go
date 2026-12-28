package server

import (
	"context"
	"net/url"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds GET /api/v0/schema/objects (ADR 0130, docs/cli/serve.md):
// what a Supabase project has besides tables, for the Schema section's
// groups Functions, Storage buckets and Edge functions, each with the code
// that uses it. It reads stored records only.

type schemaObjectsResponse struct {
	APIVersion int       `json:"api_version"`
	Repository string    `json:"repository"`
	Index      *lastRun  `json:"index"`
	IDE        ideStatus `json:"ide"`
	// The three lists are in name order, each empty when the index has no
	// such record.
	Functions     []schemaObject `json:"functions"`
	Buckets       []schemaObject `json:"buckets"`
	EdgeFunctions []schemaObject `json:"edge_functions"`
}

// schemaObject is one function, bucket or edge function.
type schemaObject struct {
	Node presentedNode `json:"node"`
	// Definition links the statement with a function's current body, which
	// may be in a later migration than the one that created it; null for
	// the others.
	Definition *schemaDefinition `json:"definition"`
	// UsedBy are the linked users in file and line order, PossibleUsers the
	// calls whose name was not decided and that may mean this record.
	UsedBy        []schemaObjectUse `json:"used_by"`
	PossibleUsers []schemaObjectUse `json:"possible_users"`
}

type schemaDefinition struct {
	File string         `json:"file"`
	Line int            `json:"line"`
	Link *query.IDELink `json:"ide"`
}

// schemaObjectUse is one place that uses an object: the owner of the call
// and the call's line.
type schemaObjectUse struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Name          string         `json:"name"`
	QualifiedName string         `json:"qualified_name"`
	File          string         `json:"file"`
	Line          int            `json:"line"`
	Link          *query.IDELink `json:"ide"`
	// Test marks a caller in test code.
	Test bool `json:"test"`
	// Wording, Provenance, Confidence, Operations, Methods and Assumes
	// describe a linked use; Reason says why a possible one is open.
	Wording    string   `json:"wording,omitempty"`
	Provenance string   `json:"provenance,omitempty"`
	Confidence float64  `json:"confidence,omitempty"`
	Operations []string `json:"operations,omitempty"`
	Methods    []string `json:"methods,omitempty"`
	Assumes    []string `json:"assumes,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

func computeSchemaObjects(h *apiHandler, q url.Values) (readFunc, error) {
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out := schemaObjectsResponse{Repository: h.opt.Repository, Index: indexOf(runs), IDE: p.ide}
		uses, err := objectUses(rd, p)
		if err != nil {
			return nil, err
		}
		for _, l := range []struct {
			kind string
			to   *[]schemaObject
		}{{"db_function", &out.Functions}, {"storage_bucket", &out.Buckets}, {"edge_function", &out.EdgeFunctions}} {
			nodes, err := rd.nodes(l.kind)
			if err != nil {
				return nil, err
			}
			sort.SliceStable(nodes, func(i, j int) bool {
				if nodes[i].Name != nodes[j].Name {
					return nodes[i].Name < nodes[j].Name
				}
				return nodes[i].Identity < nodes[j].Identity
			})
			*l.to = []schemaObject{}
			for _, n := range nodes {
				o := schemaObject{Node: p.node(n), Definition: definitionOf(p, n), UsedBy: uses.linked[n.Identity], PossibleUsers: uses.possible[n.Identity]}
				if o.UsedBy == nil {
					o.UsedBy = []schemaObjectUse{}
				}
				if o.PossibleUsers == nil {
					o.PossibleUsers = []schemaObjectUse{}
				}
				*l.to = append(*l.to, o)
			}
		}
		return out, nil
	}, nil
}

func definitionOf(p *presenter, n contract.Node) *schemaDefinition {
	d, _ := n.Attributes["definition"].(map[string]any)
	file, isFile := d["file"].(string)
	span, isSpan := spanOf(d["span"])
	if !isFile || !isSpan {
		return nil
	}
	return &schemaDefinition{File: file, Line: span.StartLine, Link: p.link(file, span)}
}

type objectUseIndex struct{ linked, possible map[string][]schemaObjectUse }

// objectUses reads the users of every object: the CH16 edges, one entry per
// call, and the open calls that have the object among their candidates.
func objectUses(rd *reader, p *presenter) (objectUseIndex, error) {
	out := objectUseIndex{linked: map[string][]schemaObjectUse{}, possible: map[string][]schemaObjectUse{}}
	var edges []contract.Edge
	owners := []string{}
	for kind := range resourceEdgeKinds {
		list, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, kind)
		if err != nil {
			return out, err
		}
		for _, e := range list {
			edges = append(edges, e)
			owners = append(owners, e.Source)
		}
	}
	nodes, err := rd.byIdentity(distinct(owners))
	if err != nil {
		return out, err
	}
	use := func(n contract.Node, file string, line int) schemaObjectUse {
		return schemaObjectUse{ID: n.Identity, Kind: n.Kind, Name: n.Name, QualifiedName: n.QualifiedName, File: file, Line: line,
			Link: p.link(file, contract.Span{StartLine: line, EndLine: line}), Test: n.Attributes["scope"] == "test"}
	}
	for _, e := range edges {
		n, ok := nodes[e.Source]
		if !ok {
			continue
		}
		var access map[string]any
		for _, entry := range objects(n.Attributes["supabase_access"]) {
			if entry["kind"] == e.Kind && entry["target"] == e.Target {
				access = entry
			}
		}
		for _, ev := range e.Evidence {
			u := use(n, ev.File, ev.Span.StartLine)
			u.Wording, u.Provenance, u.Confidence = chainWording["CH16"][e.Kind][0], e.Provenance, e.Confidence
			u.Operations, u.Methods, u.Assumes = stringList(access["operations"]), stringList(access["methods"]), stringList(access["assumes"])
			out.linked[e.Target] = append(out.linked[e.Target], u)
		}
	}
	for _, kind := range []string{"function", "method", "file"} {
		list, err := rd.s.Nodes(rd.ctx, rd.repo, store.Query{Kind: kind, Attribute: "supabase_access_unknown"})
		if err != nil {
			return out, err
		}
		for _, n := range list {
			for _, entry := range objects(n.Attributes["supabase_access_unknown"]) {
				line := siteLine(entryInt(entry, "line"))
				for _, id := range stringList(entry["candidates"]) {
					u := use(n, n.File, line)
					u.Reason, _ = entry["reason"].(string)
					out.possible[id] = append(out.possible[id], u)
				}
			}
		}
	}
	for _, m := range []map[string][]schemaObjectUse{out.linked, out.possible} {
		for _, list := range m {
			sort.SliceStable(list, func(i, j int) bool {
				a, b := list[i], list[j]
				if a.File != b.File {
					return a.File < b.File
				}
				if a.Line != b.Line {
					return a.Line < b.Line
				}
				return a.Wording < b.Wording
			})
		}
	}
	return out, nil
}
