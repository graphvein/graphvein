package entry

import (
	"reflect"
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
)

// This file splits the records of a pass into fact records and the
// inferred details that refine them (developer decision 2026-12-08, row
// EF-18 of docs/contract/claims/entry-points.md). A command or tool whose
// claim needs an assumption in some part was one inferred record, so its
// proven parts (its name, path, program, aliases, flags, ...) left every
// fact answer. Now a record the fact tier claims stays a fact record with
// exactly the fact tier's parts, and what the inferred tier states beyond
// them is the record's refinement: the stored attribute RefinementKey,
// holding only the added parts with the assumptions, band and confidence
// they rest on. A record the fact tier does not claim at all stays an
// inferred record, as before.

// RefinementKey is the attribute of a fact record that holds its inferred
// details (row EF-18). Its value is an object: `tier` ("inferred"),
// `assumes`, `version_read` (EA-2 only), `confidence`, `evidence`,
// `adjudicated`, `adds` (the record's attributes as the inferred tier
// states them where the fact record differs: a value the fact record
// states otherwise, or one it leaves out because it is unknown) and,
// only when nonempty, `removes` (the attributes of the fact record the
// inferred tier leaves out, such as an `_unknown` marker it resolves). A
// part is never in both records.
const RefinementKey = "refinement"

// RefinementAdds and RefinementRemoves are the keys of the added parts
// and of the withdrawn attributes inside a refinement.
const (
	RefinementAdds    = "adds"
	RefinementRemoves = "removes"
)

// refinementMeta are the attributes of an inferred record that describe
// its tier rather than state a part of the command or tool.
var refinementMeta = map[string]bool{"tier": true, "assumes": true, "version_read": true, "releases_read": true, "evidence": true, "adjudicated": true}

// refine merges the output of a pass's shipped run (shipped, the tables
// as they are) with its fact run (fact, no set admitted: Builder.factTier)
// into the split records: every fact record of the fact run, each
// refined by the shipped run's inferred record of the same identity where
// that one states more; the shipped run's inferred records the fact run
// does not claim, unchanged; the shipped run's edges in its order, each
// replaced by the fact run's edge of the same kind and ends where the
// fact run holds one (so a refinement never turns a fact edge into an
// inferred one), the others (the inferred handler edges and the edges of
// inferred records) with their provenance and confidence, attached to the
// same identities as before; then the fact run's edges the shipped run
// does not hold; the shipped run's diagnostics, then the fact run's it
// does not hold.
func refine(shipped, fact *Builder) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	sNodes, sEdges, sDiags := shipped.Output()
	fNodes, fEdges, fDiags := fact.Output()
	factByID := make(map[string]contract.Node, len(fNodes))
	for _, n := range fNodes {
		factByID[n.Identity] = n
	}
	nodes := make([]contract.Node, 0, len(sNodes))
	placed := map[string]bool{}
	for _, n := range sNodes {
		f, ok := factByID[n.Identity]
		switch {
		case !ok:
			// Only the inferred tier claims it: an inferred record.
			nodes = append(nodes, n)
		case n.Attributes["tier"] != TierInferred:
			nodes = append(nodes, f)
		default:
			tag("EF-18")
			nodes = append(nodes, refined(f, n, shipped.inferred[n.Identity]))
		}
		placed[n.Identity] = true
	}
	for _, n := range fNodes {
		if !placed[n.Identity] {
			nodes = append(nodes, n)
		}
	}
	type edgeKey struct{ kind, source, target string }
	factEdges := map[edgeKey][]contract.Edge{}
	for _, e := range fEdges {
		k := edgeKey{e.Kind, e.Source, e.Target}
		factEdges[k] = append(factEdges[k], e)
	}
	edges := make([]contract.Edge, 0, len(sEdges))
	for _, e := range sEdges {
		k := edgeKey{e.Kind, e.Source, e.Target}
		if queue := factEdges[k]; len(queue) > 0 {
			edges = append(edges, queue[0])
			factEdges[k] = queue[1:]
			continue
		}
		edges = append(edges, e)
	}
	for _, e := range fEdges {
		k := edgeKey{e.Kind, e.Source, e.Target}
		if queue := factEdges[k]; len(queue) > 0 {
			edges = append(edges, queue[0])
			factEdges[k] = queue[1:]
		}
	}
	diags := append([]contract.Diagnostic(nil), sDiags...)
	seen := map[contract.Diagnostic]bool{}
	for _, d := range sDiags {
		seen[d] = true
	}
	for _, d := range fDiags {
		if !seen[d] {
			seen[d] = true
			diags = append(diags, d)
		}
	}
	return nodes, edges, diags
}

