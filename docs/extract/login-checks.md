# Login checks

For each route, tRPC procedure and server action Graphvein says whether code that
runs before its work refuses a request without a login.

| State | Meaning |
|---|---|
| seen | A check was found. The route's page names it with its file, line and answer. |
| none seen | Graphvein read the handler and everything that runs before it and found no login check. |
| not known | Some code on the way was not read or not decided. The reasons name it. |
| declared | You marked a function on the way as the login check. |

The state says what the code shows. Graphvein doesn't test it.

## What counts

A function counts as a login check when it reads a credential, refuses a request
that has none, always runs, and stands before anything is written. The status
alone doesn't decide: a function that answers 401 to a wrong key and lets
visitors through is listed under "reads", not as a check. A check of the origin,
a rate limit or a cron secret is no login check.

Read today: Express, gin, chi, echo and net/http routes, Next.js route handlers and
API routes with their middleware file, FastAPI dependencies, Axum extractors
and layers, and Spring Security for Spring MVC routes. A class-based FastAPI
route has the checks of its class's attributes. For tRPC the middleware of the
procedure's builder is read, for a Next.js server action the function itself. A
middleware file in front of a page protects no action, because an action answers
at the path of every page that uses it. The rows are in
[the claim contract](../contract/claims/login-checks.md).

## When a refusal can't be read

Graphvein follows the way of a request without a login. When that way ends in an
answer that the code doesn't show, such as `return problems.Unauthorized()` from a
package or an error that writes its own response, the route is "not known" and the
reason names the call. It is never "none seen". The same holds when code that isn't
read gets the headers or cookies of the request.

A function that several callers use is judged for each of them. A helper that gets
the tRPC builder from its caller gives each procedure the login steps of its own
builder, and a router that a function makes has only what its own caller added.

An Express app that is mounted in a form Graphvein can't read
(`app.use("/admin", vhost(host, admin()))`) has no known path, and its login check is
not known: a check may stand in front of it.

## A check that isn't awaited

In TypeScript and Python a call of an async function that nothing waits for
refuses no request: `check(req); next()` lets every request through, and so does
`const user = loadUser(req); if (!user) ...`, because a promise is always there.
Such a route has no check. `finally` with a `return` takes the error of a check in
the same way. Rows LC-51 and LC-52.

## A route with several paths

A route that is mounted twice, or a procedure that two calls of a function make, is
listed once for each path, with the check of that path. Row LC-53.
The files of `graphvein access` and of the export do the same. They write "…" in front of
a path whose first part the code doesn't show.

## A route with several checks

A route can have more than one check, for example one for all routes under a path
and a second one for this route only. Its page then starts with "2 checks, one after
the other" and says once what they share. Each check follows with its call, the
place where it is registered, the routes it stands for, and what it asks beyond a
login, such as `Permission.MANAGE_REQUESTS`. When Graphvein can't tell for which
routes a check stands, it shows the place alone.

## A check that asks another service

A login check may hand the visitor's login to another service and refuse the
request when that service does. Graphvein follows the call to the route it reaches,
in the same repository or in another member of a project, and reads that route's own
login check. The route is "seen" when a refusal there refuses the request here, when
a call without an answer lets nobody through, and when the call sends no login of
the program's own. The route's page names both places. The check rests on the link
between the two services, so its confidence is never higher than the link's.

Read today: httpx, requests, aiohttp, `fetch`, axios and Go's `net/http`. A service
outside the project, such as a login provider, leaves the route not known, with its
address.

## Who calls a route

A service often has no login check of its own because only another service calls it.
The page of such a route says who calls it: "Called by 4 routes of gateway: 3
with a login check, 1 without: GET /d-open." Beside it stands whether the Compose file
publishes a port of the service, and what an nginx in front of it asks before it
forwards a request (`auth_request`, `auth_basic`). None of this changes the route's own
state. The filter "None seen, but called only behind a check" lists the routes for
which every caller that was found has a login check and no other way was found.

Callers through gRPC, message queues, a service mesh or a Kubernetes Ingress are not
read, so the sentence lists the callers that were found, not all there may be.

## Mark a login check

When Graphvein can't read a check, open the route in the API page and choose
"Mark as a login check" or "Choose the login check". The page shows the routes
that change before it writes to `graphvein.yaml`. You can also name the function
there yourself:

```yaml
access:
  checks:
    - function: authenticateMcpRequest
      file: src/lib/mcp/auth.ts
  open:
    - route: POST /api/send
      reason: tracker requests come from visitors
  tables:
    - table: REQUIRED_SCOPES
      file: src/auth/scopes.ts
```

`checks` counts for every route that calls the function. `open` keeps the route
among those without a check and says that it is open on purpose. `tables` counts for
every procedure or route that the object has as a key. All apply at
once, without a new index. A check in the code wins over a mark. An entry that
matches nothing is listed as not used. See [configuration](../config.md#access).

### A table of permissions

Some servers look up in one object what each call needs
([ADR 0154](../adr/0154-permission-table-declared.md)). Graphvein finds the
objects, you say which one holds the permissions.

| Row | Form | Result |
|---|---|---|
| PT-1 | a module constant of production code that holds an object with at least three entries whose key is a procedure or a route (`GET /api/users`); keys are texts, constants, or come from an object that is spread | stored with the file, no claim |
| PT-2 | an entry of the table that `access.tables` names, whose value certainly names something: a text that is not empty, a constant or a member that isn't in `open` and holds no empty value, a list with such an element, a call; type annotations beside it don't count | declared by you, with the table and the line of the entry; the parameters of a route may be written `:id` or `{id}` |
| PT-3 | an entry with any other value (`null`, `void 0`, `!1`, `[]`, a number, an object, a function), one whose value is listed in `open`, one before a part of the object that is not read; an entry point without an entry | unchanged; entries before an unread part are listed as not used |
| PT-4 | a file or a table that is not in the index, a table that names no entry point, entries that name none that Graphvein lists | listed as not used, with the names |
| PT-U | a `Map`, a `switch`, a function, a key that is not read, an object that code changes | not read |

## Export

`graphvein access` writes every route with its check, the tables it can write
and the reasons, as CSV or JSON. See [the command](../cli/access.md).
`graphvein export security` and `graphvein export routes` save them as an Excel
workbook that explains its words. See [the export](../cli/export.md).

## Spring MVC

The rules of Spring Security are read from the code that builds them:
`SecurityFilterChain` beans with `@Order` and `securityMatcher`, the older
`WebSecurityConfigurerAdapter`, `web.ignoring()`, and the first rule that takes
the path. `@PreAuthorize`, `@Secured` and `@RolesAllowed` count where the
application switches method security on; an expression that calls a bean names
the method and rests on it. Rules built while the program runs, a profile, or a
rule that takes only some values of a path variable leave the route not known,
with the line that causes it. Rows LC-14 to LC-16,
[ADR 0139](../adr/0139-spring-mvc-shapes-and-login-checks.md).
