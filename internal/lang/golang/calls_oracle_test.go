package golang

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// callsOracle type-checks the packages of a tree for one build with
// go/types; packages outside the tree are empty unless std reads them.
type callsOracle struct {
	t   *testing.T
	run *structureRun
	// modules are the module paths by directory. cross: an import may leave
	// the importer's module for another one of the tree.
	modules map[string]string
	cross   bool
	std     types.Importer
	// built, when set, names the folder of every import path instead.
	built map[string]string
	// tested is the package whose _test.go files are part of it.
	tested string
	ctx    build.Context
	fset   *token.FileSet
	info   *types.Info
	pkgs   map[string]*types.Package
	parsed map[string]*ast.File
	byDir  map[string][]string
}

func newCallsOracle(t *testing.T, run *structureRun, port string, tags []string) *callsOracle {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, _ = strings.Cut(port, "/")
	ctx.CgoEnabled, ctx.BuildTags = false, tags
	o := &callsOracle{t: t, run: run, modules: ModulePaths(run.sources), ctx: ctx, fset: token.NewFileSet(), pkgs: map[string]*types.Package{}, parsed: map[string]*ast.File{}, byDir: map[string][]string{},
		info: &types.Info{Uses: map[*ast.Ident]types.Object{}}}
	for _, p := range run.goFiles {
		o.byDir[path.Dir(p)] = append(o.byDir[path.Dir(p)], p)
	}
	return o
}

func (o *callsOracle) Import(p string) (*types.Package, error) { return o.ImportFrom(p, "", 0) }

func (o *callsOracle) ImportFrom(p, dir string, _ types.ImportMode) (*types.Package, error) {
	if o.built != nil {
		if to, ok := o.built[p]; ok {
			return o.check(to), nil
		}
		return nil, fmt.Errorf("the go command finds no folder of %s", p)
	}
	base, module := ModuleAt(path.Join(dir, "x.go"), o.modules)
	if to, ok := ModuleImportDir(base, module, p); ok {
		return o.check(to), nil
	}
	if o.cross {
		for base, module := range o.modules {
			if to, ok := ModuleImportDir(base, module, p); ok {
				return o.check(to), nil
			}
		}
	}
	if o.std != nil && !strings.Contains(strings.Split(p, "/")[0], ".") {
		if pkg, err := o.std.Import(p); err == nil {
			return pkg, nil
		}
	}
	pkg := types.NewPackage(p, path.Base(p))
	pkg.MarkComplete()
	return pkg, nil
}

// check type-checks the package of a directory, and its external test
// package when the directory is the tested one.
func (o *callsOracle) check(dir string) *types.Package {
	if pkg, ok := o.pkgs[dir]; ok {
		return pkg
	}
	o.pkgs[dir] = types.NewPackage(dir, path.Base(dir)) // an import cycle
	var files, outside []*ast.File
	for _, p := range o.byDir[dir] {
		test := strings.HasSuffix(p, "_test.go")
		if test && dir != o.tested {
			continue
		}
		if ok, err := o.ctx.MatchFile(filepath.Join(o.run.root, filepath.FromSlash(dir)), path.Base(p)); err != nil || !ok {
			continue
		}
		if f := o.parse(p); f == nil {
			continue
		} else if test && strings.HasSuffix(f.Name.Name, "_test") {
			outside = append(outside, f)
		} else {
			files = append(files, f)
		}
	}
	o.pkgs[dir] = o.checkFiles(dir, files)
	if len(outside) > 0 {
		o.checkFiles(dir+"_test", outside)
	}
	return o.pkgs[dir]
}

