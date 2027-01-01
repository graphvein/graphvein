package electron

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// A module that exports one of Electron's objects is read as far as its
// imports are found. An import that leads to no file may be one of them, so
// that it opens the app (rows EL-U3 and EL-U4).

// blindSpots are the first imports of an app that lead nowhere: relative is
// one of a file that is not in the index, other one whose module is no file,
// no dependency and none of Node, or whose text is not read.
type blindSpots struct {
	relative, other loc
	// main and page are scripts that stand in a text and register handlers
	// of ipcMain or listeners of ipcRenderer.
	main, page loc
}

var inText = regexp.MustCompile(`\bipc(Main|Renderer)\s*\.\s*(?:on|once|handle|handleOnce|addListener|prependListener|prependOnceListener)\s*\(`)

// textScripts finds the scripts that a file holds as text, such as a page it
// writes or gives to executeJavaScript.
func (l *linker) textScripts(file string, s *blindSpots) {
	source := l.in.Sources[file]
	if !inText.Match(source) || s.main != (loc{}) && s.page != (loc{}) {
		return
	}
	u := l.unit(file)
	if u == nil {
		return
	}
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if n.Kind != "string" && n.Kind != "template_string" {
			for _, c := range children(n) {
				visit(c)
			}
			return
		}
		for _, m := range inText.FindAllStringSubmatch(n.Text, -1) {
			at := &s.page
			if m[1] == "Main" {
				at = &s.main
			}
			if *at == (loc{}) {
				l.rests(file)
				*at = u.at(n)
			}
		}
	}
	visit(u.root)
}

var (
	// notCode are the endings of what a bundler takes for a file of another
	// kind.
	notCode      = setOf(".css", ".scss", ".sass", ".less", ".styl", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico", ".icns", ".pem", ".crt", ".cer", ".key", ".pub", ".json", ".json5", ".wasm", ".node", ".html", ".txt", ".md", ".mdx", ".woff", ".woff2", ".ttf", ".otf", ".mp3", ".wav", ".ogg", ".mp4", ".webm", ".yml", ".yaml", ".toml", ".glsl", ".vert", ".frag", ".pdf", ".csv", ".sql", ".graphql", ".gql", ".hbs", ".ejs")
	computedLoad = regexp.MustCompile("\\b(?:require|import)\\s*\\(\\s*[^\"'`)\\s]|\\b(?:require|import)\\s*\\(\\s*[\"'][^\"'\\n]*[\"']\\s*\\+|\\b(?:require|import)\\s*\\(\\s*`[^`]*\\$\\{|\\bimport\\.meta\\.glob\\w*\\s*\\(|\\brequire\\.context\\s*\\(")
)

// leadsNowhere says that an import finds no file: relative for a path beside
// the file.
func (l *linker) leadsNowhere(file, module string) (nowhere, relative bool) {
	clean, _, _ := strings.Cut(module, "?")
	if module == "" || notCode[strings.ToLower(path.Ext(clean))] {
		return false, false
	}
	if to, _ := l.module(file, module); to != "" {
		return false, false
	}
	if clean != module {
		// "./worker?modulePath", as a bundler reads it.
		if to, _ := l.module(file, clean); to != "" {
			return false, false
		}
	}
	if componentFile(clean) && l.hasComponent(path.Base(clean)) {
		return false, false
	}
	r := l.in.Modules.Resolve(file, module)
	if r.File != "" || r.Asset || isElectron(module) {
		return false, false
	}
	if strings.HasPrefix(module, ".") {
		return true, true
	}
	if typescript.NodeBuiltin(module) {
		return false, false
	}
	name := module
	if parts := strings.SplitN(module, "/", 3); strings.HasPrefix(module, "@") && len(parts) > 1 {
		name = parts[0] + "/" + parts[1]
	} else {
		name = parts[0]
	}
	l.readManifests()
	if l.packages[name] {
		// A package of the repository whose code was not found.
		return true, false
	}
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if l.depends[dir][name] {
			return false, false
		}
		if dir == "." || dir == "/" {
			return true, false
		}
	}
}

// hasComponent reports a component file of that name: it is read by the page's
// calls, not by its imports.
func (l *linker) hasComponent(name string) bool {
	if l.components == nil {
		l.components = map[string]bool{}
		for file := range l.in.Sources {
			if componentFile(file) {
				l.components[path.Base(file)] = true
			}
		}
	}
	return l.components[name]
}

