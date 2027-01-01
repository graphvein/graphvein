package index_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
)

// openBaseCase is a frontend whose axios object has the base address base,
// beside a server with the routes given; want lists the links of
// `api.get('/items')` as "path confidence".
type openBaseCase struct {
	name, base string
	// before is code of the module of the axios object, files are others.
	before string
	files  map[string]string
	routes []string
	want   []string
	// text is the assumption shown, suggests says that a
	// clients.base_paths entry is suggested.
	text     string
	suggests bool
	// unrun is left out of the oracle: it needs a package.
	unrun bool
	// env is the environment of the oracle's second run.
	env []string
	// origin is the origin assumption shown.
	origin string
}

func openBaseCases() []openBaseCase {
	const whole = "API_URL holds no path, so /items is the whole address"
	items := []string{"/items"}
	both := []string{"/items", "/api/items"}
	read := "export function base() {\n  const configured = process.env.API_URL;\n  if (configured) {\n    return configured + '/api';\n  }\n  return '';\n}\n"
	other := map[string]string{
		"web/package.json":                   "{\"name\":\"site\",\"dependencies\":{\"next\":\"15.0.0\"}}\n",
		"web/app/api/[...all]/route.js":      "export async function GET() {\n  return Response.json({});\n}\n",
		"web/app/[...slug]/route.js":         "export async function GET() {\n  return Response.json({});\n}\n",
		"web/app/api/tools/[...all]/page.js": "export default function Page() {\n  return null;\n}\n",
	}
	return []openBaseCase{
		// AB-1: a base without a written path.
		{name: "an environment variable", base: "process.env.API_URL", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a route with and one without a path before the address", base: "process.env.API_URL", routes: both},
		{name: "with an empty default", base: "process.env.API_URL || ''", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "chosen by its own test", base: "process.env.API_URL ? process.env.API_URL : ''", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "with an origin as default", base: "process.env.API_URL ?? 'http://localhost:3000'", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a constant of another module", base: "API", before: "import { API } from './env.js';\n", files: map[string]string{"src/env.js": "export const API = process.env.API_URL;\n"}, routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "without its last slash", base: "(process.env.API_URL ?? '').replace(/\\/+$/, '')", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a host in an origin", base: "`http://${process.env.API_HOST}:8000`", routes: items, want: []string{"/items 0.7"}, origin: "origin (not resolved statically) assumed to be this repository's server"},
		{name: "every value read", base: "process.env.NODE_ENV === 'test' ? 'http://127.0.0.1:83' : undefined", routes: items, want: []string{"/items 0.9"}},
		{name: "a member of a configuration", base: "settings.apiUrl", before: "const settings = { apiUrl: process.env.API_URL, mode: '/x' };\n", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a variable by its writes", base: "root", before: "let root = '';\nif (process.env.API_URL) {\n  root = process.env.API_URL;\n}\n", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a function that reads the environment", base: "base()", before: "function base() {\n  const url = String(process.env.API_URL || '').trim();\n  if (!url) return '';\n  return url;\n}\n", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a parameter", base: "api_", before: "const make = (url) => axios.create({ baseURL: url });\nconst api_ = '';\nexport const other = make(process.env.API_URL);\n", routes: items, want: []string{"/items 0.9"}},
		// Values other code may write.
		{name: "a member written elsewhere", base: "conf.base", before: "const conf = { base: '' };\nexport const load = (o) => {\n  conf.base = o.base;\n};\n", routes: items, want: []string{"/items 0.3"}, text: "conf.base holds no path, so /items is the whole address"},
		{name: "a member written in another module", base: "conf.base", before: "import { conf } from './conf.js';\n", files: map[string]string{"src/conf.js": "export const conf = { base: '' };\n", "src/load.js": "import { conf } from './conf.js';\nexport async function load() {\n  conf.base = (await (await fetch('/config.json')).json()).base;\n}\n"}, routes: items, want: []string{"/items 0.3"}, text: "conf.base holds no path, so /items is the whole address"},
		{name: "an object given to Object.assign", base: "conf.base", before: "const conf = { base: '' };\nexport const load = (o) => {\n  Object.assign(conf, o);\n};\n", routes: items, want: []string{"/items 0.3"}, text: "conf.base holds no path, so /items is the whole address"},
		{name: "an object given to a function", base: "conf.base", before: "import { fill } from './fill.js';\nconst conf = { base: '' };\nfill(conf);\n", files: map[string]string{"src/fill.js": "export const fill = (o) => {\n  o['ba' + 'se'] = '/v9';\n};\n"}, routes: items, want: []string{"/items 0.3"}, text: "conf.base holds no path, so /items is the whole address", unrun: true},
		{name: "an empty object filled later", base: "conf.base", before: "const conf = {};\nexport const load = (o) => {\n  conf.base = o;\n};\n", routes: items, want: []string{"/items 0.3"}, text: "conf.base holds no path, so /items is the whole address"},
		{name: "a nested object given away", base: "conf.api.base", before: "const conf = { api: { base: '' } };\nexport const seen = [];\nseen.push(conf.api);\n", routes: items, want: []string{"/items 0.3"}, text: "conf.api.base holds no path, so /items is the whole address"},
		{name: "an object of a function that is read, written there", base: "base()", before: "function base() {\n  const conf = { url: '' };\n  conf.url = process.env.API_URL;\n  return conf.url;\n}\n", routes: items, want: []string{"/items 0.3"}, text: "base() holds no path, so /items is the whole address"},
		{name: "an object that is only read", base: "conf.api.base", before: "export const conf = { api: { base: '' }, other: '/x' };\nexport const other = () => conf.other;\n", routes: items, want: []string{"/items 0.9"}},
		// Values that name another host.
		{name: "two hosts", base: "process.env.NODE_ENV === 'test' ? 'https://sandbox.example.com' : 'https://api.example.com'", routes: items, want: []string{"/items 0.7"}, origin: "origin https://api.example.com assumed to be this repository's server; origin https://sandbox.example.com assumed to be this repository's server"},
		{name: "hosts in a table", base: "hosts[process.env.NODE_ENV]", before: "const hosts = { test: 'https://sandbox.example.com', production: 'https://api.example.com' };\n", routes: items, want: []string{"/items 0.7"}, origin: "origin https://api.example.com assumed to be this repository's server; origin https://sandbox.example.com assumed to be this repository's server"},
		{name: "a host as default", base: "process.env.API_URL || 'https://api.example.com'", routes: items, want: []string{"/items 0.8"}, text: whole, origin: "origin https://api.example.com assumed to be this repository's server"},
		// Parameters, patterns.
		{name: "a parameter by the calls of the file", base: "url", before: "const make = (url) => {\n  const api = axios.create({ baseURL: url });\n  return { get: (p) => api.get(p) };\n};\nexport const other = make('/v9');\nconst url = '';\n", routes: items, want: []string{"/items 0.9"}},
		{name: "a name taken out of the environment", base: "API_URL", before: "const { API_URL } = process.env;\n", routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a constant that holds the environment", base: "env.API_URL", before: "const env = process.env;\n", routes: items, want: []string{"/items 0.8"}, text: whole},
		// AB-2: a written path.
		{name: "a path in an environment file", base: "process.env.API_URL", files: map[string]string{".env.example": "API_URL=http://localhost:8000/v1\n"}, routes: []string{"/items", "/v1/items"}, env: []string{"API_URL=http://localhost:8000/v1"}, want: []string{"/v1/items 0.6"}},
		{name: "a path in an environment file, among several", base: "process.env.API_URL", files: map[string]string{".env.example": "API_URL=http://localhost:8000/v1\n"}, routes: []string{"/v1/items", "/v2/items"}, env: []string{"API_URL=http://localhost:8000/v1"}, want: []string{"/v1/items 0.3"}, text: "API_URL ends in /v1, as in .env.example, so /v1/items is the whole address"},
		{name: "a path in a compose file", base: "process.env.API_URL", files: map[string]string{"docker-compose.yml": "services:\n  web:\n    environment:\n      - API_URL=${API_URL:-http://localhost:8000/v1}\n"}, routes: items, env: []string{"API_URL=http://localhost:8000/v1"}, suggests: true},
		{name: "no path in an environment file", base: "process.env.API_URL", files: map[string]string{".env": "API_URL=http://localhost:8000\nOTHER_API_URL=/x\n"}, routes: items, want: []string{"/items 0.8"}, text: whole},
		{name: "a path in an imported data file", base: "config.apiUrl", before: "import config from './config.json' with { type: 'json' };\n", files: map[string]string{"src/config.json": "{\"apiUrl\": \"http://localhost/v9\"}\n"}, routes: []string{"/items", "/v8/items", "/v9/items"}, want: []string{"/v9/items 0.9"}},
		{name: "a path as default", base: "process.env.API_URL || '/v9'", routes: []string{"/items", "/v9/items"}, want: []string{"/v9/items 0.6"}},
		{name: "a path as default, among several", base: "process.env.API_URL || '/v9'", routes: []string{"/v8/items", "/v9/items"}, want: []string{"/v9/items 0.3"}, text: "API_URL is empty or ends in /v9, so /v9/items is the whole address"},
		{name: "a path behind the variable", base: "process.env.API_URL + '/api'", routes: both, want: []string{"/api/items 0.8"}, text: "API_URL holds no path, so /api/items is the whole address"},
		{name: "a path behind the variable, deeper", base: "`${process.env.API_URL}/api/`", routes: []string{"/v1/api/items", "/v2/items"}, want: []string{"/v1/api/items 0.6"}, unrun: true},
		{name: "a path or nothing, all read", base: "process.env.NODE_ENV === 'test' ? '/api' : ''", routes: both, want: []string{"/api/items 0.9", "/items 0.9"}},
		{name: "a function with a path in one return", base: "base()", before: "import { base } from './env.js';\n", files: map[string]string{"src/env.js": read}, routes: both, want: []string{"/api/items 0.8"}, text: "API_URL holds no path, so /api/items is the whole address"},
		// AB-3: the base is not dropped.
		{name: "only the address without the path has a route", base: "process.env.API_URL || '/api'", routes: items, suggests: true},
		{name: "a path behind the variable, no such route", base: "process.env.API_URL + '/api'", routes: items, suggests: true},
		{name: "a member of a call", base: "useConfig('/v9').url", before: "const store = new Map();\nconst useConfig = (url) => {\n  store.set('c', { url });\n  return store.get('c');\n};\n", routes: items, suggests: true},
		{name: "a member of an object made with new", base: "new URL('/v9', 'http://localhost').href", routes: items, suggests: true},
		{name: "a static member of a class", base: "Conf.base", before: "class Conf {\n  static base = '/v9';\n}\n", routes: items, suggests: true},
		{name: "a getter", base: "conf.base", before: "const conf = {\n  get base() {\n    return '/v9';\n  },\n};\n", routes: items, suggests: true},
		{name: "a variable written from itself", base: "base", before: "let base = process.env.API_URL || '';\nif (!base.endsWith('/v9')) base = base + '/v9';\n", routes: items, suggests: true},
		{name: "a variable of a function written from itself", base: "base()", before: "function base() {\n  let url = process.env.API_URL || '';\n  if (!url.endsWith('/v9')) url += '/v9';\n  return url || '';\n}\n", routes: items, suggests: true},
		{name: "defaults written twice", base: "undefined", before: "import './other.js';\naxios.defaults.baseURL = '/v9';\n", files: map[string]string{"src/other.js": "import axios from 'axios';\naxios.defaults.baseURL = '/v8';\n", "src/calls.js": "import axios from 'axios';\nimport './other.js';\naxios.defaults.baseURL = '/v9';\nexport const items = () => axios.get('/items');\n"}, routes: items, suggests: true},
		{name: "defaults written twice, among several", base: "", files: map[string]string{"src/other.js": "import axios from 'axios';\naxios.defaults.baseURL = '/v8';\n", "src/calls.js": "import axios from 'axios';\nimport './other.js';\naxios.defaults.baseURL = '/v9';\nexport const items = () => axios.get('/items');\n"}, routes: []string{"/v9/items", "/v7/items"}, want: []string{"/v9/items 0.3"}, text: "defaults.baseURL is empty or ends in /v9, so /v9/items is the whole address"},
		{name: "a value of another package", base: "readBase()", before: "import { readBase } from 'settings-package';\n", routes: items, suggests: true, unrun: true},
		{name: "a value of another package, as a suffix", base: "readBase()", before: "import { readBase } from 'settings-package';\n", routes: []string{"/api/items"}, want: []string{"/api/items 0.6"}, unrun: true},
		{name: "a variable written from outside", base: "root", before: "let root = '';\nexport const setRoot = (value) => {\n  ({ root } = value);\n};\n", routes: items, suggests: true},
		// clients.base_paths.
		{name: "an empty entry", base: "process.env.API_URL || '/api'", files: map[string]string{"graphvein.yaml": "version: 1\nclients:\n  base_paths:\n    \".\": \"\"\n"}, routes: items, want: []string{"/items 0.9"}, unrun: true},
		{name: "an empty entry and an address below the path", base: "process.env.API_URL || '/api'", files: map[string]string{"graphvein.yaml": "version: 1\nclients:\n  base_paths:\n    \".\": \"\"\n"}, routes: []string{"/api/items"}, want: []string{"/api/items 0.6"}},
		// AB-4: another application's catch-all.
		{name: "the catch-all of another application", base: "process.env.API_URL", files: other, routes: []string{"/other"}},
		{name: "the catch-all of the only application", base: "process.env.API_URL", routes: []string{"/items/*rest", "/:all"}},
	}
}

func (c openBaseCase) write(t *testing.T) string {
	t.Helper()
	server := "const express = require('express');\nconst app = express();\n"
	for _, r := range c.routes {
		server += "app.get('" + r + "', (req, res) => res.json({}));\n"
	}
	files := map[string]string{
		"package.json":        "{\"name\":\"bases\",\"type\":\"module\",\"dependencies\":{\"axios\":\"1.21.0\",\"settings-package\":\"1.0.0\"}}\n",
		"server/package.json": "{\"name\":\"server\",\"dependencies\":{\"express\":\"4.21.2\"}}\n",
		"server/index.cjs":    server + "app.listen(3000);\n",
		"src/calls.js":        "import axios from 'axios';\n" + c.before + "const api = axios.create({ baseURL: " + c.base + " });\nexport const items = () => api.get('/items');\n",
	}
	for f, text := range c.files {
		files[f] = text
	}
	return writeFiles(t, files)
}

// TestOpenBases checks rows AB-1 to AB-4 of docs/extract/clients.md, "Base
// addresses that are not read".
func TestOpenBases(t *testing.T) {
	tags := map[string]int{}
	clients.SetBaseTagHook(func(row string) { tags[row]++ })
	defer clients.SetBaseTagHook(nil)
	t.Run("server", TestServerOfABase)
	for _, c := range openBaseCases() {
		t.Run(c.name, func(t *testing.T) {
			snapshot, _ := pageIndexedAt(t, c.write(t))
			var got []string
			text, origin := "", ""
			for _, n := range snapshot.Nodes {
				if n.Kind != "client_call" || !strings.HasSuffix(n.QualifiedName, "GET '/items'") {
					continue
				}
				for _, e := range snapshot.Edges {
					if e.Kind == "calls_route" && e.Source == n.Identity {
						got = append(got, fmt.Sprintf("%s %v", strings.NewReplacer("%2F", "/", "%3A", ":").Replace(e.Target[strings.Index(e.Target, "GET%20")+6:]), e.Confidence))
					}
				}
				for _, a := range clients.LinkAssumptions(n.Attributes, "") {
					if a.ID == clients.AssumeOpenBase {
						text = a.Text
					}
					if a.ID == clients.LinkAssumptionOrigin {
						origin = strings.TrimPrefix(origin+"; "+a.Text, "; ")
					}
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("links %v, want %v", got, c.want)
			}
			if text != c.text {
				t.Errorf("text %q, want %q", text, c.text)
			}
			if origin != c.origin {
				t.Errorf("origin %q, want %q", origin, c.origin)
			}
			suggested := ""
			for _, d := range snapshot.Diagnostics {
				if d.Code == clients.BasePathDiagnostic {
					suggested = d.Message
				}
			}
			if c.suggests != (suggested != "") {
				t.Errorf("suggestion %q, want one: %v", suggested, c.suggests)
			}
		})
	}
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, m := range regexp.MustCompile(`(?m)^\| (AB-\d) \|`).FindAllStringSubmatch(string(data), -1) {
		rows = append(rows, m[1])
	}
	if !slices.Equal(rows, clients.BaseRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.BaseRows)
	}
	for _, row := range clients.BaseRows {
		if tags[row] == 0 {
			t.Errorf("row %s not reported", row)
		}
	}
}

// TestOpenBasesOracle sends the call of every case with axios 1.21.0
// (GRAPHVEIN_AXIOS_ORACLE), once with every environment variable unset and
// once with an origin in it. What is sent must be the path of a link, and
// each link the path of one run, unless there is none.
func TestOpenBasesOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_AXIOS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_AXIOS_ORACLE is not set")
	}
	compared := 0
	for _, c := range openBaseCases() {
		if c.unrun {
			continue
		}
		root := c.write(t)
		if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		driver := "import axios from 'axios';\nlet sent = '';\naxios.defaults.adapter = async (config) => { sent = axios.getUri(config); return { data: {}, status: 200, statusText: 'OK', headers: {}, config }; };\nconst { items } = await import('./src/calls.js');\nawait items();\nconsole.log(JSON.stringify(new URL(sent, 'http://page.example').pathname));\n"
		if err := os.WriteFile(filepath.Join(root, "driver.mjs"), []byte(driver), 0o600); err != nil {
			t.Fatal(err)
		}
		sent := map[string]bool{}
		for _, env := range [][]string{{"NODE_ENV=production"}, {"NODE_ENV=test", "API_URL=http://api.example", "API_HOST=api.example"}} {
			command := exec.Command("node", "driver.mjs")
			command.Dir = root
			if c.env != nil && env[0] == "NODE_ENV=test" {
				env = append(slices.Clone(env), c.env...)
			}
			command.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
			out, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", c.name, err, out)
			}
			var p string
			if err := json.Unmarshal(out, &p); err != nil {
				t.Fatalf("%s: %s", c.name, out)
			}
			sent[p] = true
		}
		for _, w := range c.want {
			compared++
			if p, _, _ := strings.Cut(w, " "); !sent[p] {
				t.Errorf("%s: links %s, axios sends %v", c.name, p, sent)
			}
		}
		t.Logf("%s: axios sends %v, links %v", c.name, sent, c.want)
	}
	t.Logf("open base oracle: %d links compared", compared)
}

