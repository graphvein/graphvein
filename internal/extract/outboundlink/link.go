// Package outboundlink is the endpoint linker every server-side outbound
// pass shares (ADR 0107, row PL-L8 of docs/contract/claims/outbound-http.md
// inside the repository): a call whose base the identity layer places on
// one endpoint (a service folder) is matched by method and path only
// against that endpoint's routes, never against the repository's other
// routes, with the shared client matcher's rules (tiers, specificity,
// scope, LF-1 and LF-2). An unplaced call is never linked: a path that
// matches exactly one literal route of the repository is only its
// suggested target. The Go and Python passes use the same linker, the
// same service_identity attribute, the same branch rule and the same
// external system record, so one call reads the same whatever its
// language.
package outboundlink

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// Linker matches placed calls against the routes of their endpoint. It
// builds one stored-route matcher per endpoint, once, and the
// repository-wide matcher for suggested targets only when asked.
type Linker struct {
	routes     []contract.Node
	matchers   map[string]clients.RouteMatcher
	every      clients.RouteMatcher
	everyBuilt bool
}

// New reads the route nodes among nodes.
func New(nodes []contract.Node) *Linker {
	l := &Linker{matchers: map[string]clients.RouteMatcher{}}
	for _, n := range nodes {
		if n.Kind == "route" {
			l.routes = append(l.routes, n)
		}
	}
	return l
}

// Routes are the routes the linker reads.
func (l *Linker) Routes() []contract.Node { return l.routes }

// endpointMatcher returns the stored-route matcher of one endpoint (its
// folder minus the folders of the services nested in it).
func (l *Linker) endpointMatcher(id outbound.Identity) clients.RouteMatcher {
	key := id.Endpoint + "\x00" + strings.Join(id.Exclude, "\x00") + "\x01" + strings.Join(id.More, "\x00")
	if m, ok := l.matchers[key]; ok {
		return m
	}
	var routes []contract.Node
	for _, n := range l.routes {
		if id.Covers(n.File) {
			routes = append(routes, n)
		}
	}
	m := clients.NewStoredRouteMatcher(routes)
	l.matchers[key] = m
	return m
}

// Placed is the outcome of row PL-L8 for one placed alternative.
type Placed struct {
	Status     string
	Match      string
	Candidates []string
	Count      int
	Confidence float64
	// Assumes are the identity's sets, then the matcher's.
	Assumes []string
	// Reason is the OB-A10 reason of status unplaced: the path holds `//`
	// or a dot segment the client sends as written.
	Reason string
}

// EndpointPath is the path a placed call's endpoint receives: the
// gateway's forwarded path after a hop, else the base's path and the
// call's as the client joins them (row OB-A11).
func EndpointPath(id outbound.Identity, template, join string) string {
	if id.GatewayPath != "" {
		return id.GatewayPath
	}
	return outbound.JoinPath(id.BasePath, template, join)
}

// Origin is the origin of a placed identity's resolved base.
func Origin(id outbound.Identity) string {
	if id.Host == "" {
		return ""
	}
	scheme := id.Scheme
	if scheme == "" {
		scheme = "http"
	}
	origin := scheme + "://" + id.Host
	if id.Port != "" {
		origin += ":" + id.Port
	}
	return origin
}

// Link matches one placed alternative whose full path (the base path
// already joined) is full. The method must be known: a call whose method
// the pass does not read is not matched (status dynamic). A match only on
// routes whose prefix is not read from code is unmatched (the endpoint's
// own prefix is not proven). The confidence is the lower of the matcher's
// tier and the evidence band of the identity's sets.
func (l *Linker) Link(id outbound.Identity, method, full string, trailing, test bool) Placed {
	if method == "" {
		return Placed{Status: "dynamic", Candidates: []string{}}
	}
	if reason := outbound.PathReason(full); reason != "" {
		// Row OB-A10: which route receives the path is the server's own
		// handling of `//` and dot segments, not read.
		return Placed{Status: outbound.CallStatusUnplaced, Candidates: []string{}, Reason: reason}
	}
	scope := ""
	if test {
		scope = "test"
	}
	r := l.endpointMatcher(id).Call(clients.CallRequest{Method: method, Template: full, Scope: scope, Base: "none", Origin: Origin(id), TrailingSlash: trailing})
	out := Placed{Status: r.Status, Match: r.Match, Candidates: r.Candidates, Count: r.CandidateCount}
	if out.Candidates == nil {
		out.Candidates = []string{}
	}
	if r.Status != "linked" {
		return out
	}
	if r.UnknownPrefix {
		out.Status, out.Match = "unmatched", ""
		return out
	}
	out.Confidence = r.Confidence
	if id.Confidence < out.Confidence {
		out.Confidence = id.Confidence
	}
	out.Assumes = append(append([]string(nil), id.Assumes...), r.Assumes...)
	return out
}

