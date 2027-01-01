# Claim contract: login checks per route

ADR 0131. Rows `LC-1`..`LC-54`, the assumptions `LC-V1`..`LC-V10`
and the default row `LC-D`. They say when a route has a login check, when
none was seen and when that is not known. The Go table `Rows`
(`internal/extract/logincheck/contract.go`) lists the same rows in the same
order; `TestContractTable` keeps the two 1:1, the column Built included.

The state says what the code shows. It is no judgement about the route.

## What a login check is

A login check is code that runs before the route does its work and refuses a
request without valid credentials. A function, dependency, guard, extractor or
wrapper counts when all four hold:

1. **It reads a credential**: the `Authorization` header; a cookie or session;
   an API key in a header, query parameter or connection parameter whose value
   is compared or looked up; the request's user as an earlier step stored it;
   or a library call of LC-18. A value of the request body is no credential.
2. **It refuses without one.** With the credential absent every path ends in
   401, 403 or a redirect to a page of the application, and none reaches the
   route.
3. **It always runs**: registered without a condition, before the route, on
   every way that leads to it. A literal argument selects its branch.
4. **Nothing is written before it**: no table write and no outbound call stands
   before it in the handler. A call that is followed is judged by its body. One
   that is not followed counts as a write when its name says so (`create`,
   `save`, `commit`, `updateUser`) or when it is a `fetch` that does not read.
   The name only takes a claim away: the route is then not known.

What happens to a request without credentials decides. A 401 or 403 in the code
alone does not: an optional check answers 401 to a wrong key and lets a visitor
through.

How it is found out: the function runs over its syntax with a request that has
none of these. A credential reads as missing, a condition that cannot be decided
takes both branches, calls of the repository are followed 8 deep, and each way
ends in passing the request on, refusing it or something else. A list of a few
known items is run item by item; any other loop runs once or not at all. Once
an answer is sent, code that can't pass the request on and only writes the body
or a log line is not followed. A function that calls itself with nothing changed
ends in one of its other ways. More than three ways out of a function that differ
only in a value which tells nothing about the visitor, such as the name of a
cookie put together from settings, are one way with what these values share. When
a run has more than 9,000 steps or 400 ends, nothing is decided.

- All ways refuse, and a credential was read on one that answers 401 or 403 or
  redirects: a check.
- A way passes, and all its conditions were decided: LC-21 when it read a
  credential, nothing otherwise.
- Some ways refuse and some pass, and the code shows the conditions between them
  (the path or another value of the request): `some_requests`. When a condition
  asks for something the code does not show, such as the answer of a call that is
  not read: `some_cases`. Its text never says that a request gets through.
- It hands the credential to another service and hangs on the answer:
  `other_service`, with the address as written and, when every refusal has the same
  one, the answer that makes it refuse. Rows LC-29 to LC-39 settle it when the route
  is read. A test before the question that refuses a missing credential stays a
  check.
- A refusal without a credential read on the way (a CSRF, origin or rate check, a
  wrong password in the body, a cron or webhook secret): `credential`.
- A plain ASGI middleware class runs like every other function: its
  `__call__` passes the request on when it calls what the constructor stored of
  its first parameter. When it keeps a request and the status is not read, or
  hands the raw request to code that is not read, it is not decided.
- A check that only looks at what an earlier step stored does not count while a
  step before it was not read: that step may sign visitors in as guests. A
  library whose name speaks of no login is no such step.
- Code that is not read ends in "not known", never in "no effect", when it may
  refuse the request:
  - it gets the request, the next step, or the store that holds a login read
    before (all languages);
  - it gets the credential, or runs after one was read and nobody uses its
    result or a function returns it as it is, such as `errors.deny()` (Python and
    TypeScript, where a call can end the request by throwing).

  In Go and Rust a call without the request can only return a value; the code's
  own condition on it then decides. Closed lists name the calls that refuse
  nothing: log lines, methods that shape a value, and packages that validate,
  hash, log or read a database (`Harmless`, `pyQuietPackages`,
  `tsQuietPackages`).
- An error goes to the clause that names its class or one it extends, and in
  TypeScript to the function of `.catch(f)` and `.then(ok, f)`. A class that is
  not read may match or not. In Go, what a function defers runs at its end when
  it panics or has not answered, and `recover()` takes the panic.

## States

Decided in this order, by `Way.Result` alone:

| State | When |
|---|---|
| `seen` | a check holds; unread code elsewhere on the way does not change it |
| `not_known` | no check holds, and something on the way was not read or not decided |
| `none_seen` | the way from the server to the end of the handler was read, and nothing on it is a check |

`declared` is a fourth value: the user marked a function on the way
(LC-23). It is applied when the route is read and never stored. An extractor
has to say that it read the whole way (`Way.ReadToEnd`); a way that nobody read
to its end is `not_known`. A route without the attribute is `not_known` with the
cause `framework`.

## The attribute

`login_check` on a route holds `version`, `state`, `checks`, `reasons`, `reads`,
`off`, `opened`, `steps` and `asks`. When the paths of a route differ,
`login_check_by_path` holds the same for each: `[{"path", "check"}]` (LC-53).

- A check has the name as written, the file and line that make it run, the place
  it runs, the function and its declaration when it is in the repository, its
  row, the answers a request without a login gets, further checks as text
  (roles, permissions), its assumptions and its confidence: 1 when the code
  proves it, else that of its weakest assumption ("Judged claims" below).
