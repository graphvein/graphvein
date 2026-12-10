package entry

import (
	"bytes"
	"encoding/json"
	"path"
	"sort"
	"strings"
)

// This file resolves module specifiers as Node 24 does for the programs
// it runs (review TV2 A4; toolchain row GTS-52): package.json "imports"
// (`#name`) and "exports" with the runtime's conditions, a package's
// reference to itself through its "exports", a workspace package found
// through node_modules, and relative specifiers (an ES module names its
// file exactly; require() adds `.js`, `.json`, `.node` and reads a
// directory's package.json "main" and index file). The TypeScript
// resolver (ADR 0014) reads a package's "types" condition and maps `.js`
// to `.ts`, which Node does not: where Node's rules name another
// repository file, the program loads that one. Where they name no
// repository file (a module Node does not find, a package outside the
// repository, output a build writes), the standing premise EP-1 covers
// it ("its modules resolve and load") and the pass keeps its reading.
//
// Sources: Node v24.22.2 documentation, "Modules: Packages" (conditional
// exports, subpath imports and patterns, self-referencing, the
// "module-sync" and "node-addons" conditions), "Modules: ECMAScript
// modules" (resolution algorithm: PACKAGE_RESOLVE,
// PACKAGE_IMPORTS_EXPORTS_RESOLVE, PACKAGE_TARGET_RESOLVE, mandatory file
// extensions, no directory imports) and "Modules: CommonJS modules"
// (require.resolve's LOAD_AS_FILE, LOAD_AS_DIRECTORY, LOAD_PACKAGE_EXPORTS,
// LOAD_PACKAGE_SELF, LOAD_PACKAGE_IMPORTS).

// Condition sets (Node 24's defaults; esbuild's for a bundle: platform
// node, its "module" condition, no "module-sync").
var (
	tsNodeImportConds    = map[string]bool{"node": true, "import": true, "module-sync": true, "node-addons": true, "default": true}
	tsNodeRequireConds   = map[string]bool{"node": true, "require": true, "module-sync": true, "node-addons": true, "default": true}
	tsBundleImportConds  = map[string]bool{"node": true, "import": true, "module": true, "default": true}
	tsBundleRequireConds = map[string]bool{"node": true, "require": true, "module": true, "default": true}
)

// tsJSON is a JSON value with object keys in their written order (a
// conditions object is matched in that order).
type tsJSON struct {
	kind string // "string", "object", "array", "null", "other"
	s    string
	keys []string
	obj  map[string]*tsJSON
	arr  []*tsJSON
}

// tsParseJSON parses raw JSON keeping key order; nil when it is invalid.
func tsParseJSON(raw []byte) *tsJSON {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, ok := tsJSONValue(dec)
	if !ok {
		return nil
	}
	return v
}

func tsJSONValue(dec *json.Decoder) (*tsJSON, bool) {
	tok, err := dec.Token()
	if err != nil {
		return nil, false
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			v := &tsJSON{kind: "object", obj: map[string]*tsJSON{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, false
				}
				k, ok := kt.(string)
				if !ok {
					return nil, false
				}
				x, ok := tsJSONValue(dec)
				if !ok {
					return nil, false
				}
				if _, dup := v.obj[k]; !dup {
					v.keys = append(v.keys, k)
				}
				v.obj[k] = x
			}
			if _, err := dec.Token(); err != nil {
				return nil, false
			}
			return v, true
		case '[':
			v := &tsJSON{kind: "array"}
			for dec.More() {
				x, ok := tsJSONValue(dec)
				if !ok {
					return nil, false
				}
				v.arr = append(v.arr, x)
			}
			if _, err := dec.Token(); err != nil {
				return nil, false
			}
			return v, true
		}
		return nil, false
	case string:
		return &tsJSON{kind: "string", s: t}, true
	case nil:
		return &tsJSON{kind: "null"}, true
	}
	return &tsJSON{kind: "other"}, true
}

// tsNodeRes is the outcome of Node's resolution of one specifier: a
// repository file, or not decided (decided false: a module Node does not
// find in the repository, a package outside it, a built-in).
type tsNodeRes struct {
	file    string
	decided bool
}

