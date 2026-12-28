# ADR 0112 - Client URL recall, wave 2

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-20

This ADR records the T125 families DO (destructured options fetch
wrappers) and NE (Next.js public env values). It supersedes ADR 0100,
whose design NE builds with the changes below. The DO and NE sections
were accepted first (delegated review, 2026-12-21; v0.4.2), the later
section "Wrapper objects, URL builders and document bases" with v0.4.3.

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

## Wrapper objects, URL builders and document bases

### Context

A census of the client calls Graphvein does not link (the T125 task
record (internal)) found that most misses are not single odd calls but
whole clients that stay invisible because of one layout. The largest is
the request layer of a common React + Express application: every request
goes through `request.get(url)` / `request.post(url, body)`, where
`request` is the default export of a module mapping names to wrapper
functions (`export default { get: _get, post: _post }`), the URL comes
from an endpoint module of one-line builder functions chained deeper than
the evaluator's three-helper limit, and every builder starts with a
module `let BASE_URL` read from the page's `<base href>`. Each piece alone
already defeats the reading; together they hide several hundred calls of
one repository. Other units of the same wave take other families (Next.js
public environment inlining, destructured-options fetch wrappers) and
append their own sections to this ADR.

### Options considered

**Member calls of a wrapper object.**
1. Add call graph edges for `O.m()` when `O` is an imported object. This
   changes `calls` edges, callers and impact everywhere, beyond clients.
2. Resolve the member to its function only inside the client evaluator,
   as a wrapper invocation target, when the object is a plain anonymous
   default export and nothing can have replaced the member (chosen).

**Global axios state.** Axios request interceptors and `defaults.baseURL`
apply to every request, wrapper or not. Existing direct `axios.get(url)`
calls do not consider them (a known gap). For the new form the developer's
default is to refuse when anything may rewrite the URL: a textual,
fail-closed audit of every production request interceptor (it must be an
inline function that writes no `url`/`baseURL`, returns its config, and
passes it only to same-file helpers that pass the same audit) and of every
`defaults.baseURL` write. An AST-level interceptor model was considered
and deferred: the audit refuses what it cannot read.

After the review of the first build (it found confident links under
interceptors and defaults reached by aliases, destructuring, optional
chaining or computed members, URL writes the audit did not list, and
wrapper objects written through `this` or a dynamic import), the open
lists were replaced by closed accepted shapes: every occurrence of the
names `defaults` and `interceptors` in production code must be one of a
finite list of forms (header and credential writes, the recorded
module-level `defaults.baseURL` write, request interceptors whose body is
a closed statement list), on any value, since the text cannot rule out
that a value is axios; any other occurrence refuses. The same audit now
also refuses direct and instance axios calls, which did not consider
interceptors before.

Judging the two names on every value refused whole repositories for one
unrelated read (a `defaults` property of a schedule object) and for
dynamic module loads that only call what they load. Two narrowings keep
the refusals of the review while dropping those:
1. Keep the name-based audit everywhere. Precise for the repros, but one
   unrelated read anywhere turns off every axios link of a repository.
2. Follow the axios objects themselves (chosen): the axios module
   bindings, their `create()` results, functions returning them and the
   names assigned from them, across importers. When none escapes (passed
   to a call, stored in an object, array, field or global, returned from a
   function that is not followed, loaded dynamically, or exported to an
   importer that does any of that), only the `defaults` and `interceptors`
   members read on them are judged; any escape falls back to the
   name-based audit for that repository. Reads of string, number and
   boolean defaults keys are admitted (a read hands on a copy).
For dynamic loads, a load that may reach a wrapper module refuses only
when the loaded value (or one derived from it by member reads) is written
or escapes: a value that is only read or called cannot replace the
object's members.

**URL builder chains.**
1. Raise the evaluator's helper depth limit for every helper. This changes
   readings of arbitrary helpers in every repository.
2. Beyond the limit, run only URL builders: one-return functions of
   literals, names, member reads and calls, up to eight nested helpers
   (chosen). Other helpers stay dynamic there, as before.

