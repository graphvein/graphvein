package facts

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// RsEntryVersion identifies the shape of the Rust entry point payload
// (RustFacts.Entry, T104; the Rust grammar audit, rows RSG-n). Every
// extracted Rust file carries it in RustFacts.EntryVersion, captured or
// not, so a cached file of any other version is a cache miss: a shape
// change never replays stale entry syntax (as PyEntryVersion does for
// Python). Version 1 is the capture on the syntax tree of unit RB1
// (Session 43).
const RsEntryVersion = 1

// RsMaxDepth bounds a reduced expression tree of the entry payload: deeper
// nodes are kind unknown, as the other languages' payloads bound theirs.
const RsMaxDepth = 32

// RsSpan is a compact span of the entry payload: start line (1-based),
// start column, end line, end column, as contract.Span counts them (32-bit:
// the payload holds a span per occurrence, call, binding and flow node).
type RsSpan [4]int32

// Contract returns the span as a contract.Span.
func (s RsSpan) Contract() contract.Span {
	return contract.Span{StartLine: int(s[0]), StartColumn: int(s[1]), EndLine: int(s[2]), EndColumn: int(s[3])}
}

// RsSpanOf converts a contract.Span.
func RsSpanOf(s contract.Span) RsSpan {
	return RsSpan{int32(s.StartLine), int32(s.StartColumn), int32(s.EndLine), int32(s.EndColumn)}
}

// RsEntryLibraries are the crate names (as a path writes them: a hyphen is
// an underscore) of the libraries the entry rows read: clap and the crates
// it re-exports (clap_builder, clap_derive), rmcp and its macros
// (rmcp-macros). A file whose paths, use declarations, extern crates or
// attributes name one of them passes the library gate and is captured in
// full.
var RsEntryLibraries = []string{"clap", "clap_builder", "clap_derive", "rmcp", "rmcp_macros"}

// RsEntryLibrary returns the admitted library a path names by its first
// segment (`clap::Parser`, `::rmcp::ServerHandler`), or "".
func RsEntryLibrary(path string) string {
	path = strings.TrimPrefix(path, "::")
	top, _, _ := strings.Cut(path, "::")
	for _, lib := range RsEntryLibraries {
		if top == lib {
			return lib
		}
	}
	return ""
}

// Gates of a captured file (RsEntry.Gate), in the order they are tried.
const (
	// RsGateLibrary: a path of the file names an admitted library (a use
	// declaration, an extern crate, a path in an expression, type,
	// pattern or macro, an attribute path or a token of an attribute's
	// arguments, as `#[derive(clap::Parser)]`). Which crates depend on a
	// library is read from the manifests at link time.
	RsGateLibrary = "library"
	// RsGateBin: the file is a binary target's root by name (`main.rs`,
	// a file directly under a `bin` directory, toolchain rows GRS-3; a
	// `[[bin]] path` elsewhere is read from the manifest at link time).
	RsGateBin = "bin"
	// RsGateMain: the file declares a module-level `fn main` (any
	// `[[bin]] path` names such a file, grammar row RSG-200).
	RsGateMain = "main"
)

// RsEntry is the entry point syntax of one Rust file. It is syntax only
// (rule 31): which crate depends on a library, which file a target names,
// which macro a name resolves to and what a call does are decided at link
// time. A file that passes no gate keeps a lite record (Lite): every list
// of a full record with full-depth trees, but the token trees of macro
// invocations kept only for the macros the capture reads by name (std,
// reviewed external, macro_rules of the file) instead of also every
// invocation whose path may name a macro_rules of the crate.
type RsEntry struct {
	// Gate is the first gate the file passes (RsGate*), "" for a lite
	// record.
	Gate string `json:",omitempty"`
	// Libraries are the admitted libraries the file's paths name, sorted.
	Libraries []string `json:",omitempty"`
	Lite      bool     `json:",omitempty"`
	// Bin and Main mark the target gates (also when the file passes the
	// library gate).
	Bin  bool `json:",omitempty"`
	Main bool `json:",omitempty"`
	// Rejected marks a file tree-sitter reported a syntax error for (row
	// RS-F2 of the structure contract, grammar row RSG-215): the link pass
	// reads no claim from it.
	Rejected bool `json:",omitempty"`
	// Inner are the file's inner attributes (`#![..]`).
	Inner []RsAttr `json:",omitempty"`
	// Funcs are the records of the file: functions (also trait methods
	// without a body), closures, async blocks and const or static
	// initialisers, in source order of their start; a nested record
	// follows the one enclosing it (Parent).
	Funcs []RsEntryFunc `json:",omitempty"`
	// Items are the items of the file in source order (also items inside
	// inline modules, impls, traits, foreign blocks and function bodies).
	Items []RsEntryItem `json:",omitempty"`
	// Macros are the macro invocations of the file in source order.
	Macros []RsEntryMacro `json:",omitempty"`
	// Refusals are the occurrences of the kinds and forms the grammar
	// audit refuses that the capture can see syntactically, each with its
	// row id (RsEntryRefusal).
	Refusals []RsEntryRefusal `json:",omitempty"`
}

