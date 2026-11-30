package routes

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

const goEchoMuxFixture = "../../../testdata/fixtures/go-routes-echomux"

// goEchoMuxSources reads the go-routes-echomux fixture (task T098).
func goEchoMuxSources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(goEchoMuxFixture, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "go.mod") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(goEchoMuxFixture, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestGoEchoMuxGolden links the echo v4 and gorilla/mux fixture (rows GE-*
// and GM-*) and checks its routes, paths, handler edges and diagnostics.
func TestGoEchoMuxGolden(t *testing.T) {
	nodes, edges, diags := goLink(t, goEchoMuxSources(t), nil)
	lines := goRouteLines(nodes, edges, diags)
	for _, n := range nodes {
		var paths []string
		if ps, ok := n.Attributes["paths"].([]goPathEntry); ok {
			for _, p := range ps {
				s := p.Template
				if p.TrailingSlash {
					s += " trailing"
				}
				if p.Conditional {
					s += " conditional"
				}
				paths = append(paths, s)
			}
		}
		if up, ok := n.Attributes[UnknownPrefixAttribute].([]unknownPrefixEntry); ok {
			for _, p := range up {
				paths = append(paths, "unknown-prefix "+p.Template)
			}
		}
		lines = append(lines, fmt.Sprintf("paths %s %v", n.Identity, paths))
	}
	golden.Check(t, "../../../testdata/fixtures/go-routes-echomux.golden.json", lines)
}

// TestGoMuxCovers checks GM-C2's cover decisions.
func TestGoMuxCovers(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want goCover
	}{
		{"/{name}", "/users", goCoverYes},
		{"/users", "/{name}", goCoverNo},
		{"/api/{*}", "/api/x/{id}", goCoverYes},
		{"/api/{*}", "/{*}", goCoverNo},
		{"/{*}", "/api/{*}", goCoverYes},
		{"/{id:[0-9]+}", "/12", goCoverYes},
		{"/{id:[0-9]+}", "/ab", goCoverNo},
		{"/{id:[0-9]+}", "/{name}", goCoverMaybe},
		{"/{p:.*}/track", "/report", goCoverNo},
		{"/{p:.*}/track", "/a/b/track", goCoverYes},
		{"/rest/{r:.*}", "/{name}", goCoverNo},
		{"/file.{ext}", "/{name}", goCoverNo},
		{"/x/", "/x", goCoverYes},
		{"/a/{x}", "/{y}/b", goCoverNo},
	} {
		if got := goMuxCovers(c.a, c.b); got != c.want {
			t.Errorf("goMuxCovers(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// TestGoEchoMuxClaimsExport writes the full paths Graphvein claims for the
// go-routes-echomux fixture (method, framework, template; a trailing slash
// appended) as JSON into GRAPHVEIN_GO_ECHOMUX_OUT, for the opt-in echo and
// mux oracle (scripts/oracle/go_echomux/run.sh). Skipped otherwise.
func TestGoEchoMuxClaimsExport(t *testing.T) {
	out := os.Getenv("GRAPHVEIN_GO_ECHOMUX_OUT")
	if out == "" {
		t.Skip("GRAPHVEIN_GO_ECHOMUX_OUT is not set")
	}
	type claim struct {
		Framework string `json:"framework"`
		Method    string `json:"method"`
		Path      string `json:"path"`
		Route     string `json:"route"`
	}
	nodes, _, _ := goLink(t, goEchoMuxSources(t), nil)
	claims := []claim{}
	for _, n := range nodes {
		ps, _ := n.Attributes["paths"].([]goPathEntry)
		for _, p := range ps {
			path := p.Template
			if p.TrailingSlash {
				path += "/"
			}
			claims = append(claims, claim{n.Attributes["framework"].(string), n.Attributes["method"].(string), path, n.Identity})
		}
	}
	data, err := json.MarshalIndent(claims, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "claims.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d claimed paths", len(claims))
}
