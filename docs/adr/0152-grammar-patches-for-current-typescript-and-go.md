# ADR 0152 - Grammar patches for current TypeScript and Go syntax

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-30

Extends ADR 0074 (patched JavaScript, TypeScript and TSX grammars) and its
known gaps G3 and G5 to G8. The wasitter modules and the runtime stay as ADR
0007 and ADR 0028 describe them.

## Context

A TypeScript or JavaScript file in which tree-sitter reports an error claims
nothing beyond itself (row TS-F2). In three large projects, 354 files were
refused for this reason, and in the TypeScript corpora another 92. The TypeScript
6.0.3 compiler accepts all but one of them. Two forms cause most: a tagged
template with type arguments (``sql<{ id: string }>`...` ``) and
`f<typeof import("x")>()`.

The short form, ``sql<Row>`...` ``, was worse: it parsed without an error, as
the comparisons `sql < Row` and `> template`, so the call was missing and
nothing said so. The same rule of the grammar also read `!f<T>(x)`,
`a + f<T>(x)` and `await f<T>(x)` as calls of `!f`, `a + f` and `await f`.

In Go, 64 files used `new(expr)` (Go 1.26) or a method with type parameters
(Go 1.27). A method of the second kind was lost with every call of it.

The newest releases (tree-sitter-typescript v0.23.2, tree-sitter-javascript
v0.25.0, tree-sitter-go v0.25.0) are the pinned ones, and their unreleased
commits change no grammar.

## Options considered

- **(a) Wait for a release.** The valid files stay unread.
- **(b) More patches of the same kind** (chosen). The pipeline, its digests
  and its review exist. Go joins it.
- **(c) Correct the tree afterwards.** Each reader would need the correction,
  as the call reader already had for `await f<T>(x)`.
- **(d) Another parser for these languages.** It would replace every reader.

## Decision

One more patch file per grammar in `grammars/patches/`, applied after those of
ADR 0074:

| Patch | Change |
|---|---|
| `typescript-0002-type-arguments.diff`, `tsx-0002-type-arguments.diff` | see below |
| `javascript-0002-template-escapes.diff` | a template takes any escape (``String.raw`C:\users` ``) |
| `go-0001-new-expr-generic-methods.diff` | `new` and `make` take a value as first argument; where both readings are possible the type wins, as before. A method declaration takes type parameters |

TypeScript and TSX:

- A call with type arguments has a member expression or simpler as its callee,
  with parentheses or a template after the type arguments. Where the text can
  also be two comparisons, the call wins. This is the compiler's rule for `(`
  and a template after `>` (`canFollowTypeArgumentsInExpression`).
- `||` and `&&` are not two type operators, so `a < b && c > (d)` stays a
  comparison.
- `x!` binds like a member access: `!x!.f()` negates the call.
- `typeof import("x")` can be a type argument, and `import("x").T` can be
  followed by `[]`, `["key"]` or type arguments.
- Type parameters take `in` and `out`.
- `(string) => void`: the name of a built-in type, `unknown` and `never`
  included, can name a parameter.
- Templates and template literal types take any escape.
- `common/scanner.h`: a line that starts with `<`, `in` or `instanceof` begins
  a new member when a type is being read.

The Go module is now built like the patched ones, with the pinned SDK instead
of the release module. The compilation cache namespace is
`wasitter-0.1.0-assets-v6`.

Raw SQL written with type arguments (``prisma.$queryRaw<Row[]>`...` ``,
``db.execute(sql<Row>`...`)``) is read under the existing rows CT-R3 and CT-Z4
of `docs/extract/table-access.md`.

A file that still has unknown syntax is described as "Graphvein can't read
this syntax yet". The parser's error does not show that the code is wrong.

Declarations around such a statement are not kept in TypeScript and
JavaScript. Finding the end of a statement the parser does not know takes a
guess, and no valid file that is scanned in the corpora is left to gain from
it. Go keeps them, because `go/parser` reads the file as well.

## Evidence

Checked with TypeScript 6.0.3 and `go/parser` of Go 1.27.5.

- 66,387 TypeScript files (four projects, the corpora and their folders that
  the scanner leaves out), 5.16 million calls, tagged templates, `new`
  expressions, comparisons and declarations: files refused 757 to 7, of them
  5 valid and none of those scanned; calls and comparisons the compiler does
  not have 2,953 to 0. Names declared with `using` are missing, as before.
- 60,000 generated TypeScript sources per dialect around type arguments and
  comparisons: 37,913 that were refused or misread are right, and none that was
  right is wrong.
- 100,000 generated Go files: every file read agrees on calls, function
  literals, methods and type parameters. 1.2 % are refused, all for the
  conversion `func()(x)`, as before.
- 5,173 Go files: 64 refused before, 0 after.
- The trees of all 8,049 JavaScript files are unchanged.
- The modules were built locally and by the `Grammar assets` workflow (run
  52806275732) with identical bytes.

## Consequences

- Four patched grammars must be patched again and reviewed on every upstream
  release.
- Functions, calls, imports and table accesses appear in files that were
  empty before, and some calls get their right name.
- Parsing takes as long as before (within 2 % for each of the four grammars),
  with the same memory. The modules are 33 KB larger together.

## Known gaps

- Still refused although valid: `a < typeof b.c`, a variable named `as`, a
  mapped type whose key is named `type`, a cast to a type named `out`, some
  very large files with many `<`, and in Go the conversion `func()(x)`.
- `using x = ...` declares no name.
- `f<T>` without a call, followed by a new line, can read as a comparison.
- A source file that holds a NUL character is left out as binary, although
  TypeScript allows one in a string.
