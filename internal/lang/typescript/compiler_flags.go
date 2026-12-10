package typescript

import (
	"encoding/json"
	"path"
	"strings"
)

// This file reads the compiler options a model linker needs besides module
// resolution (T018g6, row TO-V3): TypeORM's column types come from
// the decorator metadata tsc emits, which exists only with
// experimentalDecorators and emitDecoratorMetadata, and whose value for a
// `T | null` annotation depends on strictNullChecks. The
// options are read from the same tsconfig chain the resolver uses for paths.

// compilerFlagNames are the boolean compilerOptions CompilerFlags reports.
// esModuleInterop decides the default import of a CommonJS module in
// CommonJS output (the TypeScript entry pass, toolchain row GTS-22).
var compilerFlagNames = []string{"experimentalDecorators", "emitDecoratorMetadata", "strict", "strictNullChecks", "esModuleInterop"}

// compilerStringNames are the string compilerOptions CompilerFlags reports
// (Strings): the emitted module format and the target that decides it
// when `module` is unset (toolchain rows GTS-22, GTS-51).
var compilerStringNames = []string{"module", "target"}

// CompilerFlags are the boolean compiler options of compilerFlagNames as
// the tsconfig chain nearest to a file states them.
type CompilerFlags struct {
	// Config is the nearest tsconfig.json or jsconfig.json; "" when there
	// is none.
	Config string
	// Values holds each option the chain sets: true or false, or nil when
	// the nearest config that sets it does not use a boolean literal. An
	// option no config of the chain sets is absent.
	Values map[string]*bool
	// Strings holds each option of compilerStringNames the chain sets: its
	// value, or nil when the nearest config that sets it does not use a
	// string literal. An option no config of the chain sets is absent.
	Strings map[string]*string
	// Sections lists the configs of the chain with a top-level "ts-node"
	// object (ts-node's own options, which may override the compiler
	// options: the TypeScript entry pass reads such a chain as unknown).
	Sections []string
	// Unresolved lists the configs of the chain that are not read: an
	// `extends` entry that is not a relative path to a config of the
	// repository (a package such as "@tsconfig/node20"), or a config that
	// does not parse. An option absent from Values may be set there.
	Unresolved []string
	// ExtendsArray marks a chain with an `extends` array (ts-node 10.9.2
	// reads only a string); Paths a chain setting `paths` or `baseUrl`
	// (tsc resolves through them, Node and ts-node do not): a program
	// ts-node compiles with such a chain is not read (startup shapes,
	// closed list 3f).
	ExtendsArray, Paths bool
}

// configFlags reads compilerFlagNames from a config's JSON (comments
// already removed); values other than true or false are kept as nil.
func configFlags(data []byte) map[string]*bool {
	flags, _, _ := configOptions(data)
	return flags
}

