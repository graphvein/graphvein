# ADR 0100 - Next.js `NEXT_PUBLIC_*` values from committed env files

**Status:** Superseded by ADR 0112 (developer, 2026-12-20)
**Date:** 2026-11-29

## Context

`next build` replaces every `process.env.NEXT_PUBLIC_X` member read in the
code it compiles with the variable's value at build time. owncast's admin
console builds all its URLs from one such variable:

```ts
// web/utils/apis.ts
export const NEXT_PUBLIC_API_HOST = process.env.NEXT_PUBLIC_API_HOST;
const API_LOCATION = `${NEXT_PUBLIC_API_HOST}api/admin/`;
```

```
# web/.env.production (committed)
NEXT_PUBLIC_API_HOST=/
```

The base is joined without a slash, so the existing unresolved-base rules
of [client extraction](../extract/clients.md) (an environment member
followed by `/`) do not apply and the URL stays dynamic. Together with
owncast's `fetchData` transport (declarable since ADR 0097, whose
Consequences leave this base out of scope), about 60 calls of the
`/api/admin/*` console are hidden (T055 row 17, T050 section 3.4). The
developer's default (T055 section 5, question 4): read committed
`.env.production` values under a new assumption id, and refuse when
`.env.production.local` or other override files exist.

### How Next.js loads and inlines the values (rule 11 check)

Read from the source of `@next/env` (`packages/next-env/index.ts`) and
`packages/next/src/lib/static-env.ts`, `src/build/define-env.ts` and
`src/build/index.ts`, at Next.js v16.4.6 and v16.2.10 (owncast's
lockfile); the env file order is the same in v13.5.0 and v14.2.0. The
Next.js documentation page "Environment Variables" says the same, except
where noted.

- `next build` calls `loadEnvConfig(dir, false)`: mode `production`,
  unless `NODE_ENV` is `test`, which gives mode `test` (the source tests
  only for `test`; the documentation's `.env.$(NODE_ENV)` reads as if any
  `NODE_ENV` chose the file).
- Files, in order, in the app directory `dir` only: `.env.production.local`,
  `.env.local` (not in mode `test`), `.env.production`, `.env`. A file is
  read when it is a regular file or a FIFO.
- A key takes the value of the first file that defines it, and **any
  variable already in `process.env` wins over every file** (the key is
  taken from a file only when `origEnv[key]` is undefined).
- Each file is parsed by `dotenv` 16.3.1 (`KEY=value` or `KEY: value`,
  optional `export `, unquoted values end at `#` and are trimmed, quoted
  values lose their quotes, double-quoted values turn `\n` and `\r` into
  line breaks; a key repeated in a file takes its last value) and then
  expanded by `dotenv-expand` 10.0.0 (`$VAR`, `${VAR}`, `${VAR:-default}`
  in every value, quoted or not, `\$` for a literal `$`).
- Inlining: `getNextPublicEnvironmentVariables` defines
  `process.env.<KEY>` for every `process.env` key starting with
  `NEXT_PUBLIC_` whose value is not null, for the client, Node server and
  edge compilers alike (webpack and Turbopack both use `getDefineEnv`).
  The `env` key of `next.config.*` is spread after them, so it overrides a
  `NEXT_PUBLIC_` value of the same name.
- Only the static member is inlined; the documentation names
  `process.env[varName]` and `const env = process.env; env.X` as not
  inlined.
- `next build --experimental-build-mode compile` (webpack) leaves
  `window.<KEY>` or `process.env.<KEY>` in the output for a later step
  instead of the value.
- An unset variable is not defined, so the read stays a runtime
  `process.env` read (in the browser, `undefined`).

## Options considered

1. **Keep `NEXT_PUBLIC_*` reads dynamic.** No wrong link, but the owncast
   console and similar apps stay invisible.
2. **Read the value of the first committed file in Next's order, with no
   refusals.** Rejected: a build environment variable (CI, a Dockerfile
   `ENV`, a hosting dashboard) or an ignored `.env.production.local`
   silently wins, and a link would claim a value the build never used.
3. **Read `.env.production` (then `.env`) under a named assumption, and
   refuse every override the repository shows: a higher-priority file on
   disk, the name in a build script, CI workflow, Dockerfile or
   `next.config.*`, a value the parser or expander would change.**
   Chosen. What the repository cannot show (the build machine's own
   environment) is the assumption.

## Decision

Claim table (draft for Part A; code table and `TestNPContract` 1:1):

