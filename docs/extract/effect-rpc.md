# Effect RPC procedures and calls

[Effect RPC](https://effect.website) is the remote procedure library of
Effect: `@effect/rpc` for Effect 3, and the module `effect/rpc`
(`effect/unstable/rpc` in the prereleases) of Effect 4. A server and its
clients share a group of procedures. Graphvein lists every procedure, the code
that handles it and the calls that run it. The records are the remote
procedures of ADR 0104; the rules are ADR 0137's.

## Records

| record | one per |
|---|---|
| `rpc_procedure` | `Rpc.make(...)` call |
| `rpc_call` | call of a client, or of a function that calls a client with the procedure it is given |
| `calls_procedure` edge | call whose procedure was found |
| `exposes_procedure` edge | function or constant that handles a procedure |

`framework` and `transport` are `effect-rpc`. `path` is the name a client uses,
the tag of the procedure; `paths` lists every one when groups give it several.
`procedure_type` is `request` for one result, `stream` for a stream of them,
and null when the options were not read.

A procedure has `status` `rooted` when a server or a client of a group with it
was found, and `unrooted` when none was. `server_paths` are the HTTP paths a
server states as text. `handler` is the function or constant that handles it,
`handler_inline` says that the function is written in place, `handler_file` and
`handler_line` say where, and `handler_count` how many handlers there are when
there are several.

A call has the `form` `client` (`client.Save(...)`), `flat`
(`client("Save", ...)`) or `helper` (`request(TAGS.save, ...)`, with the name
of the function in `method`), and the `status` `linked`, `unmatched`,
`server_unproven` or `dynamic`.

## Links and assumptions

A link is a fact when the client was read back to `RpcClient.make(group)` and
the procedure's place in the group is certain. These cases are inferred, with
an assumption on the call or the procedure:

- `effect_rpc_tag`, for a group that is built when the code runs: "The group
  Jobs in src/jobs.ts is built when the code runs. The link assumes that it
  contains jobs.run, the only procedure with this name in the repository."
  The text names the constant or class that holds the group, also when a
  function builds it, or else the line where it is built.
- `effect_rpc_tag`, for one handler that is registered through several such
  groups: "The groups Early and Late in src/open.ts are built when the code
  runs. The link assumes that one of them contains notes.list, the only
  procedure with this name in the repository."
- `effect_rpc_tag`, for a function whose client was not found: "Graphvein did
  not find the client that watch calls. The link assumes that it calls
  users.watch, the only procedure with this name in the repository."
- `effect_rpc_type_group`, for a client that only its declared type names: "The
  client is typed with the group All from src/rpcs.ts. The link assumes that the
  server it calls serves this group."
- `effect_rpc_group_part`: "A part of the group Jobs in src/jobs.ts is built when
  the code runs. The link assumes that this part leaves jobs.run as it is
  written."
- `effect_rpc_service`: "The service Api is provided at src/api.ts:12 and at
  src/memory.ts:4. Graphvein did not read the second one. The link assumes that
  the program uses the first."
- `effect_rpc_condition`: "whenReady calls the procedure it is given only under
  a condition. The link assumes that it calls Ping here."

## Confidence

The confidence of an inferred link follows from the different things (a procedure
of a group, a group) for which its assumption was checked against real code, by the rule of the CLI and tool entry points
([ADR 0103](../adr/0103-cli-and-tool-table-entry-points.md)): 30 or more
give the lower bound of the 95% Wilson interval, at most 0.9; 5
to 29 the bound, at most 0.6; fewer give 0.3. An assumption stays at 0.3 after a
wrong link until its rule is corrected and checked again.

| assumption | links checked | held | different things | confidence |
|---|---|---|---|---|
| `effect_rpc_tag`, one group built when the code runs | 16 | 14 | 15 | 0.6 |
| `effect_rpc_tag`, a client that was not found | 11 | 11 | 11 | 0.6 |
| `effect_rpc_tag`, one of several groups | 0 | - | 0 | 0.3 |
| `effect_rpc_type_group` | 12 | 12 | 2 | 0.3 |
| `effect_rpc_condition` | 12 | 11 | 12 | 0.3 |
| `effect_rpc_group_part` | 1 | 1 | 1 | 0.3 |
| `effect_rpc_service` | 0 | - | 0 | 0.3 |

A link that rests on several assumptions has confidence 0.3. The links come from
three public repositories: T3 Code, magnitude and supabase/cli. In the two cases of the first
row that did not hold, the link was right and the text named another group; the
text now names the right one. The wrong link of `effect_rpc_condition` stood
where the caller replaces the request, a form that no longer gives a link.

## Diagnostics

| code | meaning |
|---|---|
| `effect_rpc_tag_unread` | the name of a procedure is computed when the code runs; the procedure is not listed |
| `effect_rpc_group_unread` | a part of a group is not read; the group may have procedures that are not listed |

## Claim contract

The rules follow `@effect/rpc` 0.75.1 and 0.76.2 and `effect` 4.0.0-beta.38,
4.0.0, 4.0.1 and 4.2.1. `scripts/oracle/effect-rpc` runs the fixtures of
`testdata/fixtures/effect-rpc` with these releases; `TestOracle` compares the
groups, the handlers and what every function sends with the records.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ER-P1 | `Rpc.make("<tag>", options)`: in a group, as a constant, or as `class X extends Rpc.make(...) {}` | an `rpc_procedure` at the call, `path` the tag, `contains` from its file | - |
| ER-P2 | a tag that is a constant or a member of a constant object, also imported | as ER-P1 with the constant's text | a tag computed when the code runs, such as a text put together from others: no procedure (`effect_rpc_tag_unread`) |
| ER-P3 | the options: `stream: true` or a success of `RpcSchema.Stream(...)`; an options object with neither, or none | `procedure_type` `stream`; `request` | a success that is not read, a spread, a computed `stream`: `procedure_type` is null |
| ER-P4 | `setSuccess`, `setError`, `setPayload`, `middleware`, `annotate`, `annotateMerge`, `annotateContext` of a procedure; `prefix("<text>")` | the same procedure; with `prefix` its path starts with the text | `pipe(...)` and any other step: the element of the group is not read (ER-G4) |
| ER-P5 | `Rpc.fromTaggedRequest(R)` of `@effect/rpc`, with `class R extends Schema.TaggedRequest<R>()("<tag>", options)` in the repository | an `rpc_procedure` at the call, as ER-P1 to ER-P3 with the class's tag and options | another class: the element of the group is not read (ER-G4) |
| ER-P6 | a call of a repository function whose only return is `Rpc.make(<parameter>, ...)`, also with the steps of ER-P4 but `prefix`, or a call of such a function (up to four) | an `rpc_procedure` at the call, `path` the text the call gives that parameter; a success schema that is a parameter is read from the call | several returns, a parameter with a default, a tag made from the parameter: the element of the group is not read (ER-G4) |
| ER-G1 | `RpcGroup.make(a, b, ...)` as a constant or as `class X extends RpcGroup.make(...) {}` | a group of the procedures by tag; of two with one tag the last one counts, as in the library | an element that is not read opens the group (ER-G4) |
| ER-G2 | `<group>.add(...)`, `.merge(...)`, `.omit("<tag>", ...)`, `.middleware(...)`, `.annotate...(...)` | the group the library returns; `add` and `merge` replace a procedure of the same tag | a group or tag that is not read opens the group (ER-G4) |
| ER-G3 | `<group>.prefix("<text>")` | every path starts with the text; a definition that groups hold under several paths is one `rpc_procedure` for each path, with its own handler and calls | a computed text: ER-D |
| ER-G4 | a group with an element, a merged group or a tag that is not read: a spread, a list built when the code runs, a helper | an open group: a procedure written after the last unread part is certain, one before it rests on ER-A2, any other tag on ER-A1 | `effect_rpc_group_unread` |
| ER-G5 | a group whose every unread part is a list filtered by conditions on the tag: `RpcGroup.make(...list.filter(f))`, also one filtered list from another; read are `startsWith`, `endsWith`, `===`, `!==`, `<list>.includes(tag)`, `<set>.has(tag)`, `<list>.some(...)`, `!`, `&&`, `\|\|` and a call of another such function, with constant texts | the group does not hold a procedure whose tag a condition refuses: no link and no handler through it | any other condition, a list that its file changes: ER-A1 |
| ER-G6 | `...LIST` in the arguments of `RpcGroup.make`, `add` and `merge`, LIST a module constant that holds an array literal, also imported, under `as const` or with such spreads in it | the elements in their order, each read as an argument of its own | a list that its file changes, a list built when the code runs: ER-G4 |
| ER-L1 | a module of the library that a module of the repository exports again: `export { Rpc } from "effect/rpc"`, `export * as RpcClient from "./RpcClient"` with one `export * from "effect/rpc/RpcClient"` in that file | the library's module, in every row | a second `export *` of a package in that file: the name may come from either, so nothing |
| ER-S1 | `RpcServer.make`, `layer`, `toWebHandler`, `toHttpApp`, `toHttpAppWebsocket`, `toHttpEffect`, `toHttpEffectWebsocket` with a group, `layerHttp({ group })`, `layerHttpRouter({ group })`, outside tests; a client of the group (ER-C1), or a certain call | its procedures are `rooted` and `paths` lists their tags there | a procedure of no such group: `unrooted` |
| ER-S2 | a literal `path` of `layerHttp` and `layerHttpRouter` | `server_paths` of the procedures | a protocol made elsewhere: no address |
| ER-H1 | `<group>.toLayer(H)`, `.toHandlers(H)`, `.toHandlersContext(H)`: H an object with literal keys, or keys that are constants | each key's value handles the procedure of that tag: `handler` and `exposes_procedure` from a named function or a constant that holds `Effect.fn(...)`; a function written in place gives `handler_inline` and its place (`handler_file`, `handler_line`) | a key outside the group: nothing; a constant object that a statement changes: not read |
| ER-H2 | H through `Effect.gen(function* () { ... return H })`, `Effect.succeed(H)`, `Effect.sync(() => H)`, `<group>.of(H)`, a constant, and a spread of one of these | as ER-H1 | another expression: the group's handlers are not read, and count as handlers in ER-H4; an entry before a spread or a computed key that is not read is not read either |
| ER-H3 | `<group>.toLayerHandler("<tag>", f)` | as ER-H1 for one procedure | - |
| ER-H4 | several handlers of one procedure outside tests | one `exposes_procedure` each; `handler` only when one is left after the layers that no other code can name (their file is neither imported as a whole nor exported again); `handler_count` counts those not read, too | - |
| ER-H5 | a call inside a handler written in place or in a constant that holds `Effect.fn(...)`, of a function declared in the file, imported by name or through a namespace import | a `calls` edge from the procedure to the function; for a handler that a function of the repository makes, the calls of the function it returns | a method of a service, a parameter, a reassigned name: nothing |
| ER-C1 | `RpcClient.make(<group>)`, `RpcTest.makeClient(<group>)` after `yield*`, or kept as the effect that gives it, also through `.pipe(...)` with steps that keep the value (`Effect.provide`, `Effect.scoped` and the like) or keep it for later (`Effect.cached`) | a client of the group | another step: nothing |
| ER-C2 | `<client>.<Tag>(...)`, `<client>["<tag>"](...)`, `<client>[CONSTANT](...)`, also through a constant or an object entry that holds the method; with `@effect/rpc` a tag `a.b` is `<client>.a.b(...)` | an `rpc_call` of form `client` and its `calls_procedure` | a tag the group does not have: `unmatched`; an open group: ER-A1 |
| ER-C3 | `RpcClient.make(<group>, { flatten: true })`, then `<client>("<tag>", payload)` | as ER-C2, form `flat` | a computed tag: `dynamic` |
| ER-C4 | a service (`Effect.Service`, `Context.Tag`, `Context.GenericTag`, `Context.Service`, `ServiceMap.Service`) whose implementation is a client: its own `scoped`, `effect` or `make` option, or `Layer.effect(S, E)`, `Layer.scoped(S, E)`; an object with a client or with functions that call one, where there is one implementation; then `yield* S`, `<runtime>.runSync(S)`, `await <runtime>.runPromise(S)`; with `accessors: true` in the options of `Effect.Service` also `yield* S.<entry>` for an entry that is a client | a client of the group | implementations that give clients of different groups: nothing |
| ER-C5 | the parameter of a function given to `S.use(...)`, to `Effect.flatMap`, `Effect.andThen`, `Effect.map`, `Effect.tap` after a client, or to a repository function that calls it with a client | a client of the group | calls with different clients: nothing |
| ER-C6 | a name, parameter or property with a declared type: `RpcClient.RpcClient<RpcGroup.Rpcs<typeof G>, E>`, `RpcClient.RpcClient.Flat<RpcGroup.Rpcs<typeof G>, E>`, `RpcClient.FromGroup<typeof G, E>`, `Effect.Success<ReturnType<typeof f>>`, `Effect.Success<typeof x>`, a conditional type that takes the success of an effect, aliases and interfaces of these, also an alias of `RpcGroup.Rpcs<typeof G>` | a client of the group, resting on ER-A4 when only the type names it | a union, another type: nothing |
| ER-C7 | a repository function whose only return is a client or an effect that gives one; `Effect.fn(...)(function* ...)` and `Effect.fnUntraced(function* ...)` | what the function returns | several returns: nothing |
| ER-F1 | `f(TAG, ...)` and `f({ tag: TAG })` where f, or up to four functions it hands the value to, runs `<client>[<that value>](...)` without a condition | an `rpc_call` of form `helper` at the call of f, `method` the name of f, and its `calls_procedure`. `tag` counts beside a spread of an object literal, also behind a condition (`...(x === undefined ? {} : { x })`): it adds only the keys written in it | a parameter the function writes, `tag` before another spread: nothing |
| ER-F2 | as ER-F1 under a condition; `options.x?.() ?? f(options.tag)` is none when the caller gives no `x`, and stays one when a spread of the caller may hold it | an inferred link of confidence 0.3 with the assumption `effect_rpc_condition` | a caller that gives `x`, as an entry or a method, also beside a spread: nothing; a call inside `x` is read on its own |
| ER-F3 | as ER-F1 where the client is not read and its name ends in `client` or `rpc`, for a tag written as the constant that exactly one procedure of the repository is defined with | an inferred link of confidence 0.6 with the assumption `effect_rpc_tag` | a tag of several procedures, a tag written as text: nothing |
| ER-A1 | a call or a handler of an open group whose tag exactly one procedure of the repository outside tests has | an inferred link of confidence 0.6 with the assumption `effect_rpc_tag`; for one handler registered through several such groups the assumption names all of them (confidence 0.3), and there is none when one of them certainly holds the procedure | a tag of several procedures or none: `server_unproven`; a handler then gives nothing |
| ER-A2 | a call or a handler of a procedure that stands in an open group before a part that is not read | an inferred link of confidence 0.3 with the assumption `effect_rpc_group_part` | - |
| ER-A3 | a client of a service (ER-C4, ER-C6) that code outside tests also provides with something that is not read as a client: `Layer.succeed`, `Layer.sync`, `Layer.mock`, `Layer.effect`, `Layer.scoped` | an inferred link of confidence 0.3 with the assumption `effect_rpc_service` | - |
| ER-A4 | a client that only a declared type names (ER-C6): the value it stands for is not read, or is another one | an inferred link of confidence 0.3 with the assumption `effect_rpc_type_group`; the procedures it calls are `rooted` | a client whose value leads back to `RpcClient.make` of the same group: ER-C1 to ER-C5, without the assumption |
| ER-U1 | `Rpc.make` in `Entity.make("<name>", [...])` of the cluster module and in no group | none: messages of a cluster entity | always |
| ER-U2 | a method of a client given away without a call (`mutationFn: rpc.Save`), a client in a React context or a class field | none | always |
| ER-U3 | a file below a hidden folder, where a repository keeps copies of others to read (`.repos/effect`), or in a package named `effect` or `@effect/...` | none: neither procedures nor calls of the project, and no second definition of a tag | always |
| ER-D | everything else, among them the older `Router.make` of `@effect/rpc` | nothing | always |
