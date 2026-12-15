package facts

import (
	"strings"
	"unique"

	"github.com/graphvein/graphvein/internal/contract"
)

// PyEntryVersion identifies the shape of the Python entry point payload
// (PythonFacts.Entry, T104; the Python grammar audit, rows PYG-n). Every extracted Python file
// carries it in PythonFacts.EntryVersion, captured or not, so a cached
// file of any other version is a cache miss: a shape change never replays
// stale entry syntax (as TSEntryVersion does for TypeScript). Version 1 is
// the capture on the syntax tree; version 2 keeps a lite record's
// expression trees and call arguments at full depth (no PyLiteDepth cut:
// peak index memory within noise, claim file entry-python.md, section
// "Payload"); version 3 marks a `__name__ != "__main__"` test as the main
// guard gate and leaves no PYG-308 marker on `sys.modules` as the right
// operand of a membership test; version 4 leaves out what no consumer
// reads (the statement flow, block spans, class bases, keywords, type
// parameters and members, a raise's cause); version 5 keeps a class's
// bases and keywords again (typer's Enum parameters, claim file row
// EPY-P2); version 6 keeps everything version 4 left out again (the
// statement flow, block spans, class type parameters and members, a
// raise's cause): the payload keeps what the Go and TypeScript payloads
// keep, and memory is bounded by when payloads are held (the index leaves
// them in the fact cache; the Python pass reads them per file), not by
// what they hold.
const PyEntryVersion = 6

// PyMaxDepth bounds a reduced expression tree of the entry payload: deeper
// nodes are kind unknown, as the Go and TypeScript payloads bound theirs.
const PyMaxDepth = 32

// PySpan is a compact span of the entry payload: start line (1-based),
// start column, end line, end column, as contract.Span counts them, in 32
// bits each (a file is at most a few megabytes: the payload of every
// Python file is held until the link pass, so its size counts).
type PySpan [4]int32

// Contract returns the span as a contract.Span.
func (s PySpan) Contract() contract.Span {
	return contract.Span{StartLine: int(s[0]), StartColumn: int(s[1]), EndLine: int(s[2]), EndColumn: int(s[3])}
}

// PySpanOf converts a contract.Span.
func PySpanOf(s contract.Span) PySpan {
	return PySpan{int32(s.StartLine), int32(s.StartColumn), int32(s.EndLine), int32(s.EndColumn)}
}

// PyEntryLibraries are the import names of the libraries the entry rows
// read: click, typer, the MCP Python SDK (mcp) and fastmcp (the
// distribution fastmcp-slim installs the same `fastmcp` package; typer-slim
// the same `typer` package). A file that imports one of them, or a
// submodule of one, passes the import gate and is captured in full.
var PyEntryLibraries = []string{"click", "typer", "mcp", "fastmcp"}

// PyEntryLibrary returns the admitted library an absolute dotted module
// name names (the library itself or a submodule of it), or "".
func PyEntryLibrary(module string) string {
	top, _, _ := strings.Cut(module, ".")
	for _, lib := range PyEntryLibraries {
		if top == lib {
			return lib
		}
	}
	return ""
}

// Gates of a captured file (PyEntry.Gate), in the order they are tried.
const (
	// PyGateImport: the file imports an admitted library in any form the
	// syntax shows (PyEntryLibrary on an absolute module, a relative
	// import whose module path or imported name is a library's name, or
	// a literal `__import__`/`importlib.import_module` of one).
	PyGateImport = "import"
	// PyGateMain: the file is a package's `__main__.py` (`python -m pkg`,
	// toolchain row GPY-5).
	PyGateMain = "main"
	// PyGateGuard: the module body tests `__name__ == "__main__"` or
	// `__name__ != "__main__"` (either operand order; grammar row PYG-282,
	// toolchain GPY-7).
	PyGateGuard = "guard"
	// PyGateScript: the file holds a PEP 723 `# /// script` block (a
	// standalone program, toolchain GPY-40).
	PyGateScript = "script"
)

