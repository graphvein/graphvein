package typescript

import (
	"context"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
)

const tsdownHead = "import { defineConfig } from 'tsdown';\n"

// workspaceBuildOutputs reads a one-package workspace and returns its
// mapped outputs with their sources.
func workspaceBuildOutputs(t *testing.T, tool, manifest, config string, extra ...string) map[string]string {
	t.Helper()
	sources := map[string][]byte{
		"package.json":             []byte(`{"workspaces":["p"]}`),
		"p/package.json":           []byte(manifest),
		"p/" + tool + ".config.ts": []byte(config),
		"p/src/index.ts":           []byte("export const a = 1;\n"),
		"p/src/sub/index.ts":       []byte("export const a = 1;\n"),
		"p/src/sub/worker.cts":     []byte("export const a = 1;\n"),
	}
	for i := 0; i+1 < len(extra); i += 2 {
		sources[extra[i]] = []byte(extra[i+1])
	}
	files := map[string]Facts{}
	for f := range sources {
		files[f] = Facts{}
	}
	targets := BuildConfigFiles(sources)
	if len(targets) != 1 {
		t.Fatalf("configuration files %v", targets)
	}
	results, err := parse.Batch(context.Background(), []parse.Job{{Language: SvelteKitLanguage(targets[0]), Source: []byte(config)}}, parse.Options{})
	if err != nil {
		t.Fatal(err)
	}
	reading := ReadBuildConfig(targets[0], results[0].Root, results[0].SyntaxError, results[0].Err)
	r := NewModuleResolver(files, sources, WithBuildConfigs(map[string]BuildConfigFile{targets[0]: reading}))
	out := map[string]string{}
	if r.Built() != nil {
		for output, use := range r.builds {
			out[output] = use.Source
		}
	}
	return out
}

