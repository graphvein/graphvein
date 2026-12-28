# Fixture: route shapes of Spring MVC controllers

Rows SH-J1 to SH-J22 of `docs/contract/claims/route-shape-spring.md`.

- `shop`: an application with Spring Boot's own settings. Every form of
  parameter, JSON field and response the rows name.
- `custom`: an application that changes, in code, the names of JSON fields,
  how text becomes an enum, which fields a request can set and what every
  handler returns. Nothing that depends on one of these is claimed.

`Channel.java` imports `JsonProperty` without a use on purpose: an import
alone changes nothing. The goldens hold the routes' shapes, model uses and
validation annotations only.
- `values`: responses whose type depends on the value, getters that override
  annotated ones, `@JsonCreator` on a static method and a record, a constraint on a
  getter, `char[]`, `@ResponseStatus` with a reason.
