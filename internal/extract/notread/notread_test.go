package notread_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const (
	fixture   = "../../../testdata/fixtures/frameworks-not-read"
	fixtures  = "../../../testdata/fixtures"
	forms     = "../../../testdata/fixtures/frameworks-not-read-forms"
	tablePath = "../../../docs/extract/frameworks-not-read.md"
)

// tableRows returns the cells of every row of the table under heading
// whose first cell starts with prefix.
func tableRows(t *testing.T, heading, prefix string) [][]string {
	t.Helper()
	data, err := os.ReadFile(tablePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## "+heading+"\n")
	if start < 0 {
		t.Fatalf("no section %q", heading)
	}
	var rows [][]string
	for _, line := range strings.Split(text[start+1:], "\n")[1:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if !strings.HasPrefix(line, "| "+prefix) {
			continue
		}
		var cells []string
		for _, c := range strings.Split(strings.Trim(line, "|"), "|") {
			cells = append(cells, strings.Trim(strings.TrimSpace(c), "`"))
		}
		rows = append(rows, cells)
	}
	return rows
}

// TestNotReadContract keeps the code tables equal to the claim table (the
// manifest forms, the framework table and the read list) and checks that
// no framework of the table is one Graphvein reads.
func TestNotReadContract(t *testing.T) {
	var docForms, codeForms []string
	for _, r := range tableRows(t, "Manifest forms", "FN-") {
		docForms = append(docForms, r[0]+" "+r[1])
	}
	for _, f := range notread.Forms {
		codeForms = append(codeForms, f.ID+" "+strings.Trim(f.Manifest, "`"))
	}
	// The table writes the manifest with code marks; compare the names.
	for i := range docForms {
		docForms[i] = strings.ReplaceAll(strings.ReplaceAll(strings.SplitN(docForms[i], " (a JSON object)", 2)[0], "a file named ", ""), "`", "")
	}
	if !reflect.DeepEqual(docForms, codeForms) {
		t.Errorf("forms: table %v, code %v", docForms, codeForms)
	}
	var docFrameworks, codeFrameworks [][]string
	docFrameworks = tableRows(t, "Framework table", "FN-F")
	for _, f := range notread.Frameworks {
		codeFrameworks = append(codeFrameworks, []string{f.ID, f.Ecosystem, f.Package, f.Label, f.Area})
	}
	if !reflect.DeepEqual(docFrameworks, codeFrameworks) {
		t.Errorf("framework table and code differ:\ntable %v\ncode  %v", docFrameworks, codeFrameworks)
	}
	docRead := map[string][]string{}
	for _, r := range tableRows(t, "Read list (excluded)", "") {
		if r[0] == "Ecosystem" || strings.HasPrefix(r[0], "---") {
			continue
		}
		for _, p := range strings.Split(r[1], ",") {
			docRead[r[0]] = append(docRead[r[0]], strings.Trim(strings.TrimSpace(p), "`"))
		}
	}
	if !reflect.DeepEqual(docRead, notread.Read) {
		t.Errorf("read list: table %v, code %v", docRead, notread.Read)
	}
	areas := map[string]bool{}
	for _, a := range notread.Areas {
		areas[a] = true
	}
	ids := map[string]bool{}
	packages := map[string]bool{}
	for _, f := range notread.Frameworks {
		if ids[f.ID] || packages[f.Ecosystem+" "+f.Package] {
			t.Errorf("row %s repeats an id or a package", f.ID)
		}
		ids[f.ID], packages[f.Ecosystem+" "+f.Package] = true, true
		if !areas[f.Area] || f.Label == "" {
			t.Errorf("row %s: area %q label %q", f.ID, f.Area, f.Label)
		}
		for _, r := range notread.Read[f.Ecosystem] {
			if r == f.Package {
				t.Errorf("row %s: %s is read by Graphvein", f.ID, f.Package)
			}
		}
	}
	// Every row is matched by a manifest of its ecosystem that declares
	// only its package, and its message names the area in words.
	for _, f := range notread.Frameworks {
		var file, source string
		switch f.Ecosystem {
		case "npm":
			file, source = "package.json", `{"dependencies":{`+quotedKeys([]string{f.Package})+`}}`
		case "python":
			file, source = "requirements.txt", f.Package+"\n"
		case "go":
			file, source = "go.mod", "module m\nrequire (\n"+goLines([]string{f.Package})+")\n"
		case "cargo":
			file, source = "Cargo.toml", "[package]\nname = \"x\"\n[dependencies]\n"+cargoLines([]string{f.Package})
		}
		diags, entries := notread.Link(map[string][]byte{file: []byte(source)})
		if len(diags) != 1 || len(entries[file]) != 1 || entries[file][0].Package != f.Package {
			t.Errorf("row %s: a manifest declaring only %s gives %v", f.ID, f.Package, entries)
			continue
		}
		if want := "(" + f.Label + ", "; !strings.Contains(diags[0].Message, want) || strings.Contains(diags[0].Message, ", )") {
			t.Errorf("row %s: message %q", f.ID, diags[0].Message)
		}
	}
	// A read package is never matched, whatever its spelling rule.
	for eco, list := range notread.Read {
		var sources = map[string][]byte{}
		switch eco {
		case "npm":
			sources["package.json"] = []byte(`{"dependencies":{` + quotedKeys(list) + `}}`)
		case "python":
			sources["requirements.txt"] = []byte(strings.Join(list, "\n"))
		case "go":
			sources["go.mod"] = []byte("module m\nrequire (\n" + goLines(list) + ")\n")
		case "cargo":
			sources["Cargo.toml"] = []byte("[package]\nname = \"x\"\n[dependencies]\n" + cargoLines(list))
		}
		if diags, _ := notread.Link(sources); len(diags) != 0 {
			t.Errorf("%s read list matched: %v", eco, diags)
		}
	}
}

func quotedKeys(list []string) string {
	var parts []string
	for _, p := range list {
		parts = append(parts, `"`+p+`":"1"`)
	}
	return strings.Join(parts, ",")
}

func goLines(list []string) string {
	var b strings.Builder
	for _, p := range list {
		b.WriteString("\t" + p + " v1.0.0\n")
	}
	return b.String()
}

func cargoLines(list []string) string {
	var b strings.Builder
	for _, p := range list {
		b.WriteString(p + " = \"1\"\n")
	}
	return b.String()
}

// TestNotReadForms checks each manifest form's reading rules and the
// unknown branch on small inputs.
func TestNotReadForms(t *testing.T) {
	cases := []struct {
		name, file, source string
		want               []string
	}{
		{"npm sections", "package.json", `{"dependencies":{"hono":"1"},"devDependencies":{"knex":"1"},"peerDependencies":{"koa":"1"},"optionalDependencies":{"elysia":"1"}}`, []string{"hono", "knex"}},
		{"npm not an object section", "package.json", `{"dependencies":["hono"],"devDependencies":{"kysely":"1"}}`, []string{"kysely"}},
		{"npm invalid", "package.json", `{"dependencies":{"hono":"1"}`, nil},
		{"npm array", "package.json", `["hono"]`, nil},
		{"npm exact names", "package.json", `{"dependencies":{"Hono":"1","hono-router":"1","@hono/node-server":"1"}}`, nil},
		{"pyproject", "pyproject.toml", "[project]\nname='p'\ndependencies=['Flask>=2', 'django ; python_version>\"3\"']\n[dependency-groups]\ndev=['Peewee']\n[tool.poetry.dependencies]\npython='^3.11'\nTornado='6'\n[tool.poetry.dev-dependencies]\nfalcon='1'\n", []string{"django", "falcon", "flask", "peewee", "tornado"}},
		{"pyproject invalid", "pyproject.toml", "[project\n", nil},
		{"requirements", "requirements/prod.txt", "flask\n", nil},
		{"requirements rules", "sub/requirements.txt", "# c\n-r other.txt\n--hash=sha256:x\n./local/flask\n/abs/flask\ngit+https://x/flask.git\nQuart==0.19 # pinned\ntortoise_orm[accel]\n", []string{"quart", "tortoise-orm"}},
		{"go", "go.mod", "module m\nrequire github.com/gofiber/fiber/v2 v2.0.0\nrequire (\n\tgithub.com/labstack/echo v3.3.10+incompatible\n\tgithub.com/gorilla/mux v1.8.0 // indirect\n\tgithub.com/labstack/echo-contrib v0.1.0\n\tentgo.io/ent/v1 v1.0.0\n)\nreplace google.golang.org/grpc => ../grpc\n", []string{"github.com/gofiber/fiber", "github.com/labstack/echo"}},
		{"go echo majors", "go.mod", "module m\nrequire (\n\tgithub.com/labstack/echo/v4 v4.12.0\n\tgithub.com/gorilla/mux v1.8.1\n)\n", nil},
		{"go echo v5", "go.mod", "module m\nrequire github.com/labstack/echo/v5 v5.0.0\n", []string{"github.com/labstack/echo"}},
		{"cargo", "Cargo.toml", "[package]\nname='c'\n[dev-dependencies]\nrocket='0.5'\n[build-dependencies]\nx = { package = 'sea-orm' }\n[target.'cfg(windows)'.dependencies]\nwarp='0.3'\n", []string{"rocket", "sea-orm", "warp"}},
		{"cargo invalid", "Cargo.toml", "[dependencies\n", nil},
		// T096: the underscore aliases before edition 2024, ignored next to the hyphenated table.
		{"cargo aliases", "Cargo.toml", "[package]\nname='c'\nedition='2018'\n[dev_dependencies]\nrocket='0.5'\n[build_dependencies]\nx = { package = 'sea-orm' }\n[target.'cfg(unix)'.build_dependencies]\nwarp='0.3'\n[target.'cfg(unix)'.build-dependencies]\npoem='1'\n", []string{"poem", "rocket", "sea-orm"}},
		{"cargo aliases no edition", "Cargo.toml", "[package]\nname='c'\n[dev_dependencies]\ntonic='1'\n", []string{"tonic"}},
		{"cargo aliases 2024", "Cargo.toml", "[package]\nname='c'\nedition='2024'\n[dev_dependencies]\ntonic='1'\n", nil},
		{"cargo aliases inherited edition", "Cargo.toml", "[package]\nname='c'\nedition.workspace=true\n[dev_dependencies]\ntonic='1'\n", nil},
		{"cargo aliases no package", "Cargo.toml", "[workspace]\n[dev_dependencies]\ntonic='1'\n", nil},
		{"pyproject uv dev-dependencies", "pyproject.toml", "[project]\nname='p'\n[tool.uv]\ndev-dependencies=['Bottle>=0.13']\n", []string{"bottle"}},
		{"requirements continuations", "requirements.txt", "falcon==4 \\\n  --hash=sha256:x\n--index-url https://x/simple \\\ntornado\nqua\\\nrt\nlitestar # c \\\npeewee\n# a comment line \\\nbottle\n", []string{"bottle", "falcon", "litestar", "quart"}},
		{"requirements url requirement", "requirements.txt", "Sanic[ext] @ https://x/sanic.tar.gz\nhttps://x/flask.zip#egg=flask\nfalcon@git+https://x/falcon\n", []string{"falcon", "sanic"}},
		{"requirements comment rule", "requirements.txt", "flask#note\npyramid # note\n", []string{"pyramid"}},
		// ADR 0103 Revision 3: the libraries of the shelved language families.
		{"npm cli and mcp", "package.json", `{"dependencies":{"commander":"15","yargs":"18","@modelcontextprotocol/sdk":"1","commander-plus":"1"},"devDependencies":{"@commander-js/extra-typings":"15","@modelcontextprotocol/server":"2"}}`, []string{"@commander-js/extra-typings", "@modelcontextprotocol/sdk", "@modelcontextprotocol/server", "commander", "yargs"}},
		{"python cli and mcp", "pyproject.toml", "[project]\nname='p'\ndependencies=['mcp[cli]>=1.2', 'Click>=8', 'typer']\n[dependency-groups]\ndev=['FastMCP_Slim']\n[tool.poetry.dependencies]\nfastmcp='2'\nclick-plugins='1'\n", []string{"click", "fastmcp", "fastmcp-slim", "mcp", "typer"}},
		{"go cli and mcp", "go.mod", "module m\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/cobra-cli v1.3.0\n\tgithub.com/modelcontextprotocol/go-sdk v1.9.0\n\tgithub.com/mark3labs/mcp-go v1.7.0 // indirect\n)\nrequire github.com/mark3labs/mcp-go/v2 v2.0.0\n", []string{"github.com/mark3labs/mcp-go", "github.com/modelcontextprotocol/go-sdk", "github.com/spf13/cobra"}},
		{"cargo cli and mcp", "Cargo.toml", "[package]\nname='c'\n[dependencies]\nclap='4'\nclap-verbosity-flag='3'\nrmcp='0.8'\n[dev-dependencies]\nclap_builder='4'\nm = { package = 'rmcp-macros' }\n[build-dependencies]\nclap_derive='4'\n", []string{"clap", "clap_builder", "clap_derive", "rmcp", "rmcp-macros"}},
		{"other files", "setup.py", "install_requires=['flask']", nil},
		{"pom", "pom.xml", "<artifactId>spring-boot-starter-web</artifactId>", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			diags, entries := notread.Link(map[string][]byte{c.file: []byte(c.source)})
			var got []string
			for _, e := range entries[c.file] {
				got = append(got, e.Package)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("packages %v, want %v", got, c.want)
			}
			if (len(diags) == 1) != (len(c.want) > 0) || len(diags) > 1 {
				t.Errorf("diagnostics %v", diags)
			}
			// The message agrees in number: "it is used" for one package,
			// "they are used" for several.
			ending := "(this does not say it is used)"
			if len(c.want) > 1 {
				ending = "(this does not say they are used)"
			}
			for _, d := range diags {
				if d.Code != notread.Code || d.Severity != "info" || d.File != c.file || !strings.HasSuffix(d.Message, ending) {
					t.Errorf("diagnostic %v", d)
				}
			}
		})
	}
}