func (o *callsOracle) parse(p string) *ast.File {
	if f := o.parsed[p]; f != nil {
		return f
	}
	f, err := parser.ParseFile(o.fset, p, o.run.sources[p], parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	o.parsed[p] = f
	return f
}

func (o *callsOracle) checkFiles(dir string, files []*ast.File) *types.Package {
	config := types.Config{Importer: o, Error: func(error) {}, FakeImportC: true, Sizes: types.SizesFor("gc", "amd64")}
	pkg, _ := config.Check(dir, o.fset, files, o.info)
	return pkg
}

// calls lists what every call of the build reaches: "" for a call of a
// variable, a type, a builtin or a method of an interface, and no entry
// where the name does not resolve (the build does not compile). The names in
// the place of an argument or of a literal's field or element are listed the
// same way, by their own span: the function or method each one stands for
// (rows HV-1 and HV-2 of docs/lang/callers.md).
func (o *callsOracle) calls() map[string]string {
	out := map[string]string{}
	for p, f := range o.parsed {
		var add func(at, name ast.Expr)
		add = func(at, name ast.Expr) {
			var id *ast.Ident
			called := ast.Unparen(name)
			switch g := called.(type) {
			case *ast.IndexExpr:
				called = ast.Unparen(g.X)
			case *ast.IndexListExpr:
				called = ast.Unparen(g.X)
			}
			switch fun := called.(type) {
			case *ast.Ident:
				id = fun
			case *ast.SelectorExpr:
				id = fun.Sel
			}
			obj := o.info.Uses[id]
			if id == nil || obj == nil {
				return
			}
			target := ""
			if fn, ok := obj.(*types.Func); ok && o.byDir[path.Dir(o.position(fn).Filename)] != nil {
				name := fn.Name()
				recv := fn.Type().(*types.Signature).Recv()
				if recv != nil {
					t := recv.Type()
					if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
						t = ptr.Elem()
					}
					if _, ok := types.Unalias(t).(*types.Named); ok && !types.IsInterface(t) {
						name = o.written(fn) + "." + name
					} else {
						name = ""
					}
				}
				if name != "" {
					kind := "function"
					if recv != nil {
						kind = "method"
					}
					target = facts.ID(kind, o.position(fn).Filename, name)
				}
			}
			a, b := o.fset.PositionFor(at.Pos(), false), o.fset.PositionFor(at.End(), false)
			out[callSite(p, contract.Span{StartLine: a.Line, StartColumn: a.Column - 1, EndLine: b.Line, EndColumn: b.Column - 1})] = target
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				add(n, n.Fun)
				for _, a := range n.Args {
					add(a, a)
				}
			case *ast.CompositeLit:
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						e = kv.Value
					}
					add(e, e)
				}
			}
			return true
		})
	}
	return out
}

func (o *callsOracle) position(fn *types.Func) token.Position {
	return o.fset.PositionFor(fn.Origin().Pos(), false)
}

// written is the receiver type as the method's declaration writes it.
func (o *callsOracle) written(fn *types.Func) string {
	at := fn.Origin().Pos()
	for _, d := range o.parsed[o.position(fn).Filename].Decls {
		if m, ok := d.(*ast.FuncDecl); ok && m.Name.Pos() == at {
			return receiverBase(m)
		}
	}
	return "?"
}

func callSite(file string, s contract.Span) string {
	return fmt.Sprintf("%s:%d:%d-%d:%d", file, s.StartLine, s.StartColumn, s.EndLine, s.EndColumn)
}

// callClaims are the calls and passes_function edges of a run by site.
func callClaims(run *structureRun, prefix string) map[string]string {
	claims := map[string]string{}
	for _, e := range run.edges {
		if e.Kind != "calls" && e.Kind != "passes_function" {
			continue
		}
		for _, v := range e.Evidence {
			if strings.HasPrefix(v.File, prefix) {
				claims[callSite(v.File, v.Span)] = e.Target
			}
		}
	}
	return claims
}

