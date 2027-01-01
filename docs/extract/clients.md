# Client call extraction

ADRs 0018, 0020, 0022, 0025, 0027 and 0029, extractors-49, contract v1. Syntax is cached per file;
recognition and linking run after current route composition, using the shared
TypeScript resolver. Receiver names alone never prove axios.

Orval 8 generated clients use the bounded configuration and invocation model
in ADR 0027. Scanned orval.config.ts/js/mjs/mts files must call external orval
defineConfig with a literal project map. Each modeled project requires a
major-8 package declaration, supported scanned api_spec input and approved
tags-split/react-query/fetch settings. Generated source remains authoritative.
Paths resolve from the config directory and output workspace; tags and
operation exports follow the inventoried Orval ASCII case rules.

Named/aliased imports and namespace calls must resolve first to the predicted
file without choosing scanned source. Direct requests and generated hooks count;
options calls count only as the immediate first argument of proven TanStack
useQuery/useSuspenseQuery or QueryClient fetchQuery/ensureQueryData/prefetchQuery.
Const new QueryClient bindings and function-local const useQueryClient bindings
use the shared resolver, including package shadowing. Keys, URL functions,
assigned/spread options, barrels and require supply no invocation facts.
Literal query.queryFn overrides emit generated_client_override and no node.
Wrong-file exports emit an unmatched node with wrapper null and
generated_client_mismatch; they make no transport claim.

Orval nodes carry library, invocation, operation, generated_file and
generated_export in addition to existing client attributes. Each proven
operation receives one inferred calls_operation edge at confidence 0.9.
Paths retain resolution generated. Without transport proof they remain dynamic;
with proof they contain the evaluated generated URL and use ordinary matching.
Path parameters retain the sanitized camel-case identifier names emitted by
Orval, for example /articles/{slug}.
Mutators require plain, unchanged URL/options parameters, exactly one global
fetch reached through const declarations and URL authority assignments, and
options forwarded directly or spread first without an own method. Route edges
carry the application call and mutator fetch spans. A used inner fetch is wrapper.
Unproven transport keeps calls_operation and emits
generated_client_transport_unproven.
Unproven projects emit info generated_client_model_unproven. An unsupported
operation within a modeled project emits info generated_client_operation_unmodeled,
naming the operation and reason, without rejecting the other operations.
Absent generated output emits generated_client_absent. Missing directories omit
the ignore remedy; excluded existing directories name the ignore source and
retain its limits.

Fetch recognizes bare unbound fetch and window/globalThis/self.fetch. The first
argument is the URL. Fetch init object entries apply in source order: an own
method replaces the previous value; a spread of a proven object contributes its
own method, while proven absence or null/undefined contributes nothing. Unknown
spreads make the method dynamic until a later own method overrides them. Missing
init/method or an undefined method means GET. Proven spread sources include
bounded module/local const objects and literal objects recursively, under the
reference guard of row CP-1; ordinary direct nonliteral init arguments remain
dynamic, except a const identifier that row FI-1 or FI-2 admits. Known method values are normalised as row CP-2 states. Axios recognizes its external default export
(default import, namespace default, require), scanned workspace shadowing,
instances and one factory-return level. Verbs get/delete/head/options and
post/put/patch plus Form variants, request(config), obj(config) and obj(url,config)
use the specified arguments. Axios request interceptors are read by rows WO-R3 and IW-1 to IW-U.

Angular recognizes external @angular/common/http HttpClient through constructor
parameter properties, @Inject(HttpClient) constructor parameters, inject(HttpClient)
fields and function-local const declarations. inject and Inject must resolve
to @angular/core. Aliases and re-exports use the shared resolver; scanned packages
shadow external Angular exports. Receiver names, plain constructor assignments
and inherited fields do not supply proof. Verbs use the first URL argument, jsonp
is GET, request(method, url) uses the existing method rules, and request(HttpRequest)
is dynamic. Type arguments are transparent and options are ignored. Sites are
recorded even when their Observable is never subscribed.

Production provideHttpClient(withInterceptors([...])) registrations and class
HTTP_INTERCEPTORS multi providers in an injector with HttpClientModule or
provideHttpClient(withInterceptorsFromDi()) supply interceptor evidence.
Test registrations and DI providers without that enabling feature are ignored.
One unconditional URL-touching interceptor can supply a base. Recognize
req.clone({url: prefix + req.url}) and equivalent templates, forwarded to next
or next.handle directly or through one local const. Evaluate prefix with the
unchanged bounded evaluator, including imported environment const members.
Other URL clones, HttpRequest construction and opaque transformed requests
make every affected alternative dynamic with null template/origin and unresolved
base; they cannot produce a calls_route edge. Header/error-only interceptors do
not contribute a base.

The deepest angular.json project sourceRoot (root fallback), relative to its
configuration, owns registrations and calls. Missing/malformed metadata leaves
prefix-shaped bases unresolved; malformed JSON emits angular_config_parse_error.
Multiple or conditional registrations, or an unevaluable prefix expression,
also leave bases unresolved and suffix-eligible for clients.base_paths, but only
when every applicable URL-touching registration has the proven prefix shape.
An unowned call considers every production URL-touching registration in the
repository; any opaque one makes its alternatives dynamic. Configuration cannot
repair opaque rewrites. With no touching interceptor, URLs stand as written.
Prefixes concatenate, so prefixed absolute URLs are dynamic. Static environment
imports are followed; fileReplacements remain inventory evidence.

Wrappers have emitted callable identities and forward a URL parameter last
after literal/const prefixes, and never write a parameter their request
reads (row PW-C1 of "Parameter writes", below). Fetch also permits one leading environment-shaped
base under the direct-call rule below, through transparent assertions. A
wrapper's leading base spelling is retained from its fetch site. New environment
wrapper chains forward whole URL parameters; resource helpers composing an ID
into a request argument retain their ordinary request edge.
Methods use literal/direct-parameter/options.method with supported
fallback/default, or fetch init spreads of the options parameter and proven
objects. Each invocation binds literal options objects (including nested spreads);
missing/unshadowed undefined arguments bind undefined when no default is
declared. A default proven to be an object, null or undefined binds that value;
any unproven declared default stays unknown. Spreading an unknown default makes
the method dynamic until a later own method overrides it. This distinction also
applies through nested wrappers and options.method reads. Defaults are evaluated
in the scope enclosing the function, with parameter references unknown and body
or inner-block declarations invisible, using existing cached URL scopes. Other
supplied options arguments stay unknown even when they are
const identifiers. Existing options.method forwarding also reads literal options
spreads. Follow existing resolved callable sites for
three levels; repeated groups and cycles supply no speculative calls. Inner
forwarding sites have status wrapper. Wrapper-derived nodes use their actual
call-site URL expression and identify the outermost used wrapper.

Evaluation follows module const initializers through the shared resolver with
cycle guards. A local const must have one identifier declarator and precede its
lexically visible use unless the use is inside a nested function. Call-site
let/var stay dynamic; undefined is recognized unless shadowed. Parentheses,
as/satisfies/as const, non-null and angle-bracket assertions are transparent.
Values include strings, integers, booleans, null, undefined, plain objects,
dynamic pieces and unknowns. Templates and string + use ECMAScript ToString;
|| uses ToBoolean and ?? falls through only for null/undefined. Unknown left
operands stay dynamic, except existing environment-base shapes below. Known
ternaries fold; unknown conditions retain alternatives.

Module const tables have identifier/string/numeric keys and own-property dot or
evaluated bracket access. Spreads, computed keys, accessors, methods, member
assignment/update/delete or Object.assign/defineProperty/defineProperties/
setPrototypeOf mutation disqualify a table. Object-literal arguments may contain
dynamic values; nonliteral object arguments used in loops remain dynamic.
Property order uses canonical array indices below 2^32-1, then inserted strings.

Helpers are uniquely emitted function declarations or const-bound arrows/function
expressions, excluding async/generator/method/repeated groups. Plain identifier
parameters use defaults when missing or undefined. Supported statements are
const/let declarations, local let =/+=, folded if/else, return, for-of over
Object.keys/values and for-in over known objects. Other statements reject a
helper. Exactly one return must be reached. Evaluation has a three-helper depth
limit (URL builders run up to eight, row UB-1) and 2,000 steps per site; recursion is dynamic. Memoization lasts one link
pass. No repository code is executed.

URL objects admit a single-identifier const initialized with unshadowed
new URL(input[, base]), at module or function scope. Only absolute http(s)
inputs or absolute paths are modeled. Absolute inputs ignore base. Absolute
paths require a literal base origin or a subsequent host assignment; hostname
or port alone cannot establish an unknown host. Unconditional assignments to
protocol, host, hostname or port preserve the path and yield origin null with
origin_resolution unresolved. Other prior references, escapes, property writes,
searchParams uses other than row QM-4's query statements (T087) and
conditional/loop assignments make the use dynamic, and row
CP-4 checks the references after the use and in functions too. Serialize
with .toString() or .href directly or through one local const. Relative/network
paths, literal dot/encoded-dot segments, backslashes, whitespace, non-ASCII and
invalid percent escapes remain dynamic. Literal origins retain existing behavior.
Assignment-derived origins use exact confidence 0.7 and never suffix matching.

For each alternative, URL pieces include strings, templates and concatenation.
Absolute and protocol-relative URLs with a dynamic authority piece have a null
template, null origin and unresolved base, for all three libraries.
Split a leading literal origin; truncate
query/fragment text. Dynamic pieces form parameter segments named after an
identifier/final member property, or empty braces. Shared literal/dynamic
segments become parameters. Only leading import.meta.env/process.env members,
those members with a literal ??/|| fallback that row CP-5 admits, or one-level module const bindings
to those shapes, or a build-time constant (row BC-1 below), may be
unresolved prefixes before a slash. Other leading
dynamic expressions are dynamic with null templates. Collapse slashes, ensure
a leading slash and remove trailing slash except root; preserve punctuation,
case, percent escapes and dot segments. Client colons are literal.

Axios bases prefer per-call baseURL, an unconditional module-level
defaults.baseURL of the client, create baseURL, then inherited default-object base. Distinct/default dynamic
assignments are unresolved. Absolute URL origins ignore baseURL. A base of `.`
leaves the path relative to the page, and a page-relative path that starts
with `./` is read without it (`./api/x` as `api/x`). Join bases
using axios's slash trimming. Relative page URLs and unresolved axios bases
remain unresolved; clients.base_paths supplies the longest containing directory
only in that case. Configuration cannot repair opaque resource prefixes.

hey-api client-axios requires a scanned openapi-ts.config default call to external
@hey-api/openapi-ts defineConfig, an evaluated output string/output.path and a
literal client-axios plugin. Its scanned client.gen.ts must export const client
from createClient imported from a scanned module under that output. Comments and
receiver names never prove transport; client-fetch remains unproven. Relevant
config fields use the bounded evaluator; callback settings are not executed.

Proven-client connect/delete/get/head/options/patch/post/put/trace requests inside
functions, methods and arrows produce library hey-api. An immediate parameter's
client ?? provenClient fallback (including optional access) is supported. An
object argument needs exactly one own url evaluating to one string. Earlier
spreads cannot replace it; later immediate-parameter spreads use the inventoried
Options URL exclusion. Other later spreads stay dynamic. Only whole {name}
segments are parameters; other brace forms, unsupported requests and own client
overrides stay dynamic. The options object's `security` array is the
client-call attribute `security` as written ([auth extraction](auth.md),
row DA-H1, T026 AG-B4a).

An own per-call baseURL wins. Otherwise setConfig merges with the initializer:
one unconditional production module-level plain-object baseURL call replaces
the initial base; objects without baseURL preserve it. Multiple base-setting
calls, conditional/test/function calls, opaque/spread arguments and other config
mutations leave it unresolved. Existing base configuration applies then. getUrl
prepends a slash to relative URL text and concatenates base plus path; absolute
URL spellings are paths too, rather than bypassing the base as in axios.

App invocations are not client_call nodes. Info generated_client_override names
literal options containing client/baseURL/url and the SDK method. Nonliteral
options and module-evaluation requests before setConfig are gaps. Info
generated_client_absent distinguishes missing directories from excluded existing
directories. Only excluded output receives its ignore-source name and
.graphveinignore negation remedy (visible parents required; built-in ignores
cannot be negated). Info generated_client_unproven identifies generated-header files outside
proven output directories. See ADR 0025.

Attributes: library; method (uppercase, a fetch extension method as written
(row CP-2), or null); method_expression when dynamic;
url_expression; paths (sorted alternatives);
base (none/literal/constant/configured/unresolved); base_expression when unresolved
(the compact leading source spelling at the request site, or wrapper fetch site,
or a URL object's origin base, see "Build-time constant bases";
all-null paths omit it and configured bases clear it; whole-URL const aliases
may retain an empty string when the request site has no separate base expression);
status (linked/ambiguous/unmatched/dynamic/test_only/wrapper); wrapper (outermost callable
identity/null); helpers (sorted evaluated identities, capped at ten, when used).
Each path has template (normalized/null), origin (literal/null), conditional,
resolution (literal/constant/evaluated/generated), status, match (exact/suffix/null),
candidates (at most ten sorted identities) and candidate_count (full ambiguous
ties, otherwise zero). On a call with more than one path or a conditional one,
each path with a template also has base (the base kind the linker used for
that alternative, which can differ from the call-level base) and, when that
base is unresolved, base_expression (the alternative's own expression; omitted
when values merged into the alternative disagree on it). extractors-47,
additive; the project link pass (ADR 0075) matches each alternative from them. Linked candidates name the target. A path with a segment that is not fully read but starts with text the code
writes (`/api/insights${query}`, template `/api/{}`) also has segment_starts, a list
of {from_end, start}: the text, and the segment counted from the path's last (0).
No link is made from it; the answers on routes without a linked caller (ADR 0114)
compare with it. extractors-71, additive. Three more fields serve the security
overview only (row SO-28 of docs/contract/claims/security-overview.md; extractors-72,
additive): own_server on a path that is not linked and whose base address, or whole
address, is empty, a path or the program's own; authority_host, the loopback host
before a port that is not read; and on the call method_written, the method that options
held by a name state when no method is proven. They change no status and no link. Include trailing_slash
only when the query-truncated raw path ends in / and normalizes to a non-root
template. Deduplicate by template and slash flag, then sort template (null last)
and flag. More than four entries is dynamic. Node status is linked when every
entry links, otherwise dynamic > unmatched > test_only > ambiguous; inner sites stay wrapper.
All-null templates keep base unresolved even with configuration. Identities
exclude derived data.

Methods match equal, ANY, or client HEAD via a GET route of Express, Axum or
Go net/http (T023 decision 8; FastAPI, chi and gin require
HEAD/ANY). A method with a lower-case letter matches no Express, FastAPI or Next.js
route (row CP-3). Route parameters match literal/parameter calls; call parameters
match only route parameters. Final route wildcard consumes one or more
segments; optional final parameters also permit omission. Empty route paths
never match. Exact matches cover the whole path. Suffix requires unresolved
base, at least one literal call segment, and a route remainder with at least
one literal segment matching a literal call segment. Remainders of parameters
or a catch-all alone never match. A remainder's first segment must be a
literal, or a parameter matched by a call parameter. With an unresolved base
(whatever the origin), an exact match also needs at least one literal route
segment, so literal-free routes (`/{id}`, `/{*}`, `/`) are never candidates,
and the same anchor: a route whose first segment is a parameter is a
candidate only when the call's first segment is a parameter (`/{org}/settings`
does not match `${API}/account/settings`). Such a rejected exact match may
still match as a suffix. So for an unresolved base, every accepted candidate
matches at least one literal call segment with a literal route segment, and
no leading call literal fills a route parameter. Specificity prefers more literal
segment matches, then exact verb over ANY/implicit HEAD. Distinct tied routes
are ambiguous, except equal-template ties of one framework whose router serves
the two slash forms as two routes (FastAPI, ADR 0019; Go `net/http`, `chi` and
`gin`, ADR 0076: the other form gets a redirect or a 404, never the handler)
with mixed slash flags: keep those matching the call flag. Never apply this to
a sole candidate, Express, Axum, Next.js or mixed frameworks. Before ranking,
a `net/http`, `chi` or `gin` path entry is a candidate only for a call of its
own slash form (TOP-2 of 2026-11-18): those routers never hand the other form to
the route (chi answers 404; gin's default `RedirectTrailingSlash` and a
`net/http` subtree root named without its slash answer a redirect the client
has to follow; a redirect is not a link), so such a call is unmatched unless
the route also claims that form (a chi `/` route's bare-prefix entry, row
GR-C1). A final catch-all (`{*}`, `{*name}`) and the root have no other form.
A FastAPI sole candidate of the other form still links (ADR 0019). One winner per alternative emits calls_route with call,
selected table-property and used helper-return evidence and inferred
confidence 0.9 exact/no origin, 0.7 exact/origin, 0.6 suffix; an exact match that
leaves out an unread base has the confidence of rows AB-1, AB-2 and AB-6.
Alternatives reaching one target emit one edge at the strongest tier.

