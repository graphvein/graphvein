package testcode_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/testcode"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/testscope"
)

const fixture = "../../../testdata/fixtures/test-code"

func TestMain(m *testing.M) { os.Exit(parsetest.Main(m)) }

func indexed(t *testing.T, root string) store.Store {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-12-30T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestFixture indexes the fixture: the files found, why, and that every row
// gives one.
func TestFixture(t *testing.T) {
	s := indexed(t, fixture)
	nodes, err := s.Nodes(context.Background(), "fixture", store.Query{Kind: testcode.Kind})
	if err != nil || len(nodes) != 1 {
		t.Fatalf("%d nodes, %v", len(nodes), err)
	}
	found := map[string]string{}
	causes := map[string]bool{}
	for _, x := range nodes[0].Attributes["files"].([]any) {
		m := x.(map[string]any)
		because := m["because"].(string)
		causes[because] = true
		if from, ok := m["from"].(string); ok {
			because += " " + from
		}
		found[m["path"].(string)] = because
	}
	for _, r := range testcode.Contract {
		if r.Cause != "" && !causes[r.Cause] {
			t.Errorf("row %s gives no file of the fixture", r.ID)
		}
	}
	// Production code of the fixture, by the reason it must stay so.
	for _, p := range []string{"web/src/total.ts", "web/src/host.node.ts", "web/src/other.node.ts", "web/src/checks/shape.ts", "web/src/checks/leaf.ts", "web/src/testkit/used.ts", "web/src/main.ts", "web/src/stub.e2e.ts",
		"chat/src/e2e/cipher.ts", "chat/src/e2e/worker.ts", "api/src/users.js", "gate/src/tools.rs", "gate/src/quiz/tests.rs", "forge/checks/checks.go", "forge/spare/spare.go",
		// Entry points (TC-E).
		"site/app/api/stories/route.ts", "site/app/api/testing/route.ts", "site/app/api/e2e/route.ts", "site/app/api/e2e/keys/route.ts", "site/app/stories/page.tsx",
		"entry/src/testing/index.ts", "entry/src/testing/cli.js", "entry/src/testing/routes/users.js", "entry/src/e2e/server.js", "entry/src/e2e/keys.js", "entry/src/jobs/e2e/worker.js", "entry/src/jobs/e2e/run.js",
		// Scripts that start the product or that the program runs.
		"ship/scripts/test-local.sh", "ship/scripts/speed-test.sh", "ship/scripts/publish.sh",
		// The other module of the same name is the one of the tests.
		"twins/b/kit/kit.go"} {
		if why, ok := found[p]; ok {
			t.Errorf("%s counts as test code: %s", p, why)
		}
	}
	golden.Check(t, fixture+".golden.json", found)

	// A page reads the same files, and the user's own list still wins.
	rules, err := testcode.WithStored(context.Background(), s, "fixture", testscope.Rules{})
	if err != nil || testscope.Classify("web/src/total.servertest.ts", rules) != testscope.Test || testscope.Classify("web/src/total.ts", rules) == testscope.Test {
		t.Fatal("the stored files do not join the rules", err)
	}
	own, _ := testscope.Compile(nil, []string{"*.servertest.ts"})
	if rules, _ = testcode.WithStored(context.Background(), s, "fixture", own); testscope.Classify("web/src/total.servertest.ts", rules) == testscope.Test {
		t.Error("tests.exclude of graphvein.yaml does not win")
	}
}

// TestContractTable keeps the rows of the document and of the code 1:1.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile("../../../docs/contract/claims/test-code.md")
	if err != nil {
		t.Fatal(err)
	}
	var docs []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| TC-") {
			cells := strings.Split(line, "|")
			docs = append(docs, strings.TrimSpace(cells[1])+" "+strings.Trim(strings.TrimSpace(cells[2]), "`"))
		}
	}
	var code []string
	for _, r := range testcode.Contract {
		code = append(code, r.ID+" "+r.Cause)
	}
	if strings.Join(docs, "\n") != strings.Join(code, "\n") {
		t.Errorf("document %q, code %q", docs, code)
	}
}

// ownTests are the files with a route that are test code: in the folder that
// Playwright's configuration names, or a file that calls the runner itself.
var ownTests = map[string]bool{"s1 e2e/stub/other.js": true, "s1 e2e/stub/server.js": true, "s1b e2e/stub/other.js": true, "s1b e2e/stub/server.js": true,
	"tc3 packages/c/src/integrations/slack.ts": true, "tc3 packages/a/src/z.ts": true}

// TestPrograms indexes small programs, each a repository of its own. No other
// file that holds a route is test code.
func TestPrograms(t *testing.T) {
	const programs = fixture + "-programs"
	folders, err := os.ReadDir(programs)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, d := range folders {
		if !d.IsDir() {
			continue
		}
		s := indexed(t, filepath.Join(programs, d.Name()))
		files := []string{}
		nodes, err := s.Nodes(context.Background(), "fixture", store.Query{Kind: testcode.Kind})
		if err != nil {
			t.Fatal(err)
		}
		tests := map[string]bool{}
		for _, n := range nodes {
			for _, x := range n.Attributes["files"].([]any) {
				m := x.(map[string]any)
				tests[m["path"].(string)] = true
				files = append(files, m["path"].(string)+" "+m["because"].(string))
			}
		}
		routes, err := s.Nodes(context.Background(), "fixture", store.Query{Kind: "route"})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range routes {
			if tests[r.File] && !ownTests[d.Name()+" "+r.File] {
				t.Errorf("%s: %s is test code and holds %s", d.Name(), r.File, r.Name)
			}
		}
		got[d.Name()] = files
	}
	golden.Check(t, programs+".golden.json", got)
}