// refined returns the fact record f with the refinement the inferred
// record of the same registration states beyond it (RefinementKey), or f
// unchanged when the inferred record adds nothing.
func refined(f, inferred contract.Node, confidence float64) contract.Node {
	adds := map[string]any{}
	for k, v := range inferred.Attributes {
		if refinementMeta[k] {
			continue
		}
		if fv, ok := f.Attributes[k]; !ok || !reflect.DeepEqual(fv, v) {
			adds[k] = v
		}
	}
	var removes []string
	for k := range f.Attributes {
		if _, ok := inferred.Attributes[k]; !ok && !refinementMeta[k] {
			removes = append(removes, k)
		}
	}
	if len(adds) == 0 && len(removes) == 0 {
		return f
	}
	r := map[string]any{"tier": TierInferred, "confidence": confidence, RefinementAdds: adds}
	if len(removes) > 0 {
		slices.Sort(removes)
		r[RefinementRemoves] = list(removes)
	}
	for _, k := range []string{"assumes", "version_read", "releases_read", "evidence", "adjudicated"} {
		if v, ok := inferred.Attributes[k]; ok {
			r[k] = v
		}
	}
	attrs := make(map[string]any, len(f.Attributes)+1)
	for k, v := range f.Attributes {
		attrs[k] = v
	}
	attrs[RefinementKey] = r
	f.Attributes = attrs
	return f
}

// hasInferred reports whether the builder made an inferred record.
func (b *Builder) hasInferred() bool { return len(b.inferred) > 0 }

// Refinement returns the refinement of a fact record (RefinementKey) and
// whether it has one.
func Refinement(n contract.Node) (map[string]any, bool) {
	r, ok := n.Attributes[RefinementKey].(map[string]any)
	return r, ok && r != nil
}

// InferredView returns a refined fact record as the inferred tier states
// it, and true: its attributes with the refinement's added parts (an
// added null removes the attribute) and the refinement's tier attributes
// (`tier`, `assumes`, `version_read`, `evidence`, `adjudicated`), without
// the refinement itself; the same record as one inferred record held it
// before the split. A record without a refinement is returned unchanged,
// with false.
func InferredView(n contract.Node) (contract.Node, bool) {
	r, ok := Refinement(n)
	if !ok {
		return n, false
	}
	attrs := make(map[string]any, len(n.Attributes)+4)
	for k, v := range n.Attributes {
		if k != RefinementKey {
			attrs[k] = v
		}
	}
	if adds, ok := r[RefinementAdds].(map[string]any); ok {
		for k, v := range adds {
			attrs[k] = v
		}
	}
	for _, k := range RefinementRemoved(r) {
		delete(attrs, k)
	}
	for k := range refinementMeta {
		if v, ok := r[k]; ok {
			attrs[k] = v
		}
	}
	n.Attributes = attrs
	return n, true
}

// FactView returns a record without its refinement (the fact record
// alone) and whether it had one.
func FactView(n contract.Node) (contract.Node, bool) {
	if _, ok := n.Attributes[RefinementKey]; !ok {
		return n, false
	}
	attrs := make(map[string]any, len(n.Attributes))
	for k, v := range n.Attributes {
		if k != RefinementKey {
			attrs[k] = v
		}
	}
	n.Attributes = attrs
	return n, true
}

// RefinementRemoved lists the attributes a refinement withdraws from its
// fact record (`removes`), in stored order.
func RefinementRemoved(r map[string]any) []string {
	var out []string
	switch v := r[RefinementRemoves].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}