// Record kinds (RsEntryFunc.Kind).
const (
	RsFuncFunction = "function" // a fn item (a method when its item's Parent is an impl or trait)
	RsFuncClosure  = "closure"  // a closure expression (runs only when called, RSG-28)
	RsFuncAsync    = "async"    // an async block (runs only when polled, RSG-13)
	RsFuncConst    = "const"    // a const item's initialiser (evaluated at compile time)
	RsFuncStatic   = "static"   // a static item's initialiser (evaluated at compile time; LazyLock bodies are closures)
)

// How a closure or async block is used where it is written
// (RsEntryFunc.Use).
const (
	RsUseCalled    = "called"    // called where it is written (`(|| x)()`)
	RsUseArgument  = "argument"  // a call's or method call's argument (Call, Arg)
	RsUseStored    = "stored"    // a binding's or store's value, a struct field's or element's value
	RsUseReturned  = "returned"  // returned, a tail value or a break value
	RsUseAwaited   = "awaited"   // directly awaited (`async { .. }.await`)
	RsUseDiscarded = "discarded" // an expression statement of its own: never called or polled
	RsUseReceiver  = "receiver"  // the receiver of a method call
	RsUseOther     = "other"     // any other position
)

// RsEntryFunc is one record.
type RsEntryFunc struct {
	Kind string
	// Name is the function's name (raw identifiers without `r#`, NFC), the
	// const's or static's name, or the binding a closure initialises.
	Name string `json:",omitempty"`
	// Item is 1 + the index in Items of the fn, const or static item.
	Item int `json:",omitempty"`
	// Module is the inline module path inside the file (`a::b`).
	Module string `json:",omitempty"`
	// Modifiers of a function or closure: async, const, unsafe, extern
	// (ABI string, "C" by default when written bare), move.
	Async  bool   `json:",omitempty"`
	Const  bool   `json:",omitempty"`
	Unsafe bool   `json:",omitempty"`
	Extern string `json:",omitempty"`
	Move   bool   `json:",omitempty"`
	// Bodiless marks a function signature without a body (a trait method
	// without a default or a foreign function).
	Bodiless bool `json:",omitempty"`
	// Use is how a closure or async block is used where it is written
	// (RsUse*); Call is 1 + the index in the parent's Calls of the call it
	// is an argument of, Arg its position.
	Use  string `json:",omitempty"`
	Call int    `json:",omitempty"`
	Arg  int    `json:",omitempty"`
	// Parent is 1 + the index of the enclosing record, Block the parent's
	// block where the record is written.
	Parent int `json:",omitempty"`
	Block  int `json:",omitempty"`
	Span   RsSpan
	// Generics are the type and const parameter names of a function.
	Generics []string `json:",omitempty"`
	// SelfParam is the self parameter as written, white space removed
	// (`self`, `&self`, `&mut self`, `mut self`, `self:Box<Self>`).
	SelfParam string `json:",omitempty"`
	// Params are the formal parameters (a closure's too), Return the
	// declared return type; Never marks a declared `-> !` (RSG-97).
	Params []RsParam `json:",omitempty"`
	Return *RsExpr   `json:",omitempty"`
	Never  bool      `json:",omitempty"`
	// Blocks are the scopes, branches and lazily evaluated parts of the
	// body; Blocks[0] is the body (RsBlock kinds). BlockSpans are their
	// spans, by index.
	Blocks     []RsBlock `json:",omitempty"`
	BlockSpans []RsSpan  `json:",omitempty"`
	// Bindings bind names (RsBinding).
	Bindings []RsBinding `json:",omitempty"`
	// Calls are the call and method call expressions of the body outside
	// nested records, each with its tree (a call already recorded is an
	// RsRef to its own entry), in the order the walk reaches them: a call
	// in a callee or receiver chain before the call it is part of, a call
	// holding arguments before the calls in its arguments.
	Calls []RsEntryCall `json:",omitempty"`
	// Structs are the struct literals (`S { a: v, ..base }`) of the body.
	Structs []RsEntryValue `json:",omitempty"`
	// Stores are the assignments and compound assignments (any target).
	Stores []RsEntryStore `json:",omitempty"`
	// Jumps are the return, break and continue expressions and the tail
	// values of blocks that complete a body, a labelled block or a loop.
	Jumps []RsEntryJump `json:",omitempty"`
	// Tries are the `?` operators (an early return on Err or None, RSG-142).
	Tries []RsEntryValue `json:",omitempty"`
	// Matches are the match expressions with their arms.
	Matches []RsEntryMatch `json:",omitempty"`
	// Suspends are the `.await` points.
	Suspends []RsEntryValue `json:",omitempty"`
	// Exits are the calls, method calls and macro invocations whose name
	// the runtime audit classes as exiting or panicking, by name only
	// (RsExit*): the link pass decides whether the name is the runtime's.
	Exits []RsEntryExit `json:",omitempty"`
	// Attrs are the outer attributes written on statements of the body
	// (`#[cfg(..)] let ..;`, grammar rows RSG-15, RSG-195), each with the
	// span of the statement it applies to.
	Attrs []RsEntryAttrs `json:",omitempty"`
	// Uses are the value occurrences of names and paths (RsEntryUse), in
	// walk order.
	Uses []RsEntryUse `json:",omitempty"`
	// Flow is the control-flow graph of the body (RsFlow): Flow[0] is the
	// entry (zero span).
	Flow []RsFlow `json:",omitempty"`
}

