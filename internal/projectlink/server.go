package projectlink

import (
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/store"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
)

// Server-side calls (ADR 0107, rows PL-R14 to PL-R16 and PL-L8 of
// docs/contract/claims/outbound-http.md): a Python, Go or Rust call, or a
// TypeScript call proved server-side (row OB-TS5), is never matched by its
// path alone. The identity layer placed it in its own
// repository at indexing time (its endpoint is a service folder of that
// repository, and the in-repository linker applied PL-L8), so the pass
// keeps the member's own result for a placed call, records an external
// system (PL-R16) or a gateway it cannot read through (PL-R15), and links
// an unplaced call only through a consumes entry that covers it (SI-4,
// the declaration rows); any other unplaced call is PL-R14, with the one
// project route its path matches as the suggested target, never a link.

// The stored values of the outbound contract this pass reads (the
// package outbound names them; its tests read this package, so the values
// are repeated here and TestServerValues keeps them equal).
const (
	callStatusExternal = "external"
	callStatusUnplaced = "unplaced"
	rowGatewayNotRead  = "SI-G4"
	reasonBaseNotRead  = "base_not_read"
	libraryAngularJS   = "angularjs"
)

// serverLanguages are the languages whose calls are all server-side.
var serverLanguages = map[string]bool{"python": true, "go": true, "rust": true}

// serverIdentity is the stored service_identity attribute.
type serverIdentity struct {
	Row      string `json:"row"`
	Endpoint string `json:"endpoint"`
	Reason   string `json:"reason"`
	Gateway  string `json:"gateway"`
}

// serverPath is one alternative of a server-side call with its own
// identity (a call whose URL an if or a switch picks).
type serverPath struct {
	callPath
	Identity       *serverIdentity `json:"service_identity"`
	ExternalHost   string          `json:"external_host"`
	UnplacedReason string          `json:"unplaced_reason"`
	// EndpointPath is the path sent when a configured base adds to it.
	EndpointPath string `json:"endpoint_path"`
	// DeclaredBase is the base key a graphvein.yaml declaration names
	// (rows SI-D, SI-D2 of the outbound contract).
	DeclaredBase string `json:"declared_base"`
	// DeclaredService is the clients.service_bases value (row SI-D3):
	// `member:<repository>` names the member the call goes to (PL-L9).
	DeclaredService string `json:"declared_service"`
}

type serverAttributes struct {
	Language         string          `json:"language"`
	BaseEnv          string          `json:"base_env"`
	BaseEnvDefault   *string         `json:"base_env_default"`
	AuthorityHostEnv string          `json:"authority_host_env"`
	AuthorityPort    string          `json:"authority_port"`
	Identity         *serverIdentity `json:"service_identity"`
	ExternalHost     string          `json:"external_host"`
	UnplacedReason   string          `json:"unplaced_reason"`
	DeclaredBase     string          `json:"declared_base"`
	DeclaredService  string          `json:"declared_service"`
	Paths            *[]serverPath   `json:"paths"`
}

// serverSide reports whether n is a server-side call, and its attributes:
// a Python, Go or Rust call, or a TypeScript or JavaScript call the
// indexer proved server-side (attribute server_side, row OB-TS5). A page's
// AngularJS `$http` call (row SI-P1) is placed by the identity layer too,
// never by its path, and takes the same rows.
func serverSide(n contract.Node) (serverAttributes, bool) {
	language, _ := n.Attributes["language"].(string)
	side, _ := n.Attributes["server_side"].(string)
	library, _ := n.Attributes["library"].(string)
	if !serverLanguages[language] && side == "" && library != libraryAngularJS {
		return serverAttributes{}, false
	}
	var a serverAttributes
	if !decode(n.Attributes, &a) {
		return serverAttributes{Language: language}, true
	}
	return a, true
}

// GatewayReason is the reason of a PL-R15 outcome.
const GatewayReason = "gateway: this routing form is not read"

// serverCall classifies a server-side call alternative by alternative.
func (p *pass) serverCall(m *Member, n contract.Node, a callAttributes, sa serverAttributes) {
	if sa.Paths == nil || a.Paths == nil || len(*sa.Paths) == 0 {
		p.record(KindCallsRoute, m, n, "", RowUnknown)
		return
	}
	paths := *sa.Paths
	several := len(paths) > 1 || paths[0].Conditional
	for _, path := range paths {
		alt := path
		if !several {
			// One unconditional alternative: the call-level attributes.
			alt.Identity, alt.ExternalHost, alt.UnplacedReason = sa.Identity, sa.ExternalHost, sa.UnplacedReason
			if alt.DeclaredBase == "" {
				alt.DeclaredBase = sa.DeclaredBase
			}
			if alt.DeclaredService == "" {
				alt.DeclaredService = sa.DeclaredService
			}
			if alt.Status == "" {
				alt.Status = a.Status
			}
			if alt.Base == "" {
				alt.Base = a.Base
			}
			if alt.BaseExpression == nil && a.BaseExpression != "" {
				expression := a.BaseExpression
				alt.BaseExpression = &expression
			}
		}
		p.serverAlternative(m, n, a, sa, alt, several)
	}
}

