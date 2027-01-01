package facts

import "github.com/graphvein/graphvein/internal/contract"

// TSEntryVersion identifies the shape of the TypeScript and JavaScript entry
// point payload (TypeScriptFacts.Entry, T104; the grammar audit
// entry-typescript.md, "Grammar audit"). Every extracted TypeScript or
// JavaScript file carries it in TypeScriptFacts.EntryVersion, captured or
// not, so a cached file of any other version is a cache miss: a shape
// change never replays stale entry syntax (as GoModelsVersion does for Go).
// Version 1 is the capture on the syntax tree of unit TB1 (Session 43);
// version 2 (unit TB2) dropped from lite records JSX elements, block
// spans, the exit list and type-only module records; version 3 (unit TB3)
// keeps them again and adds the occurrences of names (Uses) and the call
// hashes to lite records, so the closed world can check every file a
// program evaluates and a registration in one has its identity; version 4
// keeps a lite record's expression trees and call arguments at full depth
// (no TSLiteDepth cut); version 5 captures a tsup configuration file
// (TSGateBuild) in full, so the build output rows can read its object
// literal keys; version 6 marks the branches a process-entry guard
// decides (TSBlock.Guard: `require.main === module`, `!module.parent`,
// `import.meta.main`, a comparison of the module's own path or URL with
// `process.argv[1]`, toolchain rows GTS-43, GTS-47..GTS-49); version 7
// keeps the iterable of a `for ... of` loop on its binding (TSBinding.Of,
// Iterable, Jumps), so a loop over a known array can be unrolled, and a
// lite record's object literals with their keys; version 8 marks the
// statements outside the closed list of startup forms (TSEntryFunc.Shapes,
// rows TSS-*) (claim file entry-typescript.md, section "Payload"); version
// 9 adds the tRPC payload beside it (Facts.TRPC, ADR 0104); version 10 adds
// to it type aliases, inner type names and asserted object literals; version 11 the
// Effect RPC payload (RouteFacts.Effect, ADR 0137); version 12 adds to these
// two the functions of an object that may make a procedure builder, routers
// named by a function's return type, and lists of procedures, and keeps the
// Effect payload of files that import the library through the repository;
// version 13 keeps it for files that name Effect's HTTP client, HTTP servers,
// commands or tools (ADR 0153), and adds RouteFacts.KeyedObjects (ADR 0154)
// and RouteFacts.Uses (ADR 0153).
const TSEntryVersion = 13

// TSMaxDepth bounds a reduced expression tree of the entry payload: deeper
// nodes are kind unknown, as the Go and model payloads bound theirs.
const TSMaxDepth = 32

// TSSpan is a compact span of the entry payload: start line (1-based),
// start column, end line, end column, as contract.Span counts them. The
// payload holds many spans, so they are encoded as one JSON array each.
type TSSpan [4]int

// Contract returns the span as a contract.Span.
func (s TSSpan) Contract() contract.Span {
	return contract.Span{StartLine: s[0], StartColumn: s[1], EndLine: s[2], EndColumn: s[3]}
}

// TSSpanOf converts a contract.Span.
func TSSpanOf(s contract.Span) TSSpan {
	return TSSpan{s.StartLine, s.StartColumn, s.EndLine, s.EndColumn}
}

// TSEntryLibraries are the import specifiers of the libraries the entry
// rows read (commander, its typed wrapper, yargs, the MCP SDK v1 and v2):
// a file that imports or requires one of them, or a subpath of one, passes
// the import gate and is captured in full.
var TSEntryLibraries = []string{"commander", "@commander-js/extra-typings", "yargs", "@modelcontextprotocol/sdk", "@modelcontextprotocol/server"}

// TSEntryLibrary returns the admitted library a module specifier names
// (the library itself or a subpath of it), or "".
func TSEntryLibrary(source string) string {
	for _, lib := range TSEntryLibraries {
		if source == lib || len(source) > len(lib) && source[:len(lib)] == lib && source[len(lib)] == '/' {
			return lib
		}
	}
	return ""
}

// Gates of a captured file (TSEntry.Gate).
const (
	// TSGateImport: the file imports, requires or re-exports an admitted
	// library (TSEntryLibrary).
	TSGateImport = "import"
	// TSGateBin: the file starts with a `#!` line (a script a package's
	// bin field may name; toolchain row GTS-6). Which file a bin field
	// names is read from package.json at link time.
	TSGateBin = "bin"
	// TSGateBuild: a tsup configuration file (`tsup.config.ts` and its
	// other extensions, TSBuildConfig): the build output rows (toolchain
	// row GTS-46) read its entries and options; it is no program.
	TSGateBuild = "build"
)

