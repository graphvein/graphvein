package sqlalchemy

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models/modeltest"
)

// catalogFile is one committed oracle catalog
// (scripts/oracle/sqlalchemy_catalog.sh): per fixture module and dialect,
// the tables create_all made.
type catalogFile struct {
	SQLAlchemy string `json:"sqlalchemy"`
	Modules    map[string]struct {
		// ImportError is set when importing the module failed (the
		// failure SA-P1 states).
		ImportError string `json:"import_error"`
		Catalog     map[string]struct {
			CreateError string                  `json:"create_error"`
			Tables      map[string]catalogTable `json:"tables"`
			Enums       []struct {
				Name   string   `json:"name"`
				Labels []string `json:"labels"`
			} `json:"enums"`
		} `json:"catalog"`
	} `json:"modules"`
}

type catalogTable struct {
	Columns map[string]struct {
		Type     string  `json:"type"`
		Nullable bool    `json:"nullable"`
		Default  *string `json:"default"`
	} `json:"columns"`
	PrimaryKey  []string `json:"primary_key"`
	ForeignKeys []struct {
		Columns  []string `json:"columns"`
		Table    string   `json:"table"`
		Referred []string `json:"referred"`
		OnDelete *string  `json:"ondelete"`
	} `json:"foreign_keys"`
	Indexes []struct {
		Name    *string  `json:"name"`
		Columns []string `json:"columns"`
		Unique  bool     `json:"unique"`
		// Partial is set for an index with a WHERE predicate (the
		// database's own catalog): it holds only for the rows the
		// predicate selects, so no claimed index or unique fact may
		// match it.
		Partial bool `json:"partial"`
	} `json:"indexes"`
	Uniques []struct {
		Name    *string  `json:"name"`
		Columns []string `json:"columns"`
	} `json:"unique_constraints"`
}

const oracleDir = "../../../../testdata/fixtures/sqlalchemy-models.oracle"

// oracleVersions are the SQLAlchemy releases whose catalogs are committed.
var oracleVersions = []string{"2.0.59", "2.1.10"}

