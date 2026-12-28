package outboundrs

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// alternative is one evaluated URL of a call: the only one, or one arm of
// an if or match (the branch rule).
type alternative struct {
	url        urlInfo
	resolution string
	ev         *evaluator
	branch     *branch
}

// branch is the arm of an if or match an alternative's URL comes from.
type branch struct {
	line, arm, arms int
}

func resolutionOf(ev *evaluator) string {
	switch {
	case ev.evaluated:
		return "evaluated"
	case ev.constant:
		return "constant"
	}
	return "literal"
}

// urlRow names the OB-A row of each URL form.
var urlRow = func() map[string]string {
	out := map[string]string{}
	for _, r := range outbound.URLRows {
		for _, f := range r.Forms {
			out[strings.TrimPrefix(f, "url:")] = r.ID
		}
	}
	return out
}()

// request emits the client_call of one recognised request: its URL is
// evaluated once, or once per arm of the first if or match it reads.
func (l *linker) request(s scope, i int, call *facts.RustOutExpr, req request) {
	site := s.fn.Sites[i]
	var urlExpr facts.RustOutExpr
	switch {
	case req.uri != nil:
		urlExpr = *req.uri
	case req.urlArg >= 0 && req.urlArg < len(call.Args):
		urlExpr = call.Args[req.urlArg]
	default:
		return
	}
	method := req.method
	methodText := req.methodText
	if req.methodArg >= 0 {
		method, methodText = "", ""
		if req.methodArg < len(call.Args) {
			method = l.methodOf(s, call.Args[req.methodArg])
			if method == "" {
				methodText = call.Args[req.methodArg].Text
			}
		}
	}
	ev := l.newEvaluator()
	alts := []alternative{{url: l.classify(ev, s, urlExpr, req.library), resolution: resolutionOf(ev), ev: ev}}
	if found := ev.found; found != nil {
		alts = nil
		for k := 0; k < found.arms; k++ {
			arm := l.newEvaluator()
			arm.choice = map[string]int{found.key: k}
			u := l.classify(arm, s, urlExpr, req.library)
			if arm.found != nil {
				// A second branch on the path: not read.
				alts = []alternative{{url: urlInfo{Form: outbound.URLNotResolved, Base: "unresolved"}, resolution: "evaluated", ev: arm}}
				break
			}
			alts = append(alts, alternative{url: u, resolution: resolutionOf(arm), ev: arm, branch: &branch{line: found.line, arm: k + 1, arms: found.arms}})
		}
	}
	urlText := urlExpr.Text
	if urlText == "" {
		urlText = exprText(urlExpr)
	}
	urlText = outbound.MaskURLText(urlText)
	l.emit(s, site, req, method, methodText, urlText, alts)
}