// TestNotReadIsolation checks that an unreadable manifest affects no
// other manifest.
func TestNotReadIsolation(t *testing.T) {
	diags, entries := notread.Link(map[string][]byte{
		"a/package.json": []byte(`{`),
		"b/package.json": []byte(`{"dependencies":{"fastify":"5"}}`),
		"c/Cargo.toml":   []byte("[[["),
		"d/go.mod":       []byte("module d\nrequire xorm.io/xorm v1.3.0\n"),
	})
	var files []string
	for _, d := range diags {
		files = append(files, d.File)
	}
	if !reflect.DeepEqual(files, []string{"b/package.json", "d/go.mod"}) || len(entries) != 2 {
		t.Errorf("files %v entries %v", files, entries)
	}
}

// projection is what the golden keeps: the framework_not_read
// diagnostics and the file nodes holding the attribute.
type projection struct {
	Nodes       []contract.Node
	Diagnostics []contract.Diagnostic
}

func project(s store.Snapshot) projection {
	p := projection{Nodes: []contract.Node{}, Diagnostics: []contract.Diagnostic{}}
	for _, n := range s.Nodes {
		if _, ok := n.Attributes[notread.Attribute]; ok && n.Kind == "file" {
			p.Nodes = append(p.Nodes, contract.Node{Identity: n.Identity, Kind: n.Kind, File: n.File, Attributes: map[string]any{notread.Attribute: n.Attributes[notread.Attribute]}})
		}
	}
	for _, d := range s.Diagnostics {
		if d.Code == notread.Code {
			p.Diagnostics = append(p.Diagnostics, d)
		}
	}
	return p
}

