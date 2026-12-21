# ADR 0112 - Client URL recall, wave 2: destructured options wrappers and Next.js public env values

**Status:** Proposed
**Date:** 2026-12-20

This ADR records the T125 families DO (destructured options fetch
wrappers) and NE (Next.js public env values). It supersedes ADR 0100,
whose design NE builds with the changes below. The other T125 families
(wrapper objects, URL builders and document bases) are not decided here;
they will be a later revision of this ADR.

The assumption texts NE-V1 and NE-V2 were approved by the developer on
2026-12-20.

## DO: destructured options fetch wrappers

### Context

owncast's admin console sends every request through `fetchData(url,
options)` (`web/utils/apis.ts`). The function reads its method from a
destructured options parameter (`const { data, method = 'GET', auth =
true } = options || {}`) and builds its init in a local object it
writes (`requestOptions.body = ...`, `.headers = headers`, `.mode`,
`.credentials`), with a headers object filled through a computed key.
Before T125 such a function was no wrapper: its init is an identifier,
which row FI-4 leaves unread for wrappers (the method is evaluated at
each invocation in the caller's file, where a name would capture the
caller's binding), and its method is no parameter read. None of its
invocations was a `client_call` (59 hidden owncast sites in the T125
census; 11 need DO alone, 36 DO and NE, 10 DO and a URL builder).

### Options considered

1. Keep it unread (no wrong claim; the console stays invisible).
2. Admit any function-local init object with member writes. Rejected:
   widens row FI-4 for every local init (two existing fixtures changed),
   which is not the family's form.
3. Admit the family's form only: the init's own `method` entry is a
   destructured name of the options parameter (with `|| {}` or `?? {}`),
   the init and the objects stored into it are built by plain `=`
   assignment statements at the function body's level or inside `if`
   statements without `else`, all before the fetch, every other
   reference refused. Chosen.

### Decision

Rows DO-1 to DO-4 and DO-D of docs/extract/clients.md, "Destructured
options wrappers (T125 DO)". At recognition the init identifier becomes
the object the fetch receives: the initializer with each write applied
in source order as `guard ? value : previous` (the evaluator folds a
guard it knows at the invocation), each destructured name replaced by a
`pattern_property` of the options parameter (substituted per
invocation; a destructuring default applies to `undefined` only), every
other name frozen where the write reads it (row FI-16's freezing). The
existing rows then apply per invocation: the method by row CP-2, the
members by rows FI-5 to FI-19 (a GET with a body stays `dynamic`, as
Node's Request constructor throws). The links are the ordinary client
tiers (exact 0.9): the rows prove the request the wrapper sends from
the cached syntax; no new assumption. Parse-time cache change
(`RouteBinding.Pattern`, `URLBinding.Built*`), extractors-70.

### Consequences

- owncast: the DO calls become `client_call` nodes with `wrapper`
  `fetchData`; those whose URL is a literal or a const path link
  directly, those built on `NEXT_PUBLIC_API_HOST` need NE as well.
- Oracle: `TestDONodeOracle` runs the fixture in Node 24.22.2 with the
  fetch init harness (admin variable unset and set): 23 calls checked, 9
  claimed methods, 0 disagreements.

### Known gaps

A nested wrapper that passes its own options as a `const` object
(owncast `getUnauthedData`: `const opts = {method: 'GET', auth: false,
...options}; return fetchData(url, opts)`) stays dynamic, as does a
caller's options `const` (the existing rule for supplied nonliteral
options arguments); writes inside `else`, loops, `try` or closures, and
`let` patterns, are refused.

## NE: Next.js public env values

### Context

owncast builds its console URLs from `process.env.NEXT_PUBLIC_API_HOST`
joined without a slash (`${NEXT_PUBLIC_API_HOST}api/admin/`), and its
committed `web/.env.production` sets `NEXT_PUBLIC_API_HOST=/`. ADR 0100
designed reading such values (rows NP-1 to NP-D); T125
builds it with three changes: origin values are not
inlined (host-and-port placement owns them), local (ignored) env files
are read under the approved local-env assumption instead of refusing
their existence, and every value is inferred under a named assumption,
because the real build environment is never in the repository.

### Decision

Rows NE-1 to NE-3, NE-R1 to NE-R6 and NE-D of docs/extract/clients.md,
"Next.js public env values (T125 NE)": at link time the app roots of
row NX-P1 have their `.env.production.local`, `.env.local`,
`.env.production` and `.env` read in `@next/env`'s order (first
definition wins), by a strict value grammar, `NEXT_PUBLIC_` keys only,
secret-looking keys never read. A static member read in a file Next.js
builds (reached by resolved static imports from the app's page, app,
middleware, proxy or instrumentation modules) whose value is an
absolute path is inlined as a literal URL piece; the call stores
`next_public_env` (file, line, key, value, tier) and `assumes` NE-V1
(committed file) or NE-V2 (local file); its links are inferred and take
the band of the weakest assumption they name (under NE-V1 the checked band
from 40 adjudicated owncast links, capped at 0.9; under NE-V2 0.3, "not
yet checked on real code", until evidence exists). Refused, as before
T125: an override a build place names (Dockerfile, CI workflow, hosting
config, package.json, a shell script that runs a production build, the
app's own next.config), a next.config `env` key, a build script with
`NODE_ENV` or `--experimental-build-mode`, a value outside the grammar
or defined twice, a read that is no static member of the global
`process.env` (optional chain, subscript), an origin or relative value.
Optional member chains are now recorded in the cached member syntax
(`Operator` `?.`), a parse-time cache change of extractors-70.

Assumption texts (approved by the developer, 2026-12-20):

- NE-V1: "the build that produced the deployed app ran without `KEY`
  set in its environment (and no next.config plugin defines it), so
  Next.js inlined the value `FILE` gives it (line N)".
- NE-V2 (the local-env wording, SI-V10's form): "the value of
  `KEY` in your local `FILE` (line N) applies where the Next.js app is
  built".

### Oracle

`TestNENextBuildOracle`: `next build` (Next.js 16.2.10, owncast's lock,
and 15.5.29, mem0's lock; React 19.2.0; installed into scratch with
`--ignore-scripts`, MIT) of the synthetic fixture app, values read from
the client bundle: every inlined value equal to Next's at both versions
(3 keys, 0 disagreements), and a key set in the build environment
changes Next's value (`/from-env/`), the case NE-V1 names. Next.js also
confirms the refused forms' behaviour: a key defined twice inlines the
last definition (`/two`), which the rows refuse rather than guess.

### Review fixes (T125 review)

- Row NE-R1: a `next.config` that requires a repository module
  defining `env`, or spreads an imported one, made Next.js inline
  another value than the env file the rows read. The config is now read
  only in forms that cannot define `env` or change `process.env`
  (package imports and plugin calls, spreads of local objects whose
  values are object literals or plugin calls, phase functions built of
  them; docs/extract/clients.md, "Config forms"); any other config
  refuses the app. owncast's phase function is such a form.
- Row NE-R2: an env file of Next's list present in the working
  tree but not read as a regular file (a symlink Next.js follows, a
  directory, an unreadable or larger file) refuses the app.
- Row NE-3: an uncommitted, ignored `.env.production` or `.env`
  is read from the working tree as a local file, under NE-V2 (the
  approved local-env wording), as `.env.local` is.

Oracle: the fixture gains six apps; `next build` at 16.2.10 and 15.5.29
agrees with every inlined value (5 keys over the apps `app`, `cfgphase`
and `envuncommitted`, 0 disagreements at each version) and, for each of
the 4 refused apps, inlines `/other` where the env files give `/api`
(the refusal is needed).

### Known gaps

`import()` and `next/dynamic` modules are not followed when deciding
which files Next.js builds (recall loss only); workspace packages
outside the app root (`transpilePackages`) are not read; a next.config
plugin that adds `env` entries is not read (NE-V1 names it); `next dev`
is not modelled; local files are read from the working tree, so an
incremental index does not notice a changed `.env.local` until the
client link pass reruns; the config forms refuse some configs that
define no `env` (a webpack callback calling methods of its parameter,
`require.resolve`, `Object.assign`): recall loss only.
