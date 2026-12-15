T120 fixture for the SvelteKit generated configuration rows
(docs/lang/typescript-sveltekit.md, SK-1 to SK-6 and SK-U). No inert-to-live
mappings or ignored directories are needed: no package holds its generated
`.svelte-kit/` (or `.out/`) directory, which is the point.

Each directory is one SvelteKit package (a `package.json` naming
`@sveltejs/kit`, a `tsconfig.json` extending the generated configuration, a
minimal `package-lock.json` locking the release):

- default: the default configuration (SK-1, SK-6) with keys whose values
  are not read (an IIFE, functions) and a Vite config calling `sveltekit()`;
  `$lib` imports from `src/lib`, `src/routes` and `tests`.
- custom-lib: `kit.files.lib` (SK-2).
- custom-alias: `kit.alias` entries for SK-3, SK-4, SK-5 (a file ending and
  a `k`/`k/*` pair) and a user `$lib` that SvelteKit replaces.
- custom-files: `kit.outDir`, `kit.files.src` and a service worker file.
- computed, unpinned, vite-options, kit3: SK-U (a spread configuration, no
  lockfile, options passed to `sveltekit()`, SvelteKit 3 locked).

backend/main.py holds the FastAPI routes the client calls link to.
TestSvelteKitContract (internal/lang/typescript) checks the rows and
sveltekit-alias.golden.json; scripts/oracle/sveltekit_alias/oracle.sh runs
`svelte-kit sync` on copies of default, custom-lib, custom-alias and
custom-files for TestSvelteKitOracle.
