package typescript

import (
	"context"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
)

// TestSvelteKitConfigReading covers the literal reading of svelte.config
// and Vite config files (rows SK-1..SK-6 read, SK-U refused): each case is
// read, or refused with the given reason.
func TestSvelteKitConfigReading(t *testing.T) {
	cases := []struct {
		file, source, refusal string
	}{
		{"svelte.config.js", "export default { kit: { alias: { $a: 'src/a' } } };", ""},
		{"svelte.config.js", "const config = { kit: { files: { lib: 'src/x' }, adapter: adapter({ pages: 'build' }) }, preprocess: vitePreprocess() };\nexport default config;", ""},
		{"svelte.config.ts", "import type { Config } from '@sveltejs/kit';\nconst config: Config = { kit: { outDir: '.out' } };\nexport default config satisfies Config;", ""},
		{"svelte.config.js", "export default {};", ""},
		{"svelte.config.js", "export default { kit: { typescript: {} } };", ""},
		{"svelte.config.js", "import config from './base.js';\nexport default config;", "not a top-level const"},
		{"svelte.config.js", "const config = { kit: {} };\nconfig.kit.alias = { $a: 'src/a' };\nexport default config;", "referenced elsewhere"},
		{"svelte.config.js", "export default makeConfig();", "not an object literal"},
		{"svelte.config.js", "const base = {};\nexport default { ...base };", "spread"},
		{"svelte.config.js", "export default { kit: { ...shared } };", "spread"},
		{"svelte.config.js", "const k = 'kit';\nexport default { [k]: {} };", "computed"},
		{"svelte.config.js", "const kit = {};\nexport default { kit };", "shorthand"},
		{"svelte.config.js", "export default { get kit() { return {}; } };", "method or accessor"},
		{"svelte.config.js", "export default { kit: {}, kit: { alias: {} } };", "written twice"},
		{"svelte.config.js", "export default { kit: kitOptions };", "kit is not an object literal"},
		{"svelte.config.js", "export default { kit: { alias: { $a: path.resolve('src/a') } } };", "not a string literal"},
		{"svelte.config.js", "export default { kit: { alias: { [name]: 'src/a' } } };", "computed or non-literal key"},
		{"svelte.config.js", "export default { kit: { alias: { $a: 'src/a', $a: 'src/b' } } };", "repeats the key"},
		{"svelte.config.js", "export default { kit: { alias: { 1: 'src/a' } } };", "computed or non-literal key"},
		{"svelte.config.js", "export default { kit: { alias: { '1': 'src/a' } } };", "array index"},
		{"svelte.config.js", "export default { kit: { alias: { ...more } } };", "not a literal key and value"},
		{"svelte.config.js", "export default { kit: { files: { lib: `${root}/lib` } } };", "not a string literal"},
		{"svelte.config.js", "export default { kit: { outDir: dir } };", "kit.outDir is not a string literal"},
		{"svelte.config.js", "export default { kit: { typescript: { config: (c) => c } } };", "typescript.config"},
		{"svelte.config.js", "module.exports = { kit: {} };", "module.exports"},
		{"svelte.config.js", "const config = {};\nexport { config as default };", "single `export default`"},
		{"vite.config.ts", "import { sveltekit } from '@sveltejs/kit/vite';\nexport default { plugins: [sveltekit()] };", ""},
		{"vite.config.ts", "import { sveltekit as kit } from '@sveltejs/kit/vite';\nexport default { plugins: [kit({})] };", "passes options"},
		{"vite.config.ts", "import { sveltekit } from '@sveltejs/kit/vite';\nconst p = sveltekit;\nexport default { plugins: [p()] };", "other than as sveltekit()"},
		{"vite.config.ts", "import * as kit from '@sveltejs/kit/vite';\nexport default { plugins: [kit.sveltekit()] };", "namespace"},
		{"vite.config.ts", "import { plugins } from './plugins.js';\nexport default { plugins };", "does not import sveltekit"},
	}
	jobs := make([]parse.Job, len(cases))
	for i, c := range cases {
		jobs[i] = parse.Job{Language: SvelteKitLanguage(c.file), Source: []byte(c.source)}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		got := ReadSvelteKitFile(c.file, results[i].Root, results[i].SyntaxError, results[i].Err)
		why := got.Unread
		if why == "" {
			why = got.PluginOptions
		}
		switch {
		case c.refusal == "" && why != "":
			t.Errorf("%s %q: refused (%s), want read", c.file, c.source, why)
		case c.refusal != "" && !strings.Contains(why, c.refusal):
			t.Errorf("%s %q: got %q, want a refusal containing %q", c.file, c.source, why, c.refusal)
		}
	}
}

// TestSvelteKitNodePaths checks the Node path helpers the generator uses.
func TestSvelteKitNodePaths(t *testing.T) {
	for _, c := range [][3]string{{".svelte-kit", ".", ".."}, {"app/.svelte-kit", "app/src/lib", "../src/lib"}, {"a", "a", ""}, {".", "src", "src"}} {
		if got := nodeRelative(c[0], c[1]); got != c[2] {
			t.Errorf("nodeRelative(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
	for _, c := range [][2]string{{"src/service-worker", ""}, {"src/sw.ts", ".ts"}, {"src/.hidden", ""}, {"a.", "."}} {
		if got := nodeExtname(c[0]); got != c[1] {
			t.Errorf("nodeExtname(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	if nodePath("app", "../../x") != "" || nodePath("app", "/abs") != "" || nodePath("app", "src") != "app/src" {
		t.Error("nodePath does not refuse paths outside the repository")
	}
}
