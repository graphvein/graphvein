# ADR 0109 - Documentation scope

**Status:** Accepted (delegated review, 2026-12-21)
**Date:** 2026-12-20

## Context

ADR 0021 classified test code and left documentation examples in
production scope on purpose ("production scope means path classification,
not proof of deployment"). The v0.4.1 head-to-head showed the cost: on
langflow, 43 of Graphvein's 54 false items were Python `requests` and
JavaScript `fetch` snippets under `docs/` (the Docusaurus docs and their
`versioned_docs` copies) returned as production callers of a route. The
links themselves were judged correct as documentation links (the 372
langflow documentation links); what was wrong was calling them production
callers, with no mark on the row.

## Options considered

- Drop calls in documentation folders at scan or link time: loses correct
  links and the "how is this API used" answer; rejected.
- Classify at query time only, from the file path: every view and tool
  would repeat the rule and the stored call would carry no mark; the
  views' existing scope filter (`scope` attribute absent is production)
  would not see it.
- Label at link time with the existing `scope` attribute, value
  `documentation`, after every linker matched the call as a production
  call; answers filter on the attribute: chosen.
- Treat documentation calls like test calls in matching (ignore scope):
  would change which route a documentation example links to; rejected, the
  examples call the production API.

## Decision

`internal/testscope.ClassifyDocs(path, Rules)` is the pure documentation
classifier: built-in folders (a root `docs/` or `doc/`, a Docusaurus
`versioned_docs/version-<name>/` at any depth, `website/docs/` and
`website/versioned_docs/` at the root), `docs.include` patterns, and
`docs.exclude` patterns that win over both, in the `tests` pattern syntax.
Test scope wins: a call test scope labels stays test.

At link time, after every linker, a `client_call` or `ipc_call` node in a
documentation file gets `scope: "documentation"`. Matching, links,
statuses, matches, candidates and confidences are unchanged; routes and
other nodes are not labelled.

Answers: the API view's `scope` takes `with_documentation` (production
with the examples switched back on, the API page's "Include docs
examples", remembered in the address like "Include tests") and
`documentation` (the examples alone); production keeps
only calls without a scope attribute, as it already did, so documentation
calls leave production counts, callers and never-called counts, and every
production answer states what it left out (`documentation_left_out`,
`documentation_caller_count`, `documentation_callers`) and how to see it.
The MCP `callers` and `impact` tools leave documentation results out of
production answers with a count, include and mark them in
`with_documentation` and `all`, and list them alone in `documentation`.
Test scope behaviour is unchanged.

`graphvein.yaml` gains `docs.include` and `docs.exclude` (a public
interface): index inputs recorded only when set, like the declarations of
ADR 0108.

Aggregate extractor version extractors-70 (link output only: no cached
payload, identity, span, hash, store schema or contract version changes).

## Consequences

Production answers stop presenting documentation examples as production
callers, without losing a link. Routes whose only stored callers are
documentation examples count as without a stored caller in production
scope, with the count of documentation callers next to them. Configuration
edits relink without reparsing.

## Known gaps

- A documentation folder outside the built-in forms is production until
  `docs.include` names it; a root `docs/` holding production code needs
  `docs.exclude`.
- Routes in documentation folders (a docs site's own API) stay in the
  production endpoint list.
- The architecture view's default scope still counts documentation calls
  in component kinds and links.
- Documentation examples in other forms (Markdown code blocks, notebooks)
  are not read at all.

See [documentation scope](../extract/documentation-scope.md) and
[test scope](../extract/test-scope.md).

## Review fixes (2026-12-20, T124)

**Status:** Accepted (delegated review, 2026-12-21)

An independent review of T124 found that a production service kept in a
root `docs/` folder had its calls labelled documentation (finding F4),
although the index already held the evidence that it is a service.

- Row DS-P: a call in a documentation folder is not labelled when the
  index holds production evidence for it: the file lies in a Compose
  service's build folder (a Kubernetes workload's folder is the folder of
  the Compose service that builds its image), in the folder of a file that
  registers a route outside test scope, or in the folder of a server entry
  in code (a code listener such as `uvicorn.run`); or an outbound pass
  decided the call runs in a server (attribute `server_side`). The
  repository root is never evidence, and command, Dockerfile and `.env`
  listeners are not (a docs site's dev server is one). The MCP walk scope
  and the CLI `callers` and `impact` labels apply the same rule to the
  nodes they classify by path. The evidence wins over `docs.include` as
  well (precision-safe default; a declaration that overrides it would be a
  configuration change).
- The documentation scope of the API view lists only the endpoints some
  documentation example calls; an endpoint no example calls is not counted
  without a stored caller in that scope.

The first known gap below is narrowed: a root `docs/` holding a service
that Compose builds or that registers routes keeps its calls production
without configuration; a service the index holds no evidence for still
needs `docs.exclude`.
