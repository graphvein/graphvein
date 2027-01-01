package clients

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Row LF-4 of the link precision rules (docs/extract/clients.md): a route
// path without a literal segment (`/`, `/{id}`, a catch-all) accepts any
// request, so it says nothing about which server a call is meant for. Such a
// path takes a call only when something else says that the calling code talks to
// the server that holds it, and when nothing unread may answer instead.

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

// openRoute is a route with a path that has no literal segment, the programs
// that serve it and the servers that compose such a path.
type openRoute struct {
	programs []string
	servers  []routes.Server
}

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
	// serves are the servers of each route's paths (an unnamed one for a route
	// without a path), count those of each program's production routes; public
	// says that the repository has one that is not private.
	serves map[string][]string
	count  map[string]map[string]bool
	public bool
	// unread are the registrations and mounts that may take any address, and
	// pathless the production routes without any path.
	unread []routes.UnreadRoute
	// stubs are the files of the routes of servers that a test file makes for
	// itself (row LF-7).
	stubs    map[string]string
	pathless []route
}

// UnreadRegistration is a pattern or a mount that the route readers could not read.
type UnreadRegistration = routes.UnreadRoute

// unnamed starts the key of a server that is known by its program alone: its
// reader does not tell servers apart, or its route has no path.
const unnamed = "program "

func newPrograms(served []contract.Node, sources map[string][]byte, golang map[string][]string, unread []routes.UnreadRoute) *programs {
	p := &programs{unread: unread, stubs: map[string]string{}, serves: map[string][]string{}, count: map[string]map[string]bool{}, manifests: map[string]bool{}, golang: golang, open: map[string]openRoute{}, of: map[string][]string{}, all: map[string]bool{}, behind: map[string]bool{}, modules: map[string]bool{}}
	for file := range sources {
		if programManifest(file) {
			p.manifests[path.Dir(file)] = true
			if path.Base(file) == "go.mod" {
				p.modules[path.Dir(file)] = true
			}
		}
	}
	// open are the servers of each route's paths without a literal segment.
	open := map[string][]routes.Server{}
	for _, n := range served {
		if n.Kind != "route" || routes.UnixSocket(n) {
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
		if testscope.TestFile(n.File) && n.Attributes["scope"] == "test" {
			p.stubs[n.Identity] = n.File
		}
		if n.Attributes["scope"] != "test" {
			for _, d := range list {
				p.all[d] = true
			}
		}
		open[n.Identity] = p.addServers(n, list)
	}
	for _, r := range newMatcher(served) {
		if nextFramework(r.framework) || r.host != "" {
			// Their own rows (NX-L1, the host pattern) name the callers.
			continue
		}
		if slices.ContainsFunc(r.paths, func(e routePath) bool { return e.Template != "" && literalFree(e.Template) }) {
			p.open[r.identity] = openRoute{p.of[r.identity], open[r.identity]}
		}
		if _, free := p.open[r.identity]; !free && slices.ContainsFunc(r.prefixPaths, prefixPath.behindSetting) {
			p.open[r.identity] = openRoute{programs: p.of[r.identity]}
			p.behind[r.identity] = true
		}
		if len(r.unmounted) > 0 {
			p.pathless = append(p.pathless, r)
		}
	}
	return p
}

// addServers notes the servers of a route that the programs of list serve, and
// returns those of its paths without a literal segment.
func (p *programs) addServers(n contract.Node, list []string) []routes.Server {
	framework, _ := n.Attributes["framework"].(string)
	var open []routes.Server
	note := func(s routes.Server, test, free bool) {
		if !slices.Contains(p.serves[n.Identity], s.Key) {
			p.serves[n.Identity] = append(p.serves[n.Identity], s.Key)
		}
		if free && !slices.Contains(open, s) {
			open = append(open, s)
		}
		if test {
			return
		}
		p.public = p.public || !s.Private
		for _, d := range list {
			if p.count[d] == nil {
				p.count[d] = map[string]bool{}
			}
			p.count[d][s.Key] = true
		}
	}
	paths := routes.ServedPaths(n)
	for _, e := range paths {
		for _, s := range e.Servers {
			note(s, e.Test, e.Template != "" && literalFree(e.Template))
		}
	}
	if len(p.serves[n.Identity]) > 0 || n.Attributes[routes.UnknownPrefixAttribute] != nil {
		return open
	}
	test := n.Attributes["scope"] == "test"
	if routes.UnmountedPath(n) != nil {
		// Which server holds it is not known.
		note(routes.Server{Key: unnamed + "? " + n.File, File: n.File}, test, false)
		return nil
	}
	for _, d := range list {
		note(routes.Server{Key: unnamed + framework + " " + d, File: n.File}, test, true)
	}
	return open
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

// unplaced reports a linking outcome that rests on, or lists, an open route:
// which server it may reach is decided when every other call has been linked.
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

// takes reports an open route among ids: one without a literal segment, or one
// behind a named value whose program the layout does not place file in.
func (p *programs) takes(file string, ids []string) bool {
	for _, id := range ids {
		if _, open := p.open[id]; open && !(p.behind[id] && p.placed(file, id)) {
			return true
		}
	}
	return false
}

// talkers are the servers, and the programs, that each calling package links to
// by a path that names one: package directory to keys. Links of test files are kept
// apart, a mock server they call says nothing of the production code.
type talkers struct{ production, test map[string]map[string]bool }

// talks are, per calling package, the servers and programs its other calls link
// to through a route with a literal segment on every path (or on every form
// below its unknown prefix) that belongs to one program only, and to one server.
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
		if servers := p.serves[e.Target]; len(servers) == 1 {
			in[dir][servers[0]] = true
		}
	}
	return out
}