| id | modelled form | facts claimed | refusal (to NP-D) / diagnostic |
|---|---|---|---|
| NP-1 | a static member read `process.env.NEXT_PUBLIC_X` (directly, or through the existing module-const and import rules, as owncast's `export const NEXT_PUBLIC_API_HOST = process.env.NEXT_PUBLIC_API_HOST`) in a file of a Next.js app (below the app root, reached by imports from that app's page, route, layout or middleware modules), where `NEXT_PUBLIC_X` is defined exactly once in `.env.production` at the app root by a line of the NP value grammar | the read is the literal value, and the URL evaluator continues with it as a literal piece (`/` joined to `api/admin/x` gives `/api/admin/x` on the page origin; an origin value gives a literal origin, rule LF-1 included); `assumes` NP-V1; the alternative records `next_public_env` `{file, key, line}` | see NP-R1..NP-R5 |
| NP-2 | as NP-1, the key absent from `.env.production` (or no such file) and defined exactly once in `.env` at the app root | as NP-1 (`file` `.env`) | as NP-1 |
| NP-R1 | a file earlier in Next's order exists at the app root: `.env.production.local` or `.env.local`, tracked or ignored (existence only; the file is never read) | as today; info diagnostic `next_public_env_override_file` naming the file | - |
| NP-R2 | an override the repository shows: the key's name in a `package.json` script, `next.config.*` (its `env` key), a Dockerfile (`ENV`, `ARG`), a CI workflow file or a shell script; `next.config.*` with an `env` key that is not an object literal; a build script that sets `NODE_ENV` or passes `--experimental-build-mode` | as today; info diagnostic `next_public_env_override` naming the place | - |
| NP-R3 | a value outside the NP value grammar, or the key defined twice in the file | as today; info diagnostic `next_public_env_value_unread` | - |
| NP-R4 | a read that is not the static member: `process.env['NEXT_PUBLIC_X']`, `process.env?.NEXT_PUBLIC_X`, destructuring `const { NEXT_PUBLIC_X } = process.env`, an alias of `process.env` | as today (not inlined by Next, or not proven to be) | - |
| NP-R5 | the reading file is outside the app root, `next.config.*` itself, or also reached from a module that Next does not compile (a custom server entry, a script, a test, a story), or the repository has two Next.js app roots whose import closures share the file | as today | - |
| NP-D | anything else | as today | - |

- **NP value grammar.** One line `KEY=V`, optional `export ` before the
  key, nothing after V but spaces; V nonempty, unquoted or wrapped in one
  pair of `'` or `"`, of the characters `A-Z a-z 0-9 - . _ ~ : / ? & = % +
  @ , ; ! * ( ) [ ]`. For such a line dotenv 16.3.1 yields V unchanged and
  dotenv-expand 10.0.0 has nothing to expand. Refused: `$`, `\`, `#`,
  backticks, spaces inside V, `KEY: value`, an empty value, a multi-line
  value.
- **App root.** The directory with `next.config.*` (or the `package.json`
  depending on `next` when there is no config), the root the Next.js
  route extractor already uses (ADR 0077). Next reads env files only
  there; a `src/` directory does not change it.
- **Assumption NP-V1**, text "Next.js inlines `NEXT_PUBLIC_X` from
  `<file>` (line N) at `next build`: assumes the build environment does
  not set it, `NODE_ENV` is not `test`, and no `.env.production.local` or
  `.env.local` exists where the build runs". Shown wherever link
  assumptions are shown.
- **Privacy.** The reader keeps only `NEXT_PUBLIC_` keys, and a value only
  when it matches the grammar (Next ships these values to every browser);
  every other line of an env file is skipped and never stored, logged or
  shown, its key included.
- **Facts and versions.** The env lines and the override evidence are
  parse-time facts of the app root (a new input file kind for the
  scanner, only the four Next.js names at app roots), an extractor
  version bump. `next_public_env` and NP-V1 are optional additions:
  contract v1.

## Consequences

- With ADR 0097's declaration of `fetchData`, the owncast admin console
  calls become linkable, each showing both assumptions (T055 row 17 asks
  that the wrapper admission never ships alone). H0 should measure the
  hidden population first (T050 question 7).
- A repository that sets the value in CI or in a hosting dashboard but
  also commits a different `.env.production` gets links to the committed
  value; NP-V1 says so on each link. When the CI file names the variable,
  the rule refuses instead.
- Repositories without Next.js, or without such reads, are unchanged.

## Known gaps

- Overrides set outside the repository (shell, hosting platform, a CI
  configuration kept elsewhere, an `.env` file generated by a build step)
  are invisible; NP-V1 names them.
- The `next.config.*` `env` key is refused, not evaluated; umami's
  environment-built rewrites (T055 row 32) need a separate rule, though
  they would rest on the same file order.
- `next dev` (mode `development`) reads other files; Graphvein models the
  production build only.
- Monorepo layouts where one package's code is compiled by several apps
  (`transpilePackages`) are refused (NP-R5), even when all apps agree.
- A `.env` file that is a symbolic link or FIFO is refused (Next reads a
  FIFO; Graphvein does not).

## Oracle plan

Fixture `testdata/fixtures/client-next-public-env`: several app roots, one
per refusal, each with its env files, a page and the reads (owncast's
joined form, a slash-separated form, an origin value). The oracle uses the
pinned Next.js package already extracted for the Next.js routes oracle
(`GRAPHVEIN_NEXT_ORACLE_DIST`), run with Node in scratch, no full build:
for each app root it calls `loadEnvConfig(dir, false)` of the `@next/env`
package of the same version (a dependency of `next`, extracted beside
it) with a clean `process.env`, then the
`getNextPublicEnvironmentVariables` and `getNextConfigEnv` of
`next/dist/lib/static-env.js` with the fixture's config object, and
compares the defined value of every key Graphvein inlined. Readings:
no extra environment, the key set in `process.env`, `NODE_ENV=test`, an
added `.env.production.local`. Every NP-1/NP-2 value must equal Next's
under the first reading, and every reading that changes Next's value must
be one NP-V1 names or a refusal covers. One `next build` of the fixture
(under the heavy lock, in scratch) confirms the inlined strings in the
output once per pinned version. Any disagreement is a precision stop.
