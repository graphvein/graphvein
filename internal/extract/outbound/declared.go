package outbound

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Declarations are the answers of "Help Graphvein read more" for
// server-side calls (ADR 0108, rows SI-D and SI-D2 and section
// "Declarations" of docs/contract/claims/outbound-http.md), read at link
// time from graphvein.yaml, never from cached syntax:
//
//   - External (clients.external_bases): base keys the user declared an
//     external service. A call whose base key is listed and that no SI row
//     places is a call to an external system declared by you (row SI-D).
//   - Example (clients.example_bases): base keys the user declared an
//     example address. Such a call is a documentation example of the
//     repository's own server, read by the rules of row SI-7, declared by
//     you (row SI-D2).
//   - Helpers (clients.request_helpers): helpers the user declared send
//     the request they are given (a Go helper a request is passed to, by
//     its name) or a request to the URL their callers pass (a Python
//     function, by its identity). The request is then read where it is
//     built, or the URL argument at each call site.
//
// A base key is the Help question's key: the call's base_env, else its
// base_expression, else its literal origin (BaseKey).
type Declarations struct {
	External map[string]bool
	Example  map[string]bool
	Helpers  map[string]bool
	// Services (clients.service_bases) are base keys the user declared
	// one of the project's own services: the value `compose:<service>`,
	// `kubernetes:<namespace>/<name>` or `member:<repository>` (row
	// SI-D3).
	Services map[string]string
	// Values (clients.env_bases) are the values the user declared a base
	// expression holds, by the expression exactly as the calls store it:
	// the used environment's value. A value with an http(s) host places a
	// server-side call by that host and port (row SI-D4); a path value
	// places none (a path does not say which service is reached).
	Values map[string]DeclaredValue
	// Named are the services services.folders names, with the addresses
	// listed for them (rows SI-D5 and SI-D3).
	Named []NamedService
	// Tests says which files are tests: a test starts its own server, so an
	// address on localhost is not its calls' (row SI-D5).
	Tests testscope.Rules
}

// NamedService is a service whose code the user said a folder holds
// (services.folders), as the route service rows give its folders.
type NamedService struct {
	// Name is the service's name; Reference what the entry chose:
	// compose:<service>, kubernetes:<namespace>/<name> or the free name.
	Name, Reference string
	// Folders hold the service's code; the folders in Exclude, inside
	// them, are other services'.
	Folders, Exclude []string
	// Addresses are the host:port calls to the service go to.
	Addresses []string
}

// WithTests adds the test-scope rules.
func (d Declarations) WithTests(rules testscope.Rules) Declarations {
	d.Tests = rules
	return d
}

// WithNamed adds the services services.folders names.
func (d Declarations) WithNamed(named []NamedService) Declarations {
	d.Named = named
	return d
}

// Answers reports that a declaration of SI-D to SI-D4 answers a call's
// base: its key, or the value of its whole base expression when that names
// a host. Such an answer is about this base, so it wins over an address
// listed for a service (row SI-D5).
func (d Declarations) Answers(key, expression string) bool {
	if d.Declared(key) != "" {
		return true
	}
	v, ok := d.Value(expression)
	if !ok {
		return false
	}
	_, _, _, _, host := v.Origin()
	return host
}

// DeclaredValue is one clients.env_bases declaration as the outbound
// passes read it: the expression, the environment links use and its
// value.
type DeclaredValue struct {
	Expression, Environment, Value string
}

// Attribute is the declared_env_base attribute of a call the declaration
// names (the client pass's shape), whether or not it places the call.
func (v DeclaredValue) Attribute() map[string]any {
	return map[string]any{"expression": v.Expression, "environment": v.Environment, "value": v.Value}
}

// Origin is the value's scheme, host and port and its path ("" when the
// value is not an http(s) URL with a host, or carries user information, a
// query or a fragment).
func (v DeclaredValue) Origin() (scheme, host, port, path string, ok bool) {
	u, err := url.Parse(v.Value)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", "", "", "", false
	}
	path = strings.TrimRight(u.Path, "/")
	return u.Scheme, strings.ToLower(u.Hostname()), u.Port(), path, true
}

// WithValues adds the clients.env_bases declarations.
func (d Declarations) WithValues(values []DeclaredValue) Declarations {
	d.Values = map[string]DeclaredValue{}
	for _, v := range values {
		d.Values[v.Expression] = v
	}
	return d
}

