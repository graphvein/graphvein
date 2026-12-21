package clients

import (
	"encoding/json"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/routes"
)

// LinkAssumption is one assumption a stored calls_route link rests on, as
// the views show it beside the link (T033): an origin nothing
// proves to be the target's server (row LF-1, ID "origin"), a row
// assumption of the unknown-prefix tier (UP-V1, UP-V2; ID the row id), or
// a path assumption of the route path entry the link matched (GR-V5,
// RO-V1, RO-V2).
type LinkAssumption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// LinkAssumptionOrigin is the ID of an origin assumption (row LF-1).
const LinkAssumptionOrigin = "origin"

// LinkAssumptions reads, from a client call's stored attributes, the
// assumptions its link to route rests on: those of each path entry that
// links route (its origin_assumption and the UP-V and path assumption ids
// among its assumes), origin assumptions first, each once. When no entry
// names route (or route is empty), it is every assumption the call stores
// (origin_assumptions, then the UP-V and path assumption ids of assumes),
// as the caller reasons show them: an assumption is never dropped because
// it cannot be placed. Other ids (NX-V1, NX-V3) are not link assumptions
// here. A call through a user-declared wrapper (ADR 0097) always ends with
// user_declared_wrapper, its text naming the declaration, and a call in a
// versioned documentation copy (T096 D, row VD-L1) with versioned_docs,
// its text naming the copy.
func LinkAssumptions(attrs map[string]any, route string) []LinkAssumption {
	var origins, prefixes []LinkAssumption
	seen := map[LinkAssumption]bool{}
	add := func(list *[]LinkAssumption, a LinkAssumption) {
		if a.Text != "" && !seen[a] {
			seen[a] = true
			*list = append(*list, a)
		}
	}
	if route != "" {
		for _, p := range objectList(attrs["paths"]) {
			if p["status"] != "linked" || !containsString(stringValues(p["candidates"]), route) {
				continue
			}
			if text, ok := p["origin_assumption"].(string); ok {
				add(&origins, LinkAssumption{LinkAssumptionOrigin, text})
			}
			for _, id := range stringValues(p["assumes"]) {
				add(&prefixes, LinkAssumption{id, AssumptionText(id)})
			}
		}
	}
	if len(origins) == 0 && len(prefixes) == 0 {
		for _, text := range stringValues(attrs["origin_assumptions"]) {
			add(&origins, LinkAssumption{LinkAssumptionOrigin, text})
		}
		for _, id := range stringValues(attrs["assumes"]) {
			add(&prefixes, LinkAssumption{id, AssumptionText(id)})
		}
	}
	out := append(origins, prefixes...)
	// Row UD-L1: a call that exists only because graphvein.yaml declares
	// its callee a wrapper rests on that declaration, whatever it links.
	if text := DeclaredWrapperText(attrs); text != "" {
		out = append(out, LinkAssumption{AssumeUserDeclaredWrapper, text})
	}
	// Row HR-22: a call whose base graphvein.yaml declares rests on that
	// declaration, whatever it links.
	if text := DeclaredEnvBaseText(attrs); text != "" {
		out = append(out, LinkAssumption{AssumeUserDeclaredEnvBase, text})
	}
	// Rows SI-D, SI-D2 and clients.request_helpers (ADR 0108): a
	// server-side call a declaration of graphvein.yaml made rests on it,
	// whatever it links; the text names the declaration.
	for _, a := range declaredOutbound(attrs) {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	// Rows NE-1 to NE-3: a path holding a Next.js public value rests on
	// the build that inlined it.
	for _, a := range NextPublicEnvTexts(attrs) {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	// Row VD-L1: a call in a versioned documentation copy is matched
	// against today's routes; its copy documents an older server.
	if text := VersionedDocsText(attrs); text != "" {
		out = append(out, LinkAssumption{AssumeVersionedDocs, text})
	}
	return out
}

// AssumptionText is the shown text of a link assumption id: an
// unknown-prefix one (UnknownPrefixAssumptions) or a path assumption of
// the matched route path entry (routes.PathAssumptionText); "" for any
// other id.
func AssumptionText(id string) string {
	if id == AssumeUserDeclaredWrapper || id == AssumeVersionedDocs || id == AssumeUserDeclaredEnvBase ||
		id == outbound.AssumeDeclaredExternal || id == outbound.AssumeDeclaredExample || id == outbound.AssumeDeclaredHelper || id == outbound.AssumeDeclaredService {
		// Their texts name the declaration or the copy:
		// DeclaredWrapperText, VersionedDocsText.
		return ""
	}
	if text, ok := UnknownPrefixAssumptions[id]; ok {
		return text
	}
	return routes.PathAssumptionText[id]
}

// PathAssumption reports a path assumption id of a route path entry
// (GR-V5, RO-V1, RO-V2) that a link carries in its assumes.
func PathAssumption(id string) bool {
	_, ok := routes.PathAssumptionText[id]
	return ok
}

// CapPendingPathConfidence lowers a link's confidence to the "not yet
// checked on real code" band when ids name a path assumption whose text
// the developer has not approved (routes.PathAssumptionPending: GR-V7).
func CapPendingPathConfidence(confidence float64, ids []string) float64 {
	return routes.CapPendingPathConfidence(confidence, ids)
}

// objectList reads a stored list of objects, typed or decoded from JSON.
func objectList(v any) []map[string]any {
	switch list := v.(type) {
	case []map[string]any:
		return list
	case []any:
		out := make([]map[string]any, 0, len(list))
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case nil:
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []map[string]any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// stringValues reads a stored list of strings, typed or decoded from JSON.
func stringValues(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// declaredOutbound is the declarations a server-side call rests on (rows
// SI-D, SI-D2, clients.request_helpers): from the call's attributes and
// its path entries, each once, with the text naming the declaration.
func declaredOutbound(attrs map[string]any) []LinkAssumption {
	var out []LinkAssumption
	add := func(m map[string]any) {
		if key, _ := m["declared_base"].(string); key != "" {
			if value, _ := m["declared_service"].(string); value != "" {
				// Row SI-D3: declared one of the project's services.
				out = append(out, LinkAssumption{outbound.AssumeDeclaredService, outbound.DeclaredServiceText(key, value)})
				return
			}
			id := outbound.AssumeDeclaredExternal
			if si, _ := m["service_identity"].(map[string]any); si != nil && si["row"] == outbound.RowDeclaredExample {
				id = outbound.AssumeDeclaredExample
			} else if si == nil && m["status"] != outbound.CallStatusExternal {
				id = ""
			}
			if text := outbound.DeclaredText(id, key); text != "" {
				out = append(out, LinkAssumption{id, text})
			}
		}
		if helper, _ := m["declared_request_helper"].(string); helper != "" {
			out = append(out, LinkAssumption{outbound.AssumeDeclaredHelper, outbound.DeclaredText(outbound.AssumeDeclaredHelper, helper)})
		}
	}
	add(attrs)
	for _, p := range objectList(attrs["paths"]) {
		add(p)
	}
	return out
}
