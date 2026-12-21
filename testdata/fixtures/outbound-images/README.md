# outbound-images fixture (T123)

Rows KS-6 and KS-19 to KS-21 of `docs/extract/service-identity.md` (the
image to folder join, SI-V17 naming its source) at index level, in the
shape of a small public microservice demo (synthetic: no text of any
repository). Four Express services each serve `POST /events`; only `hub`
serves `GET /events`. The Compose file only runs images (no `build`, so no
service has a folder); the Kubernetes workloads run images that
`skaffold.yaml` (orders, reviews, hub) and `release.sh` (search) build.
Golden `outbound-images.golden.json` (`TestImageJoinFixture` in
`internal/extract/outboundts`): every server-side call is placed by row
SI-5 and links only to its endpoint's route.

Inert names (restored by dropping a leading and a trailing `_`):
`_compose.yml`, `_skaffold.yaml_`, `_release.sh`, `deploy/k8s/_*.yaml_`.
