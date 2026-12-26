package schema

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

const toolAlembic = "alembic"

// AlembicReadMarker separates the ini path from the script directory in the
// diagnostic that tells the Schema view an Alembic set was read (its
// "found, not read" marker is then removed for that directory).
const AlembicReadMarker = "Alembic script directory (read): "

// alembicUnknownFacts are the column facts the dialect decides (AL-V3): an
// Alembic column record leaves them null and lists them.
var alembicUnknownFacts = []string{"default", "generated", "identity", "type"}

// alembicLink discovers, applies and emits the Alembic sets (rows AL-K1 to
// AL-D). A refused set emits nothing but a diagnostic, so the Schema view
// keeps its marker for it.
func alembicLink(in Input, e *emitter, diagnostics *[]contract.Diagnostic) {
	var list func(string) ([]string, error)
	if in.Root != "" {
		list = func(dir string) ([]string, error) {
			entries, err := readDir(path.Join(in.Root, dir))
			if err != nil {
				return nil, err
			}
			var out []string
			for _, en := range entries {
				if !en.IsDir() {
					out = append(out, en.Name())
				}
			}
			return out, nil
		}
	}
	for _, set := range alembicDiscover(in.Sources, in.Python, in.Dropped, list) {
		if set.refusal != "" {
			*diagnostics = append(*diagnostics, contract.Diagnostic{Type: "diagnostic", File: set.ini, Severity: "info", Code: "schema_alembic_unread",
				Message: fmt.Sprintf("%s: Alembic set %s is not read: %s [contract %s]", set.ini, set.dir, set.refusal, set.refusalRow)})
			continue
		}
		se := newEmitter()
		var setDiags []contract.Diagnostic
		run := alembicPrepare(set, in, &setDiags)
		if err := alembicSafely(func() { run.run(); run.emit(se) }); err != nil {
			*diagnostics = append(*diagnostics, contract.Diagnostic{Type: "diagnostic", File: set.ini, Severity: "warning", Code: "schema_internal_error",
				Message: fmt.Sprintf("%s: the schema pass failed on alembic set %s and emitted nothing for it: %v", set.ini, set.dir, err)})
			continue
		}
		*diagnostics = append(*diagnostics, setDiags...)
		*diagnostics = append(*diagnostics, contract.Diagnostic{Type: "diagnostic", File: set.ini, Severity: "info", Code: "schema_model_migrations",
			Message: set.ini + ": " + AlembicReadMarker + set.dir})
		e.merge(se)
	}
}

func alembicSafely(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	f()
	return nil
}

// alembicPrepare builds the migration set the shared emitter reads.
func alembicPrepare(set *alembicSet, in Input, diagnostics *[]contract.Diagnostic) *alembicRun {
	ms := &migrationSet{tool: toolAlembic, dir: set.dir, cargo: set.ini, dialect: "unknown", opaque: map[string]int{}, diagnostics: diagnostics, tests: in.Tests, sourceLookup: in.Sources}
	for _, rev := range set.order {
		m := &migration{file: rev.file, name: path.Base(rev.file), source: in.Sources[rev.file], versionText: rev.id, direction: "up", order: rev.position + 1}
		m.identity, _ = contract.Identity("migration", rev.file, "migration")
		ms.migrations = append(ms.migrations, m)
	}
	run := newAlembicRun(set, ms)
	run.python, run.modules = in.Python, in.PyModules
	if set.relative != "" {
		run.assumes["AL-V5"] = true
	}
	run.sourcesInput = in
	if set.pin != "" {
		// The repository's lock proves what AL-V1 assumes.
		delete(run.assumes, "AL-V1")
	}
	run.versionTable(in.Python)
	run.readConventions()
	return run
}

