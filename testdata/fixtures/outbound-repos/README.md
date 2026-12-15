# outbound-repos

Microservices in separate repositories (row PL-L8 across project members of
`docs/contract/claims/outbound-http.md` and `docs/extract/project-links.md`).
Each folder below is indexed as its own repository; the project manifests
under `scenarios/` name the members (the project folder is the fixture
root).

| scenario | members | deployment that names the members | rows |
|---|---|---|---|
| `project-compose.yaml` | `orders` (Python), `users` (Python) | the project-level `compose.yml`, outside every member | PL-L8 (`profile`: SI-2, `me`: SI-1), PL-R8 (`missing`), PL-R14 (`legacy`: a folder of no member; `own`: the caller's own member) |
| `sibling-compose.yaml` | `billing` (Go), `ledger` (Go) | `billing/compose.yml`, whose service `ledger` is built from `../ledger` | PL-L8 (`Entries`: SI-2) |
| `one-member.yaml` | `orders` | none read (one member: nothing to place across) | PL-R14 |

`legacy/` is no member of any scenario. Inert names: `_compose.yml` is
restored as `compose.yml` (the tests copy the fixture and drop the leading
`_`). The fixture holds no live ignore file and no secret.
