package schema

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// describeAlembic prints what the pass emits for the sets of a root: per
// set its refusal or its tables with state, tier, columns (nullability,
// position, references, unknown facts), keys, indexes, foreign keys and the
// reasons.
func describeAlembic(t *testing.T, root string) string {
	t.Helper()
	in := alembicLinkInput(t, root)
	nodes, edges, diags := Link(in)
	bySet := map[string][]string{}
	add := func(file, format string, args ...any) {
		set := strings.SplitN(file, "/", 2)[0]
		bySet[set] = append(bySet[set], fmt.Sprintf(format, args...))
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.File != b.File || a.Kind != "column" || b.Kind != "column" {
			return a.File+"\x00"+a.QualifiedName < b.File+"\x00"+b.QualifiedName
		}
		return a.Identity < b.Identity
	})
	byID := map[string]string{}
	for _, n := range nodes {
		byID[n.Identity] = n.QualifiedName
	}
	seen := map[string]bool{}
	for _, n := range nodes {
		a := n.Attributes
		tier := ""
		if a["tier"] == "inferred" {
			tier = " inferred"
		}
		switch n.Kind {
		case "migration":
			set := strings.SplitN(n.File, "/", 2)[0]
			if seen[set] {
				continue
			}
			seen[set] = true
			var ids []string
			for _, x := range a["assumptions"].([]any) {
				ids = append(ids, x.(map[string]any)["id"].(string))
			}
			add(n.File, "set: assumptions %s; table list open: %v", strings.Join(ids, " "), a["table_list_open"])
		case "table":
			add(n.File, "table %s: %v%s, primary key %v, unique keys %v", n.QualifiedName, a["state"], tier, a["primary_key"], describeKeys(a["unique_keys"]))
			for _, r := range a["reasons"].([]any) {
				m := r.(map[string]any)
				add(n.File, "table %s: reason %v: %v", n.QualifiedName, m["row"], m["reason"])
			}
		case "column":
			ref := ""
			if m, ok := a["references"].(map[string]any); ok {
				ref = fmt.Sprintf(" -> %v%v", m["table"], m["columns"])
			}
			var unknown []string
			for _, u := range a["unknown_facts"].([]string) {
				if u != "default" && u != "generated" && u != "identity" && u != "type" {
					unknown = append(unknown, u)
				}
			}
			add(n.File, "column %s: position %v nullable %v%s%s unknown %v", n.QualifiedName, a["position"], a["nullable"], ref, tier, unknown)
		case "db_index":
			add(n.File, "index %s: name %v elements %v unique %v%s", n.QualifiedName, a["name"], a["elements"], a["unique"], tier)
		}
	}
	for _, e := range edges {
		if e.Kind == "foreign_key" {
			add(e.Evidence[0].File, "foreign key linked: %s", byID[e.Source]+" -> "+byID[e.Target])
		}
	}
	for _, d := range diags {
		if d.Code != "schema_model_migrations" {
			add(d.File, "%s: %s", d.Code, d.Message)
		}
	}
	var out strings.Builder
	for _, set := range slices.Sorted(mapsKeys(bySet)) {
		fmt.Fprintf(&out, "== %s\n", set)
		for _, l := range bySet[set] {
			fmt.Fprintln(&out, l)
		}
	}
	return out.String()
}

func describeKeys(v any) string {
	list, ok := v.([]any)
	if !ok {
		return "unknown"
	}
	var out []string
	for _, k := range list {
		m := k.(map[string]any)
		out = append(out, fmt.Sprintf("%v%v", m["constraint"], m["columns"]))
	}
	return "[" + strings.Join(out, " ") + "]"
}

// TestAlembicEdges compares the claims on the edge fixtures (one set per
// rule of ADR 0111 Revision 5) with their golden, and requires that every
// foreign key a record links has both ends among the records.
// GRAPHVEIN_UPDATE_ALEMBIC_EDGE=1 writes the golden for review.
func TestAlembicEdges(t *testing.T) {
	root := filepath.Join("testdata", "alembic-edge")
	got := describeAlembic(t, root)
	golden := filepath.Join("testdata", "alembic-edge.golden.txt")
	if os.Getenv("GRAPHVEIN_UPDATE_ALEMBIC_EDGE") != "" {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("claims differ from %s:\n%s", golden, got)
	}
	nodes, edges, _ := Link(alembicLinkInput(t, root))
	ids := map[string]bool{}
	for _, n := range nodes {
		ids[n.Identity] = true
	}
	for _, e := range edges {
		if e.Kind != "foreign_key" && e.Kind != "alters" {
			continue
		}
		if !ids[e.Source] || !ids[e.Target] {
			t.Errorf("%s edge %s -> %s: an end is not among the records", e.Kind, e.Source, e.Target)
		}
	}
}

