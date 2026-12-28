# ADR 0076 - Go HTTP routers: net/http ServeMux, chi and gin routes

**Status:** Accepted (delegated review, 2026-11-19)

**Date:** 2026-11-18 (draft from the T023 investigation, 2026-11-18)

**Progress:** implementation steps GR1 (payload, extractors-46) and GR2 (recognition, objects, registrations, handlers: route nodes without paths; contract change GR-K4 and `escaped_router`) and GR3 (composition: roots, chi mounts, gin groups, net/http `StripPrefix` compositions with the outer-pattern rule, conditional and scope, `route_unmounted`, the composition graph for the oracle, the net/http HEAD rule of the client matcher; contract wording of GR-C1, GR-C3 and GR-C4 refusals made explicit; Go payload version 4) and GR4 (oracle: the in-suite net/http oracle and the opt-in chi/gin harness, zero disagreements on the fixture and the five corpora; serving positions, contract row GR-C6, and assumption GR-V5 added on the decision on GR3's open points; Go payload version 5) and GR5 (developer decisions GO1 and GO4 of 2026-11-18: path-preserving wrappers, contract row GR-O7, proven from the wrapper's and its request helpers' syntax; `srv.Handler = h` assignments as serving positions; Go payload version 6; the precision row is blocked on the independent review) and GR6 (developer decision GO2 of 2026-11-18: oapi-codegen generated chi, gin and net/http servers, contract row GR-G1, accepted on the header and a token-for-token template check; Go payload version 7) and GR7 (decision of 2026-11-18: forwarding closures, methods of a call result and the ServeMux -> chi hop, contract rows GR-O8, GR-O9 and GR-C7; Go payload version 8) and GR8 (escaped routers, opaque gates, deciding wrappers and closures, sibling checks of GR-C1 and GR-C3, the source oracle, the matcher's host rule; Go payload version 9) are implemented (`docs/contract/claims/go-http-routers.md`, the T023 task record (internal)).

Task: `docs/contract/claims/go-http-routers.md`; inventory and census:
the T023 task record (internal), `docs/contract/claims/data/go-http-routers-census.jsonl`. Extends
ADR 0013 (route nodes and path composition), ADR 0016 (Axum: roots,
ordered bindings, factory returns), ADR 0019 (helper parameters, the
`trailing_slash` flag) and ADR 0068 (the Go package reader) without
editing them.

## Context

The project plan's launch 1 (`ROADMAP.md`) lists Go HTTP routers among the coverage additions:
readers stopped installing where their own stack had gaps. Go is a
Precise structural language (PL-L1), but Graphvein emits no route for Go
code: on the five Go corpora (realworld-gin, gotify, dozzle, miniflux,
owncast) main produces 0 route nodes for 617 production route
registration sites (638 with test files),
and owncast's 60 literal `/api/...` client calls stay unmatched.

Go routing has three dominant shapes, all covered by the corpora: the
standard library's `ServeMux` with Go 1.22 method and wildcard patterns
(miniflux), chi v5 with nested `Route`/`Group`/`With`/`Mount`
(dozzle, owncast) and gin v1 with nested groups and helper functions
taking a `*gin.RouterGroup` (realworld-gin, gotify). Real projects also
wrap routers in middleware calls, mount them under configurable base
paths and generate them (oapi-codegen); these decide most of the
coverage.

## Options considered

- **Receiver-name inference** (`r.Get` is a route): rejected; miniflux's
  Go API client calls `c.request.Get(ctx, "/v1/me")`.
- **Type-check with go/types or golang.org/x/tools/go/packages:**
  rejected; it needs dependencies and the module cache (network, build
  configuration) and adds a dependency to the indexer. The syntactic
  rules of this ADR are what the corpora need, and the oracle checks
  their results.
- **Run or build corpus code to list routes:** rejected (never run
  repository code).
- **Cache syntax per file, resolve and compose at link time** (as GORM,
  ADR 0063, and Axum, ADR 0016): chosen.

## Decision

