# ADR 0099 - Server-side self-origin proof for Next.js data fetching

**Status:** Proposed
**Date:** 2026-11-29

## Context

A Next.js app served by its own custom server often fetches its own API
during server-side rendering through an absolute URL, because a relative
URL has no origin on the server. seerr does this five times
(`getServerSideProps` of three pages and two requests in
`_app.tsx`'s `getInitialProps`):

```ts
// src/utils/urlHelper.ts
export function getHostAndPort(): string {
  let host = process.env.HOST || 'localhost';
  if (Address6.isValid(host)) host = `[${host}]`;
  const port = Number(process.env.PORT) || 5055;
  return `${host}:${port}`;
}
// a page
await axios.get(`http://${getHostAndPort()}/api/v1/movie/${ctx.query.movieId}`);

// server/index.ts (the one production listener; Next runs in-process: next({ dev }))
const port = Number(process.env.PORT) || 5055;
const host = process.env.HOST;
if (host) server.listen(port, host, ...); else server.listen(port, ...);
```

Today the call has a dynamic authority. Rule LF-1 of
[client extraction](../extract/clients.md#link-precision-rules-t034)
treats it as an unproven origin, so it never links (T050 section 5.7,
T055 row 16; seerr application code 5 of 182 calls). The routes exist on
the Express app that `server` serves.

The origin is provable only together with the listener: the helper and
the listener read the same two environment variables with the same
default port, and the listener is the process that also runs the page
code. That needs two named assumptions (T050 open question 8).

## Options considered

1. **A generic rule "dynamic authority = unproven origin at 0.7".** It
   would produce these 5 links, but it admits every dynamic authority,
   including requests to other services. Rejected: it links without proof.
2. **Treat `localhost` and loopback literals as the repository's own
   server.** Rejected: a loopback origin may be another local service (a
   database admin, a second backend), and the port must be proven too.
3. **Prove the origin from the exact helper shape and the exact listener
   pair, in a server-only context.** Chosen. The proof is narrow (one shape
   each), and what it cannot see (that client code runs in the listener's
   process, that `HOST` unset reaches the listener through `localhost`) is
   named.

## Decision

Claim table (draft for Part A; code table and `TestSOContract` 1:1):

| id | modelled form | facts claimed | refusal (to SO-D) / diagnostic |
|---|---|---|---|
| SO-1 | `` `http://${H()}/path` `` in a server-only context, where H is a module helper of the shape `let h = process.env.HOST \|\| 'localhost'; if (<IPv6 test on h>) h = `[${h}]`; const p = Number(process.env.PORT) \|\| N; return `${h}:${p}`` and the repository's only production listener pair is `const port = Number(process.env.PORT) \|\| N; const host = process.env.HOST; if (host) s.listen(port, host) else s.listen(port)` on an app that serves the route | origin proven to be that server: exact 0.9 to that app's routes only; `assumes` SO-V1 and SO-V2 | any difference in environment member, numeric default N or listener shape; a second production listener (any `listen` outside test scope); a route outside the listening app; no server-only context; `https://`; a helper with any other statement |
| SO-D | anything else | as today (LF-1: unproven origin) | - |

- **Server-only context**: an exported `getServerSideProps` of a Pages
  Router page; a `getInitialProps` branch guarded by `ctx.res` or
  `ctx.req` truthiness (on client-side navigation `getInitialProps` runs
  in the browser, where `localhost` is the visitor's own machine); or a
  file that only server code imports. An unguarded `getInitialProps` is
  refused.
- **IPv6 test**: a call of a function imported from `ip-address`
  (`Address6.isValid(h)`) or Node's `net.isIPv6(h)`; others are refused.
  The bracketed host matters only for the URL syntax; the listener takes
  the raw address.
- **Assumption SO-V1**, text "the SSR code runs in the same process and
  environment as the listener in `<file>`": seerr runs Next in-process
  through `next({ dev })`, so `HOST` and `PORT` are the same values on
  both sides. The rule also requires that `next(...)` is created in the
  listener's module (the in-process shape); a separate `next start` is
  refused.
- **Assumption SO-V2**, text "with `HOST` unset the server listens on all
  interfaces, so `localhost` reaches it": Node's `listen(port)` binds the
  unspecified address (`::` when IPv6 is available, else `0.0.0.0`).
- **Target**: only routes of the app that the proven listener serves
  (the `server` value's app and its mounts, through the existing route
  hops); never another app of the repository, even with the same path.
- **Facts**: helper shape and listener pair are read at parse time
  (cached syntax of the two functions, a listener fact); an extractor
  version bump. Contract v1 unchanged apart from the new assumption ids.

## Consequences

- The 5 seerr calls link at exact 0.9, each showing both assumptions
  (T050 projects seerr application code to 98.9% with LU and SO).
- The rule is deliberately specific to one helper and listener shape.
  Other self-origin forms (a `NEXT_PUBLIC_*` origin, an `x-forwarded-host`
  header, a configured base URL) stay unlinked until their own rows.

## Known gaps

- `HOST` set to `0.0.0.0` gives the URL `http://0.0.0.0:<port>`, which
  reaches the listener on Linux and macOS but not on Windows; SO-V2 does
  not name it.
- A system with IPv6 dual-stack disabled (`bindv6only`) and `localhost`
  resolving to `::1` first could miss an IPv4-only listener; not modelled.
- A reverse proxy, `basePath` or a rewrite in front of the custom server
  does not change these requests (they go to the listener directly), but
  middleware in the Express app that rejects them (authentication by
  cookie, which the SSR request forwards or not) is not read: the link
  says the route is reached, not that it answers 200.
- Only Pages Router data functions are modelled; App Router server
  components fetching their own origin are not.

## Oracle plan

Fixture `testdata/fixtures/client-ssr-self-origin`: a minimal Express app
with the listener pair and a page module with the helper (written for
the fixture, not copied from seerr), plus one refusal file per refusal
column entry. Node oracle on the fixture only: start the fixture listener
in scratch (127.0.0.1 or an ephemeral port, stopped by its own PID) under
the readings `HOST` unset, `HOST=127.0.0.1`, `HOST=::1`, `PORT` unset and
set; call the helper in the same process; request the URL and record
which route of the fixture app answered. Every SO-1 link must name the
route that answered under every reading; a reading where nothing answers
(an IPv6 case on a host without IPv6) is counted and reported, not
hidden. Any disagreement is a precision stop. The corpus re-measure runs
on seerr and every corpus with Next.js or Express routes.
