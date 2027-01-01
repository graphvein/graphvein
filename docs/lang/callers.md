# Callers: which record calls, creates or hands over a function

Status: contract of ADR 0148 (`extractors-73`). The rows are kept 1:1 with
`CallerRows` in `internal/lang/typescript/callers.go` (rows CW and NX) and
`internal/lang/golang/callers.go` (rows HV) by `TestCallerContract` in both
packages (rows WK: `TestWalkRows` in `internal/traverse`), which also check that the fixtures `testdata/fixtures/ts-callers`
and `testdata/fixtures/go-callers` reach every row. The oracles are the
TypeScript compiler (`TestCallerOracle`, opt-in) and `go/types`
(`TestGoCallsOracle`), both over those fixtures only.

Which function a call *reaches* is decided elsewhere and is not changed here:
[typescript-resolution.md](typescript-resolution.md) for TypeScript and
JavaScript, [go-structure.md](go-structure.md) for Go,
[python-structure.md](python-structure.md) and
[python-resolution.md](python-resolution.md) for Python,
[rust-resolution.md](rust-resolution.md) for Rust. This page says which record
is the *source* of the edge, what `new X()` reaches, and what a function
handed over as a value gives.

## The source of a call

A `calls` edge starts at the innermost record that holds the code. It says
where the call is written, not when it runs.

| row | where the call is written | source of the edge | refusal | status |
|---|---|---|---|---|
| CW-1 | in the body of a function or method with a record, also in the functions without a name inside it | that function or method | - | oracle (the target), fixture (the source) |
| CW-2 | TypeScript and JavaScript: in a function without a name that is written in the registration of a route, a remote procedure, a handler of an Electron message, a server action, a CLI command or an MCP tool: in the argument list of the call that registers, at any depth, so also inside a wrapper (`router.get("/a", wrap(async () => { ... }))`, `export const GET = withAuth(async () => { ... })` in a Next.js route file). For a remote procedure also in the earlier calls of its chain, which all build that procedure (`.use(async ({ next }) => { ... }).query(...)`). For a CLI command also in its own `.action(...)`: the last one between its `.command(...)` and the next one of the chain | the record of the registration, the innermost one when registrations hold each other; every record when one registration makes several. A named function around the registration stays a source too | a call in the registration itself (`wrap(...)`) runs when the route is registered: the rows below; a declaration with a record inside the registration keeps its calls; a function in another call of the same chain (`.use(...)` before `.get("/a", ...)`, `.all(...)` between two methods, `.action(...)` of the program before its first `.command(...)`, a parser handed to `.option(...)`), and a registration without a record (a path that is not in the code, a list of paths in Express): the rows below | fixture |
| CW-3 | in the value of a constant or variable with a record: an exported one (TS-D11, GS-D7, GS-D8), also in its functions without a name | that variable or constant. In Go, one value for several names belongs to the first name with a record | a name without a record: CW-5 | oracle, fixture |
| CW-4 | TypeScript and JavaScript: in a field's initializer, a static block, the `extends` clause or a decorator of a class with a record. Python: in the body of a class outside its methods | the class | - | oracle, fixture |
| CW-5 | anywhere else in a file: a statement of the module, the value of a name without a record. Python: also a decorator, a parameter's default value and the base classes of a declaration of the module | the file | - | oracle, fixture |
| CW-6 | TypeScript and JavaScript: in the default value of a parameter of a function or method with a record | that function or method | a function written in the default value: CW-U | oracle, fixture |
| CW-U | in code no row reads: a namespace block, an enum's value, the members of a class without a name, a function inside a default value or a decorator, an expression the parser misreads, a file with a syntax error | none; the calls are counted in the file node's attribute `calls_not_read`, and the answers about callers say so | - | fixture |

A call that these rows give a source and whose target is not found is one of
the file's unresolved calls, as before; its site names the same source.

## `new X()` in TypeScript and JavaScript

`new X()` gives a `calls` edge to the class `X`, whether or not the class
declares a constructor; its evidence is the `new` expression. A question about
the callers of the method `constructor` (Python: `__init__`) is answered with
those of its class. In Python `X()` gives the same edge (rows of
[python-resolution.md](python-resolution.md)).

