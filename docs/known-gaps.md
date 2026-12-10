# Known gaps

Graphvein states a fact only where it can read the code that proves it.
Everything else is meant to show up as a gap, not as a guess. This page
lists the main things Graphvein does not see or does not model today, and
how each one shows up: as **unknown**, as **unresolved** (a call or import
with no target), as a **label** (Best effort, inferred, partial, may fail,
not read), or as **nothing** (no node, no edge and no warning). Items that
show up as nothing are the ones to keep in mind when you read an answer as
complete.

Each item links to the decision record (ADR) that describes it in full.
"Not modelled yet" means Graphvein does not read that form today.

## Languages and frameworks

- **Calls are Best effort in every language.** There is no type checker:
  dynamic dispatch, inherited members, values passed around in variables
  and most assignments are not followed. Such calls stay unresolved, and
  every view that shows call edges carries the Best effort label
  ([ADR 0066](adr/0066-precision-labels.md),
  [ADR 0068](adr/0068-go-structure-contract.md)).
- **Precise structure covers four languages.** Go, Python, Rust and
  TypeScript/JavaScript files, declarations and imports can be labelled
  Precise. A file the parser or the reference compiler rejects is labelled
  Best effort and claims nothing beyond the file itself
  ([ADR 0066](adr/0066-precision-labels.md),
  [ADR 0070](adr/0070-typescript-structure-contract.md)).
- **Java, C# and Dart are Best effort only.** Files, types, callables and
  some imports are read; calls, build files and frameworks are not
  ([ADR 0067](adr/0067-java-csharp-dart-best-effort.md)).
- **Other languages are listed as files only**, with language "unknown":
  no declarations, imports or calls.
- **Ignored and vendored folders are invisible.** Files in `vendor`,
  `node_modules`, `dist`, `build`, folders matched by `.gitignore`, and
  symlinked folders are not read, so imports into them stay unresolved
  ([ADR 0070](adr/0070-typescript-structure-contract.md),
  [ADR 0071](adr/0071-rust-structure-contract.md)).
- **Code made at build time is not read.** Rust macro output, generated
  Java classes and Go `replace` or `go.work` modules have no nodes; imports
  of them are unresolved or external
  ([ADR 0071](adr/0071-rust-structure-contract.md),
  [ADR 0068](adr/0068-go-structure-contract.md)).
- **Rust calls next to a macro Graphvein has not reviewed stay
  unresolved.** A macro can add or change the items a call reaches, so
  only the macros and derives of a reviewed list, at the versions read,
  are read (among them macros of `log`, `tracing`, `serde_json`, `anyhow`,
  `insta` and `claims`, and serde's and clap's derives); calls next to
  any other macro, such as googletest's `assert_that!`, are refused
  ([ADR 0102](adr/0102-rust-method-calls-by-receiver-type.md),
  [Rust method calls](lang/rust-method-calls.md)).
- **Rust code under `cfg` refuses the calls it could change.** Graphvein
  does not evaluate `cfg`: the features, target and `test` setting of a
  build are not known. A Rust call or import whose target could change
  with code under `#[cfg(..)]` or `#[cfg_attr(..)]` (the method itself, or
  an item, `use` or module the lookup passes through) stays unresolved,
  even when the build configuration in use would pick one target. A
  configured module that encloses the call, such as `#[cfg(test)] mod
  tests`, does not refuse the calls inside it
  ([ADR 0102](adr/0102-rust-method-calls-by-receiver-type.md),
  [Rust method calls](lang/rust-method-calls.md)).
- **Python import roots are an assumption.** Graphvein assumes the program
  starts from the parent of its top-level package. A project that starts
  from another directory may import different files; ambiguous cases are
  refused, not guessed ([ADR 0069](adr/0069-python-structure-contract.md)).
- **Deployment files are partly read.** For the architecture map, Docker
  Compose override merging, `extends` and `include`, nginx, CDK, Kubernetes
  and Helm are not read. Guard-style auth (Starlette, Nest) and Tauri
  capabilities are not modelled. Graphvein never states that a route has
  no middleware ([ADR 0079](adr/0079-architecture-graph.md)).

