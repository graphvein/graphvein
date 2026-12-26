# Entry points in Go: cobra commands and Go MCP SDK tools

T104 (ADR 0103 and its Revisions 1, 2 and 4); extractors-68. The shared
record shapes, identities and diagnostic codes are rows EF-1..EF-11 of
[entry-points.md](entry-points.md); this file is the Go family's claim
table: cobra (`github.com/spf13/cobra`), and the two Go MCP SDKs,
`github.com/modelcontextprotocol/go-sdk` (`library: mcp_go`) and
`github.com/mark3labs/mcp-go` (`library: mcp_go_mark3labs`).

Versions: the rows apply to the version the build selects (toolchain
rows GT-12..GT-24 below: the main module's `go.mod` requirement with
module graph pruning, a `go.work` in the repository resolved by MVS,
`vendor/modules.txt` only when it agrees with `go.mod`; a replace, an
exclude or no pruning: unknown), and only at the releases the library API
audit read (section "API audit" below: cobra v1.0.0 to v1.10.2, go-sdk
v1.8.0-pre.1 to v1.9.1, mark3labs/mcp-go v0.44.0 to v1.8.0, every release
in those ranges). A release inside an audited behaviour line that the
audit did not read gives the version-dependent claims only in the inferred
tier (EA-2); an MCP registration of a module whose version is outside or
unknown keeps its name with `handler: unproven` and `version_basis:
unknown`, and no panic, shadowing or hint verdict beyond the literal
fields.

Code: `internal/extract/entry/pass_go.go`, `pass_go_occ.go`,
`pass_go_versions.go`, `pass_go_api.go` and `pass_go_toolchain.go`
(`GoTable`, the link pass, the audit tables) over the cached Go entry
syntax (`GoFacts.Entry` and `GoFacts.Predeclared`, payload version 22,
`internal/lang/golang/entry.go` and `entry_grammar.go`, "Payload" below); which
value is a command or a server, and which file belongs to which module, is
decided at link time.

Proof rules shared by both tables:

- A package is the library only through an import whose path is the
  library's (an alias is followed; a local name in scope that shadows the
  import is not the package: a local is in scope from the end of its
  declaration to the end of the block declaring it). A method name alone
  proves nothing.
- A value is proven when it is a literal or call of a row, a local bound
  exactly once in its function (no other assignment, also none from a
  function literal) to a proven value, or a package-level var of the own
  package declared with a proven value and assigned nowhere in the
  package. A call of a module function proves its result only through
  ECB-K2, and each call is a new object.
- Closed world: an object (a command object, a server, a tool definition)
  is proven only when every occurrence of a name holding it in the
  module's non-test files is an occurrence the source audit lists: a
  method call with the name as receiver (each type's read and harmless
  methods), a selector store to a field of the type, a registration or
  serving argument, an argument of a module function whose parameter is
  itself closed (and, for a server, declared with the server's type), the
  ECB-K2 factory's return (for a server, a return from a function whose
  declared result is the server's type, or from the `getServer` function
  of go-sdk's HTTP handlers), and a read of a value-typed field. Any other
  occurrence (a copy, an address, a store through `*p` or an index, a
  method value, an element of a composite other than a command table's
  (ECB-K4), a conversion, a comparison other than `==`, `!=` and an
  expression switch whose case values are proven objects, a call of a
  function the audit does not list) makes the object unproven:
  a command object gets no node (ECB-K1 refusal) and its subtree is not
  reached; a server's tools keep their names with `handler: unproven` and `runtime_changed_unknown`; a tool definition is not read
  (`mcp_tool_name_dynamic`). A non-test file of the module without
  captured syntax that names a package-level object (`GoFacts.Names`)
  refuses it too.
- A value is proven to be no command or server when the syntax states its
  type and that type is a concrete module type (no interface) whose
  embedded fields are again such types. Any other value that is not one
  proven object (a struct field, a range variable, a struct that embeds a
  library type or an interface, an interface or type parameter, an index
  or call result) may be any command or server of the module: a write,
  removal or registration on it in any non-test file of the module, with
  or without a library import, is module-wide (the refusals below say "on
  an unproven target"). Writes are read in every spelling: selector
  stores at any depth, the address of a field also of a value that is no
  name (`&x.Root().Use`, T147 review, A6) and inside tuple assignments, index stores into a
  read field, `*p = v` as the next rule states, method values of read
  methods, calls through interfaces. The refusal of a store holds in the
  module of the store and in every module of the repository whose build
  compiles that module and whose packages reach the store's package through
  their imports, when the store can name a command: in a function with type
  parameters or types of its own, or in a package that reaches cobra (T147
  review, A5).
- A store `*p = v` may write a whole command (T126, T147), except when one
  of these holds (`*p += v` and `*p++` never do: no struct has the
  operator):
  - `p`'s type, or the type of `v`, is read from the repository's own
    declarations and holds no command by value. Read are: a name, by its
    innermost declaration in scope (a parameter, receiver, result or var of
    a stated type, the value it is declared with, the key or element a
    range clause binds, or a pointer the function assigns to a name it
    declares once, parameters and results counted); a field written in its
    struct; an element of a slice, array or map; the declared result of a
    module function or method; `new`, `make`, `append`, `&x`, `*x`,
    `(*T)(v)` and a composite literal. A name of the function's own types or
    type parameters is never the package's type of that name, and a field
    of a generic struct has no type here (T147 review, A3).
  - A type holds no command by value when it is a reference type, a
    predeclared type, a library type other than cobra's `Command`, a
    generic type whose every type argument is such a type, or an array of
    or a struct, named or anonymous, whose every field, embedded or not, is
    such a type. A type of another module the repository holds is read where
    it is declared, so an alias of `cobra.Command` there is one (T147
    review, A4). A library type needs no look inside: a proven command is a
    whole literal held by names only, never a part of another value. (Every
    message protoc-gen-go writes has a `protoimpl.MessageState` field and a
    `Reset` that stores `*x = T{}`.) Known gap: a module outside the
    repository that declares an alias of `cobra.Command` is not seen.
  - `p` is `&x` of a name, a field or an element, or a local bound once to
    one: the closed world refuses the address of a name that holds a
    command. Or `p` is a function's parameter that nothing in the function
    assigns or shadows, and every use of the function in the repository's
    non-test files is a call the pass reads that passes `nil`, such a
    pointer or one of a type above (`func set[T any](p *T, v T)`). Neither
    holds for a name whose own address is taken in the function (`&p`: it
    may be written through it; T147 review, A1).
- A string is a string literal or a constant of the own package or of a
  module package (`pkg.Name`) whose value is a string literal or `+` of
  such strings.
- A handler is a function of the own package (`f`), of a module package
  (`pkg.F`), or a method value `x.M` whose receiver type is stated by the
  syntax: the enclosing method's receiver, a parameter or var of a declared
  type, a local bound once to `T{..}`, `&T{..}` or to a call of a function
  whose single declared result is `T` or `*T`. The handler identity is that
  function's or method's node.
- Exits of a function are its `return` statements, its calls of
  `panic`, `os.Exit`, `syscall.Exit`, `runtime.Goexit`, `log.Fatal*` and
  `log.Panic*` (also on a stated `*log.Logger`), a loop nothing ends and
  `select {}` (section "Grammar audit"), and for each table
  its root events: cobra's `Execute*`; go-sdk `Server.Run`, mark3labs
  `ServeStdio` and `Listen`/`Start` of the stdio, SSE and streamable HTTP
  servers built from a server (the program serves there until it ends). A
  call of a module function is an exit of the caller when the callee's
  straight-line part holds an exit other than `return` or a root event,
  and an exit on some paths when the callee holds one anywhere,
  transitively. Calls that may exit or block (`cobra.CheckErr`, a
  receive, a `select` with cases, a loop that may end, a call the
  dependency audit lists as one that exits or blocks, a call of code
  outside the repository and the audits, of a function value or of code
  the payload does not hold: sections "Grammar audit" and "Dependency
  audit") are exits on some paths. A statement
  after an exit of the straight-line part is dead: a registration or
  store there, or in a function called only from such places, is not
  claimed. So is a statement the body's control-flow graph does not reach
  (labels, `goto`, `break` and `continue` with or without a label,
  `fallthrough`, `return`, `if`, `for`, `switch` with and without a
  matching clause, `select`; a statement holding an exit or a call of a
  module function that always exits passes control nowhere, unless it is
  inside a `go` or `defer` statement): a registration after a `goto` that
  jumps over it, or after a return or exit in every branch, is not
  claimed in either tier, and neither is a function literal written
  there.
- A root event serves only when it runs on a goroutine the program waits
  for: not inside a `defer` statement, not inside a `go` statement unless
  its function then waits forever (the first exit or call that may end or
  block after the `go` statement, in its straight-line part, is
  `select {}`, a loop nothing ends or `runtime.Goexit`), in a function
  literal only when the literal is called where it is written (a literal
  handed on, a callback to any API, may run later, elsewhere or never),
  and in a declaration only when it is `main` or `init`, an exported
  function or method of a package other than `main`, or called from such
  code outside `go` and `defer` statements where its flow graph reaches.
  A cobra root is claimed only from an `Execute*` that serves.
- A registration is unconditional when it is in the straight-line part of
  its function's body (not in a branch, loop, `go`, `defer` or function
  literal, nor in the right operand of `&&` or `||`, which runs only when
  the left one does not decide the result: grammar row GG-116; the
  function value and arguments of a `go` or `defer` statement's call are
  evaluated where the statement is written and belong to its block), and
  after no exit in a branch, loop or case and no exit on
  some paths: an early exit may skip it; in a root function only exits
  after its root event count, `main` included), its function's flow graph reaches it, its
  file is selected by every build (no
  `//go:build` or `// +build` line, no `_GOOS` or `_GOARCH` file name
  suffix, no `import "C"`), and the function is a root function (it calls
  `Execute*` on the root, creates the parent command or the server, calls
  a module function whose straight-line part reaches the root event, or
  is `main` or `init`) or is called in the straight-line part of a root
  function, transitively through calls of own-package or module functions
  and of methods of a type stated by the syntax, never through a function
  of a build-constrained file. Every other registration is `conditional`.
  "Conditional" means some serving run lacks the registration: a run that
  ends before its root event is no serving run. So an exit that ends the
  program wherever it does not return makes no later registration
  conditional, in a branch, loop or case or as a call that may exit:
  `os.Exit` and `syscall.Exit` anywhere; `panic`, `log.Fatal*`,
  `log.Panic*`, the same methods of a `*log.Logger` and `cobra.CheckErr`
  in `main` or an `init` function without a `defer` statement (no
  deferred call can recover there); a call of a module function every
  exit of which, other than a return, is such an exit (transitively, a
  function with a `defer` statement on the way recovering nothing that
  panics), outside `go` and `defer` statements. A `return` in a branch
  (the function goes on, the program serves) and a panic a deferred call
  may recover still make what follows conditional (grammar rows GG-70,
  GG-95, GG-140..GG-147, GG-149).
  A `goto` in a function (or a kind the grammar audit does not list)
  leaves it without a proven statement order: every registration in it
  that its flow graph reaches is conditional. In the inferred tier a registration that is conditional
  only through calls the pass cannot follow (code outside the repository,
  function values, interface methods, methods of values of no stated
  type) is unconditional under EA-5.
- A registration no run makes claims nothing, in either tier (T104
  review RG, A6; `pass_go_runs.go`): one in a declaration no entry point
  reaches (an entry point is `main` of package `main`, an `init`
  function, and code outside the module or the payload: an exported
  function or method, a function or method used as a value anywhere in
  the package (a method: in the module), one called where the payload
  keeps no call record, a package-level function literal), through the
  calls of code that runs (a call resolved to a declaration, a method call
  the pass does not resolve: every method of that name; a call of a name
  declared in several files that different builds select: each of them);
  one in a function literal bound to a local that is never called and
  only discarded (`_ = lit`); one behind the literal that decides `&&` or
  `||` (`false && f()`), in a function body, in a function literal there
  (also one called where it is written) and in a package-level
  variable's initializer (a call or a function literal there; T104
  verification VF, A5 and A6); one in a deferred call, a deferred function
  literal (parenthesized or not) or reached only through a deferred call,
  in a function whose straight-line part holds a root event, directly or
  through a helper (it runs when that function returns, after the event;
  for mark3labs a deferred `AddTool` after the server is served; VF A7).
  A function referenced as a value anywhere stays reachable
  (conditional).
- Initialization order (toolchain row GT-9; review RG, A3): Go initializes
  the package variables, then runs the `init` functions of each package
  (imported packages first; within a package by file name, then
  declaration order), then `main`. Within a package the go command
  presents the files without cgo by name, then the files importing `"C"`
  by name (`go list` `GoFiles`, then `CgoFiles`; T104 second review RG2,
  A2), and a build without cgo leaves the latter out: their `init`
  functions run after every other `init` of the package, whatever their
  names, and only in builds with cgo (their registrations conditional,
  GT-7). The order is per program (the main
  package and the packages it imports, transitively): root events of
  another program of the module never run in it (VF A8). A root event in
  an `init` function serves only what was registered before it: a
  registration every entry point of which runs after such an `init` is
  not served by it, and claims nothing when no root event of a program
  that runs it may run after it; with a later root event (in `main`, in a
  later `init`, in code outside the module) it is conditional at best.
- Declarations are selected per build exactly as registrations are
  (toolchain rows GT-2..GT-8; VF A2): a file no build selects (`//go:build
  ignore`, `testdata`, a leading `_` or `.`, a test file for a production
  claim) declares nothing; a type, function, method, variable or constant
  declared in several files that different builds select is read by a
  rule only when every declaration gives the same answer (the schema
  inference fails for every one, or accepts every one); a rule that needs
  the one declaration (a field's type, a callee's body, a variable's
  stated type) reads none and claims what it claims for an unknown one
  (a call of such a function may exit or block in both tiers).
  A check that fails in the builds selecting one declaration only is no
  fact for any build: the registration is refused in both tiers and no
  startup panic is claimed.
