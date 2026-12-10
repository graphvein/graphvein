// Command gendriver writes the oracle driver of one probe module (T104 Go
// round 0, scripts/oracle/entry_go/run.sh): a main package that calls one
// exported function of the module by name, in a process of its own, and
// reports what the patched libraries saw. It reads the module's source
// with go/parser; it never builds or runs it.
//
// A function is callable when it is not generic and its parameters are
// none, or (context.Context, Transport) of go-sdk (called with a
// background context and a nil transport: the patched Server.Run never
// uses it). An exported method without parameters of an exported struct
// type is called on a new value of the type. Main packages are not
// driven: run.sh builds and runs them as they are.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/gendriver -dir MODULE_DIR -out FILE
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// call is one driven function: its name for the command line and the Go
// statement that calls it.
// afterDirective is a method's "(oracle: after M)" note.
var afterDirective = regexp.MustCompile(`\(oracle: after (\w+)\)`)

type call struct {
	name, stmt string
}

func main() {
	dir := flag.String("dir", "", "module directory")
	out := flag.String("out", "", "output file")
	flag.Parse()
	if *dir == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: gendriver -dir MODULE_DIR -out FILE")
		os.Exit(2)
	}
	src, err := generate(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func modulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return f[1], nil
		}
	}
	return "", fmt.Errorf("%s/go.mod: no module line", dir)
}

