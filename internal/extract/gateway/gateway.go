// Package gateway reads the routing of the gateways ADR 0107 audits (rows
// SI-G1 to SI-G3 of docs/contract/claims/outbound-http.md): nginx
// `server` and `location` selection with `proxy_pass` (the NG rows of the
// T119 nginx audit), Traefik routers from Compose labels and the file
// provider (TR rows), and Envoy static route configurations (EV rows).
// Each reader turns a configuration into a Table, which answers one
// question: where does the gateway send a request with this Host, port
// and path? Every form an audit does not read gives an answer that names
// the form (row SI-G4), never a guess.
//
// The package holds no identity knowledge: an upstream is a host and a
// port (nginx, Envoy) or a Compose service (Traefik's Docker provider);
// the identity layer places it.
package gateway

import "strings"

// UnreadValue stands in a rendered template for a variable whose value
// is not read or not kept by the secret classifier: a route, cluster or
// listener that uses it is not read (NG-16, EV-16).
const UnreadValue = "__gv_unread__"

// Families of gateways the package reads.
const (
	Nginx   = "nginx"
	Traefik = "traefik"
	Envoy   = "envoy"
)

// Request is what a caller sends to a gateway: the Host header (the host
// the caller names, without the port), the port it connects to, the
// scheme and the path template (parameters as `{name}`).
type Request struct {
	Host   string
	Port   string
	Scheme string
	Method string
	Path   string
}

// Outcome kinds of Route.
const (
	// Forward: the gateway forwards the request to Upstream with Path.
	Forward = "forward"
	// Answered: the gateway answers the request itself (a redirect, a
	// local file, a direct response, no route: 404).
	Answered = "answered"
	// NotRead: a form the audits do not read decides the answer (SI-G4).
	NotRead = "not_read"
)

// Upstream is where a forwarded request goes: a host and port, or a
// Compose service (Traefik's Docker provider) with its port. Hosts lists
// every server of an nginx upstream group or Envoy cluster when there are
// several (the identity layer requires that they place on one endpoint).
type Upstream struct {
	Host    string   `json:"host,omitempty"`
	Port    string   `json:"port,omitempty"`
	Service string   `json:"service,omitempty"`
	Hosts   []string `json:"hosts,omitempty"`
	Scheme  string   `json:"scheme,omitempty"`
}

// Result is a gateway's answer for one request.
type Result struct {
	Kind     string
	Upstream Upstream
	// Path is the path the upstream receives.
	Path string
	// Rows are the audit rows the answer rests on, in order.
	Rows []string
	// Form names what decided a NotRead or Answered outcome ("rewrite in
	// location /api/", "redirect to /jaeger/", "no route").
	Form string
	// Route names the matched route ("location /api/", "router api",
	// "route prefix /loadgen/") and Config its file and line.
	Route  string
	Config string
	// Vars are the template variables the matched route and its upstream
	// use (rendered before the gateway starts, assumption SI-V20).
	Vars []string
	// Checks are the file and line of the login checks the request must
	// pass on the matched route (row NG-19, assumption SI-V22).
	Checks []string
	checks []NginxCheck
}

func notRead(row, form string) Result {
	return Result{Kind: NotRead, Rows: []string{row}, Form: form}
}

func answered(rows []string, form, route, config string) Result {
	return Result{Kind: Answered, Rows: rows, Form: form, Route: route, Config: config}
}

// tri is a three-valued match: a path template's parameters can make a
// matcher's answer depend on the values a call sends.
type tri int

const (
	no tri = iota
	yes
	maybe
)

// literalHead is the part of a path template before its first parameter;
// whole reports a template without parameters.
func literalHead(template string) (head string, whole bool) {
	if i := strings.IndexAny(template, "{*"); i >= 0 {
		return template[:i], false
	}
	return template, true
}

// hasPrefix answers whether every path the template stands for starts
// with prefix (yes), none does (no), or it depends on a parameter (maybe).
func hasPrefix(template, prefix string, fold bool) tri {
	head, whole := literalHead(template)
	if fold {
		head, prefix = strings.ToLower(head), strings.ToLower(prefix)
	}
	if strings.HasPrefix(head, prefix) {
		return yes
	}
	if !whole && strings.HasPrefix(prefix, head) {
		return maybe
	}
	return no
}

// equals answers whether the template's paths equal p.
func equals(template, p string, fold bool) tri {
	head, whole := literalHead(template)
	if fold {
		head, p = strings.ToLower(head), strings.ToLower(p)
	}
	if whole {
		if head == p {
			return yes
		}
		return no
	}
	if strings.HasPrefix(p, head) {
		return maybe
	}
	return no
}

// Table is one gateway's read routing (stored on the gateway_routes node):
// exactly one of the family configurations, or Unread naming the form that
// stops the whole configuration from being read.
type Table struct {
	Family    string         `json:"family"`
	Nginx     *NginxConfig   `json:"nginx,omitempty"`
	Envoy     *EnvoyConfig   `json:"envoy,omitempty"`
	Traefik   *TraefikConfig `json:"traefik,omitempty"`
	Unread    string         `json:"unread,omitempty"`
	UnreadRow string         `json:"unread_row,omitempty"`
}

// Route answers where the gateway sends r.
func (t *Table) Route(r Request) Result {
	if t == nil {
		return notRead("SI-G4", "no configuration read")
	}
	if t.Unread != "" {
		return notRead(t.UnreadRow, t.Unread)
	}
	if !Normalised(r.Path) {
		// nginx matches the normalised URI but sends the URI as written
		// (NG-9); the other gateways have their own listener settings.
		// A path that is not normalised is never matched.
		return notRead(map[string]string{Nginx: "NG-9", Envoy: "EV-U", Traefik: "TR-U"}[t.Family], "path "+r.Path+" is not normalised")
	}
	switch {
	case t.Nginx != nil:
		return t.Nginx.Route(r)
	case t.Envoy != nil:
		return t.Envoy.Route(r)
	case t.Traefik != nil:
		return t.Traefik.Route(r)
	}
	return notRead("SI-G4", "no configuration read")
}

// Normalised reports a path without `//`, `.` or `..` segments, percent
// escapes or a query: the form every gateway matches as written.
func Normalised(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "%?#\\") || strings.Contains(p, "//") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
