# Changelog

All notable changes to Graphvein are recorded here, in the style of
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow
[Semantic Versioning](https://semver.org/).

Each export from the maintainer's working repository adds one entry under
Unreleased.

## [Unreleased]

## [0.4.5] - 2027-01-01

After the update, run `graphvein index` once for every repository and project. It
corrects the login checks and the links named under Fixed, and it reads everything
that is new here.

### Security

- More passwords and tokens are hidden in the code view, the text search, decision
  records and the answers to coding agents: those written over several lines or in
  lists, in comments, in options of commands, in headers such as `Authorization`, in
  calls, templates and SQL seeds, and in Markdown (ADR 0157). Of 108 test files with a
  password in different forms v0.4.4 showed a value in 71. The index did not hold these
  values, so the update alone corrects this.
- The server's answers hold no plain hash of a file any more. With the rest of the
  file's text it let somebody confirm a guess at a hidden password.

### Added

- Callers for calls outside functions, in TypeScript, JavaScript and Go: in a route
  handler written in place, an exported constant, a class field, a test or at the top
  of a file (ADR 0148). seerr: 2,050 of 2,724 calls in production code have their
  target (1,152 before).
- `new X()` leads to the class and its constructor in TypeScript and JavaScript.
- `graphvein callers` lists the places that hand a Go function over as a value, such
  as `m.Post("/x", handler)`, and finds a tRPC or Effect RPC procedure by the path
  that its clients use. Gitea: 1,398 of 1,405 route handlers have such a place or a
  caller (69 before).
- Programs written with Effect 3 and 4: requests of the HTTP client, the routes of
  `HttpApi` and `HttpRouter`, commands and MCP tools (ADR 0153). T3 Code: 146 routes
  and 101 of 105 tools; opencode: 216 of 217 routes; Cap: 218 of 218;
  kaneo: all 105 commands.
- Messages between the windows and the main process of Electron apps, linked by the name
  of their channel, also through preload scripts and functions of the project (ADR 0155).
  goose: 60 of 62 messages and 127 of 127 calls of pages; VoiceStudio: 110 of 110 and 165
  of 165; T3 Code: 139 of 148 and 121 of 121. Most links are inferred and name what they assume.
- Express apps and routers that a project's own functions make, Next.js
  configurations wrapped by plugins such as `withSentryConfig`, addresses in settings
  objects such as `createEnv`, and the Prisma client of another package of the
  repository (ADR 0151). Ghost: 336 of 417 routes (1 before); langfuse: 237 of 237
  Next.js routes (none before) and 2,058 of 2,340 places that use a table (444 before).
- Current syntax of TypeScript and Go: tagged templates with type arguments,
  `typeof import("x")` as a type argument, Go 1.26 `new(expr)` and Go 1.27 methods with
  type parameters (ADR 0152). Files with them were left out before: 190 in T3 Code,
  134 in langfuse, 57 in Gitea and 30 in Ghost.
- Tables from previews of Drizzle 1.0, from the `Drizzle.Schema` resource of Alchemy
  (ADR 0059) and from the Prisma schema of a Python project. AutoGPT: 125 tables
  (3 before).
- `access.tables` in `graphvein.yaml`: an object of the project that holds the
  permission of each procedure or route counts as its login check, "declared by you"
  (ADR 0154).
- The architecture map shows the role of each component and why it has it; databases,
  queues and gateways that a Compose file starts; and, under "All", every repository of
  a project on one map (ADR 0156).
- Libraries that are found and not read are named on every page whose list they
  shorten, with the number of files that use them, in the answers to coding agents and
  in exported files (ADR 0147). Routes that a project registers through a router of its
  own are counted with their file, and SQL migrations of tools such as goose and
  golang-migrate are named with their folder.
- The code around a password, a published port and a call to an outside system opens in
  the Security tables, with stars for every value Graphvein recognises (ADR 0157).
- `graphvein connect` connects VS Code, VS Code Insiders, Cline and Kilo Code (ADR
  0129).
- `graphvein index` writes a line for each stage in a terminal, and `--force` indexes
  again without changes. The app has "Force re-index" and "Re-index all".

### Changed

- The architecture map stands in fixed layers. A card keeps its place when you select,
  zoom or open something (ADR 0156).
- A run that finds nothing changed ends after comparing the files (ADR 0149).
- The app draws a page from the index at once and compares the files beside it. The
  first answers of the Overview are saved with an index of 64 MB or more, and a
  request is finished when its page has gone (ADR 0149).
- The parse cache is a file of its own, `index.db-cache`, which can be deleted while no
  index run is going on (ADR 0150). The first index run rewrites the index file without it. With
  Postgres it stays a table.
- A call stands under "Possible route, not linked" when one route fits it but the start
  of an address is not known, or code that is not read may answer first. It was "unmatched" before.
- Places of passwords found by their name have the confidence 0.6 (0.9 before), after an
  independent sample of code, build and deployment files in which 46 of 60 held one. Stand-ins such as
  `mock-api-key`, names of variables and examples that a script prints are not listed any more.
- What only imports a file that calls a changed function is not counted as reached by
  the change any more, in TypeScript, JavaScript and Python.

### Fixed

- A route that takes every address (`/`) got calls that were meant for another server of
  the same repository. It gets one now only when something says that the caller talks to
  its server, and the link names that assumption.
- "Login check seen" on a route or tRPC procedure without one: where several callers
  share one function that makes the routes, each path has its own result now, and a
  check that is called without `await` counts for nothing (ADR 0131).
- "None seen" on a route that refuses through a method or helper of the project: the
  helper is read, or the route is "not known" and names the line.
- Routes of an Express app that is mounted in a form Graphvein can't read had a full
  path and "none seen". They have no full path now.
- An OpenAPI description was linked to the routes of any repository of a project with
  the same methods and paths. It needs evidence of its server now, or a `consumes` entry
  (ADR 0151). Sock Shop had 13 such links, all wrong.
- Test code under names of the project's own, such as `*.servertest.ts`, stories and
  Rust modules under `#[cfg(test)]`, counted as production code. Graphvein reads the
  lists of vitest, jest and Playwright and who uses a file (ADR 0146).
- `graphvein index` ran out of memory on Rust programs with a long condition such as
  `a && b && c ...`, from v0.4.1 on.
- The map could fail with "Invalid hitboxes" in a large repository.
- `graphvein serve` did not start on an index of v0.4.2 or older. It opens now and offers a re-index.
- Try it out suggests the port that the code or the Compose file names, and a framework's
  usual port only without one.
- Scopes of FastAPI's `Security()` stand in the OpenAPI document.
- A dependency from a folder of the repository was shown as a package from outside.
- A call whose first segment is open, such as `` `${API}/${x}/edit` ``, is not linked to
  one of several resources any more.
- `graphvein export --format csv --out x.csv` wrote a zip under that name. The file ends in `.zip` now.

## [0.4.4] - 2026-12-28

After the update, run `graphvein index` once for every repository and project. It
replaces what the second point under Security names, and it reads everything that
is new here.

### Security

- Passwords and tokens are masked in files whose names have two letters, such
  as `ci.yml`, `db.yml` or `qa.yml`, and in code below a folder named
  `messages`, `lang` or `language`. v0.4.3 took these files for translations
  and masked only what is recognisable without its name, so `DB_PASSWORD: ...`
  in `ci.yml` appeared in the source view, in the text search and in answers to
  coding agents. The stored index didn't hold these values.
- The message about a Compose, Kubernetes or OpenAPI file that cannot be read no
  longer quotes the file. In v0.4.3 a line such as `PASSWORD: *Summer`, which
  isn't valid YAML, put the value into that message and so into the stored index.
  A new index run replaces it.

### Added

**Install and connect**

- Install with one command: `npm install -g graphvein`, or `npx graphvein` to
  try it, on Windows, macOS and Linux (ADR 0129). The npm packages hold the
  program of the release's archives and are published with provenance.
- `graphvein connect` connects Claude Code, Codex, OpenCode, T3 Code and Google
  Antigravity to an index. It shows the change, makes it only after a yes, and
  keeps a copy of the settings; `--remove` undoes it.

**Understand a project**

- Decision records: the section Decisions lists the records of a repository
  with status, date and what replaced them, and a route's page names the
  records that mention it. Jump-to finds a record by its number or title, and
  coding agents get them from the MCP tool `decisions` (ADR 0138).
- An overview page in words, written by your own coding agent: `graphvein task show
  overview` prints the facts and the rules, `graphvein task submit overview` checks
  that the code named behind every statement exists (ADR 0132, ADR 0133). The
  agent is asked to name the comment or document that a statement rests on, and the
  facts say where uses of a table could not be read. The Overview shows the page in a second tab. Graphvein itself calls no model;
  `understanding.allow: off` in `graphvein.yaml` switches it off for a repository.
- tRPC procedures and the calls that reach them, from hooks, clients and
  server-side callers (ADR 0104). dokploy: 652 procedures, 1,497 linked calls;
  karakeep: 152 and 853.
- Effect RPC procedures, their handlers and the calls that reach them, for
  `@effect/rpc` and `effect/rpc` (ADR 0137). T3 Code: 643 linked calls;
  livestore: 81; bark: 78.
- Supabase SQL functions (`rpc`), edge functions (`functions.invoke`) and storage
  buckets, linked to the code that uses them and listed in Schema (ADR 0130).
- Parameters, bodies and responses of Spring MVC routes, in the Explorer and in
  the OpenAPI document (ADR 0139).
- Python: a function that reads an object through a SQLAlchemy or SQLModel
  session and then changes or deletes it is linked to the table it writes:
  `item = session.get(Item, id)` followed by `session.delete(item)`, or by a
  changed column and `session.add(item)` or `session.commit()`. The object may
  also come from a `select`, a legacy query, a loop over a result, or a
  function whose return annotation names the model (ADR 0110 Revision 5).
- Text search in Jump to: "Text in files" searches the indexed files from the
  same field as names and paths, and names the function or route around each
  match (ADR 0127).

**Review security**

- Login checks for each route, tRPC procedure and Next.js server action: whether
  a check was seen before the work is done, none was seen, or it is not known and
  why (ADR 0131). Read for Express, Next.js, FastAPI, Axum, gin, chi, echo,
  `net/http` and Spring MVC. The API page has a filter, an export and your own
  marks for checks that Graphvein can't read; `graphvein access` writes the same
  as CSV or JSON. Where several checks stand before a route, each says which routes it
  covers and what it asks for beyond a login.
- Login checks across services: a check that asks another service names both
  places, and a route without a check of its own says who calls it and whether
  those callers have one.
- Security: a section that lists what the code and the deployment files declare.
  It shows first the routes that write to a table without a login check seen, the
  places of passwords and tokens (name, file and line, never the value) and the
  databases that Compose files publish on every address. The counts beside it
  open the tables of login checks, passwords and tokens, outside systems the code
  calls, published ports and routes without a caller. The same facts are in
  `GET /api/v0/security` and, for coding agents, in the MCP tool `security`
  (ADR 0142).

**See what is missing, and hand results on**

- What Graphvein couldn't read: one row for each cause, those that matter most
  first, with what it means and whether an answer of yours helps. A row opens the
  few places that matter and the questions about them, then the whole list. It
  also names languages whose function calls are not read, such as Java, files in
  languages without a reader, such as Vue, and TypeScript configurations that
  build on a package outside the repository, with the number of imports that have
  no target because of them. Coding agents get the same rows from `unresolved`;
  `GET /api/v0/unread` keeps its form (ADR 0145).
- Folders left out because of their name, such as `vendor`, are named when Git
  tracks source files in them, and can be brought in from the page or with a line
  in `.graphveinignore`. A folder named `build` that holds source code is read
  (ADR 0144).
- Export tables for people without Graphvein: security, routes with their callers,
  database tables with the code that uses them, decision records and links, as an
  Excel workbook, CSV or JSON. The first sheet explains the words, names the commit
  and says what was not read. In the web UI it is the button at the end of a
  section's title row, in the terminal `graphvein export` (ADR 0143).
- Four colour sets, each light and dark, in Settings, Appearance: Ink (the
  default), Paper, Forest and Indigo (ADR 0141).

### Changed

- A `tsconfig.json` that extends a published configuration, such as
  `@tsconfig/next`, `astro/tsconfigs/strict` or `expo/tsconfig.base`, is read at the
  release the lockfile names, so imports through path aliases and packages of the
  repository get their target (ADR 0070). rallly: 6,108 more imports, karakeep: 4,092.
- Supabase clients that are created on first use, handed on as parameters, class
  fields or hook results, or created in an edge function are followed for table
  calls too (ADR 0130). wacrm: 372 links between functions and tables (9 before).
- The code icon and the editor's logo stand beside the files and lines that the
  views name: the code opens on the spot, the logo opens your editor.
- The CSV file of the Links tab in Architecture became an export as Excel, CSV or
  JSON, with columns in plain words. A text that starts with `=`, `+`, `-` or `@` no
  longer runs as a formula when a spreadsheet opens the file.
- Your own request helpers: an entry can name a text in front of the path
  (`prefix`), a property that the function unpacks, or a component's attribute,
  and "Add a helper" lists the functions to choose from (ADR 0136).
  nginx-proxy-manager: 67 calls with a path after five entries (0 before).
- A route's page is shorter: the login check, shared code, request and response, and
  the OpenAPI entry are one line each that opens to its details, and stays as you
  left it.
- Every confidence that Graphvein sets has one decimal: a command or tool found by
  rules that held in 30 to 34 checked cases shows 0.9 instead of 0.85. The numbers of an
  external indexer stay as they come.
- Indexing takes less time. Against v0.4.3 the first index of langflow took 19 %
  less, of mall (Java) 22 % and of seerr 19 %, on one Linux machine; a run
  without a change took 10 to 23 % less for langflow, mall and seerr. The peak
  memory of an index run is up to 12 % higher in large repositories.
- New default colours, app icon and logo.
- The editor Cursor is listed under its new name, Grok Build (formerly
  Cursor). Your saved choice and `ide: cursor` in `graphvein.yaml` work as before.

### Fixed

- A call of a function that returns a function, such as
  `get("/api")("/items")`, is read with the arguments of both calls.
  `get("/items")` alone no longer gives a link.
- An import of `posix`, `pwd` or `linecache` in a Python repository that has a
  module of that name: `linecache` leads to the repository's file, and the link
  of the other two says that it rests on Linux or macOS.
- `graphvein mcp` answers every request it has read before it ends when the
  client closes its input.
- Small amber text and the numbers on the map's badges are readable: a contrast
  of at least 4.5:1 (2.0:1 before for amber text on white).

## [0.4.3] - 2026-12-26

### Security

- Passwords and tokens that Graphvein recognises in source code are masked
  before they are stored (ADR 0122). v0.4.2 stored the user name, password
  and query of a URL in a call, and other string literals of the code in the
  cache. A credential it does not recognise is stored like any other text.
  Run `graphvein index` once for every repository and project; with
  Postgres, run `VACUUM FULL` afterwards, and replace credentials that were
  in a shared database.
- Try it sends only to the address, and with the login, that the page
  shows (row TI-57). In v0.4.2 a tab left open while an environment's
  address changed in its file could send a GET request to the new address
  while it showed the old one.

### Added

- Spring MVC routes from annotated controllers, with the path prefix of the
  committed configuration (ADR 0118), and Maven and Gradle build files read
  as text (ADR 0117): Java modules are components of the architecture map.
- Servlets and JSP pages found, not read, counted on the API page.
- The service of a route, where Compose files build two or more services
  that have routes (ADR 0116): a filter in API, Explorer, Changes and "What
  Graphvein couldn't read", one OpenAPI document per service (`graphvein
  openapi --service`, `--out-dir`), an address and a login per service in
  Try it, and "Name this service" (`services.folders` in `graphvein.yaml`).
- Links to a named service by the addresses you list for it, marked
  "declared by you" and shown in a preview first (ADR 0121).
- AngularJS `$http` calls, followed through the nginx service that serves
  their page (ADR 0113), and nginx locations with a login check. robot-shop
  with the Spring routes: 21 linked calls (4 before), 31 routes (22 before).
- Text search: `search_text` over MCP and `graphvein search` in the terminal
  find a text or a regular expression in the indexed files and name the
  function or route around each match (ADR 0127). Recognised credentials are
  masked and cannot be searched for.
- What Express, gin and chi middleware reads and answers before the
  handler, the state "none used in the handler", and a new operation page in
  the Explorer (ADR 0119).
- Alembic migrations of Alembic 1.18 to 1.20, read without running them
  (ADR 0111).
- SQLAlchemy: queries in the older style (`session.query`, `Model.query`),
  annotation aliases and column helpers (ADR 0110 Revision 4). redash: 191
  read links (7 before), 162 columns (88 before, 50 now with an inferred
  name).
- Routes without a linked caller say which calls may still reach them and
  which client code is not read, in the UI, the command line and over MCP
  (ADR 0114).
- CommonJS `require`, `module-alias`, axios objects passed between modules
  and workspace packages without a committed build output (ADR 0112, ADR
  0070 Revision 2). LibreChat: 359 links (26 before).
- Go: more forms of routers in struct fields, path prefixes that are
  constants of another module, and empty gorilla/mux paths (ADR 0076
  Revision 5, ADR 0101 Revision 4). Mattermost: 694 API routes below an
  unknown prefix (30 before).
- API client classes (an axios instance or a wrapped `fetch` in a class) and
  `useSWR` with a named fetcher or the application's provider (ADR 0125).
  seerr: 308 links (174 before).
- API calls whose path is handed to a function, a hook or a component
  (`save({ path: '/name' })`, `useDiscover('/api/movies')`,
  `<Slider url="/api/tv" />`), shown where the path is written (ADR 0128).
  seerr: 346 links with both, owncast: 127 (68 before), all checked against the
  source and correct.
- `import { create } from 'axios'`, read as `axios.create`.
- Go routes behind a base path from configuration (`basePath + "/cart"`, a
  group or a stripped prefix): listed with the known part of the path, and
  the value in front of it named (ADR 0124).
- Commands and MCP tools registered in a form Graphvein does not read: named
  with a count as "found, not read" in the CLI and MCP tabs, on "What
  Graphvein couldn't read" and over MCP, instead of "none found".
- Frontend addresses written in pieces: relative addresses with a `<base
  href>`, constants of the bundler's configuration, class fields, and axios
  interceptors that write a prefix or a base (ADR 0120).
- The assumption of a link whose address starts with a setting Graphvein
  cannot read, named on the link ("`API_URL` holds no path, so `/items` is
  the whole address").

### Changed

- Graphvein finds far more callers of Go methods. It now follows the declared
  type of variables, fields and results, and reads calls inside function
  literals. In miniflux, 633 of 917 methods now show a caller (171 before), in
  owncast 701 of 1,969 (315 before). Calls into another module of the same
  repository are linked too, where a `go.work` or a `replace` line makes the
  build use its folder. Calls through an interface still aren't linked.
- MCP: a target that names nothing is answered with the nearest names and the
  lines that hold the text instead of an error. `callers`, `source` and
  `table` answer for each of up to five nodes with one name. A file, a line
  of it and a name in it are targets (ADR 0127).
- MCP: `overview` and `unresolved` are short by default. langflow: 14,400 and
  11,900 characters (65,900 and 64,400 before); `detail: "full"` gives
  everything.
- Faster indexing of large repositories (ADR 0115, ADR 0094 Revision 3).
  langflow: first index 137 s (216 s before), update after one changed file
  64 s (102 s before), memory about the same; means of two runs of each
  version on the same 4-processor machine, which also did other work.
- API descriptions in YAML of several megabytes are read much faster:
  growthbook's first index takes 117 s (437 s without this change).
- The architecture map of a repository with more than 14 parts: short
  cards, external systems in blocks, the band of libraries closed.
- The callers list shows a caller, its place and what changes its meaning;
  details are icons with a tooltip.
- The number beside a link is explained as "Higher numbers mean stronger
  evidence for a link. The number isn't a probability."
- Links behind an environment variable that is not known have 0.8 instead
  of 0.9; behind any other setting, to an application's own route through a
  setting, and with a relative address 0.3 (ADR 0120). langflow's 760
  documentation examples go to 0.8.
- An assumption that several items of a list share is stated once, above
  the list; the Impact tab states it once above its groups.
- Models that an Alembic revision defines for its own use are no tables of
  today's schema. mealie: 69 tables (101 before).
- The store has a new schema version (7): v0.4.2 and older versions cannot
  open it after the first index run.
- The extractor version is `extractors-71`: the first index after
  upgrading parses every file again and rebuilds the caches.

### Fixed

- A call of a local variable or parameter with the name of a function was
  sometimes stored as a call of that function (Go, Python, Rust).
- Links: a route of a Go server that only a test starts takes no call of the
  application (onyx: 60 wrong links). An OpenAPI document of which only one
  route that answers every method matches is not linked to it.
- FastAPI: a page mounted at `/` by a helper function took the path of routes
  that are added before it. mealie: 171 routes with a full path (1 before).
- Links: a route that accepts every path takes a call only with evidence
  that the calling code talks to its program (row LF-4). A call through an
  axios client whose address is changed in a way Graphvein cannot follow is
  not linked, and one with a place that was not read has a lower confidence.
- A base address that names another host keeps it: its calls no longer link
  to the repository's own routes as if the host were not there. A base with
  a written path is no longer left out (ADR 0120).
- Some Go programs built with cobra, among them the GitHub CLI, memos and
  jaeger, showed no commands in v0.4.2. They're shown again, and more
  programs are read than before.
- A default address in code is used only when nothing that may run the code
  sets the variable. `service.namespace` of a Kubernetes Service is no
  external system.
- A configured base address that ends in a slash, joined with a path that
  starts with one, gives `//`: such a call is no longer linked to the route
  with one slash, and "What Graphvein couldn't read" names the path sent
  (ADR 0123).
- Go: two owners created in one statement were read as one, which could
  give a wrong route path.
- SQLAlchemy: an annotation that could not be resolved was read as not null
  and without keys; an annotated foreign key without a type had the
  annotation's type instead of its target's; `from_statement` kept the read
  of the replaced select.
- Two crashes while indexing (a cast argument with a comma, an unterminated
  string in `Object.assign(`), and an index run that did not end in
  reasonable time on a very large minified script.
- MCP: whole-number arguments written as `3.0` or `1e2` are accepted again;
  0.4.2 refused them.
- Documentation: how many frontend calls get a link is counted from the
  source code now. v0.4.3 links 96% in langflow, 95% in seerr and 87% in
  owncast. The figures of v0.3.0, v0.3.1 and v0.4.0 left out calls and are
  replaced; the evidence page says which.
- Documentation: a comparison with two similar tools on 35 questions, with the
  questions, answers and verdicts
  ([data](docs/evidence/comparison-v0.4.3.md)).

### Known limits

- Java: only annotated Spring MVC controllers give routes; no Java HTTP
  client, no JPA model and no request or response shape is read.
- Services come from Compose files only; a listed address links calls of
  its own repository only.
- FastAPI middleware is not read.
- Go calls through an interface aren't linked; a call on an object in
  TypeScript or Python is linked to its method only in simple cases.
- 50 routes of opencloud and pomerium that 0.4.2 listed with a path, or a
  part of it, have none: code in these repositories may replace their router.
- langflow's three Alembic tables stay partial.

## [0.4.2] - 2026-12-21

### Added

- Documentation examples as their own scope: client calls in a root
  `docs/` or `doc/`, Docusaurus `versioned_docs/version-*` or a root
  `website/docs/` are labelled documentation examples (ADR 0109). The API
  view and the MCP answers count production code and say how many
  documentation callers they leave out; "Include docs examples" (`docs=1`)
  and the MCP scope `with_documentation` add them back; a documentation
  caller in the full list carries a `docs` badge. New `graphvein.yaml`
  keys `docs.include` and `docs.exclude`. Matching is unchanged. langflow:
  898 of 1,167 client calls are documentation examples; production 269
  calls, 170 linked.
- SQLAlchemy models (ADR 0110): declarative classes, Flask-SQLAlchemy 3.1
  `db.Model`, mixins, inheritance, Core tables, `__table_args__`,
  `functools.partial` column aliases and the audited
  `flask_login.UserMixin` and `generic_repr`, at SQLAlchemy 2.0 and 2.1,
  with per-dialect types, server defaults and nullability (an optional
  primary key is nullable on SQLite, not null on Postgres; the schema grid
  shows both). Code-to-table links for SQLAlchemy classes, with eager
  loading listed as candidates. Compared with SQLAlchemy's own catalogue
  at 2.0.59 and 2.1.10 on the test models, no disagreement. polar
  `server/`: 124 tables, 1,530 columns, 261 foreign keys.
- Next.js `NEXT_PUBLIC_*` path values from the app's committed env files,
  in the files `next build` compiles, refused where a build place sets
  the variable (rows NE-1 to NE-3, ADR 0112); checked against `next
  build` 16.2.10 and 15.5.29. Links under NE-V1 carry the checked band
  (0.9), a value from a local file 0.3.
- Fetch wrappers whose init object comes from `const { method, ... } =
  options` (rows DO-1 to DO-4). owncast: client calls 213 to 274, linked
  production calls 25 to 68; the 43 new links judged correct by an
  outside reviewer.
- Go: a gin engine on the `DefaultServeMux`, whose other registrations
  are the module's and the audited standard library patterns (GR-C7,
  assumption GR-V7); `(router, error)` factories whose callers check the
  error (GR-V8); routers in struct fields, per owner (GR-F1 to GR-F3,
  GR-V9); cobra command tables read element by element (ECB-K4) and
  command names no longer refused by unrelated stores; Go client wrappers
  over a `*url.URL` field (OB-GO5), their base unplaced. ollama: 122 of
  159 routes with a full path (82 of 160 before), 19 CLI commands (0
  before), 74 Go client calls (49 before).
