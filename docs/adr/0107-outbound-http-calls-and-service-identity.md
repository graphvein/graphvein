# ADR 0107 - Outbound HTTP calls in Python, Go and Rust, and service identity

**Status:** Accepted (delegated review, 2026-12-21; released in v0.4.1)
**Date:** 2026-12-13

## Context

Graphvein reads outgoing HTTP calls only in TypeScript and JavaScript
(fetch, axios, Angular HttpClient, hey-api, Orval, SWR), in browser and
server code alike. Python, Go and Rust requests give no `client_call`
node: they are only counted in a file's `unresolved_calls_external`. A
project of several services (several repositories, or one monorepo with
several Compose services) therefore shows no link from a Python or Go
service to the route of another service it calls.

A census of 12 public repositories (recorded in the T119 task record
(internal); single-service applications, full-stack monorepos and three
multi-service demos) found 752 server-side request sites outside tests:
222 in application code and 530 in documentation, examples and scripts.
Of the 222, 174 call external services (third-party APIs, user-configured
integrations, webhooks), 23 call another service of the same project and
14 the service's own server. Almost all documentation sites (489) are one
repository's Python API examples calling its own server through an
environment base.

The precision bar applies: no confident wrong link; an inferred link names
its assumptions; a call whose base is not known stays unlinked and is
listed on "What Graphvein couldn't read". Measured risks: the same path on
several services (`GET /health` on three robot-shop services), gateways
that rewrite paths (nginx, envoy), bases that carry a path, external APIs
with REST shapes a project member could also serve (`/v1/models`),
environment defaults that deployment may override, loopback defaults, and
one service name defined differently by several Compose files.

## Options considered

1. **Match server-side calls by path, as TypeScript calls without a
   declaration are matched across a project today (PL-L1).** Rejected: an
   unidentified base in server code is an external service far more often
   than a sibling (174 to 23); path matching would link external calls to
   any member serving the same path.
2. **Refuse every server-side call until the user declares its target.**
   Safe but gives nothing where the repository proves the target (a
   Compose service name as the literal host or as the environment default).
3. **Chosen: identity first, then the path.** A server-side call is
   matched only against the routes of the one endpoint its base resolves
   to: through Compose service identity (a literal host, an environment
   value from Compose, `.env`, `env_file` or a local file, an environment
   default), Kubernetes manifests, a gateway hop, a declaration, or the
   documentation-example rule. A literal public host is an external
   system. A call whose base is not resolved is `unplaced`; a path that
   matches exactly one project route is only a suggested target, which the
   user confirms into a declaration.

For the attribute values: the design proposed new `base` values (`env`,
`config`). Chosen instead: today's value set (`base: unresolved` with
`base_expression`) plus the new attribute `base_env`, so that a Python or
Go environment base and a TypeScript one (which gains `base_env` under
OB-E5) have the same shape, and existing readers of `base` see no unknown
value.

## Decision

Developer decisions of 2026-12-13 on the design's open questions are
recorded here as decided.

- Claim contract `docs/contract/claims/outbound-http.md`: tables OB-A (URL
  arguments, all languages), OB-E (environment reads), OB-PY (Python
  `requests`, `httpx`, later `aiohttp` and `urllib`), the default row OB-U,
  SI (service identity, gateways, Kubernetes, external systems), the
  inferred tier table, the unplaced reasons, the assumption texts SI-V1 to
  SI-V12, the project link rows PL-R14, PL-R15, PL-R16 and PL-L8, suggested
  targets, environment files and declarations. The code tables are in
  `internal/extract/outbound`; tests keep them and the document 1:1. This
  ADR fixes the contract; recognition, the identity pass, the gateway,
  Kubernetes and environment-file readers and the project rows are later
  changes, each of which keeps the tables 1:1 and adds its fixture, golden
  and oracle.
