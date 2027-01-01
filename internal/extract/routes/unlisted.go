package routes

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file counts registrations that no reader lists as routes, because they
// go through a router, app or function of the project's own (rows UR-1 to UR-6
// and UR-D of docs/extract/routes.md). It claims no route: it says which file
// makes them, how many there are and in how many files.

// CodeUnlisted is the info diagnostic of a file whose own router or function
// registers routes that are not listed. Its message is for people; consumers
// read UnlistedAttribute.
const CodeUnlisted = "route_registrations_unlisted"

// UnlistedAttribute is the file node attribute of the counts.
const UnlistedAttribute = "routes_not_listed"

// UnlistedRow is one row of the table "Registrations that are not listed".
type UnlistedRow struct{ ID, Topic string }

// UnlistedRows are the rows in table order.
var UnlistedRows = []UnlistedRow{
	{"UR-1", "Go function that registers the path it is given"},
	{"UR-2", "Go method that hands its path to such a function"},
	{"UR-3", "script router made by a function of the project"},
	{"UR-4", "script router handed in as a parameter"},
	{"UR-5", "script function that registers the path it is given"},
	{"UR-6", "a place that is a route or a client call already"},
	{"UR-7", "package with a server framework and at most one route"},
	{"UR-D", "everything else"},
}

var unlistedTag func(row string)

func tagUnlisted(row string) {
	if unlistedTag != nil {
		unlistedTag(row)
	}
}

// Unlisted are the registrations that go through one file, by the file that
// writes them.
type Unlisted struct {
	// Sites are the lines per file, in order; two calls on one line are two
	// entries.
	Sites map[string][]int
}

// UnlistedInput is what the pass reads: the scripts' and Go files' facts, the
// sources, and the route and client call nodes and `calls` edges made so far.
type UnlistedInput struct {
	Scripts map[string]facts.Facts
	Go      map[string]facts.Facts
	Sources map[string][]byte
	Nodes   []contract.Node
	Edges   [][]contract.Edge
	Tests   testscope.Rules
}

type unlistedPlace struct {
	file         string
	line, column int
}

// LinkUnlisted returns the counts per file that registers, and one diagnostic
// for each.
func LinkUnlisted(in UnlistedInput) ([]contract.Diagnostic, map[string]Unlisted) {
	taken := map[unlistedPlace]bool{}
	for _, n := range in.Nodes {
		if (n.Kind == "route" || n.Kind == "client_call") && n.Span != nil {
			taken[unlistedPlace{n.File, n.Span.StartLine, -1}] = true
		}
	}
	out := map[string]Unlisted{}
	add := func(wrapper, file string, at contract.Span) {
		line, place := at.StartLine, unlistedPlace{file, at.EndLine, at.EndColumn}
		if taken[unlistedPlace{file, line, -1}] || taken[place] {
			tagUnlisted("UR-6")
			return
		}
		taken[place] = true
		// The calls of one chain all start where the chain does; from the
		// second one on, the end says where the call is.
		start := unlistedPlace{file, -at.StartLine, at.StartColumn}
		if taken[start] {
			line = at.EndLine
		}
		taken[start] = true
		if out[wrapper].Sites == nil {
			out[wrapper] = Unlisted{map[string][]int{}}
		}
		out[wrapper].Sites[file] = append(out[wrapper].Sites[file], line)
	}
	wrappers := goRegistrars(in.Go, in.Sources)
	for id, file := range scriptRegistrars(in, add) {
		wrappers[id] = file
	}
	if len(wrappers) > 0 {
		var calls []*contract.Edge
		for _, list := range in.Edges {
			for i := range list {
				e := &list[i]
				// A wrapper's own calls of another one register nothing.
				if e.Kind == "calls" && wrappers[e.Target] != "" && wrappers[e.Source] == "" {
					calls = append(calls, e)
				}
			}
		}
		for _, e := range calls {
			for _, v := range e.Evidence {
				add(wrappers[e.Target], v.File, v.Span)
			}
		}
	}
	diags := fewRoutes(in, out)
	files := make([]string, 0, len(out))
	for f, u := range out {
		files = append(files, f)
		for _, lines := range u.Sites {
			sort.Ints(lines)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		n, m := out[f].Count(func(string) bool { return true })
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: f, Severity: "info", Code: CodeUnlisted, Message: UnlistedText(f, n, m)})
	}
	return diags, out
}

