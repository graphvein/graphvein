# go-routes-echomux fixture

Task T098 (ADR 0101): echo v4 (`echoapp`) and gorilla/mux (`muxapp`)
route registrations for the GE-* and GM-* rows of the Go route claim
contract (`docs/extract/routes.md`), with the D forms those rows count.
The packages are never built: the indexer reads them as syntax, and the
`go.mod` pins the verified router versions.

Task T108 (review fixes of T098) adds `echoapp/more.go` (echo `Pre`
middleware, row GE-C3, and registrations GE-C2 counts although they claim
nothing), `muxapp/more.go` (earlier routes GM-C2 counts although they
claim nothing, and overlapping methods) and `muxapp/unrun.go` (variable
regexps mux panics on or cannot compile; the oracle does not copy it).

Task T126 (ADR 0101 Revision 2) adds `muxfields/`: routers held
in struct fields (rows GR-F1-GR-F3), registered on in a file that imports
no router package (`users.go`, payload row RG-field). `Server`'s fields
have one writer each (GR-F1); `Routes` is written on two owner objects,
in `Init` (under the `/sub` subrouter of the root router) and in
`InitLocal` (on the local router), and its methods' registrations compose
under each owner's router (GR-F2); `Init`'s `/api/v4/{anything:.*}`
catch-all comes after the `/api/v4` subrouter is made, and
`InitUserMore`'s `/{anything:.*}` after `InitUser`'s calls, so neither
shadows those routes, while `/stats` after the catch-all is
`route_shadowed` (GM-C2's call order). Refused: `Plugin.R` (two writes on
receivers). The
oracle serves both root routers through its `Dump` hook.

T126 (ADR 0101 Revision 4) adds `muxempty/` (row GM-R3: empty paths
served at a subrouter's prefix, those mux never matches, and the entries
below a prefix the code does not fix, row UP-1) and `muxowners/` (row
GR-F1's owners of field stores): the first six routers keep their paths
although `stores.go`, `apart/` and `owners_test.go` store into fields of
the same names; the last six are refused, because the store may be into
the field read (a promoted field, an alias, a type switch, a converted
twin type, a type parameter, another package). The oracle serves both.

T126 review 3 adds `muxthird/`. Refused: router fields stored into through
a wrapper that embeds the struct, a twin type with methods, a positional
literal, `*x = v` (also through a field or a local type), an empty path under `StrictSlash`, and the paths a not-found
handler answers. `Plain` keeps its path although `plain()` stores whole
values of other types. `bare.go` imports no package (row RG-field) and
registers below a prefix that is not read (GM-C2 there). `muxgeneric/` is
refused too: a generic function of a package that imports nothing stores
into the struct. The oracle serves all of it.
