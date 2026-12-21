package identity

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// Resolver is the identity layer as the language passes ask it
// (outbound.Resolver): it turns what a pass read of a call's base into a
// Query, answers it from the stored identity facts (Model.Resolve) and
// returns the call's service_identity. It never sees an environment
// value: the pass gives names, literal hosts and shown defaults only.
type Resolver struct {
	Model *Model
}

// NewResolver reads the identity nodes among nodes (NewModel).
func NewResolver(m *Model) Resolver { return Resolver{Model: m} }

// QueryFor turns a pass's base into the identity layer's query; ok is
// false for a base the layer does not read (a configuration object, a
// parameter: SI-6 base_not_read).
func QueryFor(b outbound.Base) (Query, bool) {
	q := Query{File: b.File}
	switch {
	case b.Origin != "":
		q.Host, q.Port, q.Scheme = b.Host, b.Port, originScheme(b.Origin)
	case b.Env != "":
		q.Env, q.Default, q.HasDefault = b.Env, b.EnvDefault, b.HasDefault
	case b.AuthorityHostEnv != "":
		q.Env, q.HostOnly, q.Port, q.Scheme = b.AuthorityHostEnv, true, b.AuthorityPort, b.Scheme
		q.Default, q.HasDefault = b.EnvDefault, b.HasDefault
	case b.AuthorityHost != "":
		q.Host, q.Port, q.Scheme = strings.ToLower(b.AuthorityHost), b.AuthorityPort, b.Scheme
	default:
		return q, false
	}
	return q, true
}

func originScheme(origin string) string {
	if i := strings.Index(origin, "://"); i > 0 {
		return strings.ToLower(origin[:i])
	}
	return ""
}

// Resolve implements outbound.Resolver.
func (r Resolver) Resolve(b outbound.Base) outbound.Identity {
	q, ok := QueryFor(b)
	if !ok || r.Model == nil {
		return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
	}
	p := r.Model.Resolve(q)
	if p.Row == outbound.RowGatewayNotRead {
		p = r.Model.Hop(p, JoinPath(p.BasePath, b.Path))
	}
	return FromPlacement(p)
}

// JoinPath is the path a base with path basePath sends for a call path
// (one slash between them), as the language passes join them.
func JoinPath(basePath, p string) string {
	base := strings.TrimSuffix(basePath, "/")
	if base == "" || p == "" {
		return p
	}
	if p == "/" {
		return base + "/"
	}
	return base + p
}

// FromPlacement is the service_identity of a placement.
func FromPlacement(p Placement) outbound.Identity {
	id := outbound.Identity{Row: p.Row, Reason: p.Reason, Service: p.Service, Host: p.Host, Port: p.Port, Scheme: p.Scheme,
		BasePath: p.BasePath, Confidence: p.Confidence, Band: p.Band, Identity: identityForm(p.Row),
		GatewayPath: p.GatewayPath, GatewayRoute: p.GatewayRoute, GatewayForm: p.GatewayForm}
	if p.Status == StatusPlaced && p.GatewayPath != "" {
		id.Gateway = p.Gateway
	}
	switch p.Status {
	case StatusPlaced:
		id.Placed, id.Endpoint, id.Exclude = true, p.Endpoint, append([]string(nil), p.Exclude...)
	case StatusExternal:
		id.ExternalHost = p.ExternalHost
	default:
		id.Identity = ""
		if p.Row == outbound.RowGatewayNotRead {
			id.Service, id.Gateway = p.Service, p.Service
		}
	}
	for _, a := range p.Assumptions {
		id.Assumes = append(id.Assumes, a.ID)
		id.Texts = append(id.Texts, a.Text)
	}
	if p.Source != nil {
		id.Source = p.Source.File
		if p.Source.Line > 0 {
			id.Source += ":" + strconv.Itoa(p.Source.Line)
		}
		id.Local = p.Source.Local
	}
	id.Candidates = append([]string(nil), p.Candidates...)
	return id
}

// identityForm is the identity outcome named by an SI row's form
// (`identity:<name>`), "" for a row without one.
func identityForm(row string) string {
	for _, r := range outbound.IdentityRows {
		if r.ID != row {
			continue
		}
		for _, f := range r.Forms {
			if name, ok := strings.CutPrefix(f, "identity:"); ok {
				return name
			}
		}
	}
	return ""
}

// DeclaredService implements outbound.ServiceResolver (row SI-D3).
func (r Resolver) DeclaredService(key, value string) outbound.Identity {
	if r.Model == nil {
		return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
	}
	return FromPlacement(r.Model.DeclaredService(key, value))
}

// DeclaredValue implements outbound.ValueResolver (row SI-D4): Row is ""
// when the value has no host, so the row does not apply.
func (r Resolver) DeclaredValue(file string, v outbound.DeclaredValue, path string) outbound.Identity {
	if r.Model == nil {
		return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
	}
	p, ok := r.Model.DeclaredValue(file, v, path)
	if !ok {
		return outbound.Identity{}
	}
	return FromPlacement(p)
}
