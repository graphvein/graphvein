package supabase

import (
	"strings"
	"testing"
)

// TestProjectOf checks row SB-P1's order: the package's own project, the
// one inside the package, the one above it, and never one elsewhere.
func TestProjectOf(t *testing.T) {
	list := func(dirs ...string) []*Project {
		var out []*Project
		for _, d := range dirs {
			out = append(out, &Project{Dir: d})
		}
		return out
	}
	manifests := func(dirs ...string) map[string][]byte {
		out := map[string][]byte{}
		for _, d := range dirs {
			out[strings.TrimPrefix(d+"/package.json", "/")] = nil
		}
		return out
	}
	for _, c := range []struct {
		name     string
		projects []*Project
		sources  map[string][]byte
		file     string
		want     string
		several  int
	}{
		{"nearest above the file", list("supabase", "apps/a/supabase"), manifests("", "apps/a"), "apps/a/src/x.ts", "apps/a/supabase", 0},
		{"a file of the project", list("supabase", "x/supabase"), manifests(""), "x/supabase/functions/f/index.ts", "x/supabase", 0},
		{"inside the package before above it", list("supabase", "apps/a/db/supabase"), manifests("", "apps/a"), "apps/a/src/x.ts", "apps/a/db/supabase", 0},
		{"above the package", list("supabase", "apps/b/supabase"), manifests("", "apps/a", "apps/b"), "apps/a/src/x.ts", "supabase", 0},
		{"the only one, elsewhere", list("packages/db/supabase"), manifests("apps/a"), "apps/a/x.ts", "", 0},
		{"several inside the package", list("apps/a/p/supabase", "apps/a/q/supabase"), manifests("apps/a"), "apps/a/x.ts", "", 2},
		{"several elsewhere", list("p/supabase", "q/supabase"), manifests("apps/a"), "apps/a/x.ts", "", 0},
		{"none", nil, manifests(""), "x.ts", "", 0},
	} {
		p, several := ProjectOf(c.projects, c.file, c.sources)
		got := ""
		if p != nil {
			got = p.Dir
		}
		if got != c.want || len(several) != c.several {
			t.Errorf("%s: %q %v, want %q and %d", c.name, got, several, c.want, c.several)
		}
	}
}

// TestConfigUnread checks that a config.toml that cannot be read is a
// diagnostic, leaves the functions of the directory and marks the buckets.
func TestConfigUnread(t *testing.T) {
	out := Link(Input{Sources: map[string][]byte{
		"supabase/config.toml":                 []byte("[functions.a\n"),
		"supabase/functions/hello/index.ts":    []byte("Deno.serve(() => new Response())\n"),
		"supabase/functions/_shared/index.ts":  nil,
		"supabase/functions/hello/deeper/x.ts": nil,
	}})
	if len(out.Diagnostics) != 1 || out.Diagnostics[0].Code != ConfigUnreadCode {
		t.Fatalf("diagnostics: %+v", out.Diagnostics)
	}
	if len(out.Projects) != 1 || len(out.Projects[0].Functions) != 1 || out.Projects[0].Functions["hello"] == "" || len(out.Projects[0].BucketGaps) != 1 || len(out.Projects[0].EdgeGaps) != 1 {
		t.Errorf("project: %+v", out.Projects[0])
	}
}
