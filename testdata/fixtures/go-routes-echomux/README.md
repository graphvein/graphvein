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
receivers) and the `Handle("", h)` routes (an empty path, GM-P1). The
oracle serves both root routers through its `Dump` hook.
