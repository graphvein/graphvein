# outbound-project fixture (ADR 0107)

The project link rows of the outbound HTTP claim contract
(`docs/contract/claims/outbound-http.md`) and the Go pass wired to the
identity layer: a project of two members. `shop` is a monorepo with two Go
services built by Compose (`orders` calls `inventory` directly, without a
gateway), an nginx gateway service and Kubernetes plain manifests;
`billing` is a second member. Test `TestOutboundProject`
(`internal/store`, SQLite and Postgres); goldens
`../outbound-project.calls.golden.json` (every call of `shop` with its
identity and links), `../outbound-project.undeclared.golden.json` and
`../outbound-project.declared.golden.json` (the project outcomes of each
scenario manifest).

| call (`shop/orders/main.go`) | rows | outcome |
|---|---|---|
| `Items` | SI-2, PL-L8 | linked to inventory's `GET /items/{id}` (SI-V1, SI-V4, 0.3) |
| `Health` | SI-1, PL-L8 | linked to inventory's `GET /health`, never to orders' own `GET /health` |
| `Prices` | SI-3, PL-L8 | linked through the environment default (SI-V3) |
| `Things` | SI-2, PL-R10 inside the endpoint | ambiguous between inventory's two tied routes |
| `Stock` | SI-5, PL-L8 | a Kubernetes `env` value naming Service `stock` (SI-V5, SI-V17, SI-V15) |
| `StockDirect` | SI-16, PL-L8 | a literal host naming Service `stock` (SI-V17) |
| `Charge` | SI-E2, PL-R16 | external system `api.stripe.com`, inferred |
| `Releases` | SI-E1, PL-R16 | external system `api.github.com`, a fact |
| `ThroughGateway` | SI-G4, PL-R15 | unplaced: the gateway's routing is not read |
| `Invoices` | SI-6, PL-R14 | unplaced; billing's `GET /invoices` is the suggested target, not linked |
| `Ledger` | SI-6, PL-R14 / SI-4 | unplaced without a declaration; with `declared.yaml` (`bases: [LEDGER_URL]`) linked to billing (PL-L3) |
| `Example` | SI-6 `placeholder_host` | a reserved documentation host (RFC 2606) |
| `Token` | SI-6 `value_withheld` | a secret-looking variable: its planted value appears in no record |

Inert names (restored by the test: a leading `_` and a trailing `_` are
dropped): `shop/_compose.yml` -> `shop/compose.yml`, `shop/k8s/_app.yaml_`
-> `shop/k8s/app.yaml`. Every value is synthetic; `planted-token-7781` is
the planted secret.