// Edge is the calls_route link of a placed call (row PL-L8): inferred,
// at the link's confidence.
func Edge(call, target, file string, span contract.Span, confidence float64) contract.Edge {
	e := facts.Edge("calls_route", call, target, file, span)
	e.Provenance, e.Confidence = "inferred", confidence
	return e
}

// Suggested is the suggested target of an unplaced call (row SI-6): the
// one route of the repository its method and path match exactly, for the
// Help kind. It is never a link. A catch-all or root route answers any
// path and is never suggested, nor is a match only on routes whose prefix
// is not read.
func (l *Linker) Suggested(method, template string, trailing, test bool) (string, bool) {
	if method == "" || template == "" || outbound.PathReason(template) != "" {
		return "", false
	}
	if !l.everyBuilt {
		l.every, l.everyBuilt = clients.NewStoredRouteMatcher(l.routes), true
	}
	scope := ""
	if test {
		scope = "test"
	}
	r := l.every.Call(clients.CallRequest{Method: method, Template: template, Scope: scope, Base: "none", TrailingSlash: trailing})
	if r.Status != "linked" || r.UnknownPrefix || len(r.Candidates) != 1 {
		return "", false
	}
	for _, n := range l.routes {
		if n.Identity == r.Candidates[0] && !LiteralRoute(n) {
			return "", false
		}
	}
	return r.Candidates[0], true
}

// LiteralRoute reports whether one of a route's path templates has a
// literal segment (not `/`, `{x}` or a catch-all): only such a route is a
// suggested target.
func LiteralRoute(n contract.Node) bool {
	// The paths attribute is []any once stored and a framework's typed
	// slice in memory: read both through their JSON form.
	var entries []struct {
		Template *string `json:"template"`
	}
	data, err := json.Marshal(n.Attributes["paths"])
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return false
	}
	var templates []string
	for _, e := range entries {
		if e.Template != nil {
			templates = append(templates, *e.Template)
		}
	}
	for _, t := range templates {
		for _, seg := range strings.Split(t, "/") {
			if seg != "" && !strings.HasPrefix(seg, "{") && !strings.HasPrefix(seg, "*") && !strings.HasPrefix(seg, ":") {
				return true
			}
		}
	}
	return false
}

// AssumeBranch is the branch assumption of a call alternative an if, a
// switch or a match over literal cases picks (developer decision
// 2026-12-13, row OB-A9).
const AssumeBranch = outbound.AssumeBranch

// WithBranch adds the branch assumption (SI-V19) to the identity of one
// alternative a branch at file:line picks: the link holds on the
// executions that take that branch. The target is the service or
// external host the alternative names; the confidence is the lower of
// the identity's and the band of the row and SI-V19. A set without an
// entry or text gives no link (SI-6 base_not_read).
func WithBranch(id outbound.Identity, file string, line int) outbound.Identity {
	target := id.Service
	if id.ExternalHost != "" {
		target = id.ExternalHost
	}
	text, ok := outbound.AssumptionText(AssumeBranch, map[string]string{"file:line": file + ":" + strconv.Itoa(line), "target": target})
	c, ok2 := Confidence(id.Row, []string{AssumeBranch})
	if !ok || !ok2 || target == "" {
		return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
	}
	id.Assumes = append(append([]string(nil), id.Assumes...), AssumeBranch)
	id.Texts = append(append([]string(nil), id.Texts...), text)
	if id.Confidence == 0 || c < id.Confidence {
		id.Confidence = c
	}
	return id
}

