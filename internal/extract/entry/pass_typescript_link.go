package entry

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides the link errors of ES modules (toolchain row GTS-10:
// "ES modules are linked first, then evaluated"; review RT A12): Node
// links the whole static import graph of an ES module before it evaluates
// any module of it, and an import or re-export of a name the target module
// does not export is a SyntaxError at link ("does not provide an export
// named"): nothing of the graph runs. The pass decides it only where it
// knows every export of the target, for JavaScript files Node runs as
// written (a TypeScript file may import a type without `type`, which a
// compiler elides; a runner that compiles the program to CommonJS turns a
// missing name into undefined):
//
//   - a repository JavaScript ES module whose exports are all written in
//     it or re-exported from such modules;
//   - an admitted library's entry module, whose exports the API audit
//     lists per release (a name no release lists is missing at every
//     release; a name outside the release the version selects is missing
//     there), and the default export of commander and
//     @commander-js/extra-typings, which their ES module entry (`esm.mjs`,
//     from commander 9.0.0) does not have (oracle, Node v24.22.2: 8.3.0
//     imports module.exports, 9.0.0 to 15.1.0 and extra-typings 14.0.0 and
//     15.1.0 throw).

// linkFails reports a program whose entry is a JavaScript ES module Node
// runs as written and whose static import graph has a link error.
func (p *tsPass) linkFails(entry string) bool {
	if p.prog.mode.cjs || p.mappedEntry[entry] {
		return false
	}
	for _, r := range p.runsOf(entry) {
		if r.runner != "node" {
			// tsx, ts-node, babel-node: the module is compiled first.
			return false
		}
	}
	return p.graphLinkFails(entry, map[string]bool{})
}

// graphLinkFails walks the static ES module graph from file.
func (p *tsPass) graphLinkFails(file string, seen map[string]bool) bool {
	if seen[file] {
		return false
	}
	seen[file] = true
	if !p.nodeESM(file) {
		return false
	}
	f := p.files[file]
	for _, rec := range f.e.Modules {
		if rec.TypeOnly || rec.Func > 1 || rec.Kind != facts.TSModImport && rec.Kind != facts.TSModExportFrom {
			continue
		}
		var names []string
		for _, n := range rec.Names {
			if !n.TypeOnly {
				names = append(names, n.Name)
			}
		}
		kind, target := p.resolveSpec(file, rec.Source)
		switch kind {
		case tsModRepo:
			if len(names) > 0 && p.nodeESM(target) {
				exports, complete := p.staticExports(target, map[string]bool{})
				if complete {
					for _, n := range names {
						if !exports[n] {
							return true
						}
					}
				}
				for _, n := range names {
					if p.exportCycle(target, n, map[tsExportKey]bool{}) {
						// ResolveExport comes back to the name it resolves
						// (Node: "Detected cycle while resolving name"):
						// the link fails (review TV2 X1).
						return true
					}
				}
			}
			if p.graphLinkFails(target, seen) {
				return true
			}
		case tsModLibrary:
			for _, n := range names {
				if p.libExportMissing(tsLibKey(target), file, n) {
					return true
				}
			}
		}
	}
	return false
}

// nodeESM reports a JavaScript file Node evaluates as an ES module with
// ES module syntax (GTS-2: `.mjs`, or `.js` in a `"type": "module"`
// package or, without a type field, with ES module syntax).
func (p *tsPass) nodeESM(file string) bool {
	f := p.files[file]
	if f == nil {
		return false
	}
	switch path.Ext(file) {
	case ".mjs":
		return true
	case ".js":
	default:
		return false
	}
	esmSyntax := f.e.Module
	for _, rec := range f.e.Modules {
		switch rec.Kind {
		case facts.TSModImport, facts.TSModExportFrom, facts.TSModExport, facts.TSModExportDecl, facts.TSModExportDefault:
			esmSyntax = true
		}
	}
	if !esmSyntax {
		return false
	}
	if dir, ok := p.packageDir(file); ok {
		mf := path.Join(dir, "package.json")
		if dir == "." {
			mf = "package.json"
		}
		if m, _ := p.manifest(mf); m.typ == "commonjs" {
			return false
		}
	}
	return true
}

// staticExports returns the export names of a repository ES module and
// whether they are all known: written in it, or re-exported from
// repository JavaScript ES modules whose exports are all known.
func (p *tsPass) staticExports(file string, seen map[string]bool) (map[string]bool, bool) {
	out := map[string]bool{}
	if seen[file] {
		return out, false
	}
	seen[file] = true
	f := p.files[file]
	if f == nil || !p.nodeESM(file) {
		return out, false
	}
	for _, rec := range f.e.Modules {
		if rec.Func > 1 {
			continue
		}
		switch rec.Kind {
		case facts.TSModExport, facts.TSModExportDecl:
			for _, n := range rec.Names {
				out[n.Name] = true
			}
		case facts.TSModExportDefault:
			out["default"] = true
		case facts.TSModExportFrom:
			if rec.Star && rec.Namespace == "" {
				kind, target := p.resolveSpec(file, rec.Source)
				if kind != tsModRepo {
					return out, false
				}
				sub, ok := p.staticExports(target, seen)
				if !ok {
					return out, false
				}
				for n := range sub {
					if n != "default" {
						out[n] = true
					}
				}
				continue
			}
			if rec.Namespace != "" {
				out[rec.Namespace] = true
			}
			for _, n := range rec.Names {
				if n.Local != "" {
					out[n.Local] = true
				} else {
					out[n.Name] = true
				}
			}
		case facts.TSModExportAssign:
			return out, false
		}
	}
	return out, true
}

// libExportMissing reports an import of a name that the admitted
// library's entry module does not export at any release the version of
// the importing file admits (the API audit's export rows; the default
// export of commander's ES module entry).
func (p *tsPass) libExportMissing(key, file, name string) bool {
	lib := tsLibOf(key)
	v := p.tsLibVersion(lib, file)
	if v.Status == tsVerUnknown {
		return false
	}
	lo, hi := v.Line.Lo, v.Line.Hi
	if v.Status == tsVerFact {
		r, _ := tsParseSemver(v.Read)
		lo, hi = r, r
	}
	if (lib == tsCommander || lib == tsExtra) && name == "default" {
		// commander's esm.mjs (9.0.0 on) has no default export; 8.x has no
		// ES module entry (module.exports is the default).
		return !lo.less(tsSemver{9, 0, 0})
	}
	audited := false
	prefix := key + "|"
	for k := range tsAPIExports {
		if strings.HasPrefix(k, prefix) && !strings.Contains(k[len(prefix):], "|") {
			audited = true
			break
		}
	}
	if !audited {
		return false
	}
	e, ok := tsAPIExports[prefix+name]
	if !ok && lib == tsExtra {
		e, ok = tsAPIExports["commander|"+name]
	}
	if !ok {
		return true
	}
	elo, ok1 := tsParseSemver(e.Lo)
	ehi, ok2 := tsParseSemver(e.Hi)
	if !ok1 || !ok2 {
		return false
	}
	// Missing at every admitted release: the version's releases lie
	// wholly outside the export's.
	return hi.less(elo) || ehi.less(lo)
}

// exportCycle reports an export name of a repository ES module whose
// resolution through named re-exports (`export { x } from`, or `export {
// x }` of a binding the module imports) comes back to a name it already
// resolves (ECMA-262 ResolveExport, the resolveSet: a SyntaxError at
// link). `export *` is not followed: a star cycle resolves to nothing,
// which staticExports decides.
func (p *tsPass) exportCycle(file, name string, seen map[tsExportKey]bool) bool {
	key := tsExportKey{file, name}
	if seen[key] {
		return true
	}
	seen[key] = true
	f := p.files[file]
	if f == nil || !p.nodeESM(file) {
		return false
	}
	follow := func(source, from string) bool {
		if kind, target := p.resolveSpec(file, source); kind == tsModRepo {
			return p.exportCycle(target, from, seen)
		}
		return false
	}
	for _, rec := range f.e.Modules {
		if rec.Func > 1 || rec.TypeOnly {
			continue
		}
		switch rec.Kind {
		case facts.TSModExportFrom:
			if rec.Star {
				continue
			}
			for _, n := range rec.Names {
				exported := n.Local
				if exported == "" {
					exported = n.Name
				}
				if exported == name && !n.TypeOnly {
					return follow(rec.Source, n.Name)
				}
			}
		case facts.TSModExport:
			for _, n := range rec.Names {
				local := n.Local
				if local == "" {
					local = n.Name
				}
				if n.Name != name || n.TypeOnly {
					continue
				}
				for _, imp := range f.e.Modules {
					if imp.Kind != facts.TSModImport || imp.TypeOnly || imp.Func > 1 {
						continue
					}
					for _, in := range imp.Names {
						bound := in.Local
						if bound == "" {
							bound = in.Name
						}
						if bound == local && !in.TypeOnly {
							return follow(imp.Source, in.Name)
						}
					}
				}
			}
		}
	}
	return false
}
