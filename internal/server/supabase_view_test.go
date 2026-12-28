package server

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// supabaseRepo is the repository name of the supabase-calls fixture.
const supabaseRepo = "supabase-calls"

const (
	supabaseRoute    = "route:apps/web/app/api/total/route.ts#GET%20%2Fapi%2Ftotal"
	supabaseLoad     = "function:apps/web/lib/load.ts#load"
	supabaseAdd      = "db_function:supabase/migrations/20240102000000_changes.sql#public.add%28integer%2Cinteger%29"
	supabaseHello    = "edge_function:supabase/functions/hello/index.ts#hello"
	supabaseReport   = "edge_function:supabase/functions/report/main.ts#report"
	supabaseDocument = "storage_bucket:supabase/migrations/20240101000000_functions.sql#documents"
)

// indexSupabaseFixture indexes a copy of the fixture and returns its root.
func indexSupabaseFixture(t *testing.T, w store.Store) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/supabase-calls")); err != nil {
		t.Fatal(err)
	}
	indexRepository(t, root, w, supabaseRepo)
	return root
}

// supabaseChainCases are the chains of row CH16: a caller down to a function,
// a bucket and an edge function with what that one runs, and each of them
// up to its users.
func supabaseChainCases() []chainCase {
	return []chainCase{
		{"chain-supabase-caller", supabaseRepo, chainPath(supabaseLoad)},
		{"chain-supabase-function", supabaseRepo, chainPath(supabaseAdd, "direction=up")},
		{"chain-supabase-edge-function", supabaseRepo, chainPath(supabaseReport)},
		{"chain-supabase-bucket", supabaseRepo, chainPath(supabaseDocument, "direction=up")},
	}
}

// supabaseBody requests a path of the fixture's index and checks its golden.
func supabaseBody(t *testing.T, s store.Store, root, name, path string, check bool) {
	t.Helper()
	opt := testOptions(root, s)
	opt.Repository = supabaseRepo
	rec := get(t, opt, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
	}
	if check {
		golden.CheckRoot(t, filepath.Join("testdata", name+".golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
	}
}

// TestSupabaseViews checks what the views show of a Supabase project (ADR
// 0130) on both backends: the Schema section's groups, the Flow tab of a
// route whose handler reaches a function, an edge function and a bucket, and
// the jump-to search.
func TestSupabaseViews(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := indexSupabaseFixture(t, w)
		for _, c := range []struct{ name, path string }{
			{"schema-objects-supabase", "/api/v0/schema/objects"},
			{"flow-supabase", "/api/v0/api/flow?id=" + url.QueryEscape(supabaseRoute)},
			{"search-supabase", "/api/v0/search?q=" + url.QueryEscape("hello")},
		} {
			supabaseBody(t, s, root, c.name, c.path, true)
		}
	})
}

// TestSchemaObjectsUses checks the groups' users on the fixture: linked
// calls with their wording, and an open call beside the functions it may
// mean.
func TestSchemaObjectsUses(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := indexSupabaseFixture(t, w)
		opt := testOptions(root, s)
		opt.Repository = supabaseRepo
		var body schemaObjectsResponse
		decodeInto(t, get(t, opt, http.MethodGet, "/api/v0/schema/objects", nil), &body)
		find := func(list []schemaObject, id string) schemaObject {
			for _, o := range list {
				if o.Node.Identity == id {
					return o
				}
			}
			t.Fatalf("%s is not listed", id)
			return schemaObject{}
		}
		add := find(body.Functions, supabaseAdd)
		if len(add.UsedBy) != 5 || add.UsedBy[0].File != "apps/web/lib/load.ts" || add.UsedBy[0].Wording != "calls database function" || add.UsedBy[0].Confidence != 0.6 {
			t.Errorf("users of add: %+v", add.UsedBy)
		}
		if add.Definition == nil || add.Definition.File != "supabase/migrations/20240102000000_changes.sql" || add.Definition.Line != 1 {
			t.Errorf("current definition of add: %+v", add.Definition)
		}
		if len(add.PossibleUsers) != 3 || !strings.HasPrefix(add.PossibleUsers[0].Reason, "client_unproven") || !strings.HasPrefix(add.PossibleUsers[1].Reason, "function_dynamic") {
			t.Errorf("possible users of add: %+v", add.PossibleUsers)
		}
		if o := find(body.EdgeFunctions, supabaseHello); len(o.UsedBy) != 4 {
			t.Errorf("users of hello: %+v", o.UsedBy)
		}
		if o := find(body.Buckets, supabaseDocument); len(o.UsedBy) != 9 {
			t.Errorf("users of documents: %+v", o.UsedBy)
		}
	})
}

// TestSupabaseCallers checks that the callers and impact commands answer
// for a function of the migrations, an edge function and a bucket.
func TestSupabaseCallers(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := indexSupabaseFixture(t, w)
		for _, c := range []struct {
			command, target string
			want            int
		}{{"callers", supabaseAdd, 5}, {"callers", supabaseHello, 4}, {"callers", supabaseDocument, 7}, {"callers", "function:supabase/functions/hello/index.ts#handler", 1}} {
			out, err := query.Execute(context.Background(), s, query.Options{Repository: supabaseRepo, Root: root, Command: c.command, Term: c.target, Depth: 1})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Results) != c.want {
				t.Errorf("%s %s: %d results, want %d", c.command, c.target, len(out.Results), c.want)
			}
		}
	})
}