// PyEntry is the entry point syntax of one Python file. It is syntax only
// (rule 31): which value is a library object, which file a console
// script names, which module a program imports and what a call does are
// decided at link time. A file that passes no gate keeps a lite record
// (Lite): every list of a full record, with expression trees as deep as a
// full record's (PyMaxDepth); the link pass reads
// it for files a gated file imports (transitively), to decide whether a
// call returns, raises, exits, defers or may register.
type PyEntry struct {
	// Gate is the first gate the file passes (PyGate*), "" for a lite
	// record.
	Gate string `json:",omitempty"`
	// Libraries are the admitted libraries the file's imports name, sorted.
	Libraries []string `json:",omitempty"`
	Lite      bool     `json:",omitempty"`
	// Main, Guard and Script mark the script gates (also when the file
	// passes the import gate).
	Main   bool `json:",omitempty"`
	Guard  bool `json:",omitempty"`
	Script bool `json:",omitempty"`
	// Rejected marks a file the reference Python rejects (row PS-F2 of the
	// structure contract, grammar row PYG-335): the link pass reads no
	// claim from it. RejectForm is the rejection form.
	Rejected   bool   `json:",omitempty"`
	RejectForm string `json:",omitempty"`
	// Future are the `from __future__ import` feature names in order
	// (`annotations` keeps every annotation a string, grammar row PYG-265).
	Future []string `json:",omitempty"`
	// All is the module's `__all__` as a star import reads it (PYG-329).
	All *PyEntryAll `json:",omitempty"`
	// Funcs are the records of the file: Funcs[0] is the module body, every
	// other one a function, lambda or class body, in source order of its
	// start; a nested record follows the one enclosing it (Parent).
	Funcs []PyEntryFunc `json:",omitempty"`
	// Classes are the class definitions (PyExpr.Class is 1 + an index here).
	Classes []PyEntryClass `json:",omitempty"`
	// Imports are the module records in source order: import statements,
	// from imports, future imports and the dynamic imports by name.
	Imports []PyEntryImport `json:",omitempty"`
	// Refusals are the occurrences of the kinds and forms the grammar
	// audit refuses that the capture can see syntactically, each with its
	// row id (PyEntryRefusal).
	Refusals []PyEntryRefusal `json:",omitempty"`
}

// PyEntryAll is `__all__` as grammar row PYG-329 reads it: Names when
// every occurrence at module level is an unconditional assignment of a
// list or tuple of string literals, a `+=` of one, or a literal `append`
// or `extend`; Unknown for any other form (a star import of the module is
// then not read exactly, PYG-330).
type PyEntryAll struct {
	Names   []string `json:",omitempty"`
	Unknown bool     `json:",omitempty"`
}

// Record kinds (PyEntryFunc.Kind).
const (
	PyFuncModule   = "module"   // the module body (runs at import, PYG-75)
	PyFuncFunction = "function" // a def (a method when Owner is set)
	PyFuncLambda   = "lambda"   // a lambda expression
	PyFuncClass    = "class"    // a class body (runs at definition, PYG-285)
)

// How a function, lambda or class is used where it is written
// (PyEntryFunc.Use, PyEntryClass.Use).
const (
	PyUseDeclared  = "declared"  // a def or class statement without decorators
	PyUseDecorated = "decorated" // a def or class statement with decorators (applied bottom-up)
	PyUseCalled    = "called"    // called where it is written (`(lambda: x)()`)
	PyUseArgument  = "argument"  // passed to a call (Call, Arg, Keyword)
	PyUseStored    = "stored"    // a binding's or store's value, an element, a dictionary value
	PyUseReturned  = "returned"  // returned (or a lambda's body)
	PyUseDiscarded = "discarded" // an expression statement of its own: never called
	PyUseDefault   = "default"   // a parameter default
	PyUseMember    = "member"    // a def or class directly in a class body (Owner)
	PyUseOther     = "other"     // any other position (an operand, a condition, ...)
)

