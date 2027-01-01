# Frameworks found, not read

T084, ADR 0095, widened by T096 and by T104 (areas `cli` and `mcp`,
extractors-66; ADR 0103 Revisions 1 and 3; the Go family read since
extractors-68, ADR 0103 Revision 4, and the Python family since
extractors-69, ADR 0103 Revision 5), and by T124 (Maven, Gradle and
Composer manifests, Java and PHP frameworks, extractors-70; ADR 0095
Revision 2); extractors-65; contract v1 unchanged (a new info
diagnostic code and an open `file` node attribute, both additive). The code
tables are `Forms`, `Frameworks` and `Read` in `internal/extract/notread`
(`TestNotReadContract` keeps them equal to the tables below, and checks
that no package of the framework table is in the read list) and
`notReadRows` in `internal/server/notread.go` (`TestNotReadServerContract`).

This is the one table of what Graphvein finds and does not read (ADR 0147,
extractors-73): frameworks, ORMs, database clients, job queues, HTTP clients
and the SDKs of outside systems. The reader of table access and the reader of
HTTP clients take their lists from it. Each library is found by the manifest
that declares it and by the files that import it. The user sees one line per
kind on every page and in every answer that is incomplete because of it, so a
thin API page is not read as "this repository has no API". The line claims no
route, node or edge. A library that no file imports is called "declared": it
may be unused.

## What the indexer stores

The pass runs at link time over the retained sources; it runs no manifest
code and reads no source file other than the manifests below. For every
manifest that declares at least one package of the framework table:

- one `framework_not_read` info diagnostic on the manifest, with a
  message naming each declared package, its framework and its area
  (the message is for people; the server never parses it);
- the attribute `frameworks_not_read` on the manifest's `file` node: a
  list of `{package, framework, area}` in package order, one entry per
  declared package of the table (the structured form the server reads).

A manifest that declares none gets neither. A manifest the pass cannot
read (row FN-U) gets neither, and no diagnostic of this class: the
component pass already reports an unreadable `package.json`, `Cargo.toml`,
`pyproject.toml` or `go.mod` (`component_manifest_unread`).

## Manifest forms

| Row | Manifest | Declared names read |
|---|---|---|
| FN-M1 | `package.json` (a JSON object) | the keys of the `dependencies` and `devDependencies` objects, but not the names of packages the repository holds itself |
| FN-M2 | `pyproject.toml` | the PEP 508 names of `[project].dependencies`, of every list of `[project.optional-dependencies]` and of every list of `[dependency-groups]`, and the keys of `[tool.poetry.dependencies]`, `[tool.poetry.dev-dependencies]` and every `[tool.poetry.group.<name>.dependencies]` (but `python`); T096: the PEP 508 names of the `[tool.uv]` `dev-dependencies` list |
| FN-M3 | a file named `requirements*.txt` | the PEP 508 name at the start of each logical line (T096: physical lines ending in `\` joined as pip's `join_lines` does), after removing a comment as pip's `ignore_comments` does (a `#` at the start or after whitespace); a `name @ url` line (T096) by its name; lines starting with `-` (options, `-r` and `-c` includes, which are not followed), and other lines naming a URL or a path (containing `://`, or starting with `.` or `/`) are skipped |
| FN-M4 | `go.mod` | the module path of each `require` directive (single-line or block) without an `// indirect` comment |
| FN-M5 | `Cargo.toml` | the names of every dependency table (top level and `[target.*]`, `dependencies`, `dev-dependencies`, `build-dependencies`), a renamed entry by its `package`; T096: the aliases `dev_dependencies` and `build_dependencies` at the same levels, only in a manifest with a `[package]` table whose `edition` is absent or the string `2015`, `2018` or `2021` (edition 2024 refuses them), and only where the hyphenated table of the same level is absent (Cargo then ignores the alias) |
| FN-M6 | `pom.xml` | (T124) XML whose root element is `project`, in any namespace: `groupId:artifactId` of each `dependency` directly under the project's `dependencies`, as the build file reader reads them ([java-builds.md](../lang/java-builds.md), ADR 0117): a property reference is replaced by the property the POM or its parents in the repository write. The POM is never built: a coordinate with a property the repository does not write, or that a profile sets, is not read (FN-U, counted by FN-P); `dependencyManagement`, `profiles` (their dependencies counted by FN-P), plugins and what a parent declares (read on the parent's own file) are not read here |
| FN-M7 | `build.gradle`, `build.gradle.kts` | (T124) per line, a configuration of the closed list `implementation`, `api`, `compile`, `compileOnly`, `runtimeOnly`, `runtime`, `testImplementation`, `testCompile`, `testRuntimeOnly`, `developmentOnly` with a coordinate the build file reader reads (ADR 0117): string notation, map notation of literals, a `libs.` reference the build's `gradle/libs.versions.toml` defines, or a string whose version alone is computed. The build script is text, never evaluated; it is lexed by the rows of the Gradle lexer audit below, so a line is read only where a compiler sees code. `platform(...)` of a read coordinate declares no framework; every other form of a closed-list configuration is not read (counted by FN-P); `classpath` and other configurations are not read and not counted |
| FN-M8 | `composer.json` | (T124) a JSON object: the keys of the `require` and `require-dev` objects; a file that is not a JSON object, or a section that is not one, is counted by FN-P |
| FN-U | (unknown, default) | every other form claims nothing: invalid JSON, TOML or XML, a non-object `dependencies`, `peerDependencies` and `optionalDependencies` (declared by libraries for their users), `setup.py` and `setup.cfg` (`install_requires` is code or configuration the pass does not read), `Pipfile`, `environment.yml`, Composer `suggest`, workspace catalogs, and anything else |

Readings (T096), checked against pip 26.1.2 (`pip/_internal/req/req_file.py`
`preprocess`: `join_lines`, then `ignore_comments`) and Cargo 1.97.0
(`cargo metadata --no-deps` on fixture manifests):

