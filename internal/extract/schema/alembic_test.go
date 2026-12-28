package schema

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// alembicInput reads every file under root as the scanner would retain it
// and extracts the Python facts of the .py files.
func alembicInput(t testing.TB, root string) (map[string][]byte, map[string]*facts.PythonFacts) {
	t.Helper()
	in := alembicFiles(t, root, false)
	return in.Sources, in.Python
}

// alembicLinkInput is alembicInput over every .py file under root, with the
// module resolver the index passes (the guard helpers of row AL-C2 live in
// other modules).
func alembicLinkInput(t testing.TB, root string) Input {
	t.Helper()
	return alembicFiles(t, root, true)
}

func alembicFiles(t testing.TB, root string, all bool) Input {
	t.Helper()
	sources := map[string][]byte{}
	var paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == ".git" || name == "node_modules" || name == ".venv" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sources[rel] = raw
		if strings.HasSuffix(rel, ".py") && (all || path.Base(path.Dir(rel)) == "versions" || path.Base(rel) == "env.py") {
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	py := map[string]*facts.PythonFacts{}
	files := map[string]facts.Facts{}
	jobs := make([]parse.Job, len(paths))
	for i, file := range paths {
		jobs[i] = parse.Job{Language: "python", Source: sources[file]}
	}
	err = parse.Consume(context.Background(), jobs, parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}, func(i int, r parse.Result) {
		if r.Err != nil || r.Root == nil {
			t.Fatalf("%s: %v", paths[i], r.Err)
		}
		f := python.Extract(paths[i], sources[paths[i]], r.Root)
		py[paths[i]] = f.Python
		files[paths[i]] = f
	})
	if err != nil {
		t.Fatal(err)
	}
	in := Input{Sources: sources, Python: py, Root: root}
	if all {
		in.PyModules = python.NewModuleResolver(files, sources)
	}
	return in
}

func listUnder(root string) func(string) ([]string, error) {
	return func(dir string) ([]string, error) {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			return nil, err
		}
		var out []string
		for _, e := range entries {
			if !e.IsDir() {
				out = append(out, e.Name())
			}
		}
		return out, nil
	}
}

// describeSet prints a set's discovery and order compactly.
func describeSet(s *alembicSet) string {
	if s.refusal != "" {
		return fmt.Sprintf("%s -> %s refused %s: %s", s.ini, s.dir, s.refusalRow, s.refusal)
	}
	var order []string
	for _, r := range s.order {
		item := r.id
		if r.parallel {
			item += "~"
		}
		order = append(order, item)
	}
	return fmt.Sprintf("%s -> %s flask=%v heads=%d order=%s", s.ini, s.versions, s.flaskMigrate, s.heads, strings.Join(order, ","))
}

