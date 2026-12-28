package typescript

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/scan"
)

// requireProbes is the synthetic tree the oracle adds beside the fixture:
// loader candidates, package.json "main" and "exports" forms, conditions,
// patterns, a package scope of type module and a module-alias table with
// nested aliases.
var requireProbes = map[string]string{
	"probes/package.json":             `{"name":"probes","workspaces":["p/*"],"dependencies":{"declared-pkg":"1"}}`,
	"probes/x":                        `module.exports = 1;`,
	"probes/x.js":                     `module.exports = 2;`,
	"probes/y.json":                   `{}`,
	"probes/y/index.js":               `module.exports = 3;`,
	"probes/d/package.json":           `{"main":"./m.js"}`,
	"probes/d/m.js":                   `module.exports = 4;`,
	"probes/e/package.json":           `{"main":"m"}`,
	"probes/e/m/index.js":             `module.exports = 5;`,
	"probes/f/package.json":           `{"name":"f-local"}`,
	"probes/f/index.json":             `{}`,
	"probes/g/package.json":           `{"main":"nope"}`,
	"probes/g/index.js":               `module.exports = 6;`,
	"probes/h.js":                     `module.exports = 7;`,
	"probes/h/index.js":               `module.exports = 8;`,
	"probes/j.cjs":                    `module.exports = 9;`,
	"probes/k.mjs":                    `export default 10;`,
	"probes/l.mjs":                    `export default 11;`,
	"probes/index.js":                 `module.exports = 12;`,
	"probes/sub/index.js":             `module.exports = 13;`,
	"probes/sub/s.js":                 "require(\".\");\nrequire(\"..\");\nrequire(\"./\");\nrequire(\"../h\");\n",
	"probes/esmscope/package.json":    `{"type":"module"}`,
	"probes/esmscope/t.js":            `export default 1;`,
	"probes/esmscope/c.cjs":           "require(\"./t.js\");\nrequire(\"../x.js\");\n",
	"probes/esmscope/b.js":            "require(\"./t.js\");\n",
	"probes/p/sugar/package.json":     `{"name":"sugar","exports":"./main.js"}`,
	"probes/p/sugar/main.js":          `module.exports = 1;`,
	"probes/p/cond/package.json":      `{"name":"cond","exports":{"node":"./node.js","require":"./req.js","default":"./def.js"}}`,
	"probes/p/cond/node.js":           `module.exports = 1;`,
	"probes/p/cond/req.js":            `module.exports = 1;`,
	"probes/p/cond/def.js":            `module.exports = 1;`,
	"probes/p/deffirst/package.json":  `{"name":"deffirst","exports":{"default":"./def.js","require":"./req.js"}}`,
	"probes/p/deffirst/def.js":        `module.exports = 1;`,
	"probes/p/deffirst/req.js":        `module.exports = 1;`,
	"probes/p/sync/package.json":      `{"name":"sync","exports":{"module-sync":"./sync.js","require":"./req.js"}}`,
	"probes/p/sync/sync.js":           `module.exports = 1;`,
	"probes/p/sync/req.js":            `module.exports = 1;`,
	"probes/p/addons/package.json":    `{"name":"addons","exports":{"node-addons":"./addon.js","default":"./def.js"}}`,
	"probes/p/addons/addon.js":        `module.exports = 1;`,
	"probes/p/addons/def.js":          `module.exports = 1;`,
	"probes/p/nested/package.json":    `{"name":"nested","exports":{".":{"node":{"import":"./i.mjs","require":"./r.js"}}}}`,
	"probes/p/nested/r.js":            `module.exports = 1;`,
	"probes/p/nested/i.mjs":           `export default 1;`,
	"probes/p/nested2/package.json":   `{"name":"nested2","exports":{".":{"node":{"import":"./i.mjs"},"default":"./d.js"}}}`,
	"probes/p/nested2/d.js":           `module.exports = 1;`,
	"probes/p/nested2/i.mjs":          `export default 1;`,
	"probes/p/patterns/package.json":  `{"name":"patterns","exports":{"./a/*":"./lib/a/*.js","./a/b/*":"./lib/b/*.js","./a/*.js":"./lib/star/*.js"}}`,
	"probes/p/patterns/lib/a/x.js":    `module.exports = 1;`,
	"probes/p/patterns/lib/a/x.js.js": `module.exports = 1;`,
	"probes/p/patterns/lib/b/c.js":    `module.exports = 1;`,
	"probes/p/patterns/lib/star/x.js": `module.exports = 1;`,
	"probes/p/nullpat/package.json":   `{"name":"nullpat","exports":{"./*":"./*.js","./private/*":null}}`,
	"probes/p/nullpat/ok.js":          `module.exports = 1;`,
	"probes/p/nullpat/private/x.js":   `module.exports = 1;`,
	"probes/p/mainpkg/package.json":   `{"name":"mainpkg","main":"./lib/index.js"}`,
	"probes/p/mainpkg/lib/index.js":   `module.exports = 1;`,
	"probes/p/mainpkg/lib/other.js":   `module.exports = 1;`,
	"probes/p/mainext/package.json":   `{"name":"mainext","main":"lib/entry"}`,
	"probes/p/mainext/lib/entry.json": `{}`,
	"probes/p/nomain/package.json":    `{"name":"nomain"}`,
	"probes/p/nomain/index.js":        `module.exports = 1;`,
	"probes/p/arr/package.json":       `{"name":"arr","exports":{".":["./a.js","./b.js"]}}`,
	"probes/p/arr/a.js":               `module.exports = 1;`,
	"probes/p/arr/b.js":               `module.exports = 1;`,
	"probes/p/dist/package.json":      `{"name":"dist-pkg","main":"dist/index.js"}`,
	"probes/p/dist/src/index.js":      `module.exports = 1;`,
	"probes/p/selfpkg/package.json":   `{"name":"selfpkg","exports":{"./x":"./x.js"}}`,
	"probes/p/selfpkg/x.js":           `module.exports = 1;`,
	"probes/p/selfpkg/use.js":         "require(\"selfpkg/x\");\nrequire(\"selfpkg/y\");\nrequire(\"selfpkg\");\n",
	"probes/alias/package.json":       `{"name":"alias-probe","_moduleAliases":{"~":"./src","~/special":"./special","$x":"x-target"},"dependencies":{"module-alias":"2.2.3"}}`,
	"probes/alias/main.js":            "const before = require(\"~/other\");\nrequire(\"module-alias\")(__dirname);\nrequire(\"~/special/a\");\nrequire(\"~/special\");\nrequire(\"~/other\");\nrequire(\"~\");\nrequire(\"$x\");\nrequire(\"$xy\");\nrequire(\"fs\");\n",
	"probes/alias/use.js":             "require(\"~/other\");\nrequire(\"~/special/a\");\nrequire(\"$x/inner\");\n",
	"probes/alias/src/index.js":       `module.exports = 1;`,
	"probes/alias/src/other.js":       `module.exports = 1;`,
	"probes/alias/special/a.js":       `module.exports = 1;`,
	"probes/alias/special/index.js":   `module.exports = 1;`,
	"probes/alias/x-target/index.js":  `module.exports = 1;`,
	"probes/alias/x-target/inner.js":  `module.exports = 1;`,
	"probes/a.js": strings.Join([]string{
		`require("./x");`, `require("./y");`, `require("./d");`, `require("./e");`, `require("./f");`, `require("./g");`,
		`require("./h/");`, `require("./h");`, `require("./j.cjs");`, `require("./k.mjs");`, `require("./l");`,
		`require("sugar");`, `require("sugar/x");`, `require("cond");`, `require("deffirst");`, `require("sync");`,
		`require("addons");`, `require("nested");`, `require("nested2");`, `require("patterns/a/b/c");`,
		`require("patterns/a/x.js");`, `require("patterns/a/x");`, `require("nullpat/private/x");`, `require("nullpat/ok");`,
		`require("mainpkg");`, `require("mainpkg/lib/other");`, `require("mainext");`, `require("nomain");`,
		`require("arr");`, `require("dist-pkg");`, `require("fs/promises");`, `require("node:test");`, `require("test");`,
		`require("declared-pkg");`, `require("undeclared-pkg");`, `require("#x");`, `require("./missing");`,
		`require("f-local");`, `require("./x.js");`, `require("./y.json");`,
	}, "\n") + "\n",
}