// PyEntryFunc is one record: the module body, a function, a lambda or a
// class body.
type PyEntryFunc struct {
	Kind string
	// Name is the def or class name, the binding a lambda initialises, or
	// the keyword a lambda is passed as; "" otherwise.
	Name  string `json:",omitempty"`
	Async bool   `json:",omitempty"`
	// Generator marks a function whose own body holds a yield (a call runs
	// nothing, PYG-273).
	Generator bool `json:",omitempty"`
	// Use is how the record is used where it is written (PyUse*).
	Use string `json:",omitempty"`
	// Call is 1 + the index in the parent's Calls of the call the lambda is
	// passed to (Use argument), Arg its position among the positional
	// arguments, Keyword the keyword it is passed as.
	Call    int    `json:",omitempty"`
	Arg     int    `json:",omitempty"`
	Keyword string `json:",omitempty"`
	// Owner is 1 + the index in Classes of the class whose body holds the
	// def directly (a method), or of the class a class body record is.
	Owner int `json:",omitempty"`
	// Parent is 1 + the index of the enclosing record, Block the parent's
	// block where the record is written (0 for the module body).
	Parent int `json:",omitempty"`
	Block  int `json:",omitempty"`
	Span   PySpan
	// Decorators are the decorator expressions top to bottom (evaluated
	// in the parent, each in its decorator block, before the defaults;
	// applied bottom-up, PYG-262).
	Decorators []PyEntryDecorator `json:",omitempty"`
	// Params are the formal parameters in order; their defaults are
	// evaluated in the parent at definition time (PYG-261), their
	// annotations lazily (PYG-264).
	Params []PyEntryParam `json:",omitempty"`
	// ReturnType is the return annotation, evaluated lazily in the
	// parent's annotation block ReturnBlock.
	ReturnType  *PyExpr `json:",omitempty"`
	ReturnBlock int     `json:",omitempty"`
	// Blocks are the scopes, branches and lazily evaluated parts of the
	// body; Blocks[0] is the body (PyBlock kinds). BlockSpans are their
	// spans, by index.
	Blocks     []PyBlock `json:",omitempty"`
	BlockSpans []PySpan  `json:",omitempty"`
	// Bindings bind, declare or unbind names (PyBinding).
	Bindings []PyBinding `json:",omitempty"`
	// Calls are the calls of the body outside nested records (decorator
	// and default expressions of a nested def are the parent's), each
	// with its tree (a call already recorded is a PyRef to its own entry),
	// in the order the walk reaches them: a call in a callee chain before
	// the call it is the receiver of, a call holding arguments before the
	// calls in its arguments.
	Calls []PyEntryCall `json:",omitempty"`
	// Stores are the writes to attribute and subscript targets (also in
	// tuple, for, with and augmented targets) and their deletes.
	Stores []PyEntryStore `json:",omitempty"`
	// Returns are the return statements (and a lambda's body).
	Returns []PyEntryValue `json:",omitempty"`
	// Raises are the raise and assert statements.
	Raises []PyEntryRaise `json:",omitempty"`
	// Suspends are the points where the body may suspend: await, async
	// for, async with, yield and yield from.
	Suspends []PyEntrySuspend `json:",omitempty"`
	// Exits are the calls whose callee chain names a callable the runtime
	// audit classes as exiting (sys.exit, exit, quit, os._exit, ...), by
	// name only: the link pass decides whether the name is the runtime's.
	Exits []PyEntryExit `json:",omitempty"`
	// Uses are the value occurrences of names (PyEntryUse), in walk order.
	Uses []PyEntryUse `json:",omitempty"`
	// Flow is the control-flow graph of the body (PyFlow): Flow[0] is the
	// entry (zero span), every other node one statement or statement
	// header. Calls that end the program are decided at link time.
	Flow []PyFlow `json:",omitempty"`
}

// Block kinds (PyBlock.Kind): scopes, branches and the lazily or
// separately evaluated parts of the grammar audit's common context.
const (
	PyBlockBody       = "body"        // a record's body
	PyBlockIf         = "if"          // an if statement or an elif (its condition: Cond)
	PyBlockThen       = "then"        // an if's consequence or a conditional expression's
	PyBlockElse       = "else"        // an if's elif/else part or a conditional expression's alternative
	PyBlockLoop       = "loop"        // a for or while statement (the body; a while condition: Cond)
	PyBlockLoopElse   = "loop_else"   // a loop's else clause (runs without break, PYG-275, PYG-276)
	PyBlockTry        = "try"         // a try body
	PyBlockExcept     = "except"      // an except clause's body
	PyBlockExceptType = "except_type" // an except clause's type (evaluated when an exception reaches it, PYG-270)
	PyBlockTryElse    = "try_else"    // a try's else (runs when the body raised nothing, PYG-277)
	PyBlockFinally    = "finally"     // a finally clause
	PyBlockWith       = "with"        // a with body (an `__exit__` may suppress, PYG-113, PYG-289)
	PyBlockMatch      = "match"       // a match statement (the subject is evaluated in the enclosing block)
	PyBlockCase       = "case"        // a case clause's pattern and body (tried in order, PYG-20)
	PyBlockGuard      = "guard"       // a case guard (after the pattern matched, PYG-268)
	PyBlockAnd        = "and"         // the right operand of `and`
	PyBlockOr         = "or"          // the right operand of `or`
	PyBlockChain      = "chain"       // the operands after the first comparison of a chain (PYG-257)
	// PyBlockComprehension is a comprehension's own scope: its element,
	// conditions and later iterables run per element (the first iterable
	// is evaluated in the enclosing block, PYG-258).
	PyBlockComprehension = "comprehension"
	// PyBlockGenerator is a generator expression's own scope: it runs only
	// as the generator is iterated (PYG-259).
	PyBlockGenerator = "generator"
	PyBlockAssert    = "assert"    // an assert message (evaluated when the test fails, PYG-269)
	PyBlockDecorator = "decorator" // a decorator expression (eager, at definition)
	PyBlockDefault   = "default"   // a parameter default (eager, at definition, PYG-261)
	// PyBlockAnnotation is an annotation, a type parameter's bound or
	// default or a type alias value: evaluated lazily (PEP 649/749, PYG-264,
	// PYG-271, PYG-272), never when `from __future__ import annotations`
	// makes it a string (Future).
	PyBlockAnnotation = "annotation"
	// PyBlockNever is a part a literal decides never to run (`False and
	// f()`, `if 0:`, `while False:`, `x if True else f()`): its calls are
	// never made.
	PyBlockNever = "never"
)

