# AngularJS `$http` calls

Graphvein reads the `$http` calls of AngularJS 1.x pages (ADR 0113) and links
them through the nginx service that serves the page. AngularJS sends a
path-absolute URL (`/api/orders`) to the origin the page came from, so the
route is known only through that server's configuration. A call is never
linked by its path alone.

The rules follow the AngularJS sources, versions 1.6.7 and 1.8.3 (`$http`,
`$httpBackend`, `$injector.annotate`, `angularInit`, `$controller`), and are
checked against both by the oracle below.

## Claim contract

Only the forms of these tables are read. Everything else is row AJ-U: no
record, or a record without a link where the call itself is proven.

### Requests

| row | what is read | claim |
|---|---|---|
| AJ-1 | the module: `angular.module(name)` or `angular.module(name, [...])` with a literal name, where `angular` is the unbound global, `window.angular`, or a parameter of an immediately invoked function that receives one of them; a chain of module methods on it; a variable with one assignment, its declaration, holding it | none alone |
| AJ-2 | the registration `controller`, `factory`, `service`, `directive` or `filter` with a literal name, or `run`, with a function written in place, an array annotation, or the name of a function declared once in the file (`service` not with an arrow function, which AngularJS cannot construct) | none alone |
| AJ-3 | implicit injection: every parameter a plain name, one of them exactly `$http`, no `$inject` on the function (`undefined` as a last parameter is a plain name) | the parameter is `$http` |
| AJ-4 | array injection: string literals before the function, `$http` at the position of a plain parameter | the parameter is `$http` |
| AJ-5 | `f.$inject = [...]` of string literals, one assignment, a statement of the block that declares `f` | the parameter is `$http` |
| AJ-6 | `$http({...})` on that parameter, never assigned: an object literal without spread, computed or repeated keys; `method` a string literal in any case (`JSONP` is sent as `GET`), or absent (`GET`) | a `client_call` with its method |
| AJ-7 | `$http.get`, `.delete`, `.head`, `.jsonp` (`GET`), `.post`, `.put`, `.patch` with the URL as first argument | a `client_call` with its method |
| AJ-8 | the URL: string and template literals, `+`, and a variable with one assignment, its declaration, in a block around the call and before it (in the top scope of the script only a `const`: the page's other scripts share the rest); any other part is a parameter; the text before `?` or `#`, starting with `/` and not `//`, dot segments removed as the browser does | the call's path template |

### The page and its server

| row | what is read | claim |
|---|---|---|
| AJ-P1 | the script file is served as committed by an nginx service that publishes its port (rows NG-S of `docs/extract/service-identity.md`), and nginx answers the script's URL from that folder | none alone |
| AJ-P2 | an HTML file served the same way loads the script with `<script src>` | none alone |
| AJ-P3 | the page's first `ng-app` (or `data-ng-app`, `ng:app`, `x-ng-app`) names a module that is, or requires, the module of the call; each module on the way is created once by the page's scripts, or is one of AngularJS's own (`ng`, `ngAnimate`, `ngAria`, `ngCookies`, `ngMessages`, `ngParseExt`, `ngResource`, `ngRoute`, `ngSanitize`, `ngTouch`) | row SI-P1: the call goes to that nginx service, whose `location` rules (SI-G1) name the service and the path it receives |

The link is inferred. It names SI-V21 (the page's server), SI-V9 (the
gateway's route), SI-V20 where the configuration is rendered from a template,
and the sets of the upstream service.

### Refusals

A proven call that a row below stops is recorded with status `unplaced` and
the reason; `page_note` names the evidence.

| row | evidence | reason |
|---|---|---|
| AJ-R1 | `interceptors` in a script or page under the served folders | `page_requests_changed` |
| AJ-R2 | `$http`, `$httpBackend` or `$xhrFactory` replaced or decorated, any use of `$provide`, or `$http` itself changed: a write to a member of the injected parameter (whatever its name), of a variable set from it or of a property `$http`, or one of them given to `extend`, `merge`, `assign`, `defineProperty` and their like; a write below `$http.defaults` is none | `page_requests_changed` |
| AJ-R3 | `XMLHttpRequest` assigned or its prototype changed, or a service worker | `page_requests_changed` |
| AJ-R4 | a required module that no script of the page creates, or that is created twice; the call's controller, filter or service registered more than once by the page's scripts (services, factories, values, constants and providers share their names; directives and `run` functions add up) | `page_requests_changed` |
| AJ-R5 | `ng-strict-di` on the page and implicit injection: AngularJS throws | `page_requests_changed` |
| AJ-R6 | a `<base href>` with another origin, or a script that makes a `base` element by an expression other than `location.pathname`; jQuery's own published files are exempt | `page_requests_changed` |
| AJ-R7 | no page and server proven, or an nginx service that is not read and may hold the script | `page_server_not_read` |
| AJ-R8 | more than one gateway service serves the page, or another gateway forwards to it | `page_server_not_read` |
| AJ-R9 | the call stands in an inline script, or its module in a variable the script does not declare (`app.controller(...)` with `app` from another script): the call is listed, not followed | `page_server_not_read` |

### Default

| row | form | claim |
|---|---|---|
| AJ-U | `$http` passed on, stored or renamed; other registration forms (object maps, classes, providers, components, controllers inside a directive or route); a configuration object that is not a literal; a relative URL or one with an origin; a `cache` option that is not `true` or `false` | none |

## What is stored

A `client_call` node with `library: "angularjs"` and the attributes of every
client call. `service_identity`, `status` and `unplaced_reason` follow the
[outbound HTTP contract](../contract/claims/outbound-http.md). Added:

| attribute | meaning |
|---|---|
| `page` | the HTML file the call's server was proven through |
| `page_note` | the evidence of a refusal (rows AJ-R1 to AJ-R9) |

The search for rows AJ-R1 to AJ-R3 reads the whole text of every script and
page the service serves, comments and strings included, so it can only lose a
link. AngularJS's own published files (`angular*.js` with the license banner)
are not searched.

## Oracle

`bash scripts/oracle/angularjs_http.sh --scratch DIR` runs the reader's own
cases in AngularJS 1.6.7 and 1.8.3 under jsdom with a recording
`$httpBackend`, and starts the pages of
`internal/extract/angularjs/testdata/pages.json` with AngularJS's automatic
start. Every request the reader claims must be sent, and every page must
start the module and injection mode the reader reads. Run of 2026-12-22: 58
call cases, 17 pages and 27 pages of several scripts
(`testdata/scripts.json`) in both versions, 98 claimed requests, no
disagreement. The entrypoint scripts have their own oracle
([service identity](service-identity.md#oracle)).

## Limits

- Scripts of other origins (a CDN, an analytics tag) are not read; a link
  names that in SI-V21.
- A script the page adds while it runs is not followed, but every script the
  service serves is searched for rows AJ-R1 to AJ-R3.
- `app.controller(...)` with `app` declared by another script, and inline
  scripts, are listed under row AJ-R9 and never linked. Both forms are
  common in small applications.
- `$http` passed to another function that changes it there is not seen, nor
  is a controller registered under a computed name.
- Names a page's scripts register are counted in their text, so a
  registration left in a comment counts too and refuses the calls.
- Two scripts that declare one `const` stop the second with a syntax error in
  the browser; its calls are still read.
- A server with a regular expression `location` (`location ~* \.css$`) serves
  no proven page, unless an exact or `^~` location answers first. Any
  `.dockerignore` in the build context and any `RUN` that changes files (`rm`
  before the `COPY` included) refuse the same way, whatever they hold.
- Only nginx services of Compose files are page servers; a page that Express,
  Apache or a build tool's server delivers proves none.
