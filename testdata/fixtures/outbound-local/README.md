# outbound-local fixture (ADR 0107)

Four FastAPI services run on one machine, no Compose and no containers
(rows SI-15 and SI-6 `local_port_not_unique` of
`docs/contract/claims/outbound-http.md`; listen ports LP-1, LP-2, LP-3 of
`docs/extract/service-identity.md`), golden `outbound-local.golden.json`
(`TestLocalFixture`).

| file | rows |
|---|---|
| `svc_a/main.py` | the calls: localhost and a private address on svc_b's port (SI-15), a code default (SI-15 under SI-V3), a port no program uses and a port two programs use (`local_port_not_unique`); `uvicorn.run(port=8001)` (LP-1) |
| `svc_b/main.py` | `uvicorn.run(port=int(os.getenv("PORT", "8002")))` (LP-1, the default of `PORT`) |
| `_Procfile` (restored as `Procfile`) | `uvicorn svc_c.main:app --port 8004` (LP-2) |
| `svc_d/_Dockerfile` (restored as `svc_d/Dockerfile`) | `EXPOSE 8004` and a uvicorn `CMD` (LP-3, LP-2) |