- Express router factories, awaited or async (rows EF-1 to EF-5), and
  FastAPI registrations on a helper's parameter (FP-1); every other
  FastAPI registration Graphvein cannot read, and every websocket route,
  is listed on "What Graphvein couldn't read" (`registrations_not_stored`).
- Frameworks found, not read, from `pom.xml`, `build.gradle(.kts)` and
  `composer.json` (Spring, Hibernate, Jersey, Micronaut, Quarkus, Symfony,
  Laravel, Doctrine and others); a manifest with declarations Graphvein
  does not read is "read in part".
- Outgoing calls: a declared `clients.env_bases` value with an http(s)
  host places a server-side call by host and port (row SI-D4);
  `skaffold.yaml` artifacts and `docker build` lines of committed scripts
  and Makefiles join an image to its folder (KS-19 to KS-21). 9 links of
  this kind on a public demo judged correct: limited band, 0.6.
- MCP: `unresolved` takes a file filter; `index` names the run's commit;
  paged answers name the list they page; answers name the frameworks
  found, not read, that they do not cover.
- Portable copy: a `graphvein-data` folder beside the program holds the
  settings and new indexes, with same-drive paths stored relative;
  `graphvein store portable on|off` and Settings, Storage move the
  indexes after a preview (ADR 0093 Revision 1).

