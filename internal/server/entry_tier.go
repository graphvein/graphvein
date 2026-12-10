package server

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
)

// This file holds the two tiers of CLI commands and MCP tools in the API
// views (T104 design record D1, D2; rows EF-31..EF-33 of
// docs/contract/claims/entry-points.md). A fact record holds by the
// audited forms alone; an inferred one holds only under the assumptions
// its `assumes` attribute names (entrypoint.Assumptions). The views keep
// inferred records out of fact answers and show every inferred record
// with its assumption texts.

// Tier parameter values. tierAll answers both tiers, each row marked.
const (
	tierFact     = entrypoint.TierFact
	tierInferred = entrypoint.TierInferred
	tierAll      = "all"
)

// unknownAssumptionText is shown for an assumption id this version does
// not list (a record written by a later indexer): its meaning is not
// claimed.
const unknownAssumptionText = "not in the assumption list of this version of Graphvein: no meaning claimed"

// assumptionDoc is one assumption a shown record rests on, with the text
// users see.
type assumptionDoc struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// premiseDoc is the standing premise of every CLI and MCP record (row
// EF-38, entrypoint.Premise): stated once per answer that holds the CLI or
// MCP transport or one of its records, never per record.
func premiseDoc() *assumptionDoc {
	return &assumptionDoc{ID: entrypoint.Premise.ID, Text: entrypoint.Premise.Text}
}

// tierParam reads the tier parameter: fact, inferred or all. def is the
// value when it is absent (fact for the lists, all for one named record).
func tierParam(q url.Values, def string) (string, error) {
	v, present, err := param(q, "tier")
	if err != nil || !present {
		return def, err
	}
	switch v {
	case tierFact, tierInferred, tierAll:
		return v, nil
	}
	return "", badRequest("tier must be fact, inferred or all, not %q", v)
}

// nodeTier is the tier of a CLI command or MCP tool: inferred when its
// `tier` attribute says so, fact when the attribute is absent or "fact".
// Any other stored value is not a fact: it is treated as inferred, so an
// unknown tier never enters a fact answer.
func nodeTier(n contract.Node) string {
	switch v, ok := n.Attributes["tier"]; {
	case !ok || v == nil || v == tierFact:
		return tierFact
	}
	return tierInferred
}

// inTier reports whether a node belongs to the requested tier: every
// record to all; fact records (refined or not) to fact; inferred records
// and the refinements of fact records (row EF-18) to inferred.
func inTier(n contract.Node, tier string) bool {
	if tier == tierInferred && nodeTier(n) == tierFact {
		_, refined := refinementOf(n)
		return refined
	}
	return tier == tierAll || nodeTier(n) == tier
}

// refinementOf returns the refinement of a fact CLI command or MCP tool
// (row EF-18: the inferred details the inferred tier states beyond the
// fact record) and whether it has one. An inferred record has none.
func refinementOf(n contract.Node) (map[string]any, bool) {
	if (n.Kind != entrypoint.KindCommand && n.Kind != entrypoint.KindTool) || nodeTier(n) != tierFact {
		return nil, false
	}
	return entrypoint.Refinement(n)
}

// tierNode is the record a tier's answer presents: a fact answer shows a
// refined fact record without its refinement (row EF-18).
func tierNode(n contract.Node, tier string) contract.Node {
	if tier == tierFact {
		n, _ = entrypoint.FactView(n)
	}
	return n
}

// hasRefinement reports a fact CLI command or MCP tool with a refinement.
func hasRefinement(n contract.Node) bool {
	_, ok := refinementOf(n)
	return ok
}

// edgeAssumes is what an inferred edge at a CLI command or MCP tool rests
// on through the record: an inferred record's assumption ids, a refined
// fact record's refinement's (its inferred handler edge holds under
// them), nil otherwise; with the release read for EA-2's text.
func edgeAssumes(n contract.Node) ([]string, []string) {
	if nodeTier(n) == tierInferred {
		return nodeAssumes(n), releasesRead(n.Attributes)
	}
	if r, ok := refinementOf(n); ok {
		return stringList(r["assumes"]), releasesRead(r)
	}
	return nil, nil
}

// libraryRelease is one library release a record read under EA-2 (row
// EF-15, `releases_read`).
type libraryRelease struct {
	Library string `json:"library"`
	Release string `json:"release"`
}

