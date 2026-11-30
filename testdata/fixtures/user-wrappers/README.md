# User-declared wrapper fixture (T088)

Synthetic TypeScript for the user-declared wrapper claim contract
(docs/extract/clients.md "User-declared wrapper claim contract", ADR 0097).
Test `TestUserWrappers` (internal/index) checks that every row is reached,
which calls are declared calls and which link, the diagnostics and the
golden `../user-wrappers.golden.json` (client_call nodes with their edges
and the `client_wrapper_*` diagnostics); it then removes `graphvein.yaml`
and checks that no declared call is left (row UD-C1). No fixture names
need restoring and there are no live ignore files. The route segment
`/t088-ud` is unique, so the fixture changes no other fixture's candidates
when Graphvein indexes its own repository (which reads only its root
`graphvein.yaml`, not this one).

- `backend.ts`: Express routes under `/t088-ud`.
- `web/api.ts`: functions the source does not prove wrappers.
  `fetchData` (URL argument 0, options method, default GET), `request`
  (method argument 0), `postForm` (URL property `url`, fixed POST) and
  `listen` (method unknown) are declared and admitted; `retrying` writes
  its URL parameter and `shaped` destructures it (refused, row UD-R2);
  `proven` is a wrapper the source proves (row UD-R3); `notExported` and
  `size` are not found (row UD-R1).
- `web/index.ts`: a re-export of `fetchData` as `apiFetch`.
- `web/calls.ts`: invocations, by name, through the re-export, an import
  alias and a namespace, with literal, template and const URLs, an
  environment base without a slash, spread and missing arguments, and
  method values that normalise (`delete`), are no token (`GET POST`) or
  are not known.
- `web/forward.ts`: a function forwarding to a declared wrapper (row
  UD-L2: no chaining).
- `web/t093.ts`, `web/t093-importer.ts` (T093): declared methods read as
  the fetch method evaluator reads them: an exported config the importer
  writes (`:5`) and an escaping config (`:10`) are unknown, an
  unescaped module const is read (`:7`, PUT), a destructured `m`
  shadows the module's `m` (`:12`, row CP-7), and a URL object the
  importer writes is unknown (`:14`, row CP-8). Before T093 all five
  linked (PUT, `:14` GET).
- `graphvein.yaml`: the declarations, plus invalid entries (an unknown
  key, a quoted index, a forbidden method; row UD-C2), a function
  declared twice (row UD-C3) and a missing module (row UD-R1).
