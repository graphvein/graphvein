# Parameter-write fixture (T082)

Synthetic TypeScript and JavaScript wrappers for the parameter-write claim
contract (docs/extract/clients.md "Parameter-write claim contract"), one
or more per row, and a Tauri app for row PW-C2. Test
`TestParameterWrites` (internal/index) checks that every row is reached,
which wrappers are wrappers and the golden `../parameter-writes.golden.json`
(client_call and ipc_call nodes with their edges). No fixture names need
restoring and there are no live ignore files. The route segment
`/t082-writes` is unique, so the fixture changes no other fixture's
candidates when Graphvein indexes its own repository.

- `backend.ts`: Express `GET` and `POST /t082-writes/item`.
- `wrappers.ts`, `calls.ts`: fetch wrappers. `control` and `reads` (row
  PW-N forms only) are wrappers; `pw1`..`pw7` write `path` (rows PW-1 to
  PW-5, PW-7); `spread` writes its spread options parameter and `method`
  its method parameter in a closure (row PW-C1).
- `sloppy.js`: a script (sloppy mode) with `delete`, `var` and function
  redeclarations, `arguments` (row PW-8; `own` reads only a nested
  function's own `arguments` and is a wrapper), `eval` and `with` (PW-9),
  an escaped identifier (PW-10) and an `undefined` target (PW-U).
- `recovered.ts`: a syntax error (row PW-10, the whole file).
- `app`, `web/ipc.ts`: a proven Tauri app; `call` and `asserted`
  (`invoke(cmd!)`, rejected by the T015c2 lexer) are wrappers, `written`
  is not (row PW-C2).
