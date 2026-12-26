package clients

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
)

// Row LF-4 of the link precision rules (docs/extract/clients.md): a route
// path without a literal segment (`/`, `/{id}`, a catch-all) accepts any
// request, so it says nothing about which server a call is meant for. In a
// repository with several programs such a path takes a call only when
// something else says the calling code talks to that program.

// programManifests are the files that mark a package's directory.
var programManifests = map[string]bool{
	"package.json": true, "go.mod": true, "pyproject.toml": true, "setup.py": true, "setup.cfg": true,
	"requirements.txt": true, "Pipfile": true, "Cargo.toml": true, "deno.json": true, "deno.jsonc": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
}

// programManifest reports a file that marks a package's directory.
func programManifest(file string) bool {
	return programManifests[path.Base(file)] || strings.HasSuffix(file, ".csproj")
}

// programKinds are the languages of route files: programs of two kinds in
// one manifest directory are two programs (T126 review 4, Z1).
var programKinds = map[string]string{
	".js": "node", ".mjs": "node", ".cjs": "node", ".jsx": "node", ".ts": "node", ".mts": "node", ".cts": "node", ".tsx": "node",
	".vue": "node", ".svelte": "node", ".astro": "node", ".java": "jvm", ".kt": "jvm", ".kts": "jvm", ".scala": "jvm", ".groovy": "jvm",
}

// deadGo starts the key of a Go package no main package's build holds: it
// is no program (T126 review 4, Z3).
const deadGo = "go?"

// programKey names a program: its kind and its directory.
func programKey(kind, dir string) string { return kind + " " + dir }

// openRoute is a route with a path that has no literal segment, and the
// programs that serve it.
type openRoute struct{ programs []string }

// programs decides which program a route belongs to.
type programs struct {
	manifests map[string]bool
	// golang are the main package directories whose build holds each Go
	// file (golang.Programs).
	golang map[string][]string
	open   map[string]openRoute
	// of are the programs of every route (programKey), all those of the
	// repository's production routes.
	of  map[string][]string
	all map[string]bool
	// behind are the routes behind a named value only (row UP-24), pages the
	// programs whose build holds a Go file at or below a directory.
	behind map[string]bool
	pages  map[string]map[string]bool
	// modules are the directories with a go.mod.
	modules map[string]bool
}

func newPrograms(served []contract.Node, sources map[string][]byte, golang map[string][]string) *programs {
	p := &programs{manifests: map[string]bool{}, golang: golang, open: map[string]openRoute{}, of: map[string][]string{}, all: map[string]bool{}, behind: map[string]bool{}, modules: map[string]bool{}}
	for file := range sources {
		if programManifest(file) {
			p.manifests[path.Dir(file)] = true
			if path.Base(file) == "go.mod" {
				p.modules[path.Dir(file)] = true
			}
		}
	}
	for _, n := range served {
		if n.Kind != "route" {
			continue
		}
		var list []string
		for _, dir := range p.golang[n.File] {
			list = append(list, programKey("go", dir))
		}
		if ext := path.Ext(n.File); len(list) == 0 {
			kind := ext
			if ext == ".go" {
				kind = deadGo
			} else if k := programKinds[ext]; k != "" {
				kind = k
			}
			list = []string{programKey(kind, p.packageDir(n.File))}
		}
		p.of[n.Identity] = list
		if n.Attributes["scope"] != "test" {
			for _, d := range list {
				p.all[d] = true
			}
		}
	}
	for _, r := range newMatcher(served) {
		if nextFramework(r.framework) || r.host != "" {
			// Their own rows (NX-L1, the host pattern) name the callers.
			continue
		}
		for _, e := range r.paths {
			if e.Template != "" && literalFree(e.Template) {
				p.open[r.identity] = openRoute{p.of[r.identity]}
			}
		}
		for _, e := range r.prefixPaths {
			if _, open := p.open[r.identity]; !open && e.behindSetting() {
				p.open[r.identity] = openRoute{p.of[r.identity]}
				p.behind[r.identity] = true
			}
		}
	}
	return p
}

// packageDir is the nearest directory at or above file's with a manifest,
// the repository root without one.
func (p *programs) packageDir(file string) string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if p.manifests[dir] || dir == "." || dir == "/" {
			return dir
		}
	}
}

func literalFree(template string) bool {
	for _, s := range segments(template) {
		if !param(s) {
			return false
		}
	}
	return true
}

// placed reports what the layout alone proves for a call in file: every
// program with a production route serves the route, or a program with it
// holds the calling file.
func (p *programs) placed(file, route string) bool {
	serving := map[string]bool{}
	for _, d := range p.open[route].programs {
		if p.holds(d, file) {
			return true
		}
		serving[d] = true
	}
	if p.behind[route] && p.buildsPage(file, serving) {
		return true
	}
	for d := range p.all {
		if !serving[d] {
			return false
		}
	}
	return true
}

// buildsPage reports that the build of one of the programs holds a Go file of
// the calling file's own package directory: the package that embeds the built
// pages and is linked into the server (row UP-24). A page without a package of
// its own in a Go module says nothing: the module may hold several servers.
func (p *programs) buildsPage(file string, serving map[string]bool) bool {
	dir := p.packageDir(file)
	if p.modules[dir] {
		return false
	}
	if p.pages == nil {
		p.pages = map[string]map[string]bool{}
		for f, mains := range p.golang {
			for dir := path.Dir(f); dir != "." && dir != "/"; dir = path.Dir(dir) {
				if p.pages[dir] == nil {
					p.pages[dir] = map[string]bool{}
				}
				for _, m := range mains {
					p.pages[dir][programKey("go", m)] = true
				}
			}
		}
	}
	for program := range p.pages[dir] {
		if serving[program] {
			return true
		}
	}
	return false
}