OpenAPI operation correspondence reuses these selection rules through an
exact-only RouteMatcher adapter; see [OpenAPI route correspondence](openapi.md#route-correspondence).
The client matcher and its output remain unchanged.

After existing scope filtering, equivalent Express registrations select the first
source registration at the existing confidence. All tied candidates must share a
proven app/router object in one file, method, raw pattern, resolved non-inline
handler, middleware and matching path template/scope. ANY/verb mixtures,
different handlers/middleware/routing objects and other frameworks retain ambiguity.
See route_duplicate_registration in [routes](routes.md).

Client nodes carry scope: test when the actual call site is in a test-scope file,
including wrapper invocation sites. Production calls apply scope after the
existing top-tier and slash filtering (a final catch-all of test code is no
candidate before it): mixed tiers keep only production paths;
entirely test-only tiers give test_only with capped candidates, full count for
two or more (zero for one), and no edge or weaker-tier fallback, unless a
production route below an unknown prefix may serve the call (T057 precision
correction; see [test scope](test-scope.md)): then the alternative is
unmatched. Test calls
ignore scope entirely, preserving their existing ambiguity and links. See
[test scope](test-scope.md). Scope and config edits relink unchanged cached syntax.

Known gaps: slash-bounded
dynamics might contain slashes (row CP-12 below refuses a parameter route
when a resolved caller passes such a literal); Express matching is case-sensitive here; axios
creation order and interceptors are unmodeled. URL objects outside the subset
above, Request objects,
XMLHttpRequest, WebSocket, EventSource or other generated clients. Helper evaluation
is restricted to the statement subset and resource bounds above.

## Node.js clients and server-side calls (T119, ADR 0107)

got, ky, undici and node-fetch calls are read by rows OB-TS1 to OB-TS4 of
[the outbound HTTP contract](../contract/claims/outbound-http.md): the
library is proven only by the shared resolver (an import or `require` of
the external package), `got.extend`, `ky.create` and `ky.extend` give
instances whose options chain, and the base options join as the real
packages join them (the TS-O truth tables): got `prefixUrl` and ky `prefix`
with one slash, ky `baseUrl` by the URL standard; a form the library
refuses (got's leading slash, ky 2's `prefixUrl`) or that the reader does
not read (ky's base options without a proven major-2 `package.json` range,
undici's `path` and `origin` options, axios `allowAbsoluteUrls` with an
absolute URL) has no template or an unresolved base. undici's `fetch` and
node-fetch follow the fetch rules; the call reports its library.

A call row OB-TS5 proves server-side (a Node-only library, a file that
registers a server route, a `'use server'` module) is then decided by the
server-side pass (`internal/extract/outboundts`) as a Python or Go call: the
identity layer places its base, PL-L8 links it only to its endpoint's
routes, its `calls_route` links of the rows above are dropped, and it
carries `language`, `server_side` and the outbound attributes. Every other
call keeps the rules of this document.

AngularJS 1.x `$http` calls have a reader of their own
([AngularJS `$http` calls](angularjs-http.md)): they link only through the
nginx service that serves their page.

## Client precision corrections (T081)

extractors-65, precision corrections that may remove links and add no
claim (T050 piece U0; ADR 0018 and ADR 0029 revision notes, Proposed).
Each row narrows a rule stated above; a form no row names keeps the rule
above unchanged (row CP-U). CP-1 and CP-4 read a cached flag or proof built
at parse time (`URLBinding.Escaped`, the URL-object proof); CP-2, CP-3,
CP-5 and CP-6 are link-time checks over the cached syntax. T093 (review
fixes, still extractors-65) widens CP-3 to Node's method list and adds
CP-7 (pattern names bind, parse time) and CP-8 (an importing module's
member writes, a parse-time flag resolved at link time). T094 (escape
residuals, still extractors-65) adds CP-9 (writes through an alias of a
member or a spread copy: the cached alias paths `URLBinding.Aliased`),
CP-10 (`eval`, the `Function` constructor and `with`: a parse-time
marking of the whole file) and CP-11 (the URL evaluator reads the in-file
escape flag `URLBinding.Leaked`), all three fail closed. T121 (a precision
correction of v0.4.1, link time only, no cached syntax changed) adds CP-12:
the literal values a function's resolved call sites pass for a URL
parameter, read from the stored `calls` edges, the cached call arguments
and the bounded evaluator.

| Row | Form | Claim |
|---|---|---|
| CP-1 | the fetch method evaluator (a direct fetch's init, a wrapper's options frozen at an invocation or bound from a default, an `options.method` read) reads a binding `O` whose value is an object: a spread source `{...O}` at any nesting of the init, the object of a member read in a method value, a module or function-scope `const`, local or imported | `O`'s value is read as above only when the binding is not exported (`export const O`, `export {O}`, `export default O`) and every reference to it other than its declaration, anywhere in its lexical scope (the whole file for a top-level binding, after the call and inside nested and hoisted functions included; type queries `typeof O` excepted), is (a) the second argument of a direct fetch, (b) a spread source `{...O}` in an object literal or among the attributes of a JSX element, (c) the source of a constant pattern that only names entries (`const { a, b: c } = O`), or (d) the object of a member read chain `O.k`, `O[k]`, `O.k.j` whose outermost member is no assignment target, update or `delete` operand and no callee. Any other reference (a member write, update or `delete`; `O` as an argument of any call, `Object.assign` and `Object.defineProperty` included; returned, thrown, yielded, stored in an object, array or another binding, `module.exports` included; a member call `O.k(...)`, which may write `this` through a function-valued property; any other expression): the read value is unknown, so the spread or member read makes the method `dynamic` unless a later own `method` replaces it. Writes from importing modules are excluded by refusing every exported binding |
| CP-2 | a fetch method value the evaluator knows (a string, or a number, boolean or `null`, read through ECMAScript ToString as the Fetch standard's `ByteString` conversion does) | a value that matches `DELETE`, `GET`, `HEAD`, `OPTIONS`, `POST` or `PUT` ignoring ASCII case is upper-cased (Fetch standard, method normalisation); any other HTTP token is kept exactly as written (`patch` stays `patch`, `Patch` stays `Patch`); a value that is no token (empty, a space or another separator, a non-ASCII character) or a forbidden method (`CONNECT`, `TRACE`, `TRACK`, any case) makes the method `dynamic`: the `Request` constructor throws, so no request is sent. Axios, Angular and hey-api methods keep upper-casing (their libraries upper-case every method at run time) |
| CP-3 | a call alternative whose method contains a lower-case ASCII letter (only CP-2 keeps one); and (T093) for an Express or Next.js route also an upper-case method that is not in the method list of Node's HTTP parser: llhttp's `METHODS_HTTP` without `PRI` (`ACL`, `BIND`, `CHECKOUT`, `CONNECT`, `COPY`, `DELETE`, `GET`, `HEAD`, `LINK`, `LOCK`, `M-SEARCH`, `MERGE`, `MKACTIVITY`, `MKCALENDAR`, `MKCOL`, `MOVE`, `NOTIFY`, `OPTIONS`, `PATCH`, `POST`, `PROPFIND`, `PROPPATCH`, `PURGE`, `PUT`, `QUERY`, `REBIND`, `REPORT`, `SEARCH`, `SOURCE`, `SUBSCRIBE`, `TRACE`, `UNBIND`, `UNLINK`, `UNLOCK`, `UNSUBSCRIBE`; the same 35 in llhttp 9.2.1, the version of Node 22.0, and 9.4.4, the version of Node 22.23.5 and 24.22.3, equal to their `http.METHODS`) | an Express, FastAPI or Next.js route is no candidate, its `ANY` routes included: their servers' HTTP parser (llhttp: Node, and the httptools parser of the Python servers) answers such a request with 400 before any handler runs, the rule the exact OpenAPI adapter already applies. An upper-case method outside Node's list (`FROB`, `PRI`, the RTSP methods such as `DESCRIBE`) is likewise answered 400 by llhttp (`Invalid method encountered`, or `PRI` outside the HTTP/2 preface) before Express or Next.js runs, their `ANY` routes and the exact OpenAPI adapter included (checked with Node 22.23.5 and 24.22.3: `FROB`, `PRI`, `DESCRIBE`, `FLUSH` answered 400; `QUERY`, `SOURCE`, `M-SEARCH`, `PATCH` reach the handler); FastAPI routes keep the lower-case rule only (their servers' parser is not Node's). Other routes match the method exactly as written: route methods are stored upper-case, so only their `ANY` routes (an Axum `any`, a Go route without a method) can serve it; no case-insensitive match and no HEAD-to-GET rule |
| CP-4 | a URL object use (`u.href`, `u.toString()`) of a `const u = new URL(...)` binding that the URL-object rule above proves | proven only when, besides the rule above (only authority assignments, as direct statements of the declaring block, before the use), the declaration is not exported and every reference to `u` in its whole declaring block other than the declaration, those assignments and the use is a serialization read (`u.href` that is no assignment target, update or `delete` operand; `u.toString()` with no argument) placed after the use, outside functions; a reference inside a function (a hoisted function declaration included, before or after the declaration), a shorthand property `{u}`, any write or other read after the use (a write in a loop that runs the use again included), and an authority assignment with the use inside a nested function make the use `dynamic` |
| CP-5 | an environment member with a literal `??` or `\|\|` fallback (`E ?? L`, `E \|\| L`) wherever a base-shaped expression is read: the leading piece of a URL, a module const bound to it, the leading base of a fetch wrapper, the base of a URL object (rows BC-2, BC-3) | base-shaped only when `L` is `""` or a loopback origin: `http://` or `https://`, then `localhost`, `127.0.0.1` or `[::1]`, then an optional `:` and port digits, nothing after. Any other fallback (an external origin such as `https://api.github.com`, a path such as `/base` (T086 Revision 1: with the variable unset the fallback adds a path prefix, so no tier proves the path), a path without a leading slash, a loopback origin with a path or a trailing slash) is no base: the leading dynamic piece leaves the alternative `dynamic` with a null template, as any other leading dynamic expression |
| CP-6 | a `const` binding without an initializer read as a value by the evaluator (a method, a URL piece, a base, a spread source or an init object; local, module-level or imported): only an ambient declaration has one (`declare const M: string`, one declarator of `declare const A: string, B: string`, an `export declare const` or `export const` of a `.d.ts` file) | unknown (`dynamic`), never `undefined`: the declaration only states a type, and the value is defined elsewhere at run time. A `declare let`/`declare var` binding is mutable and already unknown; a `declare module` or `declare global` member resolves to no binding and is already unknown (S41 integration, T088 follow-up) |
| CP-7 | (T093) a name declared by a parameter pattern (object or array destructuring, shorthand and renamed properties `{ O }`, `{ a: O }`, nested patterns, the left side of a JavaScript default `O = d`, a rest parameter `...O`), by a pattern in a `for (… in …)`/`for (… of …)` head, or by a `catch` pattern | an opaque binding in the URL scopes: it shadows every outer binding of the name in its function (or loop, or catch clause), and a read of it is unknown in every evaluator reading: the fetch method evaluator and its init identifier (rows FI-1, FI-2), spread sources and member reads (row CP-1), the URL evaluator and the declared wrapper methods (rows UD-M3, UD-M4): the method or URL piece it supplies is `dynamic`. Before T093 only a plain identifier parameter (with or without a TypeScript default), a plain `for` head and a plain `catch` parameter were bound, so a pattern name read an outer binding of the same name |
| CP-8 | (T093) a value read (URL piece, method, spread source, init object) of a module-level binding `O` that another module member-writes: a member or subscript assignment, compound assignment, update or `delete` whose root is an import binding resolving to `O` (named, default or re-exported; `ns.O.k = v` and `ns.O = v` through a namespace import write every export of that module), or `Object.assign`/`defineProperty`/`defineProperties`/`setPrototypeOf` with such a root as the first argument | unknown (`dynamic`), as an in-file member write already makes `O` (`URLBinding.Mutated`). The writes are found at parse time in each importing file (`RouteBinding.MemberWritten` on the import binding) and resolved at link time. (T094, fail closed) Any other reference of the import binding that row CP-1 does not admit, export forms excepted (row CP-11), makes `O`'s object value unknown (`RouteBinding.MemberEscaped`; a primitive value is read as before, no code can write it): `O` passed to a call (no call is proven free of side effects), stored, aliased (`const a = O`), a member call `O.m(…)`; a namespace `ns` itself passed on does so for every export. A direct call `O(…)`, `new O(…)` and a namespace member call `ns.f(…)` are no such reference. A member of `O` kept beyond its expression (row CP-9's forms: `f(O.k)`, `const a = O.k` with `a` escaping or written, `ns.O` passed on) and the receiver of a member call `O.k….m(…)` are alias paths of the exporting binding (`RouteBinding.ImportAliased`, resolved at link time): the object at that path is unknown to every evaluator, a primitive there is read as before (`axios.get(O.k)` with a string `O.k`, `O.k.replace(…)` keep the exporting module's reads). Known gap: a write through a whole-module `require` (no import binding) or a dynamic `import()` |
| CP-9 | (T094) a reference of a binding `O` that row CP-1 admits as a member read chain `O.k…` (outermost member `M`) or as a spread source (`{...O}`, `{...O.k…}`), or as the source of a constant pattern, placed where its value is kept beyond the expression: anywhere except (a) an operand of a binary operator other than `&&`, `\|\|` and `??`, or of a unary operator, (b) a template substitution, (c) the condition of an `if`, `while`, `do` or conditional expression, a `switch` or `case` value, or an expression statement, (d) an argument of a direct fetch (fetch unbound), or a property value or spread source of an object literal that is such an argument or (through property values) nested in one. Kept are, for example, `const a = O.k`, `const { x } = O.k`, `f(O.k)`, `return O.k`, `[O.k]`, `{ h: O.k }` outside a fetch init, `O.k \|\| d`, a ternary branch, `for (x of O.k)`, `const c = { ...O }` | the object at `M`'s member path (for a spread, every own property of the spread object) may be written through the alias, so every evaluator (the fetch method evaluator and the URL evaluator) reads it as unknown: a read below it (`O.k.j`, a method `O.k.method`, a spread `{...O.k}`) is `dynamic`; a primitive value at the path (a string, number, boolean, `null`, `undefined`) is read as before, since no alias can write it, and so is every other member of `O`. A computed key (`O[k]` with `k` no literal) stands for every key. A declarator `const`/`let`/`var a = M` or `a = { ...S, … }` (the spread at the top level of `a`'s initializer) counts with `M`'s path when `a` itself escapes (a reference row CP-1 does not admit, its export included), and with `M`'s path followed by each path of `a` that counts (the object at `a.q` is the object at `O.k.q`), to a fixed point, paths cut at 8 keys; `const a = O.k; a.method = …` counts, `const h = O.headers` only passed to a direct fetch does not, and `const a = O.k; f(a.m)` counts only for the value at `O.k.m` (a primitive there stays read). Before T094 none of these was a reference to `O` (CP-1's known gap) |
| CP-10 | (T094) a file holding a `with` statement, or a reference to an unbound `eval` or `Function`: a direct or indirect `eval(…)` call (`(0, eval)(…)`), `new Function(…)` or `Function(…)`, `eval` or `Function` passed, stored or called through `call`/`apply`/`bind`, or a member `eval`/`Function` of `window`, `globalThis` or `self`. Not such a reference: `typeof eval`, `typeof Function`, `x instanceof Function`, a member read chain `Function.prototype…`. (T094) Also such a file: a call of an unbound `setTimeout` or `setInterval` (or that member of `window`, `globalThis`, `self`) whose first argument is not proven a function: anything but a function or arrow expression, a name bound in the file to a function declaration or a `const` function, or one of the first two parameters (unwritten) of a function given to `new Promise(…)` with `Promise` unbound, the resolving functions (a string, a template, an import, a parameter, a member, a call): a code string runs as global code, as indirect `eval` | every binding of the file's URL scopes is unknown to every evaluator (marked escaped, leaked and mutated: a method, URL piece, base, spread source, init object or helper it supplies is `dynamic`), its exports read by importers included, and every import binding of the file counts as member-written (row CP-8: the exporting binding is unknown). Code a direct `eval` or a `with` body runs may write any object in reach, and in a classic script indirect `eval` and the `Function` constructor reach top-level bindings; a `with` body may read its object's property for any name. Literal values written at the call site itself (an inline URL string or init object) are read as before. Known gaps: another script's global bindings, and a call inside a `with` body whose callee name (`fetch`, `axios`) its object may supply |
| CP-11 | (T094) an evaluation outside the fetch method evaluator (the URL evaluator: URL pieces, bases, URL-object inputs, declared wrapper URL arguments, helper arguments and parameter defaults) that reads an object value of a binding `O` (local, module-level, imported by name or read through a namespace `ns.O`) with an in-file reference row CP-1 does not admit, other than an export form (`export const O`, `export {O}`, `export {O as P}`, `export default O`, and `module.exports = O`, `module.exports.k = O`, `exports.k = O` or a property value or shorthand `O` of an object literal assigned to `module.exports`): a member write, update or `delete` at any scope (a local object included, which `URLBinding.Mutated` did not mark), an alias `const a = O`, `O` passed to a call (`Object.assign` included), a member call `O.k(…)`, a closure doing one of these | the object value is unknown (`dynamic`), as row CP-1 already makes it for the fetch method evaluator: `fetch(O.u)` after `O.u = v`, `reset(O)` or `const a = O; a.u = v` is `dynamic`. The defining module's references count for importers' reads (the cached flag `URLBinding.Leaked`); an importer's own writes stay row CP-8. Readers (Part A of T094): the identifier read of the bounded evaluator and its namespace member read (`evaluation.expression`), through which URL objects, declared wrappers, helpers and bases read objects; the fetch init identifier (rows FI-1 to FI-3) and the fetch method evaluator already read `URLBinding.Escaped`; the runtime base check of row UP-40 decides as before T094 (it reads the value without this guard, so no call becomes a UP-39 call); `resolver.literal` reads only literals, axios, Angular and hey-api configurations only literal objects at the call |
| CP-12 | (T121) a request with one path alternative whose URL, as written at the call (the whole expression, a template substitution or a `+` operand, recursively), has a piece that is a plain identifier bound to a named parameter of the function enclosing the request, a parameter that function never writes (rows PW-1 to PW-10, PW-U); and a resolved call site of that function (a call in any file whose stored `calls` edge targets it, through the function's own binding, row LF-3) that passes, at that parameter's position and with no spread before it, an argument the bounded evaluator proves to be strings only (a literal, a `const`, a folded conditional) | the alternative is matched as before, and once more for each distinct value with the piece replaced by it, as the request with that value is sent (a value holding `/` gives several segments). When some value's request is not matched by the alternative's winning route alone (another route takes it, as `/files/search` beside `/files/{id}`; it matches no route; or it is ambiguous), the alternative is not linked: `ambiguous`, its candidates the winning route and every route a value's request matches, or `unmatched` when no value's request matches a route. The path entry's `parameter_values` lists each such value (at most ten) with its `parameter`, the `template` it sends, its call `sites` (`file`, `line`, at most ten) and its `candidates`. A value whose request has no single template (dynamic or unplaced) decides nothing. The row only refuses on what a proven literal shows: a call site through a value the resolver does not see, a caller outside the repository (an exported function) or an argument the evaluator cannot prove adds nothing, and the generic alternative keeps the rules above when no value refuses it. No value's own route is ever linked (no claim added). Not read (rules above unchanged): a piece under a call (`encodeURIComponent(p)`), a member (`o.p`), a conditional or a local `const` holding the URL text, a written or destructured parameter, a call with several alternatives, and the project link pass, which matches the stored template of the alternative and does not read `parameter_values` |
| CP-U | anything else | the rules above this section, unchanged |

Each row has calls in `testdata/fixtures/client-precision-u0`
(`TestClientPrecisionContract` checks the rows here against the code table
`clients.ClientPrecisionRows`, and the fixture's calls against their rows).
The fixture's fetch methods and URL objects are checked against Node's
`new Request(u, init).method` and `new URL` (an oracle on fixture inputs only);
the CP-6 calls are outside it (type stripping erases ambient declarations,
whose values are defined elsewhere, so Node has no reading to compare).
T093 adds `patterns.ts` and `patterns.js` (CP-7; the oracle runs the
TypeScript file), `ns.ts` and the URL writes of `importer.ts` (CP-8) and
the `methods.ts` calls with methods outside Node's list (CP-3).
T094 adds `escape.ts`, `table.ts` (CP-9, CP-11), `evaluated.ts`,
`constructed.ts` and `sloppy.cjs` (CP-10; the oracle runs all but
`sloppy.cjs`'s `with`, which only a sloppy-mode script parses, and runs
that file as CommonJS); T094's follow-up adds `shared.ts` and
`escape-importer.ts` (CP-8 importer escapes and aliases), `timers.ts`,
`timers-safe.ts` and `timers-unknown.ts` (CP-10 timers).
T121 adds `params.ts` and `params-base.ts` with the `/t121` routes of
`backend.ts` (CP-12; the oracle runs `params.ts` too and checks each
`parameter_values` template against the path Node sends from its call
site).
Known gaps: a binding a `var` in a block redeclares is resolved by the
block scope, which can only refuse more. T081's other gaps (a nested object written through an
alias of a member, direct `eval`, `with`) are rows CP-9 and CP-10. The path fallback T081's oracle reported (`env.ts:5`,
`E || '/base'` linked exactly while Node sends `/base/t081-env` with the
variable unset) is refused since T086 (row CP-5 above; "Client env-base
forms (T086)").

## Link precision rules (T034)

extractors-58. Three classes of false `calls_route` links measured in the
[link precision evaluation](../evidence/link-precision.md) are closed by
class rules. LF-1 and LF-2 are link-time rules of the shared matcher, so
they hold in the project link pass too (`NewStoredRouteMatcher` replays
them; `NewProjectRouteMatcher` keeps them, except as LF-1 says). LF-3
changes the cached TypeScript call syntax (the `Shadowed` flag of a call)
and adds a link-time check of wrapper invocations.

| Row | Form | Claim |
|---|---|---|
| LF-1 | a call alternative with an origin nothing proves to be the route's server (a literal origin, or an assignment-derived one, `origin_resolution` unresolved), or an OpenAPI operation path entry with literal origins (its spec's `servers`) that nothing proves to be the route's server, and a route path with no literal segment (`/{id}`, a catch-all `/{*}` or `/{*name}`, the root `/`) | not a candidate: the request may go to any host, and no literal segment says it is meant for this route. Proof of a call's origin is a `net/http` host-pattern route that names the call's host, or, in the project link pass, a `consumes` entry of another member whose `origins` names the literal origin (PL-R5, PL-L4); an assignment-derived origin is never proven. An operation's origins are proven only, in the project link pass, by a `consumes` entry whose `origins` names one of them; a spec in the repository that stores the routes is no proof (it may document another service, as a committed spec of a public API does), so the rule holds in the in-repository correspondence too |
| LF-2 | the sole winning route of an alternative ends in a final catch-all, and a call parameter stands where another eligible route (same method, ANY, or GET for HEAD where that rule applies; same filters of scope, host, slash form and Next.js rules) has a literal segment, the rest of that route matching | `ambiguous`; the candidates are the catch-all and every such route (test-scope routes only for a test call): the parameter may hold the literal, and routers try or register the more specific route first |
| LF-3 | a TypeScript or JavaScript call through a plain identifier, where the identifier is bound by a destructuring pattern (array or object pattern, shorthand property, `key: name` pair value, default left side, rest element) of a declaration or parameter, or where its lexical binding at the call site is not the binding that declares the resolved wrapper (another binding of the same name, or none because the wrapper is declared inside another function) | the call is not an invocation of the wrapper: no wrapper-derived client call; a destructured or shorthand-parameter binding also shadows the name for `calls` edges |
| LF-4 | a call without a proven server whose alternative a route path without a literal segment (`/`, `/{id}`, a catch-all) takes or ties. The path belongs to a server: the router at the root of its chain (Go, Express, FastAPI, Axum), else the framework's routes of one program. A program is a Go main package whose import closure holds the route's file, else the nearest directory at or above it with a manifest (`package.json`, `go.mod`, `pyproject.toml`, `setup.py`, `setup.cfg`, `requirements.txt`, `Pipfile`, `*.csproj`, `Cargo.toml`, `deno.json`, `deno.jsonc`, `pom.xml`, `build.gradle`, `build.gradle.kts`), else the repository root. Route files of two languages in one directory are two programs (Go main packages; JavaScript and TypeScript; JVM languages; else by file extension), and a Go route file no main package holds is of no program (T126 review 4) | a candidate only when something says that the calling code talks to that server: another call of the caller's package (its nearest manifest directory) links to a route with a literal segment that only this server holds, not under an assumed origin, not at the 0.3 of an unchecked path assumption, and not from a test file unless the call is in one; or the program has one server and either its directory holds the calling file with no other manifest directory between them, or it is the repository's only program with production routes. Not a Go server whose own function listens on the developer's machine (`127.0.0.1:`, `localhost:`) or a free port (`:0`), such as the page of a login, when the repository has another. The link assumes `LF-V1`, "this call goes to the server in `cmd/shop/main.go`, like other calls of `web`, and its route takes any address" (or "the only one Graphvein found for it"; draft), at 0.3 (not judged). When code of the repository that is not read may answer first (a pattern that is not constant, a mount or router that is not followed, a route without a path whose own pattern is the end of the address), there is no link: the entry is `unmatched` with the route in `possible_routes`, `possible_route_unread` `server` and the places in `possible_route_missing` (row PR-1). Without evidence that path is no candidate, and the other routes are matched without it. Not applied to Next.js routes in their own repository (NX-L1) and `net/http` host patterns. In the project link pass the declaration is the only evidence. An OpenAPI operation is held to the same rule (`documents_route`): the calling file is its document, and the evidence is another operation of that document that links to a route with a literal segment of that program alone and has no literal origins |
| LF-5 | a match by the end of a path (the base is not known), or a match of a whole path behind a literal origin that nothing proves to be the server of the route, where the only words that the call and the route share are `api` or a version (`v1`) and a word of the call stands where the route has a parameter or a catch-all: `/api/onboarding/create` and `/webhook-setup/api/{app}/{subscription}`, `https://api.planetscale.com/v1/organizations` and `/v1/{*}`; also a match by the end of a path when a route behind a replaced router (row EH-S8) has the whole path as its own part | not a candidate |
| LF-6 | a match by the end of a path (the base is not known) whose first segment is a parameter on both sides, where the part of the route before it has a word other than `api` or a version, and every word behind it stands in the path of another route too: `${API}/${x}/edit` and `/users/{id}/edit`, beside `/posts/{id}/edit/draft` | when that is the only route that matches: no link, `unmatched`, since `x` can be any resource and nothing of the call names `users`; beside another route the call stays `ambiguous`. A word of one route alone (`${API}/${tenant}/reports` and `/backend/{tenant}/reports`) still links |
| LF-7 | a call in test code and a route of a server that a test file (`_test.go`, `*.test.ts`, `test_*.py` and the like) makes for itself | a candidate only for calls of the same file, of its directory, or of its package in its own language: a stub answers the test that starts it |
| LF-8 | a Go route whose every router is served only on a local socket: each function that serves it, or a struct field that holds it, listens with `net.Listen("unix", ...)` alone. The route has `served_on: unix_socket` | never a candidate: no HTTP address leads to it |
| LF-U | anything else: a call or operation without an origin, a route with a literal segment, a winner that is no catch-all, a parameter where no literal route overlaps, a member call, a call from another file, a call whose lexical binding is the wrapper's own | the rules above this section, unchanged |

LF-4 (extractors-71, by server since extractors-73) can leave a call unmatched that a catch-all serves: a
possible miss, never a false link; a declared base or `consumes` entry, or
one link by a literal path, brings it back. Fixture:
`testdata/fixtures/link-precision-programs`, test
`TestLinkPrecisionPrograms`; the layouts in `TestLinkPrecisionLayouts`.

A limit of LF-4: a caller without a manifest directory of its own belongs
to the program at the root, a Go main package there included, so that
program's `/` may take its call.

LF-1 extends the unresolved-base rule (T017b Rule E) to calls with an
origin. A literal-origin call still links a route that has a literal
segment, at 0.7; such a link, and every other 0.7 link whose origin no
proof above covers (an assignment-derived origin included), carries a
shown assumption: the path entry stores `origin_assumption` and the call
`origin_assumptions` ("origin https://api.example.com assumed to be this
repository's server", or "origin (not resolved statically) ..." for an
assignment-derived origin). The local server shows it as the reason
`origin_assumed` of a linked caller; a project link appends the same text
with the provider's name ("... assumed to be backend's server") to its
stored assumption, for a call's unresolved origin and for an operation
whose origins no `consumes` entry names. A same-member link scope that a
`consumes` entry names is matched with the member's own matcher, where
LF-1 holds (no waiver): a possible miss, never a false link. LF-2 never changes a winner that is not a catch-all: a
parameter route beside literal siblings (`/items/{id}` beside
`/items/featured`) keeps its link. Fixture:
`testdata/fixtures/link-precision-fl`, test `TestLinkPrecisionRules`.
For `calls` edges a destructured name shadows by the call binding model
of `docs/lang/typescript-resolution.md` (row TSX-4): in its own scope,
blocks, loops and anonymous functions included (since T046; before, a
pattern in a nested block or an anonymous function shadowed nothing).
The wrapper check of LF-3 reads the full lexical scopes of
the routes syntax, blocks and anonymous functions included. A parameter
binds its pattern only, by the rule of declarations: identifiers of
patterns, the left side of a default, the value of a `key: value` pair and
rest elements; a default value (`function f(cb = del)`,
`({ del: d = del })`) and a computed key are read in the enclosing scope
and shadow nothing, for `calls` edges and for the routes syntax scopes
alike (T034 review). Every branch reports its row (a tag-to-row test
keeps code and table 1:1); fixtures `testdata/fixtures/link-precision-fl`
and `testdata/fixtures/link-precision-catchall` (an api.github.com spec beside `GET *path` in the first; Next.js `[...rest]` and
`[[...slug]]`, chi `*`, Axum `{*rest}`, FastAPI `{name:path}`). Known gaps: `catch` clause
parameters and `for ... of` / `for ... in` heads are not bindings of the
`calls` shadow model; LF-2 does not look at
registration order, so a catch-all registered before the literal routes is
ambiguous too; whether a literal origin is the repository's own deployment
is not known inside one repository, so no in-repository literal origin is
proof.

## Unknown-prefix tier (T033, ADR 0084)

A route whose prefix the code does not fix (a configured chi `Route` or
`Mount` prefix, a `StripPrefix` of a configured value, a router behind an
unproven hop) has no `paths` entry; its `unresolved_prefix_paths` entries
([routes](routes.md), "Unknown-prefix paths") hold the path proven below
the unknown part. The client matcher reads them in a fallback tier, under
the Draft claim contract
[unknown-prefix-paths](../contract/claims/unknown-prefix-paths.md) (rows
UP-13..UP-22):

- Only an alternative the tiers above leave without any candidate is
  matched against the entries, so every existing edge, ambiguity and
  test-only outcome stays as it was (UP-13), with one exception: when every
  candidate of the tiers above is a final catch-all (an SPA or root
  fallback) and an entry matches it with a literal segment (UP-17's
  competitor), the alternative is
  `ambiguous` with the catch-alls and those routes as candidates, as LF-2
  makes a catch-all ambiguous beside a more specific route (UP-22); it is never linked to either.
  The test-scope correction of T057 reads the entries the same way for an
  alternative whose existing tiers give only test-scope candidates: a
  production entry matching it with a literal segment makes it
  `unmatched` instead of `test_only` (no entry becomes a candidate, no
  edge is added; [test scope](test-scope.md)).
- A call whose path is known from its start (base `none`, `literal`,
  `constant` or `configured`) matches an entry when its segments are
  `above` + V + `template`, V a run of zero or more literal call segments
  standing for the unknown prefix (UP-14); `/v1/api/orders/42` matches the
  entry `/api/orders/{id}` with V = `/v1`. A call with an unresolved base
  matches only an entry without `above` whose template it matches
  entirely: its unknown base is taken to be the route's unknown prefix
  (UP-15, assumption UP-V2).
- A candidate needs at least two literal route segments matched by literal
  call segments and an anchored template (its first segment a literal, or
  a parameter taken by a call parameter) (UP-16); `/api/orders/{id}` has
  one literal segment only and never becomes a candidate.
- Candidates are never ranked: when a second route matches the call with
  at least one literal segment (whether or not it meets UP-16), the call
  is `ambiguous` (UP-17). Each candidate implies a different unknown
  prefix, so the literal count is no evidence between them.
- Method, HEAD to GET, strict-slash and scope rules are the tiers' own
  (UP-18). A call with a literal origin or an assignment-derived origin is
  never matched, nor is a Next.js route (UP-20), with one exception in the
  project link pass: a literal origin that a covering `consumes` entry
  names for a provider of another member (UP-21).
- A link is one `calls_route` edge, inferred, confidence 0.6; the path
  entry records `match: "suffix"` and `route_prefix: "unresolved"` and,
  like the call, `assumes: ["UP-V1"]` (`["UP-V1", "UP-V2"]` for an
  unresolved base) (UP-19). The local server shows the assumption text as
  the reason `prefix_assumed` of a linked caller ([serve](../cli/serve.md)).
- The project link pass links on these entries only through a
  declaration: a call of another repository whose only candidates are
  unknown-prefix entries is `unproven` (row UP-25, PL-R13 of
  [project links](project-links.md)) unless a `consumes` entry of its
  consumer that covers it names the provider (and, for a literal origin,
  the origin); then the provider's result counts as any declared
  provider's (row UP-26, PL-L7: one route links at 0.6 with `assumes`
  UP-V1, UP-V3 and, for an unresolved base, UP-V2; a tie or a second
  possible provider is `ambiguous`).

Routes behind a base path from configuration (T150, row UP-24). An entry that
stands behind a value and assumes GR-V11 (rows UP-1 with a known path
behind the value, UP-12 and UP-23) is a candidate only when the layout says that
the page belongs to the route's program: it is the only program with production
routes, its package directory holds the calling file, its build holds a Go file
of the page's package (`web/web.go` with `//go:embed dist`), or another call of
that package links to a route only this program serves. The link has confidence
0.3 until such links are judged. For a call below an unread base it assumes
"`VITE_BASE_PATH` in front of this call and `cfg.BaseURL` in the server are the
same path" (UP-V4).

OpenAPI operation correspondence uses the exact tier only and never this
tier. On the pinned corpora the tier links dozzle's frontend only: its
calls through the runtime base helper `withBase` (rows UP-39 and UP-41,
"Unknown-prefix call side" below) give 24 links, all correct by the
source, one ambiguous call (`.../actions/update` beside
`.../actions/{action}`, UP-17) and one refusal (`/healthcheck`, UP-16);
no other corpus link changes. Fixture:
`testdata/fixtures/unknown-prefix`, test `TestUnknownPrefixLinks`.

The tier's precision gate on the corpora is the opt-in test
`TestUnknownPrefixStripOracle` (`internal/extract/clients`): set
`GRAPHVEIN_UP_ORACLE_SNAPSHOTS` to a directory holding one
`<corpus>.ndjson` per corpus, each written by `graphvein index <corpus
checkout> -repository <corpus> -emit <dir>/<corpus>.ndjson`. It strips the
first one, then two segments of every known route path into an unknown
prefix and matches again every alternative the corpus links today (its
existing target is the truth: any other link fails the test, and no
alternative unmatched today may link), then matches every corpus's
unmatched alternatives against the entries of the other corpora (any link
fails: wrong by construction). `TestUnknownPrefixPartialStripOracle`
(same variable) strips the routes of one file at a time and
keeps every other route known, so the existing tiers compete: K = 1 and 2
(the first segments) and an `above` variant (the segment after the first
one, which stays known as the entry's `above`); today's links into the
stripped file are the truth, every link out of it must stay (or become
`ambiguous` through UP-22), no alternative unmatched today may link, and
the counts are logged per target framework. Known gaps: an Express, FastAPI or Axum route reaches
this tier only once their route side stores entries (rows UP-5..UP-7); a
final catch-all entry is not checked for call parameters that may hold
another entry's literal (row LF-2 holds for `paths` only).

A Next.js route whose `basePath` is not read (row NX-R4) is not a
candidate of this tier: its entries stay in `paths` and only an
unresolved-base call reaches it, in the existing tiers. By decision U6 of
2026-11-23 such a link is aligned with row UP-19 (row NX-L1 of
docs/extract/routes.md): `match: suffix`, `route_prefix: unresolved`,
confidence 0.6, `assumes` NX-V1, UP-V1, UP-V2 on the path entry and the
call. Which route the call links to is unchanged.

### Unknown-prefix tier claim contract (client matcher)

Copied from the public claim contract's client matcher rows and its
default row; `TestUnknownPrefixMatcherContract` keeps this table, the
public one and the code table (`UnknownPrefixMatcherRows`) 1:1.

| id | modelled form | facts claimed | refusal (to D) / diagnostic |
|---|---|---|---|
| UP-13 | a call alternative the existing tiers (exact, origin, suffix; ADR 0018) leave without a candidate | the `unresolved_prefix_paths` entries become its candidates; an alternative with any existing candidate (linked, ambiguous or test-only) is never matched against them, so no existing edge changes, except as row UP-22 states | an alternative a Next.js literal rewrite withholds (row NX-L3): no candidate |
| UP-14 | an alternative whose path is known from its start: base `none`, `literal`, `constant` or `configured`, no literal origin | candidate when the call's segments are `above` + V + `template`: the call starts with `above` (route parameters take any call segment), V is a run of zero or more literal call segments (the unknown prefix), and the rest matches `template` by the existing segment rules (route parameters, final catch-all, optional final parameter) | a call parameter inside V |
| UP-15 | an alternative with base `unresolved` and an origin that is not `unresolved` | candidate when the entry has no `above` and the call's template matches `template` entirely (aligned: the call's unknown base stands for the route's unknown prefix, assumption UP-V2) | an entry with `above` (its unknown part does not start the path, so the call's base cannot stand for it); any other overlap of two unknown parts |
| UP-16 | anchoring and minimum evidence | a candidate matches at least two literal route segments (of `above` and `template`) with literal call segments, and `template`'s first segment is a literal or a parameter matched by a call parameter | fewer than two: no candidate (the alternative stays `unmatched`) |
| UP-17 | uniqueness | the alternative links only when exactly one route has an entry that matches it with at least one literal segment, before UP-16's minimum and whatever prefix V each match implies; routes are never ranked against each other by literal count in this tier | two or more such routes: `ambiguous`, candidates and `candidate_count` as today |
| UP-18 | method, host, slash form and scope | the existing rules: equal method, ANY, client HEAD to a GET route of Express, Axum, net/http; a net/http host route only for its host; a strict-slash router's entry only for a call of its own slash form (TOP-2 of 2026-11-18); production calls prefer production entries, test-only outcomes as today | - |
| UP-19 | the link | one `calls_route` edge, provenance `inferred`, confidence 0.6; the path entry records `match: "suffix"` and `route_prefix: "unresolved"`; the call carries `assumes` `UP-V1` (and `UP-V2` for UP-15) | - |
| UP-20 | refused alternatives | none: a literal origin (the route's origin is not known), unless row UP-21 admits it in the project link pass; `origin_resolution: unresolved` (rows BC-2, BC-3: exact only; never proven, a declaration included), a Next.js route (never a candidate here; revision of 2026-12-31: one whose `basePath` is a setting is linked by row NX-L4 of the Next.js contract, which knows that such a prefix is empty or a path) | - |
| UP-21 | project link pass: an alternative with a literal origin matched against the routes of another member, where a `consumes` entry of the call's consumer that covers it names that origin in `origins` (rows PL-R5, PL-L4 of the project link contract) and so names the provider | candidate as UP-14 reads a call known from its start (the declared origin stands for the provider's server; the prefix stays unknown); UP-16, UP-17 and UP-18 apply; a link is row UP-26 (PL-L7) | an origin no covering entry names (UP-20, PL-R5); the routes of the call's own member (as LF-1: no waiver) |
| UP-22 | an alternative whose every candidate in the existing tiers is tied only through paths ending in a final catch-all (an SPA or root fallback: `r.Get("/*", spa)`, `mux.Handle("/", ...)`, `app.get("*", ...)`), and an `unresolved_prefix_paths` entry matches it as rows UP-14, UP-15 and UP-18 read a call, with at least one literal segment (UP-17's competitor; UP-16's minimum is not needed for an ambiguity), on a production route (for a test call, any route) | `ambiguous`, as row LF-2 makes a catch-all ambiguous beside a more specific route: the candidates are the catch-alls and those routes, `candidate_count` as today; never linked to either (a router tries the route below the unknown prefix before the fallback) | only test-scope entries match a production call, or no entry matches with a literal segment: the catch-all link stands |
| UP-24 | T150: UP-14, UP-15 and UP-22 for an entry behind a value (GR-V11: rows UP-1 with a known `T`, UP-12 and UP-23) | the same candidates; the link has confidence 0.3 until such links are judged; for a call with base `unresolved` it assumes UP-V4 in place of UP-V2, which names both values, and the path entry records `route_prefix_setting` | the value is not one value (neither `prefix_setting` nor a hop); the call's base is a system outside (the code, or a committed file for its variable, gives it a host with a dot that is not the caller's own machine); the calls of the package below the same base expression reach routes behind two values, or one of them outside tests, with a literal segment, names an address no route of the repository has: no candidate; an entry that ends in a catch-all: no candidate of its own (it still makes another one ambiguous, UP-17); the layout does not say that the page belongs to the route's program: no candidate. It says so when that program is the only one with production routes, when its package directory holds the calling file, when its build holds a Go file of the calling file's package (the one that embeds the built pages), or when the package's other calls link to a route only that program serves (as row LF-4) |
| UP-27 | a production alternative that only test-scope paths match (in the existing tiers or as UP-18), and a production route without any stored path (`route_unmounted`, or a path that is withheld) whose own pattern matches the end of the call's path, or a part of it the whole call, with an equal method and at least one equal literal segment | `unmatched` in place of `test_only`: the route may serve the call at a path nothing reads, so "only test routes match" is not proven; the route is no candidate, no edge | a route an earlier mount hides (`shadowed_paths`), a route of a test: `test_only` stands |
| D | anything else | nothing: no entry, no candidate, no call-side reading; the route keeps its existing state (empty `paths`, the existing diagnostics and `unresolved_mounts`), and a call of a helper of any other shape keeps the ordinary evaluation |

