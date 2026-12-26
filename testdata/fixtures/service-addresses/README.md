# service-addresses

Services whose code no deployment file names (`billing`, `ledger`, `mail`),
and calls to them from TypeScript, Python, Go and Rust: row SI-D5 of
`docs/contract/claims/outbound-http.md`, rows RS-18 to RS-20 of
`docs/contract/claims/route-services.md`. The tests write `graphvein.yaml`
with and without `addresses`.

`_compose.yml` and `web/_Dockerfile` are renamed to `compose.yml` and
`web/Dockerfile` in the test's copy.

- `billing/` has no Compose service; `billing/admin/` is a folder of its own
  when a declaration names it.
- `mail` is a Compose service without a build folder, `ledger` a Kubernetes
  Service whose image nothing in the repository builds.
- `cart` is a Compose service with a build folder: its address is taken.
- `web` is an nginx gateway that forwards `/billing/` to `billing`.
