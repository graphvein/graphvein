package index_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildConstantCase is a frontend whose production build is one command:
// API is the constant its call begins with. route is the route the call
// links to, "" for a definition that is not read. A value a file of
// commands gives has row AB-2's assumption.
type buildConstantCase struct {
	name  string
	files map[string]string
	// build runs in Node and leaves the bundle in dist/out.js; sends is the
	// text the bundle holds in place of the constant.
	build, sends string
	route        string
}

const (
	viteBuild    = "await (await import('vite')).build({ logLevel: 'silent' })"
	webpackBuild = "const { default: webpack } = await import('webpack'); const { default: c } = await import('./webpack.prod.cjs'); await new Promise((ok, no) => webpack({ mode: 'production', entry: './src/a.js', output: { path: process.cwd() + '/dist', filename: 'out.js', library: { type: 'commonjs2' } }, ...c }, (e, s) => e || s.hasErrors() ? no(e || new Error(s.toString())) : ok()))"
	viteLib      = "build: { minify: false, rollupOptions: { input: 'src/a.js', output: { entryFileNames: 'out.js' }, preserveEntrySignatures: 'strict' } }"
)

func buildConstantCases() []buildConstantCase {
	dev := "const webpack = require('webpack');\nmodule.exports = { plugins: [new webpack.DefinePlugin({ API: JSON.stringify('/api') })] };\n"
	prod := func(code string) map[string]string {
		return map[string]string{"webpack.dev.cjs": dev, "webpack.prod.cjs": "const webpack = require('webpack');\n" + code}
	}
	return []buildConstantCase{
		{name: "webpack: definitions in a name", files: prod("const constants = { API: JSON.stringify('/v2') };\nmodule.exports = { plugins: [new webpack.DefinePlugin(constants)] };\n"), build: webpackBuild, sends: "/v2"},
		{name: "webpack: definitions written member by member", files: prod("const constants = {};\nconstants.API = JSON.stringify('/v2');\nmodule.exports = { plugins: [new webpack.DefinePlugin(constants)] };\n"), build: webpackBuild, sends: "/v2"},
		{name: "webpack: definitions in an imported script", files: map[string]string{"webpack.dev.cjs": dev, "constants.cjs": "module.exports = { API: JSON.stringify('/v2') };\n", "webpack.prod.cjs": "const webpack = require('webpack');\nmodule.exports = { plugins: [new webpack.DefinePlugin(require('./constants.cjs'))] };\n"}, build: webpackBuild, sends: "/v2"},
		{name: "vite: definitions in a name", files: map[string]string{"vite.old.config.js": "export default { define: { API: '\"/api\"' } };\n", "vite.config.js": "const values = { API: JSON.stringify('/v2') };\nexport default { define: values, " + viteLib + " };\n"}, build: viteBuild, sends: "/v2"},
		{name: "vite: definitions in an imported data file", files: map[string]string{"vite.old.config.js": "export default { define: { API: '\"/api\"' } };\n", "values.json": "{\"API\": \"'/v2'\"}\n", "vite.config.js": "import values from './values.json';\nexport default { define: values, " + viteLib + " };\n"}, build: viteBuild, sends: "/v2"},
		{name: "vite: definitions chosen by the mode", files: map[string]string{"vite.config.js": "export default ({ mode }) => ({ define: mode === 'production' ? { API: '\"/v2\"' } : { API: '\"/api\"' }, " + viteLib + " });\n"}, build: viteBuild, sends: "/v2"},
		{name: "esbuild: a definition in a shell script", files: map[string]string{"dev.js": "import { build } from 'esbuild';\nbuild({ define: { API: '\"/api\"' } });\n", "build.sh": "esbuild src/a.js --bundle --format=esm --define:API='\"/v2\"' --outfile=dist/out.js\n"}, build: "await (await import('esbuild')).build({ entryPoints: ['src/a.js'], bundle: true, format: 'esm', define: { API: '\"/v2\"' }, outfile: 'dist/out.js' })", sends: "/v2"},
		{name: "a definition in a Dockerfile", files: map[string]string{"dev.js": "import { build } from 'esbuild';\nbuild({ define: { API: '\"/api\"' } });\n", "Dockerfile": "FROM node:24\nRUN [\"npx\", \"ng\", \"build\", \"--define\", \"API='/v2'\"]\n"}, route: "/v2/items"},
		{name: "a definition in a workflow", files: map[string]string{"dev.js": "import { build } from 'esbuild';\nbuild({ define: { API: '\"/api\"' } });\n", ".github/workflows/build.yml": "jobs:\n  a:\n    steps:\n      - run: npx ng build -d \"API='/v2'\"\n"}, route: "/v2/items"},
		{name: "vite: one definition", files: map[string]string{"vite.config.js": "export default { define: { API: '\"/api\"' }, " + viteLib + " };\n"}, build: viteBuild, sends: "/api", route: "/api/items"},
		{name: "vite: the name below another tool's globals", files: map[string]string{"vite.config.js": "export default { define: { API: '\"/api\"' }, test: { globals: { API: '/v9' } }, " + viteLib + " };\n"}, build: viteBuild, sends: "/api", route: "/api/items"},
	}
}

func (c buildConstantCase) write(t *testing.T) string {
	t.Helper()
	files := map[string]string{
		"package.json": "{\"name\":\"constants\",\"type\":\"module\",\"dependencies\":{\"express\":\"4.21.2\"}}\n",
		"src/a.js":     "export const items = () => fetch(API + '/items');\n",
		"src/env.d.ts": "declare const API: string;\n",
		"server.cjs":   "const express = require('express');\nconst app = express();\napp.get('/api/items', (q, r) => r.end());\napp.get('/v2/items', (q, r) => r.end());\napp.listen(1);\n",
	}
	for f, text := range c.files {
		files[f] = text
	}
	return writeFiles(t, files)
}

// TestBuildConstantDefinitions checks rows BV-1 and BV-U on definitions the
// reader does not recognize: the constant is not read.
func TestBuildConstantDefinitions(t *testing.T) {
	for _, c := range buildConstantCases() {
		t.Run(c.name, func(t *testing.T) {
			snapshot, _ := pageIndexedAt(t, c.write(t))
			nodes, edges := pageCalls(snapshot)
			got := ""
			if list := edges["src/a.js:1"]; len(list) == 1 {
				got = strings.ReplaceAll(strings.TrimPrefix(list[0].Target, "route:server.cjs#GET%20"), "%2F", "/")
			}
			if got != c.route {
				t.Errorf("links %q, want %q (%v)", got, c.route, nodes["src/a.js:1"].Attributes)
			}
		})
	}
}

// TestBuildConstantDefinitionsOracle builds these frontends with Vite
// 7.1.12, webpack 5.102.1 and esbuild 0.25.12 (GRAPHVEIN_PAGE_ORACLE) and
// reads the constant out of the bundle.
func TestBuildConstantDefinitionsOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_PAGE_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_PAGE_ORACLE is not set")
	}
	for _, c := range buildConstantCases() {
		if c.build == "" {
			continue
		}
		root := c.write(t)
		if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "run.mjs"), []byte(c.build+";\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("node", "run.mjs")
		command.Dir = root
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		out, err := os.ReadFile(filepath.Join(root, "dist", "out.js"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), c.sends) || c.route != "" && c.route != c.sends+"/items" {
			t.Errorf("%s: the bundle does not call %s: %s", c.name, c.sends, out)
		}
	}
}
