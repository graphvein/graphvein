package golang

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestGoCallsRandom compares the calls of random packages with go/types:
// scopes, blocks, embedding, aliases, defined pointers, generics, type
// switches and closures over few names, so that many declarations share one.
// Each imports a second package from another module of the repository. The
// seed is fixed; GRAPHVEIN_GO_CALLS_RANDOM names another number of
// packages (and, after a colon, the first seed).
func TestGoCallsRandom(t *testing.T) {
	count, seed := 12, 1
	if v := os.Getenv("GRAPHVEIN_GO_CALLS_RANDOM"); v != "" {
		if _, err := fmt.Sscanf(strings.Replace(v, ":", " ", 1)+" 1", "%d %d", &count, &seed); err != nil {
			t.Fatalf("GRAPHVEIN_GO_CALLS_RANDOM %q: %v", v, err)
		}
	}
	std := importer.ForCompiler(token.NewFileSet(), "source", nil)
	root := t.TempDir()
	write := func(name string, lines ...string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The packages q are in a module of their own, which a replace leads to.
	write("go.mod", "module example.test/p", "", "go 1.27", "", "require example.test/other v0.1.0", "", "replace example.test/other => ./other")
	write("other/go.mod", "module example.test/other", "", "go 1.27")
	program := []string{"package main", ""}
	packages := 0
	for i := range count {
		dir := fmt.Sprintf("g%d", seed+i)
		im := &randomImporter{std: std, own: map[string]*types.Package{}}
		r := rand.New(rand.NewSource(int64(seed + i)))
		imports := []string{`import "bytes"`, `import "io"`, "var _ bytes.Buffer", "var _ io.Reader"}
		q := &goWriter{r: r, pkg: "q"}
		q.decls()
		qHead := append([]string{"package q"}, imports...)
		qPath := "example.test/other/" + dir
		qLines, qPackage := compiling("q", qPath, qHead, q.out, im)
		if qPackage == nil {
			continue
		}
		im.own[qPath] = qPackage
		a := &goWriter{r: r, pkg: "a"}
		a.decls()
		aHead := append([]string{"package a", "import " + strconv.Quote(qPath), "import pk " + strconv.Quote(qPath)}, imports...)
		aHead = append(aHead, "var _ = q.New", "var _ = pk.New")
		aLines, aPackage := compiling("a", "example.test/p/"+dir, aHead, a.out, im)
		if aPackage == nil {
			continue
		}
		write(dir+"/a.go", append(aHead, aLines...)...)
		write("other/"+dir+"/q.go", append(qHead, qLines...)...)
		program = append(program, "import _ "+strconv.Quote("example.test/p/"+dir))
		packages++
	}
	write("main.go", append(program, "", "func main() {}")...)
	run := runStructure(t, root)
	claims := callClaims(run, "")
	o := newCallsOracle(t, run, "linux/amd64", nil)
	o.std, o.cross = std, true
	for dir := range o.byDir {
		o.check(dir)
	}
	compared, missed, across, total := 0, 0, 0, len(claims)
	for site, target := range o.calls() {
		claim, ok := claims[site]
		switch {
		case ok && claim != target:
			t.Errorf("%s claims %s, go/types says %q: %s", site, claim, target, sourceLine(run, site))
		case ok:
			compared++
			if !strings.HasPrefix(site, "other/") && strings.Contains(claim, ":other/") {
				across++
			}
			delete(claims, site)
		case target != "":
			missed++
		}
	}
	t.Logf("%d of %d programs, %d claims, %d compared, %d of them between modules, %d calls not claimed", packages, count, total, compared, across, missed)
	for site, claim := range claims {
		t.Logf("not decided by go/types: %s %s: %s", site, claim, sourceLine(run, site))
	}
	if packages < count/3 || compared < 10*packages || across < packages {
		t.Error("too few programs or calls to compare")
	}
}

// sourceLine is the line a call site starts on.
func sourceLine(run *structureRun, site string) string {
	file, rest, _ := strings.Cut(site, ":")
	line, _, _ := strings.Cut(rest, ":")
	n, _ := strconv.Atoi(line)
	return strings.TrimSpace(strings.Split(string(run.sources[file]), "\n")[n-1])
}

type randomImporter struct {
	std types.Importer
	own map[string]*types.Package
}

func (i *randomImporter) Import(p string) (*types.Package, error) {
	if k := i.own[p]; k != nil {
		return k, nil
	}
	return i.std.Import(p)
}

// goWriter writes the lines of one random package: "q", or "a", which
// imports it under two names. Most lines do not compile; compiling takes
// those out. A line that opens a block ends in a mark compiling keeps.
type goWriter struct {
	r   *rand.Rand
	pkg string // "a" or "q"
	out []string
}

func (g *goWriter) p(f string, a ...any)    { g.out = append(g.out, fmt.Sprintf(f, a...)) }
func (g *goWriter) pick(s ...string) string { return s[g.r.Intn(len(s))] }

var randomMembers = []string{"M", "N", "m", "F", "x", "A", "B", "K"}

func (g *goWriter) tname() string {
	n := g.pick("A", "B", "C", "D", "E", "H", "I", "K", "P", "S")
	if g.pkg == "a" && g.r.Intn(5) == 0 {
		return g.pick("q", "q", "pk") + "." + g.pick("A", "B", "C", "D", "E", "H", "I", "K", "P", "S")
	}
	if g.r.Intn(10) == 0 {
		return g.pick("G[int]", "G["+n+"]", "G[*A]", "GL[B]")
	}
	return n
}
func (g *goWriter) typ(d int) string {
	if d > 2 {
		return g.tname()
	}
	switch g.r.Intn(26) {
	case 0, 1, 2, 3, 4, 5, 16, 17, 18, 19, 20:
		return g.tname()
	case 6, 7, 8, 21, 22, 23:
		return "*" + g.tname()
	case 9, 24:
		return "[]" + g.typ(d+1)
	case 10:
		return "map[string]" + g.typ(d+1)
	case 11:
		return "func() " + g.typ(d+1)
	case 12:
		return "chan " + g.typ(d+1)
	case 13:
		return "struct { " + g.tname() + "; F " + g.typ(d+1) + " }"
	case 14:
		return g.pick("error", "*bytes.Buffer", "int", "string", "io.Reader", "[2]"+g.tname())
	default:
		return "func() (" + g.typ(d+1) + ", " + g.typ(d+1) + ")"
	}
}
func (g *goWriter) name() string {
	return g.pick("a", "b", "x", "y", "a", "b", "x", "y", "v", "w", "f", "h", "q", "A", "V", "W", "c")
}
func (g *goWriter) expr(d int) string {
	if d <= 0 {
		if g.r.Intn(6) == 0 {
			return g.pick("new("+g.tname()+")", "&"+g.tname()+"{}", g.tname()+"{}", "f()", "h()", "q.V", "q.New()", "Gf["+g.tname()+"]("+g.name()+")", "W2")
		}
		return g.name()
	}
	x := g.expr(d - 1)
	switch g.r.Intn(18) {
	case 0, 1, 2, 3, 4:
		return x + "." + g.pick(randomMembers...)
	case 5, 6, 7, 8, 9:
		return x + "." + g.pick("M", "N", "m", "F", "x", "K") + "()"
	case 10:
		return x + "[" + g.pick("0", `""`) + "]"
	case 11:
		return "(*" + x + ")"
	case 12:
		return "(&" + x + ")"
	case 13:
		return g.pick("(*"+g.tname()+")", g.tname()) + "(" + x + ")"
	case 14:
		return "any(" + x + ").(" + g.typ(1) + ")"
	case 15:
		return "(<-" + x + ")"
	case 16:
		return x + "()"
	default:
		return "func() " + g.typ(1) + " { panic(0) }()"
	}
}
func (g *goWriter) stmts(n, depth int, ind string) {
	for i := 0; i < n; i++ {
		e := g.expr(g.r.Intn(4))
		switch k := g.r.Intn(40); {
		case k < 9 || k > 23:
			g.p("%s%s.%s()", ind, e, g.pick("M", "N", "m", "F", "x", "K"))
		case k < 13:
			g.p("%s%s := %s", ind, g.name(), e)
		case k < 14:
			g.p("%s%s, %s := %s", ind, g.name(), g.name(), e)
		case k < 15:
			g.p("%s%s, %s := %s, %s", ind, g.name(), g.name(), e, g.expr(2))
		case k < 16:
			g.p("%svar %s %s", ind, g.name(), g.typ(0))
		case k < 17:
			g.p("%s%s = %s", ind, g.name(), e)
		case depth > 2:
		case k < 18:
			g.p("%sfunc(%s %s, %s %s) { //keep", ind, "a", g.typ(1), g.pick("x", "q", "f"), g.typ(1))
			g.stmts(12, depth+1, ind+"\t")
			g.p("%s}(*new(%s), *new(%s)) //keep", ind, "int", "int")
		case k < 19:
			g.p("%sfor %s, %s := range %s { //blk", ind, g.name(), g.name(), e)
			g.stmts(12, depth+1, ind+"\t")
			g.p("%s} //keep", ind)
		case k < 20:
			g.p("%sif %s := %s; true { //blk", ind, g.name(), e)
			g.stmts(10, depth+1, ind+"\t")
			g.p("%s} else { //keep", ind)
			g.stmts(10, depth+1, ind+"\t")
			g.p("%s} //keep", ind)
		case k < 21:
			g.p("%sswitch %s := any(%s).(type) { //blk", ind, g.name(), e)
			for j := 0; j < 3; j++ {
				if j == 1 {
					g.p("%scase %s, %s: //keep", ind, g.typ(1), g.typ(1))
				} else {
					g.p("%scase %s: //keep", ind, g.typ(1))
				}
				g.stmts(10, depth+1, ind+"\t")
			}
			g.p("%s} //keep", ind)
		case k < 22:
			g.p("%s{ //keep", ind)
			if g.r.Intn(3) == 0 {
				g.p("%s\ttype %s %s", ind, g.pick("A", "B", "x"), g.pick("struct{ C }", "= C", "= *D", "[]E"))
			}
			g.stmts(12, depth+1, ind+"\t")
			g.p("%s} //keep", ind)
		case k < 23:
			g.p("%sselect { //keep", ind)
			g.p("%scase %s := <-%s: //blk0", ind, g.name(), e)
			g.stmts(10, depth+1, ind+"\t")
			g.p("%sdefault: //keep", ind)
			g.p("%s} //keep", ind)
		case k == 23:
			g.p("%sfor %s := %s; ; { //blk", ind, g.name(), e)
			g.stmts(10, depth+1, ind+"\t")
			g.p("%s} //keep", ind)
		}
	}
}
func (g *goWriter) decls() {
	for _, n := range []string{"A", "B", "C", "D", "E", "H", "I", "K", "P", "S"} {
		k := g.r.Intn(12)
		switch {
		case n == "I":
			g.p("type I interface { //keep")
			for _, m := range []string{"M", "N", "K"} {
				if g.r.Intn(2) == 0 {
					g.p("\t%s() %s", m, g.typ(1))
				}
			}
			if g.r.Intn(3) == 0 {
				g.p("\t%s", g.pick("error", "io.Reader"))
			}
			g.p("} //keep")
			continue
		case n == "P":
			g.p("type P %s", g.pick("*A", "*B", "= *C", "*S", "= []B", "= D", "[]*A"))
			continue
		case n == "S" && k < 8:
			g.p("type S %s", g.pick("[]", "map[string]", "chan ", "func() ", "[3]")+g.typ(1))
		case k < 8 || n == "A":
			g.p("type %s struct { //keep", n)
			for j := g.r.Intn(4); j > 0; j-- {
				g.p("\t%s%s", g.pick("", "", "*"), g.tname())
			}
			if g.r.Intn(6) == 0 {
				g.p("\t%s", g.pick("*bytes.Buffer", "error", "io.Reader"))
			}
			for j := g.r.Intn(3); j > 0; j-- {
				g.p("\t%s %s", g.pick("F", "x", "M", "m", "N"), g.typ(0))
			}
			g.p("} //keep")
		case k < 11:
			g.p("type %s %s", n, g.tname())
		default:
			g.p("type %s = %s", n, g.pick("", "*")+g.tname())
		}
		for _, m := range []string{"M", "N", "m", "K"} {
			if g.r.Intn(9) < 4 {
				g.p("func (%s %s%s) %s() %s { //decl", g.pick("a", "x", "A", "q"), g.pick("", "*"), n, m, g.typ(1))
				g.stmts(9, 1, "\t")
				g.p("\tpanic(0) //keep")
				g.p("} //keep")
			}
		}
	}
	g.p("type G[T any] struct { //keep")
	g.p("\t%s%s", g.pick("", "*"), g.pick("A", "B", "C", "D"))
	g.p("\tF T")
	g.p("\tx []T")
	g.p("} //keep")
	g.p("func (g *G[%s]) M() %s { panic(0) }", g.pick("T", "A", "B", "K", "I"), g.typ(1))
	g.p("func (g *G[%s]) K() %s { //decl", g.pick("T", "A"), g.pick("A", "*A", "T", "*G[int]"))
	g.stmts(9, 1, "\t")
	g.p("\tpanic(0) //keep")
	g.p("} //keep")
	g.p("type GL[%s any] []%s", g.pick("T", "A", "B"), g.pick("B", "T", "*C"))
	g.p("func (GL[T]) N() %s { panic(0) }", g.typ(1))
	g.p("func Gf[%s any](a any) (r %s) { return }", g.pick("T", "A", "B"), g.pick("T", "A", "*B", "[]A", "G[T]"))
	g.p("func f() %s { panic(0) }", g.typ(0))
	g.p("func h() %s { panic(0) }", g.typ(0))
	g.p("func New() %s { panic(0) }", g.typ(0))
	g.p("var V %s", g.typ(0))
	g.p("var W, W2 = %s, %s", g.expr(1), g.expr(1))
	g.p("var y = %s", g.expr(2))
	g.p("const c %s = 1", g.pick("K", "int", "E", "S"))
	n := 4
	if g.pkg == "q" {
		n = 1
	}
	for i := 0; i < n; i++ {
		g.p("func u%d(a %s, %s, x %s) (v, %s %s) { //decl", i, g.typ(0), g.pick("b", "A", "K", "q", "f", "C"), g.typ(0), g.pick("w", "B", "E", "S", "h"), g.typ(0))
		g.stmts(60, 0, "\t")
		g.p("\tpanic(0) //keep")
		g.p("} //keep")
	}
}

// compiling takes the lines go/types rejects out of a package until it checks;
// nil when it does not end.
func compiling(name, path string, head, lines []string, im types.Importer) (rl []string, rp *types.Package) {
	defer func() {
		if recover() != nil { // go/types on a source it does not expect
			rl, rp = nil, nil
		}
	}()
	for round := 0; round < 400; round++ {
		src := strings.Join(head, "\n") + "\n" + strings.Join(lines, "\n") + "\n"
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, "a.go", src, parser.SkipObjectResolution)
		bad := map[int]bool{}
		var pkg *types.Package
		if err != nil {
			n, _ := strconv.Atoi(strings.Split(err.Error(), ":")[1])
			bad[n] = true
		} else {
			first := true
			c := types.Config{Importer: im, Error: func(e error) {
				te := e.(types.Error)
				if te.Soft {
					return
				}
				n := fs.Position(te.Pos).Line
				if first || strings.HasPrefix(lines[max(0, n-1-len(head))], "\t") {
					bad[n] = true
				}
				first = false
			}}
			pkg, _ = c.Check(path, fs, []*ast.File{f}, nil)
			if len(bad) == 0 {
				return lines, pkg
			}
		}
		var next []string
		skip := 0
		for i := 0; i < len(lines); i++ {
			l := lines[i]
			if skip > 0 {
				skip += strings.Count(l, "{") - strings.Count(l, "}")
				continue
			}
			if !bad[i+1+len(head)] {
				next = append(next, l)
				continue
			}
			if d := strings.Count(l, "{") - strings.Count(l, "}"); d > 0 {
				skip = d
				continue
			} else if strings.HasPrefix(strings.TrimSpace(l), "case ") {
				// take the clause out up to the next keep line of a case or end
				j := i + 1
				depth := 0
				for ; j < len(lines); j++ {
					t := strings.TrimSpace(lines[j])
					if depth == 0 && (strings.HasPrefix(t, "case ") || strings.HasPrefix(t, "default:") || strings.HasPrefix(t, "}")) {
						break
					}
					depth += strings.Count(t, "{") - strings.Count(t, "}")
				}
				i = j - 1
			} else if strings.HasPrefix(strings.TrimSpace(l), "}") {
				// argument error of a literal: keep, use typed nil instead
				next = append(next, strings.Replace(l, "(*new(int), *new(int))", "", 1))
			}
		}
		lines = next
	}
	return nil, nil
}
