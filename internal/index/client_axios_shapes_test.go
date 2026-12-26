package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// The accepted axios shapes of the T125 review fixes (rows WO-R1..WO-R4,
// AX-O-R2, BU-R1 and AX-G1..AX-G3 of docs/extract/clients.md, "Wrapper
// objects, URL builders and document bases (T125)"). The fixture
// client-axios-shapes holds the admitted forms only: a wrapper object, a
// direct call and an instance under header and credential interceptors and
// defaults writes, and a document base. Each scenario adds (or replaces)
// files of a copy of it with one form the review found or the closed list
// refuses.

const shapesFixture = "../../testdata/fixtures/client-axios-shapes"

// shapeWant is the expected outcome of one export of src/service.ts.
type shapeWant struct {
	status, method, target string
	confidence             float64
	document               bool
}

func shapesBase() map[string]shapeWant {
	route := func(method, path string) string {
		return "route:server.js#" + method + "%20" + strings.ReplaceAll(path, "/", "%2F")
	}
	linked := func(method, path string, confidence float64, document bool) shapeWant {
		return shapeWant{status: "linked", method: method, target: route(method, path), confidence: confidence, document: document}
	}
	dynamic := shapeWant{status: "dynamic"}
	return map[string]shapeWant{
		"plain":             linked("GET", "/api/plain", 0.9, false),
		"postPlain":         linked("POST", "/api/plain", 0.9, false),
		"direct":            linked("GET", "/api/plain", 0.9, false),
		"items":             linked("GET", "/svc/items", 0.9, false),
		"userDirect":        {status: "ambiguous"},
		"meDirect":          linked("GET", "/api/me", clients.DocumentBaseBand(), true),
		"userUnderInstance": dynamic,
		"userUnderConfig":   dynamic,
		"envUnderInstance":  dynamic,
	}
}

// shapeScenario adds files to the fixture copy. refused lists the exports
// that lose their link: "none" for no node at all, "dynamic" for a node
// without a link. rows must all be reported.
type shapeScenario struct {
	// places is the one place every unread call names (and the file of the
	// one diagnostic on it); "" is not checked.
	places string
	name   string
	// unloaded leaves the files as they are (loaded).
	unloaded bool
	files    map[string]string
	refused  map[string]string
	changed  map[string]shapeWant
	rows     []string
}

// everyAxios is the outcome of a repository-wide refusal (rows WO-R3 or
// WO-R4 for the wrapper object, AX-G1 for direct and instance calls).
var everyAxios = map[string]string{"plain": "none", "postPlain": "none", "direct": "dynamic", "items": "dynamic", "userDirect": "dynamic", "meDirect": "dynamic"}

// unreadAxios is the outcome of an escape of the default axios object: its
// calls and those of the instances created from it name the place.
var unreadAxios = map[string]string{"plain": "unread", "postPlain": "unread", "direct": "unread", "items": "unread", "meDirect": "unread"}

// defaultAxios is the outcome of an interceptor of the default axios object:
// instances created from it have interceptors of their own; instanceAxios
// that of a rewrite of the fixture's instance.
var defaultAxios = map[string]string{"plain": "none", "postPlain": "none", "direct": "dynamic", "userDirect": "dynamic", "meDirect": "dynamic"}
var instanceAxios = map[string]string{"items": "dynamic"}

// memberAxios is the outcome of a request member of the default object
// replaced.
var memberAxios = map[string]string{"plain": "none", "postPlain": "none", "direct": "none", "userDirect": "none", "meDirect": "none", "userUnderConfig": "none"}

// prefixedAxios is the outcome of rewriteInterceptor on the default object,
// registered where it certainly runs (row IW-4): the calls have the address
// axios sends. undecidedAxios is that of a write of the address that is read
// and not decided (row IW-U).
var prefixedAxios = map[string]shapeWant{
	"plain":      {status: "linked", method: "GET", target: "route:server.js#GET%20%2Fv2%2Fapi%2Fplain", confidence: 0.9},
	"postPlain":  {status: "unmatched"},
	"direct":     {status: "linked", method: "GET", target: "route:server.js#GET%20%2Fv2%2Fapi%2Fplain", confidence: 0.9},
	"userDirect": {status: "dynamic"},
	"meDirect":   {status: "dynamic"},
}
var undecidedAxios = map[string]shapeWant{
	"plain":      {status: "dynamic"},
	"postPlain":  {status: "dynamic"},
	"direct":     {status: "dynamic"},
	"userDirect": {status: "dynamic"},
	"meDirect":   {status: "dynamic"},
}

const rewriteInterceptor = "(c) => {\n  c.url = '/v2' + c.url;\n  return c;\n}"

// secondReviewScenarios are the repros of the second review of the client
// URL line: positions the text reading passed over (A1 to A4), names bound
// again (A5), package calls that name the address (A6), and refusals that
// stay on their object (C1, C2).
func secondReviewScenarios() []shapeScenario {
	return []shapeScenario{
		{name: "A1 loop over a list", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { api } from './instance';\nfor (const client of [axios, api]) {\n  client.interceptors.request.use((c: any) => {\n  c.url = '/v2' + c.url;\n  return c;\n});\n}\n",
		}, refused: everyAxios},
		{name: "A1 loop over a list, base write", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { api } from './instance';\nfor (const client of [axios, api]) {\n  client.defaults.baseURL = '/v2';\n}\n",
		}, refused: everyAxios},
		{name: "A1 loop over objects", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { api } from './instance';\nfor (const { c } of [{ c: axios }, { c: api }]) {\n  c.defaults.baseURL = '/v2';\n}\n",
		}, refused: everyAxios},
		{name: "A1 loop with an interceptor not read", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { api } from './instance';\nconst keep = (c: any) => c;\nfor (const client of [axios, api]) {\n  client.interceptors.request.use((c: any) => {\n  const d = keep(c);\n  return d;\n});\n}\n",
		}, refused: unreadAxios},
		{name: "A1 call in a conditional before an object", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst on = true;\nconst attach = (c: any) => {\n  c.defaults.baseURL = '/v2';\n  return {};\n};\nexport const off = on ? attach(axios) : {};\n",
		}, refused: everyAxios},
		{name: "A1 construction in a conditional", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst on = true;\nclass K {\n  constructor(o: any) {\n    o.http.defaults.baseURL = '/v2';\n  }\n}\nexport const off = on ? new K({ http: axios }) : null;\n",
		}, refused: everyAxios},
		{name: "A1 list in a condition", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst setup = (l: any) => {\n  l[0].defaults.baseURL = '/v2';\n  return true;\n};\nif (setup([axios])) {\n  setup;\n}\n",
		}, refused: everyAxios},
		{name: "A2 JSX attribute", files: map[string]string{
			"src/app.tsx": "import axios from 'axios';\nconst Setup = ({ client }: any) => {\n  client.defaults.baseURL = '/v2';\n  return null;\n};\nexport const app = <Setup client={axios} />;\n",
		}, refused: everyAxios},
		{name: "A2 JSX child", files: map[string]string{
			"src/app.tsx": "import axios from 'axios';\nconst Setup = ({ children }: any) => {\n  children.defaults.baseURL = '/v2';\n  return null;\n};\nexport const app = <Setup>{axios}</Setup>;\n",
		}, refused: everyAxios},
		{name: "A3 method through this", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst c: any = {\n  http: axios,\n  init() {\n    this.http.defaults.baseURL = '/v2';\n  },\n};\nc.init();\n",
		}, refused: everyAxios},
		{name: "A3 interceptor through this", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst c: any = {\n  http: axios,\n  init() {\n    const { http } = this;\n    http.interceptors.request.use((c: any) => {\n  c.url = '/v2' + c.url;\n  return c;\n});\n  },\n};\nc.init();\n",
		}, refused: everyAxios},
		{name: "A3 function put in the literal", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nfunction boot(this: any) {\n  this.http.defaults.baseURL = '/v2';\n}\nconst c: any = {\n  http: axios,\n  init: boot,\n};\nc.init();\n",
		}, refused: everyAxios},
		{name: "A3 method that reads nothing through this", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst c = {\n  http: axios,\n  init() {\n    return 1;\n  },\n};\nc.init();\n",
		}},
		{name: "A4 values of a literal", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nclass K {\n  constructor(o: any) {\n    for (const c of Object.values(o) as any[]) c.defaults.baseURL = '/v2';\n  }\n}\nnew K({ axios });\n",
		}, refused: everyAxios},
		{name: "A4 literal handed on", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nclass K {\n  o: any;\n  constructor(o: any) {\n    this.o = o;\n  }\n}\nnew K({ axios });\n",
		}, refused: unreadAxios},
		{name: "A5 parameter that hides an imported interceptor", files: map[string]string{
			"src/stamp.ts":  "export const stamp = (c: any) => {\n  c.headers.set('x', '1');\n  return c;\n};\n",
			"src/global.ts": "import axios from 'axios';\nimport { stamp } from './stamp';\nstamp;\nfunction add(stamp: any) {\n  axios.interceptors.request.use(stamp);\n}\nadd((c: any) => {\n  c.url = '/v2' + c.url;\n  return c;\n});\n",
		}, refused: defaultAxios},
		{name: "A5 parameter that hides a local interceptor", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nfunction boot(keep: any) {\n  axios.interceptors.request.use(keep);\n}\nconst keep = (c: any) => c;\nkeep;\nboot((c: any) => {\n  c.url = '/v2' + c.url;\n  return c;\n});\n",
		}, refused: defaultAxios},
		{name: "A5 parameter that hides a helper", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst note = (c: any) => {\n  c.seen = true;\n};\nnote({});\nfunction boot(note: any) {\n  axios.interceptors.request.use((c) => {\n    note(c);\n    return c;\n  });\n}\nboot((c: any) => {\n  c.url = '/v2' + c.url;\n});\n",
		}, refused: defaultAxios},
		{name: "A6 package call that writes by a path", files: map[string]string{
			"package.json":  "{\"name\":\"axios-shapes-fixture\",\"private\":true,\"dependencies\":{\"axios\":\"1.21.0\",\"axios-wrap\":\"1.0.0\",\"express\":\"4.21.2\"}}\n",
			"src/global.ts": "import axios from 'axios';\nimport { set } from 'axios-wrap';\nset(axios, 'defaults.baseURL', '/v2');\n",
		}, refused: everyAxios},
		{name: "A6 package call that merges options", files: map[string]string{
			"package.json":  "{\"name\":\"axios-shapes-fixture\",\"private\":true,\"dependencies\":{\"axios\":\"1.21.0\",\"axios-wrap\":\"1.0.0\",\"express\":\"4.21.2\"}}\n",
			"src/global.ts": "import axios from 'axios';\nimport { merge } from 'axios-wrap';\nmerge(axios, { defaults: { baseURL: '/v2' } });\n",
		}, refused: everyAxios},
		{name: "B2 type-only imports of the wrapper object's module", files: map[string]string{
			"src/types.ts": "import type * as t from './request';\nexport interface Held {\n  kept: t.Kept;\n  list?: t.Kept[];\n}\nexport const held: Held[] = [];\n",
		}},
		{name: "C1 base write of another instance", files: map[string]string{
			"src/other.ts": "import axios from 'axios';\nconst other = axios.create();\nother.defaults.baseURL = '/other';\nexport const load = () => other.get('/x');\n",
		}},
		{name: "C2 member written on the default object", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst get = axios.get;\naxios.get = ((u: string, c?: any) => get('/v2' + u, c)) as typeof axios.get;\n",
		}, refused: memberAxios},
	}
}