// configOptions reads compilerFlagNames and compilerStringNames from a
// config's JSON (comments already removed), and whether it has a
// top-level "ts-node" key.
func configOptions(data []byte) (map[string]*bool, map[string]*string, bool) {
	var raw struct {
		Options map[string]json.RawMessage `json:"compilerOptions"`
		TSNode  json.RawMessage            `json:"ts-node"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return nil, nil, false
	}
	strs := map[string]*string{}
	for _, name := range compilerStringNames {
		v, ok := raw.Options[name]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(v, &s) == nil {
			strs[name] = &s
		} else {
			strs[name] = nil
		}
	}
	out := map[string]*bool{}
	for _, name := range compilerFlagNames {
		v, ok := raw.Options[name]
		if !ok {
			continue
		}
		var b bool
		if json.Unmarshal(v, &b) == nil {
			out[name] = &b
		} else {
			out[name] = nil
		}
	}
	return out, strs, raw.TSNode != nil
}

// CompilerFlags returns the options of compilerFlagNames for file: the
// nearest tsconfig.json (else jsconfig.json) above it, then its relative
// `extends` chain, a child's setting overriding its parents' (later
// entries of an `extends` array override earlier ones, as tsc merges
// them).
func (r *ModuleResolver) CompilerFlags(file string) CompilerFlags {
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		for dir := path.Dir(file); ; dir = path.Dir(dir) {
			p := path.Join(dir, name)
			if _, ok := r.configs[p]; ok || r.badConfigs[p] {
				return r.CompilerFlagsOf(p)
			}
			if dir == "." || dir == "/" {
				break
			}
		}
	}
	return CompilerFlags{Values: map[string]*bool{}, Strings: map[string]*string{}}
}

// CompilerFlagsOf returns the options of the config file p and its
// relative `extends` chain (ts-node's `--project`); a config the resolver
// does not hold is Unresolved.
func (r *ModuleResolver) CompilerFlagsOf(p string) CompilerFlags {
	out := CompilerFlags{Config: p, Values: map[string]*bool{}, Strings: map[string]*string{}}
	extra := map[string]moduleConfig{}
	if _, ok := r.configs[p]; !ok && !r.badConfigs[p] && r.sources != nil {
		// A configuration of another name (ts-node --project, a file no
		// extends chain reaches from a tsconfig.json): read as the ones
		// the resolver loads, its relative extends chain included (unit
		// TF3), without changing the resolver.
		r.readExtra(p, extra)
	}
	if _, ok := r.configOr(p, extra); !ok {
		out.Unresolved = []string{p}
		return out
	}
	r.flagsAt(p, &out, map[string]bool{}, extra)
	return out
}

// configOr returns a loaded configuration, or one of extra.
func (r *ModuleResolver) configOr(p string, extra map[string]moduleConfig) (moduleConfig, bool) {
	if c, ok := r.configs[p]; ok {
		return c, true
	}
	c, ok := extra[p]
	return c, ok
}

// readExtra parses a configuration the resolver did not load, and the
// configurations its relative extends entries name, into extra.
func (r *ModuleResolver) readExtra(file string, extra map[string]moduleConfig) {
	if _, ok := r.configs[file]; ok {
		return
	}
	if _, ok := extra[file]; ok {
		return
	}
	src, ok := r.sources[file]
	if !ok {
		return
	}
	c, err := parseConfig(file, src)
	if err != nil {
		return
	}
	extra[file] = c
	for _, parent := range c.parents {
		if !strings.HasPrefix(parent, ".") {
			continue
		}
		base := path.Clean(path.Join(path.Dir(file), parent))
		for _, candidate := range []string{base, base + ".json", path.Join(base, "tsconfig.json")} {
			if _, ok := r.sources[candidate]; ok {
				r.readExtra(candidate, extra)
				break
			}
		}
	}
}

// flagsAt merges the flags of file's chain into out: parents first, then
// file's own settings.
func (r *ModuleResolver) flagsAt(file string, out *CompilerFlags, seen map[string]bool, extra map[string]moduleConfig) {
	if seen[file] {
		return
	}
	seen[file] = true
	defer delete(seen, file)
	c, _ := r.configOr(file, extra)
	if len(c.parents) > 1 || c.extendsArray {
		out.ExtendsArray = true
	}
	if c.hasBase || c.hasPaths {
		out.Paths = true
	}
	for _, parent := range c.parents {
		if !strings.HasPrefix(parent, ".") {
			// A later parent overrides what earlier ones set, so nothing
			// set so far is proven.
			out.Unresolved = append(out.Unresolved, parent)
			clear(out.Values)
			clear(out.Strings)
			continue
		}
		base := path.Clean(path.Join(path.Dir(file), parent))
		found := false
		for _, p := range []string{base, base + ".json", path.Join(base, "tsconfig.json")} {
			if _, ok := r.configOr(p, extra); ok {
				r.flagsAt(p, out, seen, extra)
				found = true
				break
			}
		}
		if !found {
			out.Unresolved = append(out.Unresolved, base)
			clear(out.Values)
			clear(out.Strings)
		}
	}
	for name, v := range c.flags {
		out.Values[name] = v
	}
	for name, v := range c.strs {
		out.Strings[name] = v
	}
	if c.tsNode {
		out.Sections = append(out.Sections, file)
	}
}

// GoverningConfig returns the configuration whose options apply to file
// (row TS-C1; "" when none does, or when its options are not
// established).
func (r *ModuleResolver) GoverningConfig(file string) string {
	o, cfg := r.governing(file)
	if o == nil {
		return ""
	}
	return cfg
}

// SameResolution reports whether the configuration cfg resolves the
// import specifier module of file as the options the resolver reads for
// file do (the configuration governing it, row TS-C1, or the inferred
// project's, TS-C2): both read, the same outcome (file, refusal or
// none). A runner that compiles every file of a program with one
// configuration (ts-node's --project, tsx's --tsconfig) loads what the
// resolver reads only then (the TypeScript entry pass, unit TF3). why
// names the difference.
func (r *ModuleResolver) SameResolution(cfg, file, module string) (same bool, why string) {
	if !r.isFile(cfg) {
		return false, cfg + " is not in the inventory"
	}
	c := r.tsConfigAt(cfg)
	if c.unread != "" {
		return false, cfg + ": " + c.unread
	}
	o, gov := r.governing(file)
	if o == nil {
		return false, "the options of " + file + " are not established"
	}
	if gov == cfg || module == "" || strings.HasPrefix(module, "/") {
		return true, ""
	}
	if a, b := r.resolveWith(file, module, c.options), r.resolveWith(file, module, o); a != b {
		return false, module + " resolves to " + a.file + a.refusal + " with " + cfg + ", to " + b.file + b.refusal + " with " + gov
	}
	return true, ""
}
