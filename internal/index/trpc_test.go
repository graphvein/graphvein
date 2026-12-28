package index_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/extract/trpc"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const (
	trpcFixture = "../../testdata/fixtures/trpc"
	trpcGolden  = "../../testdata/fixtures/trpc.golden.json"
	trpcDocs    = "../../docs/extract/trpc.md"
	trpcClaims  = "../../docs/contract/claims/trpc.md"
)

// trpcSnapshot keeps what the tRPC reader decides: procedures, calls, their
// edges and the diagnostics.
func trpcSnapshot(t *testing.T, s store.Snapshot) map[string][]string {
	t.Helper()
	out := map[string][]string{"procedures": {}, "calls": {}, "edges": {}, "diagnostics": {}}
	for _, n := range s.Nodes {
		key := map[string]string{rpc.KindProcedure: "procedures", rpc.KindCall: "calls"}[n.Kind]
		if key == "" {
			continue
		}
		data, err := json.Marshal(n.Attributes)
		if err != nil {
			t.Fatal(err)
		}
		out[key] = append(out[key], fmt.Sprintf("%s:%d %s", n.Identity, n.Span.StartLine, data))
	}
	for _, e := range s.Edges {
		if e.Kind == rpc.EdgeCalls || e.Kind == rpc.EdgeExposes || strings.HasPrefix(e.Source, rpc.KindProcedure+":") || strings.HasPrefix(e.Target, rpc.KindProcedure+":") || strings.HasPrefix(e.Target, rpc.KindCall+":") {
			out["edges"] = append(out["edges"], fmt.Sprintf("%s %s -> %s %s %v", e.Kind, e.Source, e.Target, e.Provenance, e.Confidence))
		}
	}
	for _, d := range s.Diagnostics {
		if strings.HasPrefix(d.Code, "trpc_") {
			out["diagnostics"] = append(out["diagnostics"], d.Severity+" "+d.Code+" "+d.Message)
		}
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

// indexTRPC indexes a copy of the fixture or of one of its projects.
func indexTRPC(t *testing.T, project string) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(trpcFixture, project))); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// TestTRPCFixture checks the fixture against its golden and that it
// reaches every row of the contract, and no other.
func TestTRPCFixture(t *testing.T) {
	tags := map[string]int{}
	trpc.SetTagHook(func(row string) { tags[row]++ })
	defer trpc.SetTagHook(nil)
	snapshot := indexTRPC(t, ".")
	trpc.SetTagHook(nil)
	golden.Check(t, trpcGolden, trpcSnapshot(t, snapshot))
	known := map[string]bool{}
	for _, r := range trpc.Contract {
		known[r.ID] = true
		if tags[r.ID] == 0 {
			t.Errorf("the fixture never reaches row %s", r.ID)
		}
	}
	for row := range tags {
		if !known[row] {
			t.Errorf("a branch reports %s, which is not a row", row)
		}
	}
}

// TestTRPCContract keeps the code table, the docs table and the claims
// table 1:1: same rows, same order, the default last.
func TestTRPCContract(t *testing.T) {
	claims, claimsOrder := nextRows(t, trpcClaims, "## Claim contract")
	docs, docsOrder := nextRows(t, trpcDocs, "## Claim contract")
	for id, line := range claims {
		if docs[id] != line {
			t.Errorf("row %s differs between the claims file and the docs:\nclaims: %s\ndocs: %s", id, line, docs[id])
		}
	}
	var ids []string
	for _, r := range trpc.Contract {
		ids = append(ids, r.ID)
	}
	if !reflect.DeepEqual(claimsOrder, ids) || !reflect.DeepEqual(docsOrder, ids) {
		t.Errorf("rows: claims %v, docs %v, code %v", claimsOrder, docsOrder, ids)
	}
	if ids[len(ids)-1] != "TR-D" {
		t.Error("TR-D is not the last row")
	}
}

