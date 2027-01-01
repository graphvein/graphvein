package openapi

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Row OA-R2: in a repository of several servers, a description in the folder
// of one server documents that server. Another server that has the same
// methods and paths (a gateway in front of it) is not what it describes.

// serverLanguages are the source files a web page is not written in: a
// folder that listens and holds one of them is a server of its own.
var serverLanguages = map[string]bool{
	".go": true, ".java": true, ".kt": true, ".scala": true, ".py": true, ".rs": true, ".rb": true, ".php": true, ".cs": true, ".ex": true, ".exs": true,
}

// folderManifests are the files that mark the folder of a program.
var folderManifests = map[string]bool{
	"package.json": true, "go.mod": true, "pyproject.toml": true, "setup.py": true, "requirements.txt": true, "Pipfile": true,
	"Cargo.toml": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
}

// folder is what a directory and everything below it holds.
type folder struct {
	manifest, node  bool
	listens, server bool
	// routes and serverRoutes tell of production routes, the second of those
	// in a server language.
	routes, serverRoutes bool
}

// folders reads the repository's directories once, on first use.
func (p *pass) readFolders() map[string]*folder {
	if p.folders != nil {
		return p.folders
	}
	p.folders = map[string]*folder{}
	above := func(file string, set func(*folder)) {
		for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
			f := p.folders[dir]
			if f == nil {
				f = &folder{}
				p.folders[dir] = f
			}
			set(f)
		}
	}
	for _, file := range p.options.Files {
		if testscope.Classify(file, p.tests) == testscope.Test {
			continue
		}
		if base := path.Base(file); folderManifests[base] {
			if dir := path.Dir(file); dir != "." {
				above(file, func(*folder) {})
				p.folders[dir].manifest = true
				p.folders[dir].node = p.folders[dir].node || base == "package.json"
			}
		}
		if serverLanguages[path.Ext(file)] {
			above(file, func(f *folder) { f.server = true })
		}
	}
	for _, file := range p.options.Listeners {
		if testscope.Classify(file, p.tests) != testscope.Test {
			above(file, func(f *folder) { f.listens = true })
		}
	}
	for _, r := range p.options.Routes {
		if r.Attributes["scope"] == "test" {
			continue
		}
		above(r.File, func(f *folder) {
			f.routes = true
			f.serverRoutes = f.serverRoutes || serverLanguages[path.Ext(r.File)]
		})
	}
	return p.folders
}

// ownFolder is the folder of the program that holds file: the nearest one
// with a manifest, or with something that listens or serves. It is empty for
// a file that only the whole repository holds.
func (p *pass) ownFolder(file string) string {
	folders := p.readFolders()
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if f := folders[dir]; f != nil && (f.manifest || f.listens || f.routes) {
			return dir
		}
	}
	return ""
}

// manifestFolder is the nearest folder with a manifest that holds file, empty
// for the repository root.
func (p *pass) manifestFolder(file string) string {
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if f := p.folders[dir]; f != nil && f.manifest {
			return dir
		}
	}
	return ""
}

// programFolder is the folder of the manifest that governs dir.
func (p *pass) programFolder(dir string) string { return p.manifestFolder(dir + "/.") }

// dropOtherServers withdraws the links of a document to routes outside the
// folder of the server it lies in and the packages that server names (row
// OA-R2). start and linked are where the
// document's nodes and edges begin.
func (p *pass) dropOtherServers(file string, start, linked int) {
	dir := p.ownFolder(file)
	if dir == "" {
		return
	}
	routeFile := map[string]string{}
	for _, r := range p.options.Routes {
		routeFile[r.Identity] = r.File
	}
	// packages are those of this repository that the server is built from: a
	// route in one of them is the server's own.
	packages := p.packagesOf(p.programFolder(dir))
	// inside also holds for a route whose program is not known to be another
	// one: no folder with a manifest separates the two.
	inside := func(route string) bool {
		file := routeFile[route]
		if strings.HasPrefix(file, dir+"/") {
			return true
		}
		program := p.manifestFolder(file)
		return program == "" || strings.HasPrefix(dir+"/", program+"/") || packages[program]
	}
	own, other := false, false
	for _, e := range p.edges[linked:] {
		if e.Kind == "documents_route" {
			own = own || strings.HasPrefix(routeFile[e.Target], dir+"/") || packages[p.manifestFolder(routeFile[e.Target])]
			other = other || !inside(e.Target)
		}
	}
	f := p.folders[dir]
	if !other || !own && !f.serverRoutes && !(f.listens && f.server && !f.node) {
		return
	}
	dropped := map[string]bool{}
	for _, n := range p.nodes[start:] {
		if n.Kind != "api_operation" {
			continue
		}
		paths, _ := n.Attributes["paths"].([]map[string]any)
		for _, entry := range paths {
			candidates, _ := entry["candidates"].([]string)
			if entry["status"] != "linked" || entry["resolution"] == "configured" || len(candidates) == 0 || inside(candidates[0]) {
				continue
			}
			dropped[n.Identity+"\x00"+candidates[0]] = true
			entry["status"], entry["match"] = "unmatched", nil
			entry["candidates"], entry["candidate_count"] = []string{}, 0
			if n.Attributes["status"] != "unresolved" {
				n.Attributes["status"] = "unmatched"
			}
			delete(p.mapped, n.Identity)
		}
	}
	kept := p.edges[:linked:linked]
	for _, e := range p.edges[linked:] {
		if e.Kind != "documents_route" || !dropped[e.Source+"\x00"+e.Target] {
			kept = append(kept, e)
		}
	}
	p.edges = kept
}

// ListenerFiles are the files of the ports a repository's programs listen on.
func ListenerFiles(nodes []contract.Node) []string {
	var files []string
	for _, n := range nodes {
		if n.Kind == "service_listener" {
			files = append(files, n.File)
		}
	}
	return files
}
