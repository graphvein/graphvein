# ADR 0102 - Rust method calls by receiver type

**Status:** Accepted (delegated review, 2026-11-30)
**Date:** 2026-11-29

## Context

Rust calls are bound by name only (docs/lang/rust-resolution.md): path
calls `Type::m(..)` and `self.m(..)` (as `Type::m`) resolve, every other
method call `recv.m(..)` stays an unresolved call site. On pdfcraft that
leaves most of the 263k method-call sites unresolved (task T055 row 25:
about 12% of call sites resolve). Calls had no claim contract (ADR 0071
kept them Best effort). Task T099 asks for method calls resolved by the
receiver's type, precision first and additive.

## Options considered

1. Name-only binding of `.m()` to a unique method name in the repository:
   rejected, guesses (traits, std methods, shadowing).
2. Full type inference: rejected, it is rust-analyzer's job and needs the
   dependencies' types.
3. **Declared-type receivers with rustc's probe order** (chosen): type a
   receiver only from declared syntax (self, parameters, annotated lets,
   struct literals, declared return and field types) and claim a call only
   where rustc's method probe cannot reach a trait method first.

Oracle options: rustc THIR needs real dependency crates (building them runs
build scripts and proc macros); rust-analyzer's `scip` on a Cargo workspace
runs `cargo check` with build scripts and proc macros. Chosen: rust-analyzer
1.97.0 (rustup component) on a generated `rust-project.json` (from `cargo
metadata --locked`, without build scripts or proc-macro dylibs), so it only
reads sources (traced with strace).

## Decision

- Claim contract `docs/lang/rust-method-calls.md`, rows RM-T1..RM-T8
  (receiver typing), RM-1 (exact receiver: the inherent method's self
  parameter takes the receiver as it is, so the first probe step finds it
  and inherent methods precede trait methods) and RM-2 (autoref of an
  owned receiver, only when no trait of the scanned code, the standard
  library, a non-standard derive or trait impl of the type, or an
  external-crate import of the file can supply a by-value method of the
  name), default branch D. Existing rows RM-E1/RM-E2 unchanged.
- Extraction caches syntax only (`facts.RustFacts.Methods`, a parse-time
  cache change in extractors-65); link time resolves every type path with
  both the path resolver and import resolution (they must agree), and only
  for call sites without an existing edge (additive).
- Opt-in oracle `TestRustMethodCallOracle` with
  `scripts/oracle/rust_methods`; any RM-1/RM-2 disagreement is a precision
  stop.

## Consequences

New `calls` edges on Rust corpora; `unresolved_calls` counts fall
accordingly. No existing edge changes. The standard-library trait method
list (`stdtraits.go`) is pinned to rust-src 1.97.0 and regenerated with
`scripts/oracle/rust_methods/std_traits.py`.

## Known gaps

- Chained calls through external or generic return types, pattern
  bindings, rebound names, `Box`/`Rc`/`Arc` deref steps, `&mut T`
  receivers of `&self` methods and trait methods stay unresolved.
- RM-2 is name-conservative and refuses whole files that import external
  crates; trait dispatch is not modelled.
- rust-analyzer is a reimplementation of rustc's lookup and indexes one cfg
  configuration; on pdfcraft it is run per batch of workspace packages
  (all of it needs about 13 GB).

## Revision 1 (T109, 2026-11-29)

An independent review of the rows found seven code shapes where they
claimed a confident wrong edge (each confirmed with rustc 1.97). The rows
now refuse them, in the same unreleased `extractors-65`; nothing new is
claimed:

- shorthand field patterns (`S { x }`, `S { ref x }`, `S { mut x }`) bind
  names;
- a name in the token tree of a macro outside the standard-library list
  (`stdMacros`) counts as rebound, and such a macro in statement position
  counts as a body item;
- a module with such a macro at item level claims no RM-2 edge (it may
  declare a trait with a blanket impl), and a type path segment that
  module supplies only through a glob import does not resolve;
