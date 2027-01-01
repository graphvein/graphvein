# TypeScript, TSX and JavaScript structure: claim contract

Status: contract of the T020 implementation (2026-11-17,
`extractors-41`), revised by the review fixes (still
`extractors-41`: TS-I5's declared-package rule, `${configDir}` in `paths`,
TS-F2 scoped to structural records), ADR 0070. The rows are kept 1:1 with `structureRows` in
`internal/lang/typescript/structure.go` by
`TestTypeScriptStructureContract`, which also checks that the fixture
`testdata/fixtures/typescript-structure` reaches every row and the default
branch, and that the section "Default branch D" names every form.
Grammar patches (ADR 0074, Proposed, T020-TSG, `extractors-45`): the
JavaScript, TypeScript and TSX grammars are built from patched sources that
accept keyword JSX attribute names (`class=`, `for=`, `in=`, `default`), a
bare `&` in JSX text and attribute strings, and `export type *`. On the
pinned corpora this takes 656 files out of TS-F2 (gladys 640, dokploy 9,
langflow 3, aqualink-app 2, kaneo 1, maintainerr 1).
ADR 0152 (`extractors-73`) adds tagged templates and calls with type
arguments, `typeof import("x")` as a type argument, import types with `[]`,
`["key"]` or type arguments, `in` and `out` on type parameters, any escape in
a template, unnamed function-type parameters, and members named `in` or
`instanceof` and generic call signatures on a line of their own. TS-F2 keeps
1 scanned file of the corpora, which the compiler rejects too. Per-file census:
the T020 task record (internal).
Export bindings (calls scope): a name that a file's `export type *` and
`export *` of different modules both supply binds nothing (ambiguous: the
compiler reports TS2308 and takes the type-only one, the emitted
JavaScript keeps the value one), so no `calls` edge goes through it
(T020 review).
`TestTypeScriptStructureOracle` (opt-in: it needs Node and the pinned
compiler, `GRAPHVEIN_TS_ORACLE_DIR`) compares every claimed fact with the
TypeScript compiler (`scripts/oracle/ts_structure/oracle.cjs`). Rows change
only through a revision of task T020 (or a later task) with a version bump.
Inventory and the investigation results: the T020 task record (internal); the
developer decisions on its open points O-S3-1..O-S3-8 are written into the
rows below. Label rule: a future row PL-L3 of `docs/extract/precision.md`,
added only after the independent review; until then TypeScript and
JavaScript files stay `best_effort`.

Scope (T020 decision O5 (a)): files with extension `.ts .tsx .mts .cts
.js .jsx .mjs .cjs` (declaration files `.d.ts .d.mts .d.cts` included),
their declarations, and their import and re-export statements, as emitted
by `internal/lang/typescript` (`Extract`, `ModuleResolver`,
`LinkWithResolver`). Calls, export bindings (`Exports`, barrels),
routes, client calls, Angular and model facts are other scopes (calls stay
row D, `code_calls`); they read the same resolver, so a refused import
binds no name for them either.

**Every form no row below names goes to the single default branch D: it
claims nothing (no node, no edge). Forms inside the scope that D receives
are counted (one `ts_structure_unread` diagnostic per file); forms outside
the scope ("Not modelled") are not counted.**

Input text: the scanner's text (CRLF and lone CR as LF; contract v1).
JavaScript also ends a line at U+2028 and U+2029, and a `//` comment at a
lone CR, U+2028 or U+2029; tree-sitter and the compiler agree on all four
(inventory section 1), so no file is refused for them. Spans are contract
v1 spans (UTF-8 byte columns; the compiler's UTF-16 offsets are converted
by the oracle).

Compiler semantics (O-S3-8 (a)): "the compiler" below is the TypeScript
6.0 compiler (`typescript@6.0.3`; 7.0 keeps its defaults and has no
JavaScript API). Graphvein transcribes its configuration reading and its
module resolution (`moduleNameResolver.ts`) in Go over the scanned
inventory (`tsconfig.go`, `resolve.go`, `workspace.go`); it never reads a
`node_modules` directory. Paths are compared case-sensitively.

Status column: **oracle** = `TestTypeScriptStructureOracle` reports 0
disagreements on every claimed fact of the row on the fixture and on the
corpora of ADR 0070; **census** = counted, not compared.

## Configurations and packages (inputs to the import rows)

