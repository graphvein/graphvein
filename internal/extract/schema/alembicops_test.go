package schema

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// alembicClaimed is the snapshot of the facts the pass claims for one table
// after one revision, in the terms the oracle catalog uses.
type alembicClaimed struct {
	complete bool
	// anyOrder is set when the records leave the column positions unset.
	anyOrder bool
	columns  []string
	nullable map[string]*bool
	pk       []string // nil: unknown
	pkName   *string
	uniques  map[string][]string
	// unnamed are the column lists of the unique keys whose name is not
	// known: Postgres lists an index for each.
	unnamed [][]string
	// keysUnknown is set when the records leave the unique keys unknown.
	keysUnknown bool
	// mayBeGone is a table the records say may have been dropped or
	// renamed.
	mayBeGone bool
	indexes   map[string]alembicClaimedIndex // by name; unnamed by "(cols)"
	fks       []alembicClaimedFK
}

type alembicClaimedIndex struct {
	cols   []string
	unique bool
	named  bool
}

type alembicClaimedFK struct {
	name     *string
	cols     []string
	table    string
	refCols  []string
	onDelete *string
}

// alembicSnapshot is what the state claims of the tables; open reports a
// table left out: before the last revision a table that parallel revisions
// contest, or with two foreign keys that are one on SQLite, is not settled
// (parallelTables and settleForeignKeys withhold it when the records are
// written).
func alembicSnapshot(r *alembicRun, tables []*table, setPartial, final bool) (out map[string]alembicClaimed, open bool) {
	out = map[string]alembicClaimed{}
	for _, t := range tables {
		if t.q.schema != nil || slices.Contains(r.versionTables, t.q.name) {
			continue
		}
		twins := false
		for i, a := range t.foreignKeys {
			twins = twins || slices.ContainsFunc(t.foreignKeys[i+1:], func(b *foreignKey) bool { return slices.Equal(a.local, b.local) && a.table == b.table })
		}
		if !final && (twins || r.contested(t.q.name)) {
			open = true
			continue
		}
		c := alembicClaimed{keysUnknown: t.keysUnknown, mayBeGone: r.mayBeGone[t], anyOrder: r.positionsUnknown[t] || r.contested(t.q.name), complete: len(t.reasons) == 0 && !setPartial, nullable: map[string]*bool{}, uniques: map[string][]string{}, indexes: map[string]alembicClaimedIndex{}}
		for _, col := range t.columns {
			if r.info(col).existUnknown {
				// Not emitted: a statement the pass did not apply may have
				// dropped or renamed it.
				continue
			}
			c.columns = append(c.columns, col.name)
			if !r.info(col).nullUnknown {
				v := col.nullable
				c.nullable[col.name] = &v
			}
		}
		if t.primaryKey != nil {
			c.pk = names(t.primaryKey.cols)
			c.pkName = t.primaryKey.name
		} else if c.complete {
			c.pk = []string{}
		}
		for _, k := range t.uniques {
			if k.name != nil {
				c.uniques[*k.name] = names(k.cols)
			} else {
				c.unnamed = append(c.unnamed, names(k.cols))
			}
		}
		for _, ix := range t.indexes {
			if ix.mayBeGone {
				continue
			}
			cols := names(ix.columns)
			key := "(" + strings.Join(cols, ",") + ")"
			if ix.name != nil {
				key = *ix.name
			}
			c.indexes[key] = alembicClaimedIndex{cols: cols, unique: ix.unique, named: ix.name != nil}
		}
		for _, fk := range t.foreignKeys {
			if !final && (fk.table != nil && r.contested(fk.table.q.name) || r.parallelTarget(fk) != "") {
				c.complete = false
				continue
			}
			if fk.table == nil || r.fkUnknown[fk] != "" || !slices.Contains(r.tables, fk.table) || slices.ContainsFunc(fk.columns, func(c *column) bool { return r.info(c).existUnknown }) {
				// Withheld when the records are written.
				c.complete = false
				continue
			}
			c.fks = append(c.fks, alembicClaimedFK{name: fk.name, cols: names(fk.local), table: fk.table.q.name, refCols: names(fk.columns), onDelete: fk.onDelete})
		}
		out[t.q.name] = c
	}
	return out, open
}

