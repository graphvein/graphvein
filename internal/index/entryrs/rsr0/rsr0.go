// Package rsr0 holds the Rust round-0 truth, the checks of a claim
// against it and the indexing helpers the Rust entry tests share
// (internal/index/entryrs and its shard packages): imported by tests only.
package rsr0

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// Truth is one run of a Rust round-0 probe
// (testdata/fixtures/entry-rs-round0.truth.jsonl, confirmed by the oracle
// scripts/oracle/entry_rs at the release each probe's lockfile selects):
// a program (its crate root and binary name), the features and build
// profile it was built with, and what it served. For clap, Served maps a
// command path ("" the root) to the handler that ran (exit 0) and Absent
// lists the paths that ran no handler (not a command, or a command that
// needs a subcommand); for rmcp, Tools maps a listed tool to the handler
// its call ran and Absent the tools not listed.
type Truth struct {
	Kind       string                    `json:"kind"`
	Program    string                    `json:"program"`
	Bin        string                    `json:"bin"`
	Features   []string                  `json:"features"`
	Profile    string                    `json:"profile"`
	Served     map[string]any            `json:"served"`
	Tools      map[string]any            `json:"tools"`
	Absent     []string                  `json:"absent"`
	Attributes map[string]map[string]any `json:"attributes"`
	Panics     bool                      `json:"panics"`
	Built      *bool                     `json:"built"`
}

// Probe is one round-0 probe with its allowed verdicts per tier.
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

// RepoRoot returns the repository's root (the nearest directory above the
// test's working directory that holds go.mod).
func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's working directory")
		}
		dir = parent
	}
}