## Unknown-prefix call side (T033 UP-C)

A frontend often builds every request URL through one helper that
prepends a base read from runtime configuration, as dozzle does:

```ts
const config = { maxLogs: 400, ...JSON.parse(text) };
export const withBase = (path: string) => `${config.base}${path}`;
fetch(withBase("/api/version"));
```

The bounded evaluator cannot read `config.base`, so such a call used to be
`dynamic` (a leading piece that is not an environment base). Row UP-39 of
the [unknown-prefix contract](../contract/claims/unknown-prefix-paths.md)
reads it as an unresolved base followed by the argument's path, only for
a closed list of helper shapes that prepend exactly one base value to
their argument: a helper bound at its module's top level with one plain
parameter whose body is exactly `return X + p` or ``return `${X}${p}` ``,
where `X` is a module-level `const` of the helper's own module (or a
member read of one) that is never written to and whose value the
evaluator does not read. The call then has base `unresolved`,
`base_expression` the spelling of `X` (`config.base`), resolution
`evaluated` and the helper in `helpers`, and it is matched as any call
with an unresolved base: the exact and suffix tiers first, then the
unknown-prefix tier's aligned row UP-15. `clients.base_paths` applies to it
as to any unresolved base. Every other helper, and every call row UP-40
refuses (an argument that is not a string starting with a literal `/`, a
base that is a parameter, a `let`, a call, an imported value or a value
written elsewhere, a helper inside a function), keeps the ordinary
evaluation. dozzle's modules call `withBase` without importing it:
unplugin-auto-import inserts the import at build time and commits the
declaration file `assets/auto-imports.d.ts` (`const withBase: typeof
import('./stores/config').withBase` inside `declare global`). Row UP-41
binds such an unbound name to that module's export, from a declaration
file carrying the plugin's generated header, for UP-39 only (the
declaration form is cached with the declaration file's syntax). Fixture:
`testdata/fixtures/unknown-prefix-helpers`, test
`TestUnknownPrefixHelpers`.

### Unknown-prefix call side claim contract

Copied from the public claim contract's call-side rows and its default
row; `TestUnknownPrefixCallContract` keeps this table, the public one and
the code table (`UnknownPrefixCallRows`) 1:1.