// RsParam is one formal parameter of a function or closure.
type RsParam struct {
	Pattern RsExpr
	Type    *RsExpr  `json:",omitempty"`
	Attrs   []RsAttr `json:",omitempty"`
	Span    RsSpan
}

// Block kinds (RsBlock.Kind): scopes, branches and the lazily or
// separately evaluated parts of the grammar audit.
const (
	RsBlockBody    = "body"    // a record's body (a closure's expression body too)
	RsBlockBlock   = "block"   // a block expression `{ .. }` (a scope; Label for a labelled block)
	RsBlockUnsafe  = "unsafe"  // an unsafe block (refused kind, RSG-158)
	RsBlockThen    = "then"    // an if's consequence (Cond the condition; if let bindings bind here)
	RsBlockElse    = "else"    // an if's alternative
	RsBlockAnd     = "and"     // the right operand of `&&` (also a later operand of a let chain)
	RsBlockOr      = "or"      // the right operand of `||`
	RsBlockLoop    = "loop"    // a loop body (Label)
	RsBlockWhile   = "while"   // a while body (Cond the condition, evaluated before each iteration; Label)
	RsBlockFor     = "for"     // a for body (Cond the iterator, evaluated once in the enclosing block; Label)
	RsBlockMatch   = "match"   // a match's arms (Cond the scrutinee)
	RsBlockArm     = "arm"     // one arm: its pattern's bindings and value (tried in order, RSG-88)
	RsBlockGuard   = "guard"   // an arm's guard (evaluated after its pattern matched, RSG-179)
	RsBlockLetElse = "letelse" // a let-else's else block (runs when the pattern does not match, diverges, RSG-184)
	// RsBlockNever is a part a literal decides never to run (`false &&
	// f()`, `if false {..}`, `while false {..}`, the else of `if true`):
	// its calls are never made.
	RsBlockNever = "never"
)

// RsBlock is one block: Parent is the index of the enclosing block.
type RsBlock struct {
	Kind   string
	Parent int `json:",omitempty"`
	// Label is a loop's or labelled block's label without the quote.
	Label string `json:",omitempty"`
	// Cond is the reduced condition of an if or while, the iterator of a
	// for, the scrutinee of a match, an arm's pattern.
	Cond *RsExpr `json:",omitempty"`
	// Irrefutable marks an arm whose pattern always matches and that has
	// no guard (a binding name or `_`, possibly in an or pattern).
	Irrefutable bool `json:",omitempty"`
}

// Binding kinds (RsBinding.Kind).
const (
	RsBindLet      = "let"      // `let p = v;` (binds from the next statement, RSG-80)
	RsBindLetElse  = "letelse"  // `let p = v else { .. };`
	RsBindParam    = "param"    // a function's or closure's parameter pattern
	RsBindFor      = "for"      // a for pattern (binds in the loop body)
	RsBindArm      = "arm"      // a match arm's pattern (binds in the arm)
	RsBindIfLet    = "iflet"    // an if let or let chain condition (binds in the then block and later operands)
	RsBindWhileLet = "whilelet" // a while let condition (binds in the body)
	RsBindItem     = "item"     // a local item's name (a fn, const, static, struct, enum, ... in a block: Item)
	RsBindMacro    = "macro"    // names a read macro invocation may bind (a token after `let` in its tokens)
)

// RsBinding binds names. Scope is the block the names bind in; Block is
// where the binding is written.
type RsBinding struct {
	Kind  string
	Names []string `json:",omitempty"`
	// Mut lists the names bound mutably (`mut x`, `ref mut x`).
	Mut     []string `json:",omitempty"`
	Pattern *RsExpr  `json:",omitempty"`
	Type    *RsExpr  `json:",omitempty"`
	Value   *RsExpr  `json:",omitempty"`
	Block   int      `json:",omitempty"`
	Scope   int      `json:",omitempty"`
	// Item is 1 + the index in Items of a local item; Macro 1 + the
	// index in RsEntry.Macros of a macro binding.
	Item  int `json:",omitempty"`
	Macro int `json:",omitempty"`
	Span  RsSpan
}