// ReadProbes reads the public truth file of the Rust round 0.
func ReadProbes(t *testing.T) []Probe {
	t.Helper()
	f, err := os.Open(filepath.Join(RepoRoot(t), "testdata/fixtures/entry-rs-round0.truth.jsonl"))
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

// Check returns every claim of a probe that is neither the truth nor a
// refusal, nor (inferred) a claim naming an assumption the probe allows
// its truth to break.
func Check(p Probe, nodes []contract.Node, diags []contract.Diagnostic, tier string, breaks *int) []string {
	var problems []string
	panics := false
	for _, tr := range p.Truth {
		panics = panics || tr.Panics
	}
	for _, d := range diags {
		if d.Code == entry.CodeRegistrationError && !panics {
			problems = append(problems, "claims a startup panic, the probe does not panic: "+d.Message)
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
		if len(own) > 0 && tier != entry.TierFact && breaksAllowed(p, n) {
			*breaks++
			continue
		}
		problems = append(problems, own...)
	}
	return problems
}

// HandlerName returns the function name a handler identity ends with.
func HandlerName(identity string) string {
	_, _, q, err := contract.ParseIdentity(identity)
	if err != nil {
		return identity
	}
	if i := strings.LastIndex(q, "."); i >= 0 {
		q = q[i+1:]
	}
	if i := strings.LastIndex(q, "::"); i >= 0 {
		q = q[i+2:]
	}
	return q
}

func stringsOf(v any) ([]string, bool) {
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, x := range l {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func checkCommand(p Probe, n contract.Node) []string {
	var problems []string
	a := n.Attributes
	label := n.Identity
	parts, _ := stringsOf(a["path"])
	cmdPath := strings.Join(parts, " ")
	program, _ := a["program"].(string)
	file, _ := a["program_file"].(string)
	conditional, _ := a["conditional"].(bool)
	runnable, runKnown := a["runnable"].(bool)
	handler, _ := a["handler"].(string)
	unproven := handler == entry.HandlerUnproven
	// shadowed marks a repeated word's later registration (ECL-P2: an
	// `@n` identity with duplicate set, runnable false).
	duplicate, _ := a["duplicate"].(bool)
	shadowed := duplicate && runKnown && !runnable && (strings.Contains(label, "@") || strings.Contains(label, "%40"))
	var runs []Truth
	for _, tr := range p.Truth {
		if tr.Kind == "clap" && tr.Bin == program && tr.Program == file {
			runs = append(runs, tr)
		}
	}
	if len(runs) == 0 {
		return []string{fmt.Sprintf("%s: program %q (%s) is not one the probe runs", label, program, file)}
	}
	served, absent, panicked := 0, 0, 0
	for _, tr := range runs {
		if tr.Built != nil && !*tr.Built {
			continue
		}
		if tr.Panics {
			panicked++
			continue
		}
		raw, isServed := tr.Served[cmdPath]
		ran := ranNames(raw)
		switch {
		case isServed && shadowed:
			// A later registration of a repeated word: the run of its path
			// is the earlier registration's; this one never runs (its
			// claim, runnable false, holds whatever that run printed).
			served++
		case isServed:
			served++
			if runKnown && !runnable {
				problems = append(problems, fmt.Sprintf("%s: runnable false, run time %q", label, ran))
			}
			switch handler {
			case entry.HandlerFunction:
				if want := HandlerName(a["handler_identity"].(string)); !slices.Contains(ran, want) {
					problems = append(problems, fmt.Sprintf("%s: handler %s, run time %q", label, want, ran))
				}
			case entry.HandlerNone:
				problems = append(problems, fmt.Sprintf("%s: handler none, run time %q", label, ran))
			}
		case slices.Contains(tr.Absent, cmdPath):
			if runKnown && !runnable || handler == entry.HandlerNone {
				served++
				continue
			}
			if (handler == entry.HandlerFunction || handler == entry.HandlerInline) && (!runKnown || runnable) && !conditional && runKnown {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time none", label, handler))
			}
			absent++
		default:
			// A path the oracle did not run is not observed.
			continue
		}
		attrs := tr.Attributes[cmdPath]
		if v, ok := a["hidden"].(bool); ok {
			if want, ok := attrs["hidden"].(bool); ok && v != want {
				problems = append(problems, fmt.Sprintf("%s: hidden %v, run time %v", label, v, want))
			}
		}
		if got, ok := stringsOf(a["aliases"]); ok {
			if want, ok := stringsOf(attrs["aliases"]); ok {
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					problems = append(problems, fmt.Sprintf("%s: aliases %v, run time %v", label, got, want))
				}
			}
		}
		if want, ok := attrs["runnable"].(bool); ok && runKnown && want != runnable {
			problems = append(problems, fmt.Sprintf("%s: runnable %v, run time %v", label, runnable, want))
		}
	}
	switch {
	case served+absent == 0 && panicked > 0:
		if !unproven && handler != entry.HandlerNone {
			problems = append(problems, label+": claimed with a handler, every run panics")
		}
	case !conditional && absent > 0 && runKnown && runnable && !unproven:
		problems = append(problems, fmt.Sprintf("%s: unconditional, absent in %d run(s)", label, absent))
	}
	return problems
}

func checkTool(p Probe, n contract.Node) []string {
	var problems []string
	a := n.Attributes
	label := n.Identity
	name, _ := a["name"].(string)
	conditional, _ := a["conditional"].(bool)
	changed, _ := a["runtime_changed"].(bool)
	handler, _ := a["handler"].(string)
	served, absent, runs := 0, 0, 0
	for _, tr := range p.Truth {
		if tr.Kind != "rmcp" || tr.Built != nil && !*tr.Built {
			continue
		}
		runs++
		raw, ok := tr.Tools[name]
		ran := ranNames(raw)
		switch {
		case ok:
			served++
			if handler == entry.HandlerFunction {
				if want := HandlerName(a["handler_identity"].(string)); !slices.Contains(ran, want) {
					problems = append(problems, fmt.Sprintf("%s: handler %s, run time %q", label, want, ran))
				}
			}
		case slices.Contains(tr.Absent, name):
			absent++
		}
	}
	if runs == 0 {
		return []string{label + ": the probe runs no MCP server"}
	}
	if s, ok := a["served"].(bool); ok && s && !conditional && !changed && absent > 0 {
		problems = append(problems, fmt.Sprintf("%s: served, absent in %d run(s)", label, absent))
	}
	if !conditional && !changed && served == 0 && absent > 0 && handler == entry.HandlerFunction {
		problems = append(problems, fmt.Sprintf("%s: claimed with a handler, never listed", label))
	}
	return problems
}

// ranNames returns the handlers a run printed (one name or a list).
func ranNames(raw any) []string {
	switch v := raw.(type) {
	case string:
		return []string{v}
	case []any:
		out, _ := stringsOf(v)
		return out
	}
	return nil
}

func breaksAllowed(p Probe, n contract.Node) bool {
	ids, _ := stringsOf(n.Attributes["assumes"])
	for _, id := range ids {
		if slices.Contains(p.Allowed.Breaks, id) {
			return true
		}
	}
	return false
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

// Records indexes a fixture (a directory under testdata/fixtures) and
// returns its cli_command and mcp_tool nodes, the edges touching them and
// the entry diagnostics, in stream order, with the tier switches as the
// caller set them.
func Records(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(RepoRoot(t), "testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return RecordsAt(t, root)
}

// RecordsAt indexes a directory as Records does.
func RecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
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