func generate(dir string) ([]byte, error) {
	mod, err := modulePath(dir)
	if err != nil {
		return nil, err
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	var calls []call
	imports := map[string]string{}
	var blanks []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		base := d.Name()
		if rel != "." && (base == "zzoracle" || base == "testdata" || strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".")) {
			return filepath.SkipDir
		}
		if rel != "." {
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return filepath.SkipDir
			}
		}
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, p, func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return err
		}
		for name, pkg := range pkgs {
			if name == "main" {
				continue
			}
			path := mod
			if rel != "." {
				path = mod + "/" + filepath.ToSlash(rel)
			}
			alias := fmt.Sprintf("p%d", len(imports))
			used := false
			short := filepath.ToSlash(rel)
			if rel == "." {
				short = name
			}
			structs := map[string]bool{}
			// A package whose initialization builds objects (an init
			// function, a package variable set by a call) gets a call
			// "<pkg>.init" that runs nothing: its servers and programs are
			// listed as built by the package's initialization.
			initializes := false
			for _, f := range pkg.Files {
				for _, decl := range f.Decls {
					if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
						initializes = true
					}
					if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.VAR {
						ast.Inspect(g, func(n ast.Node) bool {
							if _, ok := n.(*ast.CallExpr); ok {
								initializes = true
							}
							return true
						})
					}
					if g, ok := decl.(*ast.GenDecl); ok {
						for _, s := range g.Specs {
							if t, ok := s.(*ast.TypeSpec); ok && t.Name.IsExported() && t.TypeParams == nil {
								if _, ok := t.Type.(*ast.StructType); ok {
									structs[t.Name.Name] = true
								}
							}
						}
					}
				}
			}
			for _, f := range pkg.Files {
				for _, decl := range f.Decls {
					fd, ok := decl.(*ast.FuncDecl)
					if !ok || !fd.Name.IsExported() || fd.Type.TypeParams != nil {
						continue
					}
					args, ok := arguments(fd.Type.Params)
					if !ok {
						continue
					}
					results := 0
					if fd.Type.Results != nil {
						results = fd.Type.Results.NumFields()
					}
					blank := ""
					if results > 0 {
						blank = strings.TrimSuffix(strings.Repeat("_, ", results), ", ") + " = "
					}
					if fd.Recv == nil {
						stmt := fmt.Sprintf("%s%s.%s(%s)", blank, alias, fd.Name.Name, args)
						if cobraResult(f, fd) {
							// A factory of a command: a program executes the
							// command it builds (its tree is listed then).
							rest := strings.Repeat(", _", results-1)
							stmt = fmt.Sprintf("if c%s := %s.%s(%s); c != nil { _ = c.Execute() }", rest, alias, fd.Name.Name, args)
						}
						calls = append(calls, call{short + "." + fd.Name.Name, stmt})
						used = true
						continue
					}
					recv := fd.Recv.List[0].Type
					if star, ok := recv.(*ast.StarExpr); ok {
						recv = star.X
					}
					id, ok := recv.(*ast.Ident)
					if !ok || !structs[id.Name] || args != "" {
						continue
					}
					// A method documented "(oracle: after M)" runs on a value
					// on which M ran first (a program calls them in that
					// order; on a zero value the method would dereference a
					// field only M sets).
					stmt := fmt.Sprintf("%snew(%s.%s).%s()", blank, alias, id.Name, fd.Name.Name)
					if fd.Doc != nil {
						if m := afterDirective.FindStringSubmatch(fd.Doc.Text()); m != nil {
							stmt = fmt.Sprintf("v := new(%s.%s); v.%s(); %sv.%s()", alias, id.Name, m[1], blank, fd.Name.Name)
						}
					}
					calls = append(calls, call{short + "." + id.Name + "." + fd.Name.Name, stmt})
					used = true
				}
			}
			if initializes {
				calls = append(calls, call{short + ".init", ""})
				if !used {
					blanks = append(blanks, path)
				}
			}
			if used {
				imports[alias] = path
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].name < calls[j].name })
	var b bytes.Buffer
	b.WriteString("// Code generated by scripts/oracle/entry_go/gendriver. DO NOT EDIT.\n\npackage main\n\nimport (\n\t\"context\"\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"os\"\n\t\"sort\"\n")
	dumps := []string{}
	program := "\"\""
	if strings.Contains(string(gomod), "github.com/spf13/cobra ") {
		b.WriteString("\toraclecobra \"github.com/spf13/cobra\"\n")
		program = "oraclecobra.OracleProgram()"
	}
	if strings.Contains(string(gomod), "github.com/modelcontextprotocol/go-sdk ") {
		b.WriteString("\toraclegosdk \"github.com/modelcontextprotocol/go-sdk/mcp\"\n")
		dumps = append(dumps, "oraclegosdk.OracleDumpAll()")
	}
	if strings.Contains(string(gomod), "github.com/mark3labs/mcp-go ") {
		b.WriteString("\toraclem3 \"github.com/mark3labs/mcp-go/server\"\n")
		dumps = append(dumps, "oraclem3.OracleDumpAll()")
	}
	aliases := make([]string, 0, len(imports))
	for a := range imports {
		aliases = append(aliases, a)
	}
	sort.Strings(aliases)
	for _, a := range aliases {
		fmt.Fprintf(&b, "\t%s %q\n", a, imports[a])
	}
	sort.Strings(blanks)
	for _, path := range blanks {
		fmt.Fprintf(&b, "\t_ %q\n", path)
	}
	b.WriteString(")\n\nvar _ = context.Background\n\nvar calls = map[string]func(){\n")
	for _, c := range calls {
		fmt.Fprintf(&b, "\t%q: func() { %s },\n", c.name, c.stmt)
	}
	b.WriteString("}\n\n")
	tail := `// event appends one event to $ENTRY_ORACLE_EVENTS.
func event(ev map[string]interface{}) {
	ev["probe"] = os.Getenv("ENTRY_ORACLE_PROBE")
	ev["call"] = os.Getenv("ENTRY_ORACLE_CALL")
	ev["mode"] = os.Getenv("ENTRY_ORACLE_MODE")
	ev["run"] = os.Getenv("ENTRY_ORACLE_RUN")
	ev["module"] = os.Getenv("ENTRY_ORACLE_MODULE")
	f, err := os.OpenFile(os.Getenv("ENTRY_ORACLE_EVENTS"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(ev)
}

func main() {
	// ENTRY_ORACLE_LIST asks for the list too: a probe's init may rewrite
	// os.Args before main runs (an argument-vector probe).
	if os.Getenv("ENTRY_ORACLE_LIST") != "" || len(os.Args) > 1 && os.Args[1] == "-list" {
		names := make([]string, 0, len(calls))
		for n := range calls {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Println(n)
		}
		return
	}
	name := os.Getenv("ENTRY_ORACLE_CALL")
	f, ok := calls[name]
	if !ok {
		fmt.Fprintln(os.Stderr, "no such call:", name)
		os.Exit(2)
	}
	defer func() {
		if r := recover(); r != nil {
			event(map[string]interface{}{"event": "panic", "kind": "panic", "panic": fmt.Sprint(r), "program": PROGRAM})
			os.Exit(3)
		}
`
	b.WriteString(strings.Replace(tail, "PROGRAM", program, 1))
	for _, d := range dumps {
		fmt.Fprintf(&b, "\t\t%s\n", d)
	}
	b.WriteString("\t\tevent(map[string]interface{}{\"event\": \"done\", \"kind\": \"done\"})\n\t}()\n\tf()\n}\n")
	return format.Source(b.Bytes())
}

// arguments returns the call arguments for a parameter list the driver
// can fill: none, or a context and a go-sdk transport.
func arguments(params *ast.FieldList) (string, bool) {
	if params == nil || params.NumFields() == 0 {
		return "", true
	}
	var types []string
	for _, f := range params.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			types = append(types, typeString(f.Type))
		}
	}
	if len(types) == 2 && types[0] == "context.Context" && strings.HasSuffix(types[1], ".Transport") {
		return "context.Background(), nil", true
	}
	return "", false
}

func typeString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.SelectorExpr:
		if x, ok := t.X.(*ast.Ident); ok {
			return x.Name + "." + t.Sel.Name
		}
	case *ast.Ident:
		return t.Name
	}
	return "?"
}

// cobraResult reports a function whose first result is *cobra.Command.
func cobraResult(f *ast.File, fd *ast.FuncDecl) bool {
	if fd.Type.Results == nil || len(fd.Type.Results.List) == 0 {
		return false
	}
	star, ok := fd.Type.Results.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Command" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == pkg.Name && path == "github.com/spf13/cobra" {
			return true
		}
	}
	return false
}
