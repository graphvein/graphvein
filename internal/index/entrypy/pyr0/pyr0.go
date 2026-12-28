// Package pyr0 holds the Python round-0 truth, the checks of a claim
// against it and the indexing helpers the Python entry tests share
// (internal/index/entrypy and its round-0 parts): imported by tests only.
package pyr0

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/index/entryts/tsr0"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// repoRoot is the repository's root, set by ReadProbes.
var repoRoot string

// ShippedTier names the third pass of round 0: the inferred tier table
// as shipped (entry.PythonInferred) with the Python fact tier on, whose
// claims are judged as the inferred tier's.
const ShippedTier = "shipped"

// InferredOnlyTier names the fourth pass of round 0: the table as shipped
// with the Python fact tier off, as Python ships in v0.4.1
// (entry.SetPythonFactTier): every record is inferred, names EA-3 and
// EA-7, and its claims are judged as the inferred tier's.
const InferredOnlyTier = "inferred-only"

// Truth is one run of a Python round-0 probe
// (testdata/fixtures/entry-py-round0.truth.jsonl, confirmed by the oracle
// scripts/oracle/entry_py at the release each probe selects): a program
// (a console script or `python -m`), the environment it ran with, and
// what it served.
type Truth struct {
	Kind    string            `json:"kind"`
	Program string            `json:"program"`
	Entry   string            `json:"entry"`
	Env     map[string]string `json:"env"`
	// Served maps a command path ("" the root) to the function that ran,
	// or the chain of callbacks that ran (the last is the command's own).
	Served     map[string]any            `json:"served"`
	Tools      map[string]any            `json:"tools"`
	Absent     []string                  `json:"absent"`
	Attributes map[string]map[string]any `json:"attributes"`
	Throws     *string                   `json:"throws"`
}

type Probe struct {
	ID      string  `json:"id"`
	Fixture string  `json:"fixture"`
	Family  string  `json:"family"`
	Truth   []Truth `json:"truth"`
	Allowed struct {
		Fact     []string `json:"fact"`
		Inferred []string `json:"inferred"`
		Breaks   []string `json:"breaks"`
	} `json:"allowed"`
}

