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
- **Callers can be missing, and the answer says so.** A call outside every
  function belongs to the route, exported constant, class or file that holds
  it. Calls in a namespace block, in a class without a name, in a Rust `const`
  or `static` and in a file with a syntax error have no caller; they are
  counted for the language of the function asked for. `graphvein callers` and the MCP tools name the unresolved calls of
  the same name and that count
  ([ADR 0148](adr/0148-callers-outside-functions.md), [callers](lang/callers.md)).
- **What a function handed over as a value is called by is not followed.** In
  TypeScript, JavaScript and Go, `callers` lists the places that hand it over
  (`handed to m.Post in registerWebRoutes, web.go:1649`). A function that is
  only assigned to a field or returned is not listed
  ([callers](lang/callers.md)).
- **`new X()` leads to the class and its constructor.** The constructor that a class
  inherits is not followed, nor what its fields and static blocks call (a function
  kept in a field runs when something calls it), and neither are the methods called on the new
  object ([callers](lang/callers.md)).
- **Entries that a build makes are read from their source on an assumption.**
  When a workspace package names its source under `source`, or a `.js` file
  requires a `.ts` file that TypeScript compiles beside it, the link is
  inferred and says so. Packages built with Vite, Rollup, esbuild or webpack
  that name no source are not followed
  ([TypeScript structure](lang/typescript-structure.md)).
- **Go calls through an interface aren't linked to a method.** The same goes
  for calls on type parameters, calls of functions kept in a variable, and
  calls into another module, unless a `go.work` or a `replace` line makes every
  program of the repository build that module from its folder. A
  method that's only called this way shows no caller. A call inside a function
  literal counts for the function around it, even if that function only keeps
  the literal and never runs it
  ([ADR 0126](adr/0126-go-calls-on-declared-types.md),
  [Go structure](lang/go-structure.md)).
- **Few calls on objects are linked in TypeScript and Python.** `x.save()` is
  linked to the method only when Graphvein can tell which class `x` belongs
  to, for example inside the class itself. The other calls stay unresolved,
  so a method can have more callers than Graphvein shows
  ([TypeScript resolution](lang/typescript-resolution.md),
  [Python structure](lang/python-structure.md)).
- **Precise structure covers four languages.** Go, Python, Rust and
  TypeScript/JavaScript files, declarations and imports can be labelled
  Precise. A file the parser or the reference compiler rejects is labelled
  Best effort and claims nothing beyond the file itself
  ([ADR 0066](adr/0066-precision-labels.md),
  [ADR 0070](adr/0070-typescript-structure-contract.md)).
- **A few forms of TypeScript, JavaScript and Go aren't read yet**, among them
  `a < typeof b.c` and Go's `func()(x)`. In TypeScript and JavaScript the whole
  file is then listed under "What Graphvein couldn't read" and shows no
  functions or imports; in Go only the code around the form is missing. A
  variable declared with `using` has no name in the call lists
  ([ADR 0152](adr/0152-grammar-patches-for-current-typescript-and-go.md)).
- **Java, C# and Dart are Best effort only.** Files, types, callables and
  some imports are read; calls are not
  ([ADR 0067](adr/0067-java-csharp-dart-best-effort.md)). Of their
  frameworks only annotated Spring MVC controllers and the login checks of
  Spring Security are read.
- **Other languages are listed as files only**, with language "unknown":
  no declarations, imports or calls.
