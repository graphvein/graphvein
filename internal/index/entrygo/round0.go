package entrygo

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
)

// round0Truth is one entry of a probe's run-time truth
// (testdata/fixtures/entry-go-round0.truth.jsonl, confirmed by the Go
// oracle at the versions each probe selects): a cobra program or an MCP
// server as one call of the driver serves it in the listed modes.
type round0Truth struct {
	Kind    string `json:"kind"`
	Call    string `json:"call"`
	Program string `json:"program"`
	// Served maps a command path ("" the root) to the runtime name of its
	// handler ("" when it runs nothing).
	Served     map[string]string         `json:"served"`
	Absent     []string                  `json:"absent"`
	Defaults   []string                  `json:"defaults"`
	Attributes map[string]map[string]any `json:"attributes"`
	Server     string                    `json:"server"`
	Tools      map[string]map[string]any `json:"tools"`
	Modes      []string                  `json:"modes"`
	Panic      *string                   `json:"panic"`
}

type round0Probe struct {
	ID      string        `json:"id"`
	Fixture string        `json:"fixture"`
	Family  string        `json:"family"`
	Truth   []round0Truth `json:"truth"`
	Allowed struct {
		Fact     []string `json:"fact"`
		Inferred []string `json:"inferred"`
		Breaks   []string `json:"breaks"`
	} `json:"allowed"`
}

