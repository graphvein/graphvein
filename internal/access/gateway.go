package access

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
)

// Gateway is a location of an nginx that forwards requests to a route, with
// the login check nginx makes before it (row LC-42).
type Gateway struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Kind is auth_request, auth_basic, open or unread.
	Kind string `json:"kind"`
	// Path is the route's path as nginx receives it.
	Path string `json:"path"`
	// Asks is the route that auth_request asks, nil when it is not found.
	Asks *logincheck.AskedRoute `json:"asks,omitempty"`
	// Refuses: a request without a login does not get past it.
	Refuses bool   `json:"refuses"`
	Text    string `json:"text"`
}

// The kinds of a Gateway.
const (
	GatewayAuthRequest = "auth_request"
	GatewayAuthBasic   = "auth_basic"
	GatewayOpen        = "open"
	GatewayUnread      = "unread"
)

// GatewayKinds lists them in table order.
var GatewayKinds = []string{GatewayAuthRequest, GatewayAuthBasic, GatewayOpen, GatewayUnread}

// nginxView is a stored nginx configuration.
type nginxView struct {
	compose string
	config  *gateway.NginxConfig
	// unread says that a part may forward somewhere that is not read.
	unread bool
}

// gateways reads the gateways of a repository; other says that one exists
// whose routing is not read here.
func (t *settler) gateways(repository string) (list []nginxView, other bool) {
	for _, n := range t.kind(repository, "gateway_routes") {
		data, _ := json.Marshal(n.Attributes["table"])
		var table gateway.Table
		if json.Unmarshal(data, &table) != nil || table.Nginx == nil || table.Unread != "" {
			other = true
			continue
		}
		v := nginxView{compose: text(n.Attributes, "compose_file"), config: table.Nginx}
		for _, s := range table.Nginx.Servers {
			v.unread = v.unread || s.Unread != ""
			for _, l := range s.Locations {
				v.unread = v.unread || l.Unread != "" && !l.Internal || l.Nested
			}
		}
		list = append(list, v)
	}
	for _, n := range t.kind(repository, "compose_identity") {
		if text(n.Attributes, "gateway") != "" && len(list) == 0 {
			other = true
		}
	}
	return list, other
}

// places splits "edge/nginx.conf:12".
func placeOf(config string) (string, int) {
	i := strings.LastIndex(config, ":")
	if i < 0 {
		return config, 0
	}
	n, err := strconv.Atoi(config[i+1:])
	if err != nil {
		return config, 0
	}
	return config[:i], n
}

// upstreamOf is the one host a result forwards to.
func upstreamOf(u gateway.Upstream) string {
	host := u.Host
	for i, h := range u.Hosts {
		name, _, _ := strings.Cut(h, ":")
		if i > 0 && name != host {
			return ""
		}
		host = name
	}
	return host
}

// forwarded are the locations of the repository's nginx that forward requests
// to a route of a service. The path is found backwards, from the address that
// a location gives its requests, and then sent through nginx's own rules.
func (t *settler) forwarded(repository, service string, row *Row, views []nginxView) []Gateway {
	var out []Gateway
	if service == "" || !row.PathKnown {
		return nil
	}
	for _, v := range views {
		for i, s := range v.config.Servers {
			for _, l := range s.Locations {
				if l.Proxy == nil || l.Internal || l.Modifier != "" && l.Modifier != "^~" && l.Modifier != "=" {
					continue
				}
				outside := row.Path
				if l.Proxy.URI != nil {
					rest, ok := strings.CutPrefix(row.Path, *l.Proxy.URI)
					if !ok || l.Modifier == "=" && rest != "" {
						continue
					}
					outside = l.Pattern + rest
				} else if !strings.HasPrefix(row.Path, l.Pattern) {
					continue
				}
				if !gateway.Normalised(outside) {
					continue
				}
				if l.Unread != "" {
					if h := (gateway.Upstream{Host: l.Proxy.Host, Hosts: v.config.Upstreams[l.Proxy.Host]}); upstreamOf(h) == service {
						g := Gateway{Path: outside, Kind: GatewayUnread, Text: fmt.Sprintf("%s may forward %s to this route. Graphvein couldn't read whether it asks for a login (%s).", l.Config, outside, l.Unread)}
						g.File, g.Line = placeOf(l.Config)
						out = append(out, g)
					}
					continue
				}
				res, checks := v.config.Forwarded(i, outside)
				if res.Kind != gateway.Forward || res.Config != l.Config || res.Path != row.Path || upstreamOf(res.Upstream) != service {
					continue
				}
				g := Gateway{Path: outside, Kind: GatewayOpen}
				g.File, g.Line = placeOf(l.Config)
				if len(checks) == 0 {
					g.Text = fmt.Sprintf("%s forwards %s to this route without a login check.", l.Config, outside)
					out = append(out, g)
					continue
				}
				for _, c := range checks {
					out = append(out, t.gatewayCheck(repository, v, i, g, c))
				}
			}
		}
	}
	return out
}

