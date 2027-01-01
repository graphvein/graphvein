# Go structure: claim contract

Status: contract of the T020 implementation (2026-11-16, `extractors-39`),
revised by the review fixes (step T020-S1F: row GS-F3, forms
`lone_cr` and `malformed_import_path`, the shared package reader, union
semantics stated), ADR 0068. The rows are kept 1:1 with `structureRows` in
`internal/lang/golang/structure.go` by `TestGoStructureContract`, which
also checks that the fixture `testdata/fixtures/go-structure` reaches every
row and the default branch. `TestGoStructureOracle` compares every claimed
fact with an oracle built on the Go standard library, reading the raw bytes
(go/parser, go/ast, and go/build's `Context.ImportDir` per port, tag subset
and cgo setting), and `TestGoStructureGoList` (opt-in) compares the package
reader and the import edges with `go list` on the fixture. Rows change only
through a revision of task T020 (or a later task) with a version bump.
Inventory and the investigation results: the T020 task record (internal). Label
rule: row PL-L1 of `docs/extract/precision.md` (added
after the independent review and its fixes): every Go file, test files
included, is labelled `precise`, except a file whose structure claims
nothing (rows GS-F2 and GS-F3, a file Graphvein could not parse or
extract, or one dropped by validation), which the indexer stores as
`best_effort` and the server serves with reason `structure_refused`. The
label covers the rows below, never calls (`code_calls`, row D).

Scope (T020 decision O5 (a)): Go files, top-level declarations and import
specs, as emitted by `internal/lang/golang` (`Extract`, `Link`). Calls are
a separate scope with no contract and stay Best effort. GORM model facts in
Go files are row PL-F7's scope, not this one.

**Every form no row below names goes to the single default branch D: it
claims nothing (no node, no edge). Forms inside the scope that D receives
are counted (one `go_structure_unread` diagnostic per file); forms outside
the scope (listed under "Not modelled") are not counted.**

Input text: every source is read as the scanner reads it, with CRLF and
lone CR as LF (contract v1), except where a row says otherwise. Go reads a
lone CR (a CR not followed by LF) as white space, not as a line end, so a
file whose raw bytes hold one is not read at all beyond its file node (row
GS-F3); for every other file the scanner's text and the bytes Go reads
have the same lines.

Status column: **oracle** = `TestGoStructureOracle` reports 0
disagreements on every compared fact of the row on the fixture, gotify,
realworld-gin and the self-index (the Go implementation numbers in ADR 0068).

## Module discovery (input to the import rows)

| row | form | claim | refusal (to D) | status |
|---|---|---|---|---|
| GS-M1 | a scanned `go.mod` with a `module` directive | the importer's module is the nearest scanned go.mod at or above its directory; its path is the directive's argument | a go.mod outside the scanned inventory is never read; a module path that is not a valid import path (the block form `module (`) resolves no import, though its go.mod still bounds the module; `replace`, `require`, `exclude`, go.work and vendor directories claim nothing | oracle |

## Files

