// Package testcode finds the files that a repository itself shows to be test
// code although their names are not among those of package testscope: rows TC-1
// to TC-6 of docs/contract/claims/test-code.md. The files are stored in one
// node, so a page that reads the index later sorts them the same way.
//
// One rule keeps production code out: a file that code outside the tests
// imports is never test code, whatever a list or a name says (TC-G).
package testcode

import (
	"bytes"
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Kind is the node kind that holds the files.
const Kind = "test_code"

// Causes say why a file counts as test code.
const (
	// ByList: a list of a test runner's configuration names it (TC-1).
	ByList = "runner_list"
	// ByFolder: it lies in the folder a runner's configuration names, or in a
	// folder of end-to-end tests (TC-2).
	ByFolder = "test_folder"
	// ByName: its name says testkit, story or e2e, or it is a shell script
	// whose name says test (TC-3).
	ByName = "name"
	// ByUse: it lies in a folder of test helpers and only tests import it (TC-4).
	ByUse = "used_by_tests"
	// ByCfg: a Rust module under #[cfg(test)] (TC-5).
	ByCfg = "cfg_test"
	// ByPackage: a Go package that imports testing and that only tests import
	// (TC-6).
	ByPackage = "go_package"
)

// Row is one row of the claim contract.
type Row struct{ ID, Cause string }

// Contract lists the rows in table order; TC-G is the guard, TC-E the
// entry points and TC-D the default.
var Contract = []Row{{"TC-1", ByList}, {"TC-2", ByFolder}, {"TC-3", ByName}, {"TC-4", ByUse}, {"TC-5", ByCfg}, {"TC-6", ByPackage}, {"TC-G", ""}, {"TC-E", ""}, {"TC-D", ""}}

// File is one file of test code.
type File struct {
	Path, Cause string
	// From and Line are the place that says so, empty for a name.
	From string
	Line int
}

// Input is what Find reads.
type Input struct {
	Sources map[string][]byte
	// Edges are the import edges of the TypeScript and JavaScript files.
	Edges []contract.Edge
	Go    map[string]facts.Facts
	// GoModules are the module paths by the folder of their go.mod.
	GoModules map[string]string
	Tests     testscope.Rules
}

type finder struct {
	in    Input
	files []string
	// importers are the files that import each file.
	importers map[string][]string
	// named are the files that count by their names or the user's list, and
	// excluded those the user leaves out of the tests.
	named, excluded map[string]bool
	// shown is what entries finds; working keeps what works says.
	shown, working map[string]bool
	// suitesNamed are the folders a configuration of Playwright names as its
	// tests.
	suitesNamed []string
	// mentions are the files whose text names each file by its path or takes it
	// with a glob, in a form that gives no import edge.
	mentions  map[string][]string
	manifests map[string]*manifest
	running   map[string]bool
	found     map[string]File
}

// Find lists the files of test code that testscope.Classify does not know.
func Find(in Input) []File {
	f := &finder{in: in, importers: map[string][]string{}, named: map[string]bool{}, excluded: map[string]bool{}, found: map[string]File{}, running: map[string]bool{}, working: map[string]bool{}}
	for p := range in.Sources {
		f.files = append(f.files, p)
		if testscope.Classify(p, in.Tests) == testscope.Test {
			f.named[p] = true
		} else if _, out := in.Tests.Match(p); out {
			f.excluded[p] = true
		}
	}
	sort.Strings(f.files)
	for _, e := range in.Edges {
		if e.Kind != "imports" {
			continue
		}
		_, from, _, err := contract.ParseIdentity(e.Source)
		_, to, _, err2 := contract.ParseIdentity(e.Target)
		if err == nil && err2 == nil && from != to {
			f.importers[to] = append(f.importers[to], from)
		}
	}
	lists := f.lists()
	for _, l := range lists {
		if l.folder != "" && testFolderName.MatchString(path.Base(l.folder)) {
			f.suitesNamed = append(f.suitesNamed, l.folder)
		}
	}
	f.shown = f.entries()
	f.mentions = f.readMentions()
	f.rust()
	f.goPackages()
	// What one round finds may be all that keeps a file of the next one out.
	for range 10 {
		n := len(f.found)
		f.direct(lists)
		f.helpers(lists)
		if len(f.found) == n {
			break
		}
	}
	out := make([]File, 0, len(f.found))
	for _, p := range f.files {
		if x, ok := f.found[p]; ok {
			out = append(out, x)
		}
	}
	return out
}

// test reports a file that counts as test code so far.
func (f *finder) test(file string) bool {
	if _, ok := f.found[file]; ok {
		return true
	}
	return f.named[file]
}

// open reports a file that nothing has sorted yet. A file the user leaves out
// of the tests stays out.
func (f *finder) open(file string) bool {
	return !f.excluded[file] && !f.test(file)
}

// direct adds the files that a list or a name shows, but for those that code
// outside the tests imports (TC-G).
func (f *finder) direct(lists []list) {
	next := map[string]File{}
	suites := f.suites()
	// used reports a folder of which code outside the tests imports a file: it
	// is no suite, such as src/e2e of a program with end-to-end encryption. So
	// is one that holds an entry point (TC-E). Of a suite with a runner of its
	// own only that file and what it imports are taken out.
	uses := map[string]bool{}
	used := func(dir string) bool {
		v, ok := uses[dir]
		if !ok {
			for _, p := range f.files {
				if strings.HasPrefix(p, dir+"/") {
					v = v || f.shown[p] && !f.inSuite(p) || slices.ContainsFunc(f.users(p), func(from string) bool { return !strings.HasPrefix(from, dir+"/") && !f.test(from) })
				}
			}
			uses[dir] = v
		}
		return v
	}
	entry := map[string]int{}
	for i, l := range lists {
		if l.folder != "" && !testFolderName.MatchString(path.Base(l.folder)) {
			continue
		}
		for _, p := range f.files {
			if _, ok := next[p]; ok || !f.open(p) {
				continue
			}
			switch {
			case l.folder != "":
				if strings.HasPrefix(p, l.folder+"/") && !otherCode.MatchString(p) && !used(l.folder) && !f.production(p) {
					next[p] = File{Path: p, Cause: ByFolder, From: l.file, Line: l.line}
				}
			case l.matches(p) && !f.production(p) && (l.marked || callsRunner(f.in.Sources[p])):
				next[p], entry[p] = File{Path: p, Cause: ByList, From: l.file, Line: l.line}, i+1
			}
		}
	}
	for _, p := range f.files {
		if _, ok := next[p]; ok || !f.open(p) {
			continue
		}
		if namedFile.MatchString(path.Base(p)) && !f.production(p) || f.shellTest(p) {
			next[p] = File{Path: p, Cause: ByName}
			continue
		}
		for _, s := range suites {
			if strings.HasPrefix(p, s+"/") && !otherCode.MatchString(p) && !used(s) && !f.production(p) {
				next[p] = File{Path: p, Cause: ByFolder}
				break
			}
		}
	}
	for changed := true; changed; {
		changed = false
		refused := map[int]bool{}
		for p := range next {
			if slices.ContainsFunc(f.importers[p], func(from string) bool { _, ok := next[from]; return !ok && !f.test(from) }) {
				if i := entry[p]; i > 0 {
					// The entry names more than tests: none of its files count.
					refused[i] = true
				}
				delete(next, p)
				changed = true
			}
		}
		for p := range next {
			if refused[entry[p]] {
				delete(next, p)
			}
		}
	}
	for p, x := range next {
		f.found[p] = x
	}
}

// suites are the folders called e2e or __e2e__ that hold a test.
func (f *finder) suites() []string {
	var out []string
	for _, p := range f.files {
		parts := strings.Split(p, "/")
		for i, part := range parts[:len(parts)-1] {
			if part != "e2e" && part != "__e2e__" {
				continue
			}
			dir := strings.Join(parts[:i+1], "/")
			if f.test(p) && testscope.ClassifyFolder(dir, f.in.Tests) != testscope.Test && !slices.Contains(out, dir) {
				out = append(out, dir)
			}
			break
		}
	}
	return out
}

// runs reports a folder that is shown to be a suite by more than its name: a
// runner of end-to-end tests has its configuration in it, or is what the
// package in it depends on.
func (f *finder) runs(dir string) bool {
	v, ok := f.running[dir]
	if !ok {
		m := f.manifests[dir]
		v = m != nil && m.runs || slices.ContainsFunc(f.files, func(p string) bool {
			return strings.HasPrefix(p, dir+"/") && (playwrightFile.MatchString(path.Base(p)) || strings.HasPrefix(path.Base(p), "cypress.config."))
		})
		f.running[dir] = v
	}
	return v
}

// suiteRuns asks the same of the folders called e2e above a file.
func (f *finder) suiteRuns(p string) bool {
	for d := path.Dir(p); d != "."; d = path.Dir(d) {
		if b := path.Base(d); (b == "e2e" || b == "__e2e__") && f.runs(d) {
			return true
		}
	}
	return false
}

// helpers adds the files of a folder of test helpers that only tests import.
func (f *finder) helpers(lists []list) {
	for changed := true; changed; {
		changed = false
		for _, p := range f.files {
			if !f.open(p) || len(f.importers[p]) == 0 || !helperFolder.MatchString("/"+path.Dir(p)+"/") && !slices.ContainsFunc(lists, func(l list) bool { return l.folder != "" && strings.HasPrefix(p, l.folder+"/") }) {
				continue
			}
			if f.production(p) {
				continue
			}
			if !slices.ContainsFunc(f.users(p), func(from string) bool { return !f.test(from) }) {
				f.found[p] = File{Path: p, Cause: ByUse}
				changed = true
			}
		}
	}
}

var (
	// namedFile are the names of files that hold test helpers or show a
	// component to its developers, and *.e2e.ts, the suites of runners of
	// end-to-end tests.
	namedFile = regexp.MustCompile(`\.(?:testkit|stories|story|e2e)\.[cm]?[jt]sx?$`)
	// helperFolder are the names of folders that may hold test helpers.
	helperFolder = regexp.MustCompile(`/(?:e2e|__e2e__|testkit|test-kit|__testkit__|test[-_]?(?:utils?|helpers?|support)|testing|stories|__stories__)/`)
	// testFolderName is the name of a folder a runner may be pointed at that
	// holds nothing but its suite.
	testFolderName = regexp.MustCompile(`(?i)(?:e2e|tests?\b|spec|playwright|cypress|integration|acceptance|smoke|scenario)`)
	// otherCode is code of a language whose imports are not looked at here, and
	// the manifest of a package, which is never test code (row CV1).
	otherCode    = regexp.MustCompile(`\.(?:go|py|rs|java|kt|kts|cs|rb|php|swift|dart|scala|csproj|gradle)$|(?:^|/)(?:package\.json|pyproject\.toml|go\.mod|Cargo\.toml|pom\.xml|requirements[^/]*\.txt|setup\.cfg)$`)
	runnerImport = regexp.MustCompile(`(?m)(?:from\s*|require\(\s*|import\s*)["'](?:vitest|@jest/globals|@playwright/test|node:test|bun:test|ava|uvu|tap|mocha)["']`)
	runnerCall   = regexp.MustCompile("(?m)^(?:describe|it|test|suite)(?:\\.\\w+)*\\(\\s*[\"'`]")
)

// callsRunner reports a file that is a suite by what it does: it calls the
// runner. Tests inside a production file (import.meta.vitest) make it none.
func callsRunner(source []byte) bool {
	if bytes.Contains(source, []byte("import.meta.vitest")) {
		return false
	}
	return runnerImport.Match(source) || runnerCall.Match(source)
}

// goPackages adds the Go packages that import testing outside their _test files
// and that only tests import, one at least.
func (f *finder) goPackages() {
	type pkg struct {
		files   []string
		testing bool
		// main is a program, or a package with a file that does its work.
		main bool
	}
	pkgs := map[string]*pkg{}
	folders := func(module, from string) []string {
		// The longest module name that the import begins with; of several with
		// the same name the one that holds the importing file. Without that it
		// may mean any of them, so it counts as a use of each.
		name, at := "", []string{}
		for d, m := range f.in.GoModules {
			switch {
			case module != m && !strings.HasPrefix(module, m+"/") || m == "" || len(m) < len(name):
			case len(m) > len(name):
				name, at = m, []string{d}
			default:
				at = append(at, d)
			}
		}
		own := -1
		for _, d := range at {
			if n := len(d); (d == "." || strings.HasPrefix(from, d+"/")) && n > own {
				own = n
			}
		}
		var out []string
		for _, d := range at {
			if own < 0 || len(d) == own && (d == "." || strings.HasPrefix(from, d+"/")) {
				out = append(out, path.Join(d, strings.TrimPrefix(strings.TrimPrefix(module, name), "/")))
			}
		}
		return out
	}
	importers := map[string][]string{}
	for _, file := range facts.Paths(f.in.Go) {
		p := pkgs[path.Dir(file)]
		if p == nil {
			p = &pkg{}
			pkgs[path.Dir(file)] = p
		}
		suite := strings.HasSuffix(file, "_test.go")
		if !suite {
			p.files = append(p.files, file)
			p.main = p.main || goMain.Match(f.in.Sources[file]) || f.works(file)
		}
		for _, imp := range f.in.Go[file].Imports {
			if imp.Module == "testing" && !suite {
				p.testing = true
			}
			for _, d := range folders(imp.Module, file) {
				if d != path.Dir(file) {
					importers[d] = append(importers[d], file)
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for dir, p := range pkgs {
			if !p.testing || p.main || len(importers[dir]) == 0 || len(p.files) == 0 || !f.open(p.files[0]) ||
				slices.ContainsFunc(importers[dir], func(from string) bool { return !f.test(from) }) {
				continue
			}
			for _, file := range p.files {
				if f.open(file) {
					f.found[file] = File{Path: file, Cause: ByPackage}
				}
			}
			changed = true
		}
	}
}

var goMain = regexp.MustCompile(`(?m)^package main\b`)

// Node holds the files; ok is false without one.
func Node(files []File) (contract.Node, bool) {
	if len(files) == 0 {
		return contract.Node{}, false
	}
	list := make([]any, 0, len(files))
	for _, x := range files {
		m := map[string]any{"path": x.Path, "because": x.Cause}
		if x.From != "" {
			m["from"], m["line"] = x.From, x.Line
		}
		list = append(list, m)
	}
	attrs := map[string]any{"files": list}
	data, _ := json.Marshal(attrs)
	file := files[0].Path
	return contract.Node{Type: "node", Kind: Kind, Level: 3, Identity: facts.ID(Kind, file, "test code"), Name: "test code", QualifiedName: "test code",
		File: file, Span: &contract.Span{StartLine: 1, EndLine: 1}, ContentHash: contract.ContentHash(data), Attributes: attrs}, true
}

// Paths are the paths of files.
func Paths(files []File) []string {
	out := make([]string, len(files))
	for i, x := range files {
		out[i] = x.Path
	}
	return out
}

// Reader is the part of the store that WithStored reads.
type Reader interface {
	Nodes(ctx context.Context, repository string, q store.Query) ([]contract.Node, error)
}

// WithStored adds the files that the last index run found to the user's rules.
func WithStored(ctx context.Context, s Reader, repository string, rules testscope.Rules) (testscope.Rules, error) {
	nodes, err := s.Nodes(ctx, repository, store.Query{Kind: Kind})
	if err != nil {
		return rules, err
	}
	var files []string
	for _, n := range nodes {
		list, _ := n.Attributes["files"].([]any)
		for _, x := range list {
			m, _ := x.(map[string]any)
			if p, _ := m["path"].(string); p != "" {
				files = append(files, p)
			}
		}
	}
	return rules.WithFiles(files), nil
}