// PyBlock is one block: Parent is the index of the enclosing block.
type PyBlock struct {
	Kind   string
	Parent int `json:",omitempty"`
	// Cond is the reduced condition of an if, elif or while block, the
	// subject of a match.
	Cond *PyExpr `json:",omitempty"`
	// Async marks an async for or async with block.
	Async bool `json:",omitempty"`
	// Irrefutable marks a case whose pattern always matches and has no
	// guard (a capture name or `_`, possibly in parentheses or an or
	// pattern holding one).
	Irrefutable bool `json:",omitempty"`
}

// Parameter kinds (PyEntryParam.Kind).
const (
	PyParamPositionalOnly = "positional_only" // before `/`
	PyParamPositional     = "positional"      // positional or keyword
	PyParamVarPositional  = "var_positional"  // *args
	PyParamKeywordOnly    = "keyword_only"    // after `*` or *args
	PyParamVarKeyword     = "var_keyword"     // **kwargs
)

// PyEntryParam is one formal parameter of a def or lambda.
type PyEntryParam struct {
	Name string
	Kind string
	// Default is the default value, evaluated in the parent's default
	// block Block at definition time.
	Default *PyExpr `json:",omitempty"`
	Block   int     `json:",omitempty"`
	// Annotation is the annotation (the parent's annotation block
	// AnnotationBlock, lazily evaluated).
	Annotation      *PyExpr `json:",omitempty"`
	AnnotationBlock int     `json:",omitempty"`
	Span            PySpan
}

// PyEntryDecorator is one decorator: Expr is evaluated in the parent's
// block Block (a decorator block) when the definition runs.
type PyEntryDecorator struct {
	Expr  PyExpr
	Block int `json:",omitempty"`
	Span  PySpan
}

// Binding kinds (PyBinding.Kind).
const (
	// PyBindAssign is a write of plain names (`x = v`, `x += v` with Op,
	// a name in a tuple target; Annotated for `x: T = v`).
	PyBindAssign = "assign"
	// PyBindAnnotation is `x: T` without a value: it binds nothing but
	// makes x local in a function (PYG-328).
	PyBindAnnotation = "annotation"
	PyBindWalrus     = "walrus"        // `(x := v)`: binds in the enclosing function or module scope (PYG-260)
	PyBindFor        = "for"           // a for statement's target names
	PyBindComprehend = "comprehension" // a comprehension's target names (its own scope)
	PyBindWith       = "with"          // `with e as x`
	PyBindExcept     = "except"        // `except E as x` (deleted at the handler's end, PYG-324)
	PyBindCase       = "case"          // the capture names of a case pattern (bound when it matches, PYG-327)
	PyBindImport     = "import"        // names an import statement binds (Import)
	PyBindStar       = "star"          // `from m import *` (Import): binds what m's __all__ or public names are
	PyBindFunction   = "function"      // a def (Func), bound to the decorated result
	PyBindClass      = "class"         // a class statement (Class), bound to the decorated result
	PyBindDelete     = "delete"        // `del x`: unbinds
	PyBindGlobal     = "global"        // `global x`: x binds the module global in this record
	PyBindNonlocal   = "nonlocal"      // `nonlocal x`: x binds the enclosing function's variable
	PyBindTypeAlias  = "type_alias"    // `type X = v` (v lazily evaluated)
	PyBindTypeParam  = "type_param"    // a PEP 695 type parameter (annotation scope)
)

// PyBinding binds, declares or unbinds names. Scope is the block the names
// bind in: 0 (the record's scope: function, class body or module) for
// every kind except the target names of a comprehension (its comprehension
// or generator block) and a type parameter (its annotation block); global
// and nonlocal declarations name where the record's writes of those names
// go.
type PyBinding struct {
	Kind  string
	Names []string `json:",omitempty"`
	// Op is the operator of an assignment ("=", "+=", ...).
	Op string `json:",omitempty"`
	// Annotated marks an annotated assignment, Annotation its annotation.
	Annotated  bool    `json:",omitempty"`
	Annotation *PyExpr `json:",omitempty"`
	// Pattern is the reduced target of a tuple, list or starred target.
	Pattern *PyExpr `json:",omitempty"`
	Value   *PyExpr `json:",omitempty"`
	Block   int     `json:",omitempty"`
	Scope   int     `json:",omitempty"`
	// Import is 1 + the index in PyEntry.Imports of an import binding.
	Import int `json:",omitempty"`
	// Func or Class is 1 + the record or class index of a def or class.
	Func  int `json:",omitempty"`
	Class int `json:",omitempty"`
	Span  PySpan
}