func (l *linker) readManifests() {
	if l.depends != nil {
		return
	}
	l.depends, l.packages, l.mains = map[string]map[string]bool{}, map[string]bool{}, map[string]string{}
	for file, source := range l.in.Sources {
		if path.Base(file) != "package.json" || strings.Contains(file, "node_modules/") {
			continue
		}
		var m struct {
			Name, Main                                                            string
			Dependencies, DevDependencies, OptionalDependencies, PeerDependencies map[string]any
		}
		if json.Unmarshal(source, &m) != nil {
			continue
		}
		if m.Name != "" {
			l.packages[m.Name] = true
		}
		l.mains[path.Dir(file)] = m.Main
		names := map[string]bool{}
		for _, list := range []map[string]any{m.Dependencies, m.DevDependencies, m.OptionalDependencies, m.PeerDependencies} {
			for name := range list {
				names[name] = true
			}
		}
		l.depends[path.Dir(file)] = names
	}
}

// mainOf is `main` of an app's manifest.
func (l *linker) mainOf(app string) string {
	l.readManifests()
	return l.mains[app]
}

// blindImport is the first module of a file that leads nowhere, "" for none,
// and "()" for a load whose text is not read.
func (l *linker) blindImport(file string) string {
	first := ""
	for _, module := range l.loads(file) {
		if nowhere, relative := l.leadsNowhere(file, module); nowhere {
			if relative {
				return module
			}
			if first == "" {
				first = module
			}
		}
	}
	if first == "" && computedLoad.Match(l.in.Sources[file]) && l.computedLoad(file) != nil {
		return "()"
	}
	return first
}

// computedLoad is the first require or import() whose text is not read.
func (l *linker) computedLoad(file string) *parse.Node {
	u := l.unit(file)
	if u == nil {
		return nil
	}
	for _, c := range u.calls {
		f := calleeOf(c)
		if f == nil {
			continue
		}
		if strings.HasPrefix(f.Text, "import.meta.glob") || f.Text == "require.context" {
			return c
		}
		if f.Kind != "import" && f.Text != "require" || f.Text == "require" && !l.nodeRequire(u, f) {
			continue
		}
		args := argumentsOf(c)
		if len(args) == 0 {
			continue
		}
		if _, ok := literal(args[0]); ok {
			continue
		}
		return c
	}
	return nil
}

// blindSpotsOf finds them for an app; a script in none counts for each.
func (l *linker) blindSpotsOf(app string) blindSpots {
	if s, ok := l.blindIn[app]; ok {
		return s
	}
	l.blind = true
	if l.blindIn == nil {
		l.blindIn = map[string]blindSpots{}
	}
	var s blindSpots
	if len(l.manifests) == 0 {
		l.manifests = l.apps.manifests
	}
	own := l.foldersOf(app)
	if len(l.apps.folders) == 1 {
		// What is proven for no app is taken to run in the only one.
		for home, of := range l.apps.owner {
			if of == noApp {
				own[home] = true
			}
		}
	}
	for _, file := range l.scripts() {
		if !own[nearest(file, l.apps.manifests)] || l.test(file) || strings.Contains(path.Base(file), ".config.") || strings.HasSuffix(file, ".d.ts") {
			continue
		}
		if blind := inText.Match(l.in.Sources[file]) || l.blindImport(file) != ""; blind && l.besideApp(file) {
			tag("EL-U6")
			continue
		}
		l.textScripts(file, &s)
		if s.relative != (loc{}) && s.other != (loc{}) {
			continue
		}
		module := l.blindImport(file)
		if module == "" {
			continue
		}
		l.rests(file)
		at := l.loadOf(file, module)
		if strings.HasPrefix(module, ".") {
			if s.relative == (loc{}) {
				s.relative = at
			}
		} else if s.other == (loc{}) {
			s.other = at
		}
	}
	l.blindIn[app] = s
	return s
}

// foldersOf are the folders whose code an app may run: its own, and
// those that this code loads.
func (l *linker) foldersOf(app string) map[string]bool {
	l.crossing = true
	out := map[string]bool{app: true}
	files := map[string][]string{}
	for file := range l.in.TypeScript {
		if scriptFile(file) && !l.test(file) {
			home := nearest(file, l.apps.manifests)
			files[home] = append(files[home], file)
		}
	}
	for queue := []string{app}; len(queue) > 0; queue = queue[1:] {
		for _, file := range files[queue[0]] {
			for _, module := range l.loads(file) {
				if _, to, _ := l.crosses(file, module); to != "" && !out[to] {
					l.rests(file)
					out[to] = true
					queue = append(queue, to)
				}
			}
		}
	}
	return out
}

// loadOf is the place of an import.
func (l *linker) loadOf(file, module string) loc {
	u := l.unit(file)
	if u == nil {
		return loc{file: file}
	}
	if module == "()" {
		if n := l.computedLoad(file); n != nil {
			return u.at(n)
		}
	}
	var found *parse.Node
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if found != nil {
			return
		}
		if n.Kind == "string" {
			if s, ok := literal(n); ok && s == module {
				found = n
				return
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(u.root)
	if found == nil {
		return u.at(u.root)
	}
	return u.at(found)
}
