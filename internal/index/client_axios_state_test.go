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
)

// What an axios object's interceptors and settings make of an address over
// time (rows IW-1 to IW-U and AX-G3 of docs/extract/clients.md): conditions
// decided before and after a write, several interceptors, interceptors that
// are removed or never registered, instances made from others.

// axiosState is one program: want holds the address of every exported call
// of src/calls.js, "" for one that is not read.
type axiosState struct {
	name  string
	files map[string]string
	want  map[string]string
}

const (
	stateAPI   = "import axios from 'axios';\nexport const api = axios.create();\n"
	stateCalls = "import { api } from './api.js';\nexport const items = () => api.get('/items');\nexport const login = () => api.get('/auth/login');\n"
	stateOther = "import './rewrite.js';\n"
	statePre   = "import { api } from './api.js';\napi.interceptors.request.use((config) => {\n  config.url = '/api' + config.url;\n  return config;\n});\n"
)

func axiosStates() []axiosState {
	// one is an interceptor of the object, in its module.
	one := func(name, body, items, login string) axiosState {
		return axiosState{name: name, files: map[string]string{
			"src/api.js":   stateAPI + "api.interceptors.request.use((config) => {\n" + body + "\n  return config;\n});\n",
			"src/calls.js": stateCalls,
		}, want: map[string]string{"items": items, "login": login}}
	}
	two := func(name, first, second, items, login string) axiosState {
		s := one(name, first, items, login)
		s.files["src/api.js"] += "api.interceptors.request.use((config) => {\n" + second + "\n  return config;\n});\n"
		return s
	}
	after := func(name, code, items string) axiosState {
		s := one(name, "  config.url = '/api' + config.url;", items, "")
		if items != "" {
			s.want["login"] = "/api/auth/login"
		}
		s.files["src/api.js"] += code
		return s
	}
	registered := func(name, items string, files map[string]string) axiosState {
		login := ""
		if items != "" {
			login = "/api/auth/login"
		}
		s := axiosState{name: name, files: map[string]string{"src/api.js": stateAPI, "src/calls.js": stateCalls, "src/rewrite.js": statePre}, want: map[string]string{"items": items, "login": login}}
		for f, text := range files {
			s.files[f] = text
		}
		return s
	}
	made := func(name, api, items string) axiosState {
		return axiosState{name: name, files: map[string]string{
			"src/api.js":   "import axios from 'axios';\n" + api,
			"src/calls.js": "import { api } from './api.js';\nexport const items = () => api.get('/items');\n",
		}, want: map[string]string{"items": items}}
	}
	return []axiosState{
		// A condition is decided on the address it reads.
		one("either branch writes", "  if (config.url.startsWith('/auth')) {\n    config.url = '/a' + config.url;\n  } else {\n    config.url = '/b' + config.url;\n  }", "/b/items", "/a/auth/login"),
		one("early return after a write", "  if (config.url.startsWith('/auth')) {\n    config.url = '/x' + config.url;\n    return config;\n  }\n  config.url = '/api' + config.url;", "/api/items", "/x/auth/login"),
		one("tested after the write", "  config.url = '/api' + config.url;\n  const full = config.url.startsWith('/api');\n  if (full) {\n    config.baseURL = '/v2';\n  }", "/v2/api/items", "/v2/api/auth/login"),
		one("tested before, used after", "  const bare = !config.url.startsWith('/api');\n  config.url = '/api' + config.url;\n  if (bare) {\n    config.baseURL = '/v2';\n  }", "/v2/api/items", "/v2/api/auth/login"),
		one("a pattern tested on the first address", "  const { url } = { url: 1 };\n  const auth = /^\\/auth/.test(config.url);\n  config.url = '/api' + config.url;\n  if (auth) {\n    config.url = '/x' + config.url;\n  }", "/api/items", "/x/api/auth/login"),
		// A name keeps the address it was bound to.
		one("the first address written back", "  const original = config.url;\n  config.url = '/api' + config.url;\n  if (original.startsWith('/auth')) {\n    config.url = original;\n  }", "/api/items", ""),
		one("the first address written back always", "  const original = config.url;\n  config.url = '/api' + config.url;\n  config.url = original;", "", ""),
		one("the first address in a second text", "  const original = config.url;\n  config.url = '/api' + config.url;\n  config.url = '/v2' + original;", "", ""),
		one("the address through a name", "  const url = config.url;\n  config.url = '/api' + url;", "/api/items", "/api/auth/login"),
		one("the address through a name in a template", "  const url = config.url || '';\n  if (!url.startsWith('/auth')) {\n    config.url = `/api${url}`;\n  }", "/api/items", "/auth/login"),
		one("a query on the first address", "  const url = config.url + '?a=1';\n  config.url = '/api' + config.url;\n  config.url = url;", "", ""),
		// A query behind the address belongs to it.
		one("a condition after a query", "  config.url = config.url + '?a=/auth';\n  if (config.url.includes('/auth')) {\n    config.url = '/x' + config.url;\n  } else {\n    config.url = '/b' + config.url;\n  }", "", ""),
		one("a pattern after a query", "  config.url += '?a=1';\n  if (/s$/.test(config.url)) {\n    config.url = '/x' + config.url;\n  }", "", ""),
		one("the start after a query", "  config.url = config.url + '?a=/auth';\n  if (config.url.startsWith('/auth')) {\n    config.url = '/x' + config.url;\n  }", "/items", "/x/auth/login"),
		one("a start with the query", "  config.url = config.url + '?a=/auth';\n  if (config.url.startsWith('/items?a')) {\n    config.url = '/x' + config.url;\n  }", "", ""),
		one("a name bound before the query", "  const url = config.url;\n  config.url = config.url + '?a=/auth';\n  if (url.includes('/auth')) {\n    config.url = '/x' + config.url;\n  }", "/items", "/x/auth/login"),
		one("two queries", "  config.url += (config.url.includes('?') ? '&' : '?') + 'a=1';\n  config.url += (config.url.includes('?') ? '&' : '?') + 'b=1';", "/items", "/auth/login"),
		// axios runs the last registered interceptor first.
		two("a condition on what another writes", "  if (config.url.startsWith('/api')) {\n    config.baseURL = '/v2';\n  }", "  config.url = '/api' + config.url;", "", ""),
		two("a write before a condition of another", "  config.url = '/api' + config.url;", "  if (config.url.startsWith('/auth')) {\n    config.baseURL = '/v2';\n  }", "", ""),
		two("a write under a condition beside another condition", "  if (config.url.includes('login')) {\n    config.baseURL = '/v2';\n  }", "  if (config.url.startsWith('/auth')) {\n    config.url = '/api' + config.url;\n  }", "", ""),
		two("a write beside one that keeps the address", "  config.headers.a = '1';", "  config.url = '/api' + config.url;", "/api/items", "/api/auth/login"),
		// Interceptors that are removed again.
		after("ejected", "api.interceptors.request.eject(0);\n", ""),
		after("cleared", "api.interceptors.request.clear();\n", ""),
		after("cleared through a name", "const { request } = api.interceptors;\nrequest.clear();\n", ""),
		after("a response interceptor ejected", "api.interceptors.response.eject(0);\n", "/api/items"),
		// Registered in a module of its own.
		registered("no module loads the registration", "", nil),
		registered("only a module nothing loads imports the registration", "", map[string]string{"src/old.js": stateOther}),
		registered("a dynamic import may load the registration", "", map[string]string{"src/boot.js": "export const boot = () => import('./rewrite.js');\n"}),
		registered("the calling module loads the registration", "/api/items", map[string]string{"src/calls.js": stateOther + stateCalls}),
		registered("the calling module loads it through another", "/api/items", map[string]string{"src/setup.js": stateOther, "src/calls.js": "import './setup.js';\n" + stateCalls}),
		registered("the entry of a page loads the registration", "/api/items", map[string]string{"src/main.js": stateOther + "import './calls.js';\n", "index.html": "<html><body><script type=\"module\" src=\"/src/main.js\"></script></body></html>\n"}),
		registered("the entry of a build loads the registration", "/api/items", map[string]string{"src/main.js": stateOther + "import './calls.js';\n", "webpack.config.cjs": "module.exports = { entry: { app: './src/main.js' } };\n"}),
		// Instances made from instances.
		made("an instance of an instance", "const first = axios.create({ baseURL: '/v1' });\nexport const api = first.create({});\n", "/v1/items"),
		made("an instance of an instance with a base", "const first = axios.create({ baseURL: '/v1' });\nexport const api = first.create({ baseURL: '/v2' });\n", "/v2/items"),
		made("an instance of an instance without settings", "const first = axios.create({ baseURL: '/v1' });\nexport const api = first.create();\n", "/v1/items"),
		made("two steps", "const first = axios.create({ baseURL: '/v1' });\nconst second = first.create({ timeout: 5 });\nexport const api = second.create();\n", "/v1/items"),
		made("an instance of an instance whose base is written", "const first = axios.create({ baseURL: '/v1' });\nfirst.defaults.baseURL = '/v2';\nexport const api = first.create();\n", ""),
	}
}