// TSBuildConfig reports a file name tsup loads as its configuration
// (tsup 8.x `loadTsupConfig`: tsup.config.ts, .cts, .mts, .js, .cjs, .mjs
// in the working directory).
func TSBuildConfig(file string) bool {
	base := file
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' {
			base = file[i+1:]
			break
		}
	}
	switch base {
	case "tsup.config.ts", "tsup.config.cts", "tsup.config.mts", "tsup.config.js", "tsup.config.cjs", "tsup.config.mjs":
		return true
	}
	return false
}

// TSEntry is the entry point syntax of one TypeScript or JavaScript file.
// It is syntax only (rule 31): which value is a library object, which
// file is a bin target or part of a gated file's import graph, and what a
// call does are decided at link time. A file that passes no gate keeps a
// lite record (Lite): its functions, control flow, calls, exits, throws,
// suspensions, stores, module records and the occurrences of names
// (Uses), without object literal keys (Objects), with expression trees
// as deep as a full record's (TSMaxDepth); the link pass reads it for
// files a program evaluates,
// to decide whether a call returns, blocks, exits, defers
// or may register.
type TSEntry struct {
	// Gate is TSGateImport or TSGateBin for a file captured in full; ""
	// for a lite record.
	Gate string `json:",omitempty"`
	// Libraries are the admitted libraries the file's module records name,
	// sorted.
	Libraries []string `json:",omitempty"`
	Lite      bool     `json:",omitempty"`
	// Bin marks a file starting with a `#!` line (also when it passes the
	// import gate).
	Bin bool `json:",omitempty"`
	// Module marks a file with ESM syntax (an import or export
	// declaration): it is strict and its imports are hoisted.
	Module bool `json:",omitempty"`
	// Strict marks a `'use strict'` directive at the start of the program
	// (grammar row TSG-229); a function's own directive is TSEntryFunc.Strict.
	Strict bool `json:",omitempty"`
	// TopLevelAwait marks an await in the module body outside functions
	// (grammar row TSG-24, toolchain GTS-10).
	TopLevelAwait bool `json:",omitempty"`
	// Rejected marks a file the parser recovered from a syntax error
	// (grammar row TSG-237): the link pass reads no claim from it; its
	// ERROR nodes are also refusal markers.
	Rejected bool `json:",omitempty"`
	// Funcs are the records of the file: Funcs[0] is the module body
	// (program), every other one a function, method, accessor, arrow,
	// class static block or field initializer, in source order of its
	// start. A nested record follows the one enclosing it (Parent).
	Funcs []TSEntryFunc `json:",omitempty"`
	// Classes are the class declarations and expressions (TSExpr.Class is
	// 1 + an index here).
	Classes []TSEntryClass `json:",omitempty"`
	// Objects are the object literals of a full record (TSExpr.Obj is 1 +
	// an index here).
	Objects []TSEntryObject `json:",omitempty"`
	// Modules are the module records in source order: import and export
	// declarations, require calls, dynamic imports, `import x =
	// require(..)` and `export =`.
	Modules []TSEntryModule `json:",omitempty"`
	// Refusals are the occurrences of the kinds and forms the grammar
	// audit refuses that the capture can see syntactically, each with its
	// row id (TSEntryRefusal).
	Refusals []TSEntryRefusal `json:",omitempty"`
}

// Record kinds (TSEntryFunc.Kind).
const (
	TSFuncModule      = "module"      // the program
	TSFuncFunction    = "function"    // function declaration or expression
	TSFuncGenerator   = "generator"   // generator function (a call runs nothing, TSG-71)
	TSFuncArrow       = "arrow"       // arrow function
	TSFuncMethod      = "method"      // class or object method
	TSFuncGetter      = "getter"      // get accessor (TSG-225)
	TSFuncSetter      = "setter"      // set accessor
	TSFuncConstructor = "constructor" // class constructor
	TSFuncStatic      = "static"      // class static block (runs at class definition, TSG-34)
	TSFuncField       = "field"       // a class field initializer (static: at definition; instance: at construction)
	TSFuncNamespace   = "namespace"   // a namespace body (an immediately run function, TSG-92)
)

// How a function or class expression is used where it is written
// (TSEntryFunc.Use, TSEntryClass.Use).
const (
	TSUseDeclared  = "declared"  // a declaration (bound by name, hoisted for functions)
	TSUseCalled    = "called"    // called where it is written (`(() => {..})()`)
	TSUseArgument  = "argument"  // passed to a call or `new` (TSEntryFunc.Call names it)
	TSUseStored    = "stored"    // a binding's value, a store's value, an element, a property value or a default
	TSUseReturned  = "returned"  // returned (or an arrow's expression body)
	TSUseDiscarded = "discarded" // an expression statement of its own: never called
	TSUseExported  = "exported"  // `export default` of the expression
	TSUseMember    = "member"    // a class member or object method (TSEntryFunc.Owner)
	TSUseOther     = "other"     // any other position (an operand, a template substitution, ...)
)

