package changes_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

// TestProcedureImpactGolden (ADR 0104, rows C23, I4 and I21 of
// docs/contract/claims/change-impact.md) compares two revisions of the tRPC
// fixture: the second changes the function behind post.count and the body
// of post.byId, renames ping and turns user.rename into a query. The
// function reaches its procedure and the procedure its calls; the calls of
// the renamed procedure lose their link.
func TestProcedureImpactGolden(t *testing.T) {
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root := filepath.Join(t.TempDir(), "repo")
		cache := filepath.Join(t.TempDir(), "cache")
		copyTree(t, "../../testdata/fixtures/trpc/app", root)
		indexInto(t, ctx, s, root, cache)
		d1 := dump(t, ctx, s, "fixture")
		for _, edit := range [][3]string{
			{"src/server/routers/post.ts", "return 3;", "return 4;"},
			{"src/server/routers/post.ts", "=> input.id)", "=> input.id + \"\")"},
			{"src/server/root.ts", "ping: publicProcedure", "pong: publicProcedure"},
			{"src/server/routers/user.procedure.ts", ".mutation(", ".query("},
		} {
			path := filepath.Join(root, filepath.FromSlash(edit[0]))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), edit[1]) {
				t.Fatalf("%s has no %q", edit[0], edit[1])
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[1], edit[2], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexInto(t, ctx, s, root, cache)
		d2 := dump(t, ctx, s, "fixture")
		c := compare(t, ctx, s, "previous", root)
		checkRaw(t, "procedures", c, d1, d2)
		r := report(t, ctx, s, c,
			"function:src/server/routers/post.ts#countPosts",
			"rpc_procedure:src/server/routers/post.ts#postRouter.PROCEDURE%20byId",
		)
		for i, want := range []string{"rpc_procedure", "rpc_call"} {
			reached := false
			for _, p := range r.Impacts[i].Impact.Paths {
				reached = reached || p.Kind == want
			}
			if !reached {
				t.Errorf("%s reaches no %s", r.Impacts[i].Seed, want)
			}
		}
		golden.Check(t, goldenPath("procedures"), normalise(t, r))
	})
}