// admitted is the matcher for a call in file (test: a call of a test file):
// without the literal-free paths of every server nothing says the call's
// package talks to.
func (p *programs) admitted(m matcher, file string, test bool, talks talkers) matcher {
	dir := p.packageDir(file)
	return p.keep(m, file, func(key string) bool {
		return talks.production[dir][key] || test && talks.test[dir][key]
	})
}

// openServer is what a call rests on that a path without a literal segment
// takes: the server, and the code that may answer in its place.
type openServer struct {
	text, file string
	programs   *programs
}

// standing says why a call in file may be meant for a server that holds an open
// route: another call of its package names it, or the layout leaves no other.
func (p *programs) standing(file, route string, named func(key string) bool) (text, made string, ok bool) {
	o := p.open[route]
	dir := p.packageDir(file)
	for _, s := range o.servers {
		if s.Private && p.public {
			// The page of a command, beside a real server.
			continue
		}
		if named(s.Key) {
			calls := "`" + dir + "`"
			if dir == "." {
				calls = "this repository"
			}
			return "this call goes to the server in `" + s.File + "`, like other calls of " + calls + ", and its route takes any address", s.File, true
		}
		if p.placed(file, route) && !slices.ContainsFunc(o.programs, func(d string) bool { return len(p.count[d]) > 1 }) {
			return "this call goes to the server in `" + s.File + "`, the only one Graphvein found for it, and its route takes any address", s.File, true
		}
	}
	return "", "", false
}

// keep is m without the literal-free paths of every server that no standing
// speaks for. named reports the keys of servers and programs that something
// else says the caller talks to.
func (p *programs) keep(m matcher, file string, named func(key string) bool) matcher {
	out := make(matcher, 0, len(m))
	for _, r := range m {
		o, open := p.open[r.identity]
		switch {
		case !open:
		case p.behind[r.identity]:
			if !p.placed(file, r.identity) && !slices.ContainsFunc(o.programs, named) {
				r.prefixPaths = slices.DeleteFunc(slices.Clone(r.prefixPaths), prefixPath.behindSetting)
			}
		default:
			if text, file, ok := p.standing(file, r.identity, named); ok {
				r.server = &openServer{text, file, p}
				break
			}
			r.paths = slices.DeleteFunc(slices.Clone(r.paths), func(e routePath) bool { return literalFree(e.Template) })
			if !p.placed(file, r.identity) && !slices.ContainsFunc(o.programs, named) {
				r.prefixPaths = slices.DeleteFunc(slices.Clone(r.prefixPaths), prefixPath.behindSetting)
			}
		}
		out = append(out, r)
	}
	return out
}

// mayAnswer are the places that may take a call in place of an open route: a
// pattern or a mount of the program's own code that is not read, and a route
// without a path whose own pattern is the end of the address. Those beside the
// server come first, patterns before mounts.
func (p *programs) mayAnswer(beside, method string, call []string) []string {
	var out []string
	unread := slices.Clone(p.unread)
	rank := func(u routes.UnreadRoute) int {
		switch {
		case u.File == beside && u.Pattern:
			return 0
		case u.File == beside:
			return 1
		case u.Pattern:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(unread, func(a, b routes.UnreadRoute) int { return rank(a) - rank(b) })
	for _, u := range unread {
		out = append(out, "`"+u.Text+"` ("+u.Place()+")")
	}
	for _, r := range p.pathless {
		if r.method != method && r.method != "ANY" {
			continue
		}
		place := "where `" + r.method + " …/" + strings.Join(r.unmounted, "/") + "` is mounted"
		if slices.Contains(out, place) {
			continue
		}
		at := len(call) - len(r.unmounted)
		if strings.HasPrefix(r.unmounted[len(r.unmounted)-1], "{*") {
			at = 0
		}
		if at < 0 {
			continue
		}
		if score, ok := pathScore(call[at:], r.unmounted); ok && score > 0 || literalFree(strings.Join(r.unmounted, "/")) && strings.HasPrefix(r.unmounted[0], "{*") {
			out = append(out, place)
		}
	}
	return out
}

// OpenRoutes applies row LF-4 to the operations of an API document (the
// openapi package): the document is the caller, and its other operations
// are what says which program it is about.
type OpenRoutes struct{ programs *programs }

// NewOpenRoutes reads the programs of a repository's routes; golang are the
// main packages that hold each Go file (golang.Programs).
func NewOpenRoutes(served []contract.Node, sources map[string][]byte, golang map[string][]string, unread []routes.UnreadRoute) *OpenRoutes {
	return &OpenRoutes{newPrograms(served, sources, golang, unread)}
}

// Unplaced reports an open route among the candidates that file's place in
// the repository does not prove.
func (o *OpenRoutes) Unplaced(file string, candidates []string) bool {
	return o.programs.takes(file, candidates)
}

// Names are the one program and the one server a link to route names: none for
// an open route or one that several programs serve.
func (o *OpenRoutes) Names(route string) []string {
	if _, open := o.programs.open[route]; open || len(o.programs.of[route]) != 1 {
		return nil
	}
	if servers := o.programs.serves[route]; len(servers) == 1 {
		return []string{o.programs.of[route][0], servers[0]}
	}
	return o.programs.of[route]
}

// Admitted is m without the open routes of every server that neither file's
// place nor documented names.
func (o *OpenRoutes) Admitted(m RouteMatcher, file string, documented map[string]bool) RouteMatcher {
	linkTag("LF-4")
	m.routes = o.programs.keep(m.routes, file, func(key string) bool { return documented[key] })
	return m
}
