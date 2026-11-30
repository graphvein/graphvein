# frameworks-not-read fixture

T084 (ADR 0095, `docs/extract/frameworks-not-read.md`). Manifests only; no
source file imports anything. Each directory reaches rows of the claim
table:

- `api/package.json` (FN-M1): `hono` in dependencies, `mongoose` in
  devDependencies, `fastify` only in peerDependencies (FN-U: not read),
  `express` (read, excluded).
- `web/package.json` (FN-M1): `hono` again (a second manifest), and
  `next` (read).
- `svc/go.mod` (FN-M4): Fiber v2 and gRPC required directly, httprouter
  only `// indirect` (not read), gin (read).
- `py/pyproject.toml` (FN-M2): Flask in `[project].dependencies`,
  `DjangoRestFramework` in an optional list (PEP 503 normalisation),
  peewee in a Poetry group; `py/requirements-dev.txt` (FN-M3): `Sanic`,
  an `-r` include and a URL line (skipped).
- `rs/Cargo.toml` (FN-M5): a renamed `actix-web`, `tonic` under a target,
  `axum` (read).
- `lib/package.json`: declares nothing of the table (no record).
- `broken/package.json`: invalid JSON (FN-U: nothing from this pass).
- `tests/fixture/package.json`: `koa`, a manifest the default test rules
  classify as test (the server leaves it out under `scope=production`).

No file uses an inert name: none of these names is ignored.
