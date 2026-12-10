package entry

import (
	"encoding/json"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file maps compiled output the repository does not hold back to the
// source it is built from (toolchain row GTS-46 of the TypeScript
// toolchain audit), by the package's own build: a package script that
// runs tsc with a tsconfig the resolver reads, tsup with its entries (on
// the command line or in a tsup configuration file) or esbuild with
// literal entry points. A mapping is kept only when it is exact: every
// script of the package that may write files is one of these forms, read
// completely, and exactly one source writes each output; anything else
// leaves the output unmapped (an import of it is a module the pass cannot
// read, GTS-39).

// tsBuilt is one mapped output: its source and the command that writes it.
type tsBuilt struct {
	src, by string
	// cfg is the configuration tsc compiles it with.
	cfg string
	bad bool // two commands write it from different sources
}

// tsWriterTools are commands that may write JavaScript files the rows do
// not read: a package whose scripts run one has no exact mapping.
var tsWriterTools = map[string]bool{"rollup": true, "webpack": true, "vite": true, "ncc": true, "babel": true, "swc": true, "parcel": true,
	"unbuild": true, "tsdown": true, "rspack": true, "microbundle": true, "pkgroll": true, "rolldown": true, "tsc-alias": true,
	"ttsc": true, "tspc": true, "esbuild-register": true, "cp": true, "mv": true, "ln": true, "rsync": true, "copyfiles": true, "cpy": true,
	"cpx": true, "shx": true, "bun": true, "deno": true, "gulp": true, "grunt": true, "nx": true, "turbo": true, "lerna": true, "make": true}

// buildOutputs returns the mapped outputs of every package (computed once).
func (p *tsPass) buildOutputs() map[string]*tsBuilt {
	if p.built != nil {
		return p.built
	}
	p.built = map[string]*tsBuilt{}
	for _, mf := range p.manifestFiles() {
		m, _ := p.manifest(mf)
		dir := path.Dir(mf)
		outs, ok := p.packageOutputs(dir, m)
		if !ok {
			continue
		}
		for out, b := range outs {
			p.built[out] = b
		}
	}
	return p.built
}

// packageOutputs reads the scripts of one package (its directory dir is
// the working directory of each script, as npm runs them).
func (p *tsPass) packageOutputs(dir string, m tsManifest) (map[string]*tsBuilt, bool) {
	out := map[string]*tsBuilt{}
	add := func(o, src, by, cfg string) {
		o = path.Clean(o)
		if b, ok := out[o]; ok {
			if b.src != src || b.by != by || b.cfg != cfg {
				b.bad = true
			}
			return
		}
		out[o] = &tsBuilt{src: src, by: by, cfg: cfg}
	}
	var names []string
	for k := range m.scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		script := m.scripts[name]
		cmds, ok := tsShellCommands(script)
		if !ok {
			for _, w := range strings.FieldsFunc(script, func(r rune) bool { return r == ' ' || r == '`' || r == '(' || r == ')' }) {
				if w == "tsc" || w == "tsup" || w == "esbuild" || tsWriterTools[w] {
					return nil, false
				}
			}
			continue
		}
		for _, words := range cmds {
			tool, args := tsCommandTool(words)
			switch {
			case tool == "tsc":
				outs, cfg, ok := p.tscOutputs(dir, args)
				if !ok {
					return nil, false
				}
				for o, src := range outs {
					add(o, src, "tsc", cfg)
				}
			case tool == "tsup":
				outs, ok := p.tsupOutputs(dir, m, args)
				if !ok {
					return nil, false
				}
				for o, src := range outs {
					add(o, src, "tsup", "")
				}
			case tool == "esbuild":
				outs, ok := p.esbuildOutputs(dir, args)
				if !ok {
					return nil, false
				}
				for o, src := range outs {
					add(o, src, "esbuild", "")
				}
			case tsWriterTools[tool]:
				return nil, false
			case tool == "node" || tool == "tsx" || tool == "ts-node":
				// A script of the repository may write any file.
				for _, a := range args {
					if strings.HasPrefix(a, "-") {
						continue
					}
					if _, ok := p.in.Sources[path.Clean(path.Join(dir, a))]; ok {
						return nil, false
					}
					break
				}
			}
		}
	}
	for o, b := range out {
		if b.bad {
			delete(out, o)
		}
	}
	return out, true
}

