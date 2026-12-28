package outboundgo

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestJoinPathOracle checks the join of url.JoinPath below a base the
// evaluator does not read (row OB-GO4) against net/url itself: for every
// base path and element list of the table, the path net/url gives is the
// base's cleaned path followed by the pass's template, and a refused
// element list is one where an element could climb into the base.
func TestJoinPathOracle(t *testing.T) {
	bases := []string{"", "/", "/api", "/api/", "/a/b", "/a/b/"}
	elems := [][]string{{"v2", "items"}, {"/v2/", "items/"}, {"v2//items"}, {"x/"}, {""}, {"a", "", "b"}, {"..", "x"}, {"./x"}, {"v2", "gvholeqq", "y"}}
	l := &linker{}
	for _, el := range elems {
		args := []facts.GoOutExpr{{Kind: facts.GoOutOther, Text: "base"}}
		for _, e := range el {
			args = append(args, facts.GoOutExpr{Kind: facts.GoOutString, Value: e})
		}
		ev := l.newEvaluator()
		segs, ok := ev.joinPath(scope{}, facts.GoOutExpr{Kind: facts.GoOutCall, Args: args})
		climbs := false
		for _, e := range el {
			for _, p := range strings.Split(e, "/") {
				climbs = climbs || p == "." || p == ".."
			}
		}
		if climbs {
			if ok {
				t.Errorf("%q: read, want refused", el)
			}
			continue
		}
		if !ok || len(segs) == 0 || segs[0].Kind != SegOther {
			t.Fatalf("%q: %v %v", el, segs, ok)
		}
		suffix := ""
		for _, s := range segs[1:] {
			suffix += s.Text
		}
		for _, b := range bases {
			joined, err := url.JoinPath("http://h"+b, el...)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(joined)
			want := strings.TrimSuffix(path.Clean("/"+b), "/") + suffix
			if suffix == "" {
				// No element: the base's own path, as JoinPath cleans it.
				want = u.Path
			}
			if u.Path != want && !(u.Path == "" && want == "/") {
				t.Errorf("base %q elems %q: net/url %q, pass %q", b, el, u.Path, want)
			}
		}
	}
	// A literal base: the standard library joins, holes restored.
	ev := l.newEvaluator()
	segs, ok := ev.joinPath(scope{}, facts.GoOutExpr{Kind: facts.GoOutCall, Args: []facts.GoOutExpr{
		{Kind: facts.GoOutString, Value: "https://example.org/api/"}, {Kind: facts.GoOutString, Value: "v2"}, {Kind: facts.GoOutOther, Text: "id"}, {Kind: facts.GoOutString, Value: "x/"}}})
	if !ok || len(segs) != 3 || segs[0].Text != "https://example.org/api/v2/" || segs[1].Kind != SegHole || segs[2].Text != "/x/" {
		t.Errorf("literal base: %+v %v", segs, ok)
	}
}

// TestSprintfOracle checks the pass's reading of fmt.Sprintf (row
// OB-GO4) against fmt itself: with every hole replaced by what fmt prints
// for its argument, the segments spell fmt's result; a format with any
// other verb, flag, width or index is refused.
func TestSprintfOracle(t *testing.T) {
	read := []struct {
		format string
		args   []any
	}{
		{"%s/ship/%d", []any{"http://shipping:7000", 42}},
		{"https://api.github.com/repos/%s/%s", []any{"acme", "app"}},
		{"%v/x?q=%d", []any{"http://h", 7}},
		{"100%% %s", []any{"done"}},
		{"/a/%d/b/%d", []any{1, 2}},
		{"plain", nil},
	}
	l := &linker{}
	for _, c := range read {
		args := []facts.GoOutExpr{{Kind: facts.GoOutString, Value: c.format}}
		for _, a := range c.args {
			switch v := a.(type) {
			case string:
				args = append(args, facts.GoOutExpr{Kind: facts.GoOutString, Value: v})
			case int:
				args = append(args, facts.GoOutExpr{Kind: facts.GoOutOther, Text: fmt.Sprint(v)})
			}
		}
		segs, ok := l.newEvaluator().sprintf(scope{}, facts.GoOutExpr{Kind: facts.GoOutCall, Args: args})
		if !ok {
			t.Errorf("%q: refused", c.format)
			continue
		}
		got := ""
		for _, s := range segs {
			if s.Kind == SegLiteral {
				got += s.Text
			} else {
				got += s.Text
			}
		}
		if want := fmt.Sprintf(c.format, c.args...); got != want {
			t.Errorf("%q: pass %q, fmt %q", c.format, got, want)
		}
	}
	for _, format := range []string{"%q", "%5s", "%-s", "%[1]s", "%x", "%.2s", "%s %s", "%", "%+v", "%#v"} {
		args := []facts.GoOutExpr{{Kind: facts.GoOutString, Value: format}, {Kind: facts.GoOutString, Value: "a"}}
		if segs, ok := l.newEvaluator().sprintf(scope{}, facts.GoOutExpr{Kind: facts.GoOutCall, Args: args}); ok {
			t.Errorf("%q: read as %v, want refused", format, segs)
		}
	}
}

