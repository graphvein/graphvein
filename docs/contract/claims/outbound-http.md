# Claim contract: outbound HTTP calls between services

**Status:** in force (ADR 0107, accepted, delegated review, 2026-12-21), with the developer's decisions
of 2026-12-13. Recorded in the T119 task record (internal), which holds
the census of public repositories the rows rest on.

Implementation status: the identity pass (`internal/extract/identity`,
[docs/extract/service-identity.md](../../extract/service-identity.md))
stores the Compose, env file, Dockerfile `ENV`, Kubernetes and Helm facts
and answers rows SI-G4, SI-1, SI-2, SI-8, SI-9, SI-10, SI-13, SI-12, SI-3,
SI-5, SI-16, SI-11 (`helm_not_evaluable` only), SI-14, SI-15, SI-E1, SI-E2
and SI-6 (`identity.Model.Resolve`, asked by the language passes through
`identity.Resolver`); the secret classifier is `outbound.ClassifyValue`
and `outbound.Shown`, the public host test `outbound.PublicHost`, one
implementation for every pass. The Go rows (OB-GO1 to OB-GO6, with
OB-A and OB-E3) are implemented by the Go outbound pass
(`internal/extract/outboundgo`, extractors-69), which asks the identity
layer for every base: a placed call is matched by method and path only
against the routes of its endpoint (row PL-L8, inside the repository); an
unplaced call gets its `suggested_target` when its path matches exactly one
route of the repository. The Python outbound pass
(`internal/extract/pycalls`) reads the OB-A, OB-E1, OB-E2, OB-PY1 to
OB-PY6 and OB-PY9 rows from the cached outbound syntax, asks the identity
model, and applies SI-7 and the links of placed calls inside the
repository; it writes `client_call` nodes (`language: python`),
`external_system` nodes with `calls_external` edges, and the
`service_listener` nodes of Python listen calls. The Go and Python passes
share one endpoint linker, `service_identity` attribute, branch assumption
and external system record (`internal/extract/outboundlink`). The project
link pass assigns PL-R14 to PL-R16, links an unplaced call through a
`consumes` entry whose `bases` name its `base_env` (SI-4), and applies
PL-L8 across members from the project's deployment files (a project-level
Compose file, or a member's Compose file building a sibling's checkout).
The Go and Python passes apply the declarations of graphvein.yaml (rows
SI-D, SI-D2 and SI-D3, section "Declarations"); the Rust and TypeScript
server-side passes apply SI-D and SI-D3. Every server-side pass applies
SI-D4 (a declared base value with a host, T123) through
`identity.Model.DeclaredValue`, the same code the Help panel's preview
runs. The Rust rows (OB-RS1 to OB-RS6, with
OB-A and OB-E4) are implemented by the Rust outbound pass
(`internal/extract/outboundrs`, extractors-69), which proves every crate
with the Rust module resolver and uses the same identity layer, linker,
attribute, branch rule and external system record. The TypeScript
server-side pass (`internal/extract/outboundts`, ADR 0107 plan step 9)
takes the TypeScript and JavaScript calls row OB-TS5 proves server-side,
reads their bases by OB-A and OB-E5, and decides them with the same
identity layer and endpoint linker (the Node.js clients of rows OB-TS1 to
OB-TS4 are recognised by the client call reader, `internal/extract/clients`);
browser code keeps the client call rows, except the AngularJS `$http`
calls of a page (row SI-P1, `internal/extract/angularjs`,
[docs/extract/angularjs-http.md](../../extract/angularjs-http.md)). The gateway rows SI-G1 to SI-G3 and SI-G5 are implemented by
the gateway readers (`internal/extract/gateway`: nginx, Traefik and Envoy,
each checked against an outside run of the real gateway on the audits'
cases, with no disagreement, and Kubernetes Ingress) and the identity
pass's `gateway_routes` and `kubernetes_ingress` records;
`identity.Model.Hop` follows a call whose base names a gateway through the
matched route to the upstream service (the Go and Python passes, and
PL-L8 across members), a chain only when every hop is read. The other
rows (OB-PY7 and OB-RS7 wrappers) are not implemented yet. The code
tables are in `internal/extract/outbound` (`URLRows`, `EnvRows`,
`PythonRows`, `GoRows`, `RustRows`,
`DefaultRows`, `IdentityRows`, `Inferred`, `ProjectRows`, `Assumptions`,
`Attributes`); `TestOutboundContract`, `TestInferredTable` and
`TestProjectRows` keep them and this document 1:1 (ids, order, versions,
forms, assumptions, evidence counts and texts), and check that every value
of the model is the form of exactly one row. The fixtures
`outbound-identity`, `outbound-go`, `outbound-rust`, `outbound-python`, `outbound-local` and `outbound-project`
have goldens; the other fixture skeletons under `testdata/fixtures/outbound-*`
name the rows each fixture will reach and hold no golden yet.

The Rust rows (OB-RS) were added by the change that implements them, as a
reported contract change: besides reqwest they read ureq and hyper's
request builder, which ADR 0107 first listed under OB-U.

## Scope

A server-side call is a request made by Python, Go or Rust code (all of
which is server-side), outside the in-process test clients. Its base is the
part of the URL before the path: a literal origin, a client's base, an
environment read, or an expression Graphvein does not read. The rules:

