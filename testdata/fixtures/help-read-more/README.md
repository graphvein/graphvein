# Help Graphvein read more fixture (ADR 0108)

Hand-written Go (chi v5, net/http) and TypeScript; no external corpus
source, nothing is installed or executed. The values in the environment
files are synthetic.

Inert names: `web/_env.production` and `web/_env.development` are the
environment files `web/.env.production` and `web/.env.development`; tests
copy the fixture to a temporary directory and restore the real names.

| File | Question it gives |
|---|---|
| `server/api.go` | route prefix: `r.Route(base, ...)` puts an unknown prefix before three routes; the calls in `web/calls.ts` imply `/api` |
| `web/calls.ts` | environment base: two calls build on `import.meta.env.VITE_HRM_API` |
| `web/api.ts` | client wrapper: `fetchData` forwards its first argument to `fetch`, called twice in `web/calls.ts` |
| `web/_env.production`, `web/_env.development` | environments section: `VITE_HRM_API` per environment, `PORT`, a URL with a password (hidden by SEC-2) and a token (not listed) |
| `static/web/app.min.js` | leave out folder: a bundle file name in `static/web/` |

`testdata/fixtures/help-read-more.golden.json` holds the routes' declared
paths and the calls' links after the route prefix and the environment base
are declared (`TestDeclaredPrefixesAndEnvBases`).