func (p *pass) serverAlternative(m *Member, n contract.Node, a callAttributes, sa serverAttributes, path serverPath, several bool) {
	template := ""
	if path.Template != nil {
		template = *path.Template
	}
	recorded := func(id string) *Outcome {
		if !several {
			return p.record(KindCallsRoute, m, n, "", id)
		}
		return p.record(KindCallsRoute, m, n, template, id)
	}
	switch path.Status {
	case "linked", "ambiguous", "test_only", "wrapper":
		// PL-L8 inside the repository: the member's own result stands (a
		// declared request helper's own request: its call sites are the
		// calls).
		recorded(RowInRepository)
		return
	case "dynamic":
		recorded(RowDynamic)
		return
	case callStatusExternal:
		o := recorded(RowServerExternal)
		o.Reason = "external system " + path.ExternalHost
		if path.DeclaredBase != "" {
			// Row SI-D: the member's declaration made it external.
			o.Reason += ", declared by you (graphvein.yaml clients.external_bases: " + path.DeclaredBase + ")"
		}
		return
	case "unmatched":
		if path.Identity != nil && path.Identity.Endpoint != "" {
			o := recorded(RowNoCandidate)
			o.Reason = "no route of the endpoint " + path.Identity.Endpoint + " (the service the base names) matches"
			return
		}
		recorded(RowUnknown)
		return
	case callStatusUnplaced:
	default:
		recorded(RowUnknown)
		return
	}
	if path.Identity != nil && path.Identity.Row == rowGatewayNotRead {
		o := recorded(RowServerGateway)
		o.Reason = GatewayReason
		if path.Identity.Gateway != "" {
			o.Reason += " (gateway " + path.Identity.Gateway + ")"
		}
		return
	}
	if path.Template == nil || a.Method == nil {
		recorded(RowDynamic)
		return
	}
	if reason := outbound.PathReason(*path.Template); reason != "" || path.UnplacedReason == outbound.ReasonPathDoubleSlash || path.UnplacedReason == outbound.ReasonPathDotSegment {
		// Row OB-A10: the path is sent with `//` or a dot segment; no
		// member's route is matched, none is suggested.
		if reason == "" {
			reason = path.UnplacedReason
		}
		sent := *path.Template
		if path.EndpointPath != "" {
			sent = path.EndpointPath
		}
		o := recorded(RowServerUnplaced)
		o.Reason = "unplaced: the path " + sent + " is sent as written and holds `//` or a dot segment (" + reason + ")"
		return
	}
	expression := ""
	if path.BaseExpression != nil {
		expression = *path.BaseExpression
	}
	base := path.Base
	if base == "" {
		base = "unresolved"
	}
	s := callSource(m, n, a, path.callPath, base, expression)
	s.baseEnv = sa.BaseEnv
	// SI-4: a consumes entry that covers the call through its base
	// (bases naming base_env or the base expression, or origins naming its
	// literal origin) places it on the declared provider.
	_, list := consumer(s)
	for _, c := range list {
		if c.Repository != m.Repository && covers(c, s, list) && (len(c.Select.Bases) > 0 || len(c.Select.Origins) > 0) {
			p.resolve(s)
			return
		}
	}
	// PL-L9: declared by you a call to another project member.
	if path.UnplacedReason == outbound.ReasonDeclaredMember && p.declaredMember(m, n, a, path, recorded) {
		return
	}
	// PL-L8 across members: the project's deployment files place the
	// call on another member's service.
	p.deploymentNote = ""
	if p.acrossMembers(m, n, a, sa, path, several, recorded) {
		return
	}
	o := recorded(RowServerUnplaced)
	o.Reason = unplacedReason(sa, path, expression)
	if p.deploymentNote != "" {
		o.Reason += "; " + p.deploymentNote
	}
	if target, ok := p.suggestedTarget(s); ok {
		o.Candidates = []Endpoint{target}
		o.Reason += "; suggested target (not linked): " + target.Repository + " " + target.Identity
	}
}

// unplacedReason names the base (the variable, the expression or the
// literal host), never a value, and the identity layer's reason.
func unplacedReason(sa serverAttributes, path serverPath, expression string) string {
	key := "the base"
	switch {
	case sa.BaseEnv != "":
		key = "the environment variable " + sa.BaseEnv
	case path.Origin != nil && *path.Origin != "":
		key = "the host of " + *path.Origin
	case expression != "":
		key = "the base " + expression
	}
	reason := path.UnplacedReason
	if reason == "" && path.Identity != nil {
		reason = path.Identity.Reason
	}
	if reason == "" {
		reason = reasonBaseNotRead
	}
	return "unplaced: " + key + " names no service Graphvein can place (" + reason + ")"
}

