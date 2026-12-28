# ADR 0118 - Annotated Spring MVC controllers as routes

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

Spring MVC is the most used Java web framework, and the usual shape is a
JavaScript or TypeScript client beside a Spring backend, or one Spring
service among others. Graphvein read Java for structure only (ADR 0067), so
such a repository had client calls and no routes. The routes stand in
annotations, which are syntax: no call graph and no type inference is
needed. What makes them hard is where Spring looks beyond the method: names
resolved through imports, constants in other classes, a class-level prefix
that may be inherited, a context path in configuration, and slash matching
that changed with Spring 6.

## Options considered

1. **Match annotation names as text.** Wrong when a repository type has the
   name, and silent about everything inherited.
2. **Wait for a precise Java front end.** Not needed for annotations.
3. **A closed claim contract over the syntax**, with JLS name resolution
   for the names the rows need, and a listed reason for every mapping that
   is not read.

## Decision

Option 3: the rows SM-* of `docs/contract/claims/spring-mvc.md`.

- The Java extractor caches annotations, supertypes, constant strings and
  annotated methods per file (`facts.JavaFacts`, its own version). Names,
  constants, prefixes and configuration are resolved at link time.
- `route` nodes have `framework: spring`; the handler is the method's node.
  Structure nodes and the `best_effort` label of Java files are unchanged.
- `pattern` is the path the source shows, `paths` the path as served: the
  application's prefix is decided over all committed configuration on its
  class path and the environment its Dockerfile and Compose service give it,
  in Spring Boot's order and by the settings its Spring Boot major has. A path with a prefix rests on SM-V1, which names the file; a profile
  that is not active and sets another prefix adds SM-V7. A path is a fact
  only when nothing committed can give another prefix. The path without the
  prefix is not a second entry: the application does not answer there.
- That "nothing committed" is one closed search, not a list of forms: every
  scanned text file is searched for the names that set, choose or import
  configuration (row SM-P6). A mention that concerns the application and
  cannot be placed makes the prefix unknown and names its file and line; a
  configuration server is assumption SM-V8, an import that is not in the
  repository SM-V9, unless a file of the repository sets a prefix.
- A prefix that is not read gives an unknown-prefix path (row UP-11).
- Slash matching follows the proven Spring major version (ADR 0117); while
  it is not known, a link that needs it rests on SM-V2.
- Mappings on interfaces and abstract classes, inherited mappings and
  composed annotations are refused and listed as registrations found, not
  stored.
- Whether a method answers with a body or a view follows Spring's return
  value handlers. A page is claimed for a closed list of forms; a return
  type outside both lists is listed as not known.
- A controller is registered by an application of its own module, or of one
  whose build file shows the dependency, whose scan has no filter. Every
  other controller keeps its path under SM-V5: library modules hold
  controllers no application registers.
- Among several patterns of one application that take a call, Spring's own
  comparator decides;
  where Spring 5's two matchers differ, or the version is not known and a
  `*` is involved, the call is ambiguous. A literal value that a variable's
  expression refuses is no link.
- WebFlux applications use the same annotations and the same combination
  rule, so their annotated controllers are read by the same rows.

## Consequences

- Client calls link through the existing matcher; `HEAD` reaches `GET`
  routes, and two routes that differ by `params` alone are both candidates.
- `spring-boot-starter-web` and `spring-webmvc` move to the read list of
  the not-read notice; WebFlux is named for its functional routes only.
- Links under the nine assumptions have confidence 0.3 until they are
  adjudicated. The route page shows an assumed path as inferred, with the
  assumption in words, never as a fact.

## Oracle

`scripts/oracle/spring_mvc.sh` runs Spring on the fixture and on generated
code. 0 disagreements in every part:

| Part | Versions | Compared |
|---|---|---|
| fixture controllers | Spring 5.3.39 (both matchers), 6.2.12 | 11 runs; the mapping table and one request per path and slash form; every mapping Spring has and Graphvein does not store is listed |
| generated configurations | Spring Boot 2.3.12, 2.7.18, 3.5.7 | 500 per version (also 1,500 with another seed): the bound prefix, and for a path stated as a fact the prefix under nine choices of profiles. From 2.4 nearly all are decided; before it about two thirds of these mixed cases are "not known", by design |
| return types | Spring 5.3.39, 6.2.12 | 2,700 and 2,808 methods: every return type, parameter and annotation combined, on six class forms; 444 not known in each |
| component scans | Spring Boot 3.5.7 | 30 applications: the 20 controllers read as registered are; 40 rest on SM-V5 |
| overlapping patterns | Spring 5.3.39 (both matchers), 6.2.12 | 960 calls in each of 9 runs: every link goes to the method Spring calls |
| path prefix search (`scripts/oracle/spring_prefix.sh`) | Spring Boot 2.7.18, 3.5.7 | 138 started applications each: 83 paths read (2 as facts), all answered there; 55 not known, by design |

Not compared: requests to mappings with `params`, and a running server's
own handling of a path before Spring sees it.

## Known gaps

- The refusals above; a library's composed annotation is not seen at all.
- A component scan is read from `@SpringBootApplication` and
  `@ComponentScan` constants; XML configuration and `web.xml` are not read.
- A security filter, a servlet filter or a reverse proxy may answer first.
- A setting that only an uncommitted environment, command line or file
  gives is not seen: SM-V1 states them when a prefix is committed; when
  nothing committed names one, the path is stated as the source writes it.
- Kubernetes manifests, Helm charts and start scripts are searched, not
  placed: a prefix there makes the prefix unknown. A setting named in a
  binary file, or put together from parts in code, is not seen.
- Spring Boot before 2.4 combines profile documents in its own order, which
  is not modelled; several documents that set the prefix leave it unknown.
- Request and response shapes are not read.