// holds reports that the directory of a program holds file as its own: no other
// manifest directory lies between them (T126 review 3, W9). A package in a
// directory below a program's, a workspace member below a root package
// say, is another program's.
func (p *programs) holds(program, file string) bool {
	kind, d, _ := strings.Cut(program, " ")
	if kind == deadGo {
		return false
	}
	if d != "." && !strings.HasPrefix(file, d+"/") {
		return false
	}
	near := p.packageDir(file)
	return near == d || near == "." || strings.HasPrefix(d, near+"/")
}

// unplaced reports a linking outcome that rests on, or lists, an open
// route of a program the layout does not place the call in.
func (p *programs) unplaced(file string, attrs map[string]any) bool {
	paths, _ := attrs["paths"].([]map[string]any)
	for _, e := range paths {
		ids, _ := e["candidates"].([]string)
		if p.takes(file, ids) {
			return true
		}
	}
	return false
}

// takes reports an open route among ids whose program the layout does not
// place file in.
func (p *programs) takes(file string, ids []string) bool {
	for _, id := range ids {
		if _, open := p.open[id]; open && !p.placed(file, id) {
			return true
		}
	}
	return false
}

// talkers are the programs each calling package links to by a path that
// names one: package directory to programs. Links of test files are kept
// apart, a mock server they call says nothing of the production code.
type talkers struct{ production, test map[string]map[string]bool }

// talks are, per calling package, the programs its other calls link to
// through a route with a literal segment on every path (or on every form
// below its unknown prefix) that belongs to one program only.
func (p *programs) talks(calls []contract.Node, edges []contract.Edge) talkers {
	// A link that only assumes the call's origin to be this repository's
	// server is no evidence of a server.
	assumed, test := map[string]bool{}, map[string]bool{}
	for _, n := range calls {
		if n.Attributes["origin_assumptions"] != nil {
			assumed[n.Identity] = true
		}
		if n.Attributes["scope"] == "test" {
			test[n.Identity] = true
		}
	}
	out := talkers{map[string]map[string]bool{}, map[string]map[string]bool{}}
	for _, e := range edges {
		if e.Kind != "calls_route" || len(e.Evidence) == 0 || assumed[e.Source] {
			continue
		}
		if _, open := p.open[e.Target]; open || len(p.of[e.Target]) != 1 || strings.HasPrefix(p.of[e.Target][0], deadGo) {
			continue
		}
		if e.Confidence <= routes.PendingPathConfidence {
			// An unchecked assumption is no evidence either (T126 review 4,
			// Z2).
			continue
		}
		in := out.production
		if test[e.Source] {
			in = out.test
		}
		dir := p.packageDir(e.Evidence[0].File)
		if in[dir] == nil {
			in[dir] = map[string]bool{}
		}
		in[dir][p.of[e.Target][0]] = true
	}
	return out
}

// admitted is the matcher for a call in file (test: a call of a test
// file): without the literal-free paths of every program nothing says the
// call's package talks to.
func (p *programs) admitted(m matcher, file string, test bool, talks talkers) matcher {
	dir := p.packageDir(file)
	return p.keep(m, file, func(program string) bool {
		return talks.production[dir][program] || test && talks.test[dir][program]
	})
}

// keep is m without the literal-free paths of every program file is not
// placed in and named does not report.
func (p *programs) keep(m matcher, file string, named func(program string) bool) matcher {
	out := make(matcher, 0, len(m))
	for _, r := range m {
		if o, open := p.open[r.identity]; open && !p.placed(file, r.identity) {
			ok := false
			for _, d := range o.programs {
				ok = ok || named(d)
			}
			if !ok {
				var kept []routePath
				for _, e := range r.paths {
					if !literalFree(e.Template) {
						kept = append(kept, e)
					}
				}
				r.paths = kept
				r.prefixPaths = slices.DeleteFunc(slices.Clone(r.prefixPaths), prefixPath.behindSetting)
			}
		}
		out = append(out, r)
	}
	return out
}

// OpenRoutes applies row LF-4 to the operations of an API document (the
// openapi package): the document is the caller, and its other operations
// are what says which program it is about.
type OpenRoutes struct{ programs *programs }

// NewOpenRoutes reads the programs of a repository's routes; golang are the
// main packages that hold each Go file (golang.Programs).
func NewOpenRoutes(routes []contract.Node, sources map[string][]byte, golang map[string][]string) *OpenRoutes {
	return &OpenRoutes{newPrograms(routes, sources, golang)}
}

// Unplaced reports an open route among the candidates that file's place in
// the repository does not prove.
func (o *OpenRoutes) Unplaced(file string, candidates []string) bool {
	return o.programs.takes(file, candidates)
}

// Names is the one program a link to route names: none for an open route or
// one that several programs serve.
func (o *OpenRoutes) Names(route string) (string, bool) {
	if _, open := o.programs.open[route]; open || len(o.programs.of[route]) != 1 {
		return "", false
	}
	return o.programs.of[route][0], true
}

// Admitted is m without the open routes of every program that neither
// file's place nor documented names.
func (o *OpenRoutes) Admitted(m RouteMatcher, file string, documented map[string]bool) RouteMatcher {
	linkTag("LF-4")
	m.routes = o.programs.keep(m.routes, file, func(program string) bool { return documented[program] })
	return m
}
