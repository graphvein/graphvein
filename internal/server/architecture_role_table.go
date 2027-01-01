package server

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/electron"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/packages"
)

// This file is the CR table (ADR 0156): the rows that say what a component
// most likely is, with what was found. Whether that is a fact is not decided
// here: a role is inferred unless a proof of architecture_role_proofs.go holds.

// roleServerPlace is one place whose code makes a server. idle: it does not
// start it; local: only the same machine reaches it.
type roleServerPlace struct {
	file              string
	grpc, idle, local bool
}

// roleFacts is what the rows read about one component.
type roleFacts struct {
	c           *archComponent
	files       *componentFiles
	start       *archStart
	run         []command
	listeners   []contract.Node
	dockerfiles []contract.Node
	services    []contract.Node
	dependents  []string
	several     bool
	hashes      map[string]string
	// old: the index does not hold what starts a component.
	old bool

	allServers []roleServerPlace // every one outside test files
	servers    []roleServerPlace // those of tests, tools, examples and plugins left out
	routes     []contract.Node   // likewise
	mains      []string          // program entries, likewise
	named      []string          // programs a Cargo manifest names without a file found
	bins       []string          // installed commands
	binFile    string
	spring     string
	runsAs     string // what a JVM build file starts, with runsFile
	runsFile   string
	container  string // the sentence of the container that runs it
	image      bool   // a Dockerfile or a Compose service builds it
	elsewhere  []string
	lists      string // the workspace file of its folder that lists packages
	offers     string // the manifest that offers code to an import
	entryOnly  bool   // only the npm entry "main" says so
	dependent  string
	startsFile []string
	copies     string // the folder of copies for others it stands in
	used       bool   // something outside that folder uses it
	web        string // the entry of a web application under no manifest
	other      bool   // its start command starts something else
}

// asideFolder reports a folder of examples, tools or tests inside a
// component.
func asideFolder(rel string) bool {
	return exampleFolder.MatchString(rel) || toolingFolder.MatchString(rel) || testsFolder.MatchString(rel)
}

// helperFolder is a folder at any depth whose code is not the program itself.
var helperFolder = regexp.MustCompile(`(^|/)_?([a-z0-9-]*-)?(examples?|samples?|demos?|playgrounds?|fixtures?|tests?|__tests__|__mocks__|mocks?|stubs?|e2e|spec|testdata|testing|interop|integration-tests?|cypress|playwright|benchmarks?|bench|plugins?|scripts?|tools?|tooling|hacks?)(/|$)`)

// helperPlace reports a file of a component that stands in such a folder. In
// a JVM module the folders of the package name say nothing.
func helperPlace(rel string) bool {
	if i := strings.Index(rel, "src/main/"); i >= 0 {
		rel = rel[:i] + "x"
	}
	stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	return stem == "demo" || stem == "example" || helperFolder.MatchString(path.Dir(rel)+"/")
}

// standIn is a file whose name says that it stands in for something else:
// mock-update-server.ts, fake_github.py, stub.go.
var standIn = regexp.MustCompile(`(?i)^(?:.*[-_.])?(?:mock|fake|stub)s?(?:[-_.].*)?\.\w+$|(?:Mock|Fake|Stub)Server\.\w+$`)

// generatorName names a program that writes code.
var generatorName = regexp.MustCompile(`^(gen|generate|generator|codegen|protoc-gen-.*|.*-gen)$`)

func (f *roleFacts) rel(file string) string {
	if f.c.Directory == "." {
		return file
	}
	return strings.TrimPrefix(file, f.c.Directory+"/")
}

// aside reports a file whose routes and servers are not the component's own: it
// stands in a folder of helpers, or its name says that it stands in for
// something else and the component's start command doesn't run it.
func (f *roleFacts) aside(file string) bool {
	rel := f.rel(file)
	return helperPlace(rel) || standIn.MatchString(path.Base(rel)) && !f.startsIt(rel)
}

func (f *roleFacts) read(m *archModel) {
	c := f.c
	if n := len(f.dependents); n > 0 {
		f.dependent = "Declared as a dependency by " + plural(n, "component")
	}
	for _, name := range slices.Sorted(maps.Keys(workspaceFiles)) {
		file := joinDir(c.Directory, name)
		if m.signs[file]["lists_packages"] == true && (f.lists == "" || name == "pnpm-workspace.yaml") {
			f.lists = file
		}
	}
	f.copies = copiesFolder(c.Directory, len(c.packages) > 0)
	f.used = f.copies != "" && f.usedOutside(m)
	f.dropStart(m)
	for _, x := range f.run {
		if file := startFile(x); file != "" {
			f.startsFile = append(f.startsFile, file)
		}
	}
	for _, n := range m.nodesByKind["route"] {
		if m.fileOf[n.File] == c.Directory && !m.testFile[n.File] && !f.aside(n.File) {
			f.routes = append(f.routes, n)
		}
	}
	for _, n := range c.packages {
		f.readManifest(m, n)
	}
	if c.State == componentUnassigned {
		f.readLoose(m)
	}
	f.mains = distinct(f.mains)
	for _, n := range c.packages {
		if f.offers == "" && !f.old {
			f.readOffer(n)
		}
	}
	f.listeners = slices.DeleteFunc(f.listeners, func(n contract.Node) bool {
		return f.aside(n.File) || n.Attributes["source"] == identity.ListenExpose && c.Directory == "." && f.several && !f.program() && f.start == nil
	})
	f.image = len(f.services) > 0 || len(f.dockerfiles) > 0
	switch own := f.program() || f.start != nil; {
	case len(f.services) > 0:
		f.container = f.services[0].File + " builds it as " + f.services[0].Name
	case len(f.dockerfiles) > 0 && (own || c.Directory != "." || !f.several):
		// The Dockerfile at the top of a repository can build any component.
		f.container = "Has a Dockerfile (" + f.dockerfiles[0].File + ")"
	}
}

// copyFolder is a folder whose components are copied by others: only what
// stands below it is one.
var copyFolder = regexp.MustCompile(`^(templates?|starters?|boilerplates?|scaffolds?|sandbox(es)?)$`)