- **Some folders are left out because of their name.** Files in `vendor`,
  `node_modules`, `dist`, `target` and a few more are not read, nor are folders
  matched by `.gitignore` and symlinked folders, so imports into them stay
  unresolved. A folder named `build` is read when it is source code. Where Git
  tracks source files in a folder that is left out, "What Graphvein couldn't
  read" and `graphvein index` name it, and you can bring it in
  ([folders](config.md#folders-graphvein-leaves-out),
  [ADR 0144](adr/0144-folders-left-out-by-name.md)). A folder that `.gitignore`
  excludes is not named.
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
  Compose override merging, `extends` and `include`, CDK and Helm
  templates that do not evaluate are not read. Kubernetes is read only in
  plain manifests (Service, Deployment, `env` literals, ConfigMap
  literals, Ingress); `envFrom`, Secrets and Kustomize overlays are not
  read. nginx, Traefik labels in Compose, Envoy static routes and
  Kubernetes Ingress are read only as gateway hops of outgoing calls, in
  the forms their audits cover; another form is listed as "gateway: this
  routing form is not read", and haproxy and Caddy are never read.
  Guard-style auth (Starlette, Nest) and Tauri capabilities are not
  modelled. Graphvein never states that a route has no middleware
  ([ADR 0079](adr/0079-architecture-graph.md),
  [ADR 0107](adr/0107-outbound-http-calls-and-service-identity.md)).
- **A component's role rests on closed lists.** Frameworks, tools, start
  commands and database images outside the lists are not recognised. A role is a
  fact only with one of the
  [proofs](contract/claims/architecture-graph.md#the-proofs-of-a-role); most roles
  are inferred and marked, and some of those are wrong. A command-line program
  shipped as an image, for example, is taken for a "Service". An index
  of v0.4.4 or before holds no start commands: some roles are not known until
  the next index run. A Compose service that builds from the
  root folder of a repository is not tied to a component
  ([ADR 0156](adr/0156-the-map-by-layers-and-roles.md)).
- **A route without a linked caller is not always uncalled.** Some client
  libraries are not read (jQuery, `superagent`, `EventSource`, Java, PHP,
  Ruby and C# HTTP clients), and some addresses are not known. Graphvein
  names those it recognises by the text of the call or import. Other client
  code leaves no trace: WebSockets, links and images in markup, `curl` in
  scripts, health checks, a client behind a module of its own. So no answer
  says that nothing calls a route
  ([uncalled routes](contract/claims/uncalled-routes.md)).
- **Vue and Svelte component files are not read.** `.vue` and `.svelte`
  files are listed as files only: their imports, calls and client calls
  are not seen. SvelteKit's `$lib` and `kit.alias` imports resolve in the
  TypeScript and JavaScript files of a SvelteKit 2 package whose lockfile
  pins a release from 2.0.0 to 2.70.4; SvelteKit 1 and 3, and a
  configuration Graphvein cannot read as written, leave those imports
  unresolved ([SvelteKit](lang/typescript-sveltekit.md)).

## Routes and calls

- **Only the listed frameworks give routes.** Express, FastAPI, Axum,
  Go `net/http`, chi, gin, echo v4 and gorilla/mux, Next.js, Effect, annotated
  Spring MVC controllers, Angular and Tauri are read. A gorilla/mux route with a `Host`, `Headers`,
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
- **A `tsconfig.json` may extend a package that Graphvein doesn't know.** The
  configurations of `@tsconfig/*`, `astro`, `expo`, `@vue/tsconfig`,
  `@docusaurus/tsconfig` and `@react-native/typescript-config` are read at the
  release the lockfile names. With any other package, or a release newer than the
  list, imports through path aliases and packages of the repository have no target,
  and "What Graphvein couldn't read" names the configuration
  ([ADR 0070](adr/0070-typescript-structure-contract.md)).
- **tRPC is read with limits.** Procedures built in a loop, by a generic
  helper or under a computed key are not listed. A call through a typed
  client is linked by the router type the client names; if its address
  leads to a server with another router, the link is wrong, and each such
  link says what it rests on. A plain `fetch("/api/trpc/...")` and
  the routes of OpenAPI bridges are not linked to procedures. In tRPC 10,
  nested plain records and `lazy` routers are not read
  ([ADR 0104](adr/0104-rpc-procedure-nodes.md)).
- **Effect RPC is read in part.** Clients of `AtomRpc`, procedures whose name the
  code puts together and groups made from cluster entities or workflows give no
  procedure and no call. A handler written in place has its file and line but no function of its
  own, so a call chain goes on only through the functions it calls by name
  ([ADR 0137](adr/0137-effect-rpc-procedures.md)).
- **Requests of Effect's HTTP client are read as values.** Graphvein follows a
  request to the client that sends it, for its base address. When it finds no such
  client, the address stands as it is written, and a request with only a path has no
  known base ([ADR 0153](adr/0153-effect-http-commands-and-tools.md)).
- **Routes of Effect servers are read without their schemas and login checks.** The
  state of a login check is not known, also with a middleware. Endpoints without a
  handler in the repository are counted, not listed. The older `HttpRouter` of
  `@effect/platform` is not read ([ADR 0153](adr/0153-effect-http-commands-and-tools.md)).
- **Commands of Effect programs need a program.** A command that no
  `Command.run` in production code leads to is counted in its file, not listed; a tool that no MCP server registers is counted the same way
  ([ADR 0153](adr/0153-effect-http-commands-and-tools.md)).
- **Login checks are read with limits.** The state says what the code shows, not
  what a request gets: a check in a proxy or a gateway outside the repository is
  not part of it. gorilla/mux routes, Tauri commands, Electron messages, and the routes and RPC
  procedures of Effect programs have none; an object that holds the permission of each procedure counts when
  `access.tables` names it. A tRPC check that a library or an unread helper makes leaves the
  procedure not known, with the line that causes it. So does an answer that code outside
  the repository gives where a login is missing. Callers through gRPC, queues or a
  service mesh are not listed among a route's callers
  ([ADR 0131](adr/0131-login-checks-per-route.md)).
- **Electron messages are read in part.** Handlers behind a class decorator, a
  `Proxy` as the page's object, one channel whose message names the request,
  MessagePort traffic and channels with a part made when the program runs give no
  link. A message to a window with listeners in several files has none either.
  Every link from a page and every link to a window rests on a named assumption
  about which preload script the window loads, and a link to the main process is a
  fact only when the registration is proven to run at start; otherwise it names what
  it assumes. "Graphvein found no handler" is said only when every use of `ipcMain`
  was read; when one goes where Graphvein does not follow, or an import leads to code
  that is not indexed, the message names that place instead. A package that
  registers handlers by itself is not seen. When a channel was not read, the
  API page says so ([Electron messages](extract/electron-ipc.md),
  [ADR 0155](adr/0155-electron-messages.md)).
- **Other libraries are found, not read.** The frameworks, ORMs, database
  clients, job queues, schedulers, message brokers, HTTP clients and SDKs of a
  closed table give no route, procedure, table, job or request. Among them are
  Fastify, NestJS, Hono, Django, Knex, ClickHouse, BullMQ, Celery, Kafka
  clients, and the SQL part of Effect. Every page whose list is incomplete because of one says so with the
  number of files that use it, and so do the MCP answers and the exported files:
  "Found, not read: Knex (58 files). Its tables and queries are not shown." A library that no file imports is called "declared". One outside
  the table, or declared only in a peer dependency, `setup.py`, a Maven parent
  POM or a Gradle version catalog, is not named; a build file read only in part is
  named as such
  ([ADR 0147](adr/0147-one-table-of-what-is-not-read.md),
  [the table](extract/frameworks-not-read.md)).
- **An app mounted by a method of the project's own has no full path.** Express
  routes on apps and routers that the project's own functions make are listed. Where
  such an app is mounted by the project's own method (`app.lazyUse("/admin", app)`)
  or through a package that is not read (`vhost`), its routes show "path not known"
  ([ADR 0151](adr/0151-routes-hidden-by-small-causes.md)).
- **`module.exports = app` inside a function that is started with `.call(this)` is
  not read** (`(function () { ... }).call(this)`, as CoffeeScript writes it), nor is a
  write in one of several such functions of a file. The routes of such an Express app
  are listed without a path ([row CJ-E7](extract/routes.md)).
- **Routes behind a project's own router are counted, not listed.** When a
  project registers routes through its own router type, app or function, the API
  page names the file and the number of calls. It is not known which paths they
  have. Counted in Go and in JavaScript and TypeScript
  ([routes](extract/routes.md)).
- **CLI commands and MCP tools are read in Go, TypeScript and
  JavaScript, Python and Rust only.** Go: Cobra commands and the tools of
  the MCP Go SDK and mcp-go. TypeScript and JavaScript: commander (also
  with `@commander-js/extra-typings`) and yargs commands, and the tools of
  the MCP TypeScript SDK v1 (`@modelcontextprotocol/sdk`) and of its v2
  server package (`@modelcontextprotocol/server`), and the commands and
  tools of programs written with Effect. Python: click and
  Typer commands and the tools of the MCP Python SDK and FastMCP. Rust:
  clap's derive and builder and rmcp's tool routers
  ([ADR 0103](adr/0103-cli-and-tool-table-entry-points.md), Revisions 4
  to 6). Each is read at the library releases its audit covered. Other
  command-line and MCP libraries of a closed list (oclif, urfave/cli, Kong
  and others) are named as found, not read; one outside that list is not
  detected. Commands and tools that hold only under a named assumption
  (the inferred tier) are shown with that assumption, separately from the
  fact answers.
- **TypeScript, JavaScript and Python CLI commands and MCP tools are
  shown as inferred in this release.** Every commander and yargs command,
  every MCP TypeScript SDK tool, and every click, Typer, MCP Python SDK
  and FastMCP command and tool is shown as inferred with its assumptions:
  each names that the program starts (EA-3) and that it runs as its
  source reads, its build steps, module loading and launchers changing
  neither which code runs nor in what order (EA-7), besides the
  assumptions its own code needs. None of them is part of a fact answer
  or a fact count, so the CLI and MCP tabs of a TypeScript or Python
  repository say "no fact" beside the inferred count. A fact tier for
  TypeScript or Python is not offered
  ([ADR 0103](adr/0103-cli-and-tool-table-entry-points.md), Revisions 4
  and 5; developer decisions 2026-12-10).
- **Some evidence bands of commands and tools are limited or not yet
  checked on real code**, among them click, FastMCP, rmcp's EA-1, EA-3
  and EA-5, clap's EA-6 and EA-7, and the MCP Go SDK. The band is shown
  on every inferred claim
  ([Python](contract/claims/entry-python.md),
  [Rust](contract/claims/entry-rust.md)).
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
- **Go routers in struct fields and below the `DefaultServeMux` are read
  in part.** A router written to a struct field is followed to where it
  is served only when every write of that field in the module is one
  Graphvein reads, each on a known owner; a field whose name another
  struct also writes, a router stored in a package variable, and a root
  router used outside the forms read keep their routes without a full
  path. Such paths rest on assumption GR-V9 (no reflection, unsafe code
  or unseen write stores another router there). A chi router or gin
  engine below net/http's `DefaultServeMux` is read when the module's
  own registrations and the audited standard library patterns
  (`net/http/pprof`, `expvar`, `golang.org/x/net/trace`) are all that can
  register on it (assumption GR-V7); a module importing `net/rpc`,
  storing the default mux or passing `http.Handle` as a value keeps it
  opaque. A factory returning `(router, error)` is read only when every
  caller checks the error before using the router (GR-V8). Links resting
  on GR-V7, GR-V8 or GR-V9 are not yet checked on real code
  ([ADR 0076](adr/0076-go-http-routers.md),
  [ADR 0101](adr/0101-go-echo-and-gorilla-mux.md)).
- **Some Go routes lost a path that v0.4.2 showed.** When other code in the
  module may store another router in a struct field, for example through a
  generic pointer, the routes on that field are listed without a path.
  This affects 45 routes of opencloud and 5 of pomerium.
- **A base path from configuration is named, not read.** For
  `basePath + "/cart"` Graphvein shows the known part and the value in front
  of it. A base path that a middleware strips, that a function of the project
  joins, or that is kept in a package variable filled at start is not
  recognised. Links to such routes have the lowest number
  ([ADR 0124](adr/0124-routes-behind-a-configured-base-path.md)).
- **A route that takes every address gets a call only with evidence.** A route
  such as `/` answers a call when the call's package talks to the same server, or
  when Graphvein found no other. The link then names this assumption. When code
  that Graphvein can't read may answer first, there is no link
  ([client calls](extract/clients.md), row LF-4). A server made for a login that
  listens on a fixed port outside Go is not told from a real one.
- **A call with a possible route is not linked.** When the start of an address
  or of a route's path is not read, equal ends prove nothing, so the call stands
  under "Possible route, not linked" with the route that fits (rows PR-1 and
  PR-2 of [client calls](extract/clients.md)). A call that has a variable where
  the route has a word (`/settings/${type}/test` and `/settings/radarr/test`)
  still counts as unmatched.
- **Commands and tools in other forms are counted, not read.** A command group
  of an own class, commands registered in a loop or a root command that other
  code may rewrite give no command. The CLI and MCP tabs then say "found, not
  read" with the files
  ([entry points](contract/claims/entry-points.md)).
- **Client classes and SWR are read in listed forms.** The class must be
  created in places Graphvein knows, all with the same client. A client
  handed over by a framework plugin, a list as the SWR key, SWR middleware and
  most fetchers that change the address are not followed
  ([client calls](extract/clients.md),
  [ADR 0125](adr/0125-client-classes-and-swr-fetchers.md)).
- **Paths handed to a function are followed in listed forms.** Graphvein
  follows a path through arguments, properties of an object, hooks and
  component attributes, over at most four functions. It does not follow one
  kept in `useMemo`, a request function taken from a React context, or a hook
  that returns request functions. An object is read only where no use of it may
  change what is read ([client calls](extract/clients.md),
  [ADR 0128](adr/0128-paths-handed-to-functions-and-components.md)).
- **A function that returns a request function is read where both are called
  at once.** `api('/v1')('/users')` is read. With `const v1 = api('/v1')`, the
  later `v1('/users')` is not, and the request inside `api` is listed as not
  read ([client calls](extract/clients.md)).
- **Passwords and tokens are found by listed forms.** The section Security
  lists private keys, tokens in a form one service gives them, addresses with a
  password, and fixed values given to a name that says secret. Each is inferred from its
  name or format, so a place may hold something else. It does not find
  a password without such a name, one put together from pieces, one in SQL or
  XML, or a value in code that is itself a word such as `password`. The answer says which files were read in part or not at all. Compose files are read
  one by one, those named by `include` and `extends` too: an override, a profile
  and a firewall are not taken into account
  ([ADR 0142](adr/0142-places-of-passwords-and-published-ports.md)).
- **Documentation examples are a path rule.** A client call in a root
  `docs/` or `doc/` folder, a Docusaurus `versioned_docs/version-*` folder
  or a root `website/docs/` folder is a documentation example and is left
  out of the default answers (`docs.include` and `docs.exclude` in
  `graphvein.yaml` change which files count). Only calls are labelled:
  routes in such a folder stay production. The architecture view, the
  Help questions and search still count documentation calls, and in a
  project the callers of other members are not split by scope
  ([documentation scope](extract/documentation-scope.md)).
- **Of Java, only annotated Spring MVC controllers give routes.**
  Mappings declared on an interface or an abstract class, inherited ones,
  composed annotations of the repository, and paths filled in by
  configuration (`${...}`) or SpEL are listed as found, not read; a mapping
  carried by a library's composed annotation is not seen. Methods that
  answer with a page are no API route, and a method whose return type does
  not show which it is, is listed. The path prefix comes from committed
  files only (configuration, Dockerfile, Compose); one that a start script or
  a Kubernetes manifest sets makes the prefix unknown. WebFlux functional
  routes, JAX-RS resources, Spring Cloud Gateway routes, Feign and the other Java HTTP
  clients, JPA and Kotlin controllers are not read; a declared framework that is not read is
  named as found ([Spring MVC routes](contract/claims/spring-mvc.md),
  [ADR 0118](adr/0118-spring-mvc-routes.md)). Maven and Gradle files are read as text: versions a remote
  parent, an imported BOM or a build script computes are unknown
  ([build files](lang/java-builds.md),
  [ADR 0117](adr/0117-maven-and-gradle-build-files.md)).
- Shapes of Spring MVC routes
  ([contract](contract/claims/route-shape-spring.md)): the answers of
  exception handlers, `ResponseStatusException`, annotations a parameter
  inherits from an interface, and JSON forms such as `@JsonUnwrapped`,
  `@JsonTypeInfo` and naming strategies are not read; the section or type says
  so.
- **The service of a route comes from Compose files only.** A service owns
  the routes of the folder it is built from. Kubernetes manifests,
  Procfiles and folder names name no service, and a service built from the
  repository root owns none; "Name this service" gives such a folder a
  name. Services appear only where at least two known ones have routes
  ([route services](contract/claims/route-services.md),
  [ADR 0116](adr/0116-services-of-routes.md)).
- **An address you list for a service is taken on your word.** Calls to it
  link by host, port, method and path, inferred and "declared by you". In a
  project it links the calls of its own repository only
  ([ADR 0121](adr/0121-links-from-named-folders.md)).
- **What middleware reads and answers is read in part.** Express middleware
  of the repository is read where its form is modelled, and a closed list of
  published packages is known; a response behind any other package is
  inferred. gin and chi middleware is read when it is one function that
  takes the request. FastAPI middleware (`@app.middleware`,
  `BaseHTTPMiddleware`) is not read, and Axum `from_fn` layers are named
  only. A Go route never says "none used in the handler"
  ([ADR 0119](adr/0119-request-and-response-shapes-through-middleware.md)).
- **Servlets and JSP pages are found, not read.** The API page counts the
  files; their routes, links and includes are not shown
  ([frameworks found, not read](extract/frameworks-not-read.md)).
- **PHP routes and HTTP clients are not read.** The frameworks a
  `composer.json` declares are named as found, not read.
- **Route order is not modelled.** When two routes can answer the same
  request, both are shown as candidates; which one the framework picks
  first is not decided ([ADR 0081](adr/0081-openapi-explorer-try-it.md),
  [ADR 0076](adr/0076-go-http-routers.md)).
- **Client URLs are evaluated only in simple forms.** URL builders and
  axios interceptors outside the listed forms, `Request` and `URL` objects and
  most values that flow through local variables are not evaluated. Such calls
  are marked dynamic and do not link ([client calls](extract/clients.md),
  [ADR 0018](adr/0018-client-calls-and-cross-boundary-linking.md),
  [ADR 0020](adr/0020-bounded-client-url-evaluation.md)).
- **An address relative to the page needs a `<base>`.** `fetch('api/x')`
  is resolved against the `<base href>` of the one page of its package, under
  a named assumption. Without that element the address depends on the page the
  browser shows: a link then says where it takes that page to be served, at
  the lowest confidence ([client calls](extract/clients.md)).
- **The address of a server is often a setting the repository does not hold.**
  Graphvein then takes `API_URL` in front of `/items` to hold no path, unless a
  file says otherwise, and the link names that. Many of the values the files do
  hold are for development or examples, so a deployment may differ. On public
  projects this held for 40 of the 43 settings whose value their files show
  ([client calls](extract/clients.md),
  [evidence](evidence/link-precision.md#when-the-servers-address-is-a-setting)).
- **Class fields and interceptors are read in listed forms.** A field with a
  decorator, a static field, a getter or a field that other code may write is
  not followed. An interceptor counts only when its module is certainly loaded
  and nothing removes it. Such calls stay dynamic or name what was not read
  ([client calls](extract/clients.md)).
- **A `NEXT_PUBLIC_*` value is read only as an absolute path from the
  app's env files.** In the files `next build` compiles, Graphvein reads
  the value an app's env files give the variable when it is an absolute
  path (`/`, `/api/`); a build place that sets the variable (a
  Dockerfile, CI, a hosting configuration, `next.config`) refuses it. An
  origin (`https://...`) or relative value is not inlined: a base
  followed by a slash is then an unresolved base matched on the path
  after it, and a base joined without a slash makes the call dynamic.
  Such links assume the deployed build ran without the variable set
  otherwise; a value from a local, uncommitted file is not yet checked on
  real code ([client calls](extract/clients.md)).
- **A call that runs only in a build with a flag is linked like any other.**
  When code behind a build variable (`if (__DEMO__)`) sends a request,
  Graphvein links it to the route its address names, also when only that
  build runs it and has no server
  ([client calls](extract/clients.md)).
- **A URL piece from a function parameter is still matched as one path
  segment in some forms.** In a function such as
  `` fetch(`/files/${path}`) ``, a call is no longer linked to the
  parameter route (`/files/{id}`) when a caller passes a value another
  route takes (`'search'`) or that holds a slash (`'user/search'`): it is
  reported as ambiguous or unmatched, with the values (row CP-12 of
  [client calls](extract/clients.md)). The check does not cover a call
  with several path alternatives, a piece under `encodeURIComponent(...)`,
  a member (`o.path`), a parameter the function writes or destructures,
  or the project link pass, where such a call can still be matched across
  members. In those forms the parameter is matched as one segment, and the
  call can be linked to the parameter route although a caller's value
  sends the request elsewhere. Such links are inferred.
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
  ([ADR 0097](adr/0097-user-declared-client-wrappers.md)). The text in front
  of the path (`prefix`) holds for every call: a function that sends some calls
  to `/api/v1` and others to `/api/v2` cannot be declared. Neither can a
  function that a hook returns or a React context holds
  ([ADR 0136](adr/0136-declared-helpers-prefix-property-attribute.md)).
- **Outgoing calls of server code are read in the listed libraries
  only.** Go `net/http` and `httputil` reverse proxies, Python
  `requests`, `httpx`, `aiohttp` and `urllib`, Rust `reqwest`, `ureq` and
  hyper's request builder, and in TypeScript and JavaScript code proven to
  run in Node.js the browser clients plus got, ky, undici, node-fetch and
  npm `request`. resty, `go-retryablehttp`, awc, surf, superagent,
  `node:http`, undici `Pool` and `Client` and the openapi-fetch client are
  not read. A client passed as a parameter, a rebound session and
  configuration objects give no placed base. A TypeScript file whose side
  no form proves (a library module of a Node.js server, a Next.js server
  component) keeps the browser client rules
  ([ADR 0107](adr/0107-outbound-http-calls-and-service-identity.md),
  [outbound HTTP](contract/claims/outbound-http.md)).
- **A script too large to parse weakens every axios link.** Graphvein does
  not read a script over the size limit (2 MiB) or one it cannot parse, so it
  cannot rule out that such a file changes requests. Links of axios calls,
  and of calls through a wrapper object, then rest on the assumption that it
  does not, and have a lower confidence. Excluding a vendored script in
  `.graphveinignore` removes the assumption
  ([client calls](extract/clients.md), row AX-N3).
- **AngularJS `$http` calls need a proven page server.** A call links only
  when one Compose nginx service serves its page and script as committed and
  its configuration is read. A page served by another program, a build step
  in the image, or code that can change requests leaves the call `unplaced`
  with the reason. Other clients of such a page (`fetch`, axios) are not
  followed through the gateway yet
  ([AngularJS calls](extract/angularjs-http.md)).
- **nginx image templates do not see the Dockerfile's `ENV`.** In
  `/etc/nginx/templates/*.template` a variable only the image's `ENV` sets
  leaves the routes that use it unread; an entrypoint script's `envsubst`
  reads it.
- **Compose networks and aliases are not read.** A host is matched to the
  service of that name in the Compose project (assumption SI-V1), also when
  the two services share no network or an alias answers instead.
- **Links between services are inferred, and most are not yet checked
  on real code.** A server-side call links to another service's route only when
  Compose, environment files, Dockerfile `ENV` lines or plain Kubernetes
  manifests prove which service its base names, or when you declare it;
  the link names the assumption it rests on and carries the band "not
  yet checked on real code" (confidence 0.3); a link placed through an
  image that skaffold or a build script builds has "limited evidence"
  (0.6, 9 links checked). A base that nothing places
  leaves the call `unplaced`, never linked by its path alone. Calls to
  the repository's own server outside documentation folders (health
  checks, an SDK built with its server) are not linked yet. Indexing
  reads local environment files the repository does not commit, so two
  machines can index the same commit differently; such a link names the
  file. Values of secret-looking keys and any value that is not a host or
  a plain URL are never stored
  ([service identity](extract/service-identity.md)).
- **Passwords and tokens in source code are masked when Graphvein
  recognises them** (ADR 0122): by the name they are given to, by their
  place in a URL or connection string, or by their look. A password of
  ordinary letters in a place that says nothing about it, such as a path
  segment or the argument of a call named `check`, is stored like any other
  text. The source view shows your own files and hides what it recognises: more than
  is masked in the index, because it also reads values over several lines, in comments
  and in the options of commands ([ADR 0157](adr/0157-code-beside-a-password.md)).
  A password stays readable there where nothing beside it says that it is one: an argument
  by position of a call with an ordinary name, what another call is given (`hash("...")`), a
  user and a password on a line without a name, a word under an ordinary name
  (`GREETING=`), a word in a path. A short or ordinary word is hidden where it is
  given, not where it stands once more in the file; neither is a text that also stands under
  a name that is no secret. Files over 2 MB are read line by line
  only. A portable index file holds the hash of every file, which confirms a guess to someone
  who has the rest of the text.
  Replace a credential that is written in source code rather than rely on
  the masking.
- **A declaration is taken on your word.** An answer given on the page "What
  Graphvein couldn't read" (a route prefix, an environment base, a service or
  external base, a request helper) is a statement, not a proof: what it
  changes is inferred, names the declaration and is labelled "declared by
  you". A declaration whose code moved applies to nothing and is listed
  first. The questions show on a single repository, not in project mode
  ([ADR 0108](adr/0108-help-graphvein-read-more.md)).
- **Supabase**: auth and realtime calls are not modelled
  ([ADR 0077](adr/0077-nextjs-and-supabase.md)). `rpc`, edge function and storage
  calls are linked where the name is a literal or constant and the client is
  proven. A client that is handed on as a parameter, a class field or the result
  of a hook is followed to its creation. One that comes from a React context, a
  callback or a method's parameter is not: the function, edge function or bucket
  then lists the call as a possible use. The tables an SQL function uses are not read
  ([ADR 0130](adr/0130-supabase-functions-edge-functions-storage.md)).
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
- **Alembic migrations are read in the forms audited.** Graphvein reads the
  revision files of Alembic 1.18 to 1.20 without running them. The database
  dialect is not known, so column types are shown as written, and server
  defaults and generated names stay unknown. Conditions, loops, helper
  functions and SQL text outside the audited forms make the tables they may
  change, or the whole set, partial. A fact that holds only if a condition in
  a revision went the way the earlier revisions imply is marked inferred,
  with its assumption. A repository that pins or requires another Alembic
  release, sets `version_locations` or configures Alembic only in
  `pyproject.toml` has its migrations listed as "not read"
  ([Alembic](extract/schema-alembic.md#known-gaps),
  [ADR 0111](adr/0111-alembic-revision-payload-and-front-end.md)).
- **Some tools are found, not read.** Diesel, Prisma Migrate, drizzle-kit,
  Sequelize and TypeORM migrations are listed as "not read"
  ([ADR 0055](adr/0055-schema-assumptions-and-model-tables-in-the-api.md),
  [ADR 0062](adr/0062-diesel-models.md)). So are other SQL files that create
  tables, with their folder: those of goose, golang-migrate, dbmate, Flyway,
  node-pg-migrate and sql-migrate, numbered files of no known tool, and scripts.
  Files in folders for seeds, tests, examples and vendored code are left out
  ([frameworks found, not read](extract/frameworks-not-read.md#found-in-sql-files)).
- **SQLAlchemy models are read in the forms audited.** A column built in
  part by a repository function the reader does not follow is shown by
  name with its other facts unknown, and as an inferred record when the
  function could also name it; mixins from other files with methods only,
  external mixins and class decorators outside the audited list leave a
  column set partial; a constraint over a column not read, an index with
  a dialect predicate and the tables of a module that fails to import are
  not claimed; enum labels are never claimed
  ([SQLAlchemy](extract/schema-sqlalchemy.md#known-gaps),
  [ADR 0110](adr/0110-sqlalchemy-model-payload-and-front-end.md)).
- **Queries are a lower bound.** Functions are linked to the tables they
  read or write for sqlx, SQLModel, SQLAlchemy, Prisma, Drizzle and the
  Supabase JS client. Queries of Diesel, GORM, Sequelize and TypeORM, SQL
  sent through a database driver and repository helpers that take the table
  as a parameter are not linked, and what triggers, views and database
  functions touch is not known. In Python, a write of an object that was
  passed to another function first, came from a function without a return
  annotation or is saved by a commit in another function is not linked
  ([table access](extract/table-access.md)).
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

- **The Prisma client of another package is read when it is imported, or handed on
  under its own name or as `tx`.** A client under another name (`this.db`), from
  a function (`getPrisma()`) or of a package with two schemas is not followed in a
  package without a schema, so its tables miss that use ([ADR 0151](adr/0151-routes-hidden-by-small-causes.md)).

## Project mode

- **Links without declarations rest on path matching.** A frontend that
  also calls a third-party API with paths like a member's routes can link
  wrongly. Such links are labelled inferred and show the assumption
  ([ADR 0075](adr/0075-multi-repository-projects.md)).
- **An API description links across repositories only with evidence of its
  server:** calls generated from it by Orval that are linked to one other
  repository, or a `consumes` entry. Equal methods and paths are not enough,
  because a service and the gateway in front of it share them. A description
  that another generator or hand-written calls use needs the entry
  ([ADR 0151](adr/0151-routes-hidden-by-small-causes.md)).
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
  first index, 35 for a re-index; a `GOGC` or `GOMEMLIMIT` value of your
  own replaces it). How much memory a run needs grows with the number of
  source files it parses. A first index peaks at about 0.45 GB plus
  0.2 GB per 1,000 parsed source files (about 2.5 GB for 10,000 files),
  up to about 0.35 GB per 1,000 files for TypeScript code with many
  routes or command-line programs, and up to about 0.6 GB per 1,000 files
  for large TypeScript monorepos (one of about 9,800 files peaked at
  5.3 GB, one of 11,947 at 7.4 GB with v0.4.5); a re-index after a change
  needs about as much, up to a third more (6.1 GB and 7.9 GB there; measured on
  Linux with four workers; other systems may differ somewhat). A re-index
  that finds nothing changed ends after its scan. Excluding vendored and
  generated folders in `.graphveinignore` reduces what is held: one
  TypeScript monorepo of about 28,000 files, most of them in one vendored
  folder, finished within a 7 GiB memory cap once that folder was
  excluded (about 9,000 files left); with the folder, it did not finish
  within 12 GiB. A repository made of independent parts can also be
  indexed as a project (`graphvein index --project`), which indexes each
  member on its own ([ADR 0094](adr/0094-default-soft-memory-limit.md),
  [ADR 0075](adr/0075-multi-repository-projects.md)).

- **Decision records are read from known folders only.** Graphvein reads ADRs,
  RFCs and proposals in folders such as `docs/adr`, `docs/decisions` and
  `docs/rfcs`, in Markdown and AsciiDoc. Records in other folders, in a wiki or
  in an issue tracker show up as nothing. A status without one agreed meaning
  is shown as the file writes it
  ([ADR 0138](adr/0138-decision-records.md)).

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
- **Test lists that a program builds are not read.** Graphvein reads the lists of
  vitest, jest and Playwright as they are written. Files that only mocha, ava,
  pytest or a script name count by their names and folders; `tests.include` in
  `graphvein.yaml` adds the others.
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
- **The text search reads one line at a time**, and of a line longer than
  4,096 bytes only the start. Ignored files, binary files and files added
  since the last index are not searched. A credential Graphvein does not
  recognise can be found and is shown, as in the source view. An expression
  without a fixed text, such as `[0-9]+`, can reach the time limit of 10
  seconds in a large repository; the answer then counts the files not
  searched ([ADR 0127](adr/0127-text-search-over-the-source.md)).