// gatewayCheck judges one auth_request or auth_basic.
func (t *settler) gatewayCheck(repository string, v nginxView, server int, g Gateway, c gateway.NginxCheck) Gateway {
	g.File, g.Line = placeOf(c.Config)
	if c.URI == "" {
		g.Kind, g.Refuses = GatewayAuthBasic, c.ErrorPage == ""
		g.Text = fmt.Sprintf("%s asks for a login (auth_basic) before it forwards to this route.", c.Config)
		if c.ErrorPage != "" {
			g.Text = fmt.Sprintf("%s asks for a login (auth_basic) before it forwards to this route. The page of %s answers a request that is refused.", c.Config, c.ErrorPage)
		}
		return g
	}
	g.Kind = GatewayAuthRequest
	res, own := v.config.Asked(server, c.URI)
	if res.Kind == gateway.Forward {
		g.Asks = t.asked(repository, upstreamOf(res.Upstream), res.Path)
	}
	if g.Asks == nil {
		g.Text = fmt.Sprintf("%s asks %s before it forwards to this route. Graphvein couldn't tell which route that is.", c.Config, c.URI)
		return g
	}
	name := g.Asks.Name()
	head := fmt.Sprintf("%s asks %s before it forwards to this route", c.Config, name)
	switch {
	case own != "":
		what := "sets " + own + " itself"
		if own == "all headers" {
			what = "sends none of the visitor's headers"
		}
		g.Text = fmt.Sprintf("%s, and %s. Whether that refuses a request without a login is not known.", head, what)
	case c.ErrorPage != "":
		g.Text = fmt.Sprintf("%s. The page of %s answers a request that is refused.", head, c.ErrorPage)
	case g.Asks.State == logincheck.NoneSeen:
		g.Text = fmt.Sprintf("%s. Graphvein saw no login check in %s %s.", head, g.Asks.Method, g.Asks.Path)
	case !g.Asks.Refuses():
		g.Text = fmt.Sprintf("%s. Whether that refuses a request without a login is not known.", head)
	default:
		g.Refuses = true
		at := g.Asks.Check
		g.Text = fmt.Sprintf("%s. %s %s refuses a request without a login at %s.", head, g.Asks.Method, g.Asks.Path, logincheck.Where(at.File, at.Line))
	}
	return g
}

// asked is the one GET route of a service at a path: nginx asks with GET.
func (t *settler) asked(repository, service, path string) *logincheck.AskedRoute {
	if service == "" {
		return nil
	}
	var found *contract.Node
	routes := t.kind(repository, "route")
	for i := range routes {
		n := &routes[i]
		row := routeOf(n)
		if aside(n) || row.Method != "GET" || !row.PathKnown || row.Path != path {
			continue
		}
		if name, _ := t.serviceOf(repository, n.File); name != service {
			continue
		}
		if found != nil {
			return nil
		}
		found = n
	}
	if found == nil {
		return nil
	}
	row := routeOf(found)
	r := &logincheck.AskedRoute{ID: found.Identity, Method: row.Method, Path: row.Path, File: row.File, Line: row.Line, Service: service, Confidence: logincheck.UnjudgedConfidence}
	a := t.settle(repository, found)
	r.Serves(a.result, len(a.loops) > 0)
	return r
}