// tscOutputs reads `tsc [-p <config>] [--watch]` (tsc searches the
// working directory and its parents for tsconfig.json without -p): the
// outputs, their sources and the configuration.
func (p *tsPass) tscOutputs(dir string, args []string) (map[string]string, string, bool) {
	cfg := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-p", "--project":
			if i+1 >= len(args) {
				return nil, "", false
			}
			i++
			cfg = path.Clean(path.Join(dir, args[i]))
			if !strings.HasSuffix(cfg, ".json") {
				cfg = path.Join(cfg, "tsconfig.json")
			}
		case "--noEmit", "--emitDeclarationOnly":
			// No JavaScript output.
			return nil, "", true
		case "-w", "--watch", "--pretty", "--incremental", "--listFiles", "--listEmittedFiles", "--extendedDiagnostics", "--diagnostics", "--preserveWatchOutput":
		default:
			// Positional files, -b and option overrides change what
			// tsc writes: not read.
			return nil, "", false
		}
	}
	if cfg == "" {
		for d := dir; ; d = path.Dir(d) {
			c := path.Join(d, "tsconfig.json")
			if _, ok := p.in.Sources[c]; ok {
				cfg = c
				break
			}
			if d == "." || d == "/" {
				return nil, "", true
			}
		}
	}
	if p.in.Modules == nil {
		return nil, "", false
	}
	outs, why := p.in.Modules.CompiledOutputs(cfg)
	if why != "" && why != "noEmit" && why != "emitDeclarationOnly" {
		return nil, "", false
	}
	return outs, cfg, true
}

