# ADR 0123 - Paths with double slashes and dot segments

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-24

Claim contracts: `docs/contract/claims/outbound-http.md` (OB-A10, OB-A11),
`docs/contract/claims/couldnt-read.md` (CR-45).

## Context

A client sends `//` in a path as written (row OB-A10). Which route receives
`http://billing//charge` is then decided by the server, so Graphvein links no
such call. The question was whether to read the server side and link where a
framework answers.

Two measurements decide it.

**How often it happens.** Of 13,929 client calls in 222 indexed projects,
none is sent with `//`. Two calls in one project hold a dot segment; they are
browser calls relative to their page, not a server question. A text search
over 204 projects for a base that ends in `/` and is joined with `/...` found
none that calls a route of its own project.

**What the servers do.** Requests were sent over a raw socket to synthetic
servers; every answer is in
`internal/extract/outbound/testdata/server-slashes.jsonl`. Routes: `/charge`,
`/api/charge` (mounted at `/api`) and `/users/{id}`, each for GET and POST.

| Server | `//charge` | `/api//charge` | `/users//7` | `/charge//` | `/api/./charge`, `/api/../charge` | `/%2e/charge` |
|---|---|---|---|---|---|---|
| Express 4.21.1 | 404 | **200** | 404 | 404 | 404 | 404 |
| Express 5.1.0 | 404 | 404 | 404 | 404 | 404 | 404 |
| FastAPI 0.89.0, 0.165.0 | 404 | 404 | 404 | 307 to `/charge` | 404 | 404 |
| Axum 0.3.4, 0.5.17, 0.6.20, 0.7.9, 0.8.8 | 404 | 404 | 404 | 404 | 404 | 404 |
| net/http, Go 1.21 to 1.25 | 301 | 301 | 301 | 301 to `/charge/` | 301 | 404 (Go 1.27) |
| net/http, Go 1.26, 1.27 | 307 | 307 | 307 | 307 to `/charge/` | 307 | 404 |
| chi 5.0.0, 5.2.4 | 404 | 404 | 404 | 404 | 404 | 404 |
| chi with `CleanPath` | 200 | 200 | 200 | 200 | 200 | 404 |
| gin 1.9.1, 1.12.0 | 404 | 404 | 404 | 404 | 404 | 404 |
| gin with `RedirectFixedPath` | GET 301, POST 307 | same | same | same | same | same |
| gin with `RemoveExtraSlash` | 200 | 200 | 200 | GET 301, POST 307 to `/charge/` | 200 | 200 |
| echo 4.0.0 | 404 | 404 | 404 | 404 | 404 | 404 |
| echo 4.12.0 | 404 | 404 | 200 with the parameter `/7` | 404 | 404 | 404 |
| gorilla/mux 1.7.3, 1.8.1 | 301 | 301 | 301 | 301 to `/charge/` | 301 | 301 |
| gorilla/mux with `SkipClean(true)` | 404 | 404 | 404 | 404 | 404 | 404 |
| chi, gin or gorilla/mux with `SkipClean(true)`, behind a `ServeMux` at `/` | as net/http | as net/http | as net/http | as net/http | as net/http | as net/http |
| Next.js 14.1.0, 15.5.4 (below `/api`) | 308 | 308 | 308 | 308 | 404 | 404 |
| Spring 5.3 and 6.2, path patterns | 404 | 404 | 404 | 404 | 404 | 404 |
| Spring 5.3, `ant_path_matcher` | 200 | 200 | 200 | 200 | 404 | 404 |
| Spring 6.2, `ant_path_matcher` | 200 | 200 | 200 | 404 | 404 | 404 |
| Spring with Spring Security | refused: 500 (Boot 2.7.18), 400 (Boot 3.5.7) | same | same | same | same | same |

Express: strict routing changes only `/charge/`; `express.static` answers
`//` after its mount in both versions. A route whose first segment is a
wildcard answers `//charge` in Express and FastAPI, and an Axum route
`/{x}/charge` answers it with an empty `x`; Axum 0.3 also does for a router
nested at `/`.

On a 301, fetch (Node.js 24), axios 1.23.0, requests 2.34.2, aiohttp, urllib,
Go net/http and reqwest 0.12.24 repeat a POST as a GET without its body. On a
307 or 308 they repeat the POST with its body, except urllib, which raises an
error. httpx 0.29.0 and `undici.request` 8.14.1 follow no redirect by default.

## Options considered

- **Link where the framework answers or redirects.** Rejected for now: no
  measured project gains a link. The rule would need the Go version, router
  options and middleware, the client's redirect setting and, for Express, the
  major version and the place of the mount.
- **Say nothing new.** Rejected: where every audited version answers 404,
  the extra slash is probably a defect, and the page can name the route it
  misses.
- **Name the missed route on the page, without a link.** Chosen.

## Decision

1. No call with `//` or a dot segment is linked; OB-A10 stays as it is.
2. "What Graphvein couldn't read" names the route a call misses when its
   path starts with `//` and the route is an Express or FastAPI route (row
   CR-45 has the conditions). The sentence names the condition that would
   change it: a proxy or middleware that removes the extra slash.
3. The sentence says the call "does not reach POST /charge", not that it
   "finds no route": a wildcard route or a static folder may still answer.

4. A base read from configuration keeps its final slash where the client
   puts the two texts side by side: with
   `BILLING_URL=http://billing:8080/`, `BILLING_URL + "/charge"` sends
   `//charge` and is not linked. Until extractors-70 the slash was dropped
   for every call and the call was linked. A library that joins base and
   path itself (axios, got and ky options, httpx `base_url`,
   `url.JoinPath`, `urljoin`, `Url::join`) is read by its own rule (row
   OB-A11, `testdata/base-joins.jsonl`: 80 paths the real clients sent).
5. A gateway that receives `//` or a dot segment is not followed, as before
   (reason `gateway_not_read`).

Axum, chi, gin, echo, gorilla/mux, net/http, Next.js and Spring get no
sentence: a version, an option or a redirect that the index does not read
changes the answer.

## Consequences

Decision 4 can take links away: only ones whose request the audited servers
answer with 404 or a redirect, or answer by a setting that is not read. Path
entries gain `base_join` for more libraries. The table is the starting point
if real projects show the need for links.

## Known gaps

- A value declared in `graphvein.yaml` (`clients.env_bases`) is read without
  its final slash, as ADR 0108 decided: people type an address with or
  without it.
- A TypeScript file not proven to run in Node.js keeps its link by the path
  alone: the value Compose gives its variable is not read there.
- A TypeScript call with a literal `http://service//path` has no service
  recorded, so its line names no missed route.
- WebFlux, HTTP/2 and servers other than Uvicorn and Tomcat were not run.
