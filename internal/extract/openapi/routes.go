package openapi

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
)

// LinkOptions supplies current route proofs and deployment overrides at link time,
// so configuration edits do not invalidate language syntax caches.
type LinkOptions struct {
	Matcher   clients.RouteMatcher
	BasePaths map[string]string
	// Routes are the route nodes the matcher links to. When ShapeDepth is
	// nonzero, each route linked by exactly one documents_route edge gets
	// the committed operation's mapped shape items on its shape attribute
	// (T029 SH-O, docs/contract/claims/route-shape-spec.md); ShapeDepth is
	// the run's call-following depth limit, stored on a shape created here.
	Routes     []contract.Node
	ShapeDepth int
	// Programs decides which program an open route belongs to (row LF-4 of
	// docs/extract/clients.md); nil applies no such rule.
	Programs *clients.OpenRoutes
	// Files are the repository's files and Listeners those of the ports its
	// programs listen on: they tell which folder is a server of its own (row
	// OA-R2).
	Files, Listeners []string
}

// openOperation is an operation an open route of another program takes or
// ties; take stores its links.
type openOperation struct {
	node contract.Node
	take func([]contract.Edge)
}

// unplaced reports an operation row LF-4 decides: a route path without a
// literal segment is among its candidates, and the layout does not place
// the document with that route's program.
func (p *pass) unplaced(n contract.Node) bool {
	if p.options.Programs == nil {
		return false
	}
	for _, entry := range n.Attributes["paths"].([]map[string]any) {
		if list, _ := entry["candidates"].([]string); p.options.Programs.Unplaced(n.File, list) {
			return true
		}
	}
	return false
}

// placeOpen links the waiting operations of one document, whose edges
// start at linked (row LF-4): an open route takes one only when another
// operation of the document links to that route's program by a path with a
// literal segment, and not under the document's own literal origins.
func (p *pass) placeOpen(linked int) {
	if len(p.open) == 0 {
		return
	}
	documented := map[string]bool{}
	for _, e := range p.edges[linked:] {
		if e.Kind != "documents_route" || e.Confidence < originFree {
			continue
		}
		for _, key := range p.options.Programs.Names(e.Target) {
			documented[key] = true
		}
	}
	for _, o := range p.open {
		o.take(p.linkOperation(o.node, p.options.Programs.Admitted(p.options.Matcher, o.node.File, documented)))
	}
	p.open = nil
}

// originFree is the confidence of an operation without literal origins.
const originFree = 0.9

