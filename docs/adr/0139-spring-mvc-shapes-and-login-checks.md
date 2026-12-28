# ADR 0139: Request and response shapes and login checks of Spring MVC routes

**Status:** Accepted (delegated review, 2026-12-28)

## Context

Spring MVC routes (ADR 0118) had a path and a handler, but no parameters, body
or responses, so the Explorer and the generated OpenAPI document said nothing
about them. Spring decides both from what the source shows: the annotations
and types of the handler, Jackson's rules for a Java type, and settings that
hold for the whole application.

## Options considered

1. **Read the annotations only.** Simple, but a parameter without one, a
   `ResponseEntity` and the fields of a class would be missing, and the default
   names would be wrong in an application that changes them.
2. **Run the application or its annotation processors.** Exact, but Graphvein
   runs no code of a repository.
3. **Model Spring's and Jackson's own rules on the syntax**, and take back
   every claim whose default the application may change.

## Decision

Option 3: the rows SH-J* of
`docs/contract/claims/route-shape-spring.md`, in the shared shape model of
ADR 0081.

- The signature is a declaration Spring enforces: kind `fact`. Returned types
  are `returned`.
- JSON fields are never `required`; `optional` only where the code shows
  nothing that refuses a missing one.
- One search over the main sources and the configuration finds what changes
  the defaults for all routes: naming strategies, serializers, converters,
  body advices, binders, code that reads the request without a parameter. A
  place found takes back the claims it may change, naming its file and line.
- A name on which Jackson's versions and settings disagree (`getURL`) is left
  out, and the object says that it may hold more.
- Validation annotations are the open route attribute `validation`. The
  contract version stays: open attributes are allowed.
- A Java record is a model declaration (row MT-3).

### Login checks

Rows LC-14 to LC-16 of `docs/contract/claims/login-checks.md`, on the shared
model of login checks.

- The calls on `HttpSecurity` and `WebSecurity` are read as written, in the
  lambda and the older chained form, and put in the order Spring asks them:
  ignored paths, chains by `@Order`, rules from top to bottom.
- A pattern takes all, some or none of a route's requests. Where a rule takes
  some, every rule that may answer has to agree. So `/items/first` with
  `permitAll()` before `authenticated()` makes `/items/{name}` not known.
- A route is also asked for as `HEAD` when it is a `GET` route, and with a
  trailing slash before Spring 6: a rule that misses one of these lets the
  request through.
- Code whose effect is not read (a helper that is given the builder, a loop
  over configured paths, an unknown call) makes the rules after it not known.
- A filter of the application that signs users in is an assumption (LC-V5): it
  could sign in a visitor. One whose code never touches the security context
  is none.
- "None seen" needs more than an open rule. The filters, interceptors,
  aspects and the handler, with every type of the repository they lead to,
  must be free of the words any login check needs, and every library must be
  known to add none. Otherwise the route is not known, naming the code.
- The answer without a login is listed only where the caller gets it: a status
  sent as an error goes through the chains again as `/error`, and another
  chain may answer with a redirect.

## Oracle

`scripts/oracle/spring_shape.sh` builds the fixture application with Maven,
starts it on Spring Boot 3.5.7 and compares, on our own code only:

- the fields Jackson reads and writes for every type of a handler, with the
  type of each;
- the answer to one request with every value and to one without each: 400
  exactly for the values listed as required, never for an optional one, and a
  status and content type that is listed.

2026-12-27: 11 types with 48 fields and 39 requests, no disagreement.
Settings that change the defaults (`custom`) are built but not compared:
there Graphvein claims nothing.

`scripts/oracle/spring_login.sh` starts the applications of
`testdata/fixtures/login-check-spring` (Spring Boot 3.5.7 and 2.7.18) and sends
one request without a login per route, with and without a trailing slash. A
route with a check has to refuse it with the listed answer, a route without
one has to serve it. 2026-12-27: 34 requests on decided routes, no
disagreement; 28 more on routes that are not known.

## Consequences

- The Explorer, the generator, the change views and the schema view read the
  shapes without a change of their own.
- The Java payload grows by the members of each type and has version 5.

## Known gaps

- Spring Boot 4 with Jackson 3 was not run. The rows leave open where the two
  are known to differ (constructor values of primitive types, names with two
  capitals).
- Exception handlers, `ResponseStatusException`, inherited parameter
  annotations and polymorphic types are not read.
- A security chain that comes from a library, `@PostAuthorize`, reactive
  chains (`ServerHttpSecurity`) and `@PreAuthorize` on an interface method are
  not read. A reactive application has no chain in the index, so its routes are
  not known when it uses Spring Security.
- The words that keep a handler from "none seen" are common ("session",
  "token"), so many open routes stay not known.
- `RequestContextHolder` anywhere in the main sources keeps every section
  from being complete, also when only a logger uses it.
