package rust

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// oracleRef is one line of scripts/oracle/rust_methods -phase refs.
type oracleRef struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	EndCol  int    `json:"end_col"`
	Symbol  string `json:"symbol"`
	DefFile string `json:"def_file"`
	DefLine int    `json:"def_line"`
	DefCol  int    `json:"def_col"`
}

// TestRustMethodCallOracle compares Graphvein's Rust call edges with
// rust-analyzer's resolution (T099, docs/lang/rust-method-calls.md): every
// call site's callee name is matched to the rust-analyzer reference at it,
// and each calls edge to the definition that reference names. A new-row
// edge (RM-1, RM-2) that rust-analyzer resolves elsewhere is a precision
// stop and fails the test; existing-row disagreements are reported. Opt-in,
// never run by CI:
//
//	GRAPHVEIN_RUST_METHOD_ORACLE=1                       the fixture (runs rust-analyzer)
//	GRAPHVEIN_RUST_METHOD_ORACLE_CORPUS=checkout=refs.jsonl[:...]
//	                                                     a checkout and the refs of its
//	                                                     scripts/oracle/rust_methods/run.sh run
//	GRAPHVEIN_RUST_METHOD_ORACLE_OUT=file                the non-agreeing sites (JSON lines)
func TestRustMethodCallOracle(t *testing.T) {
	type target struct{ root, refs string }
	var targets []target
	if os.Getenv("GRAPHVEIN_RUST_METHOD_ORACLE") == "1" {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(methodFixture)); err != nil {
			t.Fatal(err)
		}
		restoreIgnoreFiles(t, root)
		targets = append(targets, target{root, fixtureRefs(t, root)})
	}
	for _, pair := range filepath.SplitList(os.Getenv("GRAPHVEIN_RUST_METHOD_ORACLE_CORPUS")) {
		root, refs, ok := strings.Cut(pair, "=")
		if !ok {
			t.Fatalf("want checkout=refs.jsonl, got %q", pair)
		}
		targets = append(targets, target{root, refs})
	}
	if len(targets) == 0 {
		t.Skip("opt-in: set GRAPHVEIN_RUST_METHOD_ORACLE=1 or GRAPHVEIN_RUST_METHOD_ORACLE_CORPUS")
	}
	var out *os.File
	if p := os.Getenv("GRAPHVEIN_RUST_METHOD_ORACLE_OUT"); p != "" {
		var err error
		if out, err = os.Create(p); err != nil {
			t.Fatal(err)
		}
		defer out.Close()
	}
	for _, tg := range targets {
		compareMethodOracle(t, tg.root, tg.refs, out)
	}
}

// fixtureCrates lists the fixture's crates for rust-project.json, with
// only the fixture's own evil crate as a dependency.
func fixtureCrates(root string) []map[string]any {
	names := []string{"evil", "app", "app2", "app3", "app5", "app6", "app7", "app8", "app9", "app10", "app11", "app12", "app13", "app14", "app15", "app16", "app17", "app18", "app19", "outside", "j5a", "j5b", "j5c", "app20", "k7a", "k7b", "app21", "app22", "app23", "k7u", "k7r"}
	var out []map[string]any
	for _, name := range names {
		deps := []any{}
		switch name {
		case "app2", "app9", "app11", "app19":
			// evil is crate 0.
			deps = append(deps, map[string]any{"crate": 0, "name": "evil"})
		case "app20":
			// T113 Revision 6: the libraries j5a to j5c are crates 20 to 22.
			for i, lib := range []string{"j5a", "j5b", "j5c"} {
				deps = append(deps, map[string]any{"crate": 20 + i, "name": lib})
			}
		case "app21":
			// T113 Revision 7: k7a is crate 24 (ext21 is not in the fixture).
			deps = append(deps, map[string]any{"crate": 24, "name": "k7a"})
		case "k7u":
			// T113 Revision 7 (K7): `k7b` renames the package k7a (crate
			// 24), `k7a` the package k7b (crate 25).
			deps = append(deps, map[string]any{"crate": 24, "name": "k7b"}, map[string]any{"crate": 25, "name": "k7a"})
		}
		out = append(out, map[string]any{
			"display_name": name, "root_module": filepath.Join(root, name, "src", "lib.rs"), "edition": "2021",
			"deps": deps, "cfg": []string{"test"}, "is_workspace_member": true,
		})
	}
	return out
}

