# answer-scope fixture

T124 (`docs/extract/documentation-scope.md`, ADR 0109; frameworks not
read rows FN-M6..FN-M8, FN-S6, FN-S7; MCP rows MC-46..MC-48). No file
uses an inert name.

- `api/`: an Express service (read) with `GET /flows/:id`,
  `DELETE /flows/:id`, `GET /health` and `GET /export`.
- `web/src/flows.js`: production callers of `GET /flows/:id` and
  `DELETE /flows/:id`.
- `docs/docs/api/` (row DS-1): documentation examples calling
  `DELETE /flows/:id`, `GET /health` (a top-level call) and `GET /export`
  (its only callers: in production scope it has no stored caller, with
  one documentation caller counted).
- `docs/docs/api/archive.js`: a documentation example calling an
  endpoint the API does not serve (unmatched): the hidden unlinked
  documentation call of `unresolved {file: "docs/"}` (review finding F7).
- `docs/server/` (row DS-P, review finding F4): an Express service in the
  docs folder that `docker-compose.yml` builds (service `docs`), serving
  `GET /documents/:id` and calling `GET /flows/:id` of `api`: production
  evidence, so its call stays production.
- `doc/tools/preview.js` (row DS-P): a preview server in a `doc` folder
  that no Compose file builds; it registers `GET /preview`, so its call
  (`GET /flows/7`, relative: unplaced server-side) stays production.
- `docs/worker/` (row DS-P, image builds): a worker in the docs folder
  that no Compose file builds and that registers no route;
  `scripts/build-images.sh` builds its image (`docker build`, row KS-20),
  so its call (`GET /flows/7`) stays production.
- `site/versioned_docs/version-1.0/api/` (rows DS-2 and VD-1): the
  versioned copy of the delete example in a Docusaurus site below the
  root.
- `website/docs/get-flow.js` (row DS-3): a documentation example calling
  `GET /flows/:id`.
- `shipping/` (Maven, FN-M6: Spring Web MVC), `kt/` (Gradle Kotlin DSL,
  FN-M7: Javalin; a version catalog reference makes it read in part, row
  FN-P) and `ratings/` (Composer, FN-M8: Symfony): services
  whose frameworks Graphvein does not read; `docker-compose.yml` builds
  `shipping` and `ratings`, so their components name the unread manifest
  (FN-S7).
