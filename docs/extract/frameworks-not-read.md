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

When a manifest declares a web, API or ORM framework that Graphvein does not
read, the user sees a quiet notice with counts only, so an empty or thin API
page is not read as "this repository has no API". The notice states what a
manifest declares and nothing else: no route, no node, no edge, no guess.
It never says the framework is used: a declared dependency may be unused,
used only by tests, or used for something other than routes.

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
| FN-M1 | `package.json` (a JSON object) | the keys of the `dependencies` and `devDependencies` objects |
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
`orm` (ORM or query builder models and tables), `cli` (command-line
frameworks) and `mcp` (MCP server libraries). The `cli` and `mcp` rows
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
([effect-rpc.md](effect-rpc.md)): `@effect/rpc` is on the read list. Rows
FN-F46..FN-F69 are libraries no reader was designed for: they are found,
not read until a reader for them ships; the change that ships one moves
its packages to the read list.

| Row | Ecosystem | Package | Framework | Area |
|---|---|---|---|---|
| FN-F1 | npm | `hono` | Hono | http_routes |
| FN-F2 | npm | `fastify` | Fastify | http_routes |
| FN-F3 | npm | `@nestjs/core` | NestJS | http_routes |
| FN-F4 | npm | `koa` | Koa | http_routes |
| FN-F5 | npm | `@hapi/hapi` | hapi | http_routes |
| FN-F6 | npm | `elysia` | Elysia | http_routes |
| FN-F8 | npm | `@grpc/grpc-js` | gRPC | rpc |
| FN-F9 | npm | `mongoose` | Mongoose | orm |
| FN-F10 | npm | `kysely` | Kysely | orm |
| FN-F11 | npm | `knex` | Knex | orm |
| FN-F12 | npm | `@mikro-orm/core` | MikroORM | orm |
| FN-F13 | npm | `objection` | Objection.js | orm |
| FN-F14 | python | `flask` | Flask | http_routes |
| FN-F15 | python | `django` | Django | http_routes |
| FN-F16 | python | `djangorestframework` | Django REST framework | http_routes |
| FN-F17 | python | `sanic` | Sanic | http_routes |
| FN-F18 | python | `tornado` | Tornado | http_routes |
| FN-F19 | python | `falcon` | Falcon | http_routes |
| FN-F20 | python | `quart` | Quart | http_routes |
| FN-F21 | python | `litestar` | Litestar | http_routes |
| FN-F22 | python | `bottle` | Bottle | http_routes |
| FN-F23 | python | `pyramid` | Pyramid | http_routes |
| FN-F24 | python | `grpcio` | gRPC | rpc |
| FN-F25 | python | `peewee` | Peewee | orm |
| FN-F26 | python | `tortoise-orm` | Tortoise ORM | orm |
| FN-F27 | python | `mongoengine` | MongoEngine | orm |
| FN-F28 | go | `github.com/labstack/echo` | Echo | http_routes |
| FN-F30 | go | `github.com/gofiber/fiber` | Fiber | http_routes |
| FN-F31 | go | `github.com/julienschmidt/httprouter` | httprouter | http_routes |
| FN-F32 | go | `github.com/beego/beego` | Beego | http_routes |
| FN-F33 | go | `github.com/grpc-ecosystem/grpc-gateway` | gRPC-Gateway | http_routes |
| FN-F34 | go | `google.golang.org/grpc` | gRPC | rpc |
| FN-F35 | go | `connectrpc.com/connect` | Connect | rpc |
| FN-F36 | go | `entgo.io/ent` | Ent | orm |
| FN-F37 | go | `github.com/uptrace/bun` | Bun | orm |
| FN-F38 | go | `xorm.io/xorm` | xorm | orm |
| FN-F39 | cargo | `actix-web` | Actix Web | http_routes |
| FN-F40 | cargo | `rocket` | Rocket | http_routes |
| FN-F41 | cargo | `warp` | warp | http_routes |
| FN-F42 | cargo | `poem` | Poem | http_routes |
| FN-F43 | cargo | `salvo` | Salvo | http_routes |
| FN-F44 | cargo | `tonic` | tonic | rpc |
| FN-F45 | cargo | `sea-orm` | SeaORM | orm |
| FN-F46 | npm | `@oclif/core` | oclif | cli |
| FN-F47 | npm | `cac` | cac | cli |
| FN-F48 | npm | `citty` | citty | cli |
| FN-F49 | npm | `meow` | meow | cli |
| FN-F50 | npm | `clipanion` | Clipanion | cli |
| FN-F51 | python | `fire` | Python Fire | cli |
| FN-F52 | python | `cyclopts` | Cyclopts | cli |
| FN-F53 | python | `docopt` | docopt | cli |
| FN-F54 | python | `cleo` | Cleo | cli |
| FN-F55 | go | `github.com/urfave/cli` | urfave/cli | cli |
| FN-F56 | go | `github.com/alecthomas/kong` | Kong | cli |
| FN-F57 | cargo | `argh` | argh | cli |
| FN-F58 | cargo | `structopt` | StructOpt | cli |
| FN-F59 | cargo | `bpaf` | bpaf | cli |
| FN-F60 | cargo | `pico-args` | pico-args | cli |
| FN-F61 | cargo | `lexopt` | lexopt | cli |
| FN-F62 | npm | `fastmcp` | FastMCP (TypeScript) | mcp |
| FN-F63 | npm | `mcp-framework` | mcp-framework | mcp |
| FN-F64 | npm | `@mastra/mcp` | Mastra MCP | mcp |
| FN-F65 | npm | `xmcp` | xmcp | mcp |
| FN-F66 | npm | `mcp-use` | mcp-use | mcp |
| FN-F67 | go | `github.com/metoro-io/mcp-golang` | mcp-golang | mcp |
| FN-F68 | go | `github.com/ThinkInAIXYZ/go-mcp` | go-mcp | mcp |
| FN-F69 | cargo | `rust-mcp-sdk` | rust-mcp-sdk | mcp |
| FN-F90 | maven | `org.springframework.boot:spring-boot-starter-webflux` | Spring WebFlux functional routes | http_routes |
| FN-F92 | maven | `org.springframework:spring-webflux` | Spring WebFlux functional routes | http_routes |
| FN-F93 | maven | `org.glassfish.jersey.core:jersey-server` | Jersey | http_routes |
| FN-F94 | maven | `org.jboss.resteasy:resteasy-core` | RESTEasy | http_routes |
| FN-F95 | maven | `io.micronaut:micronaut-http-server-netty` | Micronaut | http_routes |
| FN-F96 | maven | `io.quarkus:quarkus-rest` | Quarkus REST | http_routes |
| FN-F97 | maven | `io.javalin:javalin` | Javalin | http_routes |
| FN-F98 | maven | `com.sparkjava:spark-core` | Spark Java | http_routes |
| FN-F99 | maven | `io.grpc:grpc-stub` | gRPC | rpc |
| FN-F100 | maven | `org.springframework.boot:spring-boot-starter-data-jpa` | Spring Data JPA | orm |
| FN-F101 | maven | `org.hibernate.orm:hibernate-core` | Hibernate | orm |
| FN-F102 | maven | `org.hibernate:hibernate-core` | Hibernate | orm |
| FN-F103 | maven | `org.mybatis:mybatis` | MyBatis | orm |
| FN-F104 | composer | `symfony/framework-bundle` | Symfony | http_routes |
| FN-F105 | composer | `symfony/http-kernel` | Symfony | http_routes |
| FN-F106 | composer | `symfony/routing` | Symfony | http_routes |
| FN-F107 | composer | `laravel/framework` | Laravel | http_routes |
| FN-F108 | composer | `slim/slim` | Slim | http_routes |
| FN-F109 | composer | `laminas/laminas-mvc` | Laminas MVC | http_routes |
| FN-F110 | composer | `doctrine/orm` | Doctrine ORM | orm |
| FN-F111 | composer | `illuminate/database` | Eloquent | orm |
| FN-F112 | maven | `jakarta.ws.rs:jakarta.ws.rs-api` | JAX-RS | http_routes |
| FN-F113 | maven | `javax.ws.rs:javax.ws.rs-api` | JAX-RS | http_routes |
| FN-F114 | maven | `org.springframework.cloud:spring-cloud-starter-gateway` | Spring Cloud Gateway | http_routes |
| FN-F115 | maven | `org.springframework.data:spring-data-jpa` | Spring Data JPA | orm |
| FN-F116 | maven | `org.mybatis.spring.boot:mybatis-spring-boot-starter` | MyBatis | orm |
| FN-F117 | maven | `org.jooq:jooq` | jOOQ | orm |
| FN-F118 | maven | `info.picocli:picocli` | picocli | cli |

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