| row | form | claim | refusal (to D) | status |
|---|---|---|---|---|
| TS-C1 | a scanned `tsconfig.json` or `jsconfig.json` | a file's options are those of the configuration found by walking from the file's directory to the root, in each directory `tsconfig.json` then `jsconfig.json`, whose program contains the file directly or through `references` (transitively). Read as the compiler reads it: JSONC; `extends` (string or array; a relative path, with `.json` appended when needed, or a package name resolved as the compiler's configuration lookup through a TS-C3 link), later options overriding earlier ones, relative path options resolved against the configuration that sets them, `${configDir}`; the program is `files`, plus the `include` matches (default `**/*`) not matched by `exclude` (default: `outDir`, `declarationDir`) with the supported extensions (`.js .jsx .mjs .cjs` only with `allowJs`, `.json` only from an `include` entry ending in `.json` with `resolveJsonModule`), keeping per base name the extension the compiler prefers; `jsconfig.json` defaults `allowJs` and `noEmit` | a configuration Graphvein cannot read (a parse error, an `extends` it cannot resolve in the repository (except a published configuration (TS-C4) and the one SvelteKit generates, which rows SK-1..SK-6 of [typescript-sveltekit.md](typescript-sveltekit.md) write in memory), a circular `extends`, an option it reads with a value of the wrong type or an unknown enum value) is unread; when the walk meets an unread configuration before a containing one, the file's options are unknown: its bare specifiers go to D, counted (`config_unread`; the family extractors still read one as the package when rule (ii) of TS-I5 holds for its package name and no TS-C3 link or scanned `package.json` name carries it; never an `imports` edge), and a relative specifier claims only the file that `node10`, `bundler` and `nodenext` resolution all agree on (else D, `config_unread`); `moduleResolution: classic` (computed for `module` `none`, `amd`, `umd`, `system`) is not modelled: D, `config_unread` | oracle |
| TS-C2 | a file the walk finds in no program | the editor's inferred-project options: `allowJs`, `resolveJsonModule`, `jsx: preserve`, latest target (so `module` computes to `esnext` and `moduleResolution` to `bundler`) | - | oracle |
| TS-C3 | a `package.json` with `workspaces` (array or `{ packages }`), or a `pnpm-workspace.yaml` with a block `packages:` list | each directory below the root that its globs select (`*`, `?`, `**`, `!` exclusions; wildcards never match a dot directory or `node_modules`) and whose scanned `package.json` has a string `name` is linked as `<root>/node_modules/<name>`, as the package managers link it; through a link, a file the member's own `tsconfig.json` would emit into its `outDir` or `declarationDir` (the compiler's output names: `rootDir`, else the configuration's directory, as in TypeScript 6.0; `.js`/`.jsx`/`.mjs`/`.cjs` and, with `declaration` or `composite`, `.d.ts`/`.d.mts`/`.d.cts`) exists when its source file does and stands for it (O-S3-3) | two members of one root with one name: neither is linked (`duplicate_workspace_package` warning on each); a `package.json` that is not a declared member is never a resolution target; no virtual output from an unread configuration, `noEmit`, `outFile`, a declaration or JSON input | oracle |
| TS-C4 | an `extends` entry that names a file of a package of the closed list in `internal/lang/typescript/published_configs.json` (`@tsconfig/*`, `@docusaurus/tsconfig`, `@react-native/typescript-config`, `@vue/tsconfig`, `astro`, `expo`), at the release that the lockfile (`pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, or `bun.lock` when none of these is there) locks for the nearest folder at or above the extending file whose `package.json` declares the package | TS-C1 reads the file as that release ships it: the options module resolution depends on, `extends`, `files`, `include` and `exclude`; its relative paths lead into the package's folder in `node_modules`, `${configDir}` to the project | no locked release, a prerelease, a release or a file that the list does not have, a package that no `package.json` declares or that the repository itself names: TS-C1's refusal (`config_unread`) | oracle |

## Files

| row | form | facts claimed | refusal (to D) | status |
|---|---|---|---|---|
| TS-F1 | a scanned file with one of the extensions above | file record and level-3 `file` node, `language` `typescript` (`.ts .mts .cts`, declaration files), `tsx`, or `javascript` (`.js .jsx .mjs .cjs`, JSX included); the file exists at this path with this content hash | - (the scanner's ignore rules decide the inventory) | oracle |
| TS-F2 | a file tree-sitter reports an error in (an `ERROR` or `MISSING` node), whether or not the compiler accepts it (O-S3-1 (a)); the pages say that Graphvein can't read the syntax yet, never that the code has errors (ADR 0152) | the file node only (plus the indexer's `syntax_error` warning); the file's structure label is not precise | every declaration and import site tree-sitter recovered goes to D as one count (`syntax_error`); no declaration node, `contains`, `imports` or `calls` edge, and no `calls` edge from another file into one of its declarations. The family extractors (models, table access, client calls, routes, Angular, Tauri) still read the file as before under their own contracts: a family fact owned by one of its declarations is owned by the file node, and a family edge pointing at one is not emitted | oracle |
| TS-F3 | a file not parsed (over the size limit, parse timeout or failure, an extraction failure) | the file node only | - | oracle |

## Declarations (every level)

Owners: a declaration's qualified name is its owner path joined with `.`
and its name. Owners are the emitted function, method and class
declarations that enclose it, plus object owners (TS-D9); anonymous
functions, callbacks and blocks add no segment. Repeats (TS-D12) are
counted after naming.

Spans (O-S3-5 (a), Graphvein's conventions written down): from the first
decorator or modifier of the declaration (`export`, `default`, `async`,
`abstract`, `static`, accessibility) to its end, except: `declare` (and an
`export` before it) is outside the span of an ambient declaration; a
body-less class member ends before its `;` (a body-less top-level function
includes it); a type alias without `;` ends after a line comment that
follows it on its last line; a variable-bound function (TS-D4) and an
exported variable (TS-D11) span their declarator, from `export` when
exported. The content hash covers exactly the span. Every row emits one
`contains` edge from the nearest emitted owner (the file when none) with
`provenance: fact`, confidence 1 and the span as evidence.

| row | form | node kind, qualified name | refusal (to D) | status |
|---|---|---|---|---|
| TS-D1 | function declaration with a name (`async`, generator, `export`, `export default function f`) | `function`, owner + name | - | oracle |
| TS-D2 | body-less function declaration (overload signature, `declare function`) | `function`, owner + `name@overload` + the parameter list and return type annotation as written, whitespace and comments outside literals removed | - | oracle |
| TS-D3 | `export default function () {}`, `export default function* () {}`, `export default class {}`, `export default <arrow function>`: the anonymous function or class that **is** the default-exported value | `function` `default.function`, `class` `default.class`, `function` `default.arrow`; `exported`, `default_export` | anything else default-exported (a call, an object, a parenthesised function) is an expression: what is nested in it is read by the other rows, with no flag and no `default.*` name | oracle |
| TS-D4 | `const`/`let`/`var` declarator with an identifier binding whose initializer is directly an arrow function, function expression or generator function | `function`, owner + binding name (a named function expression's own name is ignored) | tree-sitter reads the initializer as a call whose callee is an unparenthesised arrow function (the grammar did so for `=> tag<T>`...`` before ADR 0152; valid TypeScript calls an arrow only in parentheses): the declarator goes to D, counted (`misparse`), and so does any such call elsewhere | oracle |
| TS-D5 | named function expression anywhere else (`cb(function f() {})`, `module.exports = function main() {}`) | `function`, owner + its name | - | oracle |
| TS-D6 | class declaration or named class expression (`abstract` included) | `class`, owner + its name; `decorators`: the decorators' text | an anonymous class expression that is not TS-D3 claims nothing, members included (not counted) | oracle |
| TS-D7 | class member method, getter, setter, constructor (`static`, `async`, generator, private `#name`, computed or quoted names as written) | `method`, class + name as written (`constructor` for constructors); a body-less member (overload, `abstract`) appends `@overload` + signature as TS-D2; `decorators`: every decorator before the member, comments between them and the member included | - | oracle |
| TS-D8 | object literal method, getter or setter | `method`, owner + name as written | - | oracle |
| TS-D9 | object owners: an object literal that initializes an identifier-bound `const`/`let`/`var` adds the binding name as owner segment; a nested object literal under an identifier- or string-keyed property adds the key | (no node; naming only) | computed and numeric keys, and literals not directly bound (arguments, returns, array elements, spreads, `export default { }`), add no segment (not counted) | oracle |
| TS-D10 | interface, type alias, enum (`const enum`, `declare enum`), at any level | `interface`, `type_alias`, `enum`, owner + name; members not read | - | oracle |
| TS-D11 | exported `const`/`let`/`var` declarator with an identifier binding whose initializer is not TS-D4 | `variable`, name; `exported: true` | a binding pattern (`export const { a, b } = x`, `export const [a] = x`) goes to D, counted (`binding_pattern`); its initializer is still read by the other rows | oracle |
| TS-D12 | two or more declarations in one file with the same kind and qualified name (declaration merging, getter and setter, redeclarations, `export default` twice) | the first keeps the name, later ones append `@2`, `@3` in source order (identity.md) | - | oracle |

**Attributes**: `exported: true` only on a declaration an `export`
modifier names (TS-D1..D3, D6, D10, D11, and the declaration of an `export
declare` statement); `default_export: true` only on TS-D3 and `export
default function f`/`class C`. Nothing nested in an exported or
default-exported declaration or expression is exported (PS-S3-1).

**Type positions are never read for declarations** (PS-S3-2): type
annotations, type arguments and parameters, type literals, `as`,
`satisfies` and `<T>` assertion types claim nothing (not counted).

**Namespaces** (`namespace N {}`, `module N {}`, `declare module "x" {}`,
`declare global {}`, `declare namespace N {}`; O-S3-6 (a)): the block and
everything in it go to D, counted once per block (`namespace_member`):
member declarations, import sites, calls.

Not modelled (claim nothing, not counted): class fields and index
signatures (their initializers are read for TS-D5, TS-D8 and nested
declarations), static blocks as nodes, parameters (their default values
are read for calls only, row CW-6 of [callers.md](callers.md)), unexported non-function variables, type members, enum
members, `export =`, `export { x }` clauses (export bindings are the calls
scope), CommonJS assignments other than TS-D5 (`exports.x = () => {}`),
JSX, comments and directives.

## Imports

Sites: each `import ... from 's'` (default, named, namespace, type-only,
`import { type x }`), side-effect `import 's'`, `export * from 's'`,
`export * as ns from 's'` and `export { ... } from 's'` (type-only
included) of a file TS-F2 does not refuse is one claim site, except inside
a namespace block. The evidence span of each edge is the statement.
Several sites naming the same target merge into one edge with several
evidence entries.

Resolution is the compiler's `resolveModuleName` with the file's TS-C1 or
TS-C2 options and the site's resolution mode
(`getModeForUsageLocation`: the file's format from its extension and,
under `node16`/`nodenext`, the nearest `package.json` `type`; ESM for an
import declaration in an ESM-format file), over the scanned inventory plus
the TS-C3 links, for `moduleResolution` `node10`, `node16`, `nodenext` and
`bundler`: `paths` (exact key, else the longest prefix, the first on a
tie; targets in order; a matched pattern whose targets fail goes on to
packages, never to `baseUrl`), `baseUrl`, `rootDirs`, `moduleSuffixes`
(only the empty suffix), extension substitution and probing in the
compiler's order (in one pass for `bundler`/`node16`/`nodenext`; TypeScript
and declaration files before JavaScript for `node10`), directory indexes
and `package.json` `typings`/`types`/`main` (not in ESM mode), `exports`
and `imports` with the mode's conditions (`import` or `require`, `types`,
`node` except under `bundler`, `customConditions`), patterns and arrays,
self-name references, `@types` and `typeRoots`.

