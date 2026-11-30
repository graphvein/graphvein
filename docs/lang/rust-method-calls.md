# Rust method calls: claim contract

Status: contract of task T099 (2026-11-29, `extractors-65`, ADR 0102), with
the review fixes of task T109 and its Revisions 1 to 8 (same unreleased version). Census and oracle choice: the
T099 task record (internal). Rows are kept 1:1 with `methodRows` in
`internal/lang/rust/methodcalls.go` by `TestRustMethodCallContract`, which
also checks that the fixture `testdata/fixtures/rust-method-calls` reaches
every row and the default branch D and that no branch reports an id outside
the table. `TestRustMethodCallOracle` (opt-in) compares every call edge with
rust-analyzer's resolution (`scripts/oracle/rust_methods`). Rows change only
through a later task with a version bump.

Scope: method-call expressions `recv.m(..)` and `recv.m::<..>(..)` in Rust
files that produce no `calls` edge through the existing resolution (rows
RM-E1, RM-E2, unchanged). A claim is one `calls` edge from the enclosing
function or method to the in-repository method the call resolves to. The
contract is additive: no existing edge changes.

Lookup order (Rust reference, "Method call expressions"; rustc's method
probe): for each candidate receiver type `R`, `&R`, `&mut R`, then the same
after each deref step, inherent methods whose `self` type matches come
before methods of the traits in scope; an inherent method not accessible
from the call site is skipped. A claim needs a receiver type that the
declared syntax states (rows RM-T*) and a lookup that cannot reach a trait
method (rows RM-1, RM-2).

## Existing rows (unchanged)

| id | form | claim |
|---|---|---|
| RM-E1 | `self.m(..)` in an impl or trait body | the path `Type::m` from the enclosing impl's self type, resolved by the path resolver (inherent method, else the single trait method); unchanged |
| RM-E2 | path calls `Type::m(..)`, `Self::m(..)`, `module::f(..)`, `f(..)` | the path resolver (docs/lang/rust-resolution.md); unchanged |

## Receiver types

A receiver type is a pair (`T`, form) with `T` an in-repository `struct`,
`enum` or `union` node that the type path resolves to with the path
resolver at the position where the path is written, and form one of owned
`T`, `&T`, `&mut T` (lifetimes ignored, generic arguments ignored: the
lookup below counts every inherent impl of `T`).

| id | receiver expression | type |
|---|---|---|
| RM-T1 | `self` in a method of an impl `impl<..> P<..>` or `impl<..> Trait for P<..>` (not a trait body) whose self parameter is `self`, `mut self`, `&self`, `&mut self` (any lifetime) | `P` owned, owned, `&P`, `&mut P` |
| RM-T2 | a name bound by a parameter `name: P`, `&P`, `&mut P` of the enclosing `fn` (plain identifier pattern, `mut` allowed) | `P` in that form |
| RM-T3 | a name bound by `let name: P = ..` / `&P` / `&mut P` (plain identifier pattern, `mut` allowed), used after the `let` statement inside its block | `P` in that form |
| RM-T4 | a name bound by `let name = e` (plain identifier pattern, no type, no `else`), used after the `let` inside its block, `e` an expression of rows RM-T5..RM-T8 (not another name: `let y = x` is D) | the type of `e` |
| RM-T5 | a struct literal `P { .. }` | `P` owned |
| RM-T6 | a path call `p(..)` (`p` a path of one or more segments, such as `f`, `Type::new` or `crate_name::Type::new`; a one-segment `p` must not be a name bound locally) whose existing resolution (RM-E2) is one in-repository function or method with a declared return type `P`, `&P`, `&mut P`, or `Self` in an impl of `P`, not `async` and carrying only built-in attributes | that type |
| RM-T7 | a method call claimed by RM-1 or RM-2 whose method has a declared return type as in RM-T6 | that type |
| RM-T8 | a field access `e.f` with `e` of a known type `T` (any form; auto-deref of the base), `T` a struct with a named field `f` of declared type `P`, `&P`, `&mut P`, the field accessible from the call by RM-1's rule (`pub`; `pub(crate)` from the same crate; private or other restricted visibility only from the struct's module or a module inside it): an inaccessible field falls through, by auto-deref, to a `Deref` target's field, which no row reads | `P` in that form |

