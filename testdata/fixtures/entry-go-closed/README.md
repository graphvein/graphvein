# entry-go-closed

T104 (ADR 0103), the closed-world probes of the Go entry rows
(`docs/contract/claims/entry-go.md`, ECB-* and EMG-*): each directory is its
own Go module, so a module-wide refusal changes only its probe. The golden
is `entry-go-closed.golden.json` (`internal/index/entrygo/entry_go_test.go`,
`TestEntryGoFixtures`); `TestGoClosedOracle` compares the claims with
cobra's and the SDKs' own listings when `GRAPHVEIN_GO_CLOSED_ORACLE` names
the dumps of the scratch drivers.

| probe | form |
|---|---|
| `ca1` | a tuple store with a two-result call, a store through `*p`, a copy written through `*p`, a tuple store with equal counts |
| `ca2`, `ca2x` | `RemoveCommand` as a method value; passed as a function value |
| `ca3`, `ca3g` | `RemoveCommand` through an interface parameter; through a struct embedding an interface |
| `ca4` | `DisableDefaultCmd` through the address of `CompletionOptions`; through `Root()` |
| `ca5`, `ca5v` | a package with no cobra import renames a command through a field; hides an exported package var |
| `ca6` | `Execute` reached through a helper and through two helpers; a helper that may exit |
| `ca8` | a child aliased `completion` by a store; a child whose name is not a literal |
| `ca9` | a test file that adds, self-adds, removes and renames (not part of the program) |
| `ca13` | a cgo file registering a child and holding a helper that does |
| `ca14`, `ca14x`, `ca14o`, `ca14w` | the library replaced; excluded; a go directive before 1.17; a workspace |
| `cp5` | a group the parent never adds (in a branch, unconditional), a literal group, a group from a call |
| `ma1` | a tool definition copied and renamed, written through its pointer, renamed (mark3labs) |
| `ma2`, `ma2v` | `DeleteTools` and `RemoveTools` as method values |
| `ma3` | `DeleteTools` through an interface parameter; through a struct embedding the server |
| `ma7` | registrations after go-sdk `Run`, after a helper that runs, after mark3labs `ServeStdio` |
| `ma9` | a test file registering a task tool of a production tool's name and deleting it |
| `ma10` | a field holding two servers in turn; a field stored by a helper between two registrations |
| `ma11` | a map schema of type string, a named slice input (both panic); a `time.Time` input, a chan field (not proven); a map schema of type object |
| `ma12` | a tool deleted between its registration as a tool and as a task tool; deleted through a helper |
| `ma13` | a registration in a cgo file |
| `ma14`, `ma14w` | go-sdk replaced by v0.2.0; a workspace |
| `ca15`, `ca15v` | `SetArgs` with a fixed list on the root; a store to `os.Args` |
| `ca16` | files the go command never builds: under `testdata`, a leading `_`, `//go:build ignore` |
| `ca17`, `ca17n` | T126: stores through `*p` whose pointee holds no command by value (a module composite through a receiver, `new(T)` locals, range variables over tables of anonymous structs, a map table and a local table, a standard library pointer conversion): the names are kept; a store through a pointer to a struct holding a `cobra.Command` by value: the module's commands are refused |
| `ca19`, `ca19n`, `ca19g`, `ca19p`, `ca19v`, `ca19b`, `ca19s` | T147: the `Reset` method protoc-gen-go writes for each message (`*x = T{}` over fields of a third-party library's types), a struct holding such a message, a generic library type, an anonymous struct and a cobra type other than `Command`, and stores through pointers whose type the module's declarations state (a method's second result, a map's element, a field of a range variable, a package-level var, an address of an element), deepcopy-gen's `DeepCopyInto`, a library type of `gopkg.in/yaml.v3` and a generic struct of the module: the names are kept; refused: a `cobra.Command` by value inside an anonymous struct field; a generic library type or a generic struct of the module instantiated with `cobra.Command`; a pointer a module function returns as `*cobra.Command`; a command read through an address of a slice element, stored through the pointer `Root()` returns; an int parameter declared again in a block as such a pointer |
| `ca20`, `ca20n`, `ca20a`, `ca20v` | T147: a generic function storing through its parameter: every call passes an address of a field, a pointer to a module type or such a parameter: the names are kept; one call passes the root that `Root()` returns: refused; the address of the root's own variable passed to such a function, or held by a local that is stored through: the closed world refuses the root |
| `ca21` | T147: `SetHelpCommand` on a root: the help command from a function, one with the alias of a child (the commands are kept, the default commands left out), one with a group the root never adds (the root is refused: every run panics) |
| `ca22a`, `ca22p`, `ca22s`, `ca22t`, `ca22n`, `ca22g`, `ca22m`, `ca22x`, `ca22k`, `ca22e` | T147 review: each renames the root through a store, so the commands are refused: a pointer whose own address is taken, a local and a parameter (`a`, `p`); an inner name that hides a parameter (`s`); a type parameter, a function's own alias and a generic receiver with the name of a package's type (`t`, `n`, `g`); an alias of `cobra.Command` and a generic store in another module of the repository, replaced by a folder (`m`, `x`). `k`: another module whose stores reach no command, kept. `e`: `Execute` on a parameter and on a function's result, a notice and no command |
| `ca18`, `ca18n` | T126 class 3b: commands listed in a range over a table literal and adjusted in a switch on the range variable (ollama's shape): each element kept, a clause applied only to the elements its case values match (a `Hidden` store in one clause, a `fallthrough` into a `Deprecated` store, `AddCommand` through the variable of an array table); refused: a range over an `append` result, a case value from a call, the variable's address, the variable bound again, a range clause assigning an outer variable, an indexed element, the variable copied out of the loop |
| `ca23m`, `ca23l`, `ca23v`, `ca23f`, `ca23x` | T147 review: a store through a field of a generic struct whose type parameter has the name of a package's type: in a method, a local, a declared var, a field of a field, a struct of another module; refused |
| `ca24`, `ca24n` | T147 review: a generic store in another module of the repository that only gets addresses of numbers, kept; one in a package whose name is not its folder's that also gets the root, refused |
| `ca25`, `ca25a`, `ca25k` | T147 review: `&x.Root().Use` bound to a local and as an argument, refused; the address of a field of that name of a type of the module, kept |
| `ca26` | T147 review: `Execute` on a parameter beside a root that is read: the commands and no notice |
| `mp5` | conditional registrations whose schema comes from a call or whose input has a chan field |
| `mb3` | go-sdk receiving middleware, mark3labs tool middleware, hooks, `Use` |
| `mb4` | middleware added in test files: `Use` on a test file's mark3labs server, go-sdk receiving middleware through a helper of another test file (the test tools' handlers unproven, EA-4 in the inferred tier); the production server untouched |

The code compiles against the versions each `go.mod` selects (cobra
v1.10.2, go-sdk v1.9.0, mark3labs/mcp-go v1.7.0; `ca14` cobra v1.1.3 and
`ma14` go-sdk v0.2.0 through their `replace`). No file here is a live
ignore file. `ca16/testdata/extra.go` and `ca16/_skipped.go` are the files
the go command skips, on purpose.