var stateRoutes = []string{"/items", "/api/items", "/v1/items", "/v2/items", "/v2/api/items", "/a/items", "/b/items", "/auth/login", "/api/auth/login", "/a/auth/login", "/b/a/auth/login", "/x/auth/login", "/api/x/auth/login", "/x/api/auth/login", "/v2/api/auth/login"}

func (s axiosState) write(t *testing.T) string {
	t.Helper()
	server := "const express = require('express');\nconst app = express();\n"
	for _, r := range stateRoutes {
		server += "app.get('" + r + "', (req, res) => res.json({}));\n"
	}
	files := map[string]string{"server.cjs": server + "app.listen(3000);\n", "package.json": "{\"name\":\"axios-state\",\"type\":\"module\",\"dependencies\":{\"axios\":\"1.21.0\",\"express\":\"4.21.2\"}}\n"}
	for f, text := range s.files {
		files[f] = text
	}
	return writeFiles(t, files)
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestClientAxiosState(t *testing.T) {
	for _, sc := range axiosStates() {
		t.Run(sc.name, func(t *testing.T) {
			snapshot, _ := pageIndexedAt(t, sc.write(t))
			nodes, edges := pageCalls(snapshot)
			names := regexp.MustCompile(`export const (\w+) = \(\) => api`)
			for i, line := range strings.Split(sc.files["src/calls.js"], "\n") {
				m := names.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				want, ok := sc.want[m[1]]
				if !ok {
					t.Fatalf("%s has no expectation", m[1])
				}
				key := fmt.Sprintf("src/calls.js:%d", i+1)
				got := ""
				if len(edges[key]) == 1 && edges[key][0].Confidence == 0.9 {
					got = strings.ReplaceAll(strings.TrimPrefix(edges[key][0].Target, "route:server.cjs#GET%20"), "%2F", "/")
				} else if len(edges[key]) > 0 {
					got = fmt.Sprint(edges[key])
				}
				if got != want {
					t.Errorf("%s links %q, want %q (%v)", m[1], got, want, nodes[key].Attributes)
				}
			}
		})
	}
}

// TestClientAxiosStateOracle sends every call of these programs with axios
// itself (GRAPHVEIN_AXIOS_ORACLE, as TestClientAxiosShapesOracle): an
// address that is read must be the one sent. Of a page or a build only the
// entry is run, before the calls.
func TestClientAxiosStateOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_AXIOS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_AXIOS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		node = "node"
	}
	compared, unread := 0, 0
	for _, sc := range axiosStates() {
		root := sc.write(t)
		if err := os.Symlink(filepath.Join(modules, "node_modules"), filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		entry := ""
		if sc.files["src/main.js"] != "" {
			entry = "await import('./src/main.js');\n"
		}
		driver := "import axios from 'axios';\nlet sent = '';\naxios.defaults.adapter = async (config) => { sent = axios.getUri(config).split('?')[0]; return { data: {}, status: 200, statusText: 'OK', headers: {}, config }; };\n" + entry +
			"const calls = await import('./src/calls.js');\nconst out = {};\nfor (const k of Object.keys(calls)) { await calls[k](); out[k] = sent; }\nconsole.log(JSON.stringify(out));\n"
		if err := os.WriteFile(filepath.Join(root, "driver.mjs"), []byte(driver), 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(node, "driver.mjs")
		command.Dir = root
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", sc.name, err, out)
		}
		var sent map[string]string
		if err := json.Unmarshal(out, &sent); err != nil {
			t.Fatalf("%s: %v\n%s", sc.name, err, out)
		}
		names := make([]string, 0, len(sc.want))
		for n := range sc.want {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			if want := sc.want[n]; want == "" {
				unread++
				t.Logf("%s: %s not read, axios sends %s", sc.name, n, sent[n])
			} else if compared++; sent[n] != want {
				t.Errorf("%s: %s: axios sends %s, Graphvein reads %s", sc.name, n, sent[n], want)
			}
		}
	}
	t.Logf("axios state oracle: %d addresses compared, %d not read, over %d programs", compared, unread, len(axiosStates()))
}