- a trait's type parameters are generic parameters of its bodies and
  return types;
- an inherent impl for one instantiation, under a bound or with a
  where-clause is no target, and a type with an inherent impl on an alias
  of it is refused;
- RM-T8 reads a field only where it is accessible (a private field falls
  through to a `Deref` target's field).

Known gaps added: macros are not expanded, so a name in a macro's token
tree is refused even where the macro does not bind it; a `macro_rules!` of
a standard-library macro name in another file (`#[macro_use]`) is not seen;
attribute and derive macros at item level, and macro invocations in trait
bodies, can also declare traits or methods the scan never sees, and are
not read as item macros.

## Revision 2 (T109 Revision 1, 2026-11-29)

Revision 1's macro conditions cost most of the claims on test-heavy code
(crates.io: 1173 of 1716), all of them recall. They stay, with two changes:

- A **reviewed external macro** (log, tracing, serde_json, anyhow, insta,
  claims; the table of `docs/lang/rust-method-calls.md` names the
  versions read) does not refuse a claim when it resolves to that
  dependency (a path, an explicit `use`, or `#[macro_use] extern crate`),
  no `macro_rules!` of the crate has its name, and every locked version
  (`Cargo.lock`, now read by the module resolver) is a version read. serde's
  `Serialize` and `Deserialize` (serde_derive 1.0.229) are listed derives.
- **Attribute and derive macros** and macros in trait bodies, which can
  emit or rewrite items (probed with rustc 1.97 and a proc-macro crate of
  the fixture), now refuse: on a module item (as an item macro), on a
  type (no typing step yields it), on the enclosing function or impl (the
  call claims nothing), on a trait or in its body (RM-2 refused in its
  crate and in files importing from it), on a trait impl (the type counts
  as foreign for RM-2).

Known gaps added: only the macros and versions read are exempt; proc
macros, `ensure!`, googletest's `assert_that!` (brought by a glob import)
and every other macro still refuse.

## Revision 3 (T109 Revision 2, 2026-11-30)

- A derive cannot change the item it is on; it only emits new items. An
  unlisted derive therefore no longer refuses typing through its type or
  that type's fields. It keeps RM-2 refused in its module and the
  glob-supplied segment refusal there (rustc 1.97 probes: the inherent
  method stays first next to a derived same-named trait method; a derived
  `struct Z` shadows a glob-imported `Z`).
- **Reviewed attribute macros** on the enclosing function, read in their
  proc-macro source at the locked versions: tokio's `test` and `main`
  (tokio-macros 2.7.2, without a `crate` argument), tracing's
  `instrument` (tracing-attributes 0.1.31, the body naming no
  `__tracing_` identifier) and utoipa's `path` (utoipa-gen 6.0.1). They
  keep the signature and put the body's statements verbatim in a nested
  block. tokio's and tracing's emit only the function, so they no longer
  mark the module.

Known gaps: derive helper attributes of unread derives (clap's
`#[command]`) still count as attribute macros on the type; clap_derive was
not read.

## Revision 4 (T109 Revision 3, 2026-11-30)

A second review found shapes the macro rules still claimed: an attribute
macro on an inline module or a trait (it can rewrite the bodies inside),
`#[test]` and standard derive names that a `use` or a `#[macro_use]`
crate binds to another macro, a glob-supplied name reached through
`use super::Foo` or `use super::*`, a bare macro name whose `use` is in
another block, a second `#[macro_use]` crate exporting the same name, and
lockfile reads that did not follow cargo (a member's stray `Cargo.lock`,
non-crates.io sources, every version of a name instead of the one the
package depends on). Each is refused now; nothing new is claimed. The
module resolver keeps the read manifests by directory to find the
workspace root.

## Revision 5 (T109 Revision 4, 2026-11-30)

A third review confirmed four more shapes with rustc and an index:
`derive` itself named by `use` or a `#[macro_use]` crate (a
`#[derive(..)]` then runs another attribute macro), `rustfmt::` and
`clippy::` attributes resolving to a module of that name, a manifest on
the way up that the reader cannot read (cargo may take its workspace's
lockfile), and cargo's workspace search past an excluding workspace or
with a `members` entry overriding `exclude`. Each refuses now; cargo's
search is not modelled, so an excluded package, a `package.workspace` key
or an unread manifest on the way gives no lockfile.

## Revision 6 (T109 Revision 5, 2026-11-30)

A short re-check found two ways the lockfile still did not tell what cargo
compiles: a `.cargo/config[.toml]` that overrides or patches a crate
(`paths`, `[patch]`, `[source]`), or a manifest `[patch]`/`[replace]` of a
crate of the chain (with a lockfile not yet updated), and a package whose
workspace root lies above the indexed folder. Both refuse the lockfile
exemptions now; the indexer records whether the indexed root holds `.git`
(directories above a repository are the environment, out of scope).

## Revision 7 (T109 Revision 6, 2026-11-30)

Probing the lockfile surface had stopped converging, so the contract now
holds an audit of the Cargo reference (rows CA-1 to CA-27 of
`docs/lang/rust-method-calls.md`): every way the package cargo compiles
for a dependency can differ from the crates.io entry the lockfile names,
each handled, refused or environment (CA-23 to CA-25 and CA-27: cargo
configuration above the indexed root or in `$CARGO_HOME`, command-line
`--config`, environment variables, a lockfile not committed). The code
follows class rules: any `[replace]`, a lock `replace` field, a `[patch]`
key that is not a plain crate name differing from the checked crates, a
version requirement the locked version does not meet, cargo
configurations read from disk whatever the ignore rules, and only a `.git`
directory as a repository root.

## Revision 8 (T109 Revision 7, 2026-11-30)

The lockfile rules read every manifest and cargo configuration on the
walk whole with the TOML reader of `internal/extract/cargotoml` (row
CA-28; the reader gains TOML 1.0's `\b`, `\f`, `\u` and `\U` escapes); a
construct it does not read refuses. Requirements of every dependency table
count (CA-7), and `[env]` in a configuration refuses a chain with a crate
that has a build script or was not read (CA-9). Cost: pdfcraft's
`.cargo/config.toml` sets `[env]` (`AWS_LC_SYS_CFLAGS`), which removes 91
claims there that depend on `serde_json` or `serde`.

## Revision 9 (T109 Revision 8, 2026-11-30)

Row CA-9 narrowed: `[env]` in a cargo configuration refuses a chain only
when a crate of it has a build script that was not read, when it sets a
name a read build script of the chain reads (anyhow, serde_json and serde
list theirs in the row), or when it sets a name cargo or rustc read while
a build script runs or probes rustc (the prefixes `RUSTC`, `RUSTFLAGS`,
`CARGO`, `RUST_`, `DYLD_` and a fixed list of names). pdfcraft's
`AWS_LC_SYS_CFLAGS` is none of them, and its 91 claims are back.

## Revision 10 (T109 Revision 9, 2026-11-30)

The lockfile checks cover the locked dependency closure of every checked
chain (row CA-29), not only the chain: a proc macro's own dependencies
(`proc-macro2`, `quote`, `syn`, `unicode-ident`) decide what it emits, so a
`[patch]` of `proc-macro2` whose fork appends an item to every macro
output changes what a listed derive at the read version expands to
(rustc 1.97 confirmed on stand-ins). Every package reachable through the
lockfile's `dependencies` from the chain's lock entries must have the
crates.io source, no `replace`, and no name that a `[patch]` key or
`package` value on the walk names; an entry the lock does not resolve to
exactly one package refuses. The versions of closure packages outside the
chain are not pinned: any published crates.io version is accepted, a
stated assumption. `[env]` stays checked for the chain's crates only.
Row CA-9 (c) gains `LD_PRELOAD` and `LD_AUDIT`. Refusals only.

## Revision 11 (T113, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

clap's derives `Parser`, `Args`, `Subcommand` and `ValueEnum` are listed
derives, as serde's are, after reading clap_derive 4.5.28, 4.6.4, 4.6.7
and 4.6.9 (the versions the corpora lock and the newest) and the trait
declarations of clap_builder those versions pin. Each derive emits only
`#[automatically_derived]` impls of clap's traits for its type at module
level; helper attribute expressions end up in the impls' method bodies.
The listed derives become a table (defining crate, crates, versions read,
derives with their helper attributes, trait method names), kept 1:1 with
the code by a test. A helper attribute is inert only on an item carrying
a listed derive that declares it, so `#[command]` on an item without a
clap derive, a `Parser` that a `use` binds elsewhere, and an unread
clap_derive version still refuse. clap's trait method names (`command`,
`parse`, `from_str`, ...) are refused for RM-2. Additive: kftray gains 14
claims, no claim elsewhere changes. Link-time only; the extractor version
is unchanged.

## Revision 12 (T113 Revision 1, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

An independent review found two wrong facts, both also present for
serde's listed derive before T113; this revision corrects both for serde
and clap (a precision correction of existing serde behaviour).

- A derive helper counts only on the derived item. The extractor adds the
  attributes of enclosing inline modules to a type's attributes (T109
  Revision 3), and the helper test read them as helpers, so `#[command] mod m {
  #[derive(Parser)] struct Cli { .. } }` with an attribute macro named
  `command` typed `Cli` though the macro rewrites it (rustc 1.97 with real
  clap 4.6.9). An item inside an inline module carrying an attribute macro
  is now refused for typing and counts as an item macro, whatever the
  attribute's name. The cached syntax already keeps the origin (the
  module's body span among the module-level macro spans), so this is
  link-time only.