Conditions on every row: a name is typed only when the enclosing function
(its parameters and body, closures included, nested `fn` items excluded)
binds it exactly once, where every identifier of a pattern (parameters,
`let`, `match` arms, `if let`, `while let`, `for`, closure parameters) is a
binding, the shorthand field patterns `S { x }`, `S { ref x }` and
`S { mut x }` included, and every identifier in the token tree of a macro
invocation in the function that is no standard-library macro (`stdMacros`:
a closed list of the standard library's macros that declare no item and
bind no name, written bare or under `std::`, `core::` or `alloc::`) counts
as one more binding (`tokio::pin!(x)` expands to `let x = ..`); a type path
resolves only when the path resolver and import resolution (`ResolveImport`)
name the same declaration and, in a module with an item-level macro
invocation that is no `stdMacros` macro, no segment of the path is supplied
by that module's glob imports (the macro may declare an item that shadows
the glob); `P` must not name a generic parameter of the enclosing `fn`,
impl, trait (a trait's and its methods' type parameters, in default bodies
and declared return types) or struct, nor `Self` outside an impl of a type
path; the function containing the call declares no item in its body (a
block item could shadow the type path), where a macro invocation in
statement position that is no `stdMacros` macro counts as an item (it can
declare `struct A`).

## Macros and attributes (T109 Revision 1)

A macro invocation the conditions above count (a name in its token tree,
a statement macro) does not refuse the claim when it is a **reviewed
external macro**: its crate and name are in the table below, and

1. it resolves to that crate: a path `c::m` or `::c::m` whose first segment
   import resolution reads as the dependency `c` of the file's package
   (`ResolveImport`: declared dependencies, dev-dependencies included, not
   a scanned module or item); or a bare `m` that every `use` of the file
   binding `m` imports as `c::m` (at least one); or a bare `m` with no
   `use` of the file binding it, `#[macro_use] extern crate c;` in the
   crate root, and no glob import in the file other than of a table crate
   or `std`/`core`/`alloc` (a glob's names shadow the `macro_use`
   prelude; an explicit `use` shadows a glob, so it needs no such check);
2. no file of the crate defines a `macro_rules!` named `m` (textual
   scope shadows path-based scope);
3. every version of `c` in the package's `Cargo.lock` (the nearest one at
   or above the package directory) is a version read; no lockfile, or a
   version outside the range, is not exempt.

The table lists what was read (the definitions at those versions,
`macro_rules!` only, read, never built or run): each one puts no item in
the caller's block (items of its own nested block are fine) and puts no
caller-supplied identifier in a pattern or binding position.

| crate | versions read | macros | reason |
|---|---|---|---|
| `log` | 0.4.34, 0.4.35 | `log` `error` `warn` `info` `debug` `trace` `log_enabled` | expand to a block `{ let lvl = ..; if .. { .. } }`; caller tokens are format arguments, key names (stringified) and value expressions |
| `tracing` | 0.1.44 | `event` `error` `warn` `info` `debug` `trace` | every arm is `$crate::event!(..)` or a block holding the callsite `static`, a `use` and hygienic `let`s; field names are stringified, values are expressions |
| `serde_json` | 1.0.154 | `json` | an expression (`Value::..`); objects build in a nested block with a hygienic `let mut object`; keys and values are expressions |
| `anyhow` | 1.0.104 | `anyhow` `bail` | an expression (`Error::msg(..)`, a block with a nested `use` and hygienic `let error`/`match`) or `return Err(..)` |
| `insta` | 1.49.0 | `assert_snapshot` `assert_debug_snapshot` `assert_compact_debug_snapshot` `assert_json_snapshot` `assert_display_snapshot` | a call expression, or a block with a hygienic `let transform` closure; nested helper blocks hold their own `fn`/`const` items; caller tokens are expressions and redaction selectors |
| `claims` | 0.8.0 | `assert_ok` `assert_err` `assert_some` `assert_none` `assert_some_eq` `assert_ok_eq` `assert_gt` | a `match` on the caller's expression with hygienic arm bindings (`t`, `e`, `none`, `some`, `left_val`) |

