package clients

import (
	"encoding/json"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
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
	// Places are all the places (file:line) the assumption rests on. From
	// LinkAssumptions only when the text names only the first of them
	// (entry.PlacesText); from PlacedLinkAssumptions always.
	Places []string `json:"places,omitempty"`
	// Short is the text for a list that shows Places beside it; empty when
	// the text is short enough itself.
	Short string `json:"short,omitempty"`
}

// documentBaseShort is the short text of BU-V1.
const documentBaseShort = "the server serves the API under the path in the page's <base href>"

func assumptionOf(attrs map[string]any, id string) LinkAssumption {
	a := LinkAssumption{ID: id, Text: assumptionTextOf(attrs, id)}
	if id == AssumeDocumentBase {
		a.Short = documentBaseShort
	}
	return a
}

// shown is what makes two assumptions the same one.
func (a LinkAssumption) shown() [2]string { return [2]string{a.ID, a.Text} }

// LinkAssumptionOrigin is the ID of an origin assumption (row LF-1).
const LinkAssumptionOrigin = "origin"

// LinkAssumptions reads, from a client call's stored attributes, the
// assumptions its link to route rests on: those of each path entry that
// links route (its origin_assumption and the UP-V and path assumption ids
// among its assumes), origin assumptions first, each once. When no entry
// names route (or route is empty), it is every assumption the call stores
// (origin_assumptions, then the UP-V and path assumption ids of assumes),
// as the caller reasons show them: an assumption is never dropped because
// it cannot be placed. A server-side call a service identity row placed adds
// that row's SI-V assumptions with their filled texts. Other ids (NX-V1,
// NX-V3) are not link assumptions here. A call through a user-declared wrapper (ADR 0097) always ends with
// user_declared_wrapper, its text naming the declaration, and a call in a
// versioned documentation copy (T096 D, row VD-L1) with versioned_docs,
// its text naming the copy.
func LinkAssumptions(attrs map[string]any, route string) []LinkAssumption {
	var origins, prefixes []LinkAssumption
	seen := map[[2]string]bool{}
	add := func(list *[]LinkAssumption, a LinkAssumption) {
		if a.Text != "" && !seen[a.shown()] {
			seen[a.shown()] = true
			*list = append(*list, a)
		}
	}
	if route != "" {
		for _, p := range objectList(attrs["paths"]) {
			if p["status"] != "linked" || !containsString(stringValues(p["candidates"]), route) {
				continue
			}
			if text, ok := p["origin_assumption"].(string); ok {
				add(&origins, LinkAssumption{ID: LinkAssumptionOrigin, Text: text})
			}
			for _, id := range stringValues(p["assumes"]) {
				add(&prefixes, assumptionOf(attrs, id))
			}
		}
	}
	if len(origins) == 0 && len(prefixes) == 0 {
		for _, text := range stringValues(attrs["origin_assumptions"]) {
			add(&origins, LinkAssumption{ID: LinkAssumptionOrigin, Text: text})
		}
		for _, id := range stringValues(attrs["assumes"]) {
			add(&prefixes, assumptionOf(attrs, id))
		}
	}
	out := append(origins, prefixes...)
	// Links placed by a service identity row (SI-V*, the service contract):
	// the filled texts of the answer the linked entry rests on.
	for _, a := range identityAssumptions(attrs, route) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Row UD-L1: a call that exists only because graphvein.yaml declares
	// its callee a wrapper rests on that declaration, whatever it links.
	if text := DeclaredWrapperText(attrs); text != "" {
		out = append(out, LinkAssumption{ID: AssumeUserDeclaredWrapper, Text: text})
	}
	// Row HR-22: a call whose base graphvein.yaml declares rests on that
	// declaration, whatever it links.
	if text := DeclaredEnvBaseText(attrs); text != "" {
		out = append(out, LinkAssumption{ID: AssumeUserDeclaredEnvBase, Text: text})
	}
	// Rows SI-D, SI-D2 and clients.request_helpers (ADR 0108): a
	// server-side call a declaration of graphvein.yaml made rests on it,
	// whatever it links; the text names the declaration.
	for _, a := range declaredOutbound(attrs) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Rows NE-1 to NE-3: a path holding a Next.js public value rests on
	// the build that inlined it.
	for _, a := range NextPublicEnvTexts(attrs) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Row AX-B1: the axios objects are followed through the build output
	// of a workspace package.
	for _, a := range WorkspaceBuildTexts(attrs) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Row AX-U1: the axios or wrapper object reaches code not followed.
	for _, a := range UnreadRewriteTexts(attrs) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Row IW-5: a build with another value sends no request.
	for _, a := range BuildGuardTexts(attrs) {
		if !seen[a.shown()] {
			seen[a.shown()] = true
			out = append(out, a)
		}
	}
	// Row VD-L1: a call in a versioned documentation copy is matched
	// against today's routes; its copy documents an older server.
	if text := VersionedDocsText(attrs); text != "" {
		out = append(out, LinkAssumption{ID: AssumeVersionedDocs, Text: text})
	}
	return out
}

