package clients

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/testscope"
)

// TestAxiosAuditKeys keeps the key lists of the audit consistent: the
// URL-keeping keys are axios request config keys, and the refused ones are
// exactly the list docs/extract/clients.md names. With
// GRAPHVEIN_AXIOS_ORACLE (a directory holding node_modules/axios 1.21.0)
// the config keys are read from axios's index.d.ts (AxiosRequestConfig).
func TestAxiosAuditKeys(t *testing.T) {
	var refused []string
	for _, k := range axiosConfigKeys {
		if !axiosKeepsURL[k] {
			refused = append(refused, k)
		}
	}
	for k := range axiosKeepsURL {
		if !axiosConfigKey[k] {
			t.Errorf("URL-keeping key %s is no axios request config key", k)
		}
	}
	sort.Strings(refused)
	want := []string{"adapter", "allowAbsoluteUrls", "allowedSocketPaths", "baseURL", "beforeRedirect", "env", "family", "fetchOptions", "lookup", "method", "params", "paramsSerializer", "socketPath", "transformRequest", "transport", "url"}
	if !slices.Equal(refused, want) {
		t.Errorf("refused keys %v, want %v", refused, want)
	}
	for _, k := range []string{"__proto__", "constructor", "prototype"} {
		if keyKeepsURL(k) {
			t.Errorf("%s is admitted", k)
		}
	}
	dir := os.Getenv("GRAPHVEIN_AXIOS_ORACLE")
	if dir == "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "node_modules", "axios", "index.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "export interface AxiosRequestConfig")
	if start < 0 {
		t.Fatal("no AxiosRequestConfig")
	}
	body := text[strings.Index(text[start:], "{")+start+1:]
	var keys []string
	level := 0
	for _, line := range strings.Split(body, "\n") {
		if level == 0 {
			if strings.HasPrefix(strings.TrimSpace(line), "}") {
				break
			}
			if m := regexp.MustCompile(`^  ([A-Za-z_]+)\??:`).FindStringSubmatch(line); m != nil {
				keys = append(keys, m[1])
			}
		}
		level += strings.Count(line, "{") - strings.Count(line, "}")
	}
	got := append([]string(nil), axiosConfigKeys...)
	sort.Strings(got)
	sort.Strings(keys)
	if !slices.Equal(got, keys) {
		t.Errorf("axios config keys %v, index.d.ts has %v", got, keys)
	}
}

