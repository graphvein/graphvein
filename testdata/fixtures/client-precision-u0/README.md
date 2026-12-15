# Client precision corrections fixture (T081)

Rows CP-1 to CP-12 of `docs/extract/clients.md`, "Client precision
corrections (T081)" (T050 piece U0). `TestClientPrecisionContract`
(`internal/index`) checks every client call against its row (method,
status, edge; independent of the golden), the golden, that every row's
branch reports, and the warm replay. `TestClientPrecisionNodeOracle` runs
the fixture's own functions in Node (`scripts/oracle/client_precision.mjs`)
with a stub fetch and checks the claimed methods, paths and origins against
`new Request(url, init).method` and `new URL`.

| Site | Form | Row | extractors-65 | extractors-64 |
|---|---|---|---|---|
| `spread.ts:5` | `{...SAFE}`, SAFE only spread and member-read | CP-U | POST 0.9 | POST 0.9 |
| `spread.ts:6` | `{...SHARED}`, exported, `importer.ts` writes `SHARED.method` | CP-1 | dynamic | POST 0.9 (Node: DELETE) |
| `spread.ts:10` | local `o.method = 'PUT'` after the declaration | CP-1 | dynamic | POST 0.9 (Node: PUT) |
| `spread.ts:16` | alias `const a = o; a.method = ...` | CP-1 | dynamic | POST 0.9 (Node: DELETE) |
| `spread.ts:21` | `o.flip()` writing `this.method` | CP-1 | dynamic | POST 0.9 (Node: DELETE) |
| `spread.ts:26` | `Object.assign(o, ...)` | CP-1 | dynamic | POST 0.9 (Node: PUT) |
| `spread.ts:31` | `prepare(o)` | CP-1 | dynamic | POST 0.9 |
| `spread.ts:35` | a write in a closure after the call | CP-1 | dynamic | POST 0.9 |
| `spread.ts:42` | escaped spread, later own `method` | CP-U | DELETE 0.9 | DELETE 0.9 |
| `spread.ts:46` | `fetch(u, o)`, the direct nonliteral init (since T085 read by row FI-2: PUT 0.9) | CP-U | dynamic | dynamic |
| `spread.ts:47` | `{...o}` where `o` is also a direct fetch init | CP-U | PUT 0.9 | PUT 0.9 |
| `spread.ts:49` | `method: CFG.method`, module const | CP-U | PUT 0.9 | PUT 0.9 |
| `spread.ts:53` | `method: c.method`, `c` written | CP-1 | dynamic | PUT 0.9 (Node: DELETE) |
| `spread.ts:55` | the wrapper `api` | CP-U | wrapper | wrapper |
| `spread.ts:59` | `api(path, {...o})`, `o` written | CP-1 | dynamic | POST 0.9 (Node: PUT) |
| `methods.ts:3-4` | `post`, `delete` | CP-U | POST, DELETE 0.9 | same |
| `methods.ts:5-7` | `patch`, `Patch`, `patch` to an `ANY` route | CP-3 | unmatched, method as written | PATCH 0.9 |
| `methods.ts:8` | `PATCH` | CP-U | PATCH 0.9 | PATCH 0.9 |
| `methods.ts:9` | `PROPFIND` to an `ANY` route | CP-U | PROPFIND 0.9 | PROPFIND 0.9 |
| `methods.ts:10-13` | `connect`, `TRACE`, `'GET '`, `''` (Node throws) | CP-2 | dynamic | unmatched |
| `methods.ts:14` | `method: null` (Node: `null`) to an `ANY` route | CP-3 | unmatched | NULL 0.9 |
| `methods.ts:15` | axios `method: 'patch'` | CP-U | PATCH 0.9 | PATCH 0.9 |
| `methods.ts:17`, `:19`, `:20` | `FROB`, `DESCRIBE`, `PRI` to an `ANY` route: not in Node's llhttp list (T093) | CP-3 | unmatched | ANY 0.9 (also before T093) |
| `methods.ts:18`, `:21` | `QUERY`, `M-SEARCH` to an `ANY` route: in Node's list | CP-U | ANY 0.9 | ANY 0.9 |
| `patterns.ts:4-18` | a destructured, renamed, nested, array, rest, defaulted-pattern parameter, a for-of head pattern, a catch pattern shadowing the module's `O` (init, spread, member read), `method` (shorthand) and `url` (T093) | CP-7 | dynamic (`patterns.ts:18`: path dynamic, POST) | PUT 0.9 (the outer `O`; `:9` was already dynamic), `POST /t081-items` 0.9 for `:18` (also before T093) |
| `patterns.ts:19` | the module bindings `url` and `O` themselves | CP-U | PUT 0.9 | PUT 0.9 |
| `patterns.js:4-9` | JavaScript `O = {}` and `url = '/t081-url/a'` defaults, `...O`, `{ method }` (T093) | CP-7 | dynamic | PUT 0.9, `GET /t081-items` 0.9 (also before T093) |
| `patterns.js:10` | the module bindings themselves | CP-U | PUT 0.9 | PUT 0.9 |
| `spread.ts:63` | `fetch(URLS.a)`, `importer.ts` writes `URLS.a` (T093) | CP-8 | dynamic | `GET /t081-items` 0.9, also before T093 (Node: `/t081-url/a`) |
| `ns.ts:4`, `:6` | `importer.ts` writes `ns.NS.a` through a namespace import, which may write any export of `ns.ts` (T093) | CP-8 | dynamic | `GET /t081-items` 0.9, also before T093 (Node: `/t081-url/b` for `:4`) |
| `env.ts:4`, `env.ts:6-9` | env base with `""` and loopback fallbacks, a module const | CP-U | 0.9 | 0.9 |
| `env.ts:5` | path fallback `\|\| '/base'` (Node: `/base/t081-env` with the variable unset) | CP-5 | dynamic since T086 Revision 1 (0.9 under T081) | 0.9 |
| `env.ts:10-14` | external, trailing-slash, relative, protocol-relative fallbacks, a module const | CP-5 | dynamic | 0.9 |
| `urls.ts:4` | URL object used once | CP-U | 0.7 | 0.7 |
| `urls.ts:9` | `u.pathname` written after the use in a loop | CP-4 | dynamic | 0.7 |
| `urls.ts:16` | written in a hoisted function after the use | CP-4 | dynamic | 0.7 (Node: `/t081-url/b`) |
| `urls.ts:24` | written in a function declared before the URL | CP-4 | dynamic | 0.7 (Node: `/t081-url/b`) |
| `urls.ts:28` | `{ u }` after the use | CP-4 | dynamic | 0.7 |
| `urls.ts:33` | exported URL object | CP-4 | dynamic | 0.7 |
| `urls.ts:36-37` | two serializations: the first stays, the second is dynamic (unchanged) | CP-U | 0.7, dynamic | same |
| `urls.ts:41` | a parameter `u` of another function | CP-U | 0.7 | 0.7 |
| `urls.ts:49` | `u.host` assigned, use after it | CP-U | 0.7 | 0.7 |
| `urls.ts:53` | `u.host` assigned, use inside an arrow | CP-4 | dynamic | 0.7 (Node: `example.com`) |
| `ambient.ts:11-12` | `method: M`, `declare const` (one of two declarators) | CP-6 | dynamic (S41 integration) | GET 0.9 |
| `ambient.ts:13-14` | `declare let`, `declare var` | CP-U | dynamic | dynamic |
| `ambient.ts:15` | `export declare const` of `types/cfg.d.ts`, imported | CP-6 | dynamic | GET 0.9 |
| `ambient.ts:16-17` | `declare module` member, `declare global` member | CP-U | dynamic | dynamic |
| `ambient.ts:18-19` | `{...SPREAD}`, `{method: 'POST', ...SPREAD}`, ambient `SPREAD` | CP-6 | dynamic | GET 0.9, POST 0.9 |
| `ambient.ts:20` | `{...SPREAD, method: 'PUT'}` | CP-U | PUT 0.9 | PUT 0.9 |
| `ambient.ts:21-23` | ambient base `BASE + '/t081-items'`, template, `.d.ts` `export const` | CP-6 | dynamic, no template | unmatched `/undefined/t081-items` |
| `ambient.ts:27-31` | through a local const: method, FI-2 init `{method: M}`, base | CP-6 | dynamic | GET 0.9, GET 0.9 (FI-2), unmatched `/undefined/...` |
| `escape.ts:10`, `:16`, `:22`, `:28` | `const a = O.inner; a.method = ...` (method member, spread, deeper chain, destructured member) (T094) | CP-9 | dynamic | POST 0.9 (Node: DELETE, DELETE, PUT, DELETE) |
| `escape.ts:34` | `const { inner } = O`: O itself stored | CP-1 | dynamic | dynamic |
| `escape.ts:40`, `:46`, `:53` | `mutate(O.inner)`, a spread copy `{...O}` written below, an alias of an alias (T094) | CP-9 | dynamic | POST 0.9 (Node: PUT, DELETE, PUT) |
| `escape.ts:66`, `:103` | aliases that cannot write what fetch reads | CP-U | PUT, POST 0.9 | same |
| `escape.ts:60` | as `:103`, with the headers alias `h` (passed to `console.log`) as the init's `headers` | CP-1 (row FI-13's guard, T111 Revision 1) | dynamic (before: POST 0.9) | POST |
| `escape.ts:72`, `:77`, `:82`, `:86` | URL piece of a local object written, `Object.assign`ed, a module object passed to a writer, aliased and written (T094) | CP-11 | dynamic | `GET /t081-items` 0.9 (Node: `/t081-url/a`) |
| `escape.ts:89` | an object with a method (no evaluated value) | CP-U | dynamic | dynamic |
| `escape.ts:93` | `const n5 = T5.inner; n5.u = ...` (T094) | CP-9 | dynamic | `GET /t081-items` 0.9 (Node: `/t081-url/a`) |
| `escape.ts:95`, `:98`, `:102` | exported only (`export const`, `export {T7}`, imported `LIVE`) | CP-U | `GET /t081-items` 0.9 | same |
| `escape.ts:100`, `:101` | imported `TBL` (name, namespace) that `table.ts` passes to a writer (T094) | CP-11 | dynamic | `GET /t081-items` 0.9 (Node: `/t081-url/a`) |
| `evaluated.ts:6`, `:8`, `:9` | a direct `eval` in the file (T094) | CP-10 | dynamic | POST, GET, POST 0.9 (Node: DELETE for `:6`) |
| `constructed.ts:6`, `:10` | `new Function`, `(0, eval)` in the file (T094) | CP-10 | dynamic | POST 0.9 |
| `sloppy.cjs:6`, `:7`, `:8` | a `with` statement in the file (T094; the oracle runs it as CommonJS) | CP-10 | dynamic | POST 0.9 (Node: DELETE for `:6`, `:7`) |
| `shared.ts:9`, `:10`, `:14` | `escape-importer.ts` passes `PASSED` to a writer, aliases and writes `ALIASED.inner`, passes `shared.VIA_NS` (T094 revision 1) | CP-8 | dynamic | `GET /t081-items` 0.9 (Node: `/t081-url/a`) |
| `shared.ts:12` | the importer passes the object `PLAIN.inner` to `console.log` | CP-8 | dynamic | `GET /t081-items` 0.9 |
| `shared.ts:11`, `:15`, `:17` | the string `PLAIN.u` passed and member-called; an untouched export; the string `PRIM` passed to `console.log` | CP-U | `GET /t081-items` 0.9 | same |
| `shared.ts:13` | an object with a method (no evaluated value) | CP-U | dynamic | dynamic |
| `timers.ts:6`, `timers-unknown.ts:5` | `setTimeout` given a code string, a parameter (T094 revision 1) | CP-10 | dynamic | POST 0.9 |
| `timers-safe.ts:9`, `:13` | timers given an arrow, a function declaration, a const arrow, a Promise executor's `resolve` | CP-U | POST 0.9 | POST 0.9 |
| `timers-written.ts:6` | a written `resolve` given to `setTimeout` | CP-10 | dynamic | POST 0.9 |
| `params.ts:5`, `:14` | a `fetch` of the template `${API_BASE}/files/${path}` (with a query at `:5`) in a function whose callers pass `'search'` and `'user/search'` (`'count'`, `'user/count'`), beside the literal routes `/t121/files/search`, `/t121/files/user/search`, ... and `/t121/files/:id` (T121, the Open WebUI shape) | CP-12 | ambiguous, `parameter_values` | `GET /t121/files/:id` 0.9 (Node: `/t121/files/search`, `/t121/files/user/search`) |
| `params.ts:22` | the same with a caller passing `'abc'`, which the parameter route `/t121/files/:id/meta` takes, and one passing its own parameter | CP-U | `GET /t121/files/:id/meta` 0.9 | same |
| `params.ts:26` | a caller passing `'a/b'`: the request `/t121/files/a/b/meta` matches no route | CP-12 | unmatched, `parameter_values` | `GET /t121/files/:id/meta` 0.9 (Node: `/t121/files/a/b/meta`) |

The gap the oracle reported under T081, `env.ts:5`
(`process.env.API_URL || '/base'` linked `/t081-env` exactly, while with
the variable unset Node sends `/base/t081-env`), is closed by T086
Revision 1: a path fallback is no base, and the oracle now fails on any
such link.

The `ambient.ts` calls (row CP-6) are outside the Node oracle: type
stripping erases ambient declarations, and their values are defined
elsewhere at run time, so Node can only throw a `ReferenceError` there;
there is no reading to compare. Their expectations are the rows above.
