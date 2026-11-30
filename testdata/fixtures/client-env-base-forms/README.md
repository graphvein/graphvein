# Client env-base forms fixture (T086)

Rows EB-2 to EB-4, EB-R1 and EB-D of `docs/extract/clients.md`, "Client
env-base forms (T086)" (T050 piece U2), and the path-fallback refusal of
T086 Revision 1. `TestEBContract` (`internal/index`) checks every client
call against its row (status, edge, base expression; independent of the
golden), the golden, that every row's branch reports, and the warm replay.
`TestEBNodeOracle` runs the fixture's own functions in Node
(`scripts/oracle/env_base_forms.mjs`) with a stub fetch under every
combination of `EB_A` and `EB_B` unset, empty, `http://localhost:9999` and
`http://localhost:9999/`, and checks every linked call's path and host.

| Site | Form | Row | extractors-65 (T086) | before T086 |
|---|---|---|---|---|
| `chains.ts:2-4`, `chains.ts:7` | `??` and `\|\|` chains ending in `""` or a loopback origin, right-nested, `import.meta.env` | EB-2 | GET 0.9 | dynamic |
| `chains.ts:5-6`, `chains.ts:8` | `.replace(/\/$/, "")`, `/\/+$/g`, over a chain or a two-operand form, template and `+` | EB-3 | GET 0.9 | dynamic |
| `chains.ts:10-25` | external, path, trailing-slash and relative fallbacks, mixed operators, a parameter operand, no literal fallback, other `replace` patterns, flags and replacements, `trim`, `replaceAll`, a bare member's `replace` (also `?.`), a two-operand path fallback | EB-D | dynamic | dynamic; `chains.ts:22` (`\|\| "/base"`) linked 0.9 |
| `locals.ts:3` | a module const of an EB-3 form | EB-3 | GET 0.9 | dynamic |
| `locals.ts:6-7`, `locals.ts:11`, `locals.ts:15` | function-local consts in an async IIFE, a function and a nested arrow | EB-4 | POST, GET 0.9 | dynamic |
| `locals.ts:21`, `:24`, `:30`, `:33` | `let`, a shadowing parameter, a path fallback, a use before the declaration | EB-D | dynamic | dynamic |
| `authority.ts:2-3` | `http://${env}/x`, `https://${host}/x` | EB-R1 | dynamic | dynamic |
| `authority.ts:4` | `${env}:8080/x` | EB-D | dynamic | dynamic |