- Go `net/http` (`http.Get/Head/Post/PostForm`, `http.NewRequest` and
  `NewRequestWithContext` sent by `Client.Do`, `*http.Client` verbs, URL
  forms `+`, `fmt.Sprintf`, `url.JoinPath`) and Rust `reqwest` (module
  functions, verbs on a client of proven type whose builder reaches
  `.send()`, `format!`) are designed as rows OB-GO and OB-RS of the T119
  task record (internal); they are added to the claim document by the
  change that implements each, as a reported contract change. resty,
  `go-retryablehttp`, awc and surf are OB-U. Revision (the Rust change):
  ureq (module functions and `Agent` methods) and hyper's
  `Request::builder()` with a literal URI are read too (rows OB-RS3 and
  OB-RS4), and `Url::join` of the url crate (OB-RS6), checked by an
  oracle run of url, reqwest, ureq and hyper.
- New calls are `client_call` nodes with `library` `requests`, `httpx`,
  `aiohttp`, `urllib` (Go `net/http`, Rust `reqwest`, `ureq` and `hyper` with their rows),
  and the additive attributes `language`, `base_env`, `base_env_default`,
  `authority`, `authority_host`, `authority_host_env`, `authority_port`,
  `service_identity`, `unplaced_reason`, `external_host` and
  `suggested_target`. The call status gains `unplaced` (the base is truly
  unresolved; the path is known) and `external`; the project outcome
  statuses gain `unplaced` and `external`. External systems are a new node
  kind `external_system` (level 1, one per public host; an architecture
  box, in the API view and over MCP) with edge kind `calls_external`. All
  are additive under contract v1: no `contract_version` change.
- **Never by path alone.** A path matching exactly one route of the
  project is a suggested target: a "Help Graphvein read more" kind with
  evidence, question and preview. The user's confirmation becomes a
  `consumes` entry "declared by you" that links every call with that base
  (row SI-4).
- **Confidence from evidence bands.** Every inferred outbound link takes
  the evidence band of its family (the SI row) and the assumption sets it
  names, by the entry points' rule: 30 or more adjudicated links "checked"
  (the Wilson lower bound capped at 0.9), 5 to 29 "limited" (capped at
  0.6), 0 to 4 "unchecked" (0.3); a wrong link withholds the set. No
  confidence is a constant of the contract; the table `outbound.Inferred`
  starts unchecked. Declarations and documentation examples keep the
  matcher's tier.
- **Environment defaults** (SI-3) link under SI-V3 at their band.
- **TypeScript server-side calls are unchanged** (PL-L1 keeps path
  matching for calls without a declaration) until they are audited. The
  audit is part of this track (see "Plan"), not backlog. Revision
  2026-12-14 (plan step 9): the audit of the corpora (T119 task record,
  internal) found no linked server-side TypeScript call and that every
  server-side call its rules would match across a project by path calls an
  external API or its own server; so a TypeScript or JavaScript call that
  row OB-TS5 proves runs in Node.js (a Node-only library, a file that
  registers server routes, a `'use server'` module) is decided by the SI
  rows and PL-L8 like a Python or Go call, and takes PL-R14 to PL-R16 in a
  project. Browser code, and code whose side is not proven, keeps PL-L1.
  got, ky, undici and node-fetch are read (rows OB-TS1 to OB-TS4) with
  their base-URL joins from the measured truth tables.
- **Python documentation examples are treated like the TypeScript ones**
  (row SI-7): today's in-repository rules for the same form and VD-L1,
  never across repositories; a public host in a documentation example is
  an external system.
- **`unplaced` is a new call status**, only for a base that is truly
  unresolved, never a reuse of `dynamic`.
- **In-process test clients** (`TestClient`, ASGI transports, `httptest`)
  are a planned separate family (row ID OB-PY8 reserved).
- **An `external_bases` declaration** comes with the Help kind (row
  SI-D): a base declared external is never linked and no longer asked
  about.
- **Gateways are read** (reversing the earlier proposal) as an inferred hop: caller, gateway
  route, service. nginx (location matching order and `proxy_pass`, SI-G1),
  Traefik routing labels in Compose (SI-G2) and Envoy static routes
  (SI-G3), each implemented only from an audit of that configuration's
  matching rules; a form no audit covers is listed as not read (SI-G4),
  never refused silently. Assumption SI-V9.
