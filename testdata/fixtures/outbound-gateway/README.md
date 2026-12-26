# outbound-gateway fixture (ADR 0107)

Calls through three gateways and a Kubernetes Ingress of one Compose project (rows SI-G1 to SI-G4
of the outbound HTTP claim contract, `docs/contract/claims/outbound-http.md`):
an nginx gateway `edge` (its `nginx.conf` mounted), a Traefik gateway
`proxy` (Docker provider, router labels on the services) and an Envoy
gateway `mesh` (a template rendered by an `envsubst` step of its
Dockerfile's entrypoint, values from `.env`), in front of two Go services
`catalog` and `billing`. Test `TestOutboundGatewayGolden`
(`internal/index`); golden `../outbound-gateway.golden.json` (the Go and
Python calls, the `gateway_routes` records and the `calls_route` links).

Inert names, restored by the test: `_compose.yml` -> `compose.yml`,
`_env` -> `.env`, `mesh/_Dockerfile` -> `mesh/Dockerfile`,
`k8s/_app.yaml_` -> `k8s/app.yaml` (a Deployment, a Service and two
Ingress objects).

| call | rows | outcome |
|---|---|---|
| `orders` `ViaNginx` | SI-2, SI-G1 (NG-2, NG-11), SI-1 | linked to catalog's `GET /items/{id}` with `/items/42` |
| `orders` `NginxUpstream` | SI-G1 (NG-15) | linked to billing's `GET /invoices` through an upstream group of one service |
| `orders` `NginxStatic` | SI-G4 | unplaced: nginx serves `/index.html` itself |
| `orders` `NginxRewrite` | SI-G4 (NG-13) | unplaced: a rewrite in the matched location |
| `orders` `Chain` | SI-G1, SI-G3 | linked through nginx and then Envoy (every hop read; the sets of both hops) |
| `orders` `ViaCaddy` | SI-G1, SI-G4 | unplaced: nginx forwards to a Caddy gateway, whose routing no audit reads (a chain is read only when every hop is) |
| `orders` `ViaTraefik` | SI-G2 (TR-2, TR-15) | linked through router `shop` and its stripPrefix middleware |
| `orders` `TraefikRegex` | SI-G4 (TR-3) | unplaced: a `PathRegexp` router may take the path |
| `orders` `ViaEnvoy` | SI-G3 (EV-3, EV-11, EV-16), SI-V20 | linked; the cluster's address comes from the rendered template |
| `orders` `EnvoyRedirect` | SI-G4 (EV-13) | unplaced: Envoy answers with a redirect |
| `orders` `ViaIngress` | SI-G5, SI-16 | linked to catalog's `GET /api/items/{id}`: Ingress `shop`'s Prefix path `/api`, Service `catalog`, its Deployment's image built by Compose from `catalog` |
| `orders` `IngressImpl` | SI-G4 | unplaced: `pathType: ImplementationSpecific` |
| `orders` `IngressRewrite` | SI-G4 | unplaced: a controller's `rewrite-target` annotation |
| `orders` `BehindLogin`, `BehindCheck` | SI-G1 (NG-19), SI-V22 | linked, assuming the request passes the login check of the location |
| `orders` `CheckChooses` | SI-G4 (NG-14) | unplaced: the login check's answer names the upstream |
| `worker` `fetch_item` | SI-2, SI-G1 | the Python pass follows the same hop |

The planted value of `GW_TOKEN` (`.env`, used in a header of the Envoy
template) is withheld by the secret classifier and appears in no record.
