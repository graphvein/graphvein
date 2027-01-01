# A server whose routes lie in other packages

Row OA-R2 of docs/extract/openapi.md (`TestDescriptionsOfServerPackages`). Written
by hand; nothing needs installing.

- `apps/api/`: an Express server whose manifest names `packages/users`, which names
  `packages/orders`: its description links to the routes of all three.
- `apps/gateway/`: another server with the paths of `apps/stock`, whose manifest
  does not name it: the description of `apps/stock` links to its own route only.
- `spring/app/`: a Spring application with its controller in the module `spring/web`.