// fixtureRefs runs rust-analyzer on the fixture copy with a hand-written
// rust-project.json (the fixture's crates, no dependency: nothing is
// fetched or built).
func fixtureRefs(t *testing.T, root string) string {
	t.Helper()
	if _, err := exec.LookPath("rust-analyzer"); err != nil {
		t.Skip("rust-analyzer is not installed")
	}
	sysroot, err := exec.Command("rustc", "--print", "sysroot").Output()
	if err != nil {
		t.Skip("rustc is not installed")
	}
	sr := strings.TrimSpace(string(sysroot))
	project := map[string]any{
		"sysroot":     sr,
		"sysroot_src": filepath.Join(sr, "lib", "rustlib", "src", "rust", "library"),
		// The other crates (T109 Revisions 1 to 3) are read without their
		// dependencies: the fixture's proc macros do not run.
		"crates": fixtureCrates(root),
	}
	data, _ := json.Marshal(project)
	if err := os.WriteFile(filepath.Join(root, "rust-project.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	scip := filepath.Join(scratch, "index.scip")
	cmd := exec.Command("rust-analyzer", "scip", root, "--output", scip)
	cmd.Env = append(os.Environ(), "CARGO_HOME="+filepath.Join(scratch, "cargo-home"))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rust-analyzer scip: %v\n%s", err, b)
	}
	refs := filepath.Join(scratch, "refs.jsonl")
	tool, err := filepath.Abs("../../../scripts/oracle/rust_methods/main.go")
	if err != nil {
		t.Fatal(err)
	}
	in, _ := os.Open(scip)
	defer in.Close()
	f, _ := os.Create(refs)
	defer f.Close()
	run := exec.Command("go", "run", tool, "-phase", "refs")
	var stderr bytes.Buffer
	run.Stdin, run.Stdout, run.Stderr = in, f, &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("refs: %v\n%s", err, stderr.String())
	}
	return refs
}

