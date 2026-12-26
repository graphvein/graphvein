# Routes behind a base path from configuration (T150)

Hand-written Go (gorilla/mux, net/http, chi v5, gin v1, echo v4) and TypeScript;
no external source, nothing is installed. The Go packages also compile: the
opt-in harness `scripts/oracle/base_path` runs them with the real routers. No
inert-name mapping is needed.

- `shop/shop.go`: patterns behind a value (row UP-12) on gorilla/mux and
  net/http, a subrouter and a `StripPrefix` hop behind a value and a known path
  (UP-1, UP-2), and the forms no row reads (`Refused`).
- `api/api.go`: the same on chi, gin and echo; `/invoices/all` is registered with
  and without the value, as two routes.
- `portal/portal.go`: routers served behind `http.StripPrefix(X, r)` and behind
  the project's own `stripPrefix(X, r)` (UP-23); a function that does something
  else (UP-4); a constant prefix (a full path, GR-C6).
- `cmd/server` and `cmd/jobs`: two programs; `web/web.go` embeds the pages and is
  part of the server's build only.
- `cases/cases.go`: one server for each case of the review: two prefixes stripped,
  a value above another, a name with two values, a secret, an earlier route with
  an unread path (GM-C2, GR-V12), a router served where no rule reads it (GR-C4),
  one value in front of two routers, a router in a list of an unnamed type and a
  pair written by an unnamed literal (GR-F1).
- `web/src/outside.ts` and `web/_env.example` (the test copies it as
  `.env.example`): bases that are no value of the server.
- `web/src/api.ts`: calls below `VITE_BASE_PATH` (row UP-24), with their refusals.
- `docs-site/src/status.ts`: a page no program builds in: no link.

`base-path-setting.golden.json` holds the routes, calls and links
(`internal/index`, `TestBasePathSetting`).
