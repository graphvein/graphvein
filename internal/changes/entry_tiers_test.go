package changes_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// indexTieredEntryRevision is indexEntryRevision with the synthetic
// inferred records of entrytest.TieredFixtureRecords.
func indexTieredEntryRevision(t *testing.T, ctx context.Context, s store.Store, root, cache string, rev int) {
	t.Helper()
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: cache}}
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithTieredFixtureRecords(&stream, rev)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, s); err != nil {
		t.Fatal(err)
	}
}

// TestEntryTierImpact (Revision 10 of the change-impact contract, T104
// design record D2): a changed handler reaches the inferred command it
// may handle (I17) and the inferred tool (I18) only as inferred steps that
// carry the records' assumptions with their texts and say "may"; the
// fact command it handles stays "depends on" / "handled by the changed
// code".
func TestEntryTierImpact(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		cache := parsetest.CacheDir(t)
		copyTree(t, "../../testdata/fixtures/entry-manifests", root)
		indexTieredEntryRevision(t, ctx, s, root, cache, 1)
		for file, edit := range map[string][2]string{
			"go/main.go":            {"func runServe() {}", "func runServe() {\n\tnewRoot()\n}"},
			"py/entry_py/server.py": {"return [query]", "return [query, query]"},
		} {
			path := filepath.Join(root, filepath.FromSlash(file))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[0], edit[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexTieredEntryRevision(t, ctx, s, root, cache, 2)
		c := compare(t, ctx, s, "previous", root)
		r := report(t, ctx, s, c, "function:go/main.go#runServe", "function:py/entry_py/server.py#search")
		seen := map[string]bool{}
		for _, im := range r.Impacts {
			for _, p := range im.Impact.Paths {
				last := p.Steps[len(p.Steps)-1]
				switch p.Node {
				case "cli_command:go/main.go#newRoot.CLI%20serve%20debug", "mcp_tool:py/entry_py/server.py#TOOL%20fetch":
					seen[p.Node] = true
					if p.Claim != "may depend on" || p.Wording != "may be handled by the changed code" || p.Provenance != "inferred" || len(last.EntryAssumptions) != 1 {
						t.Errorf("%s: claim %q wording %q provenance %s assumptions %v", p.Node, p.Claim, p.Wording, p.Provenance, last.EntryAssumptions)
					}
					if want, _ := entrypoint.AssumptionText(last.EntryAssumptions[0].ID); len(last.EntryAssumptions) == 1 && last.EntryAssumptions[0].Text != want {
						t.Errorf("%s: assumption text %q", p.Node, last.EntryAssumptions[0].Text)
					}
				case "cli_command:go/main.go#newRoot.CLI%20serve":
					if p.Distance == 1 {
						seen[p.Node] = true
						if p.Claim != "depends on" || p.Wording != "handled by the changed code" || last.EntryAssumptions != nil {
							t.Errorf("fact command: claim %q wording %q assumptions %v", p.Claim, p.Wording, last.EntryAssumptions)
						}
					}
				}
			}
		}
		if len(seen) != 3 {
			t.Errorf("paths reached %v, want serve, serve debug and fetch", seen)
		}
		golden.Check(t, goldenPath("entry-tiers"), normalise(t, r))
	})
}

// TestEntryReachedGolden (row G9): a changed function that a route, two
// commands and a tool reach (testdata/fixtures/entry-shared, the inferred
// command "docs find" among them) lists every one of them in one list
// ordered by kind, the inferred command with "may" and its assumption.
func TestEntryReachedGolden(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		cache := parsetest.CacheDir(t)
		copyTree(t, "../../testdata/fixtures/entry-shared", root)
		index1 := func() {
			var stream bytes.Buffer
			opt := index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: cache}}
			if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
				t.Fatal(err)
			}
			out, err := entrytest.WithSharedFixtureRecords(&stream)
			if err != nil {
				t.Fatal(err)
			}
			if err := ingest.Stream(ctx, out, s); err != nil {
				t.Fatal(err)
			}
		}
		index1()
		path := filepath.Join(root, "main.go")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), "return load(q)", "return load(q + q)", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		index1()
		c := compare(t, ctx, s, "previous", root)
		r := report(t, ctx, s, c, "function:main.go#search")
		if len(r.Impacts) != 1 {
			t.Fatalf("impacts %d", len(r.Impacts))
		}
		var got []string
		for _, e := range r.Impacts[0].Impact.EntryPoints {
			got = append(got, e.Kind+" "+e.Node+" "+e.Claim)
			if e.Node == "cli_command:main.go#CLI%20docs%20find" && (len(e.Assumptions) != 1 || e.Assumptions[0].ID != "EA-3") {
				t.Errorf("inferred command without its assumption: %+v", e)
			}
		}
		want := []string{
			"route route:main.go#ANY%20%2Fdocs%2Fsearch depends on",
			"cli_command cli_command:main.go#CLI%20docs%20find may depend on",
			"cli_command cli_command:main.go#CLI%20docs%20search depends on",
			"cli_command cli_command:main.go#CLI%20docs depends on",
			"mcp_tool mcp_tool:main.go#TOOL%20search_docs depends on",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("entry points\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		golden.Check(t, goldenPath("entry-reached"), normalise(t, r))
	})
}