func readRound0(t *testing.T) []round0Probe {
	t.Helper()
	f, err := os.Open(filepath.Join(RepoRoot(t), "testdata/fixtures/entry-go-round0.truth.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []round0Probe
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var p round0Probe
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// round0Shipped names the third pass of round 0: the inferred tier table as
// shipped (entry.GoInferred), whose claims are judged as the inferred
// tier's.
const round0Shipped = "shipped"

// Shards is the number of parts round 0 runs in, one test package each
// (entrygo/shard1 to shard3).
const Shards = 3

// Round0 is the part shard (0 to Shards-1) of TestEntryRound0Go, which
// indexes the round-0 probes of the Go family (59
// run-confirmed review probes, 17 probes of the grammar rows of control
// flow, goroutines, scopes, callee syntax and startup checks per program,
// 11 probes of the startup checks that may run and the exits that end the
// program, 3 probes of the calls the pass cannot follow (EA-5), and 6
// probes of the construction of a server held in a field, a parameter or
// a function's result (EMG-K1), and 11 probes of the fixes of the
// independent review RG (short-circuit operands, go and defer arguments,
// registrations no run makes, initialization order, unreachable command
// words and help shadowing, jsonschema tags, vendored and replaced library
// code), and 11 probes of the fixes of the verification VF (exported
// names, declarations selected per build, a workspace's vendor directory,
// case-insensitive matching, deciding literals in initializers and called
// literals, deferred registrations, initialization order per program,
// versioned replaces, import names), and 19 probes of the second review
// RG2 and its fixes (os.Args only read, init order in a package with cgo
// files, go-sdk schemas in and outside the accepted shapes, local types and
// type parameters, string literals), and 20 probes of the verification
// VF2 and its fixes (builtins shadowed in the package block, range and
// select targets as stores, os.Args written by another module of the
// build or outside the repository (EA-6), libraries supplied by a module
// of the build, files no build selects), and 8 probes of the predeclared
// constants and zero value declared by the program (true, false and nil
// shadowed by a local or a package-level declaration, and near misses in
// files the build does not select; unit GF9;
// testdata/fixtures/entry-go-round0)
// in both tiers: the fact tier (no
// assumption set admitted), the inferred tier switched on by the test
// override (every set admitted), and the table as shipped
// (entry.GoInferred, judged as the inferred tier). In each pass every
// claim must equal the run-time
// truth or refuse (design record D7); an inferred claim may also differ
// from the truth when it names an assumption the probe's truth breaks and
// the probe allows that verdict ("breaks EA-n": a startup check the rows
// do not evaluate fails, decision 2026-12-03; middleware answers a call
// without the registered handler, EA-4; replaced library code behaves
// unlike the release read, EA-2; code outside the repository rewrites
// the arguments, EA-6). The fact tier must emit no
// inferred record.
//
// Part shard checks the probes whose position in the truth file is shard
// modulo Shards, so the parts together check every probe exactly once.
func Round0(t *testing.T, shard int) {
	if shard < 0 || shard >= Shards {
		t.Fatalf("shard %d outside 0 to %d", shard, Shards-1)
	}
	// One test package per part: shard1 to shard<Shards>, no more.
	root := RepoRoot(t)
	dir := filepath.Join(root, "internal/index/entrygo")
	for n := 1; n <= Shards+1; n++ {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("shard%d", n)))
		if exists := err == nil; exists != (n <= Shards) {
			t.Fatalf("the test packages of the parts are not shard1 to shard%d (shard%d: exists %v)", Shards, n, exists)
		}
	}
	all := readRound0(t)
	if len(all) != 165 {
		t.Fatalf("%d round-0 probes, want 165", len(all))
	}
	var probes []round0Probe
	for i, p := range all {
		if i%Shards == shard {
			probes = append(probes, p)
		}
	}
	inferredSeen, shippedSeen, breaks := 0, 0, 0
	for _, tier := range []string{entry.TierFact, entry.TierInferred, round0Shipped} {
		for _, p := range probes {
			for _, id := range p.Allowed.Breaks {
				if !slices.Contains(p.Allowed.Inferred, "breaks "+id) || slices.Contains(p.Allowed.Fact, "breaks "+id) {
					t.Fatalf("%s: a probe may break %s only in the inferred tier", p.ID, id)
				}
			}
			var nodes []contract.Node
			var diags []contract.Diagnostic
			func() {
				switch tier {
				case entry.TierInferred:
					defer entry.SetInferredOverride(0.85)()
				case round0Shipped:
					Shipped = true
					defer func() { Shipped = false }()
				}
				nodes, _, diags = Records(t, strings.TrimPrefix(p.Fixture, "testdata/fixtures/"))
			}()
			// A refined fact record (row EF-18) is judged twice: its fact
			// parts as the fact tier's claims, and the record as the
			// inferred tier states it as an inferred claim.
			var factNodes, inferredNodes []contract.Node
			for _, n := range nodes {
				view, refined := entry.InferredView(n)
				if refined {
					fact, _ := entry.FactView(n)
					factNodes = append(factNodes, fact)
				}
				if refined || n.Attributes["tier"] == entry.TierInferred {
					inferredNodes = append(inferredNodes, view)
					switch tier {
					case entry.TierFact:
						t.Errorf("%s (fact tier): %s is inferred or refined", p.ID, n.Identity)
					case entry.TierInferred:
						inferredSeen++
					default:
						shippedSeen++
					}
					continue
				}
				factNodes = append(factNodes, n)
			}
			for _, problem := range round0Check(root, p, factNodes, diags, entry.TierFact, &breaks) {
				t.Errorf("%s (%s tier, fact records): %s", p.ID, tier, problem)
			}
			for _, problem := range round0Check(root, p, inferredNodes, diags, tier, &breaks) {
				t.Errorf("%s (%s tier): %s", p.ID, tier, problem)
			}
		}
	}
	t.Logf("round 0, part %d of %d: %d of %d probes in both tiers and as shipped, %d inferred records or refinements in the inferred tier, %d as shipped, %d inferred claims breaking an allowed assumption", shard+1, Shards, len(probes), len(all), inferredSeen, shippedSeen, breaks)
}

// round0Check returns every claim of one probe that is neither the truth
// nor a refusal, nor (inferred tier) a claim naming an assumption the
// probe allows it to break (counted in breaks).
func round0Check(root string, p round0Probe, nodes []contract.Node, diags []contract.Diagnostic, tier string, breaks *int) []string {
	var problems []string
	fixture := filepath.Join(root, filepath.FromSlash(p.Fixture))
	errored := false
	for _, d := range diags {
		if d.Code == entry.CodeRegistrationError {
			errored = true
			panics := false
			for _, tr := range p.Truth {
				panics = panics || tr.Panic != nil
			}
			if !panics {
				problems = append(problems, "claims a startup panic, the probe does not panic: "+d.Message)
			}
		}
	}
	for _, n := range nodes {
		a := n.Attributes
		if a["scope"] == "test" {
			// Test files are not part of the program; their own servers
			// are not run by the driver.
			continue
		}
		label := n.Identity
		var own []string
		if n.Kind == entry.KindCommand {
			own = round0Command(p, fixture, n, label, errored)
		} else {
			own = round0Tool(p, fixture, n, label, errored)
		}
		if len(own) > 0 && tier != entry.TierFact && round0Breaks(p, n) {
			*breaks++
			continue
		}
		problems = append(problems, own...)
	}
	return problems
}

// round0Breaks reports an inferred record that names an assumption the
// probe allows its inferred claims to break.
func round0Breaks(p round0Probe, n contract.Node) bool {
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

// round0Presence checks where a claim is served against the truth's
// runs. A run that panics or exits serves nothing and decides nothing
// about presence: the probes force conditional branches in their extra
// run, and an unconditional claim holds for the runs that reach
// serving. An unconditional claim must be served in every run that
// serves; a conditional one in some run, unless its file is configured
// code the oracle's platform does not build, or the claim withholds its
// handler (or names a startup panic) and the runs that would register it
// panic. A probe whose every run panics serves nothing: only a claim
// without a handler or with a claimed panic may stand.
func round0Presence(label string, conditional, changed, unproven, errored, constrained bool, served, absent, quiet, panicked int) []string {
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

func round0Command(p round0Probe, fixture string, n contract.Node, label string, errored bool) []string {
	var problems []string
	a := n.Attributes
	program, _ := a["program"].(string)
	var parts []string
	for _, x := range a["path"].([]any) {
		parts = append(parts, x.(string))
	}
	cmdPath := strings.Join(parts, " ")
	conditional, _ := a["conditional"].(bool)
	unproven := a["handler"] == entry.HandlerUnproven
	var entries []round0Truth
	for _, tr := range p.Truth {
		if tr.Kind == "cobra" && (tr.Program == program || tr.Panic != nil && tr.Program == "") {
			entries = append(entries, tr)
		}
	}
	if len(entries) == 0 {
		return []string{fmt.Sprintf("%s: program %q is not one the probe runs", label, program)}
	}
	served, absent, quiet, panicked := 0, 0, 0, 0
	for _, tr := range entries {
		if tr.Panic != nil {
			panicked += len(tr.Modes)
			continue
		}
		if slices.Contains(tr.Absent, cmdPath) {
			absent += len(tr.Modes)
			continue
		}
		handler, ok := tr.Served[cmdPath]
		if !ok && cmdPath == "" {
			// The program runs; its root is not listed with a handler.
			served += len(tr.Modes)
			continue
		}
		if !ok {
			quiet += len(tr.Modes)
			continue
		}
		served += len(tr.Modes)
		if runnable, ok := a["runnable"].(bool); ok && runnable != (handler != "") {
			problems = append(problems, fmt.Sprintf("%s: runnable %v, run time %q", label, runnable, handler))
		}
		switch a["handler"] {
		case entry.HandlerFunction:
			want := goRuntimeNames(fixture, a["handler_identity"].(string))
			if !slices.Contains(want, handler) {
				problems = append(problems, fmt.Sprintf("%s: handler %v, run time %q", label, want, handler))
			}
		case entry.HandlerNone:
			if handler != "" {
				problems = append(problems, fmt.Sprintf("%s: handler none, run time %q", label, handler))
			}
		case entry.HandlerInline:
			if !regexp.MustCompile(`\.func\d+`).MatchString(handler) {
				problems = append(problems, fmt.Sprintf("%s: handler inline, run time %q", label, handler))
			}
		}
		attrs := tr.Attributes[cmdPath]
		for _, key := range []string{"hidden", "deprecated"} {
			if v, ok := a[key].(bool); ok {
				want, _ := attrs[key].(bool)
				if key == "deprecated" {
					s, _ := attrs[key].(string)
					want = want || s != ""
				}
				if v != want {
					problems = append(problems, fmt.Sprintf("%s: %s %v, run time %v", label, key, v, want))
				}
			}
		}
		if list, ok := a["aliases"].([]any); ok {
			var claimed, want []string
			for _, x := range list {
				claimed = append(claimed, x.(string))
			}
			if w, ok := attrs["aliases"].([]any); ok {
				for _, x := range w {
					want = append(want, x.(string))
				}
			}
			if !slices.Equal(claimed, want) {
				problems = append(problems, fmt.Sprintf("%s: aliases %v, run time %v", label, claimed, want))
			}
		}
		if list, ok := a["default_commands"].([]any); ok && cmdPath == "" {
			var claimed []string
			for _, x := range list {
				claimed = append(claimed, x.(string))
			}
			sort.Strings(claimed)
			want := slices.Clone(tr.Defaults)
			sort.Strings(want)
			if !slices.Equal(claimed, want) && len(claimed)+len(want) > 0 {
				problems = append(problems, fmt.Sprintf("%s: default_commands %v, run time %v (%v)", label, claimed, want, tr.Modes))
			}
		}
	}
	constrained := goConfigured(fixture, n.File)
	return append(problems, round0Presence(label, conditional, false, unproven, errored, constrained, served, absent, quiet, panicked)...)
}

func round0Tool(p round0Probe, fixture string, n contract.Node, label string, errored bool) []string {
	var problems []string
	a := n.Attributes
	name := a["name"].(string)
	conditional, _ := a["conditional"].(bool)
	changed, _ := a["runtime_changed"].(bool)
	// runtime_changed_unknown: the listing may change (hooks,
	// middleware): presence is judged as for a change.
	if unknown, _ := a["runtime_changed_unknown"].(bool); unknown {
		changed = true
	}
	unproven := a["handler"] == entry.HandlerUnproven
	byMode := map[string][]round0Truth{}
	var modes []string
	for _, tr := range p.Truth {
		if tr.Kind != "mcp" {
			continue
		}
		for _, m := range tr.Modes {
			if _, ok := byMode[m]; !ok {
				modes = append(modes, m)
			}
			byMode[m] = append(byMode[m], tr)
		}
	}
	if len(modes) == 0 {
		return []string{label + ": the probe runs no MCP server"}
	}
	served, absent, quiet, panicked := 0, 0, 0, 0
	for _, m := range modes {
		var found []map[string]any
		isPanic, isAbsent := false, false
		for _, tr := range byMode[m] {
			if tr.Panic != nil {
				isPanic = true
				continue
			}
			if tool, ok := tr.Tools[name]; ok {
				found = append(found, tool)
			}
			isAbsent = isAbsent || slices.Contains(tr.Absent, name)
		}
		switch {
		case len(found) > 0:
			served++
		case isAbsent:
			// A call of the probe that serves states the tool is
			// absent: another call's panic decides nothing about it.
			absent++
			continue
		case isPanic:
			panicked++
			continue
		default:
			quiet++
			continue
		}
		if a["handler"] == entry.HandlerFunction {
			_, _, qualified, _ := contract.ParseIdentity(a["handler_identity"].(string))
			ok := false
			for _, tool := range found {
				ok = ok || tool["handler"] == qualified
			}
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: handler %s, run time %v (%s run)", label, qualified, found, m))
			}
		}
		if title, ok := a["title"].(string); ok {
			match := false
			for _, tool := range found {
				tt, _ := tool["title"].(string)
				at, _ := tool["annotations_title"].(string)
				match = match || tt == title || tt == "" && at == title
			}
			if !match {
				problems = append(problems, fmt.Sprintf("%s: title %q, run time %v (%s run)", label, title, found, m))
			}
		}
		for _, key := range []string{"read_only", "destructive"} {
			v, ok := a[key].(bool)
			if !ok {
				continue
			}
			for _, tool := range found {
				if want, listed := tool[key]; listed && want != v {
					problems = append(problems, fmt.Sprintf("%s: %s %v, run time %v (%s run)", label, key, v, want, m))
				}
			}
		}
	}
	constrained := goConfigured(fixture, n.File)
	return append(problems, round0Presence(label, conditional, changed, unproven, errored, constrained, served, absent, quiet, panicked)...)
}

// goConfigured reports a file only some builds select (a build constraint
// line, a _GOOS or _GOARCH suffix, import "C"): the oracle builds the
// probes for one platform, so a registration there may be served by
// none of its runs.
func goConfigured(fixture, file string) bool {
	base := strings.TrimSuffix(path.Base(file), ".go")
	for _, suffix := range []string{"_windows", "_darwin", "_arm64", "_386", "_plan9", "_js", "_wasm", "_freebsd"} {
		if strings.Contains(base, suffix) {
			return true
		}
	}
	data, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(file)))
	if err != nil {
		return false
	}
	return regexp.MustCompile(`(?m)^//go:build |^// \+build |^import "C"`).Match(data)
}

