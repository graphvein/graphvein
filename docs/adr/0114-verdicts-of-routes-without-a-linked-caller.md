# ADR 0114 - Verdicts of routes without a linked caller

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-22

Claim contract: `docs/contract/claims/uncalled-routes.md`.

## Context

A route without a linked caller was shown as "no stored caller", with the
standing remark that this is no proof. Readers, and assistants reading over
MCP, took the empty list as the answer. In two measured questions the routes
were called: from an AngularJS front end whose `$http` requests left no stored
fact, and through request helpers exported in an object, whose call sites no
pass follows. The facts to say so were partly stored (the unlinked calls) and
partly missing (client code no pass reads).

## Decision

1. Every HTTP route without a linked caller gets one of five verdicts:
   `possible_callers`, `clients_not_read`, `address_not_known`, `not_checked`,
   `no_caller`. None says that the search was complete: client code no row names
   leaves nothing behind, so its absence is no evidence. A view filtered by a
   source root adds a sixth, `linked_in_another_root`; the filter is no part of
   the evidence.
2. A call is a possible caller when no known part of its address (method, host,
   path segments) rules the route out. A segment that is not known at the end of
   a path may hold several. A possible caller has a reason and no confidence, and
   is never an edge.
3. An address that is not known at all is not listed under every route. It is
   counted, under its own verdict, and so is a request helper whose call sites
   are not all followed; helpers are counted apart, because they are functions
   and not calls. The alternative, listing them everywhere, says the same of
   every route.
4. A known path may lose its start, as it does behind a gateway or a development
   proxy. That only adds routes: no route is ruled out because no file describes
   a rewrite.
5. A link-time pass records client code that is not read: the `file` node
   attribute `clients_not_read` with an info diagnostic `client_not_read`, and
   the `client_call` attribute `helper_call_sites`. Both are additive to
   contract v1. A site inside a stored client call is left out, so a client that
   gets a reader later leaves the record by itself.
6. One package computes the result (`internal/uncalled`). The HTTP API, MCP, the
   CLI's `callers` and `impact`, and the UI show its sentences.

## Consequences

- An index made before extractors-71 answers `not_checked` until it is made
  again.
- A repository with client code that is not read (a Java service with an HTTP
  client, a `superagent` import) gets no `no_caller` verdict for the methods
  that code may use. That is the intended reading.
- The text rows of the client table can count a name inside a string. The error
  makes an answer say less.
- A view reads the client calls it read already, the file nodes a
  `client_not_read` diagnostic names, and whether a gateway is described.
