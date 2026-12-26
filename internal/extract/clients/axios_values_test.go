package clients

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/testscope"
)

// TestAxiosTracking checks row AX-T1 on single files (no module resolver):
// the forms the tracking follows, with the `defaults` and `interceptors`
// members it hands to the audit, and every escape form.
func TestAxiosTracking(t *testing.T) {
	cases := []struct {
		name, src string
		// escape is a part of the escape reason ("" when followed).
		escape string
		// sites are the lines of the members handed to the audit.
		sites []int
	}{
		{"module binding", "import axios from 'axios';\naxios.defaults.baseURL = '/v2';\n", "", []int{2}},
		{"defaults alias", "import axios from 'axios';\nconst d = axios.defaults;\nd.baseURL = '/v2';\n", "", []int{2}},
		{"instance and its interceptors", "import axios from 'axios';\nconst api = axios.create({ baseURL: '/svc' });\napi.interceptors.request.use((c) => c);\n", "", []int{3}},
		{"exported without a module resolver", "import axios from 'axios';\nexport default axios.create();\n", "may be exported", nil},
		{"factory with control blocks", "import axios from 'axios';\nfunction make(x: boolean) {\n  if (x) {\n    return axios.create();\n  }\n  return axios;\n}\nconst c = make(true);\nc.interceptors.request.use(rewrite);\n", "", []int{9}},
		{"arrow factory", "import axios from 'axios';\nconst createApi = () => {\n  const api = axios.create({ baseURL: '/svc' });\n  return api;\n};\nconst api = createApi();\napi.defaults.headers.x = '1';\n", "", []int{7}},
		{"expression arrow factory", "import axios from 'axios';\nconst make = (base: string) => axios.create({ baseURL: base });\nmake('/a').defaults.timeout = 1;\n", "", []int{3}},
		{"namespace and default member", "import * as ax from 'axios';\nax.default.interceptors.request.use((c) => c);\n", "", []int{2}},
		{"require", "const axios = require('axios').default;\naxios.defaults.timeout = 1;\n", "", []int{2}},
		{"global member", "window.axios.defaults.headers.common['X'] = '1';\n", "", []int{1}},
		{"grouping and cast", "import axios from 'axios';\n(axios as any).defaults.timeout = 1;\n", "", []int{2}},
		{"requests, helpers and conditions", "import axios, { AxiosError, isAxiosError } from 'axios';\nexport async function f(u: string) {\n  if (axios) await axios.get(u);\n  const ok = axios.isAxiosError(u) || typeof axios === 'function';\n  return axios(u).then((r) => r.data);\n}\n", "", nil},
		{"defaults of no axios object", "export const pick = (schedule?: { workspace?: { defaults?: string[] } }) => {\n  const defaults = schedule?.workspace?.defaults;\n  return defaults ?? undefined;\n};\n", "", nil},
		{"object of the same name key", "const keys = { axios: 1, interceptors: 2 };\nconst { axios: n } = keys;\n", "", nil},
		{"argument of an unknown function", "import axios from 'axios';\nfoo(axios);\n", "argument of a function not read: foo", nil},
		{"argument of a function of the file", "import axios from 'axios';\nfunction setup(client: AxiosInstance) {\n  client.interceptors.request.use(f);\n}\nsetup(axios);\n", "", []int{3}},
		{"property of a literal argument", "import axios from 'axios';\nfunction run({ http }: { http: AxiosInstance }) {\n  http.defaults.timeout = 1;\n}\nrun({ http: axios, x: 1 });\n", "", []int{3}},
		{"holder handed to a function", "import axios from 'axios';\nconst deps = { http: axios };\nrun(1, deps);\nfunction run(a: number, d: Deps) {\n  d.http.interceptors.request.use(f);\n}\n", "", []int{5}},
		{"holder destructured", "import axios from 'axios';\nconst deps = { http: axios, other: 1 };\nconst { http, other } = deps;\nhttp.defaults.timeout = 1;\n", "", []int{4}},
		{"argument without a parameter", "import axios from 'axios';\nfunction g() {}\ng(axios);\n", "not bound to a parameter", nil},
		{"handed on to an unknown function", "import axios from 'axios';\nfunction g(c: unknown) {\n  other(c);\n}\ng(axios);\n", "argument of a function not read: other", nil},
		{"argument of a method", "import axios from 'axios';\nclient.use(axios);\n", "argument of a member call", nil},
		{"constructor argument", "import axios from 'axios';\nnew Client(axios);\n", "call argument", nil},
		{"object property", "import axios from 'axios';\nconst deps = { http: axios };\ndeps.http.interceptors.request.use(f);\n", "", []int{3}},
		{"shorthand property and parameter pattern", "import axios from 'axios';\nrun({ axios, token });\nfunction run({ axios: client }: Deps) {\n  client.defaults.timeout = 1;\n}\n", "", []int{4}},
		{"class field", "import axios from 'axios';\nclass A {\n  private client: AxiosInstance = axios.create();\n}\n", "stored as the property client", nil},
		{"field store", "import axios from 'axios';\nclass A {\n  constructor() {\n    this.client = axios.create();\n  }\n}\n", "stored as the property client", nil},
		{"declared field named axios", "import axios from 'axios';\nclass A {\n  protected axios: AxiosInstance;\n  constructor() {\n    this.axios = axios.create();\n    this.axios.interceptors.request.use(f);\n  }\n}\n", "", []int{6}},
		{"Object.assign of a plain literal", "import axios from 'axios';\nconst api = Object.assign(axios.create({ baseURL: '/svc' }), { postStream });\napi.interceptors.request.use(f);\n", "", []int{3}},
		{"Object.assign of defaults", "import axios from 'axios';\nObject.assign(axios, { defaults: { baseURL: '/v2' } });\n", "argument of a member call Object.assign", nil},
		{"field named axios", "import axios from 'axios';\nclass A {\n  constructor() {\n    this.axios = axios.create();\n    this.axios.defaults.timeout = 1;\n  }\n}\n", "", []int{5}},
		{"global store", "window.axios = require('axios');\nwindow.axios.defaults.headers.common['X'] = '1';\n", "", []int{2}},
		{"computed access of a holder", "import axios from 'axios';\nconst deps = { http: axios };\ndeps['http'].get('/x');\n", "computed member", nil},
		{"nested pattern of a property", "import axios from 'axios';\nconst deps = { http: axios };\nconst { http: { defaults } } = deps;\n", "nested pattern", nil},
		{"property of a complex value", "import axios from 'axios';\nconst deps = { http: ok ? axios : null };\n", "object property", nil},
		{"spread", "import axios from 'axios';\nconst copy = { ...axios };\n", "object property", nil},
		{"module.exports", "const axios = require('axios');\nmodule.exports = axios;\n", "stored in module.exports", nil},
		{"CommonJS export", "const axios = require('axios');\nconst client = axios.create();\nmodule.exports = client;\n", "stored in module.exports", nil},
		{"returned by a callback", "import axios from 'axios';\nlist.map(() => axios);\n", "call argument", nil},
		{"returned by a method", "import axios from 'axios';\nconst o = {\n  get() {\n    return axios;\n  },\n};\n", "returned", nil},
		{"destructuring", "import axios from 'axios';\nconst { defaults } = axios;\ndefaults.baseURL = '/v2';\n", "destructuring", nil},
		{"computed member", "import axios from 'axios';\naxios['defaults'].baseURL = '/v2';\n", "computed member", nil},
		{"member write", "import axios from 'axios';\naxios.get = () => null;\n", "member written", nil},
		{"create read", "import axios from 'axios';\nconst make = axios.create;\n", "axios.create read", nil},
		{"axios re-exported", "export { default } from 'axios';\n", "axios re-exported", nil},
		{"dynamic import of axios", "export const load = () => import('axios');\n", "import()", nil},
		{"implicit global", "import axios from 'axios';\nclient = axios.create();\n", "assigned to the global client", nil},
		{"two declarators", "import axios from 'axios';\nconst a = 1, b = axios;\n", "several targets", nil},
	}
	for _, tc := range cases {
		r := &resolver{sources: map[string][]byte{"src/a.ts": []byte(tc.src)}}
		got := r.trackAxios(testscope.Rules{})
		if tc.escape == "" && got.escape != "" || tc.escape != "" && !strings.Contains(got.escape, tc.escape) {
			t.Errorf("%s: tracking %s, want escape %q", tc.name, got, tc.escape)
			continue
		}
		var lines []int
		for at := range got.sites["src/a.ts"] {
			lines = append(lines, strings.Count(tc.src[:at], "\n")+1)
		}
		sort.Ints(lines)
		if tc.escape == "" && !slices.Equal(lines, tc.sites) {
			t.Errorf("%s: sites on lines %v, want %v", tc.name, lines, tc.sites)
		}
	}
}