// Expression, pattern and type kinds (RsExpr.Kind).
const (
	RsIdent   = "ident"   // Name (raw identifier without `r#`, NFC)
	RsPath    = "path"    // Name the path as written, white space and generic arguments removed (`a::b::C`, `<X as T>::m`); Args its turbofish arguments
	RsFieldX  = "field"   // Object.Name (a tuple index too)
	RsIndex   = "index"   // Object[Index]
	RsCall    = "call"    // Object(Args...)
	RsMethod  = "method"  // Object.Name(Args...); Index a typeargs entry holding its turbofish arguments
	RsMacro   = "macro"   // Name!(..): Ref 1 + the index in RsEntry.Macros
	RsStruct  = "struct"  // Name { Args } with init and base entries
	RsInit    = "init"    // a field initialiser: Name: Object (shorthand: Object is the ident)
	RsBase    = "base"    // ..Object (a struct literal's base, evaluated last)
	RsString  = "string"  // Value decoded; Name the prefix (b, c, r, br, cr) when written
	RsChar    = "char"    // Value as written
	RsInt     = "int"     // Value as written
	RsFloat   = "float"   // Value as written
	RsBool    = "bool"    // Value true or false
	RsUnit    = "unit"    // ()
	RsTuple   = "tuple"   // Args
	RsArray   = "array"   // Args
	RsRepeat  = "repeat"  // [Object; Index]
	RsRefExpr = "ref"     // Name "&", "&mut" or "&raw ..."; Object
	RsUnary   = "unary"   // Name -, !, *; Object
	RsBinary  = "binary"  // Name the operator; Args left, right (&& and || too)
	RsAssign  = "assign"  // Args target, value (Name the operator for a compound assignment)
	RsTry     = "try"     // Object? (Ref 1 + the index in Tries)
	RsAwait   = "await"   // Object.await
	RsCast    = "cast"    // Object as Index (a type)
	RsRange   = "range"   // Name the operator; Object start, Index end (either absent)
	RsClosure = "closure" // Ref 1 + the record index
	RsAsync   = "async"   // Ref 1 + the record index (an async block)
	RsBlockX  = "block"   // a block, if, match, loop, while or for expression: Name the syntax kind, Ref 1 + its first block in the record holding it
	RsReturn  = "return"  // return Object
	RsBreak   = "break"   // break 'Name Object
	RsCont    = "continue"
	RsLet     = "let"      // let Object = Index (a let condition)
	RsRef     = "ref_call" // a call recorded in the same record's Calls: Ref is 1 + its index there
	RsUnknown = "unknown"  // beyond the depth bound or a kind the reduction does not model (Name the kind)
	// Patterns.
	RsBind    = "bind"    // a binding name (Name; Value "mut", "ref", "ref mut"); a bare path name too, which link time may read as a unit variant or constant
	RsWild    = "wild"    // _
	RsRest    = "rest"    // ..
	RsOr      = "or"      // Args alternatives
	RsAt      = "at"      // Name @ Object
	RsTStruct = "tstruct" // Name(Args) (a tuple struct or variant pattern: `Some(x)`, `Cmd::A(..)`)
	RsSStruct = "sstruct" // Name { Args } with fpat entries (and rest)
	RsFPat    = "fpat"    // a field pattern: Name: Object (shorthand: Object is the bind)
	RsSlice   = "slice"   // [Args]
	RsRefPat  = "refpat"  // &Object, &mut Object (Name)
	// Types (a declared type keeps its generic arguments: the link pass
	// sees through wrappers, `Option<Cmd>`).
	RsType     = "type"     // Name the path as written, Args the generic arguments
	RsRefType  = "reftype"  // Name "&" or "&mut", Object
	RsPtrType  = "ptrtype"  // Name "*const" or "*mut", Object
	RsArrType  = "arrtype"  // [Object; Index] or [Object]
	RsFnType   = "fntype"   // Name the path (`fn`, `Fn`, `FnMut`, `FnOnce`), Args the parameter types, Object the return type
	RsDynType  = "dyn"      // dyn Object
	RsImplType = "impl"     // impl Object
	RsNever    = "never"    // !
	RsTypeBind = "typebind" // Name = Object (an associated type binding in generic arguments)
	RsTypeArgs = "typeargs" // Args a method's turbofish arguments
)

// RsExpr is a reduced expression, pattern or type.
type RsExpr struct {
	Kind  string
	Name  string `json:",omitempty"`
	Value string `json:",omitempty"`
	// Object is a field's, method call's or call's receiver or callee, an
	// operand.
	Object *RsExpr  `json:",omitempty"`
	Index  *RsExpr  `json:",omitempty"`
	Args   []RsExpr `json:",omitempty"`
	// Ref is 1 + an index, by Kind: a record (closure, async), a block of
	// the record holding the expression (block), a macro invocation in
	// RsEntry.Macros (macro), a call in the record's Calls (ref_call), a
	// `?` in its Tries (try).
	Ref int `json:",omitempty"`
}

// RsEntryCall is one call or method call.
type RsEntryCall struct {
	Call  RsExpr
	Block int `json:",omitempty"`
	// Statement marks a call that is an expression statement of its own
	// (its value is discarded), Awaited one that is directly awaited,
	// Tried one directly followed by `?`.
	Statement bool `json:",omitempty"`
	Awaited   bool `json:",omitempty"`
	Tried     bool `json:",omitempty"`
	Span      RsSpan
	// Hash is the content hash of the call's text (the identity of a
	// registration at the call).
	Hash string `json:",omitempty"`
}

