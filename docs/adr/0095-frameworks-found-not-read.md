# ADR 0095 - Frameworks found, not read: a counts-only notice

**Status:** Accepted (delegated review, 2026-11-30)

## Context

Graphvein reads routes from a closed list of frameworks (Express, FastAPI,
Axum, Go net/http, chi, gin, Next.js, Angular, Tauri) and models from a
closed list of ORMs. A repository built on any other framework (Hono,
Fastify, NestJS, Flask, Django, echo, gorilla/mux, fiber, gRPC, Mongoose,
...) showed **nothing**: no node, no edge and no warning
(docs/known-gaps.md). An empty API page then reads as "this repository has
no API", the confident wrong reading VISION principle 6 forbids. The
coverage priorities review (internal) asked whether an info diagnostic
"framework found, not modelled" with counts only is acceptable as a new
class; the developer approved it on 2026-11-26 (T084, the task record
(internal)).

## Options considered

**What proves the framework is there.**

- A. Declared dependencies in manifests. Chosen: a manifest is read
  without running code, and "declared" is a fact the manifest states.
- B. Imports in source files. Rejected for now: only npm package names map
  1:1 to the stored `external` import nodes; Go module and package paths,
  Python distribution and module names, and Cargo crate and path names do
  not, so counts would differ in meaning per ecosystem. Manifests only.
- C. Recognising registration calls (`app.get` on a Hono app, ...). That
  is reading the framework; it is the later work this notice stands in for.

**Which manifests.** `package.json` (dependencies and devDependencies),
`pyproject.toml`, `requirements*.txt`, `go.mod` (direct requires only) and
`Cargo.toml`. Peer and optional npm dependencies, `setup.py`/`setup.cfg`,
Pipfile, Maven and Gradle are not read (no reader reads them today, or a
library declares them for its users): the unknown branch, no claim.

**Where it is stored.**

- A. Server-side from the stored `package` nodes' `dependencies`.
  Rejected: `go.mod` nodes hold no requires, `requirements*.txt` has no
  node, and npm's list merges peer and optional dependencies.
- B. A new link-time pass: one `framework_not_read` info diagnostic per
  manifest plus the structured attribute `frameworks_not_read` on the
  manifest's `file` node. Chosen, the pattern of `go_routes_unread` and
  `go_route_forms_outside_contract` (ADR 0089, CR-38): people read the
  message, the server reads the attribute and never parses the message.
  A new diagnostic code and an open attribute are additive under contract
  v1 (`docs/contract/v1.md` "Versioning"), so `contract_version` stays 1;
  stored facts change, so the extractor version is `extractors-65`.

**Which answer serves it.**

- A. `GET /api/v0/unread` (the couldn't-read page). Rejected: the API
  page and the MCP overview tool do not read it (CR-39), and the page
  generates the OpenAPI document on every request.
- B. A field of `GET /api/v0/architecture`, the repository summary the
  Overview, the API page and the MCP `overview` tool already read.
  Chosen: `frameworks_not_read {known, reason, frameworks[]}`.

**Not known versus none.** An index older than `extractors-65`, an
external indexer's run or an unreadable version answers `known: false`
with a reason and an empty list, so "no line" is never read as "none
declared" when the pass did not run.

## Decision

- The closed tables are `docs/extract/frameworks-not-read.md`: manifest
  forms FN-M1..FN-M5 with the unknown FN-U, the framework table FN-F1..
  FN-F45 (package, label, area `http_routes`, `rpc` or `orm`), the read
  list (every package whose framework a reader reads, in whole or in part;
  disjoint from the table, `TestNotReadContract`) and the server rows
  FN-S1..FN-S5 with the default FN-SD.
- The UI shows one quiet line per framework, plain words and the number:
  "Hono found in 2 manifests, not read", with a tooltip naming the
  packages and manifests, what is not shown, and that a declared package
  may be unused. HTTP routes and RPC render in the Overview's Interfaces
  card and under the API page's "none found" line; ORM in the Data card.
  The two label styles (ADR 0078) read the same: the line has no id or
  confidence to reword.
- The MCP `overview` tool carries the field in `summary` and one unknown
  (`frameworks_not_read`, or `frameworks_not_read_unknown` when not
  known).

## Consequences

- docs/known-gaps.md no longer says unread frameworks "show nothing" for
  a framework the table lists: it is named, counts only. A framework that
  is not in the table, or declared only in a manifest form the pass does
  not read, still shows nothing.
- The table must follow the readers: a framework that becomes read moves
  to the read list in the same change, or the notice would contradict the
  routes shown (the disjointness test catches a package in both lists).
- The first index after upgrading re-parses every file (`extractors-65`).

## Known gaps

- No count of importing files (option B above); no proof that a declared
  framework is used, or used for routes.
- Monorepo catalogs, workspace protocol versions and lockfiles are not
  read; a framework reached only through another package is not named.
- (Closed by T096 B, 2026-11-29: the API page now shows the lines below
  its transport strips when some routes were found, memos' gRPC beside
  its net/http routes. Before, it asked only when every shown transport
  was "none found", and such a page showed the line on the Overview only.)

## Revision 1 (2026-12-02): areas `cli` and `mcp` (T104)

**Status of this revision:** Accepted (delegated review, 2026-12-04)

The closed area list gains `cli` (command-line frameworks) and `mcp` (MCP
server libraries), decided for T104 (ADR 0103 Revision 1, question Q14):
framework rows FN-F46..FN-F69 list only libraries no Graphvein reader
reads (oclif, cac, citty, meow, Clipanion, Python Fire, Cyclopts, docopt,
Cleo, urfave/cli, Kong, argh, StructOpt, bpaf, pico-args, lexopt; the
TypeScript FastMCP, mcp-framework, Mastra MCP, xmcp, mcp-use, mcp-golang,
go-mcp, rust-mcp-sdk). A library moves to the read list in the change
that reads it. The lines render in the Interfaces card and on the API page
with `http_routes` and `rpc`, worded "declared", never "used" (a CLI
library is often a build-script dependency). Row FN-S1 now needs a run of
`extractors-66` or later: an `extractors-65` run read three of the five
areas, so its empty `cli` list would read as "none declared".