// TestAxiosAuditFollowed checks that the audit judges only the members the
// tracking hands it, and admits reads of primitive defaults keys.
func TestAxiosAuditFollowed(t *testing.T) {
	cases := []struct {
		name, src, row string
	}{
		{"defaults of no axios object", "import axios from 'axios';\nconst d = schedule.defaults;\nregisterDefaults(d);\nconfig.interceptors.request.use((c) => { c.url = '/v2'; return c; });\n", ""},
		{"baseURL read", "import axios from 'axios';\nconst api = axios.create();\nexport const base = () => api.defaults.baseURL || axios.defaults.url || '';\n", ""},
		{"baseURL write", "import axios from 'axios';\nconst api = axios.create();\napi.defaults.baseURL += '/v2';\n", "WO-R4"},
		{"baseURL delete", "import axios from 'axios';\ndelete axios.defaults.baseURL;\n", "WO-R4"},
		{"baseURL destructuring target", "import axios from 'axios';\n[axios.defaults.baseURL] = ['/v2'];\n", "WO-R4"},
		{"params read", "import axios from 'axios';\nconst p = axios.defaults.params;\n", "WO-R4"},
		{"typed interceptor function writing agents", "import axios from 'axios';\nfunction viaProxy(config: Cfg): Cfg {\n  let url: URL | undefined;\n  config.httpAgent = agent;\n  config.httpsAgent = agent;\n  return config;\n}\naxios.interceptors.request.use(viaProxy);\n", ""},
		{"interceptor writing a lookup", "import axios from 'axios';\nfunction viaLookup(config: Cfg): Cfg {\n  config.lookup = resolve;\n  return config;\n}\naxios.interceptors.request.use(viaLookup);\n", "WO-R3"},
		{"rewriting interceptor", "import axios from 'axios';\naxios.interceptors.request.use((c) => { c.url = '/v2' + c.url; return c; });\n", "WO-R3"},
	}
	for _, tc := range cases {
		sources := map[string][]byte{"src/a.ts": []byte(tc.src)}
		r := &resolver{sources: sources}
		tr := r.trackAxios(testscope.Rules{})
		if tr.escape != "" {
			t.Errorf("%s: escape %s", tc.name, tr)
			continue
		}
		a := auditAxios(sources, testscope.Rules{}, nil, tr.sites, nil, nil)
		if a.row != tc.row {
			t.Errorf("%s: audit row %q at %s, want %q", tc.name, a.row, a.site, tc.row)
		}
	}
	// The read of a primitive key is admitted by the repository-wide audit
	// too; an object-valued key is not.
	if a := auditAxios(map[string][]byte{"a.ts": []byte("const b = api.defaults.baseURL || '';\n")}, testscope.Rules{}, nil, nil, nil, nil); a.refused() {
		t.Errorf("baseURL read refused at %s", a.site)
	}
	if a := auditAxios(map[string][]byte{"a.ts": []byte("api.defaults.transformRequest.push(f);\n")}, testscope.Rules{}, nil, nil, nil, nil); !a.refused() {
		t.Errorf("transformRequest read admitted")
	}
}

