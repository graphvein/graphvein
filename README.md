# Graphvein

<!-- site:lead -->
**Trace any route, call or table across your stack.**
<!-- /site:lead -->

<picture>
  <source media="(prefers-reduced-motion: reduce) and (prefers-color-scheme: dark)" srcset="docs/images/graphvein-hero-still-dark.png">
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/graphvein-hero-still-light.png">
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/graphvein-hero-dark.webp">
  <img src="docs/images/graphvein-hero-light.webp" width="860" alt="Sign-up in langflow, from the page to the tables: SignUp, useAddUser, an inferred link of 0.9 to POST /api/v1/users/, its handler add_user, and the tables user and folder. Then the app's views of the same route.">
</picture>

Claude Code with Opus 5.5 answered **53 of 63** right on its own, **62 of 63** with Graphvein, on two
projects we test with ([how we measured](docs/evidence/benchmark/results-2026-11-24.md)).

Install Graphvein with npm ([other ways](#install)), then run it in your repository:

```bash
npm install -g graphvein
graphvein index
graphvein serve .
```

- Preview release. Runs on your computer and needs no LLM.
- Reads TypeScript, JavaScript, Python, Go, Rust, and Spring MVC routes.
- Use it in the browser, the terminal or your coding agent (MCP).

[What it answers](#what-it-answers) · [Guide](docs/guide/1-start-here.md) · [Evidence](docs/evidence/link-precision.md) · [Known gaps](docs/known-gaps.md) · [Changelog](CHANGELOG.md)

## What it is

Graphvein maps a codebase from its architecture overview down to the
exact function or line, as a deterministic graph of code facts that runs
locally and uses no LLM.

- **Routes and their callers, across services.** Frontend calls and the
  outgoing HTTP calls of Go, Python, Rust and Node.js code are linked to
  the routes they reach, also in another service of the repository or
  project.
- **Architecture, schema, commands and tools.** Components and the links
  between them, tables from migrations and ORM models, and the CLI
  commands and MCP tools of Go, TypeScript, Python and Rust programs.
- **Security facts.** Which routes check a login before they do their work,
  where files hold passwords or tokens, which ports Compose files publish and
  which outside systems the code calls.
- **Every answer says how it was found.** A fact, an inferred link with
  the assumption it rests on, or an unknown that is counted, never
  guessed; what Graphvein could not read is listed, with questions you
  can answer so it reads more.

Your own coding agent can write an overview of the project from these facts
([graphvein task](docs/cli/task.md)). Graphvein checks that the code named behind
every statement exists, and calls no model itself.

It opens no network connection except to what you configure yourself,
such as a team Postgres database or the Try it out environment you select
([FAQ](docs/guide/4-faq.md#does-graphvein-need-an-llm-or-send-my-code-anywhere)).

## What it answers

Each line links to a page with screenshots on real repositories and what
the feature does not do.

- **Understand a codebase**
  - [First look](https://graphvein.com/features/first-look/): what a project consists of, an overview in words that your own agent writes, and the decision records kept in the repository.
  - [API callers](https://graphvein.com/features/apis-and-callers/): which calls reach this route or procedure, which could not be linked, and which service it belongs to; requests and routes of Effect programs (new); messages of Electron apps (new).
  - [Architecture](https://graphvein.com/features/architecture-and-flows/): the parts in layers, each with its role (new), the calls between services, and a route's path to its tables; one map for a project of several repositories (new).
  - [Schema](https://graphvein.com/features/schema-and-data/): tables from SQL migrations, Alembic migrations and ORM models, with their assumptions, and the code that uses them; Supabase functions, edge functions and storage buckets.
  - [CLI & MCP](https://graphvein.com/features/cli-and-mcp/): the commands and MCP tools a Go, TypeScript, Python or Rust program exposes, those written with Effect included (new).
- **Change and review it**
  - [Change impact](https://graphvein.com/features/change-impact/): what a change may reach across the stack, before it is merged; callers outside functions and of classes (new).
  - [Security review](https://graphvein.com/features/security-review/): which routes, procedures and server actions check a login, and where passwords, published ports and outside systems are written; tables to hand on as Excel, CSV or JSON.
  - [Across repos](https://graphvein.com/features/projects/): calls in one repository linked to routes in another.
- **Ask, and check the answer**
  - [For agents](https://graphvein.com/features/mcp-server/): a read-only MCP server over the same index, with text search; one command connects your agent, now also VS Code, Cline and Kilo Code (new).
  - [Precision](https://graphvein.com/features/precision-and-evidence/): how each answer was found, and what could not be read, by cause, with the questions that help it read more.

## Status

<!-- site:status -->
**Preview release (v0.4.5); contributions welcome** under the contributor licence agreement ([CONTRIBUTING.md](CONTRIBUTING.md)). What works today:
`graphvein index` builds the index of a repository, and `graphvein serve`
opens a local web UI on it with the sections Overview (a summary of the
repository), API (routes, their callers and their login checks), Changes (what a change reaches), Architecture, Schema,
Security (what to look at first), Decisions (the decision records of the repository), Explorer
(API documentation and a guarded "Try it out"), Project and What Graphvein
couldn't read. Where the Compose files of a repository build several
services that have routes, API, Explorer, Changes and "What Graphvein
couldn't read" can be filtered by service, and each service has its own
OpenAPI document. The API section also lists the CLI commands and MCP
tools a program registers (Go, TypeScript, Python and Rust), and "What
Graphvein couldn't read" asks the questions whose answers let it read more. Two or more repositories
can be indexed and served as one project, and `graphvein mcp` is a read-only MCP server over the same index
for coding agents. The same questions work from the command line, with
`--json` for scripts: `graphvein callers 'GET /api/items' --json`,
and `graphvein search` finds a text in the indexed files
([queries](docs/cli/queries.md)). `graphvein export` saves the tables for people
without Graphvein ([export](docs/cli/export.md)). Help in the app explains every section and label
([guide](docs/guide/1-start-here.md)). What Graphvein does not see or
model today is listed in [known gaps](docs/known-gaps.md).
<!-- /site:status -->

<p>
  <img src="docs/images/api-callers-plain.png" width="49%" alt="The API section of Graphvein on the full-stack FastAPI template: the route GET /api/v1/items/ with its one caller, ItemsService.readItems in frontend/src/client/sdk.gen.ts, labelled 'Exact path match · 0.8'; the route reads 'Fact · 1.0'.">
  <img src="docs/images/api-callers-technical.png" width="49%" alt="The same view in the technical label style: the caller's label reads 'inferred 0.8 exact' and the route's 'fact 1.0'.">
</p>

The same route of the public
[full-stack FastAPI template](https://github.com/fastapi/full-stack-fastapi-template)
in the plain label style (left), and in the technical style (right).
Hovering a label explains it. Higher numbers mean stronger evidence for a
link. The number isn't a probability.

<!-- site:status-table -->
| Area | What is read | Measured evidence |
|---|---|---|
| Routes and their callers | Routes: Express, FastAPI, Axum, Go `net/http`, chi, gin, echo and gorilla/mux, annotated Spring MVC controllers, Next.js App Router and Pages Router API routes, Angular, Tauri commands and the messages of Electron apps ([Electron](docs/extract/electron-ipc.md)). Procedures: tRPC ([tRPC](docs/extract/trpc.md)) and Effect RPC ([Effect RPC](docs/extract/effect-rpc.md)), with the calls that reach them. Request and response of Express, Next.js, FastAPI, Axum, Go and Spring MVC routes ([shapes](docs/extract/route-shape.md)). Calls: `fetch`, axios, Angular `HttpClient`, AngularJS `$http` calls of a page that nginx serves ([AngularJS](docs/extract/angularjs-http.md)), hey-api and Orval generated clients, the Supabase JS client, API client classes and `useSWR`, with Next.js `NEXT_PUBLIC_*` path values from committed env files; calls in documentation examples are counted apart from production code ([routes](docs/extract/routes.md), [clients](docs/extract/clients.md), [documentation scope](docs/extract/documentation-scope.md)). Outgoing calls of server code: Go `net/http`, Python `requests`, `httpx`, `aiohttp` and `urllib`, Rust `reqwest`, `ureq` and hyper, and Node.js clients, linked to another service's routes where Compose, environment files, Dockerfiles or Kubernetes manifests prove the service, through nginx, Traefik, Envoy and Ingress gateways, or where you name a folder's service and list its address; public hosts become external systems ([service identity](docs/extract/service-identity.md)). | Route-to-caller links on three open-source repositories (langflow, owncast, seerr): 1,412 links checked one by one against the source code, all correct (the first measurement found 22 false links, 94.6%, since fixed). Not every call gets a link: between 87% and 96% in these projects, counted from their source ([counts and reasons](docs/evidence/link-precision.md#how-many-calls-are-linked)). The recall figures published before v0.4.3 left out calls and were too high ([correction](docs/evidence/link-precision.md#correction-of-the-earlier-recall-figures)). Links of outgoing server calls and between services are not checked yet, apart from 9 service links of one public demo ([link precision](docs/evidence/link-precision.md)). |
| TypeScript and JavaScript call binding | Calls to functions, classes and object members by name, with static dispatch; a call Graphvein cannot bind stays unresolved ([TypeScript resolution](docs/lang/typescript-resolution.md)). | 0 wrong call edges against the language's own scope analysis on 12 corpora: 11 public open-source repositories and Graphvein's own web UI ([call binding](docs/evidence/call-binding.md)). |
| Schema | SQL migrations, judged under Postgres rules; models of SQLModel, SQLAlchemy (declarative, Core and Flask-SQLAlchemy), Prisma, Drizzle, Sequelize, TypeORM, Diesel and GORM; Supabase generated types; Alembic migrations in the forms audited, without assuming a dialect ([schema](docs/extract/schema.md), [Alembic](docs/extract/schema-alembic.md)). Which functions read or write a table: queries of sqlx, SQLModel, SQLAlchemy, Prisma, Drizzle and the Supabase JS client ([table access](docs/extract/table-access.md)), and which code calls a Supabase SQL function or edge function or uses a storage bucket ([Supabase](docs/extract/supabase.md)). | Where an oracle harness exists, facts are compared with the catalog of a real database, and a fact is marked checked only for a form the oracle compared. MySQL, SQL Server and CockroachDB facts are mapped, not checked ([known gaps](docs/known-gaps.md#schema)). |
| Project linking | Calls in one repository linked to routes in another, labelled inferred with the assumption they rest on; a call several members could serve stays ambiguous until a `consumes` declaration settles it ([project](docs/cli/project.md)). | No separate measurement yet ([known gaps](docs/known-gaps.md#project-mode)). |
| CLI commands and MCP tools | Go: cobra (also command tables), the MCP Go SDK and mcp-go, as facts, with handlers and some details inferred under named assumptions ([Go](docs/contract/claims/entry-go.md)). TypeScript and JavaScript: commander, yargs, the MCP TypeScript SDK, and the commands and tools of Effect programs, inferred only, each with the assumptions it rests on ([TypeScript](docs/contract/claims/entry-typescript.md), [Effect](docs/contract/claims/entry-effect.md)). Python: click, Typer, the MCP Python SDK and FastMCP, inferred only ([Python](docs/contract/claims/entry-python.md)). Rust: clap and rmcp, as facts, with some details inferred ([Rust](docs/contract/claims/entry-rust.md)). Callers are not modelled ([entry points](docs/contract/claims/entry-points.md)). | Each inferred detail names the number of claims on real repositories it was checked against: 266 Python and 66 Rust claims read against their source, all correct; no separate precision measurement yet ([known gaps](docs/known-gaps.md)). |
| Login checks | For each route, tRPC procedure and Next.js server action: a check was seen before the work is done, none was seen, or it is not known and why. Read for Express, Next.js, FastAPI, Axum, gin, chi, echo, `net/http` and Spring MVC with Spring Security, also where the check asks another service. A check in a gateway outside the repository is not part of it ([login checks](docs/extract/login-checks.md)). | Results on public projects were compared with the source, one by one: all 140 "seen" and all 40 "none seen" of the samples were right. langfuse, read afterwards, showed wrong results, corrected in v0.4.5: of its 709 procedures that need a login 689 are "seen" and none is "none seen" ([counts and samples](docs/evidence/counts-v0.4.5.md#results-compared-with-the-source)). |
| Security overview | Places of passwords, tokens and private keys in code, deployment and CI files, by name and format, never the value; ports that Compose files publish; outside systems the code calls; routes without a caller ([what is read](docs/contract/claims/security-overview.md)). | Of 60 places found by name in code, build and deployment files 46 held a password, token or key; all 44 published ports and all 62 outside systems of the samples were right ([every sample](docs/evidence/counts-v0.4.5.md#results-compared-with-the-source)). It is no scan for vulnerabilities, and a count of zero says which files were read. |
| Decision records | Records kept as Markdown or AsciiDoc files, such as ADRs and RFCs: title, status, date, what replaces them, and the files, routes and services they name ([what is read](docs/contract/claims/decision-records.md)). | Status, date, relations and named files were compared with the records of public projects ([every sample](docs/evidence/counts-v0.4.5.md#results-compared-with-the-source)). |
| MCP server | Read-only tools for routes, callers, call chains, tables, change impact, login checks, security, decision records, names, text and source over the index ([mcp](docs/cli/mcp.md)). | Benchmark of 21 questions, three agents, three repetitions each: correct runs out of 63 rose from 53 to 62 (Claude Code) and from 56 to 61 (opencode) with the MCP server; Codex was at 59 without it and 59 to 61 with it, within run-to-run variation. Round 3: with new server instructions, default Codex called Graphvein's tools in 26 of 63 runs, against 2 of 63 before ([results](docs/evidence/benchmark/results-2026-11-24.md#round-3)). |

Calls Graphvein cannot link are not hidden: the API section counts them
as unmatched, dynamic or behind a wrapper, and selecting a count lists the
calls behind it. A route without a linked caller names the calls that may
still reach it and the client code that was not read; no answer says that
nothing calls a route ([uncalled routes](docs/contract/claims/uncalled-routes.md)).
<!-- /site:status-table -->

## Install

With [Node.js](https://nodejs.org/) 18 or newer, on Windows, macOS and Linux
(x64 and Arm64):

```bash
npm install -g graphvein
```

Or try it without installing: `npx graphvein` opens the web UI, where you add
a repository.

Then connect your coding agent (Claude Code, Codex, OpenCode, T3 Code,
Google Antigravity, VS Code, Cline or Kilo Code). This lists the agents it
finds and the command that connects each; that command shows the change and
asks first ([connect](docs/cli/connect.md)):

```bash
graphvein connect
```

To update, install the latest version and index each repository once:

```bash
npm install -g graphvein@latest
graphvein index
```

On Windows, first close your coding agents, and VS Code when it uses Graphvein,
and stop `graphvein serve`. Otherwise npm warns that it can't delete the old
program (`EPERM`), and they go on with the old version until they are started again.

The npm package brings the same program as the archives below. It runs no
install script and downloads nothing from another place, and the
[npm workflow](.github/workflows/npm.yml) publishes it with provenance.

`graphvein serve` opens the web UI at `http://127.0.0.1:7420/`, on your
own computer only. `graphvein` with no arguments, or a double-click on
the binary, opens the web UI where you add a repository.

### Download an archive

Each [release](https://github.com/graphvein/graphvein/releases/latest)
has one archive per system (Windows, macOS and Linux, each for x86-64 and
Arm64): `.zip` for Windows, `.tar.gz` for macOS and Linux. Each archive
holds the `graphvein` binary with `LICENSE`, `NOTICE`,
`THIRD_PARTY_NOTICES` and this README. The binaries are built by the
[release workflow](.github/workflows/release.yml) from the release tag;
they are not code-signed. Download the archive for your system and
`SHA256SUMS` from the release page, then check them.

**Checksum.** In the download folder (Git Bash on Windows has
`sha256sum`; on macOS use `shasum -a 256 -c` in its place):

```bash
grep graphvein-v0.4.5-linux-amd64.tar.gz SHA256SUMS | sha256sum -c
```

**Provenance.** Each archive has a build provenance attestation that ties
it to the workflow run and the commit it was built from. With the
[GitHub CLI](https://cli.github.com/):

```bash
gh attestation verify graphvein-v0.4.5-linux-amd64.tar.gz --repo graphvein/graphvein
```

Unpack it (`tar -xzf graphvein-v0.4.5-linux-amd64.tar.gz`; on Windows,
Extract All in File Explorer) and put the folder on your `PATH`, or call
the binary by its path: `graphvein version` prints the version you
downloaded.

Graphvein is a command-line tool: `graphvein` with no arguments serves
the web UI on your own computer only and opens it in your browser, where you add a
repository, and `graphvein help` lists the commands
([no arguments](docs/cli/serve.md#running-graphvein-with-no-arguments)).
Run it in a terminal, or start it by double-click:

- **Windows:** double-click `graphvein.exe` in File Explorer. A console
  window shows the URL; close it to stop Graphvein.
- **macOS:** double-click `graphvein` in Finder. Terminal opens and runs
  it; close that window to stop Graphvein. The first time, Gatekeeper
  stops it (see "First run on macOS" below).
- **Linux:** in your file manager, choose **Run as Program** (some file
  managers first need **Allow executing file as program** in the file's
  properties, or `chmod +x graphvein`). It then runs without a terminal window:
  stop it from your system monitor, or run it in a terminal and stop it
  with Ctrl+C.

**First run on Windows.** A downloaded program that is not code-signed
can make SmartScreen show "Windows protected your PC". Choose **More
info**, then **Run anyway**. Or, before unpacking, open the `.zip` file's
**Properties** and tick **Unblock**.

**First run on macOS.** Gatekeeper refuses a downloaded binary that is
not notarised ("graphvein" Not Opened, or "cannot be opened because Apple
cannot check it for malicious software"). Remove the download mark from
the unpacked binary:

```bash
xattr -d com.apple.quarantine ./graphvein
```

or try to run it once, then open **System Settings → Privacy & Security**
and choose **Open Anyway** next to the message about `graphvein`.

### Without warnings: install with Go

A binary you build yourself carries no download mark, so neither warning
appears:

```bash
go install github.com/graphvein/graphvein/cmd/graphvein@latest
```

It needs Go 1.21 or newer, which downloads the Go toolchain the module
requires when yours is older. The binary goes to `$(go env GOPATH)/bin`
and `graphvein version` reports the module version you installed (use
`@v0.4.5` for a given release). To build from a checkout instead, see the
next section.

## Building and running

Requires Go **1.27.5** (the `toolchain` line in `go.mod`; an installed Go 1.21 or
newer downloads it automatically) and Bash (Git Bash on Windows). No C
compiler is needed.
From the repository root:

```bash
bash scripts/test.sh
bash scripts/build.sh
./bin/graphvein$(go env GOEXE) version
./bin/graphvein$(go env GOEXE) help
```

Run `graphvein` to open the web UI, or `graphvein help` for the commands.
`graphvein serve [path]` serves the local web UI and HTTP API for an indexed
repository at `http://127.0.0.1:7420/` (loopback only; see
[serve](docs/cli/serve.md)). `graphvein index` keeps the index outside the
repository, in a per-user stores folder, and prints where;
`graphvein store where` shows it again and `graphvein store move` moves it
([where indexes are kept](docs/adr/0093-per-user-store-location.md)). A
portable copy keeps its settings and new indexes in a `graphvein-data`
folder beside the program instead: `graphvein store portable on` (or
Settings, Storage, "Make portable…") makes one
([portable copy](docs/config.md#portable-copy)). The UI is embedded in the binary, so building and
testing need only Go. Node (24 LTS, pinned in `web/.nvmrc`) is needed only to
change the UI: see [web/README.md](web/README.md) and run
`bash scripts/check-web.sh` after editing `web/`.

### Two repositories as one project

A frontend and a backend kept in separate repositories can be indexed,
linked and served together (ADR 0075, [project](docs/cli/project.md)).
With the built binary on your `PATH`, from the folder that holds both
checkouts (`shop-web`, `shop-api`):

```bash
graphvein project init --name shop --dir shop frontend=shop-web backend=shop-api
graphvein index --project shop
graphvein serve --project shop
```

Each member is named explicitly (`NAME=PATH`, unless its own
`graphvein.yaml` sets `repository:`), and its path is written relative to
the manifest.

`project init` writes `graphvein-project.yaml`; `index --project` indexes
each member into the project store (kept in the per-user stores folder,
as a repository's index is) and links calls in one repository to routes in the other;
`serve --project` serves the UI at `http://127.0.0.1:7420/` with a
repository switcher and the Project view. A cross-repository link is
`inferred` and shows the assumption it rests on; when several members
could serve a call it stays ambiguous until you declare which one it
`consumes` (Edit declarations in the Project view, or
`graphvein project suggest`). `graphvein status --project .` reports
member freshness and stale links.

The build writes `bin/graphvein.exe` on Windows and `bin/graphvein` elsewhere.
`VERSION` (default `dev`) and `BUILD_DATE` (default current UTC time) can override
build metadata; the commit comes from Git, falling back to `unknown`.
A version left at `dev` is replaced by the module version the Go toolchain
recorded, if any (`go build` in a Git checkout records a version from the
commit; `go install ...@v0.1.0` records `v0.1.0`), and an unknown commit or
date by the Git commit and its time the toolchain recorded.
Direct `go run ./cmd/graphvein version` uses `dev` / `unknown` / `unknown`.
`bash scripts/release-archives.sh VERSION OUTDIR` builds the release
archives and `SHA256SUMS` as the release workflow does.

Tests include the golden harness self-tests. Fixture tests call
`golden.Check(t, "testdata/name.golden.json", value)`. Use `golden.Path` for
filesystem path fields; ordinary text strings are preserved. Object keys are
sorted, arrays keep their input order, and output uses two spaces and LF.
A mismatch names the first JSON path with expected and actual values.
To intentionally update only selected fixtures, review the resulting diff:

```bash
go test ./internal/golden -run '^TestFixture$' -update
```

The isolated parsing spike retains its own module and tests:

```bash
(cd spike/parsing && CGO_ENABLED=0 go test ./...)
```

CI runs the main module on Windows, macOS and Linux with cgo disabled, and the
WASM spike tests on Windows. `bash scripts/check-line-endings.sh` checks tracked
files for CRLF, respecting binary attributes and Windows script exceptions.
See [the vision](docs/VISION.md), [architecture](docs/ARCHITECTURE.md) and
[roadmap](ROADMAP.md) for scope and order, and [known gaps](docs/known-gaps.md)
for what Graphvein does not see or model today.

## Licence, contributing and security

Graphvein is licensed under the [Apache License 2.0](LICENSE); see
[NOTICE](NOTICE) for the copyright notice and the bundled editor logos,
which stay under their owners' terms, and
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) for third-party software.
Contributions need a signed contributor licence agreement; see
[CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities privately as
described in [SECURITY.md](SECURITY.md). Everyone taking part follows the
[code of conduct](CODE_OF_CONDUCT.md).

<!-- site:trademark -->
Graphvein™ is a trademark of the project owner. The Apache License does
not grant permission to use the name; forks must use a different name.
<!-- /site:trademark -->
