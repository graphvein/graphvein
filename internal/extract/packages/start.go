package packages

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file reads what the role of a component rests on (ADR 0156) and no
// linker needs: code that creates a server, the entry of a Spring Boot
// application, and the ranges of dependencies on packages of the repository.

// ServersAttribute lists the places where the code of a package creates a
// server: `file`, `call` as the code names it, `grpc`, `idle` when the place
// does not start it, and `local` when the file binds it to the same machine.
const ServersAttribute = "servers"

// serverForm is one way to create a server, a closed list per language. A
// form counts at the start of a statement's line only, so neither a comment
// nor a text that names it does. needs is a second text the file must hold.
type serverForm struct {
	ext   string // file extensions, with spaces around each
	re    *regexp.Regexp
	call  string
	grpc  bool
	needs *regexp.Regexp
	// has are the texts of which re needs one: most files hold none, and
	// looking for a text is far cheaper than a regular expression.
	has  []string
	idle bool // the form makes a server and does not start it
}

const (
	scriptExt = " .js .cjs .mjs .ts .cts .mts .jsx .tsx "
	jvmExt    = " .java .kt "
)

// line is a form that stands on a line before any comment or quoted text.
func line(form string) *regexp.Regexp {
	return regexp.MustCompile("(?m)^[^/'\"`*\\n]*" + form)
}

// onlyHere is an address that only the same machine reaches.
var onlyHere = regexp.MustCompile(`(?i)(?:\blisten\w*\(|\bAddr:|\bserve\w*\(|\brun\w*\(|\bhost(?:name)?['"]?[ \t]*[:=])[^\n]{0,80}(?:\blocalhost\b|\b127\.0\.0\.1\b|\[::1\])`)

var serverForms = []serverForm{
	{ext: scriptExt, has: []string{".listen("}, re: line(`[\w)]\.listen\(`), call: "listen",
		needs: regexp.MustCompile(`\b(?:https?|http2|restify)\.createServer\(|(?:^|[^.\w])createServer\(|\bexpress\(\)|\b[fF]astify\(|\bnew Koa\(|\bnew Elysia\(|\bpolka\(|\bNestFactory\.create|\bnew Hapi\.|\bnew Hono\(`)},
	{ext: scriptExt, has: []string{".serve("}, re: line(`\b(?:Bun|Deno)\.serve\(`), call: "serve"},
	{ext: scriptExt, has: []string{"serve("}, re: line(`\bserve\(`), call: "serve", needs: regexp.MustCompile(`['"]@hono/node-server['"]`)},
	{ext: scriptExt, has: []string{"Server("}, re: line(`\bnew (?:\w+\.)?Server\(`), call: "new grpc.Server", grpc: true, needs: regexp.MustCompile(`['"]@grpc/grpc-js['"][\s\S]*\.addService\(`)},
	{ext: " .py ", has: []string{"FastAPI(", "Flask(", "Starlette(", "Litestar(", "Sanic(", "Quart("}, re: regexp.MustCompile(`(?m)^[^#"'\n]*[ \t(.](?:FastAPI|Flask|Starlette|Litestar|Sanic|Quart)\(`), call: "app object", idle: true},
	{ext: " .py ", has: []string{"uvicorn.run(", "web.run_app(", "hypercorn.run(", "app.run(", ".serve_forever("}, re: regexp.MustCompile(`(?m)^[ \t]*(?:uvicorn\.run|web\.run_app|hypercorn\.run)\(|^[ \t]*app\.run\(|\.serve_forever\(`), call: "run"},
	{ext: " .py ", has: []string{"server("}, re: regexp.MustCompile(`(?m)^[ \t]*\w+[ \t]*=[ \t]*grpc\.(?:aio\.)?server\(`), call: "grpc.server", grpc: true},
	{ext: " .go ", has: []string{"ListenAndServe"}, re: line(`\bListenAndServe(?:TLS)?\(`), call: "ListenAndServe"},
	{ext: " .go ", has: []string{".Run(", ".Start(", ".Listen("}, re: line(`\w\.(?:Run|Start|Listen)\(`), call: "Run", needs: regexp.MustCompile(`\bgin\.(?:Default|New)\(|\becho\.New\(|\bfiber\.New\(`)},
	{ext: " .go ", has: []string{"grpc.NewServer("}, re: line(`\bgrpc\.NewServer\(`), call: "grpc.NewServer", grpc: true, needs: regexp.MustCompile(`\bRegister\w+\(`)},
	{ext: " .go ", has: []string{"Server("}, re: line(`\.Register\w+Server\(`), call: "RegisterServer", grpc: true, idle: true},
	{ext: jvmExt, has: []string{"ServerBuilder"}, re: regexp.MustCompile(`(?m)^[^/"*\n]*(?:\bServerBuilder[ \t\r\n]*\.forPort|\bNettyServerBuilder[ \t\r\n]*\.for)\w*\(`), call: "ServerBuilder", grpc: true, needs: regexp.MustCompile(`\.addService\(`)},
	{ext: jvmExt, has: []string{"@GrpcService", "ImplBase"}, re: regexp.MustCompile(`(?m)^[ \t]*@GrpcService\b|^[^/"*\n]*(?:\bextends|:)[ \t]+\w*Grpc(?:Kt)?\.\w+ImplBase\b`), call: "ImplBase", grpc: true, idle: true},
	{ext: jvmExt, has: []string{"embeddedServer(", "HttpServer.create(", "Javalin.create("}, re: line(`\b(?:embeddedServer|HttpServer\.create|Javalin\.create)\(`), call: "server"},
	{ext: " .rs ", has: []string{"axum::serve(", "HttpServer::new(", "warp::serve(", "rocket::build("}, re: line(`\b(?:axum::serve|HttpServer::new|warp::serve|rocket::build)\(`), call: "serve"},
	{ext: " .rs ", has: []string{"Server::new(", "Server::bind("}, re: line(`\bServer::(?:new|bind)\(`), call: "Server", needs: regexp.MustCompile(`\bpoem\b|\bhyper\b|\baxum\b|\bsalvo\b`)},
	{ext: " .rs ", has: []string{"Server::builder()"}, re: line(`\bServer::builder\(\)`), call: "Server::builder", grpc: true, needs: regexp.MustCompile(`\btonic\b[\s\S]*\.add_service\(`)},
}