// Expression kinds (PyExpr.Kind).
const (
	PyIdent      = "ident"    // Name (NFKC-normalised)
	PyAttr       = "attr"     // Object.Name
	PyIndex      = "index"    // Object[Index]
	PyCall       = "call"     // Object(Args...); keyword and splat arguments are Args of their own kinds
	PyKeyword    = "keyword"  // Name=Object (a keyword argument)
	PyStar       = "star"     // *Object (an argument, element or target)
	PyDoubleStar = "dstar"    // **Object (an argument or dictionary entry)
	PyString     = "string"   // Value decoded (a plain or concatenated literal)
	PyBytes      = "bytes"    // a bytes literal (Value not kept)
	PyFString    = "fstring"  // an f-string or t-string (Name "f" or "t"); Args the interpolated values
	PyNumber     = "number"   // Value as written
	PyBool       = "bool"     // Value "True" or "False"
	PyNone       = "none"     // None
	PyEllipsis   = "ellipsis" // ...
	PyList       = "list"     // Args the elements
	PyTuple      = "tuple"    // Args the elements
	PySet        = "set"      // Args the elements
	PyDict       = "dict"     // Args pairs (Kind pair: Args key, value) and dstar entries
	PyPair       = "pair"     // a dictionary entry: Args key, value
	PyLambda     = "lambda"   // Func
	PyClassRef   = "class"    // Class (a class statement's object)
	PyComp       = "comp"     // a comprehension: Name list, set, dict or generator; Object the element, Index the first iterable; Block 1 + its block
	PyUnary      = "unary"    // Name operator (-, +, ~), Object
	PyNot        = "not"      // not Object
	PyBinary     = "binary"   // Name operator, Args left and right
	PyBoolOp     = "boolop"   // Name and/or, Args left and right
	PyCompare    = "compare"  // Name the operators joined by " ", Args the operands
	PyCond       = "cond"     // Args condition, consequence, alternative
	PyWalrus     = "walrus"   // Name := Object
	PyAwait      = "await"    // await Object
	PyYield      = "yield"    // yield Object (Name "from" for yield from)
	PySlice      = "slice"    // Args the bounds as written (an absent bound is none)
	PyUnknown    = "unknown"  // beyond the depth bound or a kind the reduction does not model (Name the kind)
	// PyRef is a call recorded in the same record's Calls: Ref is 1 + its
	// index there (a nested call is kept once, not repeated in every tree
	// holding it).
	PyRef = "ref"
)

// PyExpr is a reduced expression.
type PyExpr struct {
	Kind  string
	Name  string `json:",omitempty"`
	Value string `json:",omitempty"`
	// Object is an attribute's or call's receiver or callee, an operand.
	Object *PyExpr `json:",omitempty"`
	// Index is a subscript's key or a comprehension's first iterable.
	Index *PyExpr  `json:",omitempty"`
	Args  []PyExpr `json:",omitempty"`
	// Func and Class are 1 + an index in the record list or Classes,
	// Block 1 + a block index of the record holding the expression.
	Func  int `json:",omitempty"`
	Class int `json:",omitempty"`
	Block int `json:",omitempty"`
	Ref   int `json:",omitempty"`
}

// PyEntryCall is one call.
type PyEntryCall struct {
	Call  PyExpr
	Block int `json:",omitempty"`
	// Statement marks a call that is an expression statement of its own
	// (its result is discarded), Awaited one that is directly awaited.
	Statement bool `json:",omitempty"`
	Awaited   bool `json:",omitempty"`
	Span      PySpan
	// Hash is the content hash of the call's text (the identity of a
	// registration at the call).
	Hash string `json:",omitempty"`
}

// PyEntryStore is a write to an attribute or subscript target (Op "=",
// an augmented operator, or "del" without a value).
type PyEntryStore struct {
	Target PyExpr
	Op     string
	Value  *PyExpr `json:",omitempty"`
	Block  int     `json:",omitempty"`
	Span   PySpan
}

// PyEntryValue is a return with its value.
type PyEntryValue struct {
	Value *PyExpr `json:",omitempty"`
	Block int     `json:",omitempty"`
	Span  PySpan
}

// Raise kinds (PyEntryRaise.Kind).
const (
	PyRaise  = "raise"  // a raise statement (no Value: a re-raise)
	PyAssert = "assert" // an assert statement (Value the test; raises when it fails)
)

// PyEntryRaise is a raise or assert statement.
type PyEntryRaise struct {
	Kind  string
	Value *PyExpr `json:",omitempty"`
	Cause *PyExpr `json:",omitempty"`
	Block int     `json:",omitempty"`
	Span  PySpan
}