// Value is the declaration naming a base expression.
func (d Declarations) Value(expression string) (DeclaredValue, bool) {
	if expression == "" {
		return DeclaredValue{}, false
	}
	v, ok := d.Values[secretclass.StoredText(expression)]
	return v, ok
}

// AssumeDeclaredValue is the assumption of a call a clients.env_bases
// declaration places (row SI-D4): the id the client pass names for the
// same declaration.
const AssumeDeclaredValue = "user_declared_env_base"

// DeclaredValueText is the shown text of AssumeDeclaredValue, the client
// pass's text for the same declaration.
func DeclaredValueText(v DeclaredValue) string {
	return fmt.Sprintf("declared by you in graphvein.yaml (clients.env_bases): %s holds %s in %s, the environment links use; the source does not prove this value", v.Expression, v.Value, v.Environment)
}

// NewDeclarations keys the three lists.
func NewDeclarations(external, example, helpers []string) Declarations {
	set := func(list []string) map[string]bool {
		out := map[string]bool{}
		for _, k := range list {
			out[k] = true
		}
		return out
	}
	return Declarations{External: set(external), Example: set(example), Helpers: set(helpers), Services: map[string]string{}}
}

// WithServices adds the clients.service_bases declarations (base key to
// service value).
func (d Declarations) WithServices(services map[string]string) Declarations {
	d.Services = map[string]string{}
	for k, v := range services {
		d.Services[k] = v
	}
	return d
}

// Empty reports no declaration at all.
func (d Declarations) Empty() bool {
	return len(d.External) == 0 && len(d.Example) == 0 && len(d.Helpers) == 0 && len(d.Services) == 0 && len(d.Values) == 0 && len(d.Named) == 0
}