// TSEntryFunc is one record: the module body or a function.
type TSEntryFunc struct {
	Kind string
	// Name is the declared name, the method or property name, or the
	// binding a function expression initialises; "" otherwise.
	Name  string `json:",omitempty"`
	Async bool   `json:",omitempty"`
	// Generator marks a generator (also an async generator).
	Generator bool `json:",omitempty"`
	// Static marks a static member.
	Static bool `json:",omitempty"`
	// Strict marks a `'use strict'` directive at the start of the body.
	Strict bool `json:",omitempty"`
	// Use is how the function is used where it is written (TSUse*).
	Use string `json:",omitempty"`
	// Call is 1 + the index in the parent's Calls of the call the
	// function is passed to (Use argument), Arg its argument position.
	Call int `json:",omitempty"`
	Arg  int `json:",omitempty"`
	// Owner is 1 + the index in Classes (a class member) or, as a negative
	// -(1 + index), in Objects (an object method) of the member's owner.
	Owner int `json:",omitempty"`
	// Parent is 1 + the index of the enclosing record, Block the parent's
	// block where the function is written (0 for the module body).
	Parent int `json:",omitempty"`
	Block  int `json:",omitempty"`
	Span   TSSpan
	Params []TSEntryParam `json:",omitempty"`
	// Blocks are the scopes and lazily evaluated parts of the body;
	// Blocks[0] is the body (TSBlock kinds).
	Blocks []TSBlock `json:",omitempty"`
	// BlockSpans are the spans of Blocks, by index.
	BlockSpans []TSSpan `json:",omitempty"`
	// Bindings declare or assign names (TSBinding).
	Bindings []TSBinding `json:",omitempty"`
	// Calls are the call, `new`, tagged template and JSX element
	// expressions of the body outside nested records, each with its
	// tree (a call already recorded is a TSRef to its own entry), in the
	// order the walk reaches them: a call in a callee chain before the
	// call it is the receiver of, a call holding arguments before the
	// calls in its arguments.
	Calls []TSEntryCall `json:",omitempty"`
	// Stores are the writes to targets that are not a plain name (a
	// property, a computed member, a pattern) and the deletes.
	Stores []TSEntryStore `json:",omitempty"`
	// Returns are the return statements (and an arrow's expression body).
	Returns []TSEntryValue `json:",omitempty"`
	// Throws are the throw statements.
	Throws []TSEntryValue `json:",omitempty"`
	// Suspends are the points where the body may suspend: await, for
	// await, yield, and the disposal of `await using` (TSEntrySuspend).
	Suspends []TSEntrySuspend `json:",omitempty"`
	// Exits are the calls whose callee chain names a function the runtime
	// audit classes as exiting (process.exit, process.reallyExit,
	// process.abort, process.kill, process.execve), by name only: the
	// link pass decides whether the name is the runtime's.
	Exits []TSEntryExit `json:",omitempty"`
	// Uses are the value occurrences of names (TSEntryUse; lite records too
	// from version 3),
	// in source order.
	Uses []TSEntryUse `json:",omitempty"`
	// Flow is the control-flow graph of the body (TSFlow): Flow[0] is the
	// entry (zero span), every other node one statement or statement
	// header. Calls that end the program are decided at link time.
	Flow []TSFlow `json:",omitempty"`
	// Shapes are the statements of the body whose own part is outside the
	// closed list of startup forms (rows TSS-* of the claim file, section
	// "Startup shapes"; version 8): a command or tool registered after one
	// runs is no fact (EA-3).
	Shapes []TSEntryShape `json:",omitempty"`
}

// TSEntryShape is one statement outside the closed list of startup
// forms: Form names the first node kind no row lists.
type TSEntryShape struct {
	Form  string
	Block int `json:",omitempty"`
	Span  TSSpan
}

// Block kinds (TSBlock.Kind): lexical scopes, branches, and the lazily
// evaluated operands (grammar rows TSG-127, TSG-168, TSG-200, TSG-207,
// TSG-210..TSG-213, TSG-216, TSG-218..TSG-222).
const (
	TSBlockBody    = "body"     // a record's body
	TSBlockPlain   = "block"    // a `{ }` statement
	TSBlockIf      = "if"       // an if statement (its condition)
	TSBlockThen    = "then"     // an if's consequence or a conditional expression's consequence
	TSBlockElse    = "else"     // an if's alternative or a conditional expression's alternative
	TSBlockLoop    = "loop"     // a for, for-in/of, while or do statement
	TSBlockSwitch  = "switch"   // a switch statement (its discriminant)
	TSBlockCase    = "case"     // a case or default clause's body
	TSBlockTest    = "test"     // a case clause's test (evaluated only when no earlier case matched)
	TSBlockTry     = "try"      // a try block
	TSBlockCatch   = "catch"    // a catch clause
	TSBlockFinally = "finally"  // a finally clause
	TSBlockClass   = "class"    // a class body (its static parts run at definition)
	TSBlockStep    = "step"     // a for statement's increment (after an iteration completes)
	TSBlockAnd     = "and"      // the right operand of && or &&=
	TSBlockOr      = "or"       // the right operand of || or ||=
	TSBlockNullish = "nullish"  // the right operand of ?? or ??=
	TSBlockOpt     = "optional" // the part of a chain after `?.` (member reads, calls and their arguments)
	TSBlockDefault = "default"  // a parameter or pattern default value
	// TSBlockNever is a lazily evaluated part a literal decides never to
	// run (`false && f()`, `true ? a : f()`, `if (false) {..}`): its
	// calls are never made.
	TSBlockNever = "never"
)