// openBaseConfidence is the confidence of a link that has c but for rows AB-1,
// AB-2 and AB-6: a row's band when the call's base is left out.
func openBaseConfidence(attrs map[string]any, c float64) float64 {
	assumes := clientsAssumes(attrs)
	if slices.Contains(assumes, clients.AssumeOwnServer) {
		c = min(c, clients.OwnServerBand())
	}
	if slices.Contains(assumes, clients.AssumeNextBase) {
		c = min(c, 0.3)
	}
	if !slices.Contains(assumes, clients.AssumeOpenBase) {
		return c
	}
	for _, p := range attrs["paths"].([]any) {
		if b := clients.StoredBase(p.(map[string]any)); b.Path != "" || b.Form != "" {
			return min(c, clients.OpenPathBand())
		}
	}
	return min(c, clients.OpenBaseBand())
}

// TestServerOfABase checks whose server a base names: programs shaped as
// four public projects whose links an adjudication found wrong, and as three
// whose proxy takes the path of the base off again (rows AB-2 and AB-6).
func TestServerOfABase(t *testing.T) {
	next := func(name, page string, more map[string]string) map[string]string {
		files := map[string]string{
			"package.json":              "{\"name\":\"site\",\"scripts\":{\"dev\":\"next dev\"},\"dependencies\":{\"next\":\"15.0.0\"}}\n",
			"app/page.jsx":              "'use client';\nexport default function Page() {\n  const load = () => " + page + ";\n  return <button onClick={load}>x</button>;\n}\n",
			"app/" + name + "/route.js": "export async function GET() {\n  return Response.json({});\n}\n",
		}
		for f, text := range more {
			files[f] = text
		}
		return files
	}
	server := func(path string, more map[string]string) map[string]string {
		files := map[string]string{
			"web/package.json":  "{\"name\":\"web\"}\n",
			"web/src/app.js":    "export const load = () => fetch(`${import.meta.env.VITE_API_URL}/user`);\n",
			"back/package.json": "{\"name\":\"back\",\"dependencies\":{\"express\":\"4.21.2\"}}\n",
			"back/server.js":    "const express = require('express');\nconst app = express();\napp.get('" + path + "', (req, res) => res.json({}));\napp.listen(8080);\n",
		}
		for f, text := range more {
			files[f] = text
		}
		return files
	}
	const own = "fetch(`${process.env.NEXT_PUBLIC_API_URL}/api/items`)"
	for _, c := range []struct {
		name  string
		files map[string]string
		// want is the confidence of the one link, 0 for none.
		want float64
		text string
	}{
		// The four wrong links.
		{"a compose file and a Dockerfile give the path", server("/user", map[string]string{"compose.yaml": "services:\n  web:\n    build:\n      args:\n        VITE_API_URL: https://a-8080.example.dev/api/v1\n", "web/Dockerfile": "ARG VITE_API_URL=https://a-8080.example.dev/api/v1\n"}), 0, ""},
		{"only the application's own catch-all", next("api/[...rest]", own, map[string]string{".env.local": "NEXT_PUBLIC_API_URL=http://localhost:8080\n"}), 0, ""},
		{"a rewrite sends requests on to the setting", next("api/items", own, map[string]string{"next.config.mjs": "export default {\n  async rewrites() {\n    return [{ source: '/back/:path*', destination: `${process.env.NEXT_PUBLIC_API_URL}/:path*` }];\n  },\n};\n"}), 0, ""},
		{"an environment file names another host", next("api/items", own, map[string]string{"web-app.env.local": "NEXT_PUBLIC_API_URL=https://auth.example.com\n"}), 0, ""},
		// The same application without that evidence.
		{"the default names another port", next("api/items", "fetch(`${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:3040'}/api/items`)", nil), 0, ""},
		{"no file names a host", next("api/items", own, nil), clients.OwnServerBand(), "NEXT_PUBLIC_API_URL points to this application itself, so /api/items is its own route"},
		{"the application's own port", next("api/items", own, map[string]string{".env": "NEXT_PUBLIC_API_URL=http://localhost:3000\n"}), clients.OwnServerBand(), "NEXT_PUBLIC_API_URL points to this application itself, so /api/items is its own route"},
		{"the catch-all without another host", next("api/[...rest]", own, nil), 0, ""},
		// A proxy takes the path off.
		{"nginx rewrites the path away", server("/user", map[string]string{"compose.yaml": "services:\n  web:\n    build:\n      args:\n        - VITE_API_URL=/api/v1\n", "deploy/nginx.conf": "server {\n  location /api/v1/ {\n    rewrite ^/api/v1/(.*)$ /$1 break;\n    proxy_pass http://back:8080;\n  }\n}\n"}), clients.OpenPathBand(), "VITE_API_URL ends in /api/v1, as in compose.yaml, which deploy/nginx.conf removes, so the server gets /user"},
		{"nginx passes the rest on", server("/user", map[string]string{"compose.yaml": "services:\n  web:\n    build:\n      args:\n        - VITE_API_URL=/api\n", "deploy/nginx.conf": "server {\n  location /api/ {\n    proxy_pass http://back:8080/;\n  }\n}\n"}), clients.OpenPathBand(), "VITE_API_URL ends in /api, as in compose.yaml, which deploy/nginx.conf removes, so the server gets /user"},
		{"nginx keeps the path", server("/user", map[string]string{"compose.yaml": "services:\n  web:\n    build:\n      args:\n        - VITE_API_URL=/api\n", "deploy/nginx.conf": "server {\n  location /api/ {\n    proxy_pass http://back:8080;\n  }\n}\n"}), 0, ""},
		{"Caddy handles the path, a bundler gives it", server("/user", map[string]string{"web/config/vite.config.base.ts": "export default {\n  define: {\n    'import.meta.env.VITE_API_URL': process.env.VITE_API_URL || '\\'/api/\\'',\n  },\n};\n", "Caddyfile": ":80 {\n  handle_path /api/* {\n    reverse_proxy back:8080\n  }\n}\n"}), clients.OpenPathBand(), "VITE_API_URL ends in /api, as in web/config/vite.config.base.ts, which Caddyfile removes, so the server gets /user"},
		{"a separate server", server("/user", nil), clients.OpenBaseBand(), "VITE_API_URL holds no path, so /user is the whole address"},
	} {
		t.Run(c.name, func(t *testing.T) {
			snapshot, _ := pageIndexedAt(t, writeFiles(t, c.files))
			got, text := 0.0, ""
			for _, e := range snapshot.Edges {
				if e.Kind == "calls_route" {
					got += e.Confidence
				}
			}
			for _, n := range snapshot.Nodes {
				if n.Kind == "client_call" && got > 0 {
					for _, a := range clients.LinkAssumptions(n.Attributes, "") {
						if a.ID == clients.AssumeOpenBase || a.ID == clients.AssumeOwnServer {
							text += a.Text
						}
					}
				}
			}
			if got != c.want || text != c.text {
				t.Errorf("link at %v %q, want %v %q", got, text, c.want, c.text)
			}
		})
	}
}