type alembicCatalogTable struct {
	Columns []struct {
		Name     string `json:"name"`
		Nullable bool   `json:"nullable"`
	} `json:"columns"`
	ForeignKeys []struct {
		Columns         []string          `json:"columns"`
		Name            *string           `json:"name"`
		Options         map[string]string `json:"options"`
		ReferredColumns []string          `json:"referred_columns"`
		ReferredTable   string            `json:"referred_table"`
	} `json:"foreign_keys"`
	Indexes []struct {
		Columns []string `json:"columns"`
		Name    *string  `json:"name"`
		Unique  bool     `json:"unique"`
	} `json:"indexes"`
	PrimaryKey        []string               `json:"primary_key"`
	PrimaryKeyName    *string                `json:"primary_key_name"`
	UniqueConstraints []alembicCatalogUnique `json:"unique_constraints"`
}

type alembicCatalogUnique struct {
	Columns []string `json:"columns"`
	Name    *string  `json:"name"`
}

// compareAlembicCatalog returns the disagreements between the claimed
// tables and the catalog Alembic left.
func compareAlembicCatalog(claimed map[string]alembicClaimed, setComplete bool, catalog map[string]alembicCatalogTable) []string {
	var out []string
	if setComplete {
		for name := range catalog {
			if _, ok := claimed[name]; !ok {
				out = append(out, "table "+name+" exists, not claimed")
			}
		}
	}
	for name, c := range claimed {
		cat, ok := catalog[name]
		if !ok && c.mayBeGone {
			continue
		}
		if !ok {
			out = append(out, "table "+name+" claimed, absent")
			continue
		}
		var catCols []string
		catNull := map[string]bool{}
		for _, col := range cat.Columns {
			catCols = append(catCols, col.Name)
			catNull[col.Name] = col.Nullable
		}
		for _, col := range c.columns {
			if !slices.Contains(catCols, col) {
				out = append(out, fmt.Sprintf("%s.%s claimed, absent", name, col))
			} else if n := c.nullable[col]; n != nil && *n != catNull[col] {
				out = append(out, fmt.Sprintf("%s.%s nullable claimed %v, catalog %v", name, col, *n, catNull[col]))
			}
		}
		same := slices.Equal(catCols, c.columns)
		if c.anyOrder {
			same = sameSet(catCols, c.columns)
		}
		if c.complete && !same {
			out = append(out, fmt.Sprintf("%s columns claimed %v, catalog %v", name, c.columns, catCols))
		}
		if c.pk != nil && !sameSet(c.pk, cat.PrimaryKey) {
			out = append(out, fmt.Sprintf("%s primary key claimed %v, catalog %v", name, c.pk, cat.PrimaryKey))
		}
		if c.pkName != nil && (cat.PrimaryKeyName == nil || *cat.PrimaryKeyName != *c.pkName) {
			out = append(out, fmt.Sprintf("%s primary key name claimed %s, catalog %v", name, *c.pkName, cat.PrimaryKeyName))
		}
		for un, cols := range c.uniques {
			found := false
			for _, u := range cat.UniqueConstraints {
				if u.Name != nil && *u.Name == un && slices.Equal(u.Columns, cols) {
					found = true
				}
			}
			if !found {
				out = append(out, fmt.Sprintf("%s unique constraint %s %v claimed, absent", name, un, cols))
			}
		}
		for _, cols := range c.unnamed {
			if !slices.ContainsFunc(cat.UniqueConstraints, func(u alembicCatalogUnique) bool { return slices.Equal(u.Columns, cols) }) {
				out = append(out, fmt.Sprintf("%s unnamed unique constraint %v claimed, absent", name, cols))
			}
		}
		if n := len(c.uniques) + len(c.unnamed); c.complete && !c.keysUnknown && n != len(cat.UniqueConstraints) {
			out = append(out, fmt.Sprintf("%s has %d unique constraints, %d claimed", name, len(cat.UniqueConstraints), n))
		}
		for key, ix := range c.indexes {
			found := false
			for _, ci := range cat.Indexes {
				if slices.Equal(ci.Columns, ix.cols) && ci.Unique == ix.unique && (!ix.named || ci.Name != nil && *ci.Name == key) {
					found = true
				}
			}
			if !found {
				out = append(out, fmt.Sprintf("%s index %s %v unique=%v claimed, absent", name, key, ix.cols, ix.unique))
			}
		}
		if c.complete {
			for _, ci := range cat.Indexes {
				if ci.Name != nil {
					if _, ok := c.indexes[*ci.Name]; ok {
						continue
					}
					if _, ok := c.uniques[*ci.Name]; ok {
						continue
					}
				}
				if _, ok := c.indexes["("+strings.Join(ci.Columns, ",")+")"]; ok {
					continue
				}
				if ci.Unique && slices.ContainsFunc(c.unnamed, func(cols []string) bool { return slices.Equal(cols, ci.Columns) }) {
					continue
				}
				out = append(out, fmt.Sprintf("%s index %v in the catalog, not claimed", name, ci.Columns))
			}
		}
		for _, fk := range c.fks {
			found := false
			for _, cf := range cat.ForeignKeys {
				if slices.Equal(cf.Columns, fk.cols) && cf.ReferredTable == fk.table && slices.Equal(cf.ReferredColumns, fk.refCols) &&
					(fk.name == nil || cf.Name != nil && *cf.Name == *fk.name) &&
					alembicAction(cf.Options["ondelete"]) == alembicAction(optionalText(fk.onDelete)) {
					found = true
				}
			}
			if !found {
				out = append(out, fmt.Sprintf("%s foreign key %v -> %s%v claimed, absent", name, fk.cols, fk.table, fk.refCols))
			}
		}
		if c.complete && len(cat.ForeignKeys) != len(c.fks) {
			out = append(out, fmt.Sprintf("%s has %d foreign keys, %d claimed", name, len(cat.ForeignKeys), len(c.fks)))
		}
	}
	sort.Strings(out)
	return out
}