| row | form | facts claimed | refusal (to D) | status |
|---|---|---|---|---|
| GS-F1 | a scanned file with extension `.go` (any build constraint, test file, external test package, generated, cgo, inside `testdata`) | file record and level-3 `file` node, `language: go`; the file exists at this path with this content hash | - (the scanner's ignore rules decide the inventory) | oracle |
| GS-F2 | a file go/parser rejects | the file node only, labelled `best_effort` (plus the indexer's `syntax_error` warning when tree-sitter also reports one) | every declaration and import tree-sitter recovered goes to D and is counted (`syntax_error`); the file's calls are dropped with its declarations (open point O-S1-1, fallback (a)) | oracle |
| GS-F3 | a `.go` file whose raw bytes hold a CR not followed by LF | the file node only, labelled `best_effort` | every declaration and import tree-sitter read in the scanner's text goes to D and is counted (`lone_cr`, a GS-F2 count included); the file's calls are dropped; a directory holding such a file is no decided package (GS-I5) | oracle |

## Declarations (top level only)

Spans are contract v1 spans (1-based lines, 0-based byte columns, end
exclusive) of the go/ast node named in the row, read with `//line`
directives ignored; the content hash covers exactly the span. Every row
emits one `contains` edge from the file node (`provenance: fact`,
confidence 1, evidence = the span). Methods are contained by their file,
not by the receiver type.

| row | form | node kind, qualified name | span (go/ast) | refusal (to D) | status |
|---|---|---|---|---|---|
| GS-D1 | `func Name(...)` without receiver, `Name` not `init` or `_`, generic or not, with or without body | `function`, `Name` | `FuncDecl` (from `func`, doc comment excluded, to the closing brace or the signature end) | GS-D6 | oracle |
| GS-D2 | `func init()` | `function`, `init` for the first in the file, then `init@2`, `init@3` in source order | `FuncDecl` | - | oracle |
| GS-D3 | `func _()` | `function`, `_` for the first in the file, then `_@2`, `_@3` in source order (as GS-D2; open point O-S1-6 (a)) | `FuncDecl` | - | oracle |
| GS-D4 | method whose receiver list is one parameter declaration with at most one name, of type `T`, `*T`, `T[P, ...]` or `*T[P, ...]` (T an identifier) | `method`, `T.Name` (the receiver as written; an alias is not resolved) | `FuncDecl` | GS-D6; any other receiver (parenthesised `(T)`, `(*T)`, qualified `pkg.T`, `**T`, variadic, several declarations, one declaration with several names `(a, b T)`, which the type checker rejects) goes to D, counted (`receiver`) | oracle |
| GS-D5 | type spec, standalone or in a `type ( ... )` group, generic or not | `struct` when the type is a struct type, `interface` when an interface type, `type_alias` when written `Name = ...` (generic aliases included), otherwise `type`; qualified name `Name` | `TypeSpec` (name to end of type; the `type` keyword and group parentheses excluded) | GS-D6 | oracle |
| GS-D6 | two or more declarations in one file with the same kind and qualified name (other than GS-D2, GS-D3; invalid Go) | none: every one goes to D, counted (`redeclaration`), with its contains edge and its calls | - | - | oracle |
| GS-D7 | exported name (`token.IsExported`) in a package-level `var` spec | `variable`, the name; `attributes.exported: true` | `ValueSpec` (first name to end of last value or type), shared by every name of the spec | GS-D6 | oracle |
| GS-D8 | exported name in a package-level `const` spec (with or without value, `iota`) | `constant`, the name; `attributes.exported: true` | `ValueSpec`, as GS-D7 | GS-D6 | oracle |

Not modelled (outside the scope; claim nothing, not counted; open point
O-S1-8 (a)): unexported package-level `var`/`const` names, blank `_`
values, the package clause, declarations inside function bodies (types,
variables, constants, function literals), struct fields, interface
methods, type parameters, embedded fields, comments and directives
(`//go:build`, `//go:generate`, `//go:linkname`), the cgo preamble.

## Imports

Each import spec (plain, aliased, dot, blank; grouped or not) of a file
go/parser accepts (and without a lone CR) is one claim site; the evidence span of each edge is the
`ImportSpec` (alias and path). Several specs naming the same package merge
into one edge with several evidence entries.

**Import paths**: a path that is not a valid import path by the go
command's rules (`golang.org/x/mod/module.CheckImportPath`, which
`cmd/go` applies to every import before resolving it: non-empty
slash-separated elements of ASCII letters, digits and `- . _ ~ +`, no
leading dash, no element of dots only or ending in a dot, no double or
trailing slash, no reserved Windows name, no `~` and digits suffix) claims
nothing: no row reads it, it goes to D, counted (`malformed_import_path`). The rules are transcribed in
`internal/lang/golang/modules.go` (`CheckImportPath`); x/mod is not a
dependency. A module path that fails the same check (the block form
`module (`, for one) resolves no import: its go.mod still bounds the
module (GS-M1), and every import of its files is GS-I4.

**Packages** (GS-I1, GS-I2, GS-I5): the package in a directory is the one
go/build's `Context.Import` reads (`golang.Package`, shared by import
edges, the call bindings of `Link`, and the GORM front end's package-name
bindings and package files, extractors-44): names starting with `_` or `.` are never read; a file no
configuration matches is ignored; a matched file whose package clause is
`documentation` is ignored; a matched `_test.go` file
whose clause ends in `_test` (other than the package's own name so far)
is an external test file; a matched file importing `"C"` is a package
file only in configurations with `cgo` set, that is, `cgo` is ANDed into
its constraint. go/build's errors refuse the directory:
matched files naming different packages, test files included (a foreign
clause in a `_test.go` file breaks every importer); a matched `_test.go`
file importing `"C"`; a constraint that cannot be read. Graphvein also
refuses a directory with a matched file go/parser rejects, a file with a
lone CR (GS-F3) or more than 12 custom tags in one file.

**Build configurations** (GS-I1, GS-I5): a file is selected when some
configuration builds it: a port of `go tool dist list` (Go 1.27.1; the
list is in the code), the gc compiler (`gc` set, `gccgo` never), release
tags `go1.1` to `go1.27` (no newer tag, so the result does not depend on
the toolchain that built Graphvein), `unix` on the Unix ports, `ignore`
never set, and any value of every other tag (`cgo`, custom tags; at most
12 per file). The file name rules are go/build's: names starting with `_`
or `.` are never selected; `_GOOS`, `_GOARCH` and `_GOOS_GOARCH` suffixes
(before `_test`) restrict the ports (`linux` also matches android,
`solaris` illumos, `darwin` ios). The constraint is read as go/build reads
the file header (a byte order mark is skipped): the `//go:build` line of
the leading comments, or else the `// +build` lines followed by a blank
line. The extractor records the header lines in `facts.GoFacts.Build`.

**Union semantics**: the configurations are taken
separately for the importer and for the target. An import edge claims
"this file imports some file of the package in some configuration", not
that one build holds both: `a_linux.go` gets an edge to
`lib/os_windows.go` when `lib` holds one. A directory whose files name
different packages in different configurations is refused as one with
several packages.

**Code as written** (GS-I1 note; decision after the S1R
fixes, consistent with the developer's 2026-11-09 decision that code is
shown as written without claiming it compiles): an import edge states
which files the import spec resolves to, not that the program builds. Two
go command errors therefore keep their edges: an import into a package on
an import cycle (only a file importing its own package is refused,
`self_import`), and an import of another tree's `internal/` package. Each
edge names the files the path resolves to as written, so neither is a
wrong fact; both are listed in ADR 0068 "Known gaps".

| row | form | facts claimed | refusal (to D) | status |
|---|---|---|---|---|
| GS-I1 | a valid import path equal to or under the importer's module path (GS-M1), no go.mod between the module root and the directory, the package decided (see Packages) | `imports` edges file → file to each scanned file of the imported package (go/build's GoFiles and CgoFiles, joined over the configurations; union semantics above); when the importer is an external test file of the same directory (`package <name>_test` in a `_test.go` file), also the package's internal test files (TestGoFiles: never `<name>_test` files, never the importer) | GS-I2, GS-I3, GS-I5 | oracle |
| GS-I2 | as GS-I1 but the package has no non-test file in any configuration (only test files, only `package documentation` files, only cgo files whose constraint excludes cgo, no Go file) | no edge; `unresolved_import` warning | - | oracle |
| GS-I3 | path under the module path, but the directory lies inside a nested module (a scanned go.mod between the module root and the directory) | the GS-I4 edge to `external:.#go:<path>` only; the in-repo directory goes to D, counted (`nested_module_import`; open point O-S1-7 (a)) | - | oracle |
| GS-I4 | any other path (standard library, third-party module, another in-repo module reached through `replace` or go.work, `C`) | `imports` edge to `external:.#go:<path>` (`ecosystem: go`, `name`: the import path): the file imports a package with this path; nothing about where it lives. The link pass removes the edge where `replace` or go.work leads to a folder of the repository (rows LD-4 and LD-5 of [local dependencies](../extract/local-dependencies.md)) | - | oracle (a `replace`d in-repo module stays external: under-resolution, not a wrong fact) |
| GS-I5 | as GS-I1 but the package is refused (see Packages: a go/build error such as several packages, test files included, or cgo in a test file; a constraint that cannot be read; a matched file go/parser rejects or without a package clause; a lone-CR file), or the directory holds `package main` and the importer is in another directory (the go command: "is a program, not an importable package"), or the importer is in the directory and is not an external test file | none: the import goes to D, counted (`undecided_package_import`, or `self_import` for the importer in the directory); the import binds no package name for calls | - | oracle |

