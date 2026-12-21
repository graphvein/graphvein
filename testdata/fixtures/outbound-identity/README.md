# outbound-identity fixture (ADR 0107)

The service identity rows of the outbound HTTP claim contract
(`docs/contract/claims/outbound-http.md`) and the reading rows of
`docs/extract/service-identity.md`, in one robot-shop-shaped repository:
two Compose projects (`compose.yml`, and `compose.second.yml`, which
builds `payment` again without `user`), a project `.env`, a committed
`env_file`, a local `env_file` the test creates (never committed), an
absent `env_file` with a template, Dockerfiles, Kubernetes plain manifests
with an overlay variant, and a Helm chart. Golden
`testdata/fixtures/outbound-identity.golden.json`: the identity nodes and
the resolver's answer to each case of `internal/extract/identity`'s
`Cases` (one per row and refusal).

Every value is synthetic. The planted secrets (a password in a database
URL, token prefixes, secret-looking keys, a ConfigMap secret, a Kubernetes
Secret, a template secret, a local secret, the token segment of a webhook URL
(`NOTIFY_URL`, SEC-4 on a path segment: stored as `{redacted}`) and a URL with a
password under a key the key text rule withholds (`AUTH_URL`, SEC-6)) and
non-host values must appear
in no output (`AUTH_SERVICE_URL`, a plain service address under such a
key, is kept by SEC-7 and placed): the tests check the identity nodes, the answers, the index
stream and the stored index (SQLite and Postgres).

Compose files, Dockerfiles, dot files, manifests and the chart are stored
under inert names so that the repository's own index gains no facts from
this fixture; the tests copy the fixture to a temporary directory and
restore the real names (a leading `_` and a trailing `_` are dropped;
`_env*` and `_gitignore` become dot files; manifests keep a trailing `_`
because every YAML file is read for manifests):

| stored as | restored as | rows |
|---|---|---|
| `_compose.yml` | `compose.yml` | SI-1, SI-2, SI-8, SI-9, SI-10, SI-13, SI-12, SI-3, SI-G4, SI-E2, SI-6; CE-1, CE-2, CE-3 to CE-7, CE-13, CE-16, CE-18; SI-V7 (`jobs-a`, `jobs-b` share the context `jobs`), a nested folder (`api`, `api/admin`) |
| `_compose.second.yml` | `compose.second.yml` | a second project: `CART_URL` agrees, `ORDERS_URL` names another service (`identity_ambiguous`), `user` is not defined there |
| `_compose.broken.yml` | `compose.broken.yml` | a file Compose refuses (CE-U) |
| `_env` | `.env` | CE-2, CE-13, CE-14 (bare keys, interpolation, the image tag, a planted database URL) |
| `_gitignore` | `.gitignore` | ignores the local file `payment/payment.local.env` (SI-10, CE-19), which the tests create |
| `payment/payment.env` | (same) | SI-9; CE-8 to CE-11 (a bare key, interpolation, single and double quotes, `export`, an inline comment, planted secrets) |
| `payment/_Dockerfile` | `payment/Dockerfile` | SI-13, CE-17 (ENV of the final stage and the stage it builds from, the legacy `ENV K V` form, a substitution) |
| `ratings/_env.example` | `ratings/.env.example` | SI-12: the template of the absent `ratings/.env` (a planted template secret) |
| `geo/geo.env` | (same) | CE-18: an `env_file` of format `raw` (refused) |
| `web/_Dockerfile` | `web/Dockerfile` | SI-G4: a service built `FROM nginx` is a gateway |
| `jobs/a/_Dockerfile`, `jobs/b/_Dockerfile` | `jobs/a/Dockerfile`, `jobs/b/Dockerfile` | SI-V7 folders |
| `k8s/_app.yaml_` | `k8s/app.yaml` | SI-5; KS-1 to KS-14, KS-18, KS-U (Services, ConfigMaps, a Secret never opened, Deployments, `envFrom`, `configMapKeyRef`, `secretKeyRef`, `fieldRef`, `$(VAR)`, a port mismatch, a Service without a selector, an Ingress, an Istio object) |
| `k8s/overlays/prod/_payment.yaml_` | `k8s/overlays/prod/payment.yaml` | KS-15: a variant of `payment` that agrees on one variable and disagrees on another |
| `k8s/overlays/prod/_kustomization.yaml_` | `k8s/overlays/prod/kustomization.yaml` | KS-17 (not rendered) |
| `orders/_Procfile`, `orders/_env` | `orders/Procfile`, `orders/.env` | LP-2 (a uvicorn command), LP-5 (`PORT`) |
| `user/_package.json` | `user/package.json` | LP-2 (`http-server -p`), LP-U (a port from `$PORT`) |
| `_skaffold.yaml_`, `_build-images.sh`, `k8s/_images.yaml_` | `skaffold.yaml`, `build-images.sh`, `k8s/images.yaml` | KS-19 to KS-22: skaffold artifacts and build commands that build the images Kubernetes workloads run; `shopco/toolbox` is built from the repository root (KS-22: joins no folder) |
| `chart/_Chart.yaml`, `chart/templates/_deployment.yaml_` | `chart/Chart.yaml`, `chart/templates/deployment.yaml` | SI-11, KS-16 (`helm_not_evaluable`) |

The case of SI-D (a declared external base), SI-4 (declarations) and SI-7
(documentation examples) belong to the language and project passes, which
apply them before asking the identity pass; SI-G1 to SI-G3 come with the
gateway readers.
