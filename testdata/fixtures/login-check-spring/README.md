# Fixture: login checks of Spring MVC routes

Rows LC-14 to LC-16 of `docs/contract/claims/login-checks.md`.

- `chains`: several `SecurityFilterChain` beans with `@Order`,
  `securityMatcher` and a profile, rules in order, a rule built at run time,
  a filter of the application, `web.ignoring()`, and method security with
  every form of annotation.
- `older`: a `WebSecurityConfigurerAdapter` on Spring Boot 2.7, where a path
  without a rule is open and a rule for an exact path does not take the path
  with a trailing slash.
- `nochain`: no Spring Security. One route reads nothing about a login; the
  other asks for one in a service.
- `forms`: one chain per form that looks like a check and is none, or the
  reverse: `EndpointRequest`, a `return` under a condition, the pages that
  `permitAll()` of a login opens, a base path of a matcher, two security
  matchers, a configurer of the application, a configuration no scan takes, and
  method security on methods Spring's proxy does not take.
- `lists`: rules whose addresses come from `application.yml`, and `access(...)`
  with managers.
- `guest`: a filter that signs every visitor in. The check there rests on an
  assumption that is wrong on purpose.
- `library`: a library's interceptor that asks for a login. `loose`: a filter as
  a lambda and an interceptor as an anonymous class. `twins`: chains of the same
  order in several classes. `kotlin`: a filter in Kotlin (not built by the
  oracle).

In all but the first three the first word of a path says what the route must be:
`seen`, `none`, `unknown`, or `assumed` for a check under an assumption.