1. **Payload.** A cached Go route payload in `facts.GoFacts` for gated
   files (imports chi or gin, or uses `net/http`'s mux API): router-typed
   parameters and results, ordered bindings, calls with argument shapes,
   string constants, conditional context, spans. Syntax only; every
   decision is made at link time. Aggregate extractor version bump.
2. **Recognition** from resolved imports of `net/http`,
   `github.com/go-chi/chi/v5` and `github.com/gin-gonic/gin` and from
   proven objects (constructors, chi callbacks and `With`, gin `Group`
   and `Use`, router-typed parameters bound at resolved calls, factory
   returns, `ServeHTTP` method values), never from names.
3. **Route nodes** in the shared shape of ADR 0013 and routes.md:
   identity `route:<file>#<METHOD> <pattern>` (pattern without its
   net/http method prefix, `@2` for repeats), framework `net/http`, `chi`
   or `gin`, handler edges for module functions and for method values
   whose receiver type the syntax states.
4. **Composition** per framework, matching the real routers (oracle):
   chi `TrimSuffix(prefix, "/") + child`, gin `joinPaths` with the
   engine base `/`, net/http `StripPrefix` prefixes with the outer
   pattern required to match the child route. Roots are proven
   constructors no resolved composition consumes (ADR 0016). A router
   reaching a mount only through another call or a closure gets no path
   (`route_mount_unresolved`), pending open point O1.
   Serving positions (row GR-C6): where a net/http server
   serves a root (`ListenAndServe`, `Serve`, the `Handler` of an
   `http.Server` literal), the root's paths start after the
   `http.StripPrefix` prefixes on the way (Go 1.27.1 semantics), and a
   wrapper call on the way is assumption GR-V5 ("assumed not to change
   the request path"), shown on every path entry it applies to; a root
   with serving positions is served only through them. An `http.Server`
   whose `Handler` is set by an assignment (`srv.Handler = h`, `srv`
   stated a server) serves `h` the same way.
   **Path-preserving wrappers** (row GR-O7, developer decision
   GO1): a call of a module function or method that takes an
   `http.Handler` and returns it, or returns an `http.HandlerFunc`
   literal that serves the request it receives (`h.ServeHTTP(w, r)` or
   `h.ServeHTTP(w, r.WithContext(c))`) after only reading it or passing
   it to module helpers that only read it (recursively), holds its
   router argument as `http.Handler(x)` does: compositions and serving
   positions read through it, without assumption GR-V5. The proof is Go
   1.27.1 semantics (ServeMux dispatches on the request's RequestURI,
   Proto, Method, Host and URL; `WithContext` shares the URL) over the
   syntax that may run before the serving call; a branch that ends in a
   terminating statement never reaches it. The capture records the local
   part (rows RW-wrapper and RQ-request of `docs/lang/go-routes.md`), the
   link pass resolves the calls. A wrapper serving `r.WithContext` passes
   no chi router (chi keeps its routing state in the context). Every
   other wrapper keeps decision 4's default: no path at a composition
   position, GR-V5 at a serving position.
5. **Templates:** gin and chi parameters to `{name}`/`{*name}`, chi
   regexps stripped (FastAPI precedent), net/http `{name...}` to
   `{*name}`, subtree patterns to a final `{*}`, `{$}` and trailing
   slashes to `trailing_slash: true` (ADR 0019's flag, for all three
   frameworks).
6. **Claim contract** of 27 rows plus the single default branch D,
   counted per file in `go_routes_unread`; contract test keeps code, Go
   table and docs 1:1.
7. **Oracle:** Go's own `ServeMux` in the normal test suite (pattern
   validity, conflicts, dispatch of a sample request per claimed path
   through the rebuilt tree); chi and gin at the corpora's pinned
   versions in an opt-in harness with its own `go.mod` under
   `scripts/oracle/go_routes` (listing via `chi.Walk` and
   `Engine.Routes()`, dispatch). The harness rebuilds the registration
   tree from the linker's composition graph, never from corpus code.
8. **Client matching:** the existing HEAD-matches-GET rule extends to
   `net/http` routes only (chi and gin answer 405 and 404).
9. **Generated servers** (row GR-G1, developer decision GO2).
   oapi-codegen's chi, gin and net/http servers register every route
   through a field read (`r := options.BaseRouter`) and a concatenated
   pattern (`options.BaseURL+"/path"`), which the general rules refuse.
   A file is read as a generated server only when its header names
   oapi-codegen v2.8.0, v2.8.1 or v2.8.2 (whose server templates were
   read from the Go module proxy, Apache License 2.0) and go/scanner
   finds its server declarations equal to the templates token for token,
   including each registered wrapper method's single call of the
   ServerInterface method of the same name (the capture's
   generated-server record). The link pass then reads the template's
   semantics from the calls of the entry functions (instances): the
   router is the instance's (a new router, or its `BaseRouter` name); the
   BaseURL must be one constant across instances, else the routes keep
   their nodes without a path (`route_prefix_unresolved`); the handler is
   the ServerInterface method, linked to the implementing struct type's
   method only where every instance states that type. Options considered:
   a shape check from the cached router payload alone (rejected: it
   cannot see the wrapper methods' delegation or the exact statements of
   the template), trusting the header alone (rejected: an edited file
   keeps its header), and linking `ServerInterface` methods to the
   OpenAPI `api_operation` nodes instead of routes (O2 (c), left to the
   OpenAPI work). Consequence: a router returned by a method of a call
   result (`handlers.New(h).Handler()`) is now also no root
   (`wrapped_router`, GR-C4), since the generated router it returns would
   otherwise be claimed at the root. Step GR7 (decision 10) reads that
   method's returns instead (GR-O9), so the router is mounted where the
   call appears.
10. **Forwarding closures and the ServeMux -> chi hop** (rows GR-O8,
   GR-O9 and GR-C7). A chi router registered at the pattern
   `/` of a root ServeMux keeps its paths: Go 1.27.1's
   `ServeMux.ServeHTTP` passes the request on, setting only `r.Pattern`
   and the wildcard matches, and chi routes on the URL path. Because `/`
   is the mux's least specific pattern, a path is claimed only when no
   other pattern of the mux, no `/tree` -> `/tree/` redirect of a subtree
   pattern and no shadow of a forwarding closure may match any of its
   requests (net/http's own pattern relations, the chi path read as a
   ServeMux pattern); a mux with a pattern no rule reads claims none; the
   route states GR-V2. A function literal at that `/` is read as the
   router it serves only under the forwarding proof (captured as syntax:
   one name served `X.ServeHTTP(w, r)` with the same request, outside any
   branch chosen by `r.URL`, the request only read or passed to proven
   helpers before, `r.URL` read only as `r.URL.Path` against string
   literals, which become shadows) and when `X` is written exactly once,
   since the closure reads the variable when a request arrives. `New(x).M()`
   with `New` declaring one module result type `T` is read through `T.M`'s
   returns (GR-O5). Options considered: no path for closures (the
   default of O1, (b); rejected for owncast's
   forwarding shape), treating any closure that mentions a router as a
   passthrough (rejected: a closure may serve only some paths or rewrite
   the request), and claiming the hop without sibling checks (rejected:
   the oracle shows sibling subtree patterns and the closure's own cases
   taking paths). Both oracles rebuild the hop.

11. **Escaped routers and deciding wrappers** (the independent
   review's A1-B5, the T023 task record (internal)). A constructor object is
   a root only when every use of every value that holds it is a use a
   row reads (registration and child receivers, a router's own methods,
   registration and composition handlers, serving positions, local
   bindings, GR-O4 arguments, GR-O7 wrappers and the net/http handler
   functions around such a use, returns GR-O5 and GR-O9 read, an
   `http.Server` literal's `Handler`, GR-G1 entry calls); any other use
   (an `http.Handler`, interface or `any` parameter, a field, element or
   package-level store, a channel send, a multi-result or field return,
   a method value or gin's `Handler()`, a handler closure in such a
   position) makes it escaped: no root, `escaped_router`. The payload
   records the escape positions of the syntax it does not keep (rows
   RU-escape and RU-context), so every use in a captured record is
   visible. A ServeMux that escapes, and the DefaultServeMux (packages
   register on it in `init`), make the GR-C7 gate opaque. A wrapper or
   forwarding closure that decides by the path (a branch that ends or
   serves chosen by `r.URL`, or by a helper that reads the URL or the
   method) is not path-preserving; one that answers a method itself
   (`if r.Method == M { ...; return }`) refuses the inner routes of M
   and ANY. GR-C3 hops refuse a composed path a more
   specific sibling on the outer mux takes entirely (or its subtree
   redirect, or a sibling of unknown pattern outside the other branch of
   an `if`); chi mounts refuse one a parent-tree route of the same method
   covers. An `http.Handler` parameter the callee only serves at its own
   paths (miniflux's `newHTTPServer`) and `httptest.NewServer` are serving
   uses. Options considered: tracking escapes only for the
   review's forms (rejected: the class is "a use no row reads"), keeping
   escaped routers as roots with an assumption (rejected: it states the
   unprefixed path as the router's), and modelling a wrapper's answered
   literals as shadows (deferred: the path a wrapper sees depends on its
   place among `StripPrefix` and mounts; refusing the wrapper is the
   precise default). A source oracle compiles the fixture's own module
   with the real routers and dispatches every claim.

No contract version change, no store schema change, no new dependency in
Graphvein's `go.mod`.

## Consequences

Go backends gain route nodes and handler edges; frontends in the same or
another repository link to them through the existing matcher. On the
default rules realworld-gin and gotify are almost fully composed (78 of
79 production routes with a path), while dozzle, miniflux and owncast
keep most routes without a path behind configurable prefixes and
middleware wrappers, each named by a diagnostic; owncast's generated
server, behind a forwarding closure, has its paths since step GR7 (272 of
273 routes). Every path
claimed is one the real router dispatches (oracle).

## Known gaps

- Wrappers the proof does not cover (a request passed to a method of
  another type, to a standard-library function or to a closure, a
  rebinding other than `r = r.WithContext(c)`, a wrapper factory
  returning `func(http.Handler) http.Handler`), closures other than GR-O8's
  forwarding closures and configurable base prefixes leave paths empty (open points
  O1 and O3 of the task); such wrappers at a serving position keep the
  paths under assumption GR-V5.
- Generated servers (GR-G1): other oapi-codegen versions, the
  strict-server wrapper (`si` is an interface value: handlers
  unresolved), options passed as a variable, echo, fiber, gorilla and
  iris outputs and other generators are not read.
- The ServeMux -> chi hop (GR-C7) is read only at a root mux's `/`
  pattern without `StripPrefix`; a chi router under another pattern, a
  gin engine under a mux, and a closure forwarding to a ServeMux are not
  composed. A path a sibling pattern overlaps only partly is refused
  whole. A forwarding closure's helper passes may still answer some
  requests themselves (as for GR-O7 wrappers, a terminating branch chosen
  by a request helper refuses the proof since step GR8); a write of the
  forwarded variable through a pointer or inside another closure is not
  seen (the known gap of local bindings).
- `New(x).M()` returning a field set in `New` is not read
  (`factory_method_chain`).
- Group-level middleware (`Use`, `Group(p, mw...)`) is not listed;
  `middleware` holds registration-site middleware only.
- Route precedence between overlapping patterns is the matcher's
  specificity score, not each router's own precedence.
- Routers in struct fields or package variables are escaped (no root,
  no path), even where the field is written once from a proven
  router and only served; methods called on call results other than
  GR-O9's and other libraries (gorilla/mux, echo, fiber, httprouter,
  routegroup) are not read.
- Escapes are read in captured records of gated files and, since unit
  GR11, through the result uses every Go file records for the calls
  outside them (row RN-results);
  a name declared inside a function literal the payload does not capture
  is not followed; a value an external function retains while its result
  is bound locally is read as a wrapper's (the uses of the local decide).
- A wrapper's answered path literals are not modelled as shadows: a
  wrapper that decides by the path passes nothing.
- A `GODEBUG=httpmuxgo121=1` set at run time cannot be seen (GR-V2).

## Review notes

- **Steps:** the investigation inventory, census and oracle baseline; GR1 payload;
  GR2 recognition, registrations and handlers; GR3 composition; GR4
  oracle and serving positions; GR5 wrappers; GR6 generated servers; GR7
  forwarding closures and the ServeMux -> chi hop; GR8 and GR9 the
  review's findings (the T023 task record (internal)).
- **Independent review (GR-R):** class A findings all fixed: escaped
  routers (A1) and gates that miss siblings through an escaping mux (A2); the confirmation pass's A1-r1 (a router returned by a
  method an interface may call) and A1-r2 (a router appended to a slice), with B1-B6 (helper guards, the DefaultServeMux, deciding
  wrappers, answered methods, sibling coverage, host-answering closures).
  Review: the T023 task record (internal) (GR-R and its confirmation pass of
  GR8); its probe forms are the fixture's `source/` module.
- **Results:** Corpus: realworld-gin 27 of 27 production routes with a
  path, gotify 55 of 56, miniflux 74 of 174, owncast 272 of 273, dozzle 0
  of 85 (behind a configurable base prefix); the review checked 85 corpus
  paths by hand (and 12 again in the confirmation pass), all correct.
  Oracles 0 disagreements: the in-suite net/http oracle on the fixture
  and the five corpora, the opt-in chi/gin graph oracle at chi v5.2.4 and
  v5.5.0 with gin v1.10.0 and v1.12.0, and the opt-in source oracle that
  compiles the fixture's own module with the real routers.
- **Precision row PL-F10** (developer decision GO4; scope narrowed in
  step GR10 to what the oracles compare): route existence, `method`,
  `pattern`, `host` and the path entries' `template`, `trailing_slash`
  and `resolution`, with the GR-V assumptions shown, are Precise. Handler
  identity (`handler`, `exposes_route`), `middleware`, `conditional` and
  `scope` are outside it: the label names them `unverified`, the views
  mark them, and change items of them are Best effort (`not_compared`).
  Client-call links stay best effort.
- **GR9 re-check (GR-R):** A1-r3 (a factory used as a value) fixed in
  step GR10 by the general rule: any use of a factory's name other than
  a call the linker reads makes its routers escape (payload row
  RN-names); the source oracle's V1-V9 variants check the family.
- **Trailing slashes (TOP-1 of 2026-11-18):** gin and chi serve a path with
  and without a trailing slash as two routes (gin's default
  `RedirectTrailingSlash` sends the other form a redirect, chi and
  net/http a 404 or another route), so the client matcher's slash-twin
  rule now covers net/http, chi and gin as it covered FastAPI:
  equal-template ties of one framework with mixed `trailing_slash` flags
  keep the route of the call's form (`docs/extract/clients.md`). A chi
  `/` route under a Route or Mount prefix written without a trailing
  slash also gets the bare prefix's entry (chi's Mount registers the bare
  prefix as a stub; row GR-C1). All three oracles now also send each
  claimed path's other slash form and require that it does not reach the
  route unless the route claims that form too. react + realworld-gin as a
  project: see the T023 task record (internal), "TOP-1 of 2026-11-18".
- **Other slash form (TOP-2 of 2026-11-18):** the tie rule above still let a
  sole candidate of the other slash form link (a call to `/api/articles`
  reaching a gin or chi route registered only as `/api/articles/`), which
  the real routers answer with a redirect (gin, a `net/http` subtree root)
  or a 404 (chi, `net/http`). The client matcher now skips a `net/http`,
  `chi` or `gin` path entry whose `trailing_slash` differs from the call's
  (a catch-all or the root excepted): the call is unmatched unless the
  route claims that form too (GR-C1's bare-prefix entry). A redirect is
  never a link: the client has to follow it, and a 301 may change the
  method. The oracles of TOP-1 already require that the unclaimed form
  does not reach the route (net/http 51, chi 57, gin 28, source 38 forms
  on the fixture; 0 disagreements); `TestSlashTwins` holds one case per
  framework. react + realworld-gin and react + express as projects keep
  their 46 links each (27 calls + 19 operations), and the five Go corpora's
  indexes are unchanged (the T023 task record (internal)).

## Acceptance notes (2026-11-19)

- Results: combined gate CI run 44533180619 on 0ef4343 (`[ci windows]`; T023 + T022 + T026 + T024 stacked): postgres raw log 0 FAIL, 226 `/postgres` PASS, skips only opt-in harness exports and environment-gated live cases; Windows 0 FAIL. Full check on the stacked head 4a7c645: 0 FAIL, 225 `/postgres` PASS. Timing gate (the T023 task record (internal)): all corpora within limits (owncast fresh +3.1%, self +2.4%; store +0.5..+10.3%).
- Revisions: GR1 payload; GR2 recognition, registrations, handlers; GR3 composition; GR4 oracles and serving positions; GR5 path-preserving wrappers; GR6 oapi-codegen servers; GR7 forwarding closures and the ServeMux -> chi hop; GR8-GR11 fixes for the independent review (class A escaped routers, opaque sibling gates, decision guards, sibling coverage, factory value and result uses) and its two re-checks; stack follow-ups TOP-1/TOP-2 (trailing-slash forms per router: a redirect or 404 is never a link; chi bare prefix).
- Coverage of production routes with a path: realworld-gin 27/27, gotify 55/56, miniflux 74/174 (UI routes behind an unproven middleware chain), owncast 272/273 (241 generated routes; 241 `documents_route` links), dozzle 0/85 (configured base prefix). 100+ corpus paths checked by hand by the reviewer: all correct.
- Verification labels: PL-F10 "Go HTTP routes" Precise covers exactly what the oracles compare (route existence, method, pattern, host, path template, trailing slash, resolution, GR-V assumptions shown); handler identity / `exposes_route`, middleware, `conditional` and `scope` are served `unverified`. Oracles: in-suite net/http (Go 1.27.1), opt-in chi v5.2.4/v5.5.0 and gin v1.10.0/v1.12.0 graph harness, and a source oracle compiling the fixture module with the real routers (37/37 claimed paths; refusals confirmed or conservative).
- Assumptions: GR-V1 verified router versions; GR-V2 Go 1.22+ mux semantics (a run-time GODEBUG is not visible); GR-V3 chi callbacks run once; GR-V4 code as written; GR-V5 unproven wrappers at serving positions keep the path (shown).
- Known gaps: configured base prefixes (dozzle; the launch-1 unknown-prefix task, GO3); wrappers that answer literal paths are refused rather than shadow-modelled; routers held in struct fields escape; other router libraries and oapi-codegen versions are not read; owncast's minified `_next` chunks can hit the parse deadline under load (pre-existing).
- After v1: shadow modelling for path-answering wrappers; a field-held router rule; Precise labels for Express, FastAPI and Axum routes.

## Revision 2 (T126, held-out recall classes)

**Status:** Accepted (delegated review, 2026-12-21)

The 2026-12-14 held-out sweep found a gin engine served from the
DefaultServeMux's `/` pattern (a factory method returning
`(http.Handler, error)`, `http.Handle("/", h)`, an `http.Server` without
a `Handler`): GR-C7 composed the hop for chi only and refused every
DefaultServeMux gate as opaque.

- **gin hop.** Row GR-C7 reads a gin engine at a root ServeMux's `/`
  like a chi router: gin routes on `r.URL.Path` (or `RawPath` with
  `UseRawPath`), which `ServeMux.ServeHTTP` passes on unchanged. The
  sibling, redirect and clean-path checks read the gin path as a ServeMux
  pattern (`:name` a wildcard, a final `*name` `{x...}`); a parameter
  inside a segment gets no path through the hop. Checked by the source
  oracle (case H15: the real gin engine behind a real ServeMux with a
  subtree, an exact, a method and a redirecting sibling).
- **DefaultServeMux gate.** The gate is no longer opaque by itself. Its
  siblings are the module's own registrations on it plus the init-time
  patterns of the standard library packages any Go file of the module
  imports, from an audit of Go 1.27.5's `src/` (every registration on the
  DefaultServeMux outside `cmd/`, test files, testdata and ignored files;
  `TestGoDefaultMuxAudit` repeats it against the local toolchain):
  `net/http/pprof` (five `GET /debug/pprof/...` patterns) and `expvar`
  (`GET /debug/vars`). `net/rpc` registers at paths its caller chooses
  (`HandleHTTP`): a module that imports it keeps the gate opaque. A
  module's set of imports is a superset of what one program links, so
  the siblings are too (more refusals, never fewer). A package outside
  the standard library and the module may register in its `init`; that
  is the named assumption **GR-V7**, stated on every path entry reached
  only through a DefaultServeMux hop. Draft text, for the developer:
  "the router is served from http.DefaultServeMux: assumes no package
  outside the module and the standard library registers a handler on it
  (the patterns of net/http/pprof and expvar are read)". Until the
  developer approves the text and the evidence band, GR-V7 paths are
  inferred with the shared "not yet checked on real code" band. The
  developer approved the text as written on 2026-12-20 (Revision 3); the
  band stays "not yet checked on real code" until the paths are
  adjudicated. The review fixes below revise the text again.

### Revision 2 review fixes (T126 review)

**Status:** Accepted (delegated review, 2026-12-21)

An independent review of Revision 2 found three wrong paths and one
wrong confidence; each is fixed as a class, with a fixture case
(`testdata/fixtures/go-routes-gate`) and an oracle case that builds the
case with the real net/http (Go 1.27.5) and gin v1.12.0 or chi v5.5.0.

- **Trailing-slash redirect.** Go 1.27.5's `ServeMux.matchOrRedirect`
  redirects a request for `/x` that no pattern matches exactly to `/x/`
  when the pattern matching `/x/` matches it exactly (`exactMatch`): a
  pattern ending in `/` with as many segments, `/x/{$}` or
  `/x/{rest...}`. Revision 2 read only the subtree form. The ServeMux ->
  router hop (GR-C7, chi and gin alike, any mux; the gap predates T126
  for chi) now refuses a path when a sibling may match the path plus `/`
  exactly, and the ServeMux -> ServeMux hop (GR-C3) when a sibling
  matches it for every request of the composed pattern. The audit of the
  mux's other redirects: path cleaning (`.`, `..`, repeated slashes) is
  already refused (a path ServeMux cleans gets no path through the hop),
  CONNECT requests are not cleaned but still get the trailing-slash
  redirect, and the host is only stripped of its port (no redirect).
- **Standard library patterns always siblings.** A dependency of the
  program, or another main package of the repository, may link
  `net/http/pprof` or `expvar` or call `rpc.HandleHTTP`, whatever the
  module imports. Their patterns are fixed (audited:
  `net/http/pprof`'s five `GET /debug/pprof/...`, `expvar`'s
  `GET /debug/vars`, `net/rpc`'s `DefaultRPCPath` `/_goRPC_` and
  `DefaultDebugPath` `/debug/rpc`), so every DefaultServeMux gate holds
  them as siblings. A module that imports `net/rpc` itself keeps the gate
  opaque: `(*Server).HandleHTTP` takes the two paths from its caller.
- **DefaultServeMux values.** The gate is opaque when the module stores
  `http.DefaultServeMux` in a package-level var or a local binding, or
  uses `http.Handle`, `http.HandleFunc` (or the DefaultServeMux's
  `Handle` and `HandleFunc`) as a value rather than calling it: the
  registrations made through them are not followed. Direct calls, a
  serving position, `StripPrefix` and an argument bound to a router
  parameter (GR-O4) are read as before; any other position of the mux
  escapes (GR-C4).
- **GR-V7 band and text.** Links through a GR-V7 path entry are
  inferred at 0.3 ("not yet checked on real code") until the developer
  approves the text and an adjudication sets a band; the in-repository
  matcher, the unknown-prefix tier and the project links all cap them.
  Revised text: "the router is served from
  http.DefaultServeMux: assumes no package outside the module registers
  a handler on it at a path of its choosing (the standard library's own
  patterns, of net/http/pprof, expvar and net/rpc's HandleHTTP, are
  read)".

Known gaps: a non-standard-library package that registers fixed paths
in its `init` (for example `golang.org/x/net/trace`'s `/debug/requests`
and `/debug/events`) stays under GR-V7.

## Revision 3 (T126, factories with error returns)

**Status:** Accepted (delegated review, 2026-12-21)

GR-O5 read a factory only when every `return` returned a proven router,
so a `(router, error)` factory with an early `return nil, err` (ollama's
`GenerateRoutes`, after its proxy setup) left its router
`escaped_router`. The review probe R6 (T023 A1: a constructor whose
caller discards the error) must stay refused.

- **Error path (row GR-O5, developer decision 2026-12-20).** A function
  whose last declared result is `error` may give `nil` at the router's
  result beside an error that is not the literal `nil`; those returns
  give no router. Its other returns must prove the router as before. The
  router's paths are inferred under the new path assumption **GR-V8**,
  approved text: "the factory returns its router; on its error path the
  program does not serve". The band is the shared "not yet checked on
  real code" until adjudicated.
- **Every call checks the error.** The rule applies only when every call
  of the function in the module checks the error and leaves before using
  the router: the binding `h, err := f()` (or `=`) is followed directly
  by `if err != nil { ... }` (no initializer, no else) whose block does
  not mention the other results and ends in a `return`, a `panic`,
  `os.Exit`, a `log.Fatal`/`log.Panic` form, or a `Fatal`, `FailNow` or
  `Skip` form on a `testing` parameter. The payload records every other
  binding of a module call's results (row RN-unchecked, Go payload
  version 27), and also `return f()` from a function with two or more
  results and `var h, err = f()`; calls are matched by name, so a
  same-named function of another type refuses too (never a claim). A
  call whose whole result list is an argument refuses as well. R6
  (`api, _ := newAPI()`) stays refused; the source fixture adds `EP1`
  (checked, claimed with GR-V8) and `R6U` (checked after use, refused).