// serversIn lists the servers a file creates, one entry per call.
func serversIn(file string, source []byte) []any {
	ext := " " + path.Ext(file) + " "
	var out []any
	seen := map[string]bool{}
	for _, f := range serverForms {
		if !strings.Contains(f.ext, ext) || seen[f.call] || f.idle && f.grpc && len(out) > 0 || !hasAny(source, f.has) || !f.re.Match(source) || f.needs != nil && !f.needs.Match(source) {
			continue
		}
		seen[f.call] = true
		entry := map[string]any{"file": file, "call": f.call}
		if f.grpc {
			entry["grpc"] = true
		}
		if f.idle {
			entry["idle"] = true
		}
		if onlyHere.Match(source) {
			entry["local"] = true
		}
		out = append(out, entry)
	}
	return out
}

func hasAny(source []byte, texts []string) bool {
	return slices.ContainsFunc(texts, func(t string) bool { return bytes.Contains(source, []byte(t)) })
}

// springBootApp is the annotation of a Spring Boot application's class.
var springBootApp = regexp.MustCompile(`(?m)^[ \t]*@SpringBootApplication\b`)

// addStarts gives each manifest the servers of the code below its folder (the
// nearest manifest wins; several of one folder share them), and a Maven or
// Gradle module the class of its Spring Boot application.
func addStarts(found []manifest, sources map[string][]byte, files []string) {
	at := map[string][]int{}
	for i, m := range found {
		at[path.Dir(m.file)] = append(at[path.Dir(m.file)], i)
	}
	servers, python := map[string][]any{}, map[string][]string{}
	for _, f := range files {
		dir := path.Dir(f)
		for at[dir] == nil && dir != "." {
			dir = path.Dir(dir)
		}
		if at[dir] == nil {
			continue
		}
		servers[dir] = append(servers[dir], serversIn(f, sources[f])...)
		if strings.HasSuffix(f, ".py") {
			python[dir] = append(python[dir], f)
		}
		if ext := path.Ext(f); (ext == ".java" || ext == ".kt") && strings.Contains(f, "src/main/") && springBootApp.Match(sources[f]) && !bytes.Contains(sources[f], []byte("@interface")) {
			for _, i := range at[dir] {
				if e := found[i].ecosystem; (e == "maven" || e == "gradle") && found[i].attrs["spring_boot_app"] == nil {
					found[i].attrs["spring_boot_app"] = f
				}
			}
		}
	}
	for dir, list := range python {
		for _, i := range at[dir] {
			if found[i].ecosystem == "python" {
				addPython(&found[i], sources, list)
			}
		}
	}
	for dir, list := range servers {
		if len(list) == 0 {
			continue
		}
		for _, i := range at[dir] {
			found[i].attrs[ServersAttribute] = list
		}
	}
}

