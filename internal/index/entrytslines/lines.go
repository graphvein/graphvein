// Package entrytslines holds the TypeScript entry family's oracle check
// at every behaviour line (TestEntryOracleLinesTS): each round-0 probe
// re-pinned to every release the oracle ran. The check runs in Shards
// parts, one test package each (entrytslines/shard1 to shard4), so that
// no test package runs near go test's default time limit; imported by
// tests only.
package entrytslines

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entryts/tsr0"
)

// tsOracleObservation is one run of a round-0 probe's program by the
// TypeScript oracle (scripts/oracle/entry_ts, run on 2026-12-08 at every
// behaviour line's representative release; the oracle's truth.jsonl is
// committed as testdata/fixtures/entry-ts-round0.oracle.jsonl).
type tsOracleObservation struct {
	ID       string `json:"id"`
	Entry    int    `json:"entry"`
	Release  string `json:"release"`
	Selected bool   `json:"selected"`
	Kind     string `json:"kind"`
	Runs     map[string]struct {
		Exit    int      `json:"exit"`
		Ran     []string `json:"ran"`
		Err     string   `json:"err"`
		Help    string   `json:"help"`
		Servers []struct {
			Tools []struct {
				Name        string         `json:"name"`
				Title       *string        `json:"title"`
				Annotations map[string]any `json:"annotations"`
			} `json:"tools"`
			Calls map[string][]string `json:"calls"`
		} `json:"servers"`
	} `json:"runs"`
}

var tsExecutableErr = regexp.MustCompile(`'cli-([^']+)' does not exist`)

