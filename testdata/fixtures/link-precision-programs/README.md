# Link precision fixture: open routes of several programs

Row LF-4 of the client matcher (`docs/extract/clients.md`, "Link precision
rules"): a repository with a Go server (`cmd/shop`), a Go documentation
server (`cmd/docs`) and an Express program (`studio`), each with a route
path without a literal segment, and clients in three packages.
Three OpenAPI documents hold an operation only an open route takes: `web/openapi.yaml` names
`cmd/shop` by its other operation, `tests/openapi.yaml` names no program,
and `web/openapi-hosted.yaml` names it only under its own literal server.
`TestLinkPrecisionPrograms` (`internal/index`) checks every call and the
golden. The files with open routes have inert names (`.inert`), so that the
repository's own index does not read them; the test renames them.