// addRanges keeps, per npm manifest, the range written for each dependency
// that another manifest of the repository is named after: only the range says
// whether that package is meant or the one of the registry.
func addRanges(found []manifest, sources map[string][]byte) {
	names := map[string]bool{}
	for _, m := range found {
		if m.ecosystem == "npm" {
			names[m.name] = true
		}
	}
	for _, m := range found {
		if m.ecosystem != "npm" {
			continue
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(sources[m.file], &doc) != nil {
			continue
		}
		ranges := map[string]any{}
		for _, section := range []string{"peerDependencies", "optionalDependencies", "devDependencies", "dependencies"} {
			var deps map[string]any
			if json.Unmarshal(doc[section], &deps) != nil {
				continue
			}
			for name, v := range deps {
				if r, ok := v.(string); ok && names[name] && name != m.name {
					ranges[name] = secretclass.StoredText(r)
				}
			}
		}
		if len(ranges) > 0 {
			m.attrs["ranges"] = ranges
		}
	}
}

// scriptWord is a word of a command that may name another script.
var scriptWord = regexp.MustCompile(`[^\s'"\\;&|()]+`)

// scriptNames are the scripts a role is read from: the named ones and those a
// kept command names, for "npm run server" stands for that script.
func scriptNames(scripts map[string]any) []string {
	keep := map[string]bool{}
	queue := append([]string(nil), npmCommandNames...)
	for len(queue) > 0 && len(keep) < 24 {
		name := queue[0]
		queue = queue[1:]
		text, ok := scripts[name].(string)
		if !ok || keep[name] {
			continue
		}
		keep[name] = true
		if !runsScripts.MatchString(text) {
			continue
		}
		var next []string
		for _, w := range scriptWord.FindAllString(text, -1) {
			w = strings.TrimPrefix(w, "npm:")
			prefix, wild := strings.CutSuffix(w, "*")
			for s := range scripts {
				if s == w || wild && prefix != "" && strings.HasPrefix(s, prefix) {
					next = append(next, s)
				}
			}
		}
		sort.Strings(next)
		queue = append(queue, next...)
	}
	// A desktop app is told by any script that runs or packs Electron.
	names := make([]string, 0, len(scripts))
	for s := range scripts {
		names = append(names, s)
	}
	sort.Strings(names)
	for i, n := 0, 0; i < len(names) && n < 4; i++ {
		if text, ok := scripts[names[i]].(string); ok && !keep[names[i]] && electronScript.MatchString(text) {
			keep[names[i]] = true
			n++
		}
	}
	out := make([]string, 0, len(keep))
	for k := range keep {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// electronScript is a command that runs Electron or packs a program with it.
var electronScript = regexp.MustCompile(`(?:^|[\s"'&|;])electron(?:mon|-builder|-forge|-vite|-packager)?(?:\s+(?:build|start|dev|make|package|\.|-|/|\w+/)|\s*(?:$|["'&|;]))`)

// runsScripts is a command that runs scripts of a manifest by their names.
var runsScripts = regexp.MustCompile(`\b(?:npm|pnpm|yarn|bun|npm-run-all2?|run-p|run-s|concurrently|conc)\b`)

// npmEntries are the files a manifest offers to an import besides "main":
// "module", "exports", "types" and "browser", with every path in them.
func npmEntries(obj map[string]any) []any {
	var out []string
	var add func(v any)
	add = func(v any) {
		switch x := v.(type) {
		case string:
			if x != "" {
				out = append(out, x)
			}
		case []any:
			for _, e := range x {
				add(e)
			}
		case map[string]any:
			for _, e := range x {
				add(e)
			}
		}
	}
	for _, key := range []string{"module", "exports", "types", "typings"} {
		add(obj[key])
	}
	if s, ok := obj["browser"].(string); ok {
		add(s)
	}
	set := sortedSet(out)
	return set[:min(len(set), 40)]
}

// goCode reports a Go package of the module that other modules can import: one
// that is no program and does not stand below "internal" or in a folder the go
// command leaves out.
func goCode(facts map[string]typescript.Facts, modules map[string]bool, dir string) bool {
	for f, fx := range facts {
		if fx.Package == "" || fx.Package == "main" || strings.HasSuffix(fx.Package, "_test") || strings.HasSuffix(f, "_test.go") || nearest(modules, path.Dir(f)) != dir {
			continue
		}
		hidden := false
		for _, part := range strings.Split(path.Dir(f), "/") {
			hidden = hidden || part == "internal" || part == "testdata" || part != "." && (part[0] == '_' || part[0] == '.')
		}
		if !hidden {
			return true
		}
	}
	return false
}

// buildSigns say what a Maven or Gradle module is started as.
var buildSigns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"parent", regexp.MustCompile(`<packaging>\s*pom\s*</packaging>`)},
	{"platform", regexp.MustCompile(`(?m)^\s*(?:id\s*\(?\s*['"]java-platform['"]|` + "`java-platform`" + `|apply\s+plugin:\s*['"]java-platform['"])`)},
	{"war", regexp.MustCompile(`<packaging>\s*war\s*</packaging>|(?m)^\s*(?:id\s*\(?\s*['"]war['"]|war\s*$|` + "`war`" + `)`)},
	{"quarkus", regexp.MustCompile(`quarkus-maven-plugin|(?m)^\s*id\s*\(?\s*['"]io\.quarkus['"]`)},
	{"micronaut", regexp.MustCompile(`micronaut-maven-plugin|(?m)^\s*id\s*\(?\s*['"]io\.micronaut\.(?:minimal\.)?application['"]`)},
	{"ktor", regexp.MustCompile(`io\.ktor\.server\.\w+\.EngineMain|(?m)^\s*id\s*\(?\s*['"]io\.ktor\.plugin['"]`)},
	{"program", regexp.MustCompile(`<mainClass>|<start-class>|(?m)^\s*(?:id\s*\(?\s*['"]application['"]|application\s*$|` + "`application`" + `)|\bmainClass(?:Name)?\b`)},
}

// lambdaHandler is a class the runtime of AWS Lambda calls.
var lambdaHandler = regexp.MustCompile(`(?m)^[^/*\n]*\bimplements\b[^{\n]*\bRequest(?:Stream)?Handler\b`)

// addBuildSigns keeps what a JVM module runs as, and whether its src/main
// holds code at all.
func addBuildSigns(m *manifest, sources map[string][]byte, files []string, dir string, text []byte) {
	for _, s := range buildSigns {
		if s.re.Match(text) {
			m.attrs["runs_as"] = s.name
			break
		}
	}
	prefix := "src/main/"
	if dir != "." {
		prefix = dir + "/" + prefix
	}
	at := sort.SearchStrings(files, prefix)
	for ; at < len(files) && strings.HasPrefix(files[at], prefix); at++ {
		switch path.Ext(files[at]) {
		case ".java", ".kt", ".scala", ".groovy":
			m.attrs["code"] = true
			if m.attrs["runs_as"] == nil && lambdaHandler.Match(sources[files[at]]) {
				m.attrs["runs_as"] = "lambda"
			}
		}
	}
}

// catalogAndroid is the Android application plugin in a Gradle version catalog.
var catalogAndroid = regexp.MustCompile(`(?m)^\s*([\w.-]+)\s*=\s*(?:\{[^}\n]*\bid\s*=\s*)?["']com\.android\.application[:"']`)

// androidAlias reports a module that applies the Android application plugin
// under the name the version catalog gives it.
func androidAlias(sources map[string][]byte, file string, text []byte) bool {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if m := catalogAndroid.FindSubmatch(sources[path.Join(dir, "gradle/libs.versions.toml")]); m != nil {
			name := regexp.MustCompile(`[-_.]`).ReplaceAllString(string(m[1]), `\.`)
			re, err := regexp.Compile(`(?m)(?:^|\{)[ \t]*alias\b[ \t(]*libs\.plugins\.` + name + `[ \t)]*\}?[ \t]*$`)
			return err == nil && re.Match(text)
		}
		if dir == "." {
			return false
		}
	}
}

