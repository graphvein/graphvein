# ADR 0124 - Go routes behind a base path from configuration

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-24

Claim contract: `docs/contract/claims/unknown-prefix-paths.md` (rows UP-1,
UP-2, UP-12, UP-23, UP-24), `docs/contract/claims/go-http-routers.md` (GR-V11).
Extends ADR 0076, 0084 and 0101.

## Context

Self-hosted servers let their operator choose the path they are served at. In
Go that value stands before the routes in one of three places: in a group or
mount prefix, in every pattern, or in a `StripPrefix` around the whole router.
Graphvein read the first as an unknown prefix (ADR 0084). A pattern with such a
value was no route at all, a known path written behind the value in a prefix was
lost, and a router served behind `StripPrefix` had no path.

The forms were counted in 55 Go web projects before anything was built. They are
the projects of a public list of self-hosted software that are written in Go,
have 2,000 stars or more, changed in 2026 and hold at least ten route
registrations in their text (56 of 79; one was left out for its size). Nothing about base paths was
part of the choice.

| form | projects | routes |
|---|---|---|
| a pattern that is a value and a known path (`base+"/cart"`, `path.Join(base, "cart")`) | 12 | 108 |
| a prefix that is a value and a known path (`Route(base+"/v1", f)`) | 3 | 125 |
| a router served behind `http.StripPrefix(value, r)` | 1 | 4 |
| a function of the project that only strips a prefix | 1, and 1 server read before the count | 11 |
| the value alone as the prefix (read since ADR 0084) | 5 | 157 |
| not built: a package variable a function fills with `path.Join(base, "/web")` | 1 | 113 |
| not built: an own function that joins the value and a path | 2 | 55 |
| not built: a middleware that strips the prefix (`Use`) | 1 | not counted |

## Options considered

1. **Give the route the path without the value**, as if it were empty, under an
   assumption. Most defaults are empty. But the setting exists because it is not
   always, and every view would show a full path that may be wrong. Rejected.
2. **Read the value's default** from a flag, a struct tag or an environment
   file and compose a full path under an assumption. It adds a reading for each
   configuration library and gives no link that the unknown prefix does not
   give: a call to the full path links to a route below an unknown prefix
   already (UP-14). Not built.
3. **A second mechanism for patterns.** Rejected: views, Help, links and the
   OpenAPI document read the unknown prefix already.
4. **One unread value and a known path, at every place a prefix may stand**
   (selected).

## Decision

1. An expression is read as one value and the known path behind it: `+`,
   `path.Join`, a local bound once, and a trailing slash that is cut off. Two
   values, a value behind a known path, or a path that does not start with `/`
   are not read.
2. A registration with such a pattern becomes a route. Its name shows `…` for
   the value, so the route at the same path without it keeps its identity.
3. A known path behind the value in a prefix is part of the route's path below
   the unknown prefix. Values declared for such a hop in `graphvein.yaml`
   (`routes.prefixes`, `explorer.path_values`) state the value alone from now
   on; the hop's key changes, so an older answer is reported as unused and never
   applied twice. Help offers it, without the known path, for the new question.
4. The entry names the value as the code writes it. Views say "the code puts
   `cfg.BaseURL` in front of this path, and Graphvein can't read its value". Help
   asks once for each function: "What path does `cfg.BaseURL` hold?" It asks
   only for one value: not for a name that holds several, not for a secret, and
   for the whole path where more in front is not read.
5. A function of the project is read as `StripPrefix` only when its statements
   are on a closed list (payload row RW-strip).
6. Links to these routes have confidence 0.3 until they are judged, and exist
   only when the layout says that the page belongs to the route's program. A call
   below an unread base assumes that both values are the same path. The calls
   below one base decide together: two values of the server, a host outside or an
   address no route has leave all of them without such a link.
7. A route whose path is not read no longer takes the path from the routes
   registered after it. They keep it, assume that this route is another one
   (GR-V12) and name it.

## Consequences

- Of 55 projects, 12 gain routes, three get the known path behind the value, and
  no route and no path is lost. The counts are in the table above.
- Links need a frontend whose calls are read. Most of these projects wrap
  `fetch` in an own class or function that is not read, so few links appear.
- `unresolved_prefix_paths` entries gain `prefix_setting`, and the hops of these
  forms `setting`: additive attributes.
- The Go payload version is 31.

## Known gaps

- The three forms marked "not built" above, and a value alone as a pattern.
- One value in several functions is one question for each function.
- A route with a known path beside the value that may answer first is not looked
  for, as for every unknown prefix.
- The layout does not tell two servers of one Go program apart; a page with calls
  to one of them only links to it by the path alone.
- The default of the value. For 196 of the 233 routes counted (84 %) it stands
  in the code or in a committed file, but in four forms that need a rule each:
  struct tags of two libraries (homebox, blocky), a configuration literal behind
  viper (sftpgo), a flag's package variable (anubis) and a `SetDefaults` method
  (traefik).
