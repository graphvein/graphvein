package entry

import (
	"bytes"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides the module format of compiled output a program runs
// (toolchain rows GTS-16, GTS-46, GTS-51): a program whose entry is
// compiled output mapped to its source, or that loads mapped output, runs
// what the build wrote. tsc's CommonJS output writes each import's
// require where the import is (GTS-51: the oracle ran tsc 3.9.10, 4.9.5,
// 5.9.3 and 6.0.3 with `module` commonjs, and 4.9.5, 5.9.3 and 6.0.3 with
// node16 and nodenext in a CommonJS package), so such a program evaluates
// its imports in place, as a program ts-node compiles to CommonJS does
// (GTS-44). A bundle of tsup or esbuild keeps the ES module order of its
// sources in every output format (the oracle ran tsup 8.5.1 with `cjs`
// and esbuild 0.27.0 with cjs, esm and iife output). A program whose
// output format the pass cannot prove (a build it does not read, tsc
// options that leave the format to the compiler's release, a mix of
// formats) is not claimed when the two orders may differ: a module of it
// runs code before one of its imports of a repository module.

// tsMapped is how a program entry maps to the output its bin runs: the
// tool that writes it ("tsc", "tsup", "esbuild"; tsByStem for a build
// step the rows do not read, mapped by the target's stem under EA-7; ""
// when two bins disagree) and tsc's configuration.
type tsMapped struct{ by, cfg string }

// tsByStem marks output a build step the rows do not read writes, mapped
// to its source by the target's stem (stemTarget): under EA-7 the
// program runs as its source reads.
const tsByStem = "stem"

// Output formats (tscFormat).
const (
	tsFmtCJS = "cjs"
	tsFmtESM = "esm"
)

// noteMapped records how a bin target maps to its source (binTarget):
// two bins whose outputs are written in different formats leave it
// unproven (two bundles keep the same order).
func (p *tsPass) noteMapped(src string, m tsMapped) {
	if old, ok := p.mappedBy[src]; ok && old != m && !(tsBundler(old.by) && tsBundler(m.by)) {
		m = tsMapped{}
	}
	p.mappedBy[src] = m
}

// tsBundler reports a build tool that bundles its entry (GTS-46).
func tsBundler(by string) bool { return by == "tsup" || by == "esbuild" }

// builtMode decides the module format of a program whose entry is mapped
// compiled output: tsc's CommonJS output in place (GTS-51), with the
// configuration's esModuleInterop and a TypeScript release whose emit the
// oracle ran, else not claimed; ES module output and bundles: the
// standing reading; anything else: unproven.
func (p *tsPass) builtMode(entry string) tsCJSMode {
	m := p.mappedBy[entry]
	switch {
	case tsBundler(m.by):
		return tsCJSMode{}
	case m.by == tsByStem:
		// A build step the rows do not read: under EA-7 the output runs
		// as its source reads (the standing reading; stemMapped).
		return tsCJSMode{}
	case m.by == "tsc":
		var files []string
		for f := range p.closureOf(entry) {
			files = append(files, f)
		}
		switch p.tscFormat(m.cfg, files) {
		case tsFmtESM:
			return tsCJSMode{}
		case tsFmtCJS:
			flags := p.in.Modules.CompilerFlagsOf(m.cfg)
			if v := flags.Values["esModuleInterop"]; v == nil || !*v {
				return tsCJSMode{refused: true}
			}
			lo := tsSemver{3, 0, 0}
			if mod := flags.Strings["module"]; mod != nil && strings.HasPrefix(strings.ToLower(*mod), "node") {
				// node16 and nodenext exist from TypeScript 4.7.
				lo = tsSemver{4, 7, 0}
			}
			if !p.typeScriptWithin(entry, lo, tsSemver{7, 0, 0}) {
				return tsCJSMode{refused: true}
			}
			return tsCJSMode{cjs: true, built: true}
		}
	}
	return tsCJSMode{unproven: true}
}

// tscFormat returns the format tsc writes every one of files in with the
// configuration cfg: `module` commonjs; node16, node18, node20 or
// nodenext by each file's extension and package type; an ES module
// format; unset with a `target` of es3 or es5 (CommonJS) or a later one
// (ES2015). "" when the configuration is not read, the format depends on
// the compiler's release (no `module` and no `target`) or the files mix
// formats.
func (p *tsPass) tscFormat(cfg string, files []string) string {
	if p.in.Modules == nil || cfg == "" {
		return ""
	}
	flags := p.in.Modules.CompilerFlagsOf(cfg)
	if flags.Config == "" || len(flags.Unresolved) > 0 {
		return ""
	}
	fixed := ""
	perFile := false
	mod, set := flags.Strings["module"]
	switch {
	case set && mod == nil:
		return ""
	case !set:
		t, tset := flags.Strings["target"]
		if !tset || t == nil {
			return ""
		}
		switch strings.ToLower(*t) {
		case "es3", "es5":
			fixed = tsFmtCJS
		case "es6", "es2015", "es2016", "es2017", "es2018", "es2019", "es2020", "es2021", "es2022", "es2023", "es2024", "es2025", "esnext":
			fixed = tsFmtESM
		default:
			return ""
		}
	default:
		switch strings.ToLower(*mod) {
		case "commonjs":
			fixed = tsFmtCJS
		case "es6", "es2015", "es2020", "es2022", "esnext", "preserve":
			fixed = tsFmtESM
		case "node16", "node18", "node20", "nodenext":
			perFile = true
		default:
			return ""
		}
	}
	out := ""
	for _, f := range files {
		if !tsCodeFile(f) {
			continue
		}
		ff := fixed
		if perFile {
			ff = p.nodeFormat(f)
		}
		if out != "" && ff != out {
			return ""
		}
		out = ff
	}
	return out
}

// nodeFormat is the format of a file under node16/nodenext: .cts and .cjs
// CommonJS, .mts and .mjs ES modules, else the nearest package.json's
// type.
func (p *tsPass) nodeFormat(f string) string {
	switch path.Ext(f) {
	case ".cts", ".cjs":
		return tsFmtCJS
	case ".mts", ".mjs":
		return tsFmtESM
	}
	if dir, ok := p.packageDir(f); ok {
		if m, _ := p.manifest(path.Join(dir, "package.json")); m.typ == "module" {
			return tsFmtESM
		}
	}
	return tsFmtCJS
}

// orderUnproven reports a program whose import order the pass cannot
// prove and may matter: its entry's output format is unproven, or it
// loads mapped tsc output that is not ES modules, and a module of it runs
// code before an import of a repository module (orderDependent). Where
// only ways of starting it the rows do not read (or several runners)
// leave the order open and the ways they read agree, the program is read
// as those read it under EA-7 instead (launchEA7: g.ea7).
func (p *tsPass) orderUnproven() bool {
	g := p.prog
	if g.mode.unproven || g.launchEA7 {
		var files []string
		for f := range g.mods {
			files = append(files, f)
		}
		if p.orderDependent(files) || p.formatDependent() {
			if !g.mode.unproven {
				// Closed list 3d under EA-7: the ways the rows read agree
				// (launchReading); the others start the program without
				// changing its order or format.
				if tsTrace != nil && !g.ea7 {
					tsTrace("launch EA-7: the order or format matters")
				}
				g.ea7 = true
			} else {
				return true
			}
		}
	}
	groups := map[string][]string{}
	for f, out := range g.builtBy {
		if out != "" && g.mods[f] != nil {
			groups[out] = append(groups[out], f)
		}
	}
	for out, files := range groups {
		b := p.buildOutputs()[out]
		if b == nil || tsBundler(b.by) {
			continue
		}
		if b.by == "tsc" && p.tscFormat(b.cfg, files) == tsFmtESM {
			continue
		}
		if p.orderDependent(files) {
			return true
		}
	}
	return false
}

// orderDependent reports a module among files whose body runs code (a
// call, a store, a throw, a binding with a value, a class definition)
// before one of its import or re-export declarations of a repository
// module: ES module order evaluates that module first, a require written
// in place after the code.
func (p *tsPass) orderDependent(files []string) bool {
	for _, file := range files {
		f := p.files[file]
		if f == nil || len(f.e.Funcs) == 0 {
			continue
		}
		last, has := facts.TSSpan{}, false
		for _, rec := range f.e.Modules {
			if rec.Kind != facts.TSModImport && rec.Kind != facts.TSModExportFrom || rec.TypeOnly || rec.Func > 1 {
				continue
			}
			if kind, _ := p.resolveSpec(file, rec.Source); kind != tsModRepo {
				continue
			}
			if !has || tsSpanEndsBefore(last, rec.Span) {
				last, has = rec.Span, true
			}
		}
		if !has {
			continue
		}
		before := func(s facts.TSSpan) bool { return tsSpanEndsBefore(s, last) }
		r := &f.e.Funcs[0]
		for _, c := range r.Calls {
			if before(c.Span) {
				return true
			}
		}
		for _, s := range r.Stores {
			if before(s.Span) {
				return true
			}
		}
		for _, t := range r.Throws {
			if before(t.Span) {
				return true
			}
		}
		for _, b := range r.Bindings {
			if b.Value != nil && b.Kind != facts.TSBindImport && b.Kind != facts.TSBindFunction && before(b.Span) {
				return true
			}
		}
		for _, c := range f.e.Classes {
			if c.Func == 1 && before(c.Span) {
				return true
			}
		}
	}
	return false
}

// typeScriptWithin reports a typescript declaration for the entry (the
// nearest package.json declaring it) whose every release lies in [lo, hi).
func (p *tsPass) typeScriptWithin(entry string, lo, hi tsSemver) bool {
	for d := path.Dir(entry); ; d = path.Dir(d) {
		mf := path.Join(d, "package.json")
		if d == "." {
			mf = "package.json"
		}
		if m, ok := p.manifest(mf); ok {
			if r, ok := m.deps["typescript"]; ok {
				if v, ok := tsParseSemver(r); ok {
					return !v.less(lo) && v.less(hi)
				}
				ivs, ok := tsRangeIntervals(r)
				if !ok || len(ivs) == 0 {
					return false
				}
				for _, iv := range ivs {
					if iv.Lo.less(lo) || hi.less(iv.Hi) || iv.HiInc && iv.Hi == hi {
						return false
					}
				}
				return true
			}
		}
		if d == "." || d == "/" || d == "" {
			return false
		}
	}
}

// runtimeESM reports a module Node evaluates as an ES module in a program
// it runs as written (review TV2 A6; rows TSS-8 and TSS-18 read the
// CommonJS names `require`, `module` and `exports` only in a module Node
// runs as CommonJS): `.mjs` and `.mts` always, `.cjs` and `.cts` never;
// a file with ES module syntax (an import or export declaration) as
// before (in a CommonJS scope Node rejects it: the standing premise
// EP-1); otherwise the nearest package.json's "type" ("module": an ES
// module, "commonjs": CommonJS) and, without one, Node 24's syntax
// detection: `import.meta` or a top-level await makes it an ES module.
// In a program ts-node compiles to CommonJS, or that runs compiled
// output, the file's own syntax decides (GTS-44, GTS-46).
func (p *tsPass) runtimeESM(f *tsFile) bool {
	if p.prog == nil || p.prog.mode.cjs || p.mappedEntry[p.prog.entry] || len(p.prog.builtBy) > 0 {
		return f.e.Module
	}
	switch path.Ext(f.path) {
	case ".mjs", ".mts":
		return true
	case ".cjs", ".cts":
		return false
	}
	if f.e.Module {
		return true
	}
	if dir, ok := p.packageDir(f.path); ok {
		switch m, _ := p.manifest(path.Join(dir, "package.json")); m.typ {
		case "module":
			return true
		case "commonjs":
			return false
		}
	}
	return f.e.TopLevelAwait || p.mentionsImportMeta(f.path)
}

// mentionsImportMeta reports a file whose source holds the words
// `import.meta` (Node's syntax detection reads it as ES module syntax).
// A mention in a comment or string makes the file read as an ES module
// too: its CommonJS names are then outside the startup forms (EA-3), a
// loss, never a wrong claim.
func (p *tsPass) mentionsImportMeta(file string) bool {
	if p.in.Modules == nil {
		return false
	}
	src, ok := p.in.Modules.Source(file)
	return ok && bytes.Contains(src, []byte("import.meta"))
}

// bundleDrops returns why a bundle (tsup or esbuild output, GTS-46) may
// leave out code that its sources run, "" when it cannot (review TV2
// A9): esbuild drops a call annotated `/* @__PURE__ */` or
// `/* #__PURE__ */` whose value is unused and a call of a function
// annotated `/* @__NO_SIDE_EFFECTS__ */`, and a module of a package whose
// package.json sets "sideEffects" (false or a list) when nothing the
// bundle keeps uses it. The pass does not read either removal: a program
// whose bundled files hold such an annotation, or that loads a module of
// such a package other than through an import whose binding its file
// reads, claims nothing.
func (p *tsPass) bundleDrops(entry string) string {
	var list []string
	for f := range p.closureOf(entry) {
		list = append(list, f)
	}
	sort.Strings(list)
	for _, f := range list {
		if p.in.Modules != nil {
			if src, ok := p.in.Modules.Source(f); ok && (bytes.Contains(src, []byte("__PURE__")) || bytes.Contains(src, []byte("__NO_SIDE_EFFECTS__"))) {
				return "a bundled file with a pure annotation (" + f + ")"
			}
		}
		dir, ok := p.packageDir(f)
		if !ok {
			continue
		}
		if m, _ := p.manifest(path.Join(dir, "package.json")); !m.noSideEffects || f == entry {
			// The bundle's entry is always kept.
			continue
		}
		if !p.importReadIn(f, list) {
			return "a bundled module of a package without side effects that no read import binding uses (" + f + ")"
		}
	}
	return ""
}

// importReadIn reports a static import of target, by a file of files,
// that binds a name the importing file reads: the bundler keeps the
// module.
func (p *tsPass) importReadIn(target string, files []string) bool {
	for _, g := range files {
		f := p.files[g]
		if f == nil {
			continue
		}
		for _, rec := range f.e.Modules {
			if rec.Kind != facts.TSModImport || rec.TypeOnly || p.resolveRepo(g, rec.Source) != target {
				continue
			}
			var locals []string
			if rec.Namespace != "" {
				locals = append(locals, rec.Namespace)
			}
			for _, n := range rec.Names {
				if n.TypeOnly {
					continue
				}
				if n.Local != "" {
					locals = append(locals, n.Local)
				} else {
					locals = append(locals, n.Name)
				}
			}
			for i := range f.e.Funcs {
				for _, u := range f.e.Funcs[i].Uses {
					for _, l := range locals {
						if u.Name == l {
							return true
						}
					}
				}
			}
		}
	}
	return false
}