// TestAlembicDroppedMember: a revision whose records the index refused
// refuses its set with that reason.
func TestAlembicDroppedMember(t *testing.T) {
	in := alembicLinkInput(t, filepath.Join("testdata", "alembic-edge"))
	const file = "target_lost/migrations/versions/r0.py"
	in.Dropped = func(f string) bool { return f == file }
	delete(in.Python, file)
	nodes, _, diags := Link(in)
	for _, n := range nodes {
		if strings.HasPrefix(n.File, "target_lost/") {
			t.Errorf("%s %s emitted for a set with an unread revision", n.Kind, n.QualifiedName)
		}
	}
	for _, d := range diags {
		if d.File == "target_lost/alembic.ini" {
			if want := file + ": the file's records failed validation"; d.Code != "schema_alembic_unread" || !strings.Contains(d.Message, want) {
				t.Errorf("diagnostic %s %q, want %q", d.Code, d.Message, want)
			}
			return
		}
	}
	t.Error("no diagnostic for the set")
}

// TestAlembicCodeFunctions keeps the functions left out of the audited
// pg_catalog list 1:1 with the contract page, and checks the rule on calls
// inside literal SQL.
func TestAlembicCodeFunctions(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "extract", "schema-alembic.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(page), "\nLeft out: ")
	list, _, _ := strings.Cut(rest, ".\n")
	var listed []string
	for _, n := range strings.Split(list, ",") {
		listed = append(listed, strings.Trim(strings.TrimSpace(n), "`"))
	}
	if !slices.Equal(listed, alembicCodeFunctions) {
		t.Errorf("page lists %v, Go %v", listed, alembicCodeFunctions)
	}
	for _, n := range alembicCodeFunctions {
		if _, ok := pgProcs[n]; !ok {
			t.Errorf("%s is not a pg_catalog function", n)
		}
	}
	for e, names := range alembicExtensionFunctions {
		row := "- `" + e + "`: `" + strings.Join(names, "`, `") + "`."
		if !strings.Contains(strings.Join(strings.Fields(string(page)), " "), row) {
			t.Errorf("page lacks %s", row)
		}
	}
	r := &alembicRun{functions: map[string]bool{"fill": true, "ddl": false, "digest": false}, extensions: []string{"pgcrypto"}}
	for sql, want := range map[string]string{
		"INSERT INTO t (a, b) VALUES (now(), lower('X')::varchar(3))":                  "",
		"INSERT INTO app.t AS x (a) SELECT count(*) FILTER (WHERE a IN (1, 2)) FROM u": "",
		"UPDATE t SET (a, b) = (coalesce(a, 0), gen_random_uuid())":                    "",
		"WITH q (a) AS (SELECT 1) SELECT row_number() OVER (PARTITION BY a) FROM q":    "",
		"SELECT pg_catalog.now(), fill(1), CAST(a AS numeric(4, 2)) FROM t":            "",
		"SELECT uuid_generate_v4()":                                                    "uuid_generate_v4",
		"SELECT partman.create_parent('public.t', 'ts')":                               "partman.create_parent",
		"SELECT ddl(), public.now()":                                                   "ddl public.now",
		"SELECT crypt('a', gen_salt('bf'))":                                            "",
		"SELECT digest('a', 'md5'), app.crypt('a', 'b')":                               "digest app.crypt",
		"SELECT \"Now\"()": "Now",
		"SELECT query_to_xml('SELECT 1', true, true, '')": "query_to_xml",
	} {
		statements, failure := lexStatements([]byte(sql))
		if failure != nil {
			t.Fatal(sql)
		}
		var got []string
		for _, c := range r.unauditedCalls(statements[0].tokens) {
			got = append(got, c.name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: unaudited %q, want %q", sql, got, want)
		}
	}
}
