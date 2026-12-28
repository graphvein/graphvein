# ADR 0131: Login checks per route

**Status:** Accepted (delegated review, 2026-12-28)

## Context

A reader of a repository wants to know which routes ask for a login. The facts
were close: middleware, dependencies, 401 and 403 responses and credential reads
were stored. No verdict followed from them, and the obvious rule, "a middleware
that answers 401 or 403", is wrong in both directions: an optional check answers
401 to a wrong key and lets a visitor through, and a check often throws an error
whose status stands in another file. A wrong "seen" or a wrong "none seen" is
worse than none.

## Options

1. **Derive it from the stored responses.** No new syntax, but it cannot tell an
   optional check from a real one.
2. **A list of known names and libraries.** Reads the common cases, says nothing
   about the repository's own functions, which are most of them.
3. **Run the functions over their syntax with a request that has no
   credentials** (selected). What counts is what happens to that request.

## Decision

- Each language's extractor lowers the functions that may take part in a login
  check into one small tree (`facts.LoginSyntax`). Package `logincheck` runs it:
  a credential reads as missing, a condition that is not decided takes both
  branches, calls of the repository are followed.
- The package alone decides the state, `seen`, `none_seen` or `not_known`, from
  everything between the server and the end of the handler. "None seen" needs an
  extractor's statement that all of it was read. Each `not_known` has its reasons
  with file and line.
- A helper may give its refusal back to the route instead of answering (row LC-43).
  That is no pattern of its own: the same machine follows the object, list or stored
  function as a value. For it the values keep what tells them apart in the language
  (`undefined`, `null`, `false`) and which literal made an object, so that a change by
  another name or in a called function is noticed.
- tRPC procedures (row LC-13) and Next.js server actions (row LC-28) run by the
  same machine. A procedure has the steps of its builder in order; an action answers
  with a value, so a way that ends before data is read or written is its refusal.
- The result is the attribute `login_check` of the route, procedure or action. The rows are
  `docs/contract/claims/login-checks.md`.
- The user's marks are `access.checks` and `access.open` in `graphvein.yaml`.
  They are applied when a route is read, need no new index and never count as
  evidence for another route. A mark is written through the guarded edit of the
  file, after a preview of the routes it changes.
- A check that asks another service is run once per answer that service may give.
  The route stores the question and the outcomes, and its stored state is not
  known. When the route is read, the stored link of the call leads to the asked
  route, whose own login check picks the answer (`logincheck.Settle`,
  `internal/access`). The order of the index passes does not change, one function
  settles a single repository and the members of a project, and an answer is never
  older than the index of the service that gives it. The alternatives were a second
  run of the checks after the calls are linked, which needs all syntax again and
  can't see another repository, and a decision in the project pass, which reads no
  syntax and may not change a member's snapshot.
- What stands in front of a route, its callers in other services and the published
  ports of its service, is stated beside the state and never changes it.
- `GET /api/v0/access`, `graphvein access` and the MCP tools `endpoints` and
  `endpoint` give the same answer; CSV and JSON have the same columns.
- Middleware of a gin or chi router that is not mounted, or that is mounted under
  a prefix that is not read, is stored; before, such a route had none. Two gin
  groups with one path are two groups.
- The names of middleware in the result are masked as those of the other
  middleware attributes are (ADR 0122).

## Consequences

- The states say what the code shows. No text calls a route protected or public.
- The fact cache grows by the lowered functions. The growth is not measured.
- A change of the rules changes stored attributes only; the API's shape stays.

## Known gaps

- Not read: gorilla/mux and NestJS routes, Tauri commands and Effect RPC
  procedures. A route or procedure of a framework without rows is not known for
  that reason. Spring MVC routes are read
  by the rows of ADR 0139.
- Code that is not read ends in "not known" when it may refuse the request: it
  gets the request, the next step or the credential, or runs after one was read
  (Python, TypeScript). The calls that refuse nothing are closed lists, so a
  harmless call that no list names costs a "none seen".
- A check that asks another service is read for httpx, requests, aiohttp, `fetch`,
  axios and `net/http`. Not read: reqwest and other clients, an instance of axios,
  a client object that outlives the request, a login sent in the address or body,
  gRPC, message queues, and what a `.netrc` adds to a call of requests.
- The published port comes from the Compose files of the route's own repository; a
  Compose file beside the members of a project is not read for it.
- A login check that changes because another service changed is not shown by a
  comparison of two runs.
- Further checks, such as a role asked for after the login, are listed only when
  they refuse a request without a login too.
- A name of a header, cookie or stored value decides whether it is a credential.
- A check that rests on one of the assumptions LC-V1 to LC-V10 has confidence 0.3
  until the assumption was confirmed in enough different places (row EF-17 of
  [entry-points.md](../contract/claims/entry-points.md)). A "none seen" carries no assumption: a
  step that would pass only because a setting is empty is not known instead.