Not seen: an anonymous servlet class, one written in Kotlin, a servlet whose
base class is a library's and that only code registers, a JSP fragment
(`.jspf`), and a JSP page in another folder. Requests that JSP pages write
(forms, scripts) are recorded as client code that is not read
([uncalled-routes.md](../contract/claims/uncalled-routes.md)).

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
| npm | `express`, `express-promise-router`, `next`, `@angular/core`, `@angular/router`, `@angular/common`, `@tauri-apps/api`, `axios`, `swr`, `@hey-api/client-fetch`, `orval`, `@supabase/supabase-js`, `prisma`, `@prisma/client`, `drizzle-orm`, `drizzle-kit`, `sequelize`, `typeorm`, `@nestjs/typeorm`, `commander`, `@commander-js/extra-typings`, `yargs`, `@modelcontextprotocol/sdk`, `@modelcontextprotocol/server`, `@trpc/server`, `@effect/rpc` |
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
are read; NestJS controllers are not (row FN-F3 is `@nestjs/core`).

## Server rows

`GET /api/v0/architecture` (and the MCP `overview` tool, which reads it)
answers `frameworks_not_read`:

| Row | Rule |
|---|---|
| FN-S1 | `known` is true only when the latest run is a built-in run whose version is `extractors-66` or later (the pass is proven to have run over all five areas; T104: a run of `extractors-65` read three areas, so it is `before_pass`); else `known: false` with `reason` `not_indexed`, `external_indexer`, `version_unreadable` or `before_pass`, and `frameworks: []`. An empty list with `known: false` never means "none declared". |
| FN-S2 | Items come from the `frameworks_not_read` attribute of the `file` node of each file with a stored `framework_not_read` diagnostic; the message is never parsed. An entry whose `package`, `framework` or `area` is not a nonempty string, or whose area is not one of the five (`http_routes`, `rpc`, `orm`, `cli`, `mcp`), is left out (default). |
| FN-S3 | Under `scope=production` (the default) a manifest the test rules of `graphvein.yaml` classify as test is left out; `scope=all` keeps it. |
| FN-S4 | One item per framework and area: `framework`, `area`, `packages` (sorted, distinct), `manifests` (sorted paths) and `manifest_count` (their number). Items are ordered by area (`http_routes`, `rpc`, `orm`, `cli`, `mcp`), then framework. |
| FN-S5 | No item counts source files or imports, and no item says the framework is used. |
| FN-S6 | (T124) `GET /api/v0/frameworks-not-read` (`scope` `production`, the default, or `all`) answers the same `frameworks_not_read` as the architecture answer, without the architecture, so an answer about routes, calls or a folder can name the declared frameworks it does not cover. The MCP `endpoints`, `endpoint` (a target not found), `find` (with a file filter), `unresolved`, and `callers`, `impact` and `chain` of a target in a manifest's folder read it (MCP row MC-48). |
| FN-S7 | (T124) An architecture component in state `deploy_service` (row CM-S1) or the unassigned root (row CM-R1) whose files include a build manifest the component reader does not read (`composer.json`; the Maven and Gradle ones are read since extractors-71, rows CM-M6 and CM-M7) names them in its reason: "no package manifest Graphvein reads (found ratings/composer.json, not read); ...", at most three by path, then "and N more". |
| FN-S8 | (T124 review fixes) `read_in_part` lists the manifests whose `file` node holds `manifest_read_in_part` (row FN-P) and that the scope keeps (FN-S3), by path: `manifest`, `forms`, `declarations_not_read` (null when not known) and `reason`. `complete` is true only when `known` is true and `read_in_part` is empty: a list with a manifest read in part is never complete, whether or not it names frameworks. |
| FN-S9 | An entry with `evidence` `code` (rows FN-E1 to FN-E5) gives an item with `evidence: "code"`, `files` (the first 20 paths, sorted), `file_count` (their number) and `folders` (the folders that hold them); `manifests` is empty and `manifest_count` 0. FN-S3 applies to the files. |
| FN-SD | Every other stored form is not shown and claims nothing. |

## Where it renders

One line per framework, plain words and the number, "Hono found in 2
manifests, not read" ("Servlets found in 3 files, not read" for what the code
shows), with a tooltip naming the packages and manifests,
what is not shown and that a declared package may be unused: in the
Overview's Interfaces card (areas `http_routes`, `rpc`, `cli` and
`mcp`) and Data card (`orm`), and on the API page (`http_routes`, `rpc`,
`cli` and `mcp`): under its "none
found" line when every shown transport has no endpoint and no call, else
in one row below the transport strips (T096 B). Nothing
renders when `known` is false or the list is empty.
