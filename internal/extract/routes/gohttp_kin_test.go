package routes

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// goClaims are the full paths the linker states for Go sources.
func goClaims(t *testing.T, files map[string]string) []string {
	t.Helper()
	nodes, _, _ := goLink(t, files, nil)
	var out []string
	for _, n := range nodes {
		if ps, ok := n.Attributes["paths"].([]goPathEntry); ok {
			for _, p := range ps {
				text := p.Template
				if hasName(p.Assumptions, goModuleCopyAssumption) >= 0 {
					text += " " + goModuleCopyAssumption
				}
				out = append(out, text)
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestGoFieldStoreReach checks which stores of an owner without a stated type
// row GR-F1 counts (T126 review 4, X1-X6): each program gives s.R the router
// of s.Q, so "/a/x" would be wrong. The same program without the store keeps
// the path.
func TestGoFieldStoreReach(t *testing.T) {
	const module = "module example.com/kin\n\ngo 1.24\n"
	const head = "package srv\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/gorilla/mux\"\nIMPORTS)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\ntype S struct{ R, Q *mux.Router }\n\n"
	const serve = "func Serve() error {\n\troot := mux.NewRouter()\n\ta, b := root.PathPrefix(\"/a\").Subrouter(), root.PathPrefix(\"/b\").Subrouter()\n\ts, o := &S{}, &S{}\n\ts.R = a\n\ts.Q = b\n\to.R = b\n\to.Q = a\n\tturn(s, *o)\n\ts.R.HandleFunc(\"/x\", h)\n\treturn http.ListenAndServe(\":8080\", root)\n}\n\n"
	program := func(imports, turn string) string {
		for _, i := range strings.Fields(imports) {
			imports = strings.Replace(imports, i, "\t\""+i+"\"\n", 1)
		}
		return strings.Replace(head, "IMPORTS", imports, 1) + serve + turn
	}
	const box = "package util\n\ntype Box[T any] struct{ Items []*T }\n\nfunc (b *Box[T]) top() *T { return b.Items[0] }\n\nfunc (b *Box[T]) Set(v T) {\n\tSTORE\n}\n"
	const setBox = "func turn(s *S, v S) { (&util.Box[S]{Items: []*S{s}}).Set(v) }\n"
	const util = "example.com/kin/util"
	for _, c := range []struct {
		name string
		// files are added to srv/serve.go, which holds program(imports, turn).
		imports, turn string
		files         map[string]string
		// store is the text the control replaces by without.
		store, without string
	}{
		{"X1 anonymous twin", util, "func turn(s *S, v S) { util.Set((*struct{ R, Q *mux.Router })(s)) }\n",
			map[string]string{"util/util.go": "package util\n\nimport \"github.com/gorilla/mux\"\n\nfunc Set(t *struct{ R, Q *mux.Router }) { t.R, t.Q = t.Q, t.R }\n"}, "t.R, t.Q = t.Q, t.R", "_ = t"},
		{"X1 named twin", util, "func turn(s *S, v S) { util.Set((*util.T)(s)) }\n",
			map[string]string{"util/util.go": "package util\n\nimport \"github.com/gorilla/mux\"\n\ntype T struct{ R, Q *mux.Router }\n\nfunc id(t *T) *T { return t }\n\nfunc Set(t *T) {\n\tu := id(t)\n\tu.R, u.Q = u.Q, u.R\n}\n"}, "u.R, u.Q = u.Q, u.R", "_ = u"},
		{"X2 result", util, setBox, map[string]string{"util/util.go": strings.Replace(box, "STORE", "*b.top() = v", 1)}, "*b.top() = v", "_ = v"},
		{"X2 variable", util, setBox, map[string]string{"util/util.go": strings.Replace(box, "STORE", "p := b.top()\n\t*p = v", 1)}, "*p = v", "_ = p"},
		{"X2 element", util, setBox, map[string]string{"util/util.go": strings.Replace(box, "STORE", "*b.Items[0] = v", 1)}, "*b.Items[0] = v", "_ = v"},
		{"X2 range", util, setBox, map[string]string{"util/util.go": strings.Replace(box, "STORE", "for _, p := range b.Items {\n\t\t*p = v\n\t}", 1)}, "*p = v", "_ = p"},
		{"X3 local wrapper", "", "func turn(s *S, v S) {\n\ttype w struct {\n\t\t*S\n\t\tN int\n\t}\n\tx := &w{S: s}\n\t*x.S = v\n}\n", nil, "*x.S = v", "_ = x"},
		{"X3 anonymous wrapper", "", "func turn(s *S, v S) {\n\tx := struct {\n\t\t*S\n\t\tN int\n\t}{S: s}\n\t*x.S = v\n}\n", nil, "*x.S = v", "_ = x"},
		{"X4 outside type", "database/sql", "func turn(s *S, v S) {\n\tx := sql.Null[*S]{V: s}\n\t*x.V = v\n}\n", nil, "*x.V = v", "_ = x"},
		{"X4 outside type, a field of the same name", "database/sql", "type other struct{ V *int }\n\nfunc turn(s *S, v S) {\n\tx := sql.Null[*S]{V: s}\n\t*x.V = v\n}\n", nil, "*x.V = v", "_ = x"},
		{"X4 inferred type argument", "example.com/outside/box", "func turn(s *S, v S) {\n\tx := box.New(s)\n\t*x.Held = v\n}\n", nil, "*x.Held = v", "_ = x"},
		{"X4 inferred type argument, a field of the same name", "example.com/outside/box", "type other struct{ Held *int }\n\nfunc turn(s *S, v S) {\n\tx, _ := box.New(s)\n\ty := x.Self()\n\t*y.Held = v\n}\n", nil, "*y.Held = v", "_ = y"},
		{"X4 stated type argument of a function", "example.com/outside/box", "type other struct{ Held *int }\n\nfunc turn(s *S, v S) {\n\ty := box.New[S](s)\n\t*y.Held = v\n}\n", nil, "*y.Held = v", "_ = y"},
		{"X4 generic alias", "", "type Ptr[T any] = *T\n\ntype holder struct{ F Ptr[S] }\n\nfunc hold(s *S) *holder { return &holder{F: s} }\n\nfunc turn(s *S, v S) {\n\tx := hold(s)\n\t*x.F = v\n}\n", nil, "*x.F = v", "_ = x"},
		{"X5 type parameter named as the struct", "", "type T = S\n\nfunc turn(s *S, v S) { set(s) }\n",
			map[string]string{"srv/set.go": "package srv\n\nfunc least[T int | string](a, b T) T {\n\tif a < b {\n\t\treturn a\n\t}\n\treturn b\n}\n\nfunc set(s *T) { *s = T{s.Q, s.R} }\n"}, "*s = T{s.Q, s.R}", "_ = s"},
	} {
		files := map[string]string{"go.mod": module, "srv/serve.go": program(c.imports, c.turn)}
		maps.Copy(files, c.files)
		if got := goClaims(t, files); len(got) != 0 {
			t.Errorf("%s: claims %v, want none", c.name, got)
		}
		found := false
		for name, text := range files {
			found = found || strings.Contains(text, c.store)
			files[name] = strings.Replace(text, c.store, c.without, 1)
		}
		if !found {
			t.Fatalf("%s: no store %q", c.name, c.store)
		}
		if got := goClaims(t, files); !slices.Equal(got, []string{"/a/x"}) {
			t.Errorf("%s without the store: claims %v, want /a/x", c.name, got)
		}
	}

	// X6: the application imports the library by a path its go.mod replaces.
	replaced := map[string]string{
		"lib/go.mod":       "module example.com/lib\n\ngo 1.24\n",
		"lib/srv/serve.go": strings.Replace(program("", "var turn = func(s *S, v S) {}\n"), "turn(s, *o)", "Turn(s)", 1) + "var Turn = func(s *S) {}\n",
		"app/go.mod":       "module example.com/app\n\ngo 1.24\n\nrequire example.com/fork v0.1.0\n\nreplace example.com/fork => ../lib\n",
		"app/main.go":      "package main\n\nimport \"example.com/fork/srv\"\n\nfunc set(s *srv.S) { s.R, s.Q = s.Q, s.R }\n\nfunc main() {\n\tsrv.Turn = set\n\t_ = srv.Serve()\n}\n",
	}
	if got := goClaims(t, replaced); len(got) != 0 {
		t.Errorf("X6: claims %v, want none", got)
	}
	replaced["app/main.go"] = strings.Replace(replaced["app/main.go"], "s.R, s.Q = s.Q, s.R", "_ = s", 1)
	if got := goClaims(t, replaced); !slices.Equal(got, []string{"/a/x"}) {
		t.Errorf("X6 without the store: claims %v, want /a/x", got)
	}

	// A twin in a module no package links with the struct's writes nothing.
	files := map[string]string{"go.mod": module, "srv/serve.go": program("", "func turn(s *S, v S) {}\n"),
		"apart/go.mod": "module example.com/apart\n\ngo 1.24\n",
		"apart/a.go":   "package apart\n\nimport \"github.com/gorilla/mux\"\n\ntype T struct{ R, Q *mux.Router }\n\nfunc id(t *T) *T { return t }\n\nfunc Set(t *T) {\n\tu := id(t)\n\tu.R, u.Q = u.Q, u.R\n}\n"}
	if got := goClaims(t, files); !slices.Equal(got, []string{"/a/x"}) {
		t.Errorf("unlinked twin: claims %v, want /a/x", got)
	}
}

// TestGoUnnamedLiteral checks which unkeyed literals of an unnamed struct type
// row GR-F1 counts as a store (T150): one with the struct's own fields in their
// order, whatever embeds the struct. The program's router is s.R's, "/a".
func TestGoUnnamedLiteral(t *testing.T) {
	const program = "package main\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/gorilla/mux\"\n)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\ntype S struct{ R, Q *mux.Router }\n\ntype wrapper struct{ *S }\n\nfunc (s *S) serve() { s.R.HandleFunc(\"/x\", h) }\n\nfunc main() {\n\troot := mux.NewRouter()\n\ts := &S{}\n\ts.R = root.PathPrefix(\"/a\").Subrouter()\n\ts.serve()\n\tother()\n\thttp.ListenAndServe(\":8080\", root)\n}\n\nMORE\n"
	for _, c := range []struct {
		name, more string
		want       []string
	}{
		{"none", "func other() {}", []string{"/a/x"}},
		{"other fields", "func other() {\n\tfor _, e := range []struct {\n\t\tName string\n\t\tR    any\n\t}{{\"a\", root()}} {\n\t\t_ = e\n\t}\n}\n\nfunc root() any { return nil }", []string{"/a/x"}},
		{"the same names in another order", "func other() { _ = struct{ Q, R *mux.Router }{find(), find()} }\n\nfunc find() *mux.Router { return nil }", []string{"/a/x"}},
		{"the struct's fields", "func other() { _ = S(struct{ R, Q *mux.Router }{find(), find()}) }\n\nfunc find() *mux.Router { return nil }", nil},
		{"a defined type's fields", "type T S\n\nfunc other() { _ = T(struct{ R, Q *mux.Router }{find(), find()}) }\n\nfunc find() *mux.Router { return nil }", nil},
	} {
		files := map[string]string{"go.mod": "module example.com/kin\n\ngo 1.24\n", "main.go": strings.Replace(program, "MORE", c.more, 1)}
		if got := goClaims(t, files); !slices.Equal(got, c.want) {
			t.Errorf("%s: claims %v, want %v", c.name, got, c.want)
		}
	}
}

// TestGoConstantVariants checks the conditions of rows GR-P1 and GR-P3
// (T126 review 4, Y1-Y4): the prefix constant is "/a" in the copy read, and
// another build gives another value.
func TestGoConstantVariants(t *testing.T) {
	const serve = "package PKG\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/gorilla/mux\"\n\n\t\"example.com/shared/paths\"\n)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\nfunc Serve() error {\n\troot := mux.NewRouter()\n\troot.PathPrefix(paths.Base).Subrouter().HandleFunc(\"/x\", h)\n\troot.HandleFunc(paths.Base+\"/health\", h)\n\treturn http.ListenAndServe(\":8080\", root)\n}\n"
	main := strings.Replace(serve, "PKG", "main", 1) + "\nfunc main() { _ = Serve() }\n"
	library := strings.Replace(serve, "PKG", "routes", 1)
	const app = "module example.com/app\n\ngo 1.24\n\nrequire example.com/shared v0.1.0\n\n"
	const plain = "package paths\n\nconst Base = \"/a\"\n"
	shared := func(more map[string]string) map[string]string {
		out := map[string]string{
			"shared/go.mod": "module example.com/shared\n\ngo 1.24\n", "shared/paths/a.go": plain,
			"fork/go.mod": "module example.com/shared\n\ngo 1.24\n", "fork/paths/a.go": strings.Replace(plain, "/a", "/b", 1),
		}
		maps.Copy(out, more)
		return out
	}
	one := func(more map[string]string) map[string]string {
		out := shared(more)
		delete(out, "fork/go.mod")
		delete(out, "fork/paths/a.go")
		return out
	}
	replace := app + "replace example.com/shared => ../shared\n"
	fact := []string{"/a/health", "/a/x"}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"one constant", one(map[string]string{"app/go.mod": replace, "app/main.go": main}), fact},
		{"Y1 a variable", one(map[string]string{"app/go.mod": replace, "app/main.go": main, "shared/paths/b.go": "//go:build !enterprise\n\npackage paths\n\nvar Base = \"/b\"\n"}), nil},
		{"Y1 a conversion", one(map[string]string{"app/go.mod": replace, "app/main.go": main, "shared/paths/b.go": "//go:build !enterprise\n\npackage paths\n\nconst Base = string(\"/b\")\n"}), nil},
		{"Y1 another name's variable", one(map[string]string{"app/go.mod": replace, "app/main.go": main, "shared/paths/b.go": "package paths\n\nvar Other = \"/b\"\n"}), fact},
		{"Y1 own module", map[string]string{"go.mod": "module example.com/shared\n\ngo 1.24\n", "main.go": main, "paths/a.go": plain, "paths/b.go": "//go:build !enterprise\n\npackage paths\n\nvar Base = \"/b\"\n"}, nil},
		{"Y1 own package", map[string]string{"go.mod": "module example.com/own\n\ngo 1.24\n",
			"main.go": strings.NewReplacer("\n\t\"example.com/shared/paths\"\n", "", "paths.Base", "base").Replace(main), "a.go": "package main\n\nconst base = \"/a\"\n", "b.go": "//go:build !enterprise\n\npackage main\n\nvar base = \"/b\"\n"}, nil},
		{"Y3 a workspace library no program holds", one(map[string]string{"go.work": "go 1.24\n\nuse (\n\t./lib\n\t./shared\n)\n",
			"lib/go.mod": strings.Replace(app, "/app", "/lib", 1), "lib/routes/routes.go": library}), []string{"/a/health GR-V10", "/a/x GR-V10"}},
		{"Y3 a workspace program", one(map[string]string{"go.work": "go 1.24\n\nuse (\n\t./app\n\t./shared\n)\n", "app/go.mod": app, "app/main.go": main}), fact},
	} {
		if got := goClaims(t, c.files); !slices.Equal(got, c.want) {
			t.Errorf("%s: claims %v, want %v", c.name, got, c.want)
		}
	}

	// Y4: a second program reaches the library by a path its go.mod replaces
	// and builds the constants' module from another place.
	two := one(map[string]string{
		"lib/go.mod":           strings.Replace(replace, "/app", "/lib", 1),
		"lib/routes/routes.go": library,
		"lib/cmd/main.go":      "package main\n\nimport \"example.com/lib/routes\"\n\nfunc main() { _ = routes.Serve() }\n",
	})
	if got := goClaims(t, two); !slices.Equal(got, fact) {
		t.Errorf("Y4 one program: claims %v, want %v", got, fact)
	}
	two["app/go.mod"] = "module example.com/app\n\ngo 1.24\n\nrequire (\n\texample.com/fork v0.1.0\n\texample.com/shared v0.1.0\n)\n\nreplace example.com/fork => ../lib\n\nreplace example.com/shared => ../other\n"
	two["app/main.go"] = "package main\n\nimport \"example.com/fork/routes\"\n\nfunc main() { _ = routes.Serve() }\n"
	if got := goClaims(t, two); len(got) != 0 {
		t.Errorf("Y4 two programs: claims %v, want none", got)
	}
}
