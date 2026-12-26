# CommonJS require sites and module-alias fixture

Hand-written CommonJS code; nothing is installed or executed by the tests.
Rows RQ-1..RQ-5 and MA-1..MA-3 of `docs/lang/typescript-structure.md`
("CommonJS require sites") and row TSX-27 of
`docs/lang/typescript-resolution.md`. Every require is commented with its
row and expected outcome, every call with its expected edge.
`TestCommonJSRequireContract` checks that the fixture reaches every row
and counts every default-branch form the rows add;
`TestCommonJSRequireGolden` checks the `imports` and `calls` edges and the
import diagnostics against `commonjs-require.golden.json`;
`TestCommonJSRequireOracle` (opt-in) compares every site with Node's own
`require.resolve`.

Inert names (the tests copy the fixture to a temporary directory and
restore the real names before indexing; the oracle does the same):

| stored as | restored as | why |
|---|---|---|
| `app/lib/_vendor` | `app/lib/vendor` | the scanner always skips the name `vendor`: Node's first candidate for `require("./lib/vendor")` is a file Graphvein never reads (`require_unscanned`) |

Layout:

- `package.json`: a workspace root (`packages/*`, `app`) declaring
  `lodash`.
- `app/`: a workspace member with `_moduleAliases` `{ "~": "." }`,
  registered by `app/server.js` with
  `require("module-alias")({ base: path.resolve(__dirname) })` (MA-1). The
  controllers and models reach each other through `~` (MA-3) and relative
  requires (RQ-2); `uses.js` lists the specifier outcomes of RQ-2..RQ-4
  and the default branch; `written.js`, `mixed.js` the bindings (RQ-5,
  TSX-27, TSX-19, row CJ-E5 of `docs/extract/routes.md`); `esm.js`,
  `inner.js` and `shadow.js` requires that are no sites.
- `packages/pkg-a` (`exports` with conditions, a pattern and a `null`
  target, a self-reference), `packages/pkg-b` (`main`),
  `packages/pkg-dist` (a `main` that is build output).
- `standalone/`: a package outside the workspaces registering with
  `require("module-alias/register")` (MA-2).
- `other/`: a registration inside a function, so the package's aliases
  are unread; `pkgalias/`: an alias key a package name could be (`utils`).
