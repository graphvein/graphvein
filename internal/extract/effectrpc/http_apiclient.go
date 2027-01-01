package effectrpc

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Clients that HttpApiClient makes from an API (rows EH-Q10 and EH-Q11 of
// docs/extract/effect-http.md): client.<group>.<endpoint>(request) sends the
// method and the path of the endpoint.

const onAPIClient = "http.HttpApiClient."

// apiClientValue is such a client, one group of it, or the function of one
// endpoint.
type apiClientValue struct {
	api      *apiValue
	group    *apiGroup
	endpoint *endpoint
	// address is what the client does to the path.
	address address
}

func (c apiClientValue) value() value { return value{kind: apiClient, api: &c} }

// member is a group or an endpoint of the client.
func (c apiClientValue) member(name string) value {
	if c.endpoint != nil {
		return value{}
	}
	if c.group == nil {
		for i := range c.api.groups {
			g := &c.api.groups[i]
			if !g.topLevel && g.name == name {
				c.group = g
				return c.value()
			}
		}
	}
	groups := []apiGroup{}
	if c.group != nil {
		groups = append(groups, *c.group)
	} else {
		for _, g := range c.api.groups {
			if g.topLevel {
				groups = append(groups, g)
			}
		}
	}
	for _, g := range groups {
		for i := range g.endpoints {
			if g.endpoints[i].name == name {
				c.endpoint = &g.endpoints[i]
				return c.value()
			}
		}
	}
	return value{}
}

// apiClientCall reads HttpApiClient.make, makeWith, group, endpoint and
// fromGroup (row EH-Q10).
func (l *linker) apiClientCall(v value, file string, scope int, e facts.RouteExpr) (value, bool) {
	args, name := e.Args, strings.TrimPrefix(v.name, onAPIClient)
	if len(args) == 0 {
		return value{}, true
	}
	on := l.eval(file, scope, args[0])
	if on.kind != serverPart {
		return value{}, true
	}
	c := apiClientValue{api: on.server.api}
	options := map[string]facts.RouteExpr{}
	if len(args) > 1 {
		if args[1].Kind != "object" {
			c.address.unread = true
		} else {
			options, c.address.unread = args[1].Properties(), args[1].Spread()
		}
	}
	switch name {
	case "fromGroup":
		if c.group = on.server.group; c.group == nil {
			return value{}, true
		}
	case "make", "makeWith", "group", "endpoint":
		if c.api == nil {
			return value{}, true
		}
	default:
		return value{}, true
	}
	if given, ok := options["httpClient"]; ok {
		if h := l.standing(l.eval(file, scope, given)); h.http != nil {
			c.address = c.address.then(h.http.address)
		} else if h.kind == effect && h.inner.http != nil {
			c.address = c.address.then(h.inner.http.address)
		}
	}
	if change, ok := options["transformClient"]; ok {
		out := l.through(file, scope, change, value{kind: httpClient, http: &httpValue{}})
		if out.kind == httpClient {
			c.address = c.address.then(out.http.address)
		} else {
			c.address.unread = true
		}
	}
	if base, ok := options["baseUrl"]; ok {
		c.address = c.address.then(address{steps: []addressStep{{stepPrepend, file, scope, base, v.nested}}})
	}
	tag("EH-Q10")
	out := c.value()
	for _, option := range []string{"group", "endpoint"} {
		if name != option && (name != "endpoint" || option != "group") {
			continue
		}
		text, _, ok := l.constant(file, scope, options[option])
		if !ok {
			return value{}, true
		}
		if option == "group" {
			// The option names a group, whether it is a top level one or not.
			found := false
			for i := range c.api.groups {
				if c.api.groups[i].name == text {
					c.group, found = &c.api.groups[i], true
				}
			}
			if !found {
				return value{}, true
			}
			out = c.value()
			continue
		}
		if out = c.member(text); out.kind == unknown {
			return value{}, true
		}
	}
	return out.effect(), true
}

var pathParameter = regexp.MustCompile(`:(\w+)`)

// apiRequest reads the call of an endpoint of such a client (row EH-Q11).
func (l *linker) apiRequest(file string, c *facts.ClientCall) (clients.EffectRequest, bool) {
	callee := *c.Expression.Object
	if callee.Kind != "member_expression" && callee.Kind != "identifier" {
		return clients.EffectRequest{}, false
	}
	v := l.eval(file, c.Scope, callee)
	if v.kind != apiClient || v.api.endpoint == nil {
		return clients.EffectRequest{}, false
	}
	tag("EH-Q11")
	p := v.api.endpoint
	q := clients.EffectRequest{Method: facts.RouteExpr{Kind: "literal", Name: p.method, Text: p.method}}
	text := func(s string) facts.RouteExpr { return facts.RouteExpr{Kind: "literal", Name: s, Text: s} }
	parts, from := []facts.RouteExpr{}, 0
	for _, m := range pathParameter.FindAllStringSubmatchIndex(p.path, -1) {
		if m[0] > from {
			parts = append(parts, text(p.path[from:m[0]]))
		}
		parts, from = append(parts, facts.RouteExpr{Kind: "orval_parameter", Name: p.path[m[2]:m[3]]}), m[1]
	}
	if rest := p.path[from:]; rest != "" {
		parts = append(parts, text(rest))
	}
	q.URL = facts.RouteExpr{Kind: "template_string", Text: p.path}.WithParts(parts)
	if len(parts) == 1 {
		q.URL = parts[0]
	}
	a := v.api.address
	if _, ok := template(p.path); p.pathless || !ok {
		a.unread = true
	}
	l.based(&q, a)
	return q, true
}
