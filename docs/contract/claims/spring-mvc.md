# Claim contract: Spring MVC routes

**Status:** proposed (ADR 0118). Rows `SM-*`; the code table is
`SpringContract` in `internal/extract/routes`, kept equal to the table below
by `TestSpringContract`; the fixture `testdata/fixtures/spring-mvc` reaches
every tagged form (`TestSpringFixture`).

Annotated Spring MVC controllers become `route` nodes with `framework:
spring`. The indexer reads the syntax of the Java files, the committed
build files ([java-builds.md](../../lang/java-builds.md)) and the committed
default configuration; it compiles and runs nothing. A mapping no row reads
is listed with its reason (the Couldn't read page), never guessed.

The same annotations serve a WebFlux application, and the same rows read
them. WebFlux functional routes (`RouterFunction`), JAX-RS resources and
Spring Cloud Gateway routes are not read.

| id | modelled form | claim | refusal / unknown |
|---|---|---|---|
| SM-F1 | a Java file whose tree was recovered (row BE-2) or that failed | nothing; when its text holds a mapping annotation, `route_registration_unread` names the file and their number | - |
| SM-A1 | an annotation or type name, resolved in the order of JLS 6.4.1: a member type of the enclosing types, a type of the file, a single-type import, a type of the package, an on-demand import; a qualified name as written | the fully qualified name; an on-demand import gives one only for the Spring names the rows ask about, and only when no file of the package declares the name and the text of none with a syntax error can | two on-demand imports, no import, a name several files declare unless exactly one is in the module of the use: no name (SM-D); a name a file with a syntax error may declare: no name, and the class is listed (`route_registration_unread`) |
| SM-K1 | a compile-time constant string (JLS 15.29): a string, text block, `int`, `char` or `boolean` literal, `+` with a string, `?:`, a `static final` field of one of these types (or interface field) of the repository, found through the enclosing types, a static import or a type name | its value; `resolution: constant` when a field was read, else `literal` | a call, arithmetic on numbers, a field that is not `static final`, a type outside the repository, a name a supertype outside the repository may declare: not a constant |
| SM-C1 | a class, or a static member class, with `@RestController` | its mapped methods are API routes, but for the return types SM-R5 and SM-R9 name | - |
| SM-C2 | a class with `@Controller`, by the order of Spring's return value handlers: a return type Spring writes to the response itself (`ResponseEntity`, `HttpEntity`, `HttpHeaders`, `ProblemDetail`, `ErrorResponse`, `SseEmitter`, `ResponseBodyEmitter`, `StreamingResponseBody`, or a repository subtype); one of these inside `Callable`, `CompletableFuture`, `CompletionStage`, `DeferredResult`, `WebAsyncTask` or `Mono`; a `@ResponseBody` on the method, the class, a supertype in the repository or the method it declares, with or without `@Override`; `void` with a response, `OutputStream` or `Writer` parameter, or with `@ResponseStatus` on the method or the class | the mapped method is an API route | any other mapped method: SM-R5 or SM-R9 |
| SM-M1 | `@GetMapping`, `@PostMapping`, `@PutMapping`, `@DeleteMapping`, `@PatchMapping` | the method of the annotation | - |
| SM-M2 | `@RequestMapping` with `method`, one constant of `RequestMethod` or an array; the class-level and method-level methods as Spring joins them, their union | one route per method; none written on either level: `ANY` | another expression: SM-R7 |
| SM-P1 | `value` or its alias `path`, one string or an array | one route per path; none written: the class-level path | both written: SM-D (`route_dynamic_pattern`) |
| SM-P2 | the class-level path in front of the method-level one: each gets a missing leading `/`, an empty one adds nothing, exactly one `/` stands between them; several class-level paths each combine | the composed path, `pattern` as Spring lists it | a class-level path with `*`: SM-R8 |
| SM-P3 | path forms: a literal segment, `{name}`, `{name:regex}` (one segment; the template has `{name}`, `variable_patterns` the expression), `*` as a whole segment (`{wildcard}`, named in `wildcards`), `**` at the end (`{*}`, also the path without it), `{*name}` at the end when Spring 6 or later is proven, a trailing slash (`trailing_slash`) | the template | SM-R6 |
| SM-P4 | the path prefix of the application, decided over all committed configuration on its class path: `application.{yml,yaml,properties}` in `src/main/resources` and its `config` folder, of its module and of the modules it has at run time (row JB-P1; its own file hides one of the same name), profile files and profile documents, the class path files `spring.config.import` and `@PropertySource` name, in Spring Boot's order. The settings are those of the proven Spring Boot major: `server.servlet.context-path` and `spring.mvc.servlet.path` (from 2; also when the major is not known), `server.context-path` and `server.servlet-path` (1), `spring.webflux.base-path` (a module that declares WebFlux and not MVC). Active are the profiles a committed `spring.profiles.active` or `spring.profiles.include` names, with their groups, else `spring.profiles.default`, else `default` | every path below the prefix that run has, with SM-V1 naming the file that sets it; `pattern` keeps the path the source shows. A profile that is not active and sets another prefix: SM-V7 as well. A placeholder with a default (`${CTX:/api}`) gives its default. Settings the application's Dockerfile (`ENV`, an argument of `CMD` or `ENTRYPOINT`) or its Compose service (`environment`, `env_file`, by Compose's precedence) gives it stand over the files. A configuration server (`spring.config.import: configserver:`, `spring.cloud.config.*` in a `bootstrap` file, its starter): SM-V8, unless the server is in the repository and reads its files there (`search-locations`): those are read. An import whose target is not in the repository: SM-V9, unless a file of the repository sets a prefix (another application's own configuration and code left out) | a value that is not a fixed path; two active profiles that disagree; a condition that is not read; before Spring Boot 2.4 several documents that set it; a Spring Boot 1 name when the major is not known; a file with a syntax error that names a setting; applications with different prefixes; an import from outside the repository while a file of the repository sets a prefix; a cloud platform document with another prefix; a committed profile choice that changes the prefix; `spring.webflux.base-path` where the kind of application is not known: SM-R8 |
| SM-P5 | code that moves the paths, in the main sources of the controller's module, of its application's module or of a package that application scans, or in a file no read application scans: a call of `addPathPrefix`, `setPathPrefixes` or `setContextPath`, a method `getMappingForMethod`, a `DispatcherServletRegistrationBean`, a `...ServletWebServerFactory` made with a context path or extended | - | the controllers' prefix is unknown: SM-R8 |
| SM-P6 | the search behind SM-P4: every scanned text file of the repository, tests and prose left out, is searched for the names that set, choose or import configuration, in every spelling Spring Boot takes: the path settings of SM-P4, `spring.config.name`, `.location`, `.additional-location` and `.import`, `spring.profiles.active`, `.include` and `.default`, `spring.application.json`, the client settings of a configuration server, their environment forms (`SERVER_SERVLET_CONTEXT_PATH`), and in Java any string literal that starts with one, but for arguments of a reading method and of annotations. A mention concerns an application when it stands in its module, in a module it has at run time, in a resource folder its build names, in a folder above it or outside every module, or when its Compose service gets it | a path without a prefix is a fact only when no mention that sets one concerns the application, or each is read and placed by SM-P4 or sets the value the application has; SM-V8 for a configuration server | a mention that sets a prefix and is not placed: SM-R8, naming its file and line; one that chooses other configuration files, while a file sets a prefix or the choice leaves the class path: SM-R8; one that runs a profile with another prefix: SM-R8 |
| SM-X1 | `@Profile`, `@Conditional`, `@ConditionalOn...` on the class, or a repository annotation that carries one | the paths are `conditional` | - |
| SM-X2 | the application: a class with `@SpringBootApplication` that scans the controller's package (its own package, `scanBasePackages` or `@ComponentScan` constants) and is in the controller's module, or in one whose build file shows that it depends on that module (row JB-P1); the controller's own module first | the paths rest on no registration assumption | none found, a scan with filters, classes or a package that is not read, or a module the application is not shown to depend on: SM-V5, without the prefix of that application |
| SM-X3 | `params`, `headers`, `consumes`, `produces`, `version` | attributes of the route as written, constants evaluated; `params` and `headers` of the class and the method together, as Spring joins them; a link to a route with `params`, `headers` or `version` rests on SM-V6 | never a path |
| SM-H1 | the annotated method | `handler` is the method's node, an `exposes_route` edge from it; the type contains the route | - |
| SM-L1 | a call with method `HEAD` | matches a `GET` route, as Spring answers it | - |
| SM-L2 | a call with a trailing slash to a path without one: `trailing_slash_match` is true for a proven Spring Framework 5 or older, false for 6 or later, absent when the version is not read or the code configures it | true: matches; false: does not match; absent: matches with SM-V2 | a path written with a trailing slash never matches a call without one |
| SM-L3 | a call segment at a variable with an expression: the literal text is tested against the expression where Go's regular expressions read it as Java's do | text that cannot match: the route is no candidate; text that matches: no assumption | a value that is not known, or an expression that is not evaluated: the link rests on SM-V3 |
| SM-L4 | several Spring patterns that take one call: Spring's own order, a final `**` last, then fewer variables, a `*` counting as a hundred of them from Spring 6 and as one with Spring 5's older matcher, then the longer pattern; only between routes of the same application | the first | routes of different applications, the two matchers of Spring 5 disagree, or a `*` and an unknown version: ambiguous |
| SM-R1 | a mapping declared on an interface | none; `route_registration_unread` | a client interface (`@FeignClient`, `@HttpExchange`): nothing, its mappings are requests it sends |
| SM-R2 | a mapping on an abstract class, on a class with neither `@RestController` nor `@Controller`, or in an inner class that is not static | none; `route_registration_unread` | - |
| SM-R3 | a controller that inherits: from a controller of the repository with mapped methods, from a client interface with mapped methods, or, when it overrides methods or maps none of its own, from a type outside the repository that may declare mappings | its own mappings only; `route_registration_unread` names what may be missing | a type of the JDK, Jakarta EE or Spring Framework: nothing to list |
| SM-R4 | a composed annotation of the repository that carries a mapping or a controller stereotype | none; `route_registration_unread` | one of a library is not seen |
| SM-R5 | a page: `ModelAndView`, `View` or a view of `org.springframework.web.servlet.view` (or a repository subtype) on any controller; without a `@ResponseBody`, `String`, and `void` that SM-C2 does not take | none: the method answers with a view; `route_registration_unread` says so | - |
| SM-R6 | a method-level path that is not a constant, holds a placeholder (`${`) or SpEL, or has a form SM-P3 does not list (`?`, a variable beside text in one segment, `**` before the end, `//`) | none for that path; `route_dynamic_pattern` | the other paths of the array are claimed |
| SM-R7 | a `method` that is not a constant of `RequestMethod` | none; `route_dynamic_methods` | - |
| SM-R8 | a class-level path that is not read, a class-level mapping inherited from a supertype, SM-P4's and SM-P5's unknown prefixes | the route without a path; row UP-11 stores what stands below the prefix; `route_prefix_unresolved` | of several class-level paths, those that are read give full paths |
| SM-R9 | any other return type without a `@ResponseBody` (an object, `Map`, `Callable<String>`), `Model` and `ModelMap` on any controller, or a page form whose supertype outside the repository, or whose overridden method with another parameter list, may carry a `@ResponseBody` | none; `route_registration_unread` says that the answer is not known | - |
| SM-D | every other form | nothing | - |

## Assumptions

A path (SM-V2, SM-V3 and SM-V6: a link) that rests on one of these is
inferred, confidence 0.3 until it is adjudicated. `<file>`, `<name>`,
`<profile file>`, `<x>` and `<import>` are filled in per path (`assumption_texts`).

| id | text |
|---|---|
| SM-V1 | no profile or environment variable changes the path prefix set in <file> |
| SM-V2 | the app uses a Spring version before 6, which also accepts a trailing slash |
| SM-V3 | the value sent matches the pattern the route asks for |
| SM-V4 | the parent class of this controller, which isn't in the repository, adds no path prefix |
| SM-V5 | the app registers this controller and serves it from its root |
| SM-V6 | the call sends the parameters or headers the route asks for |
| SM-V7 | the app doesn't run with the profile <name>; if it did, <profile file> would put <x> in front of every path |
| SM-V8 | the configuration server used in <file> doesn't add a path prefix |
| SM-V9 | the settings loaded from <import>, which aren't in the repository, don't add a path prefix |

## Oracle

`scripts/oracle/spring_mvc.sh` (opt-in, never in CI; needs a JDK, Maven and
Maven Central) runs Spring on our own fixtures and generated code only:

- the fixture's controllers on Spring Framework 5.3.39 and 6.2.12: the
  mapping table, and the method that answers one request per path, with and
  without a trailing slash;
- generated configurations on Spring Boot 2.3.12, 2.7.18 and 3.5.7: the
  prefix Spring Boot binds, without a profile and with nine choices of
  profiles;
- every combination of return type, parameter and annotation: whether
  Spring renders a view;
- generated applications with scans, filters and module dependencies: the
  controllers Spring registers;
- generated overlapping patterns: the method Spring calls.

`scripts/oracle/spring_prefix.sh` (opt-in too) checks SM-P6: every way of
setting a prefix in every place it can stand, each a small application that
is started with its web server on Spring Boot 2.7.18 and 3.5.7 and asked
where it answers. No path read, as a fact or with a prefix, may be answered
elsewhere.

Results are in ADR 0118.
