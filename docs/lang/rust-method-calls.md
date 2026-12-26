# Rust method calls: claim contract

Status: contract of task T099 (2026-11-29, `extractors-65`, ADR 0102), with
the review fixes of task T109 and its Revisions 1 to 8 and clap's listed derives of task T113 with its Revisions 1 and 2 (same unreleased version); T113 Revision 4 adds the section "Configured code" under the shared unreleased `extractors-66`, and T113 Revision 5 applies it to the path calls of rows RM-E1 and RM-E2 (same version); T113 Revision 6 states the rule of resolution by candidates (section "Configured code") and adds inner attributes of function, impl, trait and extern block bodies, `extern crate` aliases, traits in scope, blanket impls and visibility to the path calls (`extractors-67`); T113 Revision 7 adds the candidates of review findings K1 to K8 (unconfigured traits in scope, derived traits, `no_std` and `no_implicit_prelude`, unseen inherent impls, associated consts and variants, macro-expanded items over globs, the dependency table of calls, the lookup order of `self.m()`, the enclosing impl's trait; same version). Census and oracle choice: the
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
| RM-E1 | `self.m(..)` in an impl or trait body | the path `Type::m` from the enclosing impl's self type, resolved by the path resolver (inherent method, else the single trait method); unchanged, except that a resolution step through configured code refuses (T113 Revision 5, section "Configured code"), and (T113 Revision 6, "Resolution by candidates") that the step `Type::m` refuses when an inherent candidate is not proven accessible from the call, and takes the single trait method only when its trait is proven in scope at the call and no scanned blanket impl (self type a type parameter of the impl) declares a method of the name; and (T113 Revision 7, "Candidates the Revision 6 readers missed") the step `Type::m` follows RM-E2's Revision 7 conditions, and RM-E1 claims only when the target's self parameter takes the receiver as the enclosing method's self parameter has it (`self`/`mut self`, `&self`, `&mut self`); any other `self.m()` is read by rows RM-T1, RM-1 and RM-2 alone, so that an owned `self` calling an inherent `&self`/`&mut self` method claims under RM-2's conditions (review finding K6) |
| RM-E2 | path calls `Type::m(..)`, `Self::m(..)`, `module::f(..)`, `f(..)` | the path resolver (docs/lang/rust-resolution.md); unchanged, except that a resolution step through configured code refuses (T113 Revision 5, section "Configured code"), and (T113 Revision 6, "Resolution by candidates") that a first segment bound by an `extern crate .. as` item of the crate refuses, and `Type::m` follows RM-E1's accessibility, trait-in-scope and blanket-impl conditions; and (T113 Revision 7) a trait is in scope only through unconfigured items, `use`s and globs, never through the prelude in a `no_std` crate or under `no_implicit_prelude` (K1, K2); `Type::m` takes a trait method only when no derived standard or listed trait of the type declares the name, no impl is written on an alias of the type, no impl of the name has an unresolved self type, no module of the type's crate has an item macro, no block of the crate has a statement macro outside `stdMacros` that is no reviewed external macro, and no block of the crate holds an impl of the type's name (K1, K3); `Type::m` refuses when an inherent associated const named `m` exists, and `Enum::m` when the enum has a variant `m` (K4); a name only a glob supplies, in a module with an item macro, claims nothing, nor does a path with a lexical first segment in a block that holds, or is inside one that holds, a statement macro outside `stdMacros` that is no reviewed external macro (K5); a first segment through the extern prelude is the package's declared dependency as import edges read it, refusing where they refuse (K7); and a first name that is not the module's claims nothing ("Names bound around a path call") |

### Names bound around a path call

A call `f(..)` or `T::f(..)` claims nothing where its first name is bound
nearer than the module (Rust reference, "Names", "Scopes"):

- `f` is bound by a parameter, `let`, `for` or closure of the function (for
  the whole function, before and after the binding);
- `f` is bound by a match arm, in the arm; by a `let` condition of an `if` or
  `while`, after that condition and in the block it guards, not in the `else`
  branch nor in the condition's own value; shorthand field patterns bind, the
  path of a pattern does not;
- `f` is bound by a parameter, `let`, `for` or closure of a function declared
  inside a function;
- `T` is a type parameter of the function, or of the `impl`, trait or
  function around it. Row RM-T6 types no receiver from such a call either.

Fixture `app24`, checked with rustc 1.97.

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
the glob); no step of either resolution reads configured code (section
"Configured code", T113 Revision 4); `P` must not name a generic parameter of the enclosing `fn`,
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