- **Considered:** reading `nil` returns as "no router" without the
  caller check (the cobra rule ECB-K2 does so for commands): rejected
  for routes, since a caller that serves the handler whatever the error
  says would serve `nil` (the DefaultServeMux for `http.Serve`), a path
  set Graphvein does not claim.
- **Known gaps:** an error check through a helper (`require.NoError`,
  `must(h, err)`) is not read: such callers refuse.


## Revision 4 (T126 review 2: error values, one router per run, x/net/trace)

**Status:** Accepted (delegated review, 2026-12-21)

The second T126 review found two classes in rows GR-O5 and GR-C7.

- **Error path, non-nil errors (finding V3).** Revision 3 accepted any
  error value other than the literal `nil` beside a `nil` router; an
  error that is nil at run time (`err := check(); return nil, err`) lets
  the caller serve a nil router without an error (a real gin engine then
  panics on the first request). An error return now needs an error
  proven non-nil: a call of `errors.New` or `fmt.Errorf`, a composite
  literal or its address, or a name `x` returned directly in the body of
  `if x != nil` with no statement before the return naming `x` (payload
  row RR-guarded, Go payload version 28). Any other value makes the
  return no error return (the router then escapes as before).
- **One router per run (finding V6; the GR-O5 form predates T126).** A
  creation site is not one router: a factory called twice makes two. A
  router made in a function that may run more than once and that leaves
  that run (returned by a GR-O5 factory, or read through a GR-F1 field)
  is read only while every registration on it, every child made from it
  and every parameter bound to it lies in that function, or in a
  function that runs only inside one run of the function chain that made
  it (each link a name called exactly once, outside loops, `go` and
  `defer` statements and function literals; payload row RN-callers).
  Otherwise it escapes (`escaped_router`, "router used outside the
  function that makes it"). Considered: one object per call site (each
  call's own router, with the factory's own registrations copied to
  every instance); rejected for now as a larger change to the object
  model. Consequence: calls that can be told apart are refused too (the
  chiapp fixture's `newFactory().Router()` called at two sites loses its
  two paths).
