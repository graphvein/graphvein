# ADR 0101: Go routes from echo v4 and gorilla/mux

**Status:** Accepted (delegated review, 2026-11-30)

Extends ADR 0076 (Go HTTP routers).

## Context

The Go route linker reads net/http ServeMux, chi v5 and gin v1 from a
cached router payload (ADR 0076). gorilla/mux and echo v4 are the
most imported Go routers it did not read, and were listed "found, not
read" (ADR 0095, rows FN-F28 and FN-F29). The risks: mux matchers
(`Host`, `Headers`, `Queries`, `MatcherFunc`) and regexp variables, echo
group middleware, `Match` and `Any`.

## Options considered

1. A separate payload and linker per framework. Duplicates the objects,
   bindings, roots, escapes and serving positions that ADR 0076 already
   proves, and two linkers would disagree on the shared forms.
2. **Two frameworks in the existing payload and linker**, with rows of
   their own only where the routers differ (chosen).
3. Read mux templates and echo paths as written, without precedence.
   mux matches in registration order, so a route an earlier one covers is
   never served; claiming it would be a confident wrong fact.

## Decision

- echo v4 (`framework: echo`, rows GE-K1 to GE-C2) and gorilla/mux
  (`framework: gorilla/mux`, rows GM-K1 to GM-C2) join the Go claim
  contract (`docs/extract/routes.md`, `docs/contract/claims/go-http-routers.md`);
  every shared row (bindings, factories, handlers, constants, roots,
  escapes, conditions, serving positions) applies unchanged. Rows were
  checked against the router source at echo v4.12.0 and v4.16.6 and mux
  v1.7.3 and v1.8.1 (Go module proxy); GR-V1 states other versions.
- echo: group prefixes concatenate (`g.prefix + path`, then
  `normalizePathSlash`); `:x` -> `{x}`, a final `*` -> `{*}`; `File` and
  `FileFS` are GET routes; `Static`/`StaticFS` are refused (their paths
  differ between the verified versions), as are `Host` routers and
  `RouteNotFound`. A registration replaced by a later one of the same
  method and template (GE-C2) loses its path, both when the order is not
  known.
- mux: route chains (`HandleFunc`, `Handle`, `Path(...).Handler...`,
  `Methods`, `Name`) in one expression; `PathPrefix(p).Subrouter()`
  children with `TrimRight(prefix, "/") + tpl`; `StrictSlash`,
  `UseEncodedPath`, `SkipClean` return the router. Any other matcher
  keeps the route node without a path (`matcher_condition`). A regexp
  variable reads as `{x}` with the new assumption **GR-V6** on the route,
  unless the regexp can match `/` (`regexp_param`). First match (GM-C2):
  a route an earlier route of the same root tree may fully match, or
  whose order or cover against one is not known, gets no path
  (`route_shadowed`).
- Go payload version 12 (`facts.GoModelsVersion`); the echo and mux
  selectors are router calls only in files that import them, so other
  files keep their payload. Aggregate version stays the unreleased
  extractors-65.
- echo and gorilla/mux leave the "found, not read" table and join its
  Read list; FN-F28 and FN-F29 are retired, not reused.

## Consequences

- Routes, paths and handler edges for echo and mux apps; client calls
  link to them through the existing matcher.
- The fixture oracle (`scripts/oracle/go_echomux/run.sh`, real echo and mux in scratch: `e.Routes()` with
  `Router().Find`, and `mux.Walk` with `Router.Match` per claimed route)
  agrees with every claimed path at both verified version pairs.
- Nine new D forms, counted in `go_routes_unread`.

## Revision 1 (T108, review fixes)

- GM-C2 refuses a route when an earlier route with an overlapping method
  (not only a covering one) may match its path, and counts the routes it
  claims nothing for as earlier routes: unknown or invalid paths and
  methods, chains without a handler or bound to a name (`route_bound`),
  routers as route handlers, matcher routes and matcher subrouters, and a
  subrouter's `NotFoundHandler`/`MethodNotAllowedHandler` at its prefix.
- GE-C2 counts later or unordered echo registrations with an unknown
  pattern or method, and `Static`, as replacing ones.
- echo `Pre` middleware (row GE-C3) and chi's `StripSlashes` and
  `RedirectSlashes` (row GR-P2) withhold the templates they never route
  (`path_middleware`).
- A registration in a loop is ordered against one outside every loop of
  the same function.
- A mux variable regexp with a capture group or a compile error is
  `invalid_pattern`; FN-F28 keeps the echo module paths other than
  `github.com/labstack/echo/v4`.

## Known gaps

- A mux router used as another router's route handler
  (`PathPrefix("/api/").Handler(api)`) is not composed (`route_unmounted`);
  since T108 it takes the requests at its path or prefix (GM-C2).
- echo `Pre` calls are read where the payload keeps the call (on a name
  holding the app); a `Pre` reached another way is not seen.
- mux route chains split over statements (`rt := r.NewRoute();
  rt.Path(...)`) are not read; `StrictSlash`'s redirect form is not
  claimed.
- GM-C2 orders routes only within one function body (a subrouter's
  routes at its creation); across helper functions it refuses whenever an
  earlier route may cover, so some served mux routes lose their path.
- echo `Static`/`StaticFS`, `Host` routers and echo versions other than
  v4 are not read; oapi-codegen echo servers are not read.
