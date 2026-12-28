// Package tsr0 holds the TypeScript round-0 truth, the checks of a
// claim against it and the indexing helpers the TypeScript entry tests
// share (internal/index/entryts, internal/index/entrytslines): imported
// by tests only.
package tsr0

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

// Truth is one run of a TypeScript round-0 probe
// (testdata/fixtures/entry-ts-round0.truth.jsonl, confirmed by the oracle
// scripts/oracle/entry_ts at the release each probe pins): a program, the
// environment it ran with, and what it served.
type Truth struct {
	Kind    string            `json:"kind"`
	Program string            `json:"program"`
	Env     map[string]string `json:"env"`
	// Argv are the words after the program of an MCP run (a command
	// whose handler starts the server, row EMT-K4).
	Argv []string `json:"argv"`
	// Served maps a command path ("" the root) to the name of the
	// function that ran ("executable:<name>" for an executable
	// subcommand, "" when nothing ran).
	Served     map[string]any            `json:"served"`
	Absent     []string                  `json:"absent"`
	Attributes map[string]map[string]any `json:"attributes"`
	Tools      map[string]map[string]any `json:"tools"`
	Throws     *string                   `json:"throws"`
}

// Probe is one round-0 probe of the public truth file: its fixture, its
// runs and the verdicts each tier may give.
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

// RepoRoot returns the repository's root: the nearest directory above the
// test's working directory (its package directory) that holds go.mod, so
// that test packages at any depth find the fixtures.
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

// ReadProbes reads the public truth file of the TypeScript round 0.
func ReadProbes(t *testing.T) []Probe {
	t.Helper()
	f, err := os.Open(filepath.Join(RepoRoot(t), "testdata/fixtures/entry-ts-round0.truth.jsonl"))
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
// allows it to break, nor (either tier) a claim on a program that breaks
// the standing premise EP-1 (the probe's allowed breaks name it).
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
		if len(own) > 0 && (premiseAllowed(p) || tier != entry.TierFact && breaksAllowed(p, n)) {
			// A claim on a program its runtime rejects breaks only the
			// standing premise EP-1 (fact and inferred alike); an
			// inferred claim may differ from the truth when it names an
			// assumption the probe breaks.
			*breaks++
			continue
		}
		problems = append(problems, own...)
	}
	return problems
}