// Suspension kinds (PyEntrySuspend.Kind).
const (
	PySuspendAwait     = "await"
	PySuspendAsyncFor  = "async_for"
	PySuspendAsyncWith = "async_with"
	PySuspendYield     = "yield"
	PySuspendYieldFrom = "yield_from"
)

// PyEntrySuspend is a point where the body may suspend.
type PyEntrySuspend struct {
	Kind  string
	Block int `json:",omitempty"`
	Span  PySpan
}

// PyEntryExit is a call whose callee chain names an exiting runtime
// callable (Name is the chain as written, `sys.exit`).
type PyEntryExit struct {
	Name  string
	Block int `json:",omitempty"`
	Span  PySpan
}

// Use contexts (PyEntryUse.Ctx).
const (
	PyCtxRead    = ""       // any other position
	PyCtxCallee  = "callee" // the callee chain of a call
	PyCtxTarget  = "target" // the target of an assignment, augmented assignment or for/with target
	PyCtxArg     = "arg"    // a direct argument of a call (also a keyword value)
	PyCtxDelete  = "delete" // the operand of del
	PyCtxSplat   = "splat"  // a * or ** operand
	PyCtxCompare = "compare"
)

// PyEntryUse is one value occurrence of a name, with the attribute path
// read through it (`a.b.c` is Name a, Path [b c]; a subscript ends the
// path with "[]", a string literal key with "[k]").
type PyEntryUse struct {
	Name  string
	Path  []string `json:",omitempty"`
	Ctx   string   `json:",omitempty"`
	Block int      `json:",omitempty"`
	Span  PySpan
}

// PyFlow is one node of a body's control-flow graph: Next are the nodes
// control passes to when the statement completes normally, Except those an
// exception raised in it may pass to (an except clause, a finally clause,
// the end of a with whose `__exit__` may suppress it).
type PyFlow struct {
	Span   PySpan
	Next   []int `json:",omitempty"`
	Except []int `json:",omitempty"`
}

// PyEntryClass is a class definition.
type PyEntryClass struct {
	Name string
	// Bases are the positional arguments of the class statement (a `*x`
	// is a star), Keywords its keyword arguments (`metaclass=M`, a `**x`
	// is a dstar), evaluated in the enclosing block at definition.
	Bases    []PyExpr `json:",omitempty"`
	Keywords []PyExpr `json:",omitempty"`
	// Func is 1 + the record the class statement is written in, Block its
	// block; Body is 1 + the class body record.
	Func  int    `json:",omitempty"`
	Block int    `json:",omitempty"`
	Body  int    `json:",omitempty"`
	Use   string `json:",omitempty"`
	// Decorators are the class decorators top to bottom.
	Decorators []PyEntryDecorator `json:",omitempty"`
	// TypeParams are the PEP 695 type parameter names.
	TypeParams []string `json:",omitempty"`
	// Members are the statements of the body in order.
	Members []PyEntryMember `json:",omitempty"`
	Span    PySpan
}

// Member kinds (PyEntryMember.Kind).
const (
	PyMemberFunction   = "function"   // a def (Func)
	PyMemberClass      = "class"      // a nested class (Class)
	PyMemberAssign     = "assign"     // an assignment binding Names
	PyMemberAnnotation = "annotation" // `x: T` without a value
	PyMemberStatement  = "statement"  // any other statement (a call, a docstring, an if, ...)
)

// PyEntryMember is one statement of a class body, in source order.
type PyEntryMember struct {
	Kind  string
	Names []string `json:",omitempty"`
	Func  int      `json:",omitempty"`
	Class int      `json:",omitempty"`
	Span  PySpan
}

// Module record kinds (PyEntryImport.Kind).
const (
	PyImport       = "import" // import a.b, import a.b as c
	PyImportFrom   = "from"   // from m import x, from . import y
	PyImportStar   = "star"   // from m import *
	PyImportFuture = "future" // from __future__ import f
	// PyImportDynamic is a call of `__import__` or
	// `importlib.import_module` (by name, as written): Module the literal,
	// Value the argument when it is not one.
	PyImportDynamic = "dynamic"
)

// PyEntryImport is one module record.
type PyEntryImport struct {
	Kind string
	// Module is the module path as written: absolute (`a.b`) or relative
	// with its leading dots (`..pkg`, `.`); for `import a.b` the module of
	// each name is in Names.
	Module string `json:",omitempty"`
	// Level is the number of leading dots of a relative import.
	Level int `json:",omitempty"`
	// Names are the imported names: for `import a.b as c` Name a.b, Local
	// c; for `import a.b` Name a.b, Local a; for `from m import x as y`
	// Name x, Local y.
	Names []PyEntryName `json:",omitempty"`
	Value *PyExpr       `json:",omitempty"`
	// Func and Block are where the record is written (1 + the record
	// index): imports run where they are written (PYG-279).
	Func  int `json:",omitempty"`
	Block int `json:",omitempty"`
	Span  PySpan
}