## Routes and calls

- **Only the listed frameworks give routes.** Express, FastAPI, Axum,
  Go `net/http`, chi, gin, echo v4 and gorilla/mux, Next.js, Angular and
  Tauri are read. A gorilla/mux route with a `Host`, `Headers`,
  `Queries`, `Schemes` or `MatcherFunc` matcher, or a path variable whose
  regexp can match `/`, is listed without a path; a mux route an earlier
  route may take for one of its methods (also one Graphvein does not read,
  such as a route with a computed path) is "path withheld"; echo `Static`
  routes and echo before v4 are not read
  ([ADR 0101](adr/0101-go-echo-and-gorilla-mux.md)). echo `Pre`
  middleware other than the trailing-slash ones withholds every path of
  its app, and a chi `StripSlashes` or `RedirectSlashes` middleware the
  paths that end in a slash (also on a `With` chain or inline group, where
  `StripSlashes` would not change routing). For
  Next.js, App Router route handlers (`route.ts`, one route per exported
  HTTP method) and Pages Router API routes (a default export in a file
  under `pages/api/` or `src/pages/api/`) are read; a Pages Router API
  route is one route for every method (`ANY`), with one shape that merges
  the reads of all its `req.method` branches. Pages Router pages, Next.js
  middleware files and interception routes are not modelled; they show
  nothing ([ADR 0076](adr/0076-go-http-routers.md),
  [ADR 0077](adr/0077-nextjs-and-supabase.md)).
- **Other frameworks are found, not read.** fiber, httprouter, Hono, Fastify, NestJS, Koa, tRPC, gRPC, Flask, Django and the
  other frameworks of a closed table give no route, procedure or table.
  When a manifest (`package.json`, `pyproject.toml`, `requirements*.txt`,
  `go.mod`, `Cargo.toml`) declares one, the Overview names it with a
  count, "Hono found in 2 manifests, not read"; this says only that it is
  declared, never that it is used. A framework outside the table, or one
  declared only elsewhere (peer dependencies, `setup.py`, Maven, Gradle),
  still shows nothing; Spring is not detected
  ([ADR 0095](adr/0095-frameworks-found-not-read.md)).
- **CLI commands and MCP tools are read in Go, TypeScript and JavaScript
  only.** Go: Cobra commands and the tools of the MCP Go SDK and mcp-go.
  TypeScript and JavaScript: commander (also with
  `@commander-js/extra-typings`) and yargs commands, and the tools of the
  MCP TypeScript SDK v1 (`@modelcontextprotocol/sdk`) and of its v2
  server package (`@modelcontextprotocol/server`)
  ([ADR 0103](adr/0103-cli-and-tool-table-entry-points.md), Revision 4).
  Python and Rust are not read yet: Click, Typer, clap and the Python and
  Rust MCP SDKs are only named as found, not read. A repository without code in those languages shows its
  commands and tools as not extracted, and one with them beside other
  languages says which languages its list covers. Commands and tools that
  hold only under a named assumption (the inferred tier) are shown with
  that assumption, separately from the fact answers.
- **TypeScript and JavaScript CLI commands and MCP tools are shown as
  inferred in this release.** Every commander and yargs command and every
  MCP TypeScript SDK tool is shown as inferred with its assumptions: each
  names that the program starts (EA-3) and that it runs as its source
  reads, its build steps, module loading and launchers changing neither
  which code runs nor in what order (EA-7), besides the assumptions its
  own code needs. None of them is part of a fact answer or a fact count,
  so a TypeScript repository's CLI and MCP tabs say "no fact" beside the
  inferred count. A fact tier for TypeScript is not offered
  ([ADR 0103](adr/0103-cli-and-tool-table-entry-points.md), Revision 4;
  developer decision 2026-12-10).