- **Kubernetes plain manifests are read now** (SI-5): Service, Deployment,
  `env` literals and ConfigMap literals. Helm templates are read under
  EA-7 where they evaluate (SI-11), otherwise listed as not read
  (`helm_not_evaluable`).
- **External systems.** A call to a literal public host that is no project
  service is an external-system record, a fact (the call targets that
  host; SI-E1). A variable base resolving to such a host is inferred
  (SI-E2). Only unresolved bases are `unplaced`.
- **Environment files are read** (reversing the earlier proposal): Compose `env_file`, `.env`,
  committed or local and ignored by Git. Values are used only to resolve
  which service or host a variable names. Stored: the variable name, the
  source file and line, the resolved service or host. Never stored or
  shown: values of secret-looking keys, URLs with credentials, any value
  that is not a host, `host:port` or a plain URL (which covers high-entropy
  values). A value from an uncommitted local file carries SI-V10; template
  files (`.env.example` and the like) are marked as examples and give only
  a suggested target.
- **Assumption texts.** SI-V1 to SI-V8 are approved as proposed, SI-V9
  (gateway) and SI-V10 (local environment file) as given with the
  decision. SI-V11 (a committed `env_file`) and SI-V12 (a resolved external
  host) are proposed, derived from the approved texts. SI-V4's `<value>` is
  filled with the resolved service or host only, as the storage rule
  requires. The code keeps all texts in one table (`outbound.Assumptions`).

## Plan

1. Python syntax payload (calls, environment reads, string forms; an
   extractor version bump).
2. Python recognition and URLs (OB-PY with the httpx oracle; documentation
   examples).
3. Identity: service folders, Compose, `.env`, `env_file`, local files,
   defaults, with the compose-go oracle; `unplaced`; external systems.
4. Gateways: one audit and reader per configuration (nginx, Traefik,
   Envoy), each with its oracle.
5. Kubernetes plain manifests, then Helm under EA-7.
6. Project rows PL-R14 to PL-R16 and PL-L8.
7. Couldn't read, suggested targets and `external_bases` (the Help kind).
8. Go `net/http`, then Rust `reqwest`.
9. Audit of the linked server-side TypeScript calls of the corpora:
   adjudicate every PL-L1 link of a server-side TypeScript call; then
   decide whether PL-R14 applies to them.
10. Adjudication of the first links of each family, which moves the
    inferred table out of the unchecked band.

Each indexing step measures peak RSS and wall time against the last
release. The in-process test client family and the self rule follow
separately.

## Consequences

- Python, Go and Rust services in a project gain inferred `calls_route`
  links to a sibling's routes where the repository proves the target
  service, at the confidence their adjudication evidence gives; external
  systems become visible as architecture boxes; everything else is listed
  with its reason and, where one route matches, a suggested target.
- Change impact and chains need no new rule: a server-side call is owned
  by its function like a TypeScript call, so rule CH3 follows it, with the
  SI assumptions on the step. `unplaced` calls count as possible missing
  callers of every route (impact stays a lower bound) and are never
  followed. "Shares code with" follows stored `calls` edges only; an HTTP
  hop is not shared code.
- Indexing reads environment files, including local ones the repository
  does not commit; the storage rule keeps their values out of the index.
  A snapshot of the same commit can differ between machines by local
  files; the SI-V10 assumption names the file.
- Each later change bumps the extractor version where it changes stored
  facts; this change does not.

## Known gaps

- Kubernetes `envFrom`, Secrets and Kustomize overlays, Helm templates that
  do not evaluate, and gateway forms outside the audits are not read.
- Calls to the repository's own server outside documentation folders
  (health checks, an SDK built with its server) wait for a self rule that
  needs the listener reading of ADR 0099.
- The TypeScript `request` library, superagent, `node:http` and undici
  `Pool` and `Client`, and the openapi-fetch generated client are not read;
  openapi-fetch is the next cross-service family by measured gain and needs
  its own ADR. A TypeScript file whose side no OB-TS5 form proves (a
  library module of a Node.js server, a Next.js server component) keeps the
  client call rows.
