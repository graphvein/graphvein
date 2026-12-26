# Go calls: every way a selector can mean something else

Source audit for the call rows of `docs/lang/go-structure.md` (section
"Calls"), written from the Go specification (language version Go 1.27), the
go command's documentation and `go/parser`'s name resolution before the code.
The rows read `f(...)`, `p.F(...)`, `x.M(...)` and `x.f.M(...)`; this table
lists what else such a text can mean.

Verdicts: **read**: the rows follow it; **refused**: the call claims nothing;
**not reachable**: the form cannot make the rows name a wrong function, with
the reason. "Probe" names the function of the fixture
`testdata/fixtures/go-calls` that holds the case (file `:` function);
`TestGoCallsOracle` compares every claim of the fixture with `go/types`,
`TestGoCallsRandom` those of random programs.

One premise holds for the whole table: the build that holds the caller
compiles. Where a name could only mean something else in code the compiler
rejects, that is no second meaning.

## Names and scopes (Declarations and scope, Blocks)

| # | Form | Verdict | Probe |
|---|---|---|---|
| S1 | a parameter, receiver, result or local of the name of a package function, type, variable or import | read: the innermost declaration in scope | scopes.go:Before, After, Hidden |
| S2 | the same name before the inner declaration, and after its block | read: the outer declaration | scopes.go:Before, After |
| S3 | `x := x.f()`: the right side uses the outer `x` | read | scopes.go:Self |
| S4 | `a, x := f()` with `x` declared in the same block: an assignment, the type stays | read: the first declaration's type | scopes.go:Redeclared |
| S5 | the variables of `if`, `for`, `switch`, `range` and `select` | read, in their implicit blocks | scopes.go:Headers |
| S6 | `switch x := v.(type)`: another type in each clause; several types, `nil` or `default`: the type of `v` | read per clause | scopes.go:Clauses |
| S6b | the variable has the name of a type or package a clause's list names (`switch user := v.(type) { case *user: }`): Go means the declaration outside, `go/parser` the variable | refused | scopes.go:ClauseOwn |
| S7 | `n, x := f()` directly in such a clause: Go assigns to the clause's `x`, `go/parser` declares a second one | refused | scopes.go:ClauseAgain |
| S8 | a type declared in a function, with the name of a package type | refused: the type has no node | scopes.go:LocalType |
| S9 | a type group in a function with a generic type: `go/parser` loses the names after it | refused by name in the whole function | scopes.go:LocalGroup |
| S10 | a type parameter (of the function, the method, the receiver, a type or an alias) with the name of a package type; `go/parser` leaves the names that mean a receiver's one without a declaration | refused, in the method's signature and body, unless the method declares the name again | generic.go:Param, Keeps.One, Keeps.Both, Keeps.Inside, Kept |
| S10b | a `type ( ... )` group of the package with a generic type: `go/parser` keeps its parameters in scope for the types after it | read as Go does | generic.go:Group |
| S11 | a predeclared name (`new`, `max`, `rune`) declared by the package | a function or variable: read as the declared one; `new`, `make` and the names of predeclared types: refused. A dot import cannot bring one: they are not exported | predeclared/p.go:Calls, Basic |
| S12 | labels, struct field names, keys of composite literals | not reachable: no call or selector starts at one | scopes.go:Labels |
| S13 | the blank identifier | not reachable: it cannot be used as a value | |
| S14 | an implicitly repeated constant (`const ( A T = iota; B )`) | read: the repeated type or value | values.go:Constants |

## Types (Types, Method declarations, Struct types)

| # | Form | Verdict | Probe |
|---|---|---|---|
| T1 | `T`, `*T`, `pkg.T`, `T[...]`, parentheses | read | types.go:Stated |
| T2 | `**T`, a pointer to a pointer through an alias | read behind `*`: `(*x).M()`; `x.M()` does not compile | types.go:Double, Dereferenced |
| T3 | alias `type A = T`, `= *T`, `= pkg.T`, `= []T`, chains, generic aliases | read: the type it denotes | types.go:Aliases |
| T4 | a method declared with an alias as receiver type | read: a method of the denoted type | types.go:AliasReceiver |
| T5 | an alias of an alias as receiver type; one that cannot be followed does not compile | read; else refused for that method name in the package | aliases/a.go:Use |
| T6 | `type A B`: the fields of `B`, not its methods; methods promoted through `B`'s embedded fields | read | types.go:Defined |
| T7 | `type A I` with `I` an interface | no claim: an interface | types.go:DefinedInterface |
| T8 | `type P *T`, also through other declared types, aliases and instances | read for fields; `*p` has the type `T` with its methods; `p.M()` does not compile | types.go:Holder.Pointer, Dereferenced |
| T9 | a parenthesised receiver `func (t (T)) M()` | refused: the method has no node, but it hides promoted ones | types.go:Parenthesised |
| T10 | a method or type declared twice in one file | refused; does not compile | |
| T11 | unnamed struct types, in fields, variables and elements | read | types.go:Holder.Unnamed |
| T12 | a type of another module, the standard library or cgo (`C.T`) | refused: nothing is known of it | outside.go:Values2 |

