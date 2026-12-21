package goroutes

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGoGateOracle is the oracle of the go-routes-gate fixture (review
// fixes of T126): each case is a small program of Graphvein's
// own test code serving a gin engine, a chi router or a ServeMux behind a
// ServeMux pattern. It copies every case into a scratch module, adds a
// test that builds the case's real handler (its routes function; the
// DefaultServeMux when routes returns nothing) with the real net/http of
// the local toolchain and gin v1.12.0 / chi v5.5.0 (this module's go.sum),
// and dispatches
//   - every path Graphvein claims for a route (gate-claims.json, written
//     by Graphvein's TestGoGateFixtures): the request must reach the
//     route's own handler (a disagreement otherwise);
//   - the own pattern of every route Graphvein gives no path: reported,
//     never a disagreement (a refusal claims nothing).
//
// GRAPHVEIN_GO_GATE is the claims file; GRAPHVEIN_GO_GATE_FIXTURES the
// fixture directory. Opt-in, never run by CI.
func TestGoGateOracle(t *testing.T) {
	claimsFile, fixtures := os.Getenv("GRAPHVEIN_GO_GATE"), os.Getenv("GRAPHVEIN_GO_GATE_FIXTURES")
	if claimsFile == "" || fixtures == "" {
		t.Skip("GRAPHVEIN_GO_GATE or GRAPHVEIN_GO_GATE_FIXTURES is not set")
	}
	data, err := os.ReadFile(claimsFile)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range all {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dir := t.TempDir()
		if err := copyTree(filepath.Join(fixtures, name), dir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
			t.Fatal(err)
		}
		main, err := os.ReadFile(filepath.Join(dir, "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		handler := "func() http.Handler { routes(); return http.DefaultServeMux }()"
		if strings.Contains(string(main), "func routes() http.Handler") {
			handler = "routes()"
		}
		test := strings.ReplaceAll(gateCaseTest, "HANDLER", handler)
		test = strings.ReplaceAll(test, "CLAIMS", fmt.Sprintf("%q", string(all[name])))
		if err := os.WriteFile(filepath.Join(dir, "zz_oracle_test.go"), []byte(test), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestGateCase$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "ORACLE") {
				t.Logf("%s: %s", name, strings.TrimSpace(line))
			}
		}
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}

// copyTree copies the regular files under src into dst.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// gateCaseTest is the test added to each case: HANDLER builds the case's
// handler, CLAIMS is the case's entry of gate-claims.json.
const gateCaseTest = `package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

var param = regexp.MustCompile(` + "`" + `\{[^}]*\}|:[A-Za-z_]+|\*[A-Za-z_]*` + "`" + `)

func TestGateCase(t *testing.T) {
	var claims []struct {
		Framework, Method, Pattern, Tag string
		Paths                           []string
	}
	if err := json.Unmarshal([]byte(CLAIMS), &claims); err != nil {
		t.Fatal(err)
	}
	h := HANDLER
	dispatch := func(method, path string) string {
		if method == "ANY" {
			method = http.MethodGet
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "http://example.org"+path, nil))
		return rec.Header().Get("X-Route")
	}
	agree, disagree, refused, reached := 0, 0, 0, 0
	for _, c := range claims {
		if c.Tag == "" {
			continue
		}
		for _, p := range c.Paths {
			p = param.ReplaceAllString(p, "7")
			if got := dispatch(c.Method, p); got != c.Tag {
				disagree++
				t.Errorf("ORACLE disagreement: %s %s claimed for %s, real answer %q", c.Method, p, c.Tag, got)
			} else {
				agree++
			}
		}
		if len(c.Paths) == 0 {
			refused++
			p := c.Pattern
			if i := len(p) - len(regexp.MustCompile(` + "`" + `/.*$` + "`" + `).FindString(p)); i > 0 {
				p = p[i:]
			}
			p = regexp.MustCompile(` + "`" + `\{\$\}$` + "`" + `).ReplaceAllString(p, "")
			p = param.ReplaceAllString(p, "7")
			got := dispatch(c.Method, p)
			if got == c.Tag {
				reached++
			}
			t.Logf("ORACLE refused %s %s (%s): real answer %q", c.Method, p, c.Tag, got)
		}
	}
	t.Logf("ORACLE summary: %d claimed paths agree, %d disagree; %d refused routes, %d of them reached by their own pattern", agree, disagree, refused, reached)
}
`
