# Effect HTTP requests and servers

[Effect](https://effect.website) has an HTTP client of its own:
`@effect/platform` for Effect 3, `effect/unstable/http` in the prereleases of
Effect 4, `effect/http` since. It has an HTTP server, too. Graphvein reads the
requests and the routes written with them.
Names are resolved through imports, constants, services and functions; a name
that merely looks like one of the library is not read. The decisions are in
[ADR 0153](../adr/0153-effect-http-commands-and-tools.md).

## Requests

A request is a value there. It is made in one place, gets headers and a body
in others, and is sent by a client that may put a base address before it, often
in another file. Graphvein records the place that makes it as a `client_call`
with the library `effect`, and follows the request to the client that sends it.
The call is then placed and linked by the same rules as a `fetch`
([clients](clients.md), [service identity](service-identity.md)).

When no client is found that sends a request, the address stands as the code
writes it. A client that rewrites the address of a request it is given, without
Graphvein finding that it is the one, is not noticed.

## Servers

An API is declared as a value, often in a package that its clients share, and
served by handlers that name its groups and endpoints. A route stands where its
handler is registered, because that is the server; it says where the endpoint is
declared. Whether a login is needed is not read: the state is "not known". The
schemas of an endpoint are not read either.

## Claim contract

The rules follow the source of `@effect/platform` 0.97.2 and of `effect`
4.0.0-beta.38, 4.0.0 and 4.2.1. `scripts/oracle/effect-http` runs the fixtures
of `testdata/fixtures/effect-http` with 0.97.2, 4.0.0-beta.38 and 4.2.1, and
`TestHTTPRequests` compares what the library sends with the records.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EH-Q1 | `HttpClientRequest.get(U)`, `post`, `put`, `patch`, `delete`, `head`, `options`, `query`, `trace`, and `HttpClientRequest.make("<METHOD>")(U)`, also with options | a `client_call` at the call with library `effect`, the method and the address U, read by the rows of [clients](clients.md) | a method that is no constant: the method is not known |
| EH-Q2 | `HttpClient.get(U)` and the other verbs (`del` for DELETE) of the module, and of a client: `yield* HttpClient.HttpClient`, a parameter or constant with the type `HttpClient.HttpClient`, a service whose value is one, and what the rows below make of these | as EH-Q1; of several clients that a condition picks from, or one in a `let`, the address only if all do the same to it | a `get` of any other value: nothing |
| EH-Q3 | the step `HttpClientRequest.prependUrl(B)` of a request, as a step of `.pipe(...)`, `pipe(...)` or `flow(...)`, or with the request as first argument | B is the base of the address; `effect` puts one slash between the two, `@effect/platform` puts none | `appendUrl`, `setUrl`, a second base, a base with a query: EH-U |
| EH-Q4 | the steps that set headers, query parameters, the hash or the body (`setHeader`, `bearerToken`, `acceptJson`, `setUrlParams`, `bodyJson`, `schemaBodyJson(...)` and the like), a function of the repository whose only return is made of steps of these rows, and a choice between two that do the same to the address | the address stays as it is | any other step or function: EH-U |
| EH-Q5 | `HttpClient.mapRequest(F)`, `mapRequestInput(F)` and their `Effect` forms on a client, F of the rows EH-Q3 and EH-Q4; steps that leave requests alone (`filterStatusOk`, `retry`, `tap` and the like); the same through `Effect.map(HttpClient.HttpClient, ...)`, a service (`Layer.effect(S, E)`, the options of the service) and a function that returns the client | what F does to the address holds for every request the client sends | `HttpClient.make`, `makeWith` and `transform`, F not read: EH-U |
| EH-Q6 | an address that is only a path, sent by a client without a known base | the path, with the base `HttpClient` not resolved; it is linked only to a route with exactly this path, under the assumption that the base adds no path (AB-V1) | no route has the whole path: no link, also where one ends in it; a route that ends in `*` takes any path and is never linked |
| EH-Q7 | a request handed to `<client>.execute(R)`, `HttpClient.execute`, `Effect.flatMap(<client>.execute)`, or to a function of the repository that hands it on to one of these (up to four), also an entry of an object that a service gives | no record of its own; the request gets the base of that client and of that function | clients that do different things to one request: EH-U |
| EH-Q8 | a base that is `yield* Config.string("X")` (`String`, `nonEmptyString`, `NonEmptyString`), also with `Config.withDefault("<text>")` | the base is the environment variable X with that default, placed as `process.env.X ?? "<text>"` is | a package whose production code uses another `ConfigProvider` than the environment's: the base is not resolved |
| EH-Q9 | `HttpClientRequest.setMethod(M)` of a request | the address as before; the method is not known | - |
| EH-Q10 | `HttpApiClient.make(A, O)`, `makeWith`, `group(A, { group: "<group>" })`, `endpoint(A, { group: "<group>", endpoint: "<name>" })` and `fromGroup(G, O)`, A and G of the rows EH-S2 and EH-S3 | a client of the endpoints of A; `baseUrl` is the base as in EH-Q3, `httpClient` and `transformClient` do what EH-Q5 says | an API or an option that is not read: nothing |
| EH-Q11 | the call `client.<group>.<name>(...)` of such a client, `client.<name>(...)` for a top level group or a client of one group | a `client_call` with the method and the path of the endpoint, its parameters as `{name}` | a path that is not read: EH-U |
| EH-U | everything else that writes the address of a request, such as `updateUrl`, `modify` (the method is not known then, either), `setUrl` in a client | the call is recorded; its address is not read | always |

### Servers

The servers of the fixtures of `testdata/fixtures/effect-servers` run with 0.97.2
and 4.2.1; `TestRoutes` compares what they answer with the routes.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EH-S1 | `HttpApiBuilder.group(A, "<group>", F)`: the calls `.handle("<name>", H)` and `.handleRaw("<name>", H)`, and the entries of `.handleAll({ <name>: H })` and `{ <name>: { handler: H } }`, on the handlers F gets, F a function, `Effect.fn(...)` or `Effect.fnUntraced(...)`, also inside `Effect.gen` | a `route` at the registration, `framework` `effect`, with the method and path of the endpoint of that name in that group of A; `endpoint`, `declared_file` and `declared_line` say where it is declared; `middleware` names what `.middleware(...)` adds; a function of the repository is its `handler` | a name the group does not have: nothing; a path that is not read: `effect_http_path_unread` |
| EH-S2 | `HttpApi.make`, `HttpApiGroup.make`, `HttpApiEndpoint.get("<name>", "<path>")` and the other verbs, `HttpApiEndpoint.make("<METHOD>")(...)`, joined with `.add(...)`, also of a constant list that is spread, and `.addHttpApi(...)`, as constants or classes, `Api.groups.<group>` and `Group.endpoints.<name>`; in Effect 3 also the path as a template whose parameters are `HttpApiSchema.param("<name>", ...)` | the endpoints of the API by group and name; of two with one name the last counts | a part that is not read is left out |
| EH-S3 | `.prefix("<text>")` of an endpoint, a group or an API | the paths that are in it by then start with the text | a text that is no constant: the paths are not read |
| EH-S4 | a path of words, of `:name` as a whole segment and of a `*` at the end, served: production code hands the registration to `HttpRouter.serve`, `toWebHandler` or `toHttpEffect`, or to a router whose `asHttpEffect()` it calls (in Effect 3 also of `HttpLayerRouter` and `HttpApiBuilder`), also through a function of the repository or as a step of a pipe, by using the name of its constant, function or class as a value, and for an API its `HttpApiBuilder.layer(A)` or `api(A)`, too, also in a function that is given A; an API and a group are told apart by the place that makes them, not by their name | one entry of `paths`, with `{name}` and `{*}`; `conditional` when only a condition leads to it | served by nothing that was found, by a test alone, or named only in a text or a type: the route has no path |
| EH-S5 | `HttpRouter.add("<METHOD>", "<path>", H)`, `HttpRouter.addAll([HttpRouter.route(...)], { prefix })`, and `add` of the router that `HttpRouter.use(F)` hands on or `yield* HttpRouter.HttpRouter` gives, also behind `.prefixed("<text>")` (Effect 4 puts a further prefix after the first, `HttpLayerRouter` of Effect 3 before it) | a `route` at the registration; the method `*` is `ANY` | a method, path or prefix that is no constant: `effect_http_path_unread` |
| EH-S6 | an endpoint of production code that no handler of the repository names | none; `effect_http_not_served` counts them in their file | - |
| EH-S7 | a route of a Next.js route file whose API has the same method and path | none of its own: it is the route of the file | - |
| EH-S8 | a served route whose router production code replaces: a layer `Layer.effect(HttpRouter.HttpRouter, ...)` (`succeed`, `sync`, `scoped`) provided to it, or `Effect.provideService(HttpRouter.HttpRouter, ...)` | the path without what stands before it, in `unresolved_prefix_paths`, with `prefix_unknown_reason` | a replacement whose routes are not found: every served route |
| EH-S9 | an endpoint of production code that nothing above lists, while handlers of its group, or of a group that is not known, stand in the repository | none; `effect_http_handlers_unread` counts them in their file | - |
| EH-SU | any other path, such as `/orders/:id(\d+)` or `/:name.json`; a router that is given another value later, or that a function gets with a prefix of its caller; the handlers of a group that is not read; the older routers of `@effect/platform` (`HttpRouter.empty.pipe(HttpRouter.get(...))`, `HttpApiBuilder.Router`) | none; `effect_http_path_unread` counts them in their file | always |
