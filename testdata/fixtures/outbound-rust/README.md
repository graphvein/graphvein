# outbound-rust fixture (ADR 0107)

Rust outbound HTTP calls, one or more per row of the Rust table of the
outbound HTTP claim contract (`docs/contract/claims/outbound-http.md`,
section "Rust clients (OB-RS)"). The golden is `../outbound-rust.golden.json`
(`TestOutboundRustGoldenAndReplay` in `internal/index`). Two Rust services
built by Compose: `caller` calls `inventory` (an axum server). Inert name,
restored by the test: `_compose.yml` -> `compose.yml`. Every value is
synthetic.

| function (`caller/src/`) | rows | outcome |
|---|---|---|
| `clients.rs` `Inventory::orders` | OB-RS2, OB-A7, SI-6 | a base read from a struct field: unplaced |
| `Inventory::item` | OB-RS2 (a field typed `reqwest::Client`), OB-RS5, OB-E4, SI-2, PL-L8 | linked to inventory's `GET /items/{id}` |
| `releases` | OB-RS1, OB-RS5 (a constant), OB-A1, SI-E1 | external system `api.github.com` |
| `status` | OB-RS1 (blocking), OB-RS6, SI-E1 | `Url::join` on a literal base: `status.rust-lang.org` `/api/v2/summary.json` |
| `health` | OB-RS3, OB-A1, SI-1, PL-L8 | linked to `GET /health` |
| `charge` | OB-RS3 (an agent), OB-RS5, OB-A3, SI-6 | a host no service names: unplaced |
| `create` | OB-RS4, SI-1, PL-L8 | a hyper request: linked to `POST /items` |
| `forward` | OB-RS4, OB-U | a URI that is not a literal: not read |
| `charges` | OB-RS2, OB-A9, SI-V19 | one alternative per arm: external `api.stripe.com` and inventory |
| `remove` | OB-RS2 (a stored builder), OB-A4, SI-2 | linked to `DELETE`: no such route, unmatched |
| `unsent` | OB-U | a builder never sent; a receiver no row proves |
| `services.rs` `build_info` | OB-E4 (`env!`), OB-A4; OB-RS5 (`concat!`), SI-1, PL-L8 | an environment base: unplaced; a literal concatenation linked to `GET /health` |
| `dots` | OB-RS1, OB-RS3 | reqwest removes dot segments (linked to `GET /health`); ureq sends them: dynamic |
| `double_slash` | OB-RS5 | `//users` kept as sent: unmatched |
| `debug_format` | OB-RS5, OB-A6 | a format spec: dynamic |
| `planted` | SI-6 `value_withheld`, OB-E4 | credentials masked; a secret-looking variable's default withheld |
| `ledger` | OB-RS2 (a builder-built client), OB-RS6, OB-A4, SI-E2 | an environment base joined to a rooted reference |

`tools` declares no reqwest dependency: its `reqwest::get` is no call
(the module resolver does not prove the crate).

Planted values (`hunter2-planted`, `s3cr3t-planted`) must never appear in a
record.