// Confidence is the confidence of an inferred link of an SI row naming
// the assumption sets assumes: the lowest of the sets' evidence band
// confidences (entry.InferredFamily.Band over outbound.Inferred), false
// when a set has no entry or is withheld.
func Confidence(row string, assumes []string) (float64, bool) {
	if len(assumes) == 0 {
		return 0, false
	}
	low := 1.0
	for _, set := range assumes {
		found := false
		for _, e := range outbound.Inferred {
			if e.Row != row || e.Set != set {
				continue
			}
			c, _, ok := entry.InferredFamily{Family: e.Row, Set: e.Set, Adjudicated: e.Adjudicated, Wrong: e.Wrong}.Band()
			if !ok {
				return 0, false
			}
			found = true
			if c < low {
				low = c
			}
		}
		if !found {
			return 0, false
		}
	}
	return low, true
}

// IdentityAttribute is the service_identity attribute of an answer, the
// same for every language: row, identity, endpoint, the assumption ids
// and their filled texts, the source (marked local when the file is not
// committed), the gateway of SI-G4, the reason of SI-6 and the candidate
// services of local_port_not_unique (preset choices for the Help kind), and
// the scheme of an external host that a variable's value names.
func IdentityAttribute(id outbound.Identity) map[string]any {
	out := map[string]any{"row": id.Row}
	if id.Identity != "" {
		out["identity"] = id.Identity
	}
	if id.Endpoint != "" {
		out["endpoint"] = id.Endpoint
	}
	if len(id.More) > 0 {
		out["endpoints"] = append([]string{id.Endpoint}, id.More...)
	}
	if id.Address != "" {
		out["address"] = id.Address
		if id.AddressFrom != "" {
			out["address_from"] = id.AddressFrom
		}
		if id.AddressPath != "" && !id.Placed {
			out["address_path"] = id.AddressPath
		}
	}
	if len(id.Assumes) > 0 {
		out["assumes"] = append([]string(nil), id.Assumes...)
	}
	if len(id.Texts) > 0 {
		out["assumption_texts"] = append([]string(nil), id.Texts...)
	}
	if id.Source != "" {
		out["source"] = id.Source
		if id.Local {
			out["source_local"] = true
		}
	}
	if id.Row == outbound.RowGatewayNotRead && id.Service != "" {
		out["gateway"] = id.Service
		if id.GatewayForm != "" {
			out["gateway_form"] = id.GatewayForm
		}
	}
	if id.Gateway != "" && id.GatewayPath != "" {
		out["gateway"] = id.Gateway
		out["gateway_route"] = id.GatewayRoute
		out["gateway_path"] = id.GatewayPath
	}
	if id.ExternalHost != "" && id.Row != outbound.RowExternalLiteral && id.Scheme != "" {
		// The call holds no origin: its host is the value of a variable.
		out["scheme"] = id.Scheme
	}
	if id.Reason != "" {
		out["reason"] = id.Reason
	}
	if len(id.Candidates) > 0 {
		out["candidates"] = append([]string(nil), id.Candidates...)
	}
	return out
}

// External is the external_system record of an answer's host and the
// call's calls_external edge: a fact for SI-E1, inferred at the evidence
// band of the sets it names for SI-E2 or a conditional alternative. The
// index keeps one record per host whichever pass names it.
func External(call, file string, span contract.Span, id outbound.Identity, confidence float64, conditional bool) (contract.Node, contract.Edge) {
	node := outbound.ExternalSystemNode(id.ExternalHost)
	edge := facts.Edge(outbound.EdgeCallsExternal, call, node.Identity, file, span)
	if id.Row == outbound.RowExternalResolved || id.Row == outbound.RowDeclaredValue || conditional {
		edge.Provenance, edge.Confidence = "inferred", confidence
	}
	return node, edge
}