// pythonGuard is a file that runs as a program.
var pythonGuard = regexp.MustCompile(`(?m)^if[ \t]+__name__[ \t]*==[ \t]*['"]__main__['"]`)

// addPython keeps the programs of a Python manifest (Django's manage.py, WSGI
// and ASGI files, __main__.py, files with a program guard) and whether its
// folder holds other modules.
func addPython(m *manifest, sources map[string][]byte, list []string) {
	var programs []string
	for _, f := range list {
		base := path.Base(f)
		switch {
		case !strings.HasSuffix(f, ".py") || base == "setup.py" || base == "conftest.py" || strings.HasPrefix(base, "test_"):
			continue
		case base == "manage.py" || base == "wsgi.py" || base == "asgi.py" || base == "__main__.py" || pythonGuard.Match(sources[f]):
			programs = append(programs, f)
		default:
			m.attrs["code"] = true
		}
	}
	if len(programs) > 0 {
		m.attrs["programs"] = sortedSet(programs)
	}
}

// SignsAttribute is the attribute of a settings file that says what it does
// for the role of its folder: `lists_packages`, the entries of a workspace's
// list, `main` and `pages` of a Wrangler file, and what a file under no
// manifest starts (looseSigns).
const SignsAttribute = "role_signs"

var (
	yamlPackages  = regexp.MustCompile(`(?m)^packages:[ \t]*(?:\[[^\]]*['"\w]|(?:#[^\n]*)?\n(?:[ \t]*(?:#[^\n]*)?\n)*[ \t]*-[ \t]*\S)`)
	goWorkUse     = regexp.MustCompile(`(?m)^use[ \t]*(?:\([^)]*\S[^)]*\)|\S+)`)
	gradleInclude = regexp.MustCompile(`(?m)^[ \t]*include[ \t(]`)
	mavenModule   = regexp.MustCompile(`<module>`)
	wranglerMain  = regexp.MustCompile(`(?m)^[ \t]*(?:main[ \t]*=|"main"[ \t]*:)`)
	wranglerPages = regexp.MustCompile(`pages_build_output_dir|(?m)^[ \t]*(?:\[(?:assets|site)\]|(?:assets|site)[ \t]*=|"(?:assets|site)"[ \t]*:)`)
)

