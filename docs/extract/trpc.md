# tRPC procedures and their calls

ADR 0104. Graphvein reads the routers of `@trpc/server` 10 and 11 and the
calls of the tRPC clients and server-side callers. No code of the repository
runs: the reader follows names, imports and types as they are written.

## Model

- One level-4 `rpc_procedure` node per procedure, `contains` from its file.
  Attributes: `framework` and `transport` `trpc`, `procedure_type` (`query`,
  `mutation`, `subscription`), `paths` (every path a root serves it at,
  sorted), `path` (the first of them, or the path where the procedure is
  defined), `status` (`rooted` or `unrooted`), `handler` (the function the
  resolver argument names, or null), `handler_inline` (the resolver is
  written in place), `version_read` (the locked version of `@trpc/server`),
  `scope: test` in test code, and `assumes` with `assumption_texts`.
- One level-4 `rpc_call` node per call, `contains` from the nearest
  declaration around it. Attributes: `framework`, `transport`, `form`
  (`hook`, `utils`, `options`, `vanilla`, `caller`, `queries`), `method`,
  `path` (null when a segment is computed), `procedure_type` (the type the
  method needs), `declared_type` (the procedure's own type, for a
  `type_mismatch`), `status`, `conditional`, `scope: test`, and `assumes`
  with `assumption_texts`.
- Edges: `exposes_procedure` (function to procedure), `calls_procedure`
  (call to procedure) and `calls` (a procedure written in place to the
  functions it calls).

Identities: `rpc_procedure:<file>#<router>.PROCEDURE <path in the router>`
(a procedure declared on its own: `PROCEDURE <name>`) and
`rpc_call:<file>#<owner>.RPC <callee text>`, repeats `@2`.

## Statuses of a call

| status | meaning |
|---|---|
| `linked` | the path names a procedure of the type the method needs |
| `type_mismatch` | the path names a procedure of another type |
| `unmatched` | the router was read and has no procedure with this path |
| `server_unproven` | the part of the router the path leads to was not read |
| `client_unproven` | the router the client is made for was not found |
| `dynamic` | a segment of the path is computed when the code runs |

Only a `linked` call has a `calls_procedure` edge.

## Assumptions

| id | on | says |
|---|---|---|
| `trpc_type_router` | a call of a typed client | the server the client calls serves the router its type names; the address of the client is not followed; the link is inferred with confidence 0.6 |
| `trpc_declaration_output` | a call whose router type comes from a file a build writes | the build writes that file from the source named in the text; the link is inferred with confidence 0.3 |
| `trpc_version` | a procedure | the project uses a prerelease or no manifest states the version, and the router was read by the rules of tRPC 11 |

A link without these assumptions is a fact: a server-side caller, and helpers
made with the router itself, prove the router by value. For a typed client the
compiler accepts a call only when the router has a procedure of that type at
that path, but its type does not prove which server answers. The assumption is
about one router, so its confidence counts routers, not links: it was checked for
15 and held for 13, which gives 0.6 (the lower bound of the 95% Wilson interval). In the
other two cases a test decided what the client reaches: one handed it a different router,
one replaced `fetch`. The modules that build the routers are taken to load, as for routes.

## Claim contract