// TSBlock is one block: Parent is the index of the enclosing block.
type TSBlock struct {
	Kind   string
	Parent int `json:",omitempty"`
	// Label is the label of a labeled statement the block opens.
	Label string `json:",omitempty"`
	// Guard marks a branch (then, else, and, or) whose condition reads
	// which file is the process's entry (TSGuard kinds): a form of the
	// closed list of toolchain rows GTS-43, GTS-47 and GTS-48, or
	// TSGuardRead for any other condition that reads it (GTS-49). The
	// pass decides the branch per program: its own file run as the entry,
	// or a module another program loads.
	Guard string `json:",omitempty"`
	// GuardNot: the branch runs when the guard's form is false (an else
	// branch, `!==`, `!`, the right operand of `||`). GuardPart: the form
	// is one operand of a `&&` condition, so the branch runs only when it
	// holds as stated (and the other operands hold).
	GuardNot  bool `json:",omitempty"`
	GuardPart bool `json:",omitempty"`
}

// Process-entry guards (TSBlock.Guard). Each closed-list form is true
// exactly when the module is the process's entry file, as Node v24
// decides it; the pass decides each per program and module format.
const (
	// TSGuardMain: `require.main === module` (or `==`, operands either
	// way; `!==` and `!=` negate it): CommonJS (GTS-43).
	TSGuardMain = "require.main"
	// TSGuardParent: `!module.parent` (the branch of `module.parent`
	// itself is GuardNot): CommonJS, deprecated (GTS-47).
	TSGuardParent = "module.parent"
	// TSGuardMetaMain: `import.meta.main` (Node 24.2.0 and later): ES
	// module (GTS-43).
	TSGuardMetaMain = "import.meta.main"
	// TSGuardArgvCJS: `__filename` compared with process.argv[1] (or its
	// path.resolve / realpathSync), operands either way (GTS-48).
	TSGuardArgvCJS = "argv1:cjs"
	// TSGuardArgvESM: `import.meta.url` with pathToFileURL(argv[1]).href
	// or `file://${argv[1]}`, or `import.meta.filename` /
	// fileURLToPath(import.meta.url) with argv[1] (or its path.resolve /
	// realpathSync), operands either way (GTS-48).
	TSGuardArgvESM = "argv1:esm"
	// TSGuardRead: any other condition reading the process entry's
	// identity (require.main, module.parent, process.mainModule,
	// import.meta.main, process.argv[1], import.meta.url / filename /
	// dirname or __filename / __dirname together with process.argv, or a
	// name bound to such a value) (GTS-49).
	TSGuardRead = "read"
)

// TSEntryParam is one formal parameter.
type TSEntryParam struct {
	// Names are the names it binds (several for a pattern).
	Names []string `json:",omitempty"`
	// Pattern is the reduced destructuring pattern, if any.
	Pattern *TSExpr `json:",omitempty"`
	// Default is the default value (evaluated in Block, a default block).
	Default *TSExpr `json:",omitempty"`
	Block   int     `json:",omitempty"`
	Rest    bool    `json:",omitempty"`
	// Property is the accessibility modifier of a TypeScript parameter
	// property (`public x`, `readonly x`): a field write at construction
	// (grammar row TSG-10).
	Property string `json:",omitempty"`
	Span     TSSpan
}

// Binding kinds (TSBinding.Kind).
const (
	TSBindVar        = "var"
	TSBindLet        = "let"
	TSBindConst      = "const"
	TSBindUsing      = "using"
	TSBindAwaitUsing = "await_using"
	TSBindFunction   = "function"
	TSBindClass      = "class"
	TSBindImport     = "import"
	TSBindCatch      = "catch"
	TSBindEnum       = "enum"
	TSBindNamespace  = "namespace"
	// TSBindAssign is a write of a plain name (`x = v`, `x += v`, `x++`,
	// a name in a destructuring assignment, a for-in/of target name).
	TSBindAssign = "assign"
	// TSBindLoop is a for-in/of declaration (var, let or const per
	// iteration; Decl names which).
	TSBindLoop = "loop"
)

