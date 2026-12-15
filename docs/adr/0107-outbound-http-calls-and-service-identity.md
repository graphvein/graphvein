# ADR 0107 - Outbound HTTP calls in Python, Go and Rust, and service identity

**Status:** Proposed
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
