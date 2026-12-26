# Express middleware oracle

Checks rows SH-E37..SH-E43 of
[the Express shape claim contract](../../../../docs/contract/claims/route-shape-express.md)
on the fixture `testdata/fixtures/express-middleware`, served by the real
packages under Express 4.21.1 and 5.1.0. Opt-in, never run by CI.

```bash
bash scripts/oracle/express_shape/middleware/run.sh --scratch "$SCRATCH"
# or against a snapshot of the fixture:
graphvein index <copy of the fixture> --emit snap.ndjson
bash scripts/oracle/express_shape/middleware/run.sh --scratch "$SCRATCH" --snapshot snap.ndjson
```

It writes only under `--scratch` and exits 1 when anything disagrees. Each
major runs twice, without and with `ORACLE_KEYS` set, which registers the
fixture's conditional middleware.

## What it compares

`oracle.cjs` sends the requests of `cases.json` and records every read of
the request's query, headers, cookies and body with the line of the fixture,
or the package, that made it (a proxy on each object and the call stack).

- Every claimed status is observed on a request of its route; the content
  type and the keys of a body claimed at a status with one item match.
- Every name claimed is read at the line it names.
- A `none_found` section sees no read by the fixture, and none by any
  package but Express and the body parsers when its sentence covers the
  middleware too.
- A route whose handler's answer Graphvein withholds (`refused`) answers at
  least one request otherwise than the handler wrote.
- A status claimed under a condition the route's requests never meet
  (`conditional`) has one, and is not observed.

`express-unlisted` is a one-line package the script writes: a library the
table does not list.

## Pinned packages and licences

`express4/` and `express5/` hold a `package.json` with exact versions and its
lock file; the script installs each with `npm ci --ignore-scripts` into the
scratch directory. The installed trees are MIT, ISC, BSD-2-Clause,
BSD-3-Clause, MIT-0 and Apache-2.0 (`pause` states MIT in its README only).
Nothing is installed into the repository.

The table of the claim contract names the version whose source was read. Where
that version, or a package Express pins, has a known vulnerability of high
severity, a later one is installed here (body-parser, compression, multer,
express-rate-limit, zod, and by `overrides` ip-address and, under Express 4,
path-to-regexp). The oracle agrees with the claims on these versions too.
