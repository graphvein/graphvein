package changes_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCreatedClassImpact is row WK-1 for change impact: what creates a class
// depends on its constructor, not on what its fields call, and only a changed
// file leads to the files that import it (I10).
func TestCreatedClassImpact(t *testing.T) {
	backends(t, func(t *testing.T, b backend) {
		ctx := context.Background()
		s, err := b.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		root, cache := filepath.Join(t.TempDir(), "repo"), filepath.Join(t.TempDir(), "cache")
		copyTree(t, "../../testdata/fixtures/ts-created", root)
		indexInto(t, ctx, s, root, cache)
		for _, edit := range [][3]string{
			{"src/tables.ts", "prisma.movie.create({ data: { id: 1 } })", "prisma.movie.create({ data: { id: 2 } })"},
			{"src/classes.ts", "  constructor() {\n    void writeLog();", "  constructor() {\n    await writeLog();"},
			{"src/flag.ts", `name !== ""`, `name === ""`},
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
		c := compare(t, ctx, s, "previous", root)
		want := [][]string{
			{"class:src/classes.ts#Radarr", "method:src/classes.ts#Plain.save"},
			{"function:src/server.ts#plain", "file:src/server.ts#src%2Fserver.ts", "route:src/server.ts#GET%20%2Fplain"},
			{"file:src/start.ts#src%2Fstart.ts"},
		}
		r := report(t, ctx, s, c, "function:src/tables.ts#writeMovie", "method:src/classes.ts#Plain.constructor", "function:src/flag.ts#flag")
		for i, im := range r.Impacts {
			var got []string
			for _, p := range im.Impact.Paths {
				got = append(got, p.Node)
			}
			if !slices.Equal(got, want[i]) {
				t.Errorf("%s: %v, want %v", im.Seed, got, want[i])
			}
		}
	})
}
