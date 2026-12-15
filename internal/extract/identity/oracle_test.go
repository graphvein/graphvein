package identity_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
)

// oracleCase is one Compose project of the environment oracle: its files
// and the shell environment Compose runs with.
type oracleCase struct {
	Name  string            `json:"name"`
	Dir   string            `json:"dir"`
	Files []string          `json:"files"`
	Shell map[string]string `json:"shell"`
	// Contents are the project's files (not written to the manifest).
	Contents map[string]string `json:"-"`
	// Want is the value of VALUE in service webapp that the Compose
	// documentation gives (the precedence table and examples), "" when
	// not checked; "<unset>" for an unset key.
	Want string `json:"-"`
}

func svc(body string) string { return "services:\n  webapp:\n    image: webapp\n" + body }

// precedenceCases are the 16 documented cases of the Compose precedence
// audit (the precedence table rows 1, 2, 3, 8, 9, 10, 11, the simple
// example, env_file order, optional files, interpolation from .env and
// the shell, single quotes, the :- and - defaults) and the reader's own
// cases (override merge, the other modifiers, dotenv syntax, lookup
// order inside env files, a required variable missing).
var precedenceCases = []oracleCase{
	{Name: "row1", Contents: map[string]string{"compose.yaml": svc(""), ".env": "VALUE=1.3\n"}, Shell: map[string]string{"VALUE": "1.4"}, Want: "<unset>"},
	{Name: "row2", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"), "webapp.env": "VALUE=1.6\n"}, Shell: map[string]string{"VALUE": "1.4"}, Want: "1.6"},
	{Name: "row3", Contents: map[string]string{"compose.yaml": svc("    environment: [VALUE=1.7]\n")}, Shell: map[string]string{"VALUE": "1.4"}, Want: "1.7"},
	{Name: "row8", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"), "webapp.env": "VALUE\n", ".env": "VALUE=1.3\n"}, Shell: map[string]string{"VALUE": "1.4"}, Want: "1.3"},
	{Name: "row9", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"), "webapp.env": "VALUE\n", ".env": "VALUE=1.3\n"}, Want: "1.3"},
	{Name: "row10", Contents: map[string]string{"compose.yaml": svc("    environment: [VALUE]\n"), ".env": "VALUE=1.3\n"}, Shell: map[string]string{"VALUE": "1.4"}, Want: "1.3"},
	{Name: "row11", Contents: map[string]string{"compose.yaml": svc("    environment: [VALUE]\n"), ".env": "VALUE=1.3\n"}, Want: "1.3"},
	{Name: "simple", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n    environment: [VALUE=production]\n"), "webapp.env": "VALUE=test\n"}, Want: "production"},
	{Name: "env_file order", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env, second.env]\n"), "webapp.env": "VALUE=first\n", "second.env": "VALUE=second\n"}, Want: "second"},
	{Name: "optional missing", Contents: map[string]string{"compose.yaml": svc("    env_file:\n      - path: missing.env\n        required: false\n")}, Want: "<unset>"},
	{Name: "interpolated from .env", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=http://${HOST}:8080\"\n"), ".env": "HOST=user\n"}, Want: "http://user:8080"},
	{Name: "interpolated, shell over .env", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=http://${HOST}:8080\"\n"), ".env": "HOST=user\n"}, Shell: map[string]string{"HOST": "cart"}, Want: "http://user:8080"},
	{Name: "env_file interpolated", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"), "webapp.env": "VALUE=http://${HOST}:8080\n", ".env": "HOST=user\n"}, Want: "http://user:8080"},
	{Name: "env_file single quotes", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"), "webapp.env": "VALUE='http://${HOST}:8080'\n", ".env": "HOST=user\n"}, Want: "http://${HOST}:8080"},
	{Name: "default when unset", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=http://${H:-catalogue}:8080\"\n")}, Want: "http://catalogue:8080"},
	{Name: "default when empty", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=http://${H-catalogue}:8080\"\n"), ".env": "H=\n"}, Want: "http://:8080"},
	{Name: "override merge", Contents: map[string]string{"compose.yaml": svc("    environment: [VALUE=base, A=1]\n    env_file: [a.env]\n"),
		"compose.override.yaml": "services:\n  webapp:\n    environment: [VALUE=override]\n    env_file: [b.env]\n", "a.env": "B=a\nC=a\n", "b.env": "C=b\n"}, Want: "override"},
	{Name: "modifiers", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=${S:+alt}-${U+alt}-${U:-${S}x}-$$LIT\"\n"), ".env": "S=set\n"}, Want: "alt--setx-$LIT"},
	{Name: "dotenv syntax", Contents: map[string]string{"compose.yaml": svc("    env_file: [webapp.env]\n"),
		"webapp.env": "# comment\nexport A=1\nB: two\nC = spaced   # comment\nD=\"tab\\there \\$x\"\nE='multi\nline'\nF=a#b\nVALUE=${A}-${B}\n"}, Want: "1-two"},
	{Name: "env_file lookup order", Contents: map[string]string{"compose.yaml": svc("    environment: [E=from-environment, VALUE]\n    env_file: [webapp.env]\n"),
		"webapp.env": "VALUE=${E}\nX=${VALUE}+${P}\n", ".env": "P=project\n"}, Want: "<nil>"},
	{Name: "env_file earlier key", Contents: map[string]string{"compose.yaml": svc("    env_file: [a.env, b.env]\n"), "a.env": "H=user\n", "b.env": "VALUE=http://${H}\n"}, Want: "http://user"},
	{Name: "dotenv earlier key", Contents: map[string]string{"compose.yaml": svc("    environment:\n      - \"VALUE=${URL}\"\n"), ".env": "H=user\nURL=http://${H}:80\n"}, Want: "http://user:80"},
	{Name: "required missing", Contents: map[string]string{"compose.yaml": svc("    environment: [\"VALUE=${R:?set R}\"]\n")}, Want: "<error>"},
}

// fixtureCases are the outbound-identity fixture's Compose projects, as
// the oracle can load them: with ratings/.env written from its template
// (what the example evaluation reads) and geo's env_file of format raw
// left out (compose-go registers no raw format; the reader refuses it).
func fixtureCases(t *testing.T, root string) []oracleCase {
	t.Helper()
	tmpl, err := os.ReadFile(filepath.Join(root, "ratings/.env.example"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ratings/.env"), tmpl, 0o644); err != nil {
		t.Fatal(err)
	}
	compose, err := os.ReadFile(filepath.Join(root, "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(compose), "    env_file:\n      - path: geo/geo.env\n        format: raw\n", "", 1)
	if text == string(compose) {
		t.Fatal("fixture: geo env_file not found")
	}
	if err := os.WriteFile(filepath.Join(root, "compose.yml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return []oracleCase{
		{Name: "fixture compose.yml", Dir: root, Files: []string{"compose.yml"}, Shell: map[string]string{"SHIPPING_HOST": "other", "DISPATCH_URL": "http://other"}},
		{Name: "fixture compose.second.yml", Dir: root, Files: []string{"compose.second.yml"}},
		{Name: "fixture compose.broken.yml", Dir: root, Files: []string{"compose.broken.yml"}},
	}
}

type oracleRun struct {
	Error    string                        `json:"error"`
	Services map[string]map[string]*string `json:"services"`
}

// TestComposeEnvOracle writes the oracle cases (GRAPHVEIN_COMPOSE_ENV_WRITE)
// and compares the reader's resolved environment with compose-go's
// (GRAPHVEIN_COMPOSE_ENV_ORACLE, from scripts/oracle/compose_env.sh): every
// key of every service must have the value compose-go gives without a
// shell environment; where the case's shell changes a value, the reader
// must mark it as depending on the shell (a variable from `.env`, SI-V8,
// or one no file sets). The documented cases must also give the
// documented value. Without the variables it checks the documented
// values only. Opt-in, never in CI.
func TestComposeEnvOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_COMPOSE_ENV_WRITE")
	scratch := dir
	if scratch == "" {
		scratch = t.TempDir()
	}
	var cases []oracleCase
	for i, c := range precedenceCases {
		c.Dir = filepath.Join(scratch, fmt.Sprintf("case%02d", i))
		if err := os.MkdirAll(c.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		var names []string
		for name, content := range c.Contents {
			if err := os.WriteFile(filepath.Join(c.Dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(name, "compose") {
				names = append(names, name)
			}
		}
		// The default file first, then its override, as Compose loads them.
		sort.Slice(names, func(i, j int) bool { return len(names[i]) < len(names[j]) })
		c.Files = names
		cases = append(cases, c)
	}
	// The fixture copy: restored names and the local file.
	src := restoreFixture(t)
	fixtureRoot := filepath.Join(scratch, "fixture")
	if err := os.RemoveAll(fixtureRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(fixtureRoot, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	cases = append(cases, fixtureCases(t, fixtureRoot)...)
	if dir != "" {
		data, _ := json.MarshalIndent(cases, "", " ")
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var oracle map[string]map[string]oracleRun
	if file := os.Getenv("GRAPHVEIN_COMPOSE_ENV_ORACLE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &oracle); err != nil {
			t.Fatal(err)
		}
	}
	compared, agreed := 0, 0
	for _, c := range cases {
		sources, local := readRepo(t, c.Dir)
		mine := identity.RawEnvironment(sources, local)[c.Files[0]]
		if c.Want != "" {
			v, ok := mine["webapp"]["VALUE"]
			got := v.Text
			switch {
			case !ok:
				got = "<unset>"
			case v.Failed:
				got = "<error>"
			case !v.Set:
				got = "<nil>"
			}
			if got != c.Want {
				t.Errorf("%s: VALUE %q, documented %q", c.Name, got, c.Want)
			}
		}
		if oracle == nil {
			continue
		}
		runs, ok := oracle[c.Name]
		if !ok {
			t.Errorf("%s: no oracle result", c.Name)
			continue
		}
		compared++
		if ok := compareRun(t, c, mine, runs["noshell"], runs["shell"]); ok {
			agreed++
		}
	}
	if oracle != nil {
		t.Logf("compose-go oracle: %d of %d projects agree", agreed, compared)
	}
}

// compareRun compares one project; it reports whether every key agrees.
func compareRun(t *testing.T, c oracleCase, mine map[string]map[string]identity.RawValue, noshell, shell oracleRun) bool {
	t.Helper()
	ok := true
	if noshell.Error != "" {
		failed := mine == nil
		for _, env := range mine {
			for _, v := range env {
				failed = failed || v.Failed
			}
		}
		if !failed {
			t.Errorf("%s: compose-go refuses the project (%s); the reader does not", c.Name, noshell.Error)
			return false
		}
		return true
	}
	for name, want := range noshell.Services {
		got := mine[name]
		for k, w := range want {
			g, present := got[k]
			switch {
			case !present:
				t.Errorf("%s: %s.%s: compose-go sets it, the reader does not", c.Name, name, k)
				ok = false
			case w == nil && g.Set:
				t.Errorf("%s: %s.%s: compose-go has no value, the reader %q", c.Name, name, k, g.Text)
				ok = false
			case w != nil && (!g.Set || g.Text != *w):
				t.Errorf("%s: %s.%s: compose-go %q, the reader %q (set %v)", c.Name, name, k, *w, g.Text, g.Set)
				ok = false
			}
			if s, has := shell.Services[name][k]; has && !equalPtr(s, w) && len(g.Shell) == 0 && g.Dotenv == "" {
				t.Errorf("%s: %s.%s: the shell changes it, the reader does not mark it", c.Name, name, k)
				ok = false
			}
		}
		for k := range got {
			if _, has := want[k]; !has {
				t.Errorf("%s: %s.%s: the reader sets it, compose-go does not", c.Name, name, k)
				ok = false
			}
		}
	}
	return ok
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