// TestWorkspaceBuildShapes checks the closed lists of rows WS-1 and WS-2:
// the output names of the accepted configurations, and one refused form at
// a time.
func TestWorkspaceBuildShapes(t *testing.T) {
	manifest := func(tool, version, script, extra string) string {
		return `{"name":"p","scripts":{"build":"` + script + `"},"devDependencies":{"` + tool + `":"` + version + `"}` + extra + `}`
	}
	tsdown := manifest("tsdown", "^0.22.2", "tsdown", "")
	tsup := manifest("tsup", "^8.5.0", "tsup", "")
	one := func(ext string) map[string]string {
		return map[string]string{"p/dist/index" + ext: "p/src/index.ts"}
	}
	config := func(body string) string { return tsdownHead + "export default defineConfig({ " + body + " });\n" }
	for _, c := range []struct {
		name, tool, manifest, config string
		want                         map[string]string
	}{
		{"defaults", "tsdown", tsdown, config("entry: 'src/index.ts'"), one(".mjs")},
		{"node module package", "tsdown", manifest("tsdown", "0.22.2", "tsdown", `,"type":"module"`), config("entry: ['src/index.ts']"), one(".mjs")},
		{"neutral cjs", "tsdown", tsdown, config("entry: ['src/index.ts'], format: 'cjs', platform: 'neutral'"), one(".js")},
		{"neutral cjs in a module package", "tsdown", manifest("tsdown", "0.22.2", "tsdown", `,"type":"module"`), config("entry: ['src/index.ts'], format: ['cjs', 'esm'], platform: 'neutral'"), map[string]string{"p/dist/index.cjs": "p/src/index.ts", "p/dist/index.js": "p/src/index.ts"}},
		{"common folder", "tsdown", tsdown, config("entry: ['src/sub/index.ts', 'src/sub/worker.cts'], format: 'cjs'"), map[string]string{"p/dist/index.cjs": "p/src/sub/index.ts", "p/dist/worker.cjs": "p/src/sub/worker.cts"}},
		{"map entry", "tsdown", tsdown, config("entry: { 'a/b': 'src/index.ts' }, format: 'cjs', outDir: './lib'"), map[string]string{"p/lib/a/b.cjs": "p/src/index.ts"}},
		{"tsup defaults", "tsup", tsup, "export default { entry: ['src/index.ts'] };\n", one(".js")},
		{"tsup both", "tsup", tsup, "export default { entry: ['src/index.ts'], format: ['cjs', 'esm'] };\n", map[string]string{"p/dist/index.js": "p/src/index.ts", "p/dist/index.mjs": "p/src/index.ts"}},
		{"dts false", "tsdown", tsdown, config("entry: 'src/index.ts', dts: { oxc: true }"), one(".mjs")},
		{"dts only", "tsup", tsup, "export default { entry: ['src/index.ts'], dts: { only: true } };\n", nil},
		{"dts computed", "tsup", tsup, "export default { entry: ['src/index.ts'], dts: opts };\n", nil},
		{"tsup string entry", "tsup", tsup, "export default { entry: 'src/index.ts' };\n", nil},
		{"map name with ./", "tsdown", tsdown, config("entry: { './index': 'src/index.ts' }"), nil},
		{"copy of another name", "tsdown", tsdown, "const copy = [{ from: 'src/style.css', to: 'dist' }];\n" + config("entry: 'src/index.ts', copy"), one(".mjs")},
		{"copy over the output", "tsdown", tsdown, config("entry: 'src/index.ts', copy: [{ from: 'static/index.mjs', to: 'dist' }]"), nil},
		{"copy of a string over the output", "tsdown", tsdown, config("entry: 'src/index.ts', copy: ['static/index.mjs']"), nil},
		{"copy named as the output", "tsdown", tsdown, config("entry: 'src/index.ts', copy: [{ from: 'static/a.mjs', to: 'dist/index.mjs' }]"), nil},
		{"copy of a changed list", "tsdown", tsdown, "const copy = [];\ncopy.push('static/index.mjs');\n" + config("entry: 'src/index.ts', copy"), nil},
		{"copy computed", "tsdown", tsdown, config("entry: 'src/index.ts', copy: files()"), nil},
		{"hook that stamps files", "tsdown", tsdown, "import { utimes } from 'node:fs/promises';\n" + config("entry: 'src/index.ts', hooks: { 'build:done': () => utimes(import.meta.dirname + '/dist/a.css', 1, 1) }"), one(".mjs")},
		{"hook that writes", "tsdown", tsdown, "import { writeFile } from 'node:fs/promises';\n" + config("entry: 'src/index.ts', hooks: { 'build:done': () => writeFile('dist/index.mjs', '') }"), nil},
		{"hook with a namespace", "tsdown", tsdown, "import * as fs from 'node:fs';\n" + config("entry: 'src/index.ts', hooks: { 'build:done': () => fs.rmSync('dist/index.mjs') }"), nil},
		{"hook with a default import", "tsdown", tsdown, "import fs from 'node:fs';\n" + config("entry: 'src/index.ts', hooks: { 'build:done': () => fs.rmSync('dist/index.mjs') }"), nil},
		{"hook with a dynamic import", "tsdown", tsdown, config("entry: 'src/index.ts', hooks: { 'build:done': async () => (await import('./post.mjs')).run() }"), nil},
		{"tsc that emits", "tsup", manifest("tsup", "^8.5.0", "tsup && tsc", ""), "export default { entry: ['src/index.ts'] };\n", nil},
		{"tsc before that emits", "tsup", manifest("tsup", "^8.5.0", "tsc && tsup", ""), "export default { entry: ['src/index.ts'] };\n", nil},
		{"tsc without output", "tsup", manifest("tsup", "^8.5.0", "tsup && tsc --noEmit", ""), "export default { entry: ['src/index.ts'] };\n", one(".js")},
		{"removal after", "tsdown", manifest("tsdown", "^0.22.2", "tsdown && rimraf dist", ""), config("entry: 'src/index.ts'"), nil},
		{"script after that is not declared", "tsdown", manifest("tsdown", "^0.22.2", "tsdown && npm run post", ""), config("entry: 'src/index.ts'"), nil},
		{"script with arguments", "tsdown", manifest("tsdown", "^0.22.2", "tsdown --out-dir lib", ""), config("entry: 'src/index.ts'"), nil},
		{"script with another writer", "tsdown", manifest("tsdown", "^0.22.2", "tsdown && node post.mjs", ""), config("entry: 'src/index.ts'"), nil},
		{"script with an environment", "tsdown", manifest("tsdown", "^0.22.2", "OUT=1 tsdown", ""), config("entry: 'src/index.ts'"), nil},
		{"script with a pipe", "tsdown", manifest("tsdown", "^0.22.2", "tsdown | tee log", ""), config("entry: 'src/index.ts'"), nil},
		{"another release line", "tsdown", manifest("tsdown", "^0.21.0", "tsdown", ""), config("entry: 'src/index.ts'"), nil},
		{"open range", "tsdown", manifest("tsdown", "*", "tsdown", ""), config("entry: 'src/index.ts'"), nil},
		{"configuration in package.json too", "tsdown", manifest("tsdown", "^0.22.2", "tsdown", `,"tsdown":{}`), config("entry: 'src/index.ts'"), nil},
		{"no entry", "tsdown", tsdown, config("format: 'cjs'"), nil},
		{"glob", "tsdown", tsdown, config("entry: ['src/*.ts']"), nil},
		{"negated entry", "tsdown", tsdown, config("entry: ['src/index.ts', '!src/sub/index.ts']"), nil},
		{"computed entry", "tsdown", tsdown, config("entry: [process.env.E ?? 'src/index.ts']"), nil},
		{"entry not scanned", "tsdown", tsdown, config("entry: ['src/none.ts']"), nil},
		{"entry outside the package", "tsdown", tsdown, config("entry: ['../q/index.ts']"), nil},
		{"two entries, one output", "tsdown", tsdown, config("entry: ['src/index.ts', 'src/index.ts'], format: 'cjs'"), nil},
		{"computed format", "tsdown", tsdown, config("entry: 'src/index.ts', format: process.env.F"), nil},
		{"iife", "tsdown", tsdown, config("entry: 'src/index.ts', format: 'iife'"), nil},
		{"outDir outside", "tsdown", tsdown, config("entry: 'src/index.ts', outDir: '../dist'"), nil},
		{"spread", "tsdown", tsdown, config("...base, entry: 'src/index.ts'"), nil},
		{"computed key", "tsdown", tsdown, config("entry: 'src/index.ts', [k]: 'lib'"), nil},
		{"repeated key", "tsdown", tsdown, config("entry: 'src/index.ts', entry: 'src/sub/index.ts'"), nil},
		{"shorthand of a read key", "tsdown", tsdown, config("entry: 'src/index.ts', outDir"), nil},
		{"unbundle", "tsdown", tsdown, config("entry: 'src/index.ts', unbundle: true"), nil},
		{"outExtensions", "tsdown", tsdown, config("entry: 'src/index.ts', outExtensions: () => ({ js: '.x.js' })"), nil},
		{"alias", "tsdown", tsdown, config("entry: 'src/index.ts', alias: { a: 'b' }"), nil},
		{"another hook", "tsdown", tsdown, config("entry: 'src/index.ts', hooks: { 'build:prepare': (c) => c }"), nil},
		{"a hooks function", "tsdown", tsdown, config("entry: 'src/index.ts', hooks: (h) => h"), nil},
		{"another plugin", "tsdown", tsdown, config("entry: 'src/index.ts', plugins: [plugin()]"), nil},
		{"replacement of code", "tsdown", tsdown, "import replace from '@rollup/plugin-replace';\n" + config("entry: 'src/index.ts', plugins: [replace({ values: { a: 'b' } })]"), nil},
		{"array configuration", "tsdown", tsdown, tsdownHead + "export default defineConfig([{ entry: 'src/index.ts' }]);\n", nil},
		{"function configuration", "tsdown", tsdown, tsdownHead + "export default defineConfig(() => ({ entry: 'src/index.ts' }));\n", nil},
		{"defineConfig of another module", "tsdown", tsdown, "import { defineConfig } from './mine';\nexport default defineConfig({ entry: 'src/index.ts' });\n", nil},
		{"named configuration", "tsdown", tsdown, "const c = { entry: 'src/index.ts' };\nexport default c;\n", nil},
		{"tsup outExtension", "tsup", tsup, "export default { entry: ['src/index.ts'], outExtension: () => ({ js: '.cjs' }) };\n", nil},
		{"tsup esbuildOptions", "tsup", tsup, "export default { entry: ['src/index.ts'], esbuildOptions(o) { o.entryNames = 'x'; } };\n", nil},
		{"tsup onSuccess", "tsup", tsup, "export default { entry: ['src/index.ts'], onSuccess: 'node post.mjs' };\n", nil},
	} {
		got := workspaceBuildOutputs(t, c.tool, c.manifest, c.config)
		if len(got) != 0 || len(c.want) != 0 {
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s: outputs %v, want %v", c.name, got, c.want)
			}
		}
	}
	for _, c := range []struct {
		name, build, scripts, project string
		want                          map[string]string
	}{
		{"scripts before", "npm run clean && tsdown", `"clean":"rimraf dist"`, "", one(".mjs")},
		{"script after that runs a file", "tsdown && npm run post", `"post":"node post.mjs"`, "", nil},
		{"postbuild that runs a file", "tsdown", `"postbuild":"node post.mjs"`, "", nil},
		{"post script of a script after", "tsdown && npm run types", `"types":"tsc --noEmit","posttypes":"node post.mjs"`, "", nil},
		{"inline copy", "tsdown && npm run copy", `"copy":"node -e \"const fs=require('fs');fs.mkdirSync('dist',{recursive:true});fs.copyFileSync('a.json','dist/a.json')\""`, "", one(".mjs")},
		{"inline copy over the output", "tsdown && npm run copy", `"copy":"node -e \"const fs=require('fs');fs.copyFileSync('a.mjs','./dist/index.mjs')\""`, "", nil},
		{"inline write", "tsdown && npm run copy", `"copy":"node -e \"const fs=require('fs');fs.writeFileSync('dist/index.mjs','')\""`, "", nil},
		{"tsc declarations by configuration", "tsdown && tsc -p tsconfig.build.json", `"a":"b"`, `{ "compilerOptions": { "emitDeclarationOnly": true, /* c */ } }`, one(".mjs")},
		{"tsc that emits by configuration", "tsdown && tsc -p tsconfig.build.json", `"a":"b"`, `{ "compilerOptions": { "emitDeclarationOnly": false } }`, nil},
	} {
		got := workspaceBuildOutputs(t, "tsdown", `{"name":"p","scripts":{"build":"`+c.build+`",`+c.scripts+`},"devDependencies":{"tsdown":"^0.22.2"}}`, config("entry: 'src/index.ts'"), "p/tsconfig.build.json", c.project)
		if (len(got) != 0 || len(c.want) != 0) && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: outputs %v, want %v", c.name, got, c.want)
		}
	}
	got := workspaceBuildOutputs(t, "tsdown", tsdown, "import replace from '@rollup/plugin-replace';\n"+config("entry: 'src/index.ts', plugins: [replace({ preventAssignment: true, values: { __VERSION__: 'b' } })]"))
	if !reflect.DeepEqual(got, one(".mjs")) {
		t.Errorf("constant replacement: outputs %v", got)
	}
}
