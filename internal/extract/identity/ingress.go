package identity

import (
	"math"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// ingressView is one stored kubernetes_ingress node.
type ingressView struct {
	name, namespace, class, file, unread string
	rules                                []ingressRule
}

type ingressRule struct {
	host  string
	paths []gateway.IngressPath
}

func readIngress(file string, a map[string]any) ingressView {
	v := ingressView{name: attrString(a, "name"), namespace: attrString(a, "namespace"), class: attrString(a, "class"), file: file, unread: attrString(a, "unread")}
	for _, r := range attrMaps(a, "rules") {
		rule := ingressRule{host: attrString(r, "host")}
		for _, p := range attrMaps(r, "paths") {
			rule.paths = append(rule.paths, gateway.IngressPath{Path: attrString(p, "path"), Type: attrString(p, "type"), Service: attrString(p, "service"),
				Port: attrString(p, "port"), Unread: attrString(p, "unread"), Config: attrString(p, "config")})
		}
		v.rules = append(v.rules, rule)
	}
	return v
}

// ingressGateway marks a placement whose host is an Ingress host rule.
const ingressGateway = "ingress"

// ingressHost answers a literal host that a host rule of an Ingress of
// the plain manifests names (row SI-G5): the call reaches the cluster's
// Ingress controller, which routes it by the Ingress paths (Hop).
func (m *Model) ingressHost(q Query) (Placement, bool) {
	var names []string
	for _, in := range m.ingresses {
		for _, r := range in.rules {
			if r.host != "" && gateway.IngressHostMatch(r.host, q.Host) {
				names = append(names, ingressName(in))
				break
			}
		}
	}
	if len(names) == 0 {
		return Placement{}, false
	}
	sort.Strings(names)
	tag("SI-G5/host")
	via := Placement{Status: StatusPlaced, Confidence: math.Inf(1)}
	return Placement{Status: StatusUnplaced, Row: outbound.RowGatewayNotRead, Reason: outbound.ReasonGatewayNotRead, Deployment: DeploymentKubernetes,
		Service: "Ingress " + strings.Join(names, ", "), Gateway: ingressGateway, Host: q.Host, Port: q.Port, Scheme: q.Scheme, via: &via}, true
}

// ingressHop follows a call to an Ingress host through the paths of the
// Ingress objects whose host rules name it (the API's matching: Exact and
// Prefix, the longest path first) to the backend Service, placed as a
// literal Service host of the Ingress's namespace (row SI-16).
func (m *Model) ingressHop(p Placement, full string) Placement {
	form := func(f string) Placement {
		q := p
		q.GatewayForm = f
		return q
	}
	if full == "" {
		return form("the call's path is not read")
	}
	if p.Port != "" && p.Port != defaultPort(p.Scheme) {
		return form("port " + p.Port + " (an Ingress controller listens on the scheme's port)")
	}
	var paths []gateway.IngressPath
	var owners []ingressView
	classes := map[string]bool{}
	for _, in := range m.ingresses {
		for _, r := range in.rules {
			if r.host == "" || !gateway.IngressHostMatch(r.host, p.Host) {
				continue
			}
			if in.unread != "" {
				return form(in.unread + " in " + in.file)
			}
			classes[in.class] = true
			for _, ip := range r.paths {
				paths = append(paths, ip)
				owners = append(owners, in)
			}
		}
	}
	if len(classes) > 1 {
		return form("Ingress objects of different classes name the host")
	}
	i, res := gateway.IngressRoute(paths, full)
	switch res.Kind {
	case gateway.NotRead:
		return form(res.Form + " (KS-18)")
	case gateway.Answered:
		return form("answered by the Ingress controller: " + res.Form)
	}
	in := owners[i]
	up, found := m.kubernetesTarget(in.namespace, res.Upstream.Service, res.Upstream.Port, "http", "", nil, nil, true)
	backend := addressBase{by: Requester{From: config.ServiceKubernetes + in.namespace}, host: res.Upstream.Service, port: res.Upstream.Port, scheme: "http"}
	if found {
		up = m.orAddress(up, backend)
	}
	if !found || up.Status != StatusPlaced {
		reason := "names no Service of namespace " + in.namespace
		if found {
			reason = up.Reason
		}
		q := form("backend " + res.Upstream.Service + " not placed (" + reason + ")")
		if found && up.Address != "" {
			q.Address, q.AddressPath, q.AddressFrom = up.Address, full, up.AddressFrom
		}
		return q
	}
	text, ok := outbound.AssumptionText("SI-V9", map[string]string{"g": "Ingress " + ingressName(in), "path": full, "s": up.Service, "config": res.Config + " (" + res.Route + ")"})
	c, band, ok2 := evidenceBand(outbound.RowGatewayIngress, "SI-V9")
	if !ok || !ok2 {
		return form("no evidence entry for " + outbound.RowGatewayIngress)
	}
	if up.Confidence < c {
		c = up.Confidence
	}
	tag(outbound.RowGatewayIngress)
	out := up
	out.Row = outbound.RowGatewayIngress
	out.Gateway = "Ingress " + ingressName(in)
	out.GatewayPath = full
	out.GatewayRoute = res.Config + " (" + res.Route + ")"
	out.BasePath = ""
	out.Assumptions = []AssumptionRef{{ID: "SI-V9", Text: text}}
	for _, a := range up.Assumptions {
		// The backend is in the Ingress's namespace by the API: the bare
		// name needs no assumption about the caller's namespace (SI-V15).
		if a.ID != "SI-V15" {
			out.Assumptions = append(out.Assumptions, a)
		}
	}
	out.Confidence, out.Band = c, band
	if up.Band != "" && entry.EvidenceRank(up.Band) > entry.EvidenceRank(band) {
		out.Band = up.Band
	}
	return out
}

// ingressName is an Ingress's namespace and name ("name" alone when the
// manifest gives no namespace).
func ingressName(in ingressView) string {
	if in.namespace == "" {
		return in.name
	}
	return in.namespace + "/" + in.name
}