// TestPrimitiveKeys keeps the primitive keys among the refused config keys.
func TestPrimitiveKeys(t *testing.T) {
	for k := range primitiveKeys {
		if !axiosConfigKey[k] || axiosKeepsURL[k] {
			t.Errorf("primitive key %s is no refused axios config key", k)
		}
	}
}

// TestLoadUse checks row WO-R2's reading of a dynamic load's value: only
// read or called (no reason), or written and escaping.
func TestLoadUse(t *testing.T) {
	cases := []struct {
		name, src, unsafe string
	}{
		{"assigned, read and constructed", "let ToolClass = null;\nToolClass = require(filePath);\nif (!ToolClass || !(ToolClass.prototype instanceof Tool)) {}\nconst toolInstance = new ToolClass({ override: true });\nformat(toolInstance);\n", ""},
		{"cast, ternary and call", "const loaded = require(hookPath) as Hook | { default?: Hook };\nconst hook = typeof loaded === 'function' ? loaded : loaded.default;\nif (typeof hook !== 'function') {\n  return;\n}\nhook(run, context);\n", ""},
		{"loader function", "const importModule = options.importModule ?? ((specifier: string) => import(specifier));\nconst mod = (await importModule(specifier)) as { default?: unknown };\nlet builder: unknown = mod && typeof mod === 'object' && 'default' in mod ? mod.default : mod;\nif (builder != null && typeof (builder as { default: unknown }).default === 'function') {\n  builder = (builder as { default: unknown }).default;\n}\nconst factory = (builder as Module)(entry.options);\n", ""},
		{"member call", "const m = await import('./x');\nm.run();\n", ""},
		{"destructured and called", "const { cli } = await import('../dist/index.js');\ncli(process.argv);\n", ""},
		{"destructured and written", "const { default: request } = await import('./request');\nrequest.get = f;\n", "written"},
		{"then callback write", "import('./request').then((m) => {\n  m.default.get = (u: string) => axios.get('/v2' + u);\n});\n", "written"},
		{"member write", "require('./request').default.get = (u) => axios.get('/v2' + u);\n", "written"},
		{"delete", "const m = require('./request');\ndelete m.default.get;\n", "written"},
		{"computed key", "const { Kind } = require('./x');\nconst table = {\n  [Kind.a]: 1,\n  [Kind.b]() {},\n};\ntable[Kind.c] = 2;\ntable?.[Kind.d].e.push(3);\n", ""},
		{"computed key of a pattern", "const { Kind } = require('./x');\nconst { [Kind.a]: first } = table;\n", ""},
		{"literal in a conditional", "const m = require('./x');\nconst list = on ? { kind: m.a } : null;\nuse(list);\n", "stored"},
		{"written in an array pattern", "const m = require('./x');\n[m.a] = [1];\n", "written"},
		{"written in an object pattern", "const m = require('./x');\n({ a: m.a } = { a: 1 });\n", "written"},
		{"call argument", "const m = await import('./x');\nregister(m);\n", "call argument"},
		{"argument cast to a generic type", "const m = await import('./x');\nregister(m as Record<string, unknown>, 1);\nregister(1, m as Map<string, () => void>);\n", "call argument"},
		{"returned", "function load(p) {\n  return require(p);\n}\n", ""},
		{"returned from a callback", "list.map((p) => require(p));\n", "call argument"},
		{"stored", "cache.module = require(p);\n", "stored"},
		{"exported", "module.exports = require(p);\n", "stored"},
	}
	for _, tc := range cases {
		code := maskCode(tc.src)
		at := dynamicLoad.re.FindStringSubmatchIndex(code)
		if at == nil {
			t.Fatalf("%s: no load", tc.name)
		}
		end, _ := closeOf(code, at[1]-1)
		got, _ := loadUse(nil, "a.ts", tc.src, newCodeText(code), at[4], end+1)
		if tc.unsafe == "" && got != "" || tc.unsafe != "" && !strings.Contains(got, tc.unsafe) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.unsafe)
		}
	}
}

