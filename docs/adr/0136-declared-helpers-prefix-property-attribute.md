# ADR 0136 - Declared helpers: a text in front of the path, properties and components

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

`clients.wrappers` ([ADR 0097](0097-user-declared-client-wrappers.md)) lets a
project name its own request functions. An entry says which argument is the
URL. Since [ADR 0128](0128-paths-handed-to-functions-and-components.md) most
functions with that simple form are read from the source, so the ones that are
left are the ones an entry could not describe:

- the function puts a text in front of the path (`/api/v1`), which the known
  gaps of ADR 0097 name;
- it takes an object and unpacks it in its parameter list
  (`({ url, params }) => …`), which row UD-R2 refused;
- it is a component, and the path is an attribute.

The panel "Help Graphvein read more" asks about a function only when it passes
its parameter to the request unchanged. In a text search over eight public
projects, 10 of the 11 functions that a declaration could read put a text in
front of the path.

## Options considered

**The text in front.**
1. A template with a place for the path (`/api/{path}/`). It covers a text
   behind the path too, which none of the functions had.
2. `prefix`, a path joined with one slash (chosen). Functions differ in whether
   they expect a leading slash; one slash is right for each that works.

**A path that may not get the text** (a whole address, a base address, a path
that starts with the text already).
1. Put the text in front anyway, as the entry says. Many functions test for
   these cases, so the address would be wrong there.
2. Leave the path unread (chosen).

**Reading the argument.** The old entries read an object literal at the call.
The new forms read an entry as the rows of ADR 0128 do, also from a constant
object and through a spread. An entry of an older form keeps its reading and
the calls it reads, so it does not read one outside every function. Two cases
change without a changed `graphvein.yaml`: an entry with `property` on a
parameter the function unpacks was refused and is used now, and a call that the
source reads by itself keeps that reading (row UD-R3).

**What a question offers.** The parameter is followed to every request it is
sent with. A text in front of the path or a method is offered only when the code
proves the whole of it; else the question says what was seen and offers no
value. A function whose requests differ is not asked about; "Add a helper" lists
it and says why.

**Two entries for one function.** Both are unused, also when they name it by two
names or through a re-export; the diagnostic and the panel name both lines.

**An element without the attribute.** It is no call (chosen): a component with
nothing to send to sends nothing. A function called without its path stays a
call that is not read, as before.

**Choosing a function the panel does not ask about.** A text field for a file
and a name invites typing errors, which appear only at the next index run. The
panel offers the functions of the index with a search instead (chosen).

## Decision

- An entry of `clients.wrappers` may have `prefix`; `url` may be
  `{attribute: A}` and `method` `{attribute: A, default: D}`. `function` may be
  `default`. Files without them load as before.
- Rows UD-I5, UD-P1, UD-P2, UD-E1 and UD-E2 of
  [client extraction](../extract/clients.md#user-declared-wrapper-claim-contract).
- The assumption stays `user_declared_wrapper`. Its text names the prefix, and
  the stored `declared_wrapper` has it. Both are optional additions, so the
  contract version stays.
- Hooks around libraries (`useSWRInfinite`) need no form of their own: an entry
  says what the hook sends, whatever it is built on.
- The panel's questions and the list of functions are rows HR-24 to HR-26 and
  HR-48 to HR-50 of
  [help-read-more](../contract/claims/help-read-more.md).

## Consequences

- One declaration can add hundreds of calls, each labelled with it.
- A prefix is one text for every call. A function that chooses between
  `/api/v1` and `/api/v2` by another argument gives wrong paths for one of the
  two, and the declaration should not be made.

## Known gaps

- A function that a hook returns or a React context holds
  (`const { apiCall } = useAuth()`) is no function of a module and cannot be
  declared.
- An imported component inside `memo` or `forwardRef` has no `renders` edge and
  is not found.
- A text behind the path cannot be declared.