// TSBinding declares or assigns names. Hoisting and the temporal dead zone
// are recorded per binding (grammar rows TSG-66, TSG-103, TSG-190,
// TSG-230): Scope is the block the name is bound in (the record's body
// for var and function declarations, the block for let, const, class and
// using; the record's body also for a block-level function in sloppy
// mode, which the link pass reads with Strict).
type TSBinding struct {
	Kind  string
	Names []string `json:",omitempty"`
	// Decl is the declaration keyword of a loop binding.
	Decl string `json:",omitempty"`
	// Op is the operator of an assignment ("=", "+=", "&&=", "++", ...).
	Op string `json:",omitempty"`
	// Pattern is the reduced destructuring pattern of a pattern binding.
	Pattern *TSExpr `json:",omitempty"`
	Value   *TSExpr `json:",omitempty"`
	Block   int     `json:",omitempty"`
	Scope   int     `json:",omitempty"`
	// Hoisted: bound at scope entry (a function declaration, initialised
	// there; a var, undefined until the declaration runs).
	Hoisted bool `json:",omitempty"`
	// TDZ: a read before the declaration runs throws (let, const, class,
	// using).
	TDZ bool `json:",omitempty"`
	// Of marks the binding of a `for ... of` loop and Iterable is its
	// iterable expression (version 7); Jumps marks a loop body that may
	// leave an iteration early or suspend (a break, continue, return,
	// throw, await or yield outside nested functions).
	Of       bool    `json:",omitempty"`
	Iterable *TSExpr `json:",omitempty"`
	IterSpan *TSSpan `json:",omitempty"`
	Jumps    bool    `json:",omitempty"`
	// Import is 1 + the index in TSEntry.Modules of an import binding.
	Import int `json:",omitempty"`
	// Func or Class is 1 + the record or class index of a function or
	// class declaration.
	Func  int `json:",omitempty"`
	Class int `json:",omitempty"`
	Span  TSSpan
}

// Expression kinds (TSExpr.Kind).
const (
	TSIdent         = "ident" // Name (decoded); `undefined` stays a name (it may be shadowed, TSG-186)
	TSThis          = "this"
	TSSuper         = "super"
	TSMember        = "member" // Object.Name (a private name keeps its #)
	TSIndex         = "index"  // Object[Index]; a literal key is a member
	TSCall          = "call"   // Object(Args...); Name "`" for a tagged template (version 7)
	TSNew           = "new"    // new Object(Args...)
	TSImportCall    = "import" // import(Args...)
	TSString        = "string" // Value decoded (also a template without substitutions)
	TSNumber        = "number" // Value as written
	TSBool          = "bool"   // Value "true" or "false"
	TSNull          = "null"
	TSTemplate      = "template" // Args are the substitutions
	TSRegex         = "regex"
	TSArray         = "array"    // Args are the elements
	TSObject        = "object"   // Obj
	TSFunc          = "func"     // Func
	TSClass         = "class"    // Class
	TSUnary         = "unary"    // Name operator, Object operand
	TSBinary        = "binary"   // Name operator, Args left and right
	TSLogical       = "logical"  // Name &&, || or ??; Args left and right
	TSCond          = "cond"     // Args condition, consequence, alternative
	TSAssign        = "assign"   // Name operator, Args target and value
	TSUpdate        = "update"   // Name operator, Object operand
	TSSequence      = "sequence" // Args in order
	TSSpread        = "spread"   // Object
	TSAwait         = "await"    // Object
	TSYield         = "yield"    // Object
	TSJSX           = "jsx"      // Name tag, Args attribute values and children
	TSObjectPattern = "opattern" // Args are the properties (TSProp kind via Name: key, Object value pattern)
	TSArrayPattern  = "apattern" // Args are the elements
	TSPatternProp   = "pprop"    // Name the key ("" computed: Index), Object the target pattern, Args[0] a default
	TSRest          = "rest"     // Object
	TSDefault       = "pdefault" // Object the target, Args[0] the default
	TSUnknown       = "unknown"  // beyond the depth bound or a kind the reduction does not model (Name the kind)
	// TSRef is a call, new expression, tagged template or JSX element
	// recorded in the same record's Calls: Ref is 1 + its index there (a
	// nested call is kept once, not repeated in every tree holding it).
	TSRef = "ref"
)

// TSExpr is a reduced expression. Type-only parts (as, satisfies, !,
// type arguments and assertions) are erased.
type TSExpr struct {
	Kind  string
	Name  string `json:",omitempty"`
	Value string `json:",omitempty"`
	// Object is a member's or call's receiver or callee, an operand.
	Object *TSExpr `json:",omitempty"`
	// Index is a computed member key or pattern key.
	Index *TSExpr  `json:",omitempty"`
	Args  []TSExpr `json:",omitempty"`
	// Optional marks a `?.` at this link of a chain.
	Optional bool `json:",omitempty"`
	// Func, Class and Obj are 1 + an index in the record list, Classes
	// or Objects.
	Func  int `json:",omitempty"`
	Class int `json:",omitempty"`
	Obj   int `json:",omitempty"`
	Ref   int `json:",omitempty"`
}

