# outbound-typescript fixture (ADR 0107 plan step 9)

Server-side TypeScript and JavaScript calls (rows OB-TS1 to OB-TS5, OB-E5
and OB-A of `docs/contract/claims/outbound-http.md`) placed by the identity
rows (SI) in one Compose project of Node.js services, golden
`outbound-typescript.golden.json` (`TestTypeScriptFixture`).

| file | rows |
|---|---|
| `_compose.yml` (restored as `compose.yml`) | the project: `orders` with `environment` values naming `users` and a public host, a committed `env_file`; `users`, `inventory` with `expose`; `legacy`; `cart` with `USERS_URL`; `web` |
| `orders.env` | the env file of `orders` (SI-9) with a planted secret |
| `orders/src/clients.ts` | a file that registers a route (side `route_file`): axios, fetch, got, ky, undici and node-fetch calls; SI-1, SI-2, SI-3, SI-9, SI-E1, SI-E2, SI-6 (`env_value_not_found` with a suggested target, `placeholder_host`, `relative_url_without_base`, `base_not_read`), OB-A9 (one of two), got's refused leading slash, a planted credential default |
| `users/src/server.js`, `inventory/server.js`, `orders/src/server.ts` | the routes the calls link to (`GET /health` on users and orders) |
| `orders/src/lib/reports.ts`, `orders/src/cli.ts` | side `import_graph`: a module only the route file's value imports load, and the Node.js entry `orders/package.json`'s `bin` names |
| `orders/src/lib/shapes.ts`, `orders/src/lib/shared.ts`, `orders/src/widget.tsx` | not server-side: reached only through `import type`, and loaded by the browser root `widget.tsx` too |
| `cart/server.js` | npm request (OB-TS6): a composed authority with an environment host and a code default (OB-A5, SI-3), `request.defaults` with an environment `baseUrl` (SI-2), the options form with a literal host (SI-1), a host binding written again (not read) |
| `billing/server.js` | a route of no Compose service: only a suggested target |
| `legacy/index.js` | ky with a major-1 range: its base options are not read |
| `web/app/actions.ts`, `web/app/api/proxy/route.ts` | side `use_server` and `route_file` in a Next.js package |
| `web/src/api.ts` | browser code: the client call rows, unchanged |

The fixture holds no live ignore file.
