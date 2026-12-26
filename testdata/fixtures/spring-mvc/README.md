# Spring MVC routes

Synthetic controllers for the rows SM-* of
`docs/contract/claims/spring-mvc.md`. The golden is
`../spring-mvc.golden.json`.

| Folder | Forms |
|---|---|
| `shop` | Spring Boot 2 (Spring 5): stereotypes, prefixes, path forms, constants, conditions, every refusal; a test source |
| `shop-broken` | arguments that are not compile-time constants (javac refuses the file) |
| `billing` | Spring Boot 3 (Spring 6): the context path of the committed configuration, `{*name}`, both slash forms |
| `inventory` | no application class, no version |
| `inventory-generated` | a supertype that is generated at build time |
| `moved` | `addPathPrefix` in code |
| `answers` | Spring Boot 3.5: what a method answers with by its return type, an active profile that sets the context path, constants of other types, expressions and wildcards |
| `syntax` | a file with a syntax error beside a readable controller |
| `imported` | configuration imported from outside the repository |
| `scripted` | a start script that sets the path prefix |
| `clients` | a Feign client and a class that serves its routes, a repository type named like a Spring annotation |
| `web` | calls to the routes |

The oracle `scripts/oracle/spring_mvc.sh` compiles `shop`, `billing`,
`inventory` and `moved` and starts Spring MVC on them.
