# Routers of the program that a test serves too (row GR-C6)

One program per framework (`gin`, `echo`, `chi`, `mux`, `std`), each with a
`_test.go` file that serves the router of `setupRouter()` on a test server.
`/x/factory`, `/x/own` (the router's own `Run` or `Start`, or a serving
call), `/x/passed` (a function that serves its handler), `/x/field`
(`srv.Handler = r`) and `/x/kept` (passed to unread code) keep production
paths; only `/x/stub` and `/x/stored` (a stub whose server is kept in a field)
are in test scope. `gate` serves `http.DefaultServeMux`,
a router mounted on a stub and one called from a handler: all production, or
without a path as before. `web/src/api.ts` calls each path once.
