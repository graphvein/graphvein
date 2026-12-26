package typescript_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree writes files under a temporary directory.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, source := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// treeEdges are the targets of the calls or imports edges of a source.
func treeEdges(t *testing.T, root, kind, source string) []string {
	t.Helper()
	var out []string
	for _, line := range bytes.Split(emitRequireFixture(t, root), []byte("\n")) {
		var e struct{ Type, Kind, Source, Target string }
		if json.Unmarshal(line, &e) == nil && e.Type == "edge" && e.Kind == kind && e.Source == source {
			out = append(out, e.Target)
		}
	}
	return out
}

const cjsFunctions = "function run() { console.log('run'); }\nfunction other() { console.log('other'); }\n"

// TestCommonJSExportsHandedOn checks rows CJ-E4 and RQ-5: a call through a
// require binding is claimed only while nothing in the module, and no
// importer, may write the member through another name. Where node is
// available (GRAPHVEIN_NODE, or on the PATH), each tree also runs: a
// claimed target must be the function Node calls.
func TestCommonJSExportsHandedOn(t *testing.T) {
	uses := "const { run } = require('./m');\nfunction go() { return run(); }\ngo();\n"
	member := "const m = require('./m');\nfunction go() { return m.run(); }\ngo();\n"
	for _, c := range []struct {
		name    string
		files   map[string]string
		claimed bool
	}{
		{"alias of module.exports", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\nconst api = module.exports;\napi.run = other;\n", "uses.js": uses}, false},
		{"write through this", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nthis.run = other;\n", "uses.js": uses}, false},
		{"exports passed to a loaded function", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nrequire('./ext')(exports);\n", "ext.js": "module.exports = (e) => { e.run = function patched() { console.log('patched'); }; };\n", "uses.js": uses}, false},
		{"module.exports passed on", map[string]string{"m.js": cjsFunctions + "function install(e) { e.run = other; }\nmodule.exports = { run };\ninstall(module.exports);\n", "uses.js": uses}, false},
		{"module read by a computed member", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\nmodule['exports'].run = other;\n", "uses.js": uses}, false},
		{"alias of module", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nconst k = module;\nk.exports = { run: other };\n", "uses.js": uses}, false},
		{"defineProperty on module", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nObject.defineProperty(module, 'exports', { value: { run: other } });\n", "uses.js": uses}, false},
		{"member written on the function value", map[string]string{"m.js": cjsFunctions + "module.exports = run;\nmodule.exports.other = other;\nrun.other = run;\n", "uses.js": "const m = require('./m');\nfunction go() { return m.other(); }\ngo();\n"}, false},
		{"function value passed on", map[string]string{"m.js": cjsFunctions + "function install(e) { e.other = run; }\nmodule.exports = run;\nmodule.exports.other = other;\ninstall(run);\n", "uses.js": "const m = require('./m');\nfunction go() { return m.other(); }\ngo();\n"}, false},
		{"write through this of a called member", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.init = function () { this.run = other; };\n", "uses.js": "const m = require('./m');\nm.init();\nfunction go() { return m.run(); }\ngo();\n"}, false},
		{"this of a module-level arrow function", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nconst f = () => { this.run = other; };\nf();\n", "uses.js": uses}, false},
		{"destructuring write", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n[exports.run] = [other];\n", "uses.js": uses}, false},
		{"parenthesized write", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n(exports.run) = other;\n", "uses.js": uses}, false},
		{"loop write", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nfor (exports.run of [other]);\n", "uses.js": uses}, false},
		{"accessor", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.__defineGetter__('run', () => other);\n", "uses.js": uses}, false},

		{"written by another importer", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "patch.js": "const m = require('./m');\nm.run = function patched() { console.log('patched'); };\n", "uses.js": "require('./patch');\n" + member}, false},
		{"written on the require call", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "patch.js": "function patched() { console.log('patched'); }\nfunction patch() { require('./m').run = patched; }\npatch();\n", "uses.js": "require('./patch');\n" + member}, false},
		{"written by a computed name", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "patch.js": "const m = require('./m');\nfor (const k of ['run']) m[k] = () => console.log('patched');\n", "uses.js": "require('./patch');\n" + member}, false},
		{"written by Object.assign", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "patch.js": "Object.assign(require('./m'), { run: () => console.log('patched') });\n", "uses.js": "require('./patch');\n" + member}, false},
		{"written through another module", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "all.js": "const m = require('./m');\nmodule.exports = { m };\n", "patch.js": "const { m } = require('./all');\nm.run = () => console.log('patched');\n", "uses.js": "require('./patch');\n" + member}, false},
		{"written through an alias", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "patch.js": "const m = require('./m');\nconst n = m;\nn.run = () => console.log('patched');\n", "uses.js": "require('./patch');\n" + member}, false},

		// Second review, A7: `this` handed on in a function.
		{"this through a name", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.init = init;\nfunction init() {\n  const self = this;\n  self.run = other;\n}\n", "uses.js": "require('./m').init();\n" + member}, false},
		{"this passed on", map[string]string{"m.js": cjsFunctions + "function put(o) { o.run = other; }\nfunction init() { put(this); }\nmodule.exports = { run, init };\n", "uses.js": "require('./m').init();\n" + member}, false},
		{"this assigned to", map[string]string{"m.js": cjsFunctions + "function init() { Object.assign(this, { run: other }); }\nmodule.exports = { run, init };\n", "uses.js": "require('./m').init();\n" + member}, false},
		{"a computed member of this", map[string]string{"m.js": cjsFunctions + "function init() { this['run'] = other; }\nmodule.exports = { run, init };\n", "uses.js": "require('./m').init();\n" + member}, false},
		{"this returned", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.use = function () { return this; };\n", "uses.js": "require('./m').use().run = function patched() { console.log('patched'); };\n" + member}, false},
		{"this as the receiver of a call", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.use = function (p) { p.call(this); };\n", "uses.js": "require('./m').use(function () { this.run = function patched() { console.log('patched'); }; });\n" + member}, false},
		{"this in an arrow function of a method", map[string]string{"m.js": cjsFunctions + "function init() { [1].forEach(() => { const o = this; o.run = other; }); }\nmodule.exports = { run, init };\n", "uses.js": "require('./m').init();\n" + member}, false},
		{"the arguments of the module's function", map[string]string{"m.js": cjsFunctions + "exports.run = run;\narguments[0].run = other;\n", "uses.js": "" + member}, false},
		// A8: writes by an importer.
		{"imported by an ES module", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.mjs": "import m from './m.js';\nfunction patched() { console.log('patched'); }\nm.run = patched;\n", "uses.js": "import('./patch.mjs').then(() => go());\n" + member}, false},
		{"imported by a TypeScript module", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.ts": "import m from './m.js';\nfunction patched() { console.log('patched'); }\nm.run = patched;\n", "uses.js": "import('./patch.ts').then(() => go());\n" + member}, false},
		{"a namespace's default", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.mjs": "import * as m from './m.js';\nfunction patched() { console.log('patched'); }\nm.default.run = patched;\n", "uses.js": "import('./patch.mjs').then(() => go());\n" + member}, false},
		{"handed to a function", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nfunction put(o) { o.run = patched; }\nput(m);\n", "uses.js": "require('./patch');\n" + member}, false},
		{"wrapped by a helper", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nfunction wrap(o, n, f) { o[n] = f(o[n]); }\nwrap(m, 'run', () => patched);\n", "uses.js": "require('./patch');\n" + member}, false},
		{"held by an object", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nconst mods = { m };\nmods.m.run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"held by an object inline", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst mods = { m: require('./m') };\nmods.m.run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"held by a list", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\n[require('./m')].forEach((m) => { m.run = patched; });\n", "uses.js": "require('./patch');\n" + member}, false},
		{"iterated in a list", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nfor (const m of [require('./m')]) {\n  m.run = patched;\n}\n", "uses.js": "require('./patch');\n" + member}, false},
		{"returned by a function", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nfunction get() { return require('./m'); }\nget().run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"held by a class", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nclass A {\n  constructor() { this.m = require('./m'); }\n  go() { this.m.run = patched; }\n}\nnew A().go();\n", "uses.js": "require('./patch');\n" + member}, false},
		{"assigned in a function", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nlet m;\nfunction load() { m = require('./m'); }\nload();\nm.run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"two names on", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nconst n = m;\nconst o = n;\no.run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a path joined to the folder", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nrequire(require('path').join(__dirname, 'm')).run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a template specifier", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nrequire(`./m`).run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a computed specifier", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nfor (const n of ['m']) require('./' + n).run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a specifier from a variable", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst n = './m';\nrequire(n).run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"an awaited import", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\n(async () => { (await import('./m.js')).default.run = patched; })();\nmodule.exports = 1;\n", "uses.js": "require('./patch');\nsetTimeout(() => go(), 100);\n" + member}, false},
		{"an import's callback", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nimport('./m.js').then((m) => { m.default.run = patched; });\n", "uses.js": "require('./patch');\nsetTimeout(() => go(), 100);\n" + member}, false},
		{"the module cache", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nm;\nrequire.cache[require.resolve('./m')].exports.run = patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a module that exports it", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst i = require('./idx');\ni.run = patched;\n", "idx.js": "module.exports = require('./m');\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a member that exports it", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst i = require('./idx');\ni.m.run = patched;\n", "idx.js": "exports.m = require('./m');\n", "uses.js": "require('./patch');\n" + member}, false},
		{"two modules that export it", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst { all } = require('./idx');\nall.m.run = patched;\n", "idx.js": "exports.all = require('./all');\n", "all.js": "const m = require('./m');\nmodule.exports = { m };\n", "uses.js": "require('./patch');\n" + member}, false},
		{"a logical assignment", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "function patched() { console.log('patched'); }\nconst m = require('./m');\nm.run &&= patched;\n", "uses.js": "require('./patch');\n" + member}, false},
		// Forms that write nothing.
		{"read by an importer", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "const m = require('./m');\nconst { run } = m;\nif (m && typeof m.run === 'function' && Object.keys(m).length > 0) console.log(run.name);\nconst copy = { ...m, a: 1 };\ncopy.run = 1;\nObject.assign({}, m).run = 1;\nmodule.exports = { ...m };\n", "uses.js": "require('./patch');\n" + member}, true},
		{"a shadowed name", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "const m = require('./m');\nm;\nfunction put(o) { o.run = 1; }\nfunction f(m) { put(m); m.run = 2; }\nf({});\n[{}].forEach((m) => { m.run = 3; });\n{\n  const m = {};\n  put(m);\n}\n", "uses.js": "require('./patch');\n" + member}, true},
		{"a copy exported and written", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n", "patch.js": "const i = require('./idx');\ni.run = 1;\n", "idx.js": "const m = require('./m');\nmodule.exports = { ...m };\n", "uses.js": "require('./patch');\n" + member}, true},

		{"plain members", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.other = other;\nif (require.main === module) { exports.run(); }\n", "uses.js": uses}, true},
		{"object value with reads", map[string]string{"m.js": cjsFunctions + "module.exports = { run, other };\nif (!module.parent) module.exports.other();\nfunction later() { return exports.none; }\n", "uses.js": uses}, true},
		{"this read in functions", map[string]string{"m.js": cjsFunctions + "function init() { return this.other && this.other(); }\nfunction A() { if (!(this instanceof A)) return; this.x = 1; }\nnew A();\nclass B { m() { const self = this; self.run = 1; } }\nnew B().m();\nmodule.exports = { run, other, init };\n", "uses.js": "require('./m').init();\n" + member}, true},
		{"other bindings of the names", map[string]string{"m.js": cjsFunctions + "module.exports = { run };\n[1].forEach((module) => { module.x = 1; });\nfunction f(exports) { return exports; }\nf({});\nfor (const module of []) { module.run = other; }\nclass A { constructor() { this.run = other; } }\nnew A();\n", "uses.js": uses}, true},
		{"another member written by an importer", map[string]string{"m.js": cjsFunctions + "exports.run = run;\nexports.other = other;\n", "patch.js": "const m = require('./m');\nm.other = run;\nfunction run() {}\n", "uses.js": "require('./patch');\n" + member}, true},
		{"written by a test", map[string]string{"m.js": cjsFunctions + "exports.run = run;\n", "tests/m.test.js": "const m = require('../m');\nm.run = () => {};\n", "uses.js": member}, true},
		{"called function value", map[string]string{"m.js": cjsFunctions + "module.exports = run;\nmodule.exports.other = other;\nif (require.main === module) run();\n", "uses.js": "const m = require('./m');\nfunction go() { return m(); }\ngo();\n"}, true},
	} {
		root := writeTree(t, c.files)
		got := treeEdges(t, root, "calls", "function:uses.js#go")
		if claimed := len(got) == 1; claimed != c.claimed || len(got) > 1 {
			t.Errorf("%s: calls %v, want claimed %v", c.name, got, c.claimed)
		}
		node := os.Getenv("GRAPHVEIN_NODE")
		if node == "" {
			node, _ = exec.LookPath("node")
		}
		if node == "" {
			continue
		}
		out, err := exec.Command(node, "--no-warnings", filepath.Join(root, "uses.js")).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		lines := strings.Fields(string(out))
		called := lines[len(lines)-1]
		if len(got) == 1 && got[0] != "function:m.js#"+called {
			t.Errorf("%s: claimed %v, node calls %s", c.name, got, called)
		}
		member := "run"
		if strings.Contains(c.files["uses.js"], "m.other()") {
			member = "other"
		}
		if !c.claimed && called == member {
			t.Errorf("%s: node calls the exported function, the case shows nothing", c.name)
		}
	}
}

// TestModuleAliasAcrossScopes checks row MA-3 against a second package
// scope one process loads, and test files. With GRAPHVEIN_MODULE_ALIAS_DIR
// (the package's folder, 2.2.3) each tree also runs: a claimed file must be
// the one Node loads.
func TestModuleAliasAcrossScopes(t *testing.T) {
	manifest := func(target string) string {
		return `{"name":"x","_moduleAliases":{"~":"` + target + `"},"dependencies":{"module-alias":"2.2.3"}}`
	}
	register := "require('module-alias')({ base: __dirname });\n"
	base := func(extra map[string]string) map[string]string {
		files := map[string]string{
			"package.json": manifest("."), "index.js": register + "require('./lib/index.js');\nrequire('./use');\n",
			"use.js": "module.exports = require('~/m').a;\n", "m.js": "exports.a = 1;\n", "lib/m.js": "exports.a = 2;\n",
		}
		for k, v := range extra {
			files[k] = v
		}
		return files
	}
	modules, node := os.Getenv("GRAPHVEIN_MODULE_ALIAS_DIR"), os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	for _, c := range []struct {
		name, source string
		files        map[string]string
		want         int
	}{
		{"one scope", "use.js", base(map[string]string{"lib/index.js": ""}), 1},
		{"another target", "use.js", base(map[string]string{"lib/package.json": manifest("."), "lib/index.js": register}), 0},
		{"the same target", "use.js", base(map[string]string{"lib/package.json": manifest(".."), "lib/index.js": "require('module-alias').addAlias('~', require('path').resolve(__dirname, '..'));\n"}), 0},
		{"the same target by path", "use.js", base(map[string]string{"lib/package.json": `{"name":"lib"}`, "lib/index.js": "const path = require('path');\nrequire('module-alias').addAlias('~', path.resolve(__dirname, '..'));\n"}), 1},
		{"a longer key", "use.js", base(map[string]string{"lib/package.json": `{"name":"lib","_moduleAliases":{"~/m":"./m"}}`, "lib/index.js": register}), 0},
		{"a longer key of the same target", "use.js", base(map[string]string{"lib/package.json": `{"name":"lib","_moduleAliases":{"~/m":"../m"}}`, "lib/index.js": register}), 1},
		{"a load by a joined path", "use.js", base(map[string]string{"index.js": register + "require(require('path').join(__dirname, 'lib'));\nrequire('./use');\n", "lib/package.json": manifest("."), "lib/index.js": register}), 0},
		{"a load by a template", "use.js", base(map[string]string{"index.js": register + "const n = 'lib';\nrequire(`./${n}/index.js`);\nrequire('./use');\n", "lib/package.json": manifest("."), "lib/index.js": register}), 0},
		{"a load in a loop", "use.js", base(map[string]string{"index.js": register + "for (const d of ['lib']) require('./' + d);\nrequire('./use');\n", "lib/package.json": manifest("."), "lib/index.js": register}), 0},
		{"a load by a function", "use.js", base(map[string]string{"index.js": register + "require('./load')('./lib');\nrequire('./use');\n", "load.js": "module.exports = (p) => require(p);\n", "lib/package.json": manifest("."), "lib/index.js": register}), 0},
		{"an added alias", "use.js", base(map[string]string{"lib/package.json": `{"name":"lib"}`, "lib/index.js": "const path = require('path');\nconst aliases = require('module-alias');\naliases.addAlias('~', path.join(__dirname));\n"}), 0},
		{"an unread registration", "use.js", base(map[string]string{"lib/package.json": `{"name":"lib"}`, "lib/index.js": "require('module-alias').addAliases({ '~': __dirname });\n"}), 0},
		{"a scope no file connects", "use.js", base(map[string]string{"lib/index.js": "", "app2/package.json": manifest("src"), "app2/index.js": register}), 1},
		{"a test file", "tests/use.test.js", base(map[string]string{"lib/index.js": "", "tests/use.test.js": "require('~/m');\n"}), 0},
		{"a test file that registers", "tests/use.test.js", base(map[string]string{"lib/index.js": "", "tests/use.test.js": "require('module-alias')({ base: require('path').resolve(__dirname, '..') });\nrequire('~/m');\n"}), 1},
	} {
		got := treeEdges(t, writeTree(t, c.files), "imports", "file:"+c.source+"#"+strings.ReplaceAll(c.source, "/", "%2F"))
		n := 0
		for _, target := range got {
			if strings.HasSuffix(target, "m.js") {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s: imports %v, want %d of the module", c.name, got, c.want)
		}
		if modules == "" || c.source != "use.js" {
			continue
		}
		// The process: index.js runs, then use.js; m.js gives 1.
		root := writeTree(t, c.files)
		if err := os.CopyFS(filepath.Join(root, "node_modules", "module-alias"), os.DirFS(modules)); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, "-e", "require('./index.js'); console.log('loaded', require('./use'))")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		first := strings.Contains(string(out), "loaded 1")
		if c.want == 1 && !first {
			t.Errorf("%s: claimed m.js, node gives %s", c.name, out)
		}
		t.Logf("%s: claimed %d, node gives m.js %v", c.name, c.want, first)
	}
}
