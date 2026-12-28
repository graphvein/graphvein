package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

const loginHubDir = "../../testdata/fixtures/login-check-hub"

// TestAccessAcrossServices writes the same answer for one repository and for
// its services as members of a project: what a login check asks another
// service, who calls a route, and the published port where the repository
// holds the Compose file.
func TestAccessAcrossServices(t *testing.T) {
	projectBackends(t, func(t *testing.T, _ func() store.Store) {
		read := func(args ...string) map[string]map[string]string {
			t.Helper()
			code, out, errOut := runCLI(append([]string{"access", "--format", "json"}, args...)...)
			if code != 0 {
				t.Fatalf("access %v = %d\n%s", args, code, errOut)
			}
			var rows []map[string]string
			if err := json.Unmarshal([]byte(out), &rows); err != nil {
				t.Fatal(err)
			}
			by := map[string]map[string]string{}
			for _, r := range rows {
				by[r["method"]+" "+r["path"]] = r
			}
			return by
		}
		const (
			asks  = "remote_login asks GET /verify of users (orchestrator/main.py:21) and answers 401 when that refuses. GET /verify refuses a request without a login at users/main.py:9."
			front = "Called by 4 routes of orchestrator: 3 with a login check, 1 without: GET /d-open."
			port  = "docker-compose.yml publishes no port of orders."
		)
		one := t.TempDir()
		if err := os.CopyFS(one, os.DirFS(loginHubDir)); err != nil {
			t.Fatal(err)
		}
		if code, out, errOut := runCLI("index", one, "--repository", "hub"); code != 0 {
			t.Fatalf("index = %d\n%s\n%s", code, out, errOut)
		}
		whole := read(one, "--repository", "hub")
		if r := whole["GET /b-remote"]; r["login_check"] != "seen" || r["asks"] != asks {
			t.Errorf("/b-remote: %v", r)
		}
		if r := whole["GET /orders"]; r["login_check"] != "none seen" || r["in_front"] != front || r["published_port"] != port {
			t.Errorf("/orders: %v", r)
		}
		// Only a file that is saved starts with a byte order mark.
		file := filepath.Join(t.TempDir(), "routes.csv")
		code, shown, _ := runCLI("access", one, "--repository", "hub")
		if saved, _, errOut := runCLI("access", one, "--repository", "hub", "--out", file); code != 0 || saved != 0 {
			t.Fatalf("access as CSV = %d, %d\n%s", code, saved, errOut)
		}
		if data, err := os.ReadFile(file); err != nil || !strings.HasPrefix(shown, "method,") || string(data) != "\ufeff"+shown {
			t.Errorf("the file is not the text with a byte order mark: %v", err)
		}
		if rows := read(one, "--repository", "hub", "--only-behind-checks"); len(rows) != 0 {
			t.Errorf("only behind checks, beside GET /d-open: %v", rows)
		}

		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(loginHubDir)); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, dir, "version: 1\nname: hub\nmembers:\n  - repository: orchestrator\n    path: orchestrator\n  - repository: users\n    path: users\n  - repository: orders\n    path: orders\n")
		if code, out, errOut := runCLI("index", "--project", dir); code != 0 {
			t.Fatalf("index --project = %d\n%s\n%s", code, out, errOut)
		}
		if r := read("--project", dir, "--repository", "orchestrator")["GET /b-remote"]; r["login_check"] != "seen" {
			t.Errorf("/b-remote in the project: %v", r)
		}
		if r := read("--project", dir, "--repository", "orders")["GET /orders"]; r["in_front"] != front {
			t.Errorf("/orders in the project: %v", r)
		}
		// A member read on its own has nobody to ask.
		if r := read(filepath.Join(dir, "orchestrator"), "--repository", "orchestrator")["GET /b-remote"]; r["login_check"] == "seen" {
			t.Errorf("/b-remote without the project: %v", r)
		}
	})
}