// alembicAction is a referential action as the catalogs report it: NO
// ACTION is the default, which they leave out.
func alembicAction(s string) string {
	if s = strings.ToUpper(s); s == "NO ACTION" {
		return ""
	}
	return s
}

func optionalText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// alembicClaims runs the front end over the fixture sets and records the
// claimed tables after each revision, by set and revision id.
func alembicClaims(t *testing.T, root string) map[string]map[string]alembicClaimSnapshot {
	in := alembicLinkInput(t, root)
	out := map[string]map[string]alembicClaimSnapshot{}
	for _, set := range alembicDiscover(in.Sources, in.Python, nil, listUnder(root)) {
		if set.refusal != "" {
			continue
		}
		var diags []contract.Diagnostic
		run := alembicPrepare(set, in, &diags)
		per := map[string]alembicClaimSnapshot{}
		prefix := []string{}
		run.afterRevision = func(r *alembicRevision, tables []*table, setPartial bool) {
			prefix = append(prefix, r.id)
			claimed, open := alembicSnapshot(run, tables, setPartial, false)
			per[r.id] = alembicClaimSnapshot{prefix: slices.Clone(prefix), tables: claimed, complete: !open && !setPartial && len(run.listOpen) == 0}
		}
		run.run()
		// The final claims, as emitted: after the parallel check (AL-K1) and
		// the withheld foreign keys (AL-C7), whatever the order.
		run.settleForeignKeys()
		final, _ := alembicSnapshot(run, run.tables, len(run.setReasons) > 0, true)
		per[alembicFinal] = alembicClaimSnapshot{tables: final, complete: len(run.setReasons) == 0 && len(run.listOpen) == 0}
		out[set.ini] = per
	}
	return out
}

// alembicFinal is the key of a set's claims after every revision.
const alembicFinal = "(heads)"

type alembicClaimSnapshot struct {
	prefix   []string
	tables   map[string]alembicClaimed
	complete bool
}

// TestAlembicOracleCatalog compares the claimed tables after each revision
// with the catalog Alembic left on SQLite and Postgres (dumps named in
// GRAPHVEIN_ALEMBIC_ORACLE). A revision is compared when Alembic applied the
// same set of revisions up to it as the claimed order (parallel revisions
// may run in another order); after the last one the claims the set emits are
// compared whatever the order. Any disagreement is a precision stop.
func TestAlembicOracleCatalog(t *testing.T) {
	spec := os.Getenv("GRAPHVEIN_ALEMBIC_ORACLE")
	if spec == "" {
		t.Skip("GRAPHVEIN_ALEMBIC_ORACLE not set")
	}
	claims := alembicClaims(t, filepath.Join("testdata", "alembic"))
	maps.Copy(claims, alembicClaims(t, filepath.Join("testdata", "alembic-edge")))
	compared, heads := compareAlembicDumps(t, claims, strings.Split(spec, ","), true)
	t.Logf("compared the catalog after %d applied revisions and at the heads of %d sets", compared, heads)
}

