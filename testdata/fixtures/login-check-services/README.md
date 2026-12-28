# login-check-services

Fixture of the login checks that ask another service (rows LC-29 to LC-41 of
`docs/contract/claims/login-checks.md`). The first part of a route's path says
what a request without a login gets: `/seen/...`, `/none/...` or
`/unknown/...`. `TestLoginAcrossServices` compares each answer of the API with
its path, and the cause of each unknown one with the table in the test.

- `gateway/` (FastAPI): one route per form: httpx, requests and aiohttp, an
  answer that is tested, thrown or handed on, a failed call, a login of its own,
  caches, a chain of two services and a loop.
- `web/` (Express), `edge/` (Go): the same for fetch, axios and `net/http`.
- `users/`, `auth/`: the routes that are asked.
- `orders/`, `stock/`: what stands behind the gateway. `orders` publishes a port,
  `stock` one that a variable sets, `users` and `auth` none.
- `worker/`: a script that calls `orders` and is no route.

No file here is an ignore file or an ignored path.
