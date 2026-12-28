# tsconfig-outside fixture

Row CR-60 of `docs/contract/claims/couldnt-read.md`: a TypeScript configuration
that builds on a package outside the repository is not read (row TS-C1), so
imports that don't start with `./` or `../` have no target. All code is written
for this fixture.

| File | Expected |
|---|---|
| `tsconfig.json` | the configuration that is named: it extends `@acme/tsconfig/base.json` |
| `packages/web/tsconfig.json` | extends the first, so it is not read for the same reason and is not named |
| `src/app.ts` | 2 imports without a target; `./local` has one |
| `packages/web/page.ts` | 1 import without a target |
