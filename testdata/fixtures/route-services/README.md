# route-services

A repository of several services for the rows of
`docs/contract/claims/route-services.md`, the documents per service and the
"try it" addresses per service. Every application has a `GET /health`.

- `cart`, `user`: a Compose service each, built from its own folder (RS-1).
- `apps/pay`, `apps/jobs`: two services sharing the build context `apps`,
  told apart by their Dockerfiles (RS-2).
- `reports`: two service names for one folder, so no service (RS-4).
- `legacy`: no service; the nearest manifest is `legacy/package.json`
  (RS-7). It holds two applications with `GET /health`: a conflict inside
  one folder's document.
- `tools`: no service and no manifest (RS-8).