// CodeFewRoutes is the info diagnostic of a file that makes an app or router
// of a framework whose routes are read, in a package with at most one route.
const CodeFewRoutes = "server_with_few_routes"

type serverMaker struct {
	name, module string
	manifests    []string
	call         *regexp.Regexp
}

// serverMakers find the code that makes an app or router, by framework: the
// module that is imported and the call.
var serverMakers = []serverMaker{
	{"Express", "npm:express", []string{"package.json"}, regexp.MustCompile(`\bexpress\s*\(\s*\)|\brequire\s*\(\s*["']express["']\s*\)\s*\(\s*\)|(?:\bexpress\.|\bnew\s+|=\s*)Router\s*\(`)},
	{"FastAPI", "pypi:fastapi", []string{"pyproject.toml", "requirements.txt"}, regexp.MustCompile(`\b(?:FastAPI|APIRouter)\s*\(`)},
	{"chi", "go:github.com/go-chi/chi/v5", []string{"go.mod"}, regexp.MustCompile(`\bchi\.NewRouter\s*\(`)},
	{"Gin", "go:github.com/gin-gonic/gin", []string{"go.mod"}, regexp.MustCompile(`\bgin\.(?:New|Default)\s*\(`)},
	{"Echo", "go:github.com/labstack/echo/v4", []string{"go.mod"}, regexp.MustCompile(`\becho\.New\s*\(`)},
	{"gorilla/mux", "go:github.com/gorilla/mux", []string{"go.mod"}, regexp.MustCompile(`\bmux\.NewRouter\s*\(`)},
	{"axum", "cargo:axum", []string{"Cargo.toml"}, regexp.MustCompile(`\bRouter\s*(?:::\s*<[^>]*>)?\s*::\s*new\s*\(`)},
}

