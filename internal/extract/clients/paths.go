package clients

import (
	"reflect"
	"regexp"
	"slices"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
)

func valueExpr(v urlValue, original expr) expr {
	if v.kind == "string" {
		if allLiteral(v.pieces) {
			return expr{Kind: "literal", Name: v.text, Text: original.Text}
		}
		e := expr{Kind: "template_string", Text: original.Text}
		for _, p := range v.pieces {
			if p.literal {
				if p.text == "" {
					continue
				}
				e.SetParts(append(e.Parts(), expr{Kind: "literal", Name: p.text}))
			} else {
				e.SetParts(append(e.Parts(), p.expression))
			}
		}
		return e
	}
	if v.kind == "dynamic" && len(v.pieces) == 1 {
		return v.pieces[0].expression
	}
	// fetch/axios do not receive a URL string for unsupported bare value kinds.
	return expr{Kind: "unknown", Text: original.Text}
}

func (r *resolver) pathAttributes(file string, scope, urlScope int, q request, method string, static bool, bases map[string]string) (map[string]any, *evaluation) {
	return r.pathAttributesEnv(file, scope, urlScope, q, method, static, bases, nil)
}

func (r *resolver) pathAttributesEnv(file string, scope, urlScope int, q request, method string, static bool, bases map[string]string, env *environment) (map[string]any, *evaluation) {
	ev := newEvaluation(r)
	ev.paths, ev.keys = true, q.swr
	values := ev.expression(evaluationContext{file: file, scope: urlScope, env: env}, q.url)
	return r.addressAttributes(file, scope, urlScope, q, method, static, bases, ev, values)
}