// releasesOf returns the stored releases_read of a record or refinement
// (nil when it read one release or none).
func releasesOf(attrs map[string]any) []libraryRelease {
	list, _ := attrs["releases_read"].([]any)
	var out []libraryRelease
	for _, x := range list {
		m, _ := x.(map[string]any)
		lib, _ := m["library"].(string)
		rel, _ := m["release"].(string)
		if lib != "" && rel != "" {
			out = append(out, libraryRelease{Library: lib, Release: rel})
		}
	}
	return out
}

// releasesRead returns the releases a record (or refinement) read, as
// "<module>@<release>": every entry of releases_read, else its
// version_read, else none.
func releasesRead(attrs map[string]any) []string {
	if rel := releasesOf(attrs); len(rel) > 0 {
		var out []string
		for _, r := range rel {
			out = append(out, r.Library+"@"+r.Release)
		}
		return out
	}
	if v, ok := attrs["version_read"].(string); ok && v != "" {
		return []string{v}
	}
	return nil
}

// nodeAssumes is the `assumes` id list of an inferred node, nil for a
// fact node.
func nodeAssumes(n contract.Node) []string {
	if nodeTier(n) != tierInferred {
		return nil
	}
	return stringList(n.Attributes["assumes"])
}

// assumptionDocs gives each id its text, in id order without repeats;
// releases are the one record's releases read (none for a list of
// records): EA-2's text names that release, once per library when the
// record read several (releases_read).
func assumptionDocs(ids []string, releases []string) []assumptionDoc {
	seen := map[string]bool{}
	var out []assumptionDoc
	for _, a := range entrypoint.Assumptions {
		for _, id := range ids {
			if id == a.ID && !seen[id] {
				seen[id] = true
				texts, _ := entrypoint.AssumptionTextsRead(a.ID, releases)
				for _, text := range texts {
					out = append(out, assumptionDoc{ID: a.ID, Text: text})
				}
			}
		}
	}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, assumptionDoc{ID: id, Text: unknownAssumptionText})
		}
	}
	return out
}

// tierFields are the tier facts of one CLI or MCP record, as rows and
// the endpoint and flow views show them.
type tierFields struct {
	Tier         string
	Assumes      []string
	VersionRead  *string
	ReleasesRead []libraryRelease
	// Evidence and Adjudicated are an inferred record's evidence band
	// and adjudicated count (row EF-17); nil when not stored.
	Evidence    *string
	Adjudicated *int
}

func entryTierOf(n contract.Node) tierFields {
	f := tierFields{Tier: nodeTier(n), Assumes: nodeAssumes(n)}
	if f.Tier == tierInferred {
		f.VersionRead = stringAttr(n, "version_read")
		f.ReleasesRead = releasesOf(n.Attributes)
		f.Evidence, f.Adjudicated = nodeEvidence(n)
	}
	return f
}

// nodeEvidence reads an inferred record's evidence band and adjudicated
// count (row EF-17); a record written before the bands has neither: its
// band is not known (nil), never stated as one.
func nodeEvidence(n contract.Node) (*string, *int) {
	band := stringAttr(n, "evidence")
	if band == nil {
		return nil, nil
	}
	var count *int
	switch v := n.Attributes["adjudicated"].(type) {
	case float64:
		c := int(v)
		count = &c
	case int:
		c := v
		count = &c
	case int64:
		c := int(v)
		count = &c
	case json.Number:
		if i, err := v.Int64(); err == nil {
			c := int(i)
			count = &c
		}
	}
	return band, count
}

// RecordTier is the head of /endpoint and /flow for a CLI command or
// MCP tool (row EF-33): its tier, and for an inferred one the assumption
// ids with their texts and the release read, before anything else is
// shown. Nil for the call transports, which have no tiers.
type RecordTier struct {
	Tier        string   `json:"tier"`
	Assumes     []string `json:"assumes,omitempty"`
	VersionRead *string  `json:"version_read,omitempty"`
	// ReleasesRead lists every library release an inferred record read
	// under EA-2 when it read more than one (row EF-15).
	ReleasesRead []libraryRelease `json:"releases_read,omitempty"`
	Assumptions  []assumptionDoc  `json:"assumptions,omitempty"`
	// Evidence, Adjudicated and EvidenceLabel are an inferred record's
	// band, count and the words views show (row EF-17).
	Evidence      *string `json:"evidence,omitempty"`
	Adjudicated   *int    `json:"adjudicated,omitempty"`
	EvidenceLabel string  `json:"evidence_label,omitempty"`
	// Refinement is a fact record's inferred details (row EF-18), in an
	// answer that is not fact only: the record stays a fact, its tier
	// "fact"; nil when it has none.
	Refinement *refinementDoc `json:"refinement,omitempty"`
	// Premise is the standing premise the record rests on, fact or
	// inferred (row EF-38): stated once, not one of its assumptions.
	Premise *assumptionDoc `json:"premise"`
}

