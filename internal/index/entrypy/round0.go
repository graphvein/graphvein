package entrypy

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entrypy/pyr0"
	"github.com/graphvein/graphvein/internal/index/entryts/tsr0"
)

// Shards is the number of parts round 0 runs in.
const Shards = 2

// Probes is the number of Python round-0 probes.
const Probes = 137

// Round0 is the part shard (0 to Shards-1) of TestEntryRound0Py, which
// indexes the 137 Python round-0 probes (testdata/fixtures/entry-py-round0:
// the 81 run-confirmed review probes, 17 class probes, 3 probes of the
// main guard per program, the class the TypeScript adjudication found,
// 8 probes of the recovery rows, and 4 of the optional typer parameter
// row and the reach rows of PYG-308 and PYG-309 with a near miss, and 20
// of the recovery rows EPY-R1..EPY-R4, EPY-W1 and EPY-P1..EPY-P4 with their
// near misses, and 1 of the typer shape after a step that may end the
// program, and 3 of typer annotations read with the module's final
// bindings) in the fact tier, the inferred tier
// switched on by the test override, and the inferred tier table as
// shipped (entry.PythonInferred), each with the Python fact tier switched
// on (the "fact-tier" mode, entry.SetPythonFactTier: Python ships without
// a fact tier, developer decision 2026-12-10, and the fact tier's work is
// kept checked); then as shipped (pyr0.InferredOnlyTier), where no record
// is a fact, every record names EA-3 and EA-7 and its claims are judged
// as the inferred tier's. Every claim must equal the run-time truth or
// refuse (design record D7); an inferred claim may differ from the truth
// only when it names an assumption the probe's truth breaks and the probe
// allows it. The fact tier emits no inferred record.
//
// Part shard checks the probes whose position in the truth file is shard
// modulo Shards, so the parts together check every probe exactly once.
func Round0(t *testing.T, shard int) {
	if shard < 0 || shard >= Shards {
		t.Fatalf("shard %d outside 0 to %d", shard, Shards-1)
	}
	dir := filepath.Join(tsr0.RepoRoot(t), "internal/index/entrypy")
	for n := 1; n <= Shards+1; n++ {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("shard%d", n)))
		if exists := err == nil; exists != (n <= Shards) {
			t.Fatalf("the test packages of the parts are not shard1 to shard%d (shard%d: exists %v)", Shards, n, exists)
		}
	}
	all := pyr0.ReadProbes(t)
	if len(all) != Probes {
		t.Fatalf("%d round-0 probes, want %d", len(all), Probes)
	}
	var probes []pyr0.Probe
	for i, p := range all {
		if i%Shards == shard {
			probes = append(probes, p)
		}
	}
	claims, breaks := map[string]int{}, 0
	var mu sync.Mutex
	only := os.Getenv("PY_R0_ONLY")
	for _, tier := range []string{entry.TierFact, entry.TierInferred, pyr0.ShippedTier, pyr0.InferredOnlyTier} {
		// One tier at a time, its switches set once; the probes of a tier
		// index in parallel.
		restoreTier := entry.SetPythonFactTier(tier != pyr0.InferredOnlyTier)
		var restore func()
		switch tier {
		case entry.TierFact:
			restore = entry.SetFactOnly()
		case entry.TierInferred:
			restore = entry.SetInferredOverride(0.85)
		default:
			pyr0.Shipped = true
			restore = func() { pyr0.Shipped = false }
		}
		pyr0.TierFixed = true
		t.Run(tier, func(t *testing.T) {
			for _, p := range probes {
				if only != "" && !strings.Contains(p.ID, only) {
					continue
				}
				t.Run(p.ID, func(t *testing.T) {
					t.Parallel()
					nodes, _, diags := pyr0.Records(t, strings.TrimPrefix(p.Fixture, "testdata/fixtures/"))
					var factNodes, inferredNodes []contract.Node
					for _, n := range nodes {
						if tier == pyr0.InferredOnlyTier {
							assumes, _ := n.Attributes["assumes"].([]any)
							if _, refined := entry.Refinement(n); refined || n.Attributes["tier"] != entry.TierInferred ||
								!slices.Contains(assumes, any("EA-3")) || !slices.Contains(assumes, any("EA-7")) {
								t.Errorf("%s (as shipped): %s is a fact, refined, or does not name EA-3 and EA-7 (%v)", p.ID, n.Identity, assumes)
							}
						}
						view, refined := entry.InferredView(n)
						if refined {
							fact, _ := entry.FactView(n)
							factNodes = append(factNodes, fact)
						}
						if refined || n.Attributes["tier"] == entry.TierInferred {
							if tier == entry.TierFact {
								t.Errorf("%s (fact tier): %s is inferred or refined", p.ID, n.Identity)
							}
							inferredNodes = append(inferredNodes, view)
							continue
						}
						factNodes = append(factNodes, n)
					}
					if os.Getenv("PY_R0_DUMP") == tier {
						for _, n := range nodes {
							t.Logf("%s %s %v", p.ID, n.Identity, n.Attributes)
						}
						for _, d := range diags {
							t.Logf("%s DIAG %s %s", p.ID, d.Code, d.Message)
						}
					}
					mu.Lock()
					defer mu.Unlock()
					claims[tier] += len(nodes)
					for _, problem := range pyr0.Check(p, factNodes, diags, entry.TierFact, &breaks) {
						t.Errorf("%s (%s tier, fact records): %s", p.ID, tier, problem)
					}
					for _, problem := range pyr0.Check(p, inferredNodes, diags, tier, &breaks) {
						t.Errorf("%s (%s tier): %s", p.ID, tier, problem)
					}
				})
			}
		})
		pyr0.TierFixed = false
		restore()
		restoreTier()
	}
	t.Logf("round 0 part %d: %d probes; records: fact %d, inferred %d, shipped %d, inferred-only %d; %d inferred claims breaking an allowed assumption",
		shard+1, len(probes), claims[entry.TierFact], claims[entry.TierInferred], claims[pyr0.ShippedTier], claims[pyr0.InferredOnlyTier], breaks)
}