// TestAlembicOracleRandom compares random sets (scripts/oracle/alembic/
// fuzz.py) the same way: GRAPHVEIN_ALEMBIC_ORACLE_RANDOM names fixture
// roots with their dumps (root=dump pairs separated by commas). The page
// names the seeds the pass was last run with.
func TestAlembicOracleRandom(t *testing.T) {
	spec := os.Getenv("GRAPHVEIN_ALEMBIC_ORACLE_RANDOM")
	if spec == "" {
		t.Skip("GRAPHVEIN_ALEMBIC_ORACLE_RANDOM not set")
	}
	for _, pair := range strings.Split(spec, ",") {
		root, dump, _ := strings.Cut(pair, "=")
		claims := alembicClaims(t, root)
		compared, heads := compareAlembicDumps(t, claims, []string{dump}, false)
		complete, tables := 0, 0
		for _, per := range claims {
			for _, c := range per[alembicFinal].tables {
				tables++
				if c.complete {
					complete++
				}
			}
		}
		t.Logf("%s: %d sets, the catalog after %d applied revisions and at the heads of %d runs; %d of %d tables complete", filepath.Base(root), len(claims), compared, heads, complete, tables)
		if heads == 0 {
			t.Errorf("%s: no set was compared at its heads", root)
		}
	}
}

// compareAlembicDumps compares the claims with oracle dumps and counts the
// applied revisions and the sets at their heads it compared.
func compareAlembicDumps(t *testing.T, claims map[string]map[string]alembicClaimSnapshot, files []string, verbose bool) (compared, heads int) {
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var dump struct {
			Alembic string `json:"alembic"`
			Sets    map[string]map[string]json.RawMessage
		}
		if err := json.Unmarshal(raw, &dump); err != nil {
			t.Fatal(err)
		}
		for ini, entry := range dump.Sets {
			per, read := claims[ini]
			if !read {
				// A refused set claims nothing.
				if verbose {
					t.Logf("%s %s: refused, not compared", dump.Alembic, ini)
				}
				continue
			}
			for _, dialect := range []string{"sqlite", "postgresql"} {
				var result struct {
					Applied []struct {
						Revision string                         `json:"revision"`
						Catalog  map[string]alembicCatalogTable `json:"catalog"`
					} `json:"applied"`
					Error string `json:"error"`
				}
				if err := json.Unmarshal(entry[dialect], &result); err != nil {
					t.Fatal(err)
				}
				if n := len(result.Applied); n > 0 && n == len(per)-1 {
					last := per[alembicFinal]
					for _, d := range compareAlembicCatalog(last.tables, last.complete, result.Applied[n-1].Catalog) {
						t.Errorf("%s %s %s at the heads: %s", dump.Alembic, ini, dialect, d)
					}
					heads++
				} else if verbose {
					t.Logf("%s %s %s: applied %d of %d revisions: %s", dump.Alembic, ini, dialect, n, len(per)-1, result.Error)
				}
				var applied []string
				for _, a := range result.Applied {
					applied = append(applied, a.Revision)
					snap, ok := per[a.Revision]
					if !ok {
						t.Errorf("%s %s %s: revision %s has no claims", dump.Alembic, ini, dialect, a.Revision)
						continue
					}
					if !sameSet(snap.prefix, applied) {
						continue
					}
					for _, d := range compareAlembicCatalog(snap.tables, snap.complete, a.Catalog) {
						t.Errorf("%s %s %s after %s: %s", dump.Alembic, ini, dialect, a.Revision, d)
					}
					compared++
				}
			}
		}
	}
	return compared, heads
}