// tsupOutputs reads `tsup [entries...] [options]` (tsup 8.5.1
// normalizeOptions: outDir "dist", format ["cjs"], entries on the command
// line or from the configuration file loadTsupConfig finds).
func (p *tsPass) tsupOutputs(dir string, m tsManifest, args []string) (map[string]string, bool) {
	var entries []string
	cli := tsupConfig{outDir: "dist", formats: []string{"cjs"}}
	cliSet := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(a, "=")
		if !strings.HasPrefix(a, "-") {
			entries = append(entries, a)
			continue
		}
		takes := func() bool {
			if hasVal {
				return true
			}
			if i+1 >= len(args) {
				return false
			}
			i++
			val = args[i]
			return true
		}
		switch name {
		case "--watch", "-w", "--dts", "--clean", "--minify", "--sourcemap", "--splitting", "--treeshake", "--silent", "--shims", "--keep-names", "--metafile":
			if hasVal {
				return nil, false
			}
		case "--out-dir", "-d":
			if !takes() {
				return nil, false
			}
			cli.outDir, cliSet = val, true
		case "--format":
			if !takes() {
				return nil, false
			}
			cli.formats, cliSet = strings.Split(val, ","), true
		case "--target":
			if !takes() {
				return nil, false
			}
		case "--platform":
			if !takes() || val != "node" {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	pkgType := m.typ
	if len(entries) > 0 {
		if _, _, found := p.tsupConfigFile(dir); found {
			// The configuration and the command line merge: not read.
			return nil, false
		}
		cli.list = entries
		return p.tsupBuild(dir, pkgType, cli)
	}
	if cliSet {
		return nil, false
	}
	builds, ok, found := p.tsupConfigFile(dir)
	if !ok || !found {
		return nil, false
	}
	all := map[string]string{}
	for _, b := range builds {
		outs, ok := p.tsupBuild(dir, pkgType, b)
		if !ok {
			return nil, false
		}
		for o, s := range outs {
			if prev, dup := all[o]; dup && prev != s {
				return nil, false
			}
			all[o] = s
		}
	}
	return all, true
}

// tsupConfig is one tsup build the rows read: its entries (output name to
// entry path for an object, or a list), outDir and formats.
type tsupConfig struct {
	entries map[string]string // "" keys: a list entry (named by outbase)
	list    []string
	outDir  string
	formats []string
}

// tsupBuild names the outputs of one build: an object entry names its
// output (outDir/<key><ext>), a list entry is named relative to the
// lowest common ancestor directory of all list entries (esbuild's
// default outbase); the extension follows the format and the package
// type (tsup defaultOutExtension: esm .js in a "module" package, else
// .mjs; cjs .cjs in a "module" package, else .js).
func (p *tsPass) tsupBuild(dir, pkgType string, c tsupConfig) (map[string]string, bool) {
	out := map[string]string{}
	for _, f := range c.formats {
		ext := ""
		switch f {
		case "esm":
			ext = ".mjs"
			if pkgType == "module" {
				ext = ".js"
			}
		case "cjs":
			ext = ".js"
			if pkgType == "module" {
				ext = ".cjs"
			}
		case "iife":
			ext = ".global.js"
		default:
			return nil, false
		}
		names, ok := p.entryNames(dir, c.entries, c.list)
		if !ok {
			return nil, false
		}
		for name, src := range names {
			out[path.Join(dir, c.outDir, name+ext)] = src
		}
	}
	return out, true
}

// entryNames returns output names (without extension, relative to the
// output directory) for the entries, with the repository source of each
// JavaScript or TypeScript entry; entries are paths relative to dir.
func (p *tsPass) entryNames(dir string, named map[string]string, list []string) (map[string]string, bool) {
	out := map[string]string{}
	for key, e := range named {
		src := path.Clean(path.Join(dir, e))
		if strings.ContainsAny(e, "*?[{") || strings.HasPrefix(src, "../") {
			return nil, false
		}
		if tsCodeFile(src) {
			if _, ok := p.in.Sources[src]; !ok {
				return nil, false
			}
			out[key] = src
		}
	}
	if len(list) == 0 {
		return out, true
	}
	var abs []string
	for _, e := range list {
		src := path.Clean(path.Join(dir, e))
		if strings.ContainsAny(e, "*?[{") || strings.HasPrefix(src, "../") {
			return nil, false
		}
		abs = append(abs, src)
	}
	base := path.Dir(abs[0])
	for _, s := range abs[1:] {
		for base != "." && !strings.HasPrefix(s, base+"/") {
			base = path.Dir(base)
		}
	}
	for _, src := range abs {
		if !tsCodeFile(src) {
			continue
		}
		if _, ok := p.in.Sources[src]; !ok {
			return nil, false
		}
		rel := strings.TrimPrefix(src, base+"/")
		if base == "." {
			rel = src
		}
		name := strings.TrimSuffix(rel, path.Ext(rel))
		if prev, dup := out[name]; dup && prev != src {
			return nil, false
		}
		out[name] = src
	}
	return out, true
}

func tsCodeFile(f string) bool {
	switch path.Ext(f) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return !tsDeclarationFile(f)
	}
	return false
}

// esbuildOutputs reads `esbuild <entries> --bundle (--outfile=F |
// --outdir=D) [options]` (esbuild CLI: an option's value follows `=`,
// a map option's key `:`); the output extension is .js (no
// --out-extension), a --outdir output is named relative to the entries'
// lowest common ancestor directory (outbase).
func (p *tsPass) esbuildOutputs(dir string, args []string) (map[string]string, bool) {
	var entries []string
	outfile, outdir := "", ""
	bundle := false
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			entries = append(entries, a)
			continue
		}
		name, val, _ := strings.Cut(a, "=")
		switch {
		case name == "--bundle":
			bundle = true
		case name == "--outfile":
			outfile = val
		case name == "--outdir":
			outdir = val
		case name == "--platform":
			if val != "node" {
				return nil, false
			}
		case name == "--format" || name == "--target" || name == "--packages" || name == "--log-level" || name == "--legal-comments" ||
			name == "--minify" || name == "--minify-whitespace" || name == "--minify-syntax" || name == "--minify-identifiers" ||
			name == "--sourcemap" || name == "--keep-names" || name == "--metafile" || name == "--tree-shaking" || name == "--watch" ||
			strings.HasPrefix(a, "--external:"):
		default:
			// --define, --alias, --inject, --banner, --footer,
			// --out-extension, --outbase, --tsconfig, --loader and the
			// rest change what the output runs or is named: not read.
			return nil, false
		}
	}
	if !bundle || len(entries) == 0 || (outfile == "") == (outdir == "") {
		return nil, false
	}
	if outfile != "" {
		if len(entries) != 1 {
			return nil, false
		}
		src := path.Clean(path.Join(dir, entries[0]))
		if _, ok := p.in.Sources[src]; !ok || !tsCodeFile(src) || strings.ContainsAny(entries[0], "*?[{") {
			return nil, false
		}
		return map[string]string{path.Clean(path.Join(dir, outfile)): src}, true
	}
	names, ok := p.entryNames(dir, nil, entries)
	if !ok {
		return nil, false
	}
	out := map[string]string{}
	for name, src := range names {
		out[path.Join(dir, outdir, name+".js")] = src
	}
	return out, true
}