// PyEntryName is one imported name.
type PyEntryName struct {
	Name  string
	Local string `json:",omitempty"`
}

// PyEntryRefusal is an occurrence of a kind or form the grammar audit
// refuses: Row is the audit row (PYG-335 a parse error or a rejection
// form, PYG-22/PYG-44/PYG-86 Python 2 statements, PYG-266
// barry_as_FLUFL, PYG-305..PYG-310 and PYG-313 the dynamic forms by name,
// PYG-320 the 3-argument type(), PYG-331 a module `__getattr__`/`__dir__`,
// PYG-332 a `__path__` change; "unlisted" for a kind the audit does not
// list, "capture_failed" when the capture itself failed), Kind the syntax
// kind or the name.
type PyEntryRefusal struct {
	Row   string
	Kind  string
	Func  int `json:",omitempty"`
	Block int `json:",omitempty"`
	Span  PySpan
}

var (
	pyFuncKinds  = map[string]bool{PyFuncModule: true, PyFuncFunction: true, PyFuncLambda: true, PyFuncClass: true}
	pyBlockKinds = map[string]bool{PyBlockBody: true, PyBlockIf: true, PyBlockThen: true, PyBlockElse: true, PyBlockLoop: true, PyBlockLoopElse: true, PyBlockTry: true, PyBlockExcept: true, PyBlockExceptType: true, PyBlockTryElse: true, PyBlockFinally: true, PyBlockWith: true, PyBlockMatch: true, PyBlockCase: true, PyBlockGuard: true, PyBlockAnd: true, PyBlockOr: true, PyBlockChain: true, PyBlockComprehension: true, PyBlockGenerator: true, PyBlockAssert: true, PyBlockDecorator: true, PyBlockDefault: true, PyBlockAnnotation: true, PyBlockNever: true}
	pyBindKinds  = map[string]bool{PyBindAssign: true, PyBindAnnotation: true, PyBindWalrus: true, PyBindFor: true, PyBindComprehend: true, PyBindWith: true, PyBindExcept: true, PyBindCase: true, PyBindImport: true, PyBindStar: true, PyBindFunction: true, PyBindClass: true, PyBindDelete: true, PyBindGlobal: true, PyBindNonlocal: true, PyBindTypeAlias: true, PyBindTypeParam: true}
	pyExprKinds  = map[string]bool{PyIdent: true, PyAttr: true, PyIndex: true, PyCall: true, PyKeyword: true, PyStar: true, PyDoubleStar: true, PyString: true, PyBytes: true, PyFString: true, PyNumber: true, PyBool: true, PyNone: true, PyEllipsis: true, PyList: true, PyTuple: true, PySet: true, PyDict: true, PyPair: true, PyLambda: true, PyClassRef: true, PyComp: true, PyUnary: true, PyNot: true, PyBinary: true, PyBoolOp: true, PyCompare: true, PyCond: true, PyWalrus: true, PyAwait: true, PyYield: true, PySlice: true, PyUnknown: true, PyRef: true}
	pyImportKind = map[string]bool{PyImport: true, PyImportFrom: true, PyImportStar: true, PyImportFuture: true, PyImportDynamic: true}
)

// EntryValid accepts the facts of a Python file captured by the current
// entry payload version (also a file without entry syntax) and rejects
// any other version or a damaged payload, so a cached file is re-extracted
// instead of trusted. Nil facts (another language's file) are invalid:
// the caller asks only for Python files.
func (p *PythonFacts) EntryValid() bool {
	if p == nil || p.EntryVersion != PyEntryVersion {
		return false
	}
	return p.Entry == nil || p.Entry.valid()
}