- **Never by path alone.** A server-side call is matched only against the
  routes of the one endpoint its base resolves to (table "Service
  identity"). A call whose base is not resolved is `unplaced`: it is not
  matched against any route, inside one repository or across a project. If
  its path matches exactly one route in the project, that route is a
  **suggested target** (section "Suggested targets"): a question the user
  answers, never a link. The census behind this rule found that server code
  calls external services far more often than another service of the same
  project (174 to 23 application-code requests).
- **No fixed confidence.** Every inferred outbound link takes the evidence
  band of the assumption sets it names (table "Inferred tier confidence"),
  by the evidence band rule of the entry points
  ([entry-points.md](entry-points.md)): 30 or more adjudicated links
  "checked" (the Wilson lower bound capped at 0.9), 5 to 29 "limited"
  (capped at 0.6), 0 to 4 "unchecked" (0.3); a wrong link withholds the
  set. The tables start unchecked.
- **External systems.** A call to a literal public host that is no project
  service is a fact about that host: an `external_system` record (row
  SI-E1). A variable base that resolves to such a host is inferred (SI-E2).
  Only a base that is not resolved is `unplaced`.
- **Gateways are read** as an inferred hop: caller, gateway route, service
  (rows SI-G1 to SI-G3), each from an audit of that configuration's
  matching rules. A gateway form no audit covers is listed as not read
  (SI-G4), never refused silently.
- **Environment files are read** during indexing (section "Environment
  files"), only to resolve which service or host a variable names.
- **Kubernetes plain manifests are read** (SI-5); Helm templates only where
  they evaluate (SI-11).
- **TypeScript server-side calls are server-side calls.** A TypeScript or
  JavaScript call that row OB-TS5 proves runs in Node.js (a Node-only
  client library, a file that registers server routes, a `'use server'`
  module) is decided as a Python or Go call: its base is placed by the SI
  rows, it is matched only against its endpoint's routes, and in a project
  it takes PL-R14 to PL-R16 and PL-L8, never PL-L1. A page's AngularJS
  `$http` call (row SI-P1) takes the same rows. Every other TypeScript
  call (browser code, and code whose side is not proven) keeps the client
  call rows, PL-L1 included. The audit of the corpora behind this rule is
  in the T119 task record (internal).
- **Documentation examples** (row SI-7) call the repository's own server by
  intent and follow the in-repository rules of the same form, as the
  TypeScript documentation examples do, never across repositories.
- **In-process test clients** (`TestClient(app)`, `httpx.AsyncClient` with
  an ASGI transport, Go `httptest`) are not outbound calls. They are a
  planned separate family that answers "which tests call this route"; row
  ID OB-PY8 is reserved for it.

## Attributes

New calls are `client_call` nodes (contract v1: the attributes are
additive, and `library` is an open string). They carry today's attributes
(`library`, `method`, `url_expression`, `paths`, `base`, `base_expression`,
`status`) with today's value sets: an environment base, a composed
authority and any other unread leading expression are `base: unresolved`
with `base_expression`, as an environment base of a TypeScript call is
today; a literal origin, and a relative URL joined to a proven literal
client base, are `base: none` with the path's `origin`. The status gains
the values `unplaced` (the base is not resolved; the path is known) and
`external` (the base is an external system), beside `dynamic` (the path is
not known). Added attributes:

| attribute | rows | meaning |
|---|---|---|
| `language` | all | the file's language (`python`, `go`, `rust`; `typescript` or `javascript` on a call row OB-TS5 proves server-side) |
| `base_env` | OB-A4, OB-E | the environment variable the base reads |
| `base_env_default` | OB-A4, OB-E | its literal default, when one is written and is not withheld |
| `authority` | OB-A1, OB-A3, OB-A5 | `literal` or `composed` |
| `authority_host` | OB-A5 | a literal host of a composed authority; on a path entry of a Go, TypeScript or JavaScript call whose URL is not read, the loopback host written before a port that is not (`http://localhost:${PORT}/x`, row SO-28 of [security-overview.md](security-overview.md)): the call stays `dynamic` |
| `authority_host_env` | OB-A5 | the environment variable that gives the host |
| `authority_port` | OB-A5 | a literal port of a composed authority |
| `service_identity` | SI | `{row, identity, endpoint, assumes, assumption_texts, source, source_local, scheme}` after the identity pass (`scheme`: that of an external host a variable's value names; `source`: the file and line of the value used; `assumption_texts`: the filled texts of `assumes`, naming services, hosts and files only; `source_local`: a local file the repository does not commit), `{row, reason, gateway, gateway_form, address, address_path, address_from}` for an unplaced call (`gateway` and `gateway_form`, the routing form or the gateway's own answer that stops the hop, for SI-G4; `address`, the host and port the call goes to when both are read and the host is no placeholder, a loopback host written `localhost`; `address_path`, the path sent there when a gateway or the base changes it; `address_from`, the gateway that sends the request there: its Compose file, or `kubernetes:<namespace>` for an Ingress); a call SI-D5 links has `address` too, and `endpoints` when the service has several folders; a call linked through a gateway (SI-G1 to SI-G3) adds `gateway` (the first gateway service), `gateway_route` (its route: file, line and route) and `gateway_path` (the path the endpoint receives) |
| `unplaced_reason` | SI-G4, SI-P1, SI-11, SI-6 | the reason of status `unplaced` |
| `external_host` | SI-E1, SI-E2 | the public host of status `external` |
| `suggested_target` | SI-6 | the one project route the path matches, for the Help kind (not a link) |
| `branch` | OB-A4, OB-GO2, OB-GO4, OB-RS5 (branch rule) | `{line, arm, arms}` on a path entry: the alternative is arm `arm` of the `arms` arms of the exhaustive `if`/`else` or `switch` at `line` that picks the call's URL or request; a placed or external alternative names SI-V19 ("may call: one of `arms`") |
| `helper` | OB-GO2 | the function or method a request is passed to instead of being sent where it is built (reason `request_passed_to_helper`) |
| `client_expression` | OB-GO2 | the receiver of the `Do` that sends a request when no row proves it a client (reason `client_not_read`: an oauth2 client, an interface) |
| `gateway_route` | OB-GO6 | `{row, route, pattern, strip_prefix, forwarded_prefix}`: the route a reverse proxy is mounted on (the gateway route of an inferred hop), its incoming prefix, the literal `http.StripPrefix` prefix or null, and the outgoing prefix |
| `declared_base` | SI-D, SI-D2, SI-D3 | the base key a `clients.external_bases`, `clients.example_bases` or `clients.service_bases` declaration names |
| `declared_env_base` | SI-D4 | `{expression, environment, value}` of the `clients.env_bases` declaration that names the call's base expression, whether or not it placed the call |
| `declared_service` | SI-D3 | the `clients.service_bases` value of the declared base: `compose:<service>`, `kubernetes:<namespace>/<name>` or `member:<repository>` |
| `declared_request_helper` | declarations | the declared request helper (`clients.request_helpers`) a call's URL is read through: on the helper's own request (status `wrapper`) and on each call it makes, with `request_helper_call_sites` on the helper's own request |
| `server_side` | OB-TS5 | the evidence that a TypeScript or JavaScript call runs in Node.js: `node_library`, `route_file`, `use_server` or `import_graph` |
| `segment_starts` | OB-A3 | on a path entry of status `external`: the text a part of the path starts with before a value that is not read (`/bot%s/send`), as `docs/extract/clients.md` describes it (Go and Rust; a TypeScript call has it with any status, a Python template holds the text itself) |
| `base_join` | OB-A11 | on a path entry whose base is not literal: how the client joins the path to it. One slash: `got.prefixUrl`, `ky.prefix`, `request.baseUrl`, `HttpClientRequest.prependUrl`, `axios.baseURL`, `httpx`, `net/url` (`url.JoinPath`), `httputil` (a reverse proxy's target). The path replaces the base's: `ky.baseUrl`, `urllib.parse.urljoin`, `url` (`Url::join`). Absent: text put side by side |

A call whose URL is a name bound in the arms of one if chain or literal
match (row OB-A9) has one path entry per arm (`conditional: true`, its own
`base`, `form`, `branch` naming the assignment, and `service_identity`) and
`may_call_one_of` with their count; each linked arm's entry carries the
branch assumption SI-V19 in `branch_assumes`. Every path entry records its
`form` (the OB-A form), and a placed or linked one its `assumes` and
`confidence`.

External system records: node kind `external_system` (level 1, one node per
public host a repository's calls target, shown as an architecture box, in
the API view and over MCP) and edge kind `calls_external` from the call to
it (`provenance: fact` for SI-E1, `inferred` with the row's assumptions for
SI-E2). A class that hands its base class the address is a source of such an edge too
(row SO-26 of [security-overview.md](security-overview.md)). Both are additive kinds under contract v1.

## Claim contract

Every form maps to one row of the tables below; every form no row lists
goes to the single default row OB-U, which claims nothing. The `version`
column says whether the first version implements the row (`v1`) or a later
change does (`later`); a `later` row is fixed now so that its form never
falls to another row.

### URL arguments (OB-A)

What a URL argument means, in every language.

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-A1 | v1 | a string literal URL with scheme `http` or `https` and a host | `url:literal_absolute` | `origin` (scheme://host[:port]), path template from the path; `authority: literal`, `base: none` | credentials in the authority: the call keeps no origin and no path (`value_withheld`); query and fragment are dropped from the path as today (QM rows) |
| OB-A2 | v1 | a relative literal path on a client whose base a client row proves (OB-PY4, OB-PY5) | `url:relative_on_base` | the client's join of base and path (the join row of the library), then as OB-A1 or OB-A4 for the joined URL | a join the library does not define for this base shape: `base: unresolved` without `base_env` |
| OB-A3 | v1 | a template whose leading part is a literal origin (`f"https://x/..."`, `"https://x/{}".format(...)`, `fmt.Sprintf("https://x/%s", ...)`, `format!("https://x/{}", ...)`, `"https://x/" + v`) | `url:template_literal_origin` | origin literal, `authority: literal`, parameters become `{}` in the path | a parameter inside the authority: OB-A5 |
| OB-A4 | v1 | a template whose leading part is an environment read (OB-E rows), directly or through one module-level or function-local name assigned exactly once (or once in each arm of one if chain or match over literal cases, OB-A9) | `url:template_env_base` | `base: unresolved`, `base_expression`, `base_env: <VAR>`, `base_env_default` when written, the path after the base | the name assigned more than once otherwise, conditionally outside such arms, or in another module: OB-A7; the branch rule: a name stored by its declaration and then once directly in every arm of one exhaustive `if`/`else` chain or `switch` over literal cases (with `default`, no `fallthrough`), read after it, gives one alternative per arm (at most 8; attribute `branch`, SI-V19) |
| OB-A5 | v1 | an authority built from parts (`'http://{h}:8080/x'.format(h=H)`, `"http://" + host + ":8080/x"`) where each part is a literal or an OB-E read; in TypeScript and JavaScript only in a call row OB-TS5 proves server-side, for fetch, axios without a base, undici and npm request without `baseUrl`: the literal `http://` or `https://`, a host that is an OB-E5 read written directly or as the value of a module-level binding declared once and never written again (a `const`, or a `let` or `var` no assignment, update or destructuring names), then a literal starting the port (`:8080/`) or the path | `url:composed_authority` | `base: unresolved`, `authority: composed`, `authority_host` or `authority_host_env`, `authority_port` when literal, the path template (TypeScript: `base_env` the host's variable, `base_env_default` its default, placed by the SI rows with the host only) | any other part: OB-A6; a TypeScript browser call: the client call rows, unchanged |
| OB-A6 | v1 | a URL the bounded evaluator does not resolve to a template (a parameter, an attribute, a call result, a dynamic authority) | `url:not_resolved` | `status: dynamic`, template null, as a dynamic TypeScript call today; a whole URL that is a parameter of the enclosing function (a request passed to a helper) is `unplaced`, SI-6 `url_from_parameter` (developer decision 2026-12-13) | - |
| OB-A7 | v1 | a template whose leading part is any other expression (a configuration object such as `settings.API_URL`, `app.config[...]`, a parameter, an attribute) followed by a literal path | `url:template_other_base` | `base: unresolved`, `base_expression`, the path after it; no `base_env` | - |
| OB-A8 | v1 | `urllib.parse.urljoin(base, ref)` with `ref` a literal (or a name bound once to one) and `base` a literal or an OB-E read | `url:urljoin` | a literal base: CPython's join (checked by the urljoin oracle); an environment base and a reference starting with one `/`: as OB-A4 with the base's path replaced by the reference | another reference with an environment base, a query or fragment: OB-A6 |
| OB-A9 | v1 | a name the URL reads that is bound only by one assignment in each of several arms of one `if`/`elif`/`else` chain or of one `match` whose cases are literal patterns or `_` (developer decision 2026-12-13) | `url:branches` | one alternative per arm, each read as its own URL ("may call: one of N"); a placed and linked arm is inferred under SI-V19 at that set's evidence band, with the arm's identity assumptions | an arm whose value is not read stays unplaced or dynamic on its own |
| OB-A10 | v1 | the path the client sends (the TS-O and RS-O raw request lines, and the T119 wire checks of Go net/http 1.27 and Python requests 2.34, httpx 0.28, aiohttp 3.14 and urllib): every client keeps `//` in the path as written; fetch, undici, node-fetch, axios, got, ky, requests, httpx, aiohttp and reqwest remove `.` and `..` segments before sending, Go net/http, urllib, ureq and hyper send them as written | `path:dots_resolved`, `path:dots_sent`, `path:double_slash` | the path template is the path sent: dot segments removed for a library that removes them (only when no parameter comes before them and no `..` climbs above the template's first segment), `//` kept; a path still holding `//` or a dot segment (also percent-encoded) is never matched against routes, also not as a suggested target: `unplaced`, reason `path_double_slash` or `path_dot_segment`, listed on Couldn't read (the server's own handling of `//` and dots decides the route, and the index does not read it) | - |
| OB-A11 | v1 | the path sent for a base read from configuration (its own path `B`) and a call path `P` that starts with `/`, checked by what the real clients send (`testdata/base-joins.jsonl`) | `base_join:text`, `base_join:got.prefixUrl`, `base_join:ky.prefix`, `base_join:request.baseUrl`, `base_join:HttpClientRequest.prependUrl`, `base_join:axios.baseURL`, `base_join:httpx`, `base_join:net/url`, `base_join:httputil`, `base_join:ky.baseUrl`, `base_join:urllib.parse.urljoin`, `base_join:url` | text side by side (concatenation, f-string, `format`, `fmt.Sprintf`, `format!`, template literal; no attribute): `B` + `P`, so a `B` ending in `/` sends `//` and row OB-A10 leaves the call `unplaced`; the first seven libraries (attribute `base_join`): one slash between the two; the last three: `P` replaces `B` | a base whose value is not read: the rows as before, no statement about its slash; a value declared in `graphvein.yaml` (`clients.env_bases`) is read without its final slash; a gateway that receives `//` or a dot segment is not followed (`gateway_not_read`, rows NG-9, EV-U, TR-U) |

Configuration objects (`pydantic` `BaseSettings` fields, Flask
`app.config`, Go flags and struct fields) are not read: their calls are
OB-A7, and only a declaration places them (SI-4).

### Environment reads (OB-E)

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-E1 | v1 | Python `os.environ["X"]`, `os.environ.get("X"[, d])`, `os.getenv("X"[, d])` with `os` resolved to the standard module, `X` a string literal, `d` a string literal | `env:os.environ[]`, `env:os.environ.get`, `env:os.getenv` | environment read `X`, default `d` | a name that is not a literal, `environ` or `getenv` rebound: not an environment read (OB-A6 or OB-A7); a default with credentials, a query or a fragment: read without default, `value_withheld` if the identity would need it |
| OB-E2 | v1 | Python `a or b` and `a if c else b` where `a` is an OB-E1 read | `env:or`, `env:conditional` | environment read of `a`, default `b` when `b` is a string literal | any other operator or operand: OB-A7 |
| OB-E3 | v1 | Go `os.Getenv("X")`, the value of `os.LookupEnv("X")`, `os` resolved to the standard package | `env:os.Getenv`, `env:os.LookupEnv` | environment read `X`, no default; a following `if v == "" { v = "lit" }` on the same local in the same function gives the default | any other flow: no default |
| OB-E4 | v1 | Rust `std::env::var("X")` (`std` proven by the module resolver; with `.unwrap_or(d)`, `.unwrap_or_else(\|_\| d)`, `.unwrap()`, `.expect(..)`, `?`, `.unwrap_or_default()`) and `env!("X")`, `X` a string literal, `d` a literal or a constant written with one of the pass-throughs of OB-RS5 | `env:std::env::var`, `env:env!` | environment read `X`, default `d` when written (`.unwrap_or_default()` gives none) | `dotenvy` and configuration crates: OB-U (OB-A7); a default with credentials, a query or a fragment: read without default |
| OB-E5 | v1 | TypeScript `process.env.X` and `process.env["X"]` (read today), and either with `\|\|` or `??` and a string literal default, as the leading piece of the URL or a client's base, in a call row OB-TS5 proves server-side | `env:process.env`, `env:process.env\|\|` | environment read `X`, default `d` (the attributes `base_env` and `base_env_default`); a default the client call rows leave dynamic (row CP-5 admits only an empty or loopback fallback) is read from the URL text `` `${process.env.X \|\| "d"}/path` `` or `(process.env.X \|\| "d") + "/path"` | `import.meta.env` and any other spelling: OB-A7 (`base_not_read`); a default the classifier withholds is never stored |

### Python clients (OB-PY)

A name proves a library only when the Python resolver (ADR 0069) resolves
it to the external package (imported, not shadowed by a scanned module),
never by a receiver's name. `<verb>` is one of `get`, `post`, `put`,
`patch`, `delete`, `head`, `options`. The method comes from the verb, or
from a literal or constant method argument normalised as CP-2; a method
that is not literal keeps the call with a dynamic method and its path.

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-PY1 | v1 | `requests.<verb>(url, ...)` and `requests.request(method, url, ...)`, the URL positional or `url=` | `library:requests`, `call:requests.<verb>`, `call:requests.request` | one `client_call`, `library: requests` | - |
| OB-PY2 | v1 | a `requests.Session()` bound by `with ... as s`, by one local or module assignment, or by `self.s = ...` in `__init__` only, then `s.<verb>(url)` or `s.request(method, url)` | `call:requests.Session` | as OB-PY1 (a requests session has no base) | the name bound more than once or reassigned: OB-U |
| OB-PY3 | v1 | `httpx.<verb>(url)`, `httpx.request(method, url)`, `httpx.stream(method, url)` | `library:httpx`, `call:httpx.<verb>`, `call:httpx.request`, `call:httpx.stream` | as OB-PY1, `library: httpx` | - |
| OB-PY4 | v1 | `httpx.Client(...)` or `httpx.AsyncClient(...)` bound as in OB-PY2, then `c.<verb>`, `c.request` or `c.stream`; `base_url=` a literal or an OB-E read | `call:httpx.Client`, `call:httpx.AsyncClient`, `join:httpx` | the URL is httpx's merge of `base_url` and the request URL (an absolute request URL replaces the base; a relative one is appended to the base path with one slash), checked by the httpx oracle; `library: httpx` | `base_url` of another form: `base: unresolved` (OB-A7); a client passed as a parameter: OB-U; a client with `transport=` or `app=` (an in-process test client, the reserved family OB-PY8): no call |
| OB-PY5 | v1 | `aiohttp.ClientSession()` bound as in OB-PY2 or by `async with ... as s`, then `s.<verb>(url)` or `s.request(method, url)` | `library:aiohttp`, `call:aiohttp.ClientSession`, `join:aiohttp` | as OB-PY1, `library: aiohttp`, for an absolute URL on a session without `base_url` | a session with `base_url`: its join depends on the aiohttp version and is not read (no aiohttp oracle yet): a relative URL is `base: unresolved` (SI-6 `base_not_read`), an absolute one OB-A6 |
| OB-PY6 | v1 | `urllib.request.urlopen(url[, data])` and `urlopen(Request(url[, data], method=m))` | `library:urllib`, `call:urllib.request.urlopen`, `call:urllib.request.Request` | as OB-PY1, `library: urllib`; the method is `m` when literal, else POST when `data` is given and not `None`, else GET | a method that is not literal: `DYNAMIC` |
| OB-PY7 | v1 | a function that forwards a path parameter into one OB-PY1 to OB-PY4 request as `base + p`, `f"{base}{p}"` or the client URL, never writing it, up to three levels | `call:wrapper` | a wrapper: the inner site gets `status: wrapper` and each invocation becomes a call, as the TypeScript wrapper rules (PW-C1) | the parameter written, or more levels: the inner site stays a call (OB-A6) |
| OB-PY9 | v1 | a request call of an HTTP client library Graphvein does not read: a module function (`<verb>`, `request`, `fetch`, `urlopen`) of urllib3, httplib2, `tornado.httpclient`, treq, grequests, niquests or `http.client`, or that method on a client one of their constructors builds (bound as in OB-PY2) (developer decision 2026-12-13) | `call:unread_library` | one `client_call` with the library's name, status `unplaced`, reason `library_not_read`, so the Help kind can ask about it; its URL is not read | - |

### Go clients (OB-GO)

A name proves a package only when it is the name of an import of the file
whose path is the standard package's (`net/http`, `net/http/httputil`,
`net/url`, `os`, `fmt`) and no path of the file's module, and no local of
the function declares the same name where it is written (go/ast block
scoping); a dot import, or a name two imports bind, proves nothing. A
receiver is an `*http.Client` (or `http.Client`) only by its static type:
a declared type, a composite literal, `new(http.Client)`,
`http.DefaultClient`, a function of the module whose one result is declared
so, or a field of a struct type of the module (the method's receiver, a
parameter) declared so; a static type holds for every later store, so only
the declaration is read. `<verb>` is one of `Get`, `Head`, `Post`,
`PostForm`. Test files (`_test.go`) are not read.

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-GO1 | v1 | `http.<verb>(url, ...)` | `library:net/http`, `call:http.<verb>` | one `client_call`, `library: net/http`, `language: go`, method from the function (`PostForm` is POST) | - |
| OB-GO2 | v1 | `req, err := http.NewRequest(m, url, body)` or `http.NewRequestWithContext(ctx, m, url, body)`, `req` a local stored only there and never addressed, sent in the same function by `x.Do(req)` with `x` an `*http.Client` value | `call:http.NewRequest`, `call:http.NewRequestWithContext`, `call:Client.Do` | one call at the `NewRequest` site; the method from `http.MethodX`, a literal or a constant (an empty method is GET); any other method keeps the call with a dynamic method and its path | the request not stored to one local (`request_not_stored`), stored again (`request_reassigned`, except a request built once in every arm of one exhaustive `if`/`else` or `switch` over literal cases and sent after it: one call per arm, attribute `branch`, SI-V19), not sent (`request_not_sent`) or sent inside the branch statement: OB-U; passed to a function or method of the module instead (`helper`) or sent by a receiver not proven (`client_expression`): an unplaced call (reasons `request_passed_to_helper`, `client_not_read`), never resolved or linked, so that the Help panel can ask which client sends it |
| OB-GO3 | v1 | `c.<verb>(url, ...)` with `c` an `*http.Client` value | `call:Client.<verb>`, `type:http.Client` | as OB-GO1 | a receiver type not proven: OB-U |
| OB-GO4 | v1 | the URL argument: a literal, `+`, a constant of the package or of a module package, a local stored once, a package-level var stored only by its declaration (every Go file of its folder read, tests apart: one that Git or a rule ignores may set it), a local whose declaration writes scheme and host up to the `/` behind them and whose every other store puts text behind its value (`u += e`, `u = u + e`), `String()` of a `url.URL{Scheme: ..., Host: ...}` literal with both written out, in place or in a local stored once, `fmt.Sprintf` with a literal format whose verbs are `%s`, `%v` and `%d`, `url.JoinPath(base, elem...)` stored as `u, err := ...` | `format:fmt.Sprintf`, `format:+=`, `format:url.URL.String`, `join:net/url` | the OB-A rows: `%s` and `%v` give the argument's value, `%d` and any value not read give `{}` in the path; `url.JoinPath` joins as net/url does (the standard library joins a literal base; elements below an unread base are joined as JoinPath joins them, checked by the net/url oracle); text put behind a local, and a `Path` that is stored again, is not written out from its start or would be escaped, give one `{}` at the end of the path, on a public host only (behind a `?` the path is known, on any host) | a host that text may still be added to (`u := "https://api"; u += d`), another store, `Host`, `Scheme` or `Opaque` stored later, the local's address taken, copied or handed to a function: OB-A6; another verb, a flag, a width, an argument index, `%%` aside: OB-A6; an element with a `.` or `..` segment below an unread base: OB-A6; `url.Parse(...).ResolveReference`, `(*URL).JoinPath`: OB-A6 |
| OB-GO5 | v1 | a wrapper (T126): a method of a module struct whose one OB-GO2 request, sent in the method, is built from `u.String()` with `u := c.F.JoinPath(p)` stored once (only its query or fragment fields stored, never passed on; T126 review 2: never written through a pointer `*u = v`, its fields' addresses `&u.F` never taken, and never read as a whole value: copied, returned, sent or put in a literal) or `c.F.JoinPath(p).String()` written in place, `c` the receiver, `F` a field declared `*url.URL`, `p` a parameter the method never writes or addresses, and the method a method the rows read or another such parameter; a method that passes its own unwritten parameter as the path to a wrapper on its receiver (and a method or forwarded method parameter), up to three levels; invoked as `c.M(..)` on the receiver of a method of the same type in the same file | `call:go_wrapper` | the wrapper's own request: status `wrapper` (no template); each invocation whose path argument is not forwarded: one `client_call` at the invocation, attribute `wrapper` (the method invoked), method from the wrapper or the argument, `url_expression` `c.F.JoinPath(<arg>)`, the path the argument gives (OB-A rows) joined below the base as net/url joins it (checked by the net/url oracle on synthetic bases), the base row OB-A7 (`base: unresolved`, `base_expression` `c.F`, never placed by its path) | the parameter written or addressed, a URL local stored again, passed on or with a path field stored, a field of another type, a request not sent in the method, a call in a function literal, `ResolveReference`, string concatenation or `fmt.Sprintf` with the field, a wrapper and its invocations in different files, an invocation on a value other than the receiver: the inner site stays an OB-GO2 call (OB-A6); a joined path holding a `.` or `..` segment, or one net/url escapes or unescapes (a space, `?`, `#`, `%`): OB-A6 at the invocation |
| OB-GO6 | v1 | `p := httputil.NewSingleHostReverseProxy(t)` with `t, err := url.Parse(x)` stored once (`x` a literal `http`/`https` URL without query or fragment, or an environment read), `p` stored once and its `Director` and `Rewrite` never set, mounted in the same function by one `Handle(pattern, p)` or `Handle(pattern, http.StripPrefix(lit, p))` call that the Go route linker reads as a route | `library:net/http/httputil`, `call:httputil.NewSingleHostReverseProxy`, `join:httputil` | one `client_call` (method any) with `gateway_route`: the route is the gateway route of an inferred hop; the forwarded path is the target's path joined to the incoming path (after the literal prefix is stripped) with exactly one slash, as the library joins them (checked by the httputil oracle); the incoming path is never stripped otherwise | a `ReverseProxy` literal, another `Director` or `Rewrite`, a target not read, a mount not read or not one route, a prefix the pattern does not start with: OB-U (`proxy_*` forms) |

The forms OB-U counts for a Go file (rows OB-GO2 and OB-GO6, a dot import)
are listed per file in an info diagnostic `outbound_calls_unread`. resty,
`go-retryablehttp` and the other Go clients are OB-U (the census found no
resty call).

### Rust clients (OB-RS)

A path proves a crate only when the Rust module resolver (ADR 0016, import
mode, rows RS-I1 to RS-I5 of the Rust structural contract) resolves it to
that external crate: a dependency the package's `Cargo.toml` declares from
a registry or git (`reqwest`, `ureq`, `hyper`, `http`, `url`), or the
sysroot crate `std`, never a scanned library of the same name, never by a
receiver's name. A receiver is a `reqwest::Client`,
`reqwest::blocking::Client` or `ureq::Agent` only by its static type: a
parameter or `let` declared with that type path (`T`, `&T`, `&mut T`), a
`let` whose one value is a constructor of that type (`Client::new()`,
`Client::default()`, `Client::builder()...build()` or
`ClientBuilder::new()...build()` followed by `?`, `.unwrap()`, `.map_err(..)` or
`.expect(..)`; `ureq::agent()`, `Agent::new()`, `Agent::new_with_defaults()`,
`Agent::new_with_config(..)`, `AgentBuilder::new()...build()`), the same
constructor written in the chain, `.clone()` or `&` of such a value, or a
field of a struct of the workspace declared with that type path (`self.f`
in a method of the struct's inherent impl, or a field of a parameter
declared with the struct's type). A local stored more than once is not a
receiver. `<verb>` is one of `get`, `post`, `put`, `patch`, `delete`,
`head`. A request builder is sent when the chain it starts reaches
`.send()` (reqwest), `.call()` or a `.send*(..)` method (ureq), or when it
is stored, after builder methods only, to one local (`let mut req = c.get(u);`, then only
`req = req.m(..)` stores) and a chain rooted at that local reaches the send
in the same function. Code under `tests/`, `benches/` and `examples/` takes
the test scope rules as for every language.

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-RS1 | v1 | `reqwest::get(url)`, `reqwest::blocking::get(url)` | `library:reqwest`, `call:reqwest::get`, `call:reqwest::blocking::get` | one `client_call`, `library: reqwest`, `language: rust`, GET | - |
| OB-RS2 | v1 | `c.<verb>(url)` and `c.request(m, url)` with `c` a proven `reqwest::Client` or `reqwest::blocking::Client`, the builder sent | `call:reqwest::Client.<verb>`, `call:reqwest::Client.request`, `type:reqwest::Client`, `type:reqwest::blocking::Client` | one call at the verb, method from the verb; `m` a `Method::X` path (of reqwest, http or hyper) gives X; any other method keeps the call with a dynamic method and its path | a receiver not proven (`client_not_read` forms counted), a builder not sent (`builder_not_sent`), stored otherwise (`builder_reassigned`) or passed to `execute`: OB-U |
| OB-RS3 | v1 | `ureq::<verb>(url)`, `ureq::request(m, url)`, and `a.<verb>(url)`, `a.request(m, url)` with `a` a proven `ureq::Agent`, the request sent | `library:ureq`, `call:ureq::<verb>`, `call:ureq::request`, `call:ureq::Agent.<verb>`, `call:ureq::Agent.request`, `type:ureq::Agent` | one call, `library: ureq`, method from the verb or the literal method `m` | as OB-RS2 |
| OB-RS4 | v1 | `Request::builder()` of hyper or http, then `.uri(u)` with `u` a literal (or constant) absolute `http`/`https` URL, an optional `.method(m)`, ending in `.body(..)`, stored once to a local that the same function passes to a method named `request` or `send_request`, or written directly as the argument of such a method | `library:hyper`, `call:hyper::Request::builder` | one call at the builder, `library: hyper`; the method from `m` (`Method::X` or a literal), else GET (the builder's default); the receiver of `request` is not read | a URI that is not a literal absolute URL (`hyper_uri_not_literal`), a builder not sent (`builder_not_sent`), a second `.uri` or `.method`, or one after `.body` (`hyper_builder_not_read`): OB-U |
| OB-RS5 | v1 | the URL argument: a string literal (raw strings too), a `const` or `static` item initialized with a literal (resolved by the module resolver), a local bound once by a `let` without `mut`, `format!` (and `&format!`) with `{}`, `{0}`, `{name}`, a named argument or an inline captured name, `concat!` of literals, `a + b` (`String + &str`), and the pass-throughs `.to_string()`, `.to_owned()`, `.into()`, `.as_str()`, `.as_ref()`, `.clone()`, `String::from(x)`, `&x` | `format:format!`, `format:concat!` | the OB-A rows: a format argument whose value is read gives its text, any other gives `{}` in the path; a literal URL's `.` and `..` path segments are removed as the url crate parses them (reqwest), a literal URL with such segments is not read for ureq and hyper | a format spec (`{:?}`, `{:>8}`, ...), a positional index out of range, `concat!` of anything but literals: OB-A6; a local stored more than once, a `mut` local, a parameter or a field is not followed: its name is the base expression (OB-A7) or the URL is OB-A6 |
| OB-RS6 | v1 | `Url::parse(x)` of the url crate (or `reqwest::Url`), with `?`, `.unwrap()` or `.expect(..)`, then `.join(r)` with `r` a literal, the result passed as the URL (or `.as_str()` of it) | `join:url` | `x` a literal absolute `http`/`https` URL: the url crate's join (WHATWG URL Standard: a reference starting with `/` replaces the path, a relative one replaces the base path after its last `/`, `.` and `..` segments removed), checked by the url oracle; `x` an environment read and `r` starting with one `/`: as OB-A4 with the base's path replaced by `r` | a reference with a scheme, `//`, `\`, a `%2e` segment, white space, `{`, `}` or a non-ASCII character, a relative reference below an environment base: OB-A6 |
| OB-RS7 | later | a method of a crate's own client struct that forwards a path parameter into one OB-RS2 or OB-RS3 request (`format!("{}{}", self.base, path)`), and reqwest-middleware's `ClientWithMiddleware` | `call:rust_wrapper` | a wrapper whose invocations are the calls, as OB-PY7 | - |

The forms OB-U counts for a Rust file (rows OB-RS2 to OB-RS4) are listed
per file in an info diagnostic `outbound_calls_unread`, as for Go. awc,
surf, isahc, reqwest-middleware and generated clients are OB-U.

### TypeScript server-side clients (OB-TS)

A name proves a library only when the shared TypeScript resolver resolves
it to the external package (an import or `require` of it, not shadowed by a
scanned module), never by a receiver's name. `<verb>` is one of `get`,
`post`, `put`, `patch`, `delete`, `head`. The joins are those the real
packages give, measured on the TS-O truth tables (got 16.2.0, ky 2.2.0,
undici 8.14.0, node-fetch 3.3.2, axios 1.21.1, Node.js 26.13.1;
`TestNodeClientJoinOracle` checks every case the reader can express).
Rows OB-TS1 to OB-TS4, OB-TS6 and OB-TS7 give a `client_call` in any file; OB-TS5 says which
calls are server-side and so decided by the SI rows.

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-TS1 | v1 | `got(url[, options])`, `got.<verb>(url[, options])`, and both on an instance of `got.extend(options)` (chains of extend merge, the call's options last); `require("got").default` is the default export as `import got from "got"` is, for ky and node-fetch too | `library:got`, `call:got`, `call:got.<verb>`, `call:got.extend`, `join:got.prefixUrl` | one `client_call`, `library: got`, method from the verb or `options.method`; an absolute URL bypasses `prefixUrl` (TG-04); a relative URL without a leading slash joins `prefixUrl` with one slash (TG-01, TG-02, TG-10) | a leading slash (TG-03, TG-09), a relative URL without `prefixUrl`, `allowAbsoluteUrls` with an absolute URL (TG-05), a prefix with a query or not absolute (TG-11), options that are not a literal object: no request is read (`dynamic`) |
| OB-TS2 | v1 | `ky(url[, options])`, `ky.<verb>(url[, options])`, and both on an instance of `ky.create(options)` or `ky.extend(options)`, with the nearest `package.json` declaring ky in a major-2 range | `library:ky`, `call:ky`, `call:ky.<verb>`, `call:ky.create`, `join:ky.prefix`, `join:ky.baseUrl` | one `client_call`, `library: ky`; `prefix` joins with one slash at the boundary (TK-04 to TK-06), then `baseUrl` resolves the result by the URL standard (a rooted input replaces the base's path, TK-02, TK-08; a relative one replaces its last segment, TK-01, TK-03); an absolute URL bypasses `baseUrl` (TK-07) | `prefixUrl` (ky 2 throws, TK-09); a base option when ky's major version is not proven 2: `base: unresolved`, `base_not_read`; an unresolved `baseUrl` with an input that is not rooted, dot segments or a network-path input: `dynamic` |
| OB-TS3 | v1 | undici `request(url[, options])` and `fetch(url[, init])` (named imports or a namespace) | `library:undici`, `call:undici.request`, `call:undici.fetch` | one `client_call`, `library: undici`; `request` takes `options.method`, `fetch` the fetch init rules | a `path` or `origin` option (it replaces the URL's, TU-03): `dynamic`; `Pool` and `Client` requests: OB-U |
| OB-TS4 | v1 | the default export of node-fetch called as `fetch(url[, init])` | `library:node-fetch`, `call:node-fetch` | one `client_call`, `library: node-fetch`, the fetch init rules | - |
| OB-TS5 | v1 | which TypeScript and JavaScript calls are server-side: a call of a Node-only library (got, undici, node-fetch, request), a call in a file that registers a server route (a `route` node in the same file: Express, Next.js route handlers and the other route readers), a call in a module whose prologue holds `'use server'` (and not `'use client'`), or a call in a file proven server-side through the import graph: a chain of value imports and re-exports the TypeScript resolver resolves to repository files (`import type` and type-only specifiers, which the compiler erases, are not followed; `require()` and dynamic `import()` with a literal specifier are followed; computed specifiers and unresolved modules are not) leads to it from a server root (a file that registers a server route, or a Node.js entry a `package.json` `bin` names), and no such chain leads to it from a browser root (a module whose prologue holds `'use client'`, a `.tsx` or `.jsx` file, a file importing react, react-dom, preact, vue, svelte, solid-js, `@angular/*` or jquery) | `side:node_library`, `side:route_file`, `side:use_server`, `side:import_graph` | attribute `server_side`, `language`; the call's alternatives are decided by the SI rows as a Python call's (a literal origin: SI-1, SI-16, SI-14, SI-15, SI-E1; an OB-E5 base; a relative URL with no base: SI-6 `relative_url_without_base`, Node.js clients refuse it); a placed call is linked by PL-L8 only, its `calls_route` links of the client call rows are dropped; the URL text is masked as `outbound.MaskURLText` masks it | any other call (browser code, a file a browser root may load, a file no server root's value imports reach, a wrapper's inner site, committed bundler output, a declared wrapper's invocation, a documentation folder, a `clients.base_paths` base, Angular, hey-api, Orval and SWR calls): not server-side, the client call rows apply unchanged |
| OB-TS6 | v1 | npm request (2.88, read from its `index.js` and `request.js`): `request(uri[, options][, callback])`, `request(options[, callback])` with the URI in `uri` (else `url`), the verb functions `request.get`, `.head`, `.post`, `.put`, `.patch`, `.del`, `.delete`, and all of them on a function `request.defaults(options)` returns (options merge, the call's last) | `library:request`, `call:request`, `call:request.<verb>`, `call:request.defaults`, `join:request.baseUrl` | one `client_call`, `library: request`; method from the verb, else the options' literal `method`, else GET; a first-argument URI is never replaced by an options `uri`; with `baseUrl` the URI must be a path and the two are joined with exactly one slash (an empty URI is the base); a `baseUrl` that is not literal is the base (`base_join: request.baseUrl`); request runs only in Node.js (side `node_library`) | an absolute or `//` URI with `baseUrl` (request emits an error): `dynamic`; an options object that is not a literal object: its keys are not read (`dynamic`) |
| OB-TS7 | v1 | Effect's HTTP client (`@effect/platform`, `effect/unstable/http`, `effect/http`), read by the rows EH-Q1 to EH-U of [effect-http](effect-http.md): `HttpClientRequest.get(url)` and the other verbs, and the verbs of a client; the base a client puts before every address is the call's base | `library:effect`, `call:HttpClientRequest.<verb>`, `call:HttpClient.<verb>`, `join:HttpClientRequest.prependUrl` | a `client_call` in any file; OB-TS5 says which are server-side | a step that writes the address in its own way: the address is not read |

### Default row

| id | version | form | forms | claim | refusal / unknown |
|---|---|---|---|---|---|
| OB-U | v1 | anything no row lists: another client library not listed in OB-PY9 (resty, `go-retryablehttp`, awc, surf, isahc, reqwest-middleware, superagent, `node:http` and undici `Pool` and `Client`), a client that is a parameter or is rebound, a request built and not sent | - | none: the call is counted as an unresolved external call, as before this contract | - |

### Service identity (SI)

Endpoints are today's (a project member, or a link scope of a member) plus
a **service folder**: the literal `build_context` of a stored
`deploy_service` (Compose), or the build folder of a Kubernetes Deployment's
image (SI-5), when it holds routes and no other service of the same files
builds from the same or an enclosing folder. Its routes are those whose
file lies under the folder. When several services share a build context,
the service's folder is the folder of its Dockerfile (after `.env`
interpolation of `dockerfile`), under SI-V7; when neither gives one folder
per service, the service has no folder and only a declaration places it.
The Compose files that apply to a caller are the file defining a service
whose build folder holds the caller's file, and its override pair.

A **public host** is a DNS name with at least two labels (letters, digits
and inner hyphens) whose last label is not `local`, `localhost`,
`internal`, `lan`, `home`, `svc` or `cluster.local`, or a global unicast IP
address; loopback, private, link-local and single-label hosts are never
public, nor are the placeholder and reserved names of RFC 2606, RFC 6761
and RFC 8375 (`example.com`, `example.net`, `example.org`, `home.arpa` and
their subdomains, names under `.test`, `.example`, `.invalid`) and the
documentation and shared address blocks (RFC 5737, RFC 3849, RFC 6598)
(developer decision 2026-12-13). `outbound.PublicHost` is the one
definition every language pass and the identity pass use.

A **local host** is a loopback host, `host.docker.internal`, a private IP
address, or a name ending in `.local` (not `cluster.local`) or `.lan`
(rows SI-14 and SI-15, developer decision 2026-12-13).

The rows are tried in table order; the first that applies decides. Every
link to a route is inferred (`calls_route`, `provenance: inferred`). The
confidence cell says where a link's confidence comes from: "evidence band"
(table "Inferred tier confidence", the lowest of the sets the link names),
"matcher tier" (today's matcher), "fact" (no assumption), or "-" (the row
links nothing).

| id | version | evidence | forms | endpoint | confidence | assumptions | refusal |
|---|---|---|---|---|---|---|---|
| SI-D | v1 | the call's base key (`base_env`, else the base expression, else its literal origin) is listed in graphvein.yaml's `clients.external_bases` and no SI row below places the call (it would be SI-6) | `identity:declared_external` | the external system the key names, declared by you: status `external`, `external_host` the key's host (an origin key) or the key itself, a `calls_external` edge to the `external_system` record of that host (the SI-E1 record of the same host) or of the key (`declared_base` set), `declared_base` on the call, assumption `user_declared_external_base` | declaration | - | - |
| SI-D2 | v1 | the call's base key is listed in graphvein.yaml's `clients.example_bases` (and not in `clients.external_bases`) and no SI row below places the call | `identity:declared_example` | a documentation example of the repository itself, declared by you: SI-7's in-repository rules for the same form, `declared_base` on the call, every link naming `user_declared_example_base` (confidence the lower of the matcher's and 0.9) | matcher tier | - | - |
| SI-D3 | v1 | the call's base key is listed in graphvein.yaml's `clients.service_bases` (and in neither `clients.external_bases` nor `clients.example_bases`) and no SI row below places the call | `identity:declared_service`, `reason:declared_member` | the project's own service declared by you: for `compose:<s>` the one folder the Compose service `s` builds from (in any Compose project of the repository; several folders: SI-6 `identity_ambiguous`), for `kubernetes:<ns>/<name>` the folder the Service's workload image joins to as for SI-16; the call is linked by PL-L8 inside the repository to that folder's routes; for a service whose folder only `services.folders` names, and for `named:<name>` (a free name given there), that folder, under `user_declared_service_folder`; for `member:<repository>` the call stays `unplaced` with reason `declared_member` and the project pass links it to that member's routes (PL-L9); `declared_base` and `declared_service` on the call, every link naming `user_declared_service_base` (0.9 at most) | declaration | user_declared_service_folder when `services.folders` gives the service's folder | a service the files do not hold: SI-6 `host_not_a_service`; a service without a folder: SI-6 `service_folder_unknown` |
| SI-D4 | v1 | the call's whole base expression (row OB-A4 or OB-A7, not a composed authority) is a `clients.env_bases` declaration whose used value is an http(s) URL with a host (no user information, query or fragment), no base key declaration of SI-D to SI-D3 names the call, and no SI row below places it | `identity:declared_value` | the value's host and port placed as a literal origin of the caller's file is by the rows below (Compose and Kubernetes names, a gateway hop, SI-14 and SI-15 for a local host, an external host), the value's path joined before the call's path; a placed call is linked by PL-L8 only to that endpoint's routes, never by its path alone; an external host is an `external_system` record with an inferred `calls_external` edge; `declared_env_base` on the call, every record naming `user_declared_env_base` first, then the sets of the row that placed the host (0.9 at most). A value without a host (a path) places no server-side call: the call keeps its own row and reason, with `declared_env_base` naming the declaration (Help: "declared but not placed") | declaration | `user_declared_env_base` and the placing row's sets | a host the rows below leave unplaced: the call stays `unplaced` with that row's reason (for example `local_port_not_unique`, `localhost_in_container`) |
| SI-D5 | v1 | the host and port the call goes to are an address of a `services.folders` entry of graphvein.yaml, compared as host and port only: a literal origin (OB-A1, OB-A3), the value or the default the rows below read for a variable, or the upstream of a gateway's matched route (SI-G1, SI-G2, SI-G3, SI-G5); no address without a port (an `http` base without one is port 80, `https` 443); no other row places the call on a service, and no declaration of SI-D to SI-D4 answers the call's base | `identity:declared_address` | the folders of the declared service, less the folders of other services inside them (rows RS-11 and RS-16 of [route services](route-services.md)); the call is linked by PL-L8 to their routes, by method and path; the attribute `address` names the address, `address_from` the gateway that sends the request there; the public host of a call that would be SI-E1 or SI-E2 only when a deployment file of the repository names that host. Which calls go there follows from who sends them: section "Who an address reaches" | evidence band | user_declared_service_address (SI-V3 for a default, SI-V4 for a Compose value, SI-V5 for a Kubernetes value, SI-V8 when the value comes from `.env`, SI-V10 for a local file, SI-V11 for an env file, SI-V13 for a template, SI-V14 for a Dockerfile value, SI-V15 for a bare Kubernetes Service name, SI-V16 for `<SVC>_SERVICE_HOST`, SI-V19 when an if or a switch over literal cases picks the URL) | an address of another service whose folder is known (Compose, Kubernetes, or declared by you), a host that is the name of another entry, of a gateway, a port the file of the host's service leaves out (section "Who an address reaches"), a port of this machine that belongs to another service, a placeholder host, a public host no deployment file names, a declared folder whose service is not known (RS-13), a value whose host is not kept (`names_no_service`), a Kubernetes value that names no Service of the manifests: the call keeps the row and reason it has without the declaration |
| SI-G1 | v1 | the host, identified by a later SI row, names an nginx gateway service whose configuration the audited nginx rules read (the files its Dockerfile copies and its Compose bind mounts put under `/etc/nginx`, the image's own `nginx.conf` and `conf.d/default.conf` where nothing replaces them, `include` resolved, `templates/*.template` rendered by the image's template step, or prepared by an entrypoint script of the closed forms EP of `docs/extract/service-identity.md`): `server` selection by port and Host (exact, wildcard, regular expression, default server), `location` selection in nginx's matching order (exact `=`, the trailing-slash redirect, longest prefix, `^~`), and `proxy_pass` to a literal host or an `upstream` group with or without a URI part (the replaced prefix) | `gateway:nginx` | the service the matched location passes to, placed by SI-1 on the gateway's Compose files, with the path nginx sends it | evidence band | SI-V9 (SI-V20 when the configuration is rendered from a template, SI-V22 when the location runs a login check, SI-V19 when an if or a switch over literal cases picks the URL; and the sets of the row that identified the gateway and of the upstream's placement) | a form the audit does not read in the selected server or location (`rewrite`, `if`, server-level `return`, regular expression or predicate locations, nested locations, variables in `proxy_pass`, a replaced URI holding `//`, `include` of a file not read, a path that is not normalised, a custom entrypoint or command, a mount outside the repository, a config, secret or tmpfs mount over `/etc/nginx`, `volumes_from`), a directive beside `proxy_pass` or around it that may answer, refuse or change the request (NG-18: `return`, `deny`, `limit_except`, `try_files`, `internal`, `proxy_method`, `proxy_cache` and any outside the closed list), a login check of another form than NG-19 (a variable in it, `satisfy any`, an `auth_request` path no location answers), an upstream group of several services, a route nginx answers itself (static files, `return`, the 301 redirect, 404): SI-G4 with the form named |
| SI-G2 | v1 | as SI-G1 for a Traefik gateway, through the routers of the Docker provider (container labels of the Compose services, after Compose interpolation; `deploy.labels` only with the Swarm provider) and of the file provider (YAML files the gateway mounts) as the static configuration in its command enables them: `Path`, `PathPrefix`, `Host` rules with `&&`, `\|\|` and parentheses, priorities (rule length or the `priority` label), entry points by port, the `stripPrefix`, `addPrefix` and `replacePath` middlewares in order, services with a `loadbalancer.server.port` label or one server URL | `gateway:traefik` | the service of the matched router, with the path after its middlewares | evidence band | SI-V9 (SI-V20 when the configuration is rendered from a template, SI-V19 when an if or a switch over literal cases picks the URL; and the sets of the row that identified the gateway and of the upstream's placement) | a rule matcher, negation, middleware, provider or service form the audit does not read (`PathRegexp`, `HostRegexp`, `Header`, `Method`, `!`, `ruleSyntax`, `stripPrefixRegex`, `replacePathRegex`, a service port the labels do not give, another provider, TCP routers, a static configuration file), a router of equal priority, a redirect middleware (it answers): SI-G4 with the form named |
| SI-G3 | v1 | as SI-G1 for an Envoy gateway with a static bootstrap configuration (the file its command loads, copied or mounted, or rendered by an `envsubst` step of its Dockerfile entrypoint from values of its Compose environment): the listener on the call's port, virtual host by domain order, the first route whose `prefix`, `path` or `path_separated_prefix` match (with `case_sensitive`) takes the path, `prefix_rewrite`, and a static cluster's endpoint addresses | `gateway:envoy` | the service of the matched cluster, with the rewritten path | evidence band | SI-V9 (SI-V20 when the configuration is rendered from a template, SI-V19 when an if or a switch over literal cases picks the URL; and the sets of the row that identified the gateway and of the upstream's placement) | dynamic configuration (xDS, RDS, file-based `dynamic_resources`), an HTTP filter that can reroute, several filter chains, a match or rewrite the audit does not read (`safe_regex`, header and query conditions, `regex_rewrite`, `cluster_header`, `weighted_clusters`, a rewrite to `//`), a cluster with an endpoint not read, a redirect or direct response (it answers): SI-G4 with the form named |
| SI-G5 | v1 | a literal origin host (no Compose service, no Kubernetes Service) that the host rule of a Kubernetes Ingress (`networking.k8s.io/v1`) of the plain manifests names (an exact name, or `*.d` for one more label): the call reaches the cluster's Ingress controller on the scheme's port; the paths of every Ingress naming the host by the API's own matching (`Exact`, `Prefix` element by element with a trailing slash ignored, the longest path first, `Exact` before `Prefix` for the same path), whatever the controller. No outside oracle (the controller image could not be pulled): the fixture is the examples table of the Kubernetes Ingress page; the hop stays inferred | `gateway:ingress` | the backend Service (`service.name`, `port.number`), placed as a literal Service host of the Ingress's namespace (SI-16: selector, workload, image, folder), with the path unchanged | evidence band | SI-V9 (SI-V19 when an if or a switch over literal cases picks the URL; and the sets of the upstream's placement) | `pathType: ImplementationSpecific`, a controller annotation that can rewrite, redirect or split (`nginx.ingress.kubernetes.io/rewrite-target`, regex, snippets, canary, Traefik middlewares, ALB actions: no controller is audited), an Ingress with only a `defaultBackend`, a path that no rule matches (the default backend is not followed), a named port or resource backend, Ingress objects of different classes, another port, an API version other than v1, Helm templates (SI-11): SI-G4 with the form named |
| SI-G4 | v1 | the host names a gateway service (image nginx, envoy, traefik, haproxy, caddy or httpd, or an official image of those) or a host rule of a Kubernetes Ingress whose routing no audited form of SI-G1 to SI-G3 reads | `reason:gateway_not_read` | none: `unplaced`, listed on Couldn't read as "gateway: this routing form is not read", naming the gateway and the form (`service_identity.gateway_form`); haproxy and caddy, which no audit reads, always | - | - | - |
| SI-P1 | v1 | a path-absolute request of a page (the AngularJS `$http` calls of `docs/extract/angularjs-http.md`) whose script and page exactly one Compose nginx service serves as committed and publishes (rows NG-S and EP of `docs/extract/service-identity.md`) | `identity:page_gateway`, `reason:page_server_not_read`, `reason:page_requests_changed` | that gateway service, followed by SI-G1 with the request's path | evidence band | SI-V21 | no page and server proven, several servers, or another gateway in front of the page's: `page_server_not_read`; code of the page that can change its requests: `page_requests_changed`; a route SI-G1 does not read: SI-G4 |
| SI-1 | v1 | a literal origin host `H` (not loopback), and in the Compose files that apply to the caller exactly one service named `H` with a service folder | `identity:compose_host` | that endpoint | evidence band | SI-V1 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | a Compose project of those files whose service folders hold the caller's file in several services: SI-6 `caller_not_in_one_service`; projects that disagree: SI-6 `identity_ambiguous`; a URL port that is not one of the service's declared container ports: SI-6 `port_mismatch`; a service without a folder: SI-6 `service_folder_unknown` |
| SI-2 | v1 | the caller's file lies in exactly one service folder, and an environment read `X` (the whole base or the host) is set to a literal by that service's Compose `environment`, whose host names a service as in SI-1 | `identity:compose_environment` | that endpoint | evidence band | SI-V1, SI-V4 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | the caller's file in no service folder or in several: SI-6 `caller_not_in_one_service`; a value withheld: SI-6 `value_withheld` |
| SI-8 | v1 | as SI-2, the value a bare key, or an interpolation, resolved from the Compose folder's `.env` (compose-go lookup semantics, oracle) | `identity:compose_dotenv` | that endpoint | evidence band | SI-V1, SI-V4, SI-V8 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V19 when an if or a switch over literal cases picks the URL) | a key the `.env` file does not define, or an interpolation default that applies only when the shell sets nothing: SI-6 `dotenv_key_undefined` |
| SI-9 | v1 | as SI-2, the value from a committed file named by the caller's service's Compose `env_file` | `identity:env_file` | that endpoint | evidence band | SI-V1, SI-V11 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the value, the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | the file absent and no template for it: SI-6 `env_value_not_found` |
| SI-10 | v1 | as SI-2, SI-8 or SI-9, the value from a local file the repository does not commit (ignored by Git) | `identity:env_local` | that endpoint | evidence band | SI-V1, SI-V10 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the value, the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | - |
| SI-13 | v1 | the caller's file lies in exactly one service folder, its Compose files set no value for `X`, and the Dockerfile the service builds from sets `X` by `ENV` (final stage, or a stage it builds from) to a value naming a service as in SI-1 | `identity:dockerfile_env` | that endpoint | evidence band | SI-V1, SI-V14 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | an `ENV` value with variable substitution: SI-6 `value_withheld` |
| SI-12 | v1 | the caller's file lies in exactly one service folder, the files read leave `X` unknown because a required env file (or `.env`) is absent, and the one template of that file (`<file>.example`, `.sample`, `.template`, `.dist`) gives `X` a value naming a service as in SI-1 | `identity:env_example` | that endpoint | evidence band | SI-V1, SI-V13 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the value, the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | the template and the code default name different services: SI-6 `identity_ambiguous`; no template sets `X`: SI-6 `env_value_not_found` |
| SI-3 | v1 | the caller's file lies in exactly one service folder, an environment read `X` has a literal default naming a service as in SI-1, and no Compose `environment`, `env_file`, `.env`, Dockerfile `ENV` or template value of the caller's service sets `X` | `identity:env_default` | that endpoint | evidence band | SI-V1, SI-V3 (SI-V2 when the service declares no container port, SI-V7 when its folder is its Dockerfile's, SI-V8 when the port or the Dockerfile path comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | a loopback default (`localhost`, `127.0.0.1`, `0.0.0.0`, `[::1]`): SI-6 `loopback_host`; a required env file of the service unread: SI-6 `env_value_not_found` |
| SI-5 | v1 | Kubernetes plain manifests: an environment read `X` set by the caller's workload (`env` `value` literal with `$(VAR)` references, `valueFrom.configMapKeyRef` or `envFrom` to a ConfigMap `data` literal; every variant of the workload that sets `X` agrees), or `<SVC>_SERVICE_HOST` the workload does not set, to a host naming a Service of the caller's namespace (a bare name, or `S.ns`, `S.ns.svc`, `S.ns.svc.<domain>`) whose `selector` matches exactly one workload whose image builds from a service folder; the caller's workload is the one whose image builds from a folder holding the caller's file; an image builds from the folder of the one Compose service that builds it and names it with its `image` | `identity:kubernetes` | that endpoint | evidence band | SI-V5, SI-V17 (SI-V15 for a bare Service name, SI-V16 for `<SVC>_SERVICE_HOST`, SI-V7 when the folder is a Dockerfile's, SI-V8 when the Compose image or Dockerfile path of the join comes from `.env`, SI-V19 when an if or a switch over literal cases picks the URL) | a Service matching several workloads, variants that disagree: SI-6 `identity_ambiguous`; a Service without a selector, or whose workload's image no Compose service builds: SI-6 `service_folder_unknown`; a URL port that is not one of the Service's ports: SI-6 `port_mismatch`; Secrets: SI-6 `value_withheld`; `envFrom` a Secret, a ConfigMap the repository does not define, Kustomize overlays: SI-6 `env_value_not_found` |
| SI-16 | v1 | a literal origin host naming a Kubernetes Service (no Compose service of the files that apply has that name): a bare name in the caller's namespace (the namespace of the workloads that run the caller's file, else the one namespace with a Service of that name), or `S.ns`, `S.ns.svc`, `S.ns.svc.<domain>`, also as the value a Compose service gives a variable or as a code default; the Service, port, selector and image join as in SI-5 | `identity:kubernetes_host` | that endpoint | evidence band | SI-V17 (SI-V15 for a bare Service name, SI-V7 when the folder is a Dockerfile's, SI-V8 when the Compose image, the Dockerfile path of the join or the value comes from `.env`, SI-V3 for a default, SI-V4 for a Compose value, SI-V10 for a local file, SI-V11 for an env file, SI-V13 for a template, SI-V14 for a Dockerfile value, SI-V19 when an if or a switch over literal cases picks the URL) | as SI-5 (`identity_ambiguous`, `service_folder_unknown`, `port_mismatch`); a caller run by several workloads: SI-6 `caller_not_in_one_service`; `S.ns` when the manifest of a Service `S` writes no namespace: SI-6 `identity_ambiguous`, never an external system |
| SI-11 | v1 | as SI-5, the manifests rendered from a Helm chart's templates with the chart's committed `values.yaml`, where every template expression on the path from the value to the Service evaluates by the audited Helm functions | `identity:helm`, `reason:helm_not_evaluable` | that endpoint | evidence band | SI-V5, EA-7 | a template expression that does not evaluate (unaudited functions, `lookup`, values from outside the chart): `unplaced`, reason `helm_not_evaluable` |
| SI-4 | v1 | a `consumes` entry of the caller's member or scope that covers the call through `bases` (matching `base_env` or the base expression) or `origins`, including an entry "declared by you" through a suggested target | `identity:declared` | the declared provider, as PL-L2 to PL-L4 | matcher tier | the declaration (as today) | - |
| SI-7 | v1 | a call in a documentation folder (a path segment `docs` or `docs_src`, or a versioned documentation copy, row VD-1) whose base is OB-A4, or OB-A1 or OB-A3 with a host that is no public host, with no earlier identity (a public host is SI-E1) | `identity:documentation` | the repository itself, by today's in-repository rules for the same form (origin tier 0.7, suffix tier 0.6, the UP rows, VD-L1; an environment base is left out only as rows AB-1 and AB-3 of docs/extract/clients.md say: under `AB-V1` at its band, and not when the code's own default has a path); never across repositories | matcher tier | the in-repository rules' own (AB-V1, VD-L1 for a versioned copy) | - |
| SI-14 | v1 | a loopback host (literal, or the code default of an environment read no deployment value sets) and the caller's file in the folder of one Compose service without `network_mode: host`: the call stays in the caller's container; the URL port is a container port the service declares or the port of a listener of its folder (`service_listener`) | `identity:local_self` | the caller's own service | evidence band | SI-V1, SI-V18 (SI-V3 for a default, SI-V7 when its folder is its Dockerfile's, SI-V8 when the Dockerfile path comes from `.env`, SI-V10 or SI-V11 for a default an env file beside the code repeats, SI-V19 when an if or a switch over literal cases picks the URL) | another port: SI-6 `localhost_in_container`; the file in several service folders: SI-6 `caller_not_in_one_service` |
| SI-15 | v1 | a local host (literal, or a code default) outside the case of SI-14: the caller on a machine with no container (VM, bare metal, a development machine; no workload or bind mounting container runs it), or a container engine's name for its machine (`host.docker.internal`, `gateway.docker.internal`, `kubernetes.docker.internal`, `host.containers.internal`), a private address, a `.local` or `.lan` name from anywhere; exactly one service listens on the URL port of that machine: a Compose published port, a port of a `network_mode: host` service, or a `service_listener` of a folder no container builds (reading rows LP of [service-identity.md](../../extract/service-identity.md)) | `identity:local_listener` | the listening service's folder | evidence band | SI-V18 (SI-V3 for a default, or for a default that a setting repeats SI-V4 for a Compose value, SI-V8 when it comes from `.env`, SI-V10 for a local file, SI-V11 for an env file, SI-V13 for a template, SI-V14 for a Dockerfile value, SI-V19 when an if or a switch over literal cases picks the URL) | several services or none: SI-6 `local_port_not_unique`, with the candidate services as preset choices for the Help kind (`service_identity.candidates`); never public or external |
| SI-E1 | v1 | a literal origin whose host is a public host and names no service, gateway or Kubernetes Service of the files that apply (`S.ns` of a Service `S` whose manifest writes no namespace included) | `identity:external_literal` | the external system of that host: node `external_system`, edge `calls_external`, call status `external` | fact | - (SI-V19 when an if or a switch over literal cases picks the URL: the edge is then inferred at that set's band) | - |
| SI-E2 | v1 | a variable base whose value (from the evidence of SI-2, SI-8 to SI-10, SI-13, SI-12, SI-3, SI-5 or SI-11), or whose literal default when nothing sets the variable (section "When a code default is used"), is a URL or host whose host is a public host naming no project service | `identity:external_resolved` | as SI-E1, the edge inferred | evidence band | SI-V12 (SI-V8, SI-V10, SI-V11 or SI-V13 when the value comes from `.env`, a local file, an env file or a template, SI-V19 when an if or a switch over literal cases picks the URL) | - |
| SI-6 | v1 | anything else: the base is not resolved (a configuration object, a parameter, a host that is no public host and names no service, a placeholder or reserved documentation host (`placeholder_host`), an environment variable with no value found) | `reason:identity_ambiguous`, `reason:host_not_a_service`, `reason:service_folder_unknown`, `reason:loopback_host`, `reason:localhost_in_container`, `reason:local_port_not_unique`, `reason:placeholder_host`, `reason:url_from_parameter`, `reason:library_not_read`, `reason:caller_not_in_one_service`, `reason:env_value_not_found`, `reason:dotenv_key_undefined`, `reason:env_example_only`, `reason:port_mismatch`, `reason:value_withheld`, `reason:base_not_read`, `reason:request_passed_to_helper`, `reason:client_not_read`, `reason:relative_url_without_base`, `reason:path_double_slash`, `reason:path_dot_segment` | none: `unplaced` with the reason, listed on Couldn't read; if the path matches exactly one route in the project, that route is the call's `suggested_target` | - | - | - |

**When a code default is used.** `process.env.U || "http://user:8080"` names
`user:8080` only where nothing sets `U`. A caller in the folder of a Compose
service or of a workload's image has that service's environment (SI-3, SI-5),
then the env files beside its code: `.env`, `.env.local` and `.env.<mode>` (no
example, sample or template) of the nearest folder that has one, up to the
service's folder, without those its `.dockerignore` leaves out. For any other
caller (rows SI-15, SI-16, SI-E2 and SI-D5) everything that may run it is
asked: a Compose service without a known folder (its env file's template too),
a container whose image nothing here builds, the `ENV` of its application
folder's Dockerfile, the env files up to that folder (`folder_environment`), a
Helm chart that names the variable (SI-11; not one in another application's
folder), and a deployment that has the caller's folder's name and an
environment that is not fully read. None sets it: the default applies, under
SI-V3. All of them give the default's host, port and path: it applies, and the
assumption names the first of them (SI-V4, SI-V5, SI-V8, SI-V10, SI-V11,
SI-V13, SI-V14) instead of SI-V3. One gives another value or is not read: the
call stays unplaced, also when the default names a public host.

**Who an address reaches** (row SI-D5).

- A Compose name is read in the project of the caller. A project whose
  service of this name has other code, or states ports without this one, is
  left out; so is a caller of no known project while one project's service of
  this name has other code. An address reaches only the folders its entries
  name, never a folder a Compose file adds.
- A bare name of a `kubernetes:<namespace>/<name>` entry reaches callers whose
  workload runs in that namespace. A caller whose workload is not known is
  reached unless a Service of this name in another namespace runs another
  image, or one that is not known.
- A port is refused when every deployment file that has the host states ports
  and none is this one.
- `localhost`, `127.0.0.0/8`, `[::1]` and `0.0.0.0` are one host, written
  `localhost`. It means the machine the calling code runs on, so a call from
  code that runs in a container is left out: a file in the folder of a Compose
  service without `network_mode: host`, or in a folder declared as a Compose
  or Kubernetes service; a file a Kubernetes workload runs; a file under a
  bind mount. Such a container is one machine with the service only when it
  mounts both, alone in its project, and its `working_dir` is not inside one
  application of the mount. So are a test, and a
  file whose own service listens on the port.
- `host.docker.internal`, `gateway.docker.internal`,
  `kubernetes.docker.internal` and `host.containers.internal` mean the machine
  from inside a container too: no container caller is left out.
- A port of this machine belongs to the services that publish it, the
  `network_mode: host` services that declare it and the listeners of folders
  no container builds. Only others have it: the address is refused. So it is
  when the service publishes other ports only. SI-14 and SI-15 decide first.

With two endpoints serving the same path, the endpoint comes from this
table first, so a call's candidates are only that endpoint's routes.

### Inferred tier confidence

One row per inferred SI row (the family) and assumption set its links can
name (for the fact row SI-E1, only the branch set SI-V19, under which its
edge is inferred), and the branch row OB-A9 with SI-V19; a gateway hop and a resolved external host also take the
entries of the row that identified the host. Band and confidence follow from the
counts by the evidence band rule; a set starts unchecked, and an
adjudication changes only the counts. Adjudicated so far: 9 SI-5 links
of one public repository, each naming SI-V5, SI-V15 and SI-V17, all
right ("limited evidence: checked on 9 claims", the Wilson lower bound
0.70 capped at 0.6); and SI-D5's `user_declared_service_address`, limited
evidence too: 9 declared addresses in 2 public projects, whose 58 links are
all right and count as the 9 addresses they rest on. That holds for a link
that rests on the address alone, because the call spells it; beside any other
assumption the link has that one's band. No gateway, Kubernetes or env file
value was among them. Every other set is unchecked.

| row | set | adjudicated | wrong | band | confidence |
|---|---|---|---|---|---|
| SI-D3 | user_declared_service_folder | 0 | 0 | unchecked | 0.30 |
| SI-D5 | user_declared_service_address | 9 | 0 | limited | 0.60 |
| SI-D5 | SI-V3 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V4 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V5 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V13 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V14 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V15 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V16 | 0 | 0 | unchecked | 0.30 |
| SI-D5 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-G1 | SI-V9 | 0 | 0 | unchecked | 0.30 |
| SI-G1 | SI-V20 | 0 | 0 | unchecked | 0.30 |
| SI-G1 | SI-V22 | 0 | 0 | unchecked | 0.30 |
| SI-G1 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-G2 | SI-V9 | 0 | 0 | unchecked | 0.30 |
| SI-G2 | SI-V20 | 0 | 0 | unchecked | 0.30 |
| SI-G2 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-G3 | SI-V9 | 0 | 0 | unchecked | 0.30 |
| SI-G3 | SI-V20 | 0 | 0 | unchecked | 0.30 |
| SI-G3 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-G5 | SI-V9 | 0 | 0 | unchecked | 0.30 |
| SI-G5 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-P1 | SI-V21 | 0 | 0 | unchecked | 0.30 |
| SI-1 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-1 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-1 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-1 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-1 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V4 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-2 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V4 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-8 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-9 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-10 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V14 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-13 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V13 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-12 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V3 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V2 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-3 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-5 | SI-V5 | 9 | 0 | limited | 0.60 |
| SI-5 | SI-V17 | 9 | 0 | limited | 0.60 |
| SI-5 | SI-V15 | 9 | 0 | limited | 0.60 |
| SI-5 | SI-V16 | 0 | 0 | unchecked | 0.30 |
| SI-5 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-5 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-5 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V17 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V15 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V3 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V4 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V13 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V14 | 0 | 0 | unchecked | 0.30 |
| SI-16 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-11 | SI-V5 | 0 | 0 | unchecked | 0.30 |
| SI-11 | EA-7 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V1 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V18 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V3 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V7 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-14 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V18 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V3 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V4 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V13 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V14 | 0 | 0 | unchecked | 0.30 |
| SI-15 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-E1 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V12 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V8 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V10 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V11 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V13 | 0 | 0 | unchecked | 0.30 |
| SI-E2 | SI-V19 | 0 | 0 | unchecked | 0.30 |
| OB-A9 | SI-V19 | 0 | 0 | unchecked | 0.30 |

### Unplaced reasons

| reason | row | meaning |
|---|---|---|
| `gateway_not_read` | SI-G4 | the base names a gateway whose routing form is not read |
| `page_server_not_read` | SI-P1 | the server the browser loaded the calling page from is not proven, or several serve it |
| `page_requests_changed` | SI-P1 | code of the page can change the URL of its requests, or its module or injection does not work as read |
| `identity_ambiguous` | SI-6 | the host names services built from different folders, or a Service matching several Deployments |
| `host_not_a_service` | SI-6 | the host is no public host and names no service, gateway or Kubernetes Service of the files that apply (a literal host naming a Kubernetes Service is row SI-16) |
| `service_folder_unknown` | SI-6 | the host names a service whose code folder is not known: a Compose service without a build folder, a Kubernetes Service without a selector or whose workload's image no Compose service builds |
| `loopback_host` | SI-6 | a deployment value (Compose `environment`, an env file, a Kubernetes `env`) names a loopback host: not read yet |
| `localhost_in_container` | SI-6 | localhost inside a Compose container on a port its service does not listen on, or called by code that a Kubernetes workload or a container with a bind mount runs |
| `local_port_not_unique` | SI-6 | a local host on a port several services, or none, listen on: the candidates are the Help kind's preset choices |
| `placeholder_host` | SI-6 | the host is a placeholder or reserved documentation name (`example.com`, `example.net`, `example.org` and their subdomains, a name under `.test`, `.example` or `.invalid`, RFC 2606 and RFC 6761; an address of the documentation blocks, RFC 5737 and RFC 3849) in code outside documentation folders: the Help question asks whether it stands in for a project service, an external service, or is an example |
| `url_from_parameter` | SI-6 | the whole URL is a parameter of the enclosing function (a request passed to a helper; `url_parameter` names the parameter and the function): the Help kind asks which service its callers name |
| `library_not_read` | SI-6 | the call is made with a client library Graphvein does not read (row OB-PY9) |
| `caller_not_in_one_service` | SI-6 | the caller's file lies in no service folder or in several |
| `env_value_not_found` | SI-6 | the variable has no value or default in the files read |
| `dotenv_key_undefined` | SI-6 | a bare Compose key that the `.env` file does not define |
| `env_example_only` | SI-6 | the only value is in a template file no Compose file reads for the caller (a template of no absent env file): a suggestion, never a link (not given yet: no reader finds such a template) |
| `helm_not_evaluable` | SI-11 | a Helm template on the value's path does not evaluate |
| `port_mismatch` | SI-6 | the URL's port is not a declared container port of the service |
| `value_withheld` | SI-6 | the value is never read (a secret-looking key, credentials, or not a host or URL) |
| `base_not_read` | SI-6 | the base is a configuration object, a parameter or another expression Graphvein does not read |
| `request_passed_to_helper` | SI-6 | a request the code builds and passes to a function or method of the module (attribute `helper`) instead of sending it: the helper may send it; the Help question asks whether it is a client wrapper |
| `client_not_read` | SI-6 | a request sent by a receiver no row proves an HTTP client (attribute `client_expression`: an oauth2 client, an interface); the Help question asks which client it is |
| `relative_url_without_base` | SI-6 | a server-side TypeScript call with a relative URL and no base: Node.js clients refuse it (TF-02, TA-13, TG-09, TK-10, TN-02), so it reaches no server; when its path matches one route, that route is the suggested target |
| `path_double_slash` | SI-6 | (row OB-A10) the path the client sends holds `//` (kept as written by every client read): which route receives it depends on the server's slash handling, which is not read ([ADR 0123](../../adr/0123-paths-with-double-slashes-and-dot-segments.md) lists what each framework does); never matched, no suggested target; for a leading `//` to an Express or FastAPI route, row CR-45 of [the couldn't-read contract](couldnt-read.md) names the route it misses |
| `path_dot_segment` | SI-6 | (row OB-A10) the path the client sends holds a `.` or `..` segment (the client sends it as written, or it follows a parameter, or it climbs into a base path, or it is percent-encoded): never matched, no suggested target |
| `declared_member` | SI-D3 | declared by you a call to another project member (`clients.service_bases` `member:<repository>`): not placed in its own repository; the project pass links it to that member's routes (PL-L9) |

### Assumptions

SI-V1 to SI-V10 and SI-V14 to SI-V16 are approved (2026-12-13), SI-V13 was
given with the decision on templates, SI-V17 (the image join of reading
row KS-6, named on every SI-5 and SI-16 link; widened by the developer on
2026-12-15: `<source>` is the Compose file, or the skaffold.yaml or build
script and line of rows KS-19 and KS-20) and SI-V19 (the branch rule
of 2026-12-13, shared by every language pass and row OB-A9) and SI-V18
(local hosts, rows SI-14 and SI-15) are approved (2026-12-14); SI-V11 and
SI-V12 are proposed, derived from the approved texts. SI-V20 (a gateway
configuration rendered from a template) and SI-V1's `<subject>` are
approved (developer decision 2026-12-14): `<subject>` is "this call" for
a call's own placement and "gateway `<g>`'s request" when SI-V1 places a
gateway hop's upstream (rows SI-G1 to SI-G3). SI-V21 (the server of a
browser page, row SI-P1) is approved (developer decision 2026-12-22), SI-V22 (the login
check of an nginx location, row SI-G1) on 2026-12-23.
`user_declared_service_address` (row SI-D5) and
`user_declared_service_folder` (row SI-D3) are proposed; their values are
shown without quotes. The
code keeps them in one table
(`outbound.Assumptions`). A placeholder `<name>` is filled with the call's
values (SI-V4's `<value>` with the resolved service or host, never the raw
value); an assumption with a placeholder that has no value is not shown,
and then the link is not made. EA-7 is the entry points' assumption of the
same id.

| id | version | text |
|---|---|---|
| SI-V1 | v1 | `<subject> runs in a container of the Compose project <compose file>, where host <h> is service <s> (built from <folder>)` |
| SI-V2 | v1 | `port <p> is the port service <s> listens on (the Compose file declares no port for it)` |
| SI-V3 | v1 | `the environment variable <X> is unset where <caller service> runs, so the default <d> names service <s>` |
| SI-V4 | v1 | `the environment variable <X> has the value Compose file <f> sets for service <caller> (<value>), naming service <s>` |
| SI-V5 | v1 | `the environment variable <X> names Kubernetes Service <s> as <manifest> configures it, served by the Deployment built from <folder>` |
| SI-V6 | later | `this client's endpoint is this repository's own server` |
| SI-V7 | v1 | `service <s> is built from the folder of its Dockerfile <path> (its build context <context> is shared with other services)` |
| SI-V8 | v1 | `the shell that runs Compose does not set <X>, so the value of <X> in <.env file> applies` |
| SI-V9 | v1 | `gateway <g> routes <path> to service <s> as <config> configures it` |
| SI-V10 | v1 | `the value of <X> in your local <file> applies where <service> runs` |
| SI-V11 | v1 | `the value of <X> in <file> applies where <service> runs` |
| SI-V12 | v1 | `the environment variable <X> has the value <source> gives it, naming external host <host>` |
| SI-V13 | v1 | `the value of <X> where <service> runs matches the example in <template> (<host>)` |
| SI-V14 | v1 | `the environment variable <X> has the value Dockerfile <path> sets for service <caller> (<value>), naming service <s>, as Compose sets none` |
| SI-V15 | v1 | `the caller runs in the namespace of Kubernetes Service <s> (<namespace>), so its bare name resolves to it` |
| SI-V16 | v1 | `Kubernetes Service <s> existed when the caller's Pod started, so Kubernetes set <X>` |
| SI-V17 | v1 | `the image <image> that Kubernetes workload <w> runs is the one <source> builds from <folder>` |
| SI-V18 | v1 | `port <p> on <host> is served by service <s>, which listens on it per <source>, and no other program on that machine uses it` |
| SI-V19 | v1 | `the branch at <file:line> that picks <target> runs on some executions` |
| SI-V20 | v1 | `the template <template> is rendered with <values> before gateway <g> starts` |
| SI-V21 | v1 | `the browser loads <page> from gateway <g>, which serves it from <folder>, and no script outside this repository changes the page's requests` |
| SI-V22 | v1 | `the request passes the login check that <config file:line> sets for gateway <g>` |
| user_declared_service_address | v1 | `<address> is the address of <s>, as you declared in graphvein.yaml` |
| user_declared_service_folder | v1 | `the code in <folder>/ runs as the service <s>, as you declared in graphvein.yaml` |

### Project link rows

Rows this contract adds to the project link claim table
([project-links.md](../../extract/project-links.md)), with the existing
row each follows in that table's order. A server-side call with an SI
identity naming an endpoint has only that endpoint as its candidate
provider; within it, PL-R7 to PL-R11 apply as today. An SI-4 identity is
the existing declaration rows.

| id | version | after | form | claim | refusal / unknown |
|---|---|---|---|---|---|
| PL-R16 | v1 | PL-R3 | a server-side call to an external system (SI-E1, SI-E2, or declared by you: SI-D) | none (outcome `external`, naming the host, or the key "declared by you"): the member's own `calls_external` record stands | - |
| PL-R15 | v1 | PL-R16 | a server-side call whose base names a gateway whose routing form is not read (SI-G4) | none (outcome `unplaced`, reason "gateway: this routing form is not read") | - |
| PL-R14 | v1 | PL-R15 | a server-side call (OB rows) with no SI identity and no covering `consumes` entry | none (outcome `unplaced`, reason naming the base expression or the variable, never a value; when the path matches exactly one route of the project, that route is listed as the suggested target, not linked) | - |
| PL-L8 | v1 | PL-R11 | a server-side call whose base an SI row resolves to one endpoint (directly or through a gateway hop), one route: inside the repository by the language passes (the endpoint is a service folder of the caller's repository), and across project members by the project pass when the call is unplaced in its own index and the project's deployment files (the project folder's own files and every member checkout, read as one tree) place it on a service whose endpoint folder lies in another member's checkout | `calls_route` at the lower of the matcher's tier and the evidence band confidence of the sets it names, `assumes` those sets (SI-V1, ...) and their texts | across members: a placement on the caller's own member, on a folder of no member, on two members sharing a checkout folder, a call with several alternatives, a member without a checkout: PL-R14 |

## Suggested targets

A "Help Graphvein read more" kind for `unplaced` calls:

- **Evidence:** the unplaced calls grouped by base key (variable name,
  literal host, base expression), with the call count, the distinct paths,
  the files, and the suggested target when the paths match exactly one
  route of the project (or of the repository).
- **Question:** "Which service does `<key>` name?", with the suggested
  service first, the other members and scopes whose routes match, "an
  external service, not in this project", and "not sure".
- **Preview:** the link pass run in memory with the candidate declaration.
- **Declaration:** the confirmation writes a `consumes` entry with
  `bases: [<key>]` (or `origins`), shown "declared by you"; it links every
  call with that base (row SI-4). "External" writes
  `clients.external_bases` (row SI-D), "an example" `clients.example_bases`
  (row SI-D2).

## Environment files

Read during indexing, only to resolve which service or host a variable
names: the Compose folder's `.env`, the files a service's `env_file` names,
and local files the repository does not commit (ignored by Git) at those
paths, by Compose's precedence (`environment` over `env_file`, later
`env_file` over earlier, interpolation from the shell, assumed not to set
the variable, then `.env`). Template files (`<file>.example`,
`<file>.sample`, `<file>.template`, `<file>.dist`: `.env.example` and the
like) are examples of the file they are named after: when that file is
absent, its one template stands for it and a value only the template gives
links as inferred under SI-V13 (row SI-12), at the row's evidence band. The
reading rows are in [docs/extract/service-identity.md](../../extract/service-identity.md).

- **Stored:** the variable name, the source file and line, and the resolved
  service or host (the scheme, host, port and path of a kept value).
- **Never stored or shown:** any other part of a value. A value is read at
  all only when the classifier below keeps it and it is a host, a
  `host:port`, or an `http`/`https` URL without user information, query or
  fragment; any other value is `value_withheld`. A value from a local file
  is never stored: the entry names the file, shown as "local, not
  committed", and carries SI-V10.

### Secret classifier

Applied to every value read from an env file, Compose `environment`,
Dockerfile `ENV`, Kubernetes `env` literal or ConfigMap literal, to a
literal default in code, and to every variable an interpolation reads,
before any use (`secretclass.Redact` in `internal/secretclass`, the one
shared implementation: the identity pass, the Go and Python passes
through `outbound.Redact`, the deploy facts, and the Help panel's
environments section with its presets, the API, MCP and copy as text all
call it). A withheld value is never stored, logged, shown or used to
resolve. Kubernetes Secret objects and `secretKeyRef` are never opened.
`outbound.SecretRows` (from `secretclass.Rows`) and `TestSecretRows` keep
this table and the code 1:1; `TestClassifyValue`, `TestRedact` and
`TestPlantedTokens` have one case per rule and exception, with planted
tokens.

Order (developer decision 2026-12-14; the
stricter rule wins): the key rules first, SEC-1 (with its exception
SEC-0) and SEC-6, withhold the whole value, except SEC-7: a service
address is not a secret, so a key with no secret word of its own whose
value is an `http` or `https` URL with no part to mask, or a host or
`host:port` under a key whose last word names an address, is kept
(`AUTH_SERVICE_URL=http://auth:8080`, `KEYCLOAK_URL=http://keycloak:8080`).
An `http` or `https` URL value
is then kept **masked**: its scheme, host, port and path shape stay, and
its user information (SEC-2), its query (SEC-5 or any other), its fragment
and every path segment SEC-3 or SEC-4 holds become `{redacted}`
(`https://hooks.example.net/services/T0/B0/{redacted}`). Any other value is
tried against SEC-2, SEC-3, SEC-5 and SEC-4 in that order and withheld
whole when one applies. The masked value is the only one stored and shown
(store, API, MCP, copy as text, exports).

URL text written in code (a call's URL expression, a literal URL) follows
ADR 0122: its user information is dropped and the literal value of a secret
or random-looking query or fragment parameter becomes `{redacted}`
(`outbound.MaskURLText`), also where the code joins, formats or chooses the
literals; a path segment SEC-3 holds, or SEC-4 holds and that is not made of
words, becomes `{redacted}` in the records once every
link is made, unless it stands in a route of the repository. In the address
of an environment value, and where a record repeats it, so does a segment of
16 to 19 characters of `[A-Za-z0-9_-]` with a letter and a digit that is
neither hexadecimal nor made of words. A link is
decided by the segment as written. A stored `{redacted}` segment that is
matched again (project links) takes a route parameter and no literal
segment.

| id | test | outcome |
|---|---|---|
| SEC-2 | the value contains a URL with a password in its user information (`scheme://user:pass@`) | withheld; in an http(s) URL, the user information masked |
| SEC-3 | the value starts with a known token prefix (`sk-`, `sk_live_`, `sk_test_`, `pk_live_`, `rk_live_`, `whsec_`, `ghp_`, `gho_`, `ghs_`, `github_pat_`, `glpat-`, `xox[abpr]-`, `AKIA`, `ASIA`, `AIza`, `ya29.`, a JWT `eyJ`, `-----BEGIN`); for an http(s) URL, a path segment that does | withheld; in a URL path, the segment masked |
| SEC-5 | the value has a query or connection-string parameter `password`, `passwd`, `pwd`, `key`, `token`, `sig`, `signature`, `secret`, `apikey`, `api_key` or `access_token` (after `?`, `&` or `;`) | withheld; in an http(s) URL, the query (any) masked |
| SEC-1 | the key's words (split on `_`, `.`, `-` and camelCase) hold `PASSWORD`, `PASSWD`, `PASS`, `PWD`, `SECRET(S)`, `TOKEN(S)`, `CREDENTIAL(S)`, `PRIVATE`, `DSN`, `SALT`, `APIKEY`, `PASSPHRASE` or `OTP`, or its last word is `KEY(S)`, or `ACCESS`, `SIGNING`, `ENCRYPTION`, `SESSION`, `API`, `PRIVATE` or `MASTER` is followed by `KEY` | withheld, except SEC-0 |
| SEC-0 | (exception to SEC-1 only) the value is empty, a boolean word, an integer of at most 6 digits, or (key whose last word is `FILE`) a file path | not withheld by SEC-1; SEC-6 then withholds it (every SEC-1 key also matches SEC-6) |
| SEC-4 | the value is 20 or more characters of `[A-Za-z0-9+/=_-]`, not starting with `-`, with a letter and a digit, and a Shannon entropy of at least 3.5 bits per character; for an http(s) URL, a path segment (percent-decoded) that is | withheld; in a URL path, the segment masked |
| SEC-6 | (union rule, after SEC-1) the key contains `KEY`, `SECRET`, `TOKEN`, `PASSWORD`, `PASSWD`, `PWD`, `CREDENTIAL`, `AUTH`, `PRIVATE` or `CERT` in any case, or has the word `PASS`, `DSN`, `SALT`, `PASSPHRASE` or `OTP` (also with a final `S`): the earlier key-name rule of this document, kept beside the table | withheld |
| SEC-7 | (exception to SEC-1 and SEC-6) the key holds none of SEC-1's secret words and its last word is not `KEY(S)`, and the value is an `http` or `https` URL that masking leaves unchanged (no user information, query, fragment, token or high-entropy segment), or a host or `host:port` under a key whose last word is `URL`, `URI`, `HOST`, `HOSTNAME`, `ADDR`, `ADDRESS`, `ENDPOINT`, `SERVER`, `SERVICE`, `DOMAIN`, `ORIGIN` or `BASE` | not withheld: a service address, kept as written |

## Declarations

- **`consumes`** (existing): a `bases` selector also matches a call's
  `base_env`; this is row SI-4. Suggested targets write such entries.
- **`clients.external_bases`** (graphvein.yaml, written by the Help kind):
  base keys the user declared an external service, not in the project. A
  call whose base key is listed and that no SI row places is a call to an
  external system declared by you (row SI-D); it is never linked to a
  route and no longer asked about.
- **`clients.example_bases`**: base keys the user declared an example
  address (a placeholder host standing for no real service). Such a call
  is a documentation example declared by you (row SI-D2), read by SI-7's
  in-repository rules.
- **`clients.service_bases`**: base keys the user declared one of the
  project's own services (`{base, service}`, the service `compose:<s>`,
  `kubernetes:<ns>/<name>`, `named:<name>` for a free name of
  `services.folders`, or `member:<repository>`). A call whose base
  key is listed and that no SI row places is placed on that service (row
  SI-D3) and linked to its folder's routes, or, for a member, linked by
  the project pass (PL-L9). The Go, Python, Rust and TypeScript server-side
  passes apply it, and SI-D, as the Go and Python passes do.
- **`services.folders`** with `addresses` (ADR 0121, written by "Name this
  service"): the hosts and ports at which other code reaches the service
  whose code the folder holds (row SI-D5). It places a call only by the
  host and port the call goes to, never by its path, and only where nothing
  else places it: an answer above for the call's own base wins. An address
  is `host:port`; a user name, a password, a path, a query or a scheme is
  never read into the file. An address the row refuses is not used and is
  reported by the diagnostic `declared_address_not_used`. Without an
  address and without a `named:` or folder-less service in
  `clients.service_bases`, `services.folders` stays outside the index
  inputs and links nothing.
- **`clients.env_bases`** (ADR 0108, written by the environment base kind):
  the value a base expression holds. For a server-side call it is a
  statement about the host and port the call reaches (row SI-D4, T123): a
  value with an http(s) host places the call whose whole base expression
  it names as a literal origin of that host and port is placed, and the
  call is linked only to the routes of that endpoint; a value without a
  host places no server-side call (the call keeps its reason and
  `declared_env_base`, listed "declared but not placed" by the Help kind).
  A server-side call is never linked by the path part of the value. The
  client call pass keeps the released rule for browser calls (rows HR-22
  and HR-23 of [help-read-more.md](help-read-more.md)); it no longer
  applies a declaration to a call the TypeScript server-side pass takes,
  which reads the call as written and applies SI-D4 instead.
- **`clients.request_helpers`**: helpers the user declared send what they
  are given. A Go helper a request is passed to (reason
  `request_passed_to_helper`, named as the `helper` attribute names it):
  the request is read as sent where it is built (row OB-GO2), its links
  naming `user_declared_request_helper`. A Python function whose
  request's whole URL is one of its parameters (reason
  `url_from_parameter`, named by its node identity): its own request
  becomes status `wrapper`, and the argument each call site passes for
  that parameter is read as a call at that site (one `client_call` per
  site, placed by the SI rows), its links naming
  `user_declared_request_helper`. Only module-level functions named
  through the resolver are followed; a site whose argument does not bind
  (a splat, more positional arguments than parameters; a parameter after a
  bare `*` or `*args` binds by keyword only, one before `/` by position
  only) or whose line is
  not readable from the text the index read is not followed.
- Every record a declaration makes carries `declared_base`,
  `declared_env_base` or `declared_request_helper` and is labelled "declared by you" (inferred:
  the user's statement, not proven by the repository). A declaration that
  matches no call of the index is listed as not used by the Help kind.
  The declarations are index inputs: a changed list re-links (the Python
  and TypeScript passes' re-index cache keys hold them) without an
  extractor version change.

## Oracles

Planned for the implementing changes, in test files and `scripts/oracle/`
only, never running corpus code:

- library URL joins: httpx (`Client(base_url=b).build_request("GET",
  p).url`) and CPython `urllib.parse.urljoin`, implemented as
  `scripts/oracle/url_join.sh` (httpx 0.28.1, `TestURLJoinOracle`);
  aiohttp per version (not yet: aiohttp `base_url` joins are not read), Go
  `net/url` `JoinPath` and `fmt.Sprintf`, Rust `format!`;
- Compose identity and environment files: the existing compose-go oracle,
  extended to report service names, build contexts, environment after
  interpolation (`.env` and `env_file`) and container ports;
- gateways: each audited form checked against the real gateway's matching
  (nginx, Traefik, Envoy run on fixtures in scratch);
- Kubernetes and Helm: manifests parsed with a pinned Kubernetes schema,
  Helm templates rendered with a pinned `helm template`;
- recognition: CPython `importlib` on fixtures for the Python import proof,
  `go/types` for Go receivers, the ADR 0102 oracle for Rust receivers.

Run for the Go rows (tests of `internal/extract/outboundgo`): `go/types`
type-checks the Go fixture (the standard library from source) and every
recognised call's callee and receiver type agree with the pass, and every
call the pass refuses for its receiver has another type
(`TestGoTypesOracle`); `url.JoinPath`, `fmt.Sprintf` and
`httputil.NewSingleHostReverseProxy(target).Director` run on tables of
bases, elements, formats, targets and incoming paths and agree with the
pass's joins (`TestJoinPathOracle`, `TestSprintfOracle`,
`TestReverseProxyOracle`).

Run for the Rust rows (tests of `internal/extract/outboundrs`): the Rust
URL oracle (its data in the package's `testdata`), 69 forms run outside
this repository with url 2.5.9, reqwest
0.13.5, ureq 3.5.2 and hyper 1.13.0 (recorded in the T119 task record
(internal)). `TestURLCrateOracle` compares the pass's `Url::parse` and
`Url::join` with the url crate on the 37 parse and join cases (25 agree;
the pass refuses the other 12, among them every case the crate rejects or
whose result the rows do not read: a reference with a scheme or `//`, a
`%2e` segment, a character the crate percent-encodes).
`TestClientOracle` writes 28 request cases as Rust, runs the pass, and
compares each claimed URL with the URL the library holds (25 agree,
refusals of library errors included; the pass refuses the other three: a
space in the path, and the `..` segments ureq and hyper send as written);
no claimed URL disagrees. Measured there and kept by the rows: a URL
built by `format!` keeps `//` (`GET //users`), reqwest removes dot
segments while ureq and hyper send them, reqwest refuses a URL without a
scheme, and a fragment is never sent.

## Fixtures

`outbound-identity` (golden `outbound-identity.golden.json`): the
identity rows the identity pass answers (SI-G4, SI-1 to SI-3, SI-5, SI-8 to
SI-13, SI-E1, SI-E2, SI-6) in one robot-shop-shaped repository with two
Compose projects, env files (committed, local, a template), Dockerfiles,
Kubernetes manifests and a Helm chart, with planted secrets that no output
may hold. `outbound-go` (OB-GO1 to OB-GO6, OB-A1 and OB-A3 to
OB-A7, OB-E3, SI-E1, SI-6, OB-U) has its golden. `outbound-rust` (golden
`outbound-rust.golden.json`): OB-RS1 to OB-RS6, OB-E4, OB-A1, OB-A3,
OB-A4, OB-A6, OB-A7, OB-A9 and OB-U in a two-service Compose project of
Rust services (an axum endpoint), placed by SI-1 and SI-2 and linked under
PL-L8, external hosts (SI-E1, SI-E2), SI-6, and a package that declares no
reqwest dependency. `outbound-python` (golden
`outbound-python.golden.json`): OB-A1 to OB-A9, OB-E1, OB-E2, OB-PY1 to
OB-PY6 and OB-U in a three-service Compose project, placed by SI-1, SI-2,
SI-3, SI-14, SI-E1, SI-E2, SI-6 (`localhost_in_container`,
`placeholder_host`, `host_not_a_service` with a suggested target,
`base_not_read`) and SI-7 (a documentation folder). `outbound-local`
(golden `outbound-local.golden.json`): four services on one machine with
uvicorn, Procfile and Dockerfile listen ports (SI-15,
`local_port_not_unique`). `outbound-project` (goldens
`outbound-project.calls.golden.json` and one per scenario manifest): two Go
services of one Compose project calling each other directly (SI-1, SI-2,
SI-3 linked under PL-L8, a tie inside the endpoint), Kubernetes manifests
(SI-5, SI-16), an nginx gateway (SI-G4, PL-R15), external hosts (SI-E1,
SI-E2, PL-R16), a placeholder host, and a second member that an unplaced
call's path suggests (PL-R14) and a `bases` declaration links (SI-4).
`outbound-typescript` (golden `outbound-typescript.golden.json`,
`TestTypeScriptFixture`): OB-TS1 to OB-TS7 (OB-TS5 with all four sides,
`import_graph` included), OB-E5, OB-A1, OB-A4, OB-A5, OB-A6, OB-A7 and OB-A9 in a Compose project of Node.js services, placed by SI-1,
SI-2, SI-3, SI-9, SI-E1, SI-E2 and SI-6 (`env_value_not_found` with a
suggested target, `placeholder_host`, `relative_url_without_base`,
`base_not_read`), a browser call that keeps its client call link, and
planted secrets that no output may hold.
Skeletons (README only, no golden yet): `outbound-docs` (SI-7 across
versioned copies); the gateway rows SI-G1 to SI-G3 come with their
readers. The declaration rows SI-D and SI-D2 and the declared request
helpers are covered by the tests of both passes on the `outbound-python`
and `outbound-go` fixtures with a graphvein.yaml written by the test
(`TestDeclaredOutbound`, `TestDeclaredOutboundGo`). `outbound-gateway` (golden
`outbound-gateway.golden.json`) reaches SI-G1 to SI-G4: nginx, Traefik and
Envoy gateways of one Compose project, an nginx-to-Envoy chain, a template
rendered from `.env` (SI-V20) and refused forms (a rewrite, a regular
expression router, a redirect, static files).

## Known gaps

- Row SI-D5 reads the addresses of the repository's own graphvein.yaml for
  its own calls: an address declared in one member of a project links no
  call of another member.
- A host that is one word is kept from a deployment value only when it names
  a service or, under a key that names an address (SEC-7), a folder of the
  repository with a Dockerfile or package manifest. A call that gets
  another name that way keeps its reason and is not offered as an address.
- Kubernetes Secrets and Kustomize overlays (patches are not applied),
  Helm templates (none evaluates yet: no Helm audit) and gateway forms
  outside the audits are not read (haproxy, Caddy, Kong and other
  gateways; nginx regular expression locations, rewrites and runtime
  variables; Traefik regular expression matchers and request-data
  conditions; Envoy xDS, regular expressions and header conditions;
  Kubernetes Ingress is read for its API forms only (SI-G5), never a
  controller's own behaviour; Apache httpd `ProxyPass` and `RewriteRule [P]`
  configurations are not read).
- A client passed as a parameter, a session rebound, a client or URL name
  imported from another module, and wrappers (OB-PY7 is not implemented
  yet: the inner request of a wrapper is read with its parameter as an
  unread base) give no call (OB-U) or a dynamic or unplaced one.
- aiohttp `base_url` joins (no oracle per version), a loopback host from a
  deployment value (`loopback_host`), pm2 JavaScript configurations and
  listen ports that are not literal are not read.
- Calls to the repository's own server outside documentation folders
  (health checks, an SDK built with the server) wait for the self rule,
  which needs the listener reading of ADR 0099.
