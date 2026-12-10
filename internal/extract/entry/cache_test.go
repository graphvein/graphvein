package entry

import (
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// cacheInput is a small input of every class a pass's key reads; the
// facts themselves are placeholders (cacheKey reads the digests only).
func cacheInput() Input {
	digests := map[string]FileDigest{
		"cli.ts":                  {Language: "typescript", Hash: "h-cli", Extracted: true},
		"util.ts":                 {Language: "typescript", Hash: "h-util", Extracted: true},
		"package.json":            {Language: "json", Hash: "h-pkg", Extracted: true},
		"README.md":               {Language: "markdown", Hash: "h-readme", Extracted: true},
		"app.py":                  {Language: "python", Hash: "h-py", Extracted: true},
		"main.go":                 {Language: "go", Hash: "h-go", Extracted: true},
		"go.mod":                  {Language: "unknown", Hash: "h-mod", Extracted: true},
		".github/workflows/c.yml": {Language: "yaml", Hash: "h-wf", Extracted: true},
	}
	ts := map[string]facts.Facts{}
	sources := map[string][]byte{}
	for file := range digests {
		ts[file] = facts.Facts{}
		sources[file] = []byte("source of " + file)
	}
	return Input{TypeScript: ts, Go: map[string]facts.Facts{"main.go": {}}, Python: map[string]facts.Facts{"app.py": {}},
		Sources: sources, GoVendor: map[string][]byte{".": []byte("# vendor")}, Unread: []string{"skipped/"},
		Digests: digests, Version: "extractors-test/max=1", Cache: mapCache{}}
}

type mapCache map[string][]byte

func (m mapCache) Load(pass, key string) ([]byte, bool) { d, ok := m[pass+" "+key]; return d, ok }
func (m mapCache) Save(pass, key string, data []byte)   { m[pass+" "+key] = data }

// passKeys returns every pass's key over in.
func passKeys(t *testing.T, in Input) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, p := range passes {
		if p.view == nil {
			continue
		}
		view, blank := p.view(in)
		key, ok := cacheKey(p, view, blank)
		if !ok {
			t.Fatalf("pass %s: no key", p.name)
		}
		out[p.name] = key
	}
	return out
}

// changedPasses lists the passes whose key differs between a and b.
func changedPasses(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for name := range a {
		if a[name] != b[name] {
			out[name] = true
		}
	}
	return out
}

func sameSet(got map[string]bool, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		if !got[w] {
			return false
		}
	}
	return true
}