// addressAttributes gives a call's attributes from the values of its address.
func (r *resolver) addressAttributes(file string, scope, urlScope int, q request, method string, static bool, bases map[string]string, ev *evaluation, values valueSet) (map[string]any, *evaluation) {
	resolution := "literal"
	if ev.constant {
		resolution = "constant"
	}
	if ev.evaluated {
		resolution = "evaluated"
	}
	if ev.exhausted {
		values = valueSet{unknownValue(q.url)}
	}
	var paths []map[string]any
	// expressions holds each entry's base expression while values merge
	// into it; mixed marks an entry whose values disagree on it.
	var expressions []any
	var mixed []bool
	attrs := map[string]any{"library": q.library, "method": nil, "base": "unresolved", "status": "dynamic"}
	if static {
		attrs["method"] = method
	} else {
		attrs["method_expression"] = compact(q.method.Text)
	}
	// add takes one address with its base, or merges it into an equal one.
	add := func(entry map[string]any, base string, expression any) {
		key := sprintKey(entry)
		if old, ok := ev.bases[key]; entry[ownBase] == nil && (!ok || base == "unresolved" || old == "none") {
			ev.bases[key] = base
		}
		for i, p := range paths {
			// Alternatives with different origins (or an origin and none)
			// stay separate: each is decided by its own origin.
			if p["template"] == entry["template"] && p["trailing_slash"] == entry["trailing_slash"] && p["origin"] == entry["origin"] && p["origin_resolution"] == entry["origin_resolution"] {
				p["conditional"] = p["conditional"] == true || entry["conditional"] == true
				if !reflect.DeepEqual(p["segment_starts"], entry["segment_starts"]) {
					delete(p, "segment_starts")
				}
				if expressions[i] != expression {
					mixed[i] = true
				}
				if entry[closedBase] == nil {
					delete(p, closedBase)
				}
				if p[openBase] == nil && entry[openBase] != nil {
					p[openBase] = entry[openBase]
				}
				return
			}
		}
		paths = append(paths, entry)
		expressions = append(expressions, expression)
		mixed = append(mixed, false)
		if entry[writtenSibling] == nil || entry[ownAddress] == true {
			// The call's own address, not one below a written path.
			attrs["base"] = base
			if expression != nil {
				attrs["base_expression"] = expression
			}
		}
	}
	local := 0
	// alternatives are the addresses below the paths written for a base
	// (row AB-2), after the calls' own.
	var alternatives []func()
	for _, v := range values {
		if q.swr && v.emptyKey() {
			// SWR does not fetch for an empty key (rows NX-L2, SK-1).
			continue
		}
		if v.kind == "string" && localAddress.MatchString(leadingText(v.pieces)) {
			// Row NR-1: the page reads it itself.
			local++
			continue
		}
		request := q
		request.url = valueExpr(v, q.url)
		request.pageOrigin = v.pageOrigin
		attributeScope := scope
		if q.library == "hey-api" {
			// hey-api baseURL uses the bounded evaluator's lexical scopes.
			attributeScope = urlScope
		}
		a := r.attributes(file, attributeScope, request, method, static, bases)
		entry := map[string]any{"template": a["path_template"], "origin": a["origin"], "conditional": v.conditional, "resolution": resolution, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0}
		if v.originResolution == "unresolved" {
			entry["origin"] = nil
			entry["origin_resolution"] = "unresolved"
			a["base"] = "none"
			if v.originBase != "" {
				// The base supplies the origin only: the path is the
				// object's own (docs/extract/clients.md "Build-time
				// constant bases").
				a["base"] = "unresolved"
				a["base_expression"] = v.originBase
			}
		}
		if v.originResolution == "unresolved" {
			delete(a, baseSourceKey)
			delete(a, openBase)
		}
		if name, ok := a[openBase]; ok && a["base"] == "unresolved" {
			baseTag("AB-1")
			entry[openBase] = name
			if name == unreadClient {
				entry[baseForm], entry[exactOnly] = "expression", true
			}
		}
		if a["trailing_slash"] == true {
			entry["trailing_slash"] = true
		}
		if starts, ok := a["segment_starts"]; ok {
			// What a segment that is not fully read starts with. No link
			// is made from it: the answers on routes without a linked
			// caller compare with it (ADR 0114).
			entry["segment_starts"] = starts
		}
		if b, ok := a["page_base"]; ok {
			entry["page_base"] = b
		}
		if j, ok := a["base_join"]; ok {
			// How the path joins a base resolved later (rows OB-TS1, OB-TS2).
			entry["base_join"] = j
		}
		for _, more := range r.baseAlternatives(entry, a) {
			base, expression := "constant", any(nil)
			if lead, ok := more[openBase]; ok && more[basePath] == nil && more[ownBase] == nil {
				base, expression = "unresolved", lead
			}
			alternatives = append(alternatives, func() { add(more, base, expression) })
		}
		add(entry, a["base"].(string), a["base_expression"])
	}
	if local > 0 && local == len(values) {
		attrs[noRequest] = true
	}
	if len(alternatives) > 0 {
		alternativeBases(paths, expressions, mixed, ev)
		if attrs[EnvBaseUnapplied] = ownAddresses(attrs, paths); len(paths)+len(alternatives) > 4 {
			alternatives = nil
		}
		for _, p := range paths {
			delete(p, "base")
			delete(p, "base_expression")
			p["conditional"] = p["conditional"] == true || len(alternatives) > 0 && p[writtenSibling] != nil
		}
	}
	for _, more := range alternatives {
		more()
	}
	alternativeBases(paths, expressions, mixed, ev)
	if len(paths) > 4 || len(paths) == 0 {
		conditional := false
		for _, p := range paths {
			conditional = conditional || p["conditional"] == true
		}
		paths = []map[string]any{{"template": nil, "origin": nil, "conditional": conditional, "resolution": resolution, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0}}
	}
	sort.Slice(paths, func(i, j int) bool {
		a, aok := paths[i]["template"].(string)
		b, bok := paths[j]["template"].(string)
		if aok != bok {
			return aok
		}
		if a != b {
			return a < b
		}
		if ti, tj := paths[i]["trailing_slash"] == true, paths[j]["trailing_slash"] == true; ti != tj {
			return !ti
		}
		oi, _ := paths[i]["origin"].(string)
		oj, _ := paths[j]["origin"].(string)
		return oi < oj
	})
	allNull := true
	for _, p := range paths {
		allNull = allNull && p["template"] == nil
	}
	if allNull {
		attrs["base"] = "unresolved"
		delete(attrs, "base_expression")
		if len(paths) == 1 && !q.handed && r.composedEligible(file, scope, q) {
			// Row OB-A5: the TypeScript server-side pass reads it.
			if a, ok := r.composedAuthority(file, scope, r.pieces(file, scope, q.url)); ok {
				attrs["composed_authority"] = a
			}
		}
	}
	attrs["paths"] = paths
	helpers := ev.helperIDs()
	if len(helpers) > 0 {
		if len(helpers) > 10 {
			helpers = helpers[:10]
		}
		attrs["helpers"] = helpers
	}
	// Rows NE-1 to NE-3: the inlined Next.js public values the path holds.
	nextEnvAttributes(attrs, nextEnvUses(values))
	return attrs, ev
}

// alternativeBases stores each alternative's base on calls whose call-level
// base does not decide it: more than one alternative, or a conditional one.
// base is the kind the matcher uses for the alternative (linkPaths);
// base_expression is its unresolved base's expression when every value
// merged into the alternative has the same one, and is omitted otherwise.
// The project link pass (ADR 0075) matches each alternative from these.
func alternativeBases(paths []map[string]any, expressions []any, mixed []bool, ev *evaluation) {
	several := len(paths) > 1
	for _, p := range paths {
		several = several || p["conditional"] == true
	}
	if !several {
		return
	}
	for i, p := range paths {
		if p["template"] == nil {
			continue
		}
		base := ev.baseOf(p)
		p["base"] = base
		if base == "unresolved" && !mixed[i] && expressions[i] != nil {
			p["base_expression"] = expressions[i]
		}
	}
}

// baseOf is the base kind of an address, as the matcher uses it.
func (ev *evaluation) baseOf(p map[string]any) string {
	if own, ok := p[ownBase].(string); ok {
		return own
	}
	return ev.bases[sprintKey(p)]
}