// TestNotReadFixture indexes the fixture through the indexer, checks the
// diagnostics and file node attributes against the golden, checks that
// every row is reached, and replays warm (the same stream).
func TestNotReadFixture(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var mu sync.Mutex
	tags := map[string]bool{}
	notread.SetClaimTag(func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	})
	t.Cleanup(func() { notread.SetClaimTag(nil) })
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-28T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
	var first []byte
	for run := 0; run < 2; run++ {
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), stream.Bytes()...)
		if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
			t.Fatal(err)
		}
		if run == 1 && !bytes.Equal(first, data) {
			t.Fatal("replay changed the stream")
		}
		first = data
		if run == 0 {
			snapshot, err := s.Dump(ctx, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			golden.Check(t, fixture+".golden.json", project(snapshot))
		}
	}
	for _, f := range notread.Forms {
		if !tags[f.ID] {
			t.Errorf("form %s is not reached by the fixture", f.ID)
		}
	}
	for _, row := range []string{"FN-F1", "FN-F4", "FN-F9", "FN-F14", "FN-F16", "FN-F17", "FN-F25", "FN-F30", "FN-F34", "FN-F39", "FN-F44"} {
		if !tags[row] {
			t.Errorf("row %s is not reached by the fixture", row)
		}
	}
	for _, row := range []string{"FN-F2", "FN-F31"} {
		if tags[row] {
			t.Errorf("row %s is reached, but the fixture declares it only as a peer or indirect dependency", row)
		}
	}
}

