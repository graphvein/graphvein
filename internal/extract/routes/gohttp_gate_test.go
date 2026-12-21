package routes

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// goGateFixtures is the go-routes-gate fixture (the T126 review fixes):
// one module per case, each serving a gin engine or a chi
// router from a ServeMux's "/" (row GR-C7).
const goGateFixtures = "../../../testdata/fixtures/go-routes-gate"

// goGateClaims are, per case, the routes behind the hop (every route but
// the siblings, whose tags name "mux-") that get a path through it, as
// "METHOD path". Every other such route of the case gets none: ServeMux's
// trailing-slash redirect (rcg-A1), the standard library's fixed patterns
// (rcg-A2) or an opaque DefaultServeMux gate (rcg-A3) may take it.
var goGateClaims = map[string][]string{
	// /a, /b, /c and /e/{id} redirect to their trailing-slash form; the
	// POST routes are not redirected (the GET-only siblings do not match
	// POST /a/ or POST /e/7/), nor are /a/x and /e/{id}/x.
	"a1gin": {"GET /a/x", "GET /d", "GET /e/{id}/x", "POST /a", "POST /e/{id}"},
	"a1chi": {"GET /d", "GET /e/{id}/x", "POST /a"},
	// A ServeMux under StripPrefix (GR-C3): /api/x and /api/y redirect.
	"a1hop": {"GET /api/z", "POST /api/x"},
	// GET /debug/vars and the pprof and net/rpc paths are the standard
	// library's, linked by the dependency.
	"a2dep":   {"GET /ok", "POST /debug/vars"},
	"a3var":   nil,
	"a3fn":    nil,
	"a3pkgfn": nil,
	"a3arg":   nil,
	"a3conv":  nil,
	"keep":    {"GET /ok"},
}

// goGateClaim is one route of a gate case as the opt-in oracle reads it
// (scripts/oracle/go_routes, TestGoGateOracle): its tag and its paths.
type goGateClaim struct {
	Framework string   `json:"framework"`
	Method    string   `json:"method"`
	Pattern   string   `json:"pattern"`
	Tag       string   `json:"tag"`
	Paths     []string `json:"paths"`
}

var goGateTag = regexp.MustCompile(`^(?:tag|mt)\("([^"]+)"\)$`)

// goGateCase links one case and returns its routes.
func goGateCase(t *testing.T, name string) []goGateClaim {
	t.Helper()
	dir := filepath.Join(goGateFixtures, name)
	sources := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		sources[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nodes, _, _ := goLink(t, sources, nil)
	var out []goGateClaim
	for _, n := range nodes {
		fw, _ := n.Attributes["framework"].(string)
		expr, _ := n.Attributes["handler_expression"].(string)
		pattern, _ := n.Attributes["pattern"].(string)
		c := goGateClaim{Framework: fw, Method: n.Attributes["method"].(string), Pattern: pattern, Paths: []string{}}
		if m := goGateTag.FindStringSubmatch(expr); m != nil {
			c.Tag = m[1]
		}
		for _, p := range n.Attributes["paths"].([]goPathEntry) {
			path := p.Template
			if p.TrailingSlash && path != "/" {
				path += "/"
			}
			c.Paths = append(c.Paths, path)
		}
		out = append(out, c)
	}
	return out
}

// TestGoGateFixtures checks the claimed hop paths of every gate case, and
// with GRAPHVEIN_GO_GATE_OUT set writes them for the opt-in oracle.
func TestGoGateFixtures(t *testing.T) {
	entries, err := os.ReadDir(goGateFixtures)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]goGateClaim{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		want, ok := goGateClaims[e.Name()]
		if !ok {
			t.Errorf("%s: no expected claims", e.Name())
			continue
		}
		claims := goGateCase(t, e.Name())
		all[e.Name()] = claims
		var got []string
		for _, c := range claims {
			if strings.Contains(c.Tag, "/mux-") {
				continue
			}
			for _, p := range c.Paths {
				got = append(got, c.Method+" "+p)
			}
		}
		sort.Strings(got)
		want = append([]string(nil), want...)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("%s: hop paths\n got %s\nwant %s", e.Name(), strings.Join(got, ", "), strings.Join(want, ", "))
		}
	}
	if len(all) != len(goGateClaims) {
		t.Errorf("%d cases, %d expected", len(all), len(goGateClaims))
	}
	if out := os.Getenv("GRAPHVEIN_GO_GATE_OUT"); out != "" {
		data, err := json.MarshalIndent(all, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