// TestGoCallsOracle compares every calls edge of the two call fixtures (rows
// GS-T1 to GS-C4) with go/types, in builds for four systems with and
// without the fixtures' tag, each package with and without its test files:
// in each build that holds the caller, the call must reach the claimed
// declaration or not compile, and it must compile in one. The calls that
// reach one declaration of the fixture in every build and are not claimed
// are listed exactly: each is a refusal the contract names.
func TestGoCallsOracle(t *testing.T) {
	fset := token.NewFileSet()
	std := importer.ForCompiler(fset, "source", nil) // the fixtures read sync
	for _, c := range []struct {
		name, prefix, alone string
		root                string
		unclaimed           []string
	}{
		{"go-structure", "calls/", "calls/builds/gen.go", copyStructureFixture(t), notClaimedStructure},
		{"go-calls", "", "builds/gen.go", callsFixture, notClaimedCalls},
		{"go-callers", "", "", callersFixture, notClaimedCallers}, // rows HV-1 and HV-2, and GS-T7
	} {
		t.Run(c.name, func(t *testing.T) {
			run := runStructure(t, c.root)
			claims := callClaims(run, c.prefix)
			compared := map[string]int{}
			reached := map[string]map[string]bool{}
			for _, port := range []string{"linux/amd64", "windows/amd64", "windows/arm64", "darwin/arm64"} {
				for _, tags := range [][]string{nil, {"tagged"}} {
					dirs := map[string]bool{"": true}
					for _, p := range run.goFiles {
						if strings.HasPrefix(p, c.prefix) {
							dirs[path.Dir(p)] = true
						}
					}
					for tested := range dirs {
						o := newCallsOracle(t, run, port, tags)
						o.tested = tested
						o.fset, o.std = fset, std
						for dir := range dirs {
							if dir != "" {
								o.check(dir)
							}
						}
						// A file no build selects is built alone, as `go run gen.go`.
						if c.alone != "" {
							o.checkFiles(path.Join(path.Dir(c.alone), "gen"), []*ast.File{o.parse(c.alone)})
						}
						for site, target := range o.calls() {
							if !strings.HasPrefix(site, c.prefix) {
								continue
							}
							if reached[site] == nil {
								reached[site] = map[string]bool{}
							}
							reached[site][target] = true
							if claim, ok := claims[site]; ok {
								compared[site]++
								if claim != target {
									t.Errorf("%s %v, tests of %q: %s claims %s, go/types says %q", port, tags, tested, site, claim, target)
								}
							}
						}
					}
				}
			}
			for site, claim := range claims {
				if compared[site] == 0 {
					t.Errorf("%s: no build compares the claim %s", site, claim)
				}
			}
			var unclaimed []string
			for site, targets := range reached {
				if _, ok := claims[site]; ok || len(targets) != 1 || targets[""] {
					continue
				}
				file, rest, _ := strings.Cut(site, ":")
				line, _, _ := strings.Cut(rest, ":")
				for target := range targets {
					unclaimed = append(unclaimed, file+":"+line+" "+target)
				}
			}
			sort.Strings(unclaimed)
			want := append([]string(nil), c.unclaimed...)
			sort.Strings(want)
			t.Logf("%d claims compared", len(claims))
			if got, want := strings.Join(unclaimed, "\n"), strings.Join(want, "\n"); got != want {
				t.Errorf("not claimed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

const callersFixture = "../../../testdata/fixtures/go-callers"

// notClaimedCallers are the names handed over that go/types knows and the
// rows refuse.
var notClaimedCallers = []string{
	// A method expression takes its receiver as an argument.
	"main.go:63 method:main.go#server.list",
}

const callsFixture = "../../../testdata/fixtures/go-calls"

// notClaimedStructure and notClaimedCalls are the calls of the fixtures with
// one target in every build that the rows refuse.
var notClaimedStructure = []string{
	// The type is declared in the function; the method is promoted.
	"calls/scopes.go:99 method:calls/scopes.go#B.Run",
}

var notClaimedCalls = []string{
	// Method expressions (audit row M11).
	"calls.go:6 method:types.go#A.Twin",
	"calls.go:7 method:types.go#A.Run",
	"calls.go:8 method:sub/s.go#Store.Load",
	// A folder with two packages (P4).
	"broken/use.go:7 function:broken/two/a.go#New",
	"broken/use.go:7 method:broken/two/a.go#T.Run",
	// An embedded type of another module may have the method at a smaller depth (M3).
	"embed.go:43 method:embed.go#Deepest.Low",
	// The type is a type parameter's argument (G2).
	"generic.go:29 method:types.go#A.Run",
	"generic.go:31 method:types.go#A.Run",
	"generic.go:32 method:types.go#A.Run",
	"generic.go:33 method:types.go#B.Only",
	// The package's own new (S11).
	"predeclared/p.go:17 method:predeclared/p.go#U.Run",
	// Types declared in a function (S8, S9).
	"scopes.go:116 method:types.go#B.Run",
	"scopes.go:117 method:types.go#B.Only",
	"scopes.go:119 method:types.go#B.Run",
	"scopes.go:128 method:types.go#B.Run",
	// The own variable of a type switch in a clause's list (S6b).
	"scopes.go:149 method:scopes.go#user.name",
	"scopes.go:151 method:scopes.go#user.name",
	"scopes.go:155 method:sub/s.go#Store.Load",
	"scopes.go:157 method:sub/s.go#Part.Work",
	// Type parameters named like a package type (S10) and with one type (G5).
	"generic.go:114 method:generic.go#C.Run",
	"generic.go:123 method:types.go#B.Run",
	"generic.go:124 method:types.go#B.Run",
	"generic.go:126 method:types.go#B.Run",
	"generic.go:127 method:types.go#B.Run",
	"generic.go:128 method:types.go#B.Run",
	"generic.go:129 method:types.go#B.Run",
	"generic.go:133 method:types.go#B.Run",
	// A package's type with a predeclared name (S11); two dot imports (P3).
	"predeclared/p.go:27 method:predeclared/p.go#rune.Run",
	"dot/two.go:9 function:sub/s.go#Open",
	"dot/two.go:10 function:named/n.go#New",
	// Range over a function and an integer (V7); operators and builtins (V9).
	"values.go:146 method:types.go#B.Run",
	"values.go:149 method:values.go#Level.Name",
	"values.go:154 method:values.go#Level.Name",
	"values.go:155 method:values.go#Level.Name",
	"values.go:156 method:types.go#B.Run",
	"values.go:158 method:types.go#B.Run",
}

// TestGoCallsCorpusOracle compares every calls edge of the repositories in
// GRAPHVEIN_GO_CALLS_ORACLE_CORPUS (a path list) with go/types, which reads
// the standard library from source and takes packages of other modules as
// empty, in builds for three systems with test files and for one without. It
// lists every disagreement and counts the calls of a declared function or
// method that are not claimed.
func TestGoCallsCorpusOracle(t *testing.T) {
	roots := os.Getenv("GRAPHVEIN_GO_CALLS_ORACLE_CORPUS")
	if roots == "" {
		t.Skip("GRAPHVEIN_GO_CALLS_ORACLE_CORPUS is not set")
	}
	for _, root := range filepath.SplitList(roots) {
		t.Run(filepath.Base(root), func(t *testing.T) {
			run := runStructure(t, root)
			claims := callClaims(run, "")
			compared, missed := map[string]bool{}, map[string]string{}
			wrong := 0
			for i, port := range []string{"linux/amd64", "linux/amd64", "windows/arm64", "darwin/amd64"} {
				tests := i > 0
				o := newCallsOracle(t, run, port, nil)
				o.std, o.cross = importer.ForCompiler(o.fset, "source", nil), true
				for dir := range o.byDir {
					if tests {
						o.tested = dir
						delete(o.pkgs, dir)
					}
					o.check(dir)
				}
				for site, target := range o.calls() {
					claim, ok := claims[site]
					switch {
					case ok && claim != target:
						wrong++
						t.Errorf("%s, tests %v: %s claims %s, go/types says %q", port, tests, site, claim, target)
					case ok:
						compared[site] = true
					case target != "":
						missed[site] = target
					}
				}
			}
			methods := 0
			var sample []string
			for site, target := range missed {
				if strings.HasPrefix(target, "method:") {
					methods++
				}
				sample = append(sample, site+" "+target)
			}
			sort.Strings(sample)
			t.Logf("%d claims, %d compared, %d wrong; not claimed: %d calls, %d of a method\n%s", len(claims), len(compared), wrong, len(missed), methods, strings.Join(sample[:min(len(sample), 40)], "\n"))
			for site := range claims {
				if !compared[site] {
					t.Logf("not decided by go/types: %s %s", site, claims[site])
				}
			}
		})
	}
}
