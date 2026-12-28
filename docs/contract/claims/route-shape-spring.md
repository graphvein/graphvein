# Claim contract: Spring MVC route shape

ADR 0139. Rows `SH-J1`..`SH-J22` and the default row `D`.
They say which Java code forms the request and response shape of a Spring MVC
route ([spring-mvc.md](spring-mvc.md)), and what each may claim in the shared
model of the [route shape claim contract](route-shape.md) (rows `SM-1` to
`SM-35` there). The Go table `springShapeRows`
(`internal/extract/routes/spring_shape_contract.go`) lists the same rows in
the same order with the same forms; `TestSpringShapeContract` keeps the two
1:1, and `TestSpringShapeFixture` checks that the fixture
`testdata/fixtures/route-shape-spring` reaches every form and that the code
reports no other.

## How the shape is read

Spring binds a handler's parameters by their annotations and types, so the
signature is the declaration: items read from it are of kind `fact`. A
returned value is of kind `returned`: the handler's return type, with the
status its returned expressions name. Names are resolved as row SM-A1 of
`spring-mvc.md` says. Nothing is compiled or run.

- `required` comes only from a parameter Spring refuses to leave out.
- A JSON field is never `required`: Jackson accepts an object without it. It
  is `optional` where nothing Graphvein sees refuses a missing one, else
  `unknown` (row SH-J12).
- `nullable` is set for `Optional` only. Any other reference may be null,
  which Java doesn't declare.
- Whatever changes these rules for the whole application is searched in the
  main sources and the configuration (row SH-J18). A place found there takes
  the claims back that rest on the default.
- Security is `not_read`.

## Claim contract