// TestReverseProxyOracle checks the join of row OB-GO6 against the
// standard library: NewSingleHostReverseProxy(target).Director gives
// every incoming path of the table the path singleJoiningSlash gives, and
// keeps the query (section 18.7 of the T119 task record (internal)).
func TestReverseProxyOracle(t *testing.T) {
	targets := []string{"http://u:8080", "http://u:8080/", "http://u:8080/base", "http://u:8080/base/"}
	incoming := []string{"/", "/x", "/api/x", "/api/x/"}
	n := 0
	for _, target := range targets {
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		p := httputil.NewSingleHostReverseProxy(u)
		for _, in := range incoming {
			req, err := http.NewRequest(http.MethodGet, "http://gateway"+in+"?q=1", nil)
			if err != nil {
				t.Fatal(err)
			}
			p.Director(req)
			if want := singleJoiningSlash(u.Path, in); req.URL.Path != want || req.URL.RawQuery != "q=1" {
				t.Errorf("%s + %s: library %q (query %q), pass %q", target, in, req.URL.Path, req.URL.RawQuery, want)
			}
			n++
		}
	}
	if n != 16 {
		t.Fatalf("%d cases, want 16", n)
	}
}

// TestGoTypesOracle type-checks the Go fixture with go/types (the
// standard library from source, the fixture's own packages from the
// fixture) and checks every call the pass emits: its site is a call of the
// net/http function or *http.Client method its row names (for OB-GO2, the
// NewRequest site, and a Do of an *http.Client sending it), or of
// httputil.NewSingleHostReverseProxy for OB-GO6. Every other call of a
// net/http request function or *http.Client method in the fixture is one
// the pass leaves to OB-U on purpose (listed here), so recall on the
// fixture is checked too.
func TestGoTypesOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the standard library from source")
	}
	dir := "../../../testdata/fixtures/outbound-go"
	files, sources := loadFixture(t, dir)
	l := run(Input{Files: files, Modules: map[string]string{".": "example.com/outbound"}, Routes: fixtureRoutes(t, files, sources), Resolver: identity.NewResolver(identity.NewModel(nil))})
	fset := token.NewFileSet()
	std := importer.ForCompiler(fset, "source", nil)
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	parsed := map[string]*ast.File{}
	checked := map[string]*types.Package{}
	var imp importerFunc
	imp = func(p string) (*types.Package, error) {
		if pkg, ok := checked[p]; ok {
			return pkg, nil
		}
		if !strings.HasPrefix(p, "example.com/outbound") {
			return std.Import(p)
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, "example.com/outbound"), "/")
		if rel == "" {
			rel = "."
		}
		entries, err := os.ReadDir(filepath.Join(dir, rel))
		if err != nil {
			return nil, err
		}
		var list []*ast.File
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			name := path.Join(rel, e.Name())
			if rel == "." {
				name = e.Name()
			}
			f, err := parser.ParseFile(fset, name, sources[name], 0)
			if err != nil {
				return nil, err
			}
			parsed[name] = f
			list = append(list, f)
		}
		conf := types.Config{Importer: imp}
		pkg, err := conf.Check(p, fset, list, info)
		if err != nil {
			return nil, err
		}
		checked[p] = pkg
		return pkg, nil
	}
	for _, p := range []string{"example.com/outbound", "example.com/outbound/services", "example.com/outbound/proxy", "example.com/outbound/sdk"} {
		if _, err := imp(p); err != nil {
			t.Fatal(err)
		}
	}
	// What go/types says each call site of the fixture calls.
	oracle := map[string]string{}
	for name, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pos := fset.Position(call.Pos())
			key := fmt.Sprintf("%s:%d:%d", name, pos.Line, pos.Column-1)
			if s, ok := info.Selections[sel]; ok && s.Kind() == types.MethodVal {
				if ptr, ok := s.Recv().(*types.Pointer); ok {
					if named, ok := ptr.Elem().(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "Client" {
						oracle[key] = "Client." + sel.Sel.Name
					} else if ok && named.Obj().Pkg() != nil && strings.HasPrefix(named.Obj().Pkg().Path(), "example.com/outbound") {
						// A method of a fixture type: a wrapper's
						// invocation (row OB-GO5).
						oracle[key] = "wrapper:" + named.Obj().Name() + "." + s.Obj().Name()
					}
				}
				return true
			}
			if fn, ok := info.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil && (fn.Pkg().Path() == "net/http" || fn.Pkg().Path() == "net/http/httputil") {
				oracle[key] = path.Base(fn.Pkg().Path()) + "." + fn.Name()
			}
			return true
		})
	}
	emitted := map[string]string{}
	for _, n := range l.nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d:%d", n.File, n.Span.StartLine, n.Span.StartColumn)
		emitted[key] = oracle[key]
		if oracle[key] == "" {
			t.Errorf("%s (%s): go/types names no request at the site", n.Identity, key)
		}
		if w, ok := n.Attributes["wrapper"].(string); ok && w != "" {
			// An invocation of a wrapper: go/types names the wrapper's
			// method at the site.
			if want := "wrapper:" + w[strings.LastIndex(w, "#")+1:]; oracle[key] != want {
				t.Errorf("%s: go/types %q, want %q", n.Identity, oracle[key], want)
			}
			continue
		}
		switch n.Attributes["library"] {
		case "net/http/httputil":
			if oracle[key] != "httputil.NewSingleHostReverseProxy" {
				t.Errorf("%s: go/types %q", n.Identity, oracle[key])
			}
		default:
			switch oracle[key] {
			case "http.Get", "http.Head", "http.Post", "http.PostForm", "http.NewRequest", "http.NewRequestWithContext",
				"Client.Get", "Client.Head", "Client.Post", "Client.PostForm":
			default:
				t.Errorf("%s: go/types %q", n.Identity, oracle[key])
			}
		}
	}
	// Every request site go/types finds is emitted, or a refusal the
	// fixture plants: a request returned (Build), a proxy with another
	// Director, the Do calls themselves and the test file (never read). A
	// request sent through an interface (ThroughDoer) is an unplaced call
	// (client_not_read).
	var missed []string
	for key, callee := range oracle {
		if _, ok := emitted[key]; ok || callee == "Client.Do" || callee == "http.Handle" || callee == "http.StripPrefix" || callee == "http.ListenAndServe" || callee == "http.NewServeMux" {
			continue
		}
		missed = append(missed, key+" "+callee)
	}
	sort.Strings(missed)
	// sdk: generate forwards its path to stream (generate is a wrapper
	// itself; its invocation is the call), and rewrite writes its path
	// parameter (no wrapper: its own request is a dynamic call); replaced
	// and pointed write their URL local through a pointer (T126 review 2,
	// V5: no wrapper either).
	want := []string{"proxy/proxy.go:24:11 httputil.NewSingleHostReverseProxy", "sdk/sdk.go:108:8 wrapper:Client.rewrite", "sdk/sdk.go:146:58 wrapper:Client.replaced", "sdk/sdk.go:165:61 wrapper:Client.pointed", "sdk/sdk.go:62:8 wrapper:Client.stream",
		"services/calls.go:127:8 http.NewRequest"}
	if strings.Join(missed, "\n") != strings.Join(want, "\n") {
		t.Errorf("sites go/types finds and the pass does not read:\n%s\nwant:\n%s", strings.Join(missed, "\n"), strings.Join(want, "\n"))
	}
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(p string) (*types.Package, error) { return f(p) }