- A client passed as a parameter, a rebound session and configuration
  objects give no placed base.

## Revision 1 (T123): declared values place by host and port; image builds

**Status:** Accepted (delegated review, 2026-12-21)

Context. An answer to the environment base question of "Help Graphvein
read more" (ADR 0108) that is a server address (`http://localhost:4005`)
was applied by the client call pass as the path it implies (`/`) before
the TypeScript server-side pass ran; that pass then skipped the calls as
configured, and the client pass's path-only match stood: a server-side
call linked by its path alone, against the decision "never by path
alone". The Go, Python and Rust passes did not read the declaration at
all. Separately, the image join of row KS-6 knew only Compose, so in a
repository whose Kubernetes workloads run images that a `skaffold.yaml`
or a build script builds (and whose Compose file only runs images), no
Kubernetes row placed anything.

Decision.

- Row SI-D4: a `clients.env_bases` value with an http(s) host places a
  server-side call whose whole base expression it names, in every
  outbound pass, as a literal origin of that host and port is placed
  (`identity.Model.DeclaredValue`): Compose and Kubernetes names, a
  gateway hop, SI-14 and SI-15 for local hosts (the developer's loopback
  decision), an external host. It applies only where no SI row and no
  declaration of SI-D to SI-D3 places the call; every record names
  `user_declared_env_base` first, at most 0.9. A value without a host
  places no server-side call. The client pass keeps the call as read in a
  transient attribute; the TypeScript server-side pass restores a
  server-side call from it and removes it from every call, so browser
  calls keep the released rule (HR-22, HR-23).
- Rows KS-19 to KS-21 of the service identity page: `skaffold.yaml`
  artifacts (the audited apiVersions, the docker builder only, profiles
  that change the build refused) and `docker build` commands of committed
  scripts and Makefile recipes (the audited options of docker/cli and
  docker/buildx, one literal context folder from the command's working
  folder) join an image to a folder; references are compared as the image
  reference grammar normalises them. New node kind `image_build` (level
  3). SI-V17 names the join's source, as the developer widened it on
  2026-12-15. A folder another image is also built from is no image's
  folder.
- Review fixes (row KS-22, KS-19 and KS-20 tightened): a build folder
  that is the repository root, or that holds the folder of a Compose
  service, a listener or another image build, joins no image (which of
  its folders the image's code comes from needs the Dockerfile's COPY
  sources, which no row reads); a `-f`/`--file` Dockerfile (relative to
  the working folder, as docker/cli resolves it) or a skaffold
  `docker.dockerfile` (relative to the context) that is not in the
  context's top folder refuses the build. Makefile recipes are read as
  make runs them: one shell per line, or one shell per recipe with
  `.ONESHELL`, so a `cd` moves the later lines; where the reading is not
  known (an include, a `.mk` file, a conditional inside a `.ONESHELL`
  recipe) a command the two readings place differently is Lost.

Consequences. The shared unreleased extractors-70 (new stored records).
The Help panel's previews of service and value answers run the same
identity and endpoint code as the passes (ADR 0108 Revision 1).

Known gaps. Compose services that only run an image a skaffold.yaml or
build script builds get no folder (a Compose-side join needs its own
assumption text). Python listen calls (row LP-1) are read by the Python
pass, after the TypeScript pass, so a TypeScript or Go call to a local
port only a Python listen call names is not placed by SI-15.

## Revision 2 (2026-12-20): Go client wrappers (T126)

**Status:** Accepted (delegated review, 2026-12-21)

The held-out sweep of 2026-12-14 found ollama's API client sending every
request through two methods, `do` and `stream`, that join the receiver's
`base *url.URL` field with a path parameter (`requestURL :=
c.base.JoinPath(path)`); the paths are literals at the callers. Row
OB-GO5 was `later`, so each method's own request was one dynamic call and
the paths were lost.

Decision (row OB-GO5 is now `v1`; `docs/contract/claims/outbound-http.md`):