// TSEntryCall is one call, `new`, tagged template or JSX element.
type TSEntryCall struct {
	Call  TSExpr
	Block int `json:",omitempty"`
	// Statement marks a call that is an expression statement of its own
	// (its result is discarded), Awaited one that is directly awaited.
	Statement bool `json:",omitempty"`
	Awaited   bool `json:",omitempty"`
	Span      TSSpan
	// Hash is the content hash of the call's text (the identity of a registration at the call).
	Hash string `json:",omitempty"`
}

// TSEntryStore is a write to a target that is not a plain name, or a
// delete (Op "delete", no value).
type TSEntryStore struct {
	Target TSExpr
	Op     string
	Value  *TSExpr `json:",omitempty"`
	Block  int     `json:",omitempty"`
	Span   TSSpan
}

// TSEntryValue is a return or throw with its value.
type TSEntryValue struct {
	Value *TSExpr `json:",omitempty"`
	Block int     `json:",omitempty"`
	Span  TSSpan
}

// Suspension kinds (TSEntrySuspend.Kind).
const (
	TSSuspendAwait    = "await"
	TSSuspendForAwait = "for_await"
	TSSuspendYield    = "yield"
	// TSSuspendDispose is an `await using` declaration: its disposal
	// awaits at block exit.
	TSSuspendDispose = "dispose"
)

// TSEntrySuspend is a point where the body may suspend.
type TSEntrySuspend struct {
	Kind  string
	Block int `json:",omitempty"`
	Span  TSSpan
}

// TSEntryExit is a call whose callee chain names an exiting runtime
// function (Name is the chain, `process.exit`).
type TSEntryExit struct {
	Name  string
	Block int `json:",omitempty"`
	Span  TSSpan
}

// Use contexts (TSEntryUse.Ctx).
const (
	TSCtxRead      = ""          // any other position
	TSCtxCallee    = "callee"    // the callee chain of a call or new
	TSCtxTarget    = "target"    // the target of an assignment or update
	TSCtxArg       = "arg"       // a direct argument of a call or new
	TSCtxDelete    = "delete"    // the operand of delete
	TSCtxTypeof    = "typeof"    // the operand of typeof
	TSCtxSpread    = "spread"    // a spread operand
	TSCtxShorthand = "shorthand" // a shorthand property value `{ x }`
	TSCtxCompare   = "compare"   // an operand of ==, !=, ===, !== (reads no property)
)

// TSEntryUse is one value occurrence of a name in a full record: an
// identifier, `this` or `arguments`, with the property path read through
// it (`a.b.c` is Name a, Path [b c]; a computed key ends the path with
// "[]" unless it is a literal).
type TSEntryUse struct {
	Name  string
	Path  []string `json:",omitempty"`
	Ctx   string   `json:",omitempty"`
	Block int      `json:",omitempty"`
	Span  TSSpan
}

// TSFlow is one node of a body's control-flow graph, as GoFlow.
type TSFlow struct {
	Span TSSpan
	Next []int `json:",omitempty"`
}

// TSEntryClass is a class declaration or expression.
type TSEntryClass struct {
	Name string `json:",omitempty"`
	// Heritage is the extends expression (TSG-33, TSG-57).
	Heritage *TSExpr `json:",omitempty"`
	// Func is 1 + the record the class is written in, Block its block.
	Func  int    `json:",omitempty"`
	Block int    `json:",omitempty"`
	Use   string `json:",omitempty"`
	// Decorated marks a decorator on the class or a member (TSG-43).
	Decorated bool            `json:",omitempty"`
	Members   []TSEntryMember `json:",omitempty"`
	Span      TSSpan
}

// Member kinds (TSEntryMember.Kind).
const (
	TSMemberMethod      = "method"
	TSMemberGetter      = "getter"
	TSMemberSetter      = "setter"
	TSMemberConstructor = "constructor"
	TSMemberField       = "field"
	TSMemberStatic      = "static_block"
)

// TSEntryMember is one class member in source order.
type TSEntryMember struct {
	Kind   string
	Name   string `json:",omitempty"`
	Static bool   `json:",omitempty"`
	// Key is a computed key's expression (Name "").
	Key *TSExpr `json:",omitempty"`
	// Func is 1 + the record of the member's body or initializer (0: a
	// field without initializer, or a declare field).
	Func int `json:",omitempty"`
	Span TSSpan
}