| id | modelled form | facts claimed | refusal (to D) / diagnostic |
|---|---|---|---|
| UP-39 | a call `H(a)` of a URL helper `H` bound at its module's top level (a `const` arrow or function expression, or a function declaration) with exactly one plain parameter `p` without a default, whose body is exactly `return X + p` or ``return `${X}${p}` `` (an arrow's expression body included): `p` used once, as the last piece, nothing before `X` or after `p`; `X` a member read `O.k` of a `const`, or a `const` itself, declared once at the top level of the helper's own module (not imported), never written to, whose value the bounded evaluator does not read (dozzle's `withBase`, `X` = `config.base`, `config` an object spreading the parsed page configuration); `a` evaluating to strings that each start with a literal `/` | the call's alternatives as for `a`, after a base `unresolved` whose `base_expression` is the spelling of `X` (resolution `evaluated`, `H` in `helpers`); the matcher reads them as any unresolved-base call: the existing tiers, then UP-15 | - |
| UP-40 | refused calls of a helper of UP-39's body shape | none (the ordinary evaluation stands; `dynamic` when it cannot read `X`): a helper not bound at its module's top level; `X` a parameter, a `let` or `var`, a call, an imported value, a value written elsewhere, or a `const` whose value the evaluator reads (a known object without the property is `undefined`, not a configured base); no argument, more than one, or a spread; an argument that is not a string starting with a literal `/` (a variable, an absolute URL, a relative path, a template starting with a substitution) | - |
| UP-41 | the helper of a UP-39 call reached through a declaration file generated by unplugin-auto-import (its leading comments hold `// Generated by unplugin-auto-import`): the callee is a name no binding of the calling file declares, and exactly one such file whose directory holds the calling file declares it inside `declare global { }` as `const NAME: typeof import('./module').NAME` (a relative module, the export of the same name; dozzle's `assets/auto-imports.d.ts`), the module resolving to a scanned file | the callee is that module's export, read by UP-39 and UP-40 only | any other reading of the helper (the call keeps the ordinary evaluation of an unbound name: `dynamic`); a declaration file without the header, another declaration form (`['NAME']`, a package module, another export name), a name two such files declare, a calling file outside the declaration file's directory |
| D | anything else | nothing: no entry, no candidate, no call-side reading; the route keeps its existing state (empty `paths`, the existing diagnostics and `unresolved_mounts`), and a call of a helper of any other shape keeps the ordinary evaluation |

## Path assumptions on links

A route path entry can rest on a path assumption of the route side
([routes](routes.md)): GR-V5 (a Go path served through a wrapper not
proven to keep it), RO-V1 (a FastAPI mount at an unknown prefix added
before the route may answer first), RO-V2 (an Express app or router
mounted earlier below the path's prefix may answer first), RO-V3 (a FastAPI
mount that covers the path, in an order the code does not show) or RO-V4 (one
made earlier, under a condition). A link through
such an entry rests on the same assumption, so it carries the ids exactly
as a link of the unknown-prefix tier carries UP-V1 and UP-V2:

- The matcher reads the `assumptions` of the route path entries through
  which the linked route won (its tier; production entries for a
  production call). When one of them rests on none, the link needs none
  (a path served without an assumption reaches the route); otherwise the
  link carries the union of their ids. In the unknown-prefix tier the
  same holds for the `unresolved_prefix_paths` entries that match under
  row UP-16.
- The ids go to the path entry's `assumes` and the call's `assumes`, after
  the Next.js (NX-V1, NX-V3) or unknown-prefix (UP-V1, UP-V2) ones. The
  target is unchanged; the confidence too, but at most 0.3 under one without
  adjudicated claims (GR-V7 to GR-V10, RO-V3, RO-V4).
- They are shown wherever link assumptions are shown, with the route
  side's text: the caller reason `path_assumed` ([serve](../cli/serve.md)),
  the `assumptions` of a flow, architecture chain or change impact step,
  and in MCP answers as `route_path_assumptions` (ids, the texts in the
  envelope assumptions). A project link stores them in `assumes` and ends
  its assumption with `route path: assumes <ids>`
  ([project links](project-links.md)).

Fixture: `testdata/fixtures/link-path-assumptions` (RO-V1, RO-V2, GR-V5
in the exact tier, GR-V5 in the unknown-prefix tier, one route with a
wrapped and a plain entry), test `TestLinkPathAssumptions`.

## Committed bundler output (ADR 0085)

A file that a bundler wrote and the repository commits is still indexed,
but its client calls are not linked to routes: a bundle repeats the
requests of its sources, and minified code defeats the precision rules
above. A file is bundler output when its path matches a row below **and**
it is minified as a whole: lines of at least 1,000 bytes with at least one
`;` or `}` per 100 bytes hold at least half of its bytes (a long `data:`
URI or base64 string in a hand-written file is not dense code).

| Row | Bundler | Path layout |
|---|---|---|
| GB-1 | Next.js | `_next/static/` anywhere in the path, `.js` or `.mjs` |
| GB-2 | Vite (Rollup) | `assets/<name>-<hash>.js` (or `.mjs`), an 8-character `[A-Za-z0-9_-]` hash with a digit or capital letter (a lower-case word such as `user-settings.js` is no hash) |
| GB-3 | webpack (Create React App) | `static/js/<name>.<hash>.js` or `.chunk.js`, exactly 8 hex digits (CRA's default) |
| GB-U | anything else, a layout path whose file is not minified included | every rule above, unchanged |

Each call of such a file is a `client_call` with `status: "generated"` and
`generated_output: "GB-n"`; its path entries with a template have status
`generated`, no candidates and no `calls_route` edge. A wrapper's own
request keeps status `wrapper`. One info diagnostic per file with calls,
`client_calls_generated_output`, names the bundler, the row, the evidence
and the count. `clients.link_generated_output: true` in
[graphvein.yaml](../config.md) links them by the ordinary rules (no
diagnostic); it is read on every link pass. The project link pass keeps
the member's own result for a `generated` call (PL-R1). Fixture:
`testdata/fixtures/generated-bundle-output`, test
`TestGeneratedBundleOutput`.

## Next.js routes and SWR (T024a, ADR 0077)

Next.js route handlers and Pages Router API routes (`framework` `nextjs`,
`nextjs_pages`) join the candidates under the rules above, with the
additions of `docs/extract/routes.md` ("Matching (rows NX-L1..NX-L3)"): the
same-origin rule (a literal-origin alternative never matches them), `HEAD`
to a route `GET`, unresolved-base routes only for unresolved-base calls,
literal rewrites (`nextjs_rewrite` on the path entry: a rule that may match
withholds the project's candidates unless Next.js's rewrite order proves
the destination, which is then matched instead, T024a2), and
`assumes: ["NX-V1"]` (re-routed by an afterFiles or fallback rule also
`NX-V3`) on linked calls. `useSWR(k, f)` / `useSWRImmutable(k, f)` from
`swr` become `client_call` nodes with `library: swr` (row NX-L2) when `k`
is a literal or bounded const, or a key the bounded evaluator reads as
strings (a `null` alternative drops out), and `f` a resolved fetch wrapper
forwarding its first parameter unchanged as the URL of a fetch without
options, or an inline arrow whose expression body starts with a fetch or
axios GET of its one parameter (that request's own node becomes
`status: wrapper`); rows SK-1 to SK-7 of "Client classes and SWR fetchers"
read more keys and fetchers. Other SWR calls give the info diagnostic
`swr_call_unread`.

## Build-time constant bases

extractors-47 (T022 MR-B6c), additive. A bundler define such as webpack
`DefinePlugin({__API_URL__: ...})` replaces a bare identifier at build time;
the source only declares its type, `declare const __API_URL__: string` in a
declaration file. Such a constant used as a URL base is recorded as an
unresolved base whose `base_expression` is its name, never a value. Bases
from URL objects supply only the origin: an absolute-path input discards
the base's path (WHATWG), so the object's path stays whole.

A build-time constant is a name declared by `declare const NAME: string`
(type exactly `string`, no initializer) at the top level of a script
declaration file (`.d.ts`, `.d.mts`, `.d.cts` without top-level
import/export) or inside `declare global { const NAME: string }` of any
declaration file, that is unbound at the use site and has no value
definition in the repository: no top-level value declaration of NAME in any
other JS/TS file (module or script) and no assignment to
`globalThis`/`window`/`self`/`global` `.NAME` (or a string subscript).
"Base-shaped" below means an environment member, a module const bound to
one (the existing rules), or a build-time constant.

| Row | Form | Claim |
|---|---|---|
| BC-1 | a build-time constant as the leading piece before a slash (template, concatenation; also the one leading base of fetch wrappers) | base `unresolved`, `base_expression` its name; matched as any unresolved base (exact 0.9, suffix 0.6, the unresolved-base guards) |
| BC-2 | a URL object `new URL(path, E)` with an absolute-path input and E base-shaped, every authority assignment (if any) also from E | `origin_resolution` unresolved, base `unresolved`, `base_expression` E's spelling; exact matching only, confidence 0.7 |
| BC-3 | a URL object whose `protocol` and `host` are both assigned as `u.protocol = A.protocol; u.host = A.host` (further `hostname`/`port` the same way) from `const A = new URL(E)` (one argument, E base-shaped, same block, declared before, A referenced only by such reads) | as BC-2; the object's own origin (literal or second argument) is not a source |
| BC-4 | an Orval call whose proven mutator composes the generated URL by BC-1, BC-2 or BC-3 | the call's base and `base_expression` are the mutator's |
| BC-U | anything else: another declared type, `let`/`var`, a module-scoped `declare const`, a value definition, a local binding of the name, an authority part from another source (a literal origin with only some properties assigned, two different constants, a rewritten or escaping A, an unknown second argument) | the existing rules: an unbound identifier stays dynamic; a URL object keeps base `none` with its unresolved origin, or stays dynamic |

The base supplies only the origin, so BC-2/BC-3 alternatives never use the
suffix tier (their origin is unresolved) and link exact at 0.7. The
unresolved-base guards (the leading-parameter anchor and the literal-free
route exclusion) still apply to them, as to merged alternatives (ADR 0018):
stored attributes cannot tell an origin-only base from one that supplies
path segments, so a route starting with a parameter, or without a literal
segment, is not a candidate (conservative recall loss). `clients.base_paths` never
applies to them. Each row has calls in `testdata/fixtures/build-constants`
(`TestBuildConstantBases` checks the calls against these rows and the rows
against this table). Known gaps: the assumption is that the declaration is
in the compilation that includes the call (tsconfig `include` and `files`
are not read); a value the bundler's configuration writes is read by row
BV-1 (and by `graphvein project suggest`, rows SG-D1, SG-D2); with protocol and host
assigned, a port of the original origin survives when E's host has no port
(the host setter keeps it), which the unresolved origin does not record;
`Object.defineProperty(globalThis, ...)` and other runtime definitions are
not value definitions here.

## Client env-base forms (T086)

extractors-65, additive (T050 piece U2, section 5.4; ADR 0018 revision
note, Proposed). The table `client-env-base-forms` widens what is
base-shaped (row CP-5 and the rules above) by three forms the langflow
documentation examples use. Each accepted form is an unresolved base
matched as any other (exact 0.9, suffix 0.6, the unresolved-base guards);
a form no row names keeps the rules above (row EB-D). EB-2 and EB-3 are
link-time checks over the cached URL syntax; EB-3 reads the regex literal,
which the URL syntax now keeps in `Name` (the cached initializer has no
source text), a parse-time cache change.

| Row | Form | Claim |
|---|---|---|
| EB-2 | a chain `A ?? B ?? … ?? L` or `A \|\| B \|\| … \|\| L` of three or more operands (one operator throughout, any association and parentheses), every operand but the last an environment member (`process.env.X`, `import.meta.env.X`), the last a string literal that is `""` or a loopback origin (`http://` or `https://`, then `localhost`, `127.0.0.1` or `[::1]`, an optional `:` and port digits, nothing after) | base-shaped, as row CP-5's two-operand form: `base` `unresolved`, `base_expression` the chain's spelling at the request site |
| EB-3 | `X.replace(R, "")` where `X` is an environment member with a literal fallback that row CP-5 or EB-2 admits, `R` the regex literal `/\/$/` or `/\/+$/` (no flags or the `g` flag) and the replacement the string literal `""` | base-shaped; `base_expression` the whole spelling at the request site |
| EB-4 | a function-local `const` (one identifier declarator, before its use unless the use is in a nested function, not shadowed at the use: the local-const rule above) whose initializer is an EB-2 or EB-3 form | base-shaped; `base_expression` the const's name at the request site (row CP-5's two-operand form and a bare member keep the existing evaluation) |
| EB-R1 | `http://` or `https://` followed directly by a dynamic piece (`` `https://${E}/x` ``, `E` an environment member, base or parameter; the dropped T050 EB-1 form) | none: the template stays null, as today |
| EB-D | anything else: an operand that is no environment member; a last operand that is no literal; mixed `??` and `\|\|`; any other fallback literal (an external origin, which may send the request to another server; a path, see below; a path without a leading slash; a loopback origin with a path or a trailing slash); `X.replace` with a bare environment member `X` (no literal fallback); any other `replace` pattern (a string `"/"` removes the first slash, the one in `https://` included), flags or replacement; other methods (`replaceAll`, `slice`, `trim`); `let`/`var`, a const declared after its use, a shadowed name | the rules above, unchanged: a leading dynamic piece that is not base-shaped makes the alternative `dynamic` with a null template |

Path fallbacks (T086 Revision 1, from T081's oracle). With
`process.env.X || '/base'` and X unset the request is `/base/x` on the
page origin; with X set it is X followed by `/x`, and X may carry its own
path. The paths of the two readings differ, so no rule proves one path for
every reading and no exact (or suffix) tier is claimed: a path fallback is
no base, in row CP-5's two-operand form and in EB-2 chains alike, and the
call is `dynamic`. This changes the one call of the T081 fixture that had
it (`client-precision-u0` `env.ts:5`, before linked exactly to
`/t081-env`, Node sending `/base/t081-env`).

Rule 11 check (Node, ECMAScript and WHATWG URL): a set `process.env`
value is always a string and an unset one is `undefined`; `??` falls back
only on `undefined` and `null`, `||` also on `""`; a set but empty
variable gives `""` under `??`, which leaves the path page-relative and
the same; `String.prototype.replace` with a regex replaces its matches (one
for an end-anchored pattern, so `g` changes nothing) and with a string
pattern only the first occurrence; the `m` flag lets `$` match before a
line break and is refused. `X.replace` on an unset bare member throws, but
`X?.replace` gives `undefined` (the request path `undefined/x`, page
relative) and the cached syntax does not keep the optional chain, so EB-3
requires a literal fallback. The fixture `testdata/fixtures/client-env-base-forms`
has calls for every row (`TestEBContract` keeps this table and the code
table `clients.EnvBaseRows` 1:1, checks every call against its row and
that every row's branch reports), and `TestEBNodeOracle` runs its own
functions in Node with every environment variable unset, empty, set to an
origin and set to an origin with a trailing slash: every linked call's path
must be the template under every reading, except that a base without
EB-3's trailing-slash removal assumes no trailing slash (the unresolved-base
rule; those readings are counted, not hidden). Known gaps: a chain whose
environment variables hold different kinds of values (one a full URL, one
a host) is read as any unresolved base; the spelling of row CP-5's
two-operand form bound to a local const stays empty (`base_expression`
`""`), as before.

## What a call sends (T029)

Rows SD-1..SD-5 of the [shape differences claims](../contract/claims/shape-differences.md),
additive, link time over the cached client syntax (no new cached syntax).
After client linking, a client_call whose `wrapper` is null and whose
status is not `wrapper` gets the attribute `sends` (version 1) when the
keys it sends are proven:

- a fetch with a literal JSON body: an init object literal (no spread,
  computed key or method) with `headers` holding exactly one literal
  `Content-Type: application/json` and `body: JSON.stringify({...})`
  (row SD-2); nested object literals are read one level at a time;
- a fetch whose URL template ends in `?${new URLSearchParams({...})}`
  (row SD-3);
- a proven hey-api request in a generated operation whose
  `Options<TData>` type is read: the required properties of `TData`'s
  `body` (row SD-4) and `query` (row SD-5) types.

A literal object is `complete` when it has no spread, computed key,
method or accessor; a typed part never is. The server compares `sends`
with the linked route's stored shape when it presents the link
([serve](../cli/serve.md), `shape_differences`). Every other call form
records nothing.

## Parameter writes (T082 PW)

extractors-65. A wrapper forwards one of its own parameters to the
request it sends (an HTTP client wrapper, above, or a Tauri invoke wrapper,
[Tauri commands](tauri-commands.md#linking)); the wrapper invocation then
reads the caller's argument in its place. That is true only when the
wrapper never writes the parameter. The TypeScript/JavaScript extractor
records, at parse time, which parameters of each emitted function or method
are written anywhere in its source (parameter list and body, nested
functions included), as the flag `Written` of the cached
`ClientParameter` (`RouteFacts.Parameters`, named parameters only: only a
named parameter can be forwarded). The test is by name, not by binding: a
write to a nested function's own binding of the same name also counts
(under-claim, never a hidden write). Targets are read through
parentheses, non-null assertions (`x!`), `as` and `satisfies` expressions
and `<T>x` assertions.

### Parameter-write claim contract

| Row | Form | Claim |
|---|---|---|
| PW-1 | an assignment `=` whose target is the name | the parameter of that name is written |
| PW-2 | a compound assignment (`+= -= *= /= %= **= <<= >>= >>>= &= \|= ^= &&= \|\|= ??=`) whose target is the name | written |
| PW-3 | an update `++` / `--`, prefix or postfix, of the name | written |
| PW-4 | the name inside a destructuring assignment target: an array or object pattern element, a `key: target` pair value (computed keys included, the key itself only read), the left side of a default (`[x = d]`, `{ x = d }`), a rest element, nested patterns | written |
| PW-5 | the name in a `for (… in …)`, `for (… of …)` or `for await (… of …)` head, assigned or declared (`var`, `let`, `const`, patterns included) | written |
| PW-6 | `delete` of the name | written |
| PW-7 | a declaration of the name in the function: a variable declarator with an initializer (`var`, `let`, `const`, `using`; a destructuring declarator binding the name), a function, generator, class, enum or namespace declaration | written (a `var` or function redeclaration assigns the parameter; a nested shadow counts too) |
| PW-8 | an `arguments` reference whose nearest enclosing non-arrow function is this function | every parameter of the function is written (`arguments[i] = v` writes a parameter in sloppy mode, and the object can escape) |
| PW-9 | a direct `eval` reference or a `with` statement in the function | every parameter of the function and of every function enclosing it is written |
| PW-10 | a file tree-sitter recovered from invalid syntax, an `ERROR` node in the function, an identifier spelled with an escape (`c\u{6D}d`) | every parameter of the file's functions (recovered file), or of the function and every function enclosing it, is written |
| PW-N | a member or subscript target (`x.y = v`, `x[0] = v`, `delete x.y`), a read, a nested function's or catch clause's parameter of the same name, a declarator without an initializer (`let x;`), the parameter's own default value | no write recorded (a member write changes the object, not the binding the wrapper forwards) |
| PW-C1 | HTTP client wrapper shape (`wrapperShape`): a written parameter in the URL pieces, the method or the options the request reads | not a wrapper: the inner call stays an ordinary request, and its invocations give no wrapper-derived client calls |
| PW-C2 | Tauri invoke wrapper (I2): a written command parameter | not a wrapper (replaces the T015c2 link-time lexer) |
| PW-U | anything else in a write position: a target of any other node kind | every parameter of the function and of every function enclosing it is written (fail closed) |

Every branch reports its row (`TestPWContract` keeps this table and the
code table `typescript.ParameterWriteRows` 1:1 and checks every row has a
tagged branch); the fixture `testdata/fixtures/parameter-writes` reaches
every row.

## Fetch init identifier (T085 FI)

extractors-65, additive (T050 piece U1, section 5.3; ADR 0029 revision
note, Proposed). A direct fetch whose init argument is a plain identifier
`O` gets its method from `O`'s object-literal initializer when the rows
below prove that the object fetch reads is that initializer; any form no
row admits keeps the method `dynamic` as before. Path, base, tier and
confidence are unchanged: only the method (and so the candidate routes) of
an otherwise dynamic-method call changes. The rows read cached syntax only
(the binding's initializer, its `Constant`/`Single` flags and the reference
flag `URLBinding.Escaped` of row CP-1); no new cached field.

Real semantics (rule 11, checked against the Fetch standard and Node 22 and
24, `new Request(u, init)`): the init is converted as a WebIDL dictionary,
so `method` and `body` are read with `[[Get]]` (through the prototype chain
and accessors), a member whose value is `undefined` counts as absent, and
the constructor throws a `TypeError` when the method is `GET` or `HEAD` and
the body is present and not `null`. Two differences from T050 5.3 follow
from that and are recorded here: the GET/HEAD refusal reads the body as
the method is read (own entries and proven spreads, source order) and does
not refuse a body proven `null` or `undefined`, and a top-level call placed
before `O`'s declaration outside any function is refused (the reference
throws before fetch runs).

### Fetch init members (T096 FIP)

extractors-65, a precision correction that may remove client links and
adds no claim (T096 Part A). Rows FI-5 to FI-14 read the init object the
fetch method evaluator reads for a direct fetch (an inline object, or the
initializer rows FI-1 and FI-2 admit) or for an applied HTTP client
wrapper (its init with the invocation's options frozen into it), once the
method is known: they refuse the forms for which `new Request(u, init)`
throws, or the request never reaches the server, checked against the
Fetch standard's Request constructor steps (as quoted in undici 7, the
`fetch` of Node 22 and 24) and against Node 22.23.5 and 24.22.3. Each
member is read as the method is (own entries and CP-1-proven spreads in
source order); a member whose value is `undefined` is absent (WebIDL
dictionary conversion), an unknown spread makes every member unknown, and
a member not proven harmless makes the method `dynamic` (the unknown
default: never a guessed value). A global name the rows read (`JSON`,
`String`, `FormData`, `URLSearchParams`, `Blob`, `File`, `Headers`) in a
wrapper's init is resolved in the file that writes it,
when the invocation's options are frozen into the init (the cached
syntax keeps it as a `fetch_global` reference, never a value). A wrapper's recognition (`wrapperShape`)
does not read these rows. The rows read cached syntax only; no new cached
field. The string content of run-time values (a header value, a URL
piece) is never proven: a value that throws only for some run-time text
is a known gap, as an invalid URL is.

### Fetch init member proofs (T111)

extractors-66, additive: two proofs that let rows FI-11, FI-13 and FI-6
to FI-14 admit members they refused before, checked against TypeScript's
and JavaScript's binding semantics and Node 24.22.2's `new Request(u,
init)`. A TypeScript annotation (`body: string`, `credentials:
RequestCredentials`) is no proof: an `any` value, an `as` cast,
`// @ts-ignore` and JavaScript callers compile, and the constructor then
throws, so annotations stay unread. Row FI-15 reads a block `let` that
nothing writes as a const, from the cached flag `URLBinding.Unwritten`
(set from the same walk as row QM-1's appending writes; a parse-time
cache change). Row FI-16 reads an HTTP client wrapper's init members in
the wrapper's own file and scope, where its fetch runs, instead of in the
invoking file (a link-time change; no cached field).

Revision 1 (precision correction): a binding that holds the same object
at every read does not hold the same object content. Rows FI-11, FI-13
and FI-15 read a bound value only under row CP-1's guard, as row FI-13
already stated and the code did not apply: a binding with a reference
that may change its object's content (a member write, update or
`delete`, `Object.assign` or any other call with it as an argument, an
alias, an export, a member call) is refused unless its initializer is a
primitive form of row FI-11 (a literal, template, `+` expression,
`String(…)`, `JSON.stringify(…)`, a conditional of such forms, or a fixed
binding of one), which no reference can change. The reference that is a
property value of the direct fetch's own inline init (`fetch(u,
{headers: H})`, `{ body }`) is the read itself, not an escape; that is
the cached flag `URLBinding.ContentEscaped` (row CP-1's `Escaped`
without those references; a parse-time cache change in extractors-67). This removes claims for `const` objects too,
which main claimed before T111.

Revision 2 (row FI-17, developer decision of 2026-12-03): the one
closed form of a content-changing reference that cannot make a body
throw. A `new FormData()` or `new URLSearchParams()` (no argument, the
global constructor) read as a body whose other references are only the
statements `b.append(x, y)`, `b.set(x, y)` and `b.delete(x)` is proven
no stream: the built-in mutators validate their arguments when called
(a three-argument FormData `append` with a non-Blob value throws there)
and cannot replace the prototype, and Node 24.22.2 sends every such
body (2416 combinations of argument values and methods) with the method
and URL as written. Those statements mark the cached flag
`URLBinding.BodyMutated` instead of `ContentEscaped` (a parse-time cache
change in extractors-67); every other reader (row
FI-13 headers, primitive reads, init objects) refuses a binding with
either flag, so `new Headers()` with `set` stays refused.

Revision 3 (rows FI-17 and FI-18, completing the same decision): on a
FormData the three-argument `append`/`set` whose value is written as
`new Blob(…)` or `new File(…)` (the globals) cannot throw for its value
and cannot make the body a stream (the cached `URLBinding.BodyBlobs`
names the constructors, which the reader checks unbound in the file);
and a row FI-17 body may be read through a `const` init object whose
only references are direct fetch init arguments (the cached flag
`URLBinding.InitBody`, counted instead of `ContentEscaped`; every other
reader refuses it). Node 24.22.2 sends every such body (10696
combinations) with the method and URL as written. Both are parse-time
cache changes in extractors-67.

Revision 4 (after a focused verification; refusals only, each also a
correction of claims made before T111): a name the rows read as the
global (`FormData`, `URLSearchParams`, `Blob`, `File`, `Headers`,
`Request`, `JSON`, `String`) counts as bound in the file, besides any
binding of its scopes, when the file holds a function or class
expression or declaration of that name anywhere (a named function or
class expression binds its own name inside itself, which the scopes did
not record), assigns that property of `globalThis`, `window`, `self` or
`global` (plain, compound or logical assignment, member or string
subscript), or calls `Object.assign`, `Object.defineProperty`,
`Object.defineProperties`, `Object.setPrototypeOf`, `Reflect.set` or
`Reflect.defineProperty` on one of those objects (every name): the
cached `RouteFacts.GlobalShadows`, a parse-time cache change in
extractors-67. A top-level `var` of the name is a binding of
the file already. Known gap: another file that replaces the global
(`globalThis.FormData = …` in a polyfill or setup module, or a script's
top-level `var FormData`) is not read; the rows read only the calling
file (and, for a wrapper's frozen members, the wrapper's file). Row FI-11
reads object and array literal bodies only in the plain forms Node
converts without throwing, and row FI-19 refuses the default `GET` of an
input that may be a `Request`.

### Fetch init identifier claim contract

| Row | Form | Claim |
|---|---|---|
| FI-1 | a direct fetch (bare unbound `fetch`, `window.`/`globalThis.`/`self.fetch`) whose init argument is a plain identifier `O` that resolves to a `const` with one identifier declarator, initialised with an object literal (through parentheses and type assertions), declared at the top level of the call's own file | the method is read from `O`'s initializer as an inline init is read (own `method` entries and CP-1-proven spreads in source order; no `method` or `undefined` means GET; values normalised as row CP-2 states); `method_expression` cleared; path, base and tier unchanged. Refused (method `dynamic` as before): `O` imported; `O` exported (`export const`, `export {O}`, `export default O`, a `module.exports`/`exports.` assignment: such a binding is escaped, row FI-3); `let`/`var`; destructuring; a parameter, function or class binding; several declarators; an initializer that is not an object literal (a conditional, a call, an identifier); a non-computed `__proto__` key (identifier or string); any entry that is a method, getter, setter or computed key, or a property whose value is a function, arrow or class; a call outside any function placed before the declaration; the method resolving to `GET` or `HEAD` while the body, read as the method is, is present and not proven `null` or `undefined` (an unknown body included) |
| FI-2 | as FI-1, but `O` is a `const` of the call's function or block scope or an enclosing one (not the top level), under the existing local-const rule: declared before the call, or the call inside a function nested in `O`'s scope | as FI-1, with the same refusals | `O` declared after the call outside a nested function, or in a sibling scope (no binding of `O` is visible at the call): method `dynamic`; the binding visible at the call is the one read (a shadowing parameter, a pattern name of row CP-7 included, `let` or other binding refuses, a shadowing `const` is read itself) |
| FI-3 | the mutation and escape guard of `O` for FI-1 and FI-2 (spread sources and member reads keep row CP-1, the same flag) | `O` is admitted only when every reference other than its declaration, in its whole lexical scope (after the call and inside nested and hoisted functions included; type queries `typeof O` excepted), is (a) the init argument of a direct fetch, (b) a spread source `{...O}` in an object literal, or (c) a member read `O.k`/`O[k]`/`O.k.j` that is no assignment target, update or `delete` operand and no callee. Any other reference (a member write, update or `delete`; `Object.assign`/`defineProperty`/`defineProperties`/`setPrototypeOf` or any other call with `O` as an argument; `O` returned, thrown, yielded, stored in an object, array or another binding; `O.k(...)`; a nested function doing any of these) and any export: method `dynamic` |
| FI-4 | an HTTP client wrapper applied at an invocation (its options frozen into the wrapper's fetch init), an SWR inline fetcher, and axios or Angular config identifiers | none: wrappers keep `wrapperShape`'s object-literal requirement, because the wrapper's method is evaluated at the invocation in the caller's file and scope (an identifier there would capture the caller's binding of that name); axios and Angular configs keep their own rules |
| FI-5 | (T096) the init object of a direct fetch written inline at the call (an object literal), or the init an HTTP client wrapper's request builds with an invocation's options frozen into it (row FI-4), whose method resolves to `GET` or `HEAD` | the method is `dynamic` when the body, read as the method is (own `body` entries and CP-1-proven spreads in source order; an unknown spread is an unknown body), is present and not proven `null` or `undefined`: the Request constructor throws (Fetch standard, Request constructor step 34), so no request is sent. An absent body, or one proven `null` or `undefined`, keeps the method. Before T096 only an init identifier was refused this way (row FI-1) |
| FI-6 | (T096) the init member `window` | harmless only when absent, `undefined` or `null`; any other value (an object, the global `window`, an unknown value) makes the method `dynamic` (step 10 throws) |
| FI-7 | (T096) the init member `mode` | harmless only when absent, `undefined` or a known string `same-origin`, `cors`, or `no-cors` with the method `GET`, `HEAD` or `POST`; `navigate` (step 17), `no-cors` with any other method (step 31: no CORS-safelisted method), any other value (a string outside the WebIDL enumeration `RequestMode`, `null`, a number) and an unknown value make the method `dynamic` |
| FI-8 | (T096) the init members `credentials` (`omit`, `same-origin`, `include`), `redirect` (`follow`, `error`, `manual`), `referrerPolicy` (`""`, `no-referrer`, `no-referrer-when-downgrade`, `same-origin`, `origin`, `strict-origin`, `origin-when-cross-origin`, `strict-origin-when-cross-origin`, `unsafe-url`) and `priority` (`high`, `low`, `auto`) | each harmless only when absent, `undefined` or a known string of its enumeration; any other value, an unknown one included, makes the method `dynamic`: WebIDL enumeration conversion throws (Node 22 ignores `priority`; Node 24 throws, as browsers that implement it do) |
| FI-9 | (T096) the init member `cache` | harmless only when absent, `undefined` or one of `default`, `no-store`, `reload`, `no-cache`, `force-cache`; `only-if-cached` makes the method `dynamic` with any mode (with a mode other than `same-origin` step 21 throws; with `same-origin` the fetch answers from the HTTP cache only and never contacts the server); any other value, an unknown one included, makes the method `dynamic` (enumeration `RequestCache`) |
| FI-10 | (T096) the init member `referrer` | harmless only when absent, `undefined`, `""` or `about:client`; any other value (a relative URL, which Node cannot parse without a base while a browser resolves it against the page; an absolute URL; `null`, read as the string `null`; an unknown value) makes the method `dynamic`: step 14 throws for a referrer that does not parse, and the rows parse no URL |
| FI-11 | (T096) the init member `body`, present and not proven `null` or `undefined`, with any method | the body is proven no stream when its value is a string, number or boolean the evaluator knows, a template literal, a `+` expression, an object literal whose every entry is a data property with an identifier or string key other than `__proto__`, `toString` and `valueOf` (T111 Part B Revision 4: a method, accessor, computed or numeric key, spread or such a key refuses; Node 24.22.2 throws for an object with a throwing or non-callable `toString`, an async iterator or a stream prototype), an array literal whose every element is a primitive form (a literal, template, `+` or unary `-`/`+` expression, `String(…)`, `JSON.stringify(…)`, a conditional of such forms or a fixed binding of one) or such an object or array literal (Revision 4: the conversion joins the elements, so a symbol or an object whose `toString` throws makes the constructor throw), `JSON.stringify(…)` or `String(…)` with `JSON` or `String` bound nowhere in the file, `new FormData(…)`, `new URLSearchParams(…)`, `new Blob(…)` or `new File(…)` with the constructor bound nowhere in the file, a conditional expression whose two branches are proven, or a `const` with one declarator whose initializer is proven (through at most 4 such consts), under row CP-1's guard (T111 Revision 1: a bound initializer that is no primitive form, such as an object or array literal or `new FormData(…)`, is refused when a reference other than a property value of the direct fetch's inline init may change its content: a member write, `Object.assign`, passed to any call, an alias, an export, a member call; T111 Revision 2: row FI-17 admits a `new FormData()` or `new URLSearchParams()` filled only by `append`/`set`/`delete` statements). A body not proven so may be a `ReadableStream` (or a symbol, which throws): it makes the method `dynamic` unless `duplex` is `half`, `keepalive` is absent or proven falsy and `mode` is not `no-cors` (step 38 and body extraction: a stream body without `duplex`, with `keepalive` true or with a mode other than `cors` or `same-origin` throws) |
| FI-12 | (T096) the init member `duplex` | harmless only when absent, `undefined` or `half`; any other value, an unknown one included, makes the method `dynamic` (enumeration `RequestDuplex`) |
| FI-13 | (T096) the init member `headers` | harmless when absent or `undefined`; when an object literal (or a `const` bound to one that the evaluator reads, row CP-1's guard: since T111 Revision 1 applied to every bound headers value, `new Headers(…)` included, so a member write, `Object.assign`, a call argument, an alias, an export or a member call such as `h.append(…)` refuses; a property value of the direct fetch's inline init is the read itself) whose entries are data properties and spreads only (no method, accessor or computed key), each name written in it a valid header name (an HTTP token) and each value the evaluator knows a valid header value (no NUL, CR or LF, no code point above U+00FF); and when `new Headers(…)` with `Headers` bound nowhere in the file. Values of run-time content (a template with substitutions, a parameter, a spread source's entries) are read as URL pieces are: their content is not proven (known gap: a header value holding CR or LF at run time throws). Any other value (`null`, an array, a call, a member, an unknown identifier) makes the method `dynamic`: a value that is no object, or a sequence entry that is no name and value pair, throws |
| FI-14 | (T096 Revision 2) the init member `signal` | refuses the method only when its value is proven to be no `AbortSignal`, `null` or `undefined`: a value the evaluator knows to be a string, number, boolean or object literal, or the syntax of a string, template, number, boolean, object or array literal, a `+` expression, or a function, arrow or class expression; the Request constructor then throws a `TypeError` (step 29) on every run. Any other value (a parameter, `controller.signal`, `AbortSignal.timeout(…)`, a call, a member) keeps the method: an aborted signal only stops the request from being sent, which is conditional execution like any guard around the call, not a different target; and a value of the wrong type at run time is the same unproven run-time type the rows already leave as a known gap for header values (row FI-13). Before Revision 2 every signal but `null`, `undefined` and `AbortSignal.timeout(…)` refused |
| FI-15 | (T111) a binding rows FI-11 and FI-13 read in place of a `const` (a body or headers value, or a spread source's member, that is a plain identifier bound in the file) declared with `let` | read as a `const` with one declarator only when the `let` has one identifier declarator with an initializer, its declaration is a statement of a block (`{…}`: a function body or a nested block), and no write site of rows PW-1 to PW-7 of its name lies anywhere in that block other than its own declarator (closures and hoisted function declarations of the block included; a write after the call refuses too), and its value passes row CP-1's guard as a `const`'s does (rows FI-11 and FI-13, T111 Revision 1: an object whose content a reference may change refuses). Such a binding holds its initializer's value at every read, and a read before its declaration throws before any request. Refused (as before): a `let` written anywhere in its block, a `let` with several declarators or without an initializer, a top-level `let`, a `var`, a `let` in a `switch` case, a direct `eval` reference, a `with` statement, a recovered node or a write of unknown target in the block (rows PW-9, PW-10, PW-U), a file row CP-10 marks, and a file tree-sitter recovered from invalid syntax |
| FI-16 | (T111) an HTTP client wrapper's own fetch init (row FI-4) whose member `window`, `mode`, `credentials`, `redirect`, `referrerPolicy`, `priority`, `cache`, `referrer`, `duplex`, `keepalive`, `body`, `headers` or `signal` is an identifier, call, member read, conditional, binary or parenthesized expression that reads no parameter of the wrapper | the value is evaluated when the wrapper is recognised, in the wrapper's file and at its fetch call's scope, by the fetch evaluator a direct fetch there uses; when every value it proves is a known string, number, boolean, `null` or `undefined` (a helper call returning `"include"` or `undefined`, a const of several values), the frozen init carries that set of values and rows FI-6 to FI-14 read it at each invocation (as they read a direct fetch's member). Any other value (an unknown or object value, a helper with an unknown branch, a value reading a parameter, which each invocation substitutes) keeps the frozen syntax read in the invoking file, as before T111 |
| FI-17 | (T111 Part B Revision 2) a body read of row FI-11 (directly, or through row FI-15's `let`) of a plain identifier bound in the file by a `const` (or a `let` row FI-15 admits) with one declarator whose initializer is `new FormData()` or `new URLSearchParams()` with no argument (parentheses optional) and the constructor name bound nowhere in the file (no local declaration, import or parameter: the global is meant) | the body is proven no stream when every reference of the binding other than its declaration (anywhere in its scope, closures and calls after the fetch included) is either a property value of the direct fetch's own inline init (as row FI-11 admits it) or an expression statement that is exactly `b.append(x, y)`, `b.set(x, y)` or `b.delete(x)`: a plain member callee (no optional chain `?.`, no computed key, no type arguments), exactly two arguments for `append` and `set` and one for `delete`, no spread argument (cached flag `URLBinding.BodyMutated`, with `ContentEscaped` unset); (T111 Part B Revision 3) on a `new FormData()` also `b.append(x, V, n)` and `b.set(x, V, n)` whose second argument `V` is written directly as `new Blob(…)` or `new File(…)`: a plain identifier constructor bound nowhere in the file, no type arguments, no spread argument (cached `URLBinding.BodyBlobs`); and (row FI-18) the `body` value of a const init object. Node 24.22.2 sends such a body with the method and URL as written for every argument value (a string, number, object, `undefined`, `null`, Blob or File); an argument that throws on string conversion (a Symbol) throws in the mutator, before the fetch runs. Node 24.22.2 also sends every three-argument form so admitted (10696 runs: Blob and File parts of strings, ArrayBuffers, typed arrays, DataViews and Buffers, with and without a type, names as a string, number or `undefined`; inline and through an init object); a Blob or File constructor that throws (a part that is no sequence, a File without a name) throws before the fetch runs. Refused (row FI-11 as before, method `dynamic` unless the stream conditions hold): `new Headers()` with `set`/`append`/`delete` (row FI-13: `set` with an invalid name throws), any other three-argument `append`/`set` (a string, number or object value throws; a Blob or File held in a variable, `new Blob(...parts)` with a spread, a `Blob` or `File` bound in the file, the three-argument form on a URLSearchParams), `delete` with two arguments, a constructor argument, an alias, the object passed to any call (`Object.setPrototypeOf` included: Node then throws), a member write, an optional call, a mutator call that is not a whole statement (an arrow expression body, `void`, a returned or assigned result), a spread argument, an export, the object stored in another object (an init object row FI-18 does not admit included), a constructor name bound in the file, a file row CP-10 marks. A `GET` or `HEAD` method with such a body stays refused by row FI-5 (row FI-1 for an init object) |
| FI-18 | (T111 Part B Revision 3) a body read of row FI-11 through an init object rows FI-1 and FI-2 admit (`const options = {…, body: b}; fetch(url, options)`, the shorthand `{…, body}` included) where `b` is a row FI-17 binding (`new FormData()` or `new URLSearchParams()`, the constructor global, filled only by row FI-17's statements or not at all) | the body is proven no stream when the reference is the `body` property value (a plain `body` key) of the object literal that is the whole initializer (through parentheses and type assertions) of a `const` with one identifier declarator, and that init object has no reference other than its declaration but the init argument of a direct fetch whose name is unbound at the call (cached flag `URLBinding.InitBody`, with `ContentEscaped` unset): the Request constructor only reads the init object, so it holds `b` at the fetch, as the fetch's own inline init does. This is stricter than row FI-3 for the init object: a member read (`const x = options.body`), a spread source (`{...options}`), a member write, a call argument, an export or a `let` init object refuses (the body read through such an init object is `dynamic`; Node throws when a body read out of it gets an async iterator prototype, or when its method is written to `GET`). The init object's own conditions (rows FI-1 to FI-3) and every row FI-17 condition on `b` stay. Refused as before: `b` under another key (`headers: b`, row FI-13), an init object nested in another object (row FI-D), `b` with any other reference, an object literal or any other non-FI-17 value held by the init object (row FI-11 under row CP-1's guard, a primitive form excepted) |
| FI-19 | (T111 Part B Revision 4) a fetch whose method is not written: no init, or an init (inline, or the initializer rows FI-1 and FI-2 admit) with no `method` entry or only `undefined` ones, which rows FI-1, FI-5 and FI-D read as `GET` | `GET` holds only when the input (the first argument, after a wrapper's or SWR fetcher's substitution) is proven no `Request` object: a string, number or template literal, a `+` expression, the page's own `location.href` or `location.origin` (row QM-3's forms, `window` or `location` unbound), or a value the URL evaluator proves to be a string (a URL object read as its serialization included), number, boolean, `null` or `undefined`. Any other input (`new Request(…)`, a binding holding one, a parameter, an unknown call or member) makes the method `dynamic`: the Request constructor keeps a `Request` input's own method when the init writes none (Fetch standard, Request constructor: the new request copies the input request, and only an init `method` replaces its method; Node 24.22.2 sends `fetch(new Request(u, {method: 'DELETE'}))` as `DELETE`). An init's own known method is read as before (rows FI-1, FI-5, CP-2) |
| FI-D | anything else: no init, an inline object init, any other nonliteral init (`undefined`, a call, a member expression); init members rows FI-6 to FI-14 do not name (`integrity`, `keepalive` with a body proven no stream, `method` (row CP-2), names the Fetch standard does not define, such as Node's `dispatcher`, which WebIDL dictionary conversion ignores) | the existing fetch init rules, unchanged |

Every branch reports its row (`TestFIContract` keeps this table and the
code table `clients.FetchInitIdentifierRows` 1:1, checks every row has a
tagged branch and every call of `testdata/fixtures/fetch-init-identifier`
against its row). The fixture's admitted inits are checked against Node's
`new Request(u, init).method` (`TestFINodeOracle`, an oracle on fixture
inputs only). T096 adds `inline.ts` (row FI-5) and `members.ts` (rows FI-6
to FI-14), and T111 adds `lets.ts`, `lets-eval.ts`, `lets-with.js` (row
FI-15), `wrapper-members.ts` and `credentials.ts` (row FI-16), and T111 Revision 1 adds `escapes.ts` (row CP-1's guard for bound bodies and headers), and T111 Revision 2 adds `mutators.ts` and `mutators-shadow.ts` (row FI-17), and T111 Revision 3 adds `init-bodies.ts` and `blob-shadow.ts` (rows FI-17 and FI-18), and T111 Revision 4 adds `shadow-expr.ts`, `shadow-global.ts`, `object-bodies.ts` and `request-input.ts` (rows FI-11, FI-13 and FI-19), whose calls the oracle runs too: a call the index claims must
not throw in Node. Known gaps: a polluted `Object.prototype.method` or
`body` (global code) is not modelled, as for inline inits; the run-time
content of header values and of URL pieces (row FI-13), and the run-time
type and abort state of a `signal` (row FI-14); a
`same-origin` mode with a cross-origin URL (a network error before any
request); a call inside `O`'s own initializer (a
reference in its temporal dead zone) is read as a call after the
declaration, as for spread sources; FI-4b (wrapper bodies with an options
identifier) is backlog.

## Query-only changes keep the path (T087 QM)

extractors-65, additive (T050 family QM, pieces U3a and U3b; ADR 0020
revision note, Proposed). Claim contract `client-url-incremental`. A write
that only appends after `?` or `#`, or changes only a URL object's query or
fragment, cannot change the path a call requests; the rows below read such
writes and keep the path the existing evaluator proves. Each row narrows
to the forms it names; any other form is evaluated exactly as before (row
QM-D). Confidence tiers are unchanged; every alternative keeps today's
query truncation.