// TestAlembicCorpusTables reports, per corpus set named in
// GRAPHVEIN_ALEMBIC_CORPORA (name=dir pairs), the tables claimed as facts,
// as inferred records and as partial (unknown facts), and the rows behind
// the partial ones. GRAPHVEIN_ALEMBIC_EVIDENCE names a JSONL file that
// receives one line per inferred record (the evidence pack's raw input).
func TestAlembicCorpusTables(t *testing.T) {
	spec := os.Getenv("GRAPHVEIN_ALEMBIC_CORPORA")
	if spec == "" {
		t.Skip("GRAPHVEIN_ALEMBIC_CORPORA not set")
	}
	var evidence []string
	for _, pair := range strings.Split(spec, ",") {
		name, dir, _ := strings.Cut(pair, "=")
		in := alembicLinkInput(t, dir)
		nodes, _, diags := Link(in)
		// The set-level reasons in order: the first is the set's first
		// remaining blocker.
		for _, set := range alembicDiscover(in.Sources, in.Python, nil, listUnder(dir)) {
			if set.refusal != "" {
				continue
			}
			var d []contract.Diagnostic
			run := alembicPrepare(set, in, &d)
			run.run()
			byRow := map[string]int{}
			for _, sr := range run.setReasons {
				byRow[sr.row]++
			}
			t.Logf("%s %s: %d set-level reasons by row %v", name, set.dir, len(run.setReasons), byRow)
			for i, sr := range run.setReasons {
				if i == 8 && os.Getenv("GRAPHVEIN_ALEMBIC_REASONS") != "all" {
					break
				}
				t.Logf("  set reason %d: %s:%d %s: %s", i+1, sr.migration.file, alembicLineOf(sr.migration, sr.span.start), sr.row, sr.text)
			}
		}
		fact, inferred, partial := 0, 0, 0
		rows := map[string]int{}
		for _, n := range nodes {
			if n.Attributes["tool"] == "alembic" && n.Kind == "migration" {
				continue
			}
			if n.Kind == "table" {
				switch {
				case n.Attributes["state"] == "partial":
					partial++
					for _, r := range n.Attributes["reasons"].([]any) {
						row, _ := r.(map[string]any)["row"].(string)
						rows[row]++
					}
				case n.Attributes["tier"] == "inferred":
					inferred++
				default:
					fact++
				}
			}
			if n.Attributes["tier"] == "inferred" {
				line, _ := json.Marshal(map[string]any{"corpus": name, "kind": n.Kind, "record": n.QualifiedName, "file": n.File, "line": n.Span.StartLine})
				evidence = append(evidence, string(line))
			}
		}
		var codes []string
		for _, d := range diags {
			if strings.HasPrefix(d.Code, "schema_") {
				codes = append(codes, d.Code)
			}
		}
		slices.Sort(codes)
		t.Logf("%s: tables fact=%d inferred=%d partial=%d; partial reasons by row %v; diagnostics %v", name, fact, inferred, partial, rows, slices.Compact(codes))
	}
	if out := os.Getenv("GRAPHVEIN_ALEMBIC_EVIDENCE"); out != "" {
		if err := os.WriteFile(out, []byte(strings.Join(evidence, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// alembicLinkRoot runs Link over a fixture root.
func alembicLinkRoot(t *testing.T, root string) ([]contract.Node, []contract.Diagnostic, []*alembicSet) {
	t.Helper()
	in := alembicLinkInput(t, root)
	nodes, _, diags := Link(in)
	var sets []*alembicSet
	for _, set := range alembicDiscover(in.Sources, in.Python, nil, listUnder(root)) {
		if set.refusal == "" {
			var d []contract.Diagnostic
			run := alembicPrepare(set, in, &d)
			run.run()
		}
		sets = append(sets, set)
	}
	return nodes, diags, sets
}

// TestAlembicRowsUsed keeps the code and the contract table 1:1: every row
// the front end counts is a contract row, and the fixtures use every row.
func TestAlembicRowsUsed(t *testing.T) {
	used := map[string]int{"AG": 1} // gate AG: the payload itself
	for _, root := range []string{filepath.Join("testdata", "alembic"), filepath.Join("testdata", "alembic-forms")} {
		_, _, sets := alembicLinkRoot(t, root)
		for _, s := range sets {
			for row, n := range s.rows {
				used[row] += n
			}
		}
	}
	for row := range used {
		if _, ok := alembicRows[row]; !ok {
			t.Errorf("the front end counts row %s, which the contract does not list", row)
		}
	}
	for row := range alembicRows {
		if used[row] == 0 {
			t.Errorf("no fixture uses contract row %s", row)
		}
	}
}

// TestAlembicForms checks the forms the oracle cannot run.
func TestAlembicForms(t *testing.T) {
	nodes, diags, _ := alembicLinkRoot(t, filepath.Join("testdata", "alembic-forms"))
	tables := map[string]contract.Node{}
	for _, n := range nodes {
		if n.Kind == "table" {
			tables[n.File+" "+n.QualifiedName] = n
		}
	}
	rowsOf := func(n contract.Node) []string {
		var out []string
		for _, r := range n.Attributes["reasons"].([]any) {
			out = append(out, r.(map[string]any)["row"].(string))
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	want := map[string][]string{
		"migrations/versions/u1_forms.py kept":      {"AL-C1", "AL-D", "AL-O8", "AL-U1"},
		"migrations/versions/u2_more.py other":      {"AL-D", "AL-U1"},
		"fail/migrations/versions/p1_fail.py first": {"AL-P1"},
	}
	for key, rows := range want {
		n, ok := tables[key]
		if !ok {
			t.Errorf("table %s not emitted", key)
			continue
		}
		if got := rowsOf(n); !slices.Equal(got, rows) || n.Attributes["state"] != "partial" {
			t.Errorf("%s: state %v rows %v, want partial %v", key, n.Attributes["state"], got, rows)
		}
	}
	for key := range tables {
		// The sets of later revisions of the contract have their own test.
		if dir := strings.SplitN(key, "/", 2)[0]; dir != "migrations" && dir != "fail" {
			delete(tables, key)
		}
	}
	if len(tables) != len(want) {
		t.Errorf("tables %v, want only %v (schema_versions is the bookkeeping table, after is not applied)", slices.Sorted(mapsKeys(tables)), slices.Sorted(mapsKeys(want)))
	}
	failures := 0
	for _, d := range diags {
		if d.Code == "schema_migration_failure" && strings.Contains(d.Message, "never_created") {
			failures++
		}
	}
	if failures != 1 {
		t.Errorf("want one AL-P1 diagnostic for never_created, got %d", failures)
	}
}

func mapsKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// TestAlembicFormsRevision2 checks the forms of ADR 0111 Revision 2 that the
// oracle cannot run: a set whose base comes from outside its revisions
// (AL-K5), guard helpers the pass does not read and a try that only logs
// (AL-C2, AL-C3 under AL-A2), and alembic_utils forms
// (AL-U2).
func TestAlembicFormsRevision2(t *testing.T) {
	type want struct {
		state string
		rows  []string
		tier  string
	}
	check := func(t *testing.T, wants map[string]want) {
		nodes, diags, _ := alembicLinkRoot(t, filepath.Join("testdata", "alembic-forms"))
		tables := map[string]contract.Node{}
		for _, n := range nodes {
			if n.Kind == "table" {
				tables[n.QualifiedName] = n
			}
		}
		for name, w := range wants {
			n, ok := tables[name]
			if !ok {
				t.Errorf("table %s not emitted", name)
				continue
			}
			var rows []string
			if list, ok := n.Attributes["reasons"].([]any); ok {
				for _, r := range list {
					rows = append(rows, r.(map[string]any)["row"].(string))
				}
			}
			slices.Sort(rows)
			rows = slices.Compact(rows)
			state, _ := n.Attributes["state"].(string)
			tier, _ := n.Attributes["tier"].(string)
			if state != w.state || !slices.Equal(rows, w.rows) || tier != w.tier {
				t.Errorf("%s: state %q rows %v tier %q, want %q %v %q", name, state, rows, tier, w.state, w.rows, w.tier)
			}
		}
		{
			found := false
			for _, n := range nodes {
				if n.Kind == "column" && n.QualifiedName == "account.email" {
					found = true
					if got := fmt.Sprint(n.Attributes["assumes"]); n.Attributes["tier"] != "inferred" || got != "[AL-A2]" {
						t.Errorf("account.email: tier %v assumes %s, want inferred [AL-A2]", n.Attributes["tier"], got)
					}
				}
			}
			if !found {
				t.Errorf("account.email not emitted under AL-A2")
			}
		}
		for _, d := range diags {
			if d.Code == "schema_migration_failure" && strings.Contains(d.File+d.Message, "outside") {
				t.Errorf("AL-K5 set reported as a failure: %s", d.Message)
			}
		}
	}
	check(t, map[string]want{
		"note":    {state: "partial", rows: []string{"AL-K5"}},
		"session": {state: "complete", rows: nil, tier: "inferred"},
		"account": {state: "complete", rows: nil},
		"audit":   {state: "complete", rows: nil},
		"member":  {state: "partial", rows: []string{"AL-C1"}},
		"journal": {state: "partial", rows: []string{"AL-C1"}},
		"total":   {state: "partial", rows: []string{"AL-U2"}},
		"report":  {state: "partial", rows: []string{"AL-U2"}},
	})
}

// alembicLineOf is the 1-based line of a byte offset in a migration (0 for
// a reason without a migration).
func alembicLineOf(m *migration, offset int) int {
	if m == nil {
		return 0
	}
	line, _ := m.position(offset)
	return line
}
