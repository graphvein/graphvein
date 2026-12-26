package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestOpenAPICommand indexes a small Express app and checks graphvein
// openapi: JSON on standard output, the same document as YAML in a file,
// a path value from graphvein.yaml marked as set by you, and the usage
// and not-indexed refusals.
func TestOpenAPICommand(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	files := map[string]string{
		"package.json": `{"name":"app","dependencies":{"express":"^4.19.0"}}`,
		"app.js":       "const express = require('express');\nconst app = express();\nconst orphan = express.Router();\napp.get('/items/:id', (req, res) => res.end());\norphan.get('/lost', (req, res) => res.end());\n",
		"graphvein.yaml": "version: 1\nexplorer:\n  path_values:\n    - key: \"route:app.js#GET%20%2Flost\"\n      value: /api/lost\n" +
			"tryit:\n  environments:\n    - name: local\n      label: local\n      base_url: http://127.0.0.1:3000/\n      auth: {header: Authorization, env: API_TOKEN}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"openapi", root}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "not indexed") {
		t.Fatalf("before indexing: %d %s", code, errOut.String())
	}
	if code := run([]string{"index", root}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	out.Reset()
	if code := run([]string{"openapi", root}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	var doc struct {
		OpenAPI string                    `json:"openapi"`
		Servers []map[string]any          `json:"servers"`
		Paths   map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OpenAPI != "3.1.1" {
		t.Fatalf("%v %s", err, out.String())
	}
	if len(doc.Servers) != 1 || doc.Servers[0]["url"] != "http://127.0.0.1:3000" || strings.Contains(out.String(), "API_TOKEN") {
		t.Errorf("servers %v (an auth setting must never be in the document)", doc.Servers)
	}
	if doc.Paths["/items/{id}"]["get"] == nil {
		t.Errorf("paths %v", doc.Paths)
	}
	lost, _ := doc.Paths["/api/lost"]["get"].(map[string]any)
	if lost == nil || lost["x-graphvein"].(map[string]any)["resolution"] != "set_by_you" {
		t.Errorf("value set by you: %v", doc.Paths["/api/lost"])
	}
	file := filepath.Join(t.TempDir(), "api.yaml")
	if code := run([]string{"openapi", root, "--format", "yaml", "--out", file}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	data, err := os.ReadFile(file)
	var fromYAML map[string]any
	if err != nil || yaml.Unmarshal(data, &fromYAML) != nil || fromYAML["openapi"] != "3.1.1" {
		t.Fatalf("yaml file: %v %s", err, data)
	}
	for _, args := range [][]string{{"openapi", root, "--format", "xml"}, {"openapi", root, root}, {"openapi", "--project", root, root}} {
		if code := run(args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// TestOpenAPIServices checks the documents per service (rows OG-53..OG-55):
// one of them, the directory, the note on stderr, the refusals, and that
// the repository's document on standard output is the one without them.
func TestOpenAPIServices(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/route-services")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(t.TempDir(), "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	openapi := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		if code := run(append([]string{"openapi", root}, args...), &out, &errOut); code != want {
			t.Fatalf("%v: exit %d, want %d: %s", args, code, want, errOut.String())
		}
		return out.String(), errOut.String()
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"index", root}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	whole, note := openapi(0)
	if !strings.Contains(note, "note: services (cart, jobs, pay, user) and folders whose service is not known (legacy/, reports/, tools/) register equal routes, so this document lists 1 equal route as a conflict, without") || strings.Contains(whole, `"service"`) {
		t.Errorf("note %q", note)
	}
	dir := filepath.Join(t.TempDir(), "docs", "api")
	stdout, wrote := openapi(0, "--out-dir", dir, "--format", "yaml")
	files, err := os.ReadDir(dir)
	if err != nil || stdout != "" || strings.Count(wrote, "wrote ") != 7 {
		t.Fatalf("%v %q %q", err, stdout, wrote)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	if got := strings.Join(names, " "); got != "cart.yaml jobs.yaml legacy.folder.yaml pay.yaml reports.folder.yaml tools.folder.yaml user.yaml" {
		t.Errorf("files %s", got)
	}
	cart, note := openapi(0, "--service", "cart", "--format", "yaml")
	if data, _ := os.ReadFile(filepath.Join(dir, "cart.yaml")); string(data) != cart || note != "" {
		t.Errorf("--service and --out-dir differ (note %q)", note)
	}
	if _, msg := openapi(2, "--service", "nope"); !strings.Contains(msg, "services: cart, jobs, pay, user, folder:legacy, folder:reports, folder:tools") {
		t.Error(msg)
	}
	openapi(2, "--service", "cart", "--out-dir", dir)
	for _, flag := range []string{"--service", "--out-dir"} {
		if stdout, _ := openapi(2, flag, ""); stdout != "" {
			t.Errorf("an empty %s wrote a document", flag)
		}
	}
	openapi(2, "--out", "x", "--out-dir", dir)
}