## Calls

The calls of a function or method body, and those in the value of a
package-level `var` or `const`. These rows state what a stored
`calls` edge means and when a call gets none; the edges keep the label Best
effort (`code_calls`, row D of `docs/extract/precision.md`). Each edge goes
from the enclosing declaration to one declared function or method of the same
module, or of another module of the repository that every build of the caller
takes from its folder (see Modules below), with `provenance: fact`, confidence 1 and the call expression as
evidence. The rows are a closed list ([ADR 0126](../adr/0126-go-calls-on-declared-types.md)): a call, value or type that no
row names claims nothing and counts among the file's unresolved calls, not in
`go_structure_unread`. `docs/lang/go-calls-audit.md` lists every other meaning
the same text can have, with a probe for each.

**The caller** is the declared function or method the call is written in. A
call in a function literal belongs to the declaration around it: the edge says
where the call is written, not that it runs when the function runs. A call in
the value of a package-level name belongs to that name, or to the file when the
name has no record (rows CW-3 and CW-5 of [callers.md](callers.md)). A function
handed over as a value is read by rows HV-1 and HV-2 there.

**Scopes**: a name means the declaration that Go's lexical scopes give it
where the call is written (Go specification, "Declarations and scope"), as
go/parser resolves it. Four places where go/parser differs from Go are
refused: a variable declared again directly in a clause of a type switch on it,
the switch's variable named in a clause's list of types, the names a function
declares after a generic type in one `type ( ... )` group, and the names that
mean a type parameter of a method's receiver. A type
declared in a function has no node, and nothing is read through it.

