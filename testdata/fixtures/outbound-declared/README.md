# outbound-declared fixture (T123)

Row SI-D4 of `docs/contract/claims/outbound-http.md`: a `clients.env_bases`
declaration whose value is an http(s) origin places a server-side call by
the origin's host and port, in every outbound pass (TypeScript server
side, Python, Go, Rust), and never by the call's path alone. Synthetic: five
small services on one machine, no containers. Every service but `notify`
serves `POST /events`; only `eventbus` serves `GET /events` and listens on
port 4005. Golden `outbound-declared.golden.json` (`TestDeclaredValueFixture`
in `internal/extract/outboundts`).

| file | rows |
|---|---|
| `_graphvein.yaml` (restored as `graphvein.yaml`) | the declarations |
| `_Procfile` (restored as `Procfile`) | `eventbus` listens on 4005 (LP-2) |
| `posts/index.js`, `moderation/index.js` | Express route files (OB-TS5): `EVENTS_API` declared `http://localhost:4005` links to `eventbus` only (SI-D4 over SI-15); `QUERY_URL` declared `/api` (a path places no server-side call: unplaced, `declared_env_base` named); `AUDIT_API` declared on a port no program listens on (`local_port_not_unique`); `PAY_API` declared a public host (an external system, inferred) |
| `query/main.py` | Python: `os.environ["EVENTS_API"]` declared `http://127.0.0.1:4005`, `GET /events` links to `eventbus` |
| `notify/main.go` | Go: `os.Getenv("EVENTS_API")` declared `http://localhost:4005/` |
| `audit/src/main.rs` | Rust: `std::env::var("EVENTS_API")` declared |
| `client/src/App.js` | browser code: `REACT_APP_API` declared `http://localhost:4000` keeps the released rule for browser calls (rows HR-22, HR-23: the origin's path part, `/`) |