// RsEntryAttrs are the attributes of one statement: Span is the
// statement's span.
type RsEntryAttrs struct {
	Attrs []RsAttr
	Block int `json:",omitempty"`
	Span  RsSpan
}

// RsEntryValue is an expression where it is written.
type RsEntryValue struct {
	Value *RsExpr `json:",omitempty"`
	Block int     `json:",omitempty"`
	Span  RsSpan
}

// RsEntryStore is an assignment (Op "=") or compound assignment (Op
// "+=", ...) of any target.
type RsEntryStore struct {
	Target RsExpr
	Op     string
	Value  *RsExpr `json:",omitempty"`
	Block  int     `json:",omitempty"`
	Span   RsSpan
}

// Jump kinds (RsEntryJump.Kind).
const (
	RsJumpReturn   = "return"   // return (Value)
	RsJumpBreak    = "break"    // break (Label, Value)
	RsJumpContinue = "continue" // continue (Label)
	RsJumpTail     = "tail"     // the tail value of a body (an implicit return) or of a labelled block or block
)

// RsEntryJump is a return, break, continue or tail value.
type RsEntryJump struct {
	Kind  string
	Label string  `json:",omitempty"`
	Value *RsExpr `json:",omitempty"`
	Block int     `json:",omitempty"`
	Span  RsSpan
}

// RsEntryMatch is a match expression: Value the scrutinee (evaluated in
// Block), Arms in order.
type RsEntryMatch struct {
	Value RsExpr
	Block int `json:",omitempty"`
	Arms  []RsEntryArm
	Span  RsSpan
}

// RsEntryArm is one match arm: Pattern (alternatives as an or pattern),
// Guard (in its guard block GuardBlock), the arm's block Arm and its value.
type RsEntryArm struct {
	Pattern    RsExpr
	Guard      *RsExpr  `json:",omitempty"`
	GuardBlock int      `json:",omitempty"`
	Arm        int      `json:",omitempty"`
	Value      *RsExpr  `json:",omitempty"`
	Attrs      []RsAttr `json:",omitempty"`
	Span       RsSpan
}

// Exit kinds (RsEntryExit.Kind), by the name written (the runtime audit's
// classes exits and may-panic).
const (
	RsExitExit   = "exit"   // process::exit, process::abort, exit, abort; CommandExt::exec as a method `exec`
	RsExitPanic  = "panic"  // panic!, unreachable!, todo!, unimplemented!, panic_any, resume_unwind: always panics
	RsExitAssert = "assert" // assert!, assert_eq!, assert_ne!, assert_matches!: panics when the condition fails
	// RsExitDebugAssert is a debug_assert family macro: its condition is
	// not evaluated in release builds (profile-dependent, RSG-192).
	RsExitDebugAssert = "debug_assert"
	RsExitUnwrap      = "unwrap" // unwrap, expect, unwrap_err, expect_err method calls: panic on None/Err
)

// RsEntryExit is a call, method call or macro invocation whose name the
// runtime audit classes as exiting or panicking: Name is the path or
// method name as written.
type RsEntryExit struct {
	Kind  string
	Name  string
	Block int `json:",omitempty"`
	Span  RsSpan
}

// Use contexts (RsEntryUse.Ctx).
const (
	RsCtxRead    = ""        // any other position
	RsCtxCallee  = "callee"  // the callee of a call
	RsCtxRecv    = "recv"    // the receiver of a method call (Path ends at the method)
	RsCtxTarget  = "target"  // an assignment's target
	RsCtxArg     = "arg"     // a direct argument of a call or method call
	RsCtxMacro   = "macro"   // an identifier token in a macro invocation's token tree
	RsCtxPattern = "pattern" // a path in a pattern (a variant, a constant, a unit struct)
	RsCtxStruct  = "struct"  // a struct literal's or struct pattern's path
)

// RsEntryUse is one value occurrence of a name or path, with the field
// path read through it (`a.b.c` is Name a, Path [b c]).
type RsEntryUse struct {
	Name  string
	Path  []string `json:",omitempty"`
	Ctx   string   `json:",omitempty"`
	Block int      `json:",omitempty"`
	Span  RsSpan
}

// RsFlow is one node of a body's control-flow graph: a statement, the
// header of an if, match, loop, while or for, a match arm, a `?`, or a
// return, break or continue. Next are the nodes control passes to when it
// completes normally; Early marks a `?` that may return from the body.
// A node without a predecessor (other than the entry) is reached by no
// run of the body (code after a return, after `loop {}` without break).
// Calls that end the program are decided at link time on top of this
// graph.
type RsFlow struct {
	Span  RsSpan
	Next  []int `json:",omitempty"`
	Early bool  `json:",omitempty"`
}

// Item kinds (RsEntryItem.Kind).
const (
	RsItemFn      = "fn"
	RsItemStruct  = "struct"
	RsItemUnion   = "union" // refused kind (RSG-155): kept with its fields
	RsItemEnum    = "enum"
	RsItemTrait   = "trait"
	RsItemImpl    = "impl"
	RsItemType    = "type"
	RsItemConst   = "const"
	RsItemStatic  = "static"
	RsItemMod     = "mod"
	RsItemUse     = "use"
	RsItemExtern  = "extern_crate"
	RsItemForeign = "foreign" // an extern block
	RsItemMacro   = "macro_rules"
	RsItemInvoke  = "macro" // an item-position macro invocation (Macro)
)

