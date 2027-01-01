package notread_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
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
		codeFrameworks = append(codeFrameworks, []string{f.ID, f.Ecosystem, f.Package, f.Label, f.Area, f.Modules, shownBy(f)})
	}
	if !reflect.DeepEqual(docFrameworks, codeFrameworks) {
		t.Errorf("framework table and code differ:\ntable %v\ncode  %v", docFrameworks, codeFrameworks)
	}
	var docCode []string
	for _, r := range tableRows(t, "Found in code", "FN-E") {
		docCode = append(docCode, r[0])
	}
	var docImports []string
	for _, r := range tableRows(t, "Found by an import", "FN-") {
		docImports = append(docImports, r[0])
	}
	if !reflect.DeepEqual(docImports, notread.ImportRows) {
		t.Errorf("found by an import: table %v, code %v", docImports, notread.ImportRows)
	}
	if !reflect.DeepEqual(docCode, notread.CodeRows) {
		t.Errorf("found in code: table %v, code %v", docCode, notread.CodeRows)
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
		key := f.Ecosystem + " " + f.Package + " " + f.Area
		if ids[f.ID] || packages[key] {
			t.Errorf("row %s repeats an id or a package of its area", f.ID)
		}
		ids[f.ID], packages[key] = true, true
		if !areas[f.Area] || f.Label == "" {
			t.Errorf("row %s: area %q label %q", f.ID, f.Area, f.Label)
		}
		for _, r := range notread.Read[f.Ecosystem] {
			if r == f.Package && f.Area != notread.AreaQueries {
				t.Errorf("row %s: %s is read by Graphvein", f.ID, f.Package)
			}
		}
	}
	// Every row is matched by a manifest of its ecosystem that declares
	// only its package, and its message names the area in words.
	for _, f := range notread.Frameworks {
		if f.ImportOnly {
			continue
		}
		rowPackage := f.Package
		f.Package = strings.ReplaceAll(f.Package, "*", "x")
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
		case "maven":
			group, artifact, _ := strings.Cut(f.Package, ":")
			file, source = "pom.xml", "<project><dependencies><dependency><groupId>"+group+"</groupId><artifactId>"+artifact+"</artifactId></dependency></dependencies></project>"
		case "composer":
			file, source = "composer.json", `{"require":{`+quotedKeys([]string{f.Package})+`}}`
		}
		diags, entries, _ := notread.Link(map[string][]byte{file: []byte(source)})
		at := slices.IndexFunc(entries[file], func(e notread.Entry) bool { return e.Area == f.Area })
		if len(diags) != 1 || at < 0 || entries[file][at].Package != rowPackage {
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
		if diags, _, _ := notread.Link(sources); len(diags) != 0 {
			t.Errorf("%s read list matched: %v", eco, diags)
		}
	}
}

