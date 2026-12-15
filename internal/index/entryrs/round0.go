package entryrs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entryrs/rsr0"
)

// Shards is the number of parts round 0 runs in.
const Shards = 2

// Probes is the number of Rust round-0 probes.
const Probes = 99

// shippedTier names the third pass of round 0: the inferred tier table as
// shipped (entry.RustInferred), whose claims are judged as the inferred
// tier's.
const shippedTier = "shipped"

// Round0 is the part shard (0 to Shards-1) of TestEntryRound0Rust, which
// indexes the 99 Rust round-0 probes (testdata/fixtures/entry-rs-round0:
// the 72 run-confirmed review probes of the shelved Rust branch, each
// rewritten as its own package, 15 class probes, 6 probes of the
// recovery rows, and 5 of the startup shapes the review of the family
// found reading repository code as inert) in the fact tier,
// the inferred tier switched on by the test override, and the inferred
// tier table as shipped (entry.RustInferred). Every claim must equal the
// run-time truth or refuse (design record D7); an inferred claim may
// differ from the truth only when it names an assumption the probe's
// truth breaks and the probe allows it (the six EA-1 probes, whose
// commands or tools a proc macro outside the reviewed list rewrites). The
// fact tier emits no inferred record. Part shard checks the probes whose
// position in the truth file is shard modulo Shards.
func Round0(t *testing.T, shard int) {
	if shard < 0 || shard >= Shards {
		t.Fatalf("shard %d outside 0 to %d", shard, Shards-1)
	}
	dir := filepath.Join(rsr0.RepoRoot(t), "internal/index/entryrs")
	for n := 1; n <= Shards+1; n++ {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("shard%d", n)))
		if exists := err == nil; exists != (n <= Shards) {
			t.Fatalf("the test packages of the parts are not shard1 to shard%d (shard%d: exists %v)", Shards, n, exists)
		}
	}
	all := rsr0.ReadProbes(t)
	if len(all) != Probes {
		t.Fatalf("%d round-0 probes, want %d", len(all), Probes)
	}
	var probes []rsr0.Probe
	for i, p := range all {
		if i%Shards == shard {
			probes = append(probes, p)
		}
	}
	claims, breaks := map[string]int{}, 0
	var mu sync.Mutex
	only, dump := os.Getenv("RS_R0_ONLY"), os.Getenv("RS_R0_DUMP")
	for _, tier := range []string{entry.TierFact, entry.TierInferred, shippedTier} {
		var restore func()
		switch tier {
		case entry.TierFact:
			restore = entry.SetFactOnly()
		case entry.TierInferred:
			restore = entry.SetInferredOverride(0.85)
		default:
			restore = func() {}
		}
		t.Run(tier, func(t *testing.T) {
			for _, p := range probes {
				if only != "" && !strings.Contains(p.ID, only) {
					continue
				}
				t.Run(p.ID, func(t *testing.T) {
					t.Parallel()
					nodes, _, diags := rsr0.Records(t, strings.TrimPrefix(p.Fixture, "testdata/fixtures/"))
					var factNodes, inferredNodes []contract.Node
					for _, n := range nodes {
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
					if dump == tier || dump == "all" {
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
					for _, problem := range rsr0.Check(p, factNodes, diags, entry.TierFact, &breaks) {
						t.Errorf("%s (%s tier, fact records): %s", p.ID, tier, problem)
					}
					for _, problem := range rsr0.Check(p, inferredNodes, diags, tier, &breaks) {
						t.Errorf("%s (%s tier): %s", p.ID, tier, problem)
					}
				})
			}
		})
		restore()
	}
	t.Logf("round 0 part %d: %d probes; records: fact %d, inferred %d, shipped %d; %d inferred claims breaking an allowed assumption",
		shard+1, len(probes), claims[entry.TierFact], claims[entry.TierInferred], claims[shippedTier], breaks)
}