// RsEntryItem is one item.
type RsEntryItem struct {
	Kind string
	Name string `json:",omitempty"`
	// Module is the inline module path inside the file.
	Module string `json:",omitempty"`
	// Vis is the visibility modifier, white space removed.
	Vis   string   `json:",omitempty"`
	Attrs []RsAttr `json:",omitempty"`
	// Parent is 1 + the index of the enclosing impl, trait, foreign block
	// or inline mod item; Func and Block where a local item is written.
	Parent int `json:",omitempty"`
	Func   int `json:",omitempty"`
	Block  int `json:",omitempty"`
	// Generics are the type and const parameter names.
	Generics []string `json:",omitempty"`
	// Shape of a struct, union or variant list: "named", "tuple", "unit".
	Shape    string      `json:",omitempty"`
	Fields   []RsField   `json:",omitempty"`
	Variants []RsVariant `json:",omitempty"`
	// Type is an impl's self type, a type alias's type, a const's or
	// static's type; Trait an impl's trait (Negative for `impl !T`).
	Type     *RsExpr `json:",omitempty"`
	Trait    *RsExpr `json:",omitempty"`
	Negative bool    `json:",omitempty"`
	Unsafe   bool    `json:",omitempty"`
	// Record is 1 + the index in Funcs of a fn's body or a const's or
	// static's initialiser record.
	Record int `json:",omitempty"`
	// Mut marks a `static mut`.
	Mut bool `json:",omitempty"`
	// Use is a use declaration's tree.
	Use *RsUseTree `json:",omitempty"`
	// Inline marks a mod item with a body; Path its `#[path]` value.
	Inline bool   `json:",omitempty"`
	Path   string `json:",omitempty"`
	// Crate is an extern crate's crate name (Name the alias or the name).
	Crate string `json:",omitempty"`
	// Rules are a macro_rules definition's rules.
	Rules []RsMacroRule `json:",omitempty"`
	// Macro is 1 + the index in Macros of an item-position invocation.
	Macro int `json:",omitempty"`
	Span  RsSpan
}

// RsField is a struct, union or variant field: Name the field name, or
// its position for a tuple field.
type RsField struct {
	Name  string
	Vis   string   `json:",omitempty"`
	Type  *RsExpr  `json:",omitempty"`
	Attrs []RsAttr `json:",omitempty"`
	Span  RsSpan
}

// RsVariant is an enum variant with its attributes and field shape.
type RsVariant struct {
	Name   string
	Vis    string    `json:",omitempty"`
	Attrs  []RsAttr  `json:",omitempty"`
	Shape  string    `json:",omitempty"`
	Fields []RsField `json:",omitempty"`
	// Value is an explicit discriminant.
	Value *RsExpr `json:",omitempty"`
	Span  RsSpan
}

// RsUseTree is a use tree: Path the segments as written (`clap`,
// `crate::a`, `::std`, `self`), then a glob, an alias or a list of
// subtrees.
type RsUseTree struct {
	Path  string      `json:",omitempty"`
	Alias string      `json:",omitempty"`
	Glob  bool        `json:",omitempty"`
	List  []RsUseTree `json:",omitempty"`
	// Group marks a `{..}` list (List may be empty).
	Group bool `json:",omitempty"`
}

// RsAttr is an attribute: Path as written (white space removed), its
// token tree's contents as structured tokens (Delim the delimiter), or its
// `= value`. Cfg is the predicate of `cfg(..)` and `cfg_attr(..)`, Then
// the attributes `cfg_attr` applies; Derives the paths of `derive(..)`.
type RsAttr struct {
	Path    string    `json:",omitempty"`
	Inner   bool      `json:",omitempty"`
	Delim   string    `json:",omitempty"`
	Args    []RsToken `json:",omitempty"`
	Value   *RsExpr   `json:",omitempty"`
	Cfg     *RsCfg    `json:",omitempty"`
	Then    []RsAttr  `json:",omitempty"`
	Derives []string  `json:",omitempty"`
	Span    RsSpan
}

// Configuration predicate kinds (RsCfg.Kind).
const (
	RsCfgAll     = "all"
	RsCfgAny     = "any"
	RsCfgNot     = "not"
	RsCfgOption  = "option"  // Name, or Name = "Value"
	RsCfgBool    = "bool"    // true or false (Value)
	RsCfgUnknown = "unknown" // a form the capture does not read
)

// RsCfg is a structured configuration predicate (grammar row RSG-195).
type RsCfg struct {
	Kind  string
	Name  string  `json:",omitempty"`
	Value string  `json:",omitempty"`
	Args  []RsCfg `json:",omitempty"`
}