func (m matcher) linkPaths(identity, file string, span contract.Span, attrs map[string]any, ev *evaluation) []contract.Edge {
	return m.linkPathsChecked(identity, file, span, attrs, ev, nil)
}

// linkPathsChecked is linkPaths with row CP-12's check (nil for none): an
// alternative the check refuses keeps the status it gives and is not
// matched.
func (m matcher) linkPathsChecked(identity, file string, span contract.Span, attrs map[string]any, ev *evaluation, check parameterCheck) []contract.Edge {
	paths := attrs["paths"].([]map[string]any)
	byTarget := map[string]contract.Edge{}
	for _, p := range paths {
		p["scope"] = attrs["scope"]
		p["method"] = attrs["method"]
		stored, hasBase := p["base"]
		p["base"] = ev.baseOf(p)
		p["path_template"] = p["template"]
		if r := ev.r; r != nil && r.applications != nil {
			p[callerApplication] = calledFrom{directory: r.applicationOf(file), applications: r.applications}
		}
		var links []contract.Edge
		if check == nil || len(paths) != 1 || !check(p) {
			links = m.link(identity, file, span, p)
		}
		for _, edge := range links {
			if old, exists := byTarget[edge.Target]; !exists || edge.Confidence > old.Confidence {
				edge.Evidence = append(edge.Evidence, ev.evidenceList()...)
				byTarget[edge.Target] = edge
			}
			p["candidates"] = []string{edge.Target}
		}
		delete(p, "method")
		delete(p, "base")
		if hasBase {
			p["base"] = stored
		}
		delete(p, "path_template")
		delete(p, "scope")
		delete(p, unknownPrefixTier)
		delete(p, callerApplication)
		delete(p, ownBase)
		delete(p, otherServer)
		delete(p, outsideServer)
		delete(p, exactOnly)
		delete(p, callSettings)
	}
	paths = droppedSiblings(paths)
	for _, p := range paths {
		if p["status"] == "linked" {
			delete(p, ownServer)
		}
		if assumed, _ := p["assumes"].([]string); p["status"] == "linked" && !slices.Contains(assumed, AssumeOpenBase) && !slices.Contains(assumed, AssumeOwnServer) {
			// The link leaves no base out.
			for _, k := range []string{openBase, basePath, basePathFile, basePathRemoved, baseForm} {
				delete(p, k)
			}
		}
	}
	attrs["paths"] = paths
	// The assumptions of the linked alternatives, once each in path order:
	// Next.js ones (NX-V1, NX-V3) and the matched route path entry's own
	// (GR-V5, RO-V1, RO-V2) first, then the unknown-prefix
	// tier's (rows UP-19, UP-V1, UP-V2, with the entry's path assumptions
	// after them).
	for _, tier := range []bool{false, true} {
		for _, p := range paths {
			if p["assumes"] == nil || p["status"] != "linked" || (p["route_prefix"] == "unresolved") != tier {
				continue
			}
			list, _ := attrs["assumes"].([]string)
			for _, id := range p["assumes"].([]string) {
				if !slices.Contains(list, id) {
					list = append(list, id)
				}
			}
			attrs["assumes"] = list
		}
	}
	// The origin assumptions of the linked alternatives (row LF-1's
	// shown assumption), once each, in path order.
	var assumed []string
	for _, p := range paths {
		if text, ok := p["origin_assumption"].(string); ok && p["status"] == "linked" && !slices.Contains(assumed, text) {
			assumed = append(assumed, text)
		}
	}
	if len(assumed) > 0 {
		attrs["origin_assumptions"] = assumed
	}
	attrs["status"] = "linked"
	for _, status := range []string{"dynamic", "unmatched", "test_only", "ambiguous"} {
		found := false
		for _, p := range paths {
			found = found || p["status"] == status
		}
		if found {
			attrs["status"] = status
			break
		}
	}
	if attrs["status"] == "linked" {
		// Row OB-A10: a call none of whose paths is linked because each is
		// sent with `//` or a dot segment as written is unplaced, never
		// linked; with one path it carries that path's reason.
		linked, unplaced := false, 0
		for _, p := range paths {
			linked = linked || p["status"] == "linked"
			if p["status"] == "unplaced" {
				unplaced++
			}
		}
		if !linked && unplaced > 0 {
			attrs["status"] = "unplaced"
			if len(paths) == 1 {
				attrs["unplaced_reason"] = paths[0]["unplaced_reason"]
			}
		}
	}
	ids := make([]string, 0, len(byTarget))
	for id := range byTarget {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []contract.Edge
	for _, id := range ids {
		out = append(out, byTarget[id])
	}
	return out
}

// localAddress starts an address whose content the page holds itself: fetch
// sends no request for it (row NR-1 of docs/extract/clients.md).
var localAddress = regexp.MustCompile(`^(?i:data|blob|about):`)

// noRequest marks, until the call would be stored, one whose every address is
// such.
const noRequest = "no_request"
