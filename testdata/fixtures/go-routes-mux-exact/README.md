# go-routes-mux-exact fixture

Row GM-C2 of the Go route claim contract (`docs/extract/routes.md`) in a
repository where no file names `StrictSlash`: a path with and one without a
trailing slash are two routes of gorilla/mux. The other mux fixtures live in
`go-routes-echomux`, which uses `StrictSlash`. `TestGoMuxExactGolden` checks
the routes and `scripts/oracle/go_echomux/run.sh` runs them on mux v1.7.3 and
v1.8.1.
