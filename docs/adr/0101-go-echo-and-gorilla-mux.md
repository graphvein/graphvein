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

## Revision 2 (T126, routers held in struct fields)

**Status:** Accepted (delegated review, 2026-12-21)

Large Go applications keep their routers in struct fields: mattermost
writes `api.BaseRoutes.Users = api.BaseRoutes.APIRoot.PathPrefix("/users").Subrouter()`
in `Init` and again in `InitLocal` (on the local socket router), and
registers `api.BaseRoutes.Users.Handle(...)` in 85 files of the package,
79 of which import no router package. GR-C4 refused every such router
(`escaped_router`), the route gate did not capture those files, and
GM-C2 refused routes registered in one helper against a catch-all
registered in another.

- **Capture (payload version 27).** A file importing `net/http` whose
  router call chain starts with `Handle`, `HandleFunc`, `Path`,
  `PathPrefix` or `NewRoute` on a field chain passes the gate (row
  RG-field; its mux route chains are read as in a mux file). Such a call
  is never excluded (RC-field). Field writes `x.f = v` with a
  router-shaped value are kept with their target (RL-field), the method
  calls on their owner (RC-owner), and every gated file counts its field
  uses outside the kept syntax (RN-unkept).
  - *Considered:* a package-level gate (capture every file of a package
    whose other files declare a router-typed field). It would make a
    file's cached payload depend on its siblings, against the per-file
    cache of ADR 0063; the syntactic gate keeps the payload a function of
    the file, and the link pass decides per package which fields are
    routers.
- **Field values (rows GR-F1, GR-F2).** A field with one kept write
  holds that write's router for every owner (objects are creation sites,
  so owners agree), unless the value is a parameter's router (it differs
  per call). A field with several writes is read per owner object: a
  local bound once to a composite literal, a nested literal of one
  (`BaseRoutes: &Routes{}`), or a method receiver. On a local owner a
  read sees the last straight-line write before it; on a receiver it is
  a field parameter, bound at each method call on an owner to that
  owner's value at the call, so `Init` and `InitLocal` give two routers,
  each with its own paths. A write of the field's name with an unproven
  owner type, a write on a receiver or in a block refuses the field.
- **Escapes (row GR-F3).** A store into a field these rows read is no
  escape, except that a router no composition consumes (a constructor's
  or a parameter's) stays `escaped_router` unless every use of the
  field's name in the module is kept syntax of a proven type that the
  rows read as proven objects (a field read no rule proves could serve
  the router under another prefix).
- **Assumption GR-V9 (draft, for the developer).** Every path through a
  router read from a field is inferred under: "the router is read from a
  struct field: assumes no code outside the writes Graphvein reads
  (reflection, unsafe code, a decoder, or a write it cannot see) stores
  another router in that field". Precision-safe default until approved:
  inferred, band "not yet checked on real code".
- **Order across calls (GM-C2).** A registration enters a router's list
  when it is made; a subrouter's routes sit at the subrouter's creation
  in its parent. Two registrations are now ordered by their entries in
  the lowest router both reach when those entries first differ at
  statements of one function outside loops, through subrouter creations
  and parameter bindings made at a single call. Otherwise GM-C2 refuses
  as before.
- **Not changed:** `Handle("", h)` on a subrouter (mux matches the
  subrouter's prefix) stays `invalid_pattern` (GM-P1, T098); reading it
  is a contract change proposed in the T126 summary.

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
  routes at its creation) and, since Revision 2, across calls through
  subrouter creations and single-call parameter bindings; across other
  helper functions it refuses whenever an earlier route may cover, so
  some served mux routes lose their path.
- echo `Static`/`StaticFS`, `Host` routers and echo versions other than
  v4 are not read; oapi-codegen echo servers are not read.

## Revision 3 (T126 review 2: field writes, `go` and `defer`)

**Status:** Accepted (delegated review, 2026-12-21)

The second T126 review showed wrong paths through field routers and
GM-C2's call order.

- **Field writes outside the kept syntax (finding V1).** GR-F1 and GR-F2
  decided from the kept writes only, and the module-wide check of the
  field name applied only to roots (GR-F3). A swap `s.R1, s.R2 = s.R2,
  s.R1`, a write through `&s.R`, or any write in a file the route gate
  does not keep gave a field another router than the one claimed. Every
  Go file now counts the store-position uses of each field name (payload
  row RN-stores, Go payload version 28: assignment, increment, range and
  receive targets, `&x.f`, keyed elements `f:`, `FieldByName("f")`); a
  gated file counts those its kept writes do not hold. GR-F1 and GR-F2
  read a field, and GR-F2 a nested owner field, only when the module has
  none; a kept keyed element whose literal type is not proven counts as a
  write of unknown owner. Reads outside the kept syntax cannot change the
  field and do not refuse (GR-F3 still counts every use for a root).
  Reflection without the field's name (`Field(i)`), unsafe pointer
  arithmetic and a whole-value store `*p = v` of the owner's type stay
  under assumption GR-V9.
- **`go` and `defer` (findings V2, V4).** A call under `go` or `defer`
  runs at no statement position: GM-C2 does not order registrations
  through it, an owner call `y.M()` there binds no field value, and a
  read on a local owner there reads no field.
- **Field values per run (finding V6).** A router GR-F1 reads leaves its
  writer's run; ADR 0076 Revision 4's one-router-per-run condition
  applies to it.

## Revision 4 (T126: owners of field stores, empty paths, unread prefixes)

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

Revision 3 counted every store into a field *name* of the module, so a
field called `Users` or `Channel` was read nowhere in a program with a
model struct of the same field name. The count is now by owner.

- **Owners (rows GR-F1, RN-owners; Go payload version 29).** The payload
  records the owner type the file's own syntax states for a store: a
  declared type, a composite literal (elided elements by their enclosing
  type), a conversion, and the fields and elements read from it. The link
  pass resolves that type through imports and struct declarations. A store
  counts for a field unless its owner is proven to be another struct type
  or a type outside the repository, the struct lacks a name selected on
  the same variable, the store's package cannot name the struct (it
  neither is nor imports its package), or the store is in a `_test.go`
  file and the read is not. A store of a literal that cannot be a router
  is not recorded.