- A reason has its cause, name, file, line and detail. The sentence is written
  when it is read (`ReasonText`), not stored.
- `asks` holds one entry per step that asks another service: its calls, what it
  does for `401`, `403` and `fails` (`refuses`, `stops`, `passes`, `undecided`), what
  the call sends beside the visitor's login, and the `reasons` it settles by their
  position. The answer of the API has the settled state instead, and under `asks` the
  routes that are asked with their own state.
- `stops` on a check says that a request which lacks the header ends in an error of
  the program, because the client that asks with it throws (httpx and aiohttp for a
  header that is `None`). `answers` is empty then: the status of a refusal stands in
  the text of `asks`.
- `any_value` on a check says that no test of the login's value was seen, only one that
  a value is there.
- `steps` lists all that runs before or in the handler, so that one of it can be
  marked as a login check. Each stands once, where the request first meets it,
  however many ways through a function run it.

The API adds what several routes share once: `assumptions` and `causes` of
`GET /api/v0/access` hold each assumption and reason with an `id`, its text and
the number of `routes`; a row names them in `assumption_ids` and `reason_ids`. The
id is made from the text and is the same in every answer. The list of endpoints
has them under `login_checks`, the rows' `assumption_ids` and `reason_id` point
there.

## Texts

A reason follows "Why:". It names the line or file, who does what, and what was
not read, in one or two short sentences, without internal terms. A call in the
handler reads "Line 45 calls `name`, which ..."; everything else reads "`name`
(`file:line`) ...". `ReasonText` holds one form per cause; a new cause adds its
own sentence in the same form. Examples:

| Cause | Sentence |
|---|---|
| `status` | Line 45 calls authenticateMcpRequest, which may refuse a request without a login. Its answer is only decided while the program runs. |
| `status`, an action that fails | signOut (app/actions.ts:21) stops a request without a login with an error, because it reads a value of the user, and there is none. |
| `presence` | OpenApiValidator (server/index.ts:239) only looks whether the cookie connect.sid or the header X-Api-Key is there, not whether it is valid. |
| `receives_app` | initDemoData (server/index.ts:261) receives the app and may add a login check that Graphvein didn't see. |
| `procedures` | Line 6 calls fetchRequestHandler, which hands the request to tRPC procedures. Each procedure is listed with its own login check. |
| `condition` | auth.RequireAuthentication (internal/web/routes.go:299) runs only if h.config.Authorization.Provider != NONE. |
| `condition`, its text not kept | auth.RequireAuthentication (internal/web/routes.go:299) runs only under a condition, so it may not run for this route. |
| `other_service` | remote_login (gateway/main.py:43) asks {USERS_URL}/verify and refuses when the answer isn't 200. |
| `other_service`, by the content of the answer | remote_login (gateway/main.py:43) asks {USERS_URL}/verify and decides by the answer. |
| `asks_route`, none seen | remote_login (gateway/main.py:43) asks GET /verify of users, where Graphvein saw no login check. |
| `asks_route`, not known | remote_login (gateway/main.py:43) asks GET /verify of users. Whether that refuses a request without a login is not known. |
| `asks_route`, another answer | remote_login (gateway/main.py:43) asks GET /page of users, which doesn't answer 401 or 403 to a request without a login. |
| `asks_value` | remote_login (gateway/main.py:43) asks GET /verify of users, which looks whether a login is there. Graphvein saw no test of its value. |
| `asks_external` | remote_login (gateway/main.py:43) asks tenant.auth0.com, which is not part of this project. |
| `asks_unplaced` | remote_login (gateway/main.py:43) asks another service at {USERS_URL}/verify. Graphvein couldn't tell which one that is. |
| `asks_several` | remote_login (gateway/main.py:43) asks one of 2 routes, and not both refuse a request without a login. |
| `asks_open` | remote_login (gateway/main.py:43) lets the request through when users doesn't answer. |
| `asks_own` | remote_login (gateway/main.py:43) asks users with a login of its own (X-Service-Key), which may be accepted without a login of the visitor. |
| `asks_error` | remote_login (gateway/main.py:43) stops a request without a login with an error, not with 401 or 403. |
| `asks_body` | remote_login (gateway/main.py:43) decides by the content of the answer from users, which is only known while the program runs. |
| `asks_cached` | remote_login (gateway/main.py:43) may use a stored answer instead of asking users. |
| `asks_loop` | remote_login (gateway/main.py:43) asks GET /verify of users, whose login check leads back to this route. |
| `asks_unread` | remote_login (gateway/main.py:43) asks users. Graphvein couldn't read all that the call sends, or how its answer is used. |
| `some_requests` | guard (app.ts:12) refuses some requests without a login and lets others through. |
| `some_cases` | a.Token(on) (app.go:115) refuses a request without a login in some cases. Graphvein couldn't read in which. |
| `application` | TokenGate (src/admin/main.py:12) is registered on an application that Graphvein couldn't identify, so it may not run for this route. |
| `override` | current_user (app/main.py:20) is replaced at app/dev.py:30. Graphvein doesn't know whether that applies to this route. |
| `rules` | SecurityConfig.filterChain (SecurityConfig.java:40) holds rules that are only decided while the program runs. |
| none seen, turned off | Line 77 calls parseRequest with skipAuth: true, which turns its login check off. |
| none seen, handler of a package | The handler belongs to the package net/http/pprof. Graphvein read everything that runs before it and found no login check. |
| none seen, files | This route serves files. Graphvein read everything that runs before it and found no login check. |
| none seen, opened | SecurityConfiguration.java:74 opens this route with permitAll(). |

