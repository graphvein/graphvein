package index_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/angularjs"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// angularFixture restores the angularjs-http fixture with changed files:
// a value "" removes a file, "+text" appends to it, "old=>new" replaces.
func angularFixture(t *testing.T, change map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/angularjs-http")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "web/_Dockerfile": "web/Dockerfile"} {
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}
	for file, text := range change {
		p := filepath.Join(root, filepath.FromSlash(file))
		if text == "" {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			continue
		}
		data, _ := os.ReadFile(p)
		if from, to, ok := strings.Cut(text, "=>"); ok {
			if !strings.Contains(string(data), from) {
				t.Fatalf("%s holds no %q", file, from)
			}
			text = strings.Replace(string(data), from, to, 1)
		} else if more, ok := strings.CutPrefix(text, "+"); ok {
			text = string(data) + more
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestAngularJSGolden indexes the angularjs-http fixture (rows AJ of
// docs/extract/angularjs-http.md): each `$http` call, its status and its
// link through the nginx service that serves the page, and one changed
// repository per refusal, where no call links. A warm run replays the
// output.
func TestAngularJSGolden(t *testing.T) {
	reached := map[string]bool{}
	hook := func(row string) {
		id, _, _ := strings.Cut(row, "/")
		reached[id] = true
	}
	angularjs.SetClaimTag(hook)
	typescript.SetAngularJSTag(hook)
	defer angularjs.SetClaimTag(nil)
	defer typescript.SetAngularJSTag(nil)

	type outcome struct {
		Call, Status, Reason, Note, Route string
	}
	opt := options(t)
	read := func(root string) ([]contract.Node, []outcome) {
		s := open(t)
		data, first, _ := emit(t, root, s, opt)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		links := map[string]string{}
		for _, e := range snapshot.Edges {
			if e.Kind == "calls_route" {
				links[e.Source] = e.Target
				if e.Provenance != "inferred" || e.Confidence > 0.3 {
					t.Errorf("a page's link is not inferred at its band: %+v", e)
				}
			}
		}
		var nodes []contract.Node
		var out []outcome
		for _, n := range snapshot.Nodes {
			if n.Kind == "gateway_routes" {
				nodes = append(nodes, n)
			}
			if n.Kind != "client_call" || n.Attributes["library"] != angularjs.Library {
				continue
			}
			nodes = append(nodes, n)
			str := func(k string) string { v, _ := n.Attributes[k].(string); return v }
			out = append(out, outcome{n.QualifiedName, str("status"), str("unplaced_reason"), str("page_note"), links[n.Identity]})
			if (links[n.Identity] != "") != (str("status") == "linked") {
				t.Errorf("%s: status %s, link %q", n.Identity, str("status"), links[n.Identity])
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Call < out[j].Call })
		warmData, warm, writes := emit(t, root, s, opt)
		if string(data) != string(warmData) || warm.Parsed != 0 || warm.Reused != first.Parsed || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0 {
			t.Error("replay differs", warm, writes)
		}
		return nodes, out
	}

	nodes, calls := read(angularFixture(t, nil))
	golden.Check(t, "../../testdata/fixtures/angularjs-http.golden.json", struct {
		Nodes []contract.Node
		Calls []outcome
	}{nodes, calls})

	const page, app, services = "web/static/index.html", "web/static/js/app.js", "web/static/js/services.js"
	refusals := map[string][]outcome{}
	for _, c := range []struct {
		name, reason string
		// linked are the calls that still link.
		linked int
		change map[string]string
	}{
		{"interceptor", "page_requests_changed", 0, map[string]string{app: "+angular.module('shop').config(function ($httpProvider) { $httpProvider.interceptors.push('auth'); });\n"}},
		{"decorator", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop.services').decorator('$http', wrap);\n"}},
		{"provide", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop.services').config(function ($provide) {});\n"}},
		{"object registration", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop.services').factory({ $http: other });\n"}},
		{"computed name", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop.services').factory(name, other);\n"}},
		{"transport", "page_requests_changed", 0, map[string]string{"web/static/js/patch.js": "window.XMLHttpRequest = Other;\n"}},
		{"service worker", "page_requests_changed", 0, map[string]string{page: "</body>=><script>navigator.serviceWorker.register('/w.js')</script></body>"}},
		{"unknown module", "page_requests_changed", 0, map[string]string{app: "['ngRoute', =>['ngRoute', 'vendor.http', "}},
		{"module twice", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop', []);\n"}},
		{"inline module", "page_requests_changed", 0, map[string]string{page: "</body>=><script>angular.module('shop', [])</script></body>"}},
		{"strict injection", "page_requests_changed", 3, map[string]string{page: "data-ng-app=\"shop\"=>data-ng-app=\"shop\" ng-strict-di"}},
		{"base of another origin", "page_requests_changed", 0, map[string]string{page: "<title>=><base href=\"https://other.example.com/\"><title>"}},
		{"held module", "page_server_not_read", 6, map[string]string{services: "+store.run(function ($http) { $http.get('/api/orders/orders'); });\n"}},
		{"$http changed", "page_requests_changed", 0, map[string]string{services: "+angular.module('shop.services').run(['$http', function (h) { h.get = other; }]);\n"}},
		{"base written", "page_requests_changed", 0, map[string]string{page: "window.location.pathname=>settings.base"}},
		{"base in a script", "page_requests_changed", 0, map[string]string{"web/static/js/base.js": "document.write('<base href=\"' + root + '\">');\n"}},
		{"no gateway", "page_server_not_read", 0, map[string]string{"web/Dockerfile": "FROM node\nCOPY static /srv\n"}},
		{"built pages", "page_server_not_read", 0, map[string]string{"web/Dockerfile": "+RUN npm run build\n"}},
		{"script not loaded", "page_server_not_read", 0, map[string]string{page: "  <script src=\"js/app.js?v=3\"></script>\n=>"}},
		{"unknown script", "page_server_not_read", 0, map[string]string{page: "</body>=><script src=\"/js/bundle.js\"></script></body>"}},
		{"no application", "page_server_not_read", 0, map[string]string{page: " data-ng-app=\"shop\"=>"}},
		{"unknown include", "page_server_not_read", 0, map[string]string{page: "stats.html=>banner.html"}},
		{"server directive", "page_server_not_read", 0, map[string]string{page: "<title>=><!--# if expr=\"$x\" --><title>"}},
		{"port not published", "page_server_not_read", 0, map[string]string{"compose.yml": "    ports:\n      - \"8080:8080\"\n=>"}},
		{"two servers", "page_server_not_read", 0, map[string]string{"compose.yml": "+  admin:\n    build: web\n    ports: [\"8081:8080\"]\n"}},
		{"a gateway in front", "page_server_not_read", 0, map[string]string{"compose.yml": "+  edge:\n    image: haproxy\n"}},
	} {
		_, calls := read(angularFixture(t, c.change))
		linked, refused := 0, 0
		for _, o := range calls {
			if o.Status == "linked" {
				linked++
			}
			if o.Reason == c.reason && o.Note != "" {
				refused++
				refusals[c.name] = append(refusals[c.name], o)
			}
		}
		if linked != c.linked || refused == 0 {
			t.Errorf("%s: %d calls linked, want %d; %d refused with %s\n%+v", c.name, linked, c.linked, refused, c.reason, calls)
		}
	}
	golden.Check(t, "../../testdata/fixtures/angularjs-http-refusals.golden.json", refusals)
	for _, r := range angularjs.Rows {
		if !reached[r.ID] {
			t.Errorf("no case reaches %s", r.ID)
		}
	}
}

// angularScripts is a case of the cross-script rules: the page's scripts in
// order, markup after them, and the requests that link. The same cases run
// in AngularJS itself (scripts/oracle/angularjs_http.sh).
type angularScripts struct {
	Name    string
	Scripts map[string]string
	HTML    string
	Claims  []string
}

// angularRepository is a repository whose nginx service serves a page and
// forwards /api/orders/ and /api/users/ to two services.
func angularRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"compose.yml":    "services:\n  web:\n    build: web\n    ports: [\"80:80\"]\n  orders:\n    build: orders\n  users:\n    build: users\n",
		"web/Dockerfile": "FROM nginx:1.25\nCOPY site.conf /etc/nginx/conf.d/default.conf\nCOPY static /usr/share/nginx/html\n",
		"web/site.conf":  "server {\n listen 80;\n location / { root /usr/share/nginx/html; }\n location /api/orders/ { proxy_pass http://orders:3000/; }\n location /api/users/ { proxy_pass http://users:3000/; }\n}\n",
	}
	for _, s := range []string{"orders", "users"} {
		all[s+"/Dockerfile"] = "FROM node:20\nCOPY . .\n"
		all[s+"/package.json"] = "{\"name\": \"" + s + "\", \"dependencies\": {\"express\": \"4.19.2\"}}\n"
		all[s+"/server.js"] = "const express = require('express');\nconst app = express();\napp.get('/list', (req, res) => res.json([]));\napp.get('/other', (req, res) => res.json([]));\napp.listen(3000);\n"
	}
	for f, text := range files {
		all[f] = text
	}
	for f, text := range all {
		if text == "" {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type angularCall struct{ url, status, reason, note, route string }

func angularCalls(t *testing.T, root string, opt index.Options) []angularCall {
	t.Helper()
	s := open(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			links[e.Source] = e.Target
		}
	}
	var out []angularCall
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.Attributes["library"] != angularjs.Library {
			continue
		}
		str := func(k string) string { v, _ := n.Attributes[k].(string); return v }
		out = append(out, angularCall{str("method") + " " + strings.Trim(str("url_expression"), "'"), str("status"), str("unplaced_reason"), str("page_note"), links[n.Identity]})
	}
	return out
}

// TestAngularJSScripts links the calls of pages with several scripts: what
// one script shares with, or changes for, another refuses the link.
func TestAngularJSScripts(t *testing.T) {
	data, err := os.ReadFile("../extract/angularjs/testdata/scripts.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []angularScripts
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	opt := options(t)
	for _, c := range cases {
		page := "<html ng-app=\"shop\"><head><script src=\"https://cdn.example/angular.js\"></script></head><body>\n"
		files := map[string]string{}
		var names []string
		for name, text := range c.Scripts {
			names = append(names, name)
			files["web/static/js/"+name] = text
		}
		sort.Strings(names)
		for _, name := range names {
			page += "<script src=\"/js/" + name + "\"></script>\n"
		}
		files["web/static/index.html"] = page + c.HTML + "\n</body></html>\n"
		var got []string
		for _, call := range angularCalls(t, angularRepository(t, files), opt) {
			if call.route == "" {
				if call.status == "unplaced" && call.note == "" {
					t.Errorf("%s: no note: %+v", c.Name, call)
				}
				continue
			}
			got = append(got, "GET /api/"+strings.TrimPrefix(strings.Split(call.route, "/")[0], "route:")+"/list")
		}
		sort.Strings(got)
		if strings.Join(got, ", ") != strings.Join(c.Claims, ", ") {
			t.Errorf("%s: linked %q, want %q", c.Name, got, c.Claims)
		}
	}
}

// TestAngularJSServers changes what serves the page: each refusal names the
// form that stops it, and an unread server that cannot hold the page stops
// nothing.
func TestAngularJSServers(t *testing.T) {
	page := map[string]string{
		"web/static/index.html": "<html ng-app=\"shop\"><body><script src=\"/js/app.js\"></script></body></html>\n",
		"web/static/js/app.js":  "angular.module('shop', []).controller('C', function ($http) { $http.get('/api/orders/list'); });\n",
	}
	conf := func(server, location string) string {
		return "server {\n listen 80;\n " + server + "\n location / { root /usr/share/nginx/html; }\n location /api/orders/ { proxy_pass http://orders:3000/; " + location + " }\n}\n"
	}
	compose := func(web, more string) string {
		return "services:\n  web:\n    build: web\n" + web + "  orders:\n    build: orders\n" + more
	}
	const ports = "    ports: [\"80:80\"]\n"
	opt := options(t)
	for _, c := range []struct {
		name  string
		files map[string]string
		// want is "" for a link, else a part of the note or gateway form.
		want string
	}{
		{"base", nil, ""},
		{"config over the configuration", map[string]string{"compose.yml": compose(ports+"    configs: [{source: site, target: /etc/nginx/conf.d/default.conf}]\n", "configs:\n  site: {file: ./other.conf}\n")}, "the mount at /etc/nginx/conf.d/default.conf"},
		{"return", map[string]string{"web/site.conf": conf("", "return 410;")}, "return 410 at web/site.conf:5"},
		{"deny", map[string]string{"web/site.conf": conf("", "deny all;")}, "deny all at web/site.conf:5"},
		{"deny around", map[string]string{"web/site.conf": conf("deny all;", "")}, "deny at web/site.conf:3"},
		{"limit_except", map[string]string{"web/site.conf": conf("", "limit_except POST { deny all; }")}, "limit_except POST at web/site.conf:5"},
		{"try_files", map[string]string{"web/site.conf": conf("", "try_files $uri =404;")}, "try_files $uri =404 at web/site.conf:5"},
		{"internal", map[string]string{"web/site.conf": conf("", "internal;")}, "internal at web/site.conf:5"},
		{"proxy_method", map[string]string{"web/site.conf": conf("", "proxy_method POST;")}, "proxy_method POST at web/site.conf:5"},
		{"headers", map[string]string{"web/site.conf": conf("client_max_body_size 2m;", "proxy_set_header Host $host; proxy_read_timeout 60s;")}, ""},
		{"login", map[string]string{"web/site.conf": conf("", "auth_basic Shop; auth_basic_user_file /etc/nginx/users;")}, ""},
		{"login for the whole server", map[string]string{"web/site.conf": conf("auth_basic Shop; auth_basic_user_file /etc/nginx/users;", "")}, ""},
		{"login service", map[string]string{"web/site.conf": conf("location = /check { internal; proxy_pass http://users:3000/check; }", "auth_request /check;")}, ""},
		{"login with a variable", map[string]string{"web/site.conf": conf("", "auth_basic $realm;")}, "auth_basic $realm at web/site.conf:5"},
		{"login chooses the path", map[string]string{"web/site.conf": conf("location = /check { internal; proxy_pass http://users:3000/check; }", "auth_request /check; auth_request_set $to $upstream_http_x_to; rewrite ^ $to break;")}, "rewrite at web/site.conf:5"},
		{"default host port", map[string]string{"compose.yml": compose("    ports: [\"${PORT:-8080}:80\"]\n", "")}, ""},
		{"port not read", map[string]string{"compose.yml": compose("    ports: [\"8080:${INNER}\"]\n", "")}, "the port ${INNER} of service web"},
		{"stage of a stage", map[string]string{"web/Dockerfile": "FROM nginx AS base\nCOPY site.conf /etc/nginx/conf.d/default.conf\nFROM base\nCOPY static /usr/share/nginx/html\n"}, ""},
		{"regular expression", map[string]string{"web/site.conf": conf("location ~* \\.css$ { expires 1d; }", "")}, "regular expression locations in the server at web/site.conf:1"},
		{"encrypted port", map[string]string{"web/site.conf": strings.Replace(conf("", ""), "listen 80", "listen 443 ssl", 1)}, "listen at web/site.conf:2"},
		{"an unread server of other files", map[string]string{"docs/compose.yml": "services:\n  docs:\n    build: .\n    ports: [\"81:80\"]\n", "docs/Dockerfile": "FROM nginx\nRUN make\nCOPY pages /usr/share/nginx/html\n", "docs/pages/index.html": "<p>"}, ""},
		{"an unread server that may hold the page", map[string]string{"docs/compose.yml": "services:\n  docs:\n    build: ..\n    ports: [\"81:80\"]\n", "Dockerfile": "FROM nginx\nRUN make\nCOPY web/static /usr/share/nginx/html\n"}, "RUN make (Dockerfile)"},
	} {
		files := map[string]string{}
		for f, text := range page {
			files[f] = text
		}
		for f, text := range c.files {
			files[f] = text
		}
		root := angularRepository(t, files)
		s := open(t)
		emit(t, root, s, opt)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		calls, linked := 0, false
		for _, n := range snapshot.Nodes {
			if n.Kind != "client_call" {
				continue
			}
			calls++
			linked = n.Attributes["status"] == "linked"
			note, _ := n.Attributes["page_note"].(string)
			id, _ := n.Attributes["service_identity"].(map[string]any)
			form, _ := id["gateway_form"].(string)
			if linked != (c.want == "") || !strings.Contains(note+form, c.want) {
				t.Errorf("%s: linked %v, note %q, form %q, want %q", c.name, linked, note, form, c.want)
			}
		}
		if calls != 1 {
			t.Errorf("%s: %d calls", c.name, calls)
		}
	}
}
