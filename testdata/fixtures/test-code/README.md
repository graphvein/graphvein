# test-code

Fixture of the claim contract `docs/contract/claims/test-code.md`: which files the
repository itself shows to be test code. `TestFixture` of
`internal/extract/testcode` compares them with `test-code.golden.json`.

- `web/`: lists of vitest (one kind of name, one that names more than tests, a
  wide one, one that a function gets), tests inside a production file, a folder of
  Playwright, `testkit`, a story, `*.e2e.ts` (one that starts a server and calls no
  runner stays production), `__e2e__`.
- `chat/`: `src/e2e` holds end-to-end encryption and stays production code.
- `api/`: `testMatch` of jest in `package.json`.
- `gate/`: Rust modules under `#[cfg(test)]`, one under `any(test, ...)`, and a
  module called `tests` that is none.
- `forge/`: Go packages that only tests import, one that the program imports, one
  that nothing imports.
- `site/`, `entry/`: entry points in folders called `stories`, `testing` and `e2e`:
  Next.js pages and routes, files that `package.json` and a Dockerfile name, a route
  that a program loads by a folder scan. One stub server of the tests beside them.
- `shop/`: a suite in a package of its own, whose scripts prepare its data.
- `ship/`: shell scripts whose names say test. One starts the product and one is run by
  the program: both stay production code.
- `twins/`: two Go modules of one name.

No file here is an ignore file or an ignored path.