// TestSQLAlchemyOracle links the oracle fixture pinned to each release and
// compares every claimed fact with the catalog create_all made on sqlite
// and postgresql (T101; ADR 0110): zero disagreements is the precision
// gate. Python-side defaults and CHECK constraints are not in the catalog
// and are verification mapped.
func TestSQLAlchemyOracle(t *testing.T) {
	for _, v := range oracleVersions {
		t.Run(v, func(t *testing.T) {
			data, err := os.ReadFile(oracleDir + "/catalog-" + v + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var cat catalogFile
			if err := json.Unmarshal(data, &cat); err != nil {
				t.Fatal(err)
			}
			src := dirSources(t, fixtureDir)
			src["requirements.txt"] = "SQLAlchemy==" + v + "\nFlask-SQLAlchemy==3.1.1\nFlask-Login==0.6.3\nSQLAlchemy-Utils==0.42.1\n"
			r := linkSources(t, src)
			modeltest.CheckClaims(t, r.Nodes, claimFacts)
			compared, problems := compareOracle(r.Nodes, r.Edges, cat)
			problems = append(problems, compareImportFailures(r, cat)...)
			for _, p := range problems {
				t.Error(p)
			}
			t.Logf("SQLAlchemy %s: %d facts compared, %d disagreements", v, compared, len(problems))
			if compared < 200 {
				t.Errorf("only %d facts compared", compared)
			}
		})
	}
}

// compareImportFailures compares SA-P1 with the oracle's imports: a
// module whose import failed must have an SA-P1 diagnostic and no table,
// and a module with an SA-P1 diagnostic must have failed to import (the
// fixture keeps each failing class in a module of its own).
func compareImportFailures(r Result, cat catalogFile) []string {
	var problems []string
	failed := map[string]bool{}
	for _, d := range r.Diagnostics {
		if d.Code == "schema_model_import_failure" {
			failed[strings.TrimSuffix(d.File, ".py")] = true
		}
	}
	tables := map[string]bool{}
	for _, n := range r.Nodes {
		if n.Kind == "table" {
			tables[strings.TrimSuffix(n.File, ".py")] = true
		}
	}
	for module, m := range cat.Modules {
		switch {
		case m.ImportError != "" && !failed[module]:
			problems = append(problems, fmt.Sprintf("%s: the import fails (%s) but no SA-P1 diagnostic", module, m.ImportError))
		case m.ImportError != "" && tables[module]:
			problems = append(problems, fmt.Sprintf("%s: the import fails (%s) but a table is claimed", module, m.ImportError))
		case m.ImportError == "" && failed[module]:
			problems = append(problems, fmt.Sprintf("%s: an SA-P1 diagnostic, but the module imports", module))
		}
	}
	return problems
}

var claimFacts = []string{"name", "type", "type_family", "length", "timezone", "precision", "scale", "nullable",
	"primary_key", "autoincrement", "index", "unique", "default", "server_default", "foreign_keys"}

// compareOracle compares the emitted tables with the catalogs; it returns
// the number of facts compared and the disagreements.
func compareOracle(nodes []contract.Node, edges []contract.Edge, cat catalogFile) (int, []string) {
	byID := map[string]contract.Node{}
	for _, n := range nodes {
		byID[n.Identity] = n
	}
	cols := map[string][]contract.Node{}
	for _, e := range edges {
		if e.Kind == "contains" {
			if c, ok := byID[e.Target]; ok && c.Kind == "column" {
				cols[e.Source] = append(cols[e.Source], c)
			}
		}
	}
	n, problems := 0, []string(nil)
	bad := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	for _, tn := range nodes {
		if tn.Kind != "table" {
			continue
		}
		module := strings.TrimSuffix(tn.File, ".py")
		mod, ok := cat.Modules[module]
		if !ok {
			bad("%s: module %s has no catalog", tn.Identity, module)
			continue
		}
		a := tn.Attributes
		for _, d := range Dialects {
			dc, ok := mod.Catalog[d]
			if ok && dc.CreateError != "" {
				// create_all fails on this dialect (a type without a
				// rendering there): the claims must leave that column's
				// type on the dialect unknown.
				acknowledged := false
				for _, c := range cols[tn.Identity] {
					if e := modeltest.DialectEntries(c)[d]; e != nil && e["type"] == nil && strings.Contains(dc.CreateError, "'"+c.Name+"'") {
						acknowledged = true
					}
				}
				n++
				if !acknowledged {
					bad("%s: %s: create_all fails (%s) but the type is claimed", tn.Identity, d, dc.CreateError)
				}
				continue
			}
			if !ok {
				bad("%s: %s: no catalog", tn.Identity, d)
				continue
			}
			ct, ok := dc.Tables[tn.Name]
			n++
			if !ok {
				bad("%s: %s: table %s missing", tn.Identity, d, tn.Name)
				continue
			}
			var names []string
			for _, c := range cols[tn.Identity] {
				names = append(names, c.Name)
			}
			sort.Strings(names)
			var want []string
			for c := range ct.Columns {
				want = append(want, c)
			}
			sort.Strings(want)
			if a["column_set"] == "complete" {
				n++
				if strings.Join(names, ",") != strings.Join(want, ",") {
					bad("%s: %s: columns %v, catalog %v", tn.Identity, d, names, want)
				}
			}
			if pk, ok := a["primary_key"].([]string); ok {
				n++
				got := append([]string(nil), pk...)
				sort.Strings(got)
				if strings.Join(got, ",") != strings.Join(ct.PrimaryKey, ",") {
					bad("%s: %s: primary key %v, catalog %v", tn.Identity, d, pk, ct.PrimaryKey)
				}
			}
			n += compareConstraints(tn, ct, d, bad)
			for _, c := range cols[tn.Identity] {
				n += compareColumn(tn, c, ct, d, bad)
			}
		}
	}
	return n, problems
}

// TestSQLAlchemyAssumedNames keeps the names SA-M10 cannot prove in the
// inferred tier: exactly the columns whose unread part may name them.
func TestSQLAlchemyAssumedNames(t *testing.T) {
	src := dirSources(t, fixtureDir)
	src["requirements.txt"] = "SQLAlchemy==2.0.59\nFlask-SQLAlchemy==3.1.1\nFlask-Login==0.6.3\nSQLAlchemy-Utils==0.42.1\n"
	r := linkSources(t, src)
	var got []string
	inferred := map[string]bool{}
	for _, n := range r.Nodes {
		if n.Kind == "column" && n.Attributes["tier"] == "inferred" {
			got = append(got, strings.TrimSuffix(n.File, ".py")+"."+n.QualifiedName)
			inferred[n.Identity] = true
		}
	}
	sort.Strings(got)
	want := "sa_m10_unread.Member.backup sa_m10_unread.Member.code sa_m10_unread.Member.lead_id sa_m10_unread.Member.slot sa_m10_unread.Team.id"
	if strings.Join(got, " ") != want {
		t.Errorf("inferred columns %v, want %s", got, want)
	}
	for _, e := range r.Edges {
		if touches := inferred[e.Source] || inferred[e.Target]; touches != (e.Provenance == "inferred") || touches && e.Confidence != 0.3 {
			t.Errorf("edge %s %s -> %s: %s %v", e.Kind, e.Source, e.Target, e.Provenance, e.Confidence)
		}
	}
}

func uniqueSets(ct catalogTable) map[string]bool {
	out := map[string]bool{}
	for _, u := range ct.Uniques {
		out[strings.Join(u.Columns, ",")] = true
	}
	for _, i := range ct.Indexes {
		if i.Unique && !i.Partial {
			out[strings.Join(i.Columns, ",")] = true
		}
	}
	return out
}

func compareConstraints(tn contract.Node, ct catalogTable, d string, bad func(string, ...any)) int {
	n := 0
	a := tn.Attributes
	uniques := uniqueSets(ct)
	if list, ok := a["unique_constraints"].([]map[string]any); ok {
		for _, u := range list {
			n++
			cols, _ := u["columns"].([]string)
			if !uniques[strings.Join(cols, ",")] {
				bad("%s: %s: unique %v missing", tn.Identity, d, cols)
			}
		}
	}
	if list, ok := a["indexes"].([]map[string]any); ok {
		for _, ix := range list {
			n++
			cols, _ := ix["columns"].([]string)
			found := false
			for _, ci := range ct.Indexes {
				if !ci.Partial && strings.Join(ci.Columns, ",") == strings.Join(cols, ",") && ci.Unique == (ix["unique"] == true) && (ix["name"] == nil || ci.Name != nil && *ci.Name == ix["name"]) {
					found = true
				}
			}
			if !found {
				bad("%s: %s: index %v missing", tn.Identity, d, ix)
			}
		}
	}
	return n
}

func compareColumn(tn contract.Node, c contract.Node, ct catalogTable, d string, bad func(string, ...any)) int {
	a := c.Attributes
	if a["state"] != "read" {
		return 0
	}
	cc, ok := ct.Columns[c.Name]
	if !ok && a["tier"] == "inferred" {
		// The name rests on SA-V7; the fixture sa_m10_unread holds a helper
		// that breaks it (the column is legacy_backup).
		return 0
	}
	if !ok {
		bad("%s: %s: column missing", c.Identity, d)
		return 1
	}
	n := 1
	entry := modeltest.DialectEntries(c)[d]
	if v, ok := entry["type"].(string); ok {
		n++
		if !strings.EqualFold(v, cc.Type) {
			bad("%s: %s: type %q, catalog %q", c.Identity, d, v, cc.Type)
		}
	}
	if v, ok := entry["server_default"].(bool); ok {
		n++
		if v != (cc.Default != nil) {
			bad("%s: %s: server_default %v, catalog default %v", c.Identity, d, v, cc.Default)
		}
	}
	if v, ok := a["nullable"].(bool); ok {
		n++
		if v != cc.Nullable {
			bad("%s: %s: nullable %v, catalog %v", c.Identity, d, v, cc.Nullable)
		}
	}
	if v, ok := entry["nullable"].(bool); ok {
		n++
		if v != cc.Nullable {
			bad("%s: %s: nullable (per dialect) %v, catalog %v", c.Identity, d, v, cc.Nullable)
		}
	}
	if v, ok := a["unique"].(bool); ok {
		n++
		if v != uniqueSets(ct)[c.Name] {
			bad("%s: %s: unique %v, catalog %v", c.Identity, d, v, !v)
		}
	}
	if v, ok := a["index"].(bool); ok {
		n++
		has := false
		for _, i := range ct.Indexes {
			if len(i.Columns) == 1 && i.Columns[0] == c.Name {
				named := false
				for _, u := range ct.Uniques {
					named = named || u.Name != nil && i.Name != nil && *u.Name == *i.Name
				}
				has = has || !named
			}
		}
		if v != has {
			bad("%s: %s: index %v, catalog %v", c.Identity, d, v, has)
		}
	}
	if list, ok := a["foreign_keys"].([]map[string]any); ok {
		for _, fk := range list {
			n++
			local := []string{c.Name}
			ref := []string{fk["column"].(string)}
			if lc, ok := fk["local_columns"].([]string); ok {
				local, ref = lc, fk["columns"].([]string)
			}
			found := false
			for _, cf := range ct.ForeignKeys {
				if strings.Join(cf.Columns, ",") == strings.Join(local, ",") && cf.Table == fk["table"] && strings.Join(cf.Referred, ",") == strings.Join(ref, ",") {
					found = true
					if od, ok := fk["on_delete"].(string); ok && (cf.OnDelete == nil || *cf.OnDelete != od) {
						bad("%s: %s: on_delete %v, catalog %v", c.Identity, d, od, cf.OnDelete)
					}
					if fk["on_delete"] == nil && cf.OnDelete != nil {
						bad("%s: %s: on_delete none, catalog %v", c.Identity, d, *cf.OnDelete)
					}
				}
			}
			if !found {
				bad("%s: %s: foreign key %v missing", c.Identity, d, fk)
			}
		}
		if tn.Attributes["constraint_set"] == "complete" {
			for _, cf := range ct.ForeignKeys {
				for _, lc := range cf.Columns {
					if lc == c.Name && len(list) == 0 {
						bad("%s: %s: catalog foreign key %v not claimed", c.Identity, d, cf)
					}
				}
			}
		}
	}
	return n
}