- A bare derive name imported from `clap` or `serde` names the derive only
  under the crate's derive feature (`#[cfg(feature = ..)] pub use ..`);
  without it the `use` binds the trait alone and the name may resolve to
  another derive through a glob. Rows DF-1 to DF-7 and DF-D of
  `docs/lang/rust-method-calls.md`, written from the Cargo reference,
  prove the feature on from the package's own manifest (a normal,
  non-optional `[dependencies]` entry, directly or through workspace
  inheritance, listing an enabling feature) and require the re-exporting
  crate's locked version to be one whose re-export was read (clap 4.5.28
  to 4.5.31, 4.6.4 to 4.6.7, 4.6.9, 4.6.10; serde 1.0.229). Everything else
  refuses. Paths through the crate and names from the defining crate need
  no proof.

Refusals only. On kftray, crates.io, localsend, hoppscotch and pdfcraft no
claim changes against T113; the extractor version is unchanged.

## Revision 13 (T113 Revision 2, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

An independent re-review found two more wrong facts in the derive feature
rows; this revision corrects both for serde and clap (the first is a
precision correction of serde behaviour that predates T113).

- Only a path naming the re-exporting crate directly needs no feature
  proof (row DF-2): two segments, the first the crate's extern name from
  the package's own dependencies, unshadowed (`clap::Parser`,
  `::serde::Serialize`). `#[derive(self::Parser)]` next to `use
  clap::Parser`, or a path through a local module re-exporting it, was
  taken as a path through the crate, but without the feature the module's
  `Parser` macro is whatever a glob supplies (rustc 1.97 with real clap
  4.6.9 and serde 1.0.229). Every other form now needs the feature proven
  on, and its resolution must end at the crate as a dependency of the
  file's own package: a re-export in another package names that package's
  dependency. Import resolution records, for an external crate, the
  package whose dependency table named it.
