# ADR 0153: Programs written with Effect: requests, servers, commands and tools

**Status:** Accepted (delegated review, 2027-01-01)

## Context

Effect is a TypeScript library that brings its own HTTP client, HTTP server,
command line and tool protocol. Of 20 popular projects that use it, 7 send
requests with it, 6 serve HTTP, and 6 have commands. Graphvein read only its
remote procedures (ADR 0137) and said of the rest that it isn't read.

A name of the library arrives by three generations of import paths:
`@effect/platform` and `@effect/cli` (Effect 3), `effect/unstable/...`
(prereleases of 4) and `effect/http`, `effect/http-api`, `effect/cli` (4).

## Options

**Where a request goes.** A request is a value that is made in one place and
sent in another, by a client that may put a base address before it.

1. Read the call that makes the request, and nothing else. 20 of 292 requests
   hold only a path; their base would never be known.
2. Follow values: services, functions, `pipe`, back to where they are made
   (chosen). The reader of Effect RPC does this already.

**Which reader.** The rules that turn an address into a path, a base and a link
are the same for every client library. The Effect reader therefore only says
which calls are requests, with their method, address and base. The client reader
does the rest.

## Decision

- Names are matched by the module they are imported from, never by their look.
- The evaluator of Effect RPC (`internal/extract/effectrpc`) reads the other
  parts too, in passes of their own. The records of ADR 0137 don't depend on
  them.
- Requests: the rows EH-Q1 to EH-U of
  [Effect HTTP requests](../extract/effect-http.md). A `client_call` has the
  library `effect`; a base that a client gives is joined as the library does
  (`base_join` `HttpClientRequest.prependUrl`, row OB-A11).
- A request with only a path, whose client isn't known, is linked only to a route
  with exactly this path, under the assumption that the base adds none (AB-V1), and
  never to a catch-all. Linked by the end of a path, 72 of 73 links of one project
  were wrong.
- `HttpApiClient` makes a client from the API that the server serves, too: its
  calls are requests with the method and the path of the endpoint.
- A base read with `Config.string("X")` counts as the environment variable X,
  in a package that sets no other `ConfigProvider`.
- Servers: the rows EH-S1 to EH-SU of the same page. A route stands at the
  registration of its handler, not at the declaration, so the map calls the server
  the server and not the package that both sides share. A route has a path only when
  production code serves it: uses its registration as a value, by reference. A name
  in a text or a type, a test, or another API of the same name serves nothing. What
  is declared and not served is said, not claimed.
- Commands: the rows EC-1 to EC-D of
  [Effect commands](../contract/claims/entry-effect.md). They are inferred
  `cli_command` records, as every TypeScript command is (ADR 0103). A new
  assumption, EA-8, covers a list of subcommands that is built when the code runs, and EA-9 a
  program that runs a command it is given.
  Two programs of one name are refused.
- Tools: the rows ET-1 to ET-D of the same page, inferred `mcp_tool` records of the
  sets that an MCP server registers. A tool only for a language model isn't listed. A tool
  that the code offers to some callers only (`McpSchema.EnabledWhen`,
  `McpServer.visibility`) is conditional; EA-4 is not assumed for it.
- The cached syntax (`RouteFacts.Effect`) is kept for files that name these
  parts of the library, too; `facts.TSEntryVersion` 13.

## Consequences

- Requests of Effect programs appear beside `fetch` calls, with outside systems
  and links to the project's own routes.
- The rows of these parts leave the table of what is not read
  ([ADR 0147](0147-one-table-of-what-is-not-read.md)).

## Known gaps

- A request whose client isn't found is read as it is written, also when that
  client would rewrite its address.
- `updateUrl`, `modify`, and `setUrl` in a client leave the address not read;
  after `setMethod` and `modify` the method is not known.
- The schemas and the login checks of a route are not read.
- "Served" follows the names that production code uses as values. A route whose
  registration is handed on in another way has no full path.
- A router that the code puts in place of the served one is not followed: its
  routes have no full path, also where the replacement changes no path.
- A client made with `HttpApiClient` that a file gets from a service is read only
  where the file names the library's HTTP modules, too.
- A command whose program isn't found is counted in its file, not listed. So are
  the commands of a project that builds them from a description of its own.
- A request in a `let` that is assigned again keeps its address, but not the base
  of the client that sends it.