// fewRoutes is row UR-7: each file that makes an app or router in a package
// with at most one route, unless the calls counted above explain it.
func fewRoutes(in UnlistedInput, unlisted map[string]Unlisted) []contract.Diagnostic {
	imports := map[string]map[string]bool{}
	for _, list := range in.Edges {
		for i := range list {
			e := &list[i]
			if e.Kind != "imports" || !strings.HasPrefix(e.Target, "external:") {
				continue
			}
			_, _, module, err := contract.ParseIdentity(e.Target)
			if err != nil || !slices.ContainsFunc(serverMakers, func(m serverMaker) bool { return m.module == module }) {
				continue
			}
			if _, file, _, err := contract.ParseIdentity(e.Source); err == nil {
				if imports[module] == nil {
					imports[module] = map[string]bool{}
				}
				imports[module][file] = true
			}
		}
	}
	var out []contract.Diagnostic
	for _, m := range serverMakers {
		// The package of a file is the folder of the nearest manifest.
		folder := func(file string) string {
			for dir := path.Dir(file); ; dir = path.Dir(dir) {
				if dir == "." || slices.ContainsFunc(m.manifests, func(name string) bool { _, ok := in.Sources[path.Join(dir, name)]; return ok }) {
					return dir
				}
			}
		}
		makers := map[string][]string{}
		for file := range imports[m.module] {
			if testscope.Classify(file, in.Tests) != testscope.Test && m.call.Match(in.Sources[file]) {
				makers[folder(file)] = append(makers[folder(file)], file)
			}
		}
		if len(makers) == 0 {
			continue
		}
		routes, explained := map[string]int{}, map[string]bool{}
		for _, n := range in.Nodes {
			if n.Kind == "route" && testscope.Classify(n.File, in.Tests) != testscope.Test {
				routes[folder(n.File)]++
			}
		}
		for wrapper, u := range unlisted {
			explained[folder(wrapper)] = true
			for file := range u.Sites {
				explained[folder(file)] = true
			}
		}
		for dir, files := range makers {
			if routes[dir] > 1 || explained[dir] {
				continue
			}
			tagUnlisted("UR-7")
			sort.Strings(files)
			found := "no routes"
			if routes[dir] == 1 {
				found = "only 1 route"
			}
			for _, file := range files {
				out = append(out, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: CodeFewRoutes, Message: fmt.Sprintf("%s server created here, %s found in its package", m.name, found)})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// Count is the number of registrations and of files that keep accepts.
func (u Unlisted) Count(keep func(file string) bool) (places, files int) {
	for f, lines := range u.Sites {
		if keep(f) {
			places, files = places+len(lines), files+1
		}
	}
	return places, files
}

// UnlistedText is the sentence about one file.
func UnlistedText(file string, places, files int) string {
	call, in := "calls", "files"
	if places == 1 {
		call = "call"
	}
	if files == 1 {
		in = "file"
	}
	return fmt.Sprintf("%s registers routes for %s %s in %d %s.", file, grouped(places), call, files, in)
}

// grouped writes 1573 as 1,573.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// UnlistedValue is the attribute's value: plain JSON values, so a stored and a
// freshly built node compare equal.
func UnlistedValue(u Unlisted) map[string]any {
	sites := map[string]any{}
	for f, lines := range u.Sites {
		list := make([]any, len(lines))
		for i, l := range lines {
			list[i] = l
		}
		sites[f] = list
	}
	return map[string]any{"sites": sites}
}

// ReadUnlisted reads a stored attribute value.
func ReadUnlisted(v any) (Unlisted, bool) {
	m, _ := v.(map[string]any)
	sites, _ := m["sites"].(map[string]any)
	if len(sites) == 0 {
		return Unlisted{}, false
	}
	out := Unlisted{map[string][]int{}}
	for f, list := range sites {
		lines, _ := list.([]any)
		for _, l := range lines {
			switch n := l.(type) {
			case float64:
				out.Sites[f] = append(out.Sites[f], int(n))
			case int:
				out.Sites[f] = append(out.Sites[f], n)
			case interface{ Int64() (int64, error) }:
				if k, err := n.Int64(); err == nil {
					out.Sites[f] = append(out.Sites[f], int(k))
				}
			}
		}
	}
	return out, true
}

// Go.

// goRegistrations are the methods with which the Go routers register a path
// and its handler. Handle and HandleFunc are those of net/http as well.
var goRegistrations = map[string]bool{"Get": true, "Post": true, "Put": true, "Patch": true, "Delete": true, "Head": true, "Options": true, "Connect": true, "Trace": true, "Any": true, "All": true,
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true, "ANY": true,
	"Handle": true, "HandleFunc": true, "Method": true, "MethodFunc": true}

// goRouterModules are the packages whose routers have these methods.
var goRouterModules = []string{"github.com/go-chi/chi", "github.com/gin-gonic/gin", "github.com/labstack/echo", "github.com/gorilla/mux", "github.com/gofiber/fiber", "github.com/julienschmidt/httprouter"}

// goFunction is a declared function that is given a handler.
type goFunction struct {
	file, name string
	body       *ast.BlockStmt
	// path and handler are the names that hold a path and a handler: a
	// parameter, what is made of one, and the fields of the receiver.
	path, handler map[string]bool
	receiver      string
}

// goRegistrars are the functions of the repository that register the path they
// are given (rows UR-1 and UR-2), by identity, with their file.
func goRegistrars(files map[string]facts.Facts, sources map[string][]byte) map[string]string {
	// Only a package with a file that imports a router can hold one.
	folders := map[string]bool{}
	imports := map[string]string{} // file: "router", "http" or ""
	for _, f := range facts.Paths(files) {
		for _, i := range files[f].Imports {
			switch {
			case slices.ContainsFunc(goRouterModules, func(m string) bool { return i.Module == m || strings.HasPrefix(i.Module, m+"/") }):
				imports[f] = "router"
			case i.Module == "net/http" && imports[f] == "":
				imports[f] = "http"
			}
		}
		if imports[f] != "" && (imports[f] == "router" || bytes.Contains(sources[f], []byte(".Handle"))) {
			folders[path.Dir(f)] = true
		}
	}
	out := map[string]string{}
	byFolder := map[string][]goFunction{}
	for _, f := range facts.Paths(files) {
		if folders[path.Dir(f)] && !strings.HasSuffix(f, "_test.go") {
			byFolder[path.Dir(f)] = append(byFolder[path.Dir(f)], goFunctions(f, sources[f])...)
		}
	}
	for _, list := range byFolder {
		found := map[string]bool{} // by the name behind the type
		for again := true; again; {
			again = false
			for _, fn := range list {
				id := goFunctionID(fn)
				if out[id] != "" {
					continue
				}
				row := fn.registers(imports[fn.file], found)
				if row == "" {
					continue
				}
				tagUnlisted(row)
				out[id] = fn.file
				found[fn.name[strings.LastIndex(fn.name, ".")+1:]] = true
				again = true
			}
		}
	}
	return out
}

func goFunctionID(fn goFunction) string {
	kind := "function"
	if strings.Contains(fn.name, ".") {
		kind = "method"
	}
	return facts.ID(kind, fn.file, fn.name)
}

// goFunctions are the file's functions with a parameter that takes a handler.
func goFunctions(file string, source []byte) []goFunction {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.SkipObjectResolution)
	if parsed == nil || err != nil && len(parsed.Decls) == 0 {
		return nil
	}
	var out []goFunction
	for _, d := range parsed.Decls {
		decl, ok := d.(*ast.FuncDecl)
		if !ok || decl.Body == nil {
			continue
		}
		fn := goFunction{file: file, name: decl.Name.Name, body: decl.Body, path: map[string]bool{}, handler: map[string]bool{}}
		if decl.Recv != nil && len(decl.Recv.List) == 1 {
			field := decl.Recv.List[0]
			t := field.Type
			for {
				switch x := t.(type) {
				case *ast.StarExpr:
					t = x.X
					continue
				case *ast.IndexExpr:
					t = x.X
					continue
				}
				break
			}
			if id, ok := t.(*ast.Ident); ok {
				fn.name = id.Name + "." + fn.name
			}
			if len(field.Names) == 1 {
				fn.receiver = field.Names[0].Name
			}
		}
		for _, p := range decl.Type.Params.List {
			for _, name := range p.Names {
				switch {
				case goHandlerType(p.Type):
					fn.handler[name.Name] = true
				case goString(p.Type):
					fn.path[name.Name] = true
				}
			}
		}
		if len(fn.handler) == 0 || len(fn.path) == 0 && fn.receiver == "" {
			continue
		}
		fn.spread()
		out = append(out, fn)
	}
	return out
}

func goString(t ast.Expr) bool {
	id, ok := t.(*ast.Ident)
	return ok && id.Name == "string"
}

// goHandlerType accepts a function, a type with Handler in its name and a
// variadic list of any value.
func goHandlerType(t ast.Expr) bool {
	switch x := t.(type) {
	case *ast.FuncType:
		return true
	case *ast.Ident:
		return strings.HasSuffix(x.Name, "Handler") || strings.HasSuffix(x.Name, "HandlerFunc")
	case *ast.SelectorExpr:
		return goHandlerType(x.Sel)
	case *ast.ArrayType:
		return goHandlerType(x.Elt)
	case *ast.Ellipsis:
		if id, ok := x.Elt.(*ast.Ident); ok && id.Name == "any" {
			return true
		}
		if i, ok := x.Elt.(*ast.InterfaceType); ok && i.Methods.NumFields() == 0 {
			return true
		}
		return goHandlerType(x.Elt)
	}
	return false
}

// spread adds the local names that are made of a path or a handler.
func (fn goFunction) spread() {
	for again := true; again; {
		again = false
		mark := func(left []ast.Expr, right ...ast.Expr) {
			for _, set := range []map[string]bool{fn.path, fn.handler} {
				if !slices.ContainsFunc(right, func(e ast.Expr) bool { return fn.holds(e, set) }) {
					continue
				}
				for _, l := range left {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" && !set[id.Name] {
						set[id.Name], again = true, true
					}
				}
			}
		}
		ast.Inspect(fn.body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i := range x.Lhs {
						mark(x.Lhs[i:i+1], x.Rhs[i])
					}
				} else {
					mark(x.Lhs, x.Rhs...)
				}
			case *ast.RangeStmt:
				if x.Value != nil {
					mark([]ast.Expr{x.Value}, x.X)
				}
			}
			return true
		})
	}
}

