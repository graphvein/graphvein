# outbound-images-root fixture (T123 review fixes)

The outbound-images services (synthetic: no text of any repository) with
the build forms that must not join an image to a folder holding other
services (rows KS-19, KS-20 and KS-22 of `docs/extract/service-identity.md`):

- `skaffold.yaml` builds `shopco/hub` and `shopco/reviews` from their
  folders (joined);
- `build.sh` builds `shopco/orders` with `docker build -f
  orders/Dockerfile .` (refused: the context is the repository root, and
  the Dockerfile is not in its top folder). Before the fix this joined
  the whole repository to the orders workload, so the admin call to
  `orders-svc` linked to the admin route;
- `deploy/Makefile` sets `.ONESHELL`, so its recipe's `cd ../search`
  moves the next line: `shopco/search` is built from `search` (joined;
  read one shell per line it would be built from `deploy`).

`admin/server.js` serves `POST /replay` and calls `/replay` on the orders,
reviews and search Services; none of them serves `/replay`, so no call
links to the admin route (orders: unplaced; reviews and search: placed,
no route). The skaffold `context: .` form is checked in
`internal/extract/identity` (`TestImageBuildFolders`). Golden `outbound-images-root.golden.json`
(`TestImageJoinRootFixture` in `internal/extract/outboundts`).

Inert names (restored by dropping a leading and a trailing `_`):
`_compose.yml`, `_skaffold.yaml_`, `_build.sh`, `deploy/_Makefile`,
`deploy/k8s/_*.yaml_`.
