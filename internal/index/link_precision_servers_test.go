package index_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
)

// TestLinkPrecisionServers checks rows LF-4, LF-7 and LF-8 by server: which
// one a path without a literal segment belongs to, what may answer in its place,
// and the servers that take no call of the program.
func TestLinkPrecisionServers(t *testing.T) {
	const mod = "module example.com/srv\n\ngo 1.24\n"
	const users = "export const users = () => fetch('/srv/users');\n"
	const health = "export const health = () => fetch('/srv/health');\n"
	program := func(body string) string {
		return "package main\n\nimport (\n\t\"net\"\n\t\"net/http\"\n)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\nvar verb = \"GET \"\n\nfunc where() string { return \"/srv/\" }\n\nvar _ net.Listener\n\n" + body
	}
	// The page of a login, on a free port of the developer's machine.
	const login = "func login() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"/\", h)\n\tln, _ := net.Listen(\"tcp\", \"127.0.0.1:0\")\n\thttp.Serve(ln, mux)\n}\n\n"
	const other = "func metrics() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"GET /metrics\", h)\n\thttp.ListenAndServe(\":9090\", mux)\n}\n\n"
	api := func(routes ...string) string {
		out := "func main() {\n\tmux := http.NewServeMux()\n"
		for _, r := range routes {
			out += "\tmux.HandleFunc(" + r + ", h)\n"
		}
		return out + "\thttp.ListenAndServe(\":8080\", mux)\n}\n"
	}
	const all, literal = `"/"`, `"GET /srv/health"`
	const express = "import express from 'express';\nconst app = express();\n"
	const pkg = "{\"dependencies\": {\"express\": \"^5.1.0\"}}\n"
	web := func(files map[string]string) map[string]string {
		files["web/package.json"] = "{}"
		return files
	}
	only := "0.3 this call goes to the server in `main.go`, the only one Graphvein found for it, and its route takes any address"
	like := "0.3 this call goes to the server in `main.go`, like other calls of `web`, and its route takes any address"
	reached := map[string]int{}
	for _, c := range []struct {
		name  string
		files map[string]string
		// want is the link of web/client.ts's first call, or the group and the
		// reason of a call without one.
		want string
	}{
		{"one server", web(map[string]string{"go.mod": mod, "main.go": program(api(all)), "web/client.ts": users}), only},
		{"two servers, no evidence", web(map[string]string{"go.mod": mod, "main.go": program(other + api(all)), "web/client.ts": users}), "unmatched"},
		{"two servers, a call of the same", web(map[string]string{"go.mod": mod, "main.go": program(other + api(all, literal)), "web/client.ts": users + health}), like},
		{"two servers, a call of the other", web(map[string]string{"go.mod": mod, "main.go": program(other + api(all)), "web/client.ts": users + "export const metrics = () => fetch('/metrics');\n"}), "unmatched"},
		{"login page beside the server", web(map[string]string{"go.mod": mod, "main.go": program(login + api(literal)), "web/client.ts": users + health}), "unmatched"},
		{"login page alone", web(map[string]string{"go.mod": mod, "main.go": program(login + "func main() { login() }\n"), "web/client.ts": users}), only},
		{"a pattern that is not read", web(map[string]string{"go.mod": mod, "main.go": program(api(all, literal, `verb+where()`)), "web/client.ts": users + health}),
			"possible_route: GET /{*} takes any address, but Graphvein can't read `verb+where()` (main.go:20), which may answer first"},
		{"a pattern of a test that is not read", web(map[string]string{"go.mod": mod, "main.go": program(api(all)), "main_test.go": program("func TestX() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(verb+\"/srv/\", h)\n\thttp.ListenAndServe(\":1\", mux)\n}\n"), "web/client.ts": users}), only},
		{"a literal route wins", web(map[string]string{"go.mod": mod, "main.go": program(api(all, `"GET /srv/users"`, `verb+where()`)), "web/client.ts": users}), "0.9"},
		{"two Express apps", map[string]string{"package.json": pkg, "a.js": express + "app.get('*path', (_req, res) => res.end());\napp.listen(3000);\n", "b.js": express + "app.get('/srv/health', (_req, res) => res.end());\napp.listen(3001);\n", "web/client.ts": users + health}, "unmatched"},
		{"one Express app", map[string]string{"package.json": pkg, "a.js": express + "app.get('/srv/health', (_req, res) => res.end());\napp.get('*path', (_req, res) => res.end());\napp.listen(3000);\n", "web/client.ts": users + health},
			"0.3 this call goes to the server in `a.js`, like other calls of this repository, and its route takes any address"},
		{"the stub of another test", web(map[string]string{"go.mod": mod, "main.go": program(api(literal)), "stub_test.go": program("func TestX() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"GET /srv/users\", h)\n\thttp.ListenAndServe(\":1\", mux)\n}\n"), "web/client.test.ts": "test('a', () => fetch('/srv/users'));\n"}), "unmatched"},
		{"the stub of the same package", map[string]string{"web/package.json": pkg, "web/stub.test.ts": express + "app.get('/srv/users', (_req, res) => res.end());\napp.listen(3000);\n", "web/client.test.ts": "test('a', () => fetch('/srv/users'));\n"}, "0.9"},
		{"a local socket", web(map[string]string{"go.mod": mod, "main.go": program("func main() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"GET /srv/users\", h)\n\tln, _ := net.Listen(\"unix\", \"/run/a.sock\")\n\thttp.Serve(ln, mux)\n}\n"), "web/client.ts": users}), "unmatched"},
		{"a local socket and a port", web(map[string]string{"go.mod": mod, "main.go": program("func main() {\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"GET /srv/users\", h)\n\tln, _ := net.Listen(\"unix\", \"/run/a.sock\")\n\tgo http.Serve(ln, mux)\n\thttp.ListenAndServe(\":8080\", mux)\n}\n"), "web/client.ts": users}), "0.9"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range c.files {
				writeLayout(t, root, name, text)
			}
			s, opt := open(t), options(t)
			for row, n := range linkPrecisionTags(t, func() { emit(t, root, s, opt) }) {
				reached[row] += n
			}
			snapshot, err := s.Dump(context.Background(), "fixture")
			if err != nil {
				t.Fatal(err)
			}
			got := "no call"
			for _, n := range snapshot.Nodes {
				if n.Kind != "client_call" || !strings.HasPrefix(n.File, "web/client") || !strings.Contains(n.Name, "/srv/users") {
					continue
				}
				attrs := storedAttributes(t, n)
				got = clients.GroupStatus(attrs)
				for _, p := range attrs["paths"].([]any) {
					if why := clients.PossibleOf(p.(map[string]any)).Text(); why != "" {
						got += ": " + why
					}
				}
				for _, e := range snapshot.Edges {
					if e.Kind == "calls_route" && e.Source == n.Identity {
						got = strings.TrimSpace(strconv.FormatFloat(e.Confidence, 'g', -1, 64) + " " + clients.OpenServerText(attrs))
					}
				}
			}
			if got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
	for _, row := range []string{"LF-4", "LF-7", "LF-8"} {
		if reached[row] == 0 {
			t.Errorf("no layout reaches row %s", row)
		}
	}
}