### Changed

- "Help Graphvein read more": server-side calls already placed by
  deployment files are not asked about (langflow 26 questions to 23);
  only answers that place a call are offered, with their gain; a
  declaration that places nothing says why; previews use the index's own
  rules; Go and Rust environment reads name their variables.
- A generic editor icon for editors without a logo; a timed-out status
  request says Graphvein is still working.
- The extractor version is `extractors-70`: the first index after
  upgrading parses every file again and rebuilds the caches.
- SQLAlchemy moved from "found, not read" to read; Alembic stays found,
  not read.

### Fixed

- Express: an async router factory used without `await`, and a
  generator, gave paths Express never serves (it throws at `use`); a
  registration added outside a factory's body to one call's router was
  stored on every call's router.
- FastAPI: a registration, include or mount through a name rebound later
  in its scope used the name's last object.
- Go: a `ServeMux` path is refused when a sibling may match it with a
  trailing slash added (the mux redirects).
- SQLModel: an index or unique constraint with a dialect predicate
  (`postgresql_where=`) was claimed as a plain index.

### Known limits

- Alembic migrations are found, not read.
- Routes in documentation folders are not labelled, and the architecture
  view counts documentation calls.
- Paths and links resting on GR-V7, GR-V8 or GR-V9 are not yet checked on
  real code; mattermost's main API tree stays unmounted.