func (l *linker) emit(s scope, site facts.RustOutSite, req request, method, methodText, urlText string, alts []alternative) {
	file := s.file
	l.rows[req.row]++
	l.rows[req.row+"/"+req.head]++
	l.rows["library:"+req.library]++
	first := alts[0]
	for _, a := range alts {
		l.rows[urlRow[a.url.Form]]++
		if a.url.EnvForm != "" {
			l.rows["OB-E4"]++
			l.rows["env:"+a.url.EnvForm]++
		}
		if a.ev.formatted {
			l.rows["OB-RS5/"+outbound.FormatRustFormat]++
		}
		if a.ev.concatenated {
			l.rows["OB-RS5/"+outbound.FormatRustConcat]++
		}
		if a.ev.joined {
			l.rows["OB-RS6"]++
		}
	}
	methodName := method
	if methodName == "" {
		methodName = "DYNAMIC"
	}
	name := methodName + " " + urlText
	owner, ownerName := s.fn.Owner, s.fn.Name
	qualified := facts.Join(ownerName, name)
	identity := facts.ID("client_call", file, qualified)
	for n := 2; l.taken[identity]; n++ {
		qualified = fmt.Sprintf("%s@%d", facts.Join(ownerName, name), n)
		identity = facts.ID("client_call", file, qualified)
	}
	l.taken[identity] = true
	u := first.url
	attrs := map[string]any{"library": req.library, "language": "rust", "method": nil, "url_expression": urlText, "base": u.Base, "wrapper": nil}
	if method != "" {
		attrs["method"] = method
	} else if methodText != "" {
		attrs["method_expression"] = outbound.MaskURLText(methodText)
	}
	if u.Expression != "" && u.Base == "unresolved" {
		attrs["base_expression"] = u.Expression
	}
	if u.Authority != "" {
		attrs["authority"] = u.Authority
	}
	switch u.Form {
	case outbound.URLTemplateEnvBase:
		attrs["base_env"] = u.Env
		if u.Shown {
			attrs["base_env_default"] = u.Def
		}
	case outbound.URLComposedAuthority:
		attrs["authority_host_env"] = u.Env
		if u.AuthPort != "" {
			attrs["authority_port"] = u.AuthPort
		}
	}
	test := testscope.Classify(file, l.rules) == testscope.Test
	if first.branch == nil {
		entry, status := l.alternative(identity, s, site, first, method, attrs, test, false)
		attrs["status"] = status
		attrs["paths"] = []map[string]any{entry}
	} else {
		var entries []map[string]any
		var statuses []string
		for _, a := range alts {
			entry, status := l.alternative(identity, s, site, a, method, attrs, test, true)
			entry["base"] = a.url.Base
			if a.url.Expression != "" && a.url.Base == "unresolved" {
				entry["base_expression"] = a.url.Expression
			}
			if a.url.Form == outbound.URLTemplateEnvBase {
				entry["base_env"] = a.url.Env
			}
			entry["branch"] = map[string]any{"line": a.branch.line, "arm": a.branch.arm, "arms": a.branch.arms}
			entries = append(entries, entry)
			statuses = append(statuses, status)
		}
		attrs["status"] = callStatus(statuses)
		attrs["paths"] = entries
		attrs["may_call_one_of"] = len(entries)
		delete(attrs, "base_expression")
		delete(attrs, "base_env")
		delete(attrs, "base_env_default")
		delete(attrs, "authority")
		attrs["base"] = "unresolved"
	}
	if test {
		attrs["scope"] = "test"
	}
	span := site.Span
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: file, Span: &span, ContentHash: site.Hash, Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", owner, identity, file, span))
}

