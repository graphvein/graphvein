package outbound

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// Base is what the identity layer reads of one server-side call's base
// (table "Service identity" of docs/contract/claims/outbound-http.md). It
// carries names, literal hosts and the caller's place, never a value read
// from an environment file: the identity layer reads those itself.
type Base struct {
	// Language and File are the caller's; Line is the call's line.
	Language string
	File     string
	Line     int
	// Form is the URL form of the call (URLForms).
	Form string
	// Origin is a literal origin (scheme://host[:port], rows OB-A1,
	// OB-A3); Host and Port are its parts, Host lower-cased.
	Origin string
	Host   string
	Port   string
	// Env is the environment variable the base reads (OB-A4) and
	// EnvDefault its literal default when written and shown
	// (HasDefault).
	Env        string
	EnvDefault string
	HasDefault bool
	// AuthorityHost, AuthorityHostEnv and AuthorityPort are the parts of
	// a composed authority (OB-A5).
	AuthorityHost    string
	AuthorityHostEnv string
	AuthorityPort    string
	// Scheme is the URL's literal scheme (http or https) when the code
	// writes one: a literal origin's, or a composed authority's.
	Scheme string
	// Expression is the base expression of any other base (OB-A7).
	Expression string
	// Path is the call's path template.
	Path string
}

// Identity is the identity layer's answer for one call: the attribute
// service_identity. A placed call names its row, identity outcome,
// endpoint, assumptions and source; an unplaced one its row and reason; an
// external one its row and host.
type Identity struct {
	Row      string   `json:"row"`
	Identity string   `json:"identity,omitempty"`
	Endpoint string   `json:"endpoint,omitempty"`
	Assumes  []string `json:"assumes,omitempty"`
	// Texts are the filled assumption texts, in the order of Assumes.
	Texts  []string `json:"-"`
	Source string   `json:"source,omitempty"`
	Reason string   `json:"reason,omitempty"`
	// ExternalHost is the public host of rows SI-E1 and SI-E2.
	ExternalHost string `json:"-"`
	// Placed marks an answer naming an endpoint (a service folder): the
	// call's only candidates are the routes Covers accepts.
	Placed bool `json:"-"`
	// Exclude are the folders of other services nested in Endpoint.
	Exclude []string `json:"-"`
	// Service is the service the base names (the gateway service for
	// SI-G4); Host, Port, Scheme and BasePath are the resolved base
	// (BasePath a path the base URL carries before the call's path).
	Service                      string `json:"-"`
	Host, Port, Scheme, BasePath string `json:"-"`
	// Confidence and Band are the evidence band of the sets the answer
	// names (1 for a fact).
	Confidence float64 `json:"-"`
	Band       string  `json:"-"`
	// Local marks a source in a local file the repository does not
	// commit (shown "local, not committed").
	Local bool `json:"-"`
	// Candidates are the services a local host may name when several or
	// none listen on its port (reason local_port_not_unique): the Help
	// kind's preset choices.
	Candidates []string `json:"-"`
	// Gateway is the gateway service a call goes through (SI-G1 to SI-G3)
	// or names (SI-G4); GatewayPath the path the endpoint receives through
	// the hop, GatewayRoute the route that forwarded it, GatewayForm the
	// form that leaves an SI-G4 call unplaced.
	Gateway      string `json:"-"`
	GatewayPath  string `json:"-"`
	GatewayRoute string `json:"-"`
	GatewayForm  string `json:"-"`
}

// Covers reports whether a route file is one of a placed answer's
// candidates: under the endpoint folder and under none of the folders of
// the services nested in it.
func (id Identity) Covers(file string) bool {
	if !id.Placed || id.Endpoint == "" || !underFolder(file, id.Endpoint) {
		return false
	}
	for _, x := range id.Exclude {
		if underFolder(file, x) {
			return false
		}
	}
	return true
}

func underFolder(file, folder string) bool {
	return folder == "." || folder == "" || file == folder || strings.HasPrefix(file, strings.TrimSuffix(folder, "/")+"/")
}

// Resolver places a call's base (the SI rows, in table order). The
// identity layer implements it over the stored Compose, environment
// file, gateway and Kubernetes records.
type Resolver interface {
	Resolve(Base) Identity
}

// ServiceResolver places a base key the user declared one of the
// project's own services (clients.service_bases, row SI-D3); the
// identity layer's Resolver implements it.
type ServiceResolver interface {
	DeclaredService(key, value string) Identity
}

// ValueResolver places a base expression the user declared holds an
// origin (clients.env_bases, row SI-D4) for a caller file and the call's
// path; the identity layer's Resolver implements it.
type ValueResolver interface {
	DeclaredValue(file string, v DeclaredValue, path string) Identity
}

// ExternalSystemNode is the external_system record of a public host (rows
// SI-E1, SI-E2): one node per host, level 1, the same for every language,
// so that the index stores one record however many calls name the host.
func ExternalSystemNode(host string) contract.Node {
	h := strings.ToLower(host)
	attrs := map[string]any{"host": h}
	hash, _ := contract.SyntheticHash(attrs)
	identity, _ := contract.Identity(KindExternalSystem, ".", h)
	return contract.Node{Type: "node", Identity: identity, Kind: KindExternalSystem, Level: 1, Name: h, QualifiedName: h, File: ".", ContentHash: hash, Attributes: attrs}
}
