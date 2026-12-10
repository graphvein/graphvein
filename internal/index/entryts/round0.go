package entryts

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entryts/tsr0"
)

// Shards is the number of parts round 0 runs in.
const Shards = 4

// Round0 is the part shard (0 to Shards-1) of TestEntryRound0TS, which
// indexes the 289 TypeScript round-0 probes
// (testdata/fixtures/entry-ts-round0: the 55 run-confirmed review probes,
// 20 probes of the classes the Go reviews found late, 4 of unit TB3:
// serveStdio, configureHelp, a lite importer, an eval method, and 5 of
// unit TB4: the yargs singleton under ts-node, compiled output mapped by
// the build, a build with define, MCP servers started by a commander
// action and by a yargs handler, 9 of unit TF1: process-entry guards,
// 22 of unit TF2: the forms of review RT and its fixes, the
// recoverable losses of unit TC, and 9 of unit TF3: ends after a
// connect, throws before and inside try blocks, the evaluation order
// around an await, absent keys of object literals, the configuration
// ts-node compiles with, an undecided startup check, 9 of unit TF4, and
// 97 of unit TS1: every A and B probe of review TV, the closed list of
// startup forms, and 6 of unit TS2: closed list 3b, a new key on
// Error.prototype under EA-1 and writes to Object.prototype and
// EventEmitter.prototype refused; closed list 3e, the output of a
// composite project and of one without rootDir, 12 of unit TS3: EA-7
// and closed lists 3a and 3b, 11 of unit TS4: runners the rows do
// not read under EA-7, rows TSS-B3 and TSS-B4 and their near misses, and
// 30 of unit TS5: the standing premise EP-1 (programs their runtime
// rejects, a claim on which breaks only the premise, in either tier),
// console writers, thenables, setters and server info that run code,
// Node's resolution conditions and module format, bundles that drop
// code, a re-export cycle, and their near misses)
// in the fact
// tier, the inferred tier switched on by the test override, and the
// inferred tier table as shipped (entry.TypeScriptInferred), each with the
// TypeScript fact tier switched on (the "fact-tier" mode,
// entry.SetTypeScriptFactTier: TypeScript ships without a fact tier,
// developer decision 2026-12-10, and the fact tier's work is kept
// checked); then as shipped (tsr0.InferredOnlyTier), where no record is a
// fact, every record names EA-3 and EA-7 and its claims are judged as the
// inferred tier's. Every claim must equal the run-time truth or refuse
// (design record D7); an inferred claim may differ from the truth only
// when it names an assumption the probe's truth breaks and the probe
// allows it (TS-C preload: EA-6). The fact tier emits no inferred record.
//
// Part shard checks the probes whose position in the truth file is shard
// modulo Shards, so the parts together check every probe exactly once.
func Round0(t *testing.T, shard int) {
	if shard < 0 || shard >= Shards {
		t.Fatalf("shard %d outside 0 to %d", shard, Shards-1)
	}
	// One test package per part: shard1 to shard<Shards>, no more.
	dir := filepath.Join(tsr0.RepoRoot(t), "internal/index/entryts")
	for n := 1; n <= Shards+1; n++ {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("shard%d", n)))
		if exists := err == nil; exists != (n <= Shards) {
			t.Fatalf("the test packages of the parts are not shard1 to shard%d (shard%d: exists %v)", Shards, n, exists)
		}
	}
	all := tsr0.ReadProbes(t)
	if len(all) != 289 {
		t.Fatalf("%d round-0 probes, want 289", len(all))
	}
	var probes []tsr0.Probe
	for i, p := range all {
		if i%Shards == shard {
			probes = append(probes, p)
		}
	}
	claims, breaks := map[string]int{}, 0
	tierBreaks := map[string]int{}
	for _, tier := range []string{entry.TierFact, entry.TierInferred, tsr0.ShippedTier, tsr0.InferredOnlyTier} {
		before := breaks
		for _, p := range probes {
			var nodes []contract.Node
			var diags []contract.Diagnostic
			func() {
				defer entry.SetTypeScriptFactTier(tier != tsr0.InferredOnlyTier)()
				switch tier {
				case entry.TierInferred:
					defer entry.SetInferredOverride(0.85)()
				case tsr0.ShippedTier, tsr0.InferredOnlyTier:
					tsr0.Shipped = true
					defer func() { tsr0.Shipped = false }()
				}
				nodes, _, diags = tsr0.Records(t, strings.TrimPrefix(p.Fixture, "testdata/fixtures/"))
			}()
			var factNodes, inferredNodes []contract.Node
			for _, n := range nodes {
				if tier == tsr0.InferredOnlyTier {
					// As shipped no TypeScript record is a fact: each is
					// inferred, without a refinement, and names EA-3 and
					// EA-7.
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
			claims[tier] += len(nodes)
			if os.Getenv("TS_R0_DUMP") == tier {
				for _, n := range nodes {
					t.Logf("%s %s %v", p.ID, n.Identity, n.Attributes)
				}
				for _, d := range diags {
					t.Logf("%s DIAG %s %s", p.ID, d.Code, d.Message)
				}
			}
			for _, problem := range tsr0.Check(p, factNodes, diags, entry.TierFact, &breaks) {
				t.Errorf("%s (%s tier, fact records): %s", p.ID, tier, problem)
			}
			for _, problem := range tsr0.Check(p, inferredNodes, diags, tier, &breaks) {
				t.Errorf("%s (%s tier): %s", p.ID, tier, problem)
			}
		}
		tierBreaks[tier] = breaks - before
	}
	t.Logf("round 0, part %d of %d: %d of %d probes; records: fact %d, inferred %d, shipped (fact-tier mode) %d, as shipped (inferred only) %d; %d claims breaking an allowed assumption or the premise (fact %d, inferred %d, shipped %d, inferred only %d)",
		shard+1, Shards, len(probes), len(all), claims[entry.TierFact], claims[entry.TierInferred], claims[tsr0.ShippedTier], claims[tsr0.InferredOnlyTier], breaks,
		tierBreaks[entry.TierFact], tierBreaks[entry.TierInferred], tierBreaks[tsr0.ShippedTier], tierBreaks[tsr0.InferredOnlyTier])
}