// nodeResolve resolves spec, written in file, as Node 24 does with the
// condition set conds; relative reports whether relative specifiers are
// resolved too (a program plain node runs: they keep the TypeScript
// resolver's reading under tsx, ts-node's ES module mode and bundles,
// whose own resolution adds extensions as it does).
func (p *tsPass) nodeResolve(file, spec string, require, relative bool, conds map[string]bool) tsNodeRes {
	switch {
	case strings.HasPrefix(spec, "#"):
		scope, ok := p.packageDir(file)
		if !ok {
			return tsNodeRes{}
		}
		m, _ := p.manifest(path.Join(scope, "package.json"))
		imports := tsParseJSON(m.raw["imports"])
		if imports == nil || imports.kind != "object" {
			return tsNodeRes{}
		}
		target, ok := tsImportsExportsResolve(spec, imports, conds, true, 0)
		if !ok {
			return tsNodeRes{}
		}
		if strings.HasPrefix(target, "./") {
			return p.nodeExact(path.Clean(path.Join(scope, target)))
		}
		if tsBareSpecifier(target) {
			return p.nodeResolve(file, target, require, relative, conds)
		}
		return tsNodeRes{}
	case strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == "..":
		if !relative {
			return tsNodeRes{}
		}
		x := path.Clean(path.Join(path.Dir(file), spec))
		if !require {
			// An ES module names its file exactly: no extension is added
			// and a directory is no module.
			return p.nodeExact(x)
		}
		return p.nodeLoadFileOrDir(x)
	case strings.HasPrefix(spec, "/") || strings.Contains(spec, ":"):
		return tsNodeRes{}
	}
	name, sub := tsSplitPackage(spec)
	if name == "" {
		return tsNodeRes{}
	}
	// LOAD_PACKAGE_SELF: the nearest package.json names the package and
	// has "exports".
	if scope, ok := p.packageDir(file); ok {
		m, _ := p.manifest(path.Join(scope, "package.json"))
		if m.name == name {
			if exports := tsParseJSON(m.raw["exports"]); exports != nil {
				return p.nodeExports(scope, exports, sub, conds)
			}
		}
	}
	if p.in.Modules == nil {
		return tsNodeRes{}
	}
	dir, ok := p.in.Modules.LinkedPackageDir(file, name)
	if !ok {
		return tsNodeRes{}
	}
	m, _ := p.manifest(path.Join(dir, "package.json"))
	if exports := tsParseJSON(m.raw["exports"]); exports != nil {
		return p.nodeExports(dir, exports, sub, conds)
	}
	if sub != "." {
		x := path.Join(dir, strings.TrimPrefix(sub, "./"))
		if require {
			return p.nodeLoadFileOrDir(x)
		}
		return p.nodeExact(x)
	}
	return p.nodeLoadDir(dir)
}

// nodeExports resolves a subpath ("." or "./x") through a package's
// "exports" (PACKAGE_EXPORTS_RESOLVE).
func (p *tsPass) nodeExports(dir string, exports *tsJSON, sub string, conds map[string]bool) tsNodeRes {
	if exports.kind != "object" || len(exports.keys) == 0 || !strings.HasPrefix(exports.keys[0], ".") {
		if sub != "." {
			return tsNodeRes{}
		}
		exports = &tsJSON{kind: "object", keys: []string{"."}, obj: map[string]*tsJSON{".": exports}}
	}
	target, ok := tsImportsExportsResolve(sub, exports, conds, false, 0)
	if !ok || !strings.HasPrefix(target, "./") {
		return tsNodeRes{}
	}
	return p.nodeExact(path.Clean(path.Join(dir, target)))
}

// nodeExact is a file Node loads by its exact path: a repository file,
// or not decided.
func (p *tsPass) nodeExact(x string) tsNodeRes {
	if p.in.Modules != nil && p.in.Modules.IsFile(x) {
		return tsNodeRes{file: x, decided: true}
	}
	return tsNodeRes{}
}

// nodeLoadFileOrDir is require()'s LOAD_AS_FILE then LOAD_AS_DIRECTORY.
func (p *tsPass) nodeLoadFileOrDir(x string) tsNodeRes {
	for _, ext := range []string{"", ".js", ".json", ".node"} {
		if r := p.nodeExact(x + ext); r.decided {
			return r
		}
	}
	return p.nodeLoadDir(x)
}