// truthAt turns an observation into a truth entry at its release, read
// the way the oracle's checkmanifest.mjs compares them: a startup throw is
// every run failing alike without running anything; a path whose run ran
// only what its parent's ran (or failed with "unknown command") is absent;
// an executable subcommand is a run that looked for its executable.
func (o tsOracleObservation) truthAt(base tsr0.Truth) tsr0.Truth {
	t := tsr0.Truth{Kind: base.Kind, Program: base.Program, Env: base.Env, Argv: base.Argv, Served: map[string]any{}, Attributes: map[string]map[string]any{},
		Tools: map[string]map[string]any{}}
	if o.Kind == "mcp" {
		run := o.Runs[""]
		if len(run.Servers) == 0 || run.Servers[0].Tools == nil {
			msg := run.Err
			t.Throws = &msg
			return t
		}
		s := run.Servers[0]
		for _, tool := range s.Tools {
			m := map[string]any{}
			if calls := s.Calls[tool.Name]; len(calls) > 0 {
				m["handler"] = calls[0]
			}
			if tool.Title != nil {
				m["title"] = *tool.Title
			}
			if v, ok := tool.Annotations["readOnlyHint"].(bool); ok {
				m["read_only"] = v
			}
			if v, ok := tool.Annotations["destructiveHint"].(bool); ok {
				m["destructive"] = v
			}
			t.Tools[tool.Name] = m
		}
		return t
	}
	var paths []string
	for p := range o.Runs {
		if !strings.HasSuffix(p, "--help") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	throw, first := true, ""
	for i, p := range paths {
		r := o.Runs[p]
		if r.Exit == 0 || len(r.Ran) > 0 || r.Err == "" || strings.HasPrefix(r.Err, "error: unknown command") || strings.HasPrefix(r.Err, "Usage") || tsExecutableErr.MatchString(r.Err) {
			throw = false
		}
		if i == 0 {
			first = r.Err
		} else if r.Err != first {
			throw = false
		}
	}
	if throw && len(paths) > 0 {
		t.Throws = &first
		return t
	}
	for _, p := range paths {
		r := o.Runs[p]
		parent := ""
		if i := strings.LastIndex(p, " "); i >= 0 {
			parent = p[:i]
		}
		if m := tsExecutableErr.FindStringSubmatch(r.Err); m != nil {
			t.Served[p] = "executable:" + m[1]
			continue
		}
		own := []string{}
		for _, x := range r.Ran {
			if p == "" || !slices.Contains(o.Runs[parent].Ran, x) {
				own = append(own, x)
			}
		}
		_, servedAtPin := base.Served[p]
		switch {
		case servedAtPin && r.Exit == 0 && len(own) == 0 && len(r.Ran) > 0:
			// A command running the same function as its parent (a
			// default command, a rewritten argument vector).
			t.Served[p] = r.Ran[0]
		case p != "" && len(own) == 0 && (r.Exit != 0 || len(r.Ran) > 0):
			t.Absent = append(t.Absent, p)
		case len(own) > 0:
			t.Served[p] = own[0]
		case r.Exit == 0:
			t.Served[p] = ""
		}
		if p != "" {
			if help, ok := o.Runs[strings.TrimSpace(parent+" --help")]; ok {
				word := p[strings.LastIndex(p, " ")+1:]
				listed := regexp.MustCompile(`(?m)^\s+(\S+ )?` + regexp.QuoteMeta(word) + `(\s|\||$)`).MatchString(help.Help)
				t.Attributes[p] = map[string]any{"hidden": !listed}
			}
		}
	}
	return t
}

// Shards is the number of parts the check runs in.
const Shards = 4

// Run is the part shard (0 to Shards-1) of TestEntryOracleLinesTS: it
// compares the TypeScript pass with the oracle at every behaviour line's
// representative release, not only at the release each round-0 probe
// pins: the probe's package.json is rewritten to pin the observed release
// exactly (a fact basis), the probe indexed, with the TypeScript fact tier
// switched on (the "fact-tier" mode), in the fact tier and with every
// assumption set admitted, and each claim checked against what that
// release served (round 0's rules). Releases outside every admitted line
// (commander 2.20.3) must refuse. Part shard checks the probe releases
// whose position in the observation file's order is shard modulo Shards,
// so the parts together check every one exactly once.
func Run(t *testing.T, shard int) {
	if shard < 0 || shard >= Shards {
		t.Fatalf("shard %d outside 0 to %d", shard, Shards-1)
	}
	// One test package per part: shard1 to shard<Shards>, no more.
	dir := filepath.Join(tsr0.RepoRoot(t), "internal/index/entrytslines")
	for n := 1; n <= Shards+1; n++ {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("shard%d", n)))
		if exists := err == nil; exists != (n <= Shards) {
			t.Fatalf("the test packages of the parts are not shard1 to shard%d (shard%d: exists %v)", Shards, n, exists)
		}
	}
	probes := map[string]tsr0.Probe{}
	for _, p := range tsr0.ReadProbes(t) {
		probes[p.ID] = p
	}
	f, err := os.Open(filepath.Join(tsr0.RepoRoot(t), "testdata/fixtures/entry-ts-round0.oracle.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var obs []tsOracleObservation
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var o tsOracleObservation
		if err := json.Unmarshal(sc.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		obs = append(obs, o)
	}
	if len(obs) != 1480 {
		t.Fatalf("%d observations, want 1480", len(obs))
	}
	// One index per probe and release: the observations of every truth
	// entry (program and environment) at that release judge it together.
	type key struct{ id, release string }
	groups := map[key][]tsOracleObservation{}
	var order []key
	for _, o := range obs {
		k := key{o.ID, o.Release}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], o)
	}
	checked, refusedOnly, breaks := 0, 0, 0
	for i, k := range order {
		p, ok := probes[k.id]
		if !ok {
			t.Fatalf("observation of unknown probe %s", k.id)
		}
		if i%Shards != shard {
			continue
		}
		lp := p
		lp.Truth = nil
		for _, o := range groups[k] {
			lp.Truth = append(lp.Truth, o.truthAt(p.Truth[o.Entry]))
		}
		lib, release, _ := strings.Cut(k.release[1:], "@")
		lib = k.release[:1] + lib
		// One subtest per probe and release: its fixture copy, parser
		// cache and index are removed when it ends, not when the test
		// does (the 1480 observations' indexes together outgrow a cloud
		// container's disk).
		t.Run(k.id+" at "+k.release, func(t *testing.T) {
			admitted := lib != "commander" || release != "2.20.3"
			lp.Allowed.Fact = []string{"truth", "refuse"}
			lp.Allowed.Inferred = append([]string{"truth", "refuse"}, p.Allowed.Inferred[min(2, len(p.Allowed.Inferred)):]...)
			if !admitted {
				lp.Allowed.Fact, lp.Allowed.Inferred = []string{"refuse"}, []string{"refuse"}
			}
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join(tsr0.RepoRoot(t), p.Fixture))); err != nil {
				t.Fatal(err)
			}
			pin(t, root, lib, release)
			// The "fact-tier" mode: TypeScript ships without a fact tier
			// (entry.SetTypeScriptFactTier, developer decision
			// 2026-12-10); the check keeps the fact tier's work checked.
			defer entry.SetTypeScriptFactTier(true)()
			for _, tier := range []string{entry.TierFact, entry.TierInferred} {
				var nodes []contract.Node
				var diags []contract.Diagnostic
				func() {
					if tier == entry.TierInferred {
						defer entry.SetInferredOverride(0.85)()
					}
					nodes, _, diags = tsr0.RecordsAt(t, root)
				}()
				var views []contract.Node
				for _, n := range nodes {
					if tier == entry.TierFact {
						views = append(views, n)
						continue
					}
					v, _ := entry.InferredView(n)
					views = append(views, v)
				}
				for _, problem := range tsr0.Check(lp, views, diags, tier, &breaks) {
					t.Errorf("%s at %s (%s tier): %s", k.id, k.release, tier, problem)
				}
				if len(nodes) == 0 {
					refusedOnly++
				}
			}
			checked++
		})
	}
	t.Logf("part %d of %d: %d of %d probe releases (1480 observations) in both tiers; %d indexes claimed nothing; %d inferred claims breaking an allowed assumption", shard+1, Shards, checked, len(order), refusedOnly, breaks)
}

// pin rewrites every package.json of a fixture to depend on lib at the
// exact release (extra-typings also pins the commander release it ran
// with).
func pin(t *testing.T, root, lib, release string) {
	t.Helper()
	pins := map[string]string{lib: release}
	if lib == "@commander-js/extra-typings" {
		pins["commander"] = map[string]string{"14.0.0": "14.0.3", "15.1.0": "15.1.0"}[release]
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "package.json" || strings.Contains(path, "node_modules") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Only the dependency fields are rewritten: every other field keeps
		// its bytes (the key order of an "imports" or "exports" conditions
		// object decides what Node loads, GTS-52).
		var m map[string]json.RawMessage
		if json.Unmarshal(data, &m) != nil {
			return nil
		}
		for _, field := range []string{"dependencies", "devDependencies"} {
			var deps map[string]any
			if json.Unmarshal(m[field], &deps) != nil || deps == nil {
				continue
			}
			for name := range deps {
				if v, ok := pins[name]; ok {
					deps[name] = v
				}
			}
			raw, err := json.Marshal(deps)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			m[field] = raw
		}
		out, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return os.WriteFile(path, out, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