// tsupConfigFile finds and reads the configuration tsup loads from the
// package directory (tsup 8.5.1 loadTsupConfig: joycon looks in dir and
// then its parents, in each for tsup.config.{ts,cts,mts,js,cjs,mjs},
// tsup.config.json, and a package.json with a "tsup" key; the module's
// `tsup` export, else its default export). found reports a file; ok that
// its builds are read.
func (p *tsPass) tsupConfigFile(dir string) ([]tsupConfig, bool, bool) {
	for d := dir; ; d = path.Dir(d) {
		for _, name := range []string{"tsup.config.ts", "tsup.config.cts", "tsup.config.mts", "tsup.config.js", "tsup.config.cjs", "tsup.config.mjs"} {
			f := path.Join(d, name)
			if _, ok := p.in.Sources[f]; !ok {
				continue
			}
			builds, ok := p.tsupModule(f)
			return builds, ok, true
		}
		if src, ok := p.in.Sources[path.Join(d, "tsup.config.json")]; ok {
			builds, ok := tsupJSON(src)
			return builds, ok, true
		}
		if src, ok := p.in.Sources[path.Join(d, "package.json")]; ok {
			var raw map[string]json.RawMessage
			if json.Unmarshal(src, &raw) == nil {
				if v, ok := raw["tsup"]; ok {
					builds, ok := tsupJSON(v)
					return builds, ok, true
				}
			}
		}
		if d == "." || d == "/" {
			return nil, true, false
		}
	}
}

// tsupJSON reads a JSON configuration (an object or an array of them).
func tsupJSON(src []byte) ([]tsupConfig, bool) {
	var one map[string]json.RawMessage
	if json.Unmarshal(src, &one) == nil {
		c, ok := tsupJSONOne(one)
		return []tsupConfig{c}, ok
	}
	var many []map[string]json.RawMessage
	if json.Unmarshal(src, &many) != nil || len(many) == 0 {
		return nil, false
	}
	var out []tsupConfig
	for _, x := range many {
		c, ok := tsupJSONOne(x)
		if !ok {
			return nil, false
		}
		out = append(out, c)
	}
	return out, true
}