- LibreChat's wrapper calls and `~` alias are not read.
- Memory against v0.4.1, one pair per repository: within -1% and +5% on
  first indexes, polar's re-index +8% memory and +12% time.

## [0.4.1] - 2026-12-15

### Added

- CLI commands and MCP tools in Python: click and Typer (also
  `typer-slim`) commands and the tools of the MCP Python SDK (`mcp`) and
  FastMCP (also `fastmcp-slim`), at the releases the API audit read. Every
  Python command and tool is inferred: each names EA-3 (the program
  starts) and EA-7 (it runs as its source reads), besides the assumptions
  its own code needs; the CLI and MCP tabs say "no fact" beside the
  inferred count (ADR 0103 Revision 5). 266 claims of four public
  repositories read against their source, all correct; Typer and the MCP
  Python SDK are checked on real code for their main assumptions, click
  and FastMCP are not yet.
- CLI commands and MCP tools in Rust: clap's derive and builder and
  rmcp's tool routers, as facts where the forms read prove them, with
  startup code Graphvein cannot follow, clap's parse-time checks and
  macros it has not reviewed put in the inferred tier under a named
  assumption (ADR 0103 Revision 6). 66 claims of six public repositories,
  all correct; clap is checked for EA-3 and EA-5 and has limited evidence
  for EA-1.
- Outgoing HTTP calls in Go (`net/http`, `httputil` reverse proxies),
  Python (`requests`, `httpx`, `aiohttp`, `urllib`), Rust (`reqwest`,
  `ureq`, hyper) and TypeScript and JavaScript code proven to run in
  Node.js (also got, ky, undici, node-fetch and npm `request`), with each
  client library's own URL joining (ADR 0107).
- Service identity: a call's base is placed on a project service from
  Docker Compose (`environment`, `env_file`), `.env` files, Dockerfile
  `ENV` lines and plain Kubernetes Services, Deployments and ConfigMaps,
  and links to that service's routes as an inferred link with its
  assumption. nginx, Traefik labels, Envoy static routes and Kubernetes
  Ingress are read as inferred gateway hops. A call to a literal public
  host is an external system, drawn on the architecture map and listed in
  the API view and over MCP. A base Graphvein cannot place makes the call
  `unplaced`, with its reason and, where one route matches, a suggested
  target; it is never linked by path alone. Values of secret-looking
  keys, URLs with credentials and any value that is not a host or a plain
  URL are never stored or shown.
- "Help Graphvein read more" on the "What Graphvein couldn't read" page:
  ranked questions (route prefix, environment base, client wrapper,
  unplaced outgoing call, service base, folder to leave out), answers
  chosen from presets the index found, a preview of every call or route
  an answer changes, and a confirm that writes `graphvein.yaml` or
  `.graphveinignore` with the guarded edit. What an answer makes is
  inferred and labelled "declared by you"; every answer can be changed or
  removed (ADR 0108). New `graphvein.yaml` keys `routes.prefixes`,
  `clients.env_bases`, `clients.external_bases`, `clients.example_bases`,
  `clients.request_helpers` and `clients.service_bases`. The MCP server
  has a read-only `unknowns` tool.
- SvelteKit 2 `$lib` and `kit.alias` imports resolve through the
  configuration `svelte-kit sync` writes for the locked release (2.0.0 to
  2.70.4), read from `svelte.config.js` without running it and checked
  byte for byte against SvelteKit. On Open WebUI, linked client calls
  went from 2 to 503.
- README and website: a short clip of Graphvein on a real repository at
  the top; the site loads its video only when reduced motion and data
  saving are off and the connection is not slow, and shows a still image
  otherwise. Feature sections for commands and tools in four languages,
  services and their outgoing calls, and "Help Graphvein read more".

### Changed

- Lower peak memory for a first index: each parsed file's facts are
  staged in the store's fact cache and read back once parsing is done
  (ADR 0094 Revision 2); output is byte-identical. Against v0.4.0,
  medians of three pairs: first index peak memory -14% to -28% (langflow
  2,224 to 1,919 MiB, polar 2,380 to 1,712 MiB); re-index -1% to +4%.
  Time: within -9% and +4% on four repositories; polar's first index
  takes 11% longer (its Python programs decode the cached Python data of
  the modules they import again). Rule of thumb in known gaps: about
  0.45 GB plus 0.2 GB per 1,000 parsed files.
- Lists show every row marker in a fixed slot at the row's end, muted
  until the row is hovered, focused or selected, with a legend of plain
  words and counts; rows no longer shift on hover.
- click, Typer, the MCP Python SDK, FastMCP, clap and rmcp moved from
  "found, not read" to read.
- The extractor version is `extractors-69`: the first index after
  upgrading parses every file again and rebuilds the caches.
- Dependencies: modernc.org/sqlite 1.64.0. Built with Go 1.27.5, which
  fixes four standard-library security advisories.
- Development dependencies: cross-spawn 7.1.2 and minimatch 11.0.10.

### Fixed

- A call whose URL piece is a parameter of the function around it
  (`` fetch(`/files/${path}`) ``) is no longer linked to a parameter
  route (`/files/{id}`) when a caller passes a value another route takes
  (`'search'`) or that holds a slash (`'user/search'`); it is reported as
  ambiguous, or unmatched, with the values, their call sites and the
  routes they reach (row CP-12 of client matching). On Open WebUI two
  calls lost a wrong link. Not covered yet: a call with several path
  alternatives, a piece under `encodeURIComponent(...)`, a member, a
  parameter the function writes or destructures, and a project with link
  scopes, where such a call can still be matched across members.
- A call whose path the client sends with `//` or a `.` or `..` segment
  is unplaced with its reason instead of being matched against a route
  it may not reach.

### Known limits

- Python commands and tools are inferred only; TypeScript and JavaScript
  stay inferred only.
- Service-to-service and gateway links are not yet checked on real
  code.
- Go routers held in struct fields or package variables give no full
  path; RPC frameworks (gRPC, Connect, tRPC) are found, not read; `.vue`
  and `.svelte` component files are not read.
- Kubernetes `envFrom`, Secrets, Kustomize overlays and Helm templates
  that do not evaluate are not read; the questions panel shows on a
  single repository only.

## [0.4.0] - 2026-12-10

### Added