**Listed derives** (T109 Revision 1; clap added by task T113). A derive of
the table below resolves as in 1 (a path under one of the row's crates, or
a bare name every `use` of the enclosing scopes imports from one of them;
`clap::Parser` names clap's trait and its derive under one name, and the
resolution reads the `use` without a namespace) and is versioned as in 3
(the defining crate, through the row's crate the path names). Through the
crate that re-exports the derive behind a feature (`clap`, `serde`), the
derive feature rows below apply (T113 Revisions 1 and 2): that crate's
version must be one read, and every form but a path naming the crate
directly (a bare name, a `self::`, `super::`, `crate::` or module-relative
path, a path through a local re-export) needs the feature proven on. It counts as
a standard derive for RM-2, with the row's trait method names refused as
trait method names, and its helper attributes are no macros on an item that
carries it (only the helpers that derive declares: clap's `value` only with
`ValueEnum`). A helper is an attribute written on the derived item itself
(and, where the derive reads them, on its fields and variants, which hold
no attribute macro); an attribute of an enclosing inline module is never a
helper (T113 Revision 1): an item inside a module carrying an attribute
macro is refused for typing and counts as an item macro, whatever the
attribute's name. `TestRustListedDerivesContract` keeps the table 1:1 with
`listedDerives` in `internal/lang/rust/methodmacros.go`. The source read
(never built or run) shows that each derive emits trait impls for the type
only, no inherent method with a self parameter and no item named in the
type's module, and that a helper attribute's expressions end up inside the
impls' method bodies.

| defining crate | crates | versions read | derives (helper attributes) | trait method names | output read |
|---|---|---|---|---|---|
| `serde_derive` | `serde` `serde_derive` | 1.0.229 | `Serialize` (`serde`), `Deserialize` (`serde`) | `serialize` `deserialize` `deserialize_in_place` | one `const _: () = { .. };` holding the trait impl, and with `#[serde(remote = ..)]` inherent associated functions without a self parameter |
| `clap_derive` | `clap` `clap_derive` | 4.5.28, 4.6.4, 4.6.7, 4.6.9 | `Parser` (`clap` `structopt` `command` `arg` `group`), `Args` (`clap` `command` `arg` `group`), `Subcommand` (`clap` `command` `arg` `group`), `ValueEnum` (`clap` `value`) | `parse` `try_parse` `parse_from` `try_parse_from` `update_from` `try_update_from` `command` `command_for_update` `from_arg_matches` `from_arg_matches_mut` `update_from_arg_matches` `update_from_arg_matches_mut` `group_id` `augment_args` `augment_args_for_update` `augment_subcommands` `augment_subcommands_for_update` `has_subcommand` `value_variants` `from_str` `to_possible_value` | at module level, `#[automatically_derived]` impls with the type's generics and where-clause: `Parser` emits `clap::Parser` (empty), `clap::CommandFactory`, `clap::FromArgMatches` and `clap::Args` (struct) or `clap::Subcommand` (enum); `Args` emits `FromArgMatches` and `Args`; `Subcommand` emits `FromArgMatches` and `Subcommand`; `ValueEnum` emits `clap::ValueEnum` (no generics). Helper values (`value_parser = ..`, `default_value_t = ..`, `skip = ..`, any `name = expr` builder method) are expressions in those method bodies; the `default_value_t` `static` and the deprecation `fn` sit in nested blocks there. On an error the output is the same impls (`unimplemented!()` bodies) and a `compile_error!` |

The trait method names of clap's row are the methods of clap's traits
(clap_builder 4.5.27, 4.6.2 and 4.6.7, `src/derive.rs`, the versions the
clap versions of the row pin); the derive declarations
(`#[proc_macro_derive(.., attributes(..))]`) are the same at every version
read. A helper attribute written before the derive that declares it is
inert too (rustc 1.97: the `legacy_derive_helpers` lint, deny by default;
with an attribute macro of the name imported, error E0659), and after the
derive it shadows an imported attribute macro of its name (rustc 1.97
probe with a proc-macro crate).

**Derive feature rows** (T113 Revision 1). `clap` re-exports clap_derive's
derives and `serde` serde_derive's only under a feature, so `use
clap::Parser` binds the derive only when the feature is on; without it the
`use` binds the trait alone (type namespace) and the derive name is looked
up elsewhere in the macro namespace (a glob import, the `#[macro_use]`
prelude), which may name another derive (an independent review probed it
with rustc 1.97 and real clap 4.6.9). Features are additive and unified
across a build (Cargo reference, "Features": "Feature unification",
"Dependency features", "Optional dependencies"; "Specifying Dependencies":
renaming with `package`, platform-specific, development and build
dependencies; "Workspaces": inheriting a dependency), so the rows prove
presence only, from the package's own manifest read whole (row CA-28); a
form no row reads is refused (row DF-D). Rows DF-5, DF-8 and DF-9 (T113
Revision 2) state how cargo 1.97 reads a `workspace = true` entry: the
Cargo book's source shipped in the `cargo` 0.98.0 crate ("Specifying
Dependencies", "Inheriting a dependency from a workspace"; "Workspaces",
"The dependencies table"), cargo's own reading in that crate
(`inner_dependency_inherit_with` in `src/cargo/util/toml/mod.rs`) and
`cargo-util-schemas` 0.14.1 (`TomlInheritedDependency`, the
`InheritableDependency` deserializer), checked with `cargo metadata` and
`cargo check` 1.97 on a scratch workspace: an entry whose `workspace` is
the boolean `true` is inherited (`false` is an error; any other value makes
an ordinary entry whose `workspace` key cargo ignores); cargo takes the
crate, its source and its requirement from the workspace root's
`[workspace.dependencies]` entry of the same key (an error when there is
none), adds the member's `features` to that entry's, takes the member's
`optional` and `public` (the workspace entry may carry neither: an error),
turns default features on for a member `default-features = true` over a
workspace `false` and ignores a member `false` (a warning; an error in
edition 2024); every other member key (`package`, `version`, `path`, `git`,
`branch`, `tag`, `rev`, `registry`, ..., any unknown key) is ignored with
an "unused manifest key" warning, and a read key of another type rejects
the manifest. `TestRustDeriveFeatureRows`
reaches every row with a small package and checks the ids against this
table; `TestDeriveFeature` checks the manifest forms.