**The document base.**
1. Read `<base href>` from the HTML file. Which page loads the code is a
   bundler fact the code does not prove; a server may rewrite the tag.
2. Treat the base as an unresolved base, as environment bases are, and
   name the assumption that its path is the mount path of the API
   (chosen): inferred tier, confidence from the evidence band of the row
   (0.3 until real links are adjudicated). An origin in `<base href>` is
   not read as a path: it stays inside the unresolved base.

**An axios instance extended through `Object.assign`.** A factory that
returns `Object.assign(axios.create({...}), { extra })` returns the
instance itself; its requests are read as the instance's when the extra
object cannot replace what a request reads (no instance member key, no
spread or method) and no URL rewrite of the audit above exists.

### Decision

Rows WO-1 to WO-D, UB-1, UB-R1, BU-1 to BU-U, AX-O-1 to AX-O-D and
AX-G1 to AX-G3 of the claim table in
docs/extract/clients.md ("Wrapper objects, URL builders and document
bases (T125)"). Parse time adds three cached facts (`URLBinding`
`DocumentBase`/`DocumentBaseEnd`, `RouteBinding.PlainObject`,
`RouteBinding.EscapedBeyondCall`), part of the shared unreleased bump
extractors-70. Link time adds the wrapper object target, the axios
rewrite audit, the builder reading beyond the limit and the document base
value with the assumption `BU-V1`. The axios audit holds `defaults` and
`interceptors` to closed shapes (rows WO-R3, WO-R4) and applies to every
axios call (AX-G1); calls on an axios object whose request members are
replaced are not read (AX-G2); an unresolved URL base under an axios
`baseURL` is dynamic (AX-G3). These three change existing readings of
direct and instance axios calls: they remove links that axios does not
send as read (known wrong facts before).

### Consequences

- A request layer of the measured shape is read as wrapper invocations;
  links through a document base carry `BU-V1` and the evidence band's
  confidence until an adjudication of real links raises it.
- Test-scope importers do not refuse a wrapper object (their spies run in
  the test process only); a production importer that passes the object on
  does.
- One occurrence of `defaults` or `interceptors` outside the accepted
  shapes on a followed axios object turns off the URL of every axios call
  of the repository. When an axios object escapes the tracking (a class
  field, a call argument), the name-based audit applies again, and then
  a `defaults` property of an unrelated object handed on as a value does
  the same.

### Known gaps

- A wrapper function reading `this` is refused (WO-R1) rather than read.
- The audit and the tracking are textual: a rewrite hidden in an imported
  function is refused rather than read; axios instances are not told
  apart (an escape of one instance falls back for all); a computed member
  with a non-literal key (`axios[key]`), a member `X['axios']`, a
  property copy by a function not named as a merger and installed
  packages (one that hands out the bundle's axios object included) are
  not read.
- A named export object, `module.exports` objects and namespace members
  are not wrapper objects yet (row WO-D).
- The assumption text of `BU-V1` is the template the developer approved
  on 2026-12-20; `<file>` in it reads "the page that loads <module
  file:line>", naming the declaration of the base the call reads (this reading
  approved by the developer on 2026-12-21).

## Empty base writes and unbuilt workspace packages

### Context

Two refusals of the axios audit removed links that no code changes:
`axios.defaults.baseURL = ""` in a function (langflow), and an axios
object handed to a function of a workspace package whose entry is a build
output the checkout does not hold (LibreChat).

### Decision

- Row WO-R4 admits a write of `''`, `null` or `undefined` to
  `defaults.baseURL` of the package's own object (the file's default
  import), when the repository has no recorded base write. axios takes
  the default base only when neither the request nor the instance names
  one, and joins it only when it is not empty. The oracle
  (`TestAxiosEmptyBaseOracle`, axios 1.20.0 and 1.21.0) compares 3240
  requests per written value, sent directly and through instances created
  before and after the write, with request bases and
  `allowAbsoluteUrls` set either way: no URL differs, while `'/v2'` and an
  empty write on an instance that has a base change some.