- A method of a module struct whose one OB-GO2 request is sent in the
  method to `c.F.JoinPath(p).String()` (in place, or through a local
  stored once whose only stored fields are the query and fragment), with
  `c` the receiver, `F` a field declared `*url.URL` and `p` a parameter
  the method never writes or addresses, is a wrapper; so is a method that
  forwards its own unwritten parameter as the path to a wrapper on its
  receiver (three levels at most, as OB-PY7). The request method is one
  the rows read or a forwarded parameter.
- The wrapper's own request gets status `wrapper`. Each invocation on the
  receiver of a method of the same type, in the same file, is one
  `client_call` at the invocation (attribute `wrapper`): the path argument
  read by the OB-A rows and joined below the base as net/url joins it.
  The join is checked against net/url on synthetic bases (paths, trailing
  slashes, escaped paths, ports): a path holding a dot segment, or one
  net/url escapes or unescapes before sending (a space, `?`, `#`, `%`),
  is not joined (OB-A6). The same check now applies to `url.JoinPath` on
  an unread base (OB-GO4), which read such elements before.
- The base is the receiver's field: row OB-A7 (`base: unresolved`,
  `base_expression`). Decision (1) of 2026-12-13 stands: such a call is
  never linked by its path alone; it is placed only as the identity layer
  places a base.

Not decided here (proposed for the developer): reading a base field whose
every write in its package (an unexported field is written only there)
is an environment read, so that its calls carry `base_env` and are placed
by host and port (SI-V18 for local hosts) or asked about with the
"environment base" Help question. It needs the outbound payload to keep
composite literal elements; ollama's field is also written from a
`NewClient` parameter (remote URLs in its server), so its calls would stay
unplaced either way. `ResolveReference`, string concatenation and
`fmt.Sprintf` with the field, wrappers whose invocations are in another
file, and invocations on a value other than the receiver are not read.

## Revision 3 (T126 review 2: the wrapper local)

**Status:** Accepted (delegated review, 2026-12-21)

Finding V5: a wrapper local `u := c.base.JoinPath(path)` replaced whole
(`*u = url.URL{...}`) or written through a field's address
(`p := &u.Path; *p = "/ptr"`) was still read as a wrapper; net/url
(Go 1.27.5) then sends `/star` and `/ptr`, not the stated path below the
base. The outbound payload (Go payload version 28) marks a local whose
pointee another expression may change (`Alias`: a store through it, a
field's address, or a read of the whole value as an assignment's value,
a returned or sent value or a literal element); such a local is no
wrapper local (row OB-GO5).

## Revision 4 (routes that accept every path, across programs)

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

A route path without a literal segment (`/`, `/{id}`, a catch-all) accepts
any request, so matching it says nothing about which server a call is
meant for. In repositories with several programs such a route of an
unrelated program (a documentation command, a test server) took browser
calls whose real route was not read.

- **Row LF-4 (`docs/extract/clients.md`).** When the production routes do
  not all belong to one program, such a path takes a call only if the
  route's program holds the calling file as its nearest one, or another
  call of the same package links to that program by a path with a literal
  segment. A link counts as evidence only when its route belongs to one
  program, and a test file's link only for test files. The
  other routes are then matched without it.
- **Programs.** A Go file belongs to the main packages whose import
  closure holds it; any other file to the nearest directory with a
  manifest. Files of two languages in one directory belong to two
  programs, a Go file no main package holds to none (T126 review 4).
- **Weak evidence.** A link at 0.3, resting on an unchecked path
  assumption, is no evidence.
- **Project links.** Against another member, only a `consumes` entry of
  the caller is evidence.
- **API documents.** An operation of a committed OpenAPI document follows
  the same rule: another operation of the document must link to that
  program by a path with a literal segment. The specification of an
  unrelated service in test data no longer documents a catch-all.
- **Unchanged.** One-program repositories, Next.js routes and `net/http`
  host patterns, and calls the service identity rows place (they name
  their endpoint).
- **Cost.** A package whose only calls go to a separate program's
  catch-all is unmatched: a possible miss, never a false link.