## Selectors (Selectors, Struct types, Uniqueness of identifiers)

| # | Form | Verdict | Probe |
|---|---|---|---|
| M1 | a promoted field or method: the shallowest depth wins | read | embed.go:Depth |
| M2 | two at the shallowest depth | does not compile, refused | |
| M3 | an embedded type that is not read, at a smaller depth than the match | refused: it may have the name | embed.go:Foreign |
| M4 | the same, at the match's depth | read: two there would not compile | embed.go:Beside |
| M5 | a field of the method's name at a smaller depth: a function value | no claim | embed.go:Field |
| M6 | an unexported field or method of another package, at a smaller depth: not visible, Go looks further | read: passed over | embed.go:Unexported |
| M7 | package `p` and its external test package `p_test` are two packages | read | sub/x_test.go:TestOutside |
| M7b | an interface embeds interfaces: their methods have the interface's own depth | read so: they come before anything deeper | embed.go:Interface |
| M8 | embedded through a pointer, an alias (the field has the alias's name) or a generic type | read | embed.go:Forms |
| M9 | an embedded interface with the name | no claim: a method of an interface | embed.go:Interface |
| M10 | a type that embeds itself through a pointer | read: each type once | embed.go:Cycle |
| M11 | method expression `T.M(x)`, `(*T).M(x)` | refused | calls.go:Expressions |
| M12 | method value `f := x.M; f()` | refused: a call of a variable | calls.go:Values |
| M13 | a field, variable, parameter or element of function type | refused: which function it holds is not known | calls.go:Values |
| M14 | a method of an interface, also through its embedded interfaces | no claim; its declared results are read | calls.go:Interfaces |

## Values (Expressions, Assignments, For statements)

| # | Form | Verdict | Probe |
|---|---|---|---|
| V0 | a variable that holds a method or function: it may be assigned another one | refused as a callee; the results of its type are read | calls.go:Values, values.go:Results |
| V1 | `T{}`, `&T{}`, `new(T)`, `make(T)`, `T(x)`, `(*T)(x)`, `x.(T)` | read: that type | values.go:Made |
| V2 | `new(x)` with a value (Go 1.26) | read: the type of `x`; the parser reads the argument as a type, so a call written in it is not found | values.go:Made, Newer |
| V3 | results of functions, methods, function values and function literals, one or several | read: the declared type | values.go:Results |
| V4 | the second value of `v, ok := m[k]`, `<-c`, `x.(T)` | refused: a boolean | values.go:CommaOk |
| V5 | elements of slices, arrays, pointers to arrays, maps, channels | read | values.go:Elements |
| V6 | `range` over them, keys of maps included | read | values.go:Ranges |
| V7 | `range` over an integer, a string or a function | refused | values.go:Ranges |
| V8 | `*p`, `&v`, `v[a:b]`, parentheses | read | values.go:Made |
| V9 | operators, untyped constants, other builtins (`append`, `min`) | refused | values.go:Others |
| V10 | package variables: the declared type, else the type of the value; several from one call | read | values.go:Package |
| V11 | a type, alias, variable or method that depends on itself, and anything nested 10,000 deep | refused; most of it does not compile | `TestGoCallsSelfReference` |
| V12 | a composite literal without its type inside another (`[]T{{}}`) | not reachable: no selector can follow it | |

## Generics (Type parameter declarations, Instantiations)

| # | Form | Verdict | Probe |
|---|---|---|---|
| G1 | a method of a value whose type is a type parameter | refused | generic.go:Param |
| G2 | a field, element or result whose type is a type parameter (`Box[T].V`) | refused: the type argument is not followed | generic.go:FieldOf |
| G3 | `T[A]` as receiver, field, result or embedded type | read as `T`: every instance has the same methods | generic.go:Instances |
| G4 | `f[A](x)`, `pkg.F[A](x)`, `x.M[A](y)` (Go 1.27: methods with type parameters) | read; a method with type parameters is not: the tree-sitter grammar does not know the form. The method and the calls in it are lost, in some files the other declarations too | generic.go:Explicit, method.go:Mapped |
| G5 | a constraint with one type: its methods cannot be called, its elements can | refused, as G1 | generic.go:Core |

## Packages, modules and builds

| # | Form | Verdict | Probe |
|---|---|---|---|
| P1 | an import whose package name is not the last element of its path | read: the package clause | outside.go:Named2 |
| P2 | an import of another module, whose name the repository does not state | refused; a package variable of the same name in another build is not taken for it | builds/names.go:Use |
| P3 | a dot import of the module | read, when it is the file's only one | dot/d.go:Use, dot/two.go:Two |
| P4 | a package row GS-I5 refuses, imported | refused | broken/use.go:Broken |
| P5 | a package of another module of the repository | read when every build surely uses its folder, else refused: next table | outside.go:OtherModule |
| P6 | `vendor` | not reachable: the scanner does not read it | |
| P7 | declarations that differ by build: which one is meant depends on the caller's builds | read when only one is ever built with the file that uses the name, else refused | builds/b.go:Variants, b_linux.go:OnLinux |
| P8 | a method some builds with the caller lack, where another method, field or unread type would take its place | refused | builds/b.go:Promoted |
| P9 | a name some builds lack, where a predeclared name or an import may take its place | refused | builds/b_windows.go:OnWindows, `go-structure` calls/builds/caller.go:Builtin |
| P10 | a method that only a `_test.go` file declares, seen from a file that is no test | refused, also for the promoted method it hides in the test build | sub/s.go:Hidden |
| P11 | a file no build selects (`//go:build ignore`) | read as a program of its own | builds/gen.go:main |
| P12 | `//go:linkname`, a function without a body, assembly | not reachable: the declared function is what the text calls | calls.go:Bodyless |
| P13 | `//line` directives | not reachable: positions are read without them | |
| P14 | a Go file that is not read: left out by the scanner (`.gitignore`, not UTF-8), over the size limit, not parsed in time, or rejected by `go/parser` | refused where a method promoted past a type of that package is meant, for `new` and `make`, and for a name some build with the caller lacks | `TestGoCallsUnreadFile`, `TestGoCallsFileWithoutPayload` |
| P15 | a module path that is also a standard library path | not visible: a known gap of row GS-I1 | |

## Modules of one repository

Which copy of a module a build uses is decided by the module the build starts
in (the main module) or its workspace, never by the module that holds the
import (Go Modules Reference, "replace directives", "Workspaces", "Vendoring",
"Resolving a package to a module"). "Every build" below means the builds of
every `main` package of the repository that holds the calling file; a test
file is built by its own module. The probes are folders of the fixture
`testdata/fixtures/go-modules`; `TestGoCallsModules` asks the go command which
folder each build uses.

| # | Form | Verdict | Probe |
|---|---|---|---|
| W1 | a `go.work` whose `use` lines name the main module and the imported one | read: both folders are built | work |
| W2 | a `replace` of the module's path by its folder in the main module's `go.mod`, or in the `go.work` that uses it | read | replaced, workreplace |
| W3 | only `require`d, at a version | refused: the published version is built, not the folder | required |
| W4 | a `replace` in the module that holds the import, not in the main module: Go ignores it | refused | ignored |
| W5 | replaced or used in one main module and not in another that holds the same file | refused | partial |
| W6 | no `main` package of the repository holds the calling file (a library) | refused: a program elsewhere builds the published version; a test file is read by its own module | library |
| W7 | several `go.work` files | the nearest one above the main module decides; one that does not name the main module is no workspace of it | nested |
| W8 | `GOWORK=off` in a build file of the repository (Makefile, Dockerfile, shell script, YAML) | the `go.work` counts only where the `go.mod` files say the same. In front of a command that builds no program of the repository (`go mod tidy`, `go install x@v`) it changes nothing | `TestGoModuleRelation` |
| W9 | `-modfile` in such a file | refused: another `go.mod` may be used, unless the file it names is in the repository and belongs to another module (a tool's) | `TestGoModuleRelation` |
| W10 | a `vendor` folder beside the main module's `go.mod` or its `go.work` | refused: the vendored copy is built | `TestGoCallsVendoredModule` |
| W11 | a `replace` for one version, or two for one path | the one of the required version comes first; one that leads elsewhere refuses | versions |
| W12 | a module path with a version suffix (`example.test/lib/v2`), in a folder of any name | read by the path `go.mod` states | suffix |
| W13 | a module inside another module's folder | the longest module path that holds the import path, and the folder's nearest `go.mod`, must be the same module | inner |
| W14 | a longer module path that is required and has no folder in the repository | refused: that module may hold the package | longer |
| W15 | two folders with one module path | refused | twice |
| W16 | a folder whose `go.mod` states another path than the `replace` | refused | renamed |
| W17 | the import path of the main module itself, replaced or required elsewhere | not reachable: a main module is its own folder | |
| W18 | settings outside the repository: `go env -w`, variables of the shell, a `go.work` that is ignored | not visible: the committed files are read | |

## The call itself

| # | Form | Verdict | Probe |
|---|---|---|---|
| C1 | a call in a function literal | read, for the declaration around it: the row says where the call is written, not when it runs | calls.go:Literals |
| C2 | a call in a function literal of a package variable | no claim: no declaration of a function is around it | calls.go:table |
| C3 | `defer x.M()`, `go x.M()` | read as any call | calls.go:Later |
| C4 | a chain `a.B().C()`: calls that start at one place | read: each call by its own span | calls.go:Chained |
| C5 | a conversion `T(x)` and a call of a builtin | no claim | calls.go:Conversions |