- A name is exported when its first character is a Unicode upper-case
  letter (Go specification, "Exported identifiers": `unicode.IsUpper`), as
  `reflect.StructField.IsExported` and `go/token.IsExported` decide; every
  rule that asks it (the schema inference's fields, the entry points of
  the run analysis, the closed world's uncaptured files) uses that rule
  (VF A1).
- A verdict between registrations (a shadowing, a duplicate panic) needs
  both proven to run in straight-line order in one function (not
  deferred, not in a function literal, not conditional where the row says
  so) and every change of the command or tool set between them proven
  absent: no call between them of a method that changes the tool set
  (other than a registration of another proven name), of a module
  function that reaches one (or, for a server held in a field, of any
  module function), and no run-time removal of the name.
- Registration-time and startup checks (the library's checks at
  registration or at startup: cobra's group check, go-sdk's `NewServer`,
  schema and inference checks, mark3labs' `x-mcp-header` check, and the
  checks of the calls the dependency audit lists as panicking on a failed
  check: pflag's flag definitions, cobra's flag groups, go-sdk's resource
  URIs; section "Startup checks") are read from literal syntax only. A
  check counts when it may run on some serving run: every check the pass
  does not prove to run on no run before the root event (after an exit of
  its function's straight-line part or the root event, in a function
  called only from there, in a function literal no path reaches), whether
  it runs on every serving run or only on some. A check proven to pass is
  a fact; a check proven to fail on every run that reaches it refuses as
  ECB-P2 and EMG-P2 say (a flag defined twice, a conditional self-add or
  failing group ID, a conditional failing registration: the handlers of
  its program or server unproven in both tiers); a check the pass does
  not evaluate (its inputs are repository code the rows do not trace, or
  it may run more than once: a flag definition in a loop) gives `handler:
  unproven` in the fact tier for the claims it guards: the registration
  itself and every claim of its program (cobra) or of its server (MCP:
  the server's registrations and those of unproven server identity; an
  audited call's check: every server of its program). Where the syntax
  fixes the check's inputs the pass evaluates it: a range over a literal
  slice or array of string literals or constants is unrolled (one
  definition per element, when every iteration runs it and nothing
  leaves the loop but its range). A
  program is a main package of the module with the module packages its
  imports reach, transitively; an audited call's check guards the claims
  made in the packages of every program whose import closure holds the
  check's package (a library package several programs reach guards each
  of them; a package no main package of the module reaches is guarded by
  the whole module). In the inferred tier those claims keep their handler
  under EA-3.
- Middleware and hooks that may change the listed tools or the handler
  that runs withdraw the handler edges (`handler: unproven`) of the tools
  they reach, and those that may change the listing also mark them `runtime_changed_unknown` (EMG-H1, EMG-U1). In the inferred tier the
  middleware and hooks the audit lists pass each call to the registered
  handler (EA-4): the handler edge is kept, inferred. A server's own
  options are read on every path by which the pass proves the server
  (EMG-K1: a constructor call, a local or package var bound to one, a
  parameter, a struct field, a module function's result): the options of
  every construction the path proves, joined. Where the construction or
  its options are not proven (a field with a write the rows do not trace,
  a parameter with a call they do not resolve, a var declared without a
  value, a dependency's result, a spread or an option value that is no
  call of a function of the server package), middleware and hooks are
  unknown: `handler: unproven` and `runtime_changed_unknown` in the fact tier, the handler under EA-4 in the inferred tier.

- The argument vector: a root's dispatch (which handler runs for a
  command's path, and whether the command runs anything) rests on cobra
  parsing the program's own arguments (`ExecuteC` parses `os.Args[1:]`).
  Code outside the repository (a dependency's `init`, a module a replace
  names outside the indexed directory) may rewrite `os.Args` before the
  root event (T104 verification VF2, B1), so the fact tier claims a
  command's existence, path, aliases, hidden and deprecated flags and
  conditionality only: `handler: unproven` and `runnable_unknown`; the
  inferred tier states the handler and `runnable` under EA-6 (developer
  decision 2026-12-08, as for TypeScript; MCP tools are not routed by the
  arguments and are unaffected). `SetArgs` on
  the root (or on an unproven target of the module), whatever its
  argument, gives the program's commands `handler: unproven` (the program
  runs a fixed list); read-only uses (help, usage, completion generation)
  are not parses. `os.Args` is accepted only read (T104 second review
  RG2, A1; stdlib audit row GS-3879): an index whose element is read (not
  assigned to, not addressed), `len` and `cap` (the builtins: no local
  and no package-level var, const, type or func of that name in any file
  of the package, VF2 A1), a range over it, a
  comparison, and `os.Args` itself passed to `fmt`'s print functions and
  `Errorf`, `strings.Join`, `slices.Contains` or `slices.Index` (they only
  read it). Any other use in a non-test file of the module (a store to
  it or to an element in any assignment form: `=`, an op-assignment, a
  tuple, a range clause's or a select receive's target, `++` and `--`,
  also through `copy`; a slice of it,
  which shares its backing array; a binding of it or of a slice of it to
  a name; its address; passing it, spread or not, to any other function,
  a function value named like a builtin included;
  returning it; a conversion, a send, an element of a composite; a dot
  import of `os`), or in a non-test file of another module of the
  repository that the module's build compiles (a module a replace of the
  main `go.mod` names by a directory of the repository; in workspace
  mode every module the `go.work` uses and every module its replaces or
  the used modules' replaces name so; VF2 A3), leaves the module's
  command dispatch unproven: every
  handler of its programs `handler: unproven` in both tiers (a write
  visible in the repository is never covered by an assumption, EA-6 is
  for writes outside it). The capture keeps every file that passes or
  returns an `x.Args` selector (payload version 21) and records the
  targets of every assignment form that are not names as stores (payload
  version 22).
- Files the go command never builds are not part of the program: a file
  under a `testdata` directory, a file or directory named with a leading
  `_` or `.`, a file constrained by `//go:build ignore`, a file whose
  constraint and file name suffix no configuration satisfies (`linux &&
  windows`), a file importing `"C"` whose constraint excludes cgo
  (`//go:build !cgo`: the go command leaves out a cgo file in every build
  without cgo). Neither what such a file registers nor what it declares or
  names changes a claim of the files beside it (VF2 C1). Files only some
  builds select (build constraints, `_GOOS`/`_GOARCH` suffixes, cgo) are
  configured code: what they register is conditional.
- A field the rows cannot prove is never stated as its default: cobra
  `aliases`, `hidden`, `deprecated` and `runnable` carry an `_unknown`
  marker (`aliases_unknown`, `hidden_unknown`, `deprecated_unknown`,
  `runnable_unknown`) and the shared builder omits the field;
  `default_commands`, a tool's `title`, `read_only` and `destructive`
  are absent when not proven; a tool's `runtime_changed` is not proven
  `false` for a test file's own server or a version outside the read range (EMG-U1's scan reads neither), nor either way for a tool hooks, listing middleware or an escaped server reach (review RG D2): it carries `runtime_changed_unknown` and the builder omits the field.

Test files (`scope: test`, EF-8) are not part of the program: their
occurrences, registrations, stores, removals, roots and clashes never
change a production claim. A test file that imports a library is read for
its own servers only (a tool registered on a server created in the test
file is claimed with `scope: test`). Such a test tool is judged on its
package's test build: the middleware and hooks of the module's non-test
files and of the test files of its directory (EMG-H1) reach it as they
reach a production server.

## Claim contract

### cobra