// TestLoadedNames checks which exports a load takes (row WO-R2).
func TestLoadedNames(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"const { a, b: c, d = 1 } = require('m');\n", "a b d"},
		{"const { a } = await import('m')\nconst x = 1;\n", "a"},
		{"const x = require('m').a;\n", "a"},
		{"require('m').a.b = 1;\n", "a"},
		{"const {} = require('m');\n", ""},
		{"const m = require('m');\n", "any"},
		{"const { a, ...rest } = require('m');\n", "any"},
		{"const { a } = x = require('m');\n", "any"},
		{"const { a } = require('m') || other;\n", "any"},
		{"const { a } = require('m')\n  || other;\n", "any"},
		{"({ a } = require('m'));\n", "any"},
		{"import('m').then((m) => m.a);\n", "any"},
		{"const x = require('m')['a'];\n", "any"},
	} {
		code := maskCode(tc.src)
		at := dynamicLoad.re.FindStringSubmatchIndex(code)
		end, _ := closeOf(code, at[1]-1)
		names := loadedNames(newCodeText(code), at[4], end+1)
		got := "any"
		if names != nil {
			sort.Strings(names)
			got = strings.Join(names, " ")
		}
		if got != tc.want {
			t.Errorf("%q: %q, want %q", tc.src, got, tc.want)
		}
	}
}