Then the result must hold:

- **implementation agreement (O-S3-2 (c))**: the same resolution with
  `noDtsResolution` (the compiler's implementation-only lookup) finds the
  same file or none; when it finds another file (`x.mjs` for `x.d.mts`, a
  `main` `.js` for its `.d.ts`, a directory index for a sibling `.d.ts`)
  the site goes to D, counted (`declaration_or_implementation`);
- **modelled lookups only**: a lookup that reaches a `package.json` with
  `typesVersions`, a versioned `types@` condition, a non-empty
  `moduleSuffixes` entry, an `exports`/`imports` target inside the
  importing project's own `outDir` or `declarationDir` (the compiler's
  `tryLoadInputFileForPath` guess), a `package.json` Graphvein cannot
  parse, or `preserveSymlinks` through a link: D, counted
  (`unsupported_package`).

| row | form | facts claimed | refusal (to D) | status |
|---|---|---|---|---|
| TS-I1 | relative specifier (`./`, `../`) the compiler resolves to a scanned TypeScript or JavaScript file | `imports` edge file → that file | the two checks above; ESM mode of `node16`/`nodenext`, where the compiler refuses an extensionless or directory specifier, is TS-I7 | oracle |
| TS-I2 | relative specifier of an asset: an extension the compiler does not load as a module (`.json`, `.svg`, `.css`, ...), resolved by the compiler's own path logic with `<x>.d<ext>.ts` standing for an existing `<x><ext>` (the oracle's `allowArbitraryExtensions` host), else naming an existing scanned file | `imports` edge file → that file | the two checks above | oracle |
| TS-I3 | bare specifier the compiler resolves without a workspace link (`paths`, `baseUrl`, self-name reference, `typeRoots`) | `imports` edge file → that file | the two checks above | oracle |
| TS-I4 | bare specifier the compiler resolves through a TS-C3 link (`exports` with the mode's conditions, else `typings`/`types`/`main`, else `index`; an unbuilt entry through TS-C3's virtual outputs), or a `#` specifier through the `imports` of the file's package | `imports` edge file → that file | the package name is linked in reach of the file but the compiler finds no entry (an unbuilt `dist` its `tsconfig.json` does not prove, a subpath the `exports` map does not export): D, counted (`workspace_entry_missing`; O-S3-3) | oracle |
| TS-I5 | any other bare specifier the compiler does not resolve in the repository, whose package name (first segment, two for a scope) is a valid npm package name (lower case letters, digits, `-`, `.`, `_`, not starting with `.` or `_`, optionally `@scope/`), that no `paths` key of the file's options matches (or one whose targets the repository neither holds nor ignores, for a name declared as below: the compiler goes on to `node_modules`; a target inside `node_modules` must be the package itself), and that is either a Node built-in (the whole specifier is in Node 24's `module.builtinModules`, with or without `node:`; `node:sea`, `node:sqlite`, `node:test`, `node:test/reporters` only with it) or a name a scanned `package.json` in the file's directory or an ancestor declares in `dependencies`, `devDependencies`, `peerDependencies` or `optionalDependencies` | `imports` edge to `external:.#npm:<package name>` (`ecosystem: npm`): the file imports a package of this name that is not in the repository; nothing about where it lives | a matched `paths` key none of whose targets is in the inventory, when an ignored or skipped entry may be one, or the name is not declared (generated files): D, counted (`paths_target_missing`); a name that is not a valid npm package name (`~`, `~icons`, `@/x`, `#x`, `virtual:x`, `astro:x`, upper case): no external, D, counted (`not_a_package`; O-S3-4 (a)); a name a scanned `package.json` outside the declared workspaces carries (it may be a `file:` or `link:` dependency): D, counted (`unlinked_package`); any other name (no declaration in reach: bundler aliases, virtual modules, `baseUrl` or test-runner paths of files outside the inventory, packages installed but not declared): D, counted (`undeclared_package`) | oracle |
| TS-I6 | web-root specifier (`/x`) | the existing `external:.#web:/x` node with `unresolved: true` and an `unresolved_import` warning | - | oracle |
| TS-I7 | relative specifier the compiler cannot resolve in the scanned inventory | no edge; `unresolved_import` warning | - | oracle |
| TS-I8 | relative specifier with a bundler query (`./page.html?raw`, `./x.ts?worker&url`) that the compiler does not resolve | `imports` edge file → the file in front of the `?`, when it is scanned; the name it binds is a text, an address or a worker, never an export of that file | an asset (an extension that is no TypeScript or JavaScript one, or any file with a query) that is on disk and that the scan did not read, such as an image: no edge and no warning; neither: TS-I7 | oracle |