// manifestFile reports the name of a build file that makes a component.
func manifestFile(base string) bool {
	switch base {
	case "package.json", "go.mod", "Cargo.toml", "pyproject.toml", "setup.py", "setup.cfg", "pom.xml", "build.gradle", "build.gradle.kts":
		return true
	}
	return false
}

func nearestManifest(manifests map[string]bool, dir string) string {
	for ; ; dir = path.Dir(dir) {
		if manifests[dir] {
			return dir
		}
		if dir == "." || dir == "/" {
			return ""
		}
	}
}

// programs is the form of a program entry in each language whose programs run
// without a build file.
var programs = map[string]*regexp.Regexp{
	".py":   pythonGuard,
	".go":   regexp.MustCompile(`(?m)^package main\b[\s\S]*^func main\(\)`),
	".js":   nodeProgram,
	".mjs":  nodeProgram,
	".cjs":  nodeProgram,
	".ts":   nodeProgram,
	".rb":   regexp.MustCompile(`\A#!.*\bruby|(?m)^if[ \t]+__FILE__[ \t]*==[ \t]*\$(?:0|PROGRAM_NAME)`),
	".php":  regexp.MustCompile(`\A#!.*\bphp`),
	".java": jvmMain,
	".kt":   jvmMain,
	".ru":   regexp.MustCompile(`(?m)^[ \t]*run[ \t]`),
}