// refinementDoc is the refinement of a fact CLI command or MCP tool as the
// views show it (row EF-18): the tier ("inferred"), the assumption ids,
// the release read (EA-2), the texts (in an answer about one record),
// the evidence band with its label, the confidence, the attributes the
// inferred tier adds (with its values) and those it removes, and the
// handler and flags of the record as the inferred tier states it.
type refinementDoc struct {
	Tier          string           `json:"tier"`
	Assumes       []string         `json:"assumes"`
	VersionRead   *string          `json:"version_read,omitempty"`
	ReleasesRead  []libraryRelease `json:"releases_read,omitempty"`
	Assumptions   []assumptionDoc  `json:"assumptions,omitempty"`
	Evidence      *string          `json:"evidence,omitempty"`
	Adjudicated   *int             `json:"adjudicated,omitempty"`
	EvidenceLabel string           `json:"evidence_label,omitempty"`
	Confidence    *float64         `json:"confidence,omitempty"`
	Adds          map[string]any   `json:"adds"`
	Removes       []string         `json:"removes,omitempty"`
	Handler       *string          `json:"handler"`
	HandlerID     *string          `json:"handler_id"`
	Flags         []string         `json:"flags"`
}

// newRefinementDoc presents a fact record's refinement; texts adds the
// assumption texts (an answer about one record, whose EA-2 text names its
// release). Nil when the record has none.
func newRefinementDoc(n contract.Node, texts bool) *refinementDoc {
	r, ok := refinementOf(n)
	if !ok {
		return nil
	}
	view, _ := entrypoint.InferredView(n)
	doc := &refinementDoc{Tier: tierInferred, Assumes: stringList(r["assumes"]), Adds: map[string]any{}, Removes: entrypoint.RefinementRemoved(r),
		Handler: stringAttr(view, "handler"), HandlerID: stringAttr(view, "handler_identity")}
	if adds, ok := r[entrypoint.RefinementAdds].(map[string]any); ok {
		doc.Adds = adds
	}
	if v, ok := r["version_read"].(string); ok && v != "" {
		doc.VersionRead = &v
	}
	doc.ReleasesRead = releasesOf(r)
	if texts {
		doc.Assumptions = assumptionDocs(doc.Assumes, releasesRead(r))
	}
	doc.Evidence, doc.Adjudicated = nodeEvidence(contract.Node{Attributes: r})
	if doc.Evidence != nil {
		count := 0
		if doc.Adjudicated != nil {
			count = *doc.Adjudicated
		}
		doc.EvidenceLabel = entrypoint.EvidenceLabel(*doc.Evidence, count)
	}
	if c, ok := numberOf(r["confidence"]); ok {
		doc.Confidence = &c
	}
	if n.Kind == entrypoint.KindCommand {
		doc.Flags = cliFlags(view)
	} else {
		doc.Flags = mcpFlags(view)
	}
	return doc
}

// numberOf reads a stored number (float64 from JSON, or a Go number).
func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

// recordTier checks the endpoint against the requested tier and returns
// the head to show, nil for a transport without tiers. A record outside
// the requested tier is not found in it (an inferred record is never
// part of a fact answer; a fact record without a refinement is not part
// of an inferred one). A refined fact record shows its refinement unless
// the answer is fact only (row EF-18).
func recordTier(t transport, n contract.Node, tier string) (*RecordTier, error) {
	if !t.NoCalls {
		return nil, nil
	}
	f := entryTierOf(n)
	if !inTier(n, tier) {
		return nil, &apiError{http.StatusNotFound, "not_found", "the " + f.Tier + " record " + n.Identity + " is not part of a " + tier + " answer (tier=" + f.Tier + " or tier=all shows it)"}
	}
	out := &RecordTier{Tier: f.Tier, Assumes: f.Assumes, VersionRead: f.VersionRead, ReleasesRead: f.ReleasesRead,
		Assumptions: assumptionDocs(f.Assumes, releasesRead(n.Attributes)), Evidence: f.Evidence, Adjudicated: f.Adjudicated, Premise: premiseDoc()}
	if tier != tierFact {
		out.Refinement = newRefinementDoc(n, true)
	}
	if f.Evidence != nil {
		count := 0
		if f.Adjudicated != nil {
			count = *f.Adjudicated
		}
		out.EvidenceLabel = entrypoint.EvidenceLabel(*f.Evidence, count)
	}
	return out, nil
}

// derefString is the string a pointer holds, "" for nil.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
