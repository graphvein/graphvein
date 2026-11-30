# ADR 0102 - Rust method calls by receiver type

**Status:** Proposed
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