- langflow needs three more readings, each refused before. Row WO-R3
  admits an interceptor that returns a copy of its config with other
  URL-keeping keys (`{ ...config, signal }`), a helper imported by name
  that only reads the config (judged in its module), a read-only arrow and
  `axios.getUri(config)`. Row WO-R2 no longer counts a template load whose
  text ends in `.json`: it loads data. The shapes oracle sends every
  scenario through axios.
- A refusal concerns the axios object it is about, known by its creation,
  not the repository, and has two forms. Where the text shows a write of
  the address (a followed write, an interceptor that sets `url`,
  `baseURL` or `method`), the calls of that object are not read (row
  AX-G1). Where the code can only not be followed (an escape, an
  interceptor or helper that is not read, a load that may write a wrapper
  object), nothing shows a change: the calls keep their links at 0.3
  under an assumption that names the object and the places (row AX-U1;
  its text is a proposal). Dropping them hid every link of a repository
  for one unread line; leaving them at 0.9 would claim more than was
  read.
- The tracking reads each occurrence of a followed object from the text and
  checks it against the syntax tree, whose node kinds are a closed list of
  reads, bindings and places a value is handed to. The text reading alone
  passed over positions it took for bindings (a list before a block, a JSX
  attribute, a method that uses `this`), and those calls kept 0.9 while the
  address changed. A position neither reading knows is an escape
  (`TestValuePositions` holds the table against the grammar).
- Row AX-B1 repeats the tracking with the missing build outputs read as
  their sources (ADR 0070, Revision 2). A link accepted only that way is
  at most 0.3 and names every output it rests on.

### Consequences

- In a repository where the tracking needs a build output, every axios
  link carries the build assumption and drops to confidence 0.3; without
  the reading there would be none.
- LibreChat keeps no axios link: with its build outputs read, the
  tracking passes the package boundary and stops at other uses (an axios
  instance in a nested object literal that the callee spreads into
  another call, namespace requires of a package that exports axios
  objects, computed loads in repository scripts). Each needs its own row.

## Builder members and destructured builders

### Context

Two shapes of endpoint module stayed dynamic after the first families.
An endpoint table `const T = { BASE: '/x', BY_ID: (id) => `/x/${id}` }`
keeps its builders as arrow function members; row CP-8 counted every
importer's `T.BY_ID(id)` as an escape of `T` (a member call may write its
receiver through `this`), so the call and every plain member read of the
table were unknown. And a helper `agents({ path = '', options })` takes a
destructured object and appends pieces under `if` statements, which the
executable reading refuses (destructured parameters, undecided
conditions).

### Options considered

**Member calls of an endpoint table.**
1. Keep row CP-8 as is. The tables of a common Next.js dashboard stay
   unknown.
2. Narrow the escape to what a member call can do: an arrow function has
   no `this` of its own, so calling an arrow member of a plain object
   literal cannot write the object except by name, which the object's own
   file would show (its in-file write and leak flags). Importer member
   calls of the object's own arrow members are no escape; any other
   member call, a computed member, a method or function expression member
   keep the escape (chosen, row UB-2). The member runs as a URL builder
   of row UB-1's shape, and row CP-12 reads the parameters passed to it.

**Conditional appends.**
1. Refuse every undecided condition (today). The builder's most common
   calls (`agents({ path: 'categories' })`) decide every condition and
   lose nothing by being read.
2. Fork the run on every undecided condition. Two conditions may read the
   same value (`if (a) …; if (a) …`), and independent forks would then
   name requests the code cannot send.
3. Decide what the evaluator can (`&&`, `||`, equality over known
   values, the truth of a string with a non-empty literal piece) and fork
   on the first undecided condition only, each side a conditional
   alternative as an undecided conditional expression already gives;
   refuse a second one on the same path (chosen, rows UB-3 and UB-R3).
4. For an undecided condition that is only the truth of a passed value,
   claim only the branch that appends the value as a whole path segment
   (chosen with 3): a caller that names a value means the request that
   carries it, and a link to the list route would be one the caller
   almost never makes.