// HandlerName is the function name a handler identity names.
func HandlerName(identity string) string {
	_, _, name, err := contract.ParseIdentity(identity)
	if err != nil {
		return identity
	}
	if i := strings.LastIndexAny(name, ".#"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func checkCommand(p Probe, n contract.Node) []string {
	var problems []string
	a := n.Attributes
	label := n.Identity
	programFile, _ := a["program_file"].(string)
	var parts []string
	for _, x := range a["path"].([]any) {
		parts = append(parts, x.(string))
	}
	cmdPath := strings.Join(parts, " ")
	conditional, _ := a["conditional"].(bool)
	unproven := a["handler"] == entry.HandlerUnproven
	var runs []Truth
	for _, tr := range p.Truth {
		if tr.Kind != "mcp" && tr.Program == programFile {
			runs = append(runs, tr)
		}
	}
	if len(runs) == 0 {
		return []string{fmt.Sprintf("%s: program file %q is not one the probe runs", label, programFile)}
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
		handler := fmt.Sprint(raw)
		if raw == nil {
			handler = ""
		}
		if !ok && cmdPath != "" {
			// A path the oracle did not run is not observed.
			continue
		}
		served++
		if runnable, ok := a["runnable"].(bool); ok && runnable != (handler != "") {
			problems = append(problems, fmt.Sprintf("%s: runnable %v, run time %q", label, runnable, handler))
		}
		switch a["handler"] {
		case entry.HandlerFunction:
			if want := HandlerName(a["handler_identity"].(string)); want != handler {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time %q", label, want, handler))
			}
		case entry.HandlerNone:
			if handler != "" {
				problems = append(problems, fmt.Sprintf("%s: handler none, run time %q", label, handler))
			}
		case entry.HandlerInline:
			if handler == "" || strings.HasPrefix(handler, "executable:") {
				problems = append(problems, fmt.Sprintf("%s: handler inline, run time %q", label, handler))
			}
		case entry.HandlerExecutable:
			if !strings.HasPrefix(handler, "executable:") {
				problems = append(problems, fmt.Sprintf("%s: handler executable, run time %q", label, handler))
			}
		}
		if v, ok := a["hidden"].(bool); ok {
			want, _ := tr.Attributes[cmdPath]["hidden"].(bool)
			if v != want {
				problems = append(problems, fmt.Sprintf("%s: hidden %v, run time %v", label, v, want))
			}
		}
		if list, ok := a["aliases"].([]any); ok && !conditional {
			for _, x := range list {
				alias := strings.Join(append(append([]string(nil), parts[:len(parts)-1]...), x.(string)), " ")
				if h, ok := tr.Served[alias]; !ok || fmt.Sprint(h) != handler {
					problems = append(problems, fmt.Sprintf("%s: alias %v not served as the command (%q)", label, x, h))
				}
			}
		}
	}
	if served+absent+quiet+panicked == 0 {
		// No run observed the path.
		return problems
	}
	if served+absent+quiet == 0 {
		// Every run of the program throws before it serves: no claim of
		// it stands, in either tier (a throw the probe shows in its own
		// code or a library check the oracle ran).
		return append(problems, label+": claimed, every run of its program throws")
	}
	return append(problems, presence(label, conditional, false, unproven, false, false, served, absent, quiet, panicked)...)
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
	// A tool a command's handler serves (EMT-K4) is judged by the runs of
	// that command; any other tool by the runs without arguments.
	started := ""
	if id, ok := a["started_by"].(string); ok {
		_, _, name, err := contract.ParseIdentity(id)
		if err != nil {
			return []string{label + ": started_by " + id + " is no identity"}
		}
		if i := strings.Index(name, "CLI"); i >= 0 {
			started = strings.TrimSpace(name[i+len("CLI"):])
		}
		if !conditional {
			problems = append(problems, label+": started by a command but not conditional")
		}
	}
	served, absent, quiet, panicked := 0, 0, 0, 0
	runs := 0
	programFile, _ := a["program_file"].(string)
	for _, tr := range p.Truth {
		// A probe may run several MCP programs: a tool is judged by the
		// runs of its own program.
		if tr.Kind != "mcp" || strings.Join(tr.Argv, " ") != started || programFile != "" && tr.Program != programFile {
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
		tool, ok := tr.Tools[name]
		if !ok {
			// Every tool a run lists is in Tools: not listed is not served.
			quiet++
			continue
		}
		served++
		if a["handler"] == entry.HandlerFunction {
			if want := HandlerName(a["handler_identity"].(string)); tool["handler"] != want {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time %v", label, want, tool["handler"]))
			}
		}
		if title, ok := a["title"].(string); ok && tool["title"] != title {
			problems = append(problems, fmt.Sprintf("%s: title %q, run time %v", label, title, tool["title"]))
		}
		if a["title"] == nil && a["title_unknown"] == nil {
			if tt, ok := tool["title"].(string); ok && tt != "" {
				problems = append(problems, fmt.Sprintf("%s: no title, run time %q", label, tt))
			}
		}
		for _, k := range []string{"read_only", "destructive"} {
			if v, ok := a[k].(bool); ok {
				if w, ok := tool[k].(bool); !ok || w != v {
					problems = append(problems, fmt.Sprintf("%s: %s %v, run time %v", label, k, v, tool[k]))
				}
			}
		}
	}
	if runs == 0 {
		return []string{label + ": the probe runs no MCP server"}
	}
	if panicked > 0 && served+absent+quiet == 0 {
		return append(problems, label+": claimed, every run of its server throws")
	}
	return append(problems, presence(label, conditional, changed, unproven, false, false, served, absent, quiet, panicked)...)
}

// The index helpers of internal/index's tests (index_test.go), for the
// TypeScript entry point tests that run in this package of their own (so that no
// test package runs near go test's default time limit).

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

func emit(t *testing.T, root string, s store.Store, opt index.Options) ([]byte, index.Summary, store.Writes) {
	t.Helper()
	var b bytes.Buffer
	summary, err := index.Emit(context.Background(), root, s, &b, opt)
	if err != nil {
		t.Fatal(err)
	}
	writes, err := ingest.StreamWithWrites(context.Background(), bytes.NewReader(b.Bytes()), s)
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), summary, writes
}

// Records indexes an entry fixture and returns its
// cli_command and mcp_tool nodes, the edges touching them and the entry
// diagnostics, in stream order.
func Records(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(RepoRoot(t), "testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return RecordsAt(t, root)
}

// Shipped makes RecordsAt read the inferred tier table as
// shipped (entry.TypeScriptInferred) instead of the fact tier.
var Shipped bool

// RecordsAt indexes a directory and returns its entry records as
// Records does: the fact tier (no assumption set admitted), unless
// the test override switches the inferred tier on or Shipped asks
// for the table as shipped.
func RecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	if !Shipped {
		defer entry.SetFactOnly()()
	}
	data, _, _ := emit(t, root, open(t), options(t))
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

// ShippedTier names the third pass of round 0: the inferred tier table
// as shipped (entry.TypeScriptInferred), whose claims are judged as the
// inferred tier's.
const ShippedTier = "shipped"

// InferredOnlyTier names the fourth pass of round 0: the table as shipped
// with the TypeScript fact tier off, as TypeScript ships in v0.4.0
// (entry.SetTypeScriptFactTier): every record is inferred, and its claims
// are judged as the inferred tier's.
const InferredOnlyTier = "inferred-only"

// breaks reports an inferred claim naming an assumption the
// probe allows its truth to break.
// premiseAllowed reports a probe whose program is not valid for the
// runtime that starts it (allowed breaks name the standing premise EP-1,
// entry.Premise): a claim on it, in either tier, breaks only the premise.
func premiseAllowed(p Probe) bool {
	return slices.Contains(p.Allowed.Breaks, entry.Premise.ID)
}

func breaksAllowed(p Probe, n contract.Node) bool {
	var ids []string
	switch list := n.Attributes["assumes"].(type) {
	case []string:
		ids = list
	case []any:
		for _, x := range list {
			if id, ok := x.(string); ok {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		if slices.Contains(p.Allowed.Breaks, id) {
			return true
		}
	}
	return false
}

// presence checks where a claim is served against the truth's
// runs. A run that panics or exits serves nothing and decides nothing
// about presence: the probes force conditional branches in their extra
// run, and an unconditional claim holds for the runs that reach
// serving. An unconditional claim must be served in every run that
// serves; a conditional one in some run, unless its file is configured
// code the oracle's platform does not build, or the claim withholds its
// handler (or names a startup panic) and the runs that would register it
// panic. A probe whose every run panics serves nothing: only a claim
// without a handler or with a claimed panic may stand.
func presence(label string, conditional, changed, unproven, errored, constrained bool, served, absent, quiet, panicked int) []string {
	switch {
	case served+absent+quiet == 0:
		if !unproven && !errored {
			return []string{label + ": claimed with a handler, every run panics"}
		}
	case conditional || changed:
		if served == 0 && !constrained && !changed && !((unproven || errored) && panicked > 0) {
			return []string{label + ": claimed conditionally, never served"}
		}
	case absent > 0:
		return []string{fmt.Sprintf("%s: unconditional, absent in %d run(s)", label, absent)}
	case quiet > 0:
		return []string{fmt.Sprintf("%s: unconditional, not served in %d run(s)", label, quiet)}
	}
	return nil
}

// Presence is presence for the other language families' round 0
// (internal/index/entrypy): the same rule on where a claim is served.
func Presence(label string, conditional, changed, unproven, errored, constrained bool, served, absent, quiet, panicked int) []string {
	return presence(label, conditional, changed, unproven, errored, constrained, served, absent, quiet, panicked)
}

// BreaksAllowed reports an inferred claim naming an assumption the
// allowed breaks list (the other language families' round 0).
func BreaksAllowed(allowed []string, n contract.Node) bool {
	var p Probe
	p.Allowed.Breaks = allowed
	return breaksAllowed(p, n)
}

// PremiseAllowed reports allowed breaks naming the standing premise EP-1.
func PremiseAllowed(allowed []string) bool {
	return slices.Contains(allowed, entry.Premise.ID)
}
