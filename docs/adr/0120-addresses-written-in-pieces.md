# ADR 0120 - Request addresses the source writes in pieces

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

Many frontends write no complete address at the request. A generated
application writes `axios.get('api/account')` under `<base href="/">`, sets
`axios.defaults.baseURL` to a constant the bundler defines, joins an id with
`[url, ...ids].join('/')` and keeps the address of an Angular service in a
field of its superclass. An axios interceptor often adds a default base, a
query or a prefix. Each of these left every call of the client `dynamic`,
although the repository holds the whole address.

## Options considered

**Addresses relative to the page.**
1. Keep them page-relative: an unresolved base that matches exactly or as a
   suffix. The path is wrong when the base address has one.
2. Resolve them against the `<base href>` of any page. The code does not say
   which page runs it when there are several.
3. Resolve them against the page the build configuration names, or the only
   page of the package, under a named assumption (chosen). The build and the
   server can both rewrite the element, which no file proves they do not; what
   the repository shows of it (a `baseHref`, a script that writes the element)
   refuses.

**Bundler constants.**
1. Treat a constant as an unresolved base (row BC-1): right when nothing
   defines it, and too little when the configuration does.
2. Run the configuration. Graphvein runs no repository code.
3. Read `define` and `DefinePlugin` entries that are string literals and need
   every definition to agree (chosen). The value is then a fact of the
   repository, so no assumption is named.

**Class fields.**
1. Read a field's initializer always. A public field can be given another
   value anywhere, and a class below can declare it again.
2. Read it when no code of the repository writes a member of that name where
   the field's modifier lets it, and no class below declares it (chosen). The
   check is by name, so it only refuses too much.

**Interceptors.**
1. Refuse the object's calls when the interceptor writes the address (row
   AX-G1). One statement hides a whole client.
2. Extend the textual audit (row WO-R3). It answers admitted or refused, and
   has no value to apply.
3. Read an interceptor the audit refuses from the syntax tree, over a closed
   list of statements, into a list of effects with their conditions, and
   decide each effect for each call (chosen). A condition on the address is
   decided by running the regular expression's automaton beside the address
   template: when no value of the unread segments can satisfy it, the write
   does not concern the call.

**Bases that are not read.** An exact match used to ignore an unread base.
1. Keep it. A base with a written path (`API_URL + '/proxy'`) linked calls to
   routes they never reach.
2. Refuse every unread base. Most hold an origin, and the link is right.
3. Take the expression apart and leave out only a base no value of which has a
   written path, under a named assumption (chosen).

**`paths` patterns without a target.** The TypeScript compiler goes on to
`node_modules` when no target of a matching pattern exists. Row TS-I5 refused
such an import, because a target may be a generated file. It now claims the
package when a `package.json` at or above the file declares it and no ignored
or skipped entry of the checkout may be a target.

## Decision

Rows BV-1 to IW-U of docs/extract/clients.md, "Page addresses, build
constants, class fields and interceptor writes (T137)", and row TS-I5 of
docs/lang/typescript-structure.md. Parse time adds `RouteFacts.Classes` and
`URLHelper.Rest`. Rows AB-1 to AB-6 of the same document, "Base addresses that
are not read", say when an address may be matched without a base Graphvein
cannot read. Five assumptions are new, but for `AB-V1` each at confidence 0.3 until real
links are adjudicated:

- `PB-V1`: "neither the build nor the server changes the base address
  `<base>` set in `<file>`, so `<address>` means `<path>`" (approved);
- `PB-V2`: "the page that makes this call is served at the top level, so
  `<address>` means `/<address>`" (approved on 2026-12-24);
- `AB-V1`: "`<base>` holds no path, so `<address>` is the whole address", and
  for a path the source writes in its place "`<base>` is empty or ends in
  `<path>`, so `<address>` is the whole address", or "`<base>` ends in `<path>`,
  as in `<file>`, so …" when a file of the repository says so (approved
  on 2026-12-24);
- `AB-V2`: "`<setting>` points to this application itself, so `<address>` is its
  own route" (approved on 2026-12-24);
- `MB-V1`: "the production build does not set `<variable>` to `<text>`"
  (approved on 2026-12-24).

Project links read them from the call's stored attributes.

## Consequences

- A link that leaves out an unread base names that and has confidence 0.8
  instead of 0.9 when the base is an environment variable, 0.3 for any other
  base, for a path written in its place and for an application's call to its own
  route. The numbers count the independent base addresses behind the judged
  links, not the links: hundreds of calls below one base say one thing about it.
- The Python documentation examples below an environment variable follow the
  same rule, with the same text and number: one constant holds the band.
- A base whose values name another host keeps that host: the link assumes the
  origin, as one with a written absolute address does.
- A base the source writes a path into is no longer left out. A frontend whose
  proxy removes that path loses its links until `clients.base_paths` says so;
  a diagnostic names the entry.
- A relative address below a `<base>` links at 0.3 under a named assumption.
  Before, the same call linked at 0.9 (exact) or 0.6 (suffix) without one, and
  to the wrong path when the base address was no `/`. An address relative to a
  page without a `<base>` links at 0.3 under an assumption of its own.
- An interceptor that writes a prefix or a base no longer hides the client:
  its calls get the address axios sends.
- An interceptor applies only where it certainly runs: its module is loaded
  with the caller, the object's or a named entry, and nothing removes it. The
  others leave the calls `dynamic`.
- An Angular service's calls are read through its fields.

## Known gaps

Listed below the table in docs/extract/clients.md.
