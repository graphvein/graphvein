package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store"
)

// TestAnyMethodTarget: a route that answers every method is found by one of
// them, unless a route of that method itself is served at the path; and a
// handler of a package is not said to be read.
func TestAnyMethodTarget(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		for name, text := range map[string]string{
			"go.mod": "module example.com/a\n\ngo 1.24\n\nrequire github.com/felixge/fgprof v0.9.5\n",
			"main.go": `package main

import (
	"net/http"
	"net/http/pprof"

	"github.com/felixge/fgprof"
)

func all(w http.ResponseWriter, r *http.Request)  { w.WriteHeader(204) }
func one(w http.ResponseWriter, r *http.Request)  { w.WriteHeader(204) }

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/in", all)
	mux.HandleFunc("GET /in", one)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.Handle("/debug/fgprof", fgprof.Handler())
	mux.Handle("/files/", http.StripPrefix("/files", http.FileServer(http.Dir("public"))))
	_ = http.ListenAndServe(":80", mux)
}
`,
		} {
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, root, w, "any")
		ask := func(target string) string {
			run := runSession(t, Options{Root: root, Repository: "any", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{{"endpoint", args("target", target)}})
			b, err := json.Marshal(run)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		if got := ask("POST /in"); !strings.Contains(got, "main.go#all") && !strings.Contains(got, "main.go::all") || strings.Contains(got, "no_match") {
			t.Errorf("POST /in: %s", got)
		}
		if got := ask("GET /in"); strings.Contains(got, "main.go#all") {
			t.Errorf("GET /in: %s", got)
		}
		if got := ask("GET /debug/pprof/cmdline"); !strings.Contains(got, "The handler belongs to the package net/http/pprof.") || strings.Contains(got, "read the handler") {
			t.Errorf("pprof: %s", got)
		}
		if got := ask("GET /debug/fgprof"); !strings.Contains(got, "is from the package github.com/felixge/fgprof. Graphvein") {
			t.Errorf("fgprof: %s", got)
		}
		if got := ask("GET /files/{*}"); !strings.Contains(got, "This route serves files.") {
			t.Errorf("files: %s", got)
		}
	})
}