// copiesFolder is the topmost folder of examples or of copies for others that
// holds a component, "" for none. The names of copies count only for a
// component with a manifest.
func copiesFolder(dir string, manifest bool) string {
	parts := strings.Split(dir, "/")
	for i, p := range parts {
		if exampleFolder.MatchString(p) ||
			manifest && (i < len(parts)-1 && copyFolder.MatchString(p) || i > 0 && strings.HasPrefix(parts[i-1], "create-") && strings.HasPrefix(p, "template")) {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return ""
}

// usedOutside reports a component of such a folder that a manifest, a Compose
// file or a start or deploy script outside the folder names: it runs or is
// used as it stands. The stored links are looked at later (setUsedPackages).
func (f *roleFacts) usedOutside(m *archModel) bool {
	outside := func(dir string) bool { return dir != f.copies && !strings.HasPrefix(dir, f.copies+"/") }
	if slices.ContainsFunc(f.dependents, outside) || slices.ContainsFunc(f.services, func(n contract.Node) bool { return outside(path.Dir(n.File)) }) {
		return true
	}
	names := []string{f.c.Directory}
	for _, n := range f.c.packages {
		if name, _ := n.Attributes["name"].(string); name != "" {
			names = append(names, name)
		}
	}
	for _, dir := range m.order {
		if !outside(dir) {
			continue
		}
		for _, n := range m.components[dir].packages {
			scripts := scriptsOf(n.Attributes)
			for _, script := range []string{"start", "start:prod", "serve", "deploy"} {
				for _, words := range shellCommands(scripts[script]) {
					for _, w := range words {
						_, value, inline := strings.Cut(w, "=")
						if inline {
							w = value
						}
						if slices.Contains(names, w) || slices.Contains(names, path.Join(dir, w)) || strings.HasPrefix(path.Join(dir, w), f.c.Directory+"/") {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func (f *roleFacts) program() bool { return len(f.mains) > 0 || len(f.named) > 0 }

// readLoose reads the programs of a top folder without a manifest. A program
// alone counts only where the folder is the whole repository: beside other
// components it is one of their helpers.
func (f *roleFacts) readLoose(m *archModel) {
	for _, file := range m.files {
		sign := m.signs[file]
		if len(sign) == 0 || !m.looseFile(file) {
			continue
		}
		if web, _ := sign["web"].(string); web != "" && (f.web == "" || path.Base(file) == "manage.py" && !strings.Contains(f.web, "manage.py")) {
			f.web = "Holds " + web
			if file != "manage.py" {
				f.web += " (" + file + ")"
			}
		}
		servers := objects(sign["servers"])
		for _, s := range servers {
			p := roleServerPlace{file: file}
			p.grpc, _ = s["grpc"].(bool)
			p.idle, _ = s["idle"].(bool)
			p.local, _ = s["local"].(bool)
			f.allServers, f.servers = append(f.allServers, p), append(f.servers, p)
		}
		if program, _ := sign["program"].(bool); program && !f.several {
			f.mains = append(f.mains, file)
		}
	}
}

// dropStart leaves out a start command that starts something else: another
// component, an example, or an Angular workspace without a page.
func (f *roleFacts) dropStart(m *archModel) {
	f.run = slices.DeleteFunc(slices.Clone(f.run), func(x command) bool {
		if x.program == "ng" && f.files.page == "" || f.files.page != "" && !f.showsPage(x) {
			return true
		}
		for _, a := range x.args {
			if strings.HasPrefix(a, "-") {
				continue
			}
			dir := path.Clean(a)
			if exampleFolder.MatchString(path.Dir(dir)) || path.Ext(dir) == "" && exampleFolder.MatchString(dir) {
				return true
			}
			for ; f.c.Directory == "." && dir != "." && dir != "/" && !strings.HasPrefix(dir, ".."); dir = path.Dir(dir) {
				if m.components[dir] != nil {
					return true
				}
			}
		}
		return false
	})
	if len(f.run) == 0 {
		f.other = f.start != nil
		f.start = nil
	}
}

func (f *roleFacts) readManifest(m *archModel, n contract.Node) {
	eco, dir := ecosystemOf(n), path.Dir(n.File)
	for _, s := range objects(n.Attributes[packages.ServersAttribute]) {
		file, _ := s["file"].(string)
		if m.testFile[file] || m.fileOf[file] != f.c.Directory {
			continue
		}
		p := roleServerPlace{file: file}
		p.grpc, _ = s["grpc"].(bool)
		p.idle, _ = s["idle"].(bool)
		p.local, _ = s["local"].(bool)
		f.allServers = append(f.allServers, p)
		if !f.aside(file) {
			f.servers = append(f.servers, p)
		}
	}
	code, _ := n.Attributes["code"].(bool)
	for _, main := range append(stringList(n.Attributes["main_files"]), stringList(n.Attributes["programs"])...) {
		at := path.Dir(f.rel(main))
		if m.testFile[main] || eco != "maven" && at != "." && (asideFolder(at) || strings.HasPrefix(at, "_") || strings.Contains(at, "/_") || generatorName.MatchString(path.Base(at))) {
			continue
		}
		if eco == "go" && code && strings.Contains("/"+at+"/", "/internal/") {
			// A helper of a library: go install can't reach it.
			continue
		}
		f.mains = append(f.mains, main)
	}
	bins := stringList(n.Attributes["bins"])
	switch {
	case eco == "cargo":
		before := len(f.mains)
		if n.Attributes["autobins"] == true {
			for _, file := range slices.Sorted(keys(f.hashes)) {
				if rel, ok := strings.CutPrefix(file, strings.TrimPrefix(dir+"/", "./")); ok && cargoProgram.MatchString(rel) {
					f.mains = append(f.mains, file)
				}
			}
		}
		if len(f.mains) == before {
			f.named = append(f.named, bins...)
		}
		bins = nil
	case eco == "python":
		bins = stringList(n.Attributes["scripts"])
	}
	if len(bins) > 0 && f.bins == nil {
		f.bins, f.binFile = bins, n.File
	}
	if s, _ := n.Attributes["spring_boot_app"].(string); s != "" {
		f.spring = s
	}
	if s, _ := n.Attributes["runs_as"].(string); s != "" {
		f.runsAs, f.runsFile = s, n.File
	}
}

// cargoProgram are the files Cargo builds into programs by itself.
var cargoProgram = regexp.MustCompile(`^src/(main\.rs|bin/[^/]+\.rs|bin/[^/]+/main\.rs)$`)

// readOffer says whether a manifest offers code to an import: only where code
// stands that can be imported, and where no program does.
func (f *roleFacts) readOffer(n contract.Node) {
	dir := path.Dir(n.File)
	code, _ := n.Attributes["code"].(bool)
	switch ecosystemOf(n) {
	case "npm":
		main, _ := n.Attributes["main"].(string)
		strong := false
		for _, e := range stringList(n.Attributes["entries"]) {
			if f.startsIt(e) {
				return
			}
			strong = strong || f.stands(dir, e)
		}
		if f.startsIt(main) {
			return
		}
		if !strong {
			_, electron := depends(f.c, "electron")
			if !f.stands(dir, main) || electron != "" || f.createdBy(dir, main) || slices.ContainsFunc(f.run, func(x command) bool { return pageCommands[x.program] || pageProgram(x.program) }) {
				return
			}
		}
		f.offers, f.entryOnly = n.File, !strong
	case "cargo":
		if f.hashes[joinDir(dir, "src/lib.rs")] != "" || n.Attributes["lib"] == true {
			f.offers = n.File
		}
	case "maven":
		app, _ := n.Attributes["android_app"].(bool)
		if code && len(f.mains) == 0 && f.spring == "" && f.runsAs == "" && !app {
			f.offers = n.File
		}
	case "go":
		if code && len(f.mains) == 0 {
			f.offers = n.File
		}
	case "python":
		builds, _ := n.Attributes["build"].(bool)
		if base := path.Base(n.File); code && (builds || base == "setup.py" || base == "setup.cfg") && len(f.bins) == 0 && len(f.mains) == 0 && !slices.ContainsFunc(f.servers, func(s roleServerPlace) bool { return true }) {
			f.offers = n.File
		}
	}
}

func pageProgram(program string) bool {
	for _, p := range pageFrameworks {
		if p == program {
			return true
		}
	}
	return program == "nuxi"
}

func (f *roleFacts) startsIt(entry string) bool {
	return slices.ContainsFunc(f.startsFile, func(s string) bool {
		return s == "." && sameProgram("index", entry) || s != "." && sameProgram(s, entry)
	})
}

func (f *roleFacts) createdBy(dir, entry string) bool {
	return slices.ContainsFunc(f.servers, func(s roleServerPlace) bool {
		return !s.idle && sameProgram(strings.TrimPrefix(s.file, strings.TrimPrefix(dir+"/", "./")), entry)
	})
}

// outputFolder is a folder a build writes, so its files are not stored.
var outputFolder = regexp.MustCompile(`^(dist|build|out|lib|umd|cjs|esm|es)/`)

// stands reports an entry whose file is stored, or built from code that is.
func (f *roleFacts) stands(dir, entry string) bool {
	if entry == "" || path.Ext(entry) == ".json" || path.Ext(entry) == ".css" {
		return false
	}
	entry = path.Clean(entry)
	if outputFolder.MatchString(entry) && f.files.source > 0 {
		return true
	}
	for _, end := range []string{"", ".js", ".ts", ".tsx", ".mjs", ".cjs", ".d.ts", "/index.js", "/index.ts", "/index.tsx"} {
		if f.hashes[joinDir(dir, entry)+end] != "" {
			return true
		}
	}
	return false
}

// startText, programText and started are what was found that starts the
// component, "" for nothing.
func (f roleFacts) startText() string {
	if f.start == nil {
		return ""
	}
	return "Starts with " + f.start.Command + " (" + f.start.File + ")"
}

func (f roleFacts) programText() string {
	switch n := len(f.mains); {
	case n == 1:
		return "Holds a program (" + f.mains[0] + ")"
	case n > 1:
		var dirs []string
		for _, main := range f.mains {
			dirs = append(dirs, path.Dir(main))
		}
		dirs = distinct(dirs)
		text := strings.Join(dirs[:min(len(dirs), 4)], ", ")
		if len(dirs) > 4 {
			text += " and " + strconv.Itoa(len(dirs)-4) + " more"
		}
		if len(dirs) == n {
			return "Holds " + plural(n, "program") + ": " + text
		}
		return "Holds " + plural(n, "program") + " in " + plural(len(dirs), "folder") + ": " + text
	case len(f.named) > 0:
		return "Builds the program " + f.named[0]
	case f.runsAs == "program":
		return "Names a main class (" + f.runsFile + ")"
	}
	return ""
}

func (f roleFacts) binText() string {
	if len(f.bins) == 0 {
		return ""
	}
	return "Installs the command " + f.bins[0] + " (" + f.binFile + ")"
}

func (f roleFacts) started() string {
	for _, text := range []string{f.startText(), f.programText(), f.container, f.binText()} {
		if text != "" {
			return text
		}
	}
	return ""
}

// firstStartsVersion is the first extractor version that stores what starts a
// component.
const firstStartsVersion = 73

// The sentences of a role that the index cannot tell: an older one, and one
// that another indexer wrote.
const (
	indexAgain = "Index again to see the role"
	noStarts   = "The index does not hold what starts it"
)

// found drops the empty sentences.
func found(texts ...string) []string {
	return slices.DeleteFunc(texts, func(t string) bool { return t == "" })
}

// guessRole tries the CR rows in order.
func (m *archModel) guessRole(f roleFacts) *archRole {
	c, k := f.c, f.c.Counts
	base := path.Base(c.Directory)
	if c.State == componentUnread {
		return newRole(roleNotKnown, "CR-U1", "Its manifest could not be read")
	}
	// The messages of an Electron app pass between its own windows and its main
	// process: they are no sign of a server.
	messages := k.IPCCommands > 0 && k.IPCFramework == electron.Framework
	serves := len(f.routes) > 0 || k.Procedures > 0 || k.IPCCommands > 0 && !messages
	runs := serves || messages || len(f.listeners) > 0
	byName := func(id, row, name, text string) *archRole {
		return newRole(id, row, text).assuming("role_by_name", "The role assumes that the name \""+strings.Trim(name, "/")+"\" says what it is for.")
	}
	switch {
	case k.Files > k.Manifests && k.TestFiles == k.Files-k.Manifests:
		return newRole(roleTests, "CR-T1", "All its files are test files")
	case f.copies != "" && !f.used:
		folder := path.Base(f.copies) + "/"
		return byName(roleExample, "CR-T2", folder, "Stands in "+folder)
	case !runs && (toolingFolder.MatchString(c.Directory) || testsFolder.MatchString(c.Directory)):
		re := toolingFolder
		if !re.MatchString(c.Directory) {
			re = testsFolder
		}
		folder := matchedFolder(re, c.Directory)
		return byName(roleTooling, "CR-T3", folder, "Stands in "+folder)
	case !runs && c.Directory != "." && (toolingName.MatchString(base) || testsName.MatchString(base)):
		return byName(roleTooling, "CR-T4", base, "Named "+base)
	}
	// A manifest beside no code of its own: a parent POM, a list of versions,
	// a module that pins tools.
	if f.runsAs == "platform" {
		return newRole(roleTooling, "CR-T6", "Applies the plugin java-platform ("+f.runsFile+")")
	}
	if f.runsAs == "parent" {
		return newRole(roleTooling, "CR-T6", "Its packaging is pom ("+f.runsFile+")")
	}
	if len(c.packages) > 0 && ecosystemOf(c.packages[0]) == "go" && f.files.source == 0 && !f.old {
		text := "Its Go module is go.mod alone"
		if n := k.Files - k.Manifests; n > 0 {
			text = "Its Go module holds go.mod and " + plural(n, "other file")
		}
		return newRole(roleTooling, "CR-T6", text)
	}
	if parent := m.enclosing(c.Directory); parent != nil && parent.Role != nil && (parent.Role.ID == roleMobile || parent.Role.ID == roleNative) && !runs && len(f.servers) == 0 && f.start == nil && f.files.page == "" {
		return newRole(roleNative, "CR-N1", "Stands in the folder of "+path.Base(parent.Directory)).
			assuming("role_by_place", "The role assumes that a package in the folder of a mobile app is a part of it.")
	}
	if r := f.dataContainer(); r != nil {
		return r
	}
	if r := m.appRole(f); r != nil {
		return r
	}
	if file := joinDir(c.Directory, "cdk.json"); f.hashes[file] != "" {
		return newRole(roleInfra, "CR-I1", "Has the settings of a cloud tool ("+file+")")
	}
	if c.Directory == "." && f.several && !runs && len(f.servers) == 0 && f.start == nil && f.offers == "" && f.dependent == "" {
		if n := len(f.elsewhere); n > 0 && f.lists == "" {
			text := strings.Join(f.elsewhere[:min(n, 3)], ", ")
			if n > 3 {
				text += " and " + strconv.Itoa(n-3) + " more"
			}
			return newRole(roleNotKnown, "CR-UD", "Holds code with a Dockerfile of its own in "+plural(n, "folder")+": "+text)
		}
		if f.lists != "" && !f.program() {
			return newRole(roleTooling, "CR-T5", "Lists the packages of the workspace ("+f.lists+")")
		}
	}
	if r := m.serverRole(f, serves); r != nil {
		return r
	}
	if messages && f.offers == "" && f.dependent == "" {
		return newRole(roleDesktop, "CR-A6", "Handles Electron messages").
			assuming("role_by_messages", "The role assumes that the code that handles Electron messages is a desktop app, though no start of one was found.")
	}
	started := f.started()
	if file, text := f.wrangler(m); file != "" {
		return newRole(roleWorker, "CR-W1", text)
	}
	deployed, deployFile := scriptProgram(c, []string{"deploy", "dev", "start"}, func(x command) bool { return deployPrograms[x.program] || x.program == "wrangler" })
	if deployed != "" {
		if _, file := depends(c, "@cloudflare/workers-types"); file != "" && f.files.source > 0 {
			return newRole(roleWorker, "CR-W1", "Deployed with "+deployed+" ("+deployFile+")", "Depends on @cloudflare/workers-types ("+file+")").
				assuming("role_by_dependency", "The role assumes that it runs as a Cloudflare Worker, because it depends on @cloudflare/workers-types.")
		}
		if f.files.source == 0 {
			return newRole(roleInfra, "CR-I1", "Deployed with "+deployed+" ("+deployFile+")")
		}
	}
	for _, name := range []string{"Pulumi.yaml", "alchemy.run.ts"} {
		if file := joinDir(c.Directory, name); f.hashes[file] != "" && f.files.source == 0 {
			return newRole(roleInfra, "CR-I1", "Has the settings of a cloud tool ("+file+")")
		}
	}
	if lib, file := depends(c, queueLibraries...); lib != "" && started != "" && (workerName.MatchString(base) || f.offers == "" && f.dependent == "" && !contains(c.Kinds, kindCLI)) {
		ev := found("Depends on "+lib+" ("+file+")", started)
		if workerName.MatchString(base) {
			ev = append([]string{"Named " + base}, ev...)
		}
		return newRole(roleWorker, "CR-W2", ev...).
			assuming("role_worker_queue", "The program depends on "+lib+". The role assumes that it takes jobs from a queue.")
	}
	if queue, s := m.waitsForQueue(f.services); queue != "" {
		return newRole(roleWorker, "CR-W3", s.File+" starts it after "+queue).
			assuming("role_worker_compose", "The service "+s.Name+" waits for the queue "+queue+". The role assumes that it takes messages from it.")
	}
	jvmModule := len(f.dependents) > 0 && len(c.packages) > 0 && ecosystemOf(c.packages[0]) == "maven"
	defines := contains(c.Kinds, kindCLI)
	if defines && !jvmModule {
		return newRole(roleCLI, "CR-C1", found(f.programText(), f.binText(), "Defines commands of a command line")...)
	}
	if len(f.bins) > 0 && f.spring == "" {
		return newRole(roleCLI, "CR-C1", f.binText())
	}
	if folder := matchedFolder(pluginFolder, path.Dir(c.Directory)+"/"); folder != "/" && f.program() && f.start == nil && f.container == "" {
		// Another program loads what stands in a folder of plugins.
		return byName(rolePackage, "CR-P2", folder, "Stands in "+folder)
	}
	if f.program() && f.container == "" && f.spring == "" && !jvmModule {
		return newRole(roleCLI, "CR-C1", f.programText())
	}
	// A start command of the component's own wins over those who declare it;
	// the development page of a library does not.
	ownStart := f.start != nil && slices.ContainsFunc(f.run, func(x command) bool { return !pageCommands[x.program] && !siteCommands[x.program] })
	switch {
	case f.spring != "":
		return newRole(roleService, "CR-S4", "Starts as a Spring Boot application ("+f.spring+")")
	case f.runsAs == "lambda":
		return newRole(roleService, "CR-S4", "Holds a handler of AWS Lambda ("+f.runsFile+")")
	case f.offers == "" && ownStart, f.offers == "" && f.container != "" && f.dependent == "", f.program() && f.container != "" && !jvmModule, f.offers == "" && f.dependent == "" && f.start != nil:
		return newRole(roleService, "CR-S4", found(f.startText(), f.programText(), f.container)...)
	case f.runsAs == "program" && f.dependent == "":
		return newRole(roleCLI, "CR-C1", f.programText())
	}
	if ev := found(append(f.packageEvidence(), f.bundles())...); len(ev) > 0 {
		return newRole(rolePackage, "CR-P2", ev...)
	}
	if r := f.siteRole(); r != nil {
		return r
	}
	// Nothing below may rest on a start command that an older index lacks.
	if f.old && slices.ContainsFunc(c.packages, func(n contract.Node) bool { e := ecosystemOf(n); return e == "npm" || e == "maven" || e == "python" }) {
		return newRole(roleNotKnown, "CR-UO", m.startsUnread)
	}
	if c.Directory == "." {
		// A repository of Compose files that only starts images: it provides
		// what others run on.
		if n, file := m.startsImages(); n > 0 && !f.several && len(f.files.code) == 0 && f.files.topCode == 0 {
			return newRole(roleInfra, "CR-I2", "Its Compose files start "+plural(n, "image")+" ("+file+")")
		}
		if f.several && len(f.files.code) == 0 && f.files.topCode == 0 && f.files.unknown == 0 {
			return newRole(roleTooling, "CR-T5", "Holds settings, scripts and texts beside the components")
		}
	}
	if packageFolder.MatchString(c.Directory+"/") && c.State == componentRead && f.files.source > 0 {
		folder := matchedFolder(packageFolder, c.Directory+"/")
		return byName(rolePackage, "CR-P2", folder, "Stands in "+folder)
	}
	if code := sortedKeys(f.files.code); len(code) > 0 {
		text := strings.Join(code[:min(len(code), 3)], ", ")
		return newRole(roleNotKnown, "CR-UD", "Holds program code in "+text)
	}
	if f.files.topCode > 0 {
		return newRole(roleNotKnown, "CR-UD", "Holds "+plural(f.files.topCode, "file")+" with program code in the top folder")
	}
	return newRole(roleNotKnown, "CR-UD", "Holds "+plural(k.Files, "file"))
}

// wrangler is a Wrangler file that names a program and serves no page folder.
func (f roleFacts) wrangler(m *archModel) (string, string) {
	for _, name := range []string{"wrangler.toml", "wrangler.json", "wrangler.jsonc"} {
		file := joinDir(f.c.Directory, name)
		if f.hashes[file] == "" {
			continue
		}
		sign := m.signs[file]
		if f.old || sign["main"] == true && sign["pages"] != true {
			return file, "Deployed with " + file
		}
	}
	return "", ""
}

// dataContainer is row CR-D1: a folder that holds the settings of a database's
// or a queue's container. Scripts beside them fill it; a manifest or a start
// of its own says that there is more.
func (f roleFacts) dataContainer() *archRole {
	if len(f.routes) > 0 || f.start != nil || f.files.source > 0 && len(f.c.packages) > 0 || len(f.dockerfiles) == 0 {
		return nil
	}
	role, text := "", ""
	for _, d := range f.dockerfiles {
		name, tag := finalImage(d)
		r := imageRole(name)
		if r != roleDatabase && r != roleQueue || ownStart(d) {
			return nil
		}
		if role == "" {
			role, text = r, "Built on the image "+imageText(name, tag)+" ("+d.File+")"
		}
	}
	return newRole(role, "CR-D1", text)
}

// ownStart reports a Dockerfile whose last stage sets an ENTRYPOINT or a CMD.
func ownStart(n contract.Node) bool {
	stages := objects(n.Attributes["stages"])
	return len(stages) > 0 && stages[len(stages)-1]["own_start"] == true
}

// appRole applies the rows of what people open: CR-A1 to CR-A5.
func (m *archModel) appRole(f roleFacts) *archRole {
	c := f.c
	if conf := joinDir(c.Directory, "tauri.conf.json"); f.hashes[conf] != "" {
		return newRole(roleDesktop, "CR-A1", "Built with Tauri ("+conf+")")
	}
	if text, file := f.electron(); text != "" {
		return newRole(roleDesktop, "CR-A1", "Runs Electron with "+text+" ("+file+")")
	}
	if lib, file := depends(c, windowLibraries...); lib != "" && f.program() {
		return newRole(roleDesktop, "CR-A1", "Depends on "+lib+" ("+file+")", f.programText())
	}
	mobileNames := append(slices.Clone(startNames), "ios", "android")
	if text, file := scriptProgram(c, mobileNames, func(x command) bool {
		return (x.program == "expo" || x.program == "react-native") && starts(x, nil)
	}); text != "" {
		return newRole(roleMobile, "CR-A2", "Starts with "+text+" ("+file+")")
	}
	for _, n := range c.packages {
		if app, _ := n.Attributes["android_app"].(bool); app {
			return newRole(roleMobile, "CR-A2", "Built as an Android app ("+n.File+")")
		}
	}
	if text, file := scriptProgram(c, mobileNames, func(x command) bool {
		return !scriptRunners[x.program] && !startShape(x.program) && len(x.args) > 0 && (x.args[0] == "ios" || x.args[0] == "android")
	}); text != "" {
		return newRole(roleMobile, "CR-A2", "Starts with "+text+" ("+file+")").
			assuming("role_by_name", "The role assumes that the command's word \"ios\" or \"android\" names the phone it starts on.")
	}
	runs := func(ok func(command) bool) bool { return slices.ContainsFunc(f.run, ok) }
	server := len(f.routes) > 0 || c.Counts.Procedures > 0
	if runs(func(x command) bool { return siteCommands[x.program] }) && !server && len(f.servers) == 0 && f.offers == "" {
		return newRole(roleWebsite, "CR-A3", f.startText())
	}
	development := developmentOf(c)
	names := make([]string, 0, len(pageFrameworks))
	for name := range pageFrameworks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		_, file := depends(c, name)
		if file == "" {
			continue
		}
		if f.old {
			// An older index holds the dependency and not the command.
			if !slices.Contains(development, name) && ecosystemOf(c.packages[0]) == "npm" {
				return newRole(roleWebApp, "CR-A4", "Depends on "+name+" ("+file+")")
			}
			continue
		}
		program := pageFrameworks[name]
		if runs(func(x command) bool { return pageStart(x, name) }) {
			return newRole(roleWebApp, "CR-A4", f.startText(), "Depends on "+name+" ("+file+")")
		}
		if f.offers == "" && program != "ng" && runs(func(x command) bool { return startFile(x) != "" }) && !slices.Contains(development, name) {
			return newRole(roleWebApp, "CR-A4", "Depends on "+name+" ("+file+")", f.startText()).
				assuming("role_by_dependency", "The role assumes that its own server draws the pages of "+name+".")
		}
	}
	if server || len(f.servers) > 0 || f.offers != "" || m.drawnBy(f.dependents) {
		return nil
	}
	lib, file := depends(c, interfaceLibraries...)
	page := ""
	if f.files.page != "" {
		page = "Its page is " + f.files.page
	}
	if runs(func(x command) bool { return pageCommands[x.program] && f.showsPage(x) }) && (page != "" || lib != "") {
		dep := ""
		if lib != "" {
			dep = "Depends on " + lib + " (" + file + ")"
		}
		return newRole(roleWebApp, "CR-A5", found(page, f.startText(), dep)...)
	}
	if page != "" && f.start == nil && m.routers[c.Directory] == "" && !f.program() && len(f.bins) == 0 {
		switch {
		case lib != "":
			return newRole(roleWebApp, "CR-A5", page, "Depends on "+lib+" ("+file+")")
		case c.Counts.ClientCalls > 0:
			return newRole(roleWebApp, "CR-A5", page, "The page sends "+plural(c.Counts.ClientCalls, "HTTP request"))
		case c.State == componentRead && !f.other:
			return newRole(roleWebApp, "CR-A5", page)
		}
	}
	return nil
}

// drawnBy reports a dependent that draws an interface itself: it uses the
// component's parts. A server or a desktop program that declares a component
// with a page serves the page.
func (m *archModel) drawnBy(dependents []string) bool {
	return slices.ContainsFunc(dependents, func(dir string) bool {
		c := m.components[dir]
		if c == nil {
			return false
		}
		lib, _ := depends(c, interfaceLibraries...)
		return lib != ""
	})
}

// pageStart reports a page framework's own command.
func pageStart(x command, name string) bool {
	program := pageFrameworks[name]
	return x.program == program || x.program == "nuxi" && program == "nuxt" || x.program == "vp" && program == "vite"
}

// showsPage reports a command that serves the folder of the component's page:
// a bundler does, a file server only for the folder it is given.
func (f roleFacts) showsPage(x command) bool {
	switch x.program {
	case "serve", "http-server", "live-server", "sirv":
		folder := "."
		for _, a := range x.args {
			if !strings.HasPrefix(a, "-") {
				folder = path.Clean(a)
				break
			}
		}
		return f.files.page != "" && (folder == "." || outputFolder.MatchString(folder+"/") || strings.HasPrefix(f.rel(f.files.page), folder+"/"))
	}
	return true
}

// electron is a script that runs or packs an Electron program that is the
// component's own.
func (f roleFacts) electron() (string, string) {
	if _, dep := depends(f.c, "electron"); dep == "" {
		return "", ""
	}
	for _, n := range f.c.packages {
		scripts := scriptsOf(n.Attributes)
		names := append(slices.Clone(startNames), slices.Sorted(keys(scripts))...)
		for _, name := range names {
			for _, x := range commandsOf(scripts, scripts[name]) {
				if electronProgram(x) && f.electronFile(x) != "" {
					return scripts[name], n.File
				}
			}
		}
	}
	return "", ""
}

func electronProgram(x command) bool {
	if slices.ContainsFunc(x.args, func(a string) bool { return strings.Contains(a, "node_modules/") }) {
		// Electron as the runtime of a test program.
		return false
	}
	return strings.HasPrefix(x.program, "electron") || runtimes[x.program] && strings.Contains(strings.Join(x.args, " "), "electron")
}

// electronFile is the file Electron starts: the one the command names, or the
// manifest's "main". One in a folder of examples is none.
func (f roleFacts) electronFile(x command) string {
	if x.program == "electron" {
		for _, a := range x.args {
			if !strings.HasPrefix(a, "-") && path.Clean(a) != "." {
				if exampleFolder.MatchString(path.Dir(path.Clean(a))) {
					return ""
				}
				return path.Clean(a)
			}
		}
	}
	for _, n := range f.c.packages {
		if main, _ := n.Attributes["main"].(string); main != "" {
			return path.Clean(main)
		}
	}
	if x.program != "electron" {
		return startFile(x)
	}
	return ""
}

// windowLibraries draw the windows of a program.
var windowLibraries = []string{"eframe", "iced", "egui", "slint", "gtk4", "relm4", "druid", "PyQt5", "PyQt6", "PySide6", "org.openjfx:javafx-controls"}

// healthRoute is a route that only says how the program is.
var healthRoute = regexp.MustCompile(`(?i)/(health|healthz|healthcheck|ready|readyz|live|livez|liveness|readiness|metrics|ping|status)/?$`)

// serverRole applies the rows CR-P1 and CR-S1 to CR-S3.
func (m *archModel) serverRole(f roleFacts, serves bool) *archRole {
	c, k := f.c, f.c.Counts
	command := len(f.bins) > 0 || contains(c.Kinds, kindCLI)
	servers := f.servers
	if len(f.bins) > 0 {
		servers = slices.DeleteFunc(slices.Clone(servers), func(s roleServerPlace) bool { return callbackFile.MatchString(path.Base(s.file)) })
	}
	if command || f.program() {
		// A command that listens on its own machine waits for a callback or
		// shows a profile.
		servers = slices.DeleteFunc(slices.Clone(servers), func(s roleServerPlace) bool { return s.local })
	}
	health := len(f.routes) > 0 && !slices.ContainsFunc(f.routes, func(n contract.Node) bool { return !healthRoute.MatchString(n.Name) })
	started := f.started()
	if lib, file := depends(c, queueLibraries...); lib != "" && health && k.Procedures == 0 && started != "" {
		return newRole(roleWorker, "CR-W2", "Depends on "+lib+" ("+file+")", "Its routes only say how it is", started).
			assuming("role_worker_queue", "The program depends on "+lib+". The role assumes that it takes jobs from a queue.")
	}
	callback := len(f.routes) > 0 && !slices.ContainsFunc(f.routes, func(n contract.Node) bool { return !callbackRoute.MatchString(n.Name) })
	if (contains(c.Kinds, kindCLI) || f.spring == "" && (len(f.bins) > 0 || f.program() && len(servers) == 0 && len(f.servers) > 0) && callback) && len(f.routes) <= callbackRoutes && k.Procedures == 0 && f.start == nil && f.container == "" && (callback || len(f.listeners) == 0) {
		// The few routes of a command are the callback of a login.
		return nil
	}
	var texts []string
	if n := len(f.routes); n > 0 {
		text := "Serves " + plural(n, "route")
		if m.routers[c.Directory] != "" || m.unlisted[c.Directory] {
			text += " that Graphvein reads"
		}
		texts = append(texts, text)
	}
	if k.Procedures > 0 {
		texts = append(texts, "Handles "+plural(k.Procedures, "procedure"))
	}
	if k.IPCCommands > 0 && k.IPCFramework != electron.Framework {
		texts = append(texts, "Handles "+plural(k.IPCCommands, "IPC command"))
	}
	for _, s := range servers {
		if s.grpc {
			texts = append(texts, "Answers gRPC calls ("+s.file+")")
			break
		}
	}
	creates := ""
	if len(servers) > 0 {
		creates = "Creates a server (" + servers[0].file + ")"
	}
	runs := f.start != nil || f.program() || f.container != "" || len(f.bins) > 0 || f.spring != ""
	if len(texts) > 0 {
		if f.offers != "" && f.developsWithServer() {
			return newRole(rolePackage, "CR-P1", append(f.packageEvidence(), "Declares its server library for development only")...)
		}
		if f.offers != "" && len(f.bins) == 0 && f.start == nil && !f.program() && (len(servers) == 0 || f.container == "") || !runs && creates == "" && f.dependent != "" {
			ev := f.packageEvidence()
			if n := len(f.routes); n > 0 {
				ev = append(ev, "Registers "+plural(n, "route"))
			}
			return newRole(rolePackage, "CR-P1", ev...)
		}
		if f.old && !runs && !serves {
			return newRole(roleNotKnown, "CR-UO", m.startsUnread)
		}
		if f.old && f.start == nil && !f.program() && f.container == "" && len(c.packages) > 0 && ecosystemOf(c.packages[0]) != "go" && ecosystemOf(c.packages[0]) != "cargo" {
			return newRole(roleNotKnown, "CR-UO", m.startsUnread)
		}
		if f.web != "" {
			started = f.web
		}
		if len(f.listeners) > 0 && started == "" && creates == "" {
			started = listenText(f.listeners[0])
		}
		if started == "" {
			started = creates
		}
		r := newRole(roleServer, "CR-S1", found(append(texts, started)...)...)
		if started == "" {
			r.assuming("role_unstarted", "The role assumes that a program serves these routes, because the code only registers them.")
		}
		return r
	}
	if f.offers != "" && f.start == nil && !f.program() {
		return nil
	}
	if len(f.bins) > 0 && !slices.ContainsFunc(f.listeners, func(n contract.Node) bool { return !callbackFile.MatchString(path.Base(n.File)) }) {
		f.listeners = nil
	}
	if f.web != "" {
		return newRole(roleServer, "CR-S2", f.web)
	}
	if len(f.listeners) > 0 && !(contains(c.Kinds, kindCLI) && f.start == nil && f.container == "") {
		return newRole(roleServer, "CR-S2", found(listenText(f.listeners[0]), started)...)
	}
	if creates != "" {
		return newRole(roleServer, "CR-S2", found(creates, started)...)
	}
	for _, x := range f.run {
		if serverStart(x) {
			return newRole(roleServer, "CR-S2", started)
		}
	}
	switch {
	case f.dependent != "" && !f.program():
		// The build plugin of a module that others declare says nothing.
	case f.runsAs == "war":
		return newRole(roleServer, "CR-S2", "Built as a web application ("+f.runsFile+")")
	case f.runsAs == "quarkus" || f.runsAs == "micronaut" || f.runsAs == "ktor":
		return newRole(roleServer, "CR-S2", "Built with "+strings.ToUpper(f.runsAs[:1])+f.runsAs[1:]+" ("+f.runsFile+")")
	}
	for _, main := range f.mains {
		if base := path.Base(main); base == "manage.py" || base == "wsgi.py" || base == "asgi.py" {
			return newRole(roleServer, "CR-S2", "Holds the start of a Python web application ("+main+")")
		}
	}
	if command {
		return nil
	}
	if router := m.routers[c.Directory]; router != "" && runs {
		return newRole(roleServer, "CR-S2", found(router, started)...).
			assuming("role_by_dependency", "The role assumes that it answers requests with the library it imports.")
	}
	// Go and Rust programs name the server they create; a dependency alone may
	// be a client.
	compiled := len(c.packages) > 0 && (ecosystemOf(c.packages[0]) == "cargo" || ecosystemOf(c.packages[0]) == "go")
	if lib, file := depends(c, serverFrameworks...); lib != "" && runs && f.offers == "" && !compiled {
		if f.spring != "" {
			started = "Starts as a Spring Boot application (" + f.spring + ")"
		}
		return newRole(roleServer, "CR-S2", found("Depends on "+lib+" ("+file+")", started)...).
			assuming("role_by_dependency", "The role assumes that it answers requests with "+lib+".")
	}
	for _, s := range f.services {
		if len(objects(s.Attributes["ports"])) > 0 && (f.program() || f.start != nil) {
			return newRole(roleServer, "CR-S2", found(s.File+" opens a port for it", started)...)
		}
	}
	for _, d := range f.dockerfiles {
		if name, tag := finalImage(d); f.container != "" && f.offers == "" && (webServerImages[path.Base(name)] || strings.HasSuffix(tag, "-apache") || strings.HasSuffix(tag, "-fpm") || strings.HasSuffix(tag, "-fpm-alpine")) {
			return newRole(roleServer, "CR-S3", "Runs on the image "+imageText(name, tag)+" ("+d.File+")")
		}
	}
	return nil
}

// developsWithServer reports a component whose server library is declared for
// development only: its server shows the package to those who work on it.
func (f roleFacts) developsWithServer() bool {
	lib, _ := depends(f.c, serverFrameworks...)
	return lib != "" && slices.Contains(developmentOf(f.c), lib)
}

// callbackRoute is where a login comes back to a command.
var callbackRoute = regexp.MustCompile(`(?i)/[\w/-]*(callback|oauth|auth|login)[\w/-]*/?$`)

// callbackFile is a file that waits for a login to come back to a command.
var callbackFile = regexp.MustCompile(`(?i)(callback|oauth|auth|login)`)

// callbackRoutes is how many routes a program of commands may have and still
// be one.
const callbackRoutes = 2

// serverStart reports a command that starts a server and nothing else.
func serverStart(x command) bool {
	return serverCommands[x.program] || (x.program == "python" || x.program == "python3") && len(x.args) > 1 && x.args[0] == "-m" && serverCommands[x.args[1]]
}

// bundles is a Maven or Gradle module without code that names dependencies:
// a starter, which other programs declare to get them.
func (f roleFacts) bundles() string {
	if len(f.c.packages) == 0 || f.old || f.files.source > 0 || f.runsAs != "" || f.program() {
		return ""
	}
	n := f.c.packages[0]
	if deps := stringList(n.Attributes["dependencies"]); ecosystemOf(n) == "maven" && f.c.Directory != "." && len(deps) > 0 {
		return "Names " + strconv.Itoa(len(deps)) + " " + pluralWord(len(deps), "dependency", "dependencies") + " for those who declare it (" + n.File + ")"
	}
	return ""
}

// siteFile is the settings file of a site generator.
var siteFile = regexp.MustCompile(`^(mkdocs\.ya?ml|docusaurus\.config\.[cm]?[jt]s|astro\.config\.[cm]?[jt]s|\.vitepress/config\.[cm]?[jt]s|\.vuepress/config\.[cm]?[jt]s|gatsby-config\.[cm]?[jt]s|mint\.json|conf\.py|_config\.yml|hugo\.toml)$`)

// siteRole is row CR-A3 without a start command: the settings of a site
// generator, or its package alone.
func (f roleFacts) siteRole() *archRole {
	if f.start != nil {
		return nil
	}
	settings := ""
	for _, file := range slices.Sorted(keys(f.hashes)) {
		if m := siteFile.FindString(f.rel(file)); m != "" && (f.c.Directory == "." || strings.HasPrefix(file, f.c.Directory+"/")) {
			settings = "Its settings are " + file
			break
		}
	}
	site, file := depends(f.c, siteGenerators...)
	if site == "" {
		return nil
	}
	return newRole(roleWebsite, "CR-A3", found(settings, "Depends on "+site+" ("+file+")")...)
}

// packageEvidence are the facts that say a component is made to be used by
// others.
func (f roleFacts) packageEvidence() []string {
	offers := ""
	if f.offers != "" {
		offers = "Offers its code to other programs (" + f.offers + ")"
	}
	return found(f.dependent, offers)
}

// startShape reports a program of an accepted shape.
func startShape(program string) bool {
	_, ok := commandShapes[program]
	return ok || runtimes[program]
}

// developmentOf are the npm packages a component needs only to be built.
func developmentOf(c *archComponent) []string {
	var out []string
	for _, n := range c.packages {
		out = append(out, stringList(n.Attributes["dev_dependencies"])...)
	}
	return out
}

// unlistedPrograms are the folders that hold a Dockerfile and program code
// and belong to no component but the top folder.
func (m *archModel) unlistedPrograms(hashes map[string]string) []string {
	dirs := map[string]bool{}
	for _, n := range m.nodesByKind["dockerfile"] {
		if dir := path.Dir(n.File); dir != "." && m.fileOf[n.File] == "." && !asideFolder(dir) && !m.testFile[n.File] {
			dirs[dir] = true
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	code := map[string]bool{}
	for f := range hashes {
		if !programFile(f) || m.testFile[f] {
			continue
		}
		for dir := path.Dir(f); dir != "."; dir = path.Dir(dir) {
			if dirs[dir] {
				code[dir] = true
				break
			}
		}
	}
	return sortedKeys(code)
}

// startsImages counts the Compose services of a repository without a
// component that are databases, queues or gateways, with one of their files.
func (m *archModel) startsImages() (int, string) {
	names, file := map[string]bool{}, ""
	for _, n := range m.nodesByKind["deploy_service"] {
		if image := stringAttr(n, "image_name"); m.serviceMapping(n).dir == "" && image != nil && imageRole(*image) != "" {
			names[n.Name] = true
			if file == "" || n.File < file {
				file = n.File
			}
		}
	}
	return len(names), file
}

// pluginFolder is a folder whose name says that it holds plugins.
var pluginFolder = regexp.MustCompile(`(^|/)([a-z0-9-]*-)?plugins/`)

// packageFolder is a folder whose name says that it holds packages.
var packageFolder = regexp.MustCompile(`(^|/)(packages|pkgs?|libs?|libraries|crates|modules|shared|common|plugins)/`)