- A `workspace = true` dependency entry is read as cargo 1.97 reads it
  (rows DF-5, DF-8 and DF-9, rows CA-5 and CA-7; from the Cargo book's
  source and cargo's own reading in the `cargo` 0.98.0 and
  `cargo-util-schemas` 0.14.1 crates, checked with cargo 1.97): the crate,
  its source and its requirement come from the workspace entry alone; the
  member's `features` add to it, its `optional`, `default-features` and
  `public` are read as cargo reads them, and every other member key
  (`package`, `version`, `path`, `git`, `registry`, ...), which cargo
  ignores, refuses the derive feature proof and the requirement check. The
  manifest reader of import resolution no longer lets a member `git` key
  turn an inherited entry into a git dependency.

Refusals only; the extractor version is unchanged (link-time only).

## Revision 14 (T113 Revision 4, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

The rules resolved type paths, derive paths and macro names through the
cfg union that import resolution reads: every item, `use` and module
under any `#[cfg]`. An explicit `use` or an item shadows a glob import and
the prelude, so when it is configured out rustc takes another name, and
RM-1 claimed a method rustc does not call (rustc 1.97: a configured-out
`use` or struct next to a glob, a configured-out inherent method next to
a trait method of the name, a configured-out field next to another of the
name). This is a precision correction of behaviour that predates T113 for
the RM rows and serde's listed derive, named as such.