func tsupJSONOne(o map[string]json.RawMessage) (tsupConfig, bool) {
	c := tsupConfig{outDir: "dist", formats: []string{"cjs"}}
	for k, v := range o {
		switch tsupKeyClass(k) {
		case "read":
			switch k {
			case "entry", "entryPoints":
				var list []string
				var obj map[string]string
				if json.Unmarshal(v, &list) == nil {
					c.list = list
				} else if json.Unmarshal(v, &obj) == nil {
					c.entries = obj
				} else {
					return c, false
				}
			case "outDir":
				if json.Unmarshal(v, &c.outDir) != nil {
					return c, false
				}
			case "format":
				var one string
				if json.Unmarshal(v, &one) == nil {
					c.formats = []string{one}
				} else if json.Unmarshal(v, &c.formats) != nil {
					return c, false
				}
			case "platform":
				var s string
				if json.Unmarshal(v, &s) != nil || s != "node" {
					return c, false
				}
			case "bundle", "legacyOutput", "publicDir", "cjsInterop":
				var b bool
				if json.Unmarshal(v, &b) != nil || b != (k == "bundle") {
					return c, false
				}
			}
		case "inert":
		default:
			return c, false
		}
	}
	return c, len(c.list) > 0 || len(c.entries) > 0
}

// tsupKeyClass classes a tsup option: "read" (entries, outDir, format,
// and options whose only accepted value changes nothing: platform
// "node", bundle true, legacyOutput, publicDir and cjsInterop false),
// "inert" (options that do not change what the outputs run or how they
// are named: target, sourcemap, minification, tree shaking, splitting,
// declaration files, cleaning, shims, externals), "fn" for banner,
// footer and esbuildOptions (read by tsupFunction), anything else ""
// (define, env, inject, loader, plugins, outExtension, tsconfig and
// every option not listed: the mapping is not read; onSuccess is read by
// tsupOnSuccess).
func tsupKeyClass(k string) string {
	switch k {
	case "entry", "entryPoints", "outDir", "format", "platform", "bundle", "legacyOutput", "publicDir", "cjsInterop":
		return "read"
	case "target", "sourcemap", "clean", "dts", "experimentalDts", "splitting", "minify", "minifyWhitespace", "minifySyntax",
		"minifyIdentifiers", "treeshake", "skipNodeModulesBundle", "external", "noExternal", "shims", "keepNames", "silent", "name",
		"metafile", "watch", "removeNodeProtocol", "globalName":
		return "inert"
	case "banner", "footer", "esbuildOptions", "onSuccess":
		return "fn"
	}
	return ""
}

// tsupModule reads a tsup configuration module's default export: an
// object literal, or `defineConfig(<object literal>)` with defineConfig
// imported from "tsup" (tsup 8.5.1: `defineConfig = (options) =>
// options`), or an array literal of them. A `tsup` export, a function
// configuration or any other form is not read.
func (p *tsPass) tsupModule(file string) ([]tsupConfig, bool) {
	f, ok := p.files[file]
	if !ok || f.e.Gate != facts.TSGateBuild || f.e.Rejected || len(f.e.Refusals) > 0 {
		return nil, false
	}
	var value *facts.TSExpr
	define := ""
	for _, m := range f.e.Modules {
		switch m.Kind {
		case facts.TSModImport:
			if m.Source == "tsup" {
				for _, n := range m.Names {
					if n.Name == "defineConfig" && !n.TypeOnly {
						define = n.Local
						if define == "" {
							define = n.Name
						}
					}
				}
			}
		case facts.TSModExportDefault:
			value = m.Value
		case facts.TSModExport, facts.TSModExportDecl, facts.TSModExportFrom:
			for _, n := range m.Names {
				if n.Name == "tsup" {
					return nil, false
				}
			}
		case facts.TSModExportAssign:
			return nil, false
		}
	}
	value = p.tsupDeref(f, value)
	if value != nil && value.Kind == facts.TSCall && value.Object != nil && value.Object.Kind == facts.TSIdent && define != "" &&
		value.Object.Name == define && len(value.Args) == 1 {
		value = p.tsupDeref(f, &value.Args[0])
	}
	if value != nil && value.Kind == facts.TSFunc {
		// A function configuration (tsup 8.5.1 calls it with the CLI
		// options and reads what it returns): read only when its body is
		// one return of a configuration literal, so that the options can
		// reach only the keys tsupObject reads without their value.
		value = p.tsupConfigFunction(f, value.Func)
	}
	if value == nil {
		return nil, false
	}
	var items []*facts.TSExpr
	switch value.Kind {
	case facts.TSObject:
		items = []*facts.TSExpr{value}
	case facts.TSArray:
		for i := range value.Args {
			items = append(items, p.tsupDeref(f, &value.Args[i]))
		}
	default:
		return nil, false
	}
	var out []tsupConfig
	for _, it := range items {
		c, ok := p.tsupObject(f, it)
		if !ok {
			return nil, false
		}
		out = append(out, c)
	}
	return out, len(out) > 0
}