| id | form | claim | refusal / unknown |
|---|---|---|---|
| ECB-K1 | `&cobra.Command{Use: "<lit>", ...}` or `cobra.Command{...}` literal | a command object; name = `Use` up to its first space (cobra `Name()`, command.go:1541) | `Use` absent, not a string literal, empty before its first space, a store `x.Use = ...` (also in a tuple assignment) on the object or on an unproven target of the module, or the object unproven by the closed world (a copy, an address, `*p = ..`, a method value, ...): no node, one `cli_name_dynamic` diagnostic per literal, its subtree not reached; the diagnostic names the file and line that decide it (T147): "the cobra command at line 12 is not read: cmd/root.go line 40 stores through a pointer that may point to this command" |
| ECB-K2 | a function or method whose first declared result is `*cobra.Command` and whose every return (outside function literals) returns as first value one local bound once to an ECB-K1 literal, or one such literal directly (a single return), or `nil` (at least one is not `nil`) | each call's first result is a new object with the literal's fields and what the function does to it (gh's `NewCmdX(f)`, `NewCmdRoot`); children, stores and removals on one call's result belong to that call's object only | any other return (a call, a parameter, two locals, a reassigned local): the call's result is not proven |
| ECB-K3 | a proven object on which `Execute()`, `ExecuteC()`, `ExecuteContext(ctx)` or `ExecuteContextC(ctx)` is called in a non-test file, and that is no `AddCommand` argument (of a proven object or of an unproven target) | the program root: a `cli_command` with empty path, `program` = its name; each such object is a root (several roots per module are kept; one per factory literal); the function calling it, and a function whose straight-line part calls such a function, is a root function | objects reached from no root: no node; `Execute*` on a value of type `*cobra.Command` the rows cannot name (a parameter, a function's result): no root, one `cli_name_dynamic` diagnostic in the file of the call when no root of the module is known (T147): "Graphvein cannot tell which command root is at line 40, so a program run there may be missing"; `SetArgs` on the root or an unproven target (any argument), or a use of `os.Args` other than a read (proof rule "The argument vector"; RG2 A1), in the module or in another module of the repository its build compiles (VF2 A3): every command of the program `handler: unproven` in both tiers; otherwise every command's handler and `runnable` rest on EA-6 (inferred tier; the fact tier: `handler: unproven`, `runnable_unknown`; VF2 B1) |
| ECB-K4 | a command table (T126): `for k, v := range []*cobra.Command{a, b, ..}` (or an array literal) whose elements are proven objects, the value variable bound only there in its function and closed (its every occurrence one the closed world lists; a switch on it with proven case values), section "Range tables and switches" | each element stays a proven object; a store, `AddCommand`, `RemoveCommand`, `ResetCommands`, `SetHelpCommand`, `SetArgs`, `GroupID` or `CompletionOptions` write through the variable is one through each element it may run for: every element, narrowed by each enclosing switch on the variable to the elements whose clause (first matching case value, else `default`, then the clauses a `fallthrough` passes to) holds the statement; the write is not in the straight-line part (a loop body), so it makes the attribute unknown or the registration conditional | a form the section refuses: the elements are elements of a composite (ECB-K1 refusal, `cli_name_dynamic`); a method value, an address of a field or an `AddGroup` through the variable: module-wide, as on an unproven target |
| ECB-R1 | literal fields `Aliases` (a `[]string{...}` of string literals), `Hidden` (`true`/`false`), `Deprecated` (a string literal; deprecated when not empty) | attributes `aliases`, `hidden`, `deprecated` | a non-literal value, or a store to the field (any spelling) on the object or on an unproven target of the module, or a read of `Aliases` or its address there: the attribute's value is not claimed (`aliases_unknown`, `hidden_unknown` or `deprecated_unknown` true; `aliases` empty, `hidden`/`deprecated` false) |
| ECB-R2 | a root's implicit commands: `help` when the root has subcommands (command.go:1263); `completion` unless `CompletionOptions.DisableDefaultCmd` or a child named or aliased `completion` (completions.go:745): from v1.2.0 when the root has subcommands, from v1.9.0 also without | attribute `default_commands` on the root by the version the build selects (an admitted release; inside an audited line but not read: inferred, EA-2): `help` when the root has an unconditional proven child and no child is named or aliased `help` (cobra's `findNext` returns the first child whose name or alias matches; a user child, added before the implicit `help` is appended in `ExecuteC`, takes every `help`: the implicit `help` is unreachable and not listed, review RG A5; with a matching mode, ECB-U1, a name or alias equal to `help` or `completion` up to case leaves the attribute absent, VF A4), `completion` as above with no literal `DisableDefaultCmd: true` (in the literal, or a store on the root that is unconditional or in its creating function after the creation), and only when every child's name and aliases are proven and no conditional child is named or aliased `completion`; `version_basis: manifest_range` | `SetHelpCommand`, `InitDefaultHelpCmd`, `InitDefaultCompletionCmd`, `RemoveCommand` or `ResetCommands` on the root, a store of the whole `CompletionOptions` on the root, a non-literal, conditional or dead `DisableDefaultCmd`, any of these (or an address of `CompletionOptions`, an `AddCommand`) on an unproven target of the module, only conditional or unproven children, a child whose name or aliases are not proven when `completion` or `help` would be listed, a conditional child named or aliased `help`: attribute absent; a version outside the admitted releases or unknown (in the fact tier also one inside a line but not read): attribute absent, `version_basis: unknown`; `SetHelpCommand` on a proven command refuses only this attribute (T147: cobra adds the custom command last, so it hides no other), unless the help command has a `GroupID` (a failing group check ends every run): the command it is set on is not claimed (ECB-K1); a help command the rows do not read leaves that check unproven (`handler: unproven`, EA-3) |
| ECB-C1 | `parent.AddCommand(a, b, ...)` with the parent and an argument proven objects, not dead | `has_subcommand` from the parent's node to the child's node at each of the parent's paths; child path = parent path + name; a command reached twice at one path is one node per registration (EF-3) | an argument not proven (a spread, a call ECB-K2 does not cover, a range variable other than a command table's, ECB-K4): one `cli_child_unproven` diagnostic, no child; `RemoveCommand` or `ResetCommands` on the parent (or on an unproven target of the module, also as a method value or through an interface): none of the parent's children is claimed (`cli_child_unproven`); a dead registration (after an exit or the root's `Execute*`, also through a call, or one no run makes: shared proof rules): no child; a child whose name starts with `-` (cobra's `Find` drops every argument starting with `-` before matching a child, `stripFlags` at v1.0.0 to v1.10.2; no argument vector reaches it or its subtree): no node, `cli_child_unproven`; `AddCommand` on an unproven target: the module's commands have children the rows do not see (ECB-R2, ECB-P1) |
| ECB-C2 | an `AddCommand` that is not unconditional (shared proof rules, a build-constrained or cgo file included, the right operand of `&&` or `||` included), or a child below a conditional registration | the child (and its subtree) is `conditional`; inferred tier: `conditional: false` under EA-5 when only calls the pass cannot follow (code outside the repository, function values, interface methods) make it conditional | - |
| ECB-H1 | `RunE:` (or, without `RunE`, `Run:`) set to a handler (shared proof rules); neither set | inferred under EA-6 (proof rule "The argument vector"; the fact tier: `handler: unproven`, `runnable_unknown`): `handler: function` with an `exposes_cli_command` edge, `runnable: true`; neither: `handler: none`, `runnable: false` | any other value (a call such as `wrap(f)`, a field, an unresolved name): `handler: unproven`, `runnable: true`; a group check not proven to pass (a `GroupID` that is not a literal or not among the literal groups `AddGroup` adds on the parent where it runs on every run, `SetHelpCommandGroupID`, `SetCompletionCommandGroupID`, a `GroupID` store or `AddGroup` on an unproven target): `handler: unproven` for the whole program when the registration may run, conditional or not (inferred tier: the handler under EA-3; a failing check refuses in both tiers, ECB-P2); likewise a startup check of an audited call (section "Startup checks": pflag's flag definitions, cobra's flag groups) the pass does not evaluate, and refused in both tiers when one is proven to fail (a flag name or shorthand defined twice, a shorthand two merged flags use: that command) |
| ECB-H2 | `RunE:` / `Run:` a function literal | inferred under EA-6 (as ECB-H1): `handler: inline`, `runnable: true`, no edge (Q3) | - |
| ECB-H3 | `x.RunE = v` / `x.Run = v` on a proven object | in the function that creates the object (the literal's function, or for a factory call's object the caller's function), in the straight-line part after the creation and before any exit or `Execute*`: as ECB-H1 and ECB-H2 for `v` (the store wins over the literal field; inferred under EA-6) | elsewhere (after `Execute*` the old handler already ran), or on an unproven target of the module: `handler: unproven`, `runnable_unknown: true` (`runnable` then says whether the literal sets `Run` or `RunE`) |
| ECB-P1 | two children of one parent with the same name, or a name equal to another child's alias, or the same alias (in a module with a matching mode, ECB-U1: the same up to case) (S2: the order is an unstable sort); a child with a sibling whose name or aliases are not proven, or in a module with children the rows do not see | both nodes kept, `handler: unproven` on both (no edge), `cli_command_duplicate`; a sibling not proven: `handler: unproven` (no diagnostic) | - |
| ECB-P2 | `x.AddCommand(x)` on a proven object, unconditional and not dead (cobra panics, command.go:1345; at every version from v1.0.0); a child whose literal `GroupID` names no group of its parent, every `AddGroup` on the parent literal (cobra panics in every `Execute`, command.go:1209) | self-add: no node for the object or its subtree; group: an unconditional registration, no node of the program, a conditional one, no node for the child or its subtree and `handler: unproven` for the rest of its program in both tiers (every run that adds it fails); `entry_registration_error` | a conditional self-add that may run: no panic claimed, no child added, `handler: unproven` for its program in both tiers (every run that reaches it fails) |
| ECB-U1 | an assignment to `cobra.EnablePrefixMatching` or `cobra.EnableCaseInsensitive`, or a `SetGlobalNormalizationFunc` call (or method value) on a proven object or an unproven target, in the module | commands kept; every root of the module carries `matching_unread: true` (the typed word may differ from the name); every rule that depends on how a word is routed follows the mode or leaves its claim unknown (VF A4): `default_commands` is absent when a child's name or alias equals `help` or `completion` up to case only (cobra's `findNext` and `InitDefaultCompletionCmd` match with `strings.EqualFold` under `EnableCaseInsensitive`; prefix matching tries exact names and aliases first), and duplicates (ECB-P1) are judged on names and aliases folded to lower case | always |
| ECB-D | anything else (commands from plugins or generated at run time, `TraverseChildren`, `SetHelpFunc`, `SuggestFor`, run hooks, an object no root reaches, a root reached only through another package) | nothing | always |

### Go MCP SDKs

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EMG-K1 | go-sdk `mcp.NewServer(..)` (`*mcp.Server`); mark3labs `server.NewMCPServer(..)` (`*server.MCPServer`); a parameter, var or struct field declared with one of these types | a server object; one server: one constructor call bound to one name (a creation site), a parameter every call of whose function passes one creation site, or a struct field of one proven owner between two stores to it (a store of a constructor call is a new creation site); two creation sites are two servers; any other pair is of unproven identity. Its construction: every path that proves a server value reads the options of the constructions it may come from, joined (EMG-H1, P5, P8): a constructor call; a local or package var bound to one or to a call of a module function or method whose every return is a proven server or `nil`; a parameter of a function or method every call of whose name in the module (`GoFacts.Names`) the pass resolves, each passing a proven server; a struct field of a module type whose every write in the module (a selector store to a field of its name, a keyed element of its name in a literal of the type) is a proven server, with no positional literal of the type, no address of the field and no uncaptured file naming the field; any other path proves no construction: its middleware and hooks are unknown (EMG-H1) | `mcp.NewServer(nil, ..)` panics (server.go:233): its tools are not claimed; a server whose name has an occurrence the audit does not list (P1'): its tools, and those of servers of unproven identity in the module, `handler: unproven`, `runtime_changed_unknown`, no verdict; other packages (`metoro-io/mcp-golang`, `ThinkInAIXYZ/go-mcp`): EMG-D |
| EMG-R1 | go-sdk `mcp.AddTool(srv, t, h)` (the generic function, `srv` is a `*mcp.Server` by its signature) or `srv.AddTool(t, h)` with `srv` an EMG-K1 go-sdk server, where `t` is `&mcp.Tool{Name: <string>, ...}` or a local bound once to such a literal whose only occurrence is the registration | an `mcp_tool`, `library: mcp_go`, `name` the string; `title` from a literal `Title`, else (no `Title` or `""`) a literal `Annotations.Title`; `read_only` from a literal `Annotations.ReadOnlyHint`, `destructive` from `Annotations.DestructiveHint: new(true/false)` or `new(bool)` (a pointer to false; RG2 C1) (defaults are not restated) | `t` or `Name` not proven, or the local copied, stored to or used elsewhere: no node, `mcp_tool_name_dynamic`; a non-literal hint or title: that attribute absent (a non-literal `Title` also hides the annotation title); a dead registration (after an exit or a root event, also through a call): no node |
| EMG-R2 | mark3labs `srv.AddTool(mcp.NewTool(<string>, opts...), h)`, or the `mcp.NewTool(..)` through a local bound once whose only occurrence is the registration, with `srv` an EMG-K1 mark3labs server | an `mcp_tool`, `library: mcp_go_mark3labs`; options in order: the last literal `WithTitleAnnotation`, `WithReadOnlyHintAnnotation`, `WithDestructiveHintAnnotation` decides (NewTool's defaults are not restated); `WithToolTitle("<lit>")` sets the title and wins over the annotation title; `WithToolAnnotation` and `WithoutDefaultAnnotations` replace or clear what was read before them; options that set none of these (`WithDescription`, `WithString`, `WithInputSchema`, ...) are skipped | as EMG-R1; any other option (an identifier, a call of another function, a function literal, a spread, a non-literal argument) may set anything: the title and hints read before it are absent |
| EMG-R3 | mark3labs `srv.AddTools(server.ServerTool{Tool: mcp.NewTool(..), Handler: h}, ...)` and `srv.AddTaskTools(server.ServerTaskTool{..}, ...)` with literal arguments; `srv.AddTaskTool(mcp.NewTool(..), h)` | as EMG-R2, one tool per element; task tools: `task: true` | a spread or a non-literal element: no node for it, `mcp_tools_unread`; every registration of the other kind in the module (task tools for `AddTools`, tools for `AddTaskTools`) has `handler: unproven` (EMG-P2 cannot be excluded) |
| EMG-C1 | a registration that is not unconditional (shared proof rules: a branch, the right operand of `&&` or `||`, an early exit or a call that may exit or block, `defer`, a build-constrained or cgo file; slack-mcp-server's `if shouldAddTool(..)`) | `conditional: true`; inferred tier: `conditional: false` under EA-5 when only calls the pass cannot follow (code outside the repository, function values, interface methods) make it conditional | - |
| EMG-H1 | `h` a handler (shared proof rules), or mark3labs `mcp.NewTypedToolHandler(f)` / `mcp.NewStructuredToolHandler(f)` with `f` a handler | `handler: function`, `exposes_tool` from the function | a function literal: `handler: inline`; anything else (a call returning a handler, a field, an unresolved name): `handler: unproven`; also `handler: unproven` (no edge; inferred tier: under EA-3) when a registration-time or startup check is not proven to pass (an audited call's check, section "Startup checks"; go-sdk: `NewServer` with options or an implementation that are not literal, a schema or a generic input or output type outside the accepted shapes S1-P and S1-I (section "Startup checks"); mark3labs: an option or property option that may add an `x-mcp-header` annotation, a task-tool clash between registrations that may each run), for any registration that may run, conditional or not, on every registration of its server; when a registration on the server (or on any server of unproven identity) has a name the rows do not read (it may replace the tool); when tool middleware (`WithToolHandlerMiddleware`, `Use`), hooks (`WithHooks`, `GetHooks`), go-sdk receiving or sending middleware or an option the audit does not list may wrap or reroute the call (inferred tier: the listed middleware and hooks keep the handler under EA-4; a function of the server package the audit does not list, given as an option, refuses in both tiers); when the server's construction or its options are not proven (EMG-K1: a spread, an option value that is no call of a function of the server package, a path that proves no construction): middleware and hooks unknown, also `runtime_changed_unknown` (inferred tier: the handler under EA-4); a test file's server: also the middleware and hooks of the test files of its directory |
| EMG-P1 | two registrations of one name on one proven server (EMG-K1), both in the straight-line part of one function (none deferred, in a literal or in a build-constrained file), no change of the tool set between them | the later wins (S10): the earlier carries `shadowed: true`, `handler: none`, no edge | the same name on servers not proven to be one or two (a field of unproven owner, a parameter and a creation site, ...), in an order not proven, or with a change of the tool set between them: every registration of that name kept with `handler: unproven`, `mcp_tool_duplicate` |
| EMG-P2 | go-sdk (v1.8.0 to v1.9.x; T104 second review RG2: a panic is claimed only when proven, section "Startup checks", accepted shapes S1-P and S1-I): `srv.AddTool(&mcp.Tool{...}, h)` (the method) or the generic `mcp.AddTool` whose literal has no `InputSchema`, a literal `nil`, or an input schema of an evaluated form (a `&jsonschema.Schema{..}` literal whose every element is keyed, or a `map[string]any` literal whose every key is a string literal, every value of either a literal: nothing evaluated may end the program first) whose type is absent or another string literal (server.go:345-367; on the generic path the decode, Resolve and the type check all panic, server.go:593, 631); the generic `mcp.AddTool` with no input schema and a handler whose input (third) parameter is `*any` or a pointer to an interface (the `any` special case tests the unstripped `In`, server.go:391; the stripped interface infers the empty schema, RG2 A6), a predeclared scalar type, a slice or array, or a module type over one (its schema is not an object, server.go:388-400), or whose input or output type's inference is proven to fail (a module struct the inference reaches through pointers, slices, arrays, map values, named types and aliases, in this or another module package, with an exported field (a Unicode upper-case first letter), not `json:"-"`, whose `jsonschema` tag is empty or matches `^[^ \t\n]*=`: jsonschema-go v0.4.3 infer.go:329-335 and 399; review RG A2; a field's type is read in the file declaring its struct, VF A1 and B1; a type declared per build fails only when every declaration does: one failing in some builds only refuses the handler in both tiers, no panic claimed, VF A2); the inference verdicts only when the module selects jsonschema-go v0.4.3 and the handler's types name no type parameter or local type of its function or an enclosing one (S1-I); mark3labs (v0.44.0 to v1.7.x): a name registered both as a task tool and as a tool on one server, both unconditional, neither removed at run time and no change of the tool set between them (server.go:1138, 1171) | the nodes are kept with `handler: unproven`, no edge; `entry_registration_error` on the registration that panics (for an unordered pair, one diagnostic naming both lines) when it is unconditional; every other registration of its server `handler: unproven` (also for a conditional candidate, or a pair one kind of which is registered on every serving run: every run that reaches it fails) | a conditional candidate or pair: `handler: unproven` (mark3labs: `mcp_tool_duplicate`), no panic claimed; a mark3labs pair whose registrations may each run: the clash is not evaluated, EMG-H1 |
| EMG-U1 | `RemoveTools` (go-sdk), `DeleteTools`, `SetTools`, `AddSessionTool`, `AddSessionTools`, `DeleteSessionTools`, `RegisterSession` (mark3labs) on an EMG-K1 server or an unproven target (also as a method value or through an interface), or `server.WithToolFilter(..)`, hooks or listing middleware (EMG-H1) | a call that changes the tool set: string literal names: `runtime_changed: true` on the tools of that name in the module; otherwise `runtime_changed: true` on every tool of the module (`SetTools` also as an unread `AddTools`, EMG-R3); hooks, listing middleware, a server used where the rows cannot follow it and an unread library form (a dot import) may change the listing but prove no change: `runtime_changed_unknown` on the tools they reach (review RG D2: unknown is absent, never `true`) | always |
| EMG-D | anything else (registration through a wrapper or inventory layer: github-mcp-server, grafana; generated tables; other SDKs; options of `NewServer` the audit lists as harmless) | nothing | always |

## Payload

`internal/lang/golang/entry.go` keeps `GoFacts.Entry` on every Go file
that imports `github.com/spf13/cobra`,
`github.com/modelcontextprotocol/go-sdk/mcp`,
`github.com/mark3labs/mcp-go/server` or `github.com/mark3labs/mcp-go/mcp`
(test files included), and on every other non-test Go file that may write
to a command or a server (the cheapest syntactic test): a selector naming
a command field the rows read or a method that registers, removes,
replaces, groups, runs, serves or adds middleware (called or not), a store
through `*p`, or an assignment to a name its functions do not declare (a
package-level var). The capture holds the file's package-level var specs
and every function declaration with a body and every function literal,
each with its blocks, bindings, stores to every target that is not a name
(selectors, index expressions, `*p`, inside tuple assignments), calls with
a name or selector callee, returns, and the occurrences of names that are
neither a call's receiver, a store's target, a captured call's argument
nor a return value (uses: copies, addresses, method values, elements,
reads), except those of a local the capture proves to hold no object, and
the statements the grammar audit reads as ending or blocking what follows
although they are no kept call (`Holds`: a loop without condition, a
`select`, a receive, a call whose callee is no name or selector) with the
kinds it refuses (a `goto`, a kind outside the audit), the spans of the
body's blocks (`BlockSpans`: the scopes of its local names) and the body's control-flow graph (`Flow`: one node per statement or statement
header, with the nodes control may pass to); the right operand of `&&` and
`||` is a block of its own (`short`, or `never` behind the literal that
decides the result), and a `go` or `defer` statement's block holds only
its call (and a function literal's body), not the call's function value
and arguments. Each record also keeps its local type names (`LocalTypes`:
its type parameters, its receiver type's, and the types declared in its
body) and each occurrence whether it is only read where it stands
(`Read`: the operand of an index expression whose element is read, or
of a range clause); a file that passes or returns an `x.Args` selector
is captured (payload version 21; RG2 A1, A6). The stores include the
targets that are not names of a range clause (`for _, x.F = range ..`),
of a select case's receive (`case a[i] = <-ch:`) and of `++` and `--`:
they are assigned, never read (payload version 22; VF2 A2). Every Go file,
test files included, also lists the predeclared identifiers it declares
at package level (`GoFacts.Predeclared`: a var, const, type or func named
`len`, `panic`, `new`, `string`, `true`, ...; version 22, VF2 A1): such a
declaration shadows the universe in every file of the package. The
names `true`, `false`, `nil` and `iota`, which the grammar spells as node
kinds of their own, are read as the names they are on the left of `:=`
and `=`, in a range clause and in a type switch's alias: such a target
declares or assigns a local of that name (a binding), never a store
(payload version 23; T104 GF9). The value variable of a range over a
composite literal keeps its occurrences, the literal's positional
elements are marked (`Range`), the tag of an expression switch is marked
(`Tag`, a comparison) and so are the case values of a switch with a tag
(`Cmp`), and each record lists its expression switches on a name without
an initializer (`Switches`: the clauses' blocks, case values, `default`
and whether a `fallthrough` is written in the clause; payload version 27,
T126, row ECB-K4). Every other non-test Go
file that declares a function keeps only the callee syntax of its
functions (`Lite`: the records without occurrences and without
package-level vars), read to classify the calls of those functions
(whether they may exit or block, grammar row GG-149), never as part of
the closed world. The
link pass reads every captured file of a module, whatever its package;
an uncaptured non-test file (a file with callee syntax only included)
that names a package-level object (`GoFacts.Names`, every Go file)
refuses it. Every other file's forms fall
to ECB-D and EMG-D. The payload is syntax only; the rows above are decided
at link time.

## Tiers and assumptions

Every record is a fact (no `tier` attribute: it holds by the audited forms
alone, confidence 1) or inferred (`tier: inferred`, row EF-13 of
[entry-points.md](entry-points.md)): it holds only under the assumptions it
names in `assumes`, its handler and `has_subcommand` edges are
`provenance: inferred` at the lowest confidence of the sets it names
for its family. A registration the fact tier claims is a fact record
with exactly the fact tier's parts; what the inferred tier states beyond
them (an unconditional registration under EA-5, a handler under EA-3 or
EA-4, a cobra command's handler and `runnable` under EA-6, a root's
implicit commands under EA-2) is the record's refinement
(row EF-18 of [entry-points.md](entry-points.md): the attribute
`refinement` with the added parts, the assumptions, the band and the
confidence); the pass runs once more with no set admitted to find the
fact tier's records. A registration the fact tier does not claim at all
(library code the repository holds or names: every claim rests on EA-2)
is an inferred record. A form whose
violation is visible in the repository's code is never covered by an
assumption: it refuses in both tiers. Round 0 (every run-confirmed probe of
the reviews, `testdata/fixtures/entry-go-round0`, `TestEntryRound0Go`)
checks both tiers: each claim equals the run-time truth or refuses.

### Standing premise

Every record of this family, fact and inferred, rests on the standing
premise EP-1 (developer decision 2026-12-09; ADR 0103 Revision 4;
`entry.Premise`, API row EF-38), the same for every language: "Assumes
the committed program is valid for the runtime that starts it: it parses,
its modules resolve and load, and its build and launch options are
valid." It is shown once per answer (the CLI and MCP tabs, the API's
`premise`, the MCP tools' envelope assumptions), never per record, and no
record names it in `assumes`. For Go it is presentation only: it changes
no claim, adds no refusal and removes none (what the pass proves about
the build, such as a vendored library the build would reject, GT-22,
stays as it is). What Graphvein leaves to it:

| id | what Graphvein does not check |
|---|---|
| GSP-1 | that the module compiles with the go command that builds it: the files parse, type-check (the compiler's errors: an unused import or variable, a mismatched type, a duplicate declaration) and their imports resolve to packages of the modules `go.mod` requires (or a `replace` names), with the `go.sum` entries the go command verifies |
| GSP-2 | that the build and launch options are valid: build tags, `GOFLAGS`, `-ldflags` and the `go` directive's toolchain the go command accepts, and a toolchain release that builds the module |

### Assumptions

The Go detail of the assumptions (`entry.Assumptions`; each is shown with
its text wherever an inferred record appears) the pass uses:

| id | Go detail | inferred claims |
|---|---|---|
| EA-1 | No `reflect` or `unsafe` write and no `//go:linkname` body changes a command, a server or a tool definition. | none: the rows read every visible spelling (closed world); reflection and a `//go:linkname` body (GT-11) are outside every row |
| EA-2 | The library code the program is built with behaves like the audited release named in `version_read`: a selected release inside an audited behaviour line but not itself read (the line's nearest read release), and library code the repository holds or names in place of a release (a `vendor/` directory, a `replace` with a directory or another module: the required release; GT-14, GT-22). Text since 2026-12-08: "The library code the program is built with (installed, vendored or replaced) behaves like release <x.y.z> that was read." | cobra roots' `default_commands`; MCP tools' handlers and verdicts (GT-24); every claim of a module whose library code is vendored or replaced (no fact record) |
| EA-3 | The startup and registration checks the pass does not evaluate pass: their inputs are repository code the rows do not trace (a schema from a function, a group ID that is not a literal, a flag defined through a parameter); section "Startup checks" lists, per library and release line, which checks the pass evaluates (proven passing: a fact; proven failing: refused in both tiers) and which rest on EA-3. "Visible in repository code" means proven by the pass, not present in the text. Repository code the library runs while it builds or checks the commands counts as the program's own startup code: for cobra, a command's `Args` validator and the `Set` method of a `pflag.Value` a flag holds (run by `Execute` before the handler); for go-sdk, the schema inference of a tool's input and output types (`AddTool`). The pass reads the go-sdk schema shapes of section "Startup checks" (S1-P, S1-I); it reads no validator or `Set` method, which rest on EA-3. | the handler (`exposes_cli_command`, `exposes_tool`) of a command or tool whose program or server such a check guards |
| EA-4 | go-sdk receiving and sending middleware (`AddReceivingMiddleware`, `AddSendingMiddleware`), mark3labs tool middleware (`WithToolHandlerMiddleware`, `Use`) and hooks (`WithHooks`, `GetHooks`) pass calls to the registered handler, apart from calls they reject (failed authentication, a refused identity), and hide, rename or replace no tool (text since 2026-12-08); so do the middleware and hooks of a server whose construction or options the pass does not prove (EMG-K1: options from a spread or another value, a construction no path proves). A function of the server package the audit does not list, given as an option, is no middleware: it refuses. | the handler (`exposes_tool`) of a tool its server's middleware or hooks reach |
| EA-5 | A call the pass cannot follow, called before a registration, returns: it neither ends nor blocks the program there and registers, renames or replaces nothing (grammar rows GG-100, GG-150). Such a call is a function of a package outside the repository and the audits (section "Dependency audit": the standard library, pflag and the read packages are audited), a method of a value whose stated type is such a package's, an audited call given repository code it may run (a function, an interface value, a Value the receiver holds), or a call the pass cannot resolve to repository code: a local function value or a field holding one, a call of a call's result, an interface method (of a module interface type, or a name of a read package the audit does not list), a method of a value whose type the syntax does not state (a value a module function or method returned). A call the pass resolves to repository code it reads is followed (its proven exits count); a call of module code the payload does not hold and an audited call that may exit or block are not covered. The fact tier is unchanged: every such call makes what follows conditional. | `conditional: false` of a registration that is conditional only through such calls (cobra and MCP); not when a conditional registration proven to panic when it runs (a self-add, a group ID its parent does not add, an MCP schema failure) would then run on every run; a check not evaluated guards the handlers (EA-3) and does not stop EA-5 |
| EA-6 | Nothing outside the repository (a dependency's `init` or package variable, a module a replace names outside the indexed directory) rewrites `os.Args` before the program's root event; `SetArgs` or a use of `os.Args` other than a read in the repository (a store to it or its elements in any assignment form, a slice, an alias, a call it is passed to; in the module or in another module of the repository its build compiles: proof rule "The argument vector") refuses in both tiers (ECB-K3). Developer decision 2026-12-08 (TypeScript), applied to Go with the same assumption and presentation (T104 verification VF2, B1). MCP tools are not routed by the arguments: no MCP claim rests on EA-6. | every cobra command's handler (`exposes_cli_command`) and `runnable` |
| EA-7 | Not used (text widened on 2026-12-10 to cover module loading as well, all languages: "The program runs as its source reads: its build steps, module loading and launchers do not change which code runs or in what order."; the Go reading below is unchanged): no Go claim is refused or left unknown only because a build input is unread (2026-12-09). Build constraints and file name suffixes are read from the files (GT-4..GT-8): a registration some builds select is conditional, and a declaration different builds select differently is read by no rule that needs one body, whatever tags a Makefile, goreleaser or GOFLAGS line passes, since a build of the same files without them (`go build`, `go install`) is as real (`callExit`, `declsOf` in `pass_go.go`). `-ldflags -X` sets only package-level string variables, and no claim reads a variable's initial value as a string: names, uses and flag strings come from literals and constants only (`stringOf`, `constOf`). A function or package `go generate` would write but the repository does not hold is a call the pass cannot follow (`callExit`: `goCallExternal`, EA-5) and registers nothing the pass claims; GOWORK, GOFLAGS (`-modfile`, `-overlay`, `-tags`, `-mod=mod`) and uncommitted generated files stay the standing environment row GT-20. | none |

### Inferred tier confidence

Evidence bands (developer decision 2026-12-08, replacing the earlier rule
that a set with fewer than 30 adjudicated claims emits no inferred
records; shared by every family, `entry.InferredFamily.Band`): per family
and assumption set, all adjudicated claims correct,

- 30 or more adjudicated claims: band `checked`, confidence the lower
  bound of the 95% Wilson interval of the correct share capped at 0.9;
  label "checked on N claims";
- 5 to 29: band `limited`, the Wilson bound capped at 0.6; label "limited
  evidence: checked on N claims";
- 0 to 4: band `unchecked`, a fixed confidence of 0.3; label "not yet
  checked on real code" (none) or "checked on N claims" (1 to 4).

Every confidence is rounded down to a multiple of 0.05. A set with an
adjudicated wrong claim whose assumption held is withheld (no inferred
records) until fixed. A record naming several sets takes the lowest
confidence and the weakest band (`evidence`, with the `adjudicated`
count of that band's weakest set, row EF-17 of
[entry-points.md](entry-points.md)); its inferred edges carry the same
confidence. Inferred records of every band stay out of fact answers and
counts, and so do the refinements of fact records (row EF-18: a fact
record with a refinement is counted as a fact); each band is its own group
wherever they are listed, the weakest last. A part of a record that rests
on a set without a row of its family stays as the fact tier states it. A test override
(`entry.SetInferredOverride`, band `unchecked`) admits every set for the
fixtures and round 0 only.

| family | set | adjudicated | wrong | evidence | confidence |
|---|---|---|---|---|---|
| cobra | EA-2 | 0 | 0 | unchecked | 0.30 |
| cobra | EA-3 | 4 | 0 | unchecked | 0.30 |
| cobra | EA-5 | 146 | 0 | checked | 0.90 |
| cobra | EA-6 | 19 | 0 | limited | 0.60 |
| go-sdk | EA-2 | 0 | 0 | unchecked | 0.30 |
| go-sdk | EA-3 | 13 | 0 | limited | 0.60 |
| go-sdk | EA-4 | 6 | 0 | limited | 0.60 |
| go-sdk | EA-5 | 2 | 0 | unchecked | 0.30 |
| mcp-go | EA-2 | 0 | 0 | unchecked | 0.30 |
| mcp-go | EA-3 | 148 | 0 | checked | 0.90 |
| mcp-go | EA-4 | 170 | 0 | checked | 0.90 |
| mcp-go | EA-5 | 36 | 0 | checked | 0.90 |

### Inferred tier adjudication

Rule D3 of the resume design with the evidence bands above, counted per
family and assumption set (a record counts once in each set it names).
Sets are not pooled across the Go families: the startup checks EA-3
covers, the middleware EA-4 covers and the registration patterns EA-5
covers differ by library, and pooling would give a set a family's band on
another family's evidence (go-sdk's two EA-5 records on cobra's). The
sample: every inferred record and edge under EA-3 and EA-4 and every EA-5
record outside cli/cli on the eleven T104 Go corpora, read with every set
admitted (the test override); for cli/cli a seeded sample of its 109 EA-5
records (Python `random.Random(43).sample` of the sorted identities, 60);
and every inferred record and edge of further public repositories indexed
at a pinned commit to grow the sets. Each claim was decided by reading the
source (never building or running it): whether the record matches what
the program does, and separately whether its assumptions hold there. The
unit counted is one inferred record (`cli_command` or `mcp_tool`); its
inferred edges are adjudicated with it and not counted again. The
per-claim record (corpus, pin, identity, assumptions, verdict, whether
the assumption held, file:line citations, reason) stays with the T104
task records, outside the public tree: 399 records and 341 edges from 10
repositories. Claims removed by a defect fix leave the sample; the set is
admitted again once the fix merges. Ten of the records (and their
handler edges) were re-adjudicated wrong while their assumptions held:
vibing-steampunk's tools registered only in a method no code calls, never
served; the fix that claims nothing for a registration no run makes (review RG,
A6, rows ECB-C2, EMG-C1, GG-21, GG-97, round-0 probe CF45) removed them,
so they left mcp-go's EA-3 and EA-4 samples (378 records counted then; 389 with the EA-6 records of T104 GF9). No
other claim was wrong. EA-4's text was reworded on 2026-12-08
(middleware may reject calls, for example on failed authentication, and
pass the rest); the adjudication read that meaning (slack-mcp-server's
and vibing-steampunk's middleware reject some calls and pass the rest),
so its counts stand. EA-6 joined cobra's sets on 2026-12-08 (T104
verification VF2, B1: every cobra handler and `runnable` now rests on it).
Its adjudication (T104 GF9) read every cobra record whose refinement
names EA-6 on the seventeen Go corpora of the T104 runs (19 records, fewer
than 60, so all of them; 7 of usememos/memos, 8 of github/github-mcp-server,
4 of hashicorp/terraform-mcp-server): whether the handler is the function
cobra runs for that command path, whether `runnable` matches its `Run` or
`RunE`, and whether EA-6 holds there, read from the repository's own
launchers (Dockerfiles, entrypoint scripts, Makefiles, scripts/): no
wrapper rewrites the arguments (memos's entrypoint passes `"$@"` on
unchanged; the other two images run the binary directly), no `replace`
names a module outside the repository, and no repository code stores to
`os.Args`. All 19 were correct with the assumption held. The four
terraform-mcp-server records and two records adjudicated under EA-5
name EA-6 too and count in both sets. Two cobra records adjudicated under
EA-3 (github-mcp-server's two roots) no longer name EA-3: since T104
GF7 their handlers are refused in both tiers (`os.Args[1:]` passed to
`ParseFlags`) and their refinements state `runnable` under EA-6 only; they
were re-adjudicated for the claim emitted now, which leaves cobra's EA-3
with 4 records (`unchecked`, 0.30), the band every terraform-mcp-server
refinement takes.

| family | set | adjudicated | correct | wrong, assumption held | Wilson lower bound | evidence | confidence | corpora |
|---|---|---|---|---|---|---|---|---|
| cobra | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| cobra | EA-3 | 4 | 4 | 0 | 0.5101 | unchecked | 0.30 | hashicorp/terraform-mcp-server |
| cobra | EA-5 | 146 | 146 | 0 | 0.9744 | checked | 0.90 | Tencent/WeKnora, cli/cli, github/github-mcp-server, usememos/memos |
| cobra | EA-6 | 19 | 19 | 0 | 0.8318 | limited | 0.60 | github/github-mcp-server, hashicorp/terraform-mcp-server, usememos/memos |
| go-sdk | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| go-sdk | EA-3 | 13 | 13 | 0 | 0.7719 | limited | 0.60 | Tencent/WeKnora, github/gh-aw, kagent-dev/kagent |
| go-sdk | EA-4 | 6 | 6 | 0 | 0.6097 | limited | 0.60 | kagent-dev/kagent |
| go-sdk | EA-5 | 2 | 2 | 0 | 0.3424 | unchecked | 0.30 | kagent-dev/kagent |
| mcp-go | EA-2 | 0 | 0 | 0 | - | unchecked | 0.30 | none |
| mcp-go | EA-3 | 148 | 148 | 0 | 0.9747 | checked | 0.90 | oisee/vibing-steampunk |
| mcp-go | EA-4 | 170 | 170 | 0 | 0.9779 | checked | 0.90 | korotovsky/slack-mcp-server, oisee/vibing-steampunk |
| mcp-go | EA-5 | 36 | 36 | 0 | 0.9036 | checked | 0.90 | razorpay/slashdocs |

### Inferred tier families

The sets each family's inferred records can name (section "Assumptions",
column "inferred claims") and those withheld for it (a wrong adjudicated
claim). EA-2 arises for a library version inside an audited line that the
audit did not read and for library source the repository holds (`vendor/`,
a `replace` with a local directory); no such claim was adjudicated, so
EA-2 is `unchecked` in every family. EA-6 is cobra's only (command
dispatch); its 19 adjudicated claims give it the band `limited`.

| family | sets its inferred records can name | withheld | adjudicated records |
|---|---|---|---|
| cobra | EA-2, EA-3, EA-5, EA-6 | - | 163 |
| go-sdk | EA-2, EA-3, EA-4, EA-5 | - | 20 |
| mcp-go | EA-2, EA-3, EA-4, EA-5 | - | 206 |

## Audits

The rows above are implemented against three finite audits of the forms a
Go program can use (ADR 0103 Revision 4). Each is a table in the code that
a test keeps equal to the lists below; a form no audit row covers is
refused, never claimed.

### Grammar audit

Every named node kind of the bundled grammar (tree-sitter-go v0.25.0,
`internal/parse/grammars`) is classified for the entry capture
(`golang.EntryGrammar`): **read** (the capture walks or reads it),
**refuse** (an object written in it is unproven, or a registration in it is
not claimed as unconditional) or **inert** (it cannot hold a value
occurrence or a binding). The capture sends a kind the table does not list
to its refuse handler (a refused hold: the function has no proven statement
order), never to a silent default. `TestEntryGrammarAuditGo` checks that
every concrete kind is a symbol of the bundled parser, that every kind the
parser produces for the repository's Go test data is classified, that the
lists below equal the table, and the dispatch.

| class | kinds | list |
|---|---|---|
| read | 94 | `argument_list`, `array_type`, `assignment_statement`, `binary_expression`, `blank_identifier`, `block`, `break_statement`, `call_expression`, `channel_type`, `comment`, `communication_case`, `composite_literal`, `const_declaration`, `const_spec`, `continue_statement`, `dec_statement`, `default_case`, `defer_statement`, `escape_sequence`, `expression_case`, `expression_list`, `expression_statement`, `expression_switch_statement`, `fallthrough_statement`, `false`, `field_declaration`, `field_declaration_list`, `field_identifier`, `for_clause`, `for_statement`, `func_literal`, `function_declaration`, `function_type`, `generic_type`, `go_statement`, `identifier`, `if_statement`, `implicit_length_array_type`, `import_declaration`, `import_spec`, `import_spec_list`, `inc_statement`, `index_expression`, `int_literal`, `interface_type`, `interpreted_string_literal`, `interpreted_string_literal_content`, `keyed_element`, `label_name`, `labeled_statement`, `literal_element`, `literal_value`, `map_type`, `method_declaration`, `nil`, `package_clause`, `package_identifier`, `parameter_declaration`, `parameter_list`, `parenthesized_expression`, `parenthesized_type`, `pointer_type`, `qualified_type`, `range_clause`, `raw_string_literal`, `raw_string_literal_content`, `receive_statement`, `return_statement`, `select_statement`, `selector_expression`, `send_statement`, `short_var_declaration`, `slice_expression`, `slice_type`, `source_file`, `statement_list`, `struct_type`, `true`, `type_alias`, `type_arguments`, `type_assertion_expression`, `type_case`, `type_declaration`, `type_identifier`, `type_parameter_declaration`, `type_parameter_list`, `type_spec`, `type_switch_statement`, `unary_expression`, `var_declaration`, `var_spec`, `var_spec_list`, `variadic_argument`, `variadic_parameter_declaration` |
| refuse | 4 | `dot`, `goto_statement`, `type_conversion_expression`, `type_instantiation_expression` |
| inert | 14 | `_expression`, `_simple_statement`, `_simple_type`, `_statement`, `_type`, `empty_statement`, `float_literal`, `imaginary_literal`, `iota`, `method_elem`, `negated_type`, `rune_literal`, `type_constraint`, `type_elem` |

Fields and call forms the rows read with their own meaning:

- `import_spec.name`: an alias is followed; `_` makes the package's `init`
  functions root functions (they run before `main`); `.` (a dot import of
  a library package, kind `dot`): every library form of the module is
  unread: cobra's commands are refused module-wide, and the module's MCP
  tools keep their names with `handler: unproven` and `runtime_changed_unknown`.
- `type_alias`: an alias of a library type is that type: it never proves
  "no command or server", and a literal of the alias is not an ECB-K1
  literal (the child it adds is unproven).
- `send_statement.value`, `type_switch_statement.alias` (the switched
  value), `type_assertion_expression.operand`, `type_conversion_expression`,
  `type_instantiation_expression` (a library function taken as a value):
  an object there is unproven (refuse).
- Statements that end or block what follows (`GoEntryHold`): `for` without
  condition and range whose body holds no `break` targeting it, no
  `continue` naming an outer loop, `goto`, `return` or call, and
  `select {}`: what follows never runs (dead); such a loop that may end, a
  `select` with cases, a receive `<-ch`: what follows is conditional;
  `goto` (and a kind outside the table): the function has no proven
  statement order, so every registration in it that its flow graph
  reaches is conditional.
- The control-flow graph (`GoEntryFunc.Flow`) reads the statement kinds
  (`block`, `statement_list`, `labeled_statement`, `if_statement`,
  `for_statement`, `expression_switch_statement`, `type_switch_statement`,
  their clauses, `select_statement`, `communication_case`,
  `return_statement`, `goto_statement`, `break_statement`,
  `continue_statement`, `fallthrough_statement`): a switch evaluates its
  clauses' expressions in source order and its default last, and without
  a default control passes past it when no clause matches; a
  `fallthrough` passes to the next clause's body; a `break` or `continue`
  targets the innermost statement or the one its label names; a loop
  without condition or range ends only by a `break` that targets it. A
  statement the graph does not reach claims nothing.
- Scopes (`identifier`, `block`): a local is in scope from the end of its
  declaration to the end of the block that declares it; parameters,
  receiver and results in the whole function.
- `go_statement`, `defer_statement`, `func_literal`: what they register
  is conditional; a root event in them serves only as the proof rules
  say (a `go` statement its function then waits for, a literal called
  where it is written). The function value and the arguments of a `go`
  or `defer` statement's call are evaluated where the statement is
  written (`defer finish(add())` runs `add` there): they belong to the
  enclosing block (GG-96, GG-97). A call deferred in a function whose
  straight-line part holds a root event runs after it.
- `binary_expression` with `&&` or `||` (GG-116): the right operand runs
  only when the left one does not decide the result, so what it calls is
  conditional in any expression context (an assignment, a condition, a
  return, a composite literal, an argument); behind the literal that
  decides the result (`false && ..`, `true || ..`) it never runs. No other
  expression kind is evaluated lazily.
- Exits (`call_expression.function`): `panic` (the builtin: not
  shadowed by a local or by a package-level var, const, type or func in
  any file of the package, VF2 A1; every builtin the rows read, `len`,
  `cap`, `new`, `append`, `make`, `min`, `max` and the others, is read the
  same way, and a call of a shadowing function value is a call the pass
  cannot follow), `os.Exit`, `syscall.Exit`, `runtime.Goexit` (ends the
  goroutine), `log.Fatal*`, `log.Panic*` and the same methods on a value
  whose stated type is `*log.Logger` (`log.New`, `log.Default`): what
  follows is dead. `cobra.CheckErr(err)` and `cobra.WriteStringAndCheck`
  exit when the error is not nil: what follows is conditional
  (`cobra.CheckErr(nil)` never exits). An exit that ends the program
  wherever it does not return (`os.Exit`, `syscall.Exit`; in `main` or
  an `init` without a `defer` statement also `panic`, `log.Fatal*`,
  `log.Panic*` and `cobra.CheckErr`; a module function all of whose exits
  are such) makes nothing after it conditional, in a branch or not: a run
  that takes it serves nothing (proof rules). Root events as in the proof
  rules.
- Other calls: a module function or method the payload holds, and a
  function literal called where it is written (outside `go` and `defer`
  statements), is followed (an exit of the caller when its straight-line
  part holds one, an exit on some paths when it holds one anywhere); a call of an audited dependency
  (section "Dependency audit") is classified by the audit: one that
  returns and is given no repository code where it may run it returns,
  one that exits or blocks is an exit on some paths in both tiers, one
  that panics only on a startup check returns and is a check (section
  "Startup checks"); a function of a package outside the repository and
  the audits, a method of a value whose stated type is such a package's,
  and an audited call given repository code it may run may exit or block:
  what follows is conditional in the fact tier and unconditional under
  EA-5 in the inferred tier; so are a call the pass cannot
  resolve to repository code: a function value (a local, a field, a callee
  that is no name or selector), an interface method, a method of a value
  of no stated type; module code the payload does not hold may exit or
  block in both tiers. In a root
  function (`main` included when it holds the root event), exits before
  its root event decide nothing (without the event nothing is served).

### API audit

The library API audit lists every public symbol of the three libraries'
packages at every audited release (generated from the module archives,
read, never run) and classifies it: **read** (a row decides it), **no
effect** (changes no name, tree, handler or listing the rows read) or
**refuse** (an effect the rows do not model: an object passed to it, or a
server it is called on, is unproven). Counts: cobra 289 symbols (read 32,
refuse 15, no effect 242), go-sdk 1023 (30, 56, 937), mark3labs/mcp-go 2091
(43, 138, 1910).

Admitted releases (the audited set; behaviour lines in brackets, the
releases of one line behave alike for every read row):

- cobra: v1.0.0, v1.1.0, v1.1.1, v1.1.2, v1.1.3 (C1: no implicit
  `completion` command); v1.2.0, v1.2.1, v1.3.0, v1.4.0, v1.5.0 (C2:
  `completion` added when the root has subcommands); v1.6.0 (C3: groups;
  `AddCommand` itself panics on an undefined group ID, so the rows do not
  claim a group check passes at v1.6.0); v1.6.1, v1.7.0, v1.8.0, v1.8.1
  (C4: the group check at every `ExecuteC`); v1.9.0, v1.9.1, v1.10.0,
  v1.10.1, v1.10.2 (C5: `completion` also without subcommands, added when
  the arguments ask for it).
- go-sdk: v1.8.0-pre.1, v1.8.0-pre.2, v1.8.0, v1.9.0-pre.1, v1.9.0,
  v1.9.1 (S1; v1.9.1 joined later: its one change normalizes
  integers in input validation, nothing a row reads); it requires
  google/jsonschema-go v0.4.3, the newest release of that module, whose
  inference the generic `AddTool` rows read.
- mark3labs/mcp-go: v0.44.0, v0.44.1, v0.45.0, v0.46.0, v0.47.0, v0.47.1,
  v0.48.0, v0.49.0, v0.50.0, v0.51.0, v0.52.0, v0.53.0, v0.54.0, v0.54.1,
  v0.55.0, v0.55.1, v0.56.0, v0.57.0, v0.58.0 (M1); v1.0.0-beta.1,
  v1.0.0, v1.1.0, v1.1.1, v1.2.0, v1.2.1, v1.3.0, v1.4.0, v1.5.0,
  v1.6.0, v1.7.0, v1.8.0 (M2: `AddTools` also checks `x-mcp-header`
  annotations; v1.8.0 joined later: its changes are JSON-RPC
  error codes, a recover around task tool handlers, session ownership
  of the streamable HTTP transport and two schema accessors of `Tool`,
  nothing a row reads; its new option `WithSessionOwner` is refused like
  the transport's other options).

A selected version that is an admitted release gives facts. A version
inside an audited line that the audit did not read (a pseudo-version or a
release published later inside the line's range) gives the version-dependent
claims (cobra's `default_commands`, an MCP tool's handler and verdicts)
only in the inferred tier, under EA-2 with `version_read` naming the
line's nearest audited release at or below it; the fact tier leaves them
out (`version_basis: unknown`). Any other version is outside: MCP
registrations keep their names with `handler: unproven` and
`version_basis: unknown`, cobra's implicit commands are not claimed.

The read rows (`entry.GoAPIRead`; `TestEntryAPIAuditGo` keeps the table
1:1 with them and checks that every library name the pass matches by
import path is one of them at the release the module selects):

| library | package | symbol | releases | row |
|---|---|---|---|---|
| cobra | `.` | `Command.Aliases` | v1.0.0..v1.10.2 | ECB-R1 |
| cobra | `.` | `Command.CompletionOptions` | v1.2.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `Command.Deprecated` | v1.0.0..v1.10.2 | ECB-R1 |
| cobra | `.` | `Command.GroupID` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `Command.Hidden` | v1.0.0..v1.10.2 | ECB-R1 |
| cobra | `.` | `Command.Run` | v1.0.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `Command.RunE` | v1.0.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `Command.Use` | v1.0.0..v1.10.2 | ECB-K1 |
| cobra | `.` | `CompletionOptions.DisableDefaultCmd` | v1.2.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `Group.ID` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `CheckErr` | v1.1.2..v1.10.2 | exit (GG exit rows) |
| cobra | `.` | `WriteStringAndCheck` | v1.1.2..v1.10.2 | exit (GG exit rows) |
| cobra | `.` | `(*Command).AddCommand` | v1.0.0..v1.10.2 | ECB-C1, ECB-P2 |
| cobra | `.` | `(*Command).AddGroup` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `(*Command).Execute` | v1.0.0..v1.10.2 | ECB-K3 |
| cobra | `.` | `(*Command).ExecuteC` | v1.0.0..v1.10.2 | ECB-K3 |
| cobra | `.` | `(*Command).ExecuteContext` | v1.0.0..v1.10.2 | ECB-K3 |
| cobra | `.` | `(*Command).ExecuteContextC` | v1.2.0..v1.10.2 | ECB-K3 |
| cobra | `.` | `(*Command).InitDefaultCompletionCmd` | v1.6.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `(*Command).InitDefaultHelpCmd` | v1.0.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `(*Command).RemoveCommand` | v1.0.0..v1.10.2 | ECB-C1 |
| cobra | `.` | `(*Command).ResetCommands` | v1.0.0..v1.10.2 | ECB-C1, ECB-R2 |
| cobra | `.` | `(*Command).SetArgs` | v1.0.0..v1.10.2 | ECB-K3 |
| cobra | `.` | `(*Command).SetCompletionCommandGroupID` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `(*Command).SetGlobalNormalizationFunc` | v1.0.0..v1.10.2 | ECB-U1 |
| cobra | `.` | `(*Command).SetHelpCommand` | v1.0.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `(*Command).SetHelpCommandGroupID` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `Command` | v1.0.0..v1.10.2 | ECB-K1 |
| cobra | `.` | `CompletionOptions` | v1.2.0..v1.10.2 | ECB-R2 |
| cobra | `.` | `Group` | v1.6.0..v1.10.2 | ECB-H1 |
| cobra | `.` | `EnableCaseInsensitive` | v1.6.0..v1.10.2 | ECB-U1 |
| cobra | `.` | `EnablePrefixMatching` | v1.0.0..v1.10.2 | ECB-U1 |
| go-sdk | `mcp` | `ServerOptions.PageSize` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P5) |
| go-sdk | `mcp` | `ServerOptions.SubscribeHandler` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P5) |
| go-sdk | `mcp` | `ServerOptions.UnsubscribeHandler` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P5) |
| go-sdk | `mcp` | `Tool.Annotations` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `Tool.InputSchema` | v1.8.0-pre.1..v1.9.1 | EMG-P2 (P5) |
| go-sdk | `mcp` | `Tool.Name` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `Tool.OutputSchema` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P5) |
| go-sdk | `mcp` | `Tool.Title` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `ToolAnnotations.DestructiveHint` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `ToolAnnotations.ReadOnlyHint` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `ToolAnnotations.Title` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `AddTool` | v1.8.0-pre.1..v1.9.1 | EMG-R1, EMG-P2 |
| go-sdk | `mcp` | `NewSSEHandler` | v1.8.0-pre.1..v1.9.1 | serving (d) |
| go-sdk | `mcp` | `NewServer` | v1.8.0-pre.1..v1.9.1 | EMG-K1, EMG-H1 (P5) |
| go-sdk | `mcp` | `NewStreamableHTTPHandler` | v1.8.0-pre.1..v1.9.1 | serving (d) |
| go-sdk | `mcp` | `(*Server).AddReceivingMiddleware` | v1.8.0-pre.1..v1.9.1 | EMG-H1, EMG-U1 (P8) |
| go-sdk | `mcp` | `(*Server).AddSendingMiddleware` | v1.8.0-pre.1..v1.9.1 | EMG-H1, EMG-U1 (P8) |
| go-sdk | `mcp` | `(*Server).AddTool` | v1.8.0-pre.1..v1.9.1 | EMG-R1, EMG-P2 |
| go-sdk | `mcp` | `(*Server).Connect` | v1.8.0-pre.1..v1.9.1 | serving (not a root event) |
| go-sdk | `mcp` | `(*Server).RemoveTools` | v1.8.0-pre.1..v1.9.1 | EMG-U1 |
| go-sdk | `mcp` | `(*Server).Run` | v1.8.0-pre.1..v1.9.1 | root event (P3') |
| go-sdk | `mcp` | `Implementation` | v1.8.0-pre.1..v1.9.1 | EMG-K1 |
| go-sdk | `mcp` | `MethodHandler` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P8) |
| go-sdk | `mcp` | `Middleware` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P8) |
| go-sdk | `mcp` | `Server` | v1.8.0-pre.1..v1.9.1 | EMG-K1 |
| go-sdk | `mcp` | `ServerOptions` | v1.8.0-pre.1..v1.9.1 | EMG-H1 (P5) |
| go-sdk | `mcp` | `Tool` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `ToolAnnotations` | v1.8.0-pre.1..v1.9.1 | EMG-R1 |
| go-sdk | `mcp` | `ToolHandler` | v1.8.0-pre.1..v1.9.1 | EMG-H1 |
| go-sdk | `mcp` | `ToolHandlerFor` | v1.8.0-pre.1..v1.9.1 | EMG-H1 |
| mcp-go | `mcp` | `NewStructuredToolHandler` | v0.44.0..v1.8.0 | EMG-H1 |
| mcp-go | `mcp` | `NewTool` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `NewTypedToolHandler` | v0.44.0..v1.8.0 | EMG-H1 |
| mcp-go | `mcp` | `WithDestructiveHintAnnotation` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `WithReadOnlyHintAnnotation` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `WithTitleAnnotation` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `WithToolAnnotation` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `WithToolTitle` | v0.54.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `WithoutDefaultAnnotations` | v1.6.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `ToolAnnotation` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `mcp` | `ToolOption` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `server` | `NewMCPServer` | v0.44.0..v1.8.0 | EMG-K1, EMG-H1 (P8) |
| mcp-go | `server` | `NewSSEServer` | v0.44.0..v1.8.0 | serving (c) |
| mcp-go | `server` | `NewStdioServer` | v0.44.0..v1.8.0 | serving (c) |
| mcp-go | `server` | `NewStreamableHTTPServer` | v0.44.0..v1.8.0 | serving (c) |
| mcp-go | `server` | `NewTestServer` | v0.44.0..v1.0.0-beta.1 | serving (c), no root event |
| mcp-go | `server` | `NewTestStreamableHTTPServer` | v0.44.0..v1.0.0-beta.1 | serving (c), no root event |
| mcp-go | `server` | `ServeStdio` | v0.44.0..v1.8.0 | root event (P3') |
| mcp-go | `server` | `WithHooks` | v0.44.0..v1.8.0 | EMG-H1, EMG-U1 (P8) |
| mcp-go | `server` | `WithToolFilter` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `WithToolHandlerMiddleware` | v0.44.0..v1.8.0 | EMG-H1 (P8) |
| mcp-go | `server` | `(*MCPServer).AddSessionTool` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).AddSessionTools` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).AddTaskTool` | v0.44.0..v1.8.0 | EMG-R3 |
| mcp-go | `server` | `(*MCPServer).AddTaskTools` | v0.44.0..v1.8.0 | EMG-R3, EMG-P2 |
| mcp-go | `server` | `(*MCPServer).AddTool` | v0.44.0..v1.8.0 | EMG-R2 |
| mcp-go | `server` | `(*MCPServer).AddTools` | v0.44.0..v1.8.0 | EMG-R3, EMG-P2 |
| mcp-go | `server` | `(*MCPServer).DeleteSessionTools` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).DeleteTools` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).GetHooks` | v0.45.0..v1.8.0 | EMG-H1, EMG-U1 (P8) |
| mcp-go | `server` | `(*MCPServer).RegisterSession` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).SetTools` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `(*MCPServer).Use` | v0.47.0..v1.8.0 | EMG-H1 (P8) |
| mcp-go | `server` | `(*SSEServer).Start` | v0.44.0..v1.8.0 | root event (P3') |
| mcp-go | `server` | `(*StdioServer).Listen` | v0.44.0..v1.8.0 | root event (P3') |
| mcp-go | `server` | `(*StreamableHTTPServer).Start` | v0.44.0..v1.8.0 | root event (P3') |
| mcp-go | `server` | `Hooks` | v0.44.0..v1.8.0 | EMG-H1, EMG-U1 (P8) |
| mcp-go | `server` | `MCPServer` | v0.44.0..v1.8.0 | EMG-K1 |
| mcp-go | `server` | `ServerTaskTool` | v0.44.0..v1.8.0 | EMG-R3 |
| mcp-go | `server` | `ServerTool` | v0.44.0..v1.8.0 | EMG-R3 |
| mcp-go | `server` | `ToolFilterFunc` | v0.44.0..v1.8.0 | EMG-U1 |
| mcp-go | `server` | `ToolHandlerFunc` | v0.44.0..v1.8.0 | EMG-H1 |
| mcp-go | `server` | `ToolHandlerMiddleware` | v0.44.0..v1.8.0 | EMG-H1 (P8) |

The refused symbols (an object passed to one, or a server one is called
on, is unproven; `TestEntryAPIAuditGo` generates a program per method and
function of the command and server packages and checks it refuses):

- cobra `doc`: `GenMan`, `GenManTree`, `GenManTreeFromOpts`, `GenMarkdown`, `GenMarkdownCustom`, `GenMarkdownTree`, `GenMarkdownTreeCustom`, `GenReST`, `GenReSTCustom`, `GenReSTTree`, `GenReSTTreeCustom`, `GenYaml`, `GenYamlCustom`, `GenYamlTree`, `GenYamlTreeCustom`
- go-sdk `auth`: `TokenInfo.Extra`
- go-sdk `jsonrpc`: `MakeID`
- go-sdk `mcp`: `AddReceivingCustomMethod`, `AddSendingCustomMethod`, `CallCustomMethod`, `(*CallToolParams).GetProgressToken`, `(*CallToolParams).SetProgressToken`, `(*CallToolParamsRaw).GetProgressToken`, `(*CallToolParamsRaw).SetProgressToken`, `(*CancelledParams).GetProgressToken`, `(*CancelledParams).SetProgressToken`, `(*ClientCapabilities).AddExtension`, `(*ClientSession).Tools`, `(*CreateMessageParams).GetProgressToken`, `(*CreateMessageParams).SetProgressToken`, `(*CreateMessageWithToolsParams).GetProgressToken`, `(*CreateMessageWithToolsParams).SetProgressToken`, `(*DiscoverParams).GetProgressToken`, `(*DiscoverParams).SetProgressToken`, `(*ElicitParams).GetProgressToken`, `(*ElicitParams).SetProgressToken`, `(*GetPromptParams).GetProgressToken`, `(*GetPromptParams).SetProgressToken`, `(*InitializeParams).GetProgressToken`, `(*InitializeParams).SetProgressToken`, `(*InitializedParams).GetProgressToken`, `(*InitializedParams).SetProgressToken`, `(*ListPromptsParams).GetProgressToken`, `(*ListPromptsParams).SetProgressToken`, `(*ListResourceTemplatesParams).GetProgressToken`, `(*ListResourceTemplatesParams).SetProgressToken`, `(*ListResourcesParams).GetProgressToken`, `(*ListResourcesParams).SetProgressToken`, `(*ListRootsParams).GetProgressToken`, `(*ListRootsParams).SetProgressToken`, `(*ListToolsParams).GetProgressToken`, `(*ListToolsParams).SetProgressToken`, `(*LoggingMessageParams).GetProgressToken`, `(*LoggingMessageParams).SetProgressToken`, `(*Meta).SetMeta`, `(*PingParams).GetProgressToken`, `(*PingParams).SetProgressToken`, `(*PromptListChangedParams).GetProgressToken`, `(*PromptListChangedParams).SetProgressToken`, `(*ReadResourceParams).GetProgressToken`, `(*ReadResourceParams).SetProgressToken`, `(*ResourceListChangedParams).GetProgressToken`, `(*ResourceListChangedParams).SetProgressToken`, `(*RootsListChangedParams).GetProgressToken`, `(*RootsListChangedParams).SetProgressToken`, `(*ServerCapabilities).AddExtension`, `(*SetLoggingLevelParams).GetProgressToken`, `(*SetLoggingLevelParams).SetProgressToken`, `(*ToolListChangedParams).GetProgressToken`, `(*ToolListChangedParams).SetProgressToken`, `(Meta).GetMeta`
- mcp-go `client`: `NewInProcessClient`, `NewInProcessClientWithOptions`, `NewInProcessClientWithSamplingHandler`, `(*Client).IterTools`, `InvalidToolHandler`
- mcp-go `client/transport`: `JSONRPCRequest.Params`, `NewInProcessTransport`, `NewInProcessTransportWithOptions`, `NewJSONRPCErrorResponse`
- mcp-go `mcp`: `AdditionalProperties`, `AsAudioContent`, `AsBlobResourceContents`, `AsEmbeddedResource`, `AsImageContent`, `AsTextContent`, `AsTextResourceContents`, `AsToolResultContent`, `AsToolUseContent`, `DefaultArray`, `EncodeHeaderValue`, `ExtractMap`, `ExtractParamHeaderBindings`, `ExtractString`, `GenerateParamHeaders`, `GetTextFromContent`, `Items`, `NewJSONRPCError`, `NewJSONRPCErrorDetails`, `NewJSONRPCResultResponse`, `NewListToolsResult`, `NewLoggingMessageNotification`, `NewMetaFromMap`, `NewRequestId`, `NewToolResultErrorf`, `NewToolResultJSON`, `NewToolResultStructured`, `NewToolResultStructuredOnly`, `NewToolUseContent`, `NewToolWithRawSchema`, `ParseAnnotations`, `ParseArgument`, `ParseContent`, `ParseResourceContents`, `ParseSamplingContent`, `ParseStringMap`, `Properties`, `PropertyNames`, `RelatedTaskMeta`, `SchemaFor`, `SchemaForRaw`, `TypeKey`, `ValidateParamHeaderAnnotations`, `ValidateParamHeaders`, `ValidateParamHeadersLookup`, `WarmFor`, `WithCachedInputSchema`, `WithCachedInputSchemaKey`, `WithCachedOutputSchema`, `WithCachedOutputSchemaKey`, `WithInputSchema`, `WithRawInputSchema`, `(*Meta).GetMetaField`, `(*Meta).SetMetaField`, `(*Meta).SetSubscriptionID`, `(*Meta).SubscriptionID`, `(*SchemaCache).Get`, `(*SchemaCache).Warm`, `(CallToolRequest).BindArguments`, `(CallToolRequest).GetArguments`, `(CallToolRequest).GetRawArguments`, `(RequestId).Value`, `Tool`
- mcp-go `mcptest`: `NewServer`, `(*Server).AddTool`, `(*Server).AddTools`
- mcp-go `server`: `FilterSupportedVersions`, `ServerFromContext`, `SubscriptionIDFromContext`, `WithAllowedHosts`, `WithAppendQueryToMessageEndpoint`, `WithBasePath`, `WithBaseURL`, `WithCORSAllowCredentials`, `WithCORSAllowedHeaders`, `WithCORSAllowedMethods`, `WithCORSAllowedOrigins`, `WithCORSExposedHeaders`, `WithCORSMaxAge`, `WithDisableLocalhostProtection`, `WithDisableStreaming`, `WithDynamicBasePath`, `WithEndpointPath`, `WithErrorLogger`, `WithEventStore`, `WithHTTPContextFunc`, `WithHTTPServer`, `WithHeartbeatInterval`, `WithInProcessSamplingHandler`, `WithKeepAlive`, `WithKeepAliveInterval`, `WithLogger`, `WithMaxRequestBodyBytes`, `WithMessageEndpoint`, `WithMetaPropagator`, `WithPromptFilter`, `WithProtectedResourceMetadata`, `WithQueueSize`, `WithRequestProtocolInfo`, `WithSSEAllowedHosts`, `WithSSECORS`, `WithSSEContextFunc`, `WithSSEDisableLocalhostProtection`, `WithSSEEndpoint`, `WithSSEMaxRequestBodyBytes`, `WithSSEProtectedResourceMetadata`, `WithSessionIDGenerator`, `WithSessionIdManager`, `WithSessionIdManagerResolver`, `WithSessionIdleTTL`, `WithSessionOwner`, `WithStateLess`, `WithStateful`, `WithStaticBasePath`, `WithStdioContextFunc`, `WithStreamableHTTPCORS`, `WithStreamableHTTPLogger`, `WithStreamableHTTPProtocolVersions`, `WithStreamableHTTPServer`, `WithSubscriptionID`, `WithSupportedProtocolVersions`, `WithTLSCert`, `WithUseFullURLForMessageEndpoint`, `WithWorkerPoolSize`, `(*SSEServer).SendEventToSession`
- mcp-go `server/servertest`: `NewTestServer`, `NewTestStreamableHTTPServer`
- mcp-go `util`: `Logger.Errorf`, `Logger.Infof`

Every other audited symbol has no effect. The pass's method and option
tables (`entry.GoAPINames`) name only read and no-effect symbols;
`TestEntryAPIAuditGo` checks that each no-effect method of a command or
server, called on a proven one, leaves the claims unchanged.


### Dependency audit

The calls a program makes before a registration decide whether the
registration runs on every run. The dependency audit classifies the
functions and methods of the dependencies a Go program calls most (read
from their API listings and sources, never run; `entry.GoDeps`,
`internal/extract/entry/pass_go_deps.txt`; a test keeps the table equal
to the audit records):

| dependency | releases | symbols | classes |
|---|---|---|---|
| Go standard library | the API listing of go1.27.4 (`$GOROOT/api/go1*.txt`), for a module whose `go` directive is at most 1.27; a symbol counts from the release that added it, up to the directive | 5473 functions and methods, 491 variables (their types type the calls on them) | exits 45, may block indefinitely 186, returns (normally or by a panic) 5242 (42 of them run code their receiver holds) |
| `github.com/spf13/pflag` | v1.0.3, v1.0.4, v1.0.5, v1.0.6, v1.0.7, v1.0.8, v1.0.9, v1.0.10, v1.1.0 (every release from the lowest an audited cobra requires to the newest), at the version the module requires (GT-12) | 418 | may exit 4 (`Parse`, `ParseAll`: ExitOnError), may panic on a startup check 320 (flag definitions 317, `ShorthandLookup` 2, `SetNormalizeFunc` 1), returns 94 (51 of them run the flags' Values) |
| cobra, go-sdk `mcp`, mark3labs `server` and `mcp` | the audited releases | 970 | may exit 2 (`CheckErr`, `WriteStringAndCheck`), blocks 17 (serving, client waits), may panic on a startup check 37, returns 914 (20 of them run code the command holds) |

Each row also records the type of the first result (`(*cobra.Command).Flags`
returns `*pflag.FlagSet`, `flag.NewFlagSet` returns `*flag.FlagSet`) and
which parameters may run repository code (a function, an interface). A
method call is classified when the syntax states its receiver's type or
the receiver is the result of an audited call (`cmd.Flags().StringVarP(..)`).
A call that returns is no exit only when every argument where it may run
repository code is a literal, a constant, a value of a basic or audited
type, or an audited call's result; otherwise, and for a call that runs
code its receiver holds (`log.Printf` writes to a writer set earlier,
pflag's getters run the flags' Values), it rests on EA-5 as a call of
code outside the audit does. Exits of the standard library: `os.Exit`,
`syscall.Exit`, `syscall.Exec`, `runtime.Goexit`, `runtime.Breakpoint`,
`log.Fatal*`, `log.Panic*` (also on a `*log.Logger`), `flag.Parse` and
`(*flag.FlagSet).Parse`, signals to the own process
(`(*os.Process).Kill`, `Signal`, `syscall.Kill`), `plugin.Open`,
`net/http/cgi.Serve` and the `testing` exits. Calls that may block
indefinitely: servers (`http.ListenAndServe*`, `Serve*`,
`(*http.Server).ListenAndServe*`, `Serve*`, `Shutdown`, `fcgi.Serve`,
`rpc.Accept`, `ServeConn`, `ServeCodec`), accepts, reads of connections,
files, pipes and readers (`io.ReadAll`, `io.Copy`, `bufio.Scanner.Scan`,
`(*os.File).Read`, `fmt.Scan*`, decoders), waits and locks
(`(*sync.WaitGroup).Wait`, `(*sync.Mutex).Lock`, `(*exec.Cmd).Run`,
`(*os.Process).Wait`), HTTP requests without a deadline
(`http.Get`, `(*http.Client).Do`) and database round trips
(`database/sql`).

### Startup checks

A call that panics only when a check fails is no exit; the check guards
the claims of its program or server when it may run on some serving run
(not proven to run on no run before the root event; an audited call's
check: the programs whose import closure holds its package, proof
rules). Proven to fail on every run that reaches it, it refuses those
claims in both tiers; not evaluated, they are unproven in the fact tier
and rest on EA-3 in the inferred tier.
Per library and release line, the checks the pass evaluates (proven to
pass: a fact; proven to fail: refused in both tiers) and those that rest
on EA-3 in the inferred tier (the fact tier gives the guarded claims
`handler: unproven`):

| library | lines | check | evaluated (fact) | rests on EA-3 |
|---|---|---|---|---|
| cobra | C3 (v1.6.0, in `AddCommand`), C4, C5 (every `ExecuteC`) | a child's `GroupID` names a group its parent added | a literal `GroupID` against the literal groups `AddGroup` adds on the parent (C4, C5); a failing one on a conditional registration fails every run that adds it (the program's handlers refused) | a non-literal `GroupID` or group, a store of either or `AddGroup` on an unproven target, `SetHelpCommandGroupID`, `SetCompletionCommandGroupID`, any group at v1.6.0 |
| cobra | all | a self-add (`AddCommand`) | on proven objects (ECB-P2); a conditional one that may run fails every run that reaches it (the program's handlers refused) | none: an unproven argument gives no child |
| cobra | C2..C5 (from v1.5.0) | `MarkFlagsMutuallyExclusive`, `MarkFlagsOneRequired`, `MarkFlagsRequiredTogether` name defined flags | none | every call |
| cobra | all | `Eq`'s argument types | none | every call |
| cobra | all | the merge of the parents' persistent flags (`mergePersistentFlags`, from `LocalFlags`, `InheritedFlags`, `ParseFlags`, `Find`, `Execute*`, ...): a shorthand two merged flags use | per command path, over the flags read below (a clash among flags that run on every serving run creating their commands: that command refused) | when the flag definitions are not read; a clash only flags that may each run make (that command's handler) |
| pflag | v1.0.3..v1.1.0 | a flag definition (`Bool`, `StringVarP`, `Var`, `Func`, ...): a name or shorthand defined twice in a set, a shorthand longer than one character | every definition that may run is on a proven command's `Flags()` or `PersistentFlags()`, written on the call's result or on a local bound once to it whose every occurrence is a call's receiver, with literal names and shorthands, runs at most once on its set (in the function that creates the command, or in `main` or `init`; in no loop, except a range over a literal list of string literals or constants, unrolled), and the module has no normalization function; a name defined twice fails when one of the two definitions runs on every serving run that creates the command (or both are elements of one unrolled range) | a definition through a parameter, a stored set, a non-literal name, a definition that may run more than once (a loop, a function called from elsewhere), two definitions of a name that may each run on some run only, `AddFlag`, `AddFlagSet`, `AddGoFlag`, `AddGoFlagSet`, `TextVar` (a reflect type check), a set a file outside the capture may reach |
| pflag | v1.0.3..v1.1.0 | `ShorthandLookup` of a name longer than one character | a literal (longer than one character: fails) | any other argument |
| pflag | v1.0.3..v1.1.0 | `SetNormalizeFunc` renames defined flags | none | every call |
| go-sdk | S1 | `NewServer`'s implementation and options | literal (EMG-K1, EMG-H1) | any other value |
| go-sdk | S1 | `AddTool`'s input and output schemas, the generic `AddTool`'s decode, resolution and inference (GA-834, GA-1003; T104 second review RG2, developer decision 2026-12-08: accepted shapes) | the accepted shapes S1-P and S1-I below (proven to pass: a fact); proven to fail: no input schema or `nil`, an evaluated input schema whose type is absent or not `"object"`, an `In` of `*any`, a scalar, slice, array or module type over one, an inference that fails on a refused `jsonschema` tag (EMG-P2) | every other schema or type: a schema from a call, a variable or a constant, a key that is a constant or a concatenation, a keyword outside S1-P (`pattern`, `$ref`, `default`, `minLength`, `x-` extensions, ...), a value of another JSON type (`"properties": "q"`, an imaginary number), an `In` or `Out` outside S1-I (a map, an interface, a library type, a generic type, a type parameter, a local type), and every inference and generic-path decode when the module does not select jsonschema-go v0.4.3; refused in both tiers (no fact, no EA-3): every schema check of a module whose build takes jsonschema-go from a module of the repository (the main module or a module the `go.work` uses carries its path: no audited release names that code, VF2 A4) |
| go-sdk | S1 | `AddResource` (a URI `url.Parse` rejects), `AddResourceTemplate` (an invalid URI template), `NewClient`, `(*MemoryEventStore).SetMaxBytes`, `URLElicitationRequiredError` | none | every call |
| mcp-go | M1, M2 | the task-tool clash | literal registrations (EMG-P2): both kinds on every serving run, or one kind on every serving run and the other on some (fails every run that reaches it) | two registrations of the name that may each run on some run only (an unread registration refuses, EMG-R3) |
| mcp-go | M2 | `x-mcp-header` annotations in `AddTools`, `AddTaskTools`, `SetTools` | options the rows read and that set no header | `WithInputSchema`, `WithRawInputSchema`, an option the rows do not read |

The standard library's panics (a `regexp.MustCompile` of a bad pattern) are
classed with its returns: the audit lists none as a startup check.

Accepted shapes of go-sdk's schema checks (row S1; RG2 A3..A6). The fact
tier claims a go-sdk tool's handler past these checks only for the forms
below, each reproduced exactly at go-sdk v1.8.0-pre.1 to v1.9.1 (their
`Server.AddTool`, `toolForErr`, `setSchema` and `AddTool` are the same text
at every admitted release) with jsonschema-go v0.4.3: every admitted
go-sdk release requires v0.4.3, the newest release of the module
(`go list -m -versions`, 2026-12-08); a module whose `go.mod` (or
workspace) requires another release, excludes or replaces it, or vendors
it, leaves the decode and inference not evaluated, and a module whose
build takes jsonschema-go from a module of the repository (the main
module or a workspace module carrying its path, GT-21) has every go-sdk
schema check refused in both tiers (VF2 A4). Code:
`goPass.schemaCheck`, `mapSchema`, `structSchema`, `inferCheck`,
`goAcceptedStruct`, `goAcceptedField`, `goJSONSchemaRead`; probes
`rg2-sdkaccmap`, `rg2-sdkaccstruct`, `rg2-sdkaccinfer` (facts),
`rg2-sdkconstkey`, `rg2-sdkconcatkey`, `rg2-sdkpropstr`,
`rg2-sdkpattern`, `rg2-sdkimag`, `rg2-sdklocal` (EA-3), `rg2-sdkanyptr`
(a proven panic).

- S1-P, a provided schema (`InputSchema`, `OutputSchema`), on the method
  and the generic path alike. (a) A `map[string]any` or
  `map[string]interface{}` literal whose every key is a string literal
  (no constant, no concatenation) of the keywords below and every value a
  literal of the keyword's kind: `type`, `title`, `description`, `format`
  (a string literal); `required` (a `[]string` or `[]any` literal of
  string literals); `enum` (a `[]string` or `[]any` literal of string,
  number, boolean or nil literals); `minimum`, `maximum` (a number
  literal, signed or not, no imaginary literal); `properties` (a
  `map[string]any` literal of string-literal keys whose values are schema
  maps of this shape); `items` (a schema map of this shape);
  `additionalProperties` (a boolean literal or a schema map of this
  shape). (b) A `&jsonschema.Schema{..}` literal whose every element is
  keyed by the fields `Type`, `Title`, `Description`, `Format` (string
  literals), `Required` (a `[]string` literal of string literals), `Enum`
  (a `[]any` literal of such literals), `Items`, `AdditionalProperties`
  (a `&jsonschema.Schema{..}` literal of this shape), `Properties` (a
  `map[string]*jsonschema.Schema` literal of string-literal keys whose
  values are `{..}` or `&jsonschema.Schema{..}` literals of this shape).
  Why they pass: `Server.AddTool` marshals a map schema (server.go:358,
  372: the listed literals encode) and checks the input schema's type
  (server.go:342-377: an input schema passes only with type `"object"`);
  its `x-mcp-header` check finds no annotation (no listed keyword names
  one, streamable_headers.go:312-365); on the generic path `setSchema`
  decodes a map into `*jsonschema.Schema` (server.go:584-593: every listed
  key is the exact JSON name of a Schema field of that JSON type, so
  encoding/json's case-insensitive match and the `Extra` map are never
  reached, schema.go:380-507) and resolves it with `ValidateDefaults`
  (resolve.go:150-330, validate.go:50-72: its checks read `$schema`,
  `$id`, `$anchor`, `$dynamicAnchor`, `$ref`, `$dynamicRef`, `pattern`,
  `patternProperties`, `$vocabulary`, `default`, `dependencies`, both of
  `type` as a string and an array, both of `items` as a schema and an
  array, `propertyOrder`: none of them is listed). Keywords left out
  because the pass does not reproduce their check: `default` (validated
  against its schema), `pattern`, `patternProperties` (compiled),
  `$ref`, `$dynamicRef`, `$id`, `$anchor`, `$defs`, `definitions`,
  `$schema` (resolved), `dependencies` (decoded two ways), `items` as an
  array, `type` as an array, `minLength`, `maxLength`, `minItems`,
  `maxItems`, `minProperties`, `maxProperties`, `minContains`,
  `maxContains` (decoded through their own integer type), and every
  other keyword (`Extra`, `x-mcp-header` included).
- S1-I, an inferred schema (the generic `mcp.AddTool` with no
  `InputSchema` or no `OutputSchema`): `In` exactly `any` (the special
  case, server.go:392-394: the object schema); `In` and `Out` a module
  struct type `T` or `*T` (`setSchema` strips one pointer, server.go:535-
  538; not a map, an interface, a library or other package's type, a
  generic type, a type parameter or a local type) declared in the builds
  that select it as a struct (every declaration accepted, VF A2), or a
  module named type or alias of one, with no embedded field and no cycle
  (infer.go:127-133), whose every exported field (a Unicode upper-case
  first letter) not omitted by `json:"-"` (util.go:434-456; unexported
  and omitted fields are never inferred) has no `jsonschema` tag that is
  empty or matches `^[^ \t\n]*=` (infer.go:329-336) and a type of the
  accepted kinds: a predeclared `bool`, `string`, integer or float type
  (`byte`, `rune` and `uintptr` included), `any`, an interface literal
  (infer.go:118-218: a schema each), `time.Time` (initialSchemaMap,
  infer.go:384-396: a string schema), a pointer, slice or array of an
  accepted kind, a map with the predeclared `string` key and an accepted
  value, an accepted module struct, or a module named type or alias over
  an accepted kind. `Out` exactly `any` infers nothing (server.go:410). The inferred schemas then resolve (no keyword `Resolve` checks is
  ever set by the inference). A handler's types are read in its
  declaration's file: a name among the type parameters of the handler,
  of its receiver's type or of an enclosing function, or among the types
  declared in its function or an enclosing one (payload
  `GoEntryFunc.LocalTypes`), is not evaluated (RG2 A6 class: a local type
  may shadow the package type of that name).

Anything outside these shapes gives the handlers of the registration's
server no fact from the schema check: `handler: unproven` in the fact
tier and the handler under EA-3 in the inferred tier, never a claimed
panic unless EMG-P2 proves one.

### Toolchain rows

The go command's rules that decide which files and which library version
make the program (`entry.GoToolchain`): **handled** (the rows read it),
**refused** (not claimed as a fact) or **environment** (a standing
environment row or an assumption). `TestEntryToolchainGo` keeps the table
1:1 with `entry.GoToolchain` and checks that every handled and refused row
names fixtures that exist.

| row | class | rule | fixtures | environment |
|---|---|---|---|---|
| GT-1 | handled | Every non-test `.go` file of a package directory is compiled together: a store, removal or registration in a file of the package without a library import is part of the program. | `entry-go-round0/revego-r3`, `entry-go-round0/revego2-a5` | - |
| GT-2 | handled | `_test.go` files are compiled only by `go test`: their occurrences change no production claim; a test file importing a library is read for its own servers (`scope: test`). | `entry-go-round0/revego2-a9a`, `entry-go-round0/revego2-a9b`, `entry-go-round0/revego2-a9c`, `entry-go-round0/revego2-b2` | - |
| GT-3 | handled | Directories named `testdata` and files and directories starting with `_` or `.` are never built: neither what they register nor what they declare is part of a program (a declaration there is read by no rule; T104 verification VF, A2). | `entry-go-closed/ca16`, `entry-go-round0/cf-buildtype` | - |
| GT-4 | handled | A `//go:build` line selects the file per build configuration: what it registers is conditional; `//go:build ignore`, and a constraint (with the file name suffix) that no configuration satisfies (`linux && windows`), is never built: what it registers, declares or names is in no program (VF2 C1). A declaration (type, function, method, variable, constant) is selected per build exactly as a registration: a name declared in several files that different builds select is read only by rules that hold for every declaration (VF A2). | `entry-go-round0/revego-r7`, `entry-go-round0/revego2-v-r7`, `entry-go-round0/cf-buildtype`, `entry-go-round0/gf8-nevertag` | - |
| GT-5 | handled | A legacy `// +build` line constrains the file as `//go:build` does. | `entry-go-round0/revego2-v-r7` | - |
| GT-6 | handled | A `_GOOS`, `_GOARCH` or `_GOOS_GOARCH` file name suffix is an implicit constraint: conditional, and its declarations are selected per build as GT-4 says. | `entry-go-round0/revego2-v-r7`, `entry-go-round0/cf-buildtype` | - |
| GT-7 | handled | A file with `import "C"` is built only with cgo: conditional; one whose constraint excludes cgo (`//go:build !cgo`, `// +build !cgo`) is never built (VF2 C1). | `entry-go-round0/revego2-a13`, `entry-go-round0/vf2-cgonever` | - |
| GT-8 | handled | A registration is unconditional only when every build configuration selects its file and the files it is reached through. A claim that depends on a declaration some builds select differently (a type the schema inference reads, a function a call names) is stated for no build as a fact: a check failing in some builds only refuses the handler in both tiers without a startup panic; each declaration of a called function runs in the builds that select it (conditional), and the call may exit or block in both tiers. | `entry-go-round0/revego-r7`, `entry-go-round0/revego2-a13`, `entry-go-round0/cf-buildtype` | - |
| GT-9 | handled | `init` functions run before `main` for every imported package, a blank import included: an `init` is a root function. A root reached only through another package is ECB-D (the probe of a blank-imported package adding a child to such a root stays unclaimed). Root events and registrations are ordered by the initialization order of each program (Go specification, "Package initialization" and "Program execution": package variables; the `init` functions of each package, imported packages first, within a package without a cgo file by file name and declaration order; then `main`), never across programs: a registration every entry of which runs after an `init`'s root event is not served by it (no claim when no later root event of a program that runs it may serve it, conditional otherwise; VF A8). A file importing `"C"` comes after every other file of its package, whatever its name (the go command passes `CgoFiles` to the compiler after `GoFiles`; a build without cgo leaves it out; T104 second review RG2, A2). | `entry-go-round0/revego-r13a`, `entry-go-round0/cf-initexec`, `entry-go-round0/cf-initlater`, `entry-go-round0/cf-initprog`, `entry-go-round0/rg2-cgoinit`, `entry-go-round0/rg2-cgoinit2` | - |
| GT-10 | handled | A package belongs to the module of the nearest `go.mod` above it; a directory with its own `go.mod` is another module. | `entry-go-round0/revego2-a14c` | - |
| GT-11 | handled | `//line` changes positions only, `//go:generate` runs only under `go generate`, `//go:embed` embeds files; `//go:linkname` binds a body from elsewhere: EA-1. | `entry-go-toolchain/gt11` | EA-1 (//go:linkname) |
| GT-12 | handled | With `go 1.17` or later in the main `go.mod`, the listed requirement is the selected version (module graph pruning). | `entry-go-round0/revego-r1` | - |
| GT-13 | refused | A `go` directive before 1.17, or none: the version is unknown. | `entry-go-closed/ca14o` | - |
| GT-14 | handled | A `replace` of the library in the main module's `go.mod` that applies to the required version (one naming that version on the left, which takes precedence, or one naming none; one naming another version has no effect: VF B2): to the same module at a release (`m => m vX`, `m vOld => m vX`), that release is selected; to a directory of the repository or to another module, the library code is the replacement's: every claim of the module rests on EA-2 (`version_read` the required release when admitted or inside a line; none otherwise, and no record). A module a replace names by a directory of the repository is part of the build: its writes of `os.Args` refuse the dispatch as the module's own do (VF2 A3). | `entry-go-round0/revego2-a14a`, `entry-go-round0/revego2-a14b`, `entry-go-round0/cf-replfork`, `entry-go-round0/cf-replver`, `entry-go-round0/cf-replnoop`, `entry-go-round0/vf2-argsnested` | EA-2 (a replace with a directory or another module) |
| GT-15 | refused | An `exclude` of the library: the version is unknown. | `entry-go-closed/ca14x` | - |
| GT-16 | handled | A `retract` directive has no effect on a build that requires an explicit version. | `entry-go-toolchain/gt16` | - |
| GT-17 | handled | The `toolchain` directive and GOTOOLCHAIN choose the toolchain; no row depends on it (beyond `go1.N` build tags, GT-4). | `entry-go-toolchain/gt17` | - |
| GT-18 | handled | The `ignore`, `tool` and `godebug` directives change no program the rows read. | `entry-go-toolchain/gt18` | - |
| GT-19 | handled | A committed generated file is read like any file; a file `go generate` would write but the repository does not hold is GT-20. | `entry-go-toolchain/gt19` | GT-20 (files go generate would write but the repository does not hold) |
| GT-20 | environment | Standing environment row: the program is built from the repository's own files from inside it (GOWORK unset or `auto`, GOFLAGS without `-modfile`, `-overlay`, `-tags` or `-mod=mod`, the target and cgo as GT-8, generated files committed). A build that changes these builds another program; the claims do not describe it. | - | standing environment row: GOWORK, GOFLAGS (-modfile, -overlay, -tags, -mod=mod), the target and cgo as GT-8, generated files committed |
| GT-21 | handled | A `go.work` in the module's directory or above, inside the repository: the selected version is the highest the `use`d modules require (MVS), a fact when every `use`d module is in the repository with `go 1.17` or later and neither the `go.work` nor a `use`d `go.mod` replaces or excludes the library; otherwise unknown. A `vendor/modules.txt` next to the `go.work` (`go work vendor`): the workspace builds from it, under GT-22's rule (VF A3): every claim rests on EA-2, and a listing that disagrees leaves no record. A module the `go.work` uses (or the main module) whose path is a library's (jsonschema-go, cobra, go-sdk, mcp-go, pflag), or a prefix of it, supplies that library's code whatever the requirements say: its selection is unknown and no audited release names the code, so nothing rests on it (VF2 A4): no record of that library's commands or tools, and for jsonschema-go every go-sdk schema check refused in both tiers. Every module the `go.work` uses is part of the build: its writes of `os.Args` refuse the dispatch (VF2 A3). | `entry-go-round0/revego2-a14c`, `entry-go-closed/ca14w`, `entry-go-round0/cf-workvendor`, `entry-go-round0/vf2-sdkworkjs`, `entry-go-round0/vf2-sdkmainjs`, `entry-go-round0/gf8-cobrawork`, `entry-go-round0/gf8-cobramain`, `entry-go-round0/vf2-argswork` | EA-2 (a vendor directory next to the go.work) |
| GT-22 | handled | `vendor/modules.txt` next to the `go.mod` (or, in workspace mode, next to the `go.work`: GT-21): the version is known only when it lists the library at the required version, marked explicit, without a replacement (otherwise the build fails: no record). The go command builds from `vendor/` without checking its files against `go.sum`, so every claim of a vendored module rests on EA-2 (no fact record). | `entry-go-toolchain/gt22a`, `entry-go-toolchain/gt22b`, `entry-go-round0/cf-vendored`, `entry-go-round0/cf-workvendor` | EA-2 (vendored library code) |
| GT-23 | handled | The checksum database fixes a downloaded release's content: the release the build selects from the module cache is the one the API audit read (GONOSUMDB, GOPRIVATE and `-insecure` builds are GT-20; vendored and replaced library code is not checked against it: GT-14, GT-22). | `entry-go-round0/revego-r1` | GT-20 (GONOSUMDB, GOPRIVATE, -insecure) |
| GT-24 | handled | The selected version must be an admitted release; inside an audited line but not read: EA-2 (inferred tier); otherwise outside. | `entry-go-toolchain/gt24`, `entry-go-round0/revego-r12` | EA-2 (a release inside an audited line that was not read) |

### Rules of Go and its toolchain implemented by hand

The pass implements these rules itself (it runs no type checker and no go
command). Each names the reference it follows and the round-0 probes
(`testdata/fixtures/entry-go-round0`) or fixtures that check it against
the real libraries (oracle) or a direct run; a rule the pass applies
conservatively (it claims less than the rule allows) says so.

| rule | reference | where the pass applies it | probes |
|---|---|---|---|
| Exported identifiers: the first character is a Unicode upper-case letter | Go specification, "Exported identifiers" (`unicode.IsUpper`; `reflect.StructField.IsExported`) | the schema inference's fields, the run analysis's entry points (exported functions and methods), the closed world's names used by uncaptured files | `cf-unitag`, `cf-sdktag` |
| Scope of a local: from the end of its declaration to the end of the innermost block; parameters, receiver and results in the whole body; a local shadows a package-level name or an import | Go specification, "Declarations and scope" | `goAt.scope`, `inScope`; a call of a shadowed package function resolves to nothing | `cf-scope`, `cf-uncalled`, `cf-progscope` |
| Predeclared identifiers (the types `any`, `error`, `comparable` and the scalar types; the constants `true`, `false` and `iota`; the zero value `nil`; the builtin functions) are identifiers of the universe block, not keywords: a local, a parameter, result or receiver, a local type or type parameter, or a package-level var, const, type or func in any file of the package (which encloses every file; for a test file the package's test files too) may declare the same name and shadows them there | Go specification, "Predeclared identifiers", "Declarations and scope", "Blocks" | every read of a predeclared name or literal goes through one check, `universe` (no local of the record chain, no local type or type parameter, no package-level declaration of any kind in a built file: payload `GoFacts.Predeclared`, version 22): builtins and conversions (`builtin`, `callExit`, `inertArg`, `declaredBasic`, `provenOtherValue`, `typeOfValue`, `moduleOnly`, the hint reader, the tool-set change scan; VF2 A1), the literals `true`, `false` and `nil` (`boolOf`, `isNil`, `literal`, `pureLiteral`, `jsonScalar`: `Hidden`, `DisableDefaultCmd`, `Aliases: nil`, `Run`/`RunE: nil` in a literal and in a store, a nil command or server returned, a nil field write, `cobra.CheckErr(nil)`, `mcp.NewServer(nil, ..)`, nil options, `ReadOnlyHint`, `DestructiveHint`, mark3labs' hint options and property options, schema `nil`, booleans and scalars; T104 GF9), the deciding literal of `&&` and `||` (a record whose chain or package may declare `true` or `false` has no never-run operand: `boolShadow`, `boolShadowed`; package initializers likewise) and the predeclared types of the schema checks (`goStringMap`, `goSliceLiteral`, `goAcceptedField`, `goAnyType`, `nonObject`). A shadowed name is read as an unknown value (an unknown attribute, an unevaluated schema, a call that may exit), never as the literal; a declaration named `true`, `false`, `nil` or `iota` never closes the world (`closed`: its uses are not kept as occurrences). The capture reads the four constant names on the left of `:=` and `=`, in a range clause and in a type switch's alias as the names they are (payload version 23). `iota` reaches no claim: no claim reads an `iota`-dependent constant (`stringOf`, `constOf` fold string literals only). A declaration in a file no build selects, or in a test file for the non-test build, shadows nothing (`builtOnly`, `OwnPackageFiles`) | `cf-names`, `cf-sdktag`, `vf2-argslenvar`, `vf2-argscaptype`, `gf8-argslenfile`, `gf8-panicvar`, `gf8-sdknewvar`, `gf9-consttrue`, `gf9-nilvar`, `gf9-localfalse`, `gf9-pkgtrue`, `gf9-sdkschemabool`, `gf9-sdknilimpl`, `gf9-m3consttrue`, `gf9-nevershadow` |
| Import names: the package clause names an imported package (not its directory); an explicit alias, `.` and `_`; a final `/vN` element is a major version suffix | Go specification, "Import declarations"; Go modules reference, "Major version suffixes" | `importsOf`, `dotImports` | `cf-names`, `entry-go-grammar/dotimport` |
| Logical operators evaluate the right operand only when the left does not decide the result | Go specification, "Logical operators" | the capture's `GoBlockShort`/`GoBlockNever` blocks; package-level initializers (`goWalkLazy`); function literals written in the right operand (`neverAt`) | `cf-shortcirc`, `cf-shortconst`, `cf-m3short`, `cf-lazyinit`, `cf-m3defer` |
| Go and defer statements evaluate the function value and arguments where written; the deferred call runs when the function returns | Go specification, "Go statements", "Defer statements" | the capture walks them in the enclosing block; `deferredAfterEvent`, the late calls of `reachable` | `cf-deferargs`, `cf-deferreg`, `cf-m3defer` |
| A function literal called where it is written, parenthesized or not, runs there | Go specification, "Function literals", "Calls" | the capture's `calleeHold` (payload version 20) | `cf-deferreg`, `cf-callback` |
| Statements and control flow: return, goto and labels, break and continue with and without a label, fallthrough, switch and select, terminating loops | Go specification, "Statements", "Terminating statements" | the flow graph (`GoEntryFunc.Flow`) | `cf-goto`, `cf-gotojump`, `cf-breaklabel`, `cf-continuelabel`, `cf-fallthrough`, `cf-switchall`, `cf-switchnomatch`, `cf-select`, `cf-forbreak`, `cf-exitbranches` |
| Panics unwind through deferred calls, which may recover; `os.Exit` ends the program without them; the program ends when `main` returns | Go specification, "Handling panics", "Program execution"; package `os` | `recoverFree`, `goRec.ends`, `waits` | `cf-initexit`, `cf-initreturn`, `cf-gostmt`, `cf-gowait`, `cf-defer` |
| Package initialization: package variables, then the init functions (imported packages first; within a package in the order the go command presents the files, by name, and in declaration order), then `main`; per program. The go command presents a package's files without cgo by name, then its files importing `"C"` by name, and leaves the latter out without cgo (RG2 A2) | Go specification, "Package initialization", "Program execution"; `go list` `GoFiles`, `CgoFiles` | `initOrder`, `precedes`, `programsOf` | `cf-initexec`, `cf-initlater`, `cf-initprog`, `revego-r13a`, `rg2-cgoinit`, `rg2-cgoinit2` |
| Method values and the receiver type stated by the syntax | Go specification, "Method values", "Method sets" | `handler`, `typeOf` | `entry-go-mcp/gosdk` (a method value handler, oracle `TestGoMCPOracle`), `cf-m3methodparam` |
| Type declarations: a defined type over another type, an alias naming the same type | Go specification, "Type declarations" | `typeDecls`, `underlying` (a defined type over a struct infers the struct's schema) | `cf-unitag`, `cf-sdktag` |
| Struct tags: `key:"value"` pairs read with `reflect.StructTag.Lookup` | package `reflect`, "StructTag"; jsonschema-go v0.4.3 infer.go:329-336, 399 | `inferFails`, `goAcceptedStruct`, `goTagWordEq` | `cf-sdktag`, `cf-unitag`, `rg2-sdkaccinfer` |
| Build selection of files and declarations: `//go:build` and `// +build`, `_GOOS`/`_GOARCH` suffixes, `import "C"`, `_test.go`, `testdata`, `_` and `.` prefixes; a file no configuration selects (a constraint nothing satisfies, a cgo file whose constraint excludes cgo) is never built | `go help buildconstraint`; package `go/build`, "Build Constraints" (`MatchFile`; a file importing `"C"` is ignored without cgo) | `goBuilt` (`golang.BuildSelected`, the structure rows' evaluation over every port, cgo and custom tag; VF2 C1), `golang.BuildConditional`, `goImportsC`, `builtOnly`, `typeDecls`, `declsOf` | `revego-r7`, `revego2-v-r7`, `revego2-a13`, `revego2-a9a`, `cf-buildtype`, `entry-go-closed/ca16`, `vf2-cgonever`, `gf8-nevertag` |
| The package of a file and the module of a package (the nearest `go.mod`) | `go help packages`; Go modules reference, "Modules, packages, and versions" | `golang.ModuleAt`, `golang.OwnPackageFiles` | `revego2-a14c`, `cf-initprog` |
| Module selection: the `go` directive and graph pruning, `require`, `replace` (with and without a version on the left, to a release, a directory or another module), `exclude`, `go.work` (MVS over its modules), `vendor/modules.txt` next to a `go.mod` or a `go.work`; a module of the build list (the main module, a module the `go.work` uses) whose path is a library's, or a prefix of it, supplies that library's packages whatever the requirements say | Go modules reference, "go.mod files", "Module graph pruning", "replace directive", "Workspaces", "Vendoring", "Resolving a package to a module"; `go help work` | `requirement`, `substituted`, `workspace`, `goVendorAgrees`, `librarySupplied` (VF2 A4), `buildModules` (VF2 A3) | `revego-r1`, `revego2-a14a`, `revego2-a14b`, `revego2-a14c`, `cf-replfork`, `cf-replver`, `cf-replnoop`, `cf-vendored`, `cf-workvendor`, `entry-go-closed/ca14o`, `entry-go-closed/ca14x`, `entry-go-closed/ca14w`, `entry-go-toolchain/gt22a`, `vf2-sdkworkjs`, `vf2-sdkmainjs`, `gf8-cobrawork`, `gf8-cobramain` |
| cobra's routing of a word: `stripFlags` drops words starting with `-`; `findNext` returns the first child whose name or alias matches (`strings.EqualFold` under `EnableCaseInsensitive`, prefixes after exact matches under `EnablePrefixMatching`); the implicit `help` and `completion` | cobra command.go and completions.go at v1.0.0..v1.10.2 (API audit) | `emitCommands`, `defaultCommands` | `cf-helpchild`, `cf-casehelp` |
| String literals: interpreted and raw literals decoded as the compiler does (escapes, raw newlines); a constant's value is a string literal or `+` of such constants, folded at compile time | Go specification, "String literals", "Constant expressions"; `strconv.Unquote` | the capture's literal reduction (`facts.GoString`, payload), `stringOf`, `constOf` (a name, a tool name, a `GroupID`); a literal the capture cannot decode is no string (conservative) | `rg2-strlit`, `rg2-strcobra`, `entry-go-mcp/gosdk` (constants, oracle `TestGoMCPOracle`) |
| Keys of schema literals: a map schema's key is read only when spelled as a string literal; a constant or a concatenation (whose value the compiler folds) is not read as a key, and the schema is not evaluated (EA-3, never a claimed panic; RG2 A3) | Go specification, "Composite literals", "Constant expressions" | `schemaCheck`, `mapSchema` (S1-P) | `rg2-sdkconstkey`, `rg2-sdkconcatkey`, `rg2-sdkaccmap` |
| Local types and type parameters: a type declared in a function body, or a type parameter of a function or of a method's receiver type, is in scope in the signature and body of that function and of the literals in it, shadowing a package type of the same name | Go specification, "Declarations and scope", "Type parameter declarations" | payload `GoEntryFunc.LocalTypes` (version 21), `localTypes`, `goNamesType`: a handler type naming one is not evaluated (S1-I) | `rg2-sdklocal` |
| `os.Args` is a variable of type `[]string`: an element store (in any assignment form: a range clause's or a select receive's target included), `copy`, a slice or an alias shares or writes the backing array cobra's `ExecuteC` parses; every package of the build list may write it, and only the repository's code is read | Go specification, "Slice types", "Appending to and copying slices", "Assignment statements", "For statements with range clause", "Select statements"; package `os`; cobra command.go (`ExecuteC`) | `argsShared` (payload `GoEntryUse.Read`, version 21; range and receive targets as stores, version 22), the other modules of the build (`buildModules`); code outside the repository: EA-6 | `rg2-argsidx`, `rg2-argscopy`, `rg2-argsalias`, `rg2-argspass`, `rg2-argsread`, `vf2-argsrangeassign`, `vf2-argsselect`, `gf8-userange`, `gf8-useselect`, `vf2-argsnested`, `vf2-argswork`, `gf8-argsworkwhole`, `gf8-argsnotbuilt`, `vf2-argsext` |

### Range tables and switches

T126 class 3b (ADR 0103 Revision 8): the forms of a range clause and of an
expression switch the command table row ECB-K4 meets, from the Go
specification ("For statements with range clause": the range expression
is evaluated once before the loop and each iteration assigns a copy of
one element to the iteration variables; "Composite literals"; "Expression
switches": the tag is evaluated once and compared with `==` to each case
value from top to bottom and left to right, the first match runs and
`default` only when none does, wherever it is written; "Fallthrough
statements"; "Comparison operators": pointers are equal when they point
to the same variable) at Go 1.27.5. A pointer copied from a table element
denotes the element's command, so a write through it is a write of that
command. Each form is read or refused; the code keeps the same list
(`goRangeSwitchAudit`, `TestGoRangeSwitchAudit`), and `goSwitchRuns` is
checked against the Go runtime on every switch shape it reads
(`TestGoSwitchRunsOracle`). Fixtures `ca18` (read) and `ca18n` (refused)
of `entry-go-closed`, and `ranged` of `entry-go-cobra`.

| form | disposition | where |
|---|---|---|
| `for k, v := range []*cobra.Command{a, b}` | read | `rangeTable`; payload `GoEntryUse.Range` (version 27) |
| `for k, v := range [N]*cobra.Command{..}`, `[...]*cobra.Command{..}` | read | `rangeTable` |
| `for k := range ..`, `for range ..`, `for _, _ := range ..` | read | no value variable: the elements are only counted |
| an element with an index key (`[...]T{2: x}`) | refused | a keyed element (`elem` occurrence) |
| an operand that is no composite literal (a name, a call, `append`, a slice or conversion, `&[N]T{..}`) | refused | the literal's elements are occurrences of another kind |
| an element type other than `*cobra.Command` (`[]any`, `[]cobra.Command`, a map literal) | refused | `rangeTable` |
| a string, integer, channel or function operand | refused | no composite of commands |
| `for k, v = range ..` (outer variables assigned) | refused | binding kind `range_assign` |
| the value variable bound or assigned again in its function or a function literal | refused | `boundOnce` |
| an occurrence of the value variable the closed world does not list (an address, a copy, a store into another value) | refused | `rangeElemOcc` through `closed` |
| `switch v { case a, b: .. }` on the value variable with proven command case values | read | `switchOcc`, `clausesRun`; payload `GoEntrySwitch` (version 27) |
| `default` clause, written anywhere | read | `goSwitchRuns` |
| `fallthrough` | read | `goSwitchRuns` (a clause holding one passes to the next in source order) |
| a switch with an initializer (`switch x := ..; v {}`) | refused | not recorded: `switchOcc` refuses the tag |
| a case value that is no proven command object | refused | `switchOcc` |
| a switch without a tag (`switch { case v == a: }`), an `if v == a` | read | a comparison; no clause narrows the elements |
