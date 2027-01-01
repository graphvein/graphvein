# API descriptions and the server they belong to

Four small repositories for rows PL-L5 and PL-R17 of
docs/extract/project-links.md (`TestDescriptionsOfOtherServers`). Written by
hand; imports are syntax only and nothing needs installing.

- `user/`: a Go service whose routes Graphvein does not read (their methods
  and paths are set by a chain on a router of another package) with the
  description of its own API.
- `gateway/`: an Express server in front of it with the same methods and
  paths. No operation of `user` documents these routes.
- `articles/`: an Express server.
- `web/`: a web app without a server. Orval generates its client from a copy of
  the description of `articles`, and the app calls it. The description also
  names `GET /t212/cards`, which only `gateway` has: no link.

Every address starts with `/t212`, so the index of Graphvein's own repository
links no other fixture. `openapi.yaml.fixture` is restored to `openapi.yaml`
in the temporary copy.