- pip joins a line ending in `\` with the next one (the backslashes at
  both ends of the continued line removed), unless the line is a comment
  line (a `#` at its start or after leading whitespace); a joined line
  whose first part is an option (`--index-url x \` then `flask`) is an
  option line, so its later part is no requirement. A `#` inside a word
  (`a#b`) starts no comment.
- A `name @ url` line (PEP 508 URL requirement, extras allowed before
  `@`) declares `name`; a bare URL or path line names no distribution
  the pass reads (`#egg=` fragments are not read).
- `[tool.uv] dev-dependencies` (uv's older spelling of the `dev` group) is
  a list of PEP 508 strings, read like `[dependency-groups]`.
- Cargo reads `[dev_dependencies]` and `[build_dependencies]` (and the
  same under `[target.<cfg>]`) as the hyphenated tables before edition
  2024, ignores the alias when both spellings are present, and refuses
  the manifest from edition 2024; an edition the pass cannot read (a
  workspace-inherited `edition.workspace = true`) leaves the aliases
  unread.

Name matching: npm and Cargo names, and Maven coordinates (`group:artifact`), exactly as written; Composer names case-insensitively (Composer lower-cases them); Python names after
PEP 503 normalisation (lower case, runs of `-`, `_` and `.` as one `-`);
a Go module path when it equals the table's path or the path followed by a
major-version suffix `/vN` (N an integer of at least 2). A declared path
that is itself on the read list is never matched (T108: `github.com/labstack/echo/v4`
is read, so FN-F28 matches only the other echo module paths).

## Read in part

Review finding F6 (T124): a build manifest of rows FN-M6..FN-M8 that
holds declarations the pass does not read is recorded as read in part,
so its folder's answers never present an empty or short framework list as
complete. The record is the `file` node attribute `manifest_read_in_part`
(`{reason, forms, declarations_not_read}`; `declarations_not_read` is
null when a whole file, section or rest of a script was not read) and the
info diagnostic `manifest_read_in_part`, beside whatever the manifest did
declare. Rows FN-M1..FN-M5 are not recorded this way.

| Row | Rule |
|---|---|
| FN-P | a `pom.xml`, `build.gradle`, `build.gradle.kts` or `composer.json` with at least one form of the table below: the forms in table order, the declarations counted in them, and the reason "read in part: N declarations not read (...); frameworks they declare are not listed" |

| Form | Manifest | Not read |
|---|---|---|
| `malformed` | `pom.xml`, `composer.json` | not well-formed XML with a `project` root, or not a JSON object: nothing in the file |
| `not_an_object` | `composer.json` | a `require` or `require-dev` section that is not a JSON object |
| `property_reference` | `pom.xml` | a direct dependency whose `groupId` or `artifactId` holds a property the repository does not write |
| `incomplete_coordinate` | `pom.xml` | a direct dependency without a `groupId` or an `artifactId` |
| `profile_dependency` | `pom.xml` | each dependency of a `profiles/profile/dependencies` |
| `version_catalog` | Gradle | a closed-list configuration line naming a `libs.` entry the build's version catalog does not define, or with no catalog in the repository |
| `platform` | Gradle | a closed-list configuration line with `platform(` (also `enforcedPlatform(`) of a coordinate that is not read |
| `interpolation` | Gradle | a closed-list configuration line with `$` outside the version of a coordinate |
| `map_notation` | Gradle | a closed-list configuration whose argument starts with a `group` key and is not made of literals only |
| `local_files` | Gradle | a closed-list configuration line with `files(` or `fileTree(` |
| `other_form` | Gradle | any other line of a closed-list configuration followed by an argument (a parenthesis, a quote, `$` or a name), but not `project(...)` (a project of the same build) |
| `unclosed_literal` | Gradle | a string or comment that does not close: the rest of the script from the line where it opens |

## Gradle lexer audit

Review finding F5 (T124). The lexical forms the Groovy DSL (Groovy 4
language specification, "Syntax") and the Kotlin DSL (Kotlin 2 grammar)
give comments and strings: `notread.GradleLexForms` is this list, one
lexer branch per row, and `TestGradleLexForms` reaches every row. A
comment is blanked; a multi-line or slashy string is masked; a
single-line string or character literal is kept (a coordinate is one).

| Row | DSL | Form |
|---|---|---|
| GL-1 | both | line comment `//` to the end of the line |
| GL-2 | groovy | block comment `/* ... */` (also `/** ... */`), not nested: it ends at the first `*/` |
| GL-3 | kotlin | block comment `/* ... */`, nested: each `/*` inside needs its own `*/` |
| GL-4 | both | shebang line `#!` at the start of the file |
| GL-5 | both | single-line string `"..."` with backslash escapes and `${...}` templates (a GString in Groovy), ending on its line |
| GL-6 | groovy | single-quoted string `'...'` with backslash escapes, ending on its line |
| GL-7 | kotlin | character literal `'x'` with backslash escapes, ending on its line |
| GL-8 | both | triple-quoted string `"""..."""`, may span lines (Groovy: escapes and templates; Kotlin: raw, templates) |
| GL-9 | groovy | triple single-quoted string `'''...'''`, may span lines, backslash escapes |
| GL-10 | groovy | slashy string `/.../` where an operand may start (after `(`, `,`, `=`, `[`, `{`, `:`, `;`, an operator, or at a line start), backslash-escaped `/`, may span lines |
| GL-11 | groovy | dollar-slashy string `$/.../$`, escapes `$$` and `$/`, may span lines |

## Framework table

Every package Graphvein's readers read is excluded (the read list below).
Area is one of `http_routes` (HTTP routes), `rpc` (RPC procedures),
`orm` (tables and the code that uses them), `cli` (command-line
frameworks), `mcp` (MCP server libraries) and, since extractors-73,
`migrations` (SQL files that create tables, and the tools that run them), `queries`
(which code uses which table, where the tables come from elsewhere), `jobs`
(job queues, schedules and message brokers), `messages` (messages between the
processes of a desktop app), `requests` (HTTP clients), `outside` (SDKs of
outside systems) and `deploy` (infrastructure written as code).

The column Imports names the modules that show the framework in the code: empty
for the module with the package's own name, `-` for none. A module covers what
lies below it; `module#A,B` counts only the exports A and B. A package that
ends in `*` stands for every package that starts so. "import" in the last
column marks a package whose declaration alone shows nothing, "driver" a
database driver as well: it counts only in a file that imports no library that
Graphvein reads and that takes a driver (Drizzle, Prisma, SQLAlchemy,
SQLModel). The `cli` and `mcp` rows
(T104, from extractors-66) list only libraries that no Graphvein reader
reads; a CLI library is often a dependency of a build script or of
another library, so the notice says "declared", never "the CLI uses".
The Go reader of CLI commands and MCP tools (Cobra, the MCP Go SDK,
mcp-go) is part of this release (ADR 0103 Revision 4); its packages are
on the read list and rows FN-F80..FN-F82 are retired. The TypeScript
reader (Commander.js with its typed wrapper, yargs, the MCP TypeScript SDK
v1 and v2; [entry-typescript.md](../contract/claims/entry-typescript.md))
is part of it too: its packages are on the read list and rows
FN-F70..FN-F74 are retired. The Python reader (Click, Typer and
typer-slim, the MCP Python SDK, FastMCP and fastmcp-slim;
[entry-python.md](../contract/claims/entry-python.md)) is part of it as
well: its packages are on the read list and rows FN-F75..FN-F79 and
FN-F88 are retired. The Rust reader (clap's derive and builder, rmcp;
[entry-rust.md](../contract/claims/entry-rust.md)) is part of it too: its
packages are on the read list and rows FN-F83..FN-F87 are retired. tRPC is
read since extractors-72 ([trpc.md](trpc.md)): `@trpc/server` is on the read
list and row FN-F7 is retired. Effect RPC is read since the same version
([effect-rpc.md](effect-rpc.md)): `@effect/rpc` is on the read list. The requests of Effect's HTTP client are
read since extractors-73 ([effect-http.md](effect-http.md)): rows FN-F121 and
FN-F122 are retired. So are the commands of Effect
([entry-effect.md](../contract/claims/entry-effect.md)): rows FN-F123 and
FN-F124 are retired. The servers of Effect are read, too: rows FN-F119 and
FN-F120 are retired. So are the tools of its MCP servers: rows FN-F128 and
FN-F129 are retired. Rows
FN-F46..FN-F69 are libraries no reader was designed for: they are found,
not read until a reader for them ships; the change that ships one moves
its packages to the read list.

| Row | Ecosystem | Package | Framework | Area | Imports | Shown by |
|---|---|---|---|---|---|---|
| FN-F1 | npm | `hono` | Hono | http_routes |  |  |
| FN-F2 | npm | `fastify` | Fastify | http_routes |  |  |
| FN-F3 | npm | `@nestjs/core` | NestJS | http_routes | `@nestjs/core @nestjs/common` |  |
| FN-F4 | npm | `koa` | Koa | http_routes |  |  |
| FN-F5 | npm | `@hapi/hapi` | hapi | http_routes |  |  |
| FN-F6 | npm | `elysia` | Elysia | http_routes |  |  |
| FN-F8 | npm | `@grpc/grpc-js` | gRPC | rpc |  |  |
| FN-F9 | npm | `mongoose` | Mongoose | orm |  |  |
| FN-F10 | npm | `kysely` | Kysely | orm |  |  |
| FN-F11 | npm | `knex` | Knex | orm |  |  |
| FN-F12 | npm | `@mikro-orm/core` | MikroORM | orm |  |  |
| FN-F13 | npm | `objection` | Objection.js | orm |  |  |
| FN-F14 | python | `flask` | Flask | http_routes |  |  |
| FN-F15 | python | `django` | Django | http_routes |  |  |
| FN-F16 | python | `djangorestframework` | Django REST framework | http_routes | `rest_framework` |  |
| FN-F17 | python | `sanic` | Sanic | http_routes |  |  |
| FN-F18 | python | `tornado` | Tornado | http_routes |  |  |
| FN-F19 | python | `falcon` | Falcon | http_routes |  |  |
| FN-F20 | python | `quart` | Quart | http_routes |  |  |
| FN-F21 | python | `litestar` | Litestar | http_routes |  |  |
| FN-F22 | python | `bottle` | Bottle | http_routes |  |  |
| FN-F23 | python | `pyramid` | Pyramid | http_routes |  |  |
| FN-F24 | python | `grpcio` | gRPC | rpc | `grpc` |  |
| FN-F25 | python | `peewee` | Peewee | orm |  |  |
| FN-F26 | python | `tortoise-orm` | Tortoise ORM | orm | `tortoise` |  |
| FN-F27 | python | `mongoengine` | MongoEngine | orm |  |  |
| FN-F28 | go | `github.com/labstack/echo` | Echo | http_routes |  |  |
| FN-F30 | go | `github.com/gofiber/fiber` | Fiber | http_routes |  |  |
| FN-F31 | go | `github.com/julienschmidt/httprouter` | httprouter | http_routes |  |  |
| FN-F32 | go | `github.com/beego/beego` | Beego | http_routes |  |  |
| FN-F33 | go | `github.com/grpc-ecosystem/grpc-gateway` | gRPC-Gateway | http_routes |  |  |
| FN-F34 | go | `google.golang.org/grpc` | gRPC | rpc |  |  |
| FN-F35 | go | `connectrpc.com/connect` | Connect | rpc |  |  |
| FN-F36 | go | `entgo.io/ent` | Ent | orm |  |  |
| FN-F37 | go | `github.com/uptrace/bun` | Bun | orm |  |  |
| FN-F38 | go | `xorm.io/xorm` | xorm | orm |  |  |
| FN-F39 | cargo | `actix-web` | Actix Web | http_routes |  |  |
| FN-F40 | cargo | `rocket` | Rocket | http_routes |  |  |
| FN-F41 | cargo | `warp` | warp | http_routes |  |  |
| FN-F42 | cargo | `poem` | Poem | http_routes |  |  |
| FN-F43 | cargo | `salvo` | Salvo | http_routes |  |  |
| FN-F44 | cargo | `tonic` | tonic | rpc |  |  |
| FN-F45 | cargo | `sea-orm` | SeaORM | orm |  |  |
| FN-F46 | npm | `@oclif/core` | oclif | cli |  |  |
| FN-F47 | npm | `cac` | cac | cli |  |  |
| FN-F48 | npm | `citty` | citty | cli |  |  |
| FN-F49 | npm | `meow` | meow | cli |  |  |
| FN-F50 | npm | `clipanion` | Clipanion | cli |  |  |
| FN-F51 | python | `fire` | Python Fire | cli |  |  |
| FN-F52 | python | `cyclopts` | Cyclopts | cli |  |  |
| FN-F53 | python | `docopt` | docopt | cli |  |  |
| FN-F54 | python | `cleo` | Cleo | cli |  |  |
| FN-F55 | go | `github.com/urfave/cli` | urfave/cli | cli |  |  |
| FN-F56 | go | `github.com/alecthomas/kong` | Kong | cli |  |  |
| FN-F57 | cargo | `argh` | argh | cli |  |  |
| FN-F58 | cargo | `structopt` | StructOpt | cli |  |  |
| FN-F59 | cargo | `bpaf` | bpaf | cli |  |  |
| FN-F60 | cargo | `pico-args` | pico-args | cli |  |  |
| FN-F61 | cargo | `lexopt` | lexopt | cli |  |  |
| FN-F62 | npm | `fastmcp` | FastMCP (TypeScript) | mcp |  |  |
| FN-F63 | npm | `mcp-framework` | mcp-framework | mcp |  |  |
| FN-F64 | npm | `@mastra/mcp` | Mastra MCP | mcp |  |  |
| FN-F65 | npm | `xmcp` | xmcp | mcp |  |  |
| FN-F66 | npm | `mcp-use` | mcp-use | mcp |  |  |
| FN-F67 | go | `github.com/metoro-io/mcp-golang` | mcp-golang | mcp |  |  |
| FN-F68 | go | `github.com/ThinkInAIXYZ/go-mcp` | go-mcp | mcp |  |  |
| FN-F69 | cargo | `rust-mcp-sdk` | rust-mcp-sdk | mcp |  |  |
| FN-F90 | maven | `org.springframework.boot:spring-boot-starter-webflux` | Spring WebFlux functional routes | http_routes | `org.springframework.web.reactive.function.server` |  |
| FN-F92 | maven | `org.springframework:spring-webflux` | Spring WebFlux functional routes | http_routes | `-` |  |
| FN-F93 | maven | `org.glassfish.jersey.core:jersey-server` | Jersey | http_routes | `org.glassfish.jersey` |  |
| FN-F94 | maven | `org.jboss.resteasy:resteasy-core` | RESTEasy | http_routes | `org.jboss.resteasy` |  |
| FN-F95 | maven | `io.micronaut:micronaut-http-server-netty` | Micronaut | http_routes | `io.micronaut.http.annotation` |  |
| FN-F96 | maven | `io.quarkus:quarkus-rest` | Quarkus REST | http_routes | `-` |  |
| FN-F97 | maven | `io.javalin:javalin` | Javalin | http_routes | `io.javalin` |  |
| FN-F98 | maven | `com.sparkjava:spark-core` | Spark Java | http_routes | `spark` |  |
| FN-F99 | maven | `io.grpc:grpc-stub` | gRPC | rpc | `io.grpc` |  |
| FN-F100 | maven | `org.springframework.boot:spring-boot-starter-data-jpa` | Spring Data JPA | orm | `org.springframework.data.jpa` |  |
| FN-F101 | maven | `org.hibernate.orm:hibernate-core` | Hibernate | orm | `org.hibernate` |  |
| FN-F102 | maven | `org.hibernate:hibernate-core` | Hibernate | orm | `-` |  |
| FN-F103 | maven | `org.mybatis:mybatis` | MyBatis | orm | `org.apache.ibatis` |  |
| FN-F104 | composer | `symfony/framework-bundle` | Symfony | http_routes |  |  |
| FN-F105 | composer | `symfony/http-kernel` | Symfony | http_routes |  |  |
| FN-F106 | composer | `symfony/routing` | Symfony | http_routes |  |  |
| FN-F107 | composer | `laravel/framework` | Laravel | http_routes |  |  |
| FN-F108 | composer | `slim/slim` | Slim | http_routes |  |  |
| FN-F109 | composer | `laminas/laminas-mvc` | Laminas MVC | http_routes |  |  |
| FN-F110 | composer | `doctrine/orm` | Doctrine ORM | orm |  |  |
| FN-F111 | composer | `illuminate/database` | Eloquent | orm |  |  |
| FN-F112 | maven | `jakarta.ws.rs:jakarta.ws.rs-api` | JAX-RS | http_routes | `jakarta.ws.rs` |  |
| FN-F113 | maven | `javax.ws.rs:javax.ws.rs-api` | JAX-RS | http_routes | `javax.ws.rs` |  |
| FN-F114 | maven | `org.springframework.cloud:spring-cloud-starter-gateway` | Spring Cloud Gateway | http_routes | `org.springframework.cloud.gateway` |  |
| FN-F115 | maven | `org.springframework.data:spring-data-jpa` | Spring Data JPA | orm | `-` |  |
| FN-F116 | maven | `org.mybatis.spring.boot:mybatis-spring-boot-starter` | MyBatis | orm | `-` |  |
| FN-F117 | maven | `org.jooq:jooq` | jOOQ | orm | `org.jooq` |  |
| FN-F118 | maven | `info.picocli:picocli` | picocli | cli | `picocli` |  |
| FN-F125 | npm | `@effect/sql` | Effect SQL | orm |  |  |
| FN-F126 | npm | `@effect/sql-*` | Effect SQL | orm |  |  |
| FN-F127 | npm | `effect` | Effect SQL | orm | `effect/sql#Migrator,Model,SqlClient,SqlModel,SqlResolver,SqlSchema effect/unstable/sql#Migrator,Model,SqlClient,SqlModel,SqlResolver,SqlSchema` | import |
| FN-F130 | npm | `electron` | Electron | messages | `electron#ipcMain,ipcRenderer` | import |
| FN-F131 | npm | `alchemy` | Alchemy | deploy |  |  |
| FN-F132 | npm | `bookshelf` | Bookshelf | orm |  |  |
| FN-F133 | npm | `knex-migrator` | knex-migrator | orm |  |  |
| FN-F134 | npm | `@clickhouse/client` | ClickHouse | orm |  |  |
| FN-F135 | npm | `@clickhouse/client-web` | ClickHouse | orm |  |  |
| FN-F136 | npm | `clickhouse` | ClickHouse | orm |  |  |
| FN-F137 | npm | `mongodb` | MongoDB | orm |  |  |
| FN-F138 | npm | `pg-promise` | pg-promise | queries |  | import |
| FN-F139 | npm | `sqlite` | sqlite | queries |  | import |
| FN-F140 | npm | `tedious` | tedious | queries |  | import |
| FN-F141 | npm | `mssql` | mssql | queries |  | import |
| FN-F142 | npm | `oracledb` | oracledb | queries |  | import |
| FN-F143 | npm | `slonik` | Slonik | queries |  | import |
| FN-F144 | npm | `typeorm` | TypeORM | queries |  | import |
| FN-F145 | npm | `@nestjs/typeorm` | TypeORM | queries |  | import |
| FN-F146 | npm | `sequelize` | Sequelize | queries |  | import |
| FN-F147 | npm | `sequelize-typescript` | Sequelize | queries |  | import |
| FN-F148 | npm | `pg` | pg | queries |  | driver |
| FN-F149 | npm | `postgres` | postgres | queries |  | driver |
| FN-F150 | npm | `mysql` | mysql | queries |  | driver |
| FN-F151 | npm | `mysql2` | mysql2 | queries |  | driver |
| FN-F152 | npm | `better-sqlite3` | better-sqlite3 | queries |  | driver |
| FN-F153 | npm | `sqlite3` | sqlite3 | queries |  | driver |
| FN-F154 | npm | `node:sqlite` | node:sqlite | queries |  | driver |
| FN-F155 | npm | `bun:sqlite` | bun:sqlite | queries |  | driver |
| FN-F156 | npm | `@libsql/client` | @libsql/client | queries |  | driver |
| FN-F157 | npm | `@neondatabase/serverless` | @neondatabase/serverless | queries |  | driver |
| FN-F158 | npm | `@vercel/postgres` | @vercel/postgres | queries |  | driver |
| FN-F159 | npm | `@planetscale/database` | @planetscale/database | queries |  | driver |
| FN-F160 | python | `django` | Django | orm |  |  |
| FN-F161 | python | `pymongo` | MongoDB | orm |  |  |
| FN-F162 | python | `motor` | MongoDB | orm |  |  |
| FN-F163 | python | `beanie` | Beanie | orm |  |  |
| FN-F164 | python | `pony` | Pony ORM | orm |  |  |
| FN-F165 | python | `clickhouse-connect` | ClickHouse | orm |  |  |
| FN-F166 | python | `clickhouse-driver` | ClickHouse | orm |  |  |
| FN-F167 | python | `aiopg` | aiopg | queries |  | import |
| FN-F168 | python | `databases` | databases | queries |  | import |
| FN-F169 | python | `psycopg` | psycopg | queries |  | driver |
| FN-F170 | python | `psycopg2` | psycopg2 | queries |  | driver |
| FN-F171 | python | `asyncpg` | asyncpg | queries |  | driver |
| FN-F172 | python | `pymysql` | PyMySQL | queries |  | driver |
| FN-F173 | python | `mysqlclient` | mysqlclient | queries | `MySQLdb` | driver |
| FN-F174 | python | `aiomysql` | aiomysql | queries |  | driver |
| FN-F175 | python | `asyncmy` | asyncmy | queries |  | driver |
| FN-F176 | python | `mysql-connector-python` | MySQL Connector | queries | `mysql` | driver |
| FN-F177 | python | `aiosqlite` | aiosqlite | queries |  | driver |
| FN-F178 | python | `sqlite3` | sqlite3 | queries |  | driver |
| FN-F179 | python | `pyodbc` | pyodbc | queries |  | driver |
| FN-F180 | python | `oracledb` | oracledb | queries |  | driver |
| FN-F181 | go | `github.com/ClickHouse/clickhouse-go` | ClickHouse | orm |  |  |
| FN-F182 | go | `go.mongodb.org/mongo-driver` | MongoDB | orm |  |  |
| FN-F183 | go | `github.com/jmoiron/sqlx` | sqlx | queries |  | driver |
| FN-F184 | go | `github.com/jackc/pgx` | pgx | queries |  | driver |
| FN-F185 | cargo | `clickhouse` | ClickHouse | orm |  |  |
| FN-F186 | cargo | `mongodb` | MongoDB | orm |  |  |
| FN-F187 | cargo | `tokio-postgres` | tokio-postgres | queries |  | import |
| FN-F188 | cargo | `postgres` | postgres | queries |  | import |
| FN-F189 | cargo | `deadpool-postgres` | deadpool-postgres | queries |  | import |
| FN-F190 | cargo | `rusqlite` | rusqlite | queries |  | import |
| FN-F191 | cargo | `mysql` | mysql | queries |  | import |
| FN-F192 | cargo | `mysql_async` | mysql_async | queries |  | import |
| FN-F193 | cargo | `diesel` | Diesel | queries |  | import |
| FN-F194 | cargo | `diesel-async` | Diesel | queries |  | import |
| FN-F195 | npm | `bullmq` | BullMQ | jobs |  |  |
| FN-F196 | npm | `@nestjs/bullmq` | BullMQ | jobs |  |  |
| FN-F197 | npm | `bull` | Bull | jobs |  |  |
| FN-F198 | npm | `@nestjs/bull` | Bull | jobs |  |  |
| FN-F199 | npm | `bee-queue` | Bee-Queue | jobs |  |  |
| FN-F200 | npm | `agenda` | Agenda | jobs |  |  |
| FN-F201 | npm | `@hokify/agenda` | Agenda | jobs |  |  |
| FN-F202 | npm | `node-cron` | node-cron | jobs |  |  |
| FN-F203 | npm | `cron` | cron | jobs |  |  |
| FN-F204 | npm | `node-schedule` | Node Schedule | jobs |  |  |
| FN-F205 | npm | `croner` | Croner | jobs |  |  |
| FN-F206 | npm | `@nestjs/schedule` | NestJS Schedule | jobs |  |  |
| FN-F207 | npm | `bree` | Bree | jobs |  |  |
| FN-F208 | npm | `pg-boss` | pg-boss | jobs |  |  |
| FN-F209 | npm | `graphile-worker` | Graphile Worker | jobs |  |  |
| FN-F210 | npm | `inngest` | Inngest | jobs |  |  |
| FN-F211 | npm | `@trigger.dev/sdk` | Trigger.dev | jobs |  |  |
| FN-F212 | npm | `kafkajs` | Kafka | jobs |  |  |
| FN-F213 | npm | `node-rdkafka` | Kafka | jobs |  |  |
| FN-F214 | npm | `@confluentinc/kafka-javascript` | Kafka | jobs |  |  |
| FN-F215 | npm | `amqplib` | RabbitMQ | jobs |  |  |
| FN-F216 | npm | `amqp-connection-manager` | RabbitMQ | jobs |  |  |
| FN-F217 | npm | `nats` | NATS | jobs |  |  |
| FN-F218 | npm | `@nats-io/*` | NATS | jobs |  |  |
| FN-F219 | python | `celery` | Celery | jobs |  |  |
| FN-F220 | python | `rq` | RQ | jobs |  |  |
| FN-F221 | python | `apscheduler` | APScheduler | jobs |  |  |
| FN-F222 | python | `dramatiq` | Dramatiq | jobs |  |  |
| FN-F223 | python | `huey` | Huey | jobs |  |  |
| FN-F224 | python | `arq` | arq | jobs |  |  |
| FN-F225 | python | `taskiq` | Taskiq | jobs |  |  |
| FN-F226 | python | `schedule` | schedule | jobs |  |  |
| FN-F227 | python | `kafka-python` | Kafka | jobs | `kafka` |  |
| FN-F228 | python | `confluent-kafka` | Kafka | jobs |  |  |
| FN-F229 | python | `aiokafka` | Kafka | jobs |  |  |
| FN-F230 | python | `pika` | RabbitMQ | jobs |  |  |
| FN-F231 | python | `aio-pika` | RabbitMQ | jobs |  |  |
| FN-F232 | python | `kombu` | Kombu | jobs |  |  |
| FN-F233 | python | `nats-py` | NATS | jobs | `nats` |  |
| FN-F234 | python | `faststream` | FastStream | jobs |  |  |
| FN-F235 | go | `github.com/go-co-op/gocron` | gocron | jobs |  |  |
| FN-F236 | go | `github.com/robfig/cron` | robfig/cron | jobs |  |  |
| FN-F237 | go | `github.com/hibiken/asynq` | Asynq | jobs |  |  |
| FN-F238 | go | `github.com/RichardKnop/machinery` | Machinery | jobs |  |  |
| FN-F239 | go | `github.com/gocraft/work` | gocraft/work | jobs |  |  |
| FN-F240 | go | `github.com/riverqueue/river` | River | jobs |  |  |
| FN-F241 | go | `github.com/segmentio/kafka-go` | Kafka | jobs |  |  |
| FN-F242 | go | `github.com/IBM/sarama` | Kafka | jobs |  |  |
| FN-F243 | go | `github.com/Shopify/sarama` | Kafka | jobs |  |  |
| FN-F244 | go | `github.com/confluentinc/confluent-kafka-go` | Kafka | jobs |  |  |
| FN-F245 | go | `github.com/twmb/franz-go` | Kafka | jobs |  |  |
| FN-F246 | go | `github.com/streadway/amqp` | RabbitMQ | jobs |  |  |
| FN-F247 | go | `github.com/rabbitmq/amqp091-go` | RabbitMQ | jobs |  |  |
| FN-F248 | go | `github.com/nats-io/nats.go` | NATS | jobs |  |  |
| FN-F249 | go | `github.com/ThreeDotsLabs/watermill` | Watermill | jobs |  |  |
| FN-F250 | go | `go.temporal.io/sdk` | Temporal | jobs |  |  |
| FN-F251 | cargo | `tokio-cron-scheduler` | tokio-cron-scheduler | jobs |  |  |
| FN-F252 | cargo | `apalis` | Apalis | jobs |  |  |
| FN-F253 | cargo | `clokwerk` | clokwerk | jobs |  |  |
| FN-F254 | cargo | `fang` | Fang | jobs |  |  |
| FN-F255 | cargo | `sidekiq` | Sidekiq | jobs |  |  |
| FN-F256 | cargo | `rdkafka` | Kafka | jobs |  |  |
| FN-F257 | cargo | `kafka` | Kafka | jobs |  |  |
| FN-F258 | cargo | `lapin` | RabbitMQ | jobs |  |  |
| FN-F259 | cargo | `amqprs` | RabbitMQ | jobs |  |  |
| FN-F260 | cargo | `async-nats` | NATS | jobs |  |  |
| FN-F261 | cargo | `nats` | NATS | jobs |  |  |
| FN-F262 | maven | `org.quartz-scheduler:quartz` | Quartz | jobs | `org.quartz` |  |
| FN-F263 | maven | `org.springframework.boot:spring-boot-starter-quartz` | Quartz | jobs | `-` |  |
| FN-F264 | maven | `org.springframework:spring-context` | Spring scheduling | jobs | `org.springframework.scheduling.annotation` | import |
| FN-F265 | maven | `org.springframework.kafka:spring-kafka` | Kafka | jobs | `org.springframework.kafka` |  |
| FN-F266 | maven | `org.apache.kafka:kafka-clients` | Kafka | jobs | `org.apache.kafka` |  |
| FN-F267 | maven | `org.springframework.boot:spring-boot-starter-amqp` | RabbitMQ | jobs | `org.springframework.amqp` |  |
| FN-F268 | maven | `org.springframework.amqp:spring-rabbit` | RabbitMQ | jobs | `-` |  |
| FN-F269 | maven | `com.rabbitmq:amqp-client` | RabbitMQ | jobs | `com.rabbitmq.client` |  |
| FN-F270 | maven | `io.nats:jnats` | NATS | jobs | `io.nats.client` |  |
| FN-F271 | maven | `org.jobrunr:jobrunr` | JobRunr | jobs | `org.jobrunr` |  |
| FN-F272 | npm | `superagent` | superagent | requests |  |  |
| FN-F273 | npm | `needle` | needle | requests |  |  |
| FN-F274 | npm | `wretch` | wretch | requests |  |  |
| FN-F275 | npm | `redaxios` | redaxios | requests |  |  |
| FN-F276 | npm | `ofetch` | ofetch | requests |  |  |
| FN-F277 | npm | `@microsoft/fetch-event-source` | @microsoft/fetch-event-source | requests |  |  |
| FN-F278 | npm | `umi-request` | umi-request | requests |  |  |
| FN-F279 | npm | `phin` | phin | requests |  |  |
| FN-F280 | npm | `bent` | bent | requests |  |  |
| FN-F281 | npm | `alova` | alova | requests |  |  |
| FN-F282 | npm | `stripe` | Stripe | outside |  |  |
| FN-F283 | npm | `mailgun.js` | Mailgun | outside |  |  |
| FN-F284 | npm | `@aws-sdk/*` | AWS | outside |  |  |
| FN-F285 | npm | `aws-sdk` | AWS | outside |  |  |
| FN-F286 | npm | `@google-cloud/*` | Google Cloud | outside |  |  |
| FN-F287 | npm | `googleapis` | Google APIs | outside |  |  |
| FN-F288 | npm | `@azure/*` | Azure | outside |  |  |
| FN-F289 | npm | `firebase-admin` | Firebase | outside |  |  |
| FN-F290 | npm | `openai` | OpenAI | outside |  |  |
| FN-F291 | npm | `@anthropic-ai/sdk` | Anthropic | outside |  |  |
| FN-F292 | npm | `@octokit/rest` | GitHub | outside |  |  |
| FN-F293 | npm | `octokit` | GitHub | outside |  |  |
| FN-F294 | npm | `@slack/web-api` | Slack | outside |  |  |
| FN-F295 | npm | `twilio` | Twilio | outside |  |  |
| FN-F296 | npm | `@sendgrid/mail` | SendGrid | outside |  |  |
| FN-F297 | npm | `resend` | Resend | outside |  |  |
| FN-F298 | npm | `postmark` | Postmark | outside |  |  |
| FN-F299 | npm | `nodemailer` | Nodemailer | outside |  |  |
| FN-F300 | npm | `@sentry/*` | Sentry | outside |  |  |
| FN-F301 | npm | `posthog-node` | PostHog | outside |  |  |
| FN-F302 | npm | `algoliasearch` | Algolia | outside |  |  |
| FN-F303 | npm | `@elastic/elasticsearch` | Elasticsearch | outside |  |  |
| FN-F304 | npm | `minio` | MinIO | outside |  |  |
| FN-F305 | npm | `ioredis` | Redis | outside |  |  |
| FN-F306 | npm | `redis` | Redis | outside |  |  |
| FN-F307 | python | `stripe` | Stripe | outside |  |  |
| FN-F308 | python | `boto3` | AWS | outside |  |  |
| FN-F309 | python | `google-cloud-*` | Google Cloud | outside | `google.cloud` |  |
| FN-F310 | python | `openai` | OpenAI | outside |  |  |
| FN-F311 | python | `anthropic` | Anthropic | outside |  |  |
| FN-F312 | python | `slack-sdk` | Slack | outside |  |  |
| FN-F313 | python | `twilio` | Twilio | outside |  |  |
| FN-F314 | python | `sendgrid` | SendGrid | outside |  |  |
| FN-F315 | python | `sentry-sdk` | Sentry | outside |  |  |
| FN-F316 | python | `elasticsearch` | Elasticsearch | outside |  |  |
| FN-F317 | python | `redis` | Redis | outside |  |  |
| FN-F318 | go | `github.com/stripe/stripe-go` | Stripe | outside |  |  |
| FN-F319 | go | `github.com/aws/aws-sdk-go` | AWS | outside |  |  |
| FN-F320 | go | `github.com/aws/aws-sdk-go-v2` | AWS | outside |  |  |
| FN-F321 | go | `cloud.google.com/go` | Google Cloud | outside |  |  |
| FN-F322 | go | `github.com/google/go-github` | GitHub | outside |  |  |
| FN-F323 | go | `github.com/openai/openai-go` | OpenAI | outside |  |  |
| FN-F324 | go | `github.com/sashabaranov/go-openai` | OpenAI | outside |  |  |
| FN-F325 | go | `github.com/slack-go/slack` | Slack | outside |  |  |
| FN-F326 | go | `github.com/getsentry/sentry-go` | Sentry | outside |  |  |
| FN-F327 | go | `github.com/minio/minio-go` | MinIO | outside |  |  |
| FN-F328 | go | `github.com/redis/go-redis` | Redis | outside |  |  |
| FN-F329 | go | `github.com/go-redis/redis` | Redis | outside |  |  |
| FN-F330 | cargo | `async-stripe` | Stripe | outside |  |  |
| FN-F331 | cargo | `aws-sdk-*` | AWS | outside |  |  |
| FN-F332 | cargo | `async-openai` | OpenAI | outside |  |  |
| FN-F333 | cargo | `sentry` | Sentry | outside |  |  |
| FN-F334 | cargo | `redis` | Redis | outside |  |  |
| FN-F335 | maven | `com.stripe:stripe-java` | Stripe | outside | `com.stripe` |  |
| FN-F336 | go | `github.com/pressly/goose` | goose | migrations | - |  |
| FN-F337 | go | `github.com/golang-migrate/migrate` | golang-migrate | migrations | - |  |
| FN-F338 | go | `github.com/amacneil/dbmate` | dbmate | migrations | - |  |
| FN-F339 | go | `github.com/rubenv/sql-migrate` | sql-migrate | migrations | - |  |
| FN-F340 | npm | `node-pg-migrate` | node-pg-migrate | migrations | - |  |
| FN-F341 | npm | `dbmate` | dbmate | migrations | - |  |
| FN-F342 | cargo | `refinery` | Refinery | migrations | - |  |
| FN-F343 | maven | `org.flywaydb:flyway-core` | Flyway | migrations | - |  |
| FN-F344 | maven | `org.liquibase:liquibase-core` | Liquibase | migrations | - |  |
| FN-F345 | python | `prisma` | Prisma Client Python | queries |  | import |

Rows FN-F89..FN-F111 (T124) are the Java (`maven`: Maven coordinates
from `pom.xml` and Gradle builds) and PHP (`composer`) frameworks. The
annotated Spring MVC routes are read ([spring-mvc.md](../contract/claims/spring-mvc.md),
ADR 0118), so `spring-boot-starter-web` and `spring-webmvc` are on the read
list and rows FN-F89 and FN-F91 are retired, not reused. Annotated
controllers of a WebFlux application are read by the same rows; its
functional routes (`RouterFunction`) are not, which is what the WebFlux
rows say. Rows FN-F112..FN-F118 are Java libraries that are found, not
read. No Graphvein reader reads a PHP framework, so the read list has no
`composer` entry.

Row FN-K: a build file that declares `spring-boot-starter-web` or
`spring-webmvc` and whose folder holds a Kotlin file (`.kt`) names the
package as "Spring MVC in Kotlin" (area `http_routes`), since controllers
written in Kotlin are not read. A module without a Kotlin file gets no such
entry.

One package is one row. Two packages may share a framework label (gRPC in
three ecosystems); the server groups them by label and area.

## Found by an import

`LinkImports` looks at every file: the import and export declarations,
`require(...)` and `import(...)` of scripts, and the imports the linkers
resolved to a package outside the repository for Python, Go, Rust and Java. The
file's node gets an entry with `evidence: "import"` and, when a manifest at or
above the file declares the package, that `manifest`.

| Row | Form | Claim |
|---|---|---|
| FN-I1 | an import of a module of the row, or of one below it | the framework, at the file |
| FN-I2 | an import of a package that no manifest above the file declares and no linker found outside the repository, or that has the name of a package of the repository | nothing: it may be a path alias or the project's own code |
| FN-I3 | a row with `module#A,B`: an import of the module in a file that names one of these exports outside a comment, or an import of `module/A` | the framework, at the file |
| FN-I4 | a driver in a file that also imports a library that takes a driver and is read | nothing: its queries go through that library |
| FN-I5 | an import of types alone (`import type`, or only `type` names) | nothing: it loads no code |
| FN-I6 | an import of TypeORM or Sequelize, whose tables are read, in a file without a query call (`getRepository(...)`, `createQueryBuilder(...)`, `Repository<...>`, `findAll(...)`, `create({...})`, ...) or in a TypeORM migration | the framework, at the manifest that declares it: the file only defines tables |
| FN-I7 | an import of Electron in a file of whose messages every channel was read ([Electron messages](electron-ipc.md)) | nothing |

A reader that ships puts what it reads on the read list: a package, a module
(`effect/cli`) or one export (`effect/http#HttpRouter`). The row goes on for
the parts that are not read, and disappears when all of them are.
`package#queries` on the list takes off a row of the area `queries`.

## Found in code

A servlet and a JSP page need no declared package, and a declared Servlet
API says little: many Spring projects declare it and have no servlet of
their own. These rows look at the code. They claim no route: the file node
gets an entry of the same attribute with `evidence: "code"` and the evidence
as `package`, and the file a `framework_not_read` diagnostic. The area is
`http_routes`. A servlet is counted once, at the file of its class. Class
names are resolved as in row SM-A1 of
[spring-mvc.md](../contract/claims/spring-mvc.md).

| Row | Form | Claim |
|---|---|---|
| FN-E1 | a class of the repository, not abstract, that extends `HttpServlet` or `GenericServlet` of `javax.servlet` or `jakarta.servlet`, directly or through classes of the repository | Servlets, at the class's file |
| FN-E2 | a class with `@WebServlet` of `javax.servlet.annotation` or `jakarta.servlet.annotation` | Servlets, at the class's file |
| FN-E3 | a class of the repository that a `WEB-INF/web.xml` names as `servlet-class` of a servlet with a `servlet-mapping` | Servlets, at the class's file |
| FN-E4 | a class that extends a framework's front controller (a servlet class of Spring, Struts, JSF, Jersey, RESTEasy, CXF, Axis, Vaadin, Wicket or Tapestry), or a `web.xml` entry of a class that is not in the repository | nothing: it serves that framework's routes |
| FN-E5 | a `.jsp` or `.jspx` file in a web application: below a folder that holds a `WEB-INF` folder, below a folder named `webapp`, `WebContent` or `WebRoot`, or in `META-INF/resources` | JSP pages, at the file |
| FN-E6 | the script a `wrangler.toml`, `wrangler.json` or `wrangler.jsonc` names as `main`, with a default export that has a `fetch` function, unless the script imports an HTTP or RPC framework | Cloudflare Workers, at the file |

Not seen: an anonymous servlet class, one written in Kotlin, a servlet whose
base class is a library's and that only code registers, a JSP fragment
(`.jspf`), and a JSP page in another folder. Requests that JSP pages write
(forms, scripts) are recorded as client code that is not read
([uncalled-routes.md](../contract/claims/uncalled-routes.md)).

## Found in SQL files

`LinkMigrations` looks at the `.sql` files of each folder that no reader reads:
not a migration set of sqlx or Supabase, and not a folder of Prisma, Drizzle or
Diesel migrations, which the Schema page names with their models. It claims no
table. The file node gets an entry of area `migrations` with `evidence: "code"`
and `.sql` as `package`, and the file a `framework_not_read` diagnostic. The
first row that applies names every `.sql` file of the folder, FN-Q4 the files it
speaks of.

| Row | Form | Claim |
|---|---|---|
| FN-Q1 | a file with the comment that the migrations of one tool need: `-- +goose Up` (goose), `-- +migrate Up` (sql-migrate), `-- migrate:up` (dbmate) | that tool |
| FN-Q2 | a folder whose files create or change something and have the names of a tool that a manifest at or above it declares: `000001_a.up.sql` (golang-migrate), `V1__a.sql` (Flyway, Refinery), `001_a.sql` (node-pg-migrate, sqlx); one tool only | that tool |
| FN-Q3 | a folder whose files create or change something, with names of the first two forms of FN-Q2, or below a folder named `migration`, `migrations`, `migrate` or `<word>-migrations` | SQL migrations |
| FN-Q4 | a file of any other folder with a `CREATE TABLE` statement | SQL scripts |
| FN-QU | every other SQL file, a file below a folder for seeds, fixtures, examples, samples, demos, tests, documentation or the code of others (`vendor`, `third_party`), and a file named as a seed | nothing |

Not seen: migrations written in Go, JavaScript or Java beside such a tool (the
tool is then "declared"), and tables that a program creates from text in its
code.

## Read list (excluded)

Packages whose framework a Graphvein reader reads, in whole or in part,
from `docs/extract/routes.md`, `clients.md`, `schema*.md`,
`table-access.md`, `server-actions.md`, `tauri-commands.md`,
`angular-*.md`, `docs/contract/claims/entry-go.md`, `entry-typescript.md`, `entry-python.md`, `entry-rust.md` and
`docs/known-gaps.md`. A partly read framework is here
too: it has its own "not read" labels where it applies (SQLAlchemy,
Alembic, GORM v1), and a second notice would contradict what is read.

| Ecosystem | Packages |
|---|---|
| npm | `express`, `express-promise-router`, `next`, `@angular/core`, `@angular/router`, `@angular/common`, `@tauri-apps/api`, `axios`, `swr`, `@hey-api/client-fetch`, `orval`, `@supabase/supabase-js`, `prisma`, `@prisma/client`, `drizzle-orm`, `drizzle-kit`, `sequelize`, `typeorm`, `@nestjs/typeorm`, `commander`, `@commander-js/extra-typings`, `yargs`, `@modelcontextprotocol/sdk`, `@modelcontextprotocol/server`, `@trpc/server`, `@effect/rpc`, `@effect/platform#HttpClient`, `@effect/platform#HttpClientRequest`, `@effect/platform#FetchHttpClient`, `effect/http#HttpClient`, `effect/http#HttpClientRequest`, `effect/http#FetchHttpClient`, `effect/unstable/http#HttpClient`, `effect/unstable/http#HttpClientRequest`, `effect/unstable/http#FetchHttpClient`, `@effect/cli`, `effect/cli#CliApp`, `effect/cli#Command`, `effect/unstable/cli#CliApp`, `effect/unstable/cli#Command`, `@effect/platform#HttpApi`, `@effect/platform#HttpApiBuilder`, `@effect/platform#HttpApiEndpoint`, `@effect/platform#HttpApiGroup`, `@effect/platform#HttpLayerRouter`, `@effect/platform#HttpRouter`, `@effect/platform#HttpServer`, `effect/http#HttpApi`, `effect/http#HttpApiBuilder`, `effect/http#HttpApiEndpoint`, `effect/http#HttpApiGroup`, `effect/http#HttpLayerRouter`, `effect/http#HttpRouter`, `effect/http#HttpServer`, `effect/unstable/http#HttpApi`, `effect/unstable/http#HttpApiBuilder`, `effect/unstable/http#HttpApiEndpoint`, `effect/unstable/http#HttpApiGroup`, `effect/unstable/http#HttpLayerRouter`, `effect/unstable/http#HttpRouter`, `effect/unstable/http#HttpServer`, `effect/http-api`, `effect/unstable/httpapi`, `@effect/ai#McpServer`, `@effect/ai#Tool`, `@effect/ai#Toolkit`, `effect/ai#McpServer`, `effect/ai#Tool`, `effect/ai#Toolkit`, `effect/unstable/ai#McpServer`, `effect/unstable/ai#Tool`, `effect/unstable/ai#Toolkit` |
| python | `fastapi`, `starlette`, `sqlmodel`, `sqlalchemy`, `alembic`, `pydantic`, `click`, `typer`, `typer-slim`, `mcp`, `fastmcp`, `fastmcp-slim` |
| go | `github.com/go-chi/chi`, `github.com/gin-gonic/gin`, `github.com/labstack/echo/v4`, `github.com/gorilla/mux`, `gorm.io/gorm`, `github.com/jinzhu/gorm`, `github.com/spf13/cobra`, `github.com/modelcontextprotocol/go-sdk`, `github.com/mark3labs/mcp-go` |
| cargo | `axum`, `tauri`, `diesel`, `sqlx`, `clap`, `clap_derive`, `clap_builder`, `rmcp`, `rmcp-macros` |
| maven | `org.springframework.boot:spring-boot-starter-web`, `org.springframework:spring-webmvc` |

gorilla/mux left the framework table in T098 (row FN-F29 is retired, not
reused): mux routes are read. echo v4 (`github.com/labstack/echo/v4`) is
read and on the read list; FN-F28 keeps every other echo module path
(`github.com/labstack/echo` before v4, `+incompatible` versions included,
and `/v5`), whose routes are not read (T108; an import of one is also
counted in `go_routes_unread`, `unsupported_module`).

Cobra (`github.com/spf13/cobra`), the MCP Go SDK
(`github.com/modelcontextprotocol/go-sdk`) and mcp-go
(`github.com/mark3labs/mcp-go`) left the framework table in T104
(extractors-68, ADR 0103 Revision 4; rows FN-F80..FN-F82 are retired, not
reused): their commands and tools are read (`docs/contract/claims/entry-go.md`).
Other module paths of them (mcp-go `/v2`, `cobra-cli`) were never in the
table and are not read.

Commander.js (`commander`, `@commander-js/extra-typings`), yargs and the
MCP TypeScript SDK (`@modelcontextprotocol/sdk`,
`@modelcontextprotocol/server`) left the framework table in T104 (unit
TB2; rows FN-F70..FN-F74 are retired, not reused): their commands and
tools are read (`docs/contract/claims/entry-typescript.md`).

Click, Typer (`typer`, `typer-slim`), the MCP Python SDK (`mcp`) and
FastMCP (`fastmcp`, `fastmcp-slim`) left the framework table in T104
(extractors-69, ADR 0103 Revision 5; rows FN-F75..FN-F79 and FN-F88 are
retired, not reused): their commands and tools are read, inferred only
(`docs/contract/claims/entry-python.md`).

clap (`clap`, `clap_derive`, `clap_builder`) and rmcp (`rmcp`,
`rmcp-macros`) left the framework table in T104 (ADR 0103 Revision 6;
rows FN-F83..FN-F87 are retired, not reused): their commands and tools
are read (`docs/contract/claims/entry-rust.md`).

`@nestjs/typeorm` is listed because TypeORM models declared through Nest
are read; NestJS controllers are not (row FN-F3).

## Server rows

`GET /api/v0/architecture` (and the MCP `overview` tool, which reads it)
answers `frameworks_not_read`:

| Row | Rule |
|---|---|
| FN-S1 | `known` is true only when the latest run is a built-in run whose version is `extractors-73` or later (the pass is proven to have run over all areas; an older run did not look for jobs or imports, so it is `before_pass`); else `known: false` with `reason` `not_indexed`, `external_indexer`, `version_unreadable` or `before_pass`, and `frameworks: []`. An empty list with `known: false` never means "none declared". |
| FN-S2 | Items come from the `frameworks_not_read` attribute of the `file` node of each file with a stored `framework_not_read` diagnostic; the message is never parsed. An entry whose `package`, `framework` or `area` is not a nonempty string, or whose area is not in the list above, is left out (default). |
| FN-S3 | Under `scope=production` (the default) a file or manifest the test rules of `graphvein.yaml` classify as test is left out, and so is a framework that is declared outside tests and imported by test files alone; `scope=all` keeps them. |
| FN-S4 | One item per framework and area: `framework`, `area`, `packages` (sorted, distinct), `manifests` (sorted paths) and `manifest_count` (their number). Entries with `evidence` `import` add `files` (the first 20 paths), `file_count` and `folders`. Items are ordered by area, in the order of the list above with `migrations` and `queries` after `orm`, then framework. A migration tool whose SQL files are found (rows FN-Q1 and FN-Q2) is one item, without the manifests that declare it. |
| FN-S5 | An item without files says "declared", never that the framework is used. |
| FN-S6 | (T124) `GET /api/v0/frameworks-not-read` (`scope` `production`, the default, or `all`) answers the same `frameworks_not_read` as the architecture answer, without the architecture, so an answer about routes, calls or a folder can name the declared frameworks it does not cover. The MCP `endpoints`, `endpoint` (a target not found), `find` (with a file filter), `unresolved`, and `callers`, `impact` and `chain` of a target in a manifest's folder read it (MCP row MC-48). |
| FN-S7 | (T124) An architecture component in state `deploy_service` (row CM-S1) or the unassigned root (row CM-R1) whose files include a build manifest the component reader does not read (`composer.json`; the Maven and Gradle ones are read since extractors-71, rows CM-M6 and CM-M7) names them in its reason: "no package manifest Graphvein reads (found ratings/composer.json, not read); ...", at most three by path, then "and N more". |
| FN-S8 | (T124 review fixes) `read_in_part` lists the manifests whose `file` node holds `manifest_read_in_part` (row FN-P) and that the scope keeps (FN-S3), by path: `manifest`, `forms`, `declarations_not_read` (null when not known) and `reason`. `complete` is true only when `known` is true and `read_in_part` is empty: a list with a manifest read in part is never complete, whether or not it names frameworks. |
| FN-S9 | An entry with `evidence` `code` (rows FN-E1 to FN-E5) gives an item with `evidence: "code"`, `files` (the first 20 paths, sorted), `file_count` (their number) and `folders` (the folders that hold them); `manifests` is empty and `manifest_count` 0. FN-S3 applies to the files. |
| FN-S10 | `lines` says the same in words, one line per area in the order of the areas: `title`, `text` ("Found, not read: Knex (58 files), Bookshelf (31 files)."; a framework that no file imports is "declared in 1 manifest"; the most used first; SQL files name their folder: "SQL migrations (17 files in db/migrations)", or "in 3 folders"), `means` (what is missing because of it), `names` and `pages`. Commands and tools that are registered with a library Graphvein reads, in a form it does not (row EF-129), stand in the line of their area: "Found, not read: urfave/cli (38 files), click (59 commands in llm/cli.py). These commands are not listed." |
| FN-S11 | Every line is shown on "Couldn't read" (a cause of its own, counted in the first sentence), on the Overview and on Architecture; the areas of routes, procedures, commands, tools, messages and requests also on the API page, `orm`, `migrations` and `queries` on Schema. The MCP answers and the exported files whose list is incomplete because of an area carry its line. `TestNotReadEverywhere` checks every area against every page, answer and file. |
| FN-S12 | `routes_not_listed` lists the files whose own router or function registers routes that are not listed (rows UR-1 to UR-5 of [routes.md](routes.md)), the most calls first: `file`, `calls` and `files`, counted in the scope. Their line has the id `own_routers` and stands first; the API page, "Couldn't read" (row CR-62) and the answers and files about routes carry it. |
| FN-S13 | A list is never "none" while something behind it was found and not read. `not_read` (`names`, `text`: the lines of the areas, `cause`: the cause of "Couldn't read" with the files) stands on a transport of `/api/v0/api/endpoints` that lists no endpoint (HTTP: own routers and HTTP routes, and HTTP clients when no call is listed; procedures), always on CLI and MCP, and on `/api/v0/schema/summary` when `found` is `none` (tables, migrations and queries). The tabs of the API page and the Schema entry then say "not read", the Security counts of routes say the line (also in `read.left_out`, cause `routes_not_read`), the count of outside systems names the number of SDKs, and the MCP overview has the unknown `schema_not_read`. |
| FN-S14 | `generated_clients` lists the clients that a generator's configuration writes and that aren't in the repository (rows GC-1 to GC-3 of [clients.md](clients.md)): `tool`, `folder` and `file`. Their line has the id `generated_clients` ("The client that orval generates in src/api/generated isn't in the repository. Its calls are missing."); the API page, "Couldn't read" (row CR-65) and the answers and files about calls carry it. |
| FN-SD | Every other stored form is not shown and claims nothing. |

## Where it renders

One line per area: "Found, not read: Knex (58 files), Bookshelf (31 files).
Their tables and queries are not shown." The pages of row
FN-S11 show it. Nothing renders when `known` is false or the list is empty.