// tsupConfigFunction returns the object or array literal a function
// configuration returns: a function (not async, not a generator) with at
// most one plain parameter, no call, binding, store, throw or await of
// its own, and exactly one return of a literal.
func (p *tsPass) tsupConfigFunction(f *tsFile, rec int) *facts.TSExpr {
	if rec <= 0 || rec > len(f.e.Funcs) {
		return nil
	}
	fn := &f.e.Funcs[rec-1]
	if fn.Async || fn.Generator || len(fn.Calls) > 0 || len(fn.Bindings) > 0 || len(fn.Stores) > 0 || len(fn.Throws) > 0 ||
		len(fn.Suspends) > 0 || len(fn.Returns) != 1 || len(fn.Params) > 1 {
		return nil
	}
	if len(fn.Params) == 1 && (len(fn.Params[0].Names) != 1 || fn.Params[0].Pattern != nil) {
		return nil
	}
	v := fn.Returns[0].Value
	if v == nil || v.Kind != facts.TSObject && v.Kind != facts.TSArray {
		return nil
	}
	return v
}

// tsupOnSuccess reads an onSuccess function: it runs after the build, so
// only one whose body copies files that are no module (literal paths, a
// destination without a JavaScript, TypeScript, JSON or addon extension)
// with copyFileSync imported from "fs" or "node:fs", and does nothing
// else, leaves the outputs as the build wrote them.
func (p *tsPass) tsupOnSuccess(f *tsFile, rec int) bool {
	if rec <= 0 || rec > len(f.e.Funcs) {
		return false
	}
	fn := &f.e.Funcs[rec-1]
	if fn.Generator || len(fn.Bindings) > 0 || len(fn.Stores) > 0 || len(fn.Throws) > 0 || len(fn.Suspends) > 0 || len(fn.Params) > 0 {
		return false
	}
	for _, r := range fn.Returns {
		if r.Value != nil {
			return false
		}
	}
	for i := range f.e.Funcs {
		if f.e.Funcs[i].Parent == rec {
			return false
		}
	}
	copier := map[string]bool{}
	for _, m := range f.e.Modules {
		if m.Kind != facts.TSModImport || m.Source != "fs" && m.Source != "node:fs" {
			continue
		}
		for _, n := range m.Names {
			if n.Name == "copyFileSync" && !n.TypeOnly {
				local := n.Local
				if local == "" {
					local = n.Name
				}
				copier[local] = true
			}
		}
	}
	for _, c := range fn.Calls {
		e := c.Call
		if e.Kind != facts.TSCall || e.Object == nil || e.Object.Kind != facts.TSIdent || !copier[e.Object.Name] || len(e.Args) != 2 ||
			e.Args[0].Kind != facts.TSString || e.Args[1].Kind != facts.TSString {
			return false
		}
		switch strings.ToLower(path.Ext(e.Args[1].Value)) {
		case "", ".js", ".mjs", ".cjs", ".jsx", ".ts", ".mts", ".cts", ".tsx", ".json", ".node":
			return false
		}
	}
	return true
}