// TestImportsNoValue checks which imports are types (row WO-R2).
func TestImportsNoValue(t *testing.T) {
	for src, want := range map[string]bool{
		"type A = { settings: import('m').Settings; };\n": true,
		"const f = (x: import('m').T[]) => x;\n":          true,
		"type M = typeof import('m');\n":                  true,
		"import('m').then((m) => m.a);\n":                 false,
		"import('m').finally(done);\n":                    false,
		"const m = await import('m');\n":                  false,
		"const x = (await import('m')).default;\n":        false,
		"const x = require('m').T;\n":                     false,
	} {
		code := maskCode(src)
		at := dynamicLoad.re.FindStringSubmatchIndex(code)
		end, _ := closeOf(code, at[1]-1)
		if got := importsNoValue(newCodeText(code), at[4], end+1); got != want {
			t.Errorf("%q: %v, want %v", src, got, want)
		}
	}
}

// TestJSONLoad checks which dynamic loads name a JSON file whatever their
// substitutions are (row WO-R2).
func TestJSONLoad(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		file string
		want bool
	}{
		{"`./locales/${lang}.json`", "src/a.ts", true},
		{" `./${ns}/${user.lang}.json` ", "src/a.ts", true},
		{"`./locales/${lang}.json`", "locales/en.json.js", false},
		{"`./locales/${lang}`", "src/a.ts", false},
		{"`./locales/${lang}.js`", "src/a.ts", false},
		{"`./${f(x)}.json`", "src/a.ts", false},
		{"`./a.json` + x", "src/a.ts", false},
		{"`./a` + `.json`", "src/a.ts", false},
		{"`./${lang}.json`, x", "src/a.ts", false},
		{"lang + '.json'", "src/a.ts", false},
	} {
		r := &resolver{sources: map[string][]byte{tc.file: nil}}
		if got := r.jsonLoad(tc.arg); got != tc.want {
			t.Errorf("%s beside %s: %v, want %v", tc.arg, tc.file, got, tc.want)
		}
	}
}

// TestImportStatements checks the CommonJS binding forms read with the
// static imports.
func TestImportStatements(t *testing.T) {
	src := "const { a, b: c } = require('m');\nconst ns = require('./n');\nconst d = require('o').d;\nimport e, { f as g } from 'p';\n"
	got := map[string]string{}
	for _, st := range importStatements(maskCode(src), src) {
		for local, exported := range st.bindings {
			got[local] = st.spec + ":" + exported
		}
	}
	want := map[string]string{"a": "m:a", "c": "m:b", "ns": "./n:*", "e": "p:default", "g": "p:f"}
	if len(got) != len(want) {
		t.Errorf("bindings %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("binding %s = %q, want %q", k, got[k], v)
		}
	}
}