// TestNotReadManifestOracle compares, for every requirements*.txt and
// Cargo.toml of the fixture, the framework-table names pip and Cargo read
// (scripts/oracle/notread_manifests.sh, T096) with the pass's entries.
// Opt-in: it runs only when GRAPHVEIN_NOTREAD_ORACLE names the oracle's
// output.
func TestNotReadManifestOracle(t *testing.T) {
	out := os.Getenv("GRAPHVEIN_NOTREAD_ORACLE")
	if out == "" {
		t.Skip("GRAPHVEIN_NOTREAD_ORACLE is not set (scripts/oracle/notread_manifests.sh)")
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Requirements map[string][]string  `json:"requirements"`
		Cargo        map[string]*[]string `json:"cargo"`
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	pep503 := regexp.MustCompile(`[-_.]+`)
	table := func(ecosystem string, names []string) []string {
		var out []string
		for _, n := range names {
			for _, f := range notread.Frameworks {
				if f.Ecosystem != ecosystem {
					continue
				}
				if ecosystem == "python" && pep503.ReplaceAllString(strings.ToLower(n), "-") == f.Package || ecosystem == "cargo" && n == f.Package {
					out = append(out, f.Package)
				}
			}
		}
		sort.Strings(out)
		return out
	}
	pass := func(file string) []string {
		source, err := os.ReadFile(filepath.Join(fixtures, file))
		if err != nil {
			t.Fatal(err)
		}
		_, entries := notread.Link(map[string][]byte{file: source})
		var out []string
		for _, e := range entries[file] {
			out = append(out, e.Package)
		}
		sort.Strings(out)
		return out
	}
	compared := 0
	for file, names := range oracle.Requirements {
		compared++
		if got, want := pass(file), table("python", names); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: pass %v, pip %v", file, got, want)
		}
	}
	for file, names := range oracle.Cargo {
		compared++
		var want []string
		if names != nil {
			want = table("cargo", *names)
		}
		if got := pass(file); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: pass %v, cargo %v (nil: Cargo refuses the manifest)", file, got, want)
		}
	}
	if compared == 0 {
		t.Fatal("the oracle compared no manifest")
	}
	t.Logf("compared %d manifests", compared)
}

// TestNotReadFormsFixture indexes the T096 forms fixture through the
// indexer and checks its diagnostics and file node attributes against the
// golden.
func TestNotReadFormsFixture(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(forms)); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-29T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, forms+".golden.json", project(snapshot))
}