| row | form | claim | refusal | status |
|---|---|---|---|---|
| NX-1 | `new C()`, `C` bound by the scopes of the file to a class declaration, or to the name of a class expression inside it, never written | the class | a name written after its declaration, declared twice, or bound to a parameter, a variable or an enum | oracle |
| NX-2 | `new C()`, `new ns.C()`, `C` or `ns` an import (or a CommonJS require binding) | the class, or the function, that the module exports under the name; a class when an interface of the same name merges with it | an export of another kind (a constant that holds a class); an ambiguous export; a member that the file writes (TSX-26) | oracle |
| NX-3 | `new F()`, `F` bound to a function of the file, never written | the function: it is used as a constructor | - | oracle |
| NX-4 | `class S extends P`, `P` no built-in class such as `Error` | the class node of `S` holds what the code names after `extends` in the attribute `parent_constructor`: `new S()` also runs a constructor of `P`, and no call of it is stored | an expression that is no name: `an expression` | fixture |
| NX-U | any other form: `new this.x()`, `new (f())()`, a member of an object | none: one of the file's unresolved calls; a global constructor (`Date`, `URL`) and one of a package count as calls to code outside the repository | - | fixture |

The constructor that a class inherits is not followed: the edge goes to the
class that the code names. The tables of a route that creates a class of row
NX-4 are therefore not complete (`tables_read_complete` is false), and the
answer about the callers of a constructor says how many classes extend its
class, compared by name. Python has no such attribute: what
`class S(P)` inherits is not said.

## What a walk follows

Every answer that follows calls over more than one step (callers, impact,
change impact, the chain, the flow, the tables, the outside systems and the
shared code of a route, what stands in front of a call) uses
`traverse.FromCreated`; `TestConsumers` in `internal/traverse` lists them.

| row | reached through a call | what the walk follows from it | what it leaves out |
|---|---|---|---|
| WK-1 | a class: `new X()` calls it, or a field, a static block or a decorator of it makes a call (CW-4) | its constructor, and what creates it when the walk came from the constructor | the calls of the class itself, in both directions, and its other methods. A function that a field holds (`remove = async () => { ... }`) runs when something calls it, never because the class is created. A field that does call at creation (`x = load()`) is left out too; the walk says so: "? not modelled: calls in fields and static blocks of a class are not followed", and the tables of the route are not complete |
| WK-2 | a file: a statement at its top level makes the call (CW-5) | what runs the file | the files that import it: they do not use the function. Change impact follows `imports` from a changed file only (row I10 of [change impact](../contract/claims/change-impact.md)) |

A class or file that the walk reaches in another way too (its constructor
calls the function as well; the file imports the one asked for) is followed as
before. A class without an incoming call ends the walk; so does a constant or a
variable, and both get the end line that a function gets.

## A Go function handed over as a value

`passes_function` says that the code hands a function to something else, which
may call it. The call itself is not modelled. TypeScript and JavaScript have
rows PF1 to PF3 of [typescript-bridges.md](typescript-bridges.md). The file
node's attribute `handed_over` holds, by the line and column of each such
place, what takes the function as the code writes it (`m.Post`,
`cli.Command.Action`). It names nothing for the key of a map or an index, nor for
a key that the package or the function also declares as a value: only the type
could say which of the two it is.

| row | form | claim | refusal | status |
|---|---|---|---|---|
| HV-1 | an argument of a call or conversion: `F`, `F[T]`, `p.F`, or a method value `e.M` | `passes_function` from the source of rows CW-1, CW-3 and CW-5 to the function or method that the name means by rows GS-C1 to GS-C4 | HV-U | oracle |
| HV-2 | the same name as a field's value or an element of a composite literal, at any depth | as HV-1 | HV-U | oracle |
| HV-U | a variable, a parameter or a field that holds a function; a method of an interface; a method expression `T.M`; what GS-C1 to GS-C4 refuse; a function assigned or returned | nothing | - | fixture |

## Known gaps

- A function that is only assigned or returned (`x.Handler = f`, `return f`)
  has no edge.
- Java, C# and Dart have no `calls` edges ([best-effort.md](best-effort.md)).
- The members of a class without a name (`const A = class { ... }`) have no
  record, so their calls are only counted.
