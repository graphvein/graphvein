package server

import (
	"fmt"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
)

// External systems (row CE9, ADR 0107): one card per external host the
// repository's calls target (an external_system node, deduplicated by host
// across languages by the indexer), with its callers per component. A
// calls_external edge is a fact for a literal public host (SI-E1) and
// inferred, with the identity's assumptions, for a resolved variable base
// (SI-E2) or an alternative a branch picks (SI-V19).

// externalCardPrefix names the card of an external system.
const externalCardPrefix = "external:"

// archExternal is one external system card.
type archExternal struct {
	ID   string `json:"id"`
	Host string `json:"host"`
	Row  string `json:"row"`
	// Calls counts the calls of every caller; Facts and Inferred split
	// them by the edge's provenance.
	Calls    int `json:"calls"`
	Facts    int `json:"facts"`
	Inferred int `json:"inferred"`
	// Declared counts the calls a clients.external_bases declaration
	// made external (row SI-D): "declared by you".
	Declared int                  `json:"declared,omitempty"`
	Callers  []archExternalCaller `json:"callers"`
}

// archExternalCaller is one component's calls to an external system.
type archExternalCaller struct {
	Component string `json:"component"`
	Calls     int    `json:"calls"`
	Facts     int    `json:"facts"`
	Inferred  int    `json:"inferred"`
	// Weakest is the lowest confidence among its inferred calls (0 when
	// every call is a fact).
	Weakest float64 `json:"weakest"`
}

// externalSystems builds the CE9 cards from the stored calls_external
// edges; a test-scope caller is left out of the production scope.
func externalSystems(rd *reader, m *archModel, scope string, testSource func(string) bool, g *archGraph) ([]*archExternal, error) {
	edges, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, "calls_external")
	if err != nil {
		return nil, fmt.Errorf("reading calls_external edges: %w", err)
	}
	hosts := map[string]string{}
	for _, n := range m.nodesByKind["external_system"] {
		host, _ := n.Attributes["host"].(string)
		if host == "" {
			host = n.Name
		}
		hosts[n.Identity] = host
	}
	declared := map[string]bool{}
	for _, n := range m.nodesByKind["client_call"] {
		if k, _ := n.Attributes["declared_base"].(string); k != "" {
			declared[n.Identity] = true
		}
		for _, e := range anyList(n.Attributes["paths"]) {
			if p, ok := e.(map[string]any); ok && p["declared_base"] != nil && p["status"] == "external" {
				declared[n.Identity] = true
			}
		}
	}
	cards := map[string]*archExternal{}
	callers := map[string]map[string]*archExternalCaller{}
	calls := map[string]contract.Node{}
	for _, n := range m.nodesByKind["client_call"] {
		calls[n.Identity] = n
	}
	for _, e := range edges {
		host, ok := hosts[e.Target]
		component := m.componentOf(e.Source)
		if !ok || component == "" {
			continue
		}
		if scope == scopeProduction && testSource(e.Source) {
			g.testEdges["external"]++
			continue
		}
		if n, ok := calls[e.Source]; ok && scope == scopeProduction && (n.Attributes["scope"] == "documentation" || secretplaces.Group(n.File, m.tests, m.docs) == secretplaces.GroupDocumentation) {
			// Security counts no example either: one number on both pages.
			continue
		}
		tagRow("CE9")
		card := cards[host]
		if card == nil {
			card = &archExternal{ID: externalCardPrefix + host, Host: host, Row: "CE9", Callers: []archExternalCaller{}}
			cards[host] = card
			callers[host] = map[string]*archExternalCaller{}
		}
		c := callers[host][component]
		if c == nil {
			c = &archExternalCaller{Component: component}
			callers[host][component] = c
		}
		card.Calls++
		c.Calls++
		if declared[e.Source] {
			tagRow("CE9/declared")
			card.Declared++
		}
		if e.Provenance == "fact" {
			card.Facts++
			c.Facts++
			continue
		}
		tagRow("CE9/inferred")
		card.Inferred++
		c.Inferred++
		if c.Weakest == 0 || e.Confidence < c.Weakest {
			c.Weakest = e.Confidence
		}
	}
	// The other calls to a host outside, as Security lists them: an address
	// of a client that was not proven or that a page may call, a client that
	// is not read, and what a class hands to its base class.
	rows, err := outsideOfMap(rd, m)
	if err != nil {
		return nil, err
	}
	linked := map[string]bool{}
	for _, e := range edges {
		linked[e.Source] = true
	}
	for _, r := range rows {
		for _, p := range r.Places {
			component := m.componentOfFile(p.File)
			if p.ID != "" && linked[p.ID] || component == "" {
				continue
			}
			tagRow("CE9/listed")
			card := cards[r.Host]
			if card == nil {
				card = &archExternal{ID: externalCardPrefix + r.Host, Host: r.Host, Row: "CE9", Callers: []archExternalCaller{}}
				cards[r.Host] = card
				callers[r.Host] = map[string]*archExternalCaller{}
			}
			c := callers[r.Host][component]
			if c == nil {
				c = &archExternalCaller{Component: component}
				callers[r.Host][component] = c
			}
			card.Calls++
			c.Calls++
			confidence := 0.0
			switch {
			case p.securityInferred != nil:
				confidence = p.Confidence
			case clientNotProven(calls[p.ID]):
				confidence = clientNotProvenConfidence
			}
			if confidence == 0 {
				card.Facts++
				c.Facts++
				continue
			}
			card.Inferred++
			c.Inferred++
			if c.Weakest == 0 || confidence < c.Weakest {
				c.Weakest = confidence
			}
		}
	}
	var out []*archExternal
	for host, card := range cards {
		for _, c := range callers[host] {
			card.Callers = append(card.Callers, *c)
		}
		sort.Slice(card.Callers, func(i, j int) bool { return card.Callers[i].Component < card.Callers[j].Component })
		out = append(out, card)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return out, nil
}