// linkOperation matches an operation's paths and returns its links.
func (p *pass) linkOperation(n contract.Node, matcher clients.RouteMatcher) []contract.Edge {
	paths := n.Attributes["paths"].([]map[string]any)
	base, configured := "", false
	keyLength := -1
	for key, value := range p.options.BasePaths {
		length := len(key)
		if key == "." {
			length = 0
		}
		if (key == "." || n.File == key || strings.HasPrefix(n.File, key+"/")) && length > keyLength {
			base, configured, keyLength = value, true, length
		}
	}
	if configured {
		paths = []map[string]any{pathEntry(base, n.Attributes["path"].(string), []string{}, "configured")}
		n.Attributes["paths"], n.Attributes["path_count"] = paths, 1
	}
	scope, _ := n.Attributes["scope"].(string)
	status := "linked"
	rank := map[string]int{"linked": 0, "ambiguous": 1, "test_only": 2, "unmatched": 3, "unresolved": 4}
	byTarget := map[string]contract.Edge{}
	for _, entry := range paths {
		entry["status"], entry["match"] = "unresolved", nil
		entry["candidates"], entry["candidate_count"] = []string{}, 0
		if template, ok := entry["template"].(string); ok {
			// Row LF-1: the spec's servers are not proven to be this
			// repository's server, so a literal-free route is no candidate.
			origins, _ := entry["origins"].([]string)
			result := matcher.Exact(clients.ExactRequest{Method: n.Attributes["method"].(string), Template: template, Scope: scope, TrailingSlash: entry["trailing_slash"] == true, UnprovenOrigin: len(origins) > 0})
			entry["status"] = result.Status
			entry["candidates"], entry["candidate_count"] = result.Candidates, result.CandidateCount
			if result.Match != "" {
				entry["match"] = result.Match
			}
			if result.Status == "linked" {
				confidence := originFree
				if len(entry["origins"].([]string)) > 0 {
					confidence = 0.7
				}
				if result.Server != "" {
					// Row LF-4: the route takes any address.
					confidence = min(confidence, result.ServerConfidence)
					entry["assumes"], entry["server_assumption"] = result.Assumes, result.Server
				}
				target := result.Candidates[0]
				if old, exists := byTarget[target]; !exists || confidence > old.Confidence {
					byTarget[target] = contract.Edge{Type: "edge", Kind: "documents_route", Source: n.Identity, Target: target, Provenance: "inferred", Confidence: confidence, Evidence: []contract.Evidence{{File: n.File, Span: *n.Span}}}
				}
			}
		}
		if rank[entry["status"].(string)] > rank[status] {
			status = entry["status"].(string)
		}
	}
	n.Attributes["status"] = status
	targets := make([]string, 0, len(byTarget))
	for target := range byTarget {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	var edges []contract.Edge
	for _, target := range targets {
		edges = append(edges, byTarget[target])
	}
	return edges
}

// dropLoneAny withdraws the links of a document of several operations whose
// matching operations all reach one route, and that route answers every
// method (row OA-R1): such a route says nothing about an operation's method,
// however many operations match it, and a description of another program (a
// vendored API) shares common paths with this one, as /metrics. A base path
// the user configured for the document is evidence enough. start and linked
// are where the document's nodes and edges begin.
func (p *pass) dropLoneAny(start, linked int) {
	reached := map[string]bool{}
	for _, e := range p.edges[linked:] {
		if e.Kind == "documents_route" {
			reached[e.Target] = true
		}
	}
	if len(reached) != 1 {
		return
	}
	var matched []contract.Node
	operations := 0
	for _, n := range p.nodes[start:] {
		if n.Kind != "api_operation" {
			continue
		}
		operations++
		if n.Attributes["status"] == "unmatched" || n.Attributes["status"] == "unresolved" {
			continue
		}
		matched = append(matched, n)
		paths, _ := n.Attributes["paths"].([]map[string]any)
		for _, entry := range paths {
			if entry["resolution"] == "configured" {
				return
			}
			candidates, _ := entry["candidates"].([]string)
			for _, id := range candidates {
				reached[id] = true
			}
		}
	}
	if len(reached) != 1 || operations < 2 {
		return
	}
	if p.anyRoutes == nil {
		p.anyRoutes = map[string]bool{}
		for _, r := range p.options.Routes {
			p.anyRoutes[r.Identity] = r.Attributes["method"] == "ANY"
		}
	}
	for id := range reached {
		if !p.anyRoutes[id] {
			return
		}
	}
	kept := p.edges[:linked]
	for _, e := range p.edges[linked:] {
		if e.Kind != "documents_route" {
			kept = append(kept, e)
		}
	}
	p.edges = kept
	for _, n := range matched {
		paths, _ := n.Attributes["paths"].([]map[string]any)
		for _, entry := range paths {
			entry["status"], entry["match"] = "unmatched", nil
			entry["candidates"], entry["candidate_count"] = []string{}, 0
		}
		n.Attributes["status"] = "unmatched"
		delete(p.mapped, n.Identity)
	}
}

func (p *pass) coverage(file string, start int) {
	counts := map[string]int{}
	total := 0
	for _, n := range p.nodes[start:] {
		if n.Kind == "api_operation" {
			total++
			counts[n.Attributes["status"].(string)]++
		}
	}
	noun := "operations"
	if total == 1 {
		noun = "operation"
	}
	p.diagnostics = append(p.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: "openapi_coverage", Message: fmt.Sprintf("OpenAPI coverage: %d %s; linked=%d, ambiguous=%d, unmatched=%d, test_only=%d, unresolved=%d", total, noun, counts["linked"], counts["ambiguous"], counts["unmatched"], counts["test_only"], counts["unresolved"])})
}