// goRuntimeNames maps a handler identity in a round-0 probe to the names
// the Go runtime gives it: the package's import path (from the nearest
// go.mod, "main" for a main package) and the function, or for a method
// the method value's names.
func goRuntimeNames(fixture, identity string) []string {
	_, file, qualified, err := contract.ParseIdentity(identity)
	if err != nil {
		return nil
	}
	dir := path.Dir(file)
	pkg := ""
	if data, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(file))); err == nil {
		if m := regexp.MustCompile(`(?m)^package\s+(\w+)`).FindSubmatch(data); m != nil && string(m[1]) == "main" {
			pkg = "main"
		}
	}
	if pkg == "" {
		for d := dir; ; d = path.Dir(d) {
			if data, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(d), "go.mod")); err == nil {
				if m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(data); m != nil {
					rel := strings.TrimPrefix(strings.TrimPrefix(dir, d), "/")
					pkg = string(m[1])
					if d == "." {
						rel = strings.TrimPrefix(dir, ".")
						rel = strings.TrimPrefix(rel, "/")
					}
					if rel != "" && rel != "." {
						pkg += "/" + rel
					}
				}
				break
			}
			if d == "." || d == "/" {
				break
			}
		}
	}
	if typ, method, ok := strings.Cut(qualified, "."); ok {
		return []string{pkg + ".(*" + typ + ")." + method + "-fm", pkg + "." + typ + "." + method + "-fm", pkg + ".(" + typ + ")." + method + "-fm"}
	}
	return []string{pkg + "." + qualified}
}