// TestAxiosAuditForms runs the audit on single files: the admitted forms
// give no row, every other form gives WO-R3 (interceptors) or WO-R4
// (defaults).
func TestAxiosAuditForms(t *testing.T) {
	use := func(fn string) string {
		return "import axios from 'axios';\naxios.interceptors.request.use(" + fn + ");\n"
	}
	for _, tc := range []struct{ name, src, row string }{
		// Admitted.
		{"headers write", "axios.defaults.headers.common['A'] = 'b';\ndelete axios.defaults.headers.common['A'];\n", ""},
		{"credential write", "axios.defaults.withXSRFToken = false;\naxios.defaults.withCredentials = true;\n", ""},
		{"proxy on an instance", "instance.defaults.proxy = proxyConfig;\n", ""},
		{"call of a defaults function", "const users = request.defaults({ baseUrl: process.env.USERS_URL });\n_.defaults(a, b);\n", ""},
		{"no axios key", "metadata.defaults.get(environment.id);\nconfig.defaults.userId = defaults.user_id ?? '';\n", ""},
		{"typed parameter beside an alias", "const d = cfg.defaults;\nconst y = d.timeout;\nconst f = (d: T): R => d.baseURL;\n", "WO-R4"},
		{"read alias beside a parameter", "function apply(defaults: Record<string, unknown>) {\n  return defaults;\n}\nconst d = cfg.defaults;\nif (d) { y = d.timeout; }\n", ""},
		{"commented computed", "// axios['defaults'].baseURL = '/v2';\n", ""},
		{"read alias", "const defaults = data.defaults ?? {};\nconfig.defaults.userId = defaults.user_id ?? '';\nif (defaults) { x = defaults.app_id; }\n", ""},
		{"destructured alias", "const { fields = F, defaults = get().interface } = options;\nconst a = defaults.modelSelect;\n", ""},
		{"renamed pattern", "const { interface: defaults } = configDefaults;\nconst b = defaults.playground;\n", ""},
		{"typed parameter", "function apply(target: T, defaults: Record<string, unknown>) {\n  for (const [k, v] of Object.entries(defaults)) target[k] = v;\n}\n", ""},
		{"object key", "const options = { defaults: redisOptions };\nnew Cluster(nodes, { defaults: redisOptions });\ninterface X { defaults?: string; interceptors: number }\n", ""},
		{"spread variable", "const props = { ...defaults, ...overrides };\n", ""},
		{"response interceptor", "axios.interceptors.response.use((r) => r, async (error) => { const c = error.config; c.url = '/x'; return axios(c); });\n", ""},
		{"eject", "axios.interceptors.request.eject(id);\napi.interceptors.request.clear();\n", ""},
		{"header interceptor", use("async (config) => {\n  const token = await refresh(config.url);\n  if (token) {\n    setHeader(config, token);\n  }\n  (config as R)._generation ??= next();\n  return config;\n}") + "const setHeader = (config: C, token: string) => {\n  const headers = (config.headers ?? {}) as Record<string, string>;\n  headers['Authorization'] = `Bearer ${token}`;\n  config.headers = headers;\n};\n", ""},
		{"tracking interceptor", use("(config) => {\n  try {\n    const base = new URL(config.baseURL ?? '.', window.location.href);\n    const url = new URL(config.url ?? '', base);\n    if (url.origin !== window.location.origin || !url.pathname.includes('/api/')) return config;\n    for (const [name, value] of Object.entries(headersOf(session.peek()))) {\n      if (!config.headers.has(name)) config.headers.set(name, value);\n    }\n  } catch {\n    // never changes the request\n  }\n  return config;\n}"), ""},
		{"rejecting handler", use("async (config) => {\n  if (cachedToken) {\n    config.headers = config.headers ?? {};\n    config.headers.Authorization = `Bearer ${cachedToken}`;\n  }\n  return config;\n}, (error) => {\n  return Promise.reject(error);\n}"), ""},
		{"named function", "function addHeader(config) {\n  config.headers['x'] = '1';\n  return config;\n}\naxios.interceptors.request.use(addHeader);\n", ""},
		{"expression body", use("(c) => c"), ""},
		{"spread return in a body", use("async (config) => {\n  const signal = c.signal;\n  if (x) return { ...config, timeout: 5 };\n  return {\n    ...config,\n    signal,\n  };\n}"), ""},
		{"spread return as the expression", use("(config) => ({ ...config, withCredentials: true })"), "WO-R3"},
		{"read-only arrow", use("(config) => {\n  const seen = known.some((k) => config.url!.includes(k));\n  return config;\n}"), ""},
		{"getUri", use("(config) => {\n  const u = axios.getUri(config);\n  return config;\n}"), ""},
		// Refused defaults forms (review finding A1 and the closed list).
		{"alias write", "const d = axios.defaults;\nd.baseURL = '/v2';\n", "WO-R4"},
		{"destructured write", "const { defaults } = axios;\ndefaults.baseURL = '/v2';\n", "WO-R4"},
		{"computed", "axios['defaults'].baseURL = '/v2';\n", "WO-R4"},
		{"computed key after defaults", "axios.defaults['baseURL'] = '/v2';\n", "WO-R4"},
		{"unrecorded baseURL write", "axios.defaults.baseURL = '/v2';\n", "WO-R4"},
		{"params write", "axios.defaults.params = { v: 2 };\n", "WO-R4"},
		{"adapter write", "axios.defaults.adapter = custom;\n", "WO-R4"},
		{"replaced", "axios.defaults = { baseURL: '/v2' };\n", "WO-R4"},
		{"merged", "Object.assign(axios.defaults, { baseURL: '/v2' });\n", "WO-R4"},
		{"merged literal key", "Object.assign(axios, { defaults: { baseURL: '/v2' } });\n", "WO-R4"},
		{"alias handed on", "const defaults = schedule?.workspace?.defaults;\nrun({ selections: defaults ?? undefined });\n", "WO-R4"},
		{"alias in a ternary branch", "const defaults = s?.w?.defaults;\nconst x = { a: !sealed ? (defaults ?? undefined) : undefined };\n", "WO-R4"},
		{"alias passed", "const d = api.defaults;\nconfigure(d);\n", "WO-R4"},
		{"prototype", "axios.defaults.__proto__ = other;\n", "WO-R4"},
		{"parameter pattern", "const setup = ({ defaults }) => { defaults.baseURL = '/v2'; };\n", "WO-R4"},
		// Refused interceptors forms (review findings A2, A3).
		{"optional chain", "axios.interceptors?.request.use((c) => c);\n", "WO-R3"},
		{"destructured manager", "const { request: r } = axios.interceptors;\nr.use((c) => c);\n", "WO-R3"},
		{"alias manager", "const m = axios.interceptors.request;\nm.use((c) => c);\n", "WO-R3"},
		{"computed manager", "axios['interceptors'].request.use((c) => c);\n", "WO-R3"},
		{"url write", use("(c) => {\n  c.url = '/v2' + c.url;\n  return c;\n}"), "WO-R3"},
		{"destructuring target", use("(config) => {\n  [config.url] = ['/v2' + config.url];\n  return config;\n}"), "WO-R3"},
		{"delete url", use("(config) => {\n  delete config.url;\n  return config;\n}"), "WO-R3"},
		{"method write", use("(config) => {\n  config.method = 'post';\n  return config;\n}"), "WO-R3"},
		{"params mutation", use("(config) => {\n  config.params.set('v', '2');\n  return config;\n}"), "WO-R3"},
		{"spread return", use("(config) => ({ ...config, baseURL: '/v2' })"), "WO-R3"},
		{"spread return of a URL", use("(config) => {\n  return { ...config, url: s };\n}"), "WO-R3"},
		{"spread return of params", use("(config) => {\n  return { ...config, params: s };\n}"), "WO-R3"},
		{"spread return shorthand baseURL", use("(config) => {\n  return { ...config, baseURL };\n}"), "WO-R3"},
		{"spread return with a second spread", use("(config) => {\n  return { ...config, ...rest };\n}"), "WO-R3"},
		{"spread return after a key", use("(config) => {\n  return { signal: s, ...config };\n}"), "WO-R3"},
		{"spread return of another object", use("(config) => {\n  return { ...other, signal: s };\n}"), "WO-R3"},
		{"spread return with a quoted key", use("(config) => {\n  return { ...config, 'url': s };\n}"), "WO-R3"},
		{"spread return with a computed key", use("(config) => {\n  return { ...config, [k]: s };\n}"), "WO-R3"},
		{"spread return with a getter", use("(config) => {\n  return { ...config, get url() { return s; } };\n}"), "WO-R3"},
		{"spread return of a prototype", use("(config) => {\n  return { ...config, __proto__: s };\n}"), "WO-R3"},
		{"arrow that hides the config", use("(config) => {\n  list.some((config) => config.url);\n  return config;\n}"), "WO-R3"},
		{"arrow giving the config", use("(config) => {\n  later(() => config);\n  return config;\n}"), "WO-R3"},
		{"getUri of another object", use("(config) => {\n  const u = client.getUri(config);\n  return config;\n}"), "WO-R3"},
		{"getUri with a second argument", use("(config) => {\n  const u = axios.getUri(config, x);\n  return config;\n}"), "WO-R3"},
		{"getUri on a shadowed name", "function f(axios) {\n  return axios;\n}\n" + use("(config) => {\n  const u = axios.getUri(config);\n  return config;\n}"), "WO-R3"},
		{"imported helper not resolved", "import { check } from './check';\n" + use("(config) => {\n  check(config);\n  return config;\n}"), "WO-R3"},
		{"other return", use("(config) => {\n  if (x) return other;\n  return config;\n}"), "WO-R3"},
		{"no final return", use("(config) => {\n  config.headers.a = '1';\n}"), "WO-R3"},
		{"alias of the config", use("(config) => {\n  const c = config;\n  c.url = '/v2';\n  return config;\n}"), "WO-R3"},
		{"reassigned function", "function addHeader(config) {\n  config.headers['x'] = '1';\n  return config;\n}\naddHeader = (c) => { c.url = '/v2' + c.url; return c; };\naxios.interceptors.request.use(addHeader);\n", "WO-R3"},
		{"imported function", "import { rewrite } from './rewrite';\naxios.interceptors.request.use(rewrite);\n", "WO-R3"},
		{"helper writing the url", "function fix(c) {\n  c.url = '/v2' + c.url;\n}\n" + use("(config) => {\n  fix(config);\n  return config;\n}"), "WO-R3"},
		{"resuming onRejected", use("(c) => c, (e) => ({ url: '/v2/api/plain' })"), "WO-R3"},
		{"options argument", use("(c) => c, null, { runWhen: () => true }"), "WO-R3"},
		{"closure", use("(config) => {\n  later(() => { config.url = '/v2'; });\n  return config;\n}"), "WO-R3"},
		{"this", use("function (config) {\n  this.x = 1;\n  return config;\n}"), "WO-R3"},
		{"regex", use("(config) => {\n  const ok = /api/.test(config.url);\n  return config;\n}"), "WO-R3"},
	} {
		sources := map[string][]byte{"src/a.ts": []byte(tc.src)}
		a := auditAxios(sources, testscope.Rules{}, nil, nil, nil, nil)
		if a.row != tc.row {
			t.Errorf("%s: row %q (%s), want %q", tc.name, a.row, a.site, tc.row)
		}
	}
}