// nodeLoadDir is LOAD_AS_DIRECTORY: the directory's package.json "main"
// (as a file, then as a directory's index), then its index file.
func (p *tsPass) nodeLoadDir(x string) tsNodeRes {
	if m, ok := p.manifest(path.Join(x, "package.json")); ok {
		var main string
		if json.Unmarshal(m.raw["main"], &main) == nil && main != "" {
			mm := path.Clean(path.Join(x, main))
			for _, ext := range []string{"", ".js", ".json", ".node"} {
				if r := p.nodeExact(mm + ext); r.decided {
					return r
				}
			}
			for _, idx := range []string{"index.js", "index.json", "index.node"} {
				if r := p.nodeExact(path.Join(mm, idx)); r.decided {
					return r
				}
			}
		}
	}
	for _, idx := range []string{"index.js", "index.json", "index.node"} {
		if r := p.nodeExact(path.Join(x, idx)); r.decided {
			return r
		}
	}
	return tsNodeRes{}
}

// tsImportsExportsResolve is PACKAGE_IMPORTS_EXPORTS_RESOLVE: the target
// string a key (or the longest matching pattern) selects under conds.
func tsImportsExportsResolve(key string, table *tsJSON, conds map[string]bool, imports bool, depth int) (string, bool) {
	if t, ok := table.obj[key]; ok && !strings.Contains(key, "*") {
		return tsTargetResolve(t, "", false, conds, imports, depth)
	}
	var patterns []string
	for _, k := range table.keys {
		if strings.Count(k, "*") == 1 {
			patterns = append(patterns, k)
		}
	}
	sort.SliceStable(patterns, func(i, j int) bool { return tsPatternKeyCompare(patterns[i], patterns[j]) < 0 })
	for _, k := range patterns {
		base, trailer, _ := strings.Cut(k, "*")
		if strings.HasPrefix(key, base) && key != base && (trailer == "" || strings.HasSuffix(key, trailer) && len(key) >= len(k)) {
			match := key[len(base) : len(key)-len(trailer)]
			return tsTargetResolve(table.obj[k], match, true, conds, imports, depth)
		}
	}
	return "", false
}

// tsPatternKeyCompare orders pattern keys as Node's PATTERN_KEY_COMPARE:
// the longer base first, then the longer key.
func tsPatternKeyCompare(a, b string) int {
	ab, _, _ := strings.Cut(a, "*")
	bb, _, _ := strings.Cut(b, "*")
	if len(ab) != len(bb) {
		if len(ab) > len(bb) {
			return -1
		}
		return 1
	}
	if len(a) != len(b) {
		if len(a) > len(b) {
			return -1
		}
		return 1
	}
	return 0
}

// tsTargetResolve is PACKAGE_TARGET_RESOLVE: a string target (with the
// pattern's match put in), the first array entry that resolves, or the
// first key of a conditions object that is "default" or one of conds
// whose value resolves; ok false for null, an invalid target or no
// match.
func tsTargetResolve(t *tsJSON, match string, pattern bool, conds map[string]bool, imports bool, depth int) (string, bool) {
	if t == nil || depth > 16 {
		return "", false
	}
	switch t.kind {
	case "string":
		s := t.s
		if pattern {
			s = strings.ReplaceAll(s, "*", match)
		}
		if !strings.HasPrefix(t.s, "./") {
			if imports && tsBareSpecifier(t.s) {
				return s, true
			}
			return "", false
		}
		for _, seg := range strings.Split(strings.TrimPrefix(s, "./"), "/") {
			if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, "node_modules") {
				return "", false
			}
		}
		return s, true
	case "array":
		for _, x := range t.arr {
			if s, ok := tsTargetResolve(x, match, pattern, conds, imports, depth+1); ok {
				return s, true
			}
		}
	case "object":
		for _, k := range t.keys {
			if k == "default" || conds[k] {
				if s, ok := tsTargetResolve(t.obj[k], match, pattern, conds, imports, depth+1); ok {
					return s, true
				}
				if t.obj[k].kind == "null" {
					return "", false
				}
			}
		}
	}
	return "", false
}

// tsBareSpecifier reports a package specifier: not relative, absolute,
// a URL or a `#` import.
func tsBareSpecifier(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "#") && !strings.Contains(s, ":")
}

// tsSplitPackage splits a bare specifier into its package name and the
// subpath Node matches against "exports" ("." or "./rest").
func tsSplitPackage(spec string) (string, string) {
	parts := strings.Split(spec, "/")
	n := 1
	if strings.HasPrefix(spec, "@") {
		if len(parts) < 2 || parts[1] == "" {
			return "", ""
		}
		n = 2
	}
	name := strings.Join(parts[:n], "/")
	if name == "" || strings.HasPrefix(name, ".") || strings.Contains(name, "%") || strings.Contains(name, "\\") {
		return "", ""
	}
	if len(parts) == n {
		return name, "."
	}
	return name, "./" + strings.Join(parts[n:], "/")
}
