# ADR 0137 - Effect RPC procedures, handlers and calls

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

Effect RPC (`@effect/rpc`, and `effect/rpc` in Effect 4) is the second
framework whose server is a set of remote procedures. Six popular
applications besides T3 Code hold a group, a server and a client of it. ADR
0104 gives the records: `rpc_procedure`, `rpc_call`, `exposes_procedure`,
`calls_procedure`.

Three things differ from tRPC:

- A procedure is a value of its own (`Rpc.make("Save", ...)`), collected in
  groups. Its name is its tag, and a group can merge, drop or rename.
- The handlers stand apart from the procedures, usually in another package: an
  object with the tags as keys.
- A client is seldom a variable. It is what an effect gives (`yield* Api`), the
  parameter of a function (`Api.use((client) => ...)`) or a property that only
  a type names; and an application may call it through functions of its own
  that take the tag (`request(TAGS.save, input)`).

## Options considered

**How a client is found.**
1. By the names of the methods: any `x.Save(...)` where `Save` is a tag.
   `repo.status()` is a call of the procedure `status` then. Rejected.
2. By its declared type alone. Most clients have none written.
3. Read values back to `RpcClient.make(group)` through a closed list of the
   library's own functions, and declared types where a value ends (chosen).
   Everything else gives no call.

**Functions that take the tag.**
1. Name them (`request`, `runStream`). Another project has other names.
2. Follow the value: a function counts when one of its parameters is the key of
   a call on a client, or reaches such a function (chosen). A condition on the
   way makes the link inferred, unless the caller's own text decides it.

**Groups built when the code runs** (`RpcGroup.make(...list.filter(...))`).
1. Read nothing of them. The handlers of T3 Code and of magnitude are all
   registered through such groups.
2. Run the code. Never.
3. Join a tag to the only procedure of the repository that has it, as an
   inferred link that says so (chosen).

**Handlers written in place.** They have no function node, and they do not
stand in the procedure's own text as a tRPC resolver does.
1. Give them function nodes in the TypeScript extractor. This changes the
   declaration contract of every Effect code base, and is a decision of its own
   (Known gaps).
2. Say where they are, and link the procedure to the functions they call
   (chosen).

## Decision

- The rows of docs/contract/claims/effect-rpc.md, the same as in
  docs/extract/effect-rpc.md. `framework` and `transport` are `effect-rpc`.
- Identity: `rpc_procedure:<file>#<owner>.PROCEDURE <tag>` with the declaration
  around the `Rpc.make` call as owner, and `rpc_call:<file>#<owner>.RPC <call>`.
- Additive attributes. On a procedure: `procedure_type` `request` and
  `stream`, `server_paths`, `handler_file`, `handler_line`, `handler_count`. On
  a call: the forms `client`, `flat` and `helper`.
- `exposes_procedure` may start at a `variable` node: a constant that holds
  `Effect.fn(...)(function* ...)`. The chain (CH15) and change impact (I4)
  follow it.
- A `calls` edge may start at a procedure whose handler is no function node
  (row ER-H5, as TR-K10 of tRPC).
- `handler.place` of `/api/v0/api/endpoint` is where a handler written in place
  stands.
- A definition that groups hold under several paths (`prefix`) is one procedure
  per path, because each path has its own handler and calls.
- Assumptions `effect_rpc_tag`, `effect_rpc_type_group`,
  `effect_rpc_group_part`, `effect_rpc_service` and `effect_rpc_condition`. A
  link that rests on one is inferred. Its confidence is the band of the
  assumption by the rule of ADR 0103 (docs/extract/effect-rpc.md, "Confidence"):
  0.6 for the two forms of `effect_rpc_tag`, judged for 15 and 11 different procedures,
  0.3 for every other one (the 12 judged links of `effect_rpc_type_group` name 2 groups) and for a link that rests on several.
- A client that only a declared type names gives inferred links
  (`effect_rpc_type_group`), as a typed tRPC client does. When its value leads
  back to `RpcClient.make` of the same group, the links are facts.
- The text of an assumption names a group after the constant or class that holds
  it, also when a function builds the group.
- A group whose unread parts are lists filtered by conditions on the tag does not
  hold a tag that a condition refuses (row ER-G5). So a handlers object that is
  registered through two groups filtered from one list names the right one. When
  no condition decides, the text names both groups.
- A service that production code also provides with something that is no client
  gives inferred links that name both places.
- One `handler` is stated only when no other layer, read or not, can handle the
  procedure. A layer counts as unused only when no code can name it.
- **Payload.** `RouteFacts.Effect`: superclass expressions, returned values of
  unnamed functions, parameters of generator functions, entries of object
  literals with computed keys, declared types that name a client, constants
  read with a computed key, lists that a constant holds, and the conditions around
  a call. Only files that import an Effect package, or its modules through one of
  the repository, and name an RPC, or write handlers, have it.
  `TSEntryVersion` 12.
- **Copies.** T3 Code keeps the source of Effect below `.repos/`, which the
  default ignore list does not hold. Procedures and calls below a hidden folder
  or in a package named `effect` or `@effect/...` are not the project's (row
  ER-U3). The ignore list itself is unchanged.

- **What groups are made of.** Rows ER-G6, ER-P5 and ER-P6 read a constant list
  of procedures, a procedure of a request class (`Rpc.fromTaggedRequest`) and a
  function of the repository whose only return is `Rpc.make` with a parameter as
  the name. The procedure stands where its name is written: at the call of the
  function, not at the one `Rpc.make` that all of them share. Row ER-L1 follows a
  module of the repository that passes the library on. A name that the code puts
  together stays unread. Linked calls: livestore 81, bark 78, MacroGraph 4, none
  before.

## Consequences

- A project shows its Effect RPC procedures where tRPC procedures are listed,
  named "Effect RPC".
- The linker reads every call of a repository that imports an RPC module, and
  does nothing in any other.
- A link through a function of the project says which function it is.

## Known gaps

- A handler written in place ends the chain, except for the functions row
  ER-H5 links. Methods of services (`yield* Folders`, then `folders.create()`)
  are not resolved, and most handlers call only these. Function nodes for
  handlers and for constants that hold `Effect.fn(...)` are the next step.
- A list that another file changes, or one handed to a function that changes it,
  is read as it is written (row ER-G5).
- `Rpc.make(...).pipe(f)`, procedures whose name a helper puts together, clients
  in class fields or React contexts, and handlers that come from a service (`owner.handlers`)
  are not read.
- `server_paths` holds only a path written in `layerHttp` or
  `layerHttpRouter`. The path of a Next.js route file or of a protocol made
  elsewhere is not joined.
- Clients of `AtomRpc` (`X.query("Save", ...)`, `X.mutation("Save")`), the way
  React code often calls Effect RPC, are not read: no call is recorded.
- A request class that is not written as `extends Schema.TaggedRequest<R>()(...)`,
  and a request class given to a group itself, are not read. The group is open, and
  no other procedure of the same tag stands in for them.
- A client that a function of the project takes out of a runtime for its caller
  (`runtime.runSync(service)` with the service as a parameter), and one a component
  gets as a property with a type parameter, are not read.
- Groups made from cluster entities or workflows (`EntityProxy.toRpcGroup`,
  `WorkflowProxy.toRpcGroup`) and entities made from a group
  (`Entity.fromRpcGroup`) are not read.
- A service provided by `Effect.provideService` is not looked at for another
  implementation.
- The older `Router.make` of `@effect/rpc` is not read.
