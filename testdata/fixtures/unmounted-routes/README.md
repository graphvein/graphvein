# unmounted-routes fixture

Row UP-27 of `docs/contract/claims/unknown-prefix-paths.md`: production routes
that nothing readable mounts, and tests that register the full path. A call of
that path is not said to reach test routes only, and the production route is
not said to have no caller (row UC-R4 of
`docs/contract/claims/uncalled-routes.md`).

- `main.go`: a gin engine kept in a map; `orders_test.go` has the full path.
- `api/server.js`: an Express router handed to a registry.
- `web/calls.ts`: the calls. `/api/health` is served by a test route alone.

No ignore files or renamed ignored paths are needed.
