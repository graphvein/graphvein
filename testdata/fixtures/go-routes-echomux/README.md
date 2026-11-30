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