// Object literal key kinds (TSEntryKey.Kind; grammar rows TSG-121,
// TSG-131, TSG-151, TSG-153, TSG-223..TSG-225).
const (
	TSKeyProperty  = "property"  // key: value
	TSKeyShorthand = "shorthand" // { x }
	TSKeyMethod    = "method"
	TSKeyGetter    = "getter"
	TSKeySetter    = "setter"
	TSKeySpread    = "spread" // ...v
	TSKeyProto     = "proto"  // __proto__: v (sets the prototype)
)

// TSEntryObject is one object literal of a full record.
type TSEntryObject struct {
	Keys []TSEntryKey `json:",omitempty"`
	Span TSSpan
}

// TSEntryKey is one property of an object literal, in source order.
type TSEntryKey struct {
	Kind string
	// Name is the decoded key (a string, a number's text, an identifier
	// or reserved word); "" for a computed key that is no literal (Key)
	// and for a spread.
	Name string `json:",omitempty"`
	// Computed marks a `[k]` key; Key is its expression when not a
	// string or number literal.
	Computed bool    `json:",omitempty"`
	Key      *TSExpr `json:",omitempty"`
	Value    *TSExpr `json:",omitempty"`
	// Func is 1 + the record of a method or accessor.
	Func int `json:",omitempty"`
	Span TSSpan
}

// Module record kinds (TSEntryModule.Kind).
const (
	TSModImport        = "import"         // import declaration (Names; a bare `import 'x'` has none)
	TSModExportFrom    = "export_from"    // export { a as b } from 'x', export * from 'x', export * as ns from 'x'
	TSModExport        = "export"         // export { a as b } (local names)
	TSModExportDecl    = "export_decl"    // export const/function/class/... (Names the declared names)
	TSModExportDefault = "export_default" // export default <expression or declaration>
	TSModExportAssign  = "export_assign"  // export = x (TypeScript)
	TSModRequire       = "require"        // require(<specifier>)
	TSModDynamic       = "dynamic"        // import(<specifier>)
	TSModImportEquals  = "import_equals"  // import x = require('x')
	TSModImportAlias   = "import_alias"   // import x = N.y (TypeScript)
)

// TSEntryModule is one module record.
type TSEntryModule struct {
	Kind string
	// Source is the decoded module specifier ("" when it is no literal).
	Source string `json:",omitempty"`
	// Names are the imported or exported names.
	Names []TSEntryName `json:",omitempty"`
	// Namespace is the local name of `import * as ns` or the exported name
	// of `export * as ns from`; Star marks `export * from`.
	Namespace string `json:",omitempty"`
	Star      bool   `json:",omitempty"`
	// TypeOnly marks `import type` / `export type` (elided, GTS-21).
	TypeOnly bool `json:",omitempty"`
	// Value is the exported expression of export default or export =,
	// the specifier expression of a require or dynamic import that is no
	// literal, the aliased name of an import alias.
	Value *TSExpr `json:",omitempty"`
	// Func and Block are where the record is written (1 + the record
	// index): the module body for declarations, a namespace's record for
	// the exports of a namespace body, any record for a require or
	// dynamic import.
	Func  int `json:",omitempty"`
	Block int `json:",omitempty"`
	Span  TSSpan
}

// TSEntryName is one imported or exported name: Name is the module's
// export name ("default" for a default import), Local the local binding.
type TSEntryName struct {
	Name     string
	Local    string `json:",omitempty"`
	TypeOnly bool   `json:",omitempty"`
}

// TSEntryRefusal is an occurrence of a kind or form the grammar audit
// refuses: Row is the audit row (TSG-43 decorator, TSG-193 with, TSG-196
// direct eval, TSG-197 Function or indirect eval, TSG-223 __proto__ key,
// TSG-224 computed key, TSG-237 a parse error; "unlisted" for a kind the
// audit does not list, "capture_failed" when the capture itself failed),
// Kind the syntax kind.
type TSEntryRefusal struct {
	Row   string
	Kind  string
	Func  int `json:",omitempty"`
	Block int `json:",omitempty"`
	Span  TSSpan
}