- **Some route paths are not known.** A router mounted through a form
  Graphvein cannot follow (a variable prefix, a wrapper function, an app
  started from a command line Graphvein does not read) keeps its route
  without a full path. The route is listed with "path not known" (or "path withheld"
  when, in Go, another pattern or route could answer the same path) or
  under unknown-prefix paths ([ADR 0084](adr/0084-unknown-prefix-paths.md),
  [ADR 0089](adr/0089-search-and-couldnt-read-endpoints.md)). For a router
  that nothing mounts, nothing shows whether it is served at all. A
  FastAPI route registered or included inside a function that nothing is
  proven to start (a test function, or an app factory started only from
  a CI workflow, a Playwright `webServer` command, a Makefile line with
  variables, `fastapi run`, uvicorn without `--factory`, or a
  `functools.partial` factory) keeps
  its path, marked conditional
  ([ADR 0096](adr/0096-fastapi-router-factories.md)).
- **Route order is not modelled.** When two routes can answer the same
  request, both are shown as candidates; which one the framework picks
  first is not decided ([ADR 0081](adr/0081-openapi-explorer-try-it.md),
  [ADR 0076](adr/0076-go-http-routers.md)).
- **Client URLs are evaluated only in simple forms.** URL builders,
  interceptors, `Request` and `URL` objects and most values that flow
  through local variables are not evaluated. Such calls are marked dynamic and do
  not link ([ADR 0018](adr/0018-client-calls-and-cross-boundary-linking.md),
  [ADR 0020](adr/0020-bounded-client-url-evaluation.md)).
- **A `NEXT_PUBLIC_*` base stays unknown.** Graphvein does not read the
  variable's value from `.env` files when it evaluates a URL. A base
  followed by a slash is an unresolved base and is matched on the path
  after it; a base joined without a slash, as in
  `${NEXT_PUBLIC_API_HOST}api/...`, makes the call dynamic, so it does not
  link ([client calls](extract/clients.md)).
- **`fetch` values known only at run time are not checked.** Header values
  and URL pieces whose text is only known at run time can still make a
  request throw for some values.
- **Path matching is case-sensitive**, even for Express routes that the
  framework matches without regard to case
  ([ADR 0018](adr/0018-client-calls-and-cross-boundary-linking.md)).
- **Generated clients**: hey-api and Orval clients are read; other
  generators and plugins are not, and their calls stay unresolved or
  dynamic ([ADR 0025](adr/0025-hey-api-generated-clients.md),
  [ADR 0027](adr/0027-orval-generated-clients.md)).
- **A declared wrapper is taken on your word.** For a function declared
  in `clients.wrappers`, Graphvein checks that the function exists and
  does not write its URL parameter, not that it sends the request the
  declaration describes: a declared function that sends nothing, or sends
  to another URL, gives calls the source does not support. Every such call
  and link says it rests on the declaration. A function that forwards to
  a declared wrapper is not a wrapper itself and needs its own declaration
  ([ADR 0097](adr/0097-user-declared-client-wrappers.md)).
- **Supabase**: `.rpc`, storage, auth and realtime calls are not modelled
  ([ADR 0077](adr/0077-nextjs-and-supabase.md)).
- **The generated OpenAPI document leaves things out.** Routes behind
  unproven mounts are listed under `x-graphvein.unresolved`, not in
  `paths`. A missing `security` entry means "not read", but generic tools
  read it as "no requirement". Request and response shapes are often
  partial ([ADR 0081](adr/0081-openapi-explorer-try-it.md)).

## TypeScript and JavaScript call binding

- **Calls Graphvein cannot bind stay unresolved.** Calls through
  parameters, destructured names, `this` outside a class method, names
  that are written after their declaration, or code under `with` or
  `eval` have no edge: a missing edge, not a wrong one
  ([ADR 0011](adr/0011-typescript-javascript-object-owners-and-repeated-declarations.md)).
- **Dispatch is static.** `this.m()` resolves to the class's own method;
  an override in a subclass gets no edge.
- **Writes Graphvein does not follow are not seen.** A method replaced
  through a mixin that receives the object as an argument, through
  `Object.setPrototypeOf`, or from another file still shows the original
  method as the target. A plain call through a named import
  (`import { m } from "./api"; m()`) still resolves to the export after
  the same file writes `api.m = f` through the namespace.