Roles and permissions beside a check read "Further check: `hasRole("ADMIN")`,
line 52".

## Judged claims

100 claims of 22 repositories were compared with their code: 40 of 40 "seen" and
40 of 40 "none seen" are right, and 17 of 20 "not known" named a reason that leaves
the question open. The three wrong reasons are repaired, each with a fixture. An
assumption's confidence follows from the bands of `entry.InferredFamily`: 5 to 29
cases are limited evidence, fewer give 0.3. Each of these assumptions is about one
named method, setting or variable, so a case is a different one of them, not a
claim that rests on it (row EF-17 of `entry-points.md`). Claims of several assumptions are never added up; a check that rests on
several has the lowest confidence.

A second set of 100 claims "seen" of umami, dokploy and papermark (rows LC-43 to
LC-45) was compared too: 100 of 100 are right.

| Assumption | Judged claims, all right | Different things they name | Confidence |
|---|---|---|---|
| LC-V1 | 3 | 3 methods | 0.3 |
| LC-V5 | 4 | 4 filters | 0.3 |
| LC-V6 | 4 | 2 settings | 0.3 |
| LC-V8 | 5 | 2 settings of one repository | 0.3 |
| LC-V9 | 1 | 1 setting | 0.3 |
| LC-V10 | 40 | 1 variable of one repository | 0.3 |
| LC-V2, LC-V3, LC-V4 | 0 | 0 | 0.3 |
| LC-V7 | 0 | 0 | that of the link |

## Claim contract

Built: whether an extractor reads the row today.