func compareMethodOracle(t *testing.T, root, refsPath string, out *os.File) {
	t.Helper()
	var mu sync.Mutex
	claims := map[string]string{}
	claimed := map[string]string{}
	methodClaimHook = func(file string, span contract.Span, rows, target string) {
		mu.Lock()
		defer mu.Unlock()
		claims[fmt.Sprint(file, span)] = rows
		claimed[fmt.Sprint(file, span)] = target
	}
	run := runStructure(t, root)
	methodClaimHook = nil

	refs := map[string][]oracleRef{}
	data, err := os.ReadFile(refsPath)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r oracleRef
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		refs[r.File] = append(refs[r.File], r)
	}
	lines := map[string][]string{}
	text := func(file string, line, col, end int) string {
		ls, ok := lines[file]
		if !ok {
			b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
			ls = strings.Split(string(b), "\n")
			lines[file] = ls
		}
		if line < 0 || line >= len(ls) || col < 0 || end > len(ls[line]) || col > end {
			return ""
		}
		return ls[line][col:end]
	}
	nodes := map[string]contract.Node{}
	fns := map[string][]contract.Node{}
	for _, f := range run.files {
		for _, n := range f.Nodes {
			nodes[n.Identity] = n
			if (n.Kind == "function" || n.Kind == "method") && n.Span != nil {
				fns[n.File] = append(fns[n.File], n)
			}
		}
	}
	// innermost function or method node holding a 0-based position.
	innermost := func(file string, line, col int) string {
		pos := contract.Span{StartLine: line + 1, StartColumn: col, EndLine: line + 1, EndColumn: col}
		best := ""
		var bestSpan *contract.Span
		for _, n := range fns[file] {
			if within(pos, *n.Span) && (bestSpan == nil || within(*n.Span, *bestSpan)) {
				best, bestSpan = n.Identity, n.Span
			}
		}
		return best
	}
	edges := map[string][]string{}
	for _, e := range run.edges {
		if e.Kind == "calls" {
			k := fmt.Sprint(e.Evidence[0].File, e.Evidence[0].Span)
			edges[k] = append(edges[k], e.Target)
		}
	}
	type tally struct{ agree, wrong, unproven, missing int }
	counts := map[string]*tally{}
	bump := func(row string) *tally {
		if counts[row] == nil {
			counts[row] = &tally{}
		}
		return counts[row]
	}
	newWrong := 0
	var sink io.Writer = io.Discard
	if out != nil {
		sink = out
	}
	enc := json.NewEncoder(sink)
	for file, f := range run.files {
		if _, indexed := refs[file]; !indexed {
			continue
		}
		spans := make([]contract.Span, 0, len(f.Calls))
		for _, c := range f.Calls {
			spans = append(spans, c.Span)
		}
		for _, c := range f.Calls {
			name := c.StaticName
			if name == "" {
				name = lastSegment(c.Name)
			}
			if name == "" {
				continue
			}
			var ref *oracleRef
			for i := range refs[file] {
				r := &refs[file][i]
				pos := contract.Span{StartLine: r.Line + 1, StartColumn: r.Col, EndLine: r.Line + 1, EndColumn: r.EndCol}
				if !within(pos, c.Span) || text(file, r.Line, r.Col, r.EndCol) != name {
					continue
				}
				smallest := true
				for _, s := range spans {
					if s != c.Span && within(pos, s) && within(s, c.Span) {
						smallest = false
						break
					}
				}
				if smallest {
					ref = r
					break
				}
			}
			key := fmt.Sprint(file, c.Span)
			targets := edges[key]
			if len(targets) == 0 && claimed[key] != "" {
				// The edge holds the evidence of an earlier site with the
				// same source and target (facts.Finish merges them).
				targets = []string{claimed[key]}
			}
			row := claims[key]
			if row == "" {
				row = existingCallRow(c)
				if c.StaticName == "" || c.Name == "" {
					row = "RM-E2"
				}
			}
			lookupRow := strings.Fields(row)[0]
			raTarget := ""
			if ref != nil && ref.DefFile != "" {
				raTarget = innermost(ref.DefFile, ref.DefLine, ref.DefCol)
			}
			class := ""
			switch {
			case len(targets) == 0 && raTarget != "":
				class = "missing"
				bump("none").missing++
			case len(targets) == 0:
				continue
			case ref == nil:
				class = "unproven"
				bump(lookupRow).unproven++
			case len(targets) == 1 && targets[0] == raTarget:
				bump(lookupRow).agree++
				if out != nil && os.Getenv("GRAPHVEIN_RUST_METHOD_ORACLE_ALL") != "" {
					enc.Encode(map[string]any{"class": "agree", "rows": row, "file": file, "line": c.Span.StartLine, "graphvein": targets, "oracle": raTarget, "symbol": ref.Symbol})
				}
				continue
			default:
				class = "WRONG"
				bump(lookupRow).wrong++
				if lookupRow == "RM-1" || lookupRow == "RM-2" {
					newWrong++
				}
			}
			if out != nil {
				sym := ""
				if ref != nil {
					sym = ref.Symbol
				}
				enc.Encode(map[string]any{"class": class, "rows": row, "file": file, "line": c.Span.StartLine, "graphvein": targets, "oracle": raTarget, "symbol": sym})
			}
		}
	}
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := counts[k]
		t.Logf("%s %s: agree %d, WRONG %d, unproven %d, missing %d", filepath.Base(root), k, c.agree, c.wrong, c.unproven, c.missing)
	}
	if newWrong > 0 {
		t.Errorf("%s: %d RM-1/RM-2 edges disagree with rust-analyzer (precision stop)", root, newWrong)
	}
}
