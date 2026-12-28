# ADR 0125 - Client classes and SWR fetchers

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-24

## Context

Many frontends send no request where the address is written. A class holds an
axios instance or wraps `fetch`, and the application calls its methods; or a
component calls `useSWR(key, fetcher)` and the fetcher, often from another
file or from a provider around the application, sends the request. Graphvein
read neither when the client was a class field, nor most fetchers, so whole
frontends had no linked call.

The forms were counted in 34 public projects chosen before any output was
seen. 23 of them hold twenty or more calls of one of the two layouts in their
text. Nine of those read closely keep their request client in a class. Ten of
the eleven projects read for SWR pass a named fetcher or take the provider's,
and three write a guarded key (`c && K`).

## Options considered

**Where a class field's client comes from.**
1. Read the declared type (`AxiosInstance`). It does not say which instance,
   so not which base address.
2. Read the one value the field has, through the constructor's parameter to
   the places that construct the class (chosen). All of them must be known and
   agree; a class handed to other code refuses.

**Which method a member call runs.**
1. Add `calls` edges for members of instances. This changes callers and impact
   everywhere, beyond clients.
2. Resolve the method for the client rules only (chosen), as rows WO-1 did for
   wrapper objects.

**Methods with one parameter in the address.** A function
`one(id) => get('/items/' + id)` counts as a wrapper, and its callers as the
calls. The callers of a method are often not resolved, so the route would have no
call at all. For methods, an address that ends in a parameter behind a written
slash stays the method's own request (chosen), unless a call of a method of that
name hands it a path of several segments: then it is a transport, and an own link
would name a route the request does not reach.

**SWR providers.**
1. Take any provider in the repository. A component outside it sends nothing,
   and a second one may replace the fetcher.
2. Follow the component tree in general. That needs routes, children and
   conditions.
3. Take the only provider with a fetcher, when a single chain of components
   leads from the application's one render call to it (chosen).

## Decision

Rows KC-1 to KC-U and SK-1 to SK-U of docs/extract/clients.md, "Client classes
and SWR fetchers (T151)". Parse time adds `URLClass.Methods`,
`URLClass.Passed`, parameter properties as `URLField` and `RouteFacts.News`.
No assumption is new: a base address that is not read follows rows AB-1 to
AB-6, and an axios object that leaves the tracking row AX-U1.

`axios.create(E)` with a name E, and options with a spread, used to be read as
without a base. The entries of an options object are now read in order, and
what is not read gives a base that is not read.

What a constructor parameter is (an axios object, a class, a text, a base
address, an options object) is kept per parameter. Following every construction
of every layer again takes time that grows with the number of ways through the
classes.

## Consequences

- A member write of `this.K` counts against a field only for related classes;
  before, any class's `this.K = …` in the repository refused a public field.
- A call whose constant config holds a `baseURL` gets that base.
- `A === B` and `A !== B` of known values are decided everywhere the bounded
  evaluator reads a condition.
- `swr_call_unread` no longer reports a fetcher without a parameter whose
  requests are read where they are written.

## Known gaps

Listed below the table in docs/extract/clients.md.