// TestURLJoinPathMethodOracle checks the wrapper join of row OB-GO5
// ((*url.URL).JoinPath with one element, below a base the pass does not
// read) against net/url itself on synthetic bases (paths, trailing
// slashes, escaped paths, hosts with ports) and elements: wherever the
// pass reads a path, the path net/url sends (EscapedPath) is the base's
// own path followed by the pass's suffix; an element the pass refuses is
// one whose sent path the suffix would not spell.
func TestURLJoinPathMethodOracle(t *testing.T) {
	bases := []string{"http://h", "http://h/", "http://h:11434", "http://127.0.0.1:11434/", "https://h/api", "https://h/api/", "http://h/a%2Fb", "http://h/a/b/", "http://[::1]:8080/x"}
	elems := []string{"/api/tags", "api/tags", "/api/tags/", "/", "", "/api//tags", "/v1/x y", "/api/tags?x=1", "/a#b", "/a%2Fb", "/a%41", "/./x", "/../x", "/a/..", "/blobs/gvholeqq"}
	l := &linker{}
	for _, el := range elems {
		ev := l.newEvaluator()
		segs, ok := ev.join([]segment{{Kind: SegOther, Text: "c.base"}}, [][]segment{{{Kind: SegLiteral, Text: el}}})
		suffix := ""
		if ok {
			if len(segs) == 0 || segs[0].Kind != SegOther {
				t.Fatalf("%q: %+v", el, segs)
			}
			for _, s := range segs[1:] {
				suffix += s.Text
			}
		}
		for _, b := range bases {
			u, err := url.Parse(b)
			if err != nil {
				t.Fatal(err)
			}
			// The wrapper sends u.String(), which the request parses
			// again: the path sent is that URL's escaped path.
			sentURL, err := url.Parse(u.JoinPath(el).String())
			if err != nil {
				t.Fatal(err)
			}
			ownURL, err := url.Parse(u.JoinPath().String())
			if err != nil {
				t.Fatal(err)
			}
			if !ok || suffix == "" {
				// Refused, or no path beyond the base's own: no template
				// is claimed.
				continue
			}
			sent, want := sentURL.EscapedPath(), strings.TrimSuffix(ownURL.EscapedPath(), "/")+suffix
			if sent != want {
				t.Errorf("base %q element %q: net/url sends %q, the pass reads %q", b, el, sent, want)
			}
		}
	}
}

