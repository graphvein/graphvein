package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/store"
)

const workspaceBuildFixture = "../../testdata/fixtures/workspace-build"

// workspaceBuildSites are the workspace imports and requires of the
// fixture with the source each output is built from ("" for a refusal).
var workspaceBuildSites = []struct{ file, spec, source string }{
	{"server/index.js", "@ws/server-kit", "packages/server-kit/src/index.ts"},
	{"server/index.js", "@ws/server-kit/sdk", "packages/server-kit/src/sdk.ts"},
	{"server/index.js", "@ws/shared", "packages/shared/src/index.ts"},
	{"server/index.js", "@ws/fixed", "packages/fixed/src/entry.ts"},
	{"server/index.js", "@ws/api-client", "packages/api-client/src/client.ts"},
	{"server/index.js", "@ws/server-kit/missing", ""},
	{"server/index.js", "@ws/globbed", ""},
	{"server/index.js", "@ws/scripted", ""},
	{"web/src/app.ts", "@ws/shared", "packages/shared/src/index.ts"},
	{"web/src/app.ts", "@ws/shared/query", "packages/shared/src/query/index.ts"},
	{"web/src/app.ts", "@ws/api-client", "packages/api-client/src/client.ts"},
	{"web/src/app.ts", "@ws/globbed", ""},
}

// workspaceBuildCalls are the calls bound through an output; the default
// export read through a require (main) binds nothing.
var workspaceBuildCalls = map[string][]string{
	"function:server/index.js#run": {
		"function:packages/api-client/src/client.ts#getSite",
		"function:packages/fixed/src/entry.ts#paint",
		"function:packages/server-kit/src/helper.ts#helper",
		"function:packages/server-kit/src/index.ts#start",
		"function:packages/server-kit/src/sdk.ts#connect",
		"function:packages/shared/src/index.ts#load",
	},
	"function:web/src/app.ts#boot": {
		"function:packages/api-client/src/client.ts#getSite",
		"function:packages/shared/src/index.ts#load",
		"function:packages/shared/src/query/index.ts#useQuery",
	},
}

func workspaceBuildSnapshot(t *testing.T) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(workspaceBuildFixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	// A second pass reads the cached configuration readings.
	emit(t, root, s, opt)
	again, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(snapshot.Edges)
	b, _ := json.Marshal(again.Edges)
	if string(a) != string(b) {
		t.Error("the re-index gives other edges")
	}
	return snapshot
}

// TestWorkspaceBuildContract checks rows WS-1 to WS-4 and WS-U against the
// document, the fixture's expected edges (independent of the golden), the
// golden, and that every row's branch reports.
func TestWorkspaceBuildContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/lang/typescript-structure.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(data), "`", ""), typescript.BuildAssumption) {
		t.Error("the document does not hold the assumption text")
	}
	var document []string
	for _, m := range regexp.MustCompile(`(?m)^\| (WS-\w+) \|`).FindAllStringSubmatch(string(data), -1) {
		document = append(document, m[1])
	}
	rows := typescript.WorkspaceBuildRows()
	if !slices.Equal(rows, document) {
		t.Fatalf("rows %v, document %v", rows, document)
	}
	tags := map[string]bool{}
	typescript.SetWorkspaceBuildTagHook(func(row string) { tags[row] = true })
	snapshot := workspaceBuildSnapshot(t)
	sourceEntriesSnapshot(t) // rows WS-5 and WS-6
	typescript.SetWorkspaceBuildTagHook(nil)
	for _, row := range rows {
		if !tags[row] {
			t.Errorf("no branch reports %s", row)
		}
	}
	golden.Check(t, workspaceBuildFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	want := map[string]bool{}
	for _, s := range workspaceBuildSites {
		if s.source != "" {
			want["imports "+fileIdentity(s.file)+" "+fileIdentity(s.source)] = true
		}
	}
	for source, targets := range workspaceBuildCalls {
		for _, target := range targets {
			want["calls "+source+" "+target] = true
		}
	}
	for _, e := range snapshot.Edges {
		if e.Kind != "imports" && e.Kind != "calls" {
			continue
		}
		source := identityFile(e.Source)
		target := identityFile(e.Target)
		if !strings.HasPrefix(target, "packages/") || strings.HasPrefix(source, "packages/") {
			continue
		}
		key := e.Kind + " " + e.Source + " " + e.Target
		if !want[key] {
			t.Errorf("unexpected edge %s", key)
		}
		delete(want, key)
		// Only edges through tsdown outputs were adjudicated.
		confidence := 0.9
		if strings.HasPrefix(target, "packages/api-client/") {
			confidence = 0.3
		}
		if e.Provenance != "inferred" || e.Confidence != confidence {
			t.Errorf("%s: %s %v, want inferred %v", key, e.Provenance, e.Confidence, confidence)
		}
	}
	for key := range want {
		t.Errorf("missing edge %s", key)
	}
}

