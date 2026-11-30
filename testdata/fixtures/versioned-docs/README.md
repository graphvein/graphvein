# Versioned documentation fixture (T096 D)

Synthetic JavaScript for the versioned documentation claim contract
(docs/extract/clients.md "Versioned documentation claim contract").
Test `TestVersionedDocs` (internal/index) checks that every row is
reached, which calls carry the `versioned_docs` attribute, that their
links carry the `versioned_docs` assumption with unchanged confidence,
and the golden `../versioned-docs.golden.json` (client_call nodes with
their `calls_route` edges and link assumptions). No fixture names need
restoring and there are no live ignore files. The route segment
`/t096-vd` is unique, so the fixture changes no other fixture's
candidates when Graphvein indexes its own repository. No two paths
differ only by letter case (case-insensitive file systems).

- `backend.ts`: Express `GET` and `POST /t096-vd/items`.
- Row VD-1 (and VD-L1 for the linked ones):
  `docs/versioned_docs/version-1.0.0/examples/list.js` (two linked calls),
  `docs/versioned_docs/version-1.0.0/examples/gone.js` (unmatched: the
  attribute, no link), `docs/versioned_docs/version-2.0.0-beta/list.js`.
- Row VD-U: `docs/docs/examples/list.js` (today's docs),
  `docs/blog_versioned_docs/...` (a plugin instance's folder),
  `docs/site/Versioned_Docs/...` and `docs/other/versioned_docs/Version-1.0.0/...`
  (case variants), `docs/version-1.0.0/...` (no `versioned_docs`
  parent), `docs/versioned_docs/version-/...` (empty version name),
  `docs/versioned_docs/list.js` (no version folder) and
  `docs/versioned_docs/version-3.0.0.js` (a file, not a folder).
