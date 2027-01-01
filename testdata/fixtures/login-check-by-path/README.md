# login-check-by-path

Fixture of row LC-53 of `docs/contract/claims/login-checks.md`: one route that two
mounts or two calls of a function lead to, one of them behind a login check. The
paths below `seen` need a login, those below `none` don't. `TestLoginByPath` reads
the state of each path.