// ServiceAssumption reports an assumption id of the service identity rows
// (SI-V1, ..., docs/contract/claims/outbound-http.md).
func ServiceAssumption(id string) bool { return strings.HasPrefix(id, "SI-V") }

// identityAssumptions are the SI-V assumptions a server-side call's link to
// route rests on, with their filled texts: those of the service_identity
// of each entry that links route, else of the call's own.
func identityAssumptions(attrs map[string]any, route string) []LinkAssumption {
	var out []LinkAssumption
	add := func(m map[string]any) bool {
		si, _ := m["service_identity"].(map[string]any)
		texts := stringValues(si["assumption_texts"])
		for i, id := range stringValues(si["assumes"]) {
			if ServiceAssumption(id) && i < len(texts) {
				out = append(out, LinkAssumption{ID: id, Text: texts[i]})
			}
		}
		return si != nil
	}
	found := false
	for _, p := range objectList(attrs["paths"]) {
		if route != "" && p["status"] == "linked" && containsString(stringValues(p["candidates"]), route) {
			found = add(p) || found
		}
	}
	if !found {
		add(attrs)
	}
	return out
}

// assumptionTextOf is AssumptionText for one call: BU-V1's text names the
// modules the call's document base comes from (DocumentBaseText).
func assumptionTextOf(attrs map[string]any, id string) string {
	if text := storedText(attrs[AssumptionTextsAttribute], id); text != "" {
		return text
	}
	if id == AssumeDocumentBase {
		if text := DocumentBaseText(attrs); text != "" {
			return text
		}
	}
	if id == AssumePageBase {
		return PageBaseText(attrs)
	}
	if id == AssumePageRoot {
		return PageRootText(attrs)
	}
	if id == AssumeOpenBase {
		return OpenBaseText(attrs)
	}
	if id == AssumeOwnServer {
		return OwnServerText(attrs)
	}
	if id == AssumeNextBase {
		return NextBaseText(attrs)
	}
	if id == AssumeOpenServer {
		return OpenServerText(attrs)
	}
	if id == AssumeSamePrefix {
		if text := SamePrefixText(attrs); text != "" {
			return text
		}
	}
	if id == AssumeSameSetting {
		if text := SameSettingText(attrs); text != "" {
			return text
		}
	}
	return AssumptionText(id)
}

// AssumptionTextsAttribute is the attribute of a client call, and of a
// route's path entry, holding the texts of the path assumptions that name
// something of the route's path (SM-V1's file, SM-V7's profile), by id.
const AssumptionTextsAttribute = "assumption_texts"

// FillAssumptionTexts copies to each client call the texts its linked
// routes' paths give the assumptions the link rests on, whichever pass made
// the link. nodes are the snapshot's nodes, changed in place.
func FillAssumptionTexts(nodes []contract.Node, edges []contract.Edge) {
	texts := map[string][]map[string]any{}
	calls := map[string]contract.Node{}
	for _, n := range nodes {
		switch n.Kind {
		case "route":
			for _, p := range storedEntries(n.Attributes["paths"]) {
				if m, ok := p[AssumptionTextsAttribute].(map[string]any); ok && len(m) > 0 {
					texts[n.Identity] = append(texts[n.Identity], m)
				}
			}
		case "client_call":
			calls[n.Identity] = n
		}
	}
	if len(texts) == 0 {
		return
	}
	for _, e := range edges {
		call, ok := calls[e.Source]
		if !ok || e.Kind != "calls_route" {
			continue
		}
		for _, m := range texts[e.Target] {
			for _, id := range stringValues(call.Attributes["assumes"]) {
				text, _ := m[id].(string)
				if text == "" {
					continue
				}
				filled, _ := call.Attributes[AssumptionTextsAttribute].(map[string]any)
				if filled == nil {
					filled = map[string]any{}
					call.Attributes[AssumptionTextsAttribute] = filled
				}
				if old, _ := filled[id].(string); old == "" {
					filled[id] = text
				} else if !strings.Contains(old, text) {
					filled[id] = old + "; " + text
				}
			}
		}
	}
}