// holds reports a name of the set in an expression.
func (fn goFunction) holds(e ast.Expr, set map[string]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			// The name of a field or method is no variable.
			found = found || fn.holds(x.X, set)
			return false
		case *ast.Ident:
			found = found || set[x.Name]
		}
		return !found
	})
	return found
}

// field reports a field of the receiver.
func (fn goFunction) field(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && fn.receiver != "" && id.Name == fn.receiver
}

// registers says by which row the function registers what it is given, "" when
// it does not.
func (fn goFunction) registers(imports string, found map[string]bool) string {
	row := ""
	ast.Inspect(fn.body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || row != "" || len(call.Args) < 2 {
			return row == ""
		}
		name, qualified := "", true
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			name = f.Sel.Name
			if id, ok := f.X.(*ast.Ident); ok && id.Name == "http" && imports != "" && (name == "Handle" || name == "HandleFunc") {
				qualified = false // the default mux
			}
		case *ast.Ident:
			name = f.Name
		default:
			return true
		}
		own := found[name]
		router := imports == "router" && goRegistrations[name] || imports == "http" && (name == "Handle" || name == "HandleFunc")
		if !own && (!router || qualified && isIdent(call.Fun)) {
			return true
		}
		handler := call.Args[len(call.Args)-1]
		if !fn.holds(handler, fn.handler) {
			return true
		}
		for _, a := range call.Args[:len(call.Args)-1] {
			switch {
			case !fn.holds(a, fn.path) && !(own && fn.field(a)):
			case own:
				row = "UR-2"
			default:
				row = "UR-1"
			}
		}
		return row == ""
	})
	return row
}

