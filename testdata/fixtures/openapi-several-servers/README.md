# Descriptions beside several servers

Row OA-R2 of docs/extract/openapi.md (`TestDescriptionsOfSeveralServers`).
Written by hand; nothing needs installing.

- `gateway/`: an Express server with the routes of the services behind it.
- `user/`: a Go service whose routes are not read (its router is a package
  outside), with its description and a Dockerfile that exposes a port. Its
  operations document nothing in `gateway`.
- `billing/`: the same without a manifest; the program is below `cmd/`.
- `shop/`: an Express server with its own description. `GET
  /t212s/users` is in the description and in `gateway`, but not in `shop`: the
  description documents only the route `shop` has.
- `web/`: a web app in a container with a copy of the gateway's description:
  no server of its own, so the operation documents the gateway's route.
- `docs/`: a description no program holds: linked as before.

Every address starts with `/t212s`, so the index of Graphvein's own repository
links no other fixture. `openapi.yaml.fixture` files are restored to
`openapi.yaml` in the temporary copy.