| Row | Title | Forms | Rule |
|---|---|---|---|
| SH-J1 | path parameters | `path:template`, `path:typed`, `path:none`, `path:unknown-prefix`, `path:catch-all` | The variables of the stored template (row SM-P3): `declared`, `fact`, `required`; a `@PathVariable` of the name gives the type. The section is `complete`, or `provably_none` for a template without one. A final `**` or a path whose start is not known: `partial`, in the second case with the variables the handler names only. |
| SH-J2 | `@RequestParam` | `query:required`, `query:default`, `query:optional`, `query:primitive`, `query:form`, `query:map` | One query parameter by `name`, `value` or the parameter's own name. `required`; `optional` with a `defaultValue`, `required = false`, `Optional` or an annotation named `Nullable`; `unknown` for a primitive with `required = false` and no default (Spring answers an error), `boolean` left out. On a method other than `GET`, `HEAD`, `OPTIONS` and `TRACE` without a `@RequestBody`, a form body may carry it: a required one is `unknown`, and the body section says so. A `Map` or `MultiValueMap` without a name takes every parameter: `partial`. |
| SH-J3 | a simple type without an annotation | `query:implicit` | As `@RequestParam(required = false)`: the primitive types and their wrappers, `String`, numbers, enums of the repository, dates, `UUID`, `URI`, `URL`, `Locale`-like texts, and arrays of these. |
| SH-J4 | an object bound from the request | `object:fields`, `object:pageable`, `object:not-read` | `@ModelAttribute`, or a class of the repository without an annotation: one `optional` query parameter per property with a public setter (Lombok's too) or record component whose type is simple or a list of simple ones; `unknown` when an annotation of the setter, the field or the getter may check it. `Pageable` gives `page`, `size` and `sort`. A property of another type, a class without a constructor that takes nothing, with type parameters or a supertype outside the repository, any other type: `partial`, naming it. |
| SH-J5 | `@RequestHeader` | `header:named`, `header:map` | A header as SH-J2. A `Map`, `MultiValueMap` or `HttpHeaders` takes every header: `partial`. |
| SH-J6 | `@CookieValue` | `cookie:named` | A cookie as SH-J2; a `Cookie` is text. |
| SH-J7 | request body | `body:json`, `body:text`, `body:entity`, `body:optional` | `@RequestBody T`, `HttpEntity<T>` or `RequestEntity<T>`: one body item. Its content type is the only one of `consumes`, else `application/json`, or `null` when a build file adds another Jackson format; its schema that of `T` as Jackson reads it. A `String` or `byte[]` takes the text of any body: content type `null` unless `consumes` names it. `required = false`, `Optional` or an entity: `partial`, the body may be left out. A content type that is not JSON, a form map or a resource: schema `unknown`. |
| SH-J8 | multipart | `multipart:file`, `multipart:part` | A `MultipartFile` or `Part` (or a list or array of them) and `@RequestPart`: fields of one `multipart/form-data` body, with the parameters a form may carry (SH-J2) beside them. |
| SH-J9 | values Spring provides | `param:framework` | `Principal`, `Authentication`, `HttpSession`, `Model`, `BindingResult`, `Locale`, `UriComponentsBuilder`, `HttpMethod` and their like, and `@AuthenticationPrincipal`, `@RequestAttribute`, `@SessionAttribute`, `@Value`: nothing. |
| SH-J10 | the servlet request | `servlet:header`, `servlet:parameter`, `servlet:other` | `getHeader("X")` and `getParameter("x")` in the handler's body, with a constant name: `read_by_handler`, kind `read_in_handler`, presence unknown, no schema. Methods that read nothing the shape lists (`getSession`, `getRemoteAddr`, `getAttribute` and their like): nothing. Any other use, passing the request on included: query, header, cookie and body `partial`. |
| SH-J11 | parameters decided elsewhere | `param:custom`, `param:supertype` | An annotation that is neither Spring's nor one known to say nothing about the source of the value, or a type no other row takes: query, header, cookie and body say that the app's code decides. A parameter without an annotation whose method a supertype declares with annotated ones, or in a class with a supertype outside the repository: the same. |
| SH-J12 | JSON fields of a class or record | `json:record`, `json:class`, `json:renamed`, `json:ignored`, `json:one-way`, `json:inherited`, `json:hidden` | The properties as Jackson finds them: record components, public getters and `is` getters, setters, public fields, and a private field when a getter or an annotation makes it visible, of the class and its superclasses. The annotations of a field, its getter and its setter count together: `@JsonProperty`'s name, `@JsonIgnore` (with a `@JsonProperty` on another accessor: that direction only), `access`, `@JsonIgnoreProperties`. An accessor that overrides one of a superclass keeps the annotations it does not repeat. A request takes a setter, a component or the field; a response the getter, a component or a public field. Additional fields: `allowed` in a request, as Spring's mapper ignores them; `forbidden` in a record's response; `unknown` in a class's, since a subclass may be returned. |
| SH-J13 | Lombok | `lombok:accessors`, `lombok:not-read` | `@Data`, `@Value`, `@Getter` and `@Setter` on the class or field, with no level or `PUBLIC`, prove the getter and setter Lombok writes (`boolean isNew` is `new`). `@Accessors` other than `chain`, `@Delegate`, a class-level access level and a `lombok.config` that changes accessors: the type is not read. |
| SH-J14 | enums | `enum:constants`, `enum:not-read` | The constants of a repository enum, by `@JsonProperty`'s name in JSON. `@JsonValue`, `@JsonFormat`, a supertype outside the repository or a converter of the app: `unknown`; `@JsonCreator`, also on a static method or constructor: `unknown` in a request. |
| SH-J15 | other types | `type:scalar`, `type:list`, `type:map`, `type:optional`, `type:date`, `type:not-read` | The integer types and `BigInteger`: integer; `double`, `float`, `BigDecimal`: number; `boolean`; text, `UUID`, `URI`, `byte[]` and `char[]` in JSON: string; lists, sets, streams and arrays: array; maps and classes that extend one: an object of any fields; `Optional`: its content. Dates are text in a request's path, query and headers, and in JSON for an application that keeps Spring Boot's settings. `Object` and any type outside the repository: `unknown`, naming it. |
| SH-J16 | generics | `generic:filled`, `generic:open` | A type parameter is what the use or the `extends` clause gives it (`PageOf<Product>` is the model `PageOf_Product`); a wildcard, a method's own type parameter or a raw use: `unknown`. |
| SH-J17 | JSON forms not read | `json:annotation`, `json:constructor`, `json:outside`, `json:interface`, `json:name-by-version` | `unknown` with the reason: any other Jackson annotation on the type, its supertypes or a member (`@JsonNaming`, `@JsonUnwrapped`, `@JsonTypeInfo`, `@JsonCreator`), and one of the repository or an unknown library that may carry them; for a request, a class without a constructor that takes nothing; a supertype outside the repository other than `Serializable`, `Comparable` and `Cloneable`; an interface or abstract class. A `@JsonSerialize`, `@JsonDeserialize` or `@JsonFormat` shape leaves only its field `unknown`. A property whose getter starts with two capitals (`getURL`, `getACode`) is left out and additional fields are `unknown`: Jackson's versions and settings name it differently. |
| SH-J18 | settings of the whole application | `app:json`, `app:json-type`, `app:converter`, `app:request-advice`, `app:response-advice`, `app:request-elsewhere`, `app:binder` | A naming strategy, mix-in, visibility, wrapped root value or other JSON library: no field name is claimed. A serializer or deserializer added for one class: that type and its subclasses are `unknown` in JSON. A mapper a file builds for its own use, without a bean, converter or builder in that file, is no such place. A `Converter`, `Formatter` or property editor from text: no enum of a path, query or header. `RequestBodyAdvice`: no body schema. `ResponseBodyAdvice` or a return value handler: no response schema. `RequestContextHolder` or a request kept in a field: no section is complete or none. An `@InitBinder` that chooses fields: no object of SH-J4. |
| SH-J19 | status | `status:default`, `status:annotation`, `status:entity`, `status:optional`, `status:not-read` | 200; the constant of `@ResponseStatus` on the method, else the class (with a `reason` Spring sends its error answer: the status alone, no content type and no schema); for a `ResponseEntity`, that of each returned expression: `ok`, `created`, `accepted`, `noContent`, `badRequest`, `notFound`, `unprocessableEntity`, `internalServerError`, `status(HttpStatus.X)`, `of` and `ofNullable` (200 and 404), and the constructor with a constant status. `x.map(...).orElse(...)`, `orElseGet` and `orElseThrow` give the value of the lambda or method reference in `map`, and that of the alternative. A returned variable, a computed status, a chain ending in another call: not read, at its line. |
| SH-J20 | response body | `response:json`, `response:text`, `response:empty`, `response:async`, `response:written` | The return type as Jackson writes it, `application/json` or the only type of `produces`; a `String` is text of the type `produces` names, else `null`. For `Object`, a wildcard, a raw `ResponseEntity` or a type that is not resolved, Spring chooses the converter by the value: the content type is the one `produces` names, else `null`. `void`, `build()`, `body(null)`, 1xx, 204 and 304 have no body. `Callable`, `CompletableFuture`, `DeferredResult`, `WebAsyncTask` and `Mono` give their content. A handler that writes the servlet response, or sets its status, claims no response of its own; one that sets headers, no content type. |
| SH-J21 | section states | `state:complete`, `state:none_found`, `state:partial` | Query, cookie and body: `complete` with items of kind `fact` and nothing left open; `none_found` without an item (the handler takes none; filters may read some); else `partial`, or `not_read` without an item, with the causes. Headers are never `complete`. Responses are always `partial`: exceptions and their handlers answer too. |
| SH-J22 | validation annotations | `validation:attribute` | The constraints of `jakarta.validation` and Hibernate Validator on a parameter, a body field or a bound property, as written, in the route's attribute `validation` (`section`, `name`, `annotations`, `file`, `line`); `name` is the name of the field in JSON, as the shape lists it. They never change a type or a presence but to `unknown`. |
| D | anything no row covers | | Not claimed: the section stays `not_read` or `partial` with its reason. |

## Not read

WebFlux types other than `Mono`, `@MatrixVariable`, `@ControllerAdvice`
exception handlers, the groups and messages of constraints, and the statuses
of `ResponseStatusException` or an exception class with `@ResponseStatus`.

## Payload

`facts.JavaFacts` version 4: per type its members (fields, record components,
getters, setters, enum constants) with their annotations, type parameters,
superclass with arguments and kinds of constructors; per mapped method its
parameters, return type, returned call chains and the uses of a servlet
request or response.

## Oracle

`scripts/oracle/spring_shape.sh` (opt-in, never in CI; needs a JDK, Maven and
Maven Central) runs Spring Boot on the fixture's own classes; see ADR 0139.
