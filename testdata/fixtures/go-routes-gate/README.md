# go-routes-gate fixture

The ServeMux gate cases of the T126 review fixes (row GR-C7, and GR-C3
for `a1hop`): one Go module per case, each serving a gin engine, a chi
router or a ServeMux behind a ServeMux pattern. `TestGoGateFixtures`
(internal/extract/routes) links every case on its own and lists the
paths it expects; the opt-in oracle (`scripts/oracle/go_routes/run.sh`,
`TestGoGateOracle`) builds each case with the real net/http and gin or
chi and dispatches every claimed path.

- `a1gin`, `a1chi`, `a1hop`: siblings that ServeMux's trailing-slash
  redirect reads (`/x` -> `/x/` when a pattern ending in `/`, `/{$}` or
  `/{x...}` may match `/x/` exactly), for a gin engine on the
  DefaultServeMux, a chi router on a `NewServeMux` and a ServeMux under
  `StripPrefix`.
- `a2dep`: the standard library patterns (`net/http/pprof`, `expvar`,
  `net/rpc`'s `HandleHTTP`) linked by a dependency (`dep/`, its own
  module), not by the module itself.
- `a3var`, `a3fn`, `a3pkgfn`, `a3arg`, `a3conv`: the DefaultServeMux or
  `http.HandleFunc` stored or passed as a value; the gate is opaque.
- `keep`: a direct sibling, one through a bound parameter and the
  DefaultServeMux in an `http.Server` literal; the gate stays readable.

Handlers answer with their tag in the `X-Route` header (`tag` for gin,
`mt` for net/http and chi); sibling tags contain `mux-`.
