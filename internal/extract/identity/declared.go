package identity

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// DeclaredService places a call whose base key the user declared one of
// the project's own services (clients.service_bases, row SI-D3 of the
// outbound HTTP claim contract): value is `compose:<service>` (the one
// folder the Compose service of that name builds from, in any Compose
// project of the repository), `kubernetes:<namespace>/<name>` (the
// Service's workload joined to a folder as row SI-16 joins it) or
// `member:<repository>` (unplaced here with reason declared_member: the
// project pass links it to that member). The declaration states the
// identity, never the repository: the placement is inferred at the
// declaration tier (0.9 at most) and names AssumeDeclaredService.
func (m *Model) DeclaredService(key, value string) Placement {
	text := outbound.DeclaredServiceText(key, value)
	declared := AssumptionRef{ID: outbound.AssumeDeclaredService, Text: text}
	switch {
	case strings.HasPrefix(value, "compose:"):
		name := strings.TrimPrefix(value, "compose:")
		var found *composeView
		for _, c := range m.compose {
			if c.service != name || c.gateway != "" {
				continue
			}
			if c.folder == "" {
				return notPlaced(outbound.ReasonServiceFolderUnknown)
			}
			if found != nil && found.folder != c.folder {
				return notPlaced(outbound.ReasonIdentityAmbiguous)
			}
			found = c
		}
		if found == nil {
			return notPlaced(outbound.ReasonHostNotAService)
		}
		tag(outbound.RowDeclaredService)
		return Placement{Status: StatusPlaced, Row: outbound.RowDeclaredService, Deployment: DeploymentCompose, Service: name, ComposeFile: found.group,
			Endpoint: found.folder, Exclude: m.excluded(found), Host: name, Confidence: outbound.DeclaredConfidence, Band: "declaration",
			Assumptions: []AssumptionRef{declared}}
	case strings.HasPrefix(value, "kubernetes:"):
		ns, name, _ := strings.Cut(strings.TrimPrefix(value, "kubernetes:"), "/")
		port := ""
		for _, s := range m.services {
			// A Service written without a namespace is offered as
			// namespace "default" (the Help panel's label): it is that
			// Service.
			if s.name == name && (s.namespace == ns || s.namespace == "" && ns == "default") && len(s.ports) > 0 {
				port, ns = s.ports[0], s.namespace
				break
			}
		}
		if port == "" {
			return notPlaced(outbound.ReasonHostNotAService)
		}
		p, found := m.kubernetesTarget(ns, name, port, "http", "", nil, nil, true)
		if !found || p.Status != StatusPlaced {
			if !found {
				return notPlaced(outbound.ReasonHostNotAService)
			}
			return p
		}
		tag(outbound.RowDeclaredService)
		p.Row, p.Port, p.Scheme, p.Source = outbound.RowDeclaredService, "", "", nil
		p.Assumptions = append([]AssumptionRef{declared}, p.Assumptions...)
		if p.Confidence > outbound.DeclaredConfidence || p.Confidence == 0 {
			p.Confidence = outbound.DeclaredConfidence
		}
		return p
	case strings.HasPrefix(value, "member:"):
		tag(outbound.RowDeclaredService)
		return Placement{Status: StatusUnplaced, Row: outbound.RowDeclaredService, Reason: outbound.ReasonDeclaredMember, Service: strings.TrimPrefix(value, "member:"),
			Assumptions: []AssumptionRef{declared}}
	}
	return notPlaced(outbound.ReasonBaseNotRead)
}

// DeclaredValue places a call whose base expression the user declared
// holds an http(s) origin (clients.env_bases, row SI-D4 of the outbound
// HTTP claim contract): the origin's host and port are placed as a
// literal origin of the caller's file is (Compose and Kubernetes names,
// the local rows SI-14 and SI-15, a gateway hop, an external host), and
// the answer names the declaration first. A server-side call is never
// placed by the value's path alone: a value without a host is not this
// row's (ok false). The placement is inferred, at most the declaration
// tier (0.9); an answer that places nothing keeps its row and reason.
// path is the call's path, for a gateway hop.
func (m *Model) DeclaredValue(file string, v outbound.DeclaredValue, path string) (Placement, bool) {
	scheme, host, port, basePath, ok := v.Origin()
	if !ok {
		return Placement{}, false
	}
	p := m.Resolve(Query{File: file, Host: host, Port: port, Scheme: scheme})
	if p.Row == outbound.RowGatewayNotRead {
		p = m.Hop(p, JoinPath(basePath, path))
	}
	if p.Status != StatusPlaced && p.Status != StatusExternal {
		return p, true
	}
	tag(outbound.RowDeclaredValue)
	p.Row = outbound.RowDeclaredValue
	if p.GatewayPath == "" && basePath != "" {
		p.BasePath = basePath
	}
	p.Source = nil
	p.Assumptions = append([]AssumptionRef{{ID: outbound.AssumeDeclaredValue, Text: outbound.DeclaredValueText(v)}}, p.Assumptions...)
	if p.Confidence > outbound.DeclaredConfidence || p.Confidence == 0 {
		p.Confidence = outbound.DeclaredConfidence
	}
	return p, true
}