- **Writing members through an unknown receiver costs edges.** A file that
  writes `target[key] = value` (or `api.m = f` on an imported module)
  through a receiver whose owner is not known leaves that file's member
  calls with the written name unresolved (all of them for a computed
  key): missing edges, never wrong ones.
- **Repeated names.** When a file declares several functions with the same
  qualified name (common in minified bundles), calls to that name stay
  unresolved.

## Schema

- **SQL migrations are judged under Postgres rules.** Graphvein predicts
  which migrations may fail, but the prediction is not exhaustive: a
  migration that Postgres would refuse can still show as applied
  ([ADR 0051](adr/0051-schema-claim-contract-and-postgres-oracle.md)).
- **Existing data is not evaluated.** Adding NOT NULL, a key or a CHECK
  to a table that holds rows is shown as "may fail", even when the rows
  would pass ([ADR 0051](adr/0051-schema-claim-contract-and-postgres-oracle.md)).
- **Extensions, functions and triggers are opaque.** What `CREATE
  EXTENSION`, function bodies and triggers create or change is not known;
  later tables are marked partial or opaque
  ([ADR 0047](adr/0047-sql-migration-schema.md)).
- **Statements Graphvein cannot read** make the rest of the migration set
  partial. Tables made with `LIKE`, `INHERITS`, `PARTITION OF` or `OF`
  have no columns ([ADR 0047](adr/0047-sql-migration-schema.md)).
- **Some tools are found, not read.** Alembic and Diesel migrations, and
  SQLAlchemy declarative, `Mapped` and Core tables, are listed as "not
  read" ([ADR 0053](adr/0053-python-model-syntax-payload.md),
  [ADR 0055](adr/0055-schema-assumptions-and-model-tables-in-the-api.md),
  [ADR 0062](adr/0062-diesel-models.md)).
- **ORM versions are assumed.** Model facts follow the pinned versions of
  each tool; the assumption is shown on every table. Column order and
  generated constraint names are never claimed
  ([ADR 0054](adr/0054-model-defined-schema.md),
  [ADR 0058](adr/0058-model-record-kit.md)).
- **MySQL, SQL Server and CockroachDB are mapped, not checked** against a
  real database; their facts carry the "unverified" chip
  ([ADR 0057](adr/0057-prisma-models.md),
  [ADR 0066](adr/0066-precision-labels.md)).
- **A column's source is its definition.** A later ALTER changes the
  column's facts but not the content hash of its definition, so the view
  can call the definition unchanged while the column's meaning changed
  ([ADR 0048](adr/0048-schema-read-api.md)).

## Project mode

- **Links without declarations rest on path matching.** A frontend that
  also calls a third-party API with paths like a member's routes can link
  wrongly. Such links are labelled inferred and show the assumption
  ([ADR 0075](adr/0075-multi-repository-projects.md)).
- **Base URL suggestions** read env files, Compose files, dev-server proxy
  configs and literal build-time defines only; Kubernetes and reverse-proxy
  configs are not read.
- **A rename on disk is not recognised.** The old member's index stays
  until `graphvein project forget` removes it.
- **Members indexed by an older version** may show ambiguous or unproven
  calls until they are re-indexed.

## Change impact

- **Impact is a lower bound.** Unresolved calls are counted as possible
  missing callers; they do not prove the impact boundary is complete
  ([ADR 0009](adr/0009-graph-read-queries-and-cli.md)).
- **Deep walks stop at a cap.** A walk that reaches the node cap says so;
  it never reports "nothing beyond"
  ([ADR 0056](adr/0056-change-journal-and-impact.md)).
- **Extractor upgrades and relinking** between two runs cannot be told
  apart; they are shown together. A run made from a working tree with
  uncommitted changes has no commit to re-index
  ([ADR 0056](adr/0056-change-journal-and-impact.md)).
- **Pins carry no author** and the change journal is not branch-aware; in
  team mode a teammate's run on another branch appears like any run.