- **What still counts for every struct.** Promoted fields, aliases, type
  parameters, type switch variables, local types, values of unstated type
  without a contradicting name, `FieldByName`, and an owner type with the
  same field names in the same order (its pointers convert to the
  field's struct).
- **Empty paths (row GM-R3).** `Handle("", h)` on a subrouter serves
  exactly the joined prefix. On a root router, or below a prefix that is
  empty or ends in `/`, it claims nothing: mux matches it only under
  `StrictSlash`, with a redirect, and then it still comes before later
  routes there. Checked against mux v1.7.3 and v1.8.1 with `StrictSlash`,
  `UseEncodedPath` and `SkipClean`. GM-C2's order applies.
- **Unread prefixes (row UP-1).** The routes below
  `PathPrefix(p).Subrouter()` with `p` no constant get an unknown-prefix
  entry whose hop names the `PathPrefix(p)` call. No full path is claimed.

Refusals added by T126 review 3:

- **Names a struct lacks.** The rule needs that no struct type of the
  repository embeds the struct (a promoted store selects names of the
  wrapper), and it counts the methods of its aliases, of types defined by it
  and of structs with the same fields as its own. The payload lists each
  file's embedded types (row RN-embeds).
- **Whole-struct stores.** `*x = v` and a positional composite literal store
  into every field of their type (row RN-stores, field name `*`). A store
  through a field, `*y.f = v` with `y` of no resolved type, counts when some
  struct type of the repository, a local or anonymous one included (row
  RN-inner), has a field `f` of the struct's type. A store through a type
  parameter counts for a struct when some package of the repository reaches
  both the generic code and the struct's package.
- **Files without imports.** A registration on a router field passes the
  gate whatever the file imports (row RG-field).
- **Not-found handlers.** They answer every path starting with the
  subrouter's prefix as a string, whether or not the subrouter has routes.
- **Order below an unread prefix.** GM-C2 applies there too, for each owner
  of a router field.

Stores that count, stated generally (T126 review 4; Go payload version 30):

- **Where a type can be written.** A store whose owner has no stated type
  counts for a struct when the store's package reaches a package that
  writes a type the struct converts to, and some package reaches both.
  Local and anonymous struct types with the same field names in the same
  order are such types (row RN-twins). An import path stands for every
  directory a module line or a `replace` gives it.
- **Generic code.** Its types are written where it is used. A store to `*x`
  counts there whenever `x` has no stated type and one package reaches
  both packages.
- **Fields of other modules' types.** A store to `*y.f` counts when no
  struct type of the repository declares `f`, or when a file gives a type
  of another module a type argument of the struct's kind (row RN-args), or
  when `y` comes from a call of another module's function, whose type
  arguments may be inferred.
- **Owners of one statement.** `s, o := &T{}, &T{}` declares two owners
  (row GR-F2); they were read as one.

`scripts/oracle/go_field_stores` compares generated programs with the real
routers.

One claim added: in a repository that never names `StrictSlash`, `/items`
and `/items/` are two routes, so `Handle("", h)` beside `Handle("/", h)`
keeps both paths (checked on both mux versions).

Not done: GR-F2's owner rules still refuse on any counted store; a
variable whose type comes from a function's result is an unstated owner.