// TestURLStringOracle checks the reading of a url.URL literal (row OB-GO4)
// against net/url itself: wherever a path is read, String spells the same URL,
// and a path that is refused is one String writes differently or does not
// start with a literal.
func TestURLStringOracle(t *testing.T) {
	l := &linker{files: map[string]facts.Facts{}, bindings: map[string]map[string]binding{"a.go": {"url": {std: "net/url"}}}, rows: map[string]int{}}
	str := func(v string) *facts.GoOutExpr { return &facts.GoOutExpr{Kind: facts.GoOutString, Value: v} }
	typ := &facts.GoOutExpr{Kind: facts.GoOutSelect, Name: "URL", X: &facts.GoOutExpr{Kind: facts.GoOutFree, Name: "url"}}
	for _, scheme := range []string{"http", "https"} {
		for _, host := range []string{"www.planted-dns.org", "www.planted-dns.org:8443"} {
			for _, p := range []string{"", "/", "/update", "update", "/a/b/", "/a//b", "/a b", "/a?b", "/a%2Fb", "/a#b", "/ä"} {
				lit := facts.GoOutExpr{Kind: facts.GoOutComposite, X: typ, Args: []facts.GoOutExpr{
					{Kind: facts.GoOutField, Name: "Scheme", X: str(scheme)}, {Kind: facts.GoOutField, Name: "Host", X: str(host)}, {Kind: facts.GoOutField, Name: "Path", X: str(p)}}}
				segs, ok := l.newEvaluator().urlString(scope{file: "a.go"}, lit)
				if !ok {
					t.Errorf("%s %s %q: not read", scheme, host, p)
					continue
				}
				got, open := "", false
				for _, s := range segs {
					got += s.Text
					open = open || s.Kind != SegLiteral
				}
				want := (&url.URL{Scheme: scheme, Host: host, Path: p}).String()
				if !open && got != want {
					t.Errorf("read %q, net/url writes %q", got, want)
				}
				if open && (&url.URL{Path: "/" + p}).EscapedPath() == "/"+p {
					t.Errorf("%q: the path is not read, net/url writes it as it is", p)
				}
			}
		}
	}
}