- **React components wrapped in `memo` or `forwardRef`** are not followed
  by impact.

## Indexing

- **Very large TypeScript monorepos can run out of memory.** An index run
  holds the facts of every file until it links them, so the repository's
  live data must fit in memory. Every graphvein command sets a soft memory
  limit: 70% of the cgroup memory limit on Linux (a container's limit,
  for example) or of physical memory, whichever is smaller. A
  `GOMEMLIMIT` value replaces it and `GOMEMLIMIT=off` disables it. On
  Windows and macOS a memory limit set on the process (a job object or a
  process limit) is not read; physical memory is the bound. The limit is soft: a repository whose live data
  does not fit is still killed by the operating system. During an index
  run the garbage collector's target is also lowered (`GOGC` 25 for a
  first index, 50 for a re-index; a `GOGC` or `GOMEMLIMIT` value of your
  own replaces it). How much memory a run needs grows with the number of
  source files it parses. A first index peaks at about 0.45 GB plus
  0.25 GB per 1,000 parsed source files (about 3 GB for 10,000 files),
  and up to about 0.45 GB per 1,000 files for TypeScript code with many
  routes or command-line programs; a re-index of an unchanged repository
  needs about four fifths of that (measured on Linux with four workers;
  other systems may differ somewhat). Excluding vendored and
  generated folders in `.graphveinignore` reduces what is held: one
  TypeScript monorepo of about 28,000 files, most of them in one vendored
  folder, finished within a 7 GiB memory cap once that folder was
  excluded (about 9,000 files left); with the folder, it did not finish
  within 12 GiB. A repository made of independent parts can also be
  indexed as a project (`graphvein index --project`), which indexes each
  member on its own ([ADR 0094](adr/0094-default-soft-memory-limit.md),
  [ADR 0075](adr/0075-multi-repository-projects.md)).

## Workspace and settings

- **Index freshness ignores settings.** When settings have changed since
  the last run, freshness can still read `fresh`; the settings state is
  reported separately ([ADR 0088](adr/0088-settings-editing.md)).
- **Runs from an external indexer** record no settings (shown as unknown)
  and no list of files without facts
  ([ADR 0088](adr/0088-settings-editing.md),
  [ADR 0089](adr/0089-search-and-couldnt-read-endpoints.md)).
- **Only the root `.graphveinignore`** is shown in settings; nested
  `.gitignore` files are not.
- **Several folders sharing one Postgres database** are separated by name
  only: the database cannot tell which folder a set of facts came from
  ([ADR 0087](adr/0087-multi-index-server.md)).
- **Folder names are matched by letter case only**: on macOS, the same
  folder typed in another Unicode form can become a second entry.
- **Search matches exact text**: "get user" finds only that text, not
  both words. Nested repositories are not listed
  ([ADR 0089](adr/0089-search-and-couldnt-read-endpoints.md)).
- **No authentication against other local processes.** The server binds
  to loopback and uses a session token, which keeps other web pages and
  remote machines out, not programs running as you
  ([ADR 0041](adr/0041-local-server-and-embedded-web-ui.md)).

## The MCP server

- **The test-code filter applies to results, not to the walk.** Caps,
  blind spots and near misses still count test code; a production node
  reached only through test code is marked `via_test_code`
  ([ADR 0082](adr/0082-mcp-server.md)).
- **A freshness check is reused for two seconds.** A tool whose rows carry
  no file state can report `fresh` right after an edit; `checked_at` and
  `reused` show the check's age.
- **Table use is over-reported where code is unbound.** Table access sites
  with no known package appear as "may also be used by" for every table
  their tool can reach: over-reported, never missed.
- **Near-miss lists stop at ten** candidates; the count is then a lower
  bound.
- **Endpoint rows** give the route declaration's file and line, not the
  handler's; the `endpoint` tool gives the handler.
- **In project mode**, `changes` reads one member's change set and does
  not cross links; `link_changes` names a changed link but not what
  changed in it; `find` needs the member's checkout.
