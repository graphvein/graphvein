package schema

import (
	"maps"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file marks what rests on the assumptions of the inferred tier (AL-A1,
// AL-A2 and AL-A3): the records, the single facts of a record that is
// otherwise proven, and the edges ("Tiers" in docs/extract/schema-alembic.md).

// alembicAdjudicated counts the claims checked against real code that rest
// on each assumption set, all of them correct, and that the front end still
// makes: 2 of polar on AL-A1, 93 of polar on AL-A3, 2 on both. A set that is not listed
// has none.
var alembicAdjudicated = map[string]int{"AL-A1": 2, "AL-A3": 93, "AL-A1 AL-A3": 2}

// alembicBand is the confidence and evidence band of a record resting on
// the assumption set, by the entry points' rule (ADR 0103): 30 or more
// checked claims "checked", 5 to 29 "limited", fewer "unchecked" (0.3).
func alembicBand(ids []string) (confidence float64, evidence string, adjudicated int) {
	n := alembicAdjudicated[strings.Join(ids, " ")]
	c, band, _ := entry.InferredFamily{Adjudicated: n}.Band()
	return c, band, n
}

// inferenceIDs are the assumptions the operation being applied rests on.
func (r *alembicRun) inferenceIDs() []string {
	return append(slices.Clone(r.inferred), r.restAssumes...)
}

// markPart marks one fact of a record that is otherwise proven as resting
// on the assumptions: the record keeps its tier, the fact names them.
func (r *alembicRun) markPart(rec any, fact string, ids ...string) {
	if len(ids) == 0 {
		return
	}
	if r.inferredParts[rec] == nil {
		r.inferredParts[rec] = map[string]map[string]bool{}
	}
	if r.inferredParts[rec][fact] == nil {
		r.inferredParts[rec][fact] = map[string]bool{}
	}
	for _, id := range ids {
		r.inferredParts[rec][fact][id] = true
	}
}

// alembicFactsNow is what the state claims, to find what an operation under
// an assumption changed.
type alembicFactsNow struct {
	table                    *table
	columns                  []*column
	each                     map[*column]map[string]string
	primary, unique, indexes string
}

func (r *alembicRun) factsNow() []alembicFactsNow {
	var out []alembicFactsNow
	key := func(k *key) string {
		if k == nil {
			return ""
		}
		return nameOr(k.name) + ":" + alembicKeyColumns(k.cols) + ";"
	}
	for _, t := range r.tables {
		f := alembicFactsNow{table: t, columns: slices.Clone(t.columns), each: map[*column]map[string]string{}, primary: key(t.primaryKey)}
		for _, k := range t.uniques {
			f.unique += key(k)
		}
		if t.keysUnknown {
			f.unique += "?"
		}
		for _, ix := range t.indexes {
			f.indexes += nameOr(ix.name) + ":" + alembicKeyColumns(ix.columns) + ";"
			if ix.mayBeGone {
				f.indexes += "?"
			}
		}
		for _, c := range t.columns {
			i, refs, is := r.info(c), "", func(b bool) string { return map[bool]string{true: "1"}[b] }
			for _, fk := range t.foreignKeys {
				if slices.Contains(fk.local, c) {
					refs += nameOr(fk.name) + ":" + fk.written.table.String() + "(" + strings.Join(fk.written.columns, ",") + ");"
				}
			}
			f.each[c] = map[string]string{"name": c.name, "nullable": is(c.nullable) + "/" + is(i.nullUnknown), "type_written": nameOr(i.typeText), "references": refs + is(i.refsUnknown), "primary_key": is(inPrimaryKey(t, c)), "unique": is(uniqueAlone(t, c))}
		}
		out = append(out, f)
	}
	return out
}

// markChanges marks what an operation that rests on assumptions changed:
// a renamed column whole, any other changed fact of a table or column by
// itself. What the operation created is marked where it is made.
func (r *alembicRun) markChanges(before []alembicFactsNow, ids []string) {
	after := map[*table]alembicFactsNow{}
	for _, f := range r.factsNow() {
		after[f.table] = f
	}
	for _, was := range before {
		now, held := after[was.table]
		if !held {
			continue
		}
		t := was.table
		if !slices.Equal(was.columns, now.columns) {
			r.markPart(t, "columns", ids...)
		}
		for fact, changed := range map[string]bool{"primary_key": was.primary != now.primary, "unique_keys": was.unique != now.unique, "indexes": was.indexes != now.indexes} {
			if changed {
				r.markPart(t, fact, ids...)
			}
		}
		for c, facts := range was.each {
			if now.each[c] == nil {
				continue
			}
			for fact, v := range facts {
				switch {
				case now.each[c][fact] == v:
				case fact == "name":
					r.markWith(c, ids...)
				default:
					r.markPart(c, fact, ids...)
				}
			}
		}
	}
}

// markNotTaken marks what the branch a guard did not take would have
// changed: it stands only because the guard answered as the assumption
// says. An operation that would fail on the state (a create of a held table
// or column) leaves nothing resting on it.
func (r *alembicRun) markNotTaken(list []facts.PythonAlembicStmt, batch string, ids ...string) {
	if len(list) == 0 {
		return
	}
	sc := r.scopeOf(list, batch)
	for _, t := range r.tables {
		if t.q.schema != nil {
			continue
		}
		name := t.q.name
		level := max(sc.tables[name], sc.allLevel)
		if sc.all || sc.path {
			r.markWith(t, ids...)
			continue
		}
		if level == 0 {
			continue
		}
		lost := alembicInval{}
		lost.merge(sc.inval[name])
		lost.merge(sc.allInval)
		if lost.gone || lost.allCols {
			r.markWith(t, ids...)
			continue
		}
		adds := false
		for c := range sc.touches.cols[name] {
			adds = adds || t.column(c) == nil
		}
		if len(lost.cols) > 0 || adds {
			r.markPart(t, "columns", ids...)
		}
		if level >= scopeKeys && !(sc.touches.whole[name] && len(sc.touches.cols[name]) == 0) {
			for _, fact := range []string{"primary_key", "unique_keys", "indexes"} {
				r.markPart(t, fact, ids...)
			}
		}
		for _, c := range t.columns {
			if lost.cols[c.name] {
				r.markWith(c, ids...)
			}
			if lost.allAttrs || lost.attrs[c.name] {
				r.markPart(c, "nullable", ids...)
				r.markPart(c, "type_written", ids...)
			}
			if lost.keys {
				r.markPart(c, "references", ids...)
			}
		}
		for _, ix := range t.indexes {
			if lost.allIndexes || ix.name != nil && lost.indexes[*ix.name] {
				r.markWith(ix, ids...)
			}
		}
	}
}

// assumesOf is the sorted union of the assumptions records rest on.
func (r *alembicRun) assumesOf(recs ...any) []string {
	ids := map[string]bool{}
	for _, rec := range recs {
		maps.Copy(ids, r.inferredRecords[rec])
	}
	return slices.Sorted(maps.Keys(ids))
}

// tierAttributes writes the inferred tier of a record on its attributes:
// the assumptions and the evidence band of a record that rests on them
// whole (recs and what it stands in), and the facts that do by themselves.
func (r *alembicRun) tierAttributes(attrs map[string]any, rec any, in ...any) {
	whole := r.assumesOf(append(in, rec)...)
	if len(whole) > 0 {
		_, band, n := alembicBand(whole)
		attrs["tier"], attrs["assumes"], attrs["evidence"], attrs["adjudicated"] = "inferred", whole, band, n
	}
	parts := map[string]any{}
	for fact, ids := range r.inferredParts[rec] {
		all := maps.Clone(ids)
		for _, id := range whole {
			all[id] = true
		}
		if len(all) == len(whole) {
			continue
		}
		list := slices.Sorted(maps.Keys(all))
		_, band, n := alembicBand(list)
		parts[fact] = map[string]any{"assumes": list, "evidence": band, "adjudicated": n}
	}
	if len(parts) > 0 {
		attrs["inferred_facts"] = parts
	}
}

// inferEdges gives every edge of the set that rests on an assumption the
// inferred provenance and the confidence of its band: a contains edge to a
// marked record, a foreign_key edge between marked columns or of a marked
// key, an alters edge of a marked table or of operations that ran only
// under a guard.
func (r *alembicRun) inferEdges(e *emitter) {
	marked := map[string][]string{}
	for id, n := range e.nodes {
		if list, ok := n.Attributes["assumes"].([]string); ok && n.Attributes["tier"] == "inferred" {
			marked[id] = list
		}
	}
	// under holds the assumptions of an edge's own operations; proven is
	// set once one of them rests on none.
	under, proven := map[string]map[string]bool{}, map[string]bool{}
	note := func(k string, ids map[string]bool) {
		if len(ids) == 0 {
			proven[k] = true
			return
		}
		if under[k] == nil {
			under[k] = map[string]bool{}
		}
		maps.Copy(under[k], ids)
	}
	for _, t := range r.tables {
		for _, a := range t.alterations {
			note("alters\x00"+a.migration.identity+"\x00"+identity("table", t.file, tableQN(t)), r.alteredUnder[a])
		}
		for _, fk := range t.foreignKeys {
			if fk.table == nil {
				continue
			}
			for i, c := range fk.local {
				note("foreign_key\x00"+columnIdentity(t, c)+"\x00"+columnIdentity(fk.table, fk.columns[i]), r.inferredRecords[fk])
			}
		}
	}
	for k, ed := range e.edges {
		ids := map[string]bool{}
		for _, end := range []string{ed.Source, ed.Target} {
			for _, id := range marked[end] {
				ids[id] = true
			}
		}
		if !proven[k] {
			maps.Copy(ids, under[k])
		}
		if len(ids) > 0 {
			ed.Provenance = "inferred"
			ed.Confidence, _, _ = alembicBand(slices.Sorted(maps.Keys(ids)))
		}
	}
}

// weaker keeps the weaker of two edges of one key.
func weaker(have *contract.Edge, provenance string, confidence float64) {
	if confidence < have.Confidence {
		have.Provenance, have.Confidence = provenance, confidence
	}
}
