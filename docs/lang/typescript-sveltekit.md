# SvelteKit generated configuration: claim contract

Status: T120 (v0.4.1, `extractors-69`, no cached payload change). The
rows are kept 1:1 with `svelteKitRows` in
`internal/lang/typescript/sveltekit.go` by `TestSvelteKitContract`, which
also checks that the fixture `testdata/fixtures/sveltekit-alias` reaches
every row and compares the fixture's client calls, `imports` and
`calls_route` edges with its golden. `TestSvelteKitOracle` (opt-in,
`GRAPHVEIN_SVELTEKIT_ORACLE_DIR`, prepared by
`scripts/oracle/sveltekit_alias/oracle.sh`) compares every configuration
Graphvein writes with the one `svelte-kit sync` writes. The audit of
SvelteKit's sources, with the source lines: the T120 task record
(internal).

## Context

A SvelteKit 2 package's `tsconfig.json` (or `jsconfig.json`) extends
`./.svelte-kit/tsconfig.json`. `svelte-kit sync` writes that file, and
`vite dev` and `vite build` rewrite it through the kit plugin; it is never
committed. It holds the `paths` of the built-in `$lib` alias and of
`kit.alias`, and the program's `include` and `exclude`. Without it row
TS-C1 of [typescript-structure.md](typescript-structure.md) reads the
package's configuration as unread, so every bare import of the package
(`$lib/constants`, but also `svelte` or `@sveltejs/kit`) goes to the
default branch D (`config_unread`).

When the rows below hold, Graphvein writes the file in memory exactly as
the locked SvelteKit release writes it (`get_tsconfig` and
`get_tsconfig_paths` of `src/core/sync/write_tsconfig.js`, the defaults
of `src/core/config`), and TS-C1 reads it as the parent configuration:
the compiler resolution of TS-I1..TS-I7 then applies unchanged.

## Tier