### Decision

Rows UB-2, UB-R2, UB-3 and UB-R3 of the claim table in
docs/extract/clients.md ("Wrapper objects, URL builders and document
bases (T125)"). Parse time adds cached facts in the shared unreleased
bump extractors-70: `URLBinding.Builders` (the helpers of a plain object
literal's arrow members), `RouteBinding.MemberCalls` (the names an
importer calls as `O.m(…)`), `URLHelper.Owner` and
`URLHelper.Destructuring`; the URL syntax keeps the `&&` and equality
operators of binary expressions (no earlier reader distinguishes them).
Row UB-4 reads a conditional that picks the separator of a query (`&` or
`?`): an alternative that put the query into the path matched a parameter
route no such request reaches.
No new assumption and no new confidence: the links are exact or
unresolved-base matches of the existing rules.

### Consequences

- Endpoint tables with arrow builders are read, and so are their plain
  members, unless an importer does more than call those arrows.
- `agents({ path: id })` gives one conditional path, `/api/agents/{id}`;
  a literal empty or omitted `path` gives `/api/agents`. Any other first
  undecided condition gives two conditional alternatives, each linked by
  the existing rules.

### Known gaps

- The list request an empty value would send is not claimed for a call
  that passes a value.
- An in-file call `T.BY_ID(x)` in the table's own module still leaks the
  table (row CP-11); only importers' member calls are narrowed.
- Row CP-12 reads through a builder only for calls with one alternative,
  as before: a forked UB-3 call is not checked against its callers'
  literals.
- The closure-captured base of a request factory (census family CC) and
  the AngularJS `$http` client behind an nginx gateway (families AJ and
  GW-B) are not read (the T125 task record (internal) gives why).

## The audit's work and the files it does not read

**Context.** Indexing a repository of 104 files did not end: a script of
2.5 MB, over the size limit and so not parsed, was still read by the axios
audit, whose helpers walked from each occurrence of a name to the matching
bracket or the start of the statement. In a script of one line that is the
whole file, once per occurrence, name and bracket level.

**Decision.**

- A file the index did not parse is not read by the audit either. It is a
  place of row AX-U1 for every axios and wrapper object, since an unread
  script may import any of them (row AX-N3).
- The masked text of a file has an index: brackets and their partners, long
  blank runs, line ends and names. A question about one occurrence is answered
  from it (`code_text.go`).
- What is still walked is counted. A file may take 400 steps a byte (one step
  is about one byte looked at; a byte a regular expression reads counts as
  eight), and a file that takes more is given up: it is one place of row AX-U1
  for the objects of every occurrence not judged by then, and for the objects
  created from those, and a diagnostic names it. The outcome does not depend on the time or on
  the order of the reading.
- Files that run no code (row AX-N1) and the page's own text (row AX-N2) are no
  place at all.

**Consequences.**

- The repository above indexes in about 15 s. Its axios links carry the
  assumption about the unparsed script, also where that script is a tool of
  the server that no page loads: Graphvein cannot tell without reading it. The
  same holds for every repository with a script over the limit.
- In the measured repositories the busiest file took 76 steps a byte, most
  files under 30.
- `TestAuditStepsBounded` and `TestTrackingStepsBounded` bound the steps, not
  the time, for thirteen shapes of text up to 2 MB, and
  `TestLinkReadsNoUnparsedFile` that no unparsed text is read.
- The assumption was then checked on the links that remain: 60 links of 18
  projects, 21 axios objects. It held for every object, so its band is limited
  evidence, 0.6 (objects are counted, not links: links of one object repeat one
  observation; the Wilson bound of 21 of 21 is above 0.6, the cap below 30
  observations). One link was wrong for another reason: the call runs only in a
  demo build, which has no server.
- On 20 public repositories with 1,786 links under the assumption, 132 no
  longer need it (54 are now at 0.6, 78 at 0.9), no link was lost and none
  added; the places named for the others fell from 163 to 2 in the largest
  case.
