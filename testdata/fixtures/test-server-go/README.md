# Test server fixture (Go)

Routers a `net/http/httptest` server serves (contract row GR-C6), in files
whose names do not say that they are test code. `internal/testutil` holds a
stub of the backend with a catch-all `/api/`: no production call may reach it,
and a call it matches is matched as if the stub were absent.
`internal/testutil/held.go` keeps the server in a variable, writes it as a
literal, and passes a router a private function makes; `far.go` does so from
another file. `cmd/app` serves the production routers; one of them is also
served by a test server in the same function, one is made by a factory that a
test helper calls, and one by a private function a test server uses too: all
stay production. `web/src/api.ts` has one call per case.
