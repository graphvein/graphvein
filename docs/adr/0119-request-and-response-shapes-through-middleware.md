# ADR 0119 - Request and response shapes through middleware

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

Claim contracts: `docs/contract/claims/route-shape.md` (SM-30 to SM-35),
`route-shape-express.md` (SH-E37 to SH-E51, SH-V1), `route-shape-go.md` (SH-G39),
`route-shape-nextjs.md` (SH-N31), `route-shape-axum.md` (SH-X29).

## Context

A route's stored shape (ADR 0081) said what the handler reads and sends.
Three things made it less useful than what the code shows:

1. A handler that reads no header had a section "Not read by Graphvein:
   nothing read in the handler ...". Graphvein had read it. The words for "I
   looked and the handler uses none" and "I did not look" were the same.
2. Any middleware that was not a known library or a plain check withheld the
   handler's own status. A request logger was enough.
3. What an authentication middleware reads (an API key header, a token
   parameter) and answers (401) belongs to every route behind it, and was
   shown on none.

## Options considered

- **Say "none" when nothing is read.** Rejected: only `provably_none` says
  so, with a declaration as evidence. A middleware may read a header, and
  absence of reads is no proof.
- **Keep `not_read` and change its reason.** Rejected: the state is what
  lists, the API, MCP and the OpenAPI extension carry, and it counts as a gap
  in "What Graphvein couldn't read".
- **Mark middleware items as read by the handler.** Rejected: they are not
  the handler's, and a reader must see where they come from.
- **Store each middleware's reading once and refer to it from the routes.**
  Every reader of a shape (the server, the generated document, MCP, the
  comparison with client calls, change impact) would have to resolve the
  reference. The reading is made once per run and shared; each route stores
  its items. The measured cost is in Consequences.
- **Trust the names of well-known middleware.** Rejected: the closed table
  holds what the published source of a named release does.

## Decision

1. A section state `none_found` (SM-31), for query, header, cookie and body.
   It has no items, no evidence and one of two reasons, which are the
   sentences shown: "None used in the handler. Code that runs before it may
   still read some." and "None used in the handler or the middleware before
   it." It is stored only when every use of the request the payload records
   was followed to its end; a request used in any other form keeps
   `not_read`.
2. An item kind `read_in_middleware` (SM-30). The first chain step is the
   middleware: where it is registered and its name. A name has access
   `read_by_dependency`, presence `unknown` and no type. Responses and bodies
   are kept per middleware. A `condition` says why the middleware may not run
   before the route, or that it tests the request's method or path itself.
3. Express: a middleware that is one proven function is read like a handler.
   It leaves the handler's response as written when its uses of the response
   are on a short accepted list (SH-E39). Which code can run after a send is
   decided from the function's regions: the branches of `if` and ternaries,
   returns and throws, and nested functions, whose return ends only
   themselves.
4. A closed table of library middleware, each entry read at a pinned release
   and run by the oracle under Express 4.21.1 and 5.1.0: `passes`, `answers`
   with its statuses, or `unread`.
5. Go: a gin or chi middleware proven to run before the route that is itself
   a function taking the request is read by the same rows as a handler.
6. A middleware that reads `Authorization` or a key header is stated as that.
   No security scheme is derived from it.
7. The model has version 2. A shape that uses nothing newer is stored in
   version 1, as before. One that does is stored under `shape_full`, and
   `shape` holds the version alone: release 0.4.2 then says "route shape
   version 2 is not 1" and shows the route as not read, instead of an error
   about a field. This version reads both.
8. Why a section may be incomplete is data: `gaps`, one entry per cause with
   the names and places it concerns (SM-32). The reader writes the sentence,
   so the API, MCP and the OpenAPI extension say the same words.
9. Middleware of a package outside the repository. Saying nothing hid the
   handler's own responses on every route behind one package; saying them as
   facts would be wrong for a package that wraps `res.json`. They are
   inferred with confidence 0.3 under an assumption that names the
   middleware (SH-V1), and only when the package is the one thing not read:
   any code of the repository on the way that could change the response
   withholds them. An assumption is stated once per route and named by its
   items (SM-33). The whole item is inferred, its literal status too: the
   same package could replace `res.status`.
10. Whether a request is passed on before or after a use of the response is
    read from the function's regions in both directions: nested functions,
    loops, `try`, `catch` and `finally` included. Reading only what follows
    in the source took `const done = () => next(); res.status(202); done()`
    for harmless.
11. A handler made by a factory is followed by what the call returns, never
    by names or folders (SH-E48). A wrapper around a handler
    (`asyncHandler(h)`), the more common form in the projects counted, is
    read when it calls the handler once with its own arguments and touches
    the response only for an error of that call (SH-E51). Every other
    wrapper may change the answer and is read as written.
12. A function that receives the app (`setup(app)`) is read for the
    middleware it registers, and only when registering is all it does with
    the app (SH-E49); anything else may change every route.
13. A workspace package whose entry is a build output the checkout does not
    hold is read from the source its build configuration names (SH-E50).
    The bundler was not run, so what only that reading finds is inferred at
    0.3 under the existing assumption WS-V1. The facts of the first reading
    stay, a section with nothing found says that the package was read from
    its source, and what a validator enforces there is not claimed: a fact
    can rest on no assumption.
14. A test registers middleware on the served app, or mounts its router on
    an app of its own. None of it runs in production, so for a route in no
    test file such sites are left out (DA-E7), by the scope of the file
    alone. A router only a test mounts keeps them: they are all there is.
15. A send of the handler under a test of the request's method or address
    says so in its `condition`, and is left out when no request of the
    route can pass the test (SH-E42).
16. The page writes each of these once. The operation is shown in sections
    that open and close, with what the handler uses open and what middleware
    adds closed; a closed header keeps its count and its markers, so closing
    hides no uncertainty. An assumption several items of a list share is one
    muted line above the list and a marker on each item. The same line is
    used wherever links or paths rest on assumptions (callers, Flow, the
    Architecture views, Changes, links between repositories). One assumption
    whose sentence has at most 90 characters stands there itself; otherwise
    the line counts them and opens to them. The page takes sentences, names
    and places from the data and reads no text to find them.

## Consequences

- The numbers per repository are in the corpus records. The items are stored
  on each route: the size is given there too.
- The generated OpenAPI document keeps the items in
  `x-graphvein.shape.not_standard` (they are not facts) and the state in
  `x-graphvein.shape.sections`; `none_found` leaves `x-graphvein.not_read`.

## Known gaps

- Go: the payload keeps calls, not other uses of a request value, so no
  section of a Go route is `none_found`; it does not keep which literal a
  function returns, so `func(next http.Handler) http.Handler` and factories
  are not read; and it does not keep the tests around a call, so every
  response of a Go middleware carries a condition.
- FastAPI: `@app.middleware("http")` and `BaseHTTPMiddleware` are not read.
  Which app a middleware is added to, and which routes that app serves, is
  known for `default_response_class` only.
- Axum: `from_fn` layers are named on the route but not followed.
- Next.js: a function the handler calls may read `headers()` and `cookies()`
  itself, so those two sections stay `not_read`.
- A value a middleware replaces as a whole (`req.body = clean(req.body)`)
  keeps the names the handler reads, with a note.
- A schema a middleware validates names its fields; their types and presence
  are not claimed.
- An option of a library middleware that is no function in the code is taken
  as a value.