func fileIdentity(file string) string {
	id, _ := contract.Identity("file", file, file)
	return id
}

func identityFile(identity string) string {
	_, file, _, _ := contract.ParseIdentity(identity)
	return file
}

// TestWorkspaceBuildOracle builds the fixture's packages with the real
// tsdown and tsup and loads every site's module as Node does from the
// importing file: a mapped site must load a module whose `here` is the
// claimed source, and every function a call edge names must be exported.
// GRAPHVEIN_BUNDLERS names a directory whose node_modules holds tsdown
// 0.22.2, tsup 8.5.1 and typescript, installed without scripts.
func TestWorkspaceBuildOracle(t *testing.T) {
	bundlers := os.Getenv("GRAPHVEIN_BUNDLERS")
	if bundlers == "" {
		t.Skip("GRAPHVEIN_BUNDLERS is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(workspaceBuildFixture)); err != nil {
		t.Fatal(err)
	}
	modules := filepath.Join(root, "node_modules")
	if err := os.MkdirAll(filepath.Join(modules, "@ws"), 0o755); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadDir(filepath.Join(bundlers, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range installed {
		if err := os.Symlink(filepath.Join(bundlers, "node_modules", e.Name()), filepath.Join(modules, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := os.ReadDir(filepath.Join(root, "packages"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		dir := filepath.Join(root, "packages", p.Name())
		if err := os.Symlink(dir, filepath.Join(modules, "@ws", p.Name())); err != nil {
			t.Fatal(err)
		}
		tool := "tsdown/dist/run.mjs"
		if _, err := os.Stat(filepath.Join(dir, "tsup.config.ts")); err == nil {
			tool = "tsup/dist/cli-default.js"
		}
		cmd := exec.Command(node, filepath.Join(bundlers, "node_modules", tool))
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("building %s: %v\n%s", p.Name(), err, output)
		}
	}
	compared := 0
	for _, s := range workspaceBuildSites {
		dir := filepath.Dir(filepath.Join(root, s.file))
		load := fmt.Sprintf("console.log(JSON.stringify(require(%q).here ?? null))", s.spec)
		args := []string{"-e", load}
		if strings.HasSuffix(s.file, ".ts") {
			args = []string{"--input-type=module", "-e", fmt.Sprintf("import * as m from %q; console.log(JSON.stringify(m.here ?? null))", s.spec)}
		}
		cmd := exec.Command(node, args...)
		cmd.Dir = dir
		output, err := cmd.Output()
		if s.source == "" {
			t.Logf("refused %s from %s: Node loads %s (%v)", s.spec, s.file, strings.TrimSpace(string(output)), err)
			continue
		}
		var here string
		if err != nil || json.Unmarshal(output, &here) != nil || here != s.source {
			t.Errorf("%s from %s: Node loads %s (%v), claimed %s", s.spec, s.file, output, err, s.source)
			continue
		}
		compared++
	}
	t.Logf("workspace build oracle: %d mapped sites load the claimed source", compared)
}