// versionTable applies AL-K3: a literal version_table= in env.py names the
// bookkeeping table; it is never a schema fact. Only alembic_version or the
// literal name is excluded (no Alembic operation creates it).
func (r *alembicRun) versionTable(py map[string]*facts.PythonFacts) {
	env := path.Join(r.set.dir, "env.py")
	p := py[env]
	if p == nil || p.Alembic == nil {
		return
	}
	for _, c := range p.Alembic.Configures {
		r.set.rows["AL-K3"]++
		if v, ok := keyword(c.Call, "target_metadata"); ok && v.Kind == "name" {
			// The models env.py hands to autogenerate (AL-K5 names them).
			r.targetMetadata = v.Name
			if len(p.Scopes) > 0 {
				if b, bound := p.Scopes[0].Bindings[v.Name]; bound && b.Count == 1 && b.Import == nil && b.Value.Text != "" && len(b.Value.Text) <= 120 {
					r.targetMetadata = v.Name + " (" + strings.Join(strings.Fields(b.Value.Text), " ") + ")"
				}
			}
		}
		if v, ok := keyword(c.Call, "version_table"); ok {
			if s, lit := litStr(v); lit {
				r.versionTables = append(r.versionTables, s)
			} else {
				r.versionTableUnknown = true
			}
		}
	}
}

func (r *alembicRun) assumptionList() []any {
	ids := make([]string, 0, len(r.assumes))
	for id := range r.assumes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []any{}
	for _, id := range ids {
		text := alembicAssumptionText[id]
		var places []string
		if id == "AL-V5" {
			text = fmt.Sprintf(text, r.set.ini, r.set.relative, r.set.dir)
		}
		if id == "AL-A2" {
			text = fmt.Sprintf(text, entry.PlacesText(r.tryAt))
			places = entry.AllPlaces(r.tryAt)
		}
		if id == "AL-A3" {
			text = fmt.Sprintf(text, entry.PlacesText(r.appCalls))
			places = entry.AllPlaces(r.appCalls)
		}
		a := map[string]any{"id": id, "text": text}
		if places != nil {
			// The text names the first of them.
			a["places"] = places
		}
		if inferredTier[id] {
			_, a["evidence"], a["adjudicated"] = alembicBand([]string{id})
		}
		out = append(out, a)
	}
	return out
}

// emit writes the set's migration records and its tables through the
// shared emitter, then adjusts what the dialect decides and the inferred
// tier.
func (r *alembicRun) emit(e *emitter) {
	assumptions := r.assumptionList()
	unread := 0
	for _, c := range r.counts {
		unread += c.unread
	}
	open := slices.Clone(r.listOpen)
	slices.Sort(open)
	open = slices.Compact(open)
	if open == nil {
		open = []string{}
	}
	for _, m := range r.ms.migrations {
		rev := r.set.order[m.order-1]
		lines := strings.Split(string(m.source), "\n")
		whole := contract.Span{StartLine: 1, EndLine: len(lines), EndColumn: len(lines[len(lines)-1])}
		c := r.counts[rev]
		attrs := map[string]any{
			"tool": toolAlembic, "set": r.set.dir, "package": r.set.ini, "dialect": "unknown",
			"version": nil, "version_text": rev.id, "revision": rev.id, "down_revision": strs(rev.parents), "branch_labels": strs(rev.labels),
			"direction": "up", "applied": nil, "order": m.order, "parallel": rev.parallel,
			"description": nil, "statements": nil, "modeled": nil, "no_effect": nil, "unsupported": 0, "opaque": nil, "errors": 0, "extensions": []string{},
			"set_opaque_statements": map[string]any{"total": unread, "by_kind": map[string]any{"unread_operation": unread}},
			"opaque_sites":          []any{}, "assumptions": assumptions, "table_list_open": open,
		}
		if c != nil {
			attrs["statements"] = c.operations + c.unread
			attrs["modeled"] = c.operations
			attrs["no_effect"] = 0
			attrs["opaque"] = c.unread
			attrs["inferred_operations"] = c.inferred
			attrs["applied"] = true
		}
		if testscope.Classify(m.file, r.ms.tests) == testscope.Test {
			attrs["scope"] = "test"
		}
		e.node(contract.Node{Type: "node", Identity: m.identity, Kind: "migration", Level: 3, Name: path.Base(m.file), QualifiedName: "migration", File: m.file, Span: &whole, ContentHash: contract.ContentHash(m.source), Attributes: attrs})
		e.edge("contains", identity("file", m.file, m.file), m.identity, contract.Evidence{File: m.file, Span: whole})
	}
	r.settleForeignKeys()
	for _, t := range r.tables {
		if r.bookkeeping(t) {
			continue
		}
		for _, sr := range r.setReasons {
			t.reasons = append(t.reasons, sr)
		}
		if len(r.appCalls) > 0 {
			// An application call AL-A3 assumes runs no SQL: every record
			// of the set rests on it.
			r.markWith(t, "AL-A3")
		}
		before := map[string]bool{}
		for id := range e.nodes {
			before[id] = true
		}
		e.table(r.ms, t)
		r.adjust(e, t, before)
	}
	r.inferEdges(e)
}

