package routes

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// TestBasePathClaimsExport writes the paths claimed for the base-path-setting
// fixture's routers for scripts/oracle/base_path (GRAPHVEIN_BASE_PATH_OUT, a
// directory). The programs' own registrations are left out: they have no
// function that returns their router.
func TestBasePathClaimsExport(t *testing.T) {
	out := os.Getenv("GRAPHVEIN_BASE_PATH_OUT")
	if out == "" {
		t.Skip("GRAPHVEIN_BASE_PATH_OUT not set")
	}
	type claim struct {
		Function, Method, Template, Above, Setting string
		Line                                       int
		Slash, Behind, May                         bool
	}
	nodes, edges, _ := goLink(t, basePathSources(t), nil)
	owner := map[string]string{}
	for _, e := range edges {
		if e.Kind == "contains" {
			owner[e.Target] = e.Source[strings.LastIndex(e.Source, "#")+1:]
		}
	}
	var claims []claim
	for _, n := range nodes {
		dir := path.Dir(n.File)
		if strings.HasPrefix(dir, "cmd") || dir == "portal" && owner[n.Identity] == "Rewritten" {
			continue
		}
		if in := owner[n.Identity]; dir == "cases" && (in == "Named" || in == "wrapped") {
			// Named's own two registrations hand on to a router; wrapped's
			// route has no server here.
			continue
		}
		c := claim{Function: dir + "." + owner[n.Identity], Method: n.Attributes["method"].(string), Line: n.Span.StartLine}
		paths, _ := n.Attributes["paths"].([]goPathEntry)
		for _, p := range paths {
			c.Template, c.Slash, c.May = p.Template, p.TrailingSlash, goHasString(p.Assumptions, goEarlierAssumption)
			claims = append(claims, c)
		}
		behind, _ := n.Attributes[UnknownPrefixAttribute].([]unknownPrefixEntry)
		for _, p := range behind {
			if p.Conditional && c.Function == "cases.Under" {
				// Not registered under each value.
				continue
			}
			c.Template, c.Above, c.Setting, c.Slash, c.Behind = p.Template, p.Above, p.Setting, p.TrailingSlash, true
			c.May = goHasString(p.Assumptions, goEarlierAssumption)
			claims = append(claims, c)
		}
	}
	data, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "claims.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d claims", len(claims))
}

func basePathSources(t testing.TB) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(upBaseFixture, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".go" && filepath.Base(p) != "go.mod" {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(upBaseFixture, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