func isIdent(e ast.Expr) bool {
	_, ok := e.(*ast.Ident)
	return ok
}

// Scripts.

var scriptRegistrations = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true, "all": true}

// serverPackages are the npm packages whose apps and routers have these
// methods.
var serverPackages = map[string]bool{"express": true, "express-promise-router": true, "koa-router": true, "@koa/router": true, "fastify": true, "hono": true, "restify": true, "polka": true, "elysia": true, "find-my-way": true, "router": true}

// routerName are the parameters and members that are taken for a router when
// a path and a handler are given to them.
var routerName = regexp.MustCompile(`^(?:app|router|server|fastify|\w*(?:App|Router|Server))$`)

// scriptRegistrars hands each registration on a router that no reader follows
// to add (rows UR-3 and UR-4) and returns the functions that register the path
// they are given (row UR-5), by identity, with their file.
func scriptRegistrars(in UnlistedInput, add func(wrapper, file string, at contract.Span)) map[string]string {
	out := map[string]string{}
	server := map[string]bool{}
	for f, x := range in.Scripts {
		for _, list := range [][]facts.Import{x.Imports, requiresOf(x)} {
			for _, i := range list {
				server[f] = server[f] || serverPackages[i.Module] && !i.TypeOnly
			}
		}
		if !server[f] && x.Actions != nil {
			for _, m := range x.Actions.Loads {
				server[f] = server[f] || serverPackages[m]
			}
		}
	}
	for _, file := range facts.Paths(in.Scripts) {
		data := in.Scripts[file].Routes
		if data == nil {
			continue
		}
		s := scriptCalls{file: file, data: data, server: server, in: in}
		for _, c := range data.Calls {
			if !scriptRegistrations[c.Method] {
				continue
			}
			args, pattern := c.Args, c.Pattern
			if pattern == nil {
				if len(args) < 2 {
					continue
				}
				pattern, args = &args[0], args[1:]
			}
			if len(args) == 0 || !handlerLike(args[len(args)-1]) {
				tagUnlisted("UR-D")
				continue
			}
			switch {
			case pattern.Kind == "literal" && strings.HasPrefix(pattern.Name, "/"):
				if wrapper, row := s.maker(c); wrapper != "" {
					tagUnlisted(row)
					add(wrapper, file, c.Span)
				}
			case pattern.Kind == "identifier" && c.Owner != "" && s.parameter(c.Scope, pattern.Name) && (server[file] || s.routerLike(c)):
				if kind, _, _, _ := contract.ParseIdentity(c.Owner); kind == "function" || kind == "method" {
					tagUnlisted("UR-5")
					out[c.Owner] = file
				}
			}
		}
	}
	return out
}

func requiresOf(f facts.Facts) []facts.Import {
	if f.TypeScript == nil {
		return nil
	}
	return f.TypeScript.Requires
}

