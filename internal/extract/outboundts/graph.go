package outboundts

import (
	"encoding/json"
	pathpkg "path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// serverGraph is the server side proven through the import graph (row
// OB-TS5, form import_graph): the TypeScript and JavaScript files a
// Node.js process loads because a server root imports them, and that no
// browser root loads.
//
// Server roots are the files that register a server route (a route node
// in the file) and the Node.js entries the repository declares (the files
// a package.json `bin` names). Browser roots are the files that run in a
// browser bundle or may: a module whose prologue holds 'use client', a
// JSX or TSX file, and a file that imports a browser UI library (react,
// react-dom, preact, vue, svelte, solid-js, @angular/*, jquery). A file is
// server-side when a value import chain (imports and re-exports the
// TypeScript resolver resolves to a repository file; `import type` and
// type-only specifiers are erased by the compiler and not followed) leads
// to it from a server root, and no such chain leads to it from a browser
// root. require() and import() calls with a literal specifier load their
// module as an import does and are followed. The rule under-reaches
// (computed specifiers and unresolved modules are not followed), never the
// other way: a file both sides may load keeps today's client rules.
type serverGraph struct {
	server map[string]bool
}

// browserPackages are the import specifiers (and their subpaths) whose
// importers are browser roots.
var browserPackages = []string{"react", "react-dom", "preact", "vue", "svelte", "solid-js", "jquery"}

func browserImport(module string) bool {
	if strings.HasPrefix(module, "@angular/") {
		return true
	}
	for _, p := range browserPackages {
		if module == p || strings.HasPrefix(module, p+"/") {
			return true
		}
	}
	return false
}

func scriptFile(file string) bool {
	switch pathpkg.Ext(file) {
	case ".ts", ".mts", ".cts", ".js", ".mjs", ".cjs", ".tsx", ".jsx":
		return !strings.HasSuffix(file, ".d.ts") && !strings.HasSuffix(file, ".d.mts") && !strings.HasSuffix(file, ".d.cts")
	}
	return false
}

// newServerGraph computes the server-side files from the TypeScript facts,
// the resolver, the route files and the package.json manifests among the
// sources.
func newServerGraph(files map[string]facts.Facts, modules *typescript.ModuleResolver, routeFiles map[string]bool, sources map[string][]byte) serverGraph {
	g := serverGraph{server: map[string]bool{}}
	if modules == nil {
		return g
	}
	names := make([]string, 0, len(files))
	for f := range files {
		if scriptFile(f) {
			names = append(names, f)
		}
	}
	sort.Strings(names)
	next := map[string][]string{}
	var browserRoots, serverRoots []string
	for _, f := range names {
		ff := files[f]
		browser := pathpkg.Ext(f) == ".tsx" || pathpkg.Ext(f) == ".jsx"
		if ff.Actions != nil {
			for _, d := range ff.Actions.Directives {
				browser = browser || d == "use client"
			}
		}
		follow := func(module string) {
			if browserImport(module) {
				browser = true
			}
			if r := modules.Resolve(f, module); r.File != "" && scriptFile(r.File) {
				next[f] = append(next[f], r.File)
			}
		}
		for _, imp := range ff.Imports {
			if !imp.TypeOnly {
				follow(imp.Module)
			}
		}
		for _, e := range ff.ExportClauses {
			if e.Module != "" && !e.TypeOnly {
				follow(e.Module)
			}
		}
		if ff.Actions != nil {
			// require() and import() calls with a literal specifier.
			for _, spec := range ff.Actions.Loads {
				follow(spec)
			}
		}
		if browser {
			browserRoots = append(browserRoots, f)
		}
		if routeFiles[f] {
			serverRoots = append(serverRoots, f)
		}
	}
	serverRoots = append(serverRoots, binEntries(files, sources)...)
	browserReach := reach(browserRoots, next)
	for f := range reach(serverRoots, next) {
		if !browserReach[f] {
			g.server[f] = true
		}
	}
	return g
}

// reach is the closure of roots over next.
func reach(roots []string, next map[string][]string) map[string]bool {
	seen := map[string]bool{}
	stack := append([]string(nil), roots...)
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[f] {
			continue
		}
		seen[f] = true
		stack = append(stack, next[f]...)
	}
	return seen
}

// binEntries are the repository script files a package.json `bin` names
// (a string or an object of names), relative to the manifest's folder:
// Node.js runs them as programs.
func binEntries(files map[string]facts.Facts, sources map[string][]byte) []string {
	var manifests []string
	for p := range sources {
		if pathpkg.Base(p) == "package.json" && !strings.Contains("/"+p, "/node_modules/") {
			manifests = append(manifests, p)
		}
	}
	sort.Strings(manifests)
	var out []string
	for _, m := range manifests {
		var raw struct {
			Bin json.RawMessage `json:"bin"`
		}
		if json.Unmarshal(sources[m], &raw) != nil || len(raw.Bin) == 0 {
			continue
		}
		var targets []string
		var one string
		var many map[string]string
		if json.Unmarshal(raw.Bin, &one) == nil {
			targets = append(targets, one)
		} else if json.Unmarshal(raw.Bin, &many) == nil {
			for _, t := range many {
				targets = append(targets, t)
			}
		}
		sort.Strings(targets)
		for _, t := range targets {
			p := pathpkg.Clean(pathpkg.Join(pathpkg.Dir(m), t))
			if _, ok := files[p]; ok && scriptFile(p) && !strings.HasPrefix(p, "../") {
				out = append(out, p)
			}
		}
	}
	return out
}
