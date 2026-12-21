# Documentation scope

T124, [ADR 0109](../adr/0109-documentation-scope.md). Documentation
examples are their own scope, beside [test scope](test-scope.md): the
request snippets of a documentation site (Python `requests` and JavaScript
`fetch` examples in Docusaurus, MkDocs or Sphinx docs, and the versioned
copies of those docs) show how the API is used; they are not production
callers. `internal/testscope.ClassifyDocs` is the pure classifier,
`testscope.DocRows` the row list (`TestDocContract` keeps the code, this
table and the fixtures 1:1). Paths are repository-relative,
case-sensitive and use forward slashes.

## Classification

| Row | Form | Claim | Refusal / default |
|---|---|---|---|
| DS-1 | a path whose first segment is the directory `docs` or `doc` (the default docs root of Docusaurus and MkDocs, and the common Sphinx roots) | documentation | a file named `docs` or `doc` at the root |
| DS-2 | a path with a directory segment `versioned_docs` followed directly by a directory `version-<name>` (`<name>` not empty), at any depth: Docusaurus's versioned docs copy, the path form of row VD-1 ([clients](clients.md)) | documentation | the forms of row VD-U |
| DS-3 | a path whose first two segments are the directories `website/docs` or `website/versioned_docs` (Docusaurus's classic site folder) | documentation | |
| DS-4 | a path a `docs.include` pattern of `graphvein.yaml` matches | documentation | |
| DS-X | a path a `docs.exclude` pattern matches | not documentation: wins over DS-1..DS-4 | |
| DS-T | a node test scope labels (`scope: test`, [test scope](test-scope.md)) | stays test: test wins | |
| DS-P | a node in a DS-1..DS-4 file the index holds production evidence for: the file lies in the folder of a Compose service (its build folder; a Kubernetes workload's folder is the folder of the Compose service that builds its image, row KS-6), in the folder of a read image build (a skaffold.yaml artifact or a docker build command of a committed shell script or Makefile recipe, rows KS-19 and KS-20 of the service identity contract; an unread build names no folder), in the folder of a file that registers a route outside test scope, or in the folder of a server entry in code (a code listener, row LP-1), or the node is a call an outbound pass decided runs in a server (attribute `server_side`, row OB-TS5) | production: no attribute (the evidence wins over DS-1..DS-4) | the repository root is never evidence (it holds every documentation folder); command, Dockerfile and `.env` listeners are not evidence (a docs site's dev server is one) |
| DS-U | anything else | production: no attribute | |
| DS-L1 | a `client_call` or `ipc_call` node in a DS-1..DS-4 file that test scope did not label and DS-P does not hold | the attribute `scope: "documentation"`, set at link time after every linker matched the call | route and other nodes are not labelled; links, status, match, candidates and confidence are unchanged |

`docs.include` and `docs.exclude` use the `tests` pattern syntax exactly
([configuration](../config.md)); they are index inputs, so changing them
relinks without reparsing unchanged files.

Matching does not change: a documentation call is matched as a production
call, because the examples call the production API. Every link it gives
stays stored, with its assumptions (a call in a versioned docs copy keeps
`versioned_docs`); only the scope label is new.

## Answers

| Row | Where | Rule |
|---|---|---|
| DS-A1 | API view (`/api/v0/api/endpoints`, `/api/v0/api/calls`, `/api/v0/api/endpoint`, `/api/v0/api/flow`) | `scope` takes `with_documentation` (production with the documentation calls switched back on; tests stay out) and `documentation` (the documentation calls alone, with only the production endpoints some documentation example calls: an endpoint no example calls is not listed and not counted without a stored caller in that scope). `production` keeps the calls without a scope attribute, as before, so documentation calls leave its call, caller and never-called counts; what it left out is stated: `documentation_left_out` per transport (`calls`, `called_only_by_documentation`: endpoints whose only stored callers are documentation examples, counted in `never_called`, and `how` `scope=with_documentation`), `documentation_caller_count` per route row, and `documentation_callers` (`count`, `how`) on an endpoint. `all` keeps every call. |
| DS-A2 | API page | the toolbar's "Include docs examples" switches the documentation calls back on (scope `with_documentation`, kept in the address as `docs=1` like `tests=1`); "Include tests" (scope `all`) implies it. In production scope an endpoint's callers say "N more callers are code examples in the documentation, not production code." with a "Show them" button that sets the option; an endpoint whose only callers are documentation examples says "Only documentation examples call this route; no production client call is linked to it.", and without them the empty state says "(test calls and documentation examples are excluded; turn on Include tests or Include docs examples to see them)"; in the route list such an endpoint carries the marker "only called from documentation examples" (marker table, fixed marker column, the count in its tooltip and the row's accessible name, no row text); a documentation caller shown carries the badge `docs` |
| DS-M1 | MCP `callers` and `impact` | MCP row MC-46: a result is documentation by its label, or by its file under DS-1..DS-4 when DS-P holds no production evidence for it; production leaves out documentation results (counted, `how: scope with_documentation`); `with_documentation` keeps them with production (tests still out); `documentation` keeps only them; `with_documentation` and `all` mark them `documentation: true` |
| DS-M2 | MCP `endpoints`, `endpoint`, `unresolved` | MCP row MC-46: `with_documentation` and `documentation` passed to the API view; production answers state what was left out |

No caller moves between scopes silently: a production answer always says
how many documentation callers it left out and how to see them.

## Known gaps

- A service in a documentation folder that the index holds no evidence
  for (no Compose build, no registered route, no server entry in code)
  still needs `docs.exclude`.
- Only the three built-in folder forms are documentation; a docs folder
  elsewhere (`packages/site/docs/`) is production until `docs.include`
  names it. A Docusaurus plugin instance's `<id>_versioned_docs` is not
  DS-2 (as VD-U).
- Routes in documentation folders (a docs site's own API routes) are not
  labelled: they stay in the production endpoint list.
- The architecture view still counts documentation calls in the
  component kinds and links of its default scope.