// inferredTier are the assumptions that make a record inferred (the others
// hold for every fact of a set).
var inferredTier = map[string]bool{"AL-A1": true, "AL-A2": true, "AL-A3": true}

// adjust rewrites the records e.table emitted for t: the table's dialect,
// the column facts the dialect decides, and the inferred tier.
func (r *alembicRun) adjust(e *emitter, t *table, before map[string]bool) {
	tableID := identity("table", t.file, tableQN(t))
	// A record of a table the inferred tier created is inferred too: it
	// exists only if the guard took that branch.
	if n, ok := e.nodes[tableID]; ok {
		n.Attributes["dialect"] = "unknown"
		r.tierAttributes(n.Attributes, t)
		rests := map[string]bool{}
		for id := range r.assumes {
			if !inferredTier[id] {
				rests[id] = true
			}
		}
		maps.Copy(rests, r.inferredRecords[t])
		n.Attributes["assumptions"] = slices.Sorted(maps.Keys(rests))
	}
	for _, c := range t.columns {
		id := columnIdentity(t, c)
		n, ok := e.nodes[id]
		if !ok || before[id] {
			continue
		}
		info := r.info(c)
		if info.existUnknown {
			// A statement the pass did not apply may have dropped or
			// renamed it (AL-C7): its existence is unknown.
			delete(e.nodes, id)
			e.order = slices.DeleteFunc(e.order, func(k string) bool {
				if ed := e.edges[k]; ed != nil && (ed.Source == id || ed.Target == id) {
					delete(e.edges, k)
					return true
				}
				return false
			})
			continue
		}
		unknown := slices.Clone(alembicUnknownFacts)
		if info.nullUnknown {
			unknown = append(unknown, "nullable")
			n.Attributes["nullable"] = nil
		}
		if info.refsUnknown {
			unknown = append(unknown, "references")
			n.Attributes["references"] = nil
			delete(n.Attributes, "additional_references")
		}
		if r.positionsUnknown[t] {
			unknown = append(unknown, "position")
			n.Attributes["position"] = nil
		}
		sort.Strings(unknown)
		for _, f := range alembicUnknownFacts {
			n.Attributes[f] = nil
		}
		delete(n.Attributes, "type_resolved")
		delete(n.Attributes, "default_implied")
		n.Attributes["type_written"] = optional(info.typeText)
		n.Attributes["unknown_facts"] = unknown
		if list, ok := n.Attributes["claims"].([]any); ok {
			n.Attributes["claims"] = slices.DeleteFunc(list, func(x any) bool {
				f := x.(map[string]any)["fact"]
				return slices.Contains(unknown, f.(string))
			})
		}
		r.tierAttributes(n.Attributes, c, t)
	}
	for id, n := range e.nodes {
		if before[id] || n.Kind != "db_index" {
			continue
		}
		for _, ix := range t.indexes {
			if ix.file == n.File && r.ms.migrationFor(ix.file).span(ix.span) == *n.Span {
				r.tierAttributes(n.Attributes, ix, t)
			}
		}
	}
}