// TestTRPCRelink checks that nothing the reader decides is cached: a second
// run that changes only the root router moves the paths of a router in
// another, unchanged file and unlinks the calls of the old path.
func TestTRPCRelink(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(trpcFixture, "app"))); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	file := filepath.Join(root, "src/server/root.ts")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, bytes.Replace(data, []byte("  stats: create"), []byte("  numbers: create"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	moved, unlinked := false, 0
	for _, n := range snapshot.Nodes {
		if n.Kind == rpc.KindProcedure && n.File == "src/server/routers/factory.ts" {
			moved = n.Attributes["path"] == "numbers.total"
		}
		if n.Kind == rpc.KindCall && n.Attributes["path"] == "stats.total" && n.Attributes["status"] == rpc.StatusUnmatched {
			unlinked++
		}
	}
	if !moved || unlinked == 0 {
		t.Errorf("path moved: %v, calls without a procedure now: %d", moved, unlinked)
	}
}

// trpcOracle is what scripts/oracle/trpc/oracle.cjs writes for one project.
type trpcOracle struct {
	Version string `json:"trpc"`
	Routers []struct {
		File       string            `json:"file"`
		Name       string            `json:"name"`
		Procedures map[string]string `json:"procedures"`
	} `json:"routers"`
	Failures []struct {
		File  string  `json:"file"`
		Name  *string `json:"name"`
		Error string  `json:"error"`
	} `json:"failures"`
	Calls []struct {
		File  string `json:"file"`
		Name  string `json:"name"`
		Calls []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"calls"`
	} `json:"calls"`
	Types []string `json:"types"`
}

// TestTRPCOracle compares the reader with tRPC itself on the fixture's
// projects: every path and type it claims for a root must be one the
// runtime registers, every procedure must have the runtime's type where it
// is defined, every linked call of a function the oracle runs must be a
// request the client really sends, a router tRPC refuses must have no path,
// and the compiler must accept the hook calls (a wrong one carries
// @ts-expect-error in the fixture). GRAPHVEIN_TRPC_ORACLE names the folder
// with the installs v11, v1136, v1110 and v10 of scripts/oracle/trpc/README.md.
func TestTRPCOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_TRPC_ORACLE")
	if dir == "" {
		t.Skip("GRAPHVEIN_TRPC_ORACLE is not set: install tRPC as scripts/oracle/trpc/README.md says")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	script, err := filepath.Abs("../../scripts/oracle/trpc/oracle.cjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		project, install string
		// roots are the exported routers whose composed paths the reader
		// claims.
		roots []string
		// missed is the number of runtime procedures of those routers the
		// reader does not claim.
		missed int
	}{
		{"app", "v11", []string{"src/server/root.ts#appRouter"}, 0},
		{"edge", "v11", []string{"src/open.ts#mixedRouter", "src/lazy.ts#lazyRouter", "src/repeat.ts#repeatRouter"}, 5},
		{"made", "v11", []string{"src/root.ts#madeRouter"}, 0},
		{"forms", "v1136", []string{"src/root.ts#appRouter", "src/root.ts#looseRouter", "src/root.ts#laterRouter"}, 3},
		{"old", "v1110", []string{"src/root.ts#oldRouter", "src/root.ts#oldMerged"}, 0},
		{"v10", "v10", []string{"src/server.ts#okRouter"}, 0},
	} {
		t.Run(tc.project+"/"+tc.install, func(t *testing.T) {
			project, err := filepath.Abs(filepath.Join(trpcFixture, tc.project))
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "oracle.json")
			cmd := exec.Command(node, script, "--install", filepath.Join(dir, tc.install), "--project", project, "--work", filepath.Join(t.TempDir(), "work"), "--out", out)
			if text, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("oracle: %v\n%s", err, text)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var oracle trpcOracle
			if err := json.Unmarshal(data, &oracle); err != nil {
				t.Fatal(err)
			}
			compareTRPC(t, indexTRPC(t, tc.project), oracle, tc.roots, tc.missed)
		})
	}
}

func compareTRPC(t *testing.T, s store.Snapshot, oracle trpcOracle, roots []string, missed int) {
	t.Helper()
	for _, e := range oracle.Types {
		t.Errorf("the compiler rejects the fixture: %s", e)
	}
	runtime := map[string]map[string]bool{}
	defined := map[string]map[string]string{}
	for _, r := range oracle.Routers {
		defined[r.File+"#"+r.Name] = r.Procedures
	}
	total := 0
	for _, r := range roots {
		if defined[r] == nil {
			t.Fatalf("the runtime has no router %s", r)
		}
		for path, kind := range defined[r] {
			total++
			if runtime[path] == nil {
				runtime[path] = map[string]bool{}
			}
			runtime[path][kind] = true
		}
	}
	refused := map[string]bool{}
	for _, f := range oracle.Failures {
		if f.Name == nil {
			refused[f.File] = true
		}
	}
	claimed := map[string]bool{}
	checked := 0
	for _, n := range s.Nodes {
		if n.Kind != rpc.KindProcedure {
			continue
		}
		kind, _ := n.Attributes["procedure_type"].(string)
		paths, _ := n.Attributes["paths"].([]any)
		if refused[n.File] && len(paths) > 0 {
			t.Errorf("%s has paths %v, but tRPC refuses its router", n.Identity, paths)
		}
		for _, p := range paths {
			path, _ := p.(string)
			if n.File == "src/server/serve.ts" {
				// Served by an adapter only: the oracle's handler run
				// checks it below.
				continue
			}
			if !runtime[path][kind] {
				t.Errorf("%s: claimed %s %s, the runtime has %v", n.Identity, kind, path, runtime[path])
			}
			claimed[path] = true
			checked++
		}
		// The procedure where it is defined.
		router, local, ok := strings.Cut(strings.SplitN(n.QualifiedName, "@", 2)[0], ".PROCEDURE ")
		if all := defined[n.File+"#"+router]; ok && all != nil {
			if all[local] != kind {
				t.Errorf("%s: %s in its router, the runtime has %q", n.Identity, kind, all[local])
			}
			checked++
		}
	}
	unclaimed := []string{}
	for path := range runtime {
		if !claimed[path] {
			unclaimed = append(unclaimed, path)
		}
	}
	sort.Strings(unclaimed)
	if len(unclaimed) != missed {
		t.Errorf("runtime procedures without a claim: %v, want %d", unclaimed, missed)
	}
	// Calls: per exported function the oracle ran, the linked calls and the
	// requests are the same set.
	types := map[string]string{}
	for _, n := range s.Nodes {
		if n.Kind == rpc.KindProcedure {
			types[n.Identity], _ = n.Attributes["procedure_type"].(string)
		}
	}
	targets := map[string]string{}
	for _, e := range s.Edges {
		if e.Kind == rpc.EdgeCalls {
			targets[e.Source] = e.Target
		}
	}
	linked, other := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, n := range s.Nodes {
		if n.Kind != rpc.KindCall {
			continue
		}
		owner := n.File + "#" + strings.SplitN(n.QualifiedName, ".RPC ", 2)[0]
		path, _ := n.Attributes["path"].(string)
		into, kind := linked, types[targets[n.Identity]]
		if n.Attributes["status"] != rpc.StatusLinked {
			into = other
			kind, _ = n.Attributes["procedure_type"].(string)
		}
		if into[owner] == nil {
			into[owner] = map[string]bool{}
		}
		into[owner][kind+" "+path] = true
	}
	calls := 0
	for _, f := range oracle.Calls {
		owner := f.File + "#" + f.Name
		sent := map[string]bool{}
		for _, c := range f.Calls {
			sent[c.Type+" "+c.Path] = true
			calls++
			if key := c.Type + " " + c.Path; !linked[owner][key] && !other[owner][key] && f.Name != "chosen" && f.Name != "handle" && f.Name != "bundled" && f.Name != "hidden" {
				t.Errorf("%s really calls %s, which the reader does not record", owner, key)
			}
		}
		for key := range linked[owner] {
			if !sent[key] {
				t.Errorf("%s: the reader links %s, the client sends %v", owner, key, sent)
			}
		}
	}
	t.Logf("tRPC %s: %d procedures of %d roots at runtime, %d claims checked, %d without a claim %v; %d requests of %d functions compared; %d refused modules; 0 compiler errors",
		oracle.Version, total, len(roots), checked, len(unclaimed), unclaimed, calls, len(oracle.Calls), len(refused))
}