// TestCacheKeyInputClasses changes one input of each class at a time and
// checks that exactly the passes reading it get another key (the file
// classes are also checked end to end in internal/index).
func TestCacheKeyInputClasses(t *testing.T) {
	base := passKeys(t, cacheInput())
	if again := passKeys(t, cacheInput()); len(changedPasses(base, again)) != 0 {
		t.Fatal("the same input gave another key")
	}
	all := []string{"typescript", "go"}
	cases := []struct {
		name   string
		change func(in *Input) (restore func())
		want   []string
	}{
		{"typescript payload", func(in *Input) func() {
			in.Digests["cli.ts"] = FileDigest{Language: "typescript", Hash: "h2", Extracted: true}
			return nil
		}, []string{"typescript"}},
		{"typescript file not extracted", func(in *Input) func() {
			d := in.Digests["util.ts"]
			d.Extracted = false
			in.Digests["util.ts"] = d
			return nil
		}, []string{"typescript"}},
		{"manifest", func(in *Input) func() {
			in.Digests["package.json"] = FileDigest{Language: "json", Hash: "h2", Extracted: true}
			return nil
		}, []string{"typescript"}},
		{"workflow", func(in *Input) func() {
			in.Digests[".github/workflows/c.yml"] = FileDigest{Language: "yaml", Hash: "h2", Extracted: true}
			return nil
		}, []string{"typescript"}},
		{"a new file", func(in *Input) func() {
			in.Digests["new.json"] = FileDigest{Language: "json", Hash: "h", Extracted: true}
			in.Sources["new.json"] = []byte("{}")
			in.TypeScript["new.json"] = facts.Facts{}
			return nil
		}, []string{"typescript"}},
		{"go payload", func(in *Input) func() {
			in.Digests["main.go"] = FileDigest{Language: "go", Hash: "h2", Extracted: true}
			return nil
		}, []string{"go"}},
		{"go.mod", func(in *Input) func() {
			in.Digests["go.mod"] = FileDigest{Language: "unknown", Hash: "h2", Extracted: true}
			return nil
		}, []string{"go"}},
		{"go vendor", func(in *Input) func() { in.GoVendor["."] = []byte("# other"); return nil }, []string{"go"}},
		{"python source", func(in *Input) func() {
			in.Digests["app.py"] = FileDigest{Language: "python", Hash: "h2", Extracted: true}
			return nil
		}, nil},
		{"markdown", func(in *Input) func() {
			in.Digests["README.md"] = FileDigest{Language: "markdown", Hash: "h2", Extracted: true}
			return nil
		}, nil},
		{"python source naming an uncaught listener", func(in *Input) func() {
			in.Sources["app.py"] = []byte("process.on('uncaughtException')")
			return nil
		}, []string{"typescript"}},
		{"unread paths", func(in *Input) func() { in.Unread = []string{"other/"}; return nil }, []string{"typescript"}},
		{"test rules", func(in *Input) func() {
			rules, err := testscope.Compile([]string{"e2e/**"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			in.Tests = rules
			return nil
		}, all},
		{"extractor version", func(in *Input) func() { in.Version = "extractors-other/max=1"; return nil }, all},
		{"typescript inferred table", func(in *Input) func() {
			saved := TypeScriptInferred
			TypeScriptInferred = append([]InferredFamily{{Family: "yargs", Set: "EA-1", Adjudicated: 99}}, saved[1:]...)
			return func() { TypeScriptInferred = saved }
		}, []string{"typescript"}},
		{"go inferred table", func(in *Input) func() {
			saved := GoInferred
			GoInferred = append([]InferredFamily{{Family: "cobra", Set: "EA-1", Adjudicated: 99}}, saved[1:]...)
			return func() { GoInferred = saved }
		}, []string{"go"}},
		{"go library audit table", func(in *Input) func() {
			saved := goDepsText
			goDepsText += "\n"
			return func() { goDepsText = saved }
		}, []string{"go"}},
		{"typescript fact tier switch", func(in *Input) func() { return SetTypeScriptFactTier(!TypeScriptFactTier()) }, []string{"typescript"}},
		{"fact only switch", func(in *Input) func() { return SetFactOnly() }, all},
		{"inferred override switch", func(in *Input) func() { return SetInferredOverride(0.5) }, all},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := cacheInput()
			if restore := c.change(&in); restore != nil {
				defer restore()
			}
			if got := changedPasses(base, passKeys(t, in)); !sameSet(got, c.want...) {
				t.Fatalf("changed passes %v, want %v", got, c.want)
			}
		})
	}
}

// TestCacheKeyRefused checks the inputs whose key cannot be computed
// exactly: no file digests, no version, or a test hook that the replay
// would not call.
func TestCacheKeyRefused(t *testing.T) {
	p := passes[0]
	for name, change := range map[string]func(*Input) func(){
		"no digests": func(in *Input) func() { in.Digests = nil; return nil },
		"no version": func(in *Input) func() { in.Version = ""; return nil },
		"tag hook":   func(in *Input) func() { SetTagHook(func(string) {}); return func() { SetTagHook(nil) } },
		"api hook":   func(in *Input) func() { SetAPIHook(func(string, string, string) {}); return func() { SetAPIHook(nil) } },
	} {
		t.Run(name, func(t *testing.T) {
			in := cacheInput()
			if restore := change(&in); restore != nil {
				defer restore()
			}
			view, blank := p.view(in)
			if _, ok := cacheKey(p, view, blank); ok {
				t.Fatal("a key was computed")
			}
		})
	}
}

// TestLinkReplaysCache checks that Link stores each pass's output and
// replays it without running the pass when the key matches, and runs it
// again (calling Restore first) when it does not.
func TestLinkReplaysCache(t *testing.T) {
	in := cacheInput()
	cache := mapCache{}
	in.Cache = cache
	restored := 0
	in.Restore = func(v Input) Input { restored++; return v }
	n1, e1, d1 := Link(in)
	cached := 0
	for _, p := range passes {
		if p.view != nil {
			cached++
		}
	}
	if len(cache) != cached || restored != cached {
		t.Fatalf("first link stored %d entries, restored %d views", len(cache), restored)
	}
	for k := range cache {
		cache[k] = []byte(`{"nodes":[{"type":"node","identity":"cli_command:replayed","kind":"cli_command"}],"edges":[],"diagnostics":[]}`)
	}
	n2, _, _ := Link(in)
	if restored != cached || len(n2) != cached || n2[0].Identity != "cli_command:replayed" {
		t.Fatalf("the stored output was not replayed: %d nodes, %d restores", len(n2), restored)
	}
	in.Version = "extractors-other/max=1"
	n3, e3, d3 := Link(in)
	if restored != 2*cached || len(n3) != len(n1) || len(e3) != len(e1) || len(d3) != len(d1) {
		t.Fatalf("a changed version replayed the cache (%d restores)", restored)
	}
}