// storedEntries reads a route's path entries, typed or decoded, as JSON
// objects; nil when no entry carries a text (every framework but Spring).
func storedEntries(v any) []map[string]any {
	data, err := json.Marshal(v)
	if err != nil || !strings.Contains(string(data), `"`+AssumptionTextsAttribute+`"`) {
		return nil
	}
	var out []map[string]any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// storedText reads a stored map of texts, typed or decoded from JSON.
func storedText(v any, id string) string {
	switch m := v.(type) {
	case map[string]string:
		return m[id]
	case map[string]any:
		text, _ := m[id].(string)
		return text
	}
	return ""
}

// AssumptionText is the shown text of a link assumption id: an
// unknown-prefix one (UnknownPrefixAssumptions) or a path assumption of
// the matched route path entry (routes.PathAssumptionText); "" for any
// other id.
func AssumptionText(id string) string {
	if id == AssumePageBase || id == AssumePageRoot || id == AssumeOpenBase || id == AssumeOwnServer || id == AssumeNextBase || id == AssumeOpenServer || id == AssumeUserDeclaredWrapper || id == AssumeVersionedDocs || id == AssumeUserDeclaredEnvBase ||
		id == outbound.AssumeDeclaredExternal || id == outbound.AssumeDeclaredExample || id == outbound.AssumeDeclaredHelper || id == outbound.AssumeDeclaredService {
		// Their texts name the declaration or the copy:
		// DeclaredWrapperText, VersionedDocsText.
		return ""
	}
	if text, ok := UnknownPrefixAssumptions[id]; ok {
		return text
	}
	if id == AssumeDocumentBase {
		return DocumentBaseAssumption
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

// DeclaredServiceTexts are what services.folders says about the service a
// server-side call goes to (rows SI-D5 and SI-D3): its address, or the
// folder of its code, with the stored text. m is a call's attributes or one
// of its path entries.
func DeclaredServiceTexts(m map[string]any) []LinkAssumption {
	si, _ := m["service_identity"].(map[string]any)
	ids, texts := stringValues(si["assumes"]), stringValues(si["assumption_texts"])
	var out []LinkAssumption
	for i, id := range ids {
		if (id == outbound.AssumeDeclaredAddress || id == outbound.AssumeDeclaredFolder) && i < len(texts) {
			out = append(out, LinkAssumption{ID: id, Text: texts[i]})
		}
	}
	return out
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
				out = append(out, LinkAssumption{ID: outbound.AssumeDeclaredService, Text: outbound.DeclaredServiceText(key, value)})
				return
			}
			id := outbound.AssumeDeclaredExternal
			if si, _ := m["service_identity"].(map[string]any); si != nil && si["row"] == outbound.RowDeclaredExample {
				id = outbound.AssumeDeclaredExample
			} else if si == nil && m["status"] != outbound.CallStatusExternal {
				id = ""
			}
			if text := outbound.DeclaredText(id, key); text != "" {
				out = append(out, LinkAssumption{ID: id, Text: text})
			}
		}
		if helper, _ := m["declared_request_helper"].(string); helper != "" {
			out = append(out, LinkAssumption{ID: outbound.AssumeDeclaredHelper, Text: outbound.DeclaredText(outbound.AssumeDeclaredHelper, helper)})
		}
		out = append(out, DeclaredServiceTexts(m)...)
	}
	add(attrs)
	for _, p := range objectList(attrs["paths"]) {
		add(p)
	}
	return out
}

// PlacedLinkAssumptions is LinkAssumptions with all the places of each, for
// a view that shows the short text and opens the places beside it.
func PlacedLinkAssumptions(attrs map[string]any, route string) []LinkAssumption {
	list := LinkAssumptions(attrs, route)
	for i := range list {
		list[i].Places = AssumptionPlaces(attrs, list[i])
	}
	return list
}

// AssumptionPlaces are all the places (file:line) an assumption of a call
// rests on, also when its text names every one of them.
func AssumptionPlaces(attrs map[string]any, a LinkAssumption) []string {
	switch a.ID {
	case AssumeUnreadRewrite:
		for _, p := range objectList(attrs["unread_rewrites"]) {
			for _, t := range UnreadRewriteTexts(map[string]any{"unread_rewrites": []any{p}}) {
				if t.Text == a.Text {
					return stringValues(p["places"])
				}
			}
		}
	case AssumeDocumentBase:
		return stringValues(attrs["document_base"])
	}
	return a.Places
}