func ReadProbes(t *testing.T) []Probe {
	t.Helper()
	repoRoot = tsr0.RepoRoot(t)
	f, err := os.Open(filepath.Join(repoRoot, "testdata/fixtures/entry-py-round0.truth.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []Probe
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var p Probe
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// Check returns every claim of a probe that is neither the truth
// nor a refusal, nor (inferred) a claim naming an assumption the probe
// allows it to break.
func Check(p Probe, nodes []contract.Node, diags []contract.Diagnostic, tier string, breaks *int) []string {
	var problems []string
	throws := false
	for _, tr := range p.Truth {
		throws = throws || tr.Throws != nil
	}
	for _, d := range diags {
		if d.Code == entry.CodeRegistrationError && !throws {
			problems = append(problems, "claims a startup throw, the probe does not throw: "+d.Message)
		}
	}
	refuseOnly := !slices.Contains(p.Allowed.Fact, "truth") && tier == entry.TierFact ||
		!slices.Contains(p.Allowed.Inferred, "truth") && tier != entry.TierFact
	for _, n := range nodes {
		if n.Attributes["scope"] == "test" {
			continue
		}
		if refuseOnly {
			problems = append(problems, n.Identity+": the probe allows only a refusal")
			continue
		}
		var own []string
		if n.Kind == entry.KindCommand {
			own = checkCommand(p, n)
		} else {
			own = checkTool(p, n)
		}
		if len(own) > 0 && tier != entry.TierFact && tsr0.BreaksAllowed(p.Allowed.Breaks, n) {
			*breaks++
			continue
		}
		problems = append(problems, own...)
	}
	return problems
}

// runMatches reports whether a truth run is the program a record was
// claimed for: a console script by its name, a `python -m` run by the
// module of the file run as __main__.
func runMatches(tr Truth, n contract.Node) bool {
	program, _ := n.Attributes["program"].(string)
	file, _ := n.Attributes["program_file"].(string)
	kind, rest, _ := strings.Cut(tr.Entry, ":")
	switch kind {
	case "script":
		return program != "" && program == tr.Program
	case "module":
		if program != "" {
			return false
		}
		mod := strings.TrimSuffix(file, ".py")
		mod = strings.TrimSuffix(strings.TrimSuffix(mod, "/__main__"), "/__init__")
		mod = strings.ReplaceAll(mod, "/", ".")
		return mod == rest || strings.HasSuffix(mod, "."+rest)
	}
	return false
}

// servedBy is the function that ran for a path ("" when none did).
func servedBy(raw any) string {
	switch v := raw.(type) {
	case string:
		return v
	case []any:
		if len(v) == 0 {
			return ""
		}
		return fmt.Sprint(v[len(v)-1])
	}
	return ""
}

func checkCommand(p Probe, n contract.Node) []string {
	var problems []string
	a := n.Attributes
	label := n.Identity
	var parts []string
	for _, x := range a["path"].([]any) {
		parts = append(parts, x.(string))
	}
	cmdPath := strings.Join(parts, " ")
	conditional, _ := a["conditional"].(bool)
	unproven := a["handler"] == entry.HandlerUnproven
	var runs []Truth
	for _, tr := range p.Truth {
		if (tr.Kind == "click" || tr.Kind == "typer") && runMatches(tr, n) {
			runs = append(runs, tr)
		}
	}
	if len(runs) == 0 && declaredScript(p, a["program"]) {
		// A console or gui script of the probe's project the oracle did
		// not run (the probe's gui script): not observed.
		return nil
	}
	if len(runs) == 0 {
		return []string{fmt.Sprintf("%s: program %v (%v) is not one the probe runs", label, a["program"], a["program_file"])}
	}
	served, absent, quiet, panicked := 0, 0, 0, 0
	for _, tr := range runs {
		if tr.Throws != nil {
			panicked++
			continue
		}
		if slices.Contains(tr.Absent, cmdPath) {
			absent++
			continue
		}
		raw, ok := tr.Served[cmdPath]
		if !ok {
			// A path the oracle did not run is not observed.
			continue
		}
		handler := servedBy(raw)
		served++
		if runnable, ok := a["runnable"].(bool); ok && a["handler"] != entry.HandlerNone && runnable != (handler != "") {
			problems = append(problems, fmt.Sprintf("%s: runnable %v, run time %q", label, runnable, handler))
		}
		switch a["handler"] {
		case entry.HandlerFunction:
			if want := tsr0.HandlerName(a["handler_identity"].(string)); want != handler {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time %q", label, want, handler))
			}
		case entry.HandlerNone:
			if s, isStr := raw.(string); isStr && s != "" {
				problems = append(problems, fmt.Sprintf("%s: handler none, run time %q", label, s))
			}
		}
		if v, ok := a["hidden"].(bool); ok {
			if want, ok := tr.Attributes[cmdPath]["hidden"].(bool); ok && v != want {
				problems = append(problems, fmt.Sprintf("%s: hidden %v, run time %v", label, v, want))
			}
		}
	}
	if served+absent+quiet+panicked == 0 {
		return problems
	}
	return append(problems, tsr0.Presence(label, conditional, false, unproven, false, false, served, absent, quiet, panicked)...)
}

func checkTool(p Probe, n contract.Node) []string {
	var problems []string
	a := n.Attributes
	label := n.Identity
	name := a["name"].(string)
	conditional, _ := a["conditional"].(bool)
	changed, _ := a["runtime_changed"].(bool)
	if unknown, _ := a["runtime_changed_unknown"].(bool); unknown {
		changed = true
	}
	unproven := a["handler"] == entry.HandlerUnproven
	served, absent, quiet, panicked, runs := 0, 0, 0, 0, 0
	for _, tr := range p.Truth {
		if tr.Kind != "mcp" && tr.Kind != "fastmcp" || !runMatches(tr, n) {
			continue
		}
		runs++
		if tr.Throws != nil {
			panicked++
			continue
		}
		if slices.Contains(tr.Absent, name) {
			absent++
			continue
		}
		raw, ok := tr.Tools[name]
		if !ok {
			quiet++
			continue
		}
		served++
		if a["handler"] == entry.HandlerFunction {
			if want := tsr0.HandlerName(a["handler_identity"].(string)); servedBy(raw) != want {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time %v", label, want, raw))
			}
		}
	}
	if runs == 0 && importOnly(p) {
		// The probe runs its server only through a launcher that imports
		// the module (`fastmcp run module:obj`), which the rows do not
		// model as a program: a claim for the module's own `-m` run is
		// not observed.
		return nil
	}
	if runs == 0 {
		return []string{fmt.Sprintf("%s: the probe runs no MCP server for %v", label, path.Base(fmt.Sprint(a["program_file"])))}
	}
	return append(problems, tsr0.Presence(label, conditional, changed, unproven, false, false, served, absent, quiet, panicked)...)
}

// importOnly reports a probe whose every run is a launcher importing
// the module (entry "import:").
func importOnly(p Probe) bool {
	for _, tr := range p.Truth {
		if !strings.HasPrefix(tr.Entry, "import:") {
			return false
		}
	}
	return len(p.Truth) > 0
}

// declaredScript reports a script name the probe's pyproject.toml
// declares under [project.gui-scripts].
func declaredScript(p Probe, program any) bool {
	name, _ := program.(string)
	if name == "" {
		return false
	}
	src, err := os.ReadFile(filepath.Join(repoRoot, p.Fixture, "pyproject.toml"))
	if err != nil {
		return false
	}
	_, gui, ok := strings.Cut(string(src), "[project.gui-scripts]")
	return ok && strings.Contains(gui, name+" =")
}

func options(t *testing.T) index.Options {
	return index.Options{Repository: "fixture", GeneratedAt: "2026-10-05T00:00:00Z", Parser: parse.Options{Workers: 4, CacheDir: parsetest.CacheDir(t)}}
}

func open(t *testing.T) store.Store {
	t.Helper()
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func emit(t *testing.T, root string, s store.Store, opt index.Options) []byte {
	t.Helper()
	var b bytes.Buffer
	if _, err := index.Emit(context.Background(), root, s, &b, opt); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(context.Background(), bytes.NewReader(b.Bytes()), s); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Records indexes an entry fixture (a directory under testdata/fixtures)
// and returns its cli_command and mcp_tool nodes, the edges touching
// them and the entry diagnostics, in stream order.
func Records(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(tsr0.RepoRoot(t), "testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return RecordsAt(t, root)
}

// Shipped makes RecordsAt read the inferred tier table as shipped
// (entry.PythonInferred) instead of the fact tier.
var Shipped bool

// TierFixed makes RecordsAt leave the tier switches as the caller set
// them (a group of parallel subtests indexing in one tier).
var TierFixed bool

// RecordsAt indexes a directory and returns its entry records as Records
// does: the fact tier (no assumption set admitted), unless the test
// override switches the inferred tier on, Shipped asks for the table as
// shipped or TierFixed leaves the switches as they are.
func RecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	if !Shipped && !TierFixed {
		defer entry.SetFactOnly()()
	}
	data := emit(t, root, open(t), options(t))
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var head struct {
			Type string `json:"type"`
			Kind string `json:"kind"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatal(err)
		}
		switch {
		case head.Type == "node" && (head.Kind == entry.KindCommand || head.Kind == entry.KindTool):
			var n contract.Node
			if err := json.Unmarshal(line, &n); err != nil {
				t.Fatal(err)
			}
			nodes = append(nodes, n)
		case head.Type == "edge":
			var e contract.Edge
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(e.Target, entry.KindCommand+":") || strings.HasPrefix(e.Target, entry.KindTool+":") {
				edges = append(edges, e)
			}
		case head.Type == "diagnostic" && slices.Contains(entry.DiagnosticCodes, head.Code):
			var d contract.Diagnostic
			if err := json.Unmarshal(line, &d); err != nil {
				t.Fatal(err)
			}
			diags = append(diags, d)
		}
	}
	return nodes, edges, diags
}

// ProgramsLock is a uv.lock locking click 8.5.1 and typer 0.29.2 from
// PyPI for the project "p" (fact tier, GPY-24..GPY-28).
const ProgramsLock = `version = 1
revision = 3
requires-python = ">=3.14"

[[package]]
name = "click"
version = "8.5.1"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "typer"
version = "0.29.2"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "fastmcp"
version = "4.2.5"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "p"
version = "0.1.0"
source = { editable = "." }

[package.metadata]
requires-dist = [{ name = "click", specifier = "==8.5.1" }, { name = "typer", specifier = "==0.29.2" }, { name = "fastmcp", specifier = "==4.2.5" }]
`

const ProgramsProject = `[project]
name = "p"
version = "0.1.0"
requires-python = ">=3.14"
dependencies = ["click==8.5.1", "typer==0.29.2", "fastmcp==4.2.5"]
`

// ProgramRecords indexes a Python project written from files (the
// pyproject above and, when lock is set, the uv.lock) and returns one
// line per record: "<program>|<program_file>|<path or tool>|<handler>",
// with the tier of each record.
func ProgramRecords(t *testing.T, files map[string]string, lock, inferred bool) []string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{"pyproject.toml": ProgramsProject}
	if lock {
		all["uv.lock"] = ProgramsLock
	}
	for k, v := range files {
		all[k] = v
	}
	for name, src := range all {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var nodes []contract.Node
	func() {
		if os.Getenv("PY_TRACE") != "" {
			defer entry.SetPythonTrace(func(l string) { t.Log(l) })()
		}
		if inferred && !TierFixed {
			defer entry.SetInferredOverride(0.8)()
		}
		var diags []contract.Diagnostic
		nodes, _, diags = RecordsAt(t, root)
		if os.Getenv("PY_TRACE") != "" {
			for _, d := range diags {
				t.Log("DIAG", d.Code, d.Message)
			}
		}
	}()
	return RecordLines(nodes, inferred)
}

// RecordLines formats Python entry records as ProgramRecords lists
// them (the inferred view of a refined record when inferred is set).
func RecordLines(nodes []contract.Node, inferred bool) []string {
	var out []string
	for _, n := range nodes {
		view := n
		if v, refined := entry.InferredView(n); refined && inferred {
			view = v
		}
		a := view.Attributes
		what := ""
		if n.Kind == entry.KindTool {
			what = "tool " + a["name"].(string)
		} else {
			var parts []string
			for _, x := range a["path"].([]any) {
				parts = append(parts, x.(string))
			}
			what = "cmd [" + strings.Join(parts, " ") + "]"
		}
		h, _ := a["handler"].(string)
		if id, ok := a["handler_identity"].(string); ok {
			h = tsr0.HandlerName(id)
		}
		prog, _ := a["program"].(string)
		file, _ := a["program_file"].(string)
		cond := ""
		if c, _ := a["conditional"].(bool); c {
			cond = " conditional"
		}
		out = append(out, prog+"|"+file+"|"+what+"|"+h+cond)
	}
	sort.Strings(out)
	return out
}
