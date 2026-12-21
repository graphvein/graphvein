# Destructured options wrapper fixture (T125 DO)

Rows DO-1 to DO-4 and DO-D of `docs/extract/clients.md`, "Destructured
options wrappers (T125 DO)": a fetch wrapper that reads its method from a
destructured options parameter and builds its init object with member
assignments (`api.ts` `fetchData`, the owncast shape). `TestDOContract`
(`internal/index`) checks every client call against its row (method,
status, edge; independent of the golden), the golden, that every row's
branch reports, and the warm replay. `TestDONodeOracle` runs the fixture's
own functions in Node (`scripts/oracle/fetch_init_identifier.mjs`) with a
stub fetch, with the admin variable unset and set, and checks every
claimed method against `new Request(url, init).method`.

| Site | Form | Row | Outcome |
|---|---|---|---|
| `callers.ts:6` | no options: the default | DO-1 | GET 0.9 |
| `callers.ts:7` | POST with a body; computed CSRF header key | DO-4 | POST 0.9 |
| `callers.ts:8` | shorthand data, PUT; the headers object | DO-3 | PUT 0.9 |
| `callers.ts:9` | DELETE, auth false | DO-2 | DELETE 0.9 |
| `callers.ts:10-11` | `delete` (row CP-2), `method: undefined` (the default) | DO-1 | DELETE, GET 0.9 |
| `callers.ts:12-13` | the nested wrapper `getUnauthedData` (a const options object) | - | no node (known gap) |
| `callers.ts:14-15` | `?? {}` without a default: GET, PATCH | DO-1 | GET, PATCH 0.9 |
| `callers.ts:16` | a GET with a body (row FI-5) | DO-2 | dynamic (Node throws) |
| `callers.ts:17` | `method: null` (no default for null) | DO-1 | `null`, unmatched (Node sends `null`) |
| `callers.ts:18-19` | an unknown and a const options argument | DO-1 | dynamic |
| `refused.ts:9-56` | bare source, renamed element, method write, else, loop, escape, closure, write after the fetch | DO-D | no wrapper; the fetch dynamic |
| `refused.ts:66` | a computed key of a module `let` | DO-4 | no wrapper |
| `refused.ts:75`, `:87` | headers stored twice | DO-3 | wrapper; the invocation dynamic (row FI-13) |
