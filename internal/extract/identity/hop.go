package identity

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// gatewayView is one stored gateway_routes node.
type gatewayView struct {
	family   string
	table    *gateway.Table
	template *templateView
	// static is the files side of an nginx service (rows NG-S).
	static *PageServer
}

type templateView struct {
	file, renderer string
	vars           []templateVar
}

func readGateway(a map[string]any) *gatewayView {
	g := &gatewayView{family: attrString(a, "gateway")}
	data, err := json.Marshal(a["table"])
	if err != nil {
		return nil
	}
	var t gateway.Table
	if json.Unmarshal(data, &t) != nil {
		return nil
	}
	g.table = &t
	g.static = readPageServer(a)
	if tm := attrMap(a, "template"); tm != nil {
		tv := &templateView{file: attrString(tm, "file"), renderer: attrString(tm, "renderer")}
		for _, v := range attrMaps(tm, "vars") {
			tv.vars = append(tv.vars, templateVar{Name: attrString(v, "name"), Value: attrString(v, "value"), Source: attrString(v, "source")})
		}
		g.template = tv
	}
	return g
}

// gatewayRows are the SI rows of the read gateways.
var gatewayRows = map[string]string{gateway.Nginx: outbound.RowGatewayNginx, gateway.Traefik: outbound.RowGatewayTraefik, gateway.Envoy: outbound.RowGatewayEnvoy}

// maxHops bounds a chain of gateways (the developer's decision Q11 sets
// no cap on the hops of a chain; the bound only stops a loop).
const maxHops = 4

// Hop follows a call whose base names a gateway (row SI-G4) through the
// gateway's read routing (rows SI-G1 to SI-G3): the route its path takes,
// the upstream service the route forwards to, as the Compose network of
// the gateway resolves the upstream's host (row SI-1 on the gateway's
// files), and the path the upstream receives. full is the path the
// gateway receives (the base's path joined to the call's). Every hop of a
// chain must be a read form; the link names the caller's sets, SI-V9 (and
// SI-V20 for a rendered template, SI-V22 for a login check) of every hop and the upstream's sets,
// at the lowest of their bands. A form no audit reads, a route the
// gateway answers itself and an upstream that is not placed keep SI-G4
// with the form named (GatewayForm).
func (m *Model) Hop(p Placement, full string) Placement {
	return m.hop(p, full, 0)
}