// Token kinds (RsToken.Kind) of a token tree, as the parser lexed it.
const (
	RsTokIdent = "ident" // an identifier or keyword (Text; raw identifiers as written)
	RsTokPunct = "punct" // punctuation (Text)
	RsTokLit   = "lit"   // a literal (Text as written; Value decoded for a string)
	RsTokTree  = "tree"  // a nested token tree (Text the opening delimiter, Tokens)
	RsTokRep   = "rep"   // a repetition `$( .. ) sep op` (Text "(", Tokens, Value the separator and operator)
	RsTokMeta  = "meta"  // a metavariable `$x` (Text; Value the fragment of a matcher's binding)
	RsTokLife  = "life"  // a lifetime or label (Text)
	// RsTokUnaligned is a token tree whose anonymous tokens the capture
	// could not place between its named ones (Text the tree's text): the
	// link pass reads nothing in it.
	RsTokUnaligned = "unaligned"
)

// RsToken is one token of a token tree: Text its text (a tree's or
// repetition's opening delimiter), Value a string literal's decoded value,
// a metavariable binding's fragment or a repetition's separator and
// operator, Tokens a tree's or repetition's contents. Line and Col locate
// identifiers, literals and nested trees.
type RsToken struct {
	Kind   string
	Text   string    `json:",omitempty"`
	Value  string    `json:",omitempty"`
	Tokens []RsToken `json:",omitempty"`
	Line   int32     `json:",omitempty"`
	Col    int32     `json:",omitempty"`
}

// RsMacroRule is one rule of a macro_rules definition: its matcher and
// transcriber token trees.
type RsMacroRule struct {
	Pattern []RsToken `json:",omitempty"`
	Body    []RsToken `json:",omitempty"`
	Span    RsSpan
}

// Why a macro invocation keeps its tokens (RsEntryMacro.Read).
const (
	RsReadStd      = "std"      // a std, core or alloc macro (bare or qualified; link time checks the bare name is not shadowed)
	RsReadReviewed = "reviewed" // a macro of the reviewed external macro table (docs/lang/rust-method-calls.md)
	RsReadLocal    = "local"    // a macro_rules of the file names it
	RsReadCrate    = "crate"    // a bare, `crate::`, `self::`, `super::` or `$crate::` path: it may name a macro_rules of the crate (full records only)
	RsReadLibrary  = "library"  // a path into an admitted library (clap, rmcp)
)

// Macro positions (RsEntryMacro.Position).
const (
	RsMacroItem      = "item"
	RsMacroStatement = "statement"
	RsMacroExpr      = "expression"
	RsMacroPattern   = "pattern"
	RsMacroType      = "type"
)

// RsEntryMacro is one macro invocation: Name the path as written (white
// space removed, without `!`), Tokens its token tree's contents when Read
// says why the capture keeps them.
type RsEntryMacro struct {
	Name     string
	Position string    `json:",omitempty"`
	Func     int       `json:",omitempty"`
	Block    int       `json:",omitempty"`
	Read     string    `json:",omitempty"`
	Delim    string    `json:",omitempty"`
	Tokens   []RsToken `json:",omitempty"`
	Span     RsSpan
}

// RsEntryRefusal is an occurrence of a kind or form the grammar audit
// refuses: Row is the audit row (RSG-64 gen_block, RSG-141 try_block,
// RSG-169 yield_expression, RSG-155 union_item, RSG-158 unsafe_block,
// RSG-215 a parse error, RSG-194 a macro invocation the capture reads by
// no name, RSG-196 an attribute that may be an attribute macro; by name:
// the link pass resolves it), "unlisted" for a kind the audit does not
// list, "capture_failed" when the capture itself failed. Kind is the
// syntax kind, Name the macro or attribute path.
type RsEntryRefusal struct {
	Row   string
	Kind  string
	Name  string `json:",omitempty"`
	Func  int    `json:",omitempty"`
	Block int    `json:",omitempty"`
	Span  RsSpan
}

var (
	rsFuncKinds  = map[string]bool{RsFuncFunction: true, RsFuncClosure: true, RsFuncAsync: true, RsFuncConst: true, RsFuncStatic: true}
	rsBlockKinds = map[string]bool{RsBlockBody: true, RsBlockBlock: true, RsBlockUnsafe: true, RsBlockThen: true, RsBlockElse: true, RsBlockAnd: true, RsBlockOr: true, RsBlockLoop: true, RsBlockWhile: true, RsBlockFor: true, RsBlockMatch: true, RsBlockArm: true, RsBlockGuard: true, RsBlockLetElse: true, RsBlockNever: true}
	rsBindKinds  = map[string]bool{RsBindLet: true, RsBindLetElse: true, RsBindParam: true, RsBindFor: true, RsBindArm: true, RsBindIfLet: true, RsBindWhileLet: true, RsBindItem: true, RsBindMacro: true}
	rsItemKinds  = map[string]bool{RsItemFn: true, RsItemStruct: true, RsItemUnion: true, RsItemEnum: true, RsItemTrait: true, RsItemImpl: true, RsItemType: true, RsItemConst: true, RsItemStatic: true, RsItemMod: true, RsItemUse: true, RsItemExtern: true, RsItemForeign: true, RsItemMacro: true, RsItemInvoke: true}
	rsExprKinds  = map[string]bool{}
)

