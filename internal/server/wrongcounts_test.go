package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

func writtenRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, text := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestOperationsCountedOnce holds one API in a Swagger 2.0 and an OpenAPI 3
// file (row CE5): an operation is one by method and full path, whatever the
// name of its parameter, and one whose route is found in either file has a route.
func TestOperationsCountedOnce(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := writtenRoot(t, map[string]string{
			"go.mod":  "module example.com/x\n\ngo 1.24\n",
			"main.go": "package main\n\nimport \"net/http\"\n\nfunc health(w http.ResponseWriter, r *http.Request) {}\n\nfunc main() {\n\thttp.HandleFunc(\"GET /api/v1/health\", health)\n\thttp.ListenAndServe(\":80\", nil)\n}\n",
			"v2.json": `{"swagger":"2.0","info":{"title":"x","version":"1"},"basePath":"/api/v1","paths":{"/issues/{id}":{"get":{"responses":{"200":{"description":"ok"}}}},"/health":{"get":{"responses":{"200":{"description":"ok"}}}}}}`,
			"v3.json": `{"openapi":"3.0.0","info":{"title":"x","version":"1"},"servers":[{"url":"/api/v1"}],"paths":{"/issues/{index}":{"get":{"responses":{"200":{"description":"ok"}}}},"/health":{"get":{"responses":{"200":{"description":"ok"}}}},"/users":{"get":{"responses":{"200":{"description":"ok"}}}}}}`,
		})
		hs := newHelpServerAt(t, root, write, read)
		rec := hs.do(http.MethodGet, "/api/v0/architecture", "", nil)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"documented, no route: 2 operations"`) {
			t.Errorf("%d: %s", rec.Code, between(rec.Body.String(), "documented, no route", 60))
		}
	})
}

func between(s, at string, n int) string {
	i := strings.Index(s, at)
	if i < 0 {
		return "no " + at
	}
	return s[i:min(len(s), i+n)]
}

// TestLibraryHandlerIsNotInline has a handler of the standard library, one
// written in the registration and one of the program (row SV-12).
func TestLibraryHandlerIsNotInline(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := writtenRoot(t, map[string]string{
			"go.mod":  "module example.com/x\n\ngo 1.24\n",
			"main.go": "package main\n\nimport (\n\t\"net/http\"\n\t\"net/http/pprof\"\n)\n\nfunc ping(w http.ResponseWriter, r *http.Request) { http.Get(\"https://api.hcaptcha.com/ping\") }\n\nfunc main() {\n\thttp.HandleFunc(\"/ping\", ping)\n\thttp.HandleFunc(\"/debug/cmdline\", pprof.Cmdline)\n\thttp.HandleFunc(\"/debug/pprof/\", pprof.Index)\n\thttp.HandleFunc(\"/ok\", func(w http.ResponseWriter, r *http.Request) {})\n\thttp.ListenAndServe(\"localhost:6060\", nil)\n}\n",
		})
		hs := newHelpServerAt(t, root, write, read)
		rec := hs.do(http.MethodGet, "/api/v0/security", "", nil)
		var out struct {
			Kinds []struct {
				Kind string `json:"kind"`
				Read struct {
					LeftOut []securityLeftOut `json:"left_out"`
				} `json:"read"`
			} `json:"kinds"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, k := range out.Kinds {
			if k.Kind == outsideKind {
				for _, l := range k.Read.LeftOut {
					got[l.Cause] = l.Text
				}
			}
		}
		want := map[string]string{
			leftInline:   "1 route has its handler written in place, so which outside systems it calls is not known.",
			leftHandlers: "The handlers of 2 routes, such as pprof.Cmdline, are not in this repository or were not found, so which outside systems they call is not known.",
		}
		for cause, text := range want {
			if got[cause] != text {
				t.Errorf("%s: %q, want %q", cause, got[cause], text)
			}
		}
	})
}
