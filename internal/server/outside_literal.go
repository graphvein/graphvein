package server

import (
	"fmt"
	"maps"
	"net/url"
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/store"
)

// This file gives the pages one answer to "which outside systems does the
// project call" (row CE9 of architecture-graph.md, row SO-9 of the security
// overview, ADR 0147): a call whose every address is a written public host goes
// outside, whether or not the library that sends it was proven, and the map
// shows the hosts Security lists.

// settleCall gives a client call the status that every view shows and counts:
// the stored one, "external" (settleOutside), or that of a call that a route may
// answer although it is not linked (clients.GroupStatus).
func settleCall(n *contract.Node) {
	if n.Kind != httpTransport.CallKind {
		return
	}
	settleOutside(n)
	if status := clients.GroupStatus(n.Attributes); status != statusOf(*n) {
		n.Attributes = maps.Clone(n.Attributes)
		n.Attributes["status"] = status
	}
}

// settleOutside gives such a call the status "external". The index leaves it
// unmatched when a page may have made it, and unplaced when the client was not
// proven; neither makes it a call of one of the project's routes.
func settleOutside(n *contract.Node) {
	status := statusOf(*n)
	if status != "unmatched" && (status != statusUnplacedCall || n.Attributes["unplaced_reason"] != outbound.ReasonClientNotRead) {
		return
	}
	paths := objects(n.Attributes["paths"])
	if len(paths) == 0 {
		return
	}
	settled := make([]any, len(paths))
	host := ""
	for i, p := range paths {
		origin, _ := p["origin"].(string)
		u, err := url.Parse(origin)
		if origin == "" || err != nil || !outbound.PublicHost(u.Hostname()) || !slices.Contains([]any{"unmatched", statusUnplacedCall, "external"}, p["status"]) {
			return
		}
		host = u.Hostname()
		p = maps.Clone(p)
		p["status"], p["external_host"] = "external", host
		settled[i] = p
	}
	n.Attributes = maps.Clone(n.Attributes)
	n.Attributes["status"], n.Attributes["paths"] = "external", settled
	if len(paths) == 1 {
		n.Attributes["external_host"] = host
	}
}

// clientNotProven reports a call whose sender is only taken for an HTTP
// client: `httpClient.Value().Do(request)`.
func clientNotProven(n contract.Node) bool {
	return n.Attributes["unplaced_reason"] == outbound.ReasonClientNotRead
}

// clientNotProvenConfidence is that of a call that rests on it. The assumption
// has not been judged on its own yet.
const clientNotProvenConfidence = 0.3

// outsideOfMap are the outside systems of the security overview for the map.
func outsideOfMap(rd *reader, m *archModel) ([]outsideRow, error) {
	in := securityInput{tests: m.tests, docs: m.docs}
	for _, attribute := range []string{clientsnotread.Attribute, clients.BaseClassAttribute} {
		files, err := rd.s.Nodes(rd.ctx, rd.repo, store.Query{Kind: "file", Attribute: attribute})
		if err != nil {
			return nil, fmt.Errorf("reading the files with %s: %w", attribute, err)
		}
		for _, f := range files {
			if !slices.ContainsFunc(in.files, func(g contract.Node) bool { return g.Identity == f.Identity }) {
				in.files = append(in.files, f)
			}
		}
	}
	facts, err := readOutside(rd.ctx, rd, in)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(facts.rows, func(r outsideRow) bool { return !counted(r.Group) }), nil
}