// TestAxiosAuditScripts reads the script blocks of component and page
// files (review finding D2), and test files not at all.
func TestAxiosAuditScripts(t *testing.T) {
	for _, tc := range []struct{ file, src, row string }{
		{"src/Page.astro", "---\nimport axios from 'axios';\naxios.defaults.baseURL = '/v2';\n---\n<p>x</p>\n", "WO-R4"},
		{"src/Page.astro", "---\nconst a = 1;\n---\n<script>\naxios.interceptors.request.use((c) => { c.url = 'x'; return c; });\n</script>\n", "WO-R3"},
		{"src/App.vue", "<template><p>Reset to defaults, don't worry</p></template>\n<script setup>\nconst x = 1;\n</script>\n", ""},
		{"src/App.vue", "<template><button @click=\"api.defaults.baseURL = '/v2'\" /></template>\n", "WO-R4"},
		{"index.html", "<button id=\"reset-defaults\">Reset defaults</button>\n<script>axios.defaults.headers.common.a = 'b';</script>\n", ""},
		{"index.html", "<script type=\"module\">import axios from 'axios'; axios.defaults.baseURL = '/v2';</script>\n", "WO-R4"},
		{"src/a.test.ts", "axios.defaults.baseURL = '/v2';\n", ""},
	} {
		a := auditAxios(map[string][]byte{tc.file: []byte(tc.src)}, testscope.Rules{}, nil, nil, nil, nil)
		if a.row != tc.row {
			t.Errorf("%s %q: row %q (%s), want %q", tc.file, tc.src, a.row, a.site, tc.row)
		}
	}
}

// TestAxiosAuditRecordedBaseWrite admits the module-level baseURL write
// the parser records on an axios receiver (its end offset), and reports it.
func TestAxiosAuditRecordedBaseWrite(t *testing.T) {
	src := "import axios from 'axios';\naxios.defaults.baseURL = '/api';\n"
	end := strings.Index(src, ".defaults")
	a := auditAxios(map[string][]byte{"a.ts": []byte(src)}, testscope.Rules{}, map[string]map[int]bool{"a.ts": {end: true}}, nil, nil, nil)
	if a.refused() || len(a.baseWrites) != 1 {
		t.Errorf("recorded write: %+v", a)
	}
}
