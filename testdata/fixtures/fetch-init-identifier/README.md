# Fetch init identifier fixture (T085)

Rows FI-1 to FI-19 and FI-D of `docs/extract/clients.md`, "Fetch init
identifier (T085 FI)" (T050 piece U1), "Fetch init members (T096
FIP)" (rows FI-5 to FI-14) and "Fetch init member proofs (T111)" (rows
FI-15 to FI-19). `TestFIContract` (`internal/index`)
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
| `lets.ts:5,9` | a block `let` never written: `JSON.stringify` body, headers object | FI-15 | PUT, POST 0.9 (before T111: dynamic) | same |
| `lets.ts:13,21,26,31` | the `let` written after the call, in a closure, in a nested block, in a hoisted function | FI-15 | dynamic | PUT, throws, throws, throws |
| `lets.ts:36,38` | two declarators; a top-level `let` | FI-15 | dynamic | PUT |
| `lets-eval.ts:5`, `lets-with.js:5` | a direct `eval`, a `with` statement in the block | FI-15 | dynamic | throws; - (a `with` is no module code) |
| `wrapper-members.ts:3-6` | wrapper with `credentials: fetchCredentials()` (an imported helper returning `include` or `undefined`, the langflow shape), invoked directly and through a second wrapper | FI-16 | wrapper POST; POST 0.9 (before T111: dynamic) | POST |
| `wrapper-members.ts:7` | the same member in a direct fetch (control) | FI-8 | POST 0.9 | POST |
| `wrapper-members.ts:8-9` | wrapper with `mode: MODE`, an imported const of two values | FI-16 | wrapper; POST 0.9 (before T111: dynamic) | POST |
| `wrapper-members.ts:10-15` | a helper with an unknown branch, a helper with a bad value, a member reading a parameter | FI-16 | wrapper; dynamic | POST, throws, throws |
| `escapes.ts:5-9` | a block `let` headers or body object with a member write, `Object.assign`, passed to a call, a CR/LF value write, a throwing `toString` (Revision 1, row CP-1's guard) | FI-15 | dynamic (before Revision 1: POST 0.9) | throws |
| `escapes.ts:10-15` | the same with `const` (and a body read through a `const` alias of a written object) | FI-13, FI-11 | dynamic (before Revision 1, and on main before T111: POST 0.9) | throws |
| `escapes.ts:16,17` | an exported headers `const`; `new Headers()` with `headers.append(…)` (a member call) | FI-13 | dynamic (before Revision 1: POST 0.9) | POST |
| `escapes.ts:18-21` | a headers object only member-read, read by two fetches; a `JSON.stringify` `const` and a template `let` passed to a call (primitives) | FI-13, FI-11, FI-15 | POST, POST, PUT, PUT 0.9 | same |
| `escapes.ts:22-24` | a `var`, a `let` without an initializer, a `let` in a `switch` case | FI-15 | dynamic | POST, PUT, PUT |
| `escapes.ts:25` | a `new FormData()` body with `form.append(…)` (a two-argument mutator statement) | FI-17 | POST 0.9 (Revision 1: dynamic; main: POST 0.9) | POST |
| `mutators.ts:6-9` | `new FormData()` with `append`, with `set` and `delete`; `new URLSearchParams()` with all three; a block `let` FormData with `append` (row FI-15) | FI-17 | POST, PUT, PATCH, DELETE 0.9 (Revision 1: dynamic) | same |
| `mutators.ts:10-14` | an `append` after the fetch; an `append` statement in a closure; `new FormData` without parentheses; a module `const` filled at the top level; a shorthand `{ body }` of a `let` with `set` | FI-17 | POST, PUT, POST, POST, POST 0.9 | same |
| `mutators.ts:15` | `new Headers()` with `headers.set(…)` | FI-13 | dynamic | POST |
| `mutators.ts:16` | a three-argument `append` with a string value | FI-11 | dynamic | - (the `append` throws) |
| `mutators.ts:17` | a three-argument `append` with a direct `new Blob(…)` value | FI-17 | POST 0.9 (Revision 2: dynamic) | POST |
| `mutators.ts:18-21` | an alias, the form passed to a call, `Object.setPrototypeOf` with an async iterator, a member write | FI-11 | dynamic | POST, POST, throws, POST |
| `mutators.ts:22-26` | a constructor argument, a two-argument `delete`, an optional call `?.`, an arrow expression body, a spread argument | FI-11 | dynamic | POST |
| `mutators.ts:27` | a filled FormData with `method: 'GET'` | FI-5 | dynamic | throws |
| `mutators.ts:28` | an exported FormData | FI-11 | dynamic | POST |
| `mutators.ts:29` | a filled FormData stored in a `const` init object read only by the fetch | FI-18 | POST 0.9 (Revision 2: dynamic) | POST |
| `mutators-shadow.ts:3` | `FormData` bound in the file (a local class with an async iterator) | FI-11 | dynamic | throws |
| `init-bodies.ts:8-10` | a FormData with a three-argument `append` of `new Blob([…])`, `set` of `new File([…], name, {type})` with a number name, `append` of `new Blob([…], {type})` with an `undefined` name between other mutators (Revision 3) | FI-17 | POST, PUT, PATCH 0.9 | same |
| `init-bodies.ts:11-16` | a FormData or URLSearchParams body read through a `const` init object: `body: form`, shorthand `{ body }`, the documentation-example shape with headers and a Blob upload, an unfilled FormData, a FI-15 `let` FormData with `as RequestInit`, a module init object of a module FormData (Revision 3) | FI-18 | POST, PUT, POST, DELETE, PATCH, POST 0.9 | same |
| `init-bodies.ts:17-20` | a Blob in a variable, `new Blob(...parts)`, a URLSearchParams with a three-argument `append`, a three-argument `set` with a string | FI-11 | dynamic | POST, POST, POST, - (the `set` throws) |
| `init-bodies.ts:21-23` | an exported init object, an init object member-written (`method = 'GET'`), passed to a call | FI-3 | dynamic | POST, throws, POST |
| `init-bodies.ts:24,25` | the init object's `body` read into a variable given an async iterator prototype; a spread of the init object | FI-11 | dynamic | throws, POST |
| `init-bodies.ts:26-30` | a `let` init object (FI-2), the FormData passed to a call (FI-11), an init object nested in another object (FI-D), the FormData under `headers` (FI-13), `method: 'GET'` with the body (FI-1) | FI-2, FI-11, FI-D, FI-13, FI-1 | dynamic | POST, POST, POST, POST, throws |
| `blob-shadow.ts:3` | `Blob` bound in the file (a local class) in a three-argument `append` | FI-11 | dynamic | - (the `append` throws) |
| `shadow-expr.ts:6,11,15,19,24,29` | a named function expression `FormData` (row FI-17 body), `URLSearchParams` (row FI-18 init object), a class expression `FormData`, function expressions `JSON` (`JSON.stringify` body), `Headers` (`new Headers()`) and `Blob` (three-argument `append`), each using its own name inside itself (Revision 4, V-1) | FI-11, FI-13 | dynamic (before Revision 4, and on main for `:15`, `:19`, `:24`: POST, PATCH, POST, PUT, POST, PUT 0.9) | throws, throws, throws, throws, throws, PUT |
| `shadow-global.ts:7-10` | `globalThis.FormData` assigned, `window['URLSearchParams']` assigned, `Object.assign(globalThis, {Headers})`, a top-level `var String` (Revision 4, V-4) | FI-11, FI-13 | dynamic (before: POST, PUT, PATCH 0.9; `:10` dynamic already) | throws |
| `object-bodies.ts:5-7` | plain object literal bodies (inline, a module const) and an array of primitives, a plain object and a nested array (Revision 4, V-2) | FI-11 | PUT, POST, PATCH 0.9 | same |
| `object-bodies.ts:8-18` | an object body with a throwing `toString` method, an async iterator (inline and a const), a `__proto__` entry, a `toString` data key (an arrow, a number), a spread of an object with a `toString` method, a getter; an array holding a throwing object (direct and nested) or a symbol (Revision 4, V-2) | FI-11 | dynamic (before: POST or PUT 0.9 each) | throws (`:15` POST) |
| `request-input.ts:4-8` | `fetch(new Request(u, {method}))`, a Request built with an init object, a Request in a variable, a Request with an init without `method` or with `method: undefined` (Revision 4, V-3) | FI-19 | dynamic (before: GET) | DELETE, POST, PUT, PATCH, DELETE |
| `request-input.ts:9` | a wrapper whose input is its parameter | FI-19 | wrapper, no method (before: wrapper GET) | - |
| `request-input.ts:10` | a Request input with an init `method: 'PUT'` | FI-D | method PUT, dynamic | PUT |
| `request-input.ts:11-13` | a string literal, a const and a template input without a method | FI-19 | GET 0.9 | GET |
| `request-input.ts:14,15` | the wrapper of `:9` invoked with a string and with a `new Request(u, {method: 'PUT'})` | FI-19 | GET 0.9; dynamic (before: GET) | GET, PUT |
