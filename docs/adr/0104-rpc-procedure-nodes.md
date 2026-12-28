# ADR 0104 - RPC procedure nodes (tRPC first)

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-11-29, revised 2026-12-27

## Context

tRPC (`@trpc/server`) is the API layer of the create-t3-app template and of
the dokploy corpus (about 650 procedures, about 1,300 hook call chains at
its pin). Graphvein shows none of it: `@trpc/server` is only the
"framework found, not read" row FN-F7 (ADR 0095). A tRPC procedure is not
an HTTP route in any useful sense. Its identity is a dotted path of object
keys (`post.byId`), built by nesting routers; a client reaches it through a
typed proxy (`trpc.post.byId.useQuery(...)`), where the last property is the
method and the rest is the path (`@trpc/client` 11.32.2
`createTRPCClient.ts:154-191`, `@trpc/react-query`
`shared/proxy/decorationProxy.ts:9-35`). The same procedure can travel over
HTTP batches, WebSockets or an in-process caller. The server dispatches by
exact path and checks the procedure type (`query` / `mutation` /
`subscription`; `@trpc/server` `router.ts:476-505`).

The question raised when this was ranked: should procedure-style transports
(tRPC now, gRPC and Connect later, FN-F35) get one new node kind and a
`contract_version` bump, or reuse the Tauri `ipc_command` shape of ADR 0038?

Two facts settle part of it:

- Contract v1 allows new node and edge kinds without a version change
  (docs/contract/v1.md: "Kind vocabulary is extensible"). Server actions
  (ADR 0077) added `server_action` / `action_call` that way. So the choice
  does not need a `contract_version` bump either way.
- `ipc_command` already has meanings bound to Tauri. Its identity is
  `COMMAND <segment>` of a `generate_handler!` entry
  ([identities](../lang/identity.md)), and its attributes `cfg_gated`,
  `test_only` and `conditional` describe Rust build configuration. The
  architecture view counts the kind as "IPC commands", and impact rules I4
  and I5 follow `exposes_command` / `invokes_command`.

## Options considered

- **Reuse `ipc_command` / `ipc_call` with `transport: trpc`.** The
  architecture counts, impact rules, API listing and UI words would pick
  tRPC up with no wiring. But the identity grammar, the Tauri attributes and
  the "one command per handler entry" meaning would all need a second
  reading per transport. A consumer that counts `ipc_command` as desktop
  commands would be wrong without any version change. tRPC also has things
  Tauri lacks: a procedure type, a hierarchical path, and several composed
  paths for one node (a router mounted twice). Rejected.
- **Model procedures as `route` nodes** (`GET /api/trpc/post.byId`). This
  holds only for the HTTP adapters, needs the adapter's endpoint to be
  proven, and misstates WebSocket, batch and in-process calls. Typed
  clients never write the URL, so `calls_route` matching would find
  nothing. Rejected for v1; an `http_paths` attribute stays possible
  (Known gaps).
- **One new kind pair for procedure transports, `rpc_procedure` /
  `rpc_call`, with a `transport` attribute** (`trpc` now; `grpc` and
  `connect` later, each under its own claim table). Selected.

## Decision

- Node kinds, both level 4 and both additive within contract v1:
  - `rpc_procedure`: one per procedure definition. Identity
    `rpc_procedure:<file>#<owner>.PROCEDURE <relative path>`, where the
    owner is the binding of the router literal and the relative path is
    the key chain inside it (`PROCEDURE <name>` for a procedure declared on
    its own). Attributes: `framework`, `transport`, `procedure_type`, `path`,
    `paths` (the composed paths from each proven root), `status`, `handler`,
    `handler_inline`, `version_read`, `assumes`, `assumption_texts`.
  - `rpc_call`: one per call site. Identity
    `rpc_call:<file>#<owner>.RPC <compact access chain>`, with `@2`, `@3`
    for repeats, as for `ipc_call`. Attributes: `framework`, `transport`,
    `method`, `form`, `path`, `procedure_type`, `declared_type`, `status`,
    `assumes`, `assumption_texts`.
- Edge kinds: `exposes_procedure` (an emitted resolver function to its
  procedure), `calls_procedure` (call to procedure) and `contains` (file
  to procedure, enclosing declaration to call). `calls_procedure` needs every
  part proven: the router chain to the root, a path made of literal
  keys, and a procedure type that matches the method. A link that proves the
  router by value (a server-side caller, helpers made with the router) is a
  fact at confidence 1. A call through a typed client is inferred: its type
  argument proves which router the client was written against, not which
  server answers it, so the link lists `trpc_type_router` in `assumes` (the
  ADR 0097 mechanism) and holds only under it. Its confidence is 0.6:
  it was checked for 15 routers and held for 13, and the confidence counts
  the different routers, not the links (row EF-17 of `docs/contract/claims/entry-points.md`). A list of calls states a shared
  assumption once, above the list, with the number of calls it covers.