func (m *Model) hop(p Placement, full string, depth int) Placement {
	if p.Row != outbound.RowGatewayNotRead || p.Gateway == "" || p.Status != StatusUnplaced {
		return p
	}
	if p.Gateway == ingressGateway {
		return m.ingressHop(p, full)
	}
	form := func(f string) Placement {
		q := p
		q.GatewayForm = f
		return q
	}
	g := m.gateways[p.ComposeFile+"\x00"+p.Service]
	switch {
	case g == nil || g.table == nil:
		return form(p.Gateway + " configuration not read")
	case full == "":
		return form("the call's path is not read")
	case depth >= maxHops:
		return form("a chain of more than four gateways")
	case p.via == nil || p.via.Status != StatusPlaced:
		return form("the caller's base is not placed")
	}
	res := g.table.Route(gateway.Request{Host: p.Host, Port: p.Port, Scheme: p.Scheme, Path: full})
	switch res.Kind {
	case gateway.NotRead:
		tag("SI-G4/" + g.family)
		return form(res.Form + " (" + strings.Join(res.Rows, ", ") + ")")
	case gateway.Answered:
		tag("SI-G4/answered")
		return form("answered by " + p.Service + ": " + res.Form)
	}
	gw := m.named(p.ComposeFile, p.Service)
	if gw == nil {
		return form("gateway service not found")
	}
	type target struct{ host, port string }
	var targets []target
	switch {
	case res.Upstream.Service != "":
		targets = []target{{res.Upstream.Service, res.Upstream.Port}}
	case len(res.Upstream.Hosts) > 0:
		for _, h := range res.Upstream.Hosts {
			host, port := splitHostPortLower(h)
			targets = append(targets, target{host, port})
		}
	default:
		targets = []target{{res.Upstream.Host, res.Upstream.Port}}
	}
	var ups []Placement
	for _, tg := range targets {
		// An upstream no service answers for may be an address of a
		// service the user named (row SI-D5); a refused hop names it.
		upstream := addressBase{by: Requester{From: p.ComposeFile}, host: tg.host, port: tg.port, scheme: res.Upstream.Scheme}
		refuse := func(f string, up Placement) Placement {
			q := form(f)
			if len(targets) == 1 && up.Address != "" {
				q.Address, q.AddressPath, q.AddressFrom = up.Address, up.AddressPath, up.AddressFrom
				if q.AddressPath == "" {
					q.AddressPath = res.Path
				}
			}
			return q
		}
		t := m.named(p.ComposeFile, tg.host)
		if t == nil {
			up := m.orAddress(notService(tg.host), upstream)
			if up.Status != StatusPlaced {
				return refuse("upstream "+tg.host+" names no service of "+p.ComposeFile, up)
			}
			ups = append(ups, up)
			continue
		}
		up := m.toService(gw, t, tg.host, tg.port, res.Upstream.Scheme, placeLink{row: outbound.RowComposeHost, caller: gw, subject: "gateway `" + strings.ReplaceAll(p.Service, "`", "'") + "`'s request"})
		if up.Row == outbound.RowGatewayNotRead {
			up = m.hop(up, res.Path, depth+1)
		} else {
			up = m.orAddress(up, upstream)
		}
		if up.Status != StatusPlaced {
			reason := up.Reason
			if up.GatewayForm != "" {
				reason += ": " + up.GatewayForm
			}
			return refuse("upstream "+tg.host+" not placed ("+reason+")", up)
		}
		ups = append(ups, up)
	}
	for _, u := range ups[1:] {
		if u.Endpoint != ups[0].Endpoint || u.Service != ups[0].Service {
			return form("upstream group of several services")
		}
	}
	up := ups[0]
	row := gatewayRows[g.family]
	config := res.Config
	if res.Route != "" {
		config += " (" + res.Route + ")"
	}
	sets := []AssumptionRef{}
	conf, band := p.via.Confidence, p.via.Band
	add := func(r, id string, values map[string]string) bool {
		text, ok := outbound.AssumptionText(id, values)
		c, b, ok2 := evidenceBand(r, id)
		if !ok || !ok2 {
			return false
		}
		sets = append(sets, AssumptionRef{ID: id, Text: text})
		if c < conf {
			conf = c
		}
		if band == "" || entry.EvidenceRank(b) > entry.EvidenceRank(band) {
			band = b
		}
		return true
	}
	if !add(row, "SI-V9", map[string]string{"g": p.Service, "path": full, "s": up.Service, "config": config}) {
		return form("no evidence entry for " + row)
	}
	if len(res.Vars) > 0 {
		values, ok := templateValues(g.template, res.Vars)
		if !ok || !add(row, "SI-V20", map[string]string{"template": g.template.file, "values": values, "g": p.Service}) {
			return form("the template's values are not read")
		}
	}
	for _, at := range res.Checks {
		if !add(row, "SI-V22", map[string]string{"config file:line": at, "g": p.Service}) {
			return form("no evidence entry for the login check at " + at)
		}
	}
	if up.Confidence < conf {
		conf = up.Confidence
	}
	if up.Band != "" && (band == "" || entry.EvidenceRank(up.Band) > entry.EvidenceRank(band)) {
		band = up.Band
	}
	if math.IsInf(conf, 1) {
		return form("no confidence")
	}
	tag(row)
	out := up
	out.Row = row
	out.Gateway = p.Service
	out.GatewayPath = up.GatewayPath
	if out.GatewayPath == "" {
		out.GatewayPath = res.Path
	}
	out.GatewayRoute = config
	out.BasePath = ""
	out.Assumptions = append(append(append([]AssumptionRef{}, p.via.Assumptions...), sets...), up.Assumptions...)
	out.Confidence, out.Band = conf, band
	out.Source = p.via.Source
	return out
}

// templateValues fills SI-V20's <values>: each variable the route uses,
// with its kept value and the file that set it.
func templateValues(t *templateView, used []string) (string, bool) {
	if t == nil {
		return "", false
	}
	var parts []string
	seen := map[string]bool{}
	for _, name := range used {
		if seen[name] {
			continue
		}
		seen[name] = true
		found := false
		for _, v := range t.vars {
			if v.Name == name {
				parts = append(parts, name+" = "+v.Value+" from "+v.Source)
				found = true
			}
		}
		if !found {
			return "", false
		}
	}
	return strings.Join(parts, ", "), true
}

func splitHostPortLower(hp string) (string, string) {
	if i := strings.LastIndex(hp, ":"); i >= 0 && !strings.HasSuffix(hp, "]") {
		return strings.ToLower(hp[:i]), hp[i+1:]
	}
	return strings.ToLower(hp), ""
}