**Packages**: a package-level name means its one declaration among the files
of the package that can be built with the file the name is written in; two or
more, or two kinds, are not decided. Test files see the test files of their
package; for every other file a method that only a test file declares refuses
the name on that type. An imported package is read as row GS-I1 reads it, a
dot import when it is the file's only one. A `.go` file of the directory that is
not read (left out by the scanner, over the size limit, not parsed) may declare
anything: a method promoted past a type of the package, `new`, `make` and a
name some build with the caller lacks are then not decided.

**Modules**: a package of another module of the repository is read, for every
row below, when each `main` package of the repository that holds the calling
file is built with that module's folder: a `go.work` names both modules, or
the main module's `go.mod` (or that `go.work`) replaces the module's path by
the folder. A test file is built by its own module. A module that is only
required at a version, a calling file no `main` package holds, a `vendor`
folder beside the main module, and build files that turn the workspace off or
name another `go.mod` claim nothing: the published version may be built.
`docs/lang/go-calls-audit.md`, "Modules of one repository", lists the forms.
The import itself stays an edge to the external package (GS-I3, GS-I4).

**Builds**: every declaration used must be in some build with the file that
names it (see Build configurations). Where some build holds the caller
without the called method, no other method or field of the name may exist, and
no type that is not read may be embedded there. Where some build lacks a
package-level name, it must not be predeclared, and an import whose name is
not known must not have it. A file no build selects (`//go:build ignore`) is
read as one named to the go command, without its constraint.

**The compiler decides the rest**: the rows read code whose build compiles.
`x.M()` with `x` of type `**T`, say, has no meaning in Go and claims nothing;
`(*x).M()` does. `*p` of a declared pointer type `type P *T` has the type `T`.

### The type of a value

| row | form | the type it gives | refusal | status |
|---|---|---|---|---|
| GS-T1 | a receiver, parameter, result, `var x T` or constant of a written type; `T{}`, `&T{}`, `new(T)`, `make(T)`, `T(x)`, `x.(T)`, the variable of a type switch in a clause with one type; `T` one of `N`, `*N`, `p.N`, `N[...]`, a list, map, channel, function or struct type of those, or an alias of one | that type | a type of another module or a predeclared type; a type parameter; a type declared in a function; `new` or `make` where the package declares the name | `TestGoCallsOracle` |
| GS-T2 | `x := e`, `var x = e`, `a, b := e, f`, `a, b := f()`, in blocks, `if`, `for`, `switch` and `select` | the type of `e` by these rows; a later `=` changes nothing | the second value of `v, ok := ...`; `e` of a form no row names (an operator, an untyped constant, `append`) | `TestGoCallsOracle` |
| GS-T3 | `e.f`, any number of levels | the declared type of the field `f`, at the smallest depth (GS-C4) | as GS-C4; a field whose type is a type parameter | `TestGoCallsOracle` |
| GS-T4 | a package variable or constant, of the package, an import (`p.V`) or the dot import | its written type, or the type of its value | GS-T2's | `TestGoCallsOracle` |
| GS-T5 | `f()`, `p.F()`, `e.M()`, `f[T]()`, a call of a value of function type or of a function literal | the declared type of the result | a result whose type is a type parameter | `TestGoCallsOracle` |
| GS-T6 | `e[i]`, `<-e`, and the variables of `for k, v := range e`, for lists, pointers to arrays, maps and channels | the element or key type | `range` over an integer, a string or a function | `TestGoCallsOracle` |
| GS-T7 | `sync.OnceValue(f)`, `sync.OnceValues(f)` of the standard library, `f` a function literal or any value of function type these rows read | a function whose results are those of `f` | another package or variable named `sync`; `sync.OnceFunc`, which returns nothing | `TestGoCallsOracle` |