Not listed (read and refused, or not read): `anyhow::ensure` (a parser of
800 lines, not read), `insta::allow_duplicates`, `with_settings` and
`glob` (they place the caller's statements in a closure body), proc macros
(function-like macros of `-macros` crates: their output is not readable
from a definition), every other crate.

**Listed derives:** `serde`'s `Serialize` and `Deserialize`
(`serde_derive` 1.0.229, read: the output is one `const _: () = { .. };`
holding the trait impl, and with `#[serde(remote = ..)]` inherent
associated functions without a self parameter), resolved as in 1 (path
under `serde` or `serde_derive`, or a bare name every `use` of the file
imports from one of them) and versioned as in 3 (`serde_derive`). They
count as standard derives for RM-2, with the method names `serialize`,
`deserialize` and `deserialize_in_place` refused as trait method names,
and their helper attribute `serde` is no macro.

**Attribute and derive macros.** An attribute outside `safeAttributes`
(and not `serde` on an item with a listed derive) or a derive outside the
standard and listed derives is a macro that may emit or rewrite items
(probed with rustc 1.97 with a proc-macro crate of the fixture: an
attribute macro on a function and a derive on a struct each emit a trait
with a blanket impl that preempts autoref; an attribute macro on a struct
changes a field's type; an attribute macro on a function binds a
parameter name again):

- on an item at module level: the module counts as one with an item macro
  (RM-2 refused in it, glob-supplied type path segments refused), unless
  it is a reviewed attribute macro below that emits only the function;
- an attribute (not a derive) on a struct, enum or union: no typing step
  (RM-T1..RM-T8) yields that type. A derive cannot change the item it is
  on, it only emits new items (T109 Revision 2), so a derive does not
  refuse typing through its type nor its fields; what it emits can add a
  trait and impls (RM-2: the module rule above) or shadow a glob-imported
  name (the glob rule above). Probed with rustc 1.97: a derive emitting a
  trait with a same-named `&self` method and a blanket impl leaves the
  inherent method first, by-reference and autoref calls alike; a derive
  emitting `struct Z` shadows a glob-imported `Z`;
- on the function or method containing the call: the call claims nothing
  (the macro may rewrite the body), unless every such attribute is a
  reviewed attribute macro below; on its impl: the call claims nothing;
- on a trait, or a trait whose body holds a macro invocation outside
  `stdMacros`: RM-2 is refused in every crate holding the trait's file
  and in every file with a `use` that import resolution reads into such a
  crate (the trait's method names are not known, and a trait is in scope
  only in its crate or through a `use`; a glob import already refuses
  RM-2). Probed with rustc 1.97: a macro in a trait body declares a
  by-value method of a blanket-implemented trait;
- on a trait impl: the implementing type counts as implementing a trait
  outside the scanned code (RM-2).

**Reviewed attribute macros (T109 Revision 2).** An attribute macro on the
function containing the call does not refuse the claim when its path
resolves, as in rule 1 (a path whose first segment is the dependency, or a
bare name every `use` of the file imports from it), to a crate and name of
the table, every version of the defining crate in the package's
`Cargo.lock` is a version read (rule 3), and its condition holds. The
source read (proc-macro crates, read, never built or run) shows that the
function's signature is emitted unchanged, its statements end up verbatim
inside a nested block, `async` block or closure of the output, no
parameter or `self` is renamed or bound again before the body's uses, and
no item is emitted into the body's scope.

| crate | defining crate | versions read | attributes | condition | emits only the function | reason |
|---|---|---|---|---|---|---|
| `tokio` | `tokio-macros` | 2.7.2 | `test` `main` | no `crate` argument | yes | the body becomes `let body = async { .. };` before the runtime block, the signature loses only `async`; `crate = ..` names the path of a `pin!` macro invoked in the function's scope |
| `tracing` | `tracing-attributes` | 0.1.31 | `instrument` | the body names no identifier starting `__tracing_` | yes | the body is `{ #block }` inside a block, closure or `async move` block after `let __tracing_attr_span`, `__tracing_attr_guard` or `__tracing_instrument_future`; the `_self` renaming applies only to field expressions of the arguments and to an inner `async fn` item (a body item, refused anyway) |
| `utoipa` | `utoipa-gen` | 6.0.1 | `path` | none | no: also a `struct __path_<fn>` and impls of utoipa's traits | the function is emitted as parsed |

clap's derives (`clap_derive`) were not read: a derive outside the listed
ones keeps the module rule and the glob rule, and no longer refuses typing.

**Scopes, shadowing and lockfiles (T109 Revision 3).**

- An attribute outside `safeAttributes` on an inline `mod` refuses as an
  impl attribute does: no call inside the module claims anything, its
  functions and methods are no resolution targets nor return type
  sources, its types yield no typing step, and the module counts as one
  with an item macro.
- An attribute outside `safeAttributes` on a trait (`#[async_trait]`
  included): calls in its default method bodies claim nothing.
- `#[test]` and the standard derive names (`Clone`, `Copy`, `Debug`,
  `Default`, `PartialEq`, `Eq`, `PartialOrd`, `Ord`, `Hash`) are the
  built-in ones only when no `use` of a scope enclosing the item binds
  the name, no glob import of such a scope could supply it (a glob of a
  scanned module that binds the name, or of any crate other than
  `std`/`core`/`alloc`), and no `#[macro_use] extern crate` of the crate
  root could export it (every such crate is `std`/`core`/`alloc` or a
  table crate whose read exports, listed below, lack the name).
  Otherwise `#[test]` is an attribute macro and the derive an unlisted
  derive. `derive` itself is such a name (T109 Revision 4): where it may
  name another attribute (`use pm2::derive;`, or a `#[macro_use]` crate
  exporting it), a `#[derive(..)]` is an attribute macro on its item,
  which refuses as above (its type yields no typing step, its module
  counts as one with an item macro).
- The tool attribute prefixes `rustfmt::` and `clippy::` are built-in only
  when the prefix names nothing at the item (T109 Revision 4: path
  resolution finds no item, module, import, glob-supplied name or
  extern crate called `rustfmt` or `clippy` there; `mod rustfmt { pub use
  pm2::skip; }` makes `#[rustfmt::skip]` an attribute macro). Otherwise
  the attribute is an attribute macro. An item carrying such an attribute
  is never a resolution target nor a return type source either way.
- The glob rule follows imports: a type path segment is refused when,
  following its explicit imports and glob imports to the module that
  declares the name, a module on the way has an item macro and supplies
  the name only through a glob import (`use super::Foo` or `use super::*`
  in a child of such a module). The first segment of a followed `use`
  path that only the extern prelude supplies is not refused: a
  macro-expanded item of that name makes the `use` ambiguous (E0659),
  while in a type path outside `use` it shadows the crate silently (both
  probed with rustc 1.97).
- A bare macro or attribute name is resolved through `use` declarations
  of the scopes enclosing the invocation only (a block's `use` counts
  inside its block). The `#[macro_use]` form also needs every other
  `#[macro_use] extern crate` of the crate root to be `std`/`core`/`alloc`
  or a table crate whose read exports lack the name, and a glob of a table
  crate in the file passes the version check of that crate.
- The lockfile is the one cargo uses: the `Cargo.lock` next to the nearest
  manifest at or above the package directory that has a `[workspace]`
  table, else the package's own. Cargo's workspace search is modelled
  only where it cannot differ (T109 Revision 4): there is no lockfile
  when a manifest on the way up (the package's own included) cannot be
  read (a top-level dotted `workspace.members = ..` key, for example),
  when the package's manifest has a `package.workspace` key, or when a
  workspace on the way lists the package's directory under `exclude`
  (cargo then continues to an outer root, and an explicit `members`
  entry overrides `exclude`; neither is read); an `exclude` value this
  reader does not read gives none either. A workspace whose `exclude`
  does not hold the package is used as before.
- What cargo compiles can differ from the lockfile (T109 Revision 5), so
  there is no lockfile-based exemption for a crate when a cargo
  configuration file (`.cargo/config` or `.cargo/config.toml`) in a
  directory from the package up to the indexed root sets `paths`, a
  `[patch]` table or a `[source]` table (read whole with the TOML reader,
  row CA-28),
  or when a manifest on the way up (the package's own and the workspace
  root's included) has a `[replace]` entry, a `[patch]` entry whose name,
  or `package` value, is a package of the checked closure, or an entry
  this reader cannot read. The checked closure (T109 Revision 9, row
  CA-29; before, the chain only: the dependency or the crate defining its
  macros) is every package the lockfile reaches from the chain's crates
  through `dependencies`, the proc macro's own `proc-macro2`, `quote` and
  `syn` included, since they decide what it emits; each must be a
  crates.io package without `replace`, and an entry the lock does not
  resolve refuses. Cargo applies a patch or replacement by package name
  (cargo reference, "Overriding Dependencies"); other entries do not
  change the closure.
- When the walk up reaches the indexed root without a `[workspace]`
  manifest, a manifest above the indexed folder may own the package: the
  lockfile exemptions are refused unless the indexed root is a
  repository root (it holds `.git`). Directories above a repository are
  the environment and out of scope. The locked package is the entry the package's
  own lock entry depends on (by name, and by version when the entry
  names one), its source the crates.io registry; for a crate that
  re-exports another crate's macros (tokio from tokio-macros, tracing's
  `instrument` from tracing-attributes, utoipa from utoipa-gen, serde
  from serde_derive), the defining crate's entry is the one that entry
  depends on. The resolved crate is the dependency's package name, so a
  `package = ".."` rename names the crate it renames. A trait impl of a
  type refused for its attribute macro marks that type (by identity) as
  implementing a trait outside the scanned code, not every type of its
  name.

Read exports of the table crates (every `#[macro_export]` macro and
macro re-export at the versions read): `log` (`log` `error` `warn` `info`
`debug` `trace` `log_enabled` `as_debug` `as_display` `as_error`
`as_serde` `as_sval` and `__log*` helpers), `tracing` (the event, span and
`enabled` macros, `instrument`, `callsite`, `callsite2`, `fieldset`,
`valueset`, `valueset_all`, `level_enabled`, `level_to_log`,
`if_log_enabled`, `record_all` and `__tracing*` helpers), `serde_json`
(`json` and `json_*` helpers), `anyhow` (`anyhow` `bail` `ensure`
`format_err` and `__*` helpers), `insta` (the `assert_*snapshot` macros,
`allow_duplicates`, `with_settings`, `glob`, `elog` and `_*` helpers),
`claims` (the `assert_*` and `debug_assert_*` macros). None exports `test`
or a standard derive name.

**Lockfile audit (T109 Revision 6).** Every mechanism the Cargo reference
(cargo 1.97 book, read offline from the `rust-docs` component: "Overriding
Dependencies", "Configuration", "Source Replacement", "Specifying
Dependencies", "Workspaces", "Dependency Resolution", "Cargo.toml vs
Cargo.lock", "Package ID Specifications", "Environment Variables") gives
by which the package compiled for a dependency can differ from the
crates.io entry the lockfile names, and what the lockfile exemptions do
about it. Handled means the rule reads it; refused means the exemption is
refused when it is present; environment means it lies outside the
repository and is out of scope.

| id | mechanism (reference) | treatment |
|---|---|---|
| CA-1 | dependency `path` (Specifying Dependencies) | handled: import resolution reads a path dependency as the scanned crate, never a table crate |
| CA-2 | dependency `git` (Specifying Dependencies) | handled: the locked source is not crates.io |
| CA-3 | dependency `registry` / alternative registries (Specifying Dependencies) | handled: the locked source is not crates.io |
| CA-4 | `package = ".."` rename (Specifying Dependencies) | handled: the resolved crate is the dependency's package name |
| CA-5 | `workspace = true` inheritance (Specifying Dependencies) | handled: read from the workspace root's `[workspace.dependencies]` |
| CA-6 | target-specific and dev dependencies, several versions of one crate (Specifying Dependencies, Resolver) | handled: the locked package is the one the package's own lock entry names (by version when several are locked) |
| CA-7 | version requirement not met by the locked version: cargo ignores that lock entry and resolves anew, and unifies the requirements of every dependency table of the package (Dependency Resolution, "Lock file") | refused: every requirement of the dependency in the package's manifest (`[dependencies]`, `[dev-dependencies]`, `[build-dependencies]` and their `[target.<cfg>]` forms, inherited `workspace = true` entries) must be read (caret, tilde, wildcard, comparison, comma lists; no pre-release) and met by the locked version |
| CA-8 | features and cfg (Features) | handled: the macro definitions were read in every cfg variant at the versions read |
| CA-9 | the dependency's build script, and the environment cargo gives it, which `[env]` in a cargo configuration extends (Build Scripts; Configuration, `[env]`; Environment Variables: "Environment variables Cargo reads", "... Cargo sets for build scripts") | handled when no configuration on the walk sets `[env]`: the build script is part of the crate version read. With `[env]` (T109 Revision 8), refused when (a) a crate of the chain has a build script that was not read (`tokio`, `utoipa`); or (b) `[env]` sets a name a read build script of the chain reads: `anyhow` 1.0.104 reads `RUSTC`, `RUSTC_BOOTSTRAP`, `RUSTC_STAGE`, `RUSTC_WRAPPER`, `RUSTC_WORKSPACE_WRAPPER`, `TARGET`, `OUT_DIR`, `CARGO_ENCODED_RUSTFLAGS`; `serde_json` 1.0.154 reads `CARGO_CFG_TARGET_ARCH`, `CARGO_CFG_TARGET_POINTER_WIDTH`; `serde` 1.0.229 reads `RUSTC`, `OUT_DIR`, `CARGO_PKG_VERSION_PATCH`; or (c) `[env]` sets a name cargo or rustc read when a build script runs or probes rustc: any name starting `RUSTC`, `RUSTFLAGS`, `CARGO`, `RUST_` or `DYLD_`, and `RUSTDOCFLAGS`, `TARGET`, `HOST`, `PATH`, `LD_LIBRARY_PATH`, `LD_PRELOAD`, `LD_AUDIT` (T109 Revision 9: the dynamic loader reads them when the build script or rustc starts), `LIB`, `LIBRARY_PATH`, `TMPDIR`; or (d) an `[env]` entry is not a string or a table of `value`, `force` and `relative` (those change the value, not the name). `log`, `tracing`, `tracing-attributes`, `insta`, `claims`, `serde_derive`, `tokio-macros` and `utoipa-gen` have no build script (`build = false`) |
| CA-10 | `[patch.<source>]` in a manifest (Overriding Dependencies) | refused when an entry is not a plain crate name, or it or its `package` value names a package of the checked closure (row CA-29; T109 Revision 9, before: a crate of the chain); on any manifest from the package to the indexed root (cargo reads only the workspace root's) |
| CA-11 | `[replace]` in a manifest, package ID spec keys (Overriding Dependencies, Package ID Specifications) | refused: any entry |
| CA-12 | a lock entry with `replace = ..` (Cargo.lock) | refused: on any package of the checked closure (row CA-29; T109 Revision 9, before: of the chain) |
| CA-13 | lock entry source and checksum (Cargo.lock) | handled: the crates.io source names immutable published contents; every package of the checked closure (row CA-29) must have it, any other source (`git`, another registry, none for a path package) refuses |
| CA-14 | `paths` overrides in a cargo configuration (Overriding Dependencies) | refused |
| CA-15 | `[patch]` in a cargo configuration (Configuration, `[patch]`) | refused: any entry |
| CA-16 | `[source]` replacement: vendored directories, local registries, mirrors (Source Replacement) | refused |
| CA-17 | `include` of other configuration files (Configuration, `include`) | refused |
| CA-18 | `build.rustc`, `build.rustc-wrapper`, `build.rustc-workspace-wrapper` (Configuration) | refused: another compiler or wrapper |
| CA-19 | `rustflags` with `--extern`, `-L` or `--sysroot` (Configuration, `build.rustflags`, `target.<triple>.rustflags`) | refused: a flag can name another crate file |
| CA-20 | `[unstable]` (Configuration, Unstable Features) | refused |
| CA-21 | `[registries]`, `[net]`, `[http]`, `[alias]`, `[target.<triple>.<links>]`, other keys (Configuration) | handled: they change neither which package nor which source is compiled for a crates.io dependency |
| CA-22 | where the configuration files are: the current directory and its parents (Configuration, "Hierarchical structure") | handled: every `.cargo/config` and `.cargo/config.toml` from the package up to the indexed root, read from disk whatever the repository's ignore rules (read for this check only) |
| CA-23 | configuration in directories above the indexed root and in `$CARGO_HOME` (Configuration) | environment |
| CA-24 | `--config` and other command-line options (Configuration, "Command-line overrides") | environment |
| CA-25 | `CARGO_*` environment variables for configuration keys, `RUSTFLAGS`, `RUSTC`, `RUSTC_WRAPPER` (Environment Variables) | environment |
| CA-26 | workspace root search (Workspaces) | handled and refused as above: the nearest `[workspace]`; refused for an unread manifest, `exclude`, `package.workspace`, or no workspace below a root that is not a repository root (a `.git` directory; a `.git` file, such as a submodule's, refuses) |
| CA-27 | the lockfile not used: `cargo update`, a lockfile created anew (Dependency Resolution, "Dependency updates") | environment: the indexed lockfile is the one committed |
| CA-28 | how a manifest or configuration is read (TOML 1.0: bare, quoted and literal keys, escapes, white space around dots, dotted keys, inline tables, a byte order mark) | refused unless read whole: every manifest and every `.cargo/config` and `.cargo/config.toml` on the walk is read with the TOML reader of `internal/extract/cargotoml`; a construct it does not read, or a manifest whose `[workspace]`, `exclude` or `package.workspace` it reads differently from the manifest reader, refuses the lockfile exemptions (never a partial read) |
| CA-29 | the dependencies of a checked crate: a proc macro's own dependencies (`proc-macro2`, `quote`, `syn`, `unicode-ident`) decide what it emits, a library's decide what its macros expand to (Cargo.lock `dependencies`; Overriding Dependencies) | refused unless closed (T109 Revision 9): the checked closure of a chain is every package reachable through the lockfile's `dependencies` entries from the lock entries of the chain's crates, transitively, each entry matched by name, and by version and source when the entry writes them; an entry that matches no package or several refuses. Every package of the closure must have the crates.io source (row CA-13), no `replace` (row CA-12), and no name that a `[patch]` key or `package` value on the walk names (row CA-10). Stated assumption: the versions of closure packages other than the chain's crates are not pinned; any published crates.io version is accepted, as for the crates.io contents in row CA-13. `[env]` (row CA-9) is checked for the chain's crates only `[env]` (row CA-9) is checked on the chain's crates only, not the closure: an independent review (2026-11-30) read the build scripts of the closure packages locked by the measured corpora (132 packages, 22 with build scripts) and found four variables outside CA-9 (c)'s names, each unable to change what a listed macro emits or which items exist: `LIBC_CI`, `LIBC_BUILD_VERBOSE` and `WIND_RELEASE_ID` (libc: FreeBSD/VxWorks cfgs, warnings, verbosity of libc's own items) and `OPT_LEVEL` (zmij: its internal float-formatting implementation); `cc`'s `CC`/`CFLAGS`/`AR` change native code only. Re-check this list when closure versions move. |

Rows CA-1 to CA-29 are 29 rows, 4 of them environment (CA-23 to CA-25,
CA-27).

## Lookup rows

| id | receiver and method | claim |
|---|---|---|
| RM-1 | receiver of type `T`, `&T` or `&mut T`; `T` has exactly one inherent method named `m` in the scanned code (all impls, all cfg alternatives), its self parameter takes exactly that form (`self`/`mut self`, `&self`, `&mut self`), and it is accessible from the call (`pub`; `pub(crate)` from the same crate; private or other restricted visibility only from the impl's module or a module inside it); its impl applies to every instantiation of `T` (the self type's type and const arguments are the impl's own type and const parameters, each once, lifetime arguments not read; its type parameters carry no bound other than `?Sized`; it has no where-clause: `impl G<u8>`, `impl<T: Copy> H<T>` and `impl<T> H<T> where T: Copy` are refused, rustc skips them for other instantiations and a trait method is found instead); no inherent method of that name in an impl whose self type does not resolve, and no inherent impl written on a type alias that resolves to `T` (`type GU8 = G<u8>; impl GU8`: such impls are keyed by the type they resolve to, and `T` is refused for every method), and neither the method nor its impl carries an attribute outside the built-in list (`safeAttributes`: an attribute macro may rewrite it) | `calls` edge to that method |
| RM-2 | owned receiver `T`; exactly one inherent method named `m` of `T`, accessible, in an impl that applies to every instantiation, with no impl on an alias of `T` and no attribute outside `safeAttributes`, all as in RM-1, with self parameter `&self` or `&mut self` (autoref); and no trait can supply a by-value `m` first: `m` is no method name of a trait declared in the scanned code nor of a trait of the Rust standard library (`stdTraitMethods`, generated from rust-src 1.97.0), every trait `T` implements in the scanned code (`impl` blocks and `#[derive]`s; the derives `Clone Copy Debug Default PartialEq Eq PartialOrd Ord Hash` are the standard library's) is declared in the scanned code or is a standard-library trait, and no trait impl names a self type of `T`'s name that does not resolve, and every `use` leaf of the call's file (blocks included) resolves, in import resolution, to the scanned code or a standard-library crate (`std`, `core`, `alloc`), with no glob other than of a standard-library path (a glob of a scanned module also brings its imports) and no `_` import outside the standard library: an external crate's blanket trait such as `tracing::Instrument` could otherwise be in scope; and the call's module has no item-level macro invocation that is no `stdMacros` macro (it can declare a trait with a blanket impl whose method names the scan never sees) | `calls` edge to that method |

## Default branch D

Every other method call claims nothing and stays an unresolved call site,
as before, among them: receivers whose type the RM-T rows do not state
(chained calls through an unresolved callee or an undeclared, generic,
`impl Trait`, `Option`/`Result`/container return type; pattern bindings of
`match`, `if let`, `while let`, `for`, closures, destructuring `let`;
rebound or shadowed names; `?`, `.await`, macros, names mentioned in a non-standard macro's token tree, indexing, literals,
parenthesized and dereferenced expressions; types from external crates,
type aliases, generic parameters, `dyn` and `impl Trait`, `Box`/`Rc`/`Arc`
and every other deref step); lookups with no or several inherent methods
of the name, a self parameter of another form (`self: Box<Self>`, `&mut T`
receivers of `&self` methods, `&T` receivers of `&mut self` or by-value
methods), an inaccessible method or field, an impl for one instantiation or under a bound, an impl on an alias of the type, or an RM-2 refusal; trait methods
(never claimed by these rows); calls in functions with block items or with statement macros that are no reviewed external macros, and calls in functions carrying an attribute macro that is no reviewed attribute macro, or in impls carrying an attribute macro.