// alternative resolves one path alternative: its identity and, for a
// placed base, its link to the endpoint's routes (row PL-L8 inside the
// repository), for an external base its calls_external record. A call
// with one alternative takes the answer's attributes itself.
func (l *linker) alternative(call string, s scope, site facts.RustOutSite, a alternative, method string, attrs map[string]any, test, conditional bool) (map[string]any, string) {
	u := a.url
	entry := map[string]any{"template": nil, "origin": nil, "conditional": conditional, "resolution": a.resolution, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0}
	status := "dynamic"
	setAttr := func(k string, v any) {
		if conditional {
			entry[k] = v
		} else {
			attrs[k] = v
		}
	}
	switch {
	case u.Withheld:
		l.rows[outbound.RowNotPlaced]++
		status = outbound.CallStatusUnplaced
		setAttr("unplaced_reason", outbound.ReasonValueWithheld)
		setAttr("service_identity", map[string]any{"row": outbound.RowNotPlaced, "reason": outbound.ReasonValueWithheld})
	case u.Form == outbound.URLNotResolved || u.Template == nil:
		if !conditional {
			attrs["base"] = "unresolved"
			delete(attrs, "base_expression")
		}
	default:
		entry["template"] = *u.Template
		if u.Trailing {
			entry["trailing_slash"] = true
		}
		if u.Join != outbound.JoinText {
			entry["base_join"] = u.Join
		}
		if u.Origin != "" {
			entry["origin"] = u.Origin
		}
		base := l.base(s, site, u)
		base.Answered = l.declared.Answers(rsBaseKey(u), wholeBase(u))
		id := l.resolver.Resolve(base)
		id.KeepAddressPath(func(basePath string) string {
			return outbound.JoinPath(basePath, *u.Template, u.Join)
		})
		if a.branch != nil && id.Row != outbound.RowNotPlaced && id.Row != outbound.RowGatewayNotRead {
			id = outboundlink.WithBranch(id, s.file, a.branch.line)
		}
		l.rows[id.Row]++
		external := id.ExternalHost != "" && (id.Row == outbound.RowExternalLiteral || id.Row == outbound.RowExternalResolved)
		confidence := 1.0
		if external && (id.Row == outbound.RowExternalResolved || conditional) {
			if confidence, external = outboundlink.Confidence(id.Row, id.Assumes); !external {
				id = outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
			}
		}
		// Row SI-D4: a declared value of the whole base expression,
		// tried after the rows above and the declarations SI-D and SI-D3.
		var dv outbound.Identity
		dvApplies := false
		if !external && !id.Placed && id.Row != outbound.RowGatewayNotRead && l.declared.Declared(rsBaseKey(u)) == "" && u.Base == "unresolved" &&
			(u.Form == outbound.URLTemplateEnvBase || u.Form == outbound.URLTemplateOtherBase) {
			did, v, declared, applies := outboundlink.DeclaredValue(l.resolver, l.declared, s.file, u.Expression, *u.Template)
			if declared {
				setAttr("declared_env_base", v.Attribute())
				dv, dvApplies = did, applies
			}
		}
		switch {
		case dvApplies:
			l.rows[outbound.RowDeclaredValue]++
			id = dv.WithAddress(id)
			switch {
			case id.Placed:
				full := outboundlink.EndpointPath(id, *u.Template, u.Join)
				link := l.endpoints.Link(id, method, full, u.Trailing, test)
				status = link.Status
				entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
				if link.Reason != "" {
					setAttr("unplaced_reason", link.Reason)
				}
				if link.Status == "linked" {
					entry["match"] = link.Match
					entry["assumes"] = link.Assumes
					entry["confidence"] = link.Confidence
					l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], s.file, site.Span, link.Confidence))
				}
				if full != *u.Template {
					entry["endpoint_path"] = full
				}
			case id.ExternalHost != "":
				status = outbound.CallStatusExternal
				setAttr("external_host", id.ExternalHost)
				node, edge := outboundlink.External(call, s.file, site.Span, id, id.Confidence, false)
				if !l.externals[node.Identity] {
					l.externals[node.Identity] = true
					l.nodes = append(l.nodes, node)
				}
				l.edges = append(l.edges, edge)
			default:
				status = outbound.CallStatusUnplaced
				setAttr("unplaced_reason", id.Reason)
				if target, ok := l.endpoints.Suggested(method, *u.Template, u.Trailing, test); ok {
					setAttr("suggested_target", target)
				}
			}
		case external:
			status = outbound.CallStatusExternal
			setAttr("external_host", id.ExternalHost)
			if len(u.Starts) > 0 {
				entry["segment_starts"] = u.Starts
			}
			node, edge := outboundlink.External(call, s.file, site.Span, id, confidence, conditional)
			if !l.externals[node.Identity] {
				l.externals[node.Identity] = true
				l.nodes = append(l.nodes, node)
			}
			l.edges = append(l.edges, edge)
		case id.Placed:
			full := outboundlink.EndpointPath(id, *u.Template, u.Join)
			link := l.endpoints.Link(id, method, full, u.Trailing, test)
			status = link.Status
			if link.Reason != "" {
				l.rows["OB-A10"]++
				setAttr("unplaced_reason", link.Reason)
			}
			l.rows[outbound.RowProjectIdentity+"/"+link.Status]++
			entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
			if link.Status == "linked" {
				entry["match"] = link.Match
				entry["assumes"] = link.Assumes
				entry["confidence"] = link.Confidence
				l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], s.file, site.Span, link.Confidence))
			}
			if full != *u.Template {
				entry["endpoint_path"] = full
			}
		case l.declared.Declared(rsBaseKey(u)) == outbound.IdentityDeclaredExternal && id.Row != outbound.RowGatewayNotRead:
			// Row SI-D: declared by you an external service.
			key := rsBaseKey(u)
			l.rows[outbound.RowDeclaredExternal]++
			id = outboundlink.DeclaredExternal(key).WithAddress(id)
			status = outbound.CallStatusExternal
			setAttr("external_host", outboundlink.ExternalName(key))
			setAttr("declared_base", key)
			node, edge := outboundlink.DeclaredExternalRecord(call, s.file, site.Span, key)
			if !l.externals[node.Identity] {
				l.externals[node.Identity] = true
				l.nodes = append(l.nodes, node)
			}
			l.edges = append(l.edges, edge)
		case l.declared.Declared(rsBaseKey(u)) == outbound.IdentityDeclaredService && id.Row != outbound.RowGatewayNotRead:
			// Row SI-D3: declared by you one of the project's services.
			key := rsBaseKey(u)
			did, value, _ := outboundlink.DeclaredService(l.resolver, l.declared, key)
			l.rows[outbound.RowDeclaredService]++
			id = did.WithAddress(id)
			setAttr("declared_base", key)
			setAttr("declared_service", value)
			status = outbound.CallStatusUnplaced
			if id.Placed {
				full := *u.Template
				link := l.endpoints.Link(id, method, full, u.Trailing, test)
				status = link.Status
				entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
				if link.Reason != "" {
					setAttr("unplaced_reason", link.Reason)
				}
				if link.Status == "linked" {
					entry["match"] = link.Match
					entry["assumes"] = link.Assumes
					entry["confidence"] = link.Confidence
					l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], s.file, site.Span, link.Confidence))
				}
			} else {
				setAttr("unplaced_reason", id.Reason)
			}
		default:
			status = outbound.CallStatusUnplaced
			reason := id.Reason
			if reason == "" {
				reason = outbound.ReasonBaseNotRead
			}
			setAttr("unplaced_reason", reason)
			if target, ok := l.endpoints.Suggested(method, *u.Template, u.Trailing, test); ok {
				setAttr("suggested_target", target)
			}
		}
		setAttr("service_identity", outboundlink.IdentityAttribute(id))
	}
	entry["status"] = status
	return entry, status
}