- **golang.org/x/net/trace (developer decision 2026-12-21).** Its init
  registers `/debug/requests` and `/debug/events` on the DefaultServeMux
  (x/net v0.62.0, trace.go:91-92, 130-131, the only registration of the
  module outside `//go:build ignore` programs): both are siblings of
  every DefaultServeMux gate, like the standard library's patterns.
- **Texts (developer decision 2026-12-21).** GR-V7's revised text ("the
  router is served from http.DefaultServeMux: assumes no package outside
  the module registers a handler on it at a path of its choosing (the
  standard library's own patterns, of net/http/pprof, expvar and
  net/rpc's HandleHTTP, are read)") and GR-V9's text are approved. Links
  through path entries carrying GR-V7, GR-V8 or GR-V9 take the "not yet
  checked on real code" band (0.3) until each is adjudicated (finding V7:
  GR-V8 and GR-V9 links were left at 0.9).

## Revision 5 (T126: constants of another module of the repository)

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

- **Row GR-P3.** A pattern or prefix may be a string constant of another
  module of the repository. The value is read when the go command builds
  the importing module with the repository's copy: both modules are used by
  the governing `go.work`, or a `replace` leads to the other module's
  directory. Checked with the go command on the fixture's modules.
- **Assumption GR-V10 (text approved 2026-12-22).** A module that is only
  required by version is built from that version. A group or subrouter
  prefix is then still read from the repository's copy, inferred, in the
  "not yet checked on real code" band (0.3): "the prefix is a constant read
  from the repository's copy of a module that go.mod requires by version:
  assumes that version holds the same value". A vendored copy is treated
  the same (the index reads `vendor/modules.txt`, which the scanner skips).
  Any other constant is not read.
- **Which go.mod decides (T126 review 3).** Go ignores the `replace` lines
  of a dependency. The module of each program that holds the file decides,
  and the weakest answer counts; a file no program holds proves a required
  version at most.
- **Build constraints (T126 review 3).** They are not read. A constant
  declared more than once in a package, in this module or another, is read
  only when every declaration has the same value (row GR-P1 too). A variable
  of the name, or a constant whose value is not read, refuses it (the
  payload lists such names, row RN-unvalued; T126 review 4).
- **Order of `replace` lines, workspaces (T126 review 4).** A line for the
  required version comes before one for every version. A library no program
  of the repository holds proves a required version only, also inside a
  `go.work`: a program outside reads neither.
- **Replaced import paths (T126 review 4).** A program holds the packages
  it imports by a path that a `replace` leads to a module directory of the
  repository.