- The statuses of an `rpc_call` say why a call has no procedure and hold for
  every framework: `linked`, `type_mismatch`, `unmatched`, `server_unproven`
  (the part of the server's definition the path leads to was not read),
  `client_unproven` (the definition the client is made for was not found)
  and `dynamic`. They are not diagnostics (as for Tauri). A framework's
  provable startup failures and unread forms are its own diagnostics, for
  tRPC `trpc_duplicate_key`, `trpc_reserved_key` and `trpc_separator_key`
  (warnings), `trpc_router_unproven`, `trpc_procedure_unproven` and
  `trpc_subrouter_unresolved` (info).
- A procedure whose function is written in place has no function node, so
  `calls` edges start at the procedure itself: the call chain, the flow and
  change impact pass through it. A procedure that names a repository
  function has `exposes_procedure` instead.
- The rows that produce these records are the tRPC claim contract
  (`docs/extract/trpc.md`), with a fixture oracle: the runtime router's
  `_def.procedures`, a recording client link, and `tsc` for the hook forms.
- Wiring that names node kinds today gains the new pair in the same change.
  This means the server API `transport` parameter (adds `rpc`, one value for
  every framework: the nodes' `framework` and `transport` attributes say
  which it is, and the views name the framework from them), the
  architecture kinds and counts, the impact rules (procedure to calls, and
  resolver to procedure), the change classifier, and the UI words and icons.
  Each is an additive value. Contract v1, the store interface and the schema
  are unchanged; docs/contract/v1.md lists the new kinds next to the server
  action kinds.
- Django URLconf routes need none of this: they are ordinary `route` nodes
  (ADR 0013), and get their own ADR when their claim table is final.

### More ways to build and to name a router

A count over 17 popular projects that use or used tRPC (2026-12-28) found four
reasons why calls stayed open. Each has its place in an existing row, because the
claim is the same:

- **Builders (TR-K2, TR-K6).** `demo ? a.use(m) : a`, a builder or a function
  that makes one kept in a const object, and a lazy router inside a router that
  `lazy` loads (TR-K5), which every release of tRPC 11 keeps. Which arm of a
  condition runs is not known, so the login check reads the builder's middleware
  as not certain. The version is read from a `bun.lock` too. homarr: 1,100 of
  1,110 calls, none before.
- **A router named by a return type (TR-K8).** `type AppRouter =
  ReturnType<typeof createAppRouter>`, the usual form in Electron
  applications. superset: 361 calls that had no router.
- **The package behind a module of the repository (TR-C1).** `export * from
  "@trpc/next"`. Only the functions the rows read by name are taken from such a
  star, and only when no other star gives the name. quenti: 193 calls.
- **`routerType<AppRouter>()` (TR-C1),** the form that tRPC 11.36 recommends in
  place of the type argument.

The largest reason was not in the calls: a `tsconfig.json` that extends a
published configuration left every import of the project unread. ADR 0070,
Revision 3 has the rule. karakeep: 853 calls and 152 procedures, none before.

The links rest on the assumption `trpc_type_router` as before: the way a router
is built or named says nothing about which server answers.

## Consequences

- tRPC procedures and their callers show as their own transport, next to
  HTTP, Tauri IPC and server actions. Change impact follows a procedure
  edit to every call that uses it.
- Another framework (Effect RPC, gRPC, Connect) reuses the kinds, the
  statuses and the views with its own `framework` and `transport` values, its
  name in `internal/extract/rpc` and its own claim
  table. A transport that needs different identity rules needs a revision of
  this ADR.
- The kinds have to be added to every list above. A list that is missed
  shows tRPC nodes as unknown kinds, which is visible in review, not a
  wrong fact.
- Payload: the TypeScript caches kept calls, bindings and object keys
  already. `facts.TRPCSyntax` adds the aliases of a value's type, the type
  arguments of calls into tRPC packages, declared client types, object
  patterns over a member chain and the consts that hold a procedure. The
  linker reads nothing else, so an unchanged re-index parses no file again.

## Known gaps

- Procedures carry no HTTP path. Raw `fetch("/api/trpc/x")` calls and
  OpenAPI bridges (`trpc-openapi` and forks) do not link to procedures, and
  the adapter's own Next.js route node stays as it is.
- The served router is assumed from the client's type argument. A client
  whose link URL points at a server that serves a different router still
  links to the router its type names. Every such edge says so in
  `assumes`.
- Cache-only utils (`invalidate`, `setData`, `queryKey` and the like) give
  no call: they do not run the procedure, and `invalidate` can name a router
  prefix.
- tRPC 10.x is read without nested plain records and `lazy` (10.45.4
  recurses into routers only). Releases before 11.22 drop a lazy router
  below another router, so its paths are not claimed there. Prereleases and
  an unpinned package are read with the version shown as an assumption.
- A router type imported from a declaration file that only a build writes is
  followed to its source with an assumption of its own, as an inferred link
  of confidence 0.3 until links of this form were compared with the source.
- Procedures built through generic helpers, loops or computed keys are
  not claimed (the unknown default).