// suggestedTarget is the one route of the project (every member, the
// source's own included) whose path the call's method and path match
// exactly, when there is exactly one: the suggested target of the Help
// kind. It is never a link.
func (p *pass) suggestedTarget(s source) (Endpoint, bool) {
	var found []Endpoint
	for _, member := range p.members {
		e := p.whole[member.Repository]
		if e == nil {
			continue
		}
		r := e.matcher.Call(clients.CallRequest{Method: s.call.Method, Template: s.call.Template, Scope: s.call.Scope, Base: "none", TrailingSlash: s.call.TrailingSlash})
		switch r.Status {
		case "linked":
			if n, ok := e.routes[r.Candidates[0]]; ok && !literalRoute(n) {
				// A catch-all or root route answers any path.
				return Endpoint{}, false
			}
			found = append(found, Endpoint{Repository: member.Repository, Identity: r.Candidates[0]})
		case "ambiguous", "test_only":
			return Endpoint{}, false
		}
		if len(found) > 1 {
			return Endpoint{}, false
		}
	}
	if len(found) != 1 {
		return Endpoint{}, false
	}
	return found[0], true
}

// ServerValues returns the outbound contract values the pass repeats, for
// TestServerValues.
func ServerValues() []string {
	return []string{callStatusExternal, callStatusUnplaced, rowGatewayNotRead, reasonBaseNotRead}
}

// literalRoute reports whether one of a route's path templates has a
// literal segment (not `/`, `{x}` or a catch-all): only such a route is a
// suggested target.
func literalRoute(n contract.Node) bool {
	var a struct {
		Paths []struct {
			Template string `json:"template"`
		} `json:"paths"`
	}
	if !decode(n.Attributes, &a) {
		return false
	}
	for _, p := range a.Paths {
		for _, seg := range strings.Split(p.Template, "/") {
			if seg != "" && !strings.HasPrefix(seg, "{") && !strings.HasPrefix(seg, "*") && !strings.HasPrefix(seg, ":") {
				return true
			}
		}
	}
	return false
}

// declaredMember applies row PL-L9 to one alternative its member's
// graphvein.yaml declared a call to another project member (row SI-D3,
// clients.service_bases `member:<repository>`): the call is matched by
// method and path against that member's routes only, and the link is
// inferred at the declaration tier, labelled declared by you. It reports
// whether it recorded an outcome.
func (p *pass) declaredMember(m *Member, n contract.Node, a callAttributes, path serverPath, recorded func(string) *Outcome) bool {
	target, ok := strings.CutPrefix(path.DeclaredService, "member:")
	if !ok || target == "" || path.Template == nil || a.Method == nil {
		return false
	}
	text := outbound.DeclaredServiceText(path.DeclaredBase, path.DeclaredService)
	e := p.whole[target]
	var provider *Member
	for _, other := range p.members {
		if other.Repository == target {
			provider = other
		}
	}
	if target == m.Repository || e == nil || provider == nil || provider.Run == "" {
		o := recorded(RowServerUnplaced)
		o.Reason = "unplaced: declared by you a call to project member " + target + ", which is not an indexed member of the project"
		return true
	}
	var list []contract.Node
	var ids []string
	for id := range e.routes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		list = append(list, e.routes[id])
	}
	id := outbound.Identity{Placed: true, Endpoint: ".", Confidence: outbound.DeclaredConfidence, Assumes: []string{outbound.AssumeDeclaredService}, Texts: []string{text}}
	r := outboundlink.New(list).Link(id, *a.Method, *path.Template, path.TrailingSlash, a.Scope == "test")
	switch r.Status {
	case "linked":
	case "ambiguous", "test_only":
		o := recorded(RowProviderAmbiguous)
		if r.Status == "test_only" {
			o = recorded(RowTestOnly)
		}
		for _, c := range r.Candidates {
			o.Candidates = append(o.Candidates, Endpoint{Repository: target, Identity: c})
		}
		o.Reason = text
		return true
	default:
		o := recorded(RowNoCandidate)
		o.Reason = "no route of member " + target + " matches (" + text + ")"
		return true
	}
	routeNode := e.routes[r.Candidates[0]]
	o := recorded(RowDeclaredMember)
	o.Target = &Endpoint{Repository: target, Identity: routeNode.Identity}
	o.Candidates = []Endpoint{*o.Target}
	o.Reason = text
	evidence := []contract.Evidence{}
	if n.Span != nil {
		evidence = append(evidence, contract.Evidence{File: n.File, Span: *n.Span})
	}
	link := store.ProjectLink{
		Kind:       KindCallsRoute,
		Source:     store.ProjectEndpoint{Repository: m.Repository, Identity: n.Identity, Run: m.Run, ContentHash: n.ContentHash},
		Target:     store.ProjectEndpoint{Repository: target, Identity: routeNode.Identity, Run: provider.Run, ContentHash: routeNode.ContentHash},
		Provenance: "inferred",
		Confidence: r.Confidence,
		Evidence:   evidence,
		Assumption: text,
		Assumes:    r.Assumes,
		Attributes: map[string]any{"row": RowDeclaredMember, "match": r.Match, "template": *path.Template, "declared_base": path.DeclaredBase, "declared_service": path.DeclaredService},
	}
	if old, ok := p.links[link.Key()]; !ok || link.Confidence > old.Confidence {
		p.links[link.Key()] = link
	}
	return true
}