func (e *PyEntry) valid() bool {
	if len(e.Funcs) == 0 || e.Funcs[0].Kind != PyFuncModule {
		return false
	}
	if e.Lite != (e.Gate == "") {
		return false
	}
	for i := range e.Funcs {
		f := &e.Funcs[i]
		if !pyFuncKinds[f.Kind] || f.Parent > i || len(f.Blocks) == 0 || len(f.BlockSpans) != len(f.Blocks) || len(f.Flow) == 0 || f.Owner > len(e.Classes) {
			return false
		}
		for j, b := range f.Blocks {
			if !pyBlockKinds[b.Kind] || j > 0 && b.Parent >= j || !b.Cond.valid(e, 0) {
				return false
			}
		}
		n := len(f.Blocks)
		for _, b := range f.Bindings {
			if !pyBindKinds[b.Kind] || b.Block >= n || b.Scope >= n || b.Import > len(e.Imports) || b.Func > len(e.Funcs) || b.Class > len(e.Classes) || !b.Pattern.valid(e, 0) || !b.Value.valid(e, 0) || !b.Annotation.valid(e, 0) {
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
		for _, v := range f.Returns {
			if v.Block >= n || !v.Value.valid(e, 0) {
				return false
			}
		}
		for _, r := range f.Raises {
			if r.Block >= n || !r.Value.valid(e, 0) || !r.Cause.valid(e, 0) {
				return false
			}
		}
		for _, fl := range f.Flow {
			for _, list := range [][]int{fl.Next, fl.Except} {
				for _, x := range list {
					if x <= 0 || x >= len(f.Flow) {
						return false
					}
				}
			}
		}
	}
	for _, c := range e.Classes {
		if c.Func > len(e.Funcs) || c.Body > len(e.Funcs) {
			return false
		}
	}
	for _, m := range e.Imports {
		if !pyImportKind[m.Kind] || m.Func > len(e.Funcs) || !m.Value.valid(e, 0) {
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

func (x *PyExpr) valid(e *PyEntry, depth int) bool {
	if x == nil {
		return true
	}
	if depth > PyMaxDepth+1 || !pyExprKinds[x.Kind] || x.Func > len(e.Funcs) || x.Class > len(e.Classes) {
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

// Intern replaces the payload's kind, name and value strings by their
// canonical copies (unique.Make): a corpus repeats the same names in
// thousands of files, and the payload of every Python file is held until
// the link pass. The capture interns what it produces; the index interns a
// payload it reads back from the fact cache.
func (e *PyEntry) Intern() {
	if e == nil {
		return
	}
	in := func(s *string) {
		if *s != "" {
			*s = unique.Make(*s).Value()
		}
	}
	for i := range e.Libraries {
		in(&e.Libraries[i])
	}
	for i := range e.Funcs {
		f := &e.Funcs[i]
		in(&f.Kind)
		in(&f.Name)
		in(&f.Use)
		in(&f.Keyword)
		for j := range f.Decorators {
			f.Decorators[j].Expr.intern(in)
		}
		for j := range f.Params {
			p := &f.Params[j]
			in(&p.Name)
			in(&p.Kind)
			p.Default.intern(in)
			p.Annotation.intern(in)
		}
		f.ReturnType.intern(in)
		for j := range f.Blocks {
			in(&f.Blocks[j].Kind)
			f.Blocks[j].Cond.intern(in)
		}
		for j := range f.Bindings {
			b := &f.Bindings[j]
			in(&b.Kind)
			in(&b.Op)
			for k := range b.Names {
				in(&b.Names[k])
			}
			b.Annotation.intern(in)
			b.Pattern.intern(in)
			b.Value.intern(in)
		}
		for j := range f.Calls {
			f.Calls[j].Call.intern(in)
		}
		for j := range f.Stores {
			s := &f.Stores[j]
			in(&s.Op)
			s.Target.intern(in)
			s.Value.intern(in)
		}
		for j := range f.Returns {
			f.Returns[j].Value.intern(in)
		}
		for j := range f.Raises {
			in(&f.Raises[j].Kind)
			f.Raises[j].Value.intern(in)
			f.Raises[j].Cause.intern(in)
		}
		for j := range f.Suspends {
			in(&f.Suspends[j].Kind)
		}
		for j := range f.Exits {
			in(&f.Exits[j].Name)
		}
		for j := range f.Uses {
			u := &f.Uses[j]
			in(&u.Name)
			in(&u.Ctx)
			for k := range u.Path {
				in(&u.Path[k])
			}
		}
	}
	for i := range e.Classes {
		c := &e.Classes[i]
		in(&c.Name)
		in(&c.Use)
		for j := range c.Decorators {
			c.Decorators[j].Expr.intern(in)
		}
		for j := range c.Bases {
			c.Bases[j].intern(in)
		}
		for j := range c.Keywords {
			c.Keywords[j].intern(in)
		}
		for j := range c.TypeParams {
			in(&c.TypeParams[j])
		}
		for j := range c.Members {
			m := &c.Members[j]
			in(&m.Kind)
			for k := range m.Names {
				in(&m.Names[k])
			}
		}
	}
	for i := range e.Imports {
		m := &e.Imports[i]
		in(&m.Kind)
		in(&m.Module)
		for j := range m.Names {
			in(&m.Names[j].Name)
			in(&m.Names[j].Local)
		}
		m.Value.intern(in)
	}
	for i := range e.Refusals {
		in(&e.Refusals[i].Row)
		in(&e.Refusals[i].Kind)
	}
}

func (x *PyExpr) intern(in func(*string)) {
	if x == nil {
		return
	}
	in(&x.Kind)
	in(&x.Name)
	if len(x.Value) <= 64 {
		in(&x.Value)
	}
	x.Object.intern(in)
	x.Index.intern(in)
	for i := range x.Args {
		x.Args[i].intern(in)
	}
}