// tsupDeref follows a reference to a recorded call of the module body.
func (p *tsPass) tsupDeref(f *tsFile, e *facts.TSExpr) *facts.TSExpr {
	if e != nil && e.Kind == facts.TSRef && e.Ref > 0 && e.Ref <= len(f.e.Funcs[0].Calls) {
		return &f.e.Funcs[0].Calls[e.Ref-1].Call
	}
	return e
}

// tsupObject reads one configuration object literal.
func (p *tsPass) tsupObject(f *tsFile, e *facts.TSExpr) (tsupConfig, bool) {
	c := tsupConfig{outDir: "dist", formats: []string{"cjs"}}
	if e == nil || e.Kind != facts.TSObject || e.Obj <= 0 || e.Obj > len(f.e.Objects) {
		return c, false
	}
	for _, k := range f.e.Objects[e.Obj-1].Keys {
		if k.Computed || k.Name == "" {
			return c, false
		}
		class := tsupKeyClass(k.Name)
		switch {
		case class == "fn":
			if !p.tsupFunction(f, k) {
				return c, false
			}
			continue
		case class == "inert" && (k.Kind == facts.TSKeyProperty || k.Kind == facts.TSKeyShorthand):
			continue
		case class != "read" || k.Kind != facts.TSKeyProperty || k.Value == nil:
			return c, false
		}
		v := k.Value
		switch k.Name {
		case "entry", "entryPoints":
			switch {
			case v.Kind == facts.TSArray:
				for _, x := range v.Args {
					if x.Kind != facts.TSString {
						return c, false
					}
					c.list = append(c.list, x.Value)
				}
			case v.Kind == facts.TSObject && v.Obj > 0 && v.Obj <= len(f.e.Objects):
				c.entries = map[string]string{}
				for _, ek := range f.e.Objects[v.Obj-1].Keys {
					if ek.Kind != facts.TSKeyProperty || ek.Computed || ek.Name == "" || ek.Value == nil || ek.Value.Kind != facts.TSString {
						return c, false
					}
					c.entries[ek.Name] = ek.Value.Value
				}
			default:
				return c, false
			}
		case "outDir":
			if v.Kind != facts.TSString {
				return c, false
			}
			c.outDir = v.Value
		case "format":
			switch v.Kind {
			case facts.TSString:
				c.formats = []string{v.Value}
			case facts.TSArray:
				c.formats = nil
				for _, x := range v.Args {
					if x.Kind != facts.TSString {
						return c, false
					}
					c.formats = append(c.formats, x.Value)
				}
			default:
				return c, false
			}
		case "platform":
			if v.Kind != facts.TSString || v.Value != "node" {
				return c, false
			}
		case "bundle":
			if v.Kind != facts.TSBool || v.Value != "true" {
				return c, false
			}
		case "legacyOutput", "publicDir", "cjsInterop":
			if v.Kind != facts.TSBool || v.Value != "false" {
				return c, false
			}
		}
	}
	return c, len(c.list) > 0 || len(c.entries) > 0
}

