package typescript

import (
	"path"
	"sort"
	"strconv"
	"strings"
)

// Outputs that a build writes and a checkout does not hold, named by what
// is written in the repository (rows WS-5 and WS-6 of
// docs/lang/typescript-structure.md): the entries of a workspace package
// whose package.json names their source under `source`, and the JavaScript
// file that the compiler writes beside a TypeScript file. As for the
// bundlers of rows WS-1 and WS-2, nothing proves that this build is the one
// that runs, so every edge read through them is inferred.

// NotFound reports a relative specifier that names nothing in the inventory.
func (m ModuleResolution) NotFound() bool {
	return m.File == "" && m.Refusal == "" && !m.External && m.Row == "RQ-2"
}

// hasSourceEntries reads the outputs of row WS-5 once and reports whether
// they or row WS-6 may answer a lookup.
func (r *ModuleResolver) hasSourceEntries() bool {
	if r.sourceEntries == nil {
		r.sourceEntries = map[string]*BuildUse{}
		done := map[string]bool{}
		for _, key := range r.linkKeys {
			if dir := r.links[key]; !done[dir] {
				done[dir] = true
				r.readSourceEntries(dir)
			}
		}
		mixed := r.requiresTypeScript()
		r.mixedModules = &mixed
	}
	return len(r.sourceEntries) > 0 || *r.mixedModules
}

// requiresTypeScript reports a repository with TypeScript files and a
// JavaScript file that requires a module by path.
func (r *ModuleResolver) requiresTypeScript() bool {
	typed, requires := false, false
	for file, f := range r.files {
		typed = typed || hasAnySuffix(file, []string{".ts", ".tsx", ".mts", ".cts"}) && !declarationFile(file)
		if f.TypeScript != nil && !requires {
			for _, imp := range f.TypeScript.Requires {
				requires = requires || relativeRequest(imp.Module)
			}
		}
		if typed && requires {
			return true
		}
	}
	return false
}

// readSourceEntries adds what the package in dir says about its entries: the
// condition `source` beside other conditions of one entry of `exports`, or
// the field `source` beside `main`, `module` and the type fields.
func (r *ModuleResolver) readSourceEntries(dir string) {
	manifest := path.Join(dir, "package.json")
	pkg, ok := r.packageJSON(manifest)
	if !ok {
		return
	}
	name, _ := pkg.str("name")
	add := func(source string, outputs []string) {
		if !strings.HasPrefix(source, "./") {
			return
		}
		line := r.lineOf(manifest, `"`+source+`"`, `"`+strings.TrimPrefix(source, "./")+`"`)
		for _, o := range outputs {
			for output, file := range r.expandEntry(dir, o, source) {
				if r.isFile(output) || output == file {
					continue
				}
				use := &BuildUse{Package: name, Output: output, Source: file, Config: manifest + ":" + strconv.Itoa(line)}
				if old, twice := r.sourceEntries[output]; twice && (old == nil || old.Source != file) {
					use = nil // two entries name one output
				} else {
					workspaceBuildTag("WS-5")
				}
				r.sourceEntries[output] = use
			}
		}
	}
	if exports, ok := pkg.get("exports"); ok && exports.Kind == "object" {
		entries := []jsonValue{exports}
		if len(exports.Keys) > 0 && strings.HasPrefix(exports.Keys[0], ".") {
			entries = exports.Values
		}
		for _, e := range entries {
			if source, ok := e.str("source"); ok {
				add(source, targetsOf(e, "source"))
			}
		}
	}
	if source, ok := pkg.str("source"); ok {
		var outputs []string
		for _, field := range []string{"main", "module", "types", "typings"} {
			if o, ok := pkg.str(field); ok {
				outputs = append(outputs, "./"+path.Clean(o))
			}
		}
		add("./"+path.Clean(source), outputs)
	}
}

// targetsOf are the text targets of a conditions object, at any depth,
// without those of the condition except.
func targetsOf(v jsonValue, except string) []string {
	var out []string
	for i, key := range v.Keys {
		if key == except {
			continue
		}
		switch t := v.Values[i]; t.Kind {
		case "string":
			out = append(out, t.Str)
		case "object":
			out = append(out, targetsOf(t, except)...)
		}
	}
	return out
}

// expandEntry pairs the output of one target with its source, both below
// dir. With one `*` in each, every scanned file the source names gives a
// pair.
func (r *ModuleResolver) expandEntry(dir, output, source string) map[string]string {
	if !strings.HasPrefix(output, "./") {
		return nil
	}
	readable := func(file string) bool {
		return r.isFile(file) && !declarationFile(file) && hasAnySuffix(file, []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"})
	}
	if !strings.Contains(output, "*") && !strings.Contains(source, "*") {
		if file := path.Join(dir, source); readable(file) {
			return map[string]string{path.Join(dir, output): file}
		}
		return nil
	}
	if strings.Count(output, "*") != 1 || strings.Count(source, "*") != 1 {
		return nil
	}
	head, tail, _ := strings.Cut(path.Join(dir, source), "*")
	out := map[string]string{}
	at := sort.SearchStrings(r.inventory, head)
	for _, file := range r.inventory[at:] {
		if !strings.HasPrefix(file, head) {
			break
		}
		if name, ok := strings.CutSuffix(file[len(head):], tail); ok && name != "" && readable(file) {
			out[strings.Replace(path.Join(dir, output), "*", name, 1)] = file
		}
	}
	return out
}

// lineOf is the first line of a scanned file that holds the first of the
// texts that it holds at all, 1 when it holds none.
func (r *ModuleResolver) lineOf(file string, texts ...string) int {
	source := string(r.sources[file])
	for _, text := range texts {
		if at := strings.Index(source, text); at >= 0 {
			return 1 + strings.Count(source[:at], "\n")
		}
	}
	return 1
}

// compiledInPlace is the use of the JavaScript file p that the TypeScript
// compiler writes beside its source (row WS-6): the source's configuration is
// read, emits JavaScript and names no other folder or file for it.
func (r *ModuleResolver) compiledInPlace(p string) *BuildUse {
	var sources []string
	switch path.Ext(p) {
	case ".js":
		stem := strings.TrimSuffix(p, ".js")
		sources = []string{stem + ".ts", stem + ".tsx"}
	case ".cjs":
		sources = []string{strings.TrimSuffix(p, ".cjs") + ".cts"}
	default:
		return nil
	}
	found := ""
	for _, s := range sources {
		if r.isFile(s) && !declarationFile(s) {
			if found != "" {
				return nil // both write p
			}
			found = s
		}
	}
	if found == "" {
		return nil
	}
	o, config := r.governing(found)
	if o == nil || config == "" || strings.HasSuffix(found, ".tsx") && o.jsx == jsxKinds["preserve"] || o.noEmit || o.emitDeclarationOnly || o.outDir != "" || o.outFile != "" {
		workspaceBuildTag("WS-U")
		return nil
	}
	name := path.Dir(config)
	if _, pkg, ok, refusal := r.nearestPackageJSON(path.Dir(found)); ok && refusal == "" {
		if n, _ := pkg.str("name"); n != "" {
			name = n
		}
	}
	workspaceBuildTag("WS-6")
	return &BuildUse{Package: name, Output: p, Source: found, Config: config, InPlace: true}
}