func init() {
	for _, k := range strings.Fields(`ident path field index call method macro struct init base string char int float bool unit
		tuple array repeat ref unary binary assign try await cast range closure async block return break continue let ref_call
		unknown bind wild rest or at tstruct sstruct fpat slice refpat type reftype ptrtype arrtype fntype dyn impl never typebind
		typeargs`) {
		rsExprKinds[k] = true
	}
}

// EntryValid accepts the facts of a Rust file captured by the current
// entry payload version (also a file without entry syntax) and rejects
// any other version or a damaged payload, so a cached file is re-extracted
// instead of trusted. Nil facts (another language's file) are invalid:
// the caller asks only for Rust files.
func (r *RustFacts) EntryValid() bool {
	if r == nil || r.EntryVersion != RsEntryVersion {
		return false
	}
	return r.Entry == nil || r.Entry.valid()
}

func (e *RsEntry) valid() bool {
	if e.Lite != (e.Gate == "") {
		return false
	}
	nf, ni, nm := len(e.Funcs), len(e.Items), len(e.Macros)
	for i := range e.Funcs {
		f := &e.Funcs[i]
		if !rsFuncKinds[f.Kind] || f.Parent > i || f.Item > ni || len(f.Blocks) == 0 || len(f.BlockSpans) != len(f.Blocks) || len(f.Flow) == 0 {
			return false
		}
		n := len(f.Blocks)
		for j, b := range f.Blocks {
			if !rsBlockKinds[b.Kind] || j > 0 && b.Parent >= j || !b.Cond.valid(nf, nm, n) {
				return false
			}
		}
		for _, p := range f.Params {
			if !p.Pattern.valid(nf, nm, n) || !p.Type.valid(nf, nm, n) {
				return false
			}
		}
		for _, b := range f.Bindings {
			if !rsBindKinds[b.Kind] || b.Block >= n || b.Scope >= n || b.Item > ni || b.Macro > nm || !b.Pattern.valid(nf, nm, n) || !b.Value.valid(nf, nm, n) || !b.Type.valid(nf, nm, n) {
				return false
			}
		}
		for _, c := range f.Calls {
			if c.Block >= n || !c.Call.valid(nf, nm, n) {
				return false
			}
		}
		for _, list := range [][]RsEntryValue{f.Structs, f.Tries, f.Suspends} {
			for _, v := range list {
				if v.Block >= n || !v.Value.valid(nf, nm, n) {
					return false
				}
			}
		}
		for _, s := range f.Stores {
			if s.Block >= n || !s.Target.valid(nf, nm, n) || !s.Value.valid(nf, nm, n) {
				return false
			}
		}
		for _, j := range f.Jumps {
			if j.Block >= n || !j.Value.valid(nf, nm, n) {
				return false
			}
		}
		for _, m := range f.Matches {
			if m.Block >= n || !m.Value.valid(nf, nm, n) {
				return false
			}
			for _, a := range m.Arms {
				if a.Arm >= n || a.GuardBlock >= n || !a.Pattern.valid(nf, nm, n) || !a.Guard.valid(nf, nm, n) || !a.Value.valid(nf, nm, n) {
					return false
				}
			}
		}
		for _, x := range f.Exits {
			if x.Block >= n {
				return false
			}
		}
		for _, u := range f.Uses {
			if u.Block >= n {
				return false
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
	for _, it := range e.Items {
		if !rsItemKinds[it.Kind] || it.Parent > ni || it.Func > nf || it.Record > nf || it.Macro > nm || !it.Type.valid(nf, nm, 0) || !it.Trait.valid(nf, nm, 0) {
			return false
		}
	}
	for _, m := range e.Macros {
		if m.Name == "" || m.Func > nf {
			return false
		}
	}
	for _, r := range e.Refusals {
		if r.Row == "" || r.Func > nf {
			return false
		}
	}
	return true
}

// valid checks an expression's kinds and indexes: nf records, nm macros,
// nb blocks of the record holding it (0: no block reference allowed).
func (x *RsExpr) valid(nf, nm, nb int) bool {
	if x == nil {
		return true
	}
	return x.validAt(nf, nm, nb, 0)
}

func (x *RsExpr) validAt(nf, nm, nb, depth int) bool {
	if depth > RsMaxDepth+1 || !rsExprKinds[x.Kind] || x.Ref < 0 {
		return false
	}
	switch x.Kind {
	case RsClosure, RsAsync:
		if x.Ref > nf {
			return false
		}
	case RsMacro:
		if x.Ref > nm {
			return false
		}
	case RsBlockX:
		if x.Ref > nb {
			return false
		}
	}
	if x.Object != nil && !x.Object.validAt(nf, nm, nb, depth+1) || x.Index != nil && !x.Index.validAt(nf, nm, nb, depth+1) {
		return false
	}
	for i := range x.Args {
		if !x.Args[i].validAt(nf, nm, nb, depth+1) {
			return false
		}
	}
	return true
}