| id | form | claim | refusal / unknown |
|---|---|---|---|
| TR-K1 | `<t>.router(<record>)` (or a proven alias); a record is an object literal with identifier, string and shorthand keys, a module-level const bound to one that no statement writes and no other call than `<t>.router` receives, or a call of a function whose only return is one, each also under `satisfies` or `as`; a spread of a record adds its entries | a router; each key is read by the rows below, a later key replaces an earlier one | any other spread, a computed or numeric key, a method or an accessor may add or replace keys: only the keys written after the last of them have a path, every other path of the router is `server_unproven` (`trpc_router_unproven`); any other argument: no path of the router is read |
| TR-K2 | a value that is a builder chain from `<t>.procedure` (through aliases, `.use`, `.input`, `.output`, `.meta`, `.concat`, `.unstable_concat`, `.experimental_caller` and TR-K6) ending in `.query(...)`, `.mutation(...)` or `.subscription(...)`, written in place or named (a const, also imported); a builder is also a conditional expression whose two arms are builders of one `<t>`, and an entry of a const object (TR-K1) | an `rpc_procedure` with its type, `contains` from its file; `exposes_procedure` from the function when the resolver argument is the name of a repository function | a builder that is not proven to come from `<t>.procedure`: nothing (`trpc_procedure_unproven`), the path is `server_unproven` |
| TR-K3 | a value that is a record (TR-K1; tRPC 11) | a level of the path: its keys continue it | tRPC 10 throws: no path of the router is read (`trpc_router_unproven`) |
| TR-K4 | a value that is a router (written in place, a const, an import) | the router's procedures below the key; a procedure mounted twice is one node with several `paths` | any other value: the paths at and below the key are `server_unproven` (`trpc_subrouter_unresolved`), never unmatched |
| TR-K5 | `lazy(() => import("<literal>"))`, optionally `.then((m) => m.<name>)` (tRPC 11) | the named export, or the module's only export, as TR-K4 | any other loader, or a module with another number of exports (tRPC throws on the first call); below another router or a merged one, only from `@trpc/server` 11.22 (earlier releases drop it there): `server_unproven`; the router that `lazy` loads keeps its own lazy routers in every release |
| TR-K6 | a call of a repository function that returns one router, record or procedure, or whose every return is a proven builder; a parameter stands for the argument passed to it; the function may be an entry of a const object (TR-K1), as in `procedures.withRole("admin")` | what the function returns; each call of the function gives a router of its own, and a procedure written in it is one node with the paths of all of them; a procedure it returns belongs to the call, whose resolver is the argument that the function passes on as resolver or that its resolver calls by name | several returns of another kind, no return on some path, a generator, recursion, a parameter with a default: not read |
| TR-K7 | `<t>.mergeRouters(a, b, ...)` | a router with the keys of all inputs; the same procedure in two inputs is one entry | an input that is not read as a router, or a repeated key with a value that is not read: no path is read (`trpc_router_unproven`) |
| TR-K8 | the router a client's type names, through `typeof <value>`, type aliases, aliases of aliases, type imports and re-exports, or the router a server-side caller is made from; `ReturnType<typeof <f>>`, also under `Awaited`, names the router that the function `f` returns (TR-K6) | a root: `paths` composed from it, `status` `rooted`; a root another root mounts is not a root of its own, and test code makes no root | a procedure below no root: `status` `unrooted`, `path` where it is defined; a type name that the file also declares inside a function or as a type parameter names no router |
| TR-K9 | `router` passed to a function of `@trpc/server/adapters/*` or `@hono/trpc-server`, also as `trpcOptions.router` beside a plugin, the options also as a module-level const; a router passed to a repository function that hands this parameter to such an adapter | a root, as TR-K8 | - |
| TR-K10 | a call inside a resolver written in place, of a function declared in the file, imported by name or through a namespace import | a `calls` edge from the procedure to the function | a method, a parameter, a reassigned name, a name reached through a build output: nothing; a call inside a nested function with a node of its own is that function's |
| TR-C1 | `createTRPCReact<R>()`, `createTRPCQueryUtils<R>()` (`@trpc/react-query`), `createTRPCNext<R>()`, `createTRPCClient<R>()`, `createTRPCProxyClient<R>()`, `createTRPCContext<R>()`, `createTRPCOptionsProxy<R>()`, `createServerSideHelpers<R>()`, `createHydrationHelpers<R>()` whose `R` names a proven router; also `createTRPCClient({ router: routerType<R>() })`; the function also through a module of the repository with `export * from` its package | a client of the router; assumption `trpc_type_router` | no type argument, or one that names no router of the repository: calls through it have status `client_unproven` |
| TR-C2 | `<client>.<path>.<method>(...)` with an executing method: `query`, `mutate`, `subscribe`; `useQuery`, `useSuspenseQuery`, `usePrefetchQuery`, `useInfiniteQuery`, `useSuspenseInfiniteQuery`, `usePrefetchInfiniteQuery`, `useMutation`, `useSubscription`; utils and helpers `fetch`, `prefetch`, `ensureData`, `fetchInfinite`, `prefetchInfinite`, `queryOptions`, `infiniteQueryOptions`; options `queryOptions`, `infiniteQueryOptions`, `mutationOptions`, `subscriptionOptions` | an `rpc_call`; `calls_procedure` when the path names a procedure of the type the method needs, inferred with confidence 0.6 when the client rests on `trpc_type_router`, else a fact | another type: `type_mismatch`; no procedure in a router that was read: `unmatched`; a part that was not read: `server_unproven`; a computed segment: `dynamic`; a method that only reads or changes the cache (`invalidate`, `setData`, `queryKey`, `pathFilter`, ...), or options of which only `.queryKey` or `.mutationKey` is read: no record |
| TR-C3 | a const bound to a client, a part of its path, `useUtils()` / `useContext()`, `useTRPC()` or `useTRPCClient()`; a name of a const object pattern without a default over one of these; `utils.client`; also exported and imported | the path continues through the name | `let` and `var`, a reassigned name, a parameter without a client type (TR-C8), a rest element, a default: nothing |
| TR-C4 | `createCallerFactory(<router>)(...)`, `<router>.createCaller(...)`, then `<caller>.<path>(...)`; the router also from `const { <router> } = await import("<module>")` | an `rpc_call` of method `caller` and its `calls_procedure`, whatever the type; no assumption | as TR-C2; a caller made for a parameter of a function: nothing |
| TR-C5 | a call through the parameter of the function passed to `<client>.useQueries(...)` or `useSuspenseQueries(...)` | an `rpc_call` of method `useQueries`: the whole path is a query's | - |
| TR-C6 | a last segment `call` or `apply` | the segment before it is the method; for a caller of tRPC 10 the whole path, when it names a procedure | - |
| TR-C7 | the router itself (`router: <router>`), a proven client (`client: <client>`) or a proven caller passed to `createServerSideHelpers`, `createTRPCOptionsProxy`, `createHydrationHelpers` | as TR-C1 without the assumption, or with the passed client's | an options object with a spread: the type argument decides (TR-C1) |
| TR-C8 | a variable or parameter declared `TRPCClient<R>`, `CreateTRPCClient<R>`, `CreateTRPCProxyClient<R>`, `inferRouterProxyClient<R>`, `CreateTRPCReact<R, ...>`, `CreateTRPCNext<R, ...>`, `TRPCOptionsProxy<R>` or `ReturnType<typeof <f>>` with `f` a function of TR-C9 or a client's hook, also `\| null` and `\| undefined` | a client of `R`, as TR-C1 | another type: TR-C3 |
| TR-C9 | a call of a repository function whose only return is a client, or an object literal of which a const object pattern takes one: `const { caller } = await prepare()` | that client; an async function's after `await` | several returns; a spread, a computed key or an accessor after the key, which may replace it; the object kept in a name: nothing |
| TR-C10 | `R` imported from a declaration file that is not in the repository, in the folder a TypeScript configuration of the repository writes declarations to, when exactly one file of its program has the rest of the path | the router the source file's type names, as an inferred link of confidence 0.3 with the assumption `trpc_declaration_output` | no such configuration, or several files: `client_unproven` |
| TR-P1 | a key written twice in one object literal; two procedures with one path; a key of two merged routers with different values | the last value of the literal, as JavaScript keeps it; for the others nothing: tRPC throws when the module loads (`trpc_duplicate_key`) | - |
| TR-P2 | a reserved top-level key: `then`, and in tRPC 11 `call` and `apply` | no path of the router: tRPC throws (`trpc_reserved_key`) | - |
| TR-P3 | a key with the `pathSeparator` that `create({ pathSeparator: "<literal>" })` sets | no path of the router: tRPC throws (`trpc_separator_key`) | a `pathSeparator` that is not a literal: only the addresses change |
| TR-U1 | the HTTP address of an adapter, OpenAPI bridges | none: a procedure has no HTTP path, and the adapter's own route stays as it is | always |
| TR-U2 | `createTRPCUntypedClient`, `client.query("post.byId")`, `fetch("/api/trpc/post.byId")` | none | always |
| TR-D | everything else (tRPC 9 and older, the deprecated exports `router` and `procedure` of tRPC 10, routers built in loops or by `Object.fromEntries`, generic helpers) | nothing | always |

## Checks

`TestTRPCContract` keeps this table, the one in
[claims/trpc.md](../contract/claims/trpc.md) and the code 1:1 and checks that
the fixtures (`testdata/fixtures/trpc`) reach every row. `TestTRPCOracle`
compares them with tRPC itself (`scripts/oracle/trpc`): the procedures the
runtime registers with their types, the paths and types the clients and
callers really send, the errors tRPC throws, and the compiler's verdict on
every hook call.

## Known gaps

- A caller made inside a generic function (`(router) =>
  createCallerFactory(router)(ctx)`) is not read.
- Raw requests to `/api/trpc/...` and OpenAPI bridges are not linked to
  procedures.
- `invalidate` and the other cache methods are not recorded, so a procedure
  that is only invalidated shows no call.
- Methods a resolver calls on an object (`ctx.db.query`) are not followed.