| Row | Title | Forms | Built | Rule |
|---|---|---|---|---|
| LC-1 | the way of a request | `place:server`, `place:app`, `place:router`, `place:route`, `place:dependency`, `place:handler`, `place:annotation`, `place:rules`, `place:file`, `place:spec` | yes | The way: everything that runs from the server to the end of the handler, in order. The state is decided on it. A mount that is not read, an order that is not proven or a chain that is not followed is a reason of LC-20. |
| LC-2 | reading a credential |  | yes | Condition 1. A credential is read, also through called functions within the shape depth. A name built at run time is not read as a credential. |
| LC-3 | refusing without one |  | yes | Condition 2. With the credential absent every path refuses: 401, 403 or a redirect to a page of the application. A path that reaches the route makes it LC-21; a path that cannot be followed makes it LC-20. A step in front of the handler that redirects to an address that is not read is LC-20 (`status`), because it may be a login page; in Go the address of the request itself with `https://` in front is none. |
| LC-4 | a factory with literal arguments |  | yes | A factory called with literal arguments: only the branch they select counts. A check that an argument turns off is listed under `off`. Another argument is LC-20 (`argument`, or `some_requests` when the value stays unknown to the end). |
| LC-5 | Express middleware |  | yes | Express: middleware on the application, a router, a mount or the route is a check when it holds the four conditions. `next(err)` and a thrown error answer with the error's own status: a literal in its constructor, or one it hands to its base class; 500 for an `Error` without one. A function with four parameters runs for errors only. An earlier route that covers the path and passes the request on counts like a middleware (`app.all("*", requireAuth)`), and so does the middleware of a router that is mounted earlier at a path that covers the route, and a function of `app.param`. An earlier route that answers every request itself says nothing about a later one. Registered under a condition, in an order that is not proven or on a path that may be another: LC-20. A middleware that asks for no login whenever it runs needs no such reason. An option of a library that is not read: LC-20 (`argument`). |
| LC-6 | gin and chi middleware |  | yes | gin and chi: `Use`, `Group`, `With`, and middleware of the form `func(http.Handler) http.Handler`. A gin function that returns without `Abort` lets the request on; a net/http one that returns without calling the next handler ends it. Registered under a condition: LC-20. A router whose mount is not read keeps its own middleware; what stands above it is LC-20 (`mount`). |
| LC-7 | net/http wrapper |  | yes | net/http: a repository function around the handler, or around the mux in the function that makes it (`return auth(mux)`): there the mux must have no other use than its registrations, and the wrapper then runs for each of them wherever the result is mounted. `r.Method` is the route's own method. A value stored in the request's context is known by its key, also a numbered constant (`iota`). What stands around the mux elsewhere: LC-20 (`mount`, `function`). |
| LC-8 | FastAPI dependency |  | yes | FastAPI: `Depends` and `Security` in the signature, the decorator, `APIRouter`, `include_router` and `FastAPI`, also through an `Annotated` alias, a factory that returns a nested function, and an object with `__call__`. A dependency whose own dependency refuses is a check. A scheme of `fastapi.security` refuses a request without a credential; it is a check only through a function in which the credential decides a refusal or goes to a call that may refuse it (`jwt.decode`, code that is not read). Alone, or when the function only logs or stores it: LC-20 (`presence`). `auto_error=False` is LC-21. Middleware registered with `add_middleware` or `app.middleware` counts for the application it is registered on and for those mounted into it, also when a function registers it on the application its one caller hands over; for no other application. An application that is not read: LC-20 (`application`); a registration under a condition: LC-20 (`condition`). A dependency that the program replaces outside its tests (`app.dependency_overrides`): LC-20 (`override`). |
| LC-9 | FastAPI router subclass and class-based route |  | yes | FastAPI: a subclass of `APIRouter` whose only method is a constructor of one call, `super().__init__(..., dependencies=[Depends(f)])`: the list runs for every route of the router, mounted or not. A class-based route: the class's one decorator, called with the router the method is registered on, is `cbv` of fastapi-utils or fastapi-restful, or a function of the repository that reads the class's types (`get_type_hints`), sets `__signature__` and passes the class to `Depends`. Then each annotated attribute is a dependency: the type of the first class that annotates it, the value of the first that assigns it, in Python's order. A check on one of them counts. What the class's own methods do is not followed, so such a route is never none seen: without a check it is LC-20 (`function`, with the class). Another decorator, router or base class: LC-20. |
| LC-10 | Axum extractor and from_fn layer |  | yes | Axum: an extractor of the repository whose rejection answers 401 or 403, through its error type's `IntoResponse`; a `from_fn` layer that names a function; a check in the handler. `Option<T>` and `Result<T, E>` are LC-21. A typed `Authorization` header alone is LC-20 (`presence`). |
| LC-11 | Next.js handler |  | yes | Next.js: a session read in a route handler or API route, followed by a refusal, also through the helpers it calls. Without a refusal: LC-21. For some requests only: LC-20 (`some_requests`). A helper that is not followed and may read `cookies()` or a session on its own: LC-20 (`function`). |
| LC-12 | Next.js middleware file |  | yes | Next.js: `middleware.ts` or `proxy.ts` whose matcher covers the route. A matcher of literal texts, or of the form `/((?!api|_next).*)`, that leaves the route out takes the file off the way; any other matcher may cover it. Only a matcher that takes every request of the route makes the file run for it: a path of literal segments and parameters, or the form above when no alternative can start the path. A matcher that may leave the route out: LC-20 (`path`); one with `has` or `missing`: LC-20 (`condition`). A test of the path in the file that is not decided: LC-20. |
| LC-13 | tRPC procedure |  | yes | A request to a tRPC procedure runs through the code around the adapter that serves its router, the function of `createContext`, the middleware of its builder in order (`use`, `concat`, `middleware`, `unstable_pipe`, also through a function that returns the builder) and the procedure's own function. A check throws a `TRPCError` with the code `UNAUTHORIZED` or `FORBIDDEN` on every way without a login. The code is what counts, not a status: over HTTP tRPC answers it with 401 or 403, and in a batch the status covers all calls. What `createContext` returns for a visitor is what `ctx` holds; without the option `ctx` is empty; `next({ ctx })` adds to it. A builder that only hands the session on: LC-21. Read adapters: `createNextApiHandler` as a route or in its function, `fetchRequestHandler` in a Next.js route, `createHTTPServer` with its `middleware` option. Behind another adapter, or without one, the code in front is LC-20 (`unread`, `mount`), and a check that only looks at `ctx` counts only when `createContext` is read and `ctx` holds what the request itself carries (a header, a cookie, a session a library reads). When the context or the check reads what a step in front may have stored (`req.user`, `req.session`), code in front that is not read may have signed a guest in, and the check does not count. A middleware of a package or a parameter, and a builder that the code makes in several ways: LC-20. The route of the adapter itself is LC-20 (`procedures`). |
| LC-14 | Spring rule list |  | yes | Spring: the first `SecurityFilterChain` that takes the path, by `@Order` and `securityMatcher`, or the one of a `WebSecurityConfigurerAdapter`. A later `securityMatcher` replaces an earlier one; a chain for Actuator's `EndpointRequest` takes no route of a controller. Accepted matchers: a literal path, a constant or a list of them, `AntPathRequestMatcher`, `PathPatternRequestMatcher.withDefaults().matcher(...)` directly, `MvcRequestMatcher` without a servlet path, `OrRequestMatcher`; any other builder or variable is a rule that is not read. A list of the configuration (a getter of a `@ConfigurationProperties` class or a `@Value` list, in a loop, `forEach` or `toArray`) gives one rule per entry, at its line, when one file of the application sets it to literal texts; a check then rests on LC-V9. `permitAll()` of a login or logout opens its pages (`loginPage`, `loginProcessingUrl`, `failureUrl`, `logoutSuccessUrl`). A configurer of the application given to `with` or `apply` is read as part of the chain. Every other call on the configuration, a `return` under a condition, a choice between two configurations or a configurer of a library: LC-20 (`rules`). A configuration that the application's component scan does not take and no loaded class imports: LC-20 (`condition`). Two chains of the same order in two classes that both take the path: LC-20 (`rules`). Its rules in order, the first match decides: `authenticated`, `fullyAuthenticated`, `hasRole`, `hasAnyRole`, `hasAuthority`, `hasAnyAuthority` are a check. `permitAll`, and a path `web.ignoring()` takes, open the route at that line. The old `authorizeRequests` lets a path without a rule through; `authorizeHttpRequests` refuses it to everyone, which is LC-20. A rule or chain that takes some requests of the route only counts when every rule that may answer agrees; else LC-20: `path`, `credential` (`denyAll`, an address rule), `rules` (a rule built at run time, `access(...)`, code that is not read) or `condition` (a profile, an `if`). `access(x)` is a check when x is `AuthenticatedAuthorizationManager.authenticated()`, a manager of `AuthorityAuthorizationManager`, an `AuthorizationManager` of the application (LC-V1), or a choice between two of these. Without a check, a route is none seen only when the application's libraries are on the list of those that ask for no login, and no filter, interceptor, advice or resolver of its code may refuse a request, one written as a lambda, an anonymous class or in Kotlin included. |
| LC-15 | Spring method annotation |  | yes | Spring: `@PreAuthorize`, `@Secured`, `@RolesAllowed` on the method, else on the class, with method security switched on in the application (`@EnableMethodSecurity`, `@EnableGlobalMethodSecurity` with the attribute of the annotation). The expression is decided for a visitor: `hasRole`, `hasAuthority` and their like, `isAuthenticated` and `isFullyAuthenticated` are false, `permitAll` and `isAnonymous` true, joined by `and`, `or` and `!`. `@PermitAll` and `@DenyAll` stand over the class like the others; annotations of two kinds both apply. A filter that runs outside the chains and signs users in adds LC-V5. A check also when LC-14 is not known. Not switched on, or an expression that is not decided: LC-20. A `private`, `final` or `static` method, which Spring's proxy does not take: LC-20 (`condition`). An annotation of the class where the method or class of a supertype has one of its own, or a supertype is not read: LC-20 (`function`). |
| LC-16 | Spring expression that calls a bean |  | yes | Spring: `@PreAuthorize("@bean.method(...)")` is a check under LC-V1. A bean whose class or method is not found in the repository: LC-20. |
| LC-17 | NestJS guard |  | no | NestJS: `@UseGuards`, `APP_GUARD`, `useGlobalGuards`, and a decorator that sets metadata the guard reads. |
| LC-18 | a library of the closed list |  | yes | A library of the closed list. Checks: express-jwt, express-oauth2-jwt-bearer, express-basic-auth, `requiresAuth()` of express-openid-connect, `passport.authenticate` with a strategy that reads the request (`jwt`, `bearer`, `basic`, `digest`, `headerapikey`, `localapikey`, `jwt-cookiecombo`, `cookie`), `BasicAuth` of gin and chi, `Authenticator` of jwtauth behind its `Verifier`. Session readers that need a refusal: next-auth `getServerSession`, `auth()` and `getToken`, Clerk `auth()` and `currentUser()`, Supabase `auth.getUser()` and `getClaims()`, better-auth `api.getSession()`; Supabase `auth.getSession()` verifies nothing and is LC-20 (`presence`). A token library fails for a missing token (`jwt.verify`, `jwt.decode`, `jwt.Parse`). Middleware of a list of packages that ask for no login is no reason. Another library that gets the request: LC-20 (`library`). |
| LC-19 | a spec validator |  | no | A validator of a committed API description: `security: []` asks for nothing. A scheme without a handler that tests it: LC-20 (`presence`). |
| LC-20 | not read or not decided | `cause:framework`, `cause:mount`, `cause:function`, `cause:library`, `cause:condition`, `cause:argument`, `cause:status`, `cause:order`, `cause:path`, `cause:some_ways`, `cause:after_write`, `cause:some_requests`, `cause:some_cases`, `cause:other_service`, `cause:application`, `cause:override`, `cause:presence`, `cause:credential`, `cause:rules`, `cause:handler`, `cause:receives_app`, `cause:procedures`, `cause:unread`, `state:not_known` | yes | Something on the way is not read or not decided: not known, with one reason per cause, each with its name, file and line. The first reason is the one the views show. A step whose name says that it limits or compresses a body, answers for CORS or writes a log (`RequestBodyLimitMiddleware`), and nothing about a login, a token or a user, stands behind the others; a step of the route, its router or its dependencies whose name says that it checks who asks (`requires_user`), and not how often, stands before them. |
| LC-21 | reads a login and lets requests without one through |  | yes | It reads a credential and lets a request without one through: no check. It is listed as read. |
| LC-22 | none seen | `state:none_seen` | yes | The whole way was read to the end of the handler, and nothing on it is a check. Go: a function of the standard library is read as asking for no login and is named with its package. What a package makes is not (a router, a wrapper), except a file server, `NotFoundHandler` and `RedirectHandler`; behind `http.StripPrefix`, `TimeoutHandler`, `MaxBytesHandler` and `AllowQuerySemicolons` the handler they get is read. |
| LC-23 | marked as a login check | `state:declared` | yes | `access.checks` in `graphvein.yaml` names a function on the way: declared by you. A check in the code wins. A function that no longer exists is reported as not used. `hash` is that of the function when it was marked; with a hidden part (HM-7 of [security overview](security-overview.md)) it is the hash of the text as it is shown, and the plain one of an older mark still fits. |
| LC-24 | marked as open on purpose |  | yes | `access.open` in `graphvein.yaml` names a method and a path: none seen, open on purpose, declared by you. The route stays in the count of none seen. A route that no longer exists is reported as not used. |
| LC-25 | tables written |  | yes | Tables written from the handler, over the stored calls to a depth of 3. A TypeScript or JavaScript class that the code creates (`new X()`) counts with its constructor, not with its other methods. When a field or a static block of that class makes a call, or the class extends one that is not built in (rows WK-1 and NX-4 of [callers](../../lang/callers.md)), the tables are not complete. What only the check writes stands apart. An access that is not bound to a table, or calls below that depth, are said (`tables_read_complete` false), never left empty. `tables_unread` says in one sentence when the use of the database is not read for the language of the handler: its models are of a tool without rows in table access (GORM, TypeORM, Sequelize, Diesel), a file outside tests imports a library whose queries are not read (`unreadClients`; a driver beside Prisma, Drizzle or SQLAlchemy does not count), the language has no reader (Go, Java, ...), or no code of the language is linked to a table. No table is said to be seen only without that sentence. |
| LC-26 | several ways to one route | `state:seen` | yes | A route that several ways lead to: seen when every way has a check, none seen when every way was read and has none, otherwise not known (`some_ways`). |
| LC-27 | echo middleware |  | yes | echo v4: middleware of the form `func(next echo.HandlerFunc) echo.HandlerFunc`. `Echo.Use` runs for every route whenever it is registered; a group's `Use` counts for what is registered after it, and a group made from it takes over what it holds; then the route's own arguments. A returned `echo.NewHTTPError` or error of the package answers with its status, `c.JSON` and its like with theirs; the status of another error is not read (`status`). `middleware.BasicAuth` is a check; `KeyAuth` answers 400 to a missing key and is LC-20 (`library`). A `Use` under a condition, after a possible return or in another function: LC-20. |
| LC-28 | server action |  | yes | A Next.js server action answers with a value, not a status. A check reads a login after which every way without one throws, redirects to a page of the application or returns before the action reads or writes data; with a login the action has to go on to data, or there is nothing the check opens. An error that comes from reading a member of a user that is not there is no check: LC-20 (`status`). A way that ends before it reads a login or data, such as one that refuses its input, says nothing. A call of a package counts as reading or writing data unless the package is on a closed list of those that shape or check values, and so does a call that is not read and whose name says nothing harmless. An action that ends for want of a login after it touched data: LC-20 (`after_write`). A middleware file above the action is LC-20 (`path`) unless it asks for no login, because which pages show the action is not read; a check in the action counts all the same. In a file with JSX only the functions with their own `'use server'` are read. |
| LC-29 | a check that asks another service |  | yes | A step hands the login of the request to another service and hangs on the answer. The route stores the question and what the step does for each answer (`asks`); what the asked route does is looked up when the route is read, so the stored state is not known. A check when all hold: with the answer 401 or 403, whichever the asked route gives, every way after the question ends in 401, 403 or a redirect to a page; when the call gives no answer, no way passes the request on; the call sends the visitor's login and none of the program; it is linked to a route; and that route is seen by a check in its code, whose answers are 401 or 403 only. A step that refuses a request without a login before it asks is a check of its own row and names whom it asks. A handler that answers with the status it gets is read the same way. |
| LC-30 | the call that is asked | `client:httpx`, `client:requests`, `client:aiohttp`, `client:fetch`, `client:axios`, `client:net_http` | yes | The first call on a way that hands on the visitor's login in a header or cookie, on its own or behind a fixed word (`Bearer`), or all headers of the request. Every other argument has to be on a closed list. A client object counts when the function that asks makes it, with settings of that list, and uses it for calls only; an object that outlives the request keeps the cookies of earlier answers. axios counts when nothing in the same top folder touches `defaults` or `interceptors`, and no instance of it is read. A Go request counts when the function that sends it makes it. The stored call is found by its file, line and method; none or several: `asks_unread`. |
| LC-31 | what the answer does | `answer:401`, `answer:403`, `answer:fails`, `cause:asks_body`, `cause:asks_error`, `cause:asks_unread` | yes | The step runs once per answer. The status is known and the content is not: a step that tests only the content is not known (`asks_body`). `raise_for_status()`, and axios, throw an error of their own class. An error that nobody catches ends in 500: `asks_error`. A call that is not read, or whose answer is not followed: `asks_unread`. |
| LC-32 | a failed call lets the request on | `cause:asks_open` | yes | No connection, a timeout or another error of the client passes the request on: not known, whatever the asked route does. |
| LC-33 | another login is sent | `cause:asks_own` | yes | The call sends a login that is not the visitor's: a header, cookie, field or argument that names one (`X-Service-Key`, `auth=`, a user in the address), the visitor's with something else in it, or one of the program where the visitor has none (`token or SERVICE_KEY`). A name that says nothing with a value that is not read, or the login in the address or body: `asks_unread`. |
| LC-34 | the other route does not decide it | `cause:asks_route`, `cause:asks_value` | yes | The asked route is none seen, not known, a mark of the user or answers something else than 401 or 403. `asks_value`: no check of the asked route tests the value of a login (`any_value`). A client often sends a text for a login that is not there (`Bearer None`, the `undefined` of `fetch`, an empty header in Go), and such a route lets it through. |
| LC-35 | no route, or several | `cause:asks_unplaced`, `cause:asks_several` | yes | Each address the call may have needs a link to a route, and every route has to refuse. Candidates without a link are never tried. |
| LC-36 | what it rests on |  | yes | The confidence is the lowest of the link's, of the asked route's check and of what the step itself rests on; the assumptions of all are listed. A link at 0.3 gives a check at 0.3. |
| LC-37 | a service outside the project | `cause:asks_external` | yes | The call goes to another system: not known, with its host. |
| LC-38 | services that ask each other | `cause:asks_loop` | yes | A question may lead to a route that asks itself, 4 services in a row. A route met again: not known for all of them. |
| LC-39 | a stored answer | `cause:asks_cached` | yes | A name that speaks of a cache is read before the question, or written before the answer is tested: not known. Read by the visitor's login alone, and written after the test only, it holds nothing for a request without one. `functools.lru_cache` and `functools.cache` on a function that is given the login keep answers by it. Another decorator of a function on the way may keep answers of its own. |
| LC-40 | in front of a route | `front:routes`, `front:asked`, `front:others` | yes | The routes of other services that call this one, with their own settled states: the stored link of a call, the functions that lead to it (8 deep) and the routes whose handler one of them is. A route whose login check asks this one is no caller and is listed apart; a call that no route was found to lead to is listed with its place. Callers in tests and in the same service are left out. A call that runs before the caller's login check counts as not known. The state of the route itself never changes, and the sentence never claims that all callers are listed: calls that may lead here and are linked to nothing are counted (`unplaced`). `only_behind_checks`: all callers found have a login check and nothing else was found that reaches the route. |
| LC-41 | a published port | `port:published`, `port:none`, `port:host_network`, `port:unread` | yes | From the Compose files whose service is built from the innermost folder that holds the route. No published port is stated as a fact of that file. A port that a variable sets, `extends`, or the network of another service: not read. Without a Compose service for the folder nothing is said. |
| LC-42 | nginx `auth_request` | `gateway:auth_request`, `gateway:auth_basic`, `gateway:open`, `gateway:unread` | yes | A location of an nginx that forwards requests to the route, read by the rows NG and found backwards from the route's path. nginx lets a request on for 2xx, refuses on 401 and 403 and answers 500 to everything else, so `auth_request` refuses when the route it asks with GET answers 401 or 403 to a request without a login. Not decided: a location that sets a header of a login itself or keeps the visitor's back, an `error_page` for 401 or 403, an address that leads to no route, and a location with a form that is not read (`satisfy any`). It stands in front of the route (LC-40) and never changes its state. Another gateway, or a form that is not read, keeps a route from `only_behind_checks`. |
| LC-43 | a helper that gives its refusal back | `given:function`, `given:response`, `given:flag`, `given:union`, `given:tuple`, `given:members`, `given:error` | yes | A helper looks for the login and gives the refusal to the route, which stops on it: a function to call (`if (error) return error()`), a response (`if (user instanceof NextResponse) return user`, `if (typeof user !== "string") return user`), a flag (`if (!result.ok) return result.response`), one of two shapes (`"error" in result`), an item of a list, a member that is missing (`if (!user \|\| !token)`), or an error whose class the route tests (`error instanceof SignInError`). It is no pattern: the helper runs, and its object, list or stored function is followed as a value into the route. A check when every way without a login ends in a refusal. A way that refuses the input with 400 before it looks for the login counts too, because the visitor doesn't reach the route's work on it; one way at least has to end in 401, 403 or a redirect. The values are told apart as the language does: `undefined`, `null`, `false`, `0` and an empty text are all false in a condition and not equal to each other, a `Response` is no `NextResponse`, and `String(null)` is a text. An object that a called function may change, by any of its names, is no longer known. An argument that turns the check off: LC-4. A refusal that the route doesn't test: LC-21. |
| LC-44 | a value made of a login that is not there |  | yes | TypeScript: what `Buffer.from`, `String`, `atob`, `JSON.parse`, node's `crypto` and the methods of their results make of a missing login, with constants and keys of the program, is the same for every visitor and no valid login. `jwt.verify`, `jwt.decode` and the `...Verify` and `...Decrypt` functions of jose fail for it. Any other value of the request in it, a comparison, or a function that is not read: not known. |
| LC-45 | a library's object in a global variable |  | yes | TypeScript: a member of `globalThis` or `global`, also under a constant's name, that holds the object `betterAuth(...)` gives, directly or through a function of the repository. Its session is read as that of LC-18, under LC-V10, when exactly one place of the repository sets the member (`g.auth = createAuth()`, `??=`, `\|\|=`) and tests count as places too. Several places, a value that is not read, the member handed to a function, or code that may set any member (`globalThis[key] = x`, `Object.assign(globalThis, x)`, an exported alias): not known. A route or procedure that asks for no login on top of it is not known either, because a none seen carries no assumption. |
| LC-46 | several checks |  | yes | A route with several checks says how they relate and what tells each apart; states and counts do not hang on it. `checks_text`: "2 checks, one after the other", in the order they run, or "2 checks. Each way to this route has at least one." when the ways of LC-26 have different checks. `stands_for`, from the places every stored route passes: "only this route" when the call stands in this route's registration and no other route passes it; "all routes under `{path}`" when every stored route under the path passes it, the path it was registered with where that is stored, else a path that also holds every route that passes it; "all routes" when every stored route does. A route that may pass the place for some requests only, or whose own path is not known, is an exception, and then nothing is said. A check in the handler has none. `also_asks_for`, for a further check that is the check's own call: the constant of a role or permission that is its only argument (`Permission.ADMIN`), else "a role or permission". |
| LC-47 | an answer that code which is not read makes |  | yes | Where a login that is not there decided the way, what the route then answers is the refusal it may give. An answer that is not read is not known, never "none seen": the call of code that is not read gives `function` with its name, a value that is not read (a constant of another file, an entry of a table) gives `status`. It counts where the value that a handler gives back is the answer (axum, echo, a Next.js route handler, FastAPI), where code gets the response to write, for `c.Error(err)` of gin on a way that ends without an answer, and for `render.Render` of go-chi/render; `render.Status` followed by `render.JSON` answers with that status. In Rust a method of the repository on an error whose type is known (`e.into_native_response()`) is followed like a function. In Next.js, FastAPI and Express a call that is returned as it is after a login was read counts too (LC-1). |
| LC-48 | headers in the hands of code that is not read |  | yes | Code that is not read and gets the headers, the cookies, the session, or an object with the store that holds a login (`{ ctx, input }`) may ask for a login in them. In TypeScript and Python it may refuse on its own: `function`, unless its name is on the closed lists of harmless calls. In Go and Rust it can only give a value back: a condition on that value, `?`, or an answer made of it hangs on a login. |
| LC-49 | code that several callers use |  | yes | One place of the source that several calls run is judged for each. A helper that gets a tRPC builder gives its procedure the steps of the builder of that call; the function it wraps around the procedure's own runs with the arguments of the call. One procedure in the source that several calls make with different builders, or whose builder a condition chooses, has all of them as ways (LC-26). A router that a function makes is another one in each call: what a caller adds to it (a layer, `Use`, a route) counts for no other caller. axum: each call has its own router. chi, gin and echo: middleware that a caller adds is `some_ways`, and a route that a caller adds has no path, because the calls are not told apart. |
| LC-50 | a login that is read for a label |  | yes | TypeScript: a middleware that hands the login to a package which records what the program does (`@opentelemetry/*`, `@sentry/*`, `dd-trace`) or to `AsyncLocalStorage`, and passes the request on inside the function it gives them (`context.with(ctx, () => next())`, `tracer.startActiveSpan(name, (span) => next())`), is no check: these run the function once and give back its result. |
| LC-51 | a promise that nothing waits for |  | yes | TypeScript and Python: a call of an async function that is not awaited refuses no request, whatever the function throws, and its value is a promise, which is always there (`check(req); next()`, `const u = who(req); if (!u) ...`). A call counts as awaited in these forms only: `await` stands before it, before its `then`, or before the `Promise.all`, `asyncio.gather` or `create_task` around it; the function returns it, outside the body of a `try`; or a name or a list gets it that a later statement of the same block awaits, returns, or gives to an awaited `Promise.all` or `gather`, when nothing between them does more than take further values. `Promise.race`, `Promise.any`, `Promise.allSettled` and `gather(..., return_exceptions=True)` may go on after an error. In Python nothing of a function runs that is not awaited. For every other use of the promise, and when a function that waits for something first sends the answer and the code goes on, the route is not known, with the name of the call (`function`). The same for the login functions of next-auth, jose, iron-session, better-auth, Supabase and `currentUser` of Clerk; `auth()` of Clerk gives a promise from version 6 of `@clerk/nextjs` on, and is not known without `await` when the version isn't below that. |
| LC-52 | an error that finally takes |  | yes | TypeScript and Python: `finally` runs before an error leaves the `try`, with a `catch` and without one. A `return`, `break` or `continue` in it takes the place of the error, and what it passes on is passed on. In Go the same holds for deferred functions and `recover`. |
| LC-53 | several paths of one route |  | yes | The list of login checks has a row for each path outside tests that leads to a route or procedure. The counts take it once, with what is known of its paths together where they differ. Each row has the check of its own path, from the mounts, or the call of the function, that make this path: Express, axum, chi, gin, FastAPI and tRPC. Where these can't be told apart, and in the other frameworks, every path has the result of LC-26. A view that shows a route once names it open on purpose, or declared, only when that holds for each of its paths. |
| LC-54 | a function that other code runs |  | yes | Code that is not read may run a function it is given (a transaction, a trace, a retry), with any value for each parameter, or not at all: what the function does is read, and the result of the call may be the function's own. FastAPI: a decorator of the repository around the handler is read, and when it raises or calls more than the handler, a clock or a log, the route is not known. |
| LC-V1 | assumption: the method refuses | `assumption:LC-V1` | yes | "`{method}` refuses a request without a signed-in user". |
| LC-V2 | assumption: no other configuration | `assumption:LC-V2` | yes | "no other security configuration answers `{path}` first". |
| LC-V3 | assumption: without the profile | `assumption:LC-V3` | yes | "the application runs without the profile `{profile}`". |
| LC-V4 | assumption: the package's documentation | `assumption:LC-V4` | yes | "`{package}` refuses a request without a login, as its documentation says". |
| LC-V5 | assumption: the filter signs in valid credentials only | `assumption:LC-V5` | yes | "`{filter}` signs in only requests with valid credentials", for a filter of the application in a Spring Security chain that sets the signed-in user. |
| LC-V6 | assumption: the setting is set | `assumption:LC-V6` | yes | "`{setting}` is not empty". A missing credential is compared with a value of the program that is not read (`header === settings.apiKey`): they differ unless that value is empty. |
| LC-V7 | assumption: the call reaches the route | `assumption:LC-V7` | yes | "`{call}` reaches `{route}` of `{service}`", for a link with a confidence below 1. What the link itself rests on stands with the call. |
| LC-V8 | assumption: the setting is empty | `assumption:LC-V8` | yes | "`{setting}` is empty". A setting whose name speaks of a user or login, read from the package that gives it an empty default (`viper.SetDefault("devautologinusername", "")`). It is used for a check only; a step that would then pass is not known (`argument`). A setting without a default that is read stays unknown. |
| LC-V9 | assumption: the value of the configuration file | `assumption:LC-V9` | yes | "the app runs with the value of `{setting}` in `{file}`". A rule list that the application's configuration file gives; an environment variable can replace it. |
| LC-V10 | assumption: the global variable's object | `assumption:LC-V10` | yes | "`{variable}` in `{file}` is the object that the program uses". A global variable that one place of the repository sets; a package or another program in the same process may set it too. |
| LC-D | everything else |  | yes | Everything else: not known. |
