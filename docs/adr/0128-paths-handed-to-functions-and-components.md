# ADR 0128 - Paths handed to a function, a hook or a component

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-25

## Context

A request is often sent in one function and its path written in another:
`save({ path: '/name' })`, `useDiscover('/api/movies')`,
`<Slider url="/api/tv" />`. The wrapper rules read a function that hands its own
parameter straight to `fetch` or axios. They did not read a path that is a
property of an argument, one that a hook uses in an effect or as an SWR key, one
that is an attribute of a component, or one that passes a constant on its way.
In seerr these were 38 of the 55 calls without a link, in owncast 57 of 78.

The forms were counted in the text of 33 public projects chosen before any
output was seen, none of them seerr, owncast or langflow. A path as a property
of an argument stands ten times or more in 9 of them, a hook that is handed a
path in 4, and a method of the same object or class (`this.get('/x')`) in 6. An
attribute that names an address stands in 5, mostly a few times.

## Options considered

**How the request is read for a caller.**
1. Extend the wrapper rules, which put the argument's text into the request and
   evaluate the result at the caller. Everything the function does between its
   parameter and the request would need a rule of its own, and a name of the
   function's file could be read as one of the caller's.
2. Evaluate the request where it stands, with each parameter bound to the
   argument and each argument read where it is written (chosen). The rules for
   constants, conditions, defaults and address builders then hold on the way
   without a copy. What stays unread keeps the place it is written at.

**Object arguments.**
1. Evaluate the whole object. Objects with several conditional entries multiply.
2. Look for the one entry the address asks for, from the last one back
   (chosen). A spread that is not read ends the search without an answer.

**Which functions count.** `one(id)` with `/items/${id}` has the same form as
`load(path)` with `/api/${path}`. The routes tell them apart: where one answers
the request as the function writes it, the parameter is a segment and the
request stays the function's own; row CP-12 already compares it with what its
callers give. Elsewhere a function counts when some caller outside tests gives a
path with a `/`.

**Objects with several names.** Code may change an object under another name
than the one the request reads (`const c = options; c.method = 'PUT'`).
1. Look for writes on the name itself. This linked requests with the wrong
   method.
2. Look at every use of the name in the syntax tree against a closed list of
   uses that write nothing, and follow other names and functions of the
   repository (chosen). A use that is not on the list counts as a write.

**Functions that send several requests.**
1. One call for each. A component that is handed `/users` and sends `GET`,
   `POST` and `DELETE` would be three calls at one place.
2. Leave the requests to the function when they differ (chosen). The same
   request sent twice, as in a retry, is one.

**Conditions.** A component may send its request only with some attribute. A
caller whose arguments rule the request out has no call (chosen); a condition
that is not known changes nothing, as for a request written directly.

## Decision

Rows HP-1 to HP-U of docs/extract/clients.md, "Paths handed to a function, a
hook or a component (T159)". Parse time adds `ClientParameter.Pattern`,
`RouteFacts.Elements` (JSX elements of components, with the attributes that may
hold an address), `RouteFacts.PageKeys` (key functions of `useSWRInfinite`) and
`RouteBinding.Entry` (names of a constant pattern with a rest).
Which component an element shows is taken from the stored `renders` edges, so
those are linked before the client calls.

Spreading an object into JSX attributes and taking entries from it with a
constant pattern no longer count as places that may change it (row CP-1).
Both only read it.

No assumption is new. A call is a `client_call` at the caller with the function
as `wrapper`; for an element it has `element: true`, an optional attribute.

## Consequences

- The counts of client calls rise: a function with ten callers was one unread
  call and is now ten. Its own request has the status `wrapper`.
- The work grows with the calls of such functions, not with the number of ways
  through them: more than four ways to a request, or sixteen calls looked at for
  one caller, are not read.
- An element is read as the component only where its name is bound to the
  function itself or to React's `memo`, `forwardRef` or `lazy` around it. A
  function inside another function's call may run with other arguments.
- Options kept in `useMemo`, functions from a React context, and hooks that
  return an object of request functions stay unread. They hold most of the
  calls in three of the counted projects.
