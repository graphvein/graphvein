package changes_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/changes"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
)

// TestSupabaseImpactGolden (ADR 0130, row C24 and relations I22..I25 of
// docs/contract/claims/change-impact.md) compares two revisions of the
// supabase-calls fixture: the second changes the body of the function add,
// makes the bucket exports public, moves one of its uses to another bucket
// and changes the handler of the edge function hello. Each reaches the code
// that uses it, and the changed function the edge function that runs it.
func TestSupabaseImpactGolden(t *testing.T) {
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		cache := filepath.Join(t.TempDir(), "cache")
		copyTree(t, "../../testdata/fixtures/supabase-calls", root)
		indexIt := func() {
			var stream bytes.Buffer
			opt := index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: cache}}
			if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
				t.Fatal(err)
			}
			if err := ingest.Stream(ctx, &stream, s); err != nil {
				t.Fatal(err)
			}
		}
		indexIt()
		d1 := dump(t, ctx, s, "fixture")
		for file, edit := range map[string][2]string{
			"supabase/migrations/20240102000000_changes.sql": {"select b + a", "select b + a + 0"},
			"supabase/config.toml":                           {"[storage.buckets.exports]\npublic = false", "[storage.buckets.exports]\npublic = true"},
			"supabase/functions/hello/index.ts":              {"return reply(data);", "return reply({ data });"},
			"src/storage.ts":                                 {"return supabase.storage.from(\"exports\")", "return supabase.storage.from(\"avatars\")"},
		} {
			path := filepath.Join(root, filepath.FromSlash(file))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), edit[0]) {
				t.Fatalf("%s has no %q", file, edit[0])
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[0], edit[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexIt()
		d2 := dump(t, ctx, s, "fixture")
		c := compare(t, ctx, s, "previous", root)
		checkRaw(t, "supabase", c, d1, d2)
		r := report(t, ctx, s, c,
			"db_function:supabase/migrations/20240102000000_changes.sql#public.add%28integer%2Cinteger%29",
			"edge_function:supabase/functions/hello/index.ts#hello",
			"storage_bucket:supabase/config.toml#exports",
			"function:supabase/functions/hello/index.ts#handler",
		)
		golden.Check(t, goldenPath("supabase"), normalise(t, r))
	})
}

// TestReplacedFunctionIsOneChange: a new migration that replaces a function
// moves the function's node to its file. The comparison shows one changed
// function, and neither its calls nor its first migration as lost.
func TestReplacedFunctionIsOneChange(t *testing.T) {
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		copyTree(t, "../../testdata/fixtures/supabase-calls", root)
		indexIt := func() {
			var stream bytes.Buffer
			if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1}}); err != nil {
				t.Fatal(err)
			}
			if err := ingest.Stream(ctx, &stream, s); err != nil {
				t.Fatal(err)
			}
		}
		indexIt()
		next := "supabase/migrations/20240103000000_again.sql"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(next)), []byte("create or replace function public.add(a integer, b integer) returns integer language sql as $$ select a - b $$;\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		indexIt()
		r := report(t, ctx, s, compare(t, ctx, s, "previous", root), "db_function:"+next+"#public.add%28integer%2Cinteger%29")
		var got []string
		for _, it := range r.Items {
			if it.Change == changes.Removed || it.Row == "C24" {
				got = append(got, it.Row+" "+it.Change+" "+it.Name)
			}
		}
		if want := "C24 changed public.add(integer,integer)"; strings.Join(got, "; ") != want {
			t.Errorf("items %q, want %q", got, want)
		}
		if len(r.Impacts) != 1 || len(r.Impacts[0].Impact.Paths) == 0 {
			t.Errorf("the replaced function reaches no code: %+v", r.Impacts)
		}
	})
}