// wholeBase is the base expression a clients.env_bases value may stand for
// (row SI-D4), "" for a base of another form.
func wholeBase(u urlInfo) string {
	if u.Form == outbound.URLTemplateEnvBase {
		return u.Expression
	}
	return ""
}

// callStatus is the status of a call with several alternatives: linked
// when one links, else ambiguous, external, unplaced, then dynamic.
func callStatus(statuses []string) string {
	for _, want := range []string{"linked", "ambiguous", "test_only", outbound.CallStatusExternal, outbound.CallStatusUnplaced, "unmatched"} {
		for _, s := range statuses {
			if s == want {
				return want
			}
		}
	}
	return "dynamic"
}

// base builds what the identity layer reads of a call's base.
func (l *linker) base(s scope, site facts.RustOutSite, u urlInfo) outbound.Base {
	b := outbound.Base{Language: "rust", File: s.file, Line: site.Span.StartLine, Form: u.Form, Expression: u.Expression}
	if u.Template != nil {
		b.Path, b.Join = *u.Template, u.Join
	}
	switch u.Form {
	case outbound.URLLiteralAbsolute, outbound.URLTemplateLiteralOrigin:
		b.Origin, b.Host, b.Port = u.Origin, u.Host, u.Port
	case outbound.URLTemplateEnvBase:
		b.Env = u.Env
		if u.Shown {
			b.EnvDefault, b.HasDefault = u.Def, true
		}
	case outbound.URLComposedAuthority:
		b.AuthorityHostEnv, b.AuthorityPort, b.Scheme = u.Env, u.AuthPort, u.Scheme
		if u.Shown {
			b.EnvDefault, b.HasDefault = u.Def, true
		}
	}
	return b
}

// rsBaseKey is an alternative's base key as the Help question groups
// calls (outbound.BaseKey): its environment variable, else its unread
// base expression, else its literal origin.
func rsBaseKey(u urlInfo) string {
	switch {
	case u.Env != "" && (u.Form == outbound.URLTemplateEnvBase || u.Form == outbound.URLComposedAuthority):
		return u.Env
	case u.Expression != "" && u.Base == "unresolved":
		return u.Expression
	}
	return u.Origin
}