The claims stay facts (`provenance: fact`, as every TS-I row). The
generated file is a deterministic function of committed inputs: the
literal keys of `svelte.config.js` the rows read, the inventory (whether
the library directory exists) and the release the lockfile pins, and the
audit covers every release in the gate (SK-6). The one premise left is
that the package's build runs its locked SvelteKit, which writes the file
on every `dev`, `build` and `sync`; it is the premise every TS-C3
virtual output already rests on (an unbuilt `dist` file stands for its
source when the member's own configuration would emit it). No other
code can write the file: `kit.typescript.config`, the one hook that
rewrites it, is refused (SK-U).

## When the rows apply

A directory with a `package.json` (not below `node_modules`) that names
`@sveltejs/kit` in `dependencies` or `devDependencies`, and whose own
`tsconfig.json` or `jsconfig.json` has a relative `extends` entry naming a
file the inventory does not hold. Then:

- **Release.** The `@sveltejs/kit` version the lockfile governing the
  package locks (`pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, read
  by the shared reader `internal/extract/models/lockfile`, as the model
  front ends read it) is an exact release from 2.0.0 to 2.70.4 (every 2.x
  release published at least 14 days before the audit). SvelteKit 3
  writes its configuration into `node_modules` (`$app/tsconfig`) and is
  not modelled.
- **Configuration file.** The one SvelteKit loads: `svelte.config.js`,
  from 2.23.0 also `svelte.config.ts` (the `.js` file first); none is
  the default configuration. From 2.62.0 SvelteKit takes options passed
  to `sveltekit()` in the Vite configuration (the first of
  `vite.config.js`, `.mjs`, `.ts`, `.cjs`, `.mts`, `.cts`) instead of
  `svelte.config`, so that file must import `sveltekit` from
  `@sveltejs/kit/vite` by name and use it only as calls without
  arguments.
- **Literal reading.** The default export is an object literal, or a
  top-level `const` bound to one that the file names nowhere else (type
  assertions and `satisfies` are transparent). On the path to the keys
  the generated file depends on (the root object, `kit`, `kit.files`,
  `kit.alias`, `kit.typescript`) each object is a literal with no
  spread, no computed or non-literal key, no accessor, method or
  shorthand for a read key and no read key written twice; `kit.outDir`,
  `kit.files.src`, `lib`, `routes`, `serviceWorker` and every
  `kit.alias` value are string literals without escapes. The values of
  every other key (the adapter, `preprocess`, `version`, `onwarn`, ...)
  are not read: an expression evaluated while an object literal is built
  holds no reference to it, so it cannot change a read key.
- **The generated file is the one extended.** Its path is
  `<package>/<kit.outDir>/tsconfig.json` (default `.svelte-kit`).

| row | form | claim | refusal | status |
|---|---|---|---|---|
| SK-1 | `kit.files.lib` absent: the library is `src/lib` (from 2.29.0 `<kit.files.src>/lib`), and the inventory or the scanner's unread entries hold something below it (`fs.existsSync`) | `paths` `$lib` → the library, `$lib/*` → the library's `/*`, replacing a `kit.alias` entry `$lib` in its place (SvelteKit assigns `$lib` after the user's aliases) | no `$lib` path when the directory holds nothing scanned or unread, as SvelteKit writes none | oracle |
| SK-2 | `kit.files.lib` a string literal, the directory existing as in SK-1 | as SK-1 with that directory | as SK-1 | oracle |
| SK-3 | a `kit.alias` entry `k` (no trailing `/*`) whose value has no file ending (`.\w+`) and no entry `k/*` beside it | `paths` `k` → the value, `k/*` → the value's `/*` (relative to the generated file; from 2.5.9 with a leading `./` when it does not start with `..`) | - | oracle |
| SK-4 | a `kit.alias` entry `k/*` | `paths` `k/*` → the value without its trailing `/*`, then `/*` | - | oracle |
| SK-5 | a `kit.alias` entry `k` whose value has a file ending, or with an entry `k/*` beside it | `paths` `k` → the value only | - | oracle |
| SK-6 | the rest of the generated file of the locked release: `compilerOptions` (`paths` also `$app/types` from 2.26.0, `rootDirs`, `verbatimModuleSyntax`, `isolatedModules`, `lib`, `moduleResolution: bundler`, `module` and `target` `esnext`, `noEmit`, `types: ["node"]` from 2.56.0 to 2.65.x), `include` (the generated `.d.ts` names, `vite.config.js`/`.ts`, the routes, library and source directories outside `src` (from 2.51.0 `kit.files.src`) and `src` itself, `tests` and from 2.51.0 `test`; `svelte.config.js` in 2.5.2 only) and `exclude` (`node_modules`, and the service worker: its file, or its `.js`/`.ts`/`.d.ts` files from 2.0.0 to 2.1.x and 2.5.3 to 2.5.25, also its directory's from 2.5.26, nothing from 2.2.0 to 2.5.2) | the generated file stands for `<outDir>/tsconfig.json`, which TS-C1 reads (relative options against `<outDir>`) as the parent of the configuration that extends it, nothing else (no file node, no import target) | - | oracle |
| SK-U | anything else: a release outside the gate or none locked, a configuration file on disk the scanner did not read or that does not parse, a form the literal reading refuses (an imported, computed or spread configuration, a non-literal read value, `kit.typescript.config`, `kit.files.src` before 2.29.0, `module.exports`, a path outside the repository or absolute), options passed to `sveltekit()`, a configuration that extends another missing file, two packages whose generated file is the same path | nothing: TS-C1's refusal as before (`config_unread`), and one info diagnostic `sveltekit_config_unread` on the package's `package.json` naming the reason | - | census |

Generated paths keep SvelteKit's order (`kit.alias` in source order,
then `$lib`, then `$app/types`), so TS-C1's paths rules (exact key, else
the longest prefix, the first on a tie) see the same pattern list as the
compiler with the generated file present.

## Oracle

`scripts/oracle/sveltekit_alias/oracle.sh WORKDIR` installs
`@sveltejs/kit` at 16 releases spanning every bucket of SK-6 (2.0.0,
2.2.0, 2.5.2, 2.5.3, 2.5.9, 2.5.26, 2.23.0, 2.26.0, 2.29.0, 2.51.0,
2.56.0, 2.62.0, 2.63.0, 2.66.0, 2.70.3, 2.70.4) with vite 5.4.21, svelte
4.2.19 and @sveltejs/vite-plugin-svelte 3.1.2 (all MIT, resolved with
`npm install --before` so every package is at least 14 days old, install
scripts off), runs `svelte-kit sync` on a copy of each fixture package
(`default`, `custom-lib`, `custom-alias`, `custom-files`) and keeps what it
writes. The T120 run compared 57 configurations (the 16 releases times the
fixture packages, `custom-files` rejected by the releases before 2.29.0 and
refused by Graphvein alike, plus Open WebUI at its locked 2.70.3): 0
disagreements, every file byte-identical.

## Measured

Open WebUI (github.com/open-webui/open-webui at `f8e9e6ce`, its frontend
under `src/lib/apis` importing through `$lib`), indexed with and without
these rows (`extractors-69`): TypeScript client calls linked to a route
went from 2 to 503 and dynamic calls from 556 to 42; `imports` edges
from 4,071 to 4,394. The 42 still dynamic build their URL from a helper's
parameter or a base known only at run time, or their path or method is
not proven. Two more calls are ambiguous: their URL piece is a function's
parameter whose callers pass `'search'` and `'user/search'` (or `'count'`
and `'user/count'`), which literal routes beside `/files/{id}` take, so
row CP-12 of [client matching](../extract/clients.md) leaves them unlinked
(they were linked to `/files/{id}` before that row, 505 in all). Other repositories without a SvelteKit 2 package (langflow,
chatbot-ui, dokploy, ai-chatbot, crates.io) gave identical records.

## Known gaps

- SvelteKit 1.x and 3.x, prerelease and later 2.x releases: SK-U. A
  repository without a lockfile: SK-U (the release decides SK-6).
- A configuration SvelteKit itself rejects (an unknown option, a
  non-string alias value it would refuse at validation) is not
  validated beyond the read keys: such a build fails, so no file is
  generated, while the rows write one (the repository's own build is
  broken).
- Code run while the configuration module loads (its imports, a call in
  a value that is not read) that rewrites shared prototypes or Node's
  `path` functions is not modelled.
- Vite's own `resolve.alias` (outside SvelteKit) is not read; only the
  TypeScript view of the aliases is claimed. Svelte components
  (`.svelte`) are not indexed, so their imports claim nothing.
- The compiler-flag reader of the entry pass (`CompilerFlags`) still
  reads such a chain as unresolved.
