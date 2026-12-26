# Go calls fixture

Cases of the call rows GS-T1 to GS-C4 of `docs/lang/go-structure.md`, one
function per form of `docs/lang/go-calls-audit.md`. The code is our own and
compiles (`go vet ./...`) for every system, with and without the tag
`tagged`, except the folder `broken`, which holds two packages on purpose.
`TestGoCallsOracle` compares every claimed call with `go/types`; the calls a
case refuses are listed in that test. The golden is
`testdata/fixtures/go-calls.golden.json`.

`other` is a second module that `go.mod` replaces with this folder.
