# Claim contract: routes without a linked caller

ADR 0114. "No caller found" states what Graphvein followed, not what the
code does. For every HTTP route without a linked caller this contract says
which of five things that means, and with which evidence. Nothing here is a
link: a possible caller has no edge and no confidence, only the reason it
could not be ruled out.

`internal/uncalled` computes the verdict (`Verdicts`, `Reasons`) from stored
facts, `internal/extract/clientsnotread` records the client code that is not
read (`Clients`). `TestClaimContract` keeps the tables equal to the code, and
every row has a test. The HTTP API, MCP, the CLI and the browser UI show the
same result.

A verdict is given in the scopes `production`, `with_documentation` and `all`,
over the calls of that scope. In project mode it covers the calls and client
code of every member; a route with a project link, or with possible callers of
the project link pass, has no verdict here.

## Verdicts

The wording of this page is approved by the developer (2026-12-22 and 2026-12-23).
The first row that applies holds. `%s` is the evidence: the number of calls, or
the kinds of clients ("Java or Kotlin and PHP HTTP clients"; for one kind "a PHP
HTTP client, which Graphvein does not read; it may call this route"). At project
scope "this project" stands for "this repository". The browser UI shows the
sentence under a headline that already says no caller is linked, so it leaves
the words "No linked caller found." out.

| Row | Verdict | Sentence | Holds when |
|---|---|---|---|
| UC-V1 | `possible_callers` | No linked caller found. %s could not be followed and may reach it. | at least one call has a reason of the table below |
| UC-V2 | `clients_not_read` | No linked caller found. This repository also has %s, which Graphvein does not read; they may call it. | client code of the client table may make a request to the route: a library, template or file whose requests are not read one by one (UC-C7 to UC-C17), or more requests than are listed |
| UC-V3 | `address_not_known` | No caller found among the calls whose path is known; the address of %s is not known. | a call whose method fits has an address that is not known at all; a single request of UC-C1 to UC-C6 without a path is such a call |
| UC-V4 | `not_checked` | No linked caller found. This index does not record the client code that is not read; index again to see whether one was missed. | the latest run is older than extractors-71, or another indexer's |
| UC-V5 | `no_caller` | No caller found among the client calls Graphvein reads. | none of the above |
| UC-V6 | `linked_in_another_root` | No linked caller in this source root. %s in another source root of this repository. | a view is filtered by a source root, no caller of that root is linked to the route, and a caller of another root is; checked before every other row |

UC-V4 comes after UC-V2 and before UC-V3.

No verdict says that the search was complete. A form of client code that no row
of the client table names (row UC-CD) leaves nothing behind, a call that was
ruled out was found and not followed, and callers outside the repository or
project are never covered. "No caller" is a statement about the calls Graphvein
reads.

A source root filter chooses the routes and callers a view lists. It is no part
of a verdict: the calls and client code of every root count as evidence.

An address that is not known at all fits every route. Such a call or helper is
counted under UC-V3 (`unknown_address_count`) and never listed as a possible
caller: it says nothing about one route in particular. At most 10 are listed,
helpers first, then page scripts, then server code, whose requests mostly go to
other services.

A helper is a function, not a call. It is counted apart (`helper_count`, a part of
`unknown_address_count`), and this sentence follows the one of UC-V2, UC-V3 or
UC-V4. Where helpers are the only addresses not known, it stands alone after "No
linked caller found."

| Row | Sentence | Holds when |
|---|---|---|
| UC-T1 | %s helper functions that send requests could not be followed and may reach it. | a helper of row UC-H1, UC-H2 or UC-H4 whose method fits has an address that is not known |

## A verdict of several routes

A list says each verdict once. For one route it is the sentence above; for more:

| Verdict | Sentence |
|---|---|
| `possible_callers` | No linked caller found. Some calls that Graphvein couldn't follow may reach them. |
| `clients_not_read` | No linked caller found. The repository also uses HTTP clients that Graphvein doesn't read; they may reach them. |
| `clients_not_read`, with helpers | No linked caller found. The repository also uses HTTP clients that Graphvein doesn't read, and helper functions it couldn't follow; they may reach them. |
| `address_not_known` | No caller found among the calls whose path is known. The address of some other calls is not known. |
| `not_checked` | No linked caller found. This index does not record the client code that is not read. Index again to see whether a caller was missed. |
| `no_caller` | No caller found among the client calls Graphvein reads. |
| `linked_in_another_root` | No linked caller in this source root. Callers are linked in another source root of this repository. |

Helpers add to `address_not_known` and `not_checked`: "Some helper functions that
Graphvein couldn't follow may reach them." Where they are the only addresses not
known, that sentence follows "No linked caller found." alone. In an exported file
each row has the sentence of one route.

## Reasons of a possible caller

Listed by how much of the path matches, at most 20 per route, with the full
count.

| Row | Reason | Wording: the call ... | Holds when |
|---|---|---|---|
| UC-R1 | `ambiguous` | matches several routes, this one among them | the call has status `ambiguous` and names the route as a candidate |
| UC-R2 | `same_path_not_linked` | has this route's path, but was not linked to it | the whole path is known and fits |
| UC-R3 | `base_not_known` | ends in this route's path; what comes before it is not known | the address starts with an expression that is not known, and the known rest is the route's path or its end |
| UC-R4 | `route_prefix_not_known` | ends in the known part of this route's path; the route's prefix is not known | the call's path ends in an `unresolved_prefix_paths` entry of the route, or in the route's own pattern where nothing readable mounts it (row UP-27 of [unknown-prefix-paths](unknown-prefix-paths.md)) |
| UC-R5 | `start_may_be_removed` | ends in this route's path; a gateway or proxy may remove the part before it | the route's path is the end of the call's; a proxy that rewrites need not be described in the repository |
| UC-R6 | `client_not_read` | fits this route's path, but its client is not read | a site of the client table with a known path that fits by UC-R2 to UC-R5 or UC-R8 |
| UC-R7 | `helper_call_sites` | is a request helper that gets its address as an argument, and not all its call sites are followed | rows UC-H1, UC-H2 and UC-H4, and the part of the address the helper itself writes fits the route by UC-R2 to UC-R5 or UC-R8 |
| UC-R8 | `end_not_known` | shares the known part of its path with this route; the rest of its address is not known | the last segment of the call is not known and stands for more than one segment of the route |
| UC-R9 | `call_not_read` | fits this route's path, but this call is not read | as UC-R6, for a call of row UC-C1: AngularJS `$http` has a reader, and this call is outside its forms |

A path fits when no known part of it differs from the route's:

- a parameter, on either side, fits every segment;
- a segment that is not known at the end of a call stands for one or more
  segments (`/files/${path}`);
- a catch-all at the end of a route stands for any number;
- a segment of a call that is known by its start only (`/api/insights${query}`)
  fits a segment that starts with it, or a parameter: it stands for
  `/api/insights` and `/api/insights/access`, not for `/api/config`.

A path compared from its start needs no equal literal segment: `/users/42` fits
`/{collection}/{id}`. One compared by its end (UC-R3, UC-R4, UC-R5) needs one.
Where the start is not known and only parameters agree, the address counts as not
known; so does one that fits only with its start removed and its end open. The same
holds for one with an open end when the route's own prefix is not known, or when
its known start belongs to a path a described gateway names (`/svc/${path}` with
a location `/svc/`).

## Exclusions

| Row | Never a possible caller |
|---|---|
| UC-X1 | a call whose known method is not the route's (a `HEAD` call fits a `GET` route; an unknown method fits every route) |
| UC-X2 | a call whose known path differs from the route's in a literal segment or in length, or an ambiguous call whose complete candidate list does not name the route |
| UC-X3 | an alternative that is linked, reaches an external service, or matches test routes only; a stored call or a request of the client table that names a public host |
| UC-X4 | a helper covered by its call sites (UC-H3); a helper in a built bundle (`generated_output` in `docs/extract/clients.md`) and a built bundle's request without a path, when a script that is no bundle makes a client call (the sources are in the repository) |
| UC-X5 | a request that begins where a stored client call begins (UC-C1 to UC-C5), or a place inside a stored client call (the other rows): a client pass read it |
| UC-X6 | client code in a built bundle whose sources are in the repository (as UC-X4), and files of a checked-in library: `*.min.js`, the published names of AngularJS and its modules, jQuery, htmx, axios and zepto with an optional version, and the folders `node_modules`, `third_party` and `bower_components` |
| UC-U | default: a call no row above places counts as an address that is not known |

## Client code that is not read

The pass runs at link time over the cached syntax and the retained sources. It
stores, on the file's node, `clients_not_read`: a list of `{client, library?,
scope?, sites, sites_not_listed?}`, each site `{line, method, path,
origin?, prefix_unknown?}` with null where the code does not fix the value, and one info
diagnostic `client_not_read` for the file. At most 200 sites per client and
file are listed; the rows that recognise an import or a constructor (UC-C7 to
UC-C14) record a library or file once. It makes no node and no edge.

| Row | Client | Label | Recognised by |
|---|---|---|---|
| UC-C1 | `angularjs_http` | AngularJS $http | `$http(config)` and `$http.get`, `post`, `put`, `patch`, `delete`, `head`, `jsonp` that [the AngularJS reader](../../extract/angularjs-http.md) does not read: `$http` outside a module registration it knows, or an address outside its forms |
| UC-C2 | `angularjs_resource` | AngularJS $resource | `$resource(url)`; the method is not known |
| UC-C3 | `jquery` | jQuery ajax | `$.ajax`, `$.get`, `$.post`, `$.getJSON`, and the same on `jQuery` |
| UC-C4 | `xml_http_request` | XMLHttpRequest | `x.open("<HTTP method>", url)` |
| UC-C5 | `send_beacon` | navigator.sendBeacon | `x.sendBeacon(url)`: a POST |
| UC-C6 | `event_source` | EventSource | `new EventSource(url)`: a GET |
| UC-C7 | `javascript_library` | a JavaScript HTTP library | an import of superagent, needle, wretch, redaxios, ofetch, cross-fetch, isomorphic-fetch, unfetch, sse.js, @microsoft/fetch-event-source, eventsource, umi-request, phin, bent or alova; the library is named, the path is not read |
| UC-C8 | `java` | a Java or Kotlin HTTP client | an import of Apache HttpClient, OkHttp, `java.net.http`, `HttpURLConnection`, Spring's web clients, Feign, Retrofit, Ktor's client or the JAX-RS client |
| UC-C9 | `csharp` | a C# HTTP client | `new HttpClient(`, `IHttpClientFactory`, `WebRequest.Create`, `new RestClient(` |
| UC-C10 | `php` | a PHP HTTP client | `curl_init(`, `GuzzleHttp\`, `HttpClientInterface` |
| UC-C11 | `ruby` | a Ruby HTTP client | `Net::HTTP`, `Faraday`, `HTTParty`, `RestClient`, `Typhoeus` |
| UC-C12 | `dart` | a Dart HTTP client | an import of `package:http` or `package:dio` |
| UC-C13 | `go_library` | a Go HTTP library | an import of resty, go-retryablehttp, req or sling; a client call or client of fasthttp (`fasthttp.Get(`, `fasthttp.Client{`), not its server |
| UC-C14 | `rust_library` | a Rust HTTP library | a path into surf, isahc, awc, ureq or `hyper_util::client` |
| UC-C15 | `component_file` | requests in a component or template file | `fetch`, `$fetch`, `useFetch`, `axios`, `$http`, `ky`, `ofetch` or a jQuery request in a `.vue`, `.svelte` or `.astro` file, or in a `<script>` of an HTML or template file (JSP included) |
| UC-C16 | `htmx` | htmx attributes | `hx-get`, `hx-post`, `hx-put`, `hx-patch`, `hx-delete` in an HTML or template file |
| UC-C17 | `html_form` | HTML forms | `<form action="...">` in an HTML or template file (in JSP also `<form:form>`; the path a `url` tag writes, `<c:url value="/x"/>`, follows a prefix that is not known); a form without an action submits to its page and is not recorded |
| UC-CD | - | - | default: nothing is recorded |

A path is read from a string, a template, a concatenation, or a variable the
file writes once. `origin` is the scheme and host an absolute address names. In
UC-C16 and UC-C17 a template expression is a part that is not known; one that
calls a single function with a path it writes out (`{{ routePath "/feeds" }}`)
gives that path, with a start that is not known. An address that still holds
template syntax is not known. Rows found by text (UC-C6 to UC-C17) skip line
comments; a name in a string can still count, which makes an answer say less,
never more.

Client code outside this table, for example `WebSocket`, links and images in
markup, `curl` in scripts, health checks of Compose and Kubernetes, `$http` of an
object (`this.$http`), requests of a component through a module of its own, and
languages without a row, is not recorded.

## Request helpers

A helper is a function with a `client_call` of status `wrapper`: its address is
its parameter. The attribute `helper_call_sites` of that call says why its call
sites are not all followed.

| Row | `helper_call_sites` | Holds when |
|---|---|---|
| UC-H1 | `none_followed` | no production function has a stored `calls` edge to it, and no production client call goes through it |
| UC-H2 | `used_as_value` | its file uses its name as a value (`export default { get: _get }`), so an object no pass follows may carry it |
| UC-H4 | `assumed_call_sites` | a production `calls` edge to it is inferred (a module alias or a workspace build output, rows MA-3, WS-3 and WS-4 of [the TypeScript structure](../../lang/typescript-structure.md)) and no client call is read at its site; decided before the other rows |
| UC-H3 | absent | otherwise: its call sites are client calls of their own |

A helper method reached through an instance no pass resolves, while another
call to it is resolved, has no attribute (row UC-H3); its unresolved call sites
stay in the file's `unresolved_unknown_call_sites`.