- CLI commands and MCP tools as entry points. Go: Cobra commands and the
  tools of the MCP Go SDK and mcp-go are read as facts; which handler
  runs a command, and some other details, are inferred under named
  assumptions and shown beneath the fact row. TypeScript and JavaScript:
  commander (also with `@commander-js/extra-typings`) and yargs commands
  and the tools of the MCP TypeScript SDK v1 (`@modelcontextprotocol/sdk`)
  and v2 server (`@modelcontextprotocol/server`) are read and shown as
  inferred only, because TypeScript's builds, module loading and
  launchers vary too much to state facts about which code runs; all 275
  TypeScript claims checked against the source of 19 public repositories
  were correct. The API section has CLI and MCP tools tabs, the Overview
  names the programs and tools, a command's or tool's detail shows its
  handler and what it calls, "Shares code with" lists the other entry
  points (any kind) whose handlers reach the same repository code, and
  change impact lists the commands and tools a change may reach and those
  added, removed or changed. The command line and the MCP server give the
  same answers.
- Fact and inferred tiers for commands and tools. An inferred claim names
  the assumptions it rests on (EA-1 reflection or code built at run time,
  EA-2 the library release read, EA-3 the program starts, EA-4 middleware
  and hooks, EA-5 calls Graphvein cannot follow, EA-6 the program's
  arguments, EA-7 builds, module loading and launchers) and an evidence
  band per library and assumption: "checked on N claims" (30 or more, all
  correct), "limited evidence" (5 to 29) or "not yet checked on real
  code". Inferred claims are never part of a fact answer or count. Every
  command and tool also rests on the standing premise EP-1, stated once
  per answer: the committed program is valid for the runtime that starts
  it.
- Callers of commands and tools are not modelled: no view reports one as
  "never called"; the answers say callers are not modelled.
- Architecture: a component whose commands or tools are all inferred gets
  a dashed "command line" or "MCP server" box with its assumptions and
  evidence band.
- Graphvein's MCP server: a fact answer for CLI commands or MCP tools says
  how many inferred records and inferred details it leaves out and how to
  get them (`tier=all` or `tier=inferred`); inferred rows carry their
  assumption texts and evidence band; the instructions and tool
  descriptions explain the tiers.
- A cache for the entry point passes: a re-index whose entry point inputs
  did not change replays the CLI and MCP passes' stored output and does
  not load the data they read. The output is unchanged; the first run of
  a new build runs the passes once (ADR 0006 Revision 1).
- Website: a page per feature with screenshots or transcripts on real
  repositories and "What it does not do", a map of what Graphvein answers
  on the home page, and screenshots served as WebP copies sized to the
  screen with the PNG as fallback (ADR 0105).
- VSCodium has its own icon in the editor picker and the Open in buttons;
  NOTICE lists it.

### Changed

- Lower memory during index runs: the GC target is 50 during an index
  run and 25 for a run that parses at least half of the files it scanned;
  a `GOGC` or `GOMEMLIMIT` value of your own replaces this (ADR 0094
  Revision 1). Against v0.3.1, peak memory: langflow first index -31%
  (3,189 to 2,193 MiB), re-index -16%; opencollective-api first index
  -12% (1,511 to 1,339 MiB), re-index -19%. Time: re-index -3% and -10%.
  The cost: a first index takes longer, +9% on langflow and +37% on
  opencollective-api (the lower GC target, and the new TypeScript CLI and
  MCP reading, which runs on every first index). Rule of thumb in known
  gaps: a first index peaks at about 0.45 GB plus 0.25 GB per 1,000
  parsed files (up to 0.45 GB per 1,000 for TypeScript code with many
  routes or command-line programs); an unchanged re-index about four
  fifths of that.
- commander, `@commander-js/extra-typings`, yargs, the MCP TypeScript SDK
  and its v2 server package, Cobra, the MCP Go SDK and mcp-go moved from
  "found, not read" to read.
- The Inferred sub-tab of a language without a fact tier says its
  commands and tools are shown with the assumptions they rest on; a
  program whose only inferred record is its root reads "program NAME
  (inferred, assumptions shown)" on the Overview, without a count.
- The extractor version is `extractors-68`: the first index after
  upgrading parses every file again and rebuilds the caches.

### Known limits

- TypeScript and JavaScript commands and tools are inferred only; a fact
  tier for TypeScript is not offered.
- Most Go command handlers are inferred details under EA-6, not facts;
  where the repository writes `os.Args` or calls `SetArgs`, that
  program's handlers are unproven in both tiers.
- Python and Rust commands and MCP tools are not read: Click, Typer,
  clap and the Python and Rust MCP SDKs are only named as found, not
  read.
- Some evidence bands are limited or not yet checked on real code; the
  band is shown on every claim.
- A first index takes longer than in v0.3.1 (above). Any TypeScript
  change, or adding, removing or renaming any file, reruns the whole
  TypeScript CLI and MCP pass.

## [0.3.1] - 2026-12-04

### Added

- Appearance setting: the web UI can show light or dark colours
  independently of the operating system. Settings has an Appearance section
  (System, Light, Dark) and the top bar a button that moves to the next
  choice with each click. System, the default, follows the operating
  system's setting, also when it changes while the page is open. The choice
  is kept in this browser and applied before the page first paints.
- Fetch methods from more option values: a `fetch` call now takes its
  method, body and headers from a block `let` that nothing writes after
  its declaration, from the option values a project's own HTTP wrapper
  sets in its own file, from a `new FormData()` or `new URLSearchParams()`
  body filled only by `append`, `set` and `delete` (on FormData also
  `append`/`set` of a `new Blob(…)` or `new File(…)`), and from such a
  body passed through a `const` options object used only as fetch
  options. Every form was checked against Node 24's `fetch`. More client
  calls get a method and can link.