// TestCommonJSRequireOracle compares every require site of
// testdata/fixtures/commonjs-require and of requireProbes with Node's own
// require.resolve (scripts/oracle/cjs_require/oracle.cjs): a file the
// rows claim must be the file Node resolves; an external package must be
// a built-in Node names, or not found in the repository; a relative
// require the linker warns about must not resolve. Refusals claim
// nothing; Node's answer for them is logged (recall). Opt-in: it needs
// Node 24 (GRAPHVEIN_NODE, else node on PATH) and the module-alias 2.2.3
// package directory (GRAPHVEIN_MODULE_ALIAS_DIR).
func TestCommonJSRequireOracle(t *testing.T) {
	aliasDir := os.Getenv("GRAPHVEIN_MODULE_ALIAS_DIR")
	if aliasDir == "" {
		t.Skip("GRAPHVEIN_MODULE_ALIAS_DIR is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/commonjs-require")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "app", "lib", "_vendor"), filepath.Join(root, "app", "lib", "vendor")); err != nil {
		t.Fatal(err)
	}
	for p, body := range requireProbes {
		at := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	scanned, err := scan.Walk(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]Facts{}
	sources := map[string][]byte{}
	var names []string
	var jobs []parse.Job
	for _, f := range scanned.Files {
		p := f.Record.Path
		sources[p] = f.Source
		files[p] = Facts{Exports: map[string]string{}}
		if f.Record.Language == "javascript" {
			names = append(names, p)
			jobs = append(jobs, parse.Job{Language: "javascript", Source: f.Source})
		}
	}
	results, err := parse.Batch(ctx, jobs, parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range names {
		files[p] = Extract(p, jobs[i].Source, results[i].Root)
	}
	r := NewModuleResolver(files, sources).WithUnread(scanned.Skipped)

	// The registration in force per package scope, and the registering
	// files' lines.
	registered := map[string]map[string]string{}
	regLines := map[string]int{}
	for _, p := range names {
		f := files[p]
		if f.TypeScript == nil {
			continue
		}
		for _, reg := range f.TypeScript.Aliases {
			if reg.Unread || reg.Entry {
				continue
			}
			scope, _, _, _ := r.nearestPackageJSON(path.Dir(p))
			if reg.Default {
				registered[scope] = map[string]string{"default": scope}
			} else {
				registered[scope] = map[string]string{"base": reg.Base}
			}
			regLines[p] = reg.Line
		}
	}
	type oracleCase struct {
		ID       string            `json:"id"`
		File     string            `json:"file"`
		Spec     string            `json:"spec"`
		Register map[string]string `json:"register"`
		res      ModuleResolution
	}
	var cases []oracleCase
	for _, p := range names {
		f := files[p]
		if f.TypeScript == nil {
			continue
		}
		for _, imp := range f.TypeScript.Requires {
			c := oracleCase{ID: fmt.Sprintf("%s:%d:%s", p, imp.Span.StartLine, imp.Module), File: p, Spec: imp.Module}
			c.res = r.ResolveRequire(p, imp.Module, imp.Span.StartLine)
			scope, _, _, _ := r.nearestPackageJSON(path.Dir(p))
			if reg := registered[scope]; reg != nil {
				if line, ok := regLines[p]; !ok || imp.Span.StartLine > line {
					c.Register = reg
				}
			}
			cases = append(cases, c)
		}
	}
	links := map[string]string{}
	for link, dir := range r.links {
		links[link] = dir
	}
	input, _ := json.Marshal(map[string]any{"links": links, "cases": cases})
	casesPath := filepath.Join(t.TempDir(), "cases.json")
	if err := os.WriteFile(casesPath, input, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "../../../scripts/oracle/cjs_require/oracle.cjs", root, casesPath, aliasDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, stderr.String())
	}
	answers := map[string]map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		var a map[string]string
		if err := json.Unmarshal(sc.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		answers[a["id"]] = a
	}
	counts := map[string]int{}
	var lines []string
	for _, c := range cases {
		a, ok := answers[c.ID]
		if !ok {
			t.Errorf("%s: no oracle answer", c.ID)
			continue
		}
		answer := a["file"] + a["builtin"] + a["outside"]
		if a["error"] != "" {
			answer = "error " + a["error"]
		}
		var class string
		switch {
		case c.res.File != "":
			class = "agree_file"
			if a["file"] != c.res.File {
				class = "DISAGREE_file"
			}
		case c.res.External:
			class = "agree_external"
			if a["file"] != "" || a["builtin"] != "" && a["builtin"] != c.Spec {
				class = "DISAGREE_external"
			}
		case c.res.Refusal != "":
			class = "refused_" + c.res.Refusal
			if a["error"] == "" {
				class += "_node_resolves"
			}
		default:
			class = "agree_unresolved"
			if a["error"] == "" {
				class = "DISAGREE_unresolved"
			}
		}
		counts[class]++
		lines = append(lines, fmt.Sprintf("%-40s %s -> graphvein %s%s%s, node %s", class, c.ID, c.res.File, c.res.Refusal, map[bool]string{true: "external"}[c.res.External], answer))
		if strings.HasPrefix(class, "DISAGREE") {
			t.Errorf("%s: graphvein %+v, node %v", c.ID, c.res, a)
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		t.Log(l)
	}
	t.Logf("cases %d: %v", len(cases), counts)
}