var (
	tsFuncKinds  = map[string]bool{TSFuncModule: true, TSFuncFunction: true, TSFuncGenerator: true, TSFuncArrow: true, TSFuncMethod: true, TSFuncGetter: true, TSFuncSetter: true, TSFuncConstructor: true, TSFuncStatic: true, TSFuncField: true, TSFuncNamespace: true}
	tsBlockKinds = map[string]bool{TSBlockBody: true, TSBlockPlain: true, TSBlockIf: true, TSBlockThen: true, TSBlockElse: true, TSBlockLoop: true, TSBlockSwitch: true, TSBlockCase: true, TSBlockTest: true, TSBlockTry: true, TSBlockCatch: true, TSBlockFinally: true, TSBlockClass: true, TSBlockStep: true, TSBlockAnd: true, TSBlockOr: true, TSBlockNullish: true, TSBlockOpt: true, TSBlockDefault: true, TSBlockNever: true}
	tsGuardKinds = map[string]bool{TSGuardMain: true, TSGuardParent: true, TSGuardMetaMain: true, TSGuardArgvCJS: true, TSGuardArgvESM: true, TSGuardRead: true}
	tsBindKinds  = map[string]bool{TSBindVar: true, TSBindLet: true, TSBindConst: true, TSBindUsing: true, TSBindAwaitUsing: true, TSBindFunction: true, TSBindClass: true, TSBindImport: true, TSBindCatch: true, TSBindEnum: true, TSBindNamespace: true, TSBindAssign: true, TSBindLoop: true}
	tsExprKinds  = map[string]bool{TSIdent: true, TSThis: true, TSSuper: true, TSMember: true, TSIndex: true, TSCall: true, TSNew: true, TSImportCall: true, TSString: true, TSNumber: true, TSBool: true, TSNull: true, TSTemplate: true, TSRegex: true, TSArray: true, TSObject: true, TSFunc: true, TSClass: true, TSUnary: true, TSBinary: true, TSLogical: true, TSCond: true, TSAssign: true, TSUpdate: true, TSSequence: true, TSSpread: true, TSAwait: true, TSYield: true, TSJSX: true, TSObjectPattern: true, TSArrayPattern: true, TSPatternProp: true, TSRest: true, TSDefault: true, TSUnknown: true, TSRef: true}
	tsModKinds   = map[string]bool{TSModImport: true, TSModExportFrom: true, TSModExport: true, TSModExportDecl: true, TSModExportDefault: true, TSModExportAssign: true, TSModRequire: true, TSModDynamic: true, TSModImportEquals: true, TSModImportAlias: true}
)

// EntryValid accepts the facts of a file captured by the current entry
// payload version (also a file without entry syntax) and rejects any
// other version or a damaged payload, so a cached file is re-extracted
// instead of trusted. Facts of another language (nil) are valid.
func (t *TypeScriptFacts) EntryValid() bool {
	if t == nil {
		return false
	}
	if t.EntryVersion != TSEntryVersion {
		return false
	}
	return t.Entry == nil || t.Entry.valid()
}

func (e *TSEntry) valid() bool {
	if len(e.Funcs) == 0 || e.Funcs[0].Kind != TSFuncModule {
		return false
	}
	if e.Lite != (e.Gate == "") {
		return false
	}
	for i := range e.Funcs {
		f := &e.Funcs[i]
		if !tsFuncKinds[f.Kind] || f.Parent > i || len(f.Blocks) == 0 || len(f.BlockSpans) != len(f.Blocks) || len(f.Flow) == 0 {
			return false
		}
		for j, b := range f.Blocks {
			if !tsBlockKinds[b.Kind] || j > 0 && b.Parent >= j || b.Guard != "" && !tsGuardKinds[b.Guard] {
				return false
			}
		}
		n := len(f.Blocks)
		for _, b := range f.Bindings {
			if !tsBindKinds[b.Kind] || b.Block >= n || b.Scope >= n || !b.Pattern.valid(e, 0) || !b.Value.valid(e, 0) || !b.Iterable.valid(e, 0) {
				return false
			}
		}
		for _, c := range f.Calls {
			if c.Block >= n || !c.Call.valid(e, 0) {
				return false
			}
		}
		for _, s := range f.Stores {
			if s.Block >= n || !s.Target.valid(e, 0) || !s.Value.valid(e, 0) {
				return false
			}
		}
		for _, sh := range f.Shapes {
			if sh.Block >= n || sh.Form == "" {
				return false
			}
		}
		for _, list := range [][]TSEntryValue{f.Returns, f.Throws} {
			for _, v := range list {
				if v.Block >= n || !v.Value.valid(e, 0) {
					return false
				}
			}
		}
		for _, fl := range f.Flow {
			for _, x := range fl.Next {
				if x <= 0 || x >= len(f.Flow) {
					return false
				}
			}
		}
	}
	for _, m := range e.Modules {
		if !tsModKinds[m.Kind] || m.Func > len(e.Funcs) || !m.Value.valid(e, 0) {
			return false
		}
	}
	for _, r := range e.Refusals {
		if r.Row == "" || r.Func > len(e.Funcs) {
			return false
		}
	}
	return true
}

func (x *TSExpr) valid(e *TSEntry, depth int) bool {
	if x == nil {
		return true
	}
	if depth > TSMaxDepth+1 || !tsExprKinds[x.Kind] || x.Func > len(e.Funcs) || x.Class > len(e.Classes) || x.Obj > len(e.Objects) {
		return false
	}
	if !x.Object.valid(e, depth+1) || !x.Index.valid(e, depth+1) {
		return false
	}
	for i := range x.Args {
		if !x.Args[i].valid(e, depth+1) {
			return false
		}
	}
	return true
}