| id | form (reference) | treatment |
|---|---|---|
| DF-1 | a derive path or a bare name through the defining crate (`clap_derive::Parser`, `use serde_derive::Serialize`) | handled: a proc-macro crate defines its derives under no feature; no proof. Resolved without configured code (T113 Revision 4, rows CF-1 to CF-5: a `use`, re-export or module carrying a cfg on the way refuses) |
| DF-2 | a path naming the re-exporting crate directly (`#[derive(clap::Parser)]`, `::serde::Serialize`): two segments, the first the crate's extern name from the file's own package, unshadowed (import resolution reads that segment alone as the crate's root: no local `mod clap`, `extern crate .. as clap` or `use` binding `clap` to anything else; read without configured code, rows CF-1 to CF-5) | handled: the derive is looked up in the crate's root in the macro namespace only, so without the feature it names nothing and does not compile; no proof beyond row DF-3. Every other path (`self::Parser`, `super::`, `crate::`, a module-relative path, a path through a local re-export: T113 Revision 2, review finding G1) is read as a bare name (rows DF-4 to DF-9, DF-D) |
| DF-3 | the re-export at the re-exporting crate's locked version | handled at the versions read, refused at any other: `clap` 4.5.28 to 4.5.31, 4.6.4 to 4.6.7, 4.6.9 and 4.6.10 (every version pinning a clap_derive version of the table): `#[cfg(feature = "derive")] pub use clap_derive::{self, Args, Parser, Subcommand, ValueEnum};`, gated on the `derive` feature alone (T113 Revision 2: `unstable-markdown` enables the clap_derive dependency without it, so the lockfile edge to clap_derive proves nothing; `unstable-doc` enables `derive` and is not read, an under-claim); `serde` 1.0.229: `#[cfg(feature = "serde_derive")] pub use serde_derive::{Deserialize, Serialize};`, the optional dependency's implicit feature, which `derive = ["serde_derive"]` enables (serde requires serde_derive `^1`, so its version is not fixed by serde_derive's) |
| DF-4 | a bare name through the re-exporting crate, or any path of row DF-2's last sentence, whose resolution ends at the crate as a dependency of the file's own package (T113 Revision 2: not through another package's re-export, which names that package's dependency, possibly another version built with other features), with an entry of the package's normal `[dependencies]` table naming the crate (by key, or by its `package` value) whose `features` array lists an enabling feature (`clap`: `derive`; `serde`: `derive`, `serde_derive`); the resolution reads no configured `use`, re-export or module (T113 Revision 4, review finding H1: a configured-out `use clap::Parser` leaves the name to a glob; rows CF-1 to CF-5) | handled: the feature is on in every build of the package; every normal entry naming the crate must list one (two entries rename two versions), none `optional = true` (row DF-6) |
| DF-5 | the same through a `workspace = true` entry carrying no key but `workspace`, `features` (an array of strings) and `optional` (a boolean) | handled: the crate is the workspace root's `[workspace.dependencies]` entry of the same key (its `package` value, else the key; a member `package` key is never read: T113 Revision 2, review finding G2), the features are that entry's and the member's together |
| DF-8 | the same with the member's `default-features` (or `default_features`) or `public` (booleans) | handled: read as cargo reads them and not deciding: default features never include the enabling feature (clap's `std color help usage error-context suggestions`, serde's `std`), `public` changes visibility only |
| DF-9 | an inherited entry naming the crate with any other key (`package`, `version`, `path`, `git`, `branch`, `tag`, `rev`, `registry`, `registry-index`, any unknown key), or with a read key of another type | refused: cargo ignores such a key (an "unused manifest key" warning) or rejects the manifest |
| DF-6 | `optional = true` on the entry, or `optional` on the inherited workspace entry (cargo rejects that) | refused: the dependency is built only when a feature of the package enables it |
| DF-7 | the file belongs to a build script | refused: a build script's dependencies resolve their features apart from the package's (resolver 2) |
| DF-10 | the enabling feature reached only from the package's own `default` feature through its `[features]` table (`default = ["cli"]`, `cli = ["clap/derive"]`, or `clap?/derive`), every value on the way a string array, the crate a normal, non-optional dependency named by its key (T104 Session 43b, review finding RV-C1) | the method-call rules: refused (as DF-D, no tier there); the entry point pass (`ModuleResolver.EntryFeatureDefault`): the derive is read under EA-7, every record of its command tree inferred (Cargo turns `default` on unless a build runs with `--no-default-features`, a build option not read) |
| DF-D | everything else: no normal entry (development, build and `[target.<cfg>]` tables prove nothing in every build), a version string or an entry without an enabling feature (clap's and serde's default features do not include it; the package's own `[features]`, `default` included, can be off; features other packages enable are not read), a `features`, `package` or `workspace` value not read (a `workspace` other than the boolean `true`), an inherited entry without a readable workspace entry, a path whose resolution ends at the crate through another package, no package or no manifest read | refused |

**Attribute and derive macros.** An attribute outside `safeAttributes`
(and not a helper attribute of a listed derive on the item) or a derive outside the
standard and listed derives is a macro that may emit or rewrite items
(probed with rustc 1.97 with a proc-macro crate of the fixture: an
attribute macro on a function and a derive on a struct each emit a trait
with a blanket impl that preempts autoref; an attribute macro on a struct
changes a field's type; an attribute macro on a function binds a
parameter name again):

- on an item at module level: the module counts as one with an item macro
  (RM-2 refused in it, glob-supplied type path segments refused), unless
  it is a reviewed attribute macro below that emits only the function;
- an attribute (not a derive) on a struct, enum or union, or on an inline
  module enclosing it (never a helper, T113 Revision 1): no typing step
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

A derive outside the listed ones keeps the module rule and the glob rule,
and no longer refuses typing.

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
  from serde_derive, clap from clap_derive), the defining crate's entry is the one that entry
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
| CA-5 | `workspace = true` inheritance (Specifying Dependencies) | handled: read from the workspace root's `[workspace.dependencies]`, as cargo reads it (T113 Revision 2, rows DF-5, DF-8 and DF-9): the crate, its source and its requirement come from the workspace entry alone; import resolution takes that entry whole whatever other keys the member entry carries (cargo ignores them); row CA-7 refuses a member key cargo ignores or rejects |
| CA-6 | target-specific and dev dependencies, several versions of one crate (Specifying Dependencies, Resolver) | handled: the locked package is the one the package's own lock entry names (by version when several are locked) |
| CA-7 | version requirement not met by the locked version: cargo ignores that lock entry and resolves anew, and unifies the requirements of every dependency table of the package (Dependency Resolution, "Lock file") | refused: every requirement of the dependency in the package's manifest (`[dependencies]`, `[dev-dependencies]`, `[build-dependencies]` and their `[target.<cfg>]` forms, inherited `workspace = true` entries, read from the workspace entry alone and carrying no member key but `workspace`, `features`, `optional`, `default-features` and `public`) must be read (caret, tilde, wildcard, comparison, comma lists; no pre-release) and met by the locked version |
| CA-8 | features and cfg (Features) | handled: the macro definitions were read in every cfg variant at the versions read |
| CA-9 | the dependency's build script, and the environment cargo gives it, which `[env]` in a cargo configuration extends (Build Scripts; Configuration, `[env]`; Environment Variables: "Environment variables Cargo reads", "... Cargo sets for build scripts") | handled when no configuration on the walk sets `[env]`: the build script is part of the crate version read. With `[env]` (T109 Revision 8), refused when (a) a crate of the chain has a build script that was not read (`tokio`, `utoipa`); or (b) `[env]` sets a name a read build script of the chain reads: `anyhow` 1.0.104 reads `RUSTC`, `RUSTC_BOOTSTRAP`, `RUSTC_STAGE`, `RUSTC_WRAPPER`, `RUSTC_WORKSPACE_WRAPPER`, `TARGET`, `OUT_DIR`, `CARGO_ENCODED_RUSTFLAGS`; `serde_json` 1.0.154 reads `CARGO_CFG_TARGET_ARCH`, `CARGO_CFG_TARGET_POINTER_WIDTH`; `serde` 1.0.229 reads `RUSTC`, `OUT_DIR`, `CARGO_PKG_VERSION_PATCH`; or (c) `[env]` sets a name cargo or rustc read when a build script runs or probes rustc: any name starting `RUSTC`, `RUSTFLAGS`, `CARGO`, `RUST_` or `DYLD_`, and `RUSTDOCFLAGS`, `TARGET`, `HOST`, `PATH`, `LD_LIBRARY_PATH`, `LD_PRELOAD`, `LD_AUDIT` (T109 Revision 9: the dynamic loader reads them when the build script or rustc starts), `LIB`, `LIBRARY_PATH`, `TMPDIR`; or (d) an `[env]` entry is not a string or a table of `value`, `force` and `relative` (those change the value, not the name). `log`, `tracing`, `tracing-attributes`, `insta`, `claims`, `serde_derive`, `tokio-macros`, `utoipa-gen`, `clap` and `clap_derive` (T113) have no build script (`build = false`) |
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

## Configured code (T113 Revision 4)

Graphvein never evaluates `cfg` (the features, target and `test` of a
build are not known). Import resolution and the path resolver read every
item, `use` and module under any `#[cfg]` (the cfg union of
docs/lang/rust-structure.md), which is sound for an import edge but not
for a claim: an explicit `use` or an item shadows a glob import and the
prelude, so when it is configured out rustc takes the other name (T113
Revision 3, probes r1 and r2; rustc 1.97). The rules of this document,
and since T113 Revision 5 the path calls of rows RM-E1 and RM-E2 (a
`calls` edge only when the resolution without configured code names the
same function or method as the cfg union), therefore resolve without
configured code: a step that reads an item, a
`use` or a module carrying `#[cfg(..)]` or `#[cfg_attr(..)]` (an outer
attribute, or an inner `#![cfg]`/`#![cfg_attr]` of a module body or file;
`cfg_attr` can expand to `cfg`; an attribute path ending in either name
counts) refuses, except a module that encloses the call or derive site,
which exists whenever the site does. The extractor records the marks
(`extractors-66`; the inner `#![cfg]`/`#![cfg_attr]` marks of function,
impl, trait and extern block bodies and the outer marks of extern blocks,
T113 Revision 6, from `extractors-67`); `TestRustConfiguredContract` keeps this table 1:1 with
`configuredRows` in `internal/lang/rust/methodcalls.go` and checks that the
fixture (crate `app19`) reaches every row but CF-D.

| id | form | treatment |
|---|---|---|
| CF-1 | a `use` carrying a cfg binds the name a step looks up in a scope (a module or a block), or binds a bare derive or macro name in the enclosing scopes | refused |
| CF-2 | a step looks a name up through the glob imports of a scope that has a glob `use` carrying a cfg | refused |
| CF-3 | an item carrying a cfg (struct, enum, union, type alias, trait, fn, const, static; a `macro_rules!` name is rule 2's, which counts every definition) has the name a step looks up; an item carries a cfg through an outer attribute, an inner `#![cfg]`/`#![cfg_attr]` of its function or trait body (T113 Revision 6), or an outer or inner one of the extern block declaring it | refused |
| CF-4 | a step enters a module whose `mod` item carries a cfg, or whose inline body starts with an inner one, and the module does not enclose the site | refused |
| CF-5 | a step enters a module whose file starts with an inner `#![cfg]`/`#![cfg_attr]` (another crate's root through the extern prelude included), and the module does not enclose the site | refused |
| CF-6 | a method or function carrying a cfg (outer, or inner in its body), or in an impl block or trait carrying one (outer, or inner in its body: T113 Revision 6) | no resolution target (RM-1, RM-2) and no return type source (RM-T6, RM-T7); a path call `Type::m` (RM-E1, RM-E2, RM-T6) whose candidates (the inherent methods of the name, else the trait impl and trait methods) include one refuses |
| CF-7 | an inherent method of an impl in a module of rows CF-4 or CF-5 that does not enclose the call (the module or one enclosing it) | no resolution target (RM-1, RM-2); a path call `Type::f` (RM-E1, RM-E2, RM-T6) through such an impl, or through a trait impl there, refuses |
| CF-8 | a named struct field carrying a cfg | no field of its name is typed (RM-T8): another field of the name may be the one compiled |
| CF-9 | a `#[macro_use] extern crate` carrying a cfg in a crate root | no bare macro name resolves through `#[macro_use]` in the crate (rule 1) |
| CF-10 | a module carrying a cfg that encloses the call or derive site (`#[cfg(test)] mod tests`) | handled: read, and an impl in it is a target for calls inside it |
| CF-D | everything else: the refusal-only readers below, and import edges | read as before (the cfg union); import edges refuse a configured step with a fall-back (rows RS-I1 to RS-I3, `configured_fallback`, T113 Revision 6; under `no_std` or `no_implicit_prelude` every lexical first segment has a fall-back, T113 Revision 7) |

Readers of imports, module items and impls in these rules (audited from
`internal/lang/rust`, not from probes), and how each reads:

- Without configured code (rows CF-1 to CF-10): `typeIDOf` (every
  receiver type path of rows RM-T1 to RM-T8, the declared return and field
  types included, through `ResolveUnconfigured` and
  `ResolveImportUnconfigured`); the RM-T6 path call (`typeOf`), whose
  `Type::f` step reads each impl's self type from the impl's own module
  and refuses an impl of row CF-7; the inherent method candidates of a
  type (each impl's self type read from the impl's module; a refusal
  refuses the method name for every type of that receiver name, as an
  unresolved self type does); `aliasTarget` (an impl on an alias; a
  refusal refuses by receiver name); `lookup` (rows CF-6, CF-7); the
  trait impls of RM-2 (`knownTrait`; a self type the rows refuse marks
  every type of its name, as an unresolved one does; a derive's type is
  the item it is written on, which the cfg union names exactly);
  `cleanImports` (RM-2); `externalPath` (reviewed external macros and
  reviewed attribute macros, path and bare name); `derivePath` (listed
  derives, rows DF-1, DF-2 and DF-4: the path, its direct first segment
  and the bare name), and through it `listedDerive`, the helper check
  (`listedHelpers`) and the listed derives' trait method names; `macroUse`
  (row CF-9); the `tokio` dependency check of the reviewed attribute
  macros; and, at extraction, the return types (row CF-6), the named
  fields (row CF-8) and the inherent methods' marks (row CF-6).
- The cfg union (row CF-D), where reading more can only refuse more:
  `builtinShadowed` (`#[test]`, the standard derives, `derive`),
  `toolFree` (`rustfmt::`, `clippy::`), the `#[macro_use]` crate list and
  the glob check of `macroUse`, the item macros of a module (`ItemMacros`,
  `macroItem`, `typeMacro`, an attributed inline module), the traits of
  unknown methods (`TraitMacro`, attribute macros on traits), the trait
  method names of the scanned code, the trait impls and derives that mark
  a type as implementing an outside trait, the impls on aliases, the
  `macro_rules!` names of a crate (rule 2), `extern crate` aliases, and
  RM-1's count of inherent methods of a name (every impl, configured ones
  included). The glob rule (`globShadowable`) follows the cfg union too:
  a type path it follows through configured code is refused by rows CF-1
  to CF-5 anyway.

The path resolver behind RM-E1 and RM-E2 (docs/lang/rust-resolution.md;
T113 Revision 5, audited from `modules.go`): a path call's `calls` edge
needs the cfg union (`Resolve`) and the resolution without configured
code (`ResolveUnconfigured`, `unconfiguredCall`) to name the same
function or method; otherwise the call claims nothing and counts as an
unresolved call. Its readers, and how each reads now:

- Without configured code: the lexical names of the call's block scopes
  and module (`scopeName`: items, row CF-3; child modules and their cfg
  alternatives, CF-4, CF-5, CF-10), explicit imports (`explicitImport`,
  CF-1), glob imports and the glob's base path (`globImport`, CF-2 and
  the base through every row; a glob whose module supplies the name only
  through configured code refuses rather than falling through to an
  outer name or the extern prelude, for every rule of this document), the module tree (`moduleBinding` through
  `configuredModule`), the extern prelude's scanned libraries (`library`,
  CF-5 for another crate's root), `crate::`, `self::` and `super::`
  steps (modules entered, CF-4, CF-5), and `follow` for `Type::m`: each
  candidate impl's self type read from the impl's module, an impl in a
  configured module not enclosing the call (CF-7), and a configured
  candidate method, inherent or of a trait impl or trait (CF-6; the
  extractor marks trait impl and trait methods in
  `RustMethods.CfgMethods`).
- The cfg union, where reading more can only refuse more: the count of
  candidates in `follow` (several inherent methods, or no inherent and
  several trait methods, claim nothing; configured ones are counted and
  any configured one refuses anyway); a declared `mod` item of the name
  shadowing the extern prelude (`scopeName`: a module with no file or
  several files claims nothing, whatever its cfg); `Ambiguous` and cycle
  results, which claim nothing. `followAlternatives`, `markNamespaces`
  and the edition and extern-prelude refusals of `externCrate` are
  import resolution only (`strict`) and never read for calls.
- Unchanged and outside this contract: the other consumers of `Resolve`
  (route prefixes and constants, `Prefix`; the framework readers), which
  keep the cfg union.

Import edges (`imports`, rows RS-I1 to RS-I3 and RS-M2 of
docs/lang/rust-structure.md) keep the cfg union. Their contract states
that the leaf names that file in some cfg branch ("Cfg union"), not that
every build does. Audit (T113 Revision 5): the union picks, at each step,
the candidate of the highest precedence among all branches (an item,
else a child module, else the explicit imports, else the globs; several
of one precedence that disagree are ambiguous and claim nothing), so in
a build that configures in every step the edge read, rustc picks the
same candidate and the edge is right; a configured `use` or item that a
glob or the prelude replaces when it is off changes the target only in
builds where that step is absent, which the edge does not claim. An
import edge is wrong in every build only when the cfg predicates of its
steps exclude each other (`#[cfg(a)] pub use p::Foo;` with `#[cfg(not(a))]
mod p`): then every build that has the configured step fails to compile
(rustc E0432). Telling those apart needs cfg evaluation, which
Graphvein does not do; marking every import edge through configured
code would change rows RS-I1 to RS-I3 (a new refusal form or edge
attribute, with the version bump those rows require), so no import edge
changes here.

### Resolution by candidates (T113 Revision 6)

The governing rule of every resolution step these rules and rows RM-E1,
RM-E2, RS-I1 to RS-I3 read (a method call, a path call, an import edge):
the step is proven only when every candidate rustc could choose for the
name, in any build where the site compiles, is accounted for, and the
claimed target wins in each of them. A configured candidate that can be
off while a lower-precedence candidate then answers makes the step refuse;
no confident edge is emitted on a step that reads a configured candidate
with a fall-back. Audit of the candidates (rustc 1.97; the Rust
Reference's chapters named in each item), and what the readers below do
with each (Revision 6 changes marked "new"):

1. Configured items, `use` declarations and modules (Reference,
   "Conditional compilation": a `cfg` that is false removes the thing it
   is attached to; "Attributes": inner attributes apply to the item that
   contains them, and function bodies, inherent and trait impl blocks,
   trait bodies, extern blocks, inline modules and files take them).
   Read: outer `#[cfg]`/`#[cfg_attr]` of every item, `use` and module,
   and inner ones of module bodies and files (Revision 4); new: inner
   `#![cfg]`/`#![cfg_attr]` of function and method bodies (the function
   is configured: row CF-3 for the name, CF-6 for a method, and no return
   type source for RM-T6/RM-T7), of inherent and trait impl bodies (every
   method of the impl, CF-6), of trait bodies (the trait, CF-3, and its
   methods, CF-6), and outer and inner ones of extern blocks (every item
   declared in it, CF-3).
2. Glob imports (Reference, "Use declarations", glob imports: an item
   or a named import shadows a name a glob supplies) and re-export chains
   (a `pub use` is followed as the module's name): read by `globImport`
   and `explicitImport` in every resolution; a glob is the fall-back of a
   configured item, child module or explicit `use` of its scope.
3. The extern prelude and `extern crate` (Reference, "Preludes", extern
   prelude: the crates passed with `--extern`, and an `extern crate`
   item in the crate root adds its name, an alias with `as` included, to
   the extern prelude crate-wide; "Extern crate declarations": elsewhere
   the item binds the name in its module). Read by `externCrate` (import
   edges refuse an aliased name, `extern_crate_alias`) and by `library`
   for calls; new: for calls (rows RM-E1, RM-E2, RM-T6) a first segment
   that an `extern crate .. as` item of the crate (any module, any cfg)
   binds refuses rather than reading the scanned library of that name
   (review finding J5: the alias replaces the dependency name).
4. The standard library prelude (Reference, "Preludes", standard
   library prelude; "Names", scopes: the preludes have the lowest
   precedence, below a module's items and imports). Not resolved by
   Graphvein: a call that only the prelude answers claims nothing. It is
   a fall-back of a configured item, `use` or module whose name it
   defines (new, import edges; `stdPrelude`), as the extern prelude is.
5. Traits in scope (Reference, "Method call expressions": trait methods
   are candidates only for traits in scope; rustc's associated item
   lookup for a path `Type::m` probes the inherent impls of `Type`, then
   the traits in scope, rustc E0599 "items from traits can only be used
   if the trait is in scope", E0034 when several apply). A trait is in
   scope at a site (trait paths compared by their resolution, a path
   under `std`, `core` or `alloc` by its text) when an unconfigured item or `use` (explicit, glob or `as _`) of
   the site's block scopes or module binds it (a configured one can be
   off: T113 Revision 7, K1), when the site is inside
   an impl of that trait or the trait's own body, or when it is a trait
   of the standard library prelude (rustc 1.97 probes: an impl of the
   trait makes it in scope inside the impl). Read by RM-2 (`cleanImports`:
   no unscanned trait in scope) and, new, by `follow` for `Type::m`: a
   trait candidate is taken only when its trait is proven in scope at
   the call (review finding J6).
6. Blanket impls over a generic self type (Reference, "Implementations",
   generic implementations: `impl<T> Tr for T` applies to every type).
   Read by RM-2 (a trait method name of the scanned code or the standard
   library refuses); new: `follow` refuses a trait candidate when a
   scanned trait impl of another trait whose self type is a type
   parameter of the impl (`T`, `&T`, `&mut T`) declares a method of the
   name (rustc would also consider it; `RustMethods.Blanket`). A blanket
   impl of the candidate's own trait is no other candidate: coherence
   keeps it from overlapping the type's own impl.
7. Visibility (Reference, "Visibility and privacy"; rustc's method probe
   skips an inherent candidate the site cannot access and takes a trait
   candidate, E0624 when none is left). Read by RM-1, RM-2 and RM-T8
   (`accessible`); new: `follow` refuses a `Type::m` step when an
   inherent candidate is not proven accessible from the site (`pub`;
   `pub(crate)` from the same crate; `pub(super)` from the impl module's
   parent or a module inside it; private and other restricted ones only
   from the impl's module or a module inside it; a trait's own methods
   are public), review finding J7. RM-1 and RM-T8 keep reading
   `pub(super)` as restricted.

Readers and the candidates each consults (complete list from
`internal/lang/rust`, Revision 6):

- `scopeName` (block scopes and modules): items (1), child modules (1),
  explicit imports (1, 2), globs (1, 2); falls through to `externCrate`
  (3) for a lexical first segment; the standard prelude (4) is not
  resolved.
- `explicitImport`, `globImport`, `lookup`, `moduleBinding`,
  `configuredModule`, `configuredChain`: (1), (2).
- `externCrate` and `library`: (1) for another crate's root file, (3).
- `follow` (`Type::m`): inherent candidates with (1), (7); trait
  candidates with (1), (5), (6).
- Method rules (`methodlink.go`): `typeIDOf` and `typeOf` through
  `ResolveUnconfigured`/`ResolveImportUnconfigured` (every item above);
  `lookup` (RM-1, RM-2) with (1) through the extractor's marks and (7);
  `knownTrait`, `cleanImports`, `stdTraitMethods` with (5), (6); the
  return types and fields with (1).
- Import edges (`LinkWithResolver` through `ResolveImport`): (1) to (3)
  with the cfg union, and, new, a fall-back check (`ResolveImportFallback`,
  review finding J4): at each step that reads a configured item, child
  module, explicit `use` or glob (not a module enclosing the `use`), the
  step refuses when a candidate of lower precedence could answer without
  it (another source of the scope supplying the name: a child module,
  an explicit `use`, a glob that supplies another target or that
  Graphvein cannot read, or, for a lexical first segment only (Reference,
  "Paths": the preludes answer only there), a name of the extern prelude
  (3) or standard prelude (4)); a configured step with no such candidate
  keeps the edge (a build without it does not compile, rustc E0432). The
  `use` declaration whose leaf is resolved does not count its own cfg
  (it does not decide whether the target exists). The `use` leaf then claims nothing
  (`configured_fallback`, rows RS-I1 to RS-I3).
- Refusal-only readers on the cfg union (unchanged, as listed above).

#### Candidates the Revision 6 readers missed (T113 Revision 7)

A re-review (findings K1 to K8, the T113 task record (internal); rustc
1.97 probes, each in the fixture crates `app21`, `app22`, `app23`, `k7u`
and `k7r`) found candidates of the list above that a reader did not
account for. K1 was introduced by Revision 6; K2 to K8 predate T113
(precision corrections). Each is the rule above applied to one more
candidate; the change of each reader follows.

- Candidate 1 for traits in scope (K1). The Revision 6 text of candidate
  5 did not say whether a configured item or `use` binds a trait, and
  `traitInScope` read them on the cfg union. A configured `use` (or glob,
  or `as _` import) of the trait can be off while a derived standard
  trait's method of the name answers (`#[derive(Default)]` and
  `S::default()`), and the configured `use` lies on no path the rows
  CF-1 to CF-5 check. New: a trait is in scope only through an
  unconfigured item, `use` or glob of the site's scopes, every step of
  the `use` path and of the glob's base resolved without configured code
  (as `typeIDOf` reads type paths); and a trait candidate of `Type::m`
  refuses when the type carries a derive of the standard library or of
  the listed derives whose trait declares a method of the name (the
  derived impl is a candidate the scan has no method node for: the
  methods each standard derive's trait declares in rust-src 1.97.0
  (`stdDeriveMethods`), the row's trait method names for the listed
  ones).
- Candidate 2 for items a macro expands (K5). An item a macro expands
  shadows a glob as a written item does (Reference, "Use declarations":
  glob imports are shadowed by items and named imports of the module,
  macro-expanded ones included), and a block item a statement macro
  declares shadows every name of the enclosing scopes in that block
  (Reference, "Block expressions" and "Names", scopes). The method rules
  already read a module with an item macro (an item-level macro
  invocation outside `stdMacros`, `include!` included, an attribute
  macro or a derive outside the standard and listed ones) as one whose
  glob-supplied names are not proven, and a statement macro as a block
  item; the path resolver and import resolution did not. New: in such a
  module a name that only a glob import of the module supplies claims
  nothing, for path calls and for import edges (`macro_glob`, rows RS-I1
  and RS-I2); a path call whose first segment is lexical (no `crate::`,
  `self::`, `super::` or `::`) claims nothing when a block holding the
  call (the call's block or one enclosing it) has a statement macro
  outside `stdMacros` that is no reviewed external macro.
- Candidate 3, the extern prelude of calls (K7). The extern prelude is
  the package's `--extern` list (Reference, "Preludes", extern prelude;
  Cargo reference, "Specifying Dependencies", renaming with `package`):
  a dependency key names the package it renames, and a scanned library
  of the same name that the package does not depend on, or a crates.io
  crate of a scanned library's name, is another crate. `library` named
  any scanned library of the extern name. New: for calls (rows RM-E1,
  RM-E2, RM-T6) the first segment through the extern prelude is read as
  import edges read it (`externCrate` of rows RS-I2 and RS-I3: a sysroot
  crate; the package's own library from its other targets; a declared
  dependency, which is the scanned library of a path dependency and
  otherwise an external crate), and every refusal of import resolution
  (an undeclared or undecided name, an `extern crate` alias, a
  `macro_rules!` name, a file under no read package) refuses the call.
- Candidate 4, the preludes under `no_std` and `no_implicit_prelude`
  (K2). A crate with `#![no_std]` has the `core` prelude, which lacks
  `ToOwned`, `ToString`, `Box`, `String` and `Vec` (Reference, "Preludes":
  the standard library prelude, `no_std`); a module with
  `#![no_implicit_prelude]` (or `#[no_implicit_prelude]` on its `mod`
  item), and every module inside it, has neither the standard library
  prelude nor the extern prelude (Reference, "Preludes",
  `no_implicit_prelude`). Nothing in the readers read either attribute.
  New: the extractor records both (written directly or as an argument of
  `cfg_attr`, which may apply them), and where either applies to the site
  (the crate root file's `no_std`; the site's module or one enclosing it
  for `no_implicit_prelude`) no trait is proven in scope through the
  prelude (`preludeTrait`), every name of a lexical first segment counts
  as one a prelude may supply for the import fall-back check
  (`preludeName`, `configured_fallback`), and RM-2 refuses.
- Candidate 5, the enclosing impl's trait (K8). Inside an impl of a trait,
  that trait is in scope (as the Revision 6 text says), whether the impl
  names it through a `use` or by path; RM-2's conditions read only the
  file's `use` leaves and the traits the receiver's type implements. New:
  RM-2 refuses when a scope enclosing the call is a method of a trait
  impl whose trait path (resolved from the impl's module) is neither a
  trait of the scanned code (whose method names RM-2 reads already) nor
  one under `std`, `core` or `alloc`, or does not resolve.
- New candidate 8, inherent candidates the scan has no method node for
  (K3; Reference, "Implementations": inherent impls may be written
  anywhere in the type's crate, function bodies included, and an impl is
  not scoped; rustc's associated item lookup takes an inherent candidate
  before a trait one). `follow` collected inherent candidates from method
  nodes whose impl self type resolves to the type and that are not
  body-local, and otherwise took the single trait method. New: a trait
  candidate of `Type::m` is taken only when no inherent impl is written
  on a type alias that resolves to the type (`aliased`, as RM-1 reads
  it), no inherent method of the name sits in an impl whose self type
  does not resolve to a type of the type's name (`unresolvedImpl`, as
  RM-1), no module of the type's crate has an item macro (the module rule
  above: a derive outside the standard and listed ones on the type is
  one), no block of the crate has a statement macro outside `stdMacros`
  that is no reviewed external macro (a statement macro may emit an
  impl), and no block of the crate holds an impl whose self type is
  written with the type's name.
- New candidate 9, associated items other than methods (K4; Reference,
  "Paths", path expressions, and "Enumerations": `Enum::V` names the
  variant before an associated item of the name; rustc's associated item
  lookup reads every inherent associated item, consts included). New:
  `Type::m` refuses when an inherent impl of the scanned code (any type)
  declares an associated const named `m`, and when the type is an enum
  with a variant named `m`.
- New candidate 10, the method lookup order of `self.m()` (K6; Reference,
  "Method call expressions", the lookup order stated at the top of this
  document). RM-E1 resolved `self.m()` as the path `Type::m`, as if the
  receiver were the type itself; for a `&self` method the first probe
  step is `&Type` by value, where a by-value method of a trait
  implemented for `&Type` (or a `Clone::clone` by autoref) comes before
  an inherent by-value method of `Type`. New: RM-E1 claims only when the
  target's self parameter takes the receiver as the enclosing method's
  self parameter has it (`self` or `mut self`, `&self`, `&mut self`
  alike, so that the target is found at the first step, where any other
  candidate is an inherent one, counted, or a trait one, ambiguous);
  otherwise RM-E1 claims nothing and the call is left to rows RM-T1,
  RM-1 and RM-2, which claim an owned `self` calling an inherent `&self`
  or `&mut self` method under RM-2's conditions. The extractor records the self parameter of
  trait impl and trait methods for this (`RustMethods.TraitSelf`).

Readers changed by Revision 7: `traitInScope` (1, 4, 5: unconfigured
items, `use`s and globs; no prelude proof under `no_std` or
`no_implicit_prelude`; derived traits), `follow` (8, 9, and the derived
traits of 5), `scopeName` (2: a glob-supplied name in a module with an
item macro), `externCrate` (3: calls read the dependency table),
`preludeName` (4), the RM-2 conditions of `lookup` (4, 5) and the RM-E1
check in `LinkWithResolver` (10, and 2 for statement macros). The
refusal-only readers on the cfg union are unchanged.

The paragraph above on import edges (T113 Revision 5) is superseded by
the fall-back check: Revision 5's argument held for cfg predicates that
exclude each other, but not for a configured step that a glob or the
prelude replaces when it is off (review finding J4: the build without it
compiles and the `use` names another file).

## Lookup rows

| id | receiver and method | claim |
|---|---|---|
| RM-1 | receiver of type `T`, `&T` or `&mut T`; `T` has exactly one inherent method named `m` in the scanned code (all impls, all cfg alternatives; the method is no configured one of rows CF-6 and CF-7), its self parameter takes exactly that form (`self`/`mut self`, `&self`, `&mut self`), and it is accessible from the call (`pub`; `pub(crate)` from the same crate; private or other restricted visibility only from the impl's module or a module inside it); its impl applies to every instantiation of `T` (the self type's type and const arguments are the impl's own type and const parameters, each once, lifetime arguments not read; its type parameters carry no bound other than `?Sized`; it has no where-clause: `impl G<u8>`, `impl<T: Copy> H<T>` and `impl<T> H<T> where T: Copy` are refused, rustc skips them for other instantiations and a trait method is found instead); no inherent method of that name in an impl whose self type does not resolve, and no inherent impl written on a type alias that resolves to `T` (`type GU8 = G<u8>; impl GU8`: such impls are keyed by the type they resolve to, and `T` is refused for every method), and neither the method nor its impl carries an attribute outside the built-in list (`safeAttributes`: an attribute macro may rewrite it) | `calls` edge to that method |
| RM-2 | owned receiver `T`; exactly one inherent method named `m` of `T`, accessible, in an impl that applies to every instantiation, with no impl on an alias of `T` and no attribute outside `safeAttributes`, all as in RM-1, with self parameter `&self` or `&mut self` (autoref); and no trait can supply a by-value `m` first: `m` is no method name of a trait declared in the scanned code nor of a trait of the Rust standard library (`stdTraitMethods`, generated from rust-src 1.97.0), every trait `T` implements in the scanned code (`impl` blocks and `#[derive]`s; the derives `Clone Copy Debug Default PartialEq Eq PartialOrd Ord Hash` are the standard library's) is declared in the scanned code or is a standard-library trait, and no trait impl names a self type of `T`'s name that does not resolve, and every `use` leaf of the call's file (blocks included) resolves, in import resolution, to the scanned code or a standard-library crate (`std`, `core`, `alloc`), with no glob other than of a standard-library path (a glob of a scanned module also brings its imports) and no `_` import outside the standard library: an external crate's blanket trait such as `tracing::Instrument` could otherwise be in scope; and the call's module has no item-level macro invocation that is no `stdMacros` macro (it can declare a trait with a blanket impl whose method names the scan never sees); and (T113 Revision 7) no scope enclosing the call is a method of a trait impl whose trait is neither declared in the scanned code nor under `std`, `core` or `alloc` (inside the impl its trait is in scope, whether written by path or through a `use`; K8), and the call's crate root has no `no_std` and neither the call's module nor one enclosing it has `no_implicit_prelude` (written directly or through `cfg_attr`; K2) | `calls` edge to that method |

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
(never claimed by these rows); calls in functions with block items or with statement macros that are no reviewed external macros, and calls in functions carrying an attribute macro that is no reviewed attribute macro, or in impls carrying an attribute macro; a resolution step through configured code (rows CF-1 to CF-9), for path calls of rows RM-E1 and RM-E2 too; path calls through an `extern crate` alias, an inaccessible inherent candidate, or a trait candidate whose trait is not proven in scope or that a scanned blanket impl could supply (T113 Revision 6); (T113 Revision 7) trait candidates proven in scope only through configured code or the prelude of a `no_std` crate or a `no_implicit_prelude` module, trait candidates next to a derived trait of the name or an inherent impl the scan does not see (an alias impl, an unresolved self type, a macro of the crate, an impl in a block), `Type::m` with an inherent associated const `m` and `Enum::m` with a variant `m`, glob-supplied names in a module with an item macro and lexical paths in a block with a statement macro, first segments the package's dependency table does not name or that import resolution refuses, `self.m()` whose target takes the receiver in another form (but owned `self` to `&self`/`&mut self` under RM-2's conditions), and RM-2 inside an impl of a trait outside the scanned code and the standard library or under `no_std`/`no_implicit_prelude`.