Rule-11 check against the WHATWG URL standard (and Node's `URL`): in a URL
string the path ends at the first `?` or `#`, so text appended after one
of them lands in the query or the fragment; the `search` and `hash`
setters set only the query and the fragment, and the `URLSearchParams`
update steps behind `append`, `set`, `delete` and `sort` set only the
query (they strip trailing spaces only from an opaque path, which no
`http:` or `https:` URL has); a path-absolute input `/p` parsed against a
base keeps the base's scheme and authority and replaces the base's path,
query and fragment, so `new URL('/p', location.href)` and
`new URL('/p', location.origin)` request the page's origin with path `/p`
(a page whose URL is not `http:`/`https:` makes `new URL` throw: no
request is sent). The fixture's URLs are checked against Node's `URL`
(oracle on fixture inputs only).

| Row | Form | Claim | Refused (to QM-D) |
|---|---|---|---|
| QM-1 | a `let u = I` (one identifier declarator with an initializer, a direct statement of a `{ }` block, not of the top level), read by the call in the same function (not from a nested one), where the initializer evaluates to path alternatives P, `u` is written at least once, and every write to the name `u` anywhere in the declaring block (the parse-time parameter-write classification of T082, rows PW-1 to PW-7, applied to the name) is one of `u += S`, `u = u + S`, `` u = `${u}S…` ``, lies outside loops and functions nested in the block, and ends before the call; S's first piece is a literal starting with `?` or `#`, or S's first piece is another literal and every alternative of P has a literal `?` (writes in `if`/`else`, `try` and `switch` allowed) | the call's alternatives are P (query truncated as today), resolution `evaluated` | S starting with a dynamic piece or empty; S starting with another literal while some alternative of P has no `?` or is no string; any other write (`=` of another value, other compound operators, update, destructuring, `for` heads, `delete`, a redeclaration of the name, `eval`, `with`, a recovered file); a write in a loop, in a nested or hoisted function, or ending after the call; `var`; several declarators; a `let` in a `for` head or at the top level; a `let` never written (unread, as before) |
| QM-2 | a call of a URL helper H (a named function or a function bound to a `const`, with a node identity, not async or generator) whose path parameter `p` is plain (an identifier, no default, no destructuring, no rest), where H's own body (not nested functions) ends with a `return` (or is a concise arrow body), and every return of H's own body is `p`, `` `${p}` ``, `` `${p}?…` ``, `p + "?…"` (`+` chains whose second operand is a literal starting with `?`), a conditional of such forms, or a call of another QM-2 helper with `p` as that helper's path argument (a module-level or imported helper; at most three helpers in the chain); `p` is not written in H (T082 `ClientParameter.Written`: rows PW-1 to PW-10, which include `arguments` and direct `eval` in H) and no declaration in H's own body binds the name `p` | the call's alternatives are the argument's alternatives for `p` (every one a string; query truncated as today); H and every helper of the chain in `helpers` | a write to `p` in H; `arguments` or `eval` in H; a block-shadowed `p` (`let p`, `catch (p)`, a `for` head or a nested declaration of the name); any other return shape (`p.trim()`, `p + "/x"`, a fall-through end); a spread argument at or before `p`'s position, a missing argument; an argument alternative that is no string; a chain helper that is local to a function, mutated, or not QM-2 |
| QM-3 | an admitted URL object (row CP-4 and the URL-object rule above) `const u = new URL(I, W)` with no authority assignment, I evaluating to one string whose first piece is a literal starting with exactly one `/` (no `\`, no `%`, no dot segment, no whitespace), and W exactly `window.location.origin`, `window.location.href`, `window.location.toString()`, `location.origin` or `location.href`, where the root name (`window` or `location`) is bound nowhere in the file | base none, origin null, marked page-origin: an axios `baseURL` (config, instance or defaults), a hey-api client base and an Angular prefix do not apply; Next.js rewrites (NX-L3) and the matcher's rules apply as to any relative path | I relative (no leading `/`), protocol-relative (`//`), with a dot segment, `%` or `\`, or with an unresolved environment base; `window` or `location` bound in the file (the URL-object rule above still reads a bound object's literal origin, as before); `globalThis.location`, `self.location`, `document.baseURI` or any other W; an authority assignment to `u` |
| QM-4 | between the declaration and the serialization (`u.href`, `u.toString()`) of a URL object `u` the URL-object rule above admits (any row: an absolute input, QM-3 or an environment base): expression statements `u.searchParams.append(…)`, `u.searchParams.set(…)`, `u.searchParams.delete(…)`, `u.searchParams.sort(…)` and plain assignments `u.search = …`, `u.hash = …`, in the declaring block or a block nested in it (an `if`, `else`, `try` or loop body), outside functions | the proof stays valid: the path is unchanged; every other reference to `u` in its whole declaring block is checked as row CP-4 states. (T093) After such a statement the serialization may end in a query or a fragment (`?a=1`, `#x`): a piece appended to it (`u.href + S`, `` `${u}S` ``, `` `${u.toString()}S` ``, a QM-3 object with `u.search = q` included) whose first piece is not a literal starting with `?` or `#` makes the call `dynamic` (the text lands in the query or the fragment, not the path); an empty piece keeps the path, and a piece starting with `?` or `#` ends the check | any other reference: a write of `pathname`, `href` or another property (authority writes keep the existing rules), `u.searchParams` read into a binding or passed on, `u.searchParams.<other method>`, a QM-4 statement used as a value, inside a function or after the serialization, `u` passed to a call or captured |
| QM-5 | an HTTP client wrapper (the wrapper shape above, row PW-C1 included) whose URL is the wrapper's own URL parameter as its first piece, then literal text starting with `?` and any pieces after it | wrapper status at the inner site; each invocation's alternatives are the argument's paths (the suffix is the query, truncated) | any other suffix after the parameter (`` `${url}/events` ``, `` `${url}#x` ``, a dynamic piece right after the parameter); a parameter after a literal or base prefix (`` `/items/${id}?q=…` `` is a resource path and stays a request, as before) |
| QM-D | anything else | as before this section | - |

Every row has calls in `testdata/fixtures/client-url-incremental`
(`TestQMContract` keeps this table and the code table
`clients.IncrementalURLRows` 1:1, the default QM-D last, checks every
fixture call against its row independent of the golden, and that every
row's branch reports it; `TestQMNodeOracle` builds each fixture URL with
Node's WHATWG `URL` and compares the paths). QM-1 and QM-2 read cached
syntax (`URLBinding.Incremental` with its `Writes`, `URLHelper.Query` and
the helper parameters' T082 `Written` flags), QM-4 extends the cached
URL-object proof, QM-3 and QM-5 are link-time checks.

Executable helper reading (T093, a precision correction that may remove
links). The bounded evaluator's executable reading of a URL helper (the
rule this section's QM-2 falls back from when its proof does not apply,
and which QM-2 tries first) is refused, leaving the call `dynamic` unless
QM-2's own proof gives the path, when: a parameter of the helper is
written (`ClientParameter.Written`, rows PW-1 to PW-10 and PW-U: a write
inside a parameter default or a nested function included); the helper's
binding is reassigned (an assignment, compound assignment, update,
destructuring target or `for` head naming it, rows PW-1 to PW-6 read for
the binding's name and resolved to it: `H = ...` of a function
declaration, a live export reassigned in its own module), which marks the
binding `Mutated` as a member write does; or its own body can end without
a `return` (its last statement is neither a `return` nor an `if` whose
branches both end in one, recursively; a concise arrow body always
returns). Row CP-1's `Escaped` flag is not the test here: every call
`H(...)` is a reference CP-1 does not admit, so the flag is set for every
called helper; a reassignment is what can change the function a call
runs. Fixture `testdata/fixtures/client-url-incremental` (`exec.ts`).

## User-declared wrappers (T088)

ADR 0097, link time and configuration only (no cached syntax, extractors-65
unchanged). `clients.wrappers` in `graphvein.yaml` ([config](../config.md#clients))
declares functions the source cannot prove HTTP client wrappers. A
declaration replaces only the syntactic wrapper proof above: the
invocation is resolved by the existing module resolver, the URL and the
method are evaluated at the call site by the existing bounded evaluator,
and the parameter-write check (row PW-C1's `Written`) still applies to the
declared parameters. Every call and link it gives carries the assumption
`user_declared_wrapper`, whose text names the declaration.

### User-declared wrapper claim contract

| Row | Form | Claim |
|---|---|---|
| UD-C1 | `clients.wrappers` absent or `[]` | no declaration; every rule above unchanged, and the index inputs record nothing for the key |
| UD-C2 | an entry that is not a mapping, has a key other than `module`, `function`, `url`, `method`, `prefix`, lacks one of the first four, or holds a value of another form: `module` not a valid repository-relative path, `function` not an identifier, `url` not an integer index 0..15, `{argument, property}` or `{attribute}`, `method` not an HTTP token, `unknown`, `{argument, default}`, `{argument, property, default}` or `{attribute, default}`, an attribute in one of the two and an argument in the other, `prefix` not a path as `/api/v1` (a `/` alone or at its end included) (`default` a token or `unknown`; a token that is no RFC 9110 token, or `CONNECT`, `TRACE`, `TRACK`, is invalid) | the entry is ignored; warning `client_wrapper_invalid` on `graphvein.yaml` naming the entry's line and the reason; the other entries and keys load |
| UD-C3 | two or more valid entries with the same `module` and `function`, or that name one function through a re-export or by two of its names | all of them ignored; `client_wrapper_invalid` naming the lines |
| UD-R1 | a valid entry whose `module` is no indexed TypeScript/JavaScript file, or whose exported `function` resolves (module resolver `Export`, re-exports followed) to no repository callable with recorded parameters (no such export, type-only, external, ambiguous, a non-callable value) | unused; warning `client_wrapper_not_found` |
| UD-R2 | the parameter at the URL index, or at the method's argument index, is past the function's parameters, unnamed (a destructuring pattern, unless row UD-I5 reads it) or written (`ClientParameter.Written`, rows PW-1..PW-10, PW-U) | unused; warning `client_wrapper_refused` naming the parameter and why |
| UD-R3 | the declared function is already a wrapper the source proves (rules above); or a call of it has an address that rows HP-1 to HP-U read | the wrapper: its links, without the assumption, and the declaration is unused; info `client_wrapper_proven`. The call: it keeps the reading of the source, without the assumption, and the entry reads the other calls |
| UD-I1 | a call whose stored `calls` edge targets an admitted declared function (imports, aliases, re-exports, namespace members; a same-file plain call through the function's own binding, row LF-3), in a file of any scope | a `client_call` node: `library` `declared`, `wrapper` the function identity, `declared_wrapper` `{module, function}`, `assumes` ending with `user_declared_wrapper`; identity, `url_expression` and paths from the call's own URL argument text as for wrapper-derived calls; matched by the ordinary rules (tiers, unknown-prefix tier, `clients.base_paths`, committed bundler output, test scope) at their confidences. A call outside every function is read only for an entry that uses a form of ADR 0136 (`prefix`, `attribute`, a property the function unpacks); entries of the older forms read the calls they always read |
| UD-I2 | `url: N`: the call's argument N | the URL, evaluated by the bounded evaluator; a value it cannot fix stays `dynamic` (a leading base not followed by `/`, such as owncast's `${NEXT_PUBLIC_API_HOST}api/...`, is dynamic with a null template) |
| UD-I3 | `url: {argument: N, property: P}`: argument N an object literal with exactly one own `P` and no spread | `P`'s value is the URL, as UD-I2 |
| UD-I4 | the URL argument missing, a spread argument at or before the URL index, or for UD-I3 an argument that is not such an object literal | the URL is dynamic (null template), the call is still a node |
| UD-I5 | (ADR 0136) `{argument: N, property: P}`, in `url` or `method`, where the function's parameter N is an object pattern that takes P, by a name or in its rest, and none of whose names the function writes; a pattern that does not take P, or a name of which is written, is refused (row UD-R2) | the entry P of the argument the call gives, read as rows HP-1 to HP-U read an entry: also from a constant object and through a spread, unknown when a later spread is not read or code may write the object |
| UD-P1 | (ADR 0136) `prefix: /T`: a value of the path that starts with written text | the address is `/T`, one slash, and the path (`/api` with `/items` or `items` gives `/api/items`; a value that starts with `?` follows without a slash). The argument or attribute is read as in row UD-I5. `declared_wrapper` has `prefix`, and the assumption's text names it |
| UD-P2 | with `prefix`: a value that starts with a name or a base address, is empty, starts with a scheme, `//` or `.`, or starts with `/T` itself | that value is not read, so the call stays `dynamic`: the function may send it without the text. The start of a value is all its written text up to the first part that is not read (`/${API}/items`) |
| UD-E1 | (ADR 0136) `url: {attribute: A}`: an element of the declared component (a `renders` edge), with A on it, itself or in a spread that is read | a `client_call` node with `element: true` and the value of A as its path; `method: {attribute: M, default: D}` reads M the same way, D without it. A call `C(…)` of the component is no call, nor is an element of a function declared with an argument. Character references in the text of an attribute (`&amp;`, `&#101;`) are read |
| UD-E2 | an element without A, or whose A is empty in every case | no call: the component has no address to send to. With a spread that is not read, a call whose path is `dynamic` |
| UD-M1 | `method: TOKEN` | the method is TOKEN, normalised as row CP-2 |
| UD-M2 | `method: unknown` | the method is dynamic |
| UD-M3 | `method: {argument: N, default: D}` | argument N missing or `undefined`: D; a string (or number, boolean, `null`) the evaluator knows: that value, normalised as row CP-2; anything else dynamic. (T093) The argument is evaluated as the fetch method evaluator reads a method (row CP-1): an object binding that is exported or escapes (`CFG.m` of an `export const CFG`) gives an unknown method, and so does an argument row CP-7 or CP-8 makes unknown |
| UD-M4 | `method: {argument: N, property: P, default: D}` | argument N missing or `undefined`: D; an object literal without spread: its own `P` read as UD-M3 (with UD-M3's fetch method evaluator, T093), D when it has no own `P`; an object literal with a spread, or any other argument: dynamic |
| UD-M5 | D (or a call-site value) is `unknown`, a non-token or a forbidden method | dynamic |
| UD-L1 | a link (calls_route, project link) from a UD-I1 call | it carries `user_declared_wrapper` with the declaration's text: caller reason `wrapper_assumed`, the `assumptions` of flows, architecture chains and change impact steps, MCP `wrapper_assumptions` (the text in the envelope assumptions), a project link's assumption text and `assumes` |
| UD-L2 | the declared function's own request sites, and a declared invocation inside another function | unchanged: the inner sites keep their node and status (never `wrapper` by the declaration), and a declared invocation is never the request of another wrapper (no chaining) |
| UD-U | anything else | the rules without declarations |

Every branch reports its row (`TestUDContract` keeps this table and the
code table `clients.UserWrapperRows` 1:1 and checks every row has a tagged
branch); the fixture `testdata/fixtures/user-wrappers` reaches every row
(options method, default method, re-export, alias, written parameter,
missing function, invalid entries), and `testdata/fixtures/user-helpers` the
rows of ADR 0136 (UD-I5, UD-P1, UD-P2, UD-E1, UD-E2), also with a default
export, a hook around `useSWRInfinite`, and an imported `memo` component, whose
element has no edge to its function and which is therefore not found (row
UD-R1). A declared function may also be called outside of every function
(`export const items = { all: () => call({ url: '/items' }) }`).

## Destructured options wrappers (T125 DO)

extractors-70, additive (ADR 0112; T125 family DO; owncast's `fetchData`). A fetch
wrapper may read its method from a destructured options parameter and
build its init object with member assignments:

```ts
const { data, method = 'GET', auth = true } = options || {};
const requestOptions: RequestInit = { method };
const headers: Record<string, string> = {};
if (!['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase())) headers[CSRF] = '1';
if (data) requestOptions.body = JSON.stringify(data);
requestOptions.headers = headers;
const response = await fetch(url, requestOptions);
```

Before T125 such a function was no wrapper (its init is an identifier,
row FI-4, and its method no parameter read), so none of its invocations
was a `client_call`. The rows below admit it: at recognition the init
identifier becomes the object the fetch receives, built from the cached
syntax, and each invocation evaluates it with the caller's arguments by
the existing rules (the method by row CP-2, the members by rows FI-5 to
FI-19, which refuse a GET with a body). The TypeScript extractor caches,
at parse time, the property each name of such a pattern reads
(`RouteBinding.Pattern`) and, for a function-local `const` object, its
assignment statements and the roles of its references
(`URLBinding.Built`, `BuiltWrites`, `BuiltFetches`, `BuiltValues`): a
parse-time cache change of extractors-70.

| Row | Form | Claim |
|---|---|---|
| DO-1 | a name bound by `const { … } = P \|\| {}` or `const { … } = P ?? {}` (one declarator, through parentheses and type assertions; every element of the pattern a shorthand name, with or without a default), where `P` is a parameter of the wrapper that the wrapper never writes (row PW-C1), read in the wrapper's function | at each invocation the name reads property `name` of the caller's argument for `P`: an object literal is read as the Request constructor reads an init member (own entries and CP-1-proven spreads in source order); a missing, `undefined` or `null` argument reads as `{}`; an absent or `undefined` property gives the default (a destructuring default applies to `undefined` only, so `null` stays `null`), no default `undefined`. As the method of the init (an own `method` entry whose value is that name), the wrapper is admitted when the default is a literal or absent; any other argument (an identifier, a call) makes the method `dynamic` |
| DO-2 | the wrapper's fetch init argument is an identifier `O` bound by a `const` of one identifier declarator in the wrapper's function, initialised with an object literal of data entries (no spread, computed key, method, accessor or `__proto__`) whose own `method` entry is a row DO-1 name (`{ method }` or `{ method: method }`), whose every reference other than its declaration lies in that function and is: the init argument of exactly one direct fetch (`fetch`, `window.`/`globalThis.`/`self.fetch`, the identifier itself as the second argument), or the target object of an assignment statement `O.k = v` (a plain `=` expression statement, no optional chain) that is a statement of the function body or of `if` statements without `else` nested in it (in their consequence), declared before it and placed before the fetch | the init is `O`'s initializer with each write applied in source order: a write under the guards `g1 … gn` (outermost first) gives `g1 ? (… gn ? v : prev …) : prev`, where `prev` is the earlier value of `k` or `undefined` (an `undefined` member is absent, WebIDL); a write of `method` or `__proto__` refuses; the evaluator folds a guard it knows at the invocation and keeps both values otherwise. Names in the values and guards are read where the write is: row DO-1 names as their pattern property, row DO-3 names as their object, the wrapper's parameters per invocation, any other name frozen there (row FI-16's freezing) |
| DO-3 | a write value (or an initializer entry) that is an identifier `H` bound in the same function as `O` is (row DO-2's declaration and write rules), whose only references besides its own writes are exactly one write value | `H`'s object at the fetch (its initializer and every write before the fetch, as DO-2; a later write through `H` still changes the object `O` holds, so all are applied), one level deep; `H` stored twice, or also read elsewhere, is no proof: the identifier is frozen as any other name (row FI-13 then refuses an unknown `headers`) |
| DO-4 | a write `O[K] = v` (or `H[K] = v`) whose key `K` the evaluator proves, where the write is, to be one known string (a module const of a string literal) | the key is that string; any other computed key refuses rows DO-2 and DO-3 for the whole init |
| DO-D | anything else: a pattern with a `key: target` pair, a nested pattern or a rest element; a bare `const { … } = P` (it throws for an undefined argument); a pattern of `let`/`var` or of several declarators; an init without a `method` entry or with another method value (a literal method, a parameter: row FI-4 keeps such an init unread, as before); a reference of `O` or `H` of any other kind (passed to a call, returned, stored, a member call, an update, a compound or logical assignment, a write inside a loop, `try`, `switch`, `else` branch or nested function, a write after the fetch); a top-level fetch | the existing rules: the wrapper's init identifier stays unread (row FI-4) and the function is no wrapper |

The rows read the object the fetch receives; the Request constructor
copies the init and its headers when the fetch is called, so writes after
the call do not change the request (they are refused all the same). A
guard reading a run-time value (`auth && ADMIN_USERNAME`) keeps both
values, so every member value must be harmless both ways (rows FI-6 to
FI-14). Every branch reports its row (`TestDOContract` keeps this table
and the code table `clients.DestructuredOptionsRows` 1:1, checks every
call of `testdata/fixtures/client-destructured-options` against its row
and that every row's branch reports; `TestDONodeOracle` runs the
fixture's own functions in Node with the fetch init oracle harness, with
the admin variable unset and set, and checks every claimed method against
`new Request(url, init).method`). Known gaps: a nested wrapper that passes
its own options as a `const` object (`const opts = {method: 'GET',
...options}; return fetchData(url, opts)`) stays `dynamic` (the existing
rule for a supplied nonliteral options argument); a caller's options
`const` identifier likewise.

## Next.js public env values (T125 NE)

extractors-70, link time only (ADR 0112, which supersedes ADR 0100;
T125 family NE). `next build` replaces every static member read
`process.env.NEXT_PUBLIC_X` of the code it compiles with the value of the
build process environment, which `@next/env` fills from the app root's
`.env.production.local`, `.env.local`, `.env.production` and `.env`, in
that order (the first file defining a key wins; a key the real
environment already has is never replaced); `next.config` `env` entries
override them (read from the releases 16.2.10 and 15.5.29:
`dist/lib/static-env.js`, `@next/env`). The rows read those files at the
app roots of row NX-P1 (a package.json declaring `next` with an app or
pages directory) and give a read the value Next.js would inline, as a
literal piece of the URL. The real build environment is not in the
repository, so every such value is inferred under a named assumption,
never a fact: the call stores `next_public_env` (one entry per value:
`file`, `line`, `key`, `value`, `tier` `build` or `local`) and
`assumes` `NE-V1` or `NE-V2`. Its links take the band of the weakest
assumption they name: under NE-V1 alone the checked band (40 of 40
adjudicated owncast links right, Wilson 95% lower bound
0.91, capped at 0.9), under NE-V2 confidence 0.3 ("not yet checked on
real code") until adjudication evidence exists. The texts are shown
wherever link assumptions are shown:

- NE-V1: "the build that produced the deployed app ran without `KEY` set
  in its environment (and no next.config plugin defines it), so Next.js
  inlined the value `FILE` gives it (line N)";
- NE-V2 (the approved local-env wording): "the value of `KEY` in your
  local `FILE` (line N) applies where the Next.js app is built".

Value grammar (row NE-R2): blank lines and lines starting with `#` are
skipped; every other line is `KEY=V` with an optional `export `, V
nonempty, unquoted or in one pair of `'` or `"`, of the characters
`A-Z a-z 0-9 - . _ ~ : / ? & = % + @ , ; ! * ( ) [ ]` (dotenv 16.3.1
gives such a V unchanged and dotenv-expand 10.0.0 has nothing to expand).
Only `NEXT_PUBLIC_` keys are kept; no other line's key or value is
stored, logged or shown. Any of the four files that the scan did not
keep (an ignored `.env.local`, an uncommitted, ignored `.env.production`
or `.env`) is read from the working tree as a local file (a regular file
of at most 1 MiB of UTF-8, as the identity pass reads local env files),
and only its `NEXT_PUBLIC_` values are kept; one present there but not
read as a regular file (a symlink, which Next.js follows, a directory, an
unreadable or larger file) refuses the whole app (row NE-R2).

Config forms (row NE-R1, T125 review fixes): `next build` loads the
app's `next.config.*` before it compiles, and what that file runs may
define `env` entries or change `process.env`. A config is read only when
every token of the file is of a form that cannot: imports and requires
of npm packages and Node.js builtins only (no relative or absolute
specifier, none the TypeScript resolver resolves to a repository file,
no dynamic `import()`, no non-literal `require`, no package whose name
contains `env`); calls only of a callee rooted at such a binding (a
plugin wrapper, the case NE-V1 names), `process` or a pure conversion
(`Number`, `String`, `Boolean`, `parseInt`, `parseFloat`); spreads only
of a name the file binds with `let`, `const` or `var` whose every value
is an object literal or such a plugin call; `process.env` read only
through a member, never written, passed or spread; no `env` string,
`delete`, `with`, subscript assignment, `DefinePlugin` or
`EnvironmentPlugin`; every template substitution a name or member
chain. The rules hold for the whole file, so a config exported as a
function (`module.exports = async phase => ...`) is read when every
branch is.

| Row | Form | Claim |
|---|---|---|
| NE-1 | a static member read `process.env.NEXT_PUBLIC_X` (directly, or as the initializer of a module const read through the existing const and import rules, as owncast's `export const NEXT_PUBLIC_API_HOST = process.env.NEXT_PUBLIC_API_HOST`) in a file Next.js builds (row NE-R4), whose first definition in Next's file order is a line of the value grammar in the committed `.env.production` of the app root, the value an absolute path (`/`, `/api`) | the read is that string, a literal piece the URL evaluator joins as written (`${HOST}api/admin/x` with `/` gives `/api/admin/x`); `assumes` NE-V1 |
| NE-2 | as NE-1, the first definition in the committed `.env` | as NE-1 (`file` `.env`) |
| NE-3 | as NE-1, the first definition in `.env.production.local` or `.env.local` (a local file, ignored or committed), or in an `.env.production` or `.env` the scan did not keep (an uncommitted, ignored file of the working tree) | as NE-1, `tier` `local`, `assumes` NE-V2 |
| NE-R1 | an override the repository shows: the key named in a Dockerfile, a CI workflow or pipeline file, a hosting configuration (`vercel.json`, `netlify.toml`, ...), any `package.json`, a shell script or Makefile with a line, not a comment, that runs a production build (`next build`, `npm run build` and the like; `.next build` in a path is no command), or the app's own `next.config.*`; for the whole app, a `next.config.*` with an `env` key or assignment or outside the config forms (a module of the repository imported or required, a spread or call no form reads, a function export whose body is not read), a `next.config.*` the scan did not keep, or an app `package.json` naming `NODE_ENV` or `--experimental-build-mode` | the existing rules: the read stays an environment member |
| NE-R2 | the key's first definition outside the value grammar, or defined twice in its file; a file with a line outside the line grammar, or an env file of Next's list at the app root present in the working tree but not read as a regular file (a symlink, a directory, unreadable, over 1 MiB, not UTF-8), refuses the whole app | as NE-R1 |
| NE-R3 | a read that is not the static member of the global `process.env`: an optional chain (`process.env?.X`), a subscript, destructuring, an alias, a module binding named `process` | as NE-R1 (Next.js does not inline it, or is not proven to) |
| NE-R4 | the reading file is not built by Next.js: not reached by resolved static imports from the app's `pages/`, `src/pages/`, `app/`, `src/app/` modules or its middleware, proxy or instrumentation module, outside the app root (a deeper app root owns its files), a test file or `next.config.*` itself | as NE-R1 |
| NE-R5 | a secret-looking key or value (the secret classifier's key and value rules) | as NE-R1; the value is never read |
| NE-R6 | a value that is no absolute path: an origin (`http://localhost:8080`, which only host-and-port placement can prove to be a server of the repository), a relative path, a protocol-relative URL | as NE-R1: an origin stays an unresolved base where it is followed by `/` |
| NE-D | anything else: a key no env file of the app root defines, a repository without a Next.js app root | the existing rules |

Every branch reports its row (`TestNEContract` keeps this table and the
code table `clients.NextPublicEnvRows` 1:1, checks every call of
`testdata/fixtures/client-next-public-env` against its row and that
every row's branch reports; `TestReadNextConfig` checks the config
forms). `TestNENextBuildOracle` (when
`GRAPHVEIN_NEXT_ORACLE` names Next.js installations) runs `next build`
on the fixture's apps at each pinned version and compares every inlined
value with the string the client bundle shows Next.js inlined, checks
that Next.js inlines another value than the env files give for every
refused config and symlinked file (the refusal is needed), and
checks that a key set in the build environment changes Next's value (the
case NE-V1 names). Known gaps: dynamic `import()` and `next/dynamic`
modules are not followed by row NE-R4 (recall loss only); files of
workspace packages outside the app root that Next.js compiles
(`transpilePackages`) are not read; a `next.config` plugin that defines
`env` entries is not read (NE-V1 names it); `next dev` reads other files
and is not modelled; the config forms refuse some configs that define no
`env` (a webpack callback calling methods of its parameter,
`require.resolve`, `Object.assign`, a local helper call): recall loss
only.

## Versioned documentation copies (T096 D)

T050 open question 3, link time only (no cached syntax; part of the
unreleased extractors-65). A documentation site can keep a copy of its
pages for each released version. Client calls in such a copy (example
scripts) are matched against today's routes like any other call, though
the copy documents an older server whose routes may differ. Such a call
is never dropped and its links keep their tier and confidence (as a
user-declared wrapper's, row UD-L1): every link it gives carries the
note-level assumption `versioned_docs`, whose text names the copy's
folder and version. The layouts are a closed list; only Docusaurus's
default docs plugin occurs in a pinned corpus (langflow
`docs/versioned_docs/version-1.9.0` to `version-1.12.0`), so it is the
only one read.

### Versioned documentation claim contract

| Row | Form | Claim |
|---|---|---|
| VD-1 | a `client_call` (any library and status, Orval calls included) whose repository-relative path has a segment exactly `versioned_docs` followed directly by a directory segment `version-<name>` (`<name>` not empty; the first such pair in the path): Docusaurus's versioned docs folder of its default docs plugin | attribute `versioned_docs` `{layout: "docusaurus", folder: "<path up to and including version-<name>>", version: "<name>"}` on the call; nothing else about the call changes |
| VD-L1 | a link (calls_route, project link) from a VD-1 call | it carries the assumption `versioned_docs`, text "this call is in the documentation copy `<folder>` for version `<name>` (Docusaurus versioned docs): it is matched against today's routes, which that version's server may not have had"; tier, match and confidence unchanged. Shown as the caller reason `versioned_docs_assumed`, in the `assumptions` of flows, architecture chains and change impact steps, as MCP `versioned_docs_assumptions` (the text in the envelope assumptions), and in a project link's assumption text and `assumes` |
| VD-U | anything else: another documentation layout, a Docusaurus plugin instance's `<id>_versioned_docs`, `version-<name>` without a `versioned_docs` parent, `versioned_docs` with no `version-` directory segment after it, a case variant (`Versioned_Docs`, `Version-1.0`), the file directly named `version-<name>` | no attribute, no assumption |

Every branch reports its row (`TestVDContract` keeps this table and the
code table `clients.VersionedDocsRows` 1:1 and checks every row has a
tagged branch); the fixture `testdata/fixtures/versioned-docs` reaches
every row. Known gaps: a folder that only looks like Docusaurus's (the
name is the whole proof; `versions.json` is not read), other generators'
versioned copies (MkDocs `mike` deploys to a branch, not the tree; none
in the pinned corpora), and calls inside `.mdx` code blocks, which are
not indexed.

## Wrapper objects, URL builders and document bases (T125)

extractors-70 (ADR 0112), additive. Three forms of one
application layout that kept a whole client invisible: the request
wrappers exported as one default object (`request.get(url)` over
`async function _get(url) { ... axios.get(url) ... }`), the URL builders
that compose every path from a chain of one-line functions deeper than
the three-helper limit, and a base path read from the page's
`<base href>`; and an axios instance extended through `Object.assign`.
Later rows read endpoint tables whose builders are arrow function
members (`T.BY_ID(id)`, row UB-2) and builders that take a destructured
object and append pieces under conditions (`agents({ path })`, row UB-3).
Each row reports its branch; the fixture
`testdata/fixtures/client-recall-wave2` has a call for every row
(`TestClientRecallWave2Contract` keeps this table and the code tables
`clients.WrapperObjectRows`, `clients.URLBuilderRows`,
`clients.DocumentBaseRows` and `clients.AssignedInstanceRows` 1:1 and checks every call against its rows;
`TestClientRecallWave2GlobalRewrites` reaches rows WO-R3, WO-R4 and
AX-O-R2; the fixture `testdata/fixtures/client-axios-shapes` holds the
admitted interceptor and defaults forms, and `TestClientAxiosShapes` adds
one refused form at a time to a copy of it for rows WO-R1..WO-R4, BU-R1,
AX-G1..AX-G3, AX-T1..AX-T2, AX-B1 and AX-N1..AX-N3, with `TestClientAxiosShapesOracle` comparing every linked
path and method with what axios 1.21.0 sends). `TestClientRecallWave2AxiosOracle` runs the fixture's request
modules with axios 1.21.0 (installed without scripts) for three `<base>`
readings and two arguments (`"ID-1"` and `""`) and compares the path of
the URL axios builds with the linked templates: a call with conditional
alternatives must send one of them in every run and each of them in
some run.

| Row | Form | Claim |
|---|---|---|
| WO-1 | a call `O.m(args)` where `O` is an import binding (default, named re-export of a default, through a package re-export) that resolves to the anonymous `export default { ... }` object literal of a scanned module, the object is plain (only `key: value` pairs with an identifier or string key and shorthand properties, each key once), every value of the object is a name bound at the module's top level to a function declaration or a `const` function of that module, never written, whose text has no `this`, the module is loaded in production only by static imports, `m` is a key whose function is an admitted wrapper (the rules above), and the repository-wide axios audit (rows WO-R3, WO-R4) admits every occurrence | the call is an invocation of that wrapper, exactly as a direct call `fn(args)`: a `client_call` node with `wrapper` the function's identity, its URL and method from the wrapper's rules, matched by the existing rules (no new tier, no new confidence) |
| WO-R1 | the object has a spread, a method, an accessor, a computed, numeric or repeated key; `m` is no key; the value of any key is not a name, is imported, is no function, is a `let`/`var` binding or a written one, or is a function whose text names `this` (a member call passes the object as `this`, so such a function could replace the object's members) | no wrapper invocation (no node, as before) |
| WO-R2 | a production module (not test scope) importing the object member-writes it (row CP-8's writes: `O.m = f`, `Object.assign(O, …)`, `delete O.m`) or lets it escape other than by a member call: passes `O` to a call, stores it, aliases it (`RouteBinding.EscapedBeyondCall`); a namespace import of the module does either (a type-only import loads nothing and counts for neither); a production file calls `import(…)` or `require(…)` with a specifier that resolves to the module (or to a module exporting its default object), that resolves to no module (a Node built-in module, and a bare specifier of a package that a scanned package.json declares as a dependency or a scanned `package-lock.json` of version 2 or 3 puts in a `node_modules` folder, and that no scanned package.json is named and no such lockfile links to a folder, are no modules of the repository), or that is not one string literal (a template literal whose text ends in `.json` and whose substitutions are names or member reads, `` import(`./locales/${lang}.json`) ``, loads data and never a module, unless a scanned file is named `X.json.js` or the like), and the loaded value, or a value derived from it by member reads, `await`, a cast, a condition operand, a `then` callback's parameter, a name it is assigned to or a function returning it, is written (a member assignment or update, `delete`, a destructuring or for-in/of target) or escapes (a call argument, an object, array, field or global, a destructuring source, an export, a return from a function not followed); a loaded value that is only read, compared or called cannot replace the object's members; a value used for a key (`m[X.k] = v`, `{ [X.k]: v }`) is read; `import(m).X`, with X no promise method, and `typeof import(m)` are types and load nothing. A load whose text names the exports it takes (`const { a, b: c } = require(m)`, also after `await import`, or `require(m).a`) counts only where one of them is, or may be, the object: an export that resolves to the object or to a namespace handing it out, or that does not resolve; for a module not known, a name some module exports the object under, or `default` | no wrapper invocation when a member is written there, through the object, a namespace that hands it out or a re-export of it; an escape, and a load or import whose module is not known, leave the call to row AX-U1, whose place is the line of the escape. Test-scope importers do not count: a spy or stub (`jest.spyOn(O, 'get')`) runs in the test process, which the application's module graph does not load |
| WO-R3 | the wrapper's transport is axios and an occurrence of `interceptors` the audit judges (row AX-T1: a member read on a followed axios object; row AX-T2: any occurrence in a production file) is (a member, a destructuring key, a key of a literal passed to a merging function, a computed `['interceptors']`) other than the admitted forms: `X.interceptors.request.use(F)` or `use(F, R)` where F is an inline function, or a function declaration or `const` function of the same file or imported by name from a scanned module (judged in that module, with its helpers), whose name no parameter, pattern, loop or second declaration of the file binds too, with one parameter `p` (a return type annotation is skipped) whose body is the closed statement list below, and R is absent, `null`, `undefined` or a handler that only rejects or throws its parameter; `X.interceptors.request.eject(…)` or `.clear()`; `X.interceptors.response.use\|eject\|clear(…)` (a response interceptor runs after the request is sent). The statement list (comments, string and template text removed): `return p`, or a copy `return { ...p, K: E, … }` (the spread of `p` first and the only one, each K a plain or shorthand URL-keeping name), as the last statement, and no other kind of return; `const`/`let NAME = E`; `let NAME` (optionally typed) without a value; a write `L = E` (also `??=`, `\|\|=`, `&&=`, `+=`) to a member of `p` (or `(p as T)`) whose first key is URL-keeping (below), or to a target that names no `p`; `delete` of such a member; `NAME(…, p, …)` (optionally awaited) where NAME is a function of the same file, or one bound only by an import by name from a scanned module (judged in that module), whose body passes the same list for that parameter (one level, its returns unused); `if`/`else`, `for (const X of\|in E)`, `try`/`catch`/`finally`, `throw E`, blocks, of such statements; an expression statement E. Every E is inert: no assignment, `++`, `--`, `delete`, function, arrow (other than one with plain parameters, none named `p`, and an inert expression body, `(k) => p.url.includes(k)`), regex literal, `this`, `eval`, `Function`, `Reflect`, `Object.assign`, `defineProperty`, `arguments`, `with`, `import`, `require`, and `p` only as a member read whose key is URL-keeping or one of `url`, `baseURL`, `method` (strings; not called), or as the one argument of `A.getUri(p)` with A the default import of `axios` (it merges the config into a new object and returns a string) | no wrapper invocation for any WO-1 call of the repository (axios applies interceptors to every request of the instance, and the audit does not tell the default instance from others) |
| WO-R4 | the wrapper's transport is axios and an occurrence of `defaults` the audit judges (rows AX-T1, AX-T2) is other than the admitted forms: `X.defaults.K…` (also `?.`) in any read or write form where K is URL-keeping or a name that is no axios request config key; a read of `X.defaults.K` where K is a key whose value is a string, number or boolean (`url`, `method`, `baseURL`, `allowAbsoluteUrls`, `socketPath`, `family`: no assignment or update after it, no `delete`, no destructuring or for-in/of target); a call `X.defaults(…)` (npm `request`, lodash: an axios defaults object is no function); a local `const NAME = X.defaults` (also followed by `??` or `\|\|`) or a destructured `{ defaults }`, `{ defaults: NAME }` whose every use in the file is a member with such a key, a comparison, `typeof`, `!`, an `if`/`while` condition or the left of `&&` (a value handed on, passed or returned refuses); an object literal key `defaults` that is no pattern and no argument of a merging function (`assign`, `merge`, `mergeWith`, `extend`, `defaultsDeep`, `defaults`, `defineProperties`, `defineProperty`, `set`, `setWith`, `assignIn`, `assignWith`); a typed parameter called `defaults`; the statement `N.defaults.baseURL = E;`, in a function too, where N is the file's default import of `axios` that nothing else in the file binds, E is `''`, `""`, an empty template, `null` or `undefined`, and the repository has no recorded base write: axios joins a base only when it is not empty, whatever `allowAbsoluteUrls` says, and its default object starts without one, so the write changes no request of the object or of an instance created before or after it (`TestAxiosEmptyBaseOracle`, axios 1.20.0 and 1.21.0; on an instance the write may erase the base its `create` gave it: refused). The module-level `X.defaults.baseURL = V` the parser records on an object the resolver reads as axios is admitted for direct and instance calls (its base applies, as before) and refuses WO-1 for the object written and the ones created from it | no wrapper invocation for a WO-1 call on that object |
| WO-D | anything else: a named export object, a namespace member `ns.default.m`, an external package, a function that is no wrapper, a `require` | the existing rules (no node) |
| UB-1 | a helper call reached beyond the three-helper limit (and within eight nested helpers) whose helper is a URL builder: plain parameters without a default, never written, and a body that is exactly one `return` of a string literal, a call, a template or a `+` concatenation whose pieces are literals, numbers, names, member reads and calls of a name or member read with such pieces as arguments | the helper runs as at the first three levels (the bounded evaluator's existing rules, steps and memoization) |
| UB-R1 | beyond the limit, any other helper (statements, a conditional, a logical operator, an object, a default), or a ninth nested helper | `dynamic`, as before |
| UB-2 | a call `O.k(args)` whose callee `O` is a module-level `const` of the file, or an import binding (no namespace) resolving to one, bound (through parentheses and type assertions such as `as const`) to a plain object literal (only `key: value` pairs with an identifier or string key and shorthand properties, each key once, no `__proto__`) whose member `k` is an arrow function (`URLBinding.Builders`) with row UB-1's builder shape; `O` is never written (no in-file member write, no importer write of row CP-8), has no in-file reference row CP-11 refuses (`URLBinding.Leaked`), and every importer reference row CP-8 counts as an escape is a member call `O.m(…)` of one of its own arrow members (`RouteBinding.MemberCalls`, no `EscapedBeyondCall`, no namespace path) | the member runs as a URL builder (row UB-1's evaluation, its arguments evaluated at the call; a piece no value proves stays a placeholder, matched by the existing rules). The object itself is no longer escaped by such member calls: its other members are read as before row CP-8's escape (`O.BASE`). An arrow function has no `this` of its own, so the call cannot write `O` but by name, which the file's own flags show. Row CP-12 reads through the call: an argument that is a plain identifier bound to a parameter of the enclosing function is a piece of the URL, and a caller's proven literal that another route takes refuses the link (`ambiguous` or `unmatched`, with `parameter_values`) |
| UB-R2 | the callee's object has such an arrow member but is written, leaked in its file, passed on, stored or aliased by an importer, member-called by an importer on a name that is no arrow member (or a computed name), or the member is no UB-1 builder (a conditional, statements, a default, a destructured parameter) | `dynamic`, as before; the object's other members stay unknown when an importer escape remains (row CP-8) |
| UB-3 | a helper call whose helper (a function declaration or a `const` function, not async, no generator) has positional parameters that are plain names without a default or object patterns of only `key`, `key = literal`, `key: name` and `key: name = literal` entries (`URLHelper.Destructuring`), none of their names written, and a body of declarations, assignments (`=`, `+=`) to its own `let`, `if` statements (with or without `else`, nested) and one final `return`; the argument for each pattern is a known object value without a spread (an object literal at the call, or an unwritten `const` object) | each pattern name is bound to the argument's property, or to its default when the property is missing or `undefined`, and the body runs per binding: an `if` whose condition the evaluator decides (`&&`, `\|\|`, `===`, `!==`, `==`, `!=` over known values, the truth of a known value; a string with a non-empty literal piece is true, and differs from `''`) takes its branch; an undecided condition that is only the truth of one name the call binds (decided one way with that value empty and the other way with it non-empty: `p`, `p && p !== ''`, `!p`) and whose branch for the non-empty value is a single `X += E` with the value as one whole path segment (after a literal ending in `/`, then the end or a literal starting with `/`, `?` or `#`) takes that branch only (a caller that names a value means the request that carries it: `agents({ path: id })` is `/agents/{id}`, never the list; a literal empty or omitted value decides the condition and takes the other branch), unless the caller's own text says the value may be empty: an argument that is no plain name, call, index or member read without `?.` (`id \|\| ''`, `id ?? ''`, `q?.id`, `!!a`), or a name some declaration of the file may leave empty (a parameter or pattern element with a default other than a non-empty literal, a variable declared without a value or with an empty one), where both branches run; any other first undecided condition on a path runs both branches, each result a conditional alternative (`conditional`, linked by the existing rules each, as an undecided conditional expression gives), with the call's URL alternatives `/x` and `/x-{p}` for `if (p) url += '-' + p` when nothing decides `p`. Row CP-12 reads through the call: a property value or argument that is a plain identifier bound to a parameter of the enclosing function is a piece of the URL (single-alternative calls, as row CP-12); a caller that omits such an argument, or passes `undefined` or `null`, counts as one that passes an empty value |
| UB-R3 | a UB-3 call whose argument for a pattern is no known object or has a spread (`undefined` throws; a dynamic value may hold any property), more than eight bindings, a second undecided condition on one path (two conditions may read one value, and their combinations would name requests the code cannot send), a statement outside UB-3's forms (a `return` before the end, a loop), or a helper with a rest element, nested pattern, computed key or non-literal default (no `Destructuring`) | `dynamic`, as before |
| UB-4 | a conditional whose test asks a string for a question mark (`S.includes('?')`, or `S.indexOf('?')` compared with `-1` or `0` by `!==`, `!=`, `>`, `>=`, `===`, `==` or `<`), usually to choose the separator of a query it appends | when every value of `S` has a `?` in its literal text, the branch for a string with one; when every value is read whole and has none, the other branch; undecided, and every value of the branch for a string with a `?` starts with `&`: the other branch alone, since both requests have the path before the first `?`. Any other undecided test with one branch whose every value starts with `?` and one whose every value starts with `&`: the `?` branch alone, for the same reason | undecided with any other branch: both, as every undecided conditional. A path never holds a query text such as `/branch&page=2`, which a parameter route could match |
| BU-1 | a read of a module-level `let B = ''` (one identifier declarator; `''`, `""` or an empty template) whose writes in the whole file are exactly, in source order, (W1) `B = E.getAttribute('href') \|\| '/'` with `E` either `document.querySelector('base')` or a `const` of the same block declared before with that initializer (optional chaining allowed), then (W2) `B = B.slice(0, -1)` as the only statement of the consequence of an `if` without `else` whose condition is `B.endsWith('/')` or `B && B.endsWith('/')`, both at the module's top level (no loop, no function), with no binding of `document` and no write site of unknown target in the file (`URLBinding.DocumentBase`, a parse-time proof); read by the URL evaluator inside a function, by an importer, or later in the module than W2, as the first piece of a URL followed by a literal starting with `/`, directly or through helpers and builders | base `unresolved`, `base_expression` the binding's name; matched as any unresolved base (exact, suffix, the unresolved-base guards). A linked alternative carries the assumption `BU-V1` in its `assumes` and the call's, shown with the approved template "the path in <base href> of <file> is the path the server mounts the app's API under" where <file> is "the page that loads <module file:line>", naming the declaration of the base the call reads (the call's `document_base`; this reading of <file> approved by the developer on 2026-12-21); inferred tier: the edge's confidence is the evidence band of row BU-1 under BU-V1 (no link adjudicated yet: "not yet checked on real code", 0.3), unless an alternative without BU-V1 reaches the same route |
| BU-R1 | a document base anywhere but first in the URL, or not followed by a literal starting with `/` (`'/api' + B + '/x'`, `request.get(B)`, `` `${B}api` ``), or first in the URL of an axios call under an instance, config or defaults `baseURL` (row AX-G3) | the alternative is `dynamic` (null template) |
| BU-U | anything else: another write of `B` (an exported setter, a second W1, a W2 without its guard or with an `else`, a write in a function or loop), another initializer, a `var`, a read before W2 at module level, a fetch method or init read of `B` | the existing rules: a module `let` is unknown (`dynamic`) |
| AX-O-1 | `Object.assign(I, X)` (the global `Object`) where `I` resolves to an axios instance (`axios.create(...)`, through a local const of a factory, with the existing one factory-return level) and `X` is a plain object literal (pairs and shorthands only, checked on the source text) none of whose keys is an instance member a request reads (`request`, the verb and `…Form` methods, `getUri`, `defaults`, `interceptors`, `create`), with no URL rewrite of rows WO-R3 and WO-R4 in the repository | the result is the instance itself (Object.assign returns its first argument): its calls are read with the instance's base by the existing axios rules |
| AX-O-R1 | `X` has a spread, method, accessor or computed key, or names an instance member | no instance (its calls stay unrecognised, as before) |
| AX-O-R2 | an occurrence that rewrites the requests of `I` (row AX-G1), or an admitted `defaults.baseURL` write in the repository | no instance |
| AX-O-D | anything else: `Object` shadowed, other arity, a first argument that is no axios instance | the existing rules |
| AX-G1 | an axios call (direct, instance, through a wrapper) on an axios object for which rows WO-R3 or WO-R4 refuse an occurrence, or row AX-T1 meets an escape, whose text writes the address: a key of the axios request config that is not URL-keeping (`url`, `baseURL`, `method`, `adapter`, `transformRequest`, `params` and the others of row WO-R4) is written, deleted, or named in an object literal or pattern, in the statement holding the occurrence, in a function that statement names (of the file or imported by name) or one those call; for a member of a followed object (and for an escape whose statement names `defaults` or `interceptors`) also a member write of `baseURL`, `url`, `method` or `adapter` anywhere in its file; for an escaped object, also such an occurrence on any value of the repository (row AX-T2); a request member written on it (that object only: an instance created from it has members of its own); a call of an installed package's function that takes the object and whose other arguments name `defaults`, `interceptors` or an address key as an option, a string or a written member (`_.set(axios, 'defaults.baseURL', …)`) | the call's URL is not read (`dynamic`, no link). An occurrence concerns the axios objects it is read on, each known by its creation (the default object, or the `create(…)` call): one of `defaults`, and an escape, also the objects created from them (`create` copies the defaults); one of `interceptors` that object only. An object the tracking does not know is concerned by every occurrence |
| AX-G2 | an axios call on an object (the default axios object, or an instance by its creation site) whose request members (`request`, the verbs and `…Form` methods, `getUri`, `defaults`, `interceptors`, `create`) a production statement writes or deletes (`api.get = f`, `api['get'] = f`, `delete api.get`, in its factory or an importer) or a global writer receives as its target (`Object.assign(api, X)` with X other than a plain literal without such keys, `Object.defineProperty`, `Object.defineProperties`, `Object.setPrototypeOf`, `Reflect.set`, `Reflect.defineProperty`, `Reflect.setPrototypeOf`, `Reflect.deleteProperty`) | no axios call (no node): the member that runs is not axios's |
| AX-G3 | an axios call whose URL starts with an unresolved base of its own (a document base, an environment or runtime base) under an instance, config or defaults `baseURL` that is set (a non-empty literal or an unresolved value) | `dynamic`: axios ignores the baseURL when that value is absolute and prefixes it otherwise |
| AX-T1 | every axios object of the repository is followed in production code, each occurrence read twice, from the text and from the syntax tree: the tree lists every place the value goes over a closed list of node kinds (a read, a binding, a type, or a value handed on), and a place the text reading did not record, a kind outside the list and a file that does not parse are escapes (JS/TS files whole, the script blocks of row WO-R3's file kinds): the axios module bindings (a static import of `axios` or `axios/…`: the default, a namespace, `default as`, and `Axios`, whose calls give one; `require('axios')`; the name `axios` itself and every member `X.axios`, which a page may load as a global, so a store under that name is followed too), the results of their `create(…)` calls, of a function declaration or of a `const`/`let`/`var` bound directly to an arrow or function expression that returns one, and every name assigned one (a declaration, an assignment to a declared local, also inside a group `(cache ??= …)`, through grouping, casts and condition operands); a name imported from a module whose export resolves to a followed object, or to the axios package, is followed in the importer the same way (static imports, and CommonJS bindings `const { a, b: c } = require('m')` and `const m = require('m')`; a component's imports resolve as those of a production script of its directory, or of the nearest ancestor directory below a `tsconfig.json` or `jsconfig.json`); an object handed to a function of the repository (a function of the file, an import, a namespace member) as an argument, or as the property `P` of an object literal argument or of a local holding such a literal (`const deps = { P: axios }`, read as `deps.P` or destructured), is followed in the function's file as the parameter, or as the local the parameter's object pattern binds to `P`; an object handed as an argument to a function imported from an installed package (other than axios: `axiosRetry(axios)`, `rateLimit(api)`) makes the call's result followed too, since it may be the same object (what the package does with it is not read, the known gap of installed packages below). No followed value escapes: an argument of a function the tracking cannot read (a method, a constructor, a literal or holder handed to a package, an argument no parameter binds), an array element or a loop over one, a JSX attribute or child, a spread, an object literal that is neither held by a local nor the argument of a function read here (`new K({ axios })`, `return { axios }`), or whose own text uses `this`, a call of a member of such a local that is no function written in the literal (`c.init()`), a store in a class field or member under another name, a return from a function not followed (a method, a callback), a destructuring source (other than a holder), a computed member, a write of a member that is no `defaults` or `interceptors` member (`axios.get = f`), `axios.create` or `Axios` read as a value, a re-export of the axios package or `import('axios')`, a CommonJS load, namespace import, ambiguous import or unresolved import (of a name a followed object is exported as) of a module exporting one, a dynamic load that may reach such a module whose value is written, escapes or has a `defaults` or `interceptors` member read, a default export that does not resolve | the audit of rows WO-R3 and WO-R4 judges only the `defaults` and `interceptors` members read on a followed axios object (and its `defaults` aliases): the same names on any other value cannot be an axios object's |
| AX-T2 | any escape of row AX-T1 | every other object stays followed. For the escaped objects (not for one that only had a request member written, which is followed on) the audit also judges every occurrence of `defaults` and `interceptors` in production code, on any value: one whose text writes the address (row AX-G1) refuses them, any other is a place of row AX-U1 beside the escape |
| AX-B1 | the tracking of row AX-T1, or the check of dynamic loads of row WO-R2, refuses, and reads completely once every import and require of a workspace package's missing build output is read as the source rows WS-1 and WS-2 of [typescript-structure.md](../lang/typescript-structure.md) name for it (`@org/api` → `dist/index.cjs` → `src/index.ts`) | the audit's reading under AX-T1; every rule applies to those sources as to any other, so a function there that is not read, or that rewrites, still refuses. Each link of an axios call (for the check of dynamic loads, of a call through a wrapper) then carries `WS-V1` in its `assumes`, the outputs in `workspace_builds` (package, output, source, configuration line) and at most the confidence of an assumption without adjudication (0.3); the views show, per output, "the build of package `<p>` makes `<output>` from `<source>`, as `<file:line>` says" (text approved by the developer on 2026-12-22) |
| AX-N1 | in the checks of rows AX-T1 and WO-R2, an import, a load or a re-export of a file that runs no code (the scanned file it resolves to, or, when it resolves to none, the one its specifier names): its extension is an image (`.png`, `.jpg`, `.jpeg`, `.gif`, `.svg`, `.webp`, `.avif`, `.ico`, `.bmp`, `.apng`), font (`.woff`, `.woff2`, `.ttf`, `.otf`, `.eot`), audio (`.mp3`, `.wav`, `.ogg`, `.m4a`, `.aac`, `.flac`, `.opus`) or video (`.mp4`, `.webm`): the bundler gives its address, or a component that draws it; a style (`.css`, `.scss`, `.sass`, `.less`, `.styl`, `.pcss`): rules or class names; plain text (`.txt`) or data (`.json`, `.json5`, `.yaml`, `.yml`): the values written in it. Or the bundler is told to give the text or the address of the file, whatever its kind: `?raw`, `?url`, or only the webpack loaders `raw-loader`, `url-loader` and `file-loader` (`!!raw-loader!./guide.md`) | no escape: nothing in such a file can hold, change or hand on an object of the repository. Any other extension (`.vue`, `.svelte`, `.md`, `.graphql`, `.wasm`), another loader, and an unresolved file whose name a scanned script also has before its own extension (`de.json.js`), or a scanned folder has (`de.json/index.ts`), stay escapes |
| AX-N2 | an occurrence of a followed name inside JSX text, a string, a template's text or a comment, as the syntax tree of a file without a syntax error has it | no use of the object. In a file with a syntax error the text reading decides, as before |
| AX-N3 | a production script, component or page that Graphvein did not parse (over the size limit, a parse failure), or one whose reading takes more steps than its size allows (a multiple of its bytes, `clients.stepsPerByte`; no file of the measured repositories comes near it) | no text of an unparsed file is read, and the reading of the other ends: the file is one place of row AX-U1, written without a line, for every axios object and every wrapper object (an unparsed file may import any), or, for the other, for the objects of every occurrence not judged before the reading ended, with the objects created from them. A file whose reading ended has one info diagnostic, `axios_file_not_followed` |
| AX-U1 | an axios call on an object with an escape (row AX-T1), or with an occurrence rows WO-R3 or WO-R4 refuse, none of which writes the address by its text (row AX-G1) and which row AX-B1 does not read; or a call through a wrapper object that an importer hands on, that a load of row WO-R2 lets escape, or that a load of a module not known may reach | the call keeps its URL and its links, inferred, with `AX-V1` in `assumes`, the object and its places (`file:line`) in `unread_rewrites`, and at most the confidence of limited evidence (0.6): the assumption was checked on 21 axios objects in 18 public projects and held for each (links that share an object count once); the views show, per object, "the code at `<file:line>`, which Graphvein could not follow, does not change the address of requests made with `<object>`" (text approved by the developer on 2026-12-23). The text names at most three places, then "and N more"; `unread_rewrites` and the `places` field beside the text hold all of them |

The value of a BU-1 base is `''` (W1 never ran, or the page has no `<base>`
or `<base href="/">`) or the attribute's text without one trailing slash.
A path in `<base href>` (`/chat/`) becomes a leading path piece every
request of the module shares, which the unresolved base stands for; an
absolute `<base href>` with another origin sends the requests to that
origin. Neither is read from the HTML: the page that loads the bundle is
not proven by the code, so the link names the assumption instead. The URL-keeping keys of rows WO-R3 and WO-R4 are the axios 1.21.0
request config keys (`AxiosRequestConfig` in its `index.d.ts`) that do not
change the method, the URL, the destination or the code that sends a
request: `headers`, `withXSRFToken`, `xsrfCookieName`, `xsrfHeaderName`,
`withCredentials`, `auth`, `timeout`, `timeoutErrorMessage`,
`responseType`, `responseEncoding`, `transformResponse`, `validateStatus`,
`maxContentLength`, `maxBodyLength`, `maxRedirects`, `maxRate`,
`decompress`, `proxy` (a forward proxy receives the request's own URL),
`httpAgent` and `httpsAgent` (an agent opens the connection for the
request's own URL and method, as a proxy does),
`cancelToken`, `signal`, `transitional`, `insecureHTTPParser`,
`onUploadProgress`, `onDownloadProgress`, `formSerializer`,
`parseReviver`, `httpVersion`, `formDataHeaderPolicy`, `redact`,
`sensitiveHeaders`, `data`. The other keys refuse: `url`, `method`,
`baseURL`, `allowAbsoluteUrls`, `params`, `paramsSerializer`,
`transformRequest` (it runs with the config as `this`), `adapter`,
`transport`, `env`, `fetchOptions`, `socketPath`, `allowedSocketPaths`,
`lookup`, `family`, `beforeRedirect`; so do
`__proto__`, `constructor` and `prototype`. A name that is no axios key
(`metadata.defaults.get(...)`, `config.defaults.userId`) is admitted: axios
reads no such key.

The audit reads every production JS/TS file whole, and the script blocks
of `.vue`, `.svelte`, `.astro` (with its frontmatter) and `.html`/`.htm`
files; outside those blocks any member `.defaults` or `.interceptors`
refuses. Under row AX-T1 it judges the two names only on followed axios
objects; the tracking is textual and conservative (a followed name is
followed in its whole file, so shadowing only adds uses). The forms it
reads and the forms it counts as escapes are the lists of row AX-T1; an
escape gives the object to rows AX-G1, AX-T2 and AX-U1. A form outside
both lists is a gap: the ones found so far are below.
Known gaps: a computed member whose key is not a string literal
(`axios[key]`), a member `X['axios']` with a string key, and a property
copy by a function not named as a merger are not read; an object of a
package outside the repository that hands out an axios object of the
bundle (a package exporting the default axios instance, a package
function calling back with the object it was given) is not followed; an installed package that registers an interceptor or
writes defaults is not read (installed code is not scanned); the audit is
textual (an unterminated quote in JSX text is read as a character); two
objects one `create(…)` call makes (a factory called twice) are one.

## Page addresses, build constants, class fields and interceptor writes (T137)

extractors-71 (ADR 0120). Five kinds of address the source writes
in pieces, for every frontend: a constant whose value the bundler's
configuration holds (BV), an address relative to the page (PB), an address
joined from a list of segments (SJ), a class field (CF) and what an axios
request interceptor does to an address (IW). The code table is
`clients.PageAddressRows`; the fixture `testdata/fixtures/client-page-addresses`
has a call for every row, `TestPageAddressContract` checks the calls and
that every row's branch reports, `TestPageAddressRefusals` the refusals that
need another file, and `TestPageAddressOracle` builds the fixture with Vite,
webpack and esbuild, runs it with axios and compares every address.

| Row | Form | Claim |
|---|---|---|
| BV-1 | a build-time constant (declared as rows BC-1 to BC-U say, or by a `declare const` of the same module) that the repository's bundler configurations define as one string literal: `NAME: V` in an object literal that is the value of `define`, the argument of `DefinePlugin(…)` or `replace(…)`, or the second argument of `Object.assign(….define, …)`; `define.NAME = V` and `define['NAME'] = V`; the `define` object of `angular.json`, `workspace.json` or `project.json`. V is a string literal that holds a string literal (`'""'`) or `JSON.stringify` of one. Every definition found has the same value, and one of them belongs to a package that holds the calling file | the constant has that text, everywhere a literal is read (an address, a base, `X.defaults.baseURL = NAME`). No assumption |
| BV-U | a definition with any other value (`process.env.X`), one followed by a spread in its object, two definitions with different values, one on a command line (`--define`, `-d`) of a `package.json`, a shell script, a Dockerfile, a Makefile, a workflow or another file of commands, a definition only in another package; and in a script that `define`, `DefinePlugin` or `replace(` stands in, or a script or data file such a script imports, the name as any other object key or written member (`const constants = { NAME: V }`, `constants.NAME = V`), except below a key `globals` | the rows above (an unresolved base, row BC-1). The configurations of test runners (`vitest`, `jest`, `karma`, `cypress`, `playwright`) build no application and do not count |
| PB-1 | a `fetch`, axios or `HttpClient` address without a leading slash or scheme, after the base address of the axios object is joined, not empty before its `?`, whose page writes `<base href="H">` with H a path from the root in plain characters. The page is the `index` of the Angular project that holds the file (`angular.json`, `.angular-cli.json`; every configuration that names one repeats it; `src/index.html` below the project when none is named), otherwise the only page of the file's package: a page is an HTML file with an `html`, `head` or `body` tag outside test scope, and the pages that load a script of the repository count alone when there are any | the address is the one the URL Standard gives: H up to its last slash, the address, dot segments removed. Base `literal`; matched exactly, never as a suffix. The path entry holds `page_base` (`file` with the line, `href`, `address`, `path`) and assumes `PB-V1`, shown as "neither the build nor the server changes the base address `<base>` set in `<file>`, so `<address>` means `<path>`" (approved by the developer on 2026-12-23); inferred, 0.3 until links are adjudicated. An explicit `clients.base_paths` entry goes first |
| PB-2 | such an address whose page is not known by row PB-1, outside a worker | it links by an exact match or a suffix match only under the assumption `PB-V2`: "the page that makes this call is served at the top level, so `<address>` means `/<address>`"; for a suffix match "the page that makes this call is served directly below `<path>`, so `<address>` means `<path><address>`" (approved by the developer on 2026-12-24). 0.3 until links are adjudicated |
| PB-U | no page, or two that qualify; a page without a base address, or with one that a template fills, that is relative or on another host; a worker, which resolves against its own script: a file with a path segment that says so (`worker`, `sw`), or one a `new Worker(…)`, `new SharedWorker(…)` or `serviceWorker.register(…)` of the repository names; a repository with a script that creates a `base` element, writes one with `document.write` or sets the `href` of a selected one, or any file but a page or a document whose text holds `base href`, which writes or replaces the element; a `baseHref` option (`angular.json`, `project.json`) or a `--base-href` in any file but a document that differs from H; an Angular build with `localize` or `i18n.locales`, which serves each language below its own address; an empty address; a scheme in the first segment | row PB-2 (an unresolved base spelled `page-relative`); a worker's address is not read |
| SJ-1 | `L.join('/')` where L is an array literal without holes, a rest parameter of the helper being read, or either after `.map(F)` with F `encodeURIComponent` or `String`, by name or as `(x) => F(x)`; a spread in the literal adds the elements of such a list. A helper may end in a rest parameter it never writes | the elements with a slash between them, one segment for each value that is not read; `null` and `undefined` give an empty text, as `Array.prototype.join` does |
| SJ-U | any other list (`.filter(…)`, a variable), an element with several values or an object, a written text `encodeURIComponent` would change | the existing rules: `dynamic` |
| CF-1 | `this.K` in a class declaration, where the class declares the instance field K with an initializer, read in a method, an accessor, the constructor, an initializer after K's, or an arrow function in one of them. Nothing else can give K a value: no production class below the reading one, a class expression or one that extends a mixin's result included, declares K or hands `this` to `Object.assign`, `Object.defineProperty`, `Object.defineProperties`, `Reflect.set` or `Reflect.defineProperty`; and no production code writes a member K (`.K = …`, `['K'] = …`) of any object for a public or `protected` field, in the class itself for a `private`, `#private` or `readonly` one. An Angular template writes the target of a two-way binding and what an event handler assigns; a `.vue`, `.svelte` or `.astro` file what stands before an assignment operator and the target of `v-model` or `bind:` | the initializer's value, read by the existing rules in the class's module. A method `m(path)` that sends a text field followed by `path` is a wrapper, as one with a constant prefix, unless the field's text ends in a slash |
| CF-2 | the same with K declared by the nearest superclass that declares the name, each superclass resolved to one class declaration of the repository (at most eight) | as CF-1 |
| CF-3 | a field without an initializer whose one write in the class is a statement `this.K = V` directly in the constructor's body, read after it when the read stands in the constructor | the value of V in the constructor |
| CF-U | a field with a decorator (`@Input()`), a static member, a getter, a constructor parameter row KC-2 does not read, a class expression, `this` in a `function`, an object's method or a nested class, `this?.K`, a field read before it has its value, any field the conditions above refuse | `dynamic`, as before |
| IW-1 | an interceptor that row WO-R3 does not admit, read whole from the syntax tree (forms below), that writes `p.params`, or puts text that starts with `?` (or a separator chosen by `p.url.includes('?')`) behind `p.url`; or that only throws or rejects | no change: links compare paths, and a query follows the path; an interceptor that never returns sends nothing |
| IW-2 | `p.baseURL = p.baseURL \|\| E` (also `??`, `\|\|=`, `??=`, or `p.baseURL = E` under `if (!p.baseURL)`); `p.baseURL = E` | a request without a base of its own has the base E, read as at `create(…)`: a literal, or an unresolved base spelled as E. The second form replaces a base the request has |
| IW-3 | a write of `p.url` or `p.baseURL` under conditions on `p.url`: `p.url.match(R)`, `R.test(p.url)` with a regular expression literal, `p.url.includes(T)`, `startsWith(T)`, `endsWith(T)`, directly or through a constant, negated, joined by `&&`, or before an early return | decided for each call, on the address as it was where the condition reads it, before or after the writes above it. Once a query stands behind the address, only `startsWith` with a text without `?` is decided. The write is left out when a condition cannot hold for the address: it is written out and the test fails, or no values of its unread parts, one path segment each, can satisfy it |
| IW-4 | `p.url = C + p.url` (also as a template, and with a constant bound to `p.url` after its last write) with C a text, or a base address that is not read | the address with C before it. An empty C changes nothing, whatever the conditions |
| IW-5 | `X.defaults.adapter = E` that runs only when a build variable has a given text: inside `if (F)` or after `if (!F) return`, F comparing `import.meta.env.K` or `process.env.K` with a string literal, directly or as a constant of the module | the calls of X keep their address and their links, which assume `MB-V1`: "the production build does not set `K` to `<text>`"; `build_guards` names the variable, the text and the line; 0.3 until links are adjudicated. No claim when a committed `.env` or `.env.production` at or above the file sets that value, when a file of commands (not a workflow of a build service, whose jobs also build demonstrations) holds `K=<text>` or `K: <text>`, or for `NODE_ENV` or `MODE` compared with `production` |
| IW-6 | an interceptor that returns `new Promise((resolve) => { … resolve(p) … })` or `Promise.resolve(p)` | read as one that returns `p` |
| IW-U | any other write of the address, the method, the adapter or another key of row AX-G1; a write under a condition that is not decided for the call, in a `try`, a loop or a nested function, or by an interceptor registered elsewhere than at the module's top level, on a receiver that may be another object, or in a module that may not be loaded: neither the one that creates the object, nor reached by static imports from it, from the calling module or from an entry that a page or a bundler's configuration names; the address before a write put back after it; a text before an absolute address or one that starts with a value that is not read; two interceptors that change the same address, or one that writes it beside another with a condition on it (axios runs the last registered first); any write when the repository removes a request interceptor (`eject`, `clear`) or hands `interceptors.request` on; an interceptor with a form not listed | the call is `dynamic` (row AX-G1), or for a form not listed row AX-U1 decides |

The interceptor is an inline function, or the one function its file or a
module it imports binds to the name, with one plain parameter `p`; a second
argument of `use` is absent or a function that only rejects, throws or hands
its error back. Its statements are declarations, assignments, `if`, `for`, `while`, `try`,
`throw`, `return` and expression statements. `p` may stand under another
constant name (`const config = p`, or a copy `const next = { ...p }`, after
which the first name is neither written nor returned), as an argument of a
statement `f(p)` whose f is such a function and leaves the address alone, and
otherwise only as a member read of a key that keeps the address or of `url`,
`baseURL`, `method` and `params`; any other use of `p` itself is not read. Every way out
returns `p`, a copy that changes only keys that keep the address, a promise
of either, or a rejection. A link reads at most 200 interceptors, loads and
walks at most 24 MB of their files, and decides conditions within 20 million
steps; what is left is not read. The module-level `X.defaults.baseURL = V` that is
applied as the object's base is no rewrite of its own file (rows AX-G1 and
AX-T2).

Known gaps: a page that several bundles share is taken for the page of all
code of its package; a server-rendered page of another format (`.ejs`,
`.jsp`) is not seen; where a page without a `<base>` is served is not known; `Object.assign(service, …)` from outside a class
is not seen as a write of its public fields; an instance created by
`httpResource` is no call yet; a superclass's `HttpClient` field gives no
receiver.

## Base addresses that are not read

extractors-71 (ADR 0120). An address behind a base Graphvein cannot
read (`axios.create({ baseURL: import.meta.env.VITE_API_URL })`) used to match
a route as if the base were not there. These rows say when that is allowed. The
code table is `clients.BaseRows`; `TestOpenBases` holds a program for every
form and `TestOpenBasesOracle` sends its call with axios.

A base expression is taken apart into its values: both sides of `||`, `??` and
`?:`, the operands of a text, every value a file writes to a variable, the
arguments the calls of the file give a parameter, every `return` of a function
of the repository, and the members of an object literal or of an imported JSON
file. `String(X)`, `X.trim()`, `Object.freeze(X)` and a removed trailing slash
keep X. A value is read only in these forms, and is one of:

- *empty*: `''`, `undefined`, `null`, or an origin of the caller's own machine
  (`http://localhost:3000`);
- *a host*: any other origin without a path (`https://api.example.com`), or one
  whose host is not read (`https://${tenant}.example.com`);
- *a setting*: an environment variable (`import.meta.env.X`, `process.env.X`, also
  through a constant or a pattern, and a build-time constant of row BC-1), or a
  chain of names that starts at a parameter or at an import whose module is not
  read;
- *a written path* P: `/v9`, `/api` behind a setting (`${API_URL}/api`), or the path
  a file gives an environment variable: an environment file (`.env`,
  `.env.example`) or a file of commands (a compose file, a Dockerfile) in the
  package of the call or in a directory above it, a Dockerfile anywhere, or the
  `define` of a bundler's configuration. A value the secret classifier
  withholds is not used;
- *not read*: anything else, such as a member of a call, of `new`, of a class or
  of an object with a getter or a method, and a global of the page. A variable
  whose written value reads the variable itself is never left out.

The member of an object is read when no production code writes a member of that
name, and the object is used only in member reads and exports, in its own module
and in those that import it; otherwise it is a setting beside its written value.

The expression is the `baseURL` of the call, of the axios object or its
`defaults.baseURL`, what an interceptor writes, the prefix of an Angular
interceptor, the `baseUrl` of a hey-api client, `prefixUrl` of got, `prefix` of
ky and `baseUrl` of request, or what stands in front of a written address. Of
several writes (`defaults.baseURL`, `setConfig`) each that is read gives its
values, and none counts as the only one. A runtime base (row UP-39) is a setting.

| Row | Form | Claim |
|---|---|---|
| AB-1 | every value is a setting, or one value is empty | the address may match a route exactly without the base. When every value is read there is nothing to assume. Otherwise the link assumes `AB-V1`: "`API_URL` holds no path, so `/items` is the whole address" (approved by the developer on 2026-12-24): 0.8 for an environment variable, 0.3 for any other expression, which is not judged. The number is judged on 73 independent bases of 741 public projects, many calls below one base counted once: of 43 whose deployment files decide it, the assumption holds for 40, is false for 2 whose link is right (a proxy removes the path), and 1 link is wrong; 0.8 is the lower bound of 40 in 43. 20 of the 73 have no value in any file. The same number holds for documentation examples and between repositories. Several settings are named together ("`API_URL` or `API_HOST` holds no path"). The path entry names the base in `base_setting`, also when it has no link, for project links |
| AB-2 | a value with a written path P | an address of its own, P and the address. After a setting it is read by row AB-1 (`API_URL + '/api'`: the base is unresolved and `API_URL` holds no path). Where P stands in place of a setting (`API_URL \|\| '/v9'`) the link assumes `AB-V1`: "`API_URL` is empty or ends in `/v9`, so `/v9/items` is the whole address"; where a file gives the variable the path, "`API_URL` ends in `/v1`, as in `.env.example`, so `/v1/items` is the whole address" (approved by the developer on 2026-12-24); 0.3 (3 judged bases). When a server or bundler configuration of the repository takes P off again (`rewrite ^/api/(.*) /$1` or a `proxy_pass` with a path in nginx, `handle_path` or `strip_prefix` in Caddy, `stripprefix` in Traefik, `rewrite` or `pathRewrite` of a development proxy), the address without P matches too: "`API_URL` ends in `/api`, as in `compose.yaml`, which `nginx.conf` removes, so the server gets `/items`", 0.3. With every value read it assumes nothing. Of the addresses of one base, those without a route are left out when another links, one that reaches the route the call reaches as a suffix is not repeated, and one that picks a route among those the suffix leaves open stands for the call |
| AB-3 | a value with a written path or one that is not read, and no empty one; a base that no expression gives (`ky` options of a version that is not proven) | the address never matches exactly without the base (`base_not_dropped`); a suffix match stays, since there the route shows the path. When only the address without the base has a route, no link: the entry lists the routes in `routes_without_base`, and one diagnostic for each package and base (`base_path_not_known`) names the `clients.base_paths` entry that links them. Under an empty entry an address that reaches no route keeps the reading it has without the entry |
| AB-4 | an address with a base these rows read and a route that ends in a catch-all, in another application than the caller's while several applications serve production routes. An application is the nearest directory with a manifest (`package.json`, `go.mod`, `pyproject.toml`, `pom.xml`, `Cargo.toml` and the like) | no candidate: a catch-all takes every address, so nothing says that the request goes there. A proxy that takes the base's path off says so |
| AB-5 | a value that is a host, or a written path behind one | the address has that origin, as a written absolute address: 0.7 and the origin assumption (row LF-1), "(not resolved statically)" for a host that is not read. Several hosts are several addresses. Beside a setting (`API_URL \|\| 'https://api.example.com'`) it also assumes `AB-V1` |
| AB-6 | an address behind a setting, called in a Next.js application, and a route of that application | the setting names a server, and nothing says that it is this one: the link assumes `AB-V2`, "`NEXT_PUBLIC_API_URL` points to this application itself, so `/api/items` is its own route" (approved by the developer on 2026-12-24), 0.3 (8 judged bases: 3 links right, 3 wrong, 2 not decidable, before this row refused the wrong ones). No link when a file or the code's own default gives the setting another host or port than the application's (3000, or the one its `next` scripts name), when a configuration forwards requests to the setting, or to a route that ends in a catch-all |

An address relative to the page is row PB-2's, one behind a document base row
BU-1's, and one matched below an unknown route prefix rows UP-13 to UP-20's;
each names its own assumption. A project link applies the same rows to the
stored address and says the first half of the text ("`API_URL` holds no path").

## Addresses without a link that a route may answer (T212)

extractors-73 (ADR 0151). An address without a link is not always one that no
route answers: often a part of it, or of the route's path, is not read. The code
is `clients.PossibleOf` and `clients.GroupStatus`; the fixture is
`testdata/fixtures/possible-routes`.

| Row | Form | Claim |
|---|---|---|
| PR-1 | an address with the status `unmatched` and no origin (or one on the developer's own machine, `http://localhost:3000`), and a route with the same method (as in the other rows) of which the start of the address is not read (base `unresolved`), or the start of the route's path (an `unresolved_prefix_paths` entry, a `basePath` that is not read, a route nothing readable mounts), or both. What is read of one is the end of the other, with at least one literal segment that is more than `api` or a version | still no link and status `unmatched`: equal paths alone prove nothing. A catch-all route counts when it shares such a segment (`/api/auth/{*all}` and `/api/auth/token`). The path entry lists the routes that fit best (the whole address before one with a rest that the unread start would have to be, a route of its own before a catch-all, then the most equal segments), at most ten, in `possible_routes` (`id`, `name`), their number in `possible_route_count`, and in `possible_route_unread` which start is not read (`call`, `route`, `both`; `server`: row LF-4). None is listed for an address of a system outside, a route of another Next.js application, a Next.js address that a literal rewrite takes, or an operation of a description |
| PR-2 | a call with the status `unmatched` and an address with PR-1's routes (or, in an index of an earlier version, `routes_without_base`) | every view, answer and file shows and counts the call with the status `possible_route` in place of `unmatched`. The index keeps `unmatched` |

`unmatched` is then left to calls for which no route fits in any reading of the
two starts. A call parameter where a route has a literal segment
(`/settings/{type}/test` and `/settings/radarr/test`) is not such a reading.

## Settings objects (T212)

extractors-73 (ADR 0151). Code reads the address of its server from an object
instead of the environment itself. The member stands for the variable behind it,
and the rows above (CP-5, EB, NE and AB) read that variable. The code table is
`clients.SettingsObjectRows`; the fixture is
`testdata/fixtures/client-settings-objects`.

| Row | Form | Claim |
|---|---|---|
| ES-1 | `O.K`, `O` the module `const` of a call `createEnv({...})` of `@t3-oss/env-core`, `@t3-oss/env-nextjs` or `@t3-oss/env-nuxt` (its own file or an imported one), `K` a key of `server`, `client` or `shared` with a zod schema of checks only (`string`, `url`, `optional`, `min` and the like), and the value of `K` in `runtimeEnv`, `runtimeEnvStrict` or `experimental__runtimeEnv` an environment member; also `runtimeEnv: process.env` or `import.meta.env`, a server key that `experimental__runtimeEnv` leaves out, and env-nuxt without `runtimeEnv` | the environment member, `process.env.NEXT_PUBLIC_API`; with `.default("text")` it is `process.env.NEXT_PUBLIC_API ?? "text"` |
| ES-2 | `window.A.B` (at most four names, `globalThis` alike), `window` not bound, `A` no property the browser defines; `window.NAME` in capitals (`window.__API_URL__`) | a setting that is not read: base `unresolved`, `base_expression` as written; a link rests on `AB-V1` at 0.3 |
| ES-3 | a name a module or function `const` takes out of such an object without a default: `const { appSubUrl } = window.config` | as ES-1 or ES-2 |
| ES-D | anything else: a schema that changes the value (`transform`, `trim`, `coerce`, `preprocess`) or is not zod's, a value in `runtimeEnv` that is no environment member, a key without a schema, a spread in the options, a `createEnv` of another module | none: the rules above |

## Addresses that send no request (T212)

| Row | Form | Claim |
|---|---|---|
| NR-1 | an address that starts with `data:`, `blob:` or `about:`, as a text, a constant or the first piece of a template or concatenation | no call: `fetch` reads what the page itself holds. When a call has several addresses, only these are left out |

## Client classes and SWR fetchers (T151)

extractors-71 (ADR 0125). Two layouts that kept a whole frontend's
calls out of the map: a class around an axios instance or `fetch` whose methods
send the requests (KC), and `useSWR(key, fetcher)` with a fetcher that is
handed over (SK). The code table is `clients.ClientClassRows`; the fixture
`testdata/fixtures/client-classes` has a call for every row,
`TestClientClassContract` checks the calls and that every row's branch reports,
`TestClientClassRefusals` the refusals that need another file, and
`TestClientClassOracle` runs the fixture with axios, React and SWR and compares
every request. The fixture `testdata/fixtures/client-class-cases` holds the forms
that are easily read wrong, with `TestClientClassCases` and its own oracle, and
`TestClientClassLayers` bounds the constructions read.

| Row | Form | Claim |
|---|---|---|
| KC-1 | `this.K.get(…)` (also `x.K.get(…)` with x an instance of row KC-4) where the field K of the class, or of a superclass, has one value under rows CF-1 to CF-3 and the value is an axios object | a call of that axios object. A method whose address ends in a parameter behind a written `/` (`one(id)` with `/items/${id}`) keeps its request as its own, unless some call `x.one(…)` in production code, whatever x is, gives that parameter a text or template with a `/` before any `?`; then, and when it hands a whole address on, it is a wrapper: its callers are the calls, and its own address links to nothing. The axios tracking (row AX-T1) follows the members of the name K when only the file of the class reads or writes a member of that name; otherwise the object leaves the tracking there (row AX-U1) |
| KC-2 | a constructor parameter (also a parameter property, `constructor(private http: AxiosInstance)`) that is never written: its value is the argument of the production code's `new C(…)`, or of the `super(…)` call of a class below, its default when the argument is missing | the argument, read where it is written, when every construction gives the same axios object, the same text or an instance of the same class. A field whose value holds the parameter in an expression (`root \|\| '/api'`, `root.replace(/\/$/, '')`) is read once for every construction, and all must give the same; with the argument known, `A \|\| B` is A when A is a text that is not empty `A ?? B` is A when A is neither null nor undefined, and `C ? A : B` is decided when C is made of such texts, their `length`, `===`, `!==`, `&&` and `\|\|`. A base address that names the parameter anywhere else, such as `axios.create({ baseURL })`, is read the same way |
| KC-3 | `this.m(…)` with m declared once as a method by the class or its nearest superclass that declares the name, and by no class below; `super.m(…)` | the call runs that method: a wrapper invocation when the method is a wrapper. Where a class of the repository that extends it declares m again, `this.m(…)` and `x.m(…)` with an x whose class is not known exactly are no invocation (row KC-U), also where a `calls` edge names the method; a method m of an unrelated class changes nothing. A class handed to code as a value counts as extended by each class whose superclass is a name of a function, not of the module (a mixin, `(Base) => class extends Base {…}`) |
| KC-4 | `x.m(…)` where x is a constant bound to `new C(…)`, also imported, a default export or a member of a namespace import; `new C(…)` itself; a field or constructor parameter that holds one | as KC-3, for exactly the class C |
| KC-5 | a `fetch` address that starts with `this.K` before a path, K with one value that is no written text | the field is a base address that is not read: rows AB-1 to AB-6 read its value once for every construction (KC-2); when they differ, or a construction is not known, the base is not read (row AB-3) |
| KC-6 | the options E of `axios.create(E)`, `axios` also as `require("axios").default`; also written `create(E)` with `import { create } from 'axios'` (under any name; axios exports it from 1.16.0 on, so not where the lockfile or a fixed version in the manifest says an older one): a literal, a constant of the module or of the function around it, or a constructor parameter (KC-2). The entries of an object are read in order, a spread as the entries of the object it names; the last `baseURL` counts | the base address that entry has. An unconditional module-level `X.defaults.baseURL = V` on the created client replaces it (as in "Axios bases" above); any other write of its `defaults` that may change the address makes it not read (row AX-G1). When the last entry that may be a `baseURL` is not read (a spread or a name that is not, a condition with one on either side, a computed key), the base is not read (row AB-3) |
| KC-7 | the config of an axios call, read as the options of KC-6; behind a wrapper, with the caller's arguments in place of the wrapper's parameters | the call has that base; without a `baseURL` that of its object; not read as in KC-6. The `url` and `method` of `request({ …, ...S })` are read by the same order, and are `dynamic` when the last entry that may give them is not read |
| KC-8 | a condition `A === B` or `A !== B` whose sides are known values: `body: data !== undefined ? JSON.stringify(data) : undefined` where the call gives no `data` | the branch the comparison picks, so a GET of such a client has no body and is sent (row FI-5) |
| KC-U | anything else: an options object, of a module or of a function, that is an argument of a call or a construction other than an axios request or creation, a SWR hook, a built-in function that only reads its argument (`Object.keys`, `values`, `entries`, `getOwnPropertyNames`, `hasOwn`, `freeze`, `isFrozen`, `JSON.stringify`, `fetch` and the functions of `console`, the global names not shadowed), and a function or constructor of the repository that writes no member of the parameter and hands it to none that may, a pattern's names counting for the parameter; a construction `new X(…)` whose X is not resolved, for the classes named X, and for those of the modules its file loads with `import()` or `require()`; a method or field some code writes as a member of that name, a method a class below declares, one declared twice, static, computed or behind an accessor; a class handed to other code (an argument, a stored value) or named in a `.vue`, `.svelte` or `.astro` file, whose constructions are then not all known; a superclass that is not one class of the repository; different arguments; a method that writes the parameter it hands on or puts a text behind it | the existing rules: no call, or `dynamic` |
| SK-1 | the key of `useSWR(k, f)` or `useSWRImmutable(k, f)`: a text, a template, a constant, a function that returns one, and conditions with an empty key (`c ? K : null`, `c && K`; `undefined`, `false` and `''` are empty too). Only the whole key can be empty: a guard inside a text (`'/items' + (q && '?q=' + q)`) is a part that is not read | the address of the request; no request for the empty key, so the call is conditional |
| SK-2 | f, the second argument or the `fetcher` of the configuration object that stands in its place, names a function (a constant or a declaration of the module or the component, an import; also `fetcher<T>`) that sends its first parameter to one request, which is a GET when SWR gives it the key alone; also one that hands its options parameter on whole (`(input, init) => fetch(input, init)`) | a GET of the key through that function, with its prefix and its axios object |
| SK-3 | f is a function written in place with one plain parameter, or a second one it only hands on as the options of `fetch` (`(resource, init) => fetch(resource, init)`), which it does not write, and one request in its text, a GET of the parameter sent directly or through a wrapper, not inside a nested function | the same; the inner request is `status: wrapper` |
| SK-4 | f is `get` of an axios object (`api.get`), or the global `fetch` | the same |
| SK-5 | no fetcher (no argument, `null`, or only a configuration object), and the application (the nearest directory with a manifest) has one `<SWRConfig value={{ fetcher }}>` with a fetcher rows SK-2 to SK-4 read, outside tests and files that import a test library, which encloses everything the application renders: from the only render call (`createRoot(…).render`, `hydrateRoot`), or from Next.js's `pages/_app` or root `app/layout`, each component on the way shows one other component and nothing beside it, has no attribute with an element or a function, and returns nothing else but `null`, `undefined` or `false`. SWRConfig counts under every name an import gives it. The fetcher's name is read where the element stands. An application with pages of both Next.js routers is enclosed only below the directory of the router whose root holds the provider | a GET of the key through the provider's fetcher. A call in a file of the components around the provider has none |
| SK-6 | f, written in place or a function of the file, takes no parameter and holds a request that is read (`() => load(id)` with a wrapper `load`) | no call of its own and no diagnostic: the requests f sends are calls where they are written |
| SK-7 | a spread `...(A && {…})` in a `fetch` init whose object has no entry for the key being read, or whose A is known to be false | the spread does not change that key |
| SK-U | any other key (an array, a function, an object) or fetcher (another method, two requests, a parameter it writes, a name that is not read); a configuration with a middleware (`use`), or, without a fetcher, one that may hold a fetcher (a name, a spread); a middleware in a constant the configuration is or spreads, and every call of an application with a provider that names `use`; SWRConfig handed on as a value; a provider whose value is no object literal or has a middleware, two providers with a fetcher, a second render call, a component beside the provider | the info diagnostic `swr_call_unread` |

Known gaps: two objects of one class with different clients (each call could
be read by its own object); a method that is a class field
(`get = (url) => …`) is no wrapper, though the calls inside it are read; a
class of which the constructor's argument comes from a dependency injection
container; a prototype or an object changed with `Object.assign` or
`Object.defineProperty`; a constructor that returns another object; a class
with static members only; a `fetch` whose options are a parameter handed on
whole (`get(path, o) { return fetch(this.root + path, o); }`), which stays
`dynamic`; an axios config that is a function's parameter, taken to hold no
`baseURL` where no caller is read; an SWR configuration that is a parameter,
taken to hold no middleware; a hook of another file that the component around
the provider calls, taken to stand inside it; a fetcher written in place that
puts a text in front of its parameter itself; `useSWRMutation`; keys that are lists; an axios object handed to a constructor
still leaves the axios tracking, so its links name that place (row AX-U1).

## Paths handed to a function, a hook or a component (T159)

extractors-71 (ADR 0128). A request often stands in one function and
its path in another: `save({ path: '/name' })`, `useDiscover('/api/movies')`,
`<Slider url="/api/tv" />`. The place that gives the path is the call. The
wrapper rules above read a function that hands a parameter of its own straight
to the request; the rows below add what they leave out. The code table is
`clients.HandedPathRows`; the fixture `testdata/fixtures/client-handed-paths`
has a call for every row, `TestHandedPathContract` checks the calls and that
every row's branch reports, `TestHandedPathRefusals` the refusals that need
another file, `TestHandedPathWork` bounds the work, and `TestHandedPathOracle`
runs the fixture with axios, React and SWR and compares every request.

| Row | Form | Claim |
|---|---|---|
| HP-1 | a request by `fetch`, axios or `useSWR` whose address takes its path from a parameter of the function around it: the parameter itself, a property (`args.path`), a name of a pattern in the parameter list or in a constant (`{ path }`, `{ path: p }`, `{ path = '/x' }`, `const { path } = args`, `const { path: p, ...rest } = args` with the rest as the other entries), also through constants of the function. In the address the parameter stands first, or behind texts and one base address, before any `?`; behind a written segment and a `/` (`/items/${id}`, `'/api/' + path`) it is a path only when no route answers the request as the function writes it. Behind it stand only texts, whole segments, among them another parameter alone between slashes, and the query. Some caller outside tests must give a path written with a `/`, more than an origin (`https://host`), which is a base address | each call of the function is a `client_call` at the caller, with the function as `wrapper` and the address, method and base the request has with the caller's arguments. An argument is read where it is written; an object entry by entry, a spread as the entries of the object it names, the last entry of a name counts. An entry of an object that has a name, a parameter or a constant of a function, is read only when no use of that name may write it: each use is a read of a member, a spread, the source of a constant pattern or another constant whose own uses write nothing, an argument of a request, of a function that only reads (row KC-U) or of one of the repository whose uses of the parameter write nothing, or a dependency of a React hook. A default holds where nothing is given. The method of a `fetch` is the last `method` entry of its options; a GET whose options may have a body is `dynamic` (row FI-5). A call that gives no path, or an empty one, is no call; an empty alternative beside a path is left out. The request in the function gets `status: wrapper`. Confidence and assumptions are those of the same request written at the caller; the evidence of a link lists the caller, each call on the way and the request |
| HP-2 | the request stands in a function inside the one that is handed the path (an effect or a callback of a hook), or is a `useSWR` call whose key is the parameter | as HP-1, for the outer function |
| HP-3 | an element `<C path="…" />` of a component C that is a function of the repository (a `renders` edge) that its name is bound to, itself or inside React's `memo`, `forwardRef` or `lazy`: its attributes, spreads included, are the entries of the first argument. Its children, `className`, `style`, `key` and `ref` are entries whose value is not read | as HP-1, with `element: true` on the call |
| HP-4 | the function hands the path on to another one of rows HP-1 to HP-3, up to four functions | the outermost place that writes the path is the call; the calls on the way are none |
| HP-5 | `useSWRInfinite(k, f)` whose key function k, written in place or a constant of the file, holds only constants, `if (…) return null` and one last `return` of a template, whose part before the `?` reads nothing that k declares | as `useSWR` with that template as the key: one request, whatever the page |
| HP-6 | the condition of a conditional expression, with `!`, `&&` and `\|\|`, that the caller's arguments decide; among them `x.startsWith('…')` of a value whose start is written | the branch it picks; else both |
| HP-7 | the request, or a call on the way, stands under conditions (`if`, `&&`, `\|\|`, a conditional expression, a branch before it that returns or throws, except before a function declaration) that the caller's arguments decide | a caller whose arguments rule the request out has no call |
| HP-U | everything else: a parameter the function writes, an entry that a use of the object's name may write, by that name, by another one or in code it is handed to (`const c = o; c.method = 'PUT'`, also with `var` in a block), or by a name that a constant pattern binds, the rest and a name with a default included (`const { path, ...more } = o; more.method = 'PUT'`), a `let` assigned under a condition; a spread that is not read after the path, or a path no start of which is read; a function that sends several different requests for one caller, or reaches more than four; a function inside a call of another one (`const Box = withTheme(function Box() {…})`), and a method a class below declares again (row KC-3), which may not run as the name says; a function declaration whose name is assigned again; options of the caller that may hold another SWR fetcher or a middleware; a parameter that is part of the query, or a segment of a request a route answers | no address (`dynamic`); when no caller's address is read, the request stays the function's own. An axios `baseURL` that is not read is a base address that is not read. A function that is also handed on as a value (a `passes_function` edge), and a component with a path of its own that is shown without one, keep their own request in the counts, since not every caller is known |

A call outside every function (`export const api = { list: () => send({ path:
'/items' }) }`) has a stored `calls` edge from the record that holds it
([callers](../lang/callers.md)) and is read like one inside a function; a call
without an edge has its function looked up by name or as a member of a
namespace import.

Known gaps: attributes given by `cloneElement` or `defaultProps`; options kept
in `useMemo`; a `GET` whose options get a body only under a condition, which
stays without a method; a function taken from a React context; an object of
functions a hook returns (`useApi('/x').post(data)`); a request function handed
over as a parameter; components of another file wrapped by `memo` or
`forwardRef`, class components, and templates of Vue, Svelte and Angular;
elements of a component a variable names; generated clients, `got`, `ky` and
other libraries inside such a function; a path whose slashes the function
removes with `replace`.

## Functions that return a function

extractors-72. `export const get = (base) => (path) => fetch(path)` is two
functions. `get('/api')` gives the base and sends nothing; the function it
returns sends the request, with the path its own caller gives. The code table
is `clients.ReturnedFunctionRows`; the fixture
`testdata/fixtures/client-returned-functions` has every form, and
`TestReturnedFunctionContract` checks its calls.

| Row | Form | Claim |
|---|---|---|
| RF-1 | `f(a)`, where f returns a function that reads the path from its own parameter | no call: a call by f's name gives f's parameters only, also where both functions end at the same place (`(base) => (path) => …`) or name the parameter alike. A path that f itself is given is read by the rules above, wherever the request stands (`(path) => () => fetch(path)`) |
| RF-2 | `f(a)(b)`, where f's `calls` edge is known and f always returns the same function: as the body of an arrow function, or by the only `return` of its block, which ends it. The address is that function's parameter, alone or behind written text, a base address or a parameter of f | a `client_call` with f as `wrapper` and the address and method the request has with the arguments of both calls |
| RF-3 | every call of f is one that RF-2 reads | the request inside f has the status `wrapper`; else it stays a call of its own that is not read |
| RF-U | everything else: a returned function that is kept, handed on or stored (`const api = f(a)`), three functions in each other, an `async` or generator f, a getter, two different returned functions, a parameter the code writes, a base built in a constant of f, a spread argument | not read by these rows |

## Generated clients that aren't in the repository

A project that generates its HTTP client often leaves the output out of Git. The
pages then see routes without a caller. `clients.GeneratedMissing` reads the
folder that the generator writes; where no file of the index lies in it, the
configuration gets the info diagnostic `generated_client_missing` with the tool
and the folder. No call is claimed. `GeneratedMissingRows` is this table
(`TestGeneratedMissing`).

| Row | Form | Claim |
|---|---|---|
| GC-1 | `orval.config.{ts,js,mjs,...}`: a written `output.target`, below a written `output.workspace`, or `output` as a text, of each entry | orval writes the client; nothing where the calls are read from the specification (`generated_client_absent` for each entry) |
| GC-2 | `openapi-ts.config.*`: a written `output` or `output.path`; a script of `package.json` with `openapi-ts ... -o <folder>` | Hey API writes the client |
| GC-3 | `openapitools.json`: `output` of a generator of TypeScript or JavaScript; a script with `openapi-generator[-cli] generate -g typescript-... -o <folder>` | OpenAPI Generator writes the client |
| GC-D | a folder that is put together, absolute or outside the repository, a server generator, and openapi-typescript, which writes types and no calls | nothing |