func shownBy(f notread.Framework) string {
	switch {
	case f.Driver:
		return "driver"
	case f.ImportOnly:
		return "import"
	}
	return ""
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
		{"pyproject", "pyproject.toml", "[project]\nname='p'\ndependencies=['Flask>=2', 'django ; python_version>\"3\"']\n[dependency-groups]\ndev=['Peewee']\n[tool.poetry.dependencies]\npython='^3.11'\nTornado='6'\n[tool.poetry.dev-dependencies]\nfalcon='1'\n", []string{"django", "django", "falcon", "flask", "peewee", "tornado"}},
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
		// ADR 0103 Revision 3: the libraries of the shelved language families
		// (Revision 4: Go's and TypeScript's are read, so their manifests
		// declare none).
		{"npm cli and mcp", "package.json", `{"dependencies":{"commander":"15","yargs":"18","@modelcontextprotocol/sdk":"1","commander-plus":"1"},"devDependencies":{"@commander-js/extra-typings":"15","@modelcontextprotocol/server":"2"}}`, nil},
		{"python cli and mcp", "pyproject.toml", "[project]\nname='p'\ndependencies=['mcp[cli]>=1.2', 'Click>=8', 'typer']\n[dependency-groups]\ndev=['FastMCP_Slim']\n[tool.poetry.dependencies]\nfastmcp='2'\nclick-plugins='1'\n", nil},
		{"go cli and mcp", "go.mod", "module m\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/cobra-cli v1.3.0\n\tgithub.com/modelcontextprotocol/go-sdk v1.9.0\n\tgithub.com/mark3labs/mcp-go v1.7.0 // indirect\n)\nrequire github.com/mark3labs/mcp-go/v2 v2.0.0\n", nil},
		{"cargo cli and mcp", "Cargo.toml", "[package]\nname='c'\n[dependencies]\nstructopt='0.3'\nclap='4'\nclap-verbosity-flag='3'\nrust-mcp-sdk='0.8'\nrmcp='0.8'\n[dev-dependencies]\nbpaf='0.9'\nm = { package = 'lexopt' }\n[build-dependencies]\npico-args='0.5'\n", []string{"bpaf", "lexopt", "pico-args", "rust-mcp-sdk", "structopt"}},
		{"other files", "setup.py", "install_requires=['flask']", nil},
		{"pom", "pom.xml", "<artifactId>spring-boot-starter-web</artifactId>", nil},
		{"pom profile and property", "pom.xml", "<project><dependencies><dependency><groupId>io.javalin</groupId><artifactId>javalin</artifactId></dependency><dependency><groupId>${g}</groupId><artifactId>x</artifactId></dependency><dependency><artifactId>y</artifactId></dependency></dependencies><profiles><profile><dependencies><dependency><groupId>a</groupId><artifactId>b</artifactId></dependency></dependencies></profile></profiles></project>", []string{"io.javalin:javalin"}},
		{"composer", "composer.json", `{"require":{"slim/slim":"4"},"require-dev":["x"]}`, []string{"slim/slim"}},
		{"composer invalid", "composer.json", `{"require":`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			diags, entries, _ := notread.Link(map[string][]byte{c.file: []byte(c.source)})
			var got []string
			for _, e := range entries[c.file] {
				got = append(got, e.Package)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("packages %v, want %v", got, c.want)
			}
			var found []contract.Diagnostic
			for _, d := range diags {
				if d.Code == notread.Code {
					found = append(found, d)
				}
			}
			if (len(found) == 1) != (len(c.want) > 0) || len(found) > 1 {
				t.Errorf("diagnostics %v", diags)
			}
			diags = found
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
	diags, entries, _ := notread.Link(map[string][]byte{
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
		if n.Kind != "file" {
			continue
		}
		attrs := map[string]any{}
		for _, k := range []string{notread.Attribute, notread.PartialAttribute} {
			if v, ok := n.Attributes[k]; ok {
				attrs[k] = v
			}
		}
		if len(attrs) > 0 {
			p.Nodes = append(p.Nodes, contract.Node{Identity: n.Identity, Kind: n.Kind, File: n.File, Attributes: attrs})
		}
	}
	for _, d := range s.Diagnostics {
		if d.Code == notread.Code || d.Code == notread.PartialCode {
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
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-28T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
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
		_, entries, _ := notread.Link(map[string][]byte{file: source})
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
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-29T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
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

// TestGradleLexForms checks the Gradle lexer audit (rows GL-1..GL-11,
// review finding F5): each lexical form of the Groovy and Kotlin DSL that
// holds or hides a comment marker gives the dependency lines a compiler
// would see as code, and only those; every audited form is reached.
func TestGradleLexForms(t *testing.T) {
	reached := map[string]bool{}
	javabuild.LexTag = func(row string) { reached[row] = true }
	defer func() { javabuild.LexTag = nil }()
	const web = "org.springframework.boot:spring-boot-starter-web"
	const guava = "com.google.guava:guava"
	cases := []struct {
		name, file, source string
		want               []string
	}{
		// The review's repro: a block comment opened mid-line.
		{"F5 block comment mid-line", "build.gradle", "dependencies { /* old setup:\n    implementation 'org.springframework.boot:spring-boot-starter-web'\n*/\n    implementation 'com.google.guava:guava:33.0.0-jre'\n}\n", []string{guava}},
		{"GL-1 line comment", "build.gradle", "// implementation 'a:b:1' /*\nimplementation '" + web + "'\n", []string{web}},
		{"GL-2 groovy comment not nested", "build.gradle", "/* a /* b */\nimplementation '" + web + "'\n", []string{web}},
		{"GL-2 groovydoc", "build.gradle", "/** doc\nimplementation '" + web + "'\n*/\n", nil},
		{"GL-3 kotlin comment nested", "build.gradle.kts", "/* a /* b */\nimplementation(\"" + web + "\")\n*/\nimplementation(\"" + guava + ":1\")\n", []string{guava}},
		{"GL-4 shebang", "build.gradle.kts", "#!/usr/bin/env kotlin /*\nimplementation(\"" + web + "\")\n", []string{web}},
		{"GL-5 string holding comment markers", "build.gradle", "def u = \"http://x/*\"\nimplementation '" + web + "'\n", []string{web}},
		{"GL-5 template holding a string", "build.gradle", "def u = \"${'/*'}\"\nimplementation '" + web + "'\n", []string{web}},
		{"GL-5 kotlin template", "build.gradle.kts", "val u = \"${\"/*\"}\"\nimplementation(\"" + web + "\")\n", []string{web}},
		{"GL-6 single-quoted holding a comment opener", "build.gradle", "def u = 'a/*'\nimplementation '" + web + "'\n", []string{web}},
		{"GL-7 kotlin char literal", "build.gradle.kts", "val c = '/'\nimplementation(\"" + web + "\")\n", []string{web}},
		{"GL-8 triple-quoted string", "build.gradle", "def s = \"\"\"\nimplementation '" + web + "'\n\"\"\"\nimplementation '" + guava + ":1'\n", []string{guava}},
		{"GL-8 kotlin raw string", "build.gradle.kts", "val s = \"\"\"\\\nimplementation(\"" + web + "\")\n\"\"\"\n", nil},
		{"GL-9 triple single-quoted", "build.gradle", "def s = '''\nimplementation '" + web + "'\n'''\n", nil},
		{"GL-10 slashy string", "build.gradle", "def r = /a\\/*b/\nimplementation '" + web + "'\n", []string{web}},
		{"GL-10 division is no slashy", "build.gradle", "def x = 4 / 2 /* c */\nimplementation '" + web + "'\n", []string{web}},
		{"GL-11 dollar-slashy", "build.gradle", "def r = $/\nimplementation '" + web + "'\n/$\n", nil},
		{"unclosed string stops reading", "build.gradle", "implementation '" + guava + ":1'\ndef u = \"open\nimplementation '" + web + "'\n", []string{guava}},
		{"unclosed comment", "build.gradle", "implementation '" + guava + ":1'\n/* open\nimplementation '" + web + "'\n", []string{guava}},
	}
	for _, c := range cases {
		names, _ := notread.GradleNames(c.source, c.file == "build.gradle.kts")
		if !reflect.DeepEqual(names, c.want) {
			t.Errorf("%s: names %v, want %v", c.name, names, c.want)
		}
	}
	for _, f := range javabuild.GradleLexForms {
		if !reached[f.ID] {
			t.Errorf("lexical form %s (%s) is not reached", f.ID, f.Form)
		}
	}
}

// TestNotReadPartial checks row FN-P (review finding F6): a build
// manifest read only in part records the forms it did not read, the
// declarations counted in them and the reason, and gets the
// manifest_read_in_part diagnostic, beside whatever it did read; a
// manifest read in whole records nothing.
func TestNotReadPartial(t *testing.T) {
	cases := []struct {
		name, file, source string
		forms              []string
		notRead            any
	}{
		{"F6 version catalog", "build.gradle.kts", "dependencies {\n    implementation(libs.spring.boot.starter.web)\n    implementation(libs.guava)\n}\n", []string{"version_catalog"}, 2},
		{"F6 pom property", "pom.xml", "<project><dependencies><dependency><groupId>${spring.group}</groupId><artifactId>spring-boot-starter-web</artifactId></dependency></dependencies></project>", []string{"property_reference"}, 1},
		{"F6 malformed pom", "pom.xml", "<project><dependencies>", []string{"malformed"}, nil},
		{"gradle forms", "build.gradle", "dependencies {\n  implementation platform('a:b:1')\n  implementation \"a:b:$v\"\n  compile group: 'io.javalin', name: 'javalin'\n  implementation files('libs/x.jar')\n  implementation('a:b:1') { exclude group: 'c' }\n  implementation project(':core')\n  implementation 'io.javalin:javalin:6'\n}\nconfigurations {\n  implementation { canBeResolved = true }\n}\n", []string{"local_files"}, 1},
		{"gradle forms not read", "build.gradle", "dependencies {\n  implementation platform(boms.x)\n  implementation \"a:$b:1\"\n  compile group: 'io.javalin', name: \"$n\"\n  implementation('a')\n  implementation someVariable\n}\n", []string{"platform", "interpolation", "other_form"}, 5},
		{"gradle unclosed", "build.gradle", "implementation 'io.javalin:javalin:6'\ndef x = '\n", []string{"unclosed_literal"}, nil},
		{"composer section", "composer.json", `{"require":["slim/slim"]}`, []string{"not_an_object"}, nil},
		{"composer invalid", "composer.json", `{`, []string{"malformed"}, nil},
		{"pom profile", "pom.xml", "<project><profiles><profile><dependencies><dependency><groupId>a</groupId><artifactId>b</artifactId></dependency></dependencies></profile></profiles></project>", []string{"profile_dependency"}, 1},
		{"whole gradle", "build.gradle", "implementation 'io.javalin:javalin:6'\n", nil, nil},
		{"whole pom", "pom.xml", "<project><dependencies><dependency><groupId>io.javalin</groupId><artifactId>javalin</artifactId></dependency></dependencies></project>", nil, nil},
		{"package.json is not FN-P", "package.json", `{`, nil, nil},
	}
	for _, c := range cases {
		diags, _, partials := notread.Link(map[string][]byte{c.file: []byte(c.source)})
		p := partials[c.file]
		var partialDiags int
		for _, d := range diags {
			if d.Code == notread.PartialCode {
				partialDiags++
				if d.Severity != "info" || d.File != c.file || !strings.Contains(d.Message, "read in part") {
					t.Errorf("%s: diagnostic %v", c.name, d)
				}
			}
		}
		if c.forms == nil {
			if p != nil || partialDiags != 0 {
				t.Errorf("%s: read in whole, got %+v and %d diagnostics", c.name, p, partialDiags)
			}
			continue
		}
		if p == nil || partialDiags != 1 {
			t.Errorf("%s: no read-in-part record (%d diagnostics)", c.name, partialDiags)
			continue
		}
		v := notread.PartialValue(p)
		var forms []string
		for _, f := range v["forms"].([]any) {
			forms = append(forms, f.(string))
		}
		if !reflect.DeepEqual(forms, c.forms) || v["declarations_not_read"] != c.notRead || !strings.HasPrefix(v["reason"].(string), "read in part") {
			t.Errorf("%s: %v, want forms %v not read %v", c.name, v, c.forms, c.notRead)
		}
	}
	// The review's F6 repro still names what it did read beside the
	// record: a catalog line next to a literal one.
	_, entries, partials := notread.Link(map[string][]byte{"build.gradle.kts": []byte("dependencies {\n  implementation(libs.x)\n  implementation(\"io.javalin:javalin:6\")\n}\n")})
	if len(entries["build.gradle.kts"]) != 1 || partials["build.gradle.kts"] == nil {
		t.Errorf("entries %v partial %v", entries, partials)
	}
}

// TestNotReadPartialContract keeps the read-in-part forms (row FN-P) and
// the Gradle lexer audit (GL rows) 1:1 with their tables.
func TestNotReadPartialContract(t *testing.T) {
	var docForms, codeForms []string
	for _, r := range tableRows(t, "Read in part", "`") {
		docForms = append(docForms, r[0])
	}
	for _, f := range notread.PartialForms {
		codeForms = append(codeForms, f.Key)
	}
	if !reflect.DeepEqual(docForms, codeForms) {
		t.Errorf("read-in-part forms: table %v, code %v", docForms, codeForms)
	}
	if rows := tableRows(t, "Read in part", "FN-P"); len(rows) != 1 {
		t.Errorf("row FN-P: %v", rows)
	}
	var docLex, codeLex [][]string
	docLex = tableRows(t, "Gradle lexer audit", "GL-")
	for _, f := range javabuild.GradleLexForms {
		codeLex = append(codeLex, []string{f.ID, f.Language, strings.ReplaceAll(f.Form, "`", "")})
	}
	for i := range docLex {
		docLex[i][2] = strings.ReplaceAll(docLex[i][2], "`", "")
	}
	if !reflect.DeepEqual(docLex, codeLex) {
		t.Errorf("Gradle lexer audit: table %v\ncode %v", docLex, codeLex)
	}
}

// TestNotReadKotlinSpring checks row FN-K: Spring MVC is still named for a
// module with Kotlin sources, whose controllers no reader reads.
func TestNotReadKotlinSpring(t *testing.T) {
	const script = "dependencies {\n  implementation 'org.springframework.boot:spring-boot-starter-web'\n}\n"
	_, entries, _ := notread.Link(map[string][]byte{
		"a/build.gradle": []byte(script), "a/src/main/kotlin/A.kt": nil,
		"b/build.gradle": []byte(script), "b/src/main/java/B.java": nil,
		"c/build.gradle": []byte("dependencies {\n  implementation 'x:y:1'\n}\n"), "c/C.kt": nil,
	})
	want := map[string][]notread.Entry{"a/build.gradle": {{Package: "org.springframework.boot:spring-boot-starter-web", Framework: notread.SpringKotlin, Area: notread.AreaHTTPRoutes}}}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries %v, want %v", entries, want)
	}
}

// TestNotReadJSP checks row FN-E5: which files are the JSP pages of a web
// application.
func TestNotReadJSP(t *testing.T) {
	sources := map[string][]byte{}
	want := map[string]bool{"a/src/main/webapp/index.jsp": true, "b/WebContent/x/list.jspx": true, "c/site/index.JSP": true, "c/site/WEB-INF/web.xml": false,
		"d/src/main/resources/META-INF/resources/p.jsp": true, "docs/sample.jsp": false, "a/src/main/webapp/part.jspf": false, "a/src/main/webapp/a.html": false}
	for f := range want {
		sources[f] = nil
	}
	_, entries := notread.LinkCode(nil, sources)
	for f, yes := range want {
		if (len(entries[f]) == 1) != yes {
			t.Errorf("%s: %v, want an entry: %v", f, entries[f], yes)
		}
	}
	if _, entries := notread.LinkCode(nil, map[string][]byte{"WEB-INF/web.xml": nil, "index.jsp": nil}); len(entries["index.jsp"]) != 1 {
		t.Errorf("a web application at the root: %v", entries)
	}
}
