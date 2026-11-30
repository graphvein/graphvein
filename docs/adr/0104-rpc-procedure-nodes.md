# ADR 0104 - RPC procedure nodes (tRPC first)

**Status:** Proposed
**Date:** 2026-11-29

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
    the key chain inside it. Attributes: `framework`, `transport`,
    `procedure_type`, `paths` (the composed paths from each proven root),
    `status`.
  - `rpc_call`: one per call site. Identity
    `rpc_call:<file>#<owner>.RPC <compact access chain>`, with `@2`, `@3`
    for repeats, as for `ipc_call`. Attributes: `framework`, `transport`,
    `method`, `form`, `path`, `status`, `assumes`.
- Edge kinds: `exposes_procedure` (an emitted resolver function to its
  procedure), `calls_procedure` (call to procedure) and `contains` from the
  file. `calls_procedure` is a fact at confidence 1, and only when every
  part is proven: the router chain to the root, a path made of literal
  keys, and a procedure type that matches the method. A call through a typed
  client lists `trpc_type_router` in `assumes` (the ADR 0097 mechanism).
  The type argument proves which router the client was written against,
  not which server answers it. Server-side callers prove the router by
  value and carry no assumption.
- Unmatched, dynamic, type-mismatch and unproven-router calls are statuses
  on `rpc_call`, not diagnostics (as for Tauri). Provable startup failures
  are diagnostics: `trpc_duplicate_key` and `trpc_reserved_key`
  (warnings), and `trpc_router_unproven`, `trpc_procedure_unproven` and
  `trpc_subrouter_unresolved` (info).
- The rows that produce these records are the tRPC claim contract (draft
  in the internal design record; finalised in Part A as
  `docs/extract/trpc.md`), with a fixture oracle: the runtime router's
  `_def.procedures`, a recording client link, and `tsc` for the hook forms.
- Wiring that names node kinds today gains the new pair in the same change.
  This means the server API `transport` parameter (adds `trpc`), the
  architecture kinds and counts, the impact rules (procedure to calls, and
  resolver to procedure), the change classifier, and the UI words and icons.
  Each is an additive value. Contract v1, the store interface and the schema
  are unchanged; docs/contract/v1.md lists the new kinds next to the server
  action kinds.
- Django URLconf routes need none of this: they are ordinary `route` nodes
  (ADR 0013), and get their own ADR when their claim table is final.

## Consequences

- tRPC procedures and their callers show as their own transport, next to
  HTTP, Tauri IPC and server actions. Change impact follows a procedure
  edit to every call that uses it.
- gRPC and Connect can later reuse the kinds with their own `transport`
  value and claim table. A transport that needs different identity rules
  needs a revision of this ADR.
- The kinds have to be added to every list above. A list that is missed
  shows tRPC nodes as unknown kinds, which is visible in review, not a
  wrong fact.
- Payload: if the TypeScript caches do not keep object-literal keys, member
  chains and resolved type arguments, the widening is one extractors bump
  (Part A decides).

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
  recurses into routers only). Prereleases and an unpinned package are
  read with the pin shown as an assumption.
- Procedures built through generic helpers, loops or computed keys are
  not claimed (the unknown default).
