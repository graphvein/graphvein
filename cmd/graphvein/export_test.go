package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/store"
)

// TestExport saves the workbooks of a repository and of a project's member.
func TestExport(t *testing.T) {
	projectBackends(t, func(t *testing.T, _ func() store.Store) {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(loginHubDir)); err != nil {
			t.Fatal(err)
		}
		if code, out, errOut := runCLI("index", dir, "--repository", "hub"); code != 0 {
			t.Fatalf("index = %d\n%s\n%s", code, out, errOut)
		}
		t.Chdir(t.TempDir())
		if code, out, errOut := runCLI("export", "security", dir, "--repository", "hub"); code != 0 || out != "Saved hub-security.xlsx\n" {
			t.Fatalf("export = %d\n%s\n%s", code, out, errOut)
		}
		if data, err := os.ReadFile("hub-security.xlsx"); err != nil || !strings.HasPrefix(string(data), "PK") {
			t.Errorf("no workbook: %v", err)
		}
		if code, _, errOut := runCLI("export", "security", dir, "--repository", "hub"); code != 1 || !strings.Contains(errOut, "is there already") {
			t.Errorf("a file that is there: %d %s", code, errOut)
		}
		if code, _, errOut := runCLI("export", "security", dir, "--repository", "hub", "--out", "hub-security.xlsx"); code != 0 {
			t.Errorf("a file named to be replaced: %d %s", code, errOut)
		}
		code, out, errOut := runCLI("export", "security", dir, "--repository", "hub", "--format", "csv", "--sheet", "ports", "--out", "-")
		if code != 0 || !strings.HasPrefix(out, "service,") {
			t.Errorf("one sheet = %d\n%s\n%s", code, out, errOut)
		}
		// A saved CSV file starts with a byte order mark for Excel; the text
		// for another program above has none.
		sheet := filepath.Join(t.TempDir(), "ports.csv")
		if code, _, errOut := runCLI("export", "security", dir, "--repository", "hub", "--format", "csv", "--sheet", "ports", "--out", sheet); code != 0 {
			t.Fatalf("one sheet as a file = %d\n%s", code, errOut)
		}
		if data, err := os.ReadFile(sheet); err != nil || string(data) != export.BOM+out {
			t.Errorf("the file is not the text with a byte order mark: %v %q", err, data)
		}
		for _, args := range [][]string{{"export"}, {"export", "money", dir}, {"export", "security", dir, dir}, {"export", "security", dir, "--project", dir}} {
			if code, _, _ := runCLI(args...); code != 2 {
				t.Errorf("%v = %d", args, code)
			}
		}

		writeManifest(t, dir, "version: 1\nname: hub\nmembers:\n  - repository: orchestrator\n    path: orchestrator\n  - repository: orders\n    path: orders\n")
		if code, out, errOut := runCLI("index", "--project", dir); code != 0 {
			t.Fatalf("index --project = %d\n%s\n%s", code, out, errOut)
		}
		file := filepath.Join(t.TempDir(), "routes.json")
		if code, _, errOut := runCLI("export", "routes", "--project", dir, "--repository", "orders", "--format", "json", "--out", file); code != 0 {
			t.Fatalf("export of a member = %d\n%s", code, errOut)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var book struct {
			Callers []map[string]any `json:"callers"`
		}
		if err := json.Unmarshal(data, &book); err != nil {
			t.Fatal(err)
		}
		if len(book.Callers) == 0 || book.Callers[0]["caller_project"] != "orchestrator" || book.Callers[0]["assumptions"] == "" {
			t.Errorf("the callers in the other member: %v", book.Callers)
		}
	})
}