- Decision: one class rule (section "Configured code" of
  docs/lang/rust-method-calls.md, rows CF-1 to CF-10 and CF-D). The
  extractor marks the `use` declarations, items, `mod` items and inline
  module bodies, files, methods and impl blocks and `#[macro_use] extern
  crate` items carrying `#[cfg(..)]` or `#[cfg_attr(..)]` (cfg is never
  evaluated), and no longer records a configured function's return type
  or a configured named field. Every resolution these rules make a claim
  on (receiver types, return and field types, method candidates, trait
  impls, imports of RM-2, derive and macro paths and names) refuses at a
  step through such code, except a module that encloses the site, which
  exists whenever the site does (`#[cfg(test)] mod tests`). Checks that
  only refuse keep reading the cfg union. Import edges and the path
  resolver (RM-E1, RM-E2) are unchanged.
- Options considered: evaluating cfg against a chosen configuration
  (rejected: the build's features and target are not known, and a claim
  must hold in every build); refusing every claim in a file with any cfg
  (rejected: `#[cfg(test)]` modules are everywhere); the chosen rule
  refuses only steps that read configured code.
- Consequences: refusals of correct claims through feature-gated modules
  and imports (crates.io 123, localsend 16, pdfcraft 29 against main; no
  addition but T113's kftray 14). The cached Rust payload changes under
  the shared unreleased `extractors-66` (no further version).
- Known gap: the path resolver still reads the cfg union for `calls` edges
  of path calls (RM-E2): a path call to a configured-out function that
  shadows a glob keeps its edge (fixture `app19/src/r8.rs`).

## Revision 15 (T113 Revision 5, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

Revision 14 left the path resolver behind the existing rows RM-E1 and
RM-E2 on the cfg union: a path call to a configured-out function next to
a glob (or the prelude) kept its `calls` edge to the configured one,
which rustc does not call (fixture `app19/src/r8.rs`; rust-analyzer
disagreed). This is a precision correction of behaviour that predates
T113, named as such.

- Decision: the rows CF-1 to CF-10 of docs/lang/rust-method-calls.md
  apply to path calls. A path call claims its `calls` edge only when the
  resolution without configured code names the same function or method
  as the cfg union; otherwise it claims nothing and counts as an
  unresolved call. For `Type::m`, a candidate method carrying a cfg, or in
  an impl block or trait carrying one, refuses (row CF-6), as does an
  impl in a configured module that does not enclose the call (row CF-7);
  the extractor marks the methods of trait impls and traits under a cfg
  (`RustMethods.CfgMethods`, shared unreleased `extractors-66`, no further
  version). The audit of the path resolver's readers is in the doc;
  checks that only refuse keep the cfg union.
- Import edges keep the cfg union, unchanged: rows RS-I1 to RS-I3 state
  that a `use` leaf names a file in some cfg branch, and the union picks
  at each step the candidate of the highest precedence among all
  branches, so the edge holds in a build that configures in every step it
  read. Only cfg predicates that exclude each other along one path make
  an edge wrong in every build, and every build with the configured step
  then fails to compile; telling them apart needs cfg evaluation.
- Options considered: refusing every path call in a module with any cfg
  (rejected: `#[cfg(test)]` modules are everywhere); refusing import
  edges through configured code (rejected here: a change of rows RS-I1 to
  RS-I3 with their own version bump, and no wrong edge shown for code
  that compiles).
- Consequences: path-call edges through feature-gated items, imports and
  modules are refused (counts per corpus in the T113 task record,
  internal); a call inside a configured impl block to a method of the
  same block is refused too (no exception but the enclosing module).
- Known gap: the other consumers of the path resolver (route prefix
  constants, framework readers) keep the cfg union.

## Revision 16 (T113 Revision 6, 2026-12-02)

**Status:** Accepted (delegated review, 2026-12-04)

A re-review of Revisions 14 and 15 found confident wrong facts that the
rows' principle forbids but their wording did not catch: inner
`#![cfg]`/`#![cfg_attr]` attributes of function, impl and trait impl
bodies were not read; an import edge through a configured item named a
file that no build used, because a glob supplied the name when the item
was off; and, in behaviour that predates T113, a path call `Type::m` took
a private inherent method rustc skips, or a trait method whose trait is
not in scope, and a first path segment ignored an `extern crate .. as`
alias that replaces a dependency name. These are precision corrections,
named as such.

- Decision (resolution by candidates): a resolution step of a method
  call, a path call or an import edge is proven only when every candidate
  rustc could choose for the name, in any build where the site compiles,
  is accounted for and the claimed target wins in each. The candidates
  are listed, with the Rust Reference chapters and rustc 1.97 probes, in
  docs/lang/rust-method-calls.md ("Resolution by candidates"): configured
  items (outer and inner attributes, extern blocks included), globs and
  re-export chains, the extern prelude and `extern crate` aliases, the
  standard library prelude, traits in scope, blanket impls and
  visibility. A configured candidate with a fall-back refuses.
- Import edges: rows RS-I1 to RS-I3 gain one refusal,
  `configured_fallback`: a step through configured code that a candidate
  of lower precedence could replace claims nothing. A configured step
  with no such candidate keeps its edge (the build without it does not
  compile). This is a refusal inside the shared unreleased
  `extractors-66`; no further version bump. It supersedes the import-edge
  decision of Revision 15.
- Path calls (RM-E1, RM-E2): a first segment that an `extern crate .. as`
  item of the crate binds refuses (aliases are not followed); `Type::m`
  refuses when an inherent candidate is not proven accessible from the
  call (`pub(super)` read for path calls), and takes a single trait method only when its trait is proven in
  scope at the call (an item or `use` of the call's scopes, the enclosing
  impl of that trait, or the standard library prelude) and no scanned
  blanket impl of another trait declares a method of the name. The
  extractor records each trait impl method's trait path and the methods
  of blanket impls
  (`RustMethods.TraitPaths`, `RustMethods.Blanket`, same version;
  an inherent method's `pub(super)` is recorded as such).
- Import fall-backs count the preludes only for a lexical first segment,
  and never the leaf's own `use` declaration.
- Options considered: refusing every import edge through configured code
  (rejected: `#[cfg(unix)] mod imp;` alternatives and gated modules are
  common and compile only with the step on); following `extern crate`
  aliases (deferred: refusal is precision-safe); skipping inaccessible
  inherent candidates as rustc does (deferred: refusal is
  precision-safe).
- Consequences: fewer path-call and import edges on code with cfg-gated
  items next to globs, `extern crate` aliases, private associated
  functions next to trait impls, and trait methods called without the
  trait proven in scope (counts per corpus in the T113 task record,
  internal).
- Known gaps: `cfg_attr` expanding only to built-in attributes still
  counts as configured (an under-claim); the standard library prelude is
  read from fixed lists of rustc 1.97: the prelude traits that prove a
  trait in scope by edition (2015, 2021, and 2024 with `Future` and
  `IntoFuture`), and for the import fall-back check (refusal only) the
  names of the 2021 and 2024 preludes for every edition (wording
  corrected by Revision 17; neither list read `no_std` or
  `no_implicit_prelude` before Revision 17); trait aliases and
  renamed re-exports of a trait do not prove it in scope (under-claim).

## Revision 17 (T113 Revision 7, 2026-12-03)

**Status:** Accepted (delegated review, 2026-12-04)

A re-review of Revision 16 found eight confident wrong facts (K1 to K8,
the T113 task record (internal); rustc 1.97 probes). One (K1) came with
Revision 16; the other seven are behaviour of the released rows
(precision corrections, named as such). Each is a candidate of the
resolution-by-candidates rule that a reader did not account for; the
rule stands, and docs/lang/rust-method-calls.md ("Candidates the
Revision 6 readers missed") lists them with their references.

- Decision: a trait is in scope only through unconfigured items, `use`s
  and globs (K1); a derived standard or listed trait of the type that
  declares the name, an inherent impl the scan has no node for (on an
  alias, with an unresolved self type, emitted by an item macro of the
  type's crate or a statement macro of one of its blocks, written in a
  function body) and an inherent associated const or enum variant of the
  name are candidates of `Type::m` that refuse it (K1, K3, K4); a
  `no_std` crate or a `no_implicit_prelude` module proves no trait in
  scope through the prelude and refuses RM-2 (K2); a glob-supplied name
  in a module with an item macro, and a lexical path in a block with a
  statement macro, claim nothing (K5); a call's first segment through
  the extern prelude is the package's declared dependency, read as
  import edges read it (K7); RM-E1's `self.m()` claims only when the
  target takes the receiver in the enclosing method's form, other forms
  being left to RM-1 and RM-2 (an owned `self` calling an inherent
  `&self`/`&mut self` method under RM-2's conditions; K6);
  RM-2 refuses inside an impl of a trait outside the scanned code and
  the standard library (K8).
- Import edges: rows RS-I1 and RS-I2 gain the refusal `macro_glob` (K5);
  the fall-back check counts every lexical first segment as
  prelude-supplied under `no_std` or `no_implicit_prelude` (K2). A
  refusal inside the shared unreleased `extractors-66`, as Revision 16's
  `configured_fallback`; no further version bump.
- Extraction (same version): the crate root's `no_std`, the
  `no_implicit_prelude` of files and modules (directly or inside
  `cfg_attr`), the associated consts of inherent impls, the variants of
  enums, the self parameter of trait impl and trait methods, the self
  types of impls inside blocks, and the statement macros of every block
  with the block they are in.
- Options considered: following renamed dependencies to claim the
  compiler's target for K7 (the cfg union of the path resolver is shared
  with the framework readers; a disagreement refuses instead, which is
  precision-safe); counting only the type's own derives and its module's
  macros for K3 (rejected: inherent impls may be anywhere in the type's
  crate); exempting reviewed external macros from K5 and K3's statement
  macro clause (taken: their reviewed output declares no item in the
  caller's block, the reason they are exempt for the method rows).
- Consequences: fewer path-call edges in crates with item or statement
  macros next to trait candidates, renamed or undeclared dependencies,
  `self.m()` across self forms, and fewer import edges through globs in
  modules with item macros (counts per corpus in the T113 task record,
  internal).
- Known gaps: `no_std` and `no_implicit_prelude` refuse the prelude
  instead of reading the `core` prelude (an under-claim); a statement
  macro anywhere in a crate refuses every trait candidate of its types (an
  under-claim, as is any reviewed-macro version outside the table).