func TestAlembicDiscoveryFixtures(t *testing.T) {
	root := filepath.Join("testdata", "alembic")
	sources, py := alembicInput(t, root)
	var got []string
	for _, s := range alembicDiscover(sources, py, nil, listUnder(root)) {
		got = append(got, describeSet(s))
	}
	want := []string{
		"branches/alembic.ini -> branches/db/versions flask=false heads=1 order=r0,r1~,r2~,r3,r4",
		"flask/migrations/alembic.ini -> flask/migrations/versions flask=true heads=1 order=f1,f2",
		"guards/alembic.ini -> guards/alembic/versions flask=false heads=1 order=g1,g2,g3,g4,g5",
		"linear/alembic.ini -> linear/migrations/versions flask=false heads=1 order=1111aaaa,2222bbbb,3333cccc",
		"loops/alembic.ini -> loops/alembic/versions flask=false heads=1 order=l1,l2,l3",
		"ops/alembic.ini -> ops/alembic/versions flask=false heads=1 order=o1,o2,o3",
		"pgscope/alembic.ini -> pgscope/migrations/versions flask=false heads=1 order=q1,q2",
		"scope/alembic.ini -> scope/migrations/versions flask=false heads=1 order=sc1,sc2,sc3,sc4,sc5,sc7,sc8,sc9",
		"session/alembic.ini -> session/migrations/versions flask=false heads=1 order=p1,p2,p3",
		"sql/alembic.ini -> sql/migrations/versions flask=false heads=1 order=s1,s2",
		"unknown/alembic.ini -> unknown/migrations/versions flask=false heads=1 order=u1,u2",
		"utils/alembic.ini -> utils/migrations/versions flask=false heads=1 order=e1,e2",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sets:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAlembicDiscoveryRefusals checks every AL-K1 refusal branch.
func TestAlembicDiscoveryRefusals(t *testing.T) {
	rev := func(id, down string) string {
		return "from alembic import op\nrevision = " + id + "\ndown_revision = " + down + "\ndef upgrade():\n    pass\n"
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"package resource", map[string]string{"alembic.ini": "[alembic]\nscript_location = myapp:migrations\n"}, "package resource"},
		{"other interpolation", map[string]string{"alembic.ini": "[alembic]\nscript_location = %(base)s/m\n"}, "interpolation"},
		{"outside", map[string]string{"a/alembic.ini": "[alembic]\nscript_location = ../../m\n"}, "outside the repository"},
		{"version_locations", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\nversion_locations = m/v1 m/v2\n"}, "version_locations"},
		{"recursive", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\nrecursive_version_locations = true\n"}, "recursive_version_locations"},
		{"non-literal revision", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("make_id()", "None")}, "revision is not a literal string"},
		{"non-literal down", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "PARENT")}, "down_revision is not None"},
		{"twice: the last binding wins", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "None") + "revision = 'b'\n"}, "order=b"},
		{"conditional after", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "None") + "try:\n    revision = 'b'\nexcept Exception:\n    pass\n"}, "inside a compound statement"},
		{"conditional", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": "from alembic import op\nimport os\nif os.environ:\n    revision = 'a'\ndown_revision = None\n"}, "inside a compound statement"},
		{"no revision", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": "import os\n"}, "no Alembic payload"},
		{"depends_on", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "None") + "depends_on = 'x'\n"}, "depends_on"},
		{"duplicate", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "None"), "m/versions/b.py": rev("'a'", "None")}, "bound by both"},
		{"missing parent", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "'zz'")}, "AL-P1: m/versions/a.py names down_revision zz"},
		{"cycle", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "m/versions/a.py": rev("'a'", "'b'"), "m/versions/b.py": rev("'b'", "'a'")}, "AL-P1: the revisions form a cycle"},
		{"two inis", map[string]string{"alembic.ini": "[alembic]\nscript_location = m\n", "x/alembic.ini": "[alembic]\nscript_location = %(here)s/../m\n"}, "also declared by another alembic.ini"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			sources, py := alembicInput(t, dir)
			sets := alembicDiscover(sources, py, nil, nil)
			var all []string
			for _, s := range sets {
				all = append(all, describeSet(s))
			}
			if !strings.Contains(strings.Join(all, "\n"), tc.want) {
				t.Errorf("got:\n%s\nwant a set containing %q", strings.Join(all, "\n"), tc.want)
			}
		})
	}
}

// TestAlembicUnreadableMember: a revision file on disk that the scanner did
// not retain makes the set's order unknown.
func TestAlembicUnreadableMember(t *testing.T) {
	root := filepath.Join("testdata", "alembic")
	sources, py := alembicInput(t, root)
	delete(sources, "flask/migrations/versions/f2_users_email.py")
	for _, s := range alembicDiscover(sources, py, nil, listUnder(root)) {
		if s.ini == "flask/migrations/alembic.ini" && !strings.Contains(s.refusal, "f2_users_email.py") {
			t.Errorf("unreadable member not reported: %s", describeSet(s))
		}
	}
}

func TestIniSection(t *testing.T) {
	src := "[other]\nscript_location = no\n[alembic]\n# comment\nScript_Location: %(here)s/m\nmulti = a\n  b\n; c\nflag=on\n"
	got, ok := iniSection([]byte(src), "alembic")
	want := map[string]string{"script_location": "%(here)s/m", "multi": "a\nb", "flag": "on"}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v %v, want %v", got, ok, want)
	}
	if v, ok := iniValue("%(here)s/a%%b", "/x"); !ok || v != "/x/a%b" {
		t.Errorf("iniValue: %q %v", v, ok)
	}
}

// TestAlembicCorpusSets reads the sets of the Alembic corpora named in
// GRAPHVEIN_ALEMBIC_CORPORA (name=dir pairs separated by commas) and prints
// their discovery and DAG shape; it is a measurement aid, skipped otherwise.
func TestAlembicCorpusSets(t *testing.T) {
	spec := os.Getenv("GRAPHVEIN_ALEMBIC_CORPORA")
	if spec == "" {
		t.Skip("GRAPHVEIN_ALEMBIC_CORPORA not set")
	}
	for _, pair := range strings.Split(spec, ",") {
		name, dir, _ := strings.Cut(pair, "=")
		sources, py := alembicInput(t, dir)
		for _, s := range alembicDiscover(sources, py, nil, listUnder(dir)) {
			parallel := 0
			for _, r := range s.order {
				if r.parallel {
					parallel++
				}
			}
			t.Logf("%s: %s revisions=%d heads=%d parallel=%d refusal=%q", name, s.ini, len(s.revisions), s.heads, parallel, s.refusal)
		}
	}
}