// DeclaredExternal is the answer of row SI-D for a call alternative
// whose base key clients.external_bases lists: a call to an external
// system declared by you, inferred at the declaration tier.
func DeclaredExternal(key string) outbound.Identity {
	return outbound.Identity{Row: outbound.RowDeclaredExternal, Identity: outbound.IdentityDeclaredExternal,
		Assumes: []string{outbound.AssumeDeclaredExternal}, Texts: []string{outbound.DeclaredText(outbound.AssumeDeclaredExternal, key)},
		Confidence: outbound.DeclaredConfidence}
}

// DeclaredExternalRecord is the external_system record and calls_external
// edge of a call declared external (row SI-D): the node is the key's host
// for an origin key, else a record named by the key; the edge is inferred
// at the declaration tier.
func DeclaredExternalRecord(call, file string, span contract.Span, key string) (contract.Node, contract.Edge) {
	node := outbound.DeclaredExternalNode(key)
	edge := facts.Edge(outbound.EdgeCallsExternal, call, node.Identity, file, span)
	edge.Provenance, edge.Confidence = "inferred", outbound.DeclaredConfidence
	return node, edge
}

// ExternalName is what a declared external call's external_host names:
// the host of an origin key, else the key.
func ExternalName(key string) string {
	n := outbound.DeclaredExternalNode(key)
	if h, _ := n.Attributes["host"].(string); h != "" {
		return h
	}
	return key
}

// Example matches a call alternative declared an example (row SI-D2) by
// the rules of row SI-7: against every route of the repository, as the
// in-repository rules of the same form (an origin when the base is a
// literal one, else an unresolved base). It is never matched across
// repositories.
func (l *Linker) Example(method, template, origin string, trailing, test bool) clients.CallResult {
	if method == "" || template == "" {
		return clients.CallResult{Status: "unmatched", Candidates: []string{}}
	}
	if outbound.PathReason(template) != "" {
		return clients.CallResult{Status: outbound.CallStatusUnplaced, Candidates: []string{}}
	}
	if !l.everyBuilt {
		l.every, l.everyBuilt = clients.NewStoredRouteMatcher(l.routes), true
	}
	scope := ""
	if test {
		scope = "test"
	}
	req := clients.CallRequest{Method: method, Template: template, Scope: scope, Base: "unresolved", TrailingSlash: trailing}
	if origin != "" {
		req.Base, req.Origin = "none", origin
	}
	r := l.every.Call(req)
	if r.Candidates == nil {
		r.Candidates = []string{}
	}
	return r
}

// DeclaredService answers row SI-D3 for an alternative no SI row places:
// the identity of the service the user declared its base key (value
// d.Services[key]), placed by the identity layer, or ok false when the
// key has no such declaration or r cannot place declarations. A placed
// identity is linked as any placed call (Link); a member declaration is
// unplaced with reason declared_member, for the project pass.
func DeclaredService(r outbound.Resolver, d outbound.Declarations, key string) (outbound.Identity, string, bool) {
	value := d.Services[secretclass.StoredText(key)]
	if key == "" || value == "" || d.Declared(key) != outbound.IdentityDeclaredService {
		return outbound.Identity{}, "", false
	}
	sr, ok := r.(outbound.ServiceResolver)
	if !ok {
		return outbound.Identity{}, "", false
	}
	return sr.DeclaredService(key, value), value, true
}

// DeclaredValue answers row SI-D4 for an alternative no SI row places
// whose base expression a clients.env_bases declaration names: the
// identity the declared origin's host and port give (placed, external, or
// unplaced with its reason), and the declaration. declared is false when
// no declaration names the expression; applies is false when one does
// but its value has no host (a path value never places a server-side
// call), or r cannot place declarations.
func DeclaredValue(r outbound.Resolver, d outbound.Declarations, file, expression, path string) (id outbound.Identity, v outbound.DeclaredValue, declared, applies bool) {
	v, declared = d.Value(expression)
	if !declared {
		return outbound.Identity{}, v, false, false
	}
	vr, ok := r.(outbound.ValueResolver)
	if !ok {
		return outbound.Identity{}, v, true, false
	}
	id = vr.DeclaredValue(file, v, path)
	return id, v, true, id.Row != ""
}