var (
	nodeProgram = regexp.MustCompile(`\A#!.*\b(?:node|bun|deno|tsx)\b`)
	sinatra     = regexp.MustCompile(`(?m)^[ \t]*require[ \t(]+['"]sinatra['"]`)
)

// webEntry names the files that a web server or a framework starts an
// application by.
func webEntry(file string) string {
	switch path.Base(file) {
	case "manage.py":
		return "Django's manage.py"
	case "wsgi.py", "asgi.py":
		return "the start of a Python web application"
	case "config.ru":
		return "the start of a Ruby web application"
	case "index.php":
		if strings.Count(file, "/") < 2 {
			return "the start page of a PHP application"
		}
	}
	return ""
}

// looseSigns keeps what a file under no manifest starts: `web`, the entry of a
// web application, `servers` as a manifest has them, and `program`.
func looseSigns(sign map[string]any, file string, text []byte) {
	if web := webEntry(file); web != "" {
		sign["web"] = web
	}
	servers := serversIn(file, text)
	if path.Ext(file) == ".rb" && sinatra.Match(text) {
		servers = append(servers, map[string]any{"file": file, "call": "sinatra"})
	}
	if len(servers) > 0 {
		sign["servers"] = servers
	}
	if programs[path.Ext(file)].Match(text) {
		sign["program"] = true
	}
}

// Signs reads the settings files whose content, not only their name, says
// something about the role of their folder.
func Signs(sources map[string][]byte) map[string]map[string]any {
	out := map[string]map[string]any{}
	manifests := map[string]bool{}
	for f := range sources {
		if manifestFile(path.Base(f)) {
			manifests[path.Dir(f)] = true
		}
	}
	for f, text := range sources {
		lists, sign := false, map[string]any{}
		if programs[path.Ext(f)] != nil && nearestManifest(manifests, path.Dir(f)) == "" {
			looseSigns(sign, f, text)
		}
		switch path.Base(f) {
		case "pnpm-workspace.yaml":
			lists = yamlPackages.Match(text)
		case "package.json", "lerna.json":
			var doc map[string]any
			if json.Unmarshal(text, &doc) == nil {
				key := "workspaces"
				if path.Base(f) == "lerna.json" {
					key = "packages"
				}
				w, _ := npmWorkspaces(doc[key])
				lists = len(w) > 0
			}
		case "Cargo.toml", "pyproject.toml":
			if doc, err := cargotoml.Parse(string(text)); err == nil {
				ws, _ := doc["workspace"].(cargotoml.Table)
				if path.Base(f) == "pyproject.toml" {
					tool, _ := doc["tool"].(cargotoml.Table)
					uv, _ := tool["uv"].(cargotoml.Table)
					ws, _ = uv["workspace"].(cargotoml.Table)
				}
				members, _ := ws["members"].([]any)
				lists = len(members) > 0
			}
		case "go.work":
			lists = goWorkUse.Match(text)
		case "settings.gradle", "settings.gradle.kts":
			lists = gradleInclude.Match(text)
		case "pom.xml":
			lists = mavenModule.Match(text)
		case "wrangler.toml", "wrangler.json", "wrangler.jsonc":
			if wranglerMain.Match(text) {
				sign["main"] = true
			}
			if wranglerPages.Match(text) {
				sign["pages"] = true
			}
		}
		if lists {
			sign["lists_packages"] = true
		}
		if len(sign) > 0 {
			out[f] = sign
		}
	}
	return out
}
