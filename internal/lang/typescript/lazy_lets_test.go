package typescript

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
)

// TestLazyLets checks which module-level lets keep their written calls (row
// SB-K3 of docs/extract/supabase.md).
func TestLazyLets(t *testing.T) {
	cases := []struct{ name, source, want string }{
		{"null, filled on first use", "let c = null;\nexport function get() { if (!c) { c = make(); } return c; }", "c=1"},
		{"no value, exported, ??= and ||=", "export let c: C | undefined;\nfunction a() { c ??= make(); }\nfunction b() { c ||= await other(); }", "c=2"},
		{"a parameter's value", "let c = null;\nfunction set(x) { c = x; }\nfunction get() { c = make(); }", ""},
		{"a destructuring", "let c = null;\nfunction get() { c = make(); ({ c } = other()); }", ""},
		{"a loop head", "let c = null;\nfunction get() { c = make(); for (c of list) {} }", ""},
		{"a compound assignment", "let c = null;\nfunction get() { c = make(); c += 1; }", ""},
		{"set back to null", "let c = null;\nfunction get() { c = make(); }\nfunction reset() { c = null; }", ""},
		{"an initial value", "let c = make();\nfunction get() { c = make(); }", ""},
		{"never written", "let c = null;", ""},
		{"not at module level", "function get() { let c = null; c = make(); return c; }", ""},
		{"eval", "let c = null;\nfunction get() { c = make(); eval('c = 1'); }", ""},
		{"another binding with a value", "let c = null;\nfunction get() { c = make(); }\nfunction f() { const c = 1; let d = null; { let c = 2; } }", ""},
	}
	jobs := make([]parse.Job, len(cases))
	for i, c := range cases {
		jobs[i] = parse.Job{Language: "typescript", Source: []byte(c.source)}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: filepath.Join(t.TempDir(), "cache")})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		f := Extract("a.ts", []byte(c.source), results[i].Root)
		var got []string
		if f.Routes != nil {
			for _, l := range f.Routes.LazyLets {
				got = append(got, l.Name+"="+string(rune('0'+len(l.Writes))))
			}
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}