// alembicOracleDump mirrors scripts/oracle/alembic/run.py's output.
type alembicOracleDump struct {
	Alembic string `json:"alembic"`
	Sets    map[string]struct {
		VersionTable string               `json:"version_table"`
		SQLite       *alembicOracleResult `json:"sqlite"`
		Postgres     *alembicOracleResult `json:"postgresql"`
	} `json:"sets"`
}

type alembicOracleResult struct {
	Applied []struct {
		Revision string `json:"revision"`
	} `json:"applied"`
	Error *string `json:"error"`
}

// TestAlembicOracle compares the claimed revision order of the fixture sets
// with the order Alembic applied them (dumps of scripts/oracle/alembic/run.py
// named in GRAPHVEIN_ALEMBIC_ORACLE, comma-separated): every applied order
// must follow the graph, and every revision with a fixed position must be
// applied at it. A set that fails part-way is compared on the applied
// prefix. Any disagreement is a precision stop.
func TestAlembicOracle(t *testing.T) {
	spec := os.Getenv("GRAPHVEIN_ALEMBIC_ORACLE")
	if spec == "" {
		t.Skip("GRAPHVEIN_ALEMBIC_ORACLE not set")
	}
	claimed := map[string]*alembicSet{}
	for _, root := range []string{filepath.Join("testdata", "alembic"), filepath.Join("testdata", "alembic-edge")} {
		sources, py := alembicInput(t, root)
		if strings.HasSuffix(root, "-edge") {
			in := alembicLinkInput(t, root)
			sources, py = in.Sources, in.Python
		}
		for _, s := range alembicDiscover(sources, py, nil, listUnder(root)) {
			claimed[s.ini] = s
		}
	}
	// Sets the pass refuses on purpose (the edge golden has their reasons).
	refused := map[string]bool{"revision_rebound/alembic.ini": true, "globals_module/alembic.ini": true, "pin_old/alembic.ini": true}
	compared := 0
	for _, file := range strings.Split(spec, ",") {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var dump alembicOracleDump
		if err := json.Unmarshal(raw, &dump); err != nil {
			t.Fatal(err)
		}
		for ini, entry := range dump.Sets {
			set := claimed[ini]
			if (refused[ini] || strings.HasPrefix(ini, "pin_")) && set != nil && set.refusal != "" {
				continue
			}
			if set == nil || set.refusal != "" {
				t.Errorf("%s (alembic %s): the oracle ran a set the pass does not order", ini, dump.Alembic)
				continue
			}
			for dialect, result := range map[string]*alembicOracleResult{"sqlite": entry.SQLite, "postgresql": entry.Postgres} {
				if result == nil {
					continue
				}
				byID := map[string]*alembicRevision{}
				for _, r := range set.order {
					byID[r.id] = r
				}
				at := map[string]int{}
				for i, a := range result.Applied {
					r := byID[a.Revision]
					if r == nil {
						t.Errorf("%s %s %s: applied revision %s is not claimed", dump.Alembic, ini, dialect, a.Revision)
						continue
					}
					at[a.Revision] = i
					for _, p := range r.parents {
						if j, ok := at[p]; !ok || j >= i {
							t.Errorf("%s %s %s: %s applied before its parent %s", dump.Alembic, ini, dialect, a.Revision, p)
						}
					}
					if !r.parallel && r.position != i {
						t.Errorf("%s %s %s: %s applied at %d, claimed fixed at %d", dump.Alembic, ini, dialect, a.Revision, i, r.position)
					}
					compared++
				}
				if result.Error == nil && len(result.Applied) != len(set.order) {
					t.Errorf("%s %s %s: %d revisions applied, %d claimed", dump.Alembic, ini, dialect, len(result.Applied), len(set.order))
				}
				if result.Error != nil {
					t.Logf("%s %s %s: alembic stopped after %d revisions: %s", dump.Alembic, ini, dialect, len(result.Applied), *result.Error)
				}
			}
		}
	}
	t.Logf("compared %d applied revisions", compared)
}
