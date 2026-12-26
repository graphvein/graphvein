# go-routes-modules fixture

Row GR-P3 of the Go route claim contract (`docs/extract/routes.md`): a
gorilla/mux server whose subrouter prefix and one path are constants of
another module of the repository. `work`: one `go.work` uses both modules.
`repl`: the server's `go.mod` replaces the other module by its directory.
`req`: only a required version, so the prefix rests on assumption GR-V10
and the `r.HandleFunc(paths.Health, h)` path is not read. `away`: the
replace leads to another directory, so nothing is read from `shared`.
`tags`: the constants have one declaration per build constraint, read only
where all agree. `library`: a library's own `replace` does not count for the
program that builds it, whose `go.mod` replaces the module by another copy.
`TestGoModulesGolden` checks the routes. The packages are never built.