// CacheKey is an order-free text of the declarations for a re-index
// cache key: a changed declaration re-links.
func (d Declarations) CacheKey() string {
	var b strings.Builder
	for _, part := range []struct {
		name string
		set  map[string]bool
	}{{"external", d.External}, {"example", d.Example}, {"helpers", d.Helpers}} {
		keys := make([]string, 0, len(part.set))
		for k := range part.set {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString(part.name + "\x00" + strings.Join(keys, "\x00") + "\x01")
	}
	keys := make([]string, 0, len(d.Services))
	for k := range d.Services {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("services")
	for _, k := range keys {
		b.WriteString("\x00" + k + "\x02" + d.Services[k])
	}
	if len(d.Values) > 0 {
		keys = keys[:0]
		for k := range d.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\x01values")
		for _, k := range keys {
			v := d.Values[k]
			b.WriteString("\x00" + k + "\x02" + v.Environment + "\x02" + v.Value)
		}
	}
	if len(d.Named) > 0 {
		b.WriteString("\x01named")
		for _, n := range d.Named {
			fmt.Fprintf(&b, "\x00%q", n)
		}
		fmt.Fprintf(&b, "\x01tests\x00%q", fmt.Sprintf("%+v", d.Tests))
	}
	return b.String()
}

// Declared answers of a base key, in table order: SI-D before SI-D2.
func (d Declarations) Declared(key string) string {
	key = secretclass.StoredText(key)
	switch {
	case key == "":
		return ""
	case d.External[key]:
		return IdentityDeclaredExternal
	case d.Example[key]:
		return IdentityDeclaredExample
	case d.Services[key] != "":
		return IdentityDeclaredService
	}
	return ""
}

// BaseKey is the base key of a call alternative as the Help question
// groups calls: base_env, else base_expression, else the literal origin.
// attrs holds the base attributes (the call's, or the path entry's for a
// call with several alternatives); entry the path entry (origin).
func BaseKey(attrs, entry map[string]any) string {
	for _, m := range []map[string]any{attrs, entry} {
		if v, _ := m["base_env"].(string); v != "" {
			return v
		}
	}
	for _, m := range []map[string]any{attrs, entry} {
		if v, _ := m["base_expression"].(string); v != "" {
			return v
		}
	}
	if v, _ := entry["origin"].(string); v != "" {
		return v
	}
	return ""
}

// Assumption ids of the declarations: every record a declaration makes
// names one, labelled "declared by you" (inferred: the user's statement,
// not proven by the repository).
const (
	AssumeDeclaredExternal = "user_declared_external_base"
	AssumeDeclaredExample  = "user_declared_example_base"
	AssumeDeclaredHelper   = "user_declared_request_helper"
	AssumeDeclaredService  = "user_declared_service_base"
	// AssumeDeclaredAddress is an address listed for a service (row
	// SI-D5); AssumeDeclaredFolder the folder of a declared service that
	// only services.folders gives (row SI-D3).
	AssumeDeclaredAddress = "user_declared_service_address"
	AssumeDeclaredFolder  = "user_declared_service_folder"
)

// DeclaredConfidence is the confidence of a calls_external edge a
// declaration makes: the declaration tier of ADR 0108 (0.9 at most,
// inferred, never a fact).
const DeclaredConfidence = 0.9

// DeclaredText is the shown text of a declaration's assumption, naming
// the declaration ("" for another id or an empty key).
func DeclaredText(id, key string) string {
	if key == "" {
		return ""
	}
	switch id {
	case AssumeDeclaredExternal:
		return fmt.Sprintf("declared by you in graphvein.yaml (clients.external_bases): %s is an external service, not in this project; the source does not prove it", key)
	case AssumeDeclaredExample:
		return fmt.Sprintf("declared by you in graphvein.yaml (clients.example_bases): %s is an example address, so the call is read as a documentation example of this repository's own server; the source does not prove it", key)
	case AssumeDeclaredService:
		// key is "<base> -> <value>" (DeclaredServiceKey).
		base, value, _ := strings.Cut(key, " -> ")
		return DeclaredServiceText(base, value)
	case AssumeDeclaredHelper:
		return fmt.Sprintf("declared by you in graphvein.yaml (clients.request_helpers): %s sends the request it is given, so the call is read where its URL is written; the source does not prove it", key)
	}
	return ""
}

// DeclaredExternalNode is the external_system record of a declared
// external base: the host of a literal origin key (the same record as
// SI-E1's for that host), else one record named by the key itself (an
// environment variable or a base expression), marked declared.
func DeclaredExternalNode(key string) contract.Node {
	if host := originHost(key); host != "" {
		return ExternalSystemNode(host)
	}
	attrs := map[string]any{"host": nil, "declared_base": key}
	hash, _ := contract.SyntheticHash(attrs)
	identity, _ := contract.Identity(KindExternalSystem, ".", "declared:"+key)
	return contract.Node{Type: "node", Identity: identity, Kind: KindExternalSystem, Level: 1, Name: "declared: " + key, QualifiedName: "declared:" + key, File: ".", ContentHash: hash, Attributes: attrs}
}

// originHost is the host of an origin key "scheme://host[:port]", "" for
// any other key.
func originHost(key string) string {
	_, rest, ok := strings.Cut(key, "://")
	if !ok || rest == "" || strings.ContainsAny(rest, "/?#@{}$ ") {
		return ""
	}
	host := rest
	if strings.HasPrefix(host, "[") {
		end := strings.Index(host, "]")
		if end < 0 {
			return ""
		}
		return strings.ToLower(host[:end+1])
	}
	if h, _, found := strings.Cut(host, ":"); found {
		host = h
	}
	return strings.ToLower(host)
}

// DeclaredServiceKey is the declaration key of a clients.service_bases
// entry as the assumption texts take it: "<base> -> <value>".
func DeclaredServiceKey(base, value string) string { return base + " -> " + value }

// ServiceLabel words a clients.service_bases value for the texts.
func ServiceLabel(value string) string {
	switch {
	case strings.HasPrefix(value, "compose:"):
		return "(Compose service " + strings.TrimPrefix(value, "compose:") + ")"
	case strings.HasPrefix(value, "kubernetes:"):
		return "(Kubernetes Service " + strings.TrimPrefix(value, "kubernetes:") + ")"
	case strings.HasPrefix(value, "member:"):
		return "(project member " + strings.TrimPrefix(value, "member:") + ")"
	case strings.HasPrefix(value, "named:"):
		return strings.TrimPrefix(value, "named:")
	}
	return "(" + value + ")"
}

// DeclaredServiceText is the shown text of a clients.service_bases
// declaration of base key with its value.
func DeclaredServiceText(key, value string) string {
	if key == "" || value == "" {
		return ""
	}
	return fmt.Sprintf("declared by you in graphvein.yaml (clients.service_bases): %s is the project's own service %s; the source does not prove it", key, ServiceLabel(value))
}
