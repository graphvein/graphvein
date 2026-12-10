package entrygo_test

import (
	"fmt"
	"hash/fnv"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
)

// TestEntryAPIAuditGoPrograms checks the Go pass against the library API
// audit (docs/contract/claims/entry-go.md, "API audit") on programs:
//
//   - every library name the pass matches by import path while indexing
//     the Go fixtures and round 0 is a read row at the release the
//     fixture's module requires;
//   - every refused function of the command and server packages refuses:
//     a command passed to a refused cobra/doc function is not claimed, a
//     server passed to a refused go-sdk function, or given a refused
//     mark3labs server option, has no proven handler, and a refused tool
//     option leaves the tool without a proven handler;
//   - every no-effect method and option of the pass's tables, called on a
//     proven command or server (or given to its constructor or NewTool),
//     leaves the claims unchanged.
func TestEntryAPIAuditGoPrograms(t *testing.T) {
	type match struct{ file, importPath, name string }
	var matches []match
	entry.SetAPIHook(func(file, importPath, name string) { matches = append(matches, match{file, importPath, name}) })
	fixtures := []string{"entry-go-cobra", "entry-go-mcp", "entry-go-closed", "entry-go-grammar", "entry-go-toolchain"}
	probes, _ := os.ReadDir("../../../testdata/fixtures/entry-go-round0")
	for _, d := range probes {
		if d.IsDir() {
			fixtures = append(fixtures, "entry-go-round0/"+d.Name())
		}
	}
	modulePath := map[string]string{
		"github.com/spf13/cobra": "github.com/spf13/cobra", "github.com/modelcontextprotocol/go-sdk/mcp": "github.com/modelcontextprotocol/go-sdk",
		"github.com/mark3labs/mcp-go/server": "github.com/mark3labs/mcp-go", "github.com/mark3labs/mcp-go/mcp": "github.com/mark3labs/mcp-go",
	}
	checked := 0
	for _, fixture := range fixtures {
		matches = matches[:0]
		entryGoRecords(t, fixture)
		for _, m := range matches {
			release := ""
			for d := path.Dir(m.file); ; d = path.Dir(d) {
				data, err := os.ReadFile(filepath.Join("../../../testdata/fixtures", fixture, filepath.FromSlash(d), "go.mod"))
				if err == nil {
					if v := regexp.MustCompile(regexp.QuoteMeta(modulePath[m.importPath]) + ` (v\S+)`).FindSubmatch(data); v != nil {
						release = string(v[1])
					}
					break
				}
				if d == "." || d == "/" {
					break
				}
			}
			if status, _ := entry.GoAdmission(modulePath[m.importPath], release); status != "admitted" {
				release = ""
			}
			if !entry.GoAPIReadAt(m.importPath, m.name, release) {
				t.Errorf("%s %s: the pass matches %s.%s, no read row at %q", fixture, m.file, m.importPath, m.name, release)
			}
			checked++
		}
	}
	entry.SetAPIHook(nil)
	if checked < 200 {
		t.Errorf("only %d matched names", checked)
	}

	// Generated programs: one module per symbol, indexed together.
	root := t.TempDir()
	write := func(dir, file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gomod := func(dir, lib, version string) {
		write(dir, "go.mod", fmt.Sprintf("module example.com/api/%s\n\ngo 1.22\n\nrequire %s %s\n", dir, lib, version))
	}
	cobraProgram := func(dir, imports, stmt string) {
		gomod(dir, "github.com/spf13/cobra", "v1.10.2")
		write(dir, "p.go", fmt.Sprintf(`package p

import (
	"github.com/spf13/cobra"%s
)

func run(cmd *cobra.Command, args []string) {}

// Execute runs the root.
func Execute() {
	root := &cobra.Command{Use: "root"}
	%s
	root.AddCommand(&cobra.Command{Use: "child", Run: run})
	_ = root.Execute()
}
`, imports, stmt))
	}
	sdkProgram := func(dir, stmt string) {
		gomod(dir, "github.com/modelcontextprotocol/go-sdk", "v1.9.0")
		write(dir, "p.go", fmt.Sprintf(`package p

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type In struct {
	Q string `+"`json:\"q\"`"+`
}

func search(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return nil, nil, nil
}

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "n", Version: "1"}, nil)
	%s
	mcp.AddTool(s, &mcp.Tool{Name: "search"}, search)
	return s
}
`, stmt))
	}
	m3Program := func(dir, serverOption, toolOption, stmt string) {
		gomod(dir, "github.com/mark3labs/mcp-go", "v1.7.0")
		write(dir, "p.go", fmt.Sprintf(`package p

import (
	"context"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var _ = client.NewClient

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) { return nil, nil }

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("n", "1"%s)
	%s
	s.AddTool(mcp.NewTool("greet", mcp.WithReadOnlyHintAnnotation(true)%s), greet)
	return s
}
`, serverOption, stmt, toolOption))
	}
	type probe struct{ dir, kind, name string }
	var probes2 []probe
	// programDir names a generated program's module after the symbol it
	// calls (see safeDirName); two programs must never share a folder.
	dirs := map[string]string{}
	programDir := func(prefix, symbol string) string {
		t.Helper()
		dir := safeDirName(prefix, symbol)
		if other, ok := dirs[strings.ToLower(dir)]; ok {
			t.Fatalf("programs for %s and %s share the folder %s", other, symbol, dir)
		}
		dirs[strings.ToLower(dir)] = prefix + " " + symbol
		return dir
	}
	// The bases: every claim of a no-effect program must equal its base's.
	cobraProgram("base-cobra", "", "")
	sdkProgram("base-sdk", "")
	m3Program("base-m3", "", "", "")
	section, err := os.ReadFile("../../../docs/contract/claims/entry-go.md")
	if err != nil {
		t.Fatal(err)
	}
	refused := map[string][]string{}
	for _, m := range regexp.MustCompile("(?m)^- (cobra|go-sdk|mcp-go) `([^`]+)`: (.*)$").FindAllStringSubmatch(string(section), -1) {
		for _, n := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(m[3], -1) {
			refused[m[1]+" "+m[2]] = append(refused[m[1]+" "+m[2]], n[1])
		}
	}
	ident := regexp.MustCompile(`^[A-Z]\w*$`)
	for _, n := range refused["cobra doc"] {
		dir := programDir("refuse-cobra", n)
		cobraProgram(dir, "\n\t\"github.com/spf13/cobra/doc\"", "_ = doc."+n+"(root)")
		probes2 = append(probes2, probe{dir, "refuse-cobra", n})
	}
	for _, n := range refused["go-sdk mcp"] {
		if !ident.MatchString(n) {
			continue
		}
		dir := programDir("refuse-sdk", n)
		sdkProgram(dir, "mcp."+n+"(s)")
		probes2 = append(probes2, probe{dir, "refuse-mcp", n})
	}
	for _, n := range refused["mcp-go server"] {
		if !ident.MatchString(n) {
			continue
		}
		dir := programDir("refuse-m3s", n)
		m3Program(dir, ", server."+n+"()", "", "")
		probes2 = append(probes2, probe{dir, "refuse-mcp", n})
	}
	for _, n := range refused["mcp-go mcp"] {
		if !ident.MatchString(n) {
			continue
		}
		dir := programDir("refuse-m3t", n)
		m3Program(dir, "", ", mcp."+n+"()", "")
		probes2 = append(probes2, probe{dir, "refuse-mcp", n})
	}
	for _, n := range refused["mcp-go client"] {
		dir := programDir("refuse-m3c", n)
		m3Program(dir, "", "", "_, _ = client."+n+"(s)")
		probes2 = append(probes2, probe{dir, "refuse-mcp", n})
	}
	for _, n := range entry.GoAPINames() {
		if n.Class != "no-effect" {
			continue
		}
		name := strings.TrimPrefix(n.Symbol, "(*")
		typ, method, isMethod := strings.Cut(name, ").")
		dir := programDir("none-"+path.Base(n.ImportPath), n.Symbol)
		switch {
		case isMethod && typ == "Command":
			cobraProgram(dir, "", "root."+method+"()")
			probes2 = append(probes2, probe{dir, "none-cobra", n.Symbol})
		case isMethod && typ == "Server":
			sdkProgram(dir, "s."+method+"()")
			probes2 = append(probes2, probe{dir, "none-sdk", n.Symbol})
		case isMethod && typ == "MCPServer":
			m3Program(dir, "", "", "s."+method+"()")
			probes2 = append(probes2, probe{dir, "none-m3", n.Symbol})
		case n.ImportPath == "github.com/mark3labs/mcp-go/server":
			m3Program(dir, ", server."+name+"()", "", "")
			probes2 = append(probes2, probe{dir, "none-m3", n.Symbol})
		}
	}
	nodes, _, _ := entryGoRecordsAt(t, root)
	byDir := map[string][]contract.Node{}
	for _, n := range nodes {
		dir := strings.SplitN(n.File, "/", 2)[0]
		byDir[dir] = append(byDir[dir], n)
	}
	render := func(dir string) []string {
		var out []string
		for _, n := range byDir[dir] {
			a := map[string]any{}
			for k, v := range n.Attributes {
				a[k] = v
			}
			if id, ok := a["handler_identity"].(string); ok {
				a["handler_identity"] = strings.SplitN(id, "#", 2)[1]
			}
			out = append(out, fmt.Sprintf("%s %v", strings.SplitN(n.QualifiedName, "@", 2)[0], a))
		}
		slices.Sort(out)
		return out
	}
	base := map[string][]string{"none-cobra": render("base-cobra"), "none-sdk": render("base-sdk"), "none-m3": render("base-m3")}
	for k, v := range base {
		if len(v) == 0 {
			t.Fatalf("base %s claims nothing", k)
		}
	}
	depOf := map[string]entry.GoDep{}
	pathOf := map[string]string{"none-cobra": "github.com/spf13/cobra", "none-sdk": "github.com/modelcontextprotocol/go-sdk/mcp", "none-m3": "github.com/mark3labs/mcp-go/server"}
	for _, pr := range probes2 {
		sym := strings.NewReplacer("(*", "", ")", "").Replace(pr.name)
		for _, d := range entry.GoDeps() {
			if d.Path == pathOf[pr.kind] && d.Symbol == sym {
				depOf[pr.kind+" "+pr.name] = d
			}
		}
	}
	for _, pr := range probes2 {
		got := byDir[pr.dir]
		switch pr.kind {
		case "refuse-cobra":
			if len(got) != 0 {
				t.Errorf("%s: a command passed to cobra/doc.%s is still claimed: %v", pr.dir, pr.name, render(pr.dir))
			}
		case "refuse-mcp":
			for _, n := range got {
				if n.Attributes["handler"] == entry.HandlerFunction {
					t.Errorf("%s: %s refuses, but tool %v keeps its handler", pr.dir, pr.name, n.Attributes["name"])
				}
			}
		default:
			// A no-effect name changes no name, tree, handler or listing;
			// the dependency audit may still say it blocks (what follows
			// is conditional) or panics on a startup check the rows do not
			// evaluate (the handlers are unproven in the fact tier).
			want := base[pr.kind]
			if d, ok := depOf[pr.kind+" "+pr.name]; ok {
				want = expectAfter(want, d)
			}
			if r := render(pr.dir); !slices.Equal(r, want) {
				t.Errorf("%s: %s has no effect, but the claims change:\n%v\nwant:\n%v", pr.dir, pr.name, r, want)
			}
		}
	}
	t.Logf("API audit: %d matched names checked, %d generated programs", checked, len(probes2))
}

// expectAfter rewrites a base program's rendered claims for a call placed
// before its registrations, by the dependency audit's class of the call:
// one that may exit or block makes them conditional, one that panics on a
// startup check the rows do not evaluate leaves their handlers unproven.
func expectAfter(base []string, d entry.GoDep) []string {
	var out []string
	for _, line := range base {
		switch {
		case d.Class == entry.DepBlocks || d.Class == entry.DepMayExit:
			line = strings.Replace(line, "conditional:false", "conditional:true", 1)
		case d.Class == entry.DepMayPanic && d.Check != "flag-merge" && d.Check != "self-add" && d.Check != "server-options" && d.Check != "tool-schema" && d.Check != "tool-clash":
			line = regexp.MustCompile(`handler:(function|none|inline) handler_identity:\S+`).ReplaceAllString(line, "handler:unproven handler_identity:<nil>")
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}

// safeDirName turns a symbol such as "(*Client).Initialize" into a folder
// name every supported file system accepts: Windows forbids *, <, >, :,
// ", /, \, | and ? in names and ignores letter case, as macOS does by
// default. Every byte but an ASCII letter, digit, '-' or '_' becomes '_',
// letters are lowered, and a short hash of the exact symbol keeps symbols
// that differ only in case or in replaced bytes apart.
func safeDirName(prefix, symbol string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(symbol) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	h := fnv.New32a()
	h.Write([]byte(symbol))
	return fmt.Sprintf("%s-%s-%08x", prefix, b.String(), h.Sum32())
}

// TestSafeDirName checks that generated program folders hold no byte a
// supported file system forbids and stay apart when symbols differ only in
// case or in replaced bytes.
func TestSafeDirName(t *testing.T) {
	seen := map[string]string{}
	for _, sym := range []string{"(*Client).Initialize", "(*client).initialize", "Client.Initialize", "a<b>c:d\"e/f\\g|h?i*j", "a_b_c_d_e_f_g_h_i_j", "GenMarkdownTree"} {
		dir := safeDirName("refuse-m3c", sym)
		if strings.ContainsAny(dir, `*<>:"/\|?() .`) {
			t.Errorf("%q: folder %q holds a forbidden byte", sym, dir)
		}
		if other, ok := seen[strings.ToLower(dir)]; ok {
			t.Errorf("%q and %q share the folder %q", other, sym, dir)
		}
		seen[strings.ToLower(dir)] = sym
	}
}
