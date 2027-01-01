# Package manifests

T026, ADR 0079; extractors-48 (renumbered at merge); contract v1
unchanged (`package` is an extensible node kind). The claim contract is the
components table of `docs/contract/claims/architecture-graph.md`: rows CM-M1 to
CM-M5, CM-W1 and CM-U1 are the indexer's (`internal/extract/packages`,
`Contract`), the other rows are the server's (`internal/server/architecture.go`).
`TestPackagesContractRows` and `TestComponentContract` keep code and table
1:1; `TestComponentsFixture` reaches every indexer row on
`testdata/fixtures/components` (golden `components.golden.json`).

The pass runs at link time over the retained sources and the cached Python
and Go facts; it parses nothing and runs no manifest code. It states what a
manifest says and nothing else: components, kinds and visibility are server
computations over these nodes.

## Node

One `package` node per confirmed manifest: level 2, identity
`package:<manifest path>#<name>` (the directory when a `setup.py` names no
literal name), `file` the manifest, a span over the whole manifest and its
content hash. Attributes: `ecosystem` (`npm`, `cargo`, `python`, `go`),
`name` (null when none), `directory`, and per ecosystem:

| ecosystem | attributes |
|---|---|
| npm | `dependencies` (names of `dependencies`, `devDependencies`, `peerDependencies`, `optionalDependencies`), `workspaces` (as written, when a string array or `{packages: [...]}`), `bins` (the command names npm installs, by npm's normalisation: a string `bin` is named by the package name, an object entry by its key; the name is the key's basename after `\` and `:` become `/`; an entry with a non-string value, a key `""`, `.` or `..`, or a target `""`, `.` or `/` is dropped, as npm drops it; one name per command; a `bin` array and `directories.bin` are not read), `dev_dependencies` (the names of `devDependencies` alone), `entries` (the files that `module`, `exports`, `types` and `browser` name, 40 at most), `main` (as written), `version`, `private` (when true), `ranges` (the range written for each dependency that another manifest of the repository is named after), `commands` (the scripts `start`, `start:prod`, `dev`, `develop`, `serve`, `deploy`, `android` and `ios`, and those these name in turn (`npm run server`), as written, without the environment values they set, credentials masked, at most 160 characters each) |
| cargo | `dependencies` (every dependency table, top level and `[target.*]`, renamed entries by their `package`), `bins` (`[[bin]]` names), `lib` (a `[lib]` table), `autobins` (false only for a literal `autobins = false`) |
| python (`pyproject.toml`) | `dependencies` (PEP 508 names of `[project].dependencies`, keys of `[tool.poetry.dependencies]` but `python`), `scripts` (`[project.scripts]` and `[tool.poetry.scripts]` names) |
| python (`setup.py`, `setup.cfg`) | none of these; every python manifest has `programs` (`manage.py`, `wsgi.py`, `asgi.py`, `__main__.py` and files with a program guard, nearest manifest wins) and `code` (true with another module) |
| go | `main_files` (the module's Go files in package `main` that declare `func main`, nearest `go.mod` wins), `code` (true with a package other modules can import: not `main`, not below `internal/`) |
| maven, gradle | as below, and `main_files` (the module's `.java` and `.kt` files under `src/main` that declare a `main`), `android_app` (true for a Gradle module that applies `com.android.application`, by its id or its name in the version catalog), `code` (true with a source file under `src/main`), `runs_as` (the first of `parent`, `platform` for `java-platform`, `war`, `quarkus`, `micronaut`, `ktor`, `program` for a main class or the `application` plugin, `lambda` for a handler class of AWS Lambda), `spring_boot_app` (the file of the class with `@SpringBootApplication`) |

A python manifest with a `[build-system]` table has `build` true. Every manifest
has `servers` when code below its folder creates a server: `file`, `call`,
`grpc`, `idle` (the place makes a server and does not start it) and `local` (the
file binds it to the same machine). The forms are a closed list: `listen` on an application of Express,
Fastify, Koa, Nest, Hono or `node:http`; `Bun.serve` and `Deno.serve`; an app
object of FastAPI, Flask, Starlette, Litestar, Sanic or Quart; `uvicorn.run`;
`http.ListenAndServe`; `axum::serve`, `HttpServer::new`, `warp::serve`; and a
gRPC server with a registered service in Go, Java, Kotlin, Node, Python and
Rust. A comment or a text that names one doesn't count.

The file node of a workspace or Wrangler file has `role_signs`: `lists_packages`
when its list names packages (`packages:` of `pnpm-workspace.yaml`, `workspaces`,
`members`, `use`, `include`, `<module>`), and `main` and `pages` for what a
Wrangler file runs and serves. A Python, Go, JavaScript, TypeScript, PHP, Ruby,
Java or Kotlin file under no manifest has there `web` (it is `manage.py`,
`wsgi.py`, `asgi.py`, `config.ru` or an `index.php` at most one folder deep),
`servers` as above, with Sinatra, and `program` (it holds a program entry).

The role of a component on the architecture map is read from these attributes
([ADR 0156](../adr/0156-the-map-by-layers-and-roles.md)).

## Rows

- **CM-M1** `package.json` with a nonempty string `name`. No `name` (or an
  empty one): a `workspaces` root is CM-W1, anything else is not a package.
- **CM-M2** `Cargo.toml` with `[package]` and a string `name`, read with
  `internal/extract/cargotoml` (accepts multi-line inline tables). Only
  `[workspace]`: CM-W1.
- **CM-M3** `pyproject.toml` with a string `[project].name`, else
  `[tool.poetry].name`, read with the same TOML reader. Tool configuration
  only: not a package; `[tool.uv.workspace]` without a project: CM-W1.
- **CM-M4** `go.mod` with a `module` directive.
- **CM-M5** `setup.py` with a module-level call of `setup` imported from
  `setuptools` or `distutils.core` (`from ... import setup`, or
  `import setuptools` / `import distutils.core` with or without an alias),
  found in the cached Python facts; its name only when `name=` is one plain
  string literal. `setup.cfg` with `[metadata] name`. Read only in a
  directory that no CM-M1..M4 package and no CM-U1 manifest encloses (same
  directory or an ancestor); enclosed, or without such a call: not a
  package, no diagnostic.
- **CM-W1** workspace roots without a package of their own: no node.
- **CM-U1** (the unknown branch) every other form of these file names:
  invalid JSON, a JSON value that is not an object, a non-string `name`,
  TOML the reader refuses, `[package]` or `[project]` without a string
  name, a `Cargo.toml` with neither `[package]` nor `[workspace]`, a
  `go.mod` without a module directive, a `setup.py` that was not read as
  Python (too large, parse failure, rejected syntax), a name that cannot
  form an identity. One `component_manifest_unread` info diagnostic on the
  manifest; the server shows the directory as an unread component of
  unknown kind, and its files never fall to an ancestor.

A failure in one manifest never affects another.