- CLI and MCP libraries found, not read: Commander.js, yargs, Click, Typer,
  Cobra, clap, the MCP SDKs for TypeScript, Python and Go, FastMCP, mcp-go
  and rmcp are now named on the Overview as frameworks found, not read
  (`frameworks_not_read`), with their own area ("command line", "MCP
  server"). Command line commands and MCP tools are not extracted in this
  release: the API answer for the `cli` and `mcp` transports, the MCP
  `endpoints` and `unresolved` tools and the changes summary say "not
  extracted" instead of showing an empty list, and `transport=all` leaves
  them out.

### Changed

- Rust call precision: Rust calls and imports are now resolved against
  every candidate the compiler could pick, and claim a link only when all
  candidates agree. A call or import is refused where code under
  `#[cfg(..)]` or `#[cfg_attr(..)]` (outer or inner), an `extern crate`
  alias, a trait in scope (also an unconfigured or derived one), a
  blanket impl, visibility, `no_std` or `no_implicit_prelude`, an inherent
  impl Graphvein cannot see, items a macro may expand over a glob import
  or at statement level, or the crate's dependency table could change the
  target, and a `self.m()` call follows Rust's lookup order. clap's derives
  (`Parser`, `Args`, `Subcommand`, `ValueEnum`) are read as reviewed
  derives, so calls next to them can link. The cost: on the Rust projects
  measured, between 0.3% and 4.7% of each project's graph edges are
  withdrawn, all of them call edges and nearly all of them correct calls
  that can no longer be proven; a few wrong call targets are removed. No link is added except next to clap's derives.
- Fetch options read only while their content is fixed (precision
  correction): a `const` or unwritten `let` holding an options object,
  body or headers is read only when nothing may change the object's
  content (a member write, `delete`, `Object.assign` or any other call
  with it as an argument, an alias, an export or a method call). Such
  calls are now shown without a method instead of with one that the
  source does not prove, which removes a few client links; FormData and
  URLSearchParams bodies filled by their own methods still link (above).
  A `fetch` call that writes no method gets `GET` only when its first
  argument is proven not to be a request object (a string, a number, a
  template or a value Graphvein proves to be a string); a request object passed to
  `fetch` keeps its own method, which is now shown as unknown instead of
  `GET`. Object and array bodies are read only in their plain forms, and
  files that redefine a built-in such as `FormData`, `Headers`,
  `Request` or `JSON` (a function or class of that name, or an assignment
  on `globalThis` or `window`) are not read for these claims. This
  removes a few more client methods and links.
- npm `bin` names are read as npm installs them: the command name is the
  file name after the last `/`, `\` or `:`, and invalid names and targets
  are dropped. This changes only the raw `bins` attribute of npm packages.
- The extractor version is `extractors-67`: the first index after
  upgrading parses every file again and rebuilds the caches.

### Known limits

- Command line commands (Commander.js, yargs, Click, Typer, Cobra, clap)
  and MCP tools are not read: their libraries are named as found, not
  read, and the `cli` and `mcp` answers say "not extracted".
- A Rust call or import where code under `#[cfg(..)]` or
  `#[cfg_attr(..)]` could change the target is refused, so such calls
  stay unresolved even when the build configuration in use would pick
  one target.

## [0.3.0] - 2026-11-30

### Added

- Declared client wrappers: `clients.wrappers` in `graphvein.yaml` names a
  project's own HTTP function that Graphvein cannot prove a client wrapper
  from its source (a `fetchData(url, options)`), with the argument that
  carries the URL and where the method comes from. Each call of it becomes
  a client call whose URL and method are still read at the call site, and
  every such call and link says it rests on the declaration ("assumes
  declared wrapper", naming the function), in the API view, Callers,
  flows, change impact, MCP answers and project links. A declaration whose
  function is missing, or whose URL parameter the function writes, is
  reported and not used; an invalid entry is reported and ignored. The
  Settings page lists the declarations (ADR 0097).
- Fetch options constants: `fetch(url, options)` whose `options` is a
  `const` object literal declared in the module or the calling function,
  which nothing else writes, exports or passes on, now takes its method
  from that object, so such calls can link. A `GET` or `HEAD` with a body
  stays dynamic, since `fetch` throws for it.
- Query-only URL changes keep the path: a `let` URL that only gets query
  text appended (`url += '?page=' + n`), a helper that only adds a query
  string, `new URL(path, window.location.origin)`, a `URL` object changed
  only through `searchParams`, `search` or `hash`, and a wrapper whose URL
  is its parameter followed by `?...` now keep the path the request is
  sent to, so such calls can link.
- Frameworks found, not read: when a `package.json`, `pyproject.toml`,
  `requirements*.txt`, `go.mod` or `Cargo.toml` declares a web, API or ORM
  framework Graphvein does not read (Hono, Fastify, NestJS, tRPC, Flask,
  Django, fiber, gRPC, Mongoose and others of a closed table), the
  Overview names it with a count, "Hono found in 2 manifests, not read",
  so an empty API page is not read as "no API"; the API page shows the
  same line when other transports have endpoints. It says only that the
  framework is declared, never that it is used. The architecture answer
  and the MCP `overview` tool carry the same list (`frameworks_not_read`;
  ADR 0095). `requirements*.txt` is read the way pip reads it (continued
  lines, comments, `name @ url`), as are `[tool.uv] dev-dependencies` and
  Cargo's `dev_dependencies`/`build_dependencies` spellings.
- FastAPI router factories: `app.include_router(make_router(...))`, where a
  module-level function builds one `APIRouter`, registers routes on it and
  returns it, now mounts that router's routes, one instance per include
  with the prefix passed in. A registration under an `if` on a parameter
  is kept or left out when the argument is `True`, `False` or `None`, and
  unknown otherwise. A factory outside the read forms is refused and its
  include stays unresolved, as before (ADR 0096). A factory's prefix can
  be a local string constant bound once before `APIRouter(prefix=p)`, and
  a factory can come from a module's one star import (honouring a literal
  `__all__`; not when either module mentions `globals` or `vars`).
- FastAPI application factory starts: a function called unconditionally
  at module level (or from another started function) with no app or
  router passed, one named by `uvicorn.run("module:F", factory=True)` or
  `uvicorn.run(F())`, and one a committed command line starts
  (`uvicorn --factory module:F`, or gunicorn's `module:F()` with the
  uvicorn worker, in a Dockerfile, compose file, Procfile, Makefile
  recipe, `package.json` script, `pyproject.toml` task table or shell
  script) runs its registrations, includes and mounts unconditionally.
  The module must resolve to exactly one file; a command with a shell
  variable, a glob or a `cd` Graphvein cannot follow starts nothing.
- echo v4 and gorilla/mux routes: Go routes registered with
  `github.com/labstack/echo/v4` and gorilla/mux, with groups and
  subrouters, are read and can link to client calls (ADR 0101). A mux
  path variable with a regexp is shown as `{x}` and the route says the
  regexp narrows it. Where another route may answer first the path is
  withheld: a mux route an earlier route (one Graphvein does not read
  included) can take for one of its methods, an echo route a later
  registration with a computed pattern or method, or `Static`, may
  replace; echo `Pre` middleware other than the trailing-slash ones
  withholds every path of its app, and chi `StripSlashes` or
  `RedirectSlashes` the paths that end in a slash. echo v4 and
  gorilla/mux leave the "found, not read" table; echo before v4 stays.
- Versioned documentation copies: a client call in a Docusaurus
  `versioned_docs/version-<name>/` folder carries a `versioned_docs`
  attribute, and its links say they assume the copy describes the
  current API ("versioned docs"), wherever link assumptions are shown.
  No link is added or removed and no confidence changes.
- Compose files of any name are read for the map when a committed shell
  script or Makefile recipe passes them to `docker compose`,
  `docker-compose` or `podman compose` with `-f`; a command after a `cd`
  Graphvein cannot follow names no file.
- Rust method calls: `x.m()` now links to the method when the type of `x`
  is known from the source: `self` in a method, a parameter or `let` with
  a written type (`T`, `&T` or `&mut T`), or a `let` bound once to a
  struct literal, a call of a project function or method with a declared
  return type, or a field of a known type. The type must have exactly one
  inherent method of that name that takes the receiver as written, or, for
  an owned value calling a `&self` or `&mut self` method, no trait that
  could supply a by-value method of that name first. Otherwise the call
  stays unresolved, as do trait methods, chains through external types,
  `Box`/`Rc`/`Arc` and rebound names. Calls are refused on purpose next to
  attribute or item macros Graphvein has not reviewed (a reviewed list
  covers tokio's `test` and `main`, tracing's `instrument`, utoipa's
  `path` and macros of log, tracing, insta, claims, serde_json and
  anyhow), near macro-generated items, on impls for one instantiation or
  under a bound, and where a lockfile, cargo configuration or patch could
  make cargo compile a macro crate other than the version reviewed.
  rust-analyzer agrees with every claimed edge on the test fixtures and
  with every edge it could check on three Rust repositories, and an
  independent review read 250 claimed edges against the source by hand and
  found all of them correct. This adds links, never changes an existing
  one (ADR 0102).

### Changed

- Client call precision: `fetch` keeps a method as written unless it is
  one of the six standard methods (`patch` is sent as `patch`, which
  Express, FastAPI and Next.js routes do not serve), and a forbidden or
  invalid method such as `CONNECT` or `TRACE` is dynamic. An options
  object spread into `fetch` is read only when nothing else can change
  it (no export, no other use); a `URL` object is read only when nothing
  in its block writes it; an environment variable's fallback base is
  read only when it is empty or a loopback origin; and a `declare const`
  (or a value exported by a `.d.ts` file) is unknown, no longer read as
  `undefined`. These corrections can remove a client link, never add one.
- Environment bases: a base chained over several environment variables
  ending in an empty or loopback fallback (`A || B || ''`), one with its
  trailing slash removed (`.replace(/\/$/, '')`), and either bound to a
  function-local `const` are now read as an environment base, so such
  calls can link. A path fallback (`process.env.API || '/base'`) is no
  longer read as a base: with the variable unset the request goes under
  `/base`, so the call is dynamic, which can remove a link.
- HTTP client and Tauri `invoke` wrappers: a function that writes one of
  its parameters anywhere in its body (an assignment, an increment, a
  `delete`, a destructuring or loop target, a redeclaration; `arguments`,
  `eval` or `with` count as writing every parameter) is no longer a
  wrapper when its request reads that parameter, so callers' arguments
  are not substituted into it; the inner call stays an ordinary request.
  For HTTP clients this can remove a wrapper-derived link, never add one.
  Tauri wrappers that the old source check refused only because it could
  not read them, and that write no parameter, are now read and can link.
- Precision fixes from an independent review, each of which can remove a
  client link, never add one: a function parameter, loop variable or
  `catch` variable (destructured names included) now hides an outer name,
  so a `fetch` inside such a function no longer takes an outer constant's
  method or URL; a `URL` object whose query or hash was set and that is
  then extended with a path is dynamic; a declared wrapper's method
  follows the `fetch` rule that an exported or passed-on value is
  unknown, and a value written by an importing module is unknown; a
  request method Node's HTTP parser rejects (such as `FROB`) never
  matches an Express or Next.js route; and a helper that writes one of
  its parameters, is reassigned, or can reach the end of its body without
  returning is no longer run for its URL.
- Fetch options the `Request` constructor would reject, or that keep the
  request from reaching the server, leave the method unknown and the call
  dynamic: a body on a `GET` or `HEAD` (now also inline and in a
  wrapper's options), and `window`, `mode`, `credentials`, `redirect`,
  `referrerPolicy`, `priority`, `cache`, `referrer`, `duplex`, `headers`
  or a body that may be a stream, unless the value is proven harmless; a
  `signal` only when proven not to be an `AbortSignal`, `null` or
  `undefined`. This can remove a client link, never add one.
- An options or URL object is unknown wherever its value can change
  unseen: written through an alias of one of its members or a spread
  copy, passed on or exported and then read in its own file, kept or
  passed on by a module that imports it, or in a file that uses `eval`,
  `Function`, `with` or a string `setTimeout`/`setInterval` callback.
  This can remove a client link, never add one.
- FastAPI registrations, includes and mounts inside a function body keep
  an unconditional path only in a router factory, a helper called with
  the app or router, or a started function; elsewhere (a test function,
  a function nothing calls) the path is kept and marked conditional. A
  registration in a branch, loop, `match` case or `except` clause, and a
  helper call in a lambda, comprehension, conditional expression,
  `assert` or after `and`/`or`, is conditional. Inside a factory a loop,
  `try`, `match` or `except` part is unknown and an own `raise` or
  `assert` refuses the factory; an `APIRouter(...)` or `FastAPI(...)`
  with a positional argument is no router or app. These can mark a path
  conditional or leave a factory's include unresolved, never add a link.
- Rust imports: a `use` whose name has several candidates (an item, a
  child module, explicit and glob imports) that reach different files
  claims no import when the candidate Graphvein would pick is not
  visible to the importer. This can remove an import edge, never add
  one.
- Client call counts agree across pages: the Overview, the map and the
  API page count the same client calls, and calls made through a
  recognized wrapper are shown as "N more through wrappers" instead of
  silently making the totals differ. The architecture answer gains
  `client_wrapper_calls` and `ipc_wrapper_calls` beside `wrapper_calls`.
  The Help guide explains both.
- The route and client-call facts held in memory during indexing are
  about 30% smaller; on a large TypeScript monorepo, vendored folder
  excluded, indexing at a 7 GiB memory cap took 367 s instead of 497 s,
  with the same facts.
- Development dependencies: eslint 10.15.0, which takes minimatch 11.0.8
  outside the advisory's range.
- The extractor version is `extractors-65`: the first index after
  upgrading parses every file again and rebuilds the caches.

### Known limits

- A base read from a `NEXT_PUBLIC_*` variable
  (`${NEXT_PUBLIC_API_HOST}api/...`) stays unknown, so such calls are
  dynamic; Graphvein does not read `.env` files.
- A declared wrapper is an assumption: Graphvein checks that the function
  exists and does not write its URL parameter, not that it sends the
  request described. A function that forwards to a declared wrapper is
  not a wrapper itself.
- A FastAPI factory started only by a form Graphvein does not read (a CI
  workflow, a Makefile line with variables, `fastapi run`, uvicorn
  without `--factory`) is not started, so its routes are conditional.
- Fetch header values and URL pieces known only at run time are not
  checked; such a request can still throw for some values.
- echo `Static` routes and echo before v4 are not read; a gorilla/mux
  route with a matcher (`Host`, `Headers`, `Queries`, `Schemes`,
  `MatcherFunc`) or a path variable whose regexp can match `/` is listed
  without a path.
- The whole TypeScript monorepo of 0.2.1's known limits, vendored folder
  included, still does not finish within 12 GiB of memory.
- Rust method calls next to a macro Graphvein has not reviewed stay
  unresolved: clap's derive helper attributes (`#[command]`) and
  googletest's `assert_that!` still refuse their calls, for example.

## [0.2.1] - 2026-11-28

### Added

- In a project, What Graphvein couldn't read now says when files of a
  member could not be parsed: the all-members view names every member
  with unparsed files and how many, a selected member shows its own
  count. `/api/v0/project` gains the member field `parse_failed` (left
  out when zero).
- A Drizzle config whose dialect Graphvein does not read is now listed
  among the refused model sources, with its file and reason: in
  `refused_sources` of `/api/v0/schema/summary`, on the Schema page
  shown when no tables are found and in What Graphvein couldn't read.

### Changed

- Every graphvein command sets a soft memory limit for Go's garbage
  collector by default: 70% of the cgroup memory limit on Linux or of
  physical memory, whichever is smaller. A `GOMEMLIMIT` value replaces
  it and `GOMEMLIMIT=off` disables it (ADR 0094). Near the limit the
  collector runs more often instead of letting the heap grow to twice
  the live data, so an index run whose live data fits in memory finishes
  instead of being killed. The large TypeScript monorepo of 0.2.0's
  known limits, with its vendored folder excluded in `.graphveinignore`
  (about 9,000 files), was killed at a 7 GiB memory cap without
  `GOMEMLIMIT`; it now finishes within it, with the same facts as a run
  with `GOMEMLIMIT=5GiB` set by hand.
- API section: where the callers table is narrower than 600 px (for
  example in the detail pane of a 900 px wide window), each caller and
  near-miss row stacks: the caller spans the row beside its open
  buttons, and Status and Confidence sit under it on a second line.
  Wider layouts are unchanged.

### Known limits

- The memory limit is soft: a repository whose live data does not fit
  in the machine's memory can still be killed by the operating system.
  The whole monorepo above, vendored folder included, still needs more
  than 7 GB. On Windows and macOS, a memory limit set on the process (a
  job object or a process limit) is not read; physical memory is the
  bound.

## [0.2.0] - 2026-11-28

### Added

- Indexes are kept outside the repository by default, in a per-user
  stores folder: `%LocalAppData%\graphvein\stores` on Windows,
  `~/Library/Application Support/graphvein/stores` on macOS and
  `$XDG_DATA_HOME/graphvein/stores` (default
  `~/.local/share/graphvein/stores`) elsewhere, one owner-only folder per
  indexed folder. `graphvein index` no longer writes `.graphvein/` into
  the repository, so `git status` stays clean, and it prints first where
  the index is (`Index: <path>` and why it is there). An existing
  `<folder>/.graphvein/index.db` keeps working where it is and is never
  moved on its own; when a folder has two indexes, every command refuses
  and names both (ADR 0093).
- `graphvein store where [path]`, `graphvein store move <path> [<folder>]`
  and `graphvein store list`: where an index is kept and why, moving it
  (copied, checked, then the old files removed; asks first unless
  `--yes`) and every index Graphvein knows with its folder and size.
  `GRAPHVEIN_STORE_DIR` sets the stores folder (for example for scripts
  and tests); `stores.yaml`, beside `workspace.yaml`, records a chosen
  default folder and indexes kept elsewhere.
- Settings in the web UI starts with a Storage section, also without an
  index: where each index is, its size, Move… and Copy path, and the
  folder new indexes go to (Change…). The Add a folder confirmation shows
  where the new index will be kept, with Change….
- An Overview page is the home of the web UI: the repository's parts and
  libraries, its interfaces by transport, its data, what Graphvein could
  not read, and where to start. The logo links to it.
- The sidebar collapses to its icons with a button or `[`, and the choice
  is remembered in the browser; below 1100 px wide it opens over the page.
- A file whose parse runs past its deadline while other files are parsed
  in parallel is parsed again alone with a longer deadline (60 s by
  default). `graphvein index` prints how many files were parsed again and
  how many were read, and when files stay unread it says the counts are
  incomplete. The Overview, the Architecture section and What Graphvein
  couldn't read show the same notice; `/api/v0/status` gains
  `index.parse_failed` and `/api/v0/architecture` `parse_failed` (both
  left out when zero).
- `/api/v0/schema/summary` gains `refused_sources`: model sources
  Graphvein found and refused to read as a whole (for example a GORM
  module with a database driver it does not read, or a Prisma package
  without a schema it can prove), each with tool, file and reason.
- A Code scanning triage workflow, started by hand: it lists the open
  code scanning alerts, or dismisses the ones matching the reviewed list
  in `.github/codeql-dismissals.json` (rule, exact file, reason and the
  comment saying why); an alert without an entry stays open.
- A Dependabot triage workflow (daily, and by hand in list or close
  mode): it closes Dependabot pull requests whose changed files are all in
  oracle tooling directories pinned on purpose
  (`.github/dependabot-pinned.json`), with one comment giving each
  directory's reviewed reason; it never merges and leaves every other pull
  request alone. `dependabot.yml` also stops version and security-update
  pull requests for those directories (alerts stay).

### Changed

- The extractor version is `extractors-64`. Facts are unchanged, but the
  cached facts have a new layout, so the first index after upgrading
  parses every file again.
- Expression trees in TypeScript and JavaScript facts are shared instead
  of copied into every enclosing call: stores are up to about a third
  smaller (one measured store went from 944 MB to 640 MB) and memory for
  deeply nested code grows with the file instead of with its nesting.
- `GRAPHVEIN_SQLITE_PATH` still names the store file, but only for the
  folder named on the command line; the web UI opens every other
  workspace entry from its own store.
- Architecture shows libraries by default, as a band of library chips
  below the component cards with lines on a shared bus. Selecting a card
  or a library marks what it uses and what uses it, and chain chips are
  drawn above their lines. `show=nolibraries` in the page address hides
  the band.
- API section: one summary strip per transport, with the coverage cards
  behind a "Coverage and roots" disclosure (remembered in the browser); a
  transport with nothing found in the indexed files is a dashed "none
  found" tab. The endpoint list shows "0 linked" as text and a quieter
  "path assumed" mark, the route header is the path and one line of
  facts, an assumption shared by every caller is stated once above the
  callers, and the Flow tab's legend is one strip with a Legend button
  for the full legend. The "Test only" category reads "Only test
  endpoints match".
- Schema: the page shown when no tables are found lists what Graphvein
  reads and what it does not read yet, and names refused model sources
  with their file and reason ("Graphvein found GORM models but did not
  read them"); What Graphvein couldn't read lists them too.
- A production call whose only match is a route mounted under test code
  is no longer counted as test-only when a production route with an
  unknown prefix could also serve it: it is unmatched, and that route
  shows its path with "prefix unknown" instead of the path built only
  from test code (ADR 0021, revision 1).
- Development dependencies: jsdom 31.0.1; the release workflow uses
  upload-artifact v7.0.2 and download-artifact v8.0.2.

### Fixed

- Indexing a file with a very deep syntax tree, such as a large
  generated TypeScript union type, no longer copies the file's text into
  every node: one 717 KB file needed about 6.9 GB before.
- A temporary snapshot left by a killed `graphvein index` run is removed
  by the next run of the same index.
- The Couldn't read page's route paths card no longer says "Every
  production route has a full path" when no production route was found.
- Re-indexing a Go repository with deeply nested expressions (for
  example a long chain of selectors) no longer stalls: checking a cached
  expression took twice as long for every level of nesting, so a warm
  run could stop making progress.

### Known limits

- Very large TypeScript monorepos can still run out of memory during
  indexing. On one such repository (about 28,000 files, most of them
  vendored), excluding the vendored folder in `.graphveinignore` and
  setting `GOMEMLIMIT=5GiB` let indexing finish within 7 GB of memory;
  the whole repository still needs more.

## [0.1.2] - 2026-11-27

### Changed

- The release workflow skips its own test run when CI already tested the
  tagged tree (a successful run with the postgres, Windows and macOS jobs
  on the tag commit, or on the merged pull request's last head with the
  same tree), and builds the six targets in parallel jobs: a merge to a
  draft release takes about 5 minutes instead of about 13
  (`docs/public/ci-plan.md`).
- A release can also start from the Actions tab: the Tag release workflow
  creates the `v*` tag on a commit of `main` (after the release checks)
  and starts the release workflow on it, which treats a dispatch on a tag
  as a release and a dispatch on a branch as the dry run.
- `await f<T>(x)` is read as a call of `f`: the call gets its name and its
  `calls` edge, and an awaited generic `Object.assign` counts as a write.
- Dependencies: pgx 5.13.0, wazero 1.12.0, modernc.org/sqlite 1.63.0
  (SQLite 3.54.1), yaml 3.0.6, x/sys 0.50.0, x/text 0.44.0; the web UI's
  lucide-react, Tailwind CSS, Vite, React plugin and typescript-eslint
  minor updates; setup-python v7.1.0, dependency-review-action v5.0.1 and
  upload-artifact v7.0.2. The extractor version is `extractors-63`.

### Fixed

- Rust files whose only syntax errors are attributes on struct pattern
  fields (`#[cfg(...)]` before a field in a pattern, which rustc accepts
  and the grammar does not) are read from a verified second parse instead
  of being dropped (row RS-F4, ADR 0092). Any other syntax error still
  leaves the file unread.
- A `.rs` file holding a few raw NUL bytes in literals or comments is read
  as source instead of being skipped as binary.
- The architecture chain endpoint answers 500 when the store fails,
  instead of 200 with an empty chain.
- A remembered view whose entry id is a JavaScript object property name
  (such as `constructor`) no longer reads an inherited value.
- docs/known-gaps.md says that Pages Router API routes (`pages/api/`) are
  read.

### Security

- The copied `curl` command in Try it shell-escapes the configured auth
  header name and prefix, so a configured value cannot run a command when
  the copied text is pasted into a shell.
- The oracle tooling (development only, not shipped) takes the x/crypto,
  x/net, quic-go, joi, zod and next 15.5 security fixes. govulncheck
  reports nothing in the `graphvein` binary.

## [0.1.1] - 2026-11-26

### Changed

- `graphvein` with no arguments serves the workspace web UI (as
  `graphvein serve` with no path) and opens the default browser at it, on
  every platform, instead of printing the usage; double-clicking
  `graphvein.exe` on Windows now opens the web UI instead of a window that
  closes at once. It uses `127.0.0.1:7420`, opens a Graphvein already
  running there instead of starting a second one, and otherwise falls back
  to the next free port up to 7430. No browser is opened over SSH or
  without a display; the URL is printed instead. `graphvein help` lists
  the commands as before.

- The website's quick start runs `graphvein serve .` after
  `graphvein index`, which opens the indexed repository directly;
  `graphvein serve` without a path opens the workspace view.

### Fixed

- CI starts on a push to `main`, a pull request and a manual dispatch
  only (Grammar assets: the same, when its inputs change). A branch push
  no longer starts a second CI run beside its pull request's, whose
  cancelled jobs blocked the required checks, and a tag push starts only
  the release workflow.
- Release notes on GitHub no longer break lines mid-sentence: the release
  workflow joins the wrapped lines of `docs/releases/<tag>.md`, removes
  its comments and drops its title, which the release title repeats
  (`scripts/releasenotes`).
- `graphvein help` lists the `query`, `callers` and `impact` commands,
  and the README shows the command-line path to them.
- The benchmark results of 2026-11-24 no longer say a public commit holds
  the build the runs used: that build (`extractors-59`) predates the public
  history, which starts at v0.1.0 (`extractors-62`).
- The README says that Graphvein runs locally, uses no LLM and connects
  only to what the user configures; the website's home page lists the
  Angular `HttpClient`, hey-api, Orval and Supabase JS clients it reads.

## [0.1.0] - 2026-11-26

### Added

- First public release: developed privately since October 2026; this
  repository starts from a snapshot.

### Changed

- Recall is now reported for application code first: 93.0% (langflow)
  and 93.5% (seerr); owncast's 81.5% counts only the calls Graphvein
  recognises (its admin console's `fetchData` helper calls are not), so
  it is an upper bound. The all-calls figure and its reason stay beside
  it; `link_precision.py stats --areas` prints the figures from the
  evidence data.
- Dependabot groups major updates per ecosystem in their own weekly pull
  request, beside the grouped minor and patch updates.
- CI's Windows and macOS test jobs set up the reference CPython 3.14, as
  the Linux job does.

### Fixed

- The test suite on a machine whose `python3` is not CPython 3.14 (macOS
  runners with Python 3.15): the Python oracle tests compare with the
  reference CPython 3.14 only, the TOML reader test with a TOML 1.0
  `tomllib` (Python 3.11 to 3.14), and the structure oracle no longer
  depends on the platform's extension-module suffix. Indexing is
  unchanged.
- The web UI writes the viewed index into the page URL in the same update
  that shows it, so a link copied right after the page opened names the
  index.
- The Python module-list test on macOS and Windows with the reference
  CPython version: the built-in, start-up, shipped and codec lists differ
  by platform, so they are compared exactly only on the platform they were
  generated on, and as inclusions elsewhere. Indexing is unchanged.

[Unreleased]: https://github.com/graphvein/graphvein/compare/v0.4.5...HEAD
[0.4.5]: https://github.com/graphvein/graphvein/releases/tag/v0.4.5
[0.4.4]: https://github.com/graphvein/graphvein/releases/tag/v0.4.4
[0.4.3]: https://github.com/graphvein/graphvein/releases/tag/v0.4.3
[0.4.2]: https://github.com/graphvein/graphvein/releases/tag/v0.4.2
[0.4.1]: https://github.com/graphvein/graphvein/releases/tag/v0.4.1
[0.4.0]: https://github.com/graphvein/graphvein/releases/tag/v0.4.0
[0.3.1]: https://github.com/graphvein/graphvein/releases/tag/v0.3.1
[0.3.0]: https://github.com/graphvein/graphvein/releases/tag/v0.3.0
[0.2.1]: https://github.com/graphvein/graphvein/releases/tag/v0.2.1
[0.2.0]: https://github.com/graphvein/graphvein/releases/tag/v0.2.0
[0.1.2]: https://github.com/graphvein/graphvein/releases/tag/v0.1.2
[0.1.1]: https://github.com/graphvein/graphvein/releases/tag/v0.1.1
[0.1.0]: https://github.com/graphvein/graphvein/releases/tag/v0.1.0
