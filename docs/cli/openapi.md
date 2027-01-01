# graphvein openapi

```text
graphvein openapi [path] [--service NAME] [--format json|yaml] [--out file | --out-dir DIR] [--repository ID]
graphvein openapi --project DIR [--repository MEMBER] [--service NAME] [--format json|yaml] [--out file | --out-dir DIR]
```

Writes an OpenAPI 3.1 document of the HTTP routes Graphvein stored for a
repository (T029, [ADR 0081](../adr/0081-openapi-explorer-try-it.md)).
It reads the index and `graphvein.yaml` only: it runs no index, reads no
source file, runs no code and opens no network connection. Run
`graphvein index` first; a repository that is not indexed is refused
(exit 1).

The same function writes the document of
[`GET /api/v0/openapi`](serve.md#get-apiv0openapi) and the explorer's
download, so the CLI, the server and the UI give the same bytes for one
store state.

## Options

| Option | Meaning |
|---|---|
| `path` | the repository directory (default `.`); the store is found as for `graphvein query` (`GRAPHVEIN_POSTGRES_URL`, else `GRAPHVEIN_SQLITE_PATH`, else `.graphvein/index.db`) |
| `--format json` | JSON, two-space indent, LF, final newline (the default) |
| `--format yaml` | YAML: the same document with the keys in the same order |
| `--out file` | write the document to `file` (atomically) instead of standard output |
| `--service NAME` | write the document of one service ([below](#one-document-per-service)): its name, or `folder:DIR` for the routes of a folder whose service is not known |
| `--out-dir DIR` | write one document per service into `DIR` (created when absent; other files there are left alone), named after the service, and list the files on standard error. A repository whose routes are not split by service gets its one document, `<repository>.json` or `.yaml` |
| `--repository ID` | the repository ID, as for `graphvein index` |
| `--project DIR` | a project manifest or its directory: write the document of one member (`--repository MEMBER`, optional when the project has one member), read from the project store, with that member's `graphvein.yaml` (none for a member without a checkout) |

Exit codes: 0 written, 1 not indexed or a read or write error, 2 usage,
a service no route belongs to, or a `graphvein.yaml` that does not load.

## One document per service

Where the routes belong to two or more known services
([which service a route belongs to](../contract/claims/route-services.md):
the folder a Compose service is built from, or the name you gave a folder
in [`services`](../config.md#services)), each service has its own document,
and so has each application folder whose service is not known. Several
services may each have a `GET /health`; one OpenAPI document cannot hold a
path twice, and nothing in the code says under which prefix a client sees
them, so the documents are never merged and no prefix is made up.

```text
$ graphvein openapi --out-dir api --format yaml
wrote api/cart.yaml
wrote api/user.yaml
wrote api/legacy.folder.yaml
```

A file named `.folder` holds the routes of a folder whose service is not
known. Two equal routes inside one folder stay a conflict there, listed
with their files and lines. The names keep letters, digits, `-`, `_` and
`.`, and are numbered when two would be equal without regard to case. The
Explorer's download with all services shown is a `.zip` of the same files.

Without `--service` and `--out-dir` the command writes the document of the
whole repository, as before; when equal routes of several services are
conflicts in it, a note on standard error names those services, and apart
from them the folders whose service is not known. An empty value
(`--service ""`) is refused with exit code 2: an unset variable of a script
never writes the whole repository's document.

## What the document holds

Every field comes from a row of the
[claim contract](../contract/claims/openapi-generation.md); a field no
row names is not written. In short:

- **One document per repository** (per member in project mode), and
  [one per service](#one-document-per-service) on request. Each
  operation names its route, file, line, framework and extraction rule in
  `x-graphvein`, so a reader can tell the servers of a monorepo apart;
  `servers` lists only the configured try-it environments
  ([`tryit`](../config.md#try-it) in `graphvein.yaml`, and in project mode
  the project's environments for the member), never a URL read from code,
  and never their auth settings.
- **Paths and methods** come from the stored path entries: router
  prefixes, mounts and trailing slashes as composed at index time.
  Conditional registrations and paths holding a settings default
  (FastAPI's `API_V1_STR`) are included and marked
  (`x-graphvein.conditional`, `x-graphvein.resolution:
  settings_default`).
- **Never picked silently.** Two routes with the same method and path
  (two apps, two registrations) are listed in `x-graphvein.conflicts` and
  get no operation; so are paths that differ only in parameter names.
  Multi-segment wildcards, optional parameters, host patterns and methods
  outside OpenAPI's eight are listed in `x-graphvein.unrepresentable`;
  `ANY` routes in the path item's `x-graphvein.any_method`.
- **Routes without a path** (an unproven mount or prefix, a Next.js
  `basePath` read from the environment) are listed in
  `x-graphvein.unresolved` with the unknown part named, the assumptions the
  known part rests on, and the `explorer.path_values` keys that would place
  them.
- **Absent means not read.** Without a stored shape an operation has only
  its path parameters (named, required, untyped). With a stored
  [route shape](../extract/route-shape.md), only items of kind `fact`
  become `parameters`, `requestBody`, `responses` and `security`; names
  read in code, intended and returned types and mapped items stay in
  `x-graphvein.shape.not_standard`. Each operation lists what was not
  read in `x-graphvein.not_read`. `security: []` and `operationId` are
  never written. Names and statuses of a middleware that runs before the
  handler stay in `not_standard` too, with the kind `read_in_middleware`
  and the middleware's name first in their chain.
- **None used.** A section the handler uses nothing of has the state
  `none_found` in `x-graphvein.shape.sections`, with the sentence that says
  how far the code was read. It is not a claim that the operation takes
  nothing.
- **First-match frameworks.** In Express and FastAPI the first matching
  registration answers; an operation lists in
  `x-graphvein.may_be_shadowed` the routes whose path matches all its
  requests (order not checked: registration order across routers is not
  stored).
- **Test-only routes** are left out and counted
  (`x-graphvein.excluded_test`).
- **Committed specs are never merged.** They are listed in
  `x-graphvein.imported_specs`, and an operation a committed spec
  documents names it in `x-graphvein.documented_by`.

## Values set by you

A route Graphvein could not place on a path can be placed by stating the
missing part in `graphvein.yaml` ([explorer](../config.md#explorer)), by
hand or from the explorer (a guarded edit,
[`POST /api/v0/explorer/path-values`](serve.md#get-and-post-apiv0explorerpath-values)):

```yaml
version: 1
explorer:
  path_values:
    - key: "route:src/workflows.py#POST%20%2Fworkflows"   # the whole path of one route
      value: /api/v2/workflows
    - key: nextjs_base_path:apps/web                       # a Next.js basePath
      value: /dashboard
```

The operation is then written with `x-graphvein.resolution: set_by_you`
and an assumption naming the key and value, never as read from code. A
value never replaces or displaces a path read from code (it is reported
`unused` with the reason), and it changes only this document, the
explorer and try-it. A route key also records the route's `registration` hash, so a value
never silently moves to another registration; see
[explorer](../config.md#explorer).

## Validation

The documents of the golden fixtures and of the corpus check validate
against the OpenAPI 3.1 JSON Schema (test-only oracle, see the claim
contract's "Validation").