// tsupFunction reads banner, footer and esbuildOptions: a banner or
// footer adds code to the output, so only one that adds none is read (an
// empty object literal, or a function whose every return is one or a
// conditional between two); esbuildOptions changes esbuild's options, so
// only a function whose body writes literal values to options that change
// nothing the rows read (bundle true, platform "node", target, minify,
// sourcemap, keepNames, logLevel, legalComments, charset, treeShaking) of
// its first parameter is read.
func (p *tsPass) tsupFunction(f *tsFile, k facts.TSEntryKey) bool {
	if k.Name == "onSuccess" {
		switch {
		case k.Kind == facts.TSKeyProperty && k.Value != nil && k.Value.Kind == facts.TSFunc:
			return p.tsupOnSuccess(f, k.Value.Func)
		case k.Kind == facts.TSKeyMethod:
			return p.tsupOnSuccess(f, k.Func)
		}
		return false
	}
	emptyObj := func(e *facts.TSExpr) bool {
		return e != nil && e.Kind == facts.TSObject && e.Obj > 0 && e.Obj <= len(f.e.Objects) && len(f.e.Objects[e.Obj-1].Keys) == 0
	}
	rec := k.Func
	if k.Kind == facts.TSKeyProperty && k.Value != nil {
		if k.Name != "esbuildOptions" && emptyObj(k.Value) {
			return true
		}
		if k.Name == "banner" && tsBannerInert(f, k.Value) {
			// Only a `#!` line or comments: nothing the output runs
			// (unit TS1, corpus context7).
			return true
		}
		if k.Value.Kind != facts.TSFunc {
			return false
		}
		rec = k.Value.Func
	} else if k.Kind != facts.TSKeyMethod {
		return false
	}
	if rec <= 0 || rec > len(f.e.Funcs) {
		return false
	}
	fn := &f.e.Funcs[rec-1]
	if len(fn.Calls) > 0 || len(fn.Bindings) > 0 || len(fn.Throws) > 0 || len(fn.Suspends) > 0 || fn.Async || fn.Generator {
		return false
	}
	for i := range f.e.Funcs {
		if f.e.Funcs[i].Parent == rec {
			return false
		}
	}
	if k.Name != "esbuildOptions" {
		if len(fn.Stores) > 0 || len(fn.Returns) == 0 {
			return false
		}
		for _, r := range fn.Returns {
			v := r.Value
			if v != nil && v.Kind == facts.TSCond && len(v.Args) == 3 && emptyObj(&v.Args[1]) && emptyObj(&v.Args[2]) {
				continue
			}
			if !emptyObj(v) {
				return false
			}
		}
		return true
	}
	if len(fn.Params) == 0 || len(fn.Params[0].Names) != 1 || fn.Params[0].Pattern != nil {
		return false
	}
	param := fn.Params[0].Names[0]
	for _, r := range fn.Returns {
		if r.Value != nil {
			return false
		}
	}
	for _, s := range fn.Stores {
		t := s.Target
		if s.Op != "=" || t.Kind != facts.TSMember || t.Object == nil || t.Object.Kind != facts.TSIdent || t.Object.Name != param || s.Value == nil {
			return false
		}
		v := s.Value
		switch t.Name {
		case "bundle":
			if v.Kind != facts.TSBool || v.Value != "true" {
				return false
			}
		case "platform":
			if v.Kind != facts.TSString || v.Value != "node" {
				return false
			}
		case "target", "minify", "sourcemap", "keepNames", "logLevel", "legalComments", "charset", "treeShaking":
			if v.Kind != facts.TSString && v.Kind != facts.TSBool && v.Kind != facts.TSNumber {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// builtSource maps a path the repository does not hold to the source the
// package's build writes it from (GTS-46), or "".
func (p *tsPass) builtSource(target string) string {
	if b := p.buildOutputs()[target]; b != nil {
		if _, ok := p.files[b.src]; ok {
			return b.src
		}
	}
	return ""
}

// tsBannerInert reports a tsup banner object whose only key is `js` with
// a string literal of a `#!` line and comment lines.
func tsBannerInert(f *tsFile, e *facts.TSExpr) bool {
	if e == nil || e.Kind != facts.TSObject || e.Obj <= 0 || e.Obj > len(f.e.Objects) {
		return false
	}
	keys := f.e.Objects[e.Obj-1].Keys
	if len(keys) != 1 || keys[0].Name != "js" || keys[0].Value == nil || keys[0].Value.Kind != facts.TSString {
		return false
	}
	for i, line := range strings.Split(keys[0].Value.Value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || i == 0 && strings.HasPrefix(line, "#!") || strings.HasPrefix(line, "//") {
			continue
		}
		return false
	}
	return true
}