Not sites (D, counted per file; O-S3-7 (a)): `import x = require('s')`
(`import_equals`), `require(...)` calls that row RQ-1 below does not
read (`require_call`), dynamic
`import(...)` (`dynamic_import`), `import('s')` types, triple-slash
references, JSDoc `@import`. A type-only import or re-export with import
attributes (`with { "resolution-mode": ... }`) changes the site's mode,
which Graphvein does not model: D, counted (`import_attributes`).

## CommonJS require sites (T127 follow-up)

A module-level `require("s")` of a CommonJS JavaScript file loads a module
exactly as an import declaration does, so it is a claim site too. It is
resolved as Node 24's CommonJS loader resolves it at run time, never with
the compiler's options (`Module._resolveFilename`, `Module._findPath`,
`tryPackage`, `packageExportsResolve`; read from the loader of Node
24.22.2): the candidates are the path, then with `.js`, `.json` and
`.node` appended, then the directory (its `package.json` `"main"`, then
`index` with the same extensions); a package is looked up through
`"exports"` with the conditions `require`, `node`, `node-addons`,
`module-sync` and `default`, else its `"main"` and index. No `types`
condition, no `.ts` substitution and no build output (TS-C3's virtual
outputs) apply: Node loads none of them. The rows are kept 1:1 with
`requireRows` in `internal/lang/typescript/require.go` by
`TestCommonJSRequireContract`, which also checks that the fixture
`testdata/fixtures/commonjs-require` reaches every row and counts every
form below. `TestCommonJSRequireOracle` (opt-in: Node 24 and the
module-alias 2.2.3 package directory, `GRAPHVEIN_MODULE_ALIAS_DIR`)
compares every site of that fixture and of a synthetic probe tree with
Node's own `require.resolve` (`scripts/oracle/cjs_require/oracle.cjs`,
module-alias registered as the site's package registers it): a claimed
file must be the file Node resolves, a claimed external a built-in Node
names or a package not found in the repository, and a relative site the
linker warns about must not resolve.

