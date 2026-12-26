# Go modules fixture

One folder per row of the table "Modules of one repository" in
`docs/lang/go-calls-audit.md`: programs that call into another module of the
repository, which the go command builds from its folder or from a published
version. `TestGoCallsModules` asks the go command (`go list`, without network)
which folder each program uses and compares every stored call with `go/types`.
The rows on build files and `vendor` are tested in
`internal/lang/golang/modulecopies_test.go`: their settings hold for a whole
repository. The golden is `testdata/fixtures/go-modules.golden.json`.
