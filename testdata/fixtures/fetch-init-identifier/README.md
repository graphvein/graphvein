# Fetch init identifier fixture (T085)

Rows FI-1 to FI-14 and FI-D of `docs/extract/clients.md`, "Fetch init
identifier (T085 FI)" (T050 piece U1) and "Fetch init members (T096
FIP)" (rows FI-5 to FI-14). `TestFIContract` (`internal/index`)
checks every client call against its row (method, status, edge;
independent of the golden), the golden, that every row's branch reports,
and the warm replay. `TestFINodeOracle` runs the fixture's own functions in
Node (`scripts/oracle/fetch_init_identifier.mjs`) with a stub fetch and
checks every claimed method against `new Request(url, init).method`.
On extractors-64 and on main before T085 every identifier init below is
`dynamic`.

| Site | Form | Row | Outcome | Node |
|---|---|---|---|---|
| `module.ts:12-14` | module consts with POST, PATCH, `delete` (`window.fetch`) | FI-1 | POST, PATCH, DELETE 0.9 | same |
| `module.ts:15-16` | no method, `method: undefined` | FI-1 | GET 0.9 | GET |
| `module.ts:17-18` | spread then own `method: VERB`; spread only (`self.fetch`) | FI-1 | PUT, DELETE 0.9 | same |
| `module.ts:19` | `method: 'GET', body: null` | FI-1 | GET 0.9 | GET |
| `module.ts:20` | also member-read and spread | FI-1 | POST 0.9 | POST |
| `module.ts:21` | call in a function, const declared after it | FI-1 | PUT 0.9 | PUT |
| `module.ts:24-27` | inline spread, inline object, no init, a call | FI-D | PATCH, POST, GET 0.9, dynamic | - |
| `refused.ts:26-29` | imported, `let`, two declarators | FI-1 | dynamic | POST, POST, POST, PUT |
| `refused.ts:30-36` | exported (two forms), written, `Object.assign`, passed, aliased, closure write | FI-3 | dynamic | POST, POST, PUT, DELETE, POST, DELETE, POST |
| `refused.ts:37-41` | conditional, `__proto__`, method, arrow, getter | FI-1 | dynamic | PUT, PUT, POST, POST, PUT |
| `refused.ts:42-44` | body with GET (own, spread) or HEAD | FI-1 | dynamic | throws |
| `tdz.ts:2` | top-level call before the declaration | FI-1 | dynamic | throws (ReferenceError) |
| `local.ts:4,10,16,19` | async local (owncast shape), block, enclosing arrow, shadowing const | FI-2 | POST, DELETE, PATCH, PUT 0.9 | same |
| `local.ts:20-23` | shadowing parameter, shadowing `let`, declared after the call, sibling scope | FI-2 | dynamic | -, PUT, throws, throws |
| `local.ts:25-31` | a pattern name shadowing the module's `TOP` (destructured, arrow, renamed, rest, array, for-of head, catch; row CP-7, T093) | FI-2 | dynamic (before T093: POST 0.9, the outer `TOP`; `:28` was already dynamic) | GET: the oracle passes no init object |
| `wrappers.ts:2,4,5` | wrapper; const identifier argument; literal argument | FI-4 | wrapper, dynamic, DELETE 0.9 | -, PUT, DELETE |
| `wrappers.ts:6` | a function's own fetch with a local init (no wrapper: URL is a parameter) | FI-2 | method DELETE, dynamic | DELETE |
| `inline.ts:4-7` | inline init with GET or HEAD and a body (own, a parameter, `head` with `''`, a spread) | FI-5 | dynamic (before T096: GET, GET, HEAD, GET 0.9) | throws |
| `inline.ts:8-10` | `body: null`, `body: undefined`, POST with a body | FI-5 | GET, GET, POST 0.9 | same |
| `inline.ts:3,11,12` | wrapper `{method: 'GET', ...o}`; called with `{body: 'x'}`, with `{cache: 'no-store'}` | FI-5 | wrapper, dynamic (before T096: GET 0.9), GET 0.9 | -, throws, GET |
| `members.ts:6-9` | `window`: `null`, `undefined`; `{}`, the global | FI-6 | POST 0.9; dynamic | POST; throws |
| `members.ts:10-16` | `mode`: `cors`, `no-cors` with POST; `no-cors` with PUT, `navigate`, `bogus`, a parameter, an init identifier with `navigate` | FI-7 | POST 0.9; dynamic | POST; throws |
| `members.ts:17-24` | `credentials`, `redirect`, `referrerPolicy`, `priority`: valid, invalid | FI-8 | POST 0.9, dynamic | POST, throws (`priority`: Node 22 POST) |
| `members.ts:25-28` | `cache`: `no-store`; `only-if-cached`, with `same-origin`, `bogus` | FI-9 | POST 0.9; dynamic | POST; throws, POST, throws |
| `members.ts:29-32` | `referrer`: `''`, `about:client`; relative, absolute | FI-10 | POST 0.9; dynamic | POST; throws, POST |
| `members.ts:33-38,41` | `body`: a string, `JSON.stringify`, `FormData`, `URLSearchParams`, a template, a const; a stream with `duplex: 'half'` | FI-11 | POST 0.9 | POST |
| `members.ts:39,40,42-44` | `body`: a parameter, a stream without `duplex`, with `keepalive`, a symbol, a local `class Blob` | FI-11 | dynamic | POST, throws, throws, throws, POST |
| `members.ts:45-46` | `duplex`: `half`, `full` | FI-12 | POST 0.9, dynamic | POST, throws |
| `members.ts:47,48,53,54` | `headers`: a literal, a template value, `new Headers`, a const object | FI-13 | POST 0.9 | POST |
| `members.ts:49-52,55` | `headers`: a bad name, a value with LF, `null`, a call, an array | FI-13 | dynamic | throws, throws, throws, POST, POST |
| `members.ts:56-59` | `signal`: `null`, `AbortSignal.timeout`, a parameter (second argument), `controller.signal` | FI-14 | POST 0.9 (Revision 2; before, `:58` and `:59` dynamic) | POST |
| `members.ts:60` | an unknown spread before the method | FI-6 | dynamic | POST |
| `members.ts:61` | `integrity` with `no-cors`, `keepalive` with a string body, `dispatcher` | FI-D | POST 0.9 | POST |
| `members.ts:64-66` | two wrappers, the inner one's `JSON.stringify(params)` body (umami's `src/lib/fetch.ts` shape) | FI-11 | wrapper, wrapper POST, POST 0.9 | POST |
| `members.ts:67-70` | `signal`: `'x'`, `{}`, `1`, an arrow (proven no AbortSignal) | FI-14 | dynamic | throws |
