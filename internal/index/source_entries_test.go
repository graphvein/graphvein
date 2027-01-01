package index_test

import (
	"context"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

const sourceEntriesFixture = "../../testdata/fixtures/source-entries"

// sourceEntrySites are the import and require sites of the fixture: the
// source each one is read as, "" where rows WS-5 and WS-6 refuse.
var sourceEntrySites = []struct{ file, spec, source string }{
	{"packages/web/src/button.ts", "@x/ui", "packages/ui/src/index.ts"},
	{"packages/web/src/button.ts", "@x/ui/hooks/useName", "packages/ui/src/hooks/useName.ts"},
	{"packages/web/src/button.ts", "@x/ui/gone", ""},
	{"packages/web/src/button.ts", "@x/plain", "packages/plain/src/main.ts"},
	{"server/app.js", "./lib/steps", "server/lib/steps.ts"},
	{"server/app.js", "./lib/parts", "server/lib/parts/index.ts"},
	{"server/app.js", "./built/elsewhere", ""},
	{"server/app.js", "./lib/missing", ""},
}

// sourceEntriesSnapshot indexes a copy of the fixture.
func sourceEntriesSnapshot(t *testing.T) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(sourceEntriesFixture)); err != nil {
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

// TestSourceEntries checks the edges of rows WS-5 and WS-6: each site leads
// to its source and nowhere else, inferred, with the assumption on the
// importing file, and the names it binds are called there.
func TestSourceEntries(t *testing.T) {
	snapshot := sourceEntriesSnapshot(t)
	want := map[string]bool{
		"calls function:packages/web/src/button.ts#button function:packages/plain/src/main.ts#plain":         true,
		"calls function:packages/web/src/button.ts#button class:packages/plain/src/main.ts#Plain":            true,
		"calls function:packages/web/src/button.ts#button function:packages/ui/src/index.ts#cn":              true,
		"calls function:packages/web/src/button.ts#button function:packages/ui/src/hooks/useName.ts#useName": true,
		"calls function:server/app.js#browse function:server/lib/parts/index.ts#parts":                       true,
		"calls function:server/app.js#browse class:server/lib/parts/index.ts#Part":                           true,
		"calls function:server/app.js#browse function:server/lib/steps.ts#aliasWith":                         true,
	}
	for _, s := range sourceEntrySites {
		if s.source != "" {
			want["imports "+fileIdentity(s.file)+" "+fileIdentity(s.source)] = true
		}
	}
	for _, e := range snapshot.Edges {
		if e.Kind != "imports" && e.Kind != "calls" || identityFile(e.Source) == identityFile(e.Target) {
			continue
		}
		key := e.Kind + " " + e.Source + " " + e.Target
		if !want[key] {
			t.Errorf("unexpected edge %s", key)
		}
		delete(want, key)
		// Row WS-5 rests on more evidence than row WS-6.
		confidence := 0.6
		if identityFile(e.Source) == "server/app.js" {
			confidence = 0.3
		}
		if e.Provenance != "inferred" || e.Confidence != confidence {
			t.Errorf("%s: %s %v, want inferred %v", key, e.Provenance, e.Confidence, confidence)
		}
	}
	for key := range want {
		t.Errorf("missing edge %s", key)
	}
	texts := map[string][]string{}
	for _, n := range snapshot.Nodes {
		if list, _ := n.Attributes["edge_assumptions"].([]any); n.Kind == "file" {
			for _, a := range list {
				texts[n.File] = append(texts[n.File], a.(map[string]any)["text"].(string))
			}
		}
	}
	for file, text := range map[string]string{
		"packages/web/src/button.ts": "the build of package @x/ui makes packages/ui/dist/index.js from packages/ui/src/index.ts, as packages/ui/package.json:7 says",
		"server/app.js":              "TypeScript compiles server/lib/steps.ts to server/lib/steps.js beside it, as server/tsconfig.json sets",
	} {
		if !slices.Contains(texts[file], text) {
			t.Errorf("%s: assumptions %q, want %q", file, texts[file], text)
		}
	}
}

// TestSourceEntriesOracle asks Node where each site leads: with the
// condition source for row WS-5 (the entry whose source it is), and for row
// WS-6 after the real compiler has written its output, whose text must
// come from the claimed source. GRAPHVEIN_TS_ORACLE_DIR names a directory
// whose node_modules holds typescript 6.0.3.
func TestSourceEntriesOracle(t *testing.T) {
	compiler := os.Getenv("GRAPHVEIN_TS_ORACLE_DIR")
	if compiler == "" {
		t.Skip("GRAPHVEIN_TS_ORACLE_DIR is not set")
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(sourceEntriesFixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "@x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ui", "plain", "web"} {
		if err := os.Symlink(filepath.Join(root, "packages", name), filepath.Join(root, "node_modules", "@x", name)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	for _, project := range []string{"server", "server/built"} {
		cmd := exec.Command("node", filepath.Join(compiler, "node_modules", "typescript", "bin", "tsc"), "-p", filepath.Join(root, project))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("tsc -p %s: %v\n%s", project, err, out)
		}
	}
	for _, s := range sourceEntrySites {
		cmd := exec.Command("node", "--conditions=source", "-p", "require('node:module').createRequire(process.argv[1]).resolve(process.argv[2])", filepath.Join(root, s.file), s.spec)
		out, err := cmd.Output()
		got := ""
		if err == nil {
			real, _ := filepath.EvalSymlinks(root)
			got, _ = filepath.Rel(real, strings.TrimSpace(string(out)))
			got = filepath.ToSlash(got)
		}
		want := s.source
		switch {
		case s.spec == "@x/plain":
			// The field source is a convention of bundlers; Node has no
			// rule for it.
			continue
		case strings.HasPrefix(s.file, "server/") && want != "":
			want = strings.TrimSuffix(want, path.Ext(want)) + ".js"
		}
		if got != want {
			t.Errorf("%s from %s: Node resolves %q, the rows say %q", s.spec, s.file, got, want)
		}
	}
}
