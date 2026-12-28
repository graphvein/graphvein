# tsconfig-published fixture

Row TS-C4 of `docs/lang/typescript-structure.md`: projects whose
`tsconfig.json` extends a configuration that a package publishes. All code is
written for this fixture. `TestPublishedConfigs` checks what the reader makes of
it and `TestPublishedConfigsOracle` compares it with the TypeScript compiler
and the real packages.

| Folder | Expected |
|---|---|
| `apps/next`, `apps/vue`, `apps/shared` | read: every import has a target, `@acme/ui` is `web.ts` |
| `apps/astro` | read through two published files |
| `apps/expo` | read: the published condition `react-native` makes `@acme/ui` `native.ts` |
| `apps/node` | read: Node's resolution, so `./helper` without an extension has no target |
| `apps/docs` | read: the published `@site/*` leads into the package, so it has no target |
| `apps/newer` | not read: the lockfile names a release that the list does not have |
| `apps/unlocked` | not read: the lockfile has no version |
| `apps/undeclared` | not read: no `package.json` at or above it declares the package |
| `apps/unknown` | not read: the package is not in the list |
| `apps/nofile` | not read: the package has no such file |
| `apps/mixed` | not read: one of two entries is not in the list |