// handlerLike accepts what a handler can be: a function, a name, a member or
// what a call returns. An object, a list and a text are the options or the
// body of a request.
func handlerLike(e facts.RouteExpr) bool {
	switch e.Kind {
	case "arrow_function", "function_expression", "identifier", "member_expression", "call_expression":
		return e.Name != "undefined" && e.Name != "null"
	}
	return false
}

type scriptCalls struct {
	file   string
	data   *facts.RouteFacts
	server map[string]bool
	in     UnlistedInput
}

// binding is the declaration of a name and its scope; a parameter has none of
// its own.
func (s scriptCalls) binding(scope int, name string) (b facts.RouteBinding, parameter, ok bool) {
	for scope >= 0 && scope < len(s.data.Scopes) {
		at := s.data.Scopes[scope]
		if slices.ContainsFunc(at.Params, func(p facts.RouteParam) bool { return p.Name == name }) {
			return facts.RouteBinding{}, true, true
		}
		if b, ok := at.Bindings[name]; ok {
			return b, false, true
		}
		scope = at.Parent
	}
	return b, false, false
}

func (s scriptCalls) parameter(scope int, name string) bool {
	_, parameter, _ := s.binding(scope, name)
	return parameter
}

// routerLike reports a receiver that is a parameter or member with the name of
// a router.
func (s scriptCalls) routerLike(c facts.RouteCall) bool {
	r := c.Receiver
	switch r.Kind {
	case "identifier":
		return routerName.MatchString(r.Name) && s.parameter(c.Scope, r.Name)
	case "member_expression":
		return r.Object != nil && r.Object.Kind == "this" && routerName.MatchString(r.Name) && s.server[s.file]
	}
	return false
}

// maker is the file whose code makes the router of a registration, with the
// row that says so; "" for a receiver that may be anything else, such as a
// cache or an HTTP client.
func (s scriptCalls) maker(c facts.RouteCall) (file, row string) {
	if s.routerLike(c) {
		return s.file, "UR-4"
	}
	if c.Receiver.Kind != "identifier" {
		return "", ""
	}
	b, parameter, ok := s.binding(c.Scope, c.Receiver.Name)
	if !ok || parameter || b.Module != "" {
		return "", ""
	}
	made := b.Value
	if made.Kind == "await_expression" && made.Object != nil {
		made = *made.Object
	}
	if made.Kind != "call_expression" || made.Object == nil {
		return "", ""
	}
	// The function that makes it: a name, or a member of one.
	callee := *made.Object
	for callee.Kind == "member_expression" && callee.Object != nil {
		callee = *callee.Object
	}
	if spec, ok := requiredModule(callee); ok {
		return s.serverModule(spec)
	}
	if callee.Kind != "identifier" {
		return "", ""
	}
	from, parameter, ok := s.binding(c.Scope, callee.Name)
	switch {
	case !ok || parameter:
		return "", ""
	case from.Module != "":
		return s.serverModule(from.Module)
	}
	if spec, ok := requiredModule(from.Value); ok {
		return s.serverModule(spec)
	}
	if from.Value.Kind == "function" && s.server[s.file] {
		return s.file, "UR-3"
	}
	return "", ""
}

// requiredModule is the text of require("m").
func requiredModule(e facts.RouteExpr) (string, bool) {
	if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "identifier" || e.Object.Name != "require" || len(e.Args) != 1 || e.Args[0].Kind != "literal" {
		return "", false
	}
	return e.Args[0].Name, true
}

// serverModule is the file behind a relative module that loads a server
// package, or this file for Express itself.
func (s scriptCalls) serverModule(spec string) (file, row string) {
	if spec == "express" || spec == "express-promise-router" {
		return s.file, "UR-3"
	}
	if !strings.HasPrefix(spec, ".") {
		return "", ""
	}
	base := path.Join(path.Dir(s.file), spec)
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".js"), ".mjs")
	for _, name := range []string{base, stem + ".ts", stem + ".tsx", base + ".js", base + ".mjs", base + ".cjs", base + ".mts", base + ".cts", base + "/index.ts", base + "/index.js"} {
		if _, ok := s.in.Scripts[name]; ok && s.in.Scripts[name].Routes != nil {
			if s.server[name] {
				return name, "UR-3"
			}
			return "", ""
		}
	}
	return "", ""
}