| row | form | facts claimed | refusal (to D) | status |
|---|---|---|---|---|
| RQ-1 | `require("s")` with one plain string literal (no escapes), the callee the identifier `require`, in a `.js` or `.cjs` file Node runs as CommonJS (a `.js` file whose nearest `package.json` has no `"type": "module"`, and no file with an `import` or `export` declaration: Node runs that as an ES module, where `require` is not defined), as the head of the expression of a statement of the program itself or of a function that runs at once (row CJ-E7 of [routes.md](../extract/routes.md)): a declarator's initializer, an expression statement, or the right side of its `=` assignment, the require being the expression or the object or callee its member and call chain starts from (`require("s")`, `require("s").a`, `require("s")(x)`, `require("s").m()`), so it runs whenever the module does | a site; the evidence span of its edge is the statement (rows RQ-2..RQ-4, MA-3) | a require inside another function or a block, under a condition or a short-circuit, a computed or template specifier, a file that declares `require` at module level: not a site (`require_call`); a TypeScript file: not a site (`require_call`; its compiled layout is not read) | oracle |
| RQ-2 | a relative specifier (`.`, `..`, `./x`, `../x`; a trailing `/`, `.` or `..` names a directory only) | `imports` edge file → the first candidate that is a scanned `.js`, `.cjs`, `.mjs` or `.json` file | a candidate before it that exists on disk but was not scanned (an entry the scan skipped or dropped; a skipped directory stands for everything below it): `require_unscanned`; a candidate of another extension (an extensionless file, `.node`, `.ts`), a path outside the repository, a `package.json` that does not parse or whose `"main"` is not a string: `require_unmodelled`; no candidate: no edge, `unresolved_import` warning | oracle |
| RQ-3 | a bare specifier that is not a built-in, whose package is the requiring file's own package (its nearest `package.json` names it and has `"exports"`) or a workspace member linked in `node_modules` of an ancestor (TS-C3's links, as the package managers link them) | `imports` edge file → the file the package's `"exports"` selects (exact key, else the best pattern, then the first matching condition), else, without `"exports"`, the file the subpath or the package directory resolves to as in RQ-2 | an `"exports"` form not modelled (an array, a target not starting with `./`, a segment `.`, `..`, `node_modules` or an empty one, `%` or `\`, keys mixing `.` and conditions, numeric keys): `require_unmodelled`; a subpath it does not export, a `null` target, an entry that is not a scanned file (an unbuilt `dist`): `workspace_entry_missing`; a skipped entry first: `require_unscanned` | oracle |
| RQ-4 | a Node built-in (TS-I5's list, with or without `node:`), or a bare specifier no workspace link holds whose package name is valid and that a scanned `package.json` at or above the file declares (TS-I5 rule (ii)) | `imports` edge to `external:.#npm:<package name>` | as TS-I5: `not_a_package`, `unlinked_package`, `undeclared_package`; an absolute, `#` or URL-like specifier: `require_unmodelled` | oracle |
| RQ-5 | the names an RQ-1 site's declarator binds: `x = require("s")` (the module value), `x = require("s").a` (member `a`), `{ a, b: c } = require("s")` (members `a` and `b`); with `const`, or `let`/`var` never written (call binding row TSX-27 of [typescript-resolution.md](typescript-resolution.md)) | a call through the name resolves to what the module exports under it: for a target Node runs as CommonJS whose exports rows CJ-E1..CJ-E3 or CJ-E5 of [routes.md](../extract/routes.md) read, the identifier the export writes, when the target's module scope binds it to a never-written function declaration, function-valued declarator or class declaration (TSX-3, TSX-8, TSX-7; a class for `new x()` only), or the named class expression it writes, or to its own RQ-5 binding (followed through); members written onto a function value with `module.exports.n = f` (CJ-E5) are members of it; a built-in or external package binding counts as external | a default value, a nested or rest pattern, a computed or string key: the name binds nothing; an export of any other value (an expression, a spread object literal's members, a member also written onto a required module's value, a function's `name`, `length`, `caller` or `arguments`): no binding; a member that a production file writes from outside (`m.run = f`, an update, `delete`, a pattern target; a computed name: every member), or every member of a module value that a production file hands on. The value of each load (`require`, `import()`, `require.cache[…].exports`, a static import, in every JavaScript and TypeScript file) is followed by scope: a name or pattern it is bound to, and the exports of another module that hold it, are followed; a member read or call, a comparison, a condition, a spread, a copying argument of `Object.assign`, an argument of `Object.keys`, `values`, `entries` and the like or of `console` reads it; any other position (an argument, a stored or returned value, a list, an object that is not exported) hands it on. A specifier joined to `__dirname` from literals is read, one that starts with a literal stands for every module under that path, and a member written on a load of any other specifier counts for every module that exports the name; a target with unread exports (CJ-E4), an ES module, JSON: no binding | oracle |
| MA-1 | an expression statement of the program `require("module-alias")(B)` or `require("module-alias")({ base: B })` (module-alias 2.2.3, the version the audit read) with B `__dirname`, or `P.resolve(__dirname, "lit", ...)` or `P.join(__dirname, "lit", ...)` with P an RQ-5 binding of `"path"` or `"node:path"`, or `require("path")` or `require("node:path")` itself, and relative literals; a trailing `/package.json` is removed as module-alias removes it | the aliases of `B/package.json` `_moduleAliases` are registered for the files of the registering file's package scope (its nearest `package.json`): each string target joined to B | B in any other form (a string literal: resolved against the working directory), another argument, an options object with a spread, method or computed key: the registering file's table is unknown, its aliased specifiers refused (`alias_unread`), and a package scope with no readable registration is unread; any other use of the package in the file (a require elsewhere, a binding, an import), which may change the table of every process: the package scope's aliases are unread (`alias_unread`) | oracle |
| MA-2 | `require("module-alias/register")` or `require("module-alias")()` as such a statement | as MA-1 with B the package scope's own directory, when its `package.json` declares `module-alias` and the scope is no workspace member (module-alias reads the `package.json` above the `node_modules` folder it is installed in; a workspace may hoist it to the root) | a workspace member, an undeclared package: the registering file's table is unknown, as for an unread base in MA-1 (`alias_unread`) | oracle |
| MA-3 | a specifier of an RQ-1 site in a package scope with registered aliases that is an alias key or starts with a key and `/` (the last key in sorted order wins, as module-alias's hook matches) | resolved as RQ-2 from the target joined with the rest of the specifier, `imports` edge as RQ-2, inferred: `provenance: inferred`, confidence 0.9 (evidence band "checked": 51 adjudicated edges of files outside tests, all correct), under the assumption "the module-alias registration of `<registering file>` runs before this module is loaded" (text approved by the developer, 2026-12-22); a `calls` edge through a binding of such a site (RQ-5) is inferred the same way; an edge a non-aliased site of the file also proves stays a fact | in a registering file, a site on or before the registration's line, and every site of a file whose registration's table is unknown; a joined path ending with `/` or leaving the repository; a scope whose aliases are unread (any non-relative specifier there: the hook may map it); a `_moduleAliases` key starting with `.` or `/`, or one a package name could be (without the registration the specifier names a package), an absolute or non-string target, `_moduleDirectories` with any folder but `node_modules`, two registrations of one scope with different tables; a site of a test file (the test scope rule of [test-scope.md](../extract/test-scope.md), built-in patterns) that registers no table itself: a test runner maps or mocks the specifier; a key that a registration of another package scope may give another target, itself or through a longer key (`~/m` beside `~`), or any key when that scope has a registration that is not read, where a chain of production files loading one another connects the two scopes, by literal specifiers or literals joined to `__dirname`; a load of any other specifier connects its scope with every scope that registers aliases (module-alias keeps one table per process): `alias_unread`. For this comparison only, `addAlias("key", B)` is read too, on `require("module-alias")` or a name bound to it used for nothing else, with B a path of `__dirname` and literals or `path.dirname(require.resolve("<package>/package.json"))` | oracle |

Known gap of row RQ-5: a module value of a load whose specifier is not read
at all (`require(file)`) that is only handed on is not counted as written,
since it could be any module.

### Workspace build outputs

A workspace package often names a build output as its entry
(`"require": "./dist/index.cjs"`), and a checkout does not hold it: TS-I4
and RQ-3 then claim nothing (`workspace_entry_missing`). When the package's
own bundler configuration names, for that output, exactly one scanned
source file, the site is read as that source. The configuration is parsed,
never run. That the build which runs is this one is not proven, so every
edge read this way is inferred, `provenance: inferred`, with the confidence of
row WS-3, under the assumption "the build of package `<p>` makes `<output>` from `<source>`, as `<file:line>` says"
(text approved by the developer on 2026-12-22), for row WS-6 "TypeScript compiles `<source>` to `<output>` beside it, as `<file>` sets". No other part of the analysis reads a
build output unless its own table says so (row AX-B1 of
[clients.md](../extract/clients.md)). `TestWorkspaceBuildContract` keeps the
rows 1:1 with `workspaceBuildRows` in
`internal/lang/typescript/workspace_build.go` and the fixture
`testdata/fixtures/workspace-build`; `TestWorkspaceBuildOracle` (opt-in:
`GRAPHVEIN_BUNDLERS`, a directory with tsdown 0.22.2, tsup 8.5.1 and
typescript) builds that fixture with the real bundlers and checks that Node
loads, from every mapped site, the claimed source.

| row | form | facts claimed | refusal | status |
|---|---|---|---|---|
| WS-1 | a linked workspace package (TS-C3) that declares `tsdown` in the range `0.22.x` (`0.22.N`, `^0.22.N`, `~0.22.N`), whose `build` script is commands joined by `&&` of which exactly one is `tsdown` without arguments; before it `npm`, `pnpm`, `yarn` or `bun` `run <script>` (whatever that script runs), `rimraf`, `rm -…` and a `tsc` that writes no JavaScript; after it only such a `tsc` (`--noEmit`, `--emitDeclarationOnly`, or its project file's own `noEmit` or `emitDeclarationOnly`) and `run <script>` of a declared script whose text, with its `pre` and `post` scripts, holds only these, or is the inline copy `node -e "const fs=require('fs');fs.mkdirSync(…);fs.copyFileSync('a','b')"` of literal files none of which is an output (a `postbuild` script the same), and which has one `tsdown.config` file beside its `package.json`, whose only export is `export default defineConfig({…})` (`defineConfig` imported from `tsdown`) or `export default {…}`: `entry` a literal path, a list or a map of literal paths without glob characters (a map name does not start with `./`); `format` literal `cjs`/`commonjs` or `esm`/`es`/`module` (default `esm`); `outDir` a literal folder of the package (default `dist`); `platform` and `fixedExtension` literal | the output `outDir/<name><extension>` of each entry and format is built from the entry: `<name>` is a map's key, or a list entry's path without extension under the lowest common folder of all entries; the extension is `.cjs`/`.mjs` when fixed (`fixedExtension`, by default with platform `node`, itself the default), else `.js` for the format the package's `type` names and `.cjs`/`.mjs` for the other | an output that a script after the bundler may write or remove; any key outside the closed list (`dts` a boolean or an object literal without `only` and `emitDtsOnly`; `copy` a literal list, or a top-level `const` holding one that is only iterated, of literal paths and `{ from, to }`, none named as a path segment of an output; `sourcemap`, `checks`, `deps`, `external`, `noExternal`, `define`, `css`, `clean`, `minify`, `target`, `treeshake`, `report`, `logLevel`, `publint`, `attw`, `unused`, `tsconfig`, `shims`, `nodeProtocol`, `skipNodeModulesBundle`, `env`, `watch`, `ignoreWatch`; `hooks` with `build:done` only, in a file that has no way to write a file: it imports nothing but the bundler, `node:path`, the replace plugin and reading or time-stamping members of `node:fs` (`readFile`, `readdir`, `stat`, `utimes`, …) and loads no other module; `plugins` with `@rollup/plugin-replace` of `__NAME__` constants only), such as `unbundle`, `outExtensions`, `root`, `alias`, `banner`; a spread, computed key, method or repeated key; a function or array configuration; a second configuration file or a `tsdown` key in `package.json`; an output two entries write; an entry that is not a scanned file | oracle |
| WS-2 | the same with `tsup` declared in the range `8.x.y` and `tsup.config`; `format` defaults to `cjs`; `entry` is a list or a map (tsup stops on a string); the closed list is `dts` as in WS-1, `sourcemap`, `clean`, `splitting`, `external`, `noExternal`, `define`, `env`, `minify`, `target`, `treeshake`, `shims`, `silent`, `skipNodeModulesBundle`, `tsconfig`, `metafile`, `keepNames`, `removeNodeProtocol`, `watch`, `ignoreWatch`, `platform` | as WS-1; the extension is `.js` for the format the package's `type` names, else `.cjs` or `.mjs` | as WS-1, such as `outExtension`, `esbuildOptions`, `esbuildPlugins`, `onSuccess`, `cjsInterop`, `legacyOutput`, `bundle` | oracle |
| WS-3 | an import or export declaration TS-I4 refuses (`workspace_entry_missing`) for which the compiler's lookup, with the outputs of WS-1 and WS-2 in place, ends at one | `imports` edge file → the output's source, inferred, confidence 0.9 through an output of `tsdown` (row WS-1; evidence band "checked": 60 adjudicated edges of WS-3 and WS-4, all correct) 0.6 through WS-5 (50 judged claims, all correct, over 6 packages: the band "limited"), and 0.3 through one of `tsup` (none adjudicated) or WS-6 (50 judged claims, all correct, over 1 configuration); a `calls` edge through a name it binds, also through a re-export chain that passes such an output, is inferred too | as TS-I4 | oracle |
| WS-4 | a require site RQ-3 refuses (`workspace_entry_missing`, or `require_unscanned` for an output on disk the scan skipped, or, for WS-6, a path that names nothing) for which Node's lookup, with those outputs in place, ends at one | as WS-3; a name RQ-5 binds reads the source's ES export of that name | as RQ-3; a default export read through the require (the bundler's interop decides its shape): the name binds nothing | oracle |
| WS-5 | the `package.json` of a linked workspace package (TS-C3) that names the source of an entry: the condition `source` beside other conditions of one entry of `exports` (`{ "source": "./src/index.ts", "import": "./dist/index.js" }`), or the field `source` beside `main`, `module`, `types` and `typings` | each other target of the entry that is not in the checkout is built from the source; with one `*` in both, one pair for every scanned file that the source names | a source that is not a scanned TypeScript or JavaScript file; an output that two entries give different sources; an array of targets | oracle |
| WS-6 | the JavaScript file `x.js` (or `x.cjs`) that a `require` by path of a JavaScript file looks for (RQ-2) and finds nowhere, with `x.ts`, `x.tsx` (or `x.cts`) in its place; also as the index of a folder | it is built from that file, when the configuration that governs the source (TS-C1) emits JavaScript beside it: no `outDir`, `outFile`, `noEmit` or `emitDeclarationOnly` | a source that no configuration governs, a `.tsx` file under `jsx: preserve`, both `x.ts` and `x.tsx` | oracle |
| WS-U | anything else: a build with `rollup`, `vite`, `esbuild`, `webpack` or a script, a `tsc` build seen from a `require`, a configuration outside the closed lists | nothing: `workspace_entry_missing` as before | — | fixture |

The inferred edges of rows MA-3, WS-3 and WS-4 name what they rest on in
the importing file's node: the attribute `edge_assumptions` lists, per
assumption, its `id` (`MA-3`, `WS-V1`), its `text` with the names filled in,
and the start `lines` of the sites that hold under it. `graphvein callers`
and `graphvein impact`, their project views and the MCP tools of the same
names show the text with each result whose path takes such an edge
(`entry_assumptions` in the JSON output). An edge a fact site also proves is
a fact and shows none.

## Default branch D

Claims nothing. Counted per file when the form is in the scope, in one
`info` diagnostic `ts_structure_unread` whose message ends with the count
per form, sorted: `(form=n, form=n)`. Forms: `syntax_error` (TS-F2; such a
file counts no other form), `misparse` (TS-D4, and a call whose callee is
the bare identifier `await`: tree-sitter-javascript reads `await (x).y()`
as a call of a function named `await`, so that call records no call site,
not even an unknown one, while the calls inside its operand are read; a
bare `await(x)` is already an `await_expression` and is not affected; in a
script that declares `function await`, a real call written `await (1).y()`
is dropped the same way, an under-claim counted `misparse`; ADR 0074), `binding_pattern`
(TS-D11), `namespace_member` (one per namespace or module block),
`config_unread` (TS-C1), `declaration_or_implementation` (import checks),
`unsupported_package` (import checks), `workspace_entry_missing` (TS-I4),
`paths_target_missing`, `not_a_package`, `unlinked_package` and
`undeclared_package` (TS-I5), `import_attributes`,
`require_call`, `dynamic_import`, `import_equals` (not sites);
`require_unscanned`, `require_unmodelled` and `alias_unread` (rows
RQ-1..RQ-4, MA-1..MA-3).

## Precision stops of the investigation (all closed in the implementation)

| stop | rows | observed in the investigation (16 corpora + self) | closed by |
|---|---|---|---|
| PS-S3-1 | TS-D3, attributes | 186 rows in 11 corpora: `default.*` nodes for callbacks inside `export default <expr>`, renamed owners, `exported`/`default_export` on nested methods | flags only on the declaration an `export` names; `default.*` only for the default-exported value itself |
| PS-S3-2 | type positions | 20 `method` nodes from type literals | type positions not visited |
| PS-S3-3 | TS-D4 | 5 wrong kinds, 19 omissions (opencollective-api) | misparse to D |
| PS-S3-4 | TS-F2 | 355 wrong, 775 missing declarations in 744 files tree-sitter rejects | whole file to D |
| PS-S3-5 | TS-C1, TS-I3 | 152 edges from a non-governing configuration | the compiler's governing configuration (`files`/`include`/`exclude`, `references`) |
| PS-S3-6 | TS-C3, TS-I4 | 642 edges to `src/index` fallbacks, 4 to non-member packages (+ probe: `src/index` before `index`, `exports` encapsulation) | declared members only; the compiler's package algorithm; an unbuilt entry only through the member's own output mapping |
| PS-S3-7 | TS-I1 | 14 edges to an implementation where the compiler resolves a declaration file | implementation agreement check |
| PS-S3-8 | TS-I1 | probe only: ESM-mode extensionless and directory specifiers | resolution mode and `moduleResolution` from the options |
| PS-S3-9 | TS-D11 | 11 variables named by a binding pattern | binding patterns to D |
| PS-S3-10 | TS-D7 | 2 members losing decorators across a comment | decorators bind across comments |
