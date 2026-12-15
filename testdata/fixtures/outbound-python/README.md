# outbound-python fixture (ADR 0107)

Python outbound calls (rows OB-A, OB-E, OB-PY, OB-U of
`docs/contract/claims/outbound-http.md`) placed by the identity rows (SI)
in one Compose project of three FastAPI services, golden
`outbound-python.golden.json` (`TestPythonFixture`).

| file | rows |
|---|---|
| `_compose.yml` (restored as `compose.yml`) | the project: `orders` with `environment` values naming `catalog`, `billing` and a public host, a published port `8001:8000`; `catalog`, `billing` with `expose` |
| `orders/app.py` | OB-PY1 to OB-PY6, OB-A1 to OB-A9, OB-E1, OB-E2; SI-1, SI-2, SI-3, SI-14, SI-E1, SI-E2, SI-6 (`localhost_in_container`, `placeholder_host`, `host_not_a_service` with a suggested target, `base_not_read`); a rebound session (OB-U); an in-process `httpx.AsyncClient` with an ASGI transport (no call: the reserved in-process test client family); LP-1 (`uvicorn.run`) |
| `catalog/main.py`, `billing/main.py` | the routes the calls link to (`GET /health` on both services) |
| `tools/requests.py`, `tools/use.py` | a local module named `requests` shadows the library (OB-U) |
| `docs/examples/client.py` | SI-7: an environment base and a localhost origin linked by the in-repository rules; a placeholder host in documentation |

`webhook` in `orders/app.py` posts to a webhook URL whose path carries a
planted token: the token segment is stored and shown as `{redacted}`
(SEC-4 on a path segment), the host stays (an external system); the test
checks the token reaches no record.

The fixture holds no live ignore file.