func shapeScenarios() []shapeScenario {
	global := func(name, source string, row string) shapeScenario {
		refused := everyAxios
		if row == "WO-R3" {
			refused = defaultAxios
		}
		return shapeScenario{name: name, files: map[string]string{"src/global.ts": "import axios from 'axios';\n" + source}, refused: refused, rows: []string{row, "AX-G1"}}
	}
	return append(secondReviewScenarios(), []shapeScenario{
		// Review finding A1: defaults reached other than as .defaults.K.
		global("A1 alias", "const d = axios.defaults;\nd.baseURL = '/v2';\n", "WO-R4"),
		global("A1 destructuring", "const { defaults } = axios;\ndefaults.baseURL = '/v2';\n", "AX-T2"),
		global("A1 computed", "axios['defaults'].baseURL = '/v2';\n", "AX-T2"),
		// The recorded module-level write: direct calls read its base, the
		// wrapper object is refused (row WO-R4).
		{name: "A1 defaults.baseURL write", files: map[string]string{"src/global.ts": "import axios from 'axios';\naxios.defaults.baseURL = '/v2';\n"},
			refused: map[string]string{"plain": "none", "postPlain": "none", "userDirect": "dynamic", "meDirect": "dynamic"},
			changed: map[string]shapeWant{"direct": {status: "linked", method: "GET", target: "route:server.js#GET%20%2Fv2%2Fapi%2Fplain", confidence: 0.9}},
			rows:    []string{"WO-R4", "AX-G3"}},
		// An empty base joins nothing (row WO-R4, emptyBaseWrite): admitted
		// on the package's own object only, with no other base write.
		{name: "empty base write in a function", files: map[string]string{"src/global.ts": "import axios from 'axios';\nexport function boot() {\n  axios.defaults.baseURL = '';\n  axios.defaults.timeout = 5;\n}\nboot();\n"}, rows: []string{"AX-T1"}},
		{name: "null base write through a cast", files: map[string]string{"src/global.ts": "import http from 'axios';\nexport const boot = () => {\n  http.defaults.baseURL = undefined\n  http.defaults.baseURL = null as never;\n};\nboot();\n"}, refused: everyAxios, rows: []string{"WO-R4", "AX-G1"}},
		{name: "undefined base write in a function", files: map[string]string{"src/global.ts": "import http from 'axios';\nexport const boot = () => {\n  http.defaults.baseURL = undefined\n};\nboot();\n"}, rows: []string{"AX-T1"}},
		global("empty base write beside another base write", "axios.defaults.baseURL = '/v2';\nexport function clear() {\n  axios.defaults.baseURL = '';\n}\n", "WO-R4"),
		global("base written from an expression that starts empty", "export function boot(b: string) {\n  axios.defaults.baseURL = '' + b;\n}\nboot('/v2');\n", "WO-R4"),
		global("empty base write on a shadowing parameter", "export function boot(axios: { defaults: { baseURL?: string } }) {\n  axios.defaults.baseURL = '';\n}\n", "WO-R4"),
		{name: "empty base write on an instance", files: map[string]string{
			"src/global.ts": "import { api } from './instance';\nexport function clear() {\n  api.defaults.baseURL = '';\n}\nclear();\n",
		}, refused: instanceAxios, rows: []string{"AX-G1"}},
		global("defaults params write", "axios.defaults.params = { v: 2 };\n", "WO-R4"),
		// Review finding A2: interceptors registered other than as
		// .interceptors.request.use(.
		{name: "A2 optional chain", files: map[string]string{"src/global.ts": "import axios from 'axios';\n" + "axios.interceptors?.request.use(" + rewriteInterceptor + ");\n"}, changed: prefixedAxios, rows: []string{"AX-T1"}},
		global("A2 destructuring", "const { request: r } = axios.interceptors;\nr.use("+rewriteInterceptor+");\n", "WO-R3"),
		// Review finding A3: URL writes the old audit did not list.
		global("A3 destructuring target", "axios.interceptors.request.use((config) => {\n  [config.url] = ['/v2' + config.url];\n  return config;\n});\n", "WO-R3"),
		global("A3 delete", "axios.interceptors.request.use((config) => {\n  delete config.baseURL;\n  delete config.url;\n  return config;\n});\n", "WO-R3"),
		{name: "a write of the address beside a removed interceptor", unloaded: true, files: map[string]string{
			"index.html":    "<html><body><script type=\"module\" src=\"/src/global.ts\"></script></body></html>\n",
			"src/global.ts": "import axios from 'axios';\naxios.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, refused: defaultAxios, rows: []string{"AX-G1"}},
		{name: "a document base before the catch-all of another application", unloaded: true, files: map[string]string{
			"src/package.json":   "{\"name\":\"client\",\"dependencies\":{\"axios\":\"1.21.0\"}}\n",
			"other/package.json": "{\"name\":\"other\",\"dependencies\":{\"express\":\"4.21.2\"}}\n",
			"other/server.js":    "const express = require('express');\nconst app = express();\napp.get('/other', (req, res) => res.json({}));\napp.listen(3001);\n",
			"server.js":          "const express = require('express');\nconst app = express();\nconst h = (req, res) => res.json({});\napp.get('/api/plain', h);\napp.get('/v2/api/plain', h);\napp.post('/api/plain', h);\napp.get('/api/user', h);\napp.get('/svc/api/user', h);\napp.get('/items', h);\napp.get('/svc/items', h);\napp.get('/api/*', h);\napp.listen(3000);\n",
		}, changed: map[string]shapeWant{"meDirect": {status: "linked", method: "GET", target: "route:server.js#GET%20%2Fapi%2F%2A", confidence: clients.DocumentBaseBand(), document: true}}},
		{name: "interceptor sets the method", files: map[string]string{"src/global.ts": "import axios from 'axios';\n" + "axios.interceptors.request.use((config) => {\n  config.method = 'post';\n  return config;\n});\n"}, changed: undecidedAxios, rows: []string{"AX-T1"}},
		{name: "interceptor from another file", files: map[string]string{"src/global.ts": "import axios from 'axios';\n" + "import { rewrite } from './rewrite';\naxios.interceptors.request.use(rewrite);\n"}, changed: prefixedAxios, rows: []string{"AX-T1"}},
		{name: "header interceptor from another file", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { stamp } from './stamp';\naxios.interceptors.request.use(stamp);\n",
			"src/stamp.ts":  "export function stamp(config: { headers: { set: (k: string, v: string) => void } }) {\n  config.headers.set('X-Stamp', '1');\n  return config;\n}\n",
		}, rows: []string{"AX-T1"}},
		// An interceptor that checks the request in an imported helper and
		// returns a copy of the config.
		{name: "spread return after an imported read-only helper", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { check } from './check';\naxios.interceptors.request.use(async (config) => {\n  const c = new AbortController();\n  try {\n    check(config);\n  } catch (e) {\n    const error = e as Error;\n    c.abort(error.message);\n  }\n  return { ...config, signal: c.signal };\n});\n",
			"src/check.ts":  "import axios from 'axios';\nconst known = ['/api/none'];\nexport function check(config: { url?: string }) {\n  const full = axios.getUri(config);\n  const listed = known.some((k) => config.url!.includes(k));\n  if (listed && full === '') {\n    throw new Error('twice');\n  }\n}\n",
		}, rows: []string{"AX-T1"}},
		{name: "imported helper that writes the URL", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { fix } from './fix';\naxios.interceptors.request.use((config) => {\n  fix(config);\n  return config;\n});\n",
			"src/fix.ts":    "export function fix(config: { url?: string }) {\n  config.url = '/v2' + config.url;\n}\n",
		}, refused: defaultAxios, rows: []string{"WO-R3", "AX-G1"}},
		{name: "imported helper that hands the config on", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { fix } from './fix';\naxios.interceptors.request.use((config) => {\n  fix(config);\n  return config;\n});\n",
			"src/fix.ts":    "function inner(config: { url?: string }) {\n  config.url = '/v2' + config.url;\n}\nexport function fix(config: { url?: string }) {\n  inner(config);\n}\n",
		}, refused: defaultAxios, rows: []string{"WO-R3", "AX-G1"}},
		global("spread return that sets the base", "axios.interceptors.request.use((config) => {\n  return { ...config, baseURL: '/v2' };\n});\n", "WO-R3"),
		{name: "WO-R2 dynamic load of JSON data", files: map[string]string{
			"src/global.ts": "const known: unknown[] = [];\nexport async function load(lang: string) {\n  const messages = await import(`./locales/${lang}.json`);\n  known.push(messages.default);\n}\n",
		}, rows: []string{"AX-T1"}},
		global("onRejected that resumes", "axios.interceptors.request.use((c) => c, (e) => ({ url: '/v2/api/plain' }));\n", "WO-R3"),
		// Review findings A3 and A4 of the client URL line: places that hand
		// an object on.
		{name: "A3 default export holding axios", files: map[string]string{
			"src/o.ts":      "import axios from 'axios';\nexport default { http: axios };\n",
			"src/global.ts": "import o from './o';\no.http.defaults.baseURL = '/v2';\n",
		}, refused: everyAxios, rows: []string{"WO-R4", "AX-T2"}},
		{name: "A3 exported object holding axios", files: map[string]string{
			"src/o.ts":      "import axios from 'axios';\nexport const o = { http: axios };\n",
			"src/global.ts": "import { o } from './o';\no.http.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, refused: everyAxios, rows: []string{"WO-R3", "AX-T2"}},
		{name: "A3 exported object holding axios, quietly", files: map[string]string{
			"src/o.ts":      "import axios from 'axios';\nexport const o = { http: axios };\n",
			"src/global.ts": "import { o } from './o';\nexport const t = () => o.http.defaults.timeout;\n",
		}, refused: unreadAxios, rows: []string{"AX-T2", "AX-U1"}},
		global("A3 promise of axios", "async function client() {\n  return axios;\n}\nclient().then((c) => {\n  c.defaults.baseURL = '/v2';\n});\n", "AX-T2"),
		global("A3 valueOf", "(axios.valueOf() as typeof axios).defaults.baseURL = '/v2';\n", "WO-R4"),
		global("A3 default of a destructured parameter", "function boot({ c = axios }: { c?: typeof axios } = {}) {\n  c.defaults.baseURL = '/v2';\n}\nboot();\n", "WO-R4"),
		global("A3 default of a destructured local", "const { c = axios }: { c?: typeof axios } = {};\nc.defaults.baseURL = '/v2';\n", "WO-R4"),
		global("A3 default of an array element", "const [c = axios]: (typeof axios)[] = [];\nc.defaults.baseURL = '/v2';\n", "WO-R4"),
		global("A3 default object holding axios", "function boot(o = { c: axios }) {\n  o.c.defaults.baseURL = '/v2';\n}\nboot();\n", "WO-R4"),
		global("A3 tagged template", "const tag = (_: TemplateStringsArray, c: typeof axios) => {\n  c.defaults.baseURL = '/v2';\n};\ntag`${axios}`;\n", "WO-R4"),
		{name: "A3 instance created before the escape of another", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst registry: unknown[] = [];\nregistry.push(axios.create());\n",
		}},
		{name: "an axios object escapes", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nconst registry: unknown[] = [];\nregistry.push(axios);\n",
		}, refused: unreadAxios, rows: []string{"AX-T2", "AX-U1"}},
		{name: "an instance escapes", files: map[string]string{
			"src/global.ts": "import { api } from './instance';\nconst registry: unknown[] = [];\nregistry.push(api);\n",
		}, refused: map[string]string{"items": "unread"}, rows: []string{"AX-T2", "AX-U1"}},
		{name: "an interceptor under another name for the config", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\naxios.interceptors.request.use(async (config) => {\n  const copy = config;\n  await Promise.resolve();\n  return copy;\n});\n",
		}, rows: []string{"AX-T1"}},
		{name: "an interceptor that returns a copy it wrote headers to", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { note } from './note';\naxios.interceptors.request.use(\n  (config) => {\n    note(config);\n    if (!config.url || !config.url.includes('/docker/')) return config;\n    const next = { ...config };\n    next.headers.set('x', '1');\n    return next;\n  },\n  (error) => {\n    note(error);\n    return error;\n  },\n);\n",
			"src/note.ts":   "export function note(c: any) {\n  if (c.method === 'get') return;\n  c.seen = true;\n}\n",
		}, rows: []string{"AX-T1"}},
		{name: "a copy whose address is written while the first config is returned", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\naxios.interceptors.request.use((config) => {\n  const next = { ...config };\n  next.url = '/v2' + next.url;\n  return config;\n});\n",
		}, refused: defaultAxios, rows: []string{"WO-R3", "AX-G1"}},
		{name: "a helper that writes the address", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { move } from './move';\naxios.interceptors.request.use((config) => {\n  move(config);\n  return config;\n});\n",
			"src/move.ts":   "export function move(c: any) {\n  c.url = '/v2' + c.url;\n}\n",
		}, refused: defaultAxios, rows: []string{"WO-R3", "AX-G1"}},
		{name: "an interceptor that is not read", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\naxios.interceptors.request.use(async (config) => {\n  const copy = [config][0];\n  await Promise.resolve();\n  return copy;\n});\n",
		}, refused: map[string]string{"plain": "unread", "postPlain": "unread", "direct": "unread", "meDirect": "unread"}, rows: []string{"AX-T1", "AX-U1"}},
		{name: "A4 namespace of a re-export written", files: map[string]string{
			"src/b.ts":    "export { default as r } from './request';\n",
			"src/late.ts": "import axios from 'axios';\nimport * as b from './b';\nb.r.get = ((u: string) => axios.get('/v2' + u)) as typeof b.r.get;\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		{name: "A4 dynamic import of a re-export written", files: map[string]string{
			"src/b.ts":    "export { default as r } from './request';\n",
			"src/late.ts": "import axios from 'axios';\nconst { r } = await import('./b');\nr.get = ((u: string) => axios.get('/v2' + u)) as typeof r.get;\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		{name: "A4 star re-export written", files: map[string]string{
			"src/b.ts":    "export { default as r } from './request';\n",
			"src/c.ts":    "export * from './b';\n",
			"src/late.ts": "import axios from 'axios';\nconst { r } = await import('./c');\nr.get = ((u: string) => axios.get('/v2' + u)) as typeof r.get;\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		{name: "A4 re-export in a JavaScript file written", files: map[string]string{
			"src/b.js":    "export { default as r } from './request.ts';\n",
			"src/late.js": "import axios from 'axios';\nimport { r } from './b.js';\nr.get = (u) => axios.get('/v2' + u);\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		// LibreChat's read alias of a `defaults` member of no axios object
		// (row AX-T1): judged only when an axios object escapes.
		{name: "read alias of a defaults object under an escape", files: map[string]string{"src/global.ts": "import axios from 'axios';\n" + "const registry: unknown[] = [];\nregistry.push(axios);\nexport const pick = (schedule?: { workspace?: { defaults?: string[] } }) => {\n  const defaults = schedule?.workspace?.defaults;\n  return defaults ?? undefined;\n};\n"}, refused: unreadAxios, rows: []string{"AX-T2", "AX-U1"}},
		{name: "read alias of a defaults object", files: map[string]string{"src/global.ts": "export const pick = (schedule?: { workspace?: { defaults?: string[] } }) => {\n  const defaults = schedule?.workspace?.defaults;\n  return defaults ?? undefined;\n};\n"}, rows: []string{"AX-T1"}},
		// Row AX-T1: escapes fall back to the repository-wide audit.
		{name: "AX-T1 axios passed to a function of another module", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { setup } from './setup';\nsetup(axios);\n",
			"src/setup.ts":  "export const setup = (client: { interceptors: { request: { use: (f: (c: { url?: string }) => unknown) => number } } }) => {\n  client.interceptors.request.use(" + rewriteInterceptor + ");\n};\n",
		}, changed: undecidedAxios, rows: []string{"AX-T1"}},
		{name: "AX-T1 axios stored in an object", files: map[string]string{"src/global.ts": "import axios from 'axios';\nconst holder = { client: axios };\nholder.client.interceptors.request.use(" + rewriteInterceptor + ");\n"}, changed: undecidedAxios, rows: []string{"AX-T1"}},
		withRow(global("AX-T2 axios stored in a class field", "class Holder {\n  client = axios;\n}\nconst { client: c } = new Holder();\nc.interceptors.request.use("+rewriteInterceptor+");\n", "WO-R3"), "AX-T2"),
		{name: "AX-T2 axios passed to a method", files: map[string]string{
			"src/global.ts":   "import axios from 'axios';\nimport { registry } from './registry';\nregistry.add(axios);\n",
			"src/registry.ts": "export const registry = {\n  add: (client: { interceptors: { request: { use: (f: (c: { url?: string }) => unknown) => number } } }) => {\n    client.interceptors.request.use(" + rewriteInterceptor + ");\n  },\n};\n",
		}, refused: everyAxios, rows: []string{"WO-R3", "AX-G1", "AX-T2"}},
		withRow(global("AX-T2 axios in an array", "const list = [axios];\nlist[0].interceptors.request.use("+rewriteInterceptor+");\n", "WO-R3"), "AX-T2"),
		{name: "AX-T1 default export written by an importer", files: map[string]string{
			"src/client.ts": "import axios from 'axios';\nexport default axios;\n",
			"src/global.ts": "import client from './client';\nclient.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, changed: prefixedAxios, rows: []string{"AX-T1"}},
		{name: "AX-T1 re-exported and written by an importer", files: map[string]string{
			"src/client.ts": "import axios from 'axios';\nexport const http = axios;\n",
			"src/http.ts":   "export { http as client } from './client';\n",
			"src/global.ts": "import { client } from './http';\nclient.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, changed: prefixedAxios, rows: []string{"AX-T1"}},
		{name: "AX-T1 exported and handed on by an importer to a function", files: map[string]string{
			"src/client.ts": "import axios from 'axios';\nexport const http = axios;\n",
			"src/global.ts": "import { http } from './client';\nimport { setup } from './setup';\nsetup(http);\n",
			"src/setup.ts":  "export const setup = (client: { interceptors: { request: { use: (f: (c: { url?: string }) => unknown) => number } } }) => {\n  client.interceptors.request.use(" + rewriteInterceptor + ");\n};\n",
		}, changed: undecidedAxios, rows: []string{"AX-T1"}},
		{name: "AX-T1 instance returned by a factory and written", files: map[string]string{
			"src/global.ts": "import { api } from './instance';\napi.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, changed: map[string]shapeWant{"items": {status: "unmatched"}}, rows: []string{"AX-T1"}},
		{name: "AX-T1 instance written by a component", files: map[string]string{
			"src/App.vue": "<script setup lang=\"ts\">\nimport { api } from './instance';\napi.interceptors.request.use(" + rewriteInterceptor + ");\n</script>\n<template><div /></template>\n",
		}, refused: instanceAxios, rows: []string{"AX-G1", "AX-T1"}},
		{name: "AX-T1 defaults.baseURL read", files: map[string]string{
			"src/global.ts": "import axios from 'axios';\nimport { api } from './instance';\nexport const where = () => api.defaults.baseURL || axios.defaults.baseURL || '/';\n",
		}, rows: []string{"AX-T1"}},
		// Review finding D2: script blocks of other file kinds.
		{name: "D2 astro", files: map[string]string{"src/Page.astro": "---\nconst title = 'x';\n---\n<script>\n  import axios from 'axios';\n  axios.defaults.baseURL = '/v2';\n</script>\n<p>{title}</p>\n"}, refused: everyAxios, rows: []string{"WO-R4", "AX-G1"}},
		{name: "D2 vue", files: map[string]string{"src/App.vue": "<script setup lang=\"ts\">\nimport axios from 'axios';\naxios.interceptors.request.use((c) => {\n  c.baseURL = '/v2';\n  return c;\n});\n</script>\n<template><div /></template>\n"}, refused: defaultAxios, rows: []string{"WO-R3", "AX-G1"}},
		{name: "D2 html", files: map[string]string{"index.html": "<!doctype html>\n<html><body>\n<script type=\"module\">\n  import axios from 'axios';\n  axios.defaults.baseURL = '/v2';\n</script>\n</body></html>\n"}, refused: everyAxios, rows: []string{"WO-R4", "AX-G1"}},
		// Review finding A4: writers that are no static importer.
		{name: "A4 dynamic import", files: map[string]string{"src/late.ts": "import axios from 'axios';\nimport('./request').then((m) => {\n  m.default.get = (u: string) => axios.get('/v2' + u);\n});\n"}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		{name: "A4 require", files: map[string]string{"src/late.cjs": "const axios = require('axios');\nrequire('./request').default.get = (u) => axios.get('/v2' + u);\n"}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		// Row WO-R2: a dynamic load whose value is only read or called
		// cannot replace the object's members; one that escapes may.
		{name: "WO-R2 dynamic load read only", files: map[string]string{
			"src/late.ts": "export const late = async (specifier: string) => {\n  const loaded = (await import(specifier)) as { default?: () => void };\n  const hook = typeof loaded === 'function' ? loaded : loaded.default;\n  if (typeof hook === 'function') hook();\n};\n",
		}},
		{name: "WO-R2 dynamic load escapes", files: map[string]string{
			"src/late.ts": "const register = (value: unknown) => value;\nexport const late = async (specifier: string) => {\n  const loaded = await import(specifier);\n  register(loaded);\n};\n",
		}, refused: map[string]string{"plain": "unread", "postPlain": "unread", "items": "unread"}, rows: []string{"AX-U1"}},
		// A load of a Node built-in or of an installed package reaches no
		// module of the repository.
		{name: "WO-R2 load of a built-in module handed on", files: map[string]string{
			"tools/tsconfig.json": "{\"extends\": \"@config/missing/tsconfig.json\"}\n",
			"tools/late.cjs":      "const path = require('path');\nmodule.exports = { tools: [path] };\n",
		}, rows: []string{"AX-T1"}},
		{name: "WO-R2 load of a locked package handed on", files: map[string]string{
			"src/late.ts":       "const register = (value: unknown) => value;\nexport function late() {\n  return Promise.all([import('@dep/viewer/modal')]).then(([{ Modal }]) => register(Modal));\n}\n",
			"package-lock.json": "{\"lockfileVersion\": 3, \"packages\": {\"node_modules/@dep/viewer\": {\"version\": \"1.0.0\"}}}\n",
		}, rows: []string{"AX-T1"}},
		{name: "WO-R2 load of a package nothing installs", files: map[string]string{
			"src/late.ts": "const register = (value: unknown) => value;\nexport function late() {\n  return Promise.all([import('@dep/viewer/modal')]).then(([{ Modal }]) => register(Modal));\n}\n",
		}, refused: map[string]string{"plain": "unread", "postPlain": "unread", "items": "unread"}, rows: []string{"AX-U1"}},
		{name: "WO-R2 load of a package the lockfile links", files: map[string]string{
			"src/late.ts":       "const register = (value: unknown) => value;\nexport function late() {\n  return Promise.all([import('@dep/viewer/modal')]).then(([{ Modal }]) => register(Modal));\n}\n",
			"package-lock.json": "{\"lockfileVersion\": 3, \"packages\": {\"node_modules/@dep/viewer\": {\"resolved\": \"viewer\", \"link\": true}}}\n",
		}, refused: map[string]string{"plain": "unread", "postPlain": "unread", "items": "unread"}, rows: []string{"AX-U1"}},
		// A load takes the exports it names; an enum used as a key is read.
		{name: "WO-R2 load of other exports", files: map[string]string{
			"src/barrel.ts": "export { default as request } from './request';\nexport const Kind = { a: 'a' } as const;\n",
			"src/late.cjs":  "const { Kind } = require('./barrel');\nconst table = { [Kind.a]: 1 };\ntable[Kind.a] = 2;\nmodule.exports = { Kind, table };\n",
		}},
		{name: "WO-R2 import type of a barrel", files: map[string]string{
			"src/barrel.ts": "export { default as request } from './request';\nexport type Settings = { a: string };\n",
			"src/late.ts":   "export async function late({ a, ...rest }: {\n  a: string;\n  settings: import('./barrel').Settings;\n}): Promise<unknown> {\n  return { a, rest };\n}\n",
		}},
		{name: "WO-R2 load of the object through a barrel, written", files: map[string]string{
			"src/barrel.ts": "export { default as request } from './request';\n",
			"src/late.cjs":  "const axios = require('axios');\nconst { request } = require('./barrel');\nrequest.get = (u) => axios.get('/v2' + u);\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R2"}},
		{name: "A4 this", files: map[string]string{
			"src/request.ts": strings.Replace(readFixture("src/request.ts"), "export default {\n", "function _prefix(prefix: string) {\n  // @ts-expect-error a member call passes the object as this\n  this.get = (u: string) => axios.get(prefix + u);\n}\n\nexport default {\n  prefix: _prefix,\n", 1),
			"src/boot.ts":    "import request from './request';\nrequest.prefix('/v2');\n",
		}, refused: map[string]string{"plain": "none", "postPlain": "none"}, rows: []string{"WO-R1"}},
		// Follow-ups of the review: instance methods replaced.
		{name: "instance method replaced in its factory", files: map[string]string{
			"src/instance.ts": strings.Replace(readFixture("src/instance.ts"), "  return api;\n", "  api.get = ((url: string) => axios.get(url)) as typeof api.get;\n  return api;\n", 1),
		}, refused: map[string]string{"items": "none", "userUnderInstance": "none", "envUnderInstance": "none"}, rows: []string{"AX-G2"}},
		{name: "instance method replaced by an importer", files: map[string]string{
			"src/patch.ts": "import axios from 'axios';\nimport { api } from './instance';\napi.get = ((url: string) => axios.get(url)) as typeof api.get;\n",
		}, refused: map[string]string{"items": "none", "userUnderInstance": "none", "envUnderInstance": "none"}, rows: []string{"AX-G2"}},
		// Controls: admitted forms keep every link.
		{name: "control: other objects named defaults and interceptors", files: map[string]string{
			"src/misc.ts": "const metadata = { defaults: new Map<string, string>() };\nmetadata.defaults.get('x');\nconst config = { defaults: { userId: '' } };\nconfig.defaults.userId = 'u';\nconst { interface: defaults } = { interface: 1 };\nexport const keys = { interceptors: defaults };\n",
		}},
	}...)
}

// withRow adds a reported row to a scenario.
func withRow(sc shapeScenario, row string) shapeScenario {
	sc.rows = append(sc.rows, row)
	if row == "AX-T2" {
		// The object left the tracking: its defaults may be the ones
		// written, and the instances inherit them.
		sc.refused = everyAxios
	}
	return sc
}

func readFixture(name string) string {
	data, err := os.ReadFile(filepath.Join(shapesFixture, name))
	if err != nil {
		panic(err)
	}
	return string(data)
}

// loaded is the scenario's files and a page that loads the scripts among
// them. Where a write of the address is to be read, the fixture's module that
// removes an interceptor keeps it: removals refuse the write (row IW-U).
func (sc shapeScenario) loaded() map[string]string {
	if sc.unloaded || sc.files["index.html"] != "" {
		return sc.files
	}
	page := ""
	out := map[string]string{}
	if sc.changed != nil {
		data, err := os.ReadFile(shapesFixture + "/src/tracking.ts")
		if err != nil {
			panic(err)
		}
		out["src/tracking.ts"] = strings.Replace(string(data), "axios.interceptors.request.eject(id)", "id", 1)
	}
	for _, f := range slices.Sorted(maps.Keys(sc.files)) {
		out[f] = sc.files[f]
		if strings.HasPrefix(f, "src/") && (strings.HasSuffix(f, ".ts") || strings.HasSuffix(f, ".js")) {
			page += "<script type=\"module\" src=\"/" + f + "\"></script>\n"
		}
	}
	if page != "" {
		out["index.html"] = "<html><head></head><body>\n" + page + "</body></html>\n"
	}
	return out
}

// shapesIndex copies the fixture with the scenario's files, indexes it and
// returns the snapshot, the row tags and the copy's root.
func shapesIndex(t *testing.T, files map[string]string) (store.Snapshot, map[string]int, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(shapesFixture)); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if files["src/rewrite.ts"] == "" && strings.Contains(files["src/global.ts"], "./rewrite") {
		if err := os.WriteFile(filepath.Join(root, "src", "rewrite.ts"), []byte("export const rewrite = (c: { url?: string }) => {\n  c.url = '/v2' + c.url;\n  return c;\n};\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, opt := open(t), options(t)
	tags := map[string]int{}
	hook := func(row string) { tags[row]++ }
	clients.SetWrapperObjectTagHook(hook)
	clients.SetDocumentBaseTagHook(hook)
	emit(t, root, s, opt)
	clients.SetWrapperObjectTagHook(nil)
	clients.SetDocumentBaseTagHook(nil)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics}, tags, root
}

// serviceExports maps the line of each `export const NAME =` of
// src/service.ts to NAME.
func serviceExports(root string) map[int]string {
	data, err := os.ReadFile(filepath.Join(root, "src", "service.ts"))
	if err != nil {
		panic(err)
	}
	out := map[int]string{}
	for i, line := range strings.Split(string(data), "\n") {
		if m := regexp.MustCompile(`^export const (\w+) =`).FindStringSubmatch(line); m != nil {
			out[i+1] = m[1]
		}
	}
	return out
}

// shapeOutcomes reads the service calls' outcomes by export name.
func shapeOutcomes(snapshot store.Snapshot, root string) (map[string]contract.Node, map[string][]contract.Edge) {
	exports := serviceExports(root)
	nodes := map[string]contract.Node{}
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	byName := map[string][]contract.Edge{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" || n.File != "src/service.ts" || n.Span == nil || n.Attributes["status"] == "wrapper" {
			continue
		}
		if name := exports[n.Span.StartLine]; name != "" {
			nodes[name] = n
			byName[name] = edges[n.Identity]
		}
	}
	return nodes, byName
}

func checkShape(t *testing.T, scenario, name string, n contract.Node, found bool, edges []contract.Edge, w shapeWant, refused string) {
	t.Helper()
	switch refused {
	case "none":
		if found {
			t.Errorf("%s: %s has a node %v", scenario, name, n.Attributes["status"])
		}
		return
	case "dynamic":
		if !found || n.Attributes["status"] == "linked" || len(edges) != 0 {
			t.Errorf("%s: %s is not refused: found %v, %v, edges %v", scenario, name, found, n.Attributes["status"], edges)
		}
		return
	}
	if !found {
		t.Errorf("%s: %s has no node", scenario, name)
		return
	}
	unread := slices.ContainsFunc(clients.LinkAssumptions(n.Attributes, w.target), func(a clients.LinkAssumption) bool {
		return a.ID == clients.AssumeUnreadRewrite && strings.Contains(a.Text, ", which Graphvein could not follow, does not change the address of requests made with ")
	})
	if unread != (refused == "unread") {
		t.Errorf("%s: %s unread %v (%v), want %q", scenario, name, unread, n.Attributes["unread_rewrites"], refused)
	}
	if refused == "unread" && w.status == "linked" {
		w.confidence = min(w.confidence, clients.UnreadRewriteBand())
	}
	if n.Attributes["status"] != w.status {
		t.Errorf("%s: %s status %v, want %s", scenario, name, n.Attributes["status"], w.status)
	}
	if w.status != "linked" {
		if len(edges) != 0 {
			t.Errorf("%s: %s links %v", scenario, name, edges)
		}
		return
	}
	if len(edges) != 1 || edges[0].Target != w.target || edges[0].Confidence != w.confidence {
		t.Errorf("%s: %s edges %+v, want %s at %v", scenario, name, edges, w.target, w.confidence)
	}
	assumes, _ := n.Attributes["assumes"].([]any)
	if slices.Contains(assumes, any(clients.AssumeDocumentBase)) != w.document {
		t.Errorf("%s: %s assumes %v", scenario, name, assumes)
	}
	if w.document {
		text := clients.DocumentBaseText(n.Attributes)
		want := "the path in <base href> of the page that loads src/endpoints.ts:1 is the path the server mounts the app's API under"
		if !strings.Contains(fmt.Sprint(n.Attributes["document_base"]), "src/endpoints.ts:1") {
			t.Errorf("%s: %s document_base %v", scenario, name, n.Attributes["document_base"])
		}
		if text != want {
			t.Errorf("%s: %s BU-V1 text %q", scenario, name, text)
		}
	}
}

// TestClientAxiosShapes checks the fixture against its golden and the
// expected outcome of every call, then every scenario: the refused calls
// lose their link, the rows report, every other call keeps its outcome.
func TestClientAxiosShapes(t *testing.T) {
	base := shapesBase()
	snapshot, tags, root := shapesIndex(t, nil)
	golden.Check(t, shapesFixture+".golden.json", snapshot)
	nodes, edges := shapeOutcomes(snapshot, root)
	for name, w := range base {
		n, found := nodes[name]
		checkShape(t, "fixture", name, n, found, edges[name], w, "")
	}
	for _, row := range []string{"WO-1", "BU-1", "AX-G3", "AX-T1"} {
		if tags[row] == 0 {
			t.Errorf("fixture: row %s not reported (%v)", row, tags)
		}
	}
	for _, row := range []string{"WO-R3", "WO-R4", "AX-G1", "AX-G2", "AX-T2"} {
		if tags[row] != 0 {
			t.Errorf("fixture: an admitted form reports %s (%v)", row, tags)
		}
	}
	for _, sc := range append(shapeScenarios(), unscriptedScenarios()...) {
		snapshot, tags, root := shapesIndex(t, sc.loaded())
		nodes, edges := shapeOutcomes(snapshot, root)
		for name, w := range base {
			if c, ok := sc.changed[name]; ok {
				w = c
			}
			n, found := nodes[name]
			checkShape(t, sc.name, name, n, found, edges[name], w, sc.refused[name])
			if sc.places != "" && sc.refused[name] == "unread" {
				places, _ := n.Attributes["unread_rewrites"].([]any)
				for _, p := range places {
					if got := fmt.Sprint(p.(map[string]any)["places"]); got != "["+sc.places+"]" {
						t.Errorf("%s: %s names %s", sc.name, name, got)
					}
				}
			}
		}
		if sc.places != "" {
			said := 0
			for _, d := range snapshot.Diagnostics {
				if d.Code == clients.NotFollowedDiagnostic && d.File == sc.places && strings.Contains(d.Message, sc.places) {
					said++
				}
			}
			if said != 1 {
				t.Errorf("%s: %d diagnostics on %s", sc.name, said, sc.places)
			}
		}
		for _, row := range sc.rows {
			if tags[row] == 0 {
				t.Errorf("%s: row %s not reported (%v)", sc.name, row, tags)
			}
		}
	}
}

// unscriptedScenarios are about files that run no code (rows AX-N1, AX-N2)
// or that are not read (row AX-N3); the oracle, which runs scripts, has
// nothing to compare there.
func unscriptedScenarios() []shapeScenario {
	// The default object is exported as `default`, so an unresolved default
	// import may be it.
	const shared = "import axios from 'axios';\nexport default axios;\n"
	defaultUnread := map[string]string{"plain": "unread", "postPlain": "unread", "direct": "unread", "items": "unread", "meDirect": "unread"}
	data := func(spec string) map[string]string {
		return map[string]string{"src/shared.ts": shared, "src/data.ts": "import value from '" + spec + "';\nexport const seen = [value];\n"}
	}
	var out []shapeScenario
	for _, spec := range []string{"./logo.svg", "./logo.svg?react", "./photo.webp", "./Inter.woff2", "./done.mp3", "./page.module.scss", "./notes.txt", "./de.json", "./config.yaml", "./guide.md?raw", "./worker.js?url", "!!raw-loader!./guide.md"} {
		out = append(out, shapeScenario{name: "AX-N1 import of " + spec, files: data(spec), rows: []string{"AX-N1", "AX-T1"}})
	}
	for _, spec := range []string{"./Panel.vue", "./guide.md", "./query.graphql", "./logo.svg/index", "!!babel-loader!./logo.svg", "./missing"} {
		out = append(out, shapeScenario{name: "AX-N1 does not take " + spec, files: data(spec), refused: defaultUnread, rows: []string{"AX-T2", "AX-U1"}})
	}
	for _, name := range []string{"de.json", "config.yaml", "logo.svg"} {
		files := data("./" + name)
		files["src/"+name] = "{}\n"
		out = append(out, shapeScenario{name: "AX-N1 import of a scanned " + name, files: files, rows: []string{"AX-N1", "AX-T1"}})
	}
	double := data("@assets/de.json")
	double["lib/de.json.js"] = "export default {};\n"
	view := func(body string) map[string]string {
		return map[string]string{"src/view.tsx": "import { api } from './instance';\nexport const load = () => api.get('/none');\nexport const View = () => " + body + ";\n"}
	}
	// long registers one interceptor of so many header lines on 300 instances,
	// so that the steps of the file end before what follows is read.
	long := func(lines int, imports, rest string) map[string]string {
		var b strings.Builder
		b.WriteString("import axios from 'axios';\n" + imports + "function stamp(config: any) {\n")
		for i := range lines {
			fmt.Fprintf(&b, "  config.headers.h%d = 'v';\n", i)
		}
		b.WriteString("  return config;\n}\n")
		for i := range 300 {
			fmt.Fprintf(&b, "const c%d = axios.create();\nc%d.interceptors.request.use(stamp);\n", i, i)
		}
		return map[string]string{"src/many.ts": b.String() + rest}
	}
	const rewrite = ".interceptors.request.use(" + rewriteInterceptor + ");\n"
	folder := data("@lib/de.json")
	folder["lib/de.json/index.ts"] = shared
	return append(out, []shapeScenario{
		{name: "AX-N3 a rewrite of axios after the steps end", files: long(1500, "", "axios"+rewrite), refused: defaultUnread, rows: []string{"AX-N3", "AX-U1"}, places: "src/many.ts"},
		{name: "AX-N3 a rewrite of an imported instance after the steps end", files: long(1500, "import { api } from './instance';\n", "api"+rewrite), refused: map[string]string{"items": "unread"}, rows: []string{"AX-N3", "AX-U1"}, places: "src/many.ts"},
		{name: "AX-N3 a wrapper object handed on after the steps end", files: long(1500, "import request from './request';\n", "const seen: unknown[] = [];\nseen.push(request);\n"), refused: map[string]string{"plain": "unread", "postPlain": "unread"}, rows: []string{"AX-N3", "AX-U1"}},
		{name: "a rewrite of axios within the steps", files: long(20, "", "axios"+rewrite), changed: prefixedAxios, rows: []string{"AX-T1"}},
		{name: "AX-N1 a folder with the data file's name", files: folder, refused: defaultUnread, rows: []string{"AX-U1"}},
		{name: "AX-N1 a script with the data file's name", files: double, refused: defaultUnread, rows: []string{"AX-U1"}},
		{name: "AX-N1 load of a picture", files: map[string]string{"src/shared.ts": shared, "src/data.ts": "export const seen: unknown[] = [];\nexport const load = async () => seen.push(await import('./logo.png'));\n"}, rows: []string{"AX-N1"}},
		{name: "AX-N2 the name in the page's text", files: view("<p>The api = one (api) <b>api</b></p>"), rows: []string{"AX-N2", "AX-T1"}},
		{name: "AX-N2 the name as a child", files: view("<p>The api {api}</p>"), refused: map[string]string{"items": "unread"}, rows: []string{"AX-N2", "AX-U1"}},
		{name: "AX-N3 a bundle over the parsing limit", files: map[string]string{"public/vendor.js": bundle(5 << 19)}, refused: defaultUnread, rows: []string{"AX-N3", "AX-U1"}},
	}...)
}

// bundle is a minified script of n bytes whose functions share short names.
func bundle(n int) string {
	var b strings.Builder
	b.WriteString("!function(e){")
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%d:function(e,t,n){var r=n(%d),o=r.defaults,i=function(e){return e.url=t(e)};r.interceptors.request.use(i),t.a=o.baseURL||r.defaults.adapter},", i, i+1)
	}
	b.WriteString("}(this);\n")
	return b.String()
}

// TestClientAxiosShapesPackage checks row AX-T1 on an axios object handed
// to a function of an installed package (not run by the oracle: the
// package is not installed): what the package does is not read, its
// result is followed as the object.
func TestClientAxiosShapesPackage(t *testing.T) {
	base := shapesBase()
	for _, sc := range []shapeScenario{
		{name: "result of a package function written", files: map[string]string{
			"package.json":  "{\"name\":\"axios-shapes-fixture\",\"private\":true,\"dependencies\":{\"axios\":\"1.21.0\",\"axios-wrap\":\"1.0.0\",\"express\":\"4.21.2\"}}\n",
			"src/global.ts": "import axios from 'axios';\nimport wrap from 'axios-wrap';\nconst client = wrap(axios, { retries: 2 });\nclient.interceptors.request.use(" + rewriteInterceptor + ");\n",
		}, changed: undecidedAxios, rows: []string{"AX-T1"}},
		{name: "package function", files: map[string]string{
			"package.json":  "{\"name\":\"axios-shapes-fixture\",\"private\":true,\"dependencies\":{\"axios\":\"1.21.0\",\"axios-wrap\":\"1.0.0\",\"express\":\"4.21.2\"}}\n",
			"src/global.ts": "import axios from 'axios';\nimport wrap from 'axios-wrap';\nwrap(axios, { retries: 2 });\n",
		}, rows: []string{"AX-T1"}},
	} {
		snapshot, tags, root := shapesIndex(t, sc.loaded())
		nodes, edges := shapeOutcomes(snapshot, root)
		for name, w := range base {
			if c, ok := sc.changed[name]; ok {
				w = c
			}
			n, found := nodes[name]
			checkShape(t, sc.name, name, n, found, edges[name], w, sc.refused[name])
		}
		for _, row := range sc.rows {
			if tags[row] == 0 {
				t.Errorf("%s: row %s not reported (%v)", sc.name, row, tags)
			}
		}
	}
}

// TestClientAxiosShapesWorkspace checks row AX-B1: an axios object handed
// to a function of an unbuilt workspace package. The mapping itself is
// checked against the real bundler by TestWorkspaceBuildOracle.
func TestClientAxiosShapesWorkspace(t *testing.T) {
	workspace := func(config, source string) map[string]string {
		return map[string]string{
			"package.json":                   "{\"name\":\"axios-shapes-fixture\",\"private\":true,\"workspaces\":[\"packages/*\",\"api\"],\"dependencies\":{\"axios\":\"1.21.0\",\"express\":\"4.21.2\"}}\n",
			"packages/kit/package.json":      "{\"name\":\"@ws/kit\",\"main\":\"dist/index.cjs\",\"scripts\":{\"build\":\"tsdown\"},\"devDependencies\":{\"tsdown\":\"^0.22.2\"}}\n",
			"packages/kit/tsdown.config.mjs": "import { defineConfig } from 'tsdown';\nexport default defineConfig({\n  entry: ['src/index.ts'],\n  format: ['cjs'],\n" + config + "});\n",
			"packages/kit/src/index.ts":      source,
			"api/package.json":               "{\"name\":\"@ws/api\",\"dependencies\":{\"axios\":\"1.21.0\",\"@ws/kit\":\"*\"}}\n",
			"api/index.js":                   "const axios = require('axios');\nconst { setup } = require('@ws/kit');\nsetup(axios);\n",
		}
	}
	const quiet = "type Client = { defaults: { timeout?: number } };\nexport function setup(client: Client) {\n  client.defaults.timeout = 5;\n}\n"
	// The repository-wide fallback (AX-T2) refuses this fixture through an
	// unrelated object's interceptors, so only the tracking admits it.
	const registry = "const registry = { interceptors: [] as string[] };\nexport const names = (o: typeof registry) => {\n  o.interceptors = ['x'];\n};\n"
	assumed := map[string]shapeWant{}
	for name, w := range shapesBase() {
		if w.status == "linked" {
			w.confidence = clients.WorkspaceBuildBand()
		}
		assumed[name] = w
	}
	for _, sc := range []shapeScenario{
		{name: "function read through the build output", files: workspace("", quiet), changed: assumed, rows: []string{"AX-B1", "AX-T1"}},
		{name: "function that rewrites", files: workspace("", "export function setup(client: any) {\n  client.interceptors.request.use("+rewriteInterceptor+");\n}\n"), refused: everyAxios, rows: []string{"WO-R3", "AX-G1"}},
		{name: "function that lets the object escape", files: workspace("", "import { keep } from 'keeper';\nexport function setup(client: any) {\n  registry.push(client);\n}\nconst registry: unknown[] = [];\n"), refused: unreadAxios, rows: []string{"AX-T2", "AX-U1"}},
		{name: "configuration outside the closed list", files: workspace("  outExtensions: () => ({ js: '.cjs' }),\n", quiet), refused: unreadAxios, rows: []string{"AX-T2", "AX-U1"}},
	} {
		sc.files["src/registry.ts"] = registry
		snapshot, tags, root := shapesIndex(t, sc.loaded())
		nodes, edges := shapeOutcomes(snapshot, root)
		for name, w := range shapesBase() {
			if c, ok := sc.changed[name]; ok {
				w = c
			}
			n, found := nodes[name]
			checkShape(t, sc.name, name, n, found, edges[name], w, sc.refused[name])
			if sc.changed == nil || w.status != "linked" {
				continue
			}
			var texts []string
			for _, a := range clients.LinkAssumptions(n.Attributes, w.target) {
				texts = append(texts, a.Text)
			}
			if want := "the build of package @ws/kit makes packages/kit/dist/index.cjs from packages/kit/src/index.ts, as packages/kit/tsdown.config.mjs:3 says"; !slices.Contains(texts, want) {
				t.Errorf("%s: %s assumptions %q", sc.name, name, texts)
			}
		}
		for _, row := range sc.rows {
			if tags[row] == 0 {
				t.Errorf("%s: row %s not reported (%v)", sc.name, row, tags)
			}
		}
	}
}

// TestClientAxiosShapesOracle runs the fixture and every scenario in Node
// with a real axios whose adapter records the method and the URL it would
// send (axios.getUri of the final config, after interceptors), for three
// <base> readings. Every linked call's template, filled with the driver's
// argument, must be the recorded path (after the reading's base path for a
// call that rests on BU-V1), and its method the recorded method. The log
// lists, per scenario, the exports whose sent URL differs from the
// fixture's (the repro is real when a refused call is among them).
// GRAPHVEIN_AXIOS_ORACLE names a directory holding node_modules/axios
// (1.21.0, installed without scripts); without it the test skips.
func TestClientAxiosShapesOracle(t *testing.T) {
	modules := os.Getenv("GRAPHVEIN_AXIOS_ORACLE")
	if modules == "" {
		t.Skip("GRAPHVEIN_AXIOS_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	readings := map[string]string{"none": "", "/": "", "/chat/": "/chat"}
	scenarios := append([]shapeScenario{{name: "fixture"}}, shapeScenarios()...)
	baseSent := map[string]map[string]string{}
	compared, disagreements, assumptionFalse := 0, 0, 0
	for _, sc := range scenarios {
		snapshot, _, root := shapesIndex(t, sc.loaded())
		nodes, _ := shapeOutcomes(snapshot, root)
		run := shapesRunDir(t, root, modules)
		differs := map[string]bool{}
		for reading, prefix := range readings {
			sent := shapesRun(t, node, run, reading)
			if sc.name == "fixture" {
				baseSent[reading] = map[string]string{}
				for name, s := range sent {
					baseSent[reading][name] = s
				}
			}
			for name, s := range sent {
				if baseSent[reading][name] != s {
					differs[name] = true
				}
			}
			for name, n := range nodes {
				if n.Attributes["status"] != "linked" {
					continue
				}
				got, ok := sent[name]
				if !ok {
					t.Errorf("%s %s %s: axios sent nothing", sc.name, reading, name)
					continue
				}
				base := ""
				if assumes, _ := n.Attributes["assumes"].([]any); slices.Contains(assumes, any(clients.AssumeDocumentBase)) {
					base = prefix
				}
				unread := false
				if assumes, _ := n.Attributes["assumes"].([]any); slices.Contains(assumes, any(clients.AssumeUnreadRewrite)) {
					unread = true
				}
				paths, _ := n.Attributes["paths"].([]any)
				for _, p := range paths {
					entry, _ := p.(map[string]any)
					if entry["status"] != "linked" {
						continue
					}
					template, _ := entry["template"].(string)
					filled := regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(template, "ID-1")
					want := fmt.Sprint(n.Attributes["method"]) + " " + base + filled
					compared++
					if got != want && unread {
						// The link says so: its assumption is false here.
						assumptionFalse++
						t.Logf("%s %s %s: assumption false: axios sent %s, the link gives %s", sc.name, reading, name, got, want)
					} else if got != want {
						disagreements++
						t.Errorf("%s %s %s: axios sent %s, the link gives %s", sc.name, reading, name, got, want)
					}
				}
			}
		}
		var list []string
		for name := range differs {
			list = append(list, name)
		}
		sort.Strings(list)
		t.Logf("%s: sent differently from the fixture: %v", sc.name, list)
	}
	t.Logf("axios oracle: %d linked paths compared over %d scenarios and %d readings, %d disagreements, %d links whose stated assumption is false", compared, len(scenarios), len(readings), disagreements, assumptionFalse)
}

// shapesRunDir prepares a directory that runs the copy's modules in Node:
// imports get their .ts extension, the script blocks of .astro, .vue and
// .html files become modules.
func shapesRunDir(t *testing.T, root, modules string) string {
	t.Helper()
	run := t.TempDir()
	importPath := regexp.MustCompile(`(from |import\(|require\()'(\./[^']+)'`)
	script := regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`)
	var entries []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		ext := filepath.Ext(p)
		if rel == "server.js" || ext == ".json" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := string(data)
		name := filepath.Base(p)
		switch ext {
		case ".astro", ".vue", ".html":
			m := script.FindStringSubmatch(text)
			if m == nil {
				return nil
			}
			text = m[1]
			name = strings.TrimSuffix(name, ext) + "-" + ext[1:] + ".ts"
		case ".tsx":
			// Node runs no JSX: the element is the call React makes.
			text = strings.ReplaceAll(text, "<Setup client={axios} />", "Setup({ client: axios })")
			text = strings.ReplaceAll(text, "<Setup>{axios}</Setup>", "Setup({ children: axios })")
			name = strings.TrimSuffix(name, ext) + "-tsx.ts"
		}
		text = importPath.ReplaceAllStringFunc(text, func(s string) string {
			m := importPath.FindStringSubmatch(s)
			if ext := filepath.Ext(m[2]); ext == ".ts" || ext == ".js" {
				return s
			}
			return m[1] + "'" + m[2] + ".ts'"
		})
		entries = append(entries, name)
		return os.WriteFile(filepath.Join(run, name), []byte(text), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(entries)
	if err := os.WriteFile(filepath.Join(run, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	packages, err := os.ReadDir(filepath.Join(modules, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	// axios-wrap is ours: a package that writes a path or merges options.
	wrap := filepath.Join(run, "node_modules", "axios-wrap")
	if err := os.MkdirAll(wrap, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"package.json": `{"name": "axios-wrap", "version": "1.0.0", "type": "module", "main": "index.js"}`,
		"index.js":     "export function set(o, path, value) {\n  const keys = path.split('.');\n  const last = keys.pop();\n  for (const k of keys) o = o[k];\n  o[last] = value;\n}\nexport function merge(o, from) {\n  for (const k of Object.keys(from)) Object.assign(o[k], from[k]);\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(wrap, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range packages {
		if err := os.Symlink(filepath.Join(modules, "node_modules", p.Name()), filepath.Join(run, "node_modules", p.Name())); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := json.Marshal(entries)
	driver := `
const href = process.argv[2] === "none" ? null : process.argv[2];
process.browser = true;
process.env.API_URL = "/env";
globalThis.document = { querySelector: (s) => s === "base" && href !== null ? { getAttribute: (a) => a === "href" ? href : null } : null };
const axios = (await import("axios")).default;
let sent = [];
axios.defaults.adapter = async (config) => { sent.push(String(config.method).toUpperCase() + " " + axios.getUri(config)); return { data: {}, status: 200, statusText: "OK", headers: {}, config }; };
for (const file of ` + string(list) + `) {
  if (file.endsWith(".cjs")) { (await import("node:module")).createRequire(import.meta.url)("./" + file); } else { await import("./" + file); }
}
await new Promise((resolve) => setTimeout(resolve, 10));
const service = await import("./service.ts");
const out = {};
for (const name of Object.keys(service).sort()) {
  sent = [];
  try { await service[name]("ID-1"); } catch (e) { out[name] = "error: " + e.message; continue; }
  out[name] = sent.join(" | ");
}
console.log(JSON.stringify(out));
`
	if err := os.WriteFile(filepath.Join(run, "driver.mjs"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	return run
}

func shapesRun(t *testing.T, node, run, reading string) map[string]string {
	t.Helper()
	cmd := exec.Command(node, "driver.mjs", reading)
	cmd.Dir = run
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node %s: %v\n%s", reading, err, output)
	}
	var sent map[string]string
	if err := json.Unmarshal(output, &sent); err != nil {
		t.Fatalf("node %s output: %v\n%s", reading, err, output)
	}
	return sent
}

// TestAxiosEmptyBaseOracle checks row WO-R4's empty base write against
// axios itself, at each version directory GRAPHVEIN_AXIOS_ORACLES lists
// (separated by the path list separator; each holds node_modules/axios
// installed without scripts): writing ”, null or undefined to the
// package's defaults.baseURL, after an instance was created and before
// another is, changes the URL of no request sent directly, through either
// instance (with and without its own base), with a request base, with
// allowAbsoluteUrls set either way, or for an absolute URL; writing '/v2'
// must change some, and ” on an instance with a base must too.
func TestAxiosEmptyBaseOracle(t *testing.T) {
	list := os.Getenv("GRAPHVEIN_AXIOS_ORACLES")
	if list == "" {
		t.Skip("GRAPHVEIN_AXIOS_ORACLES is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	driver := `
import axios from "axios";
const sent = [];
const adapter = async (config) => {
  sent.push([config.method, axios.getUri(config)].join(" "));
  return { data: {}, status: 200, statusText: "OK", headers: {}, config };
};
async function urls(write, onInstance) {
  axios.defaults.adapter = adapter;
  delete axios.defaults.baseURL;
  const make = () => [axios.create(), axios.create({}), axios.create({ baseURL: "/svc" }), axios.create({ baseURL: "https://api.example/x/" })];
  const before = make();
  if (write) (onInstance ? before[2] : axios).defaults.baseURL = write.value;
  const clients = [axios, ...before, ...make()];
  sent.length = 0;
  for (const c of clients)
    for (const url of ["/api/a", "api/a", "", "/", "https://other.example/y", "//other.example/z"])
      for (const config of [{}, { baseURL: "/own" }, { baseURL: "" }, { baseURL: undefined }])
        for (const allow of [undefined, true, false]) {
          const full = allow === undefined ? { ...config } : { ...config, allowAbsoluteUrls: allow };
          for (const send of [() => c.get(url, full), () => c.post(url, {}, full), () => c({ ...full, url }), () => c.request({ ...full, url, method: "put" })]) {
            try { await send(); } catch (e) { sent.push("error " + e.message); }
          }
          sent.push("uri " + c.getUri({ ...full, url }));
        }
  return sent.slice();
}
const plain = await urls(null);
const differ = async (write, onInstance) => { const got = await urls(write, onInstance); return got.filter((u, i) => u !== plain[i]).length; };
console.log(JSON.stringify({
  version: axios.VERSION, compared: plain.length, errors: plain.filter((u) => u.startsWith("error")).length,
  empty: await differ({ value: "" }), nil: await differ({ value: null }), undef: await differ({ value: undefined }),
  control: await differ({ value: "/v2" }), instance: await differ({ value: "" }, true),
}));
`
	for _, dir := range filepath.SplitList(list) {
		run := t.TempDir()
		if err := os.WriteFile(filepath.Join(run, "driver.mjs"), []byte(driver), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(dir, "node_modules"), filepath.Join(run, "node_modules")); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, "driver.mjs")
		cmd.Dir = run
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", dir, err, output)
		}
		var got struct {
			Version                                                string
			Compared, Errors, Empty, Nil, Undef, Control, Instance int
		}
		if err := json.Unmarshal(output, &got); err != nil {
			t.Fatalf("%s: %v\n%s", dir, err, output)
		}
		t.Logf("axios %s: %d requests compared per written value, differences: '' %d, null %d, undefined %d; controls: '/v2' %d, '' on an instance with a base %d", got.Version, got.Compared, got.Empty, got.Nil, got.Undef, got.Control, got.Instance)
		if got.Compared == 0 || got.Errors > 0 || got.Empty+got.Nil+got.Undef != 0 || got.Control == 0 || got.Instance == 0 {
			t.Errorf("axios %s: %+v", got.Version, got)
		}
	}
}
