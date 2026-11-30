# Query-only changes keep the path fixture (T087)

Rows QM-1 to QM-5 and QM-D of `docs/extract/clients.md`, "Query-only
changes keep the path (T087 QM)" (T050 family QM, pieces U3a and U3b).
`TestQMContract` (`internal/index`) checks every client call against its
row (method, status, edge; independent of the golden), the golden, that
every row's branch reports, and the warm replay. `TestQMNodeOracle` runs
the fixture's own functions in Node (`scripts/oracle/client_incremental.mjs`)
on a page at `http://page.example/app/page` with a stub fetch and a stub
axios (axios's own base rule), and checks every linked path and origin
against the WHATWG URL Node builds.

The forms follow the langflow and owncast calls T050 found (section 3).

| Site | Form | Row | extractors-65 (T087) | before T087 |
|---|---|---|---|---|
| `lets.ts:12` | `let url`; `url += \`?${q.join('&')}\`` in an `if` | QM-1 | GET /t087/items 0.9 | dynamic |
| `lets.ts:19` | `let url = \`/t087/users?skip=...\``; `url += \`&search=...\`` | QM-1 | GET /t087/users 0.9 | dynamic |
| `lets.ts:29` | `let buildUrl = buildPath(id)`; `buildUrl = \`${buildUrl}?...\`` | QM-1 | POST /t087/build/:id/flow 0.9 | dynamic |
| `lets.ts:34` | `u = u + '?page=' + page` | QM-1 | GET /t087/items 0.9 | dynamic |
| `lets.ts:38` | `let` never written | QM-D | dynamic (unread, as before) | dynamic |
| `lets.ts:43-99` | `+= '/x'`; `+= '&a=1'` without `?`; `url = other`; a write in a loop, in a closure, in a hoisted function; a write after the call; `var`; a read from a nested arrow; `||=`; a dynamic suffix | QM-D | dynamic | dynamic |
| `helpers.ts:48-56` | `addQueryParams` returning `buildQueryStringUrl(url, params)` (default import; `forEach` callback, conditional `${baseUrl}?${qs}` / `baseUrl`), a const, a direct argument, `params.page = 1` before | QM-2 | GET /t087/flows, /t087/projects/:id 0.9 | dynamic |
| `helpers.ts:59` | the chain from a helper that is no executable helper (`console.log` statement) | QM-2 | GET /t087/flows 0.9 | dynamic |
| `helpers.ts:62-65` | `buildQueryStringUrl` directly; `p + '?page=' + page` | QM-2 | GET /t087/items 0.9 | dynamic |
| `helpers.ts:68-83` | `p.trim()`; `arguments[0] =`; `p` written; `p + '/x'`; a block-shadowed `p`; a fall-through end | QM-D | dynamic | dynamic |
| `urls.ts:13-19` | `new URL(baseUrl, window.location.origin)`, `searchParams.set` in an `if`, axios instance with `baseURL: '/backend'` | QM-3 | GET /t087/memories, /t087/memories/:id/messages 0.9 (not under /backend) | dynamic |
| `urls.ts:25` | `new URL(HIDE, window.location.toString())`, `append`, `const s = url.toString()`, inline init | QM-3 | POST /t087/hide 0.9 | dynamic |
| `urls.ts:36` | the owncast form: init is a local `options` const | QM-3 | POST /t087/hide 0.9 (path by QM-3, method by T085 FI-2) | dynamic |
| `urls.ts:44` | `location.href`, `search =`, `hash =`, `delete`, `sort()` | QM-4 | GET /t087/items 0.9 | dynamic |
| `urls.ts:49` | absolute input with `searchParams.set` | QM-4 | GET /t087/items 0.7 | dynamic |
| `urls.ts:53` | `window.location.href`, `toString()` | QM-3 | GET /t087/items 0.9 | dynamic |
| `urls.ts:57-99` | `globalThis.location`; `document.baseURI`; relative, protocol-relative, `%`-encoded input; `pathname =`; `f(u)`; `const sp = u.searchParams`; a query statement in a closure; after the use | QM-D | dynamic | dynamic |
| `urls.ts:105` | `'/backend' + u.toString()` | QM-D | unmatched `/{}` (unchanged) | same |
| `shadow.ts:5` | `window` bound in the file | QM-D | GET /t087/items 0.7 through the bound object's literal origin (unchanged) | same |
| `poll.ts:6`, `:14` | `fetch(\`${url}?event_delivery=...\`)` in a loop; a forwarding wrapper | QM-5 | wrapper | dynamic; not a call |
| `poll.ts:19`, `:21` | invocations, direct and through the forwarding wrapper | QM-5 | GET /t087/events/:id 0.9 | not calls |
| `poll.ts:24-27` | `` `${url}/x` ``, `` `${url}#x` `` | QM-D | dynamic | dynamic |
| `poll.ts:34` | `` `/t087/projects/${id}?q=1` ``: a parameter after a literal prefix | QM-D | GET /t087/projects/:id 0.9, a request (no wrapper) | same |
| `extend.ts:4-8` | after `searchParams.set`/`append`, `hash =` or `search =` (QM-3 included): `+ '/x'`, `` `${u.toString()}/x` ``, `+ '&b=2'` (T093) | QM-4 | dynamic | GET /t087/items/x 0.9 or 0.7, `:8` unmatched `/t087/items&b=2` (Node: path /t087/items) |
| `extend.ts:9-10` | after `searchParams.set`: `+ '#x'`, `+ ''` | QM-4 | GET /t087/items 0.9 | same |
| `extend.ts:11` | no query statement: `u.href + '/x'` | QM-3 | GET /t087/items/x 0.9 | same |
| `exec.ts:4`, `:13` | executable helpers (a plain return, an `if`/`else` both returning) | QM-D | GET /t087/items/x 0.9 | same |
| `exec.ts:7`, `:9`, `:11`, `exec-use.ts:4` | a reassigned function declaration, a parameter written in a default, an `if` without `else` that can fall through, a live export its module reassigns (T093) | QM-D | dynamic | GET /t087/items/x 0.9 |

With T085 (FI) merged, `urls.ts:36` links POST /t087/hide 0.9 (QM-3 reads
the path, FI-2 the method); the Node oracle also checks each linked call's
method against Node's `Request`.
