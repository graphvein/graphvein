package index_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// TestAlembicOps indexes the alembic-ops fixture end to end: the Python
// extractor's Alembic payload reaches the schema pass (T101, ADR 0111),
// which emits the set's migration, table, column and db_index records.
func TestAlembicOps(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/alembic-ops")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/alembic-ops.golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
}

// TestAlembicTiers reads the stored records of the alembic-tiers fixture:
// what rests on an assumption of the inferred tier is stored as inferred, at
// the confidence of its evidence band, after the set's records were merged
// and ingested. A record a guard made, or whose set rests on an application
// condition, is marked whole; a fact a guard changed on another record is
// marked by itself.
func TestAlembicTiers(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/alembic-tiers")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	short := func(id string) string {
		kind, rest, _ := strings.Cut(id, ":")
		file, name, _ := strings.Cut(rest, "#")
		if kind == "migration" {
			return strings.TrimSuffix(path.Base(file), ".py")
		}
		return name
	}
	var edges, nodes []string
	for _, e := range snapshot.Edges {
		if !strings.HasPrefix(e.Source, "migration:") && !strings.HasPrefix(e.Source, "table:") && e.Kind != "foreign_key" {
			continue
		}
		edges = append(edges, fmt.Sprintf("%s %s -> %s: %s %v", e.Kind, short(e.Source), short(e.Target), e.Provenance, e.Confidence))
	}
	for _, n := range snapshot.Nodes {
		if n.Kind != "table" && n.Kind != "column" && n.Kind != "db_index" {
			continue
		}
		a := n.Attributes
		line := n.Kind + " " + n.QualifiedName
		if a["tier"] != nil {
			line += fmt.Sprintf(": %v %v, %v %v", a["tier"], a["assumes"], a["evidence"], a["adjudicated"])
		}
		if parts, ok := a["inferred_facts"].(map[string]any); ok {
			for _, fact := range slices.Sorted(maps.Keys(parts)) {
				p := parts[fact].(map[string]any)
				line += fmt.Sprintf("; %s %v, %v %v", fact, p["assumes"], p["evidence"], p["adjudicated"])
			}
		}
		nodes = append(nodes, line)
	}
	slices.Sort(edges)
	slices.Sort(nodes)
	want := `alters r1 -> p: inferred 0.3
alters r1 -> q: inferred 0.3
alters r1 -> t: inferred 0.3
alters r2 -> t: fact 1
contains a0 -> base: inferred 0.9
contains a0 -> item: inferred 0.9
contains base -> base.id: inferred 0.9
contains item -> item.base: inferred 0.9
contains item -> item.id: inferred 0.9
contains made -> made.id: inferred 0.3
contains made -> made.p: inferred 0.3
contains p -> p.id: fact 1
contains q -> q.id: fact 1
contains q -> q.ix_q_p: inferred 0.3
contains q -> q.p: fact 1
contains r0 -> p: fact 1
contains r0 -> q: fact 1
contains r0 -> t: fact 1
contains r1 -> made: inferred 0.3
contains t -> t.id: fact 1
contains t -> t.k: fact 1
contains t -> t.late: fact 1
contains t -> t.ref: fact 1
foreign_key item.base -> base.id: inferred 0.9
foreign_key made.p -> p.id: inferred 0.3
foreign_key q.p -> p.id: fact 1
foreign_key t.ref -> p.id: inferred 0.3`
	if got := strings.Join(edges, "\n"); got != want {
		t.Errorf("stored edges:\n%s\nwant:\n%s", got, want)
	}
	want = `column base.id: inferred [AL-A3], checked 93
column item.base: inferred [AL-A3], checked 93
column item.id: inferred [AL-A3], checked 93
column made.id: inferred [AL-A1], unchecked 2
column made.p: inferred [AL-A1], unchecked 2
column p.id
column q.id
column q.p
column t.id
column t.k; nullable [AL-A1], unchecked 2; unique [AL-A1], unchecked 2
column t.late
column t.ref; references [AL-A1], unchecked 2
db_index q.ix_q_p: inferred [AL-A1], unchecked 2
table base: inferred [AL-A3], checked 93
table item: inferred [AL-A3], checked 93
table made: inferred [AL-A1], unchecked 2
table p; columns [AL-A1], unchecked 2
table q; indexes [AL-A1], unchecked 2
table t; unique_keys [AL-A1], unchecked 2`
	if got := strings.Join(nodes, "\n"); got != want {
		t.Errorf("stored records:\n%s\nwant:\n%s", got, want)
	}
}