A generic type is read without its type arguments: every instance has the same
methods. A field or result whose type is a type parameter gives nothing, also
where the argument is written.

### The call

| row | form | claim | refusal | status |
|---|---|---|---|---|
| GS-C1 | `e.M(...)`, `M` declared on the type of `e` (also through an alias as the receiver) | the method `T.M` | `e` without a type by GS-T1 to GS-T6; `T.M` in several files built with the caller; a method expression `T.M(x)`; a variable holding a method or function | `TestGoCallsOracle` |
| GS-C2 | `F(...)`, `F[T](...)` | the function `F` of the package, or of the dot import | a name the function declares; a variable of function type; a conversion | `TestGoCallsOracle` |
| GS-C3 | `p.F(...)`, `p` the name of an import of the same module (GS-I1) or of one built from its folder (Modules), `F` exported | the function `F` of the imported package | as GS-C2; an import of a module that is not surely built from a folder of the repository | `TestGoCallsOracle` |
| GS-C4 | `e.M(...)`, `M` promoted from an embedded type | the method at the smallest depth, when it is the only field or method there | an embedded type that is not read, or a type whose package has a Go file the scanner leaves out, at a smaller depth; a field or a method of an interface at the smallest depth | `TestGoCallsOracle` |

A call through an interface claims nothing: which type stands behind it is
not in the code that calls. The declared results of its methods are read
(GS-T5).

## Default branch D

Claims nothing. Counted per file when the form is in the scope, in one
`info` diagnostic `go_structure_unread` (open point O-S1-4 (a)) whose
message ends with the count per form, sorted: `(form=n, form=n)`. Forms:

- `syntax_error`: declarations and imports tree-sitter recovered in a file
  go/parser rejects (GS-F2); a rejected file counts no other form.
- `lone_cr`: declarations and imports of a file whose raw bytes hold a
  lone CR (GS-F3); such a file counts no other form.
- `malformed_import_path`: imports whose path is not a valid import path
  (see Import paths).
- `receiver`: methods whose receiver GS-D4 does not read.
- `redeclaration`: every declaration of a GS-D6 group.
- `nested_module_import`: imports into a nested module's directory (GS-I3).
- `undecided_package_import`, `self_import`: imports GS-I5 refuses.
- `payload_missing`: imports of a file whose Go payload capture failed
  (`model_syntax_capture_failed`); they claim no edge, and the next run
  retries the file.

The counts of the extractor's forms are stored in `facts.GoFacts.Unread`
(cached with the file's facts); the linker adds its own and emits the
diagnostic.

## Precision stops of the investigation (all closed in the implementation)

| stop | row | observed in the investigation | The implementation change | oracle after |
|---|---|---|---|---|
| PS-S1-1 | GS-I1 | I-1 on gotify (164), realworld-gin (5), self (4112) | `ImportFiles`: another directory's test files are never targets | 0 |
| PS-S1-2 | GS-I1 | I-2 on gotify (5, 3 self edges), self (641, 33 self edges) | an external test importer sees only the package's own test files, never itself | 0 |
| PS-S1-3 | GS-I1 | I-3 on the probe | build constraints, file name ports, `_`/`.` names and package clauses filter targets | 0 |
| PS-S1-4 | GS-I3 | I-4 on the probe | nested-module directories go to D (external edge kept) | 0 |
| PS-S1-5 | GS-D3, GS-D6 | D-1, D-3 on the probe | `_@2` suffixes; redeclarations go to D | 0 |
| PS-S1-6 | GS-F2 | D-4 on the probe | a file go/parser rejects claims no declaration or import | 0 |
