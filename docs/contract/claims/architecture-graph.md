# Claim contract: architecture graph

The claim contract tables of the architecture graph (ADR 0079): components, component
links, annotations, deploy config, auth extractors and the chain. They were fixed when
the feature was designed (task T026, internal record) and are copied here verbatim.
The code tables in `internal/server`, `internal/extract/packages`, `internal/extract/deploy`,
`internal/extract/clients` and `internal/extract/routes` are kept 1:1 with these rows by
their contract tests.

## Claim contract: components (rows CM, CK, CV, CD)

The indexer states manifest facts (one `package` node per confirmed
manifest, ADR 0079); the server derives components, kinds and visibility
from stored facts only.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| CM-M1 | scanned `package.json`, a JSON object with a nonempty string `name` | package (ecosystem npm) at its directory; `workspaces`, `bin` recorded | no `name`: not a package (a `workspaces` root without `name` is CM-W1); invalid JSON: CM-U1 |
| CM-M2 | scanned `Cargo.toml` with `[package]` and a string `name`, read with `internal/extract/cargotoml` | package (cargo); `[[bin]]`, `[lib]` recorded | `[workspace]` only: CM-W1; reader refusal: CM-U1 |
| CM-M3 | scanned `pyproject.toml` with a string `[project].name` or `[tool.poetry].name` | package (python); `[project.scripts]` names recorded | tool configuration only (ruff, pytest, ...): not a package; `[tool.uv.workspace]` without a name: CM-W1; reader refusal: CM-U1 |
| CM-M4 | scanned `go.mod` with a `module` directive | package (go module) | no directive: CM-U1 |
| CM-M5 | scanned `setup.py` with a module-level `setup(...)` call imported from `setuptools` or `distutils` (Python `ast`, no execution), or `setup.cfg` with `[metadata] name`, in a directory no CM-M1..M4 package encloses (same directory or an ancestor) | package (python), name only when a string literal | enclosed, or no such call (langflow `initial_setup/setup.py`, `logging/setup.py`): not a package, no diagnostic |
| CM-M6 | (T135, ADR 0117) scanned `pom.xml`, well-formed XML with a `project` root, as the build file reader reads it (`docs/lang/java-builds.md`) | package (ecosystem maven) at its directory, named `groupId:artifactId`; `dependencies` (its own and those of its parents in the repository) and `java_build` (versions the repository writes, proven Spring majors, declarations not read) recorded | packaging `pom` with `modules`: CM-W1; not well-formed: CM-U1; a coordinate that is not read: package without a name |
| CM-M7 | (T135, ADR 0117) scanned `build.gradle` or `build.gradle.kts` (text, never evaluated); in a directory that also has a `pom.xml` the `pom.xml` is the manifest | package (ecosystem gradle) at its directory, named as the build's settings file names the project; recorded as CM-M6 | no settings file names it: package without a name; a root script of a build with subprojects that declares no dependency of its own: CM-W1 |
| CM-W1 | workspace root without a package of its own (a Maven aggregator, a Gradle root script that only configures its subprojects, Cargo virtual manifest, `package.json` with `workspaces` and no `name`, uv workspace root without `[project]`) | not a component; its directory's files go to the next enclosing component or the root (CM-R1) | - |
| CM-U1 | a manifest of CM-M1..M7's file names the reader refuses (invalid JSON, TOML the reader does not accept) | component in state `unread` at that directory, kind unknown; its files stay there (never fall to an ancestor) | diagnostic `component_manifest_unread` (info) |
| CM-S1 | (release fix 2026-12-14) the folder of a Compose service as the service identity layer stores it (`compose_identity` `folder`: the build context, or the Dockerfile's folder when services of one project share a context, SI-V7), not the repository root, holding at least one stored file, with no CM-M1..M7 or CM-U1 component at it or at an enclosing directory | component in state `deploy_service` at that folder, named by its services ("payment"), reason "no package manifest Graphvein reads; Compose service <s> (<file>) builds from this folder"; its files, routes and calls belong to it (CM-A1), so a service's calls are drawn from the service | a folder an enclosing package claims, the root, an image-only service, a folder the identity layer leaves unknown (interpolated or shared context): no component (the files stay where CM-A1 and CM-R1 put them) |
| CM-A1 | every scanned file | belongs to the nearest enclosing directory with a CM-M1..M7, CM-U1 or CM-S1 component; several manifests in one directory make one component | - |
| CM-R1 | files under no component | the root component "unassigned (n files)", with the name of the repository where it is the only component; when the repository root has its own package, that package is the root component | - |
| CK1 | a component holding at least one `route` node without `scope: test` | kind `server`, frameworks listed | - |
| CK2 | ... at least one non-test `ipc_command` of a framework other than Electron, whose messages say nothing about a component's kind (ADR 0155), as its `ipc_call` nodes for CK3 | kind `tauri_core` | - |
| CK3 | ... at least one non-test `client_call` or `ipc_call` and no CK1 route | kind `client` | - |
| CK4 | ... at least one `table` node (any schema source) | kind `schema_source` | - |
| CK5 | a CM-M2 package with `src/main.rs`, `[[bin]]` or `src/bin/*.rs`; a CM-M3 package with `[project.scripts]`; a CM-M1 package with at least one command name npm installs from `bin` (attribute `bins`); a CM-M4 module with a stored `package main` file declaring `func main` | kind `binary` | - |
| CK6 | (O1 (a)) a CM-M1 package declaring `@docusaurus/core`, `vitepress`, `@astrojs/starlight` or `nextra` | kind `docs_site` | - |
| CK7 | Review fix: the CM-R1 unassigned root with no CK1..CK6, CK8 or CK9 kind (an inferred kind, CK10 or CK11, is not a kind) | kind `unassigned_files` (files under no manifest; no role claimed, never folded by CV3) | - |
| CK8 | (T104, ADR 0103) ... at least one non-test fact `cli_command` (no `tier`, or `tier: fact`) | kind `cli` (a command-line program; next to CK5 `binary`, several kinds may hold) | an inferred command (it holds only under assumptions, T104 tiers) adds no kind; a fact command with inferred details (row EF-18 of entry-points.md) is a fact command |
| CK9 | (T104, ADR 0103) ... at least one non-test fact `mcp_tool` | kind `mcp_server` | an inferred tool adds no kind |
| CK10 | (developer decision 2026-12-09) ... at least one non-test `cli_command` and every one of them inferred (no CK8) | the kind `cli` as inferred, in `inferred_kinds` (never in `kinds` or `counts`): `tier` `inferred`, `records` and, a program's root command not being one of its commands (row EF-41), `programs` and `commands`, `text` ("2 commands, all inferred", "1 program with 3 commands, all inferred"), `assumes` and `assumptions` (the union over the records with their texts, in id order; EA-2's text names "the release that was read"), `evidence`, `adjudicated` and `evidence_label` (the weakest band among the records, row EF-17, and that band's smallest adjudicated count); the map draws the kind dashed with the assumption chip, the card dashed when no fact kind other than `package` holds | a record without a band: `evidence` and `adjudicated` null (not known), never a band; a component with any fact command has CK8 and no CK10, its inferred commands not counted |
| CK11 | (developer decision 2026-12-09) ... at least one non-test `mcp_tool` and every one of them inferred (no CK9) | the kind `mcp_server` as inferred, as CK10 ("1 tool, all inferred") | as CK10 |
| CK12 | (release fix 2026-12-14) a CM-S1 component with no CK1..CK9 kind | kind `deploy_service` (a service Compose builds whose code states no role Graphvein reads; shown, never folded by CV3) | - |
| CK13 | (ADR 0104, ADR 0156) a component with at least one non-test `rpc_procedure` and no CK1 route; a procedure counts for the component of its handler (`handler_file`), else for the one that declares it | kind `server`; `procedure_frameworks` names the frameworks of its procedures (also beside CK1); its `rpc_call` nodes alone make it `client` as CK3 | - |
| CKD | everything else | kind `package` (no role claimed); several kinds may hold at once (langflow base: server, schema_source, binary) | always |
| CV1 | every file of the component other than its manifests is test scope (`internal/testscope`, configuration applied; a manifest is never test scope) | hidden by default, counted in the Hidden note ("tests: n components") | - |
| CV2 | (ADR 0156: and neither `server` nor `binary`) kind `docs_site` | hidden by default, counted ("docs") | - |
| CV3 | kind `package` only (CKD) and no inferred kind (CK10, CK11: such a package is shown, CVD) | visibility `folded`; the map shows it in the layer Packages, by default (Show › Packages hides the layer) (AG4, ADR 0156) | - |
| CV4 | (O1 (a) override) the component directory matches an `architecture.hide` pattern of `graphvein.yaml` (tests pattern syntax) | hidden by default, counted ("configured") | - |
| CVD | everything else | shown | always |
| CD1 | a Dockerfile (`Dockerfile`, `Dockerfile.*`, `*.Dockerfile`) in the component directory that the deploy-config extractor read (DC-F1) | marker "Dockerfile <path>" | unread Dockerfile: no marker, the gap is listed |
| CD2 | `tauri.conf.json` in the component directory or its `src-tauri` child | marker "Tauri app" | - |
| CD3 | a compose service (DC-S1) with a `build`: when a `dockerfile` is written, its resolved directory is exactly a component directory; else its resolved `build.context` is exactly a component directory | marker "compose service <s> (<file>)" | interpolated context or Dockerfile, image-only service, a written Dockerfile in no component directory (AG-B3-2 (b): no context fallback): no marker, listed as "? not mapped: <reason>" in the Not proven list |
| CD4 | (AG-B3-1 (b)) a compose service with neither `build` nor `image`, whose same-name services in the other compose files of its directory that CD3 maps all map to one component | marker on that component with its basis: "merged with service <s> of <file> by Compose's default file discovery" when the two files are the directory's default file and override file (compose-go `DefaultFileNames` / `DefaultOverrideFileNames`), else "assumption: <file> is combined with <files>"; review fix: the default-discovery wording only when the directory's stored `.env` has no `COMPOSE_FILE` line (DC-S1 `dotenv_compose_file`), else the assumption wording naming that `.env` | no such service, or several components: no marker, "? not mapped: <reason>" |
| CDD | everything else | no marker. A marker never creates a link | always |

## The proofs of a role

(ADR 0156) A row CR says what a component most likely is. That is a guess with its reasons, so **a role is
inferred unless one of these proofs holds.** The list is closed; the server's list (`roleProofs`) is the same,
in the same order and words.

| Role | A fact only when |
|---|---|
| Desktop app | `tauri.conf.json` with the Rust program beside it; or the start command runs Electron and the file it starts is stored outside folders of examples |
| Mobile app | the Android application plugin; or the start command is Expo's or React Native's own |
| Web app | the start command is a page framework's own command, the framework is declared, the component creates no server of its own, and nobody declares it |
| Website | the start command is the site generator's own |
| Server | stored routes, procedures or a gRPC service in production code outside folders of tests, tools, examples, fixtures and plugins; the component's own program starts to listen, not on the same machine only; and it installs and defines no command, holds one program at most and offers no code; a manifest or a Compose service covers it |
| CLI | the code defines commands (stored `cli_command`) and nothing in the component serves requests |
| Package | another component imports or calls its code (a stored link), its manifest offers that code or the other one declares it, and it has no program, no start command and no container |
| Tests | every file but the manifests is test code |
| Tooling | the top folder: a workspace file lists its packages, it holds no program code of its own, it can't be imported and nobody declares it |
| Worker | a Wrangler file with `main` and no page folder |
| Database | the image itself is started, without an `ENTRYPOINT`, `CMD` or `command` of its own; a gateway by the same proof |
| Queue | the image itself is started, without an `ENTRYPOINT`, `CMD` or `command` of its own; a gateway by the same proof |
| Infrastructure | a file of the tool itself (`cdk.json`, `Pulumi.yaml`, `alchemy.run.ts`, or Terraform files only) and no other program |

**No proof counts for a copy:** a component below a folder of examples or of copies for others (CR-T2) is always
inferred. What holds for its code doesn't hold for the project.

Everything else is inferred with its assumption, or the role is not known: a published package, a declared
dependency, a container, an installed command, a page, the name of a folder. A fact therefore says less often
what a component is, and an inferred role says what it rests on.

## Claim contract: roles (rows CR)

(ADR 0156) What a component most likely is, read from what it starts, deploys, handles and declares.

1. **A role rests on something found, never on something missing.** Each sentence of the evidence says one
   thing that was found, with its file, and no sentence gives something missing as a reason.
2. **A command starts a program only in an accepted shape:** a runtime with a file (`node`, `tsx`, `bun`,
   `python`, ...), a framework's own command (`next start`, `vite`, `nest start`, `uvicorn app:app`, ...) or a
   program the component installs. Files in a folder of scripts, tools or examples, and those named after
   building, checking or generating, are no program. A launcher (`npx`, `dotenv --`, `sh -c`, `concurrently`)
   is passed over, and `npm run x` stands for script x of the same manifest; a script of another package is no
   start, and neither is a file server for a folder without the component's page.
3. **Routes and servers in folders of tests, tools, scripts, examples, fixtures and plugins do not count**, nor
   do those of a file named `mock`, `fake` or `stub` (`mock-update-server.ts`) that the component's start command does not run, nor
   does a server that only the same machine reaches in a component with a program or command of its own.
4. **"Offers its code" needs code that can be imported.** npm: `module`, `exports`, `types` or `main` names a
   file that is stored or built (`dist/`, `lib/`, ...), and no start command runs that file; `main` alone does
   not count with `electron` declared, a page command, or a file that creates a server. Go: a package that is
   not `main` and not below `internal/`. Maven and Gradle: code in `src/main`, `packaging` neither `pom` nor
   `war`, no main class and no plugin of Quarkus, Micronaut, Ktor, `application` or Android. Python: a build
   section and a module. Go, Maven, Gradle and Python also need that the component holds no program
   (`manage.py`, `wsgi.py`, `asgi.py`, `__main__.py` and a program guard are programs). Rust: a library.

The server tries the rows in this order and takes the first that holds. "Started" is the first of: a start
command (`start`, `start:prod`, `serve`, `dev`, `develop`); a program entry (`main`; Rust also `src/bin`; those
in folders of examples, tools and tests, in one that starts with `_`, and generators such as `cmd/gen` left
out, and those below `internal/` of a Go library; in a top folder without a manifest a Python program guard, a `main` of Go, Java or Kotlin, or a script whose first line names Node, Ruby or PHP, only where it is the only component); a Compose service that builds it or a Dockerfile in the folder; an installed command.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| CR-U1 | unread manifest (CM-U1) | role not known | - |
| CR-T1 | every file but the manifests is test code | Tests | - |
| CR-T2 | in a folder named `examples`, `samples`, `demos`, `playground` or `fixtures`, ending so (`app-examples`) or with a number (`playground-v6`); or, with a manifest of its own, below one named `templates`, `starters`, `boilerplates`, `scaffolds` or `sandbox` (singular too), or in `create-*/template*` | Example, by the name | something outside that folder declares it, calls or imports its code, builds it in a Compose file, or names it in a script `start`, `serve` or `deploy`: the rows below, always inferred |
| CR-T3 | in a top folder of scripts, tools or benchmarks, or in a folder of tests | Tooling, by the name | it has a route, a procedure or a port: the rows below |
| CR-T4 | the folder is named after a tool's settings (`eslint-config`, `tsconfig`) or tests (`testing`, `e2e`, `load-gen`, `ui-test`) | Tooling, by the name | as CR-T3 |
| CR-T6 | a parent POM (`packaging` is `pom`), a Gradle module with the plugin `java-platform`, or a Go module without a Go file | Tooling | - |
| CR-N1 | inside the folder of a mobile app (CR-A2) or of a native module | Native module, by its place | it serves, starts or has a page: the rows below |
| CR-D1 | every Dockerfile of the folder ends on an image of the closed list of databases and queues and sets no `ENTRYPOINT` and no `CMD` | Database or Queue | a start command, a route, or a manifest and program code: the rows below |
| CR-A1 | `tauri.conf.json` in its folder; or `electron` declared and a script of any name that runs Electron or packs it; or a program with a window library of the closed list | Desktop app | the file Electron starts stands in a folder of examples: the rows below |
| CR-A2 | a start command of Expo or React Native; a Gradle module with the Android application plugin, by its id or its name in the version catalog; a program run with the word `ios` or `android` | Mobile app | the script only runs another package's: the rows below |
| CR-A3 | the start command runs a site generator of the closed list; or, after CR-P2, the generator is declared | Website | routes, a server or importable code |
| CR-A4 | the start command runs a page framework of the closed list that is declared; or runs the component's own file and the framework is a dependency of the program; in an index of extractors-72 and before the dependency alone | Web app | for Angular also without an `index.html` at most two folders deep |
| CR-A5 | an `index.html` at most two folders deep or an interface library of the closed list, with a start command that serves pages (`vite`, `serve`, ...); or the page alone | Web app | routes, a server, a dependent that declares an interface library itself, or it offers its code |
| CR-A6 | after CR-S1 to CR-S3: handlers of Electron messages, and no other component uses its code | Desktop app, inferred: "Handles Electron messages" | it offers its code or another component uses it: the rows below |
| CR-I1 | `cdk.json`; or `Pulumi.yaml`, `alchemy.run.ts` or a deploy command of the closed list, without program code | Infrastructure | - |
| CR-T5 | the top folder: a workspace file whose list names packages (`packages:`, `workspaces`, `members`, `use`, `include`, `<module>`); or, after CR-P2, only settings, scripts and texts beside other components | Tooling | a start, a route, a server, importable code or a dependent: the rows below; folders with a Dockerfile and no manifest: CR-UD |
| CR-P1 | routes or procedures, no start and importable code or a dependent; or importable code whose server library is declared for development only | Package: the program that imports it serves them | - |
| CR-S1 | routes, procedures, IPC commands of Tauri or a gRPC service | Server | at most two routes of a command, all named after a login or its callback: CR-C1 |
| CR-S2 | a port it listens on, a server its code creates, a start command that only starts servers, `packaging` `war` or a build plugin of Quarkus, Micronaut or Ktor (not in a module without a program that others declare), or `manage.py`, `wsgi.py`, `asgi.py`, and in a top folder without a manifest also `config.ru` and `index.php`; or, when it starts, an HTTP library found and not read (FN-S6) or a server framework of the closed list declared (not for Go and Rust, whose code names the server); or a program that uses a component which creates a server and starts nothing itself, and declares no library for a command line | Server | the port of a development server; a port of a folder with its own container; a program that installs a command |
| CR-S3 | its Dockerfile's last stage is a web server image, or a PHP image with Apache or FPM | Server | - |
| CR-W1 | a Wrangler file with `main` and no page folder; or a deploy command, `@cloudflare/workers-types` declared and program code | Worker | - |
| CR-W2 | a queue library declared, and it starts; its routes, if any, only say how it is (`/healthz`, `/metrics`) | Worker | importable code or a dependent, unless it is named worker, consumer, jobs or scheduler |
| CR-W3 | its Compose service waits for a queue and has no `ports` and no `expose` | Worker | - |
| CR-C1 | commands its code defines, an installed command, or a program entry | CLI | a container or Spring Boot without commands in the code: CR-S4; a JVM module another one declares: CR-P2 |
| CR-S4 | it starts, runs in a container, is a Spring Boot application or holds a handler of AWS Lambda | Service | a container of a component that offers its code: CR-P2; the Dockerfile at the top of a repository beside other components says nothing about the top folder |
| CR-P2 | declared by another component or offers its code; its code is used by another component (CE4), also when that code creates the server the other one runs; a Maven or Gradle module without code that names dependencies; or it stands in a folder of packages, or as a program in a folder of plugins | Package | - |
| CR-UO | an npm, Maven, Gradle or Python component of an index that does not hold start commands (extractors-72 and before), and no row above holds | role not known: "Index again to see the role" | - |
| CR-I2 | the top folder without a manifest, whose Compose files start images of CR-D2 | Infrastructure | program code outside folders of tests, tools and scripts: the rows above, or CR-UD |
| CR-UD | everything else, with the program code found | role not known; never a client because of one call | - |
| CR-D2 | a Compose service without a component whose image is in the closed lists of databases, queues and proxies | its own card: Database, Queue or Gateway, one per name, image and project (the Compose files of one folder and those that `include` or `extends` join); two of one name carry their image or folder; inferred with a `command` or `entrypoint` of the file's own | another image: not mapped, as CD3 says |

## Claim contract: layers (rows CL)

(ADR 0156) Where a component stands on the map. The layer follows from the role alone, so the
same component stands in the same layer in a repository's map and in the project's.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| CL-1 | web, desktop and mobile apps, websites | Apps | - |
| CL-2 | a package with a stored HTTP or procedure link that starts in it | Client packages | a call without a link: CL-4 |
| CL-3 | servers, workers, services, gateways | Backend | - |
| CL-4 | packages | Packages | - |
| CL-5 | databases and queues, schema cards included | Databases and queues | - |
| CL-6 | external systems (CE9) | External systems | - |
| CL-7 | command-line programs and infrastructure | CLI and infrastructure | - |
| CL-8 | native modules | Native modules | - |
| CL-9 | tooling, tests, examples | Tooling and tests | - |
| CL-F | a repository with one component that is more than tooling: its folders, the first level, and the level below for a folder that holds most calls; a folder that only holds one folder is passed through | folders with their files, functions, subfolders and links, by the rows CE; the links are the stored calls, and with fewer than 100 calls between folders the stored imports too | no link between two folders: the one component |
| CL-D | role not known | Other components | - |

## Claim contract: a whole project (rows PW)

(ADR 0156) `GET /api/v0/project/architecture`: every member's answer in one set of layers.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| PW-1 | components, services, databases and links of a member | the same, with the repository in front of every identity; the same name in two repositories stays two | - |
| PW-2 | a stored `calls_route` project link (CE8) | HTTP link between the components at both ends, with the stored assumption and tier | an end in no component: counted by the member's own answer |
| PW-3 | a manifest of A names a package that a manifest of exactly one other member has and does not mark private (a Gradle build without a written name: the repository's) | declared dependency, inferred: the package is built from that member; the number of imports | several members with that name: nothing |
| PW-4 | `depends_on` a service no file of the repository defines, and one other member defines every such service of the file; of several, the one without a program of its own | declared dependency, inferred: the Compose files are used together | none or several: `service_not_found`, never drawn |
| PW-5 | a member without an index, or indexed by another extractor version | named once with the reason | - |

## Claim contract: component links (rows CE)

Links bundle stored edges per (source component, target component,
family). Default scope excludes edges whose source is test scope (counted
in the Hidden note; the tests toggle includes them).

| id | form | claim | unknown |
|---|---|---|---|
| CE1 | `calls_route` from a client call in A to a route in B (A ≠ B) | HTTP link A → B: count, tier histogram (the chip shows the weakest), methods | client calls of A with status `dynamic`, `unmatched`, `possible_route`, `ambiguous`, `test_only` or `unplaced` (a server-side call whose base is not resolved, ADR 0107): a dashed "not linked (n)" ghost per component with counts by status, never a link; review fix: status `wrapper` (a recognized wrapper's forwarding call, whose requests are its call sites) is in neither the ghost nor the call count, counted apart as `wrapper_calls` (T096: split by kind as `client_wrapper_calls` and `ipc_wrapper_calls`, which `/api/v0/api/endpoints` counts in `calls.total`) |
| CE2 | `invokes_command` from an IPC call in A to a command in B | Tauri or Electron IPC link A → B | IPC calls without an edge: as CE1's ghost (status `wrapper` excluded as in CE1) |
| CE3 | `reads_table` / `writes_table` from a symbol in A to a table of schema set S | SQL link A → database card S (one card per schema set, tool shown), R and W counts; review fix: an edge whose owner's `table_access` entry has role `builds` counts as B, "builds a query on" (CH6's wording, also on the Flow tab's table chip); (ADR 0130) `calls_db_function` into a function of the set is part of the SQL link and counts as `calls`; `reads_bucket` and `writes_bucket` into a bucket of the set count as `bucket_uses` on the card, without a link; the card has the set's `functions` and `buckets` | `table_access_unknown` entries of A's symbols: "may also use" count on the card, never a link |
| CE4 | `calls` and `imports` between symbols or files of different components (no `external` target); an import of a Go package counts once per importing file, whatever number of files the package has | in-process link, both directions bundled ("⇄ n · m back"), each side the number of distinct places that call or import the other one: a call in a function written in the registration of a route counts once, though the route and the function around it both have an edge; with a CV3 library (T067): one line per card-library pair into its band chip, the card's line chip summing them ("In-process n · m libraries"); between two CV3 libraries: counted on the band, drawn for the selected library, listed in the Links tab | - |
| CE5 | `documents_route` from an operation in A to a route in B; `calls_operation` from a client call to an operation | no own map link: the documented values feed AA2 on the CE1 link the operation documents; the Links tab lists "documents" rows | operation with no route: "documented, no route" in the Not proven list, counted once per method and full path: two descriptions of one API name it twice, and a route found for either counts for both |
| CE6 | `imports` of an `external` node from a non-test file of A (stdlib excluded) | a dashed "SDK n" chip on the component's card (T067; until T067 a muted dotted stub card per O2's choice), wording "imports <package>" in its tooltip and the inspector; never a line or a protocol | - |
| CE7 | (TOP-2 of 2026-11-18) `calls_action` from an action call in A to a Next.js server action in B (A ≠ B; `docs/extract/server-actions.md`) | server action link A → B: count, tier histogram, members named by the action | an action call is stored only when linked, so no ghost; inside one component: CED |
| CE8 | (TOP-2 of 2026-11-18, `serve --project` only) a stored cross-repository `calls_route` project link from a client call of this member to a route of another member, or from another member's call to a route of this member (ADR 0075) | HTTP link between the component and a muted card "<repo> (other repository)", with the links' assumption texts (cross-repository assumption, row assumptions), tier and stale reasons as stored; the calls count as "linked across repositories" per component (beside the repository's own count without a link), never in CE1's ghost; (R1) a stored `documents_route` project link from an operation of this member (or into its route) is a "documents" row with that card, and the operation counts as linked across repositories, never in CE5's "documented, no route" (beside the repository's own count); (2026-11-24 T044) the card counts both kinds each way: calls to it and from it, operations documenting its routes and its operations documenting this member's routes (each operation once); calls are counted per link and filtered by the test scope (scope `production` leaves out links whose call is test code), operations are counted per distinct operation and not filtered by the test scope | ambiguous and other outcomes of the pass: CE1's ghost as in the repository; a single-repository server: no CE8 |
| CE9 | (T119, ADR 0107) `calls_external` from a client call in A to an `external_system` node (one per public host, deduplicated across languages) | one external system card per host (`external_systems`: host, calls, facts, inferred, and per calling component its calls and the weakest inferred confidence); a fact for a literal public host (SI-E1), inferred with the call's assumptions for a resolved variable base (SI-E2) or an alternative a branch picks (SI-V19), and inferred "declared by you" for a base key graphvein.yaml declares external (SI-D: one card per declared key that is no origin, `declared` counting such calls on the card); test-scope callers left out of the production scope (counted in the Hidden note as `external`); the map draws each card as a box outside the repository (muted, host and "external system", its calls and inferred count) with one line from each drawn calling component, dashed when every call of that caller is inferred ; the hosts are those the security overview lists for code, deployment files and CI (row SO-9), so both pages give one number (ADR 0147): a call whose every address is a written public host counts as `external` although it is stored as `unmatched` (a page may make it) or `unplaced` because its client was not proven (inferred, 0.3), and so do the hosts of client code that is not read and of addresses handed to a base class; a host that only a documentation example names has no card in the production scope | an `unplaced` server-side call with another reason is in CE1's ghost, never on a card |
| CE10 | (ADR 0104, ADR 0156) `calls_procedure` from an `rpc_call` in A to an `rpc_procedure` of B (A ≠ B), of any framework; B is the component of the procedure's handler, else the one that declares it, and the assumptions of the handler are added to the member | remote procedure link A → B (family `rpc`): count, tier histogram, members named by the procedure's type and path, with the call's assumptions | calls without an edge: as CE2's ghost |
| CE11 | (ADR 0130) `invokes_edge_function` from code in A to a Supabase edge function whose entry file is in B (A ≠ B; `docs/extract/supabase.md`) | edge function link A → B: count, tier histogram, members named by the edge function | an invocation without a stored link has no ghost; inside one component: CED |
| CE12 | (ADR 0156) a dependency a file declares from A to B and no stored link A → B: `depends_on` between two Compose services (each at its component, its schema card or its own card), or a manifest of A that names a package a manifest of B has; for npm only with a range that means it (`workspace:`, `file:`, `link:`, `portal:`, any version, or a range the version of B meets) | declared dependency A → B with the files it is written in; no count, protocol, login or TLS | a service no file of the same folder defines: nothing (PW-4 in a project); one name in another Compose file of the folder: declared with the assumption that the files are used together; two components with one package name: nothing |
| CED | every other stored edge kind (`renders`, `injects`, `routes_to`, `uses_config`, `foreign_key`, `alters`, ...) and edges inside one component | not a component link; the Links tab counts them under "not drawn" by kind | always |

## Claim contract: annotations (rows AP, AA, AT, AE)

Cells per link; a bundle shows "mixed" (half cell) when its members
differ, with counts in the inspector (AG15). Sources in brackets are the
label the cell shows.

| id | cell | form | value [source] |
|---|---|---|---|
| AP1 | protocol | CE1 | "HTTP" + method and path per member [proven: route and client-call facts]; HTTP version, WebSocket: not claimed |
| AP2 | protocol | CE2 | "Tauri IPC", "Electron IPC", or "IPC" for members of both [proven: `invokes_command`] |
| AP3 | protocol | CE3 | "SQL via <tool>" [proven: schema set `tool`]; engine from AE rows |
| AP4 | protocol | CE4 | "in-process" [proven: `calls`/`imports`] |
| AP5 | protocol | CE7 | "server action" [proven: `calls_action`; Next.js sends an action as a POST to the page that renders it, so auth stays AAD ("checks inside the action are not read") and TLS ATD; a direct call not proven to cross the client boundary may run in process, which the source says] |
| AP6 | protocol | CE10 | the framework's name ("tRPC"), or "RPC" when the link's procedures have several [proven: `calls_procedure`]; auth stays AAD ("checks inside a procedure are not read") and TLS ATD |
| AP7 | protocol | CE11 | "edge function" [proven: `invokes_edge_function`; the client sends a request to `/functions/v1/<name>` of the project; auth stays AAD ("checks inside the function are not read") and TLS ATD] |
| APD | protocol | anything else (stdio, sockets, queues, gRPC, a stub) | "protocol ?" [unknown: not modelled] |
| AA1 | auth, server side | Express route with stored `middleware` names | "middleware <name>" [as written]; empty list: "no route middleware" [as written] |
| AA2 | auth, documented | the route's `documents_route` operation(s) with `security` | "documented: <scheme names>"; `security: []`: "documented: none" [documented]; operations disagreeing: mixed |
| AA3 | auth, server side | FastAPI route whose parameters (`Depends`, `Security`, `Annotated[..., Depends(...)]`) or route, router or app `dependencies=` reach, through resolved dependency functions, an instance of a `fastapi.security` class or a subclass (DA-F rows) | "declares <class> (<scheme name>)"; `auto_error=False`: "declares <class> (<scheme name>), optional (auto_error=False)"; unknown `auto_error`: ", auto_error ?" [declared] |
| AA4 | auth, client side | hey-api generated call whose options carry `security: [...]` literal (DA-H rows) | "generated client documents <scheme>" [documented by the generated client, as written in <file>] (AG-B4a: not "sends": the client adds credentials only when the application configures `auth`, which is not read) |
| AA5 | auth, server side | Express `app.use` / `router.use` mounted before the route on its app or router chain (DA-E rows) | "middleware <name>, mounted at <prefix>" [as written]; a function written in place reads "inline function" (AA1 too) |
| AA6 | auth, server side | Axum `Router::layer` / `route_layer` on the router that registers the route (DA-X rows) | "layer <expression>" [as written]; AG-F: a DA-X4 stack reads "layer ServiceBuilder [<inner> · ...]" in written order, a DA-X3 layer "method router layer <expression>" |
| AAD | auth | Tauri IPC, in-process, SQL, every route or call no row covers | "auth ?" [unknown: <reason>] (Tauri: "capabilities not read") |
| AT1 | TLS | CE2 Tauri IPC, CE4 in-process | "n/a, in-app" |
| AT2 | TLS | (per O3) a Traefik router with `tls=true` on a compose service CD3 maps to the target component (DC-T rows); review fix: not when Traefik's Docker provider ignores the service (`traefik.enable` false, or a same-directory Traefik service with `exposedbydefault=false` and no `traefik.enable=true`), listed as Not proven | "TLS at ingress <router> as configured in <file>" on that hop only; the card chip keeps a CD4 basis ("assumed" / "merged") |
| AT3 | TLS | absolute `https://` origins in client calls or spec `servers` | shown in the inspector as "documented origin", never as this link's TLS |
| ATD | TLS | everything else | "TLS ?" [unknown: transport security comes from deployment; no deploy config proves this hop] |
| AE1 | engine | stored table dialect `postgres` on every table of the set: a migration set (sqlx postgres) or ORM model tables (drizzle `pgTable`, ...) | "PostgreSQL" [proven: migration dialect; review fix: "proven: ORM model dialect (<tool>)" for model tables, "proven: stored table dialect (<sources>)" when a set mixes them] |
| AE2 | engine | a compose service with a database image (`postgres`, `mysql`, `mariadb`, `mongo`) named by `depends_on` or a URL host in the environment of the CD3 service of a component that accesses the schema set | "<engine> <tag> as configured in <file> (service <s>)"; image-only services elsewhere: listed on the card as "deploy config names <image> (<file>), not tied" |
| AE3 | engine evidence | a DB driver in the accessing component's manifest dependencies | "driver <name> declared in <manifest>" (evidence line, never the engine value) |
| AED | engine | everything else, and conflicting AE2 facts | "engine ?" [unknown]; conflicts list every fact |

## Claim contract: deploy config (rows DC)

| id | form | fact | refusal |
|---|---|---|---|
| DC-S1 | `compose.y(a)ml`, `docker-compose*.y(a)ml`, `compose.*.y(a)ml`, or (T096) a `.y(a)ml` file a committed `*.sh` script or Makefile recipe names with a compose command's `-f`/`--file` option (`docs/extract/deploy.md`, "Compose file names"), with a `services` mapping | one `deploy_service` node per service: image as written plus parsed name and tag, `build.context` and `build.dockerfile` as written and resolved, `depends_on` names, ports (short entries as written, long ones with target, published, protocol and `host_ip`, each with its line), `network_mode` when written, an `interpolated` flag per value; review fix: `dotenv_compose_file`, the directory's `.env` when it has a `COMPOSE_FILE` line (no value stored) | YAML the reader refuses, anchors it cannot resolve: diagnostic, no nodes for that file |
| DC-S2 | `environment` entries whose value parses as a URL | scheme and host only (never user info, password, path or query) | other values: not stored |
| DC-T1 | service `labels` `traefik.http.routers.<r>.{rule,entrypoints,tls,tls.certresolver}`; review fix: `traefik.enable` | router facts on the service (rule as written); `traefik_enable` as written and parsed | interpolated router name: kept with `interpolated: true` |
| DC-T2 | Traefik command-line `--entrypoints.<e>.address`, `...http.redirections.entrypoint.to/scheme` on a `traefik` image service; review fix: `--providers.docker.exposedbydefault` | entrypoint facts on that service; `traefik_exposed_by_default` | - |
| DC-F1 | Dockerfile (`Dockerfile`, `Dockerfile.*`, `*.Dockerfile`; not `*.dockerignore`) parsed by the stage reader | `FROM` images per stage, `EXPOSE` ports | parse failure: diagnostic, no node |
| DCD | everything else (nginx, CDK, Kubernetes, Helm, `.env` files, merges across files) | nothing; facts are per file, never merged | always |

## Claim contract: auth extractors (rows DA)

| id | form | fact | refusal |
|---|---|---|---|
| DA-F1 | a FastAPI route handler parameter `x = Depends(f)` / `Security(f)` / `x: Annotated[T, Depends(f)]` (also through a module-level `Annotated` alias such as `CurrentUser`), and `dependencies=[Depends(f)]` on the route, `APIRouter`, `include_router` or `FastAPI` | a dependency step to `f` resolved by the Python structure resolver | unresolved `f`: dependency step `unresolved` (AAD with reason) |
| DA-F2 | a dependency function's own parameters, recursively (cycle-safe, depth ≤ 8) | further steps | depth cap: `truncated` |
| DA-F3 | a step to a module-level instance of `OAuth2`, `OAuth2PasswordBearer`, `OAuth2AuthorizationCodeBearer`, `HTTPBearer`, `HTTPBasic`, `HTTPDigest`, `APIKeyHeader`, `APIKeyQuery`, `APIKeyCookie`, `OpenIdConnect` or a class whose resolved bases reach one of them | route attribute `security_dependencies`: class, scheme name, `auto_error` literal | non-literal (or positional, `**kwargs`, a repository `__init__` on the way) `auto_error` / `scheme_name`: `unknown` |
| DA-H1 | a hey-api generated call (`library: hey-api`) whose options object literal has `security: [ {scheme, type, in, name}... ]` | client-call attribute `security` as written | non-literal entries: `security: unknown` |
| DA-E1 | `app.use(...)` / `router.use(...)`, also chained on what `use` or `param` returns, on an app or router object the existing Express extractor proves, whose layer Express pushes before the route's (same function body of one file in source order; across files only between top-level statements, the object's own file first), on the route's router or on each router of its mount chain before the `use` that mounts the next one down (middleware arguments before a router in the same call included), with a literal or absent path that matches the route path at a segment boundary (AG-B4b: Express 4.21.1 and 5.1.0 router sources) | route attribute `mounted_middleware`: per middleware argument the name as written, the `use` path (`/` when absent), file and span, root router first; only middleware every mount chain of the route states | `mounted_middleware_unknown` entry with a reason: the object passed to another call (it may register middleware), a router mounted earlier at a matching path that has its own middleware, a dynamic path or a first argument that may be a path, order not proven (another function or file), conditional registration, a spread argument, a path that matches only case-insensitively or through a route parameter or wildcard syntax, middleware on some mount chains only, a route not mounted from a proven app, more than 64 chains; review fix: an earlier route layer (`app.all`, `router.all`, a registration of the same method, GET for a HEAD route, any method for an `all` route, or a `route(p)` chain holding one) on the route's router or a router of its mount chain, pushed before the anchor or in an order not proven, whose path is not proven disjoint from the route's path at that level (two literal segments at the same position that differ case-insensitively before the first segment of either path with other syntax, or two plain paths with a different segment count: Express route layers match the whole path), "earlier route handler <expr> (<METHOD> <path>) may run first"; a router mounted earlier whose own route layer may match the same way, "router <r> mounted earlier has route handler <expr> (<METHOD> <path>) that may run first" |
| DA-E2 | a middleware (route argument or DA-E1 entry) that is, or names through at most 4 bindings and object-literal properties, a call to a closed source-verified list: `passport` `authenticate` (0.7.0), `express-jwt` `expressjwt` (8.5.1) or default export (6.1.2), `express-oauth2-jwt-bearer` `auth` (1.6.1), `express-openid-connect` `requiresAuth` (2.19.2) | `declares: {library, detail}` (passport: the strategy literal; others: the export name); express-jwt `credentialsRequired` and express-oauth2-jwt-bearer `authRequired` literal `false`: `optional: true`; route arguments in `middleware_declares` with their index | non-literal strategy: `strategy ?`; non-literal or spread options: `optional: "unknown"` |
| DA-E3 | AG-F: `use` calls in the body of a module function (a function declaration or const function, not async or a generator) whose parameter receives a proven app or router, at the function's only call with that object anywhere, a top-level unguarded call (positional argument to an identifier parameter, or an object-literal property to an object-pattern parameter naming that key); the parameter not reassigned, aliased, returned, passed to another call or used in a nested function, every use on it a plain `p.use(...)` that mounts no router or app (RealWorld `configureMiddlewares({ app })`) | DA-E1 entries placed at the call, in body order, with `via: {function, file, span}` of the call | any condition not met: the DA-E1 escape entry as before; a body `use` that is guarded or after a return or throw of the body: `mounted_middleware_unknown` "conditional registration" |
| DA-E4 | Review fix: `router.route(p).all(f...)` chained before a method call of the same `route(p)` builder (`route(p).all(requireAuth).get(h)`; Express 4.21.1 `Route.all` / `Route.dispatch` and router 2.2.0 push one route stack entry per call and run them in order, `all` entries for every method) | the `all` handlers lead the later method's route `middleware` (AA1), in chain order; the `all` step is no route of its own | an `all` step chained after the last method: an `ANY` route as before; a same-method step chained earlier: no claim (DAD) |
| DA-E5 | Review fix: a DA-E1 middleware argument that is a function of length 4 or more (JavaScript `Function.length`: parameters before the first default or rest parameter), as an inline function or a name bound to a function declaration or a module-level const function, locally or through one import (Express 4.21.1 `Layer.handle_request` and router 2.2.0: `fn.length > 3` is skipped for a request without an error) | route attribute `mounted_error_handlers`: name, `use` path, file and span; never in `mounted_middleware` (it does not run for a normal request) | length not proven (a call, an unresolved name): DA-E1 as before |
| DA-E6 | `app.param(name, f)` or `router.param(name, f)` on a proven app or router with a literal name (`app.param` also a list of them), for a route of that app or router whose path has the parameter, or below a `use` path of it that has (Express 4.21.1 `Router.process_params`, router 2.2.0: `f` runs before the first layer with the parameter, wherever it is registered) | route attribute `param_callbacks`: name, file and span | a name that is not read, or some mount chains only: the entry has a `reason` |
| DA-E7 | for a route in no test file, a registration, mount or function receiving the app or router whose call is in a test file (`internal/testscope`, the user's `tests.include` and `tests.exclude` included), and an app a test file creates | left out of every list and of the count of mount chains | a route in a test file, and a router only a test mounts, keep every entry |
| DA-X1 | `.layer(e)` / `.route_layer(e)` on a proven `axum::Router` (ADR 0016 recognition) after the route's registration on that router, or after the `nest` / `merge` / factory return that moved the route's router into it (axum 0.7.9 and 0.8.8 `path_router.rs`: both map over the routes held at the call) | route attribute `layers`: expression as written, method, file, span, innermost first; only layers every mount chain applies | conditional layer, layers on some mount chains only: `layers_unknown`; receiver not a proven Router (kftray's tower client layer): nothing |
| DA-X2 | a layer argument that is a call to `tower_http::validate_request::ValidateRequestHeaderLayer::bearer` / `::basic` (tower-http 0.6.8), `axum::middleware::from_fn(f)` / `from_fn_with_state(s, f)`, or the `axum_login::login_required!` macro (0.18.0), resolved by the shared Rust resolver | `declares: {library, detail}` (tower-http, axum-login with the backend type as written) or `middleware_function: f` as written (from_fn) | every other layer (`ServiceBuilder` stacks included): the expression as written only |
| DA-X3 | AG-F: `.layer(e)` / `.route_layer(e)` on the method router of a route (`get(h).layer(e)`): axum 0.7.9 and 0.8.8 `method_routing.rs` map it over the endpoints the method router holds at the call, so it wraps the methods chained before it, never later ones | `layers` entries with `on: "method_router"`, innermost (before every Router layer); DA-X2 and DA-X4 apply to `e` | conditional: `layers_unknown` |
| DA-X4 | AG-F: a layer argument that is a method chain on tower's `ServiceBuilder::new()`: every method is tower's layer-adding builder method (tower 0.4.11, 0.5.2, 0.5.3) or tower-http's `ServiceBuilderExt` method (0.6.8), or an identity (`into_inner`, `check_*`) | `stack` on the layer entry: each inner layer as written in written order (tower applies the first written outermost), `.layer(e)` / `.option_layer(e)` with DA-X2's names | another method in the chain (`service`, a user trait's method): no `stack`, the layer as written only (DAD) |
| DAD | everything else (custom auth inside handler bodies, decorators, `Request` inspection, Starlette middleware, guards in Nest, Tauri capabilities) | nothing | always |

## Claim contract: chain (rows CH)

Start: any node at any level (component, file, route, handler, function or
method, client call, IPC call or command, CLI command, MCP tool, table). Direction up, down or
both; all branches.

| id | form | step [wording] |
|---|---|---|
| CH1 | `calls` | down: callee [calls], a function, a method or a class that the code creates (`new X()`, Python's `X()`); up: caller [called by]: a function or method, or for code outside them the constant, class, file, route, server action, command or tool that holds it (rows CW-2 to CW-5 of [callers.md](../../lang/callers.md)) |
| CH2 | `contains` function/method → client call or IPC call | down: the call [makes request]; up: its owner [made in] |
| CH3 | `calls_route` | down: route [calls route, tier as stored]; up: client call |
| CH4 | `exposes_route` | down from a route: its handler [handled by]; up from a handler: its route |
| CH5 | `invokes_command`, `exposes_command` | as CH3/CH4 for Tauri IPC |
| CH6 | `reads_table`, `writes_table` | down: table [reads / writes, "may read / may write" when inferred, ADR 0056 I8 wording]; up from a table: its accessors; each edge carries `access`, the owner's `table_access` entry as change impact's I8 step reads it (tool, role, operations, rows, verification `oracle`/`mapped`, assumes; T030 D7) |
| CH7 | `contains` function/method → function/method (nested) | down from any function: nested functions, dashed [contains, not a call]; up from an inner function to its enclosing one only when the inner one has no stored caller (ADR 0045 `enclosing` rule) |
| CH8 | Angular `renders`, `injects`, `routes_to`, `loads_children` (stored) | followed, dashed, with ADR 0056 I9 wording |
| CH9 | a start or step that is a component or a file | component: its CE1-CE4 links, transitively over components; file: the union of the chains of its symbols, routes, calls and tables |
| CH10 | a member whose node is test scope | not followed; counted per step ("n hidden by test scope") |
| CH11 | a step ending at a function with no stored caller (up), or an AA3 dependency step | an end line "? not modelled": "no stored caller and no resolved bridge; JSX renders and passed callbacks are followed only where the tag or value resolves to this function, other dependency injection and dynamic calls are not modelled" (O4 (a); review fix: worded after AG-B5, whose stored `renders` / `passes_function` facts are followed as dashed bridges before this end line applies), DI from DA-F steps named; review fix: downstream, a function with nothing to follow whose file stores an `unresolved_calls` diagnostic ends with "? not modelled: no stored callee; <file> has n calls the indexer could not resolve, not followed (this function's calls may be among them)"; a class that a call reached and that makes calls of its own ends with "? not modelled: calls in fields and static blocks of a class are not followed" (ADR 0148) |
| CH12 | caps | the requested depth (default 6, at most 10 since T042), 2,000 members, fan-out 200 per node (ADR 0056 defaults); every binding cap reported per step ("+ n beyond step 6") |
| CH13 | (TOP-2 of 2026-11-18, `serve --project` only) a client call member with a stored cross-repository project link (down), a route member another member's calls link to (up), or a CE8 link of a component chain | one step into the other member's muted card: its route (down) or call (up) [calls route in <repo> / called by client call in <repo> (project link), the link's tier], and an end line "continues in <repo>" with the link's assumption: the other repository is not walked |
| CH14 | (T104) `exposes_cli_command`, `exposes_tool` and `has_subcommand` | as CH4 for a CLI command or MCP tool: down from a command or tool: its handler [handled by], and from a command its subcommands [has subcommand]; up from a function: the commands and tools it handles [handles command / handles tool], beside CH4's routes, and from a command its parent [subcommand of]. A command or tool member carries `record_tier`, `label` (the name the user types or sees: the program and path, or the path alone when the program is not proven, a tool's name; the view names the member by it, never by the node's internal name `CLI …` / `TOOL …`) and, when inferred, `assumes`; a CLI or MCP start carries `record_tier` and `assumptions` with their texts. An edge with an inferred end, or stored as inferred, is an inferred step: its tier is never `fact`, its wording says "may" ("may be handled by", "may handle command", "may handle tool", "may have subcommand", "may be subcommand of") and it carries `entry_assumptions` (`{id, text}`) |
| CH15 | (ADR 0104) `calls_procedure` and `exposes_procedure` | as CH3 and CH4 for a remote procedure: down from a call to its procedure [calls procedure], with the call's assumptions, and to the function that implements it [handled by]; up from a function to the procedures it implements [handles procedure] and from a procedure to its calls [called by]. The implementing step may be a constant that holds `Effect.fn(...)` (a `variable`, ADR 0137). A procedure whose function is written in place has no handler step | an unlinked call ends the chain |
| CH16 | (ADR 0130) `calls_db_function`, `invokes_edge_function`, `reads_bucket`, `writes_bucket`, `runs_function` and `runs_module` | down from any owner: the function of the Supabase migrations it calls [calls database function], the edge function it invokes [invokes edge function], the storage bucket it uses [reads bucket / writes bucket]; from an edge function: its entry file [runs file] and the functions that file calls [runs]; up: the callers and users [called by / invoked by / read by / written by] and the edge function that runs a function or file [run by edge function]; tier and confidence are the edge's |
| CH17 | (ADR 0147) a function or method of the downstream side that makes calls the index could not resolve (`unresolved_unknown_call_sites` of its file, by caller; a call without one belongs to the smallest function of the chain around it), whether other calls of it are followed or not | an end line with the calls whose name a function or method of the project has: "2 more calls in this function could not be followed: notifier.PushCommits (line 434), send (line 440)." ("calls" without "more" when none is followed), one entry per function called with its first line ("ctx.JSONError (line 1017 and 14 more)"), five by line, then "3 more"; the call as the code writes it while the file is as indexed, else its name. Calls with a name no function of the project has are counted behind them ("3 other calls match no function in the project."), and alone only at a function without a followed call. It takes the place of CH11's count of the whole file |
| CH18 | (ADR 0148) `contains` class → its constructor (`constructor`, `__init__`) | down from a class that the code creates: its constructor [runs its constructor]; up from a constructor to its class [runs when created]. The class's other methods are not followed: they run only when something calls them. Neither are the calls of the class itself, in both directions (row WK-1 of [callers](../../lang/callers.md)); CH11 says so |
| CHD | every other edge kind | not followed; counted as "not followed: <kind> ×n" |

Path tier: the weakest edge on it; the inspector says where ("inferred 0.9
at step 3").

**Map budget** (decided default, measured in the inventory §4): on the map
at most 3 steps each way, 5 members per step and 40 members in total; the
rest folds into per-step counts with "Open in Flow tab". The inspector lists
every member within the caps grouped per step (virtualised). Fits on
fastapi: route chains 23 of 23 both ways; langflow: 124 of 296 downstream.
