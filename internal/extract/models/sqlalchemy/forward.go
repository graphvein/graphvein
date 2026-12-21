package sqlalchemy

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds SA-P1's source-order form (T101 review finding F17): a
// class statement (its decorators, bases, keywords and the class-body
// values Python evaluates when the statement runs) and a module-level
// Table(...) call can only use names bound before them. A name whose one
// module-level binding comes later raises NameError when the module is
// imported, so the class or table is never created. Annotations are not
// checked: whether Python evaluates them when the class body runs depends
// on the Python version and on `from __future__ import annotations`.

// forwardRef reports why the dotted name used at line useLine of file
// (in scope, the class statement's or Table call's enclosing scope) is a
// forward reference: its head is bound exactly once at module level, after
// the use, and no other scope of the chain, no star import and no builtin
// of the same name can provide it. It returns "" when the name is bound
// before the use or when that is not proven.
func (l *linker) forwardRef(file string, scope int, classScope int, dotted string, useLine int) string {
	head := dotted
	if i := strings.IndexByte(head, '.'); i >= 0 {
		head = head[:i]
	}
	if head == "" || pythonBuiltins[head] || scope != 0 {
		return ""
	}
	p := l.in.Python[file].Python
	if p == nil || len(p.Scopes) == 0 {
		return ""
	}
	if classScope > 0 && classScope < len(p.Scopes) {
		if _, ok := p.Scopes[classScope].Bindings[head]; ok {
			return ""
		}
	}
	if _, star := p.Scopes[0].Bindings["*"]; star {
		return ""
	}
	b, ok := p.Scopes[0].Bindings[head]
	if !ok || b.Count != 1 {
		return ""
	}
	bound := 0
	switch {
	case b.Import != nil:
		bound = b.Import.Span.StartLine
	case b.Value.Kind == "class_definition":
		// A class name is bound when its statement ends.
		if cr := l.classes[classKey{file, 0, head}]; cr != nil {
			bound = cr.rec.EndLine
		}
	case b.Value.Offset > 0:
		bound = l.lineAt(file, b.Value.Offset)
	}
	if bound == 0 || bound < useLine {
		return ""
	}
	return "name " + head + " is used at line " + itoa(useLine) + " before its module-level binding at line " + itoa(bound) + " (NameError)"
}

// lineAt is the 1-based line of a byte offset of a retained source; the
// line starts are computed once per file.
func (l *linker) lineAt(file string, off int) int {
	if l.lineStarts == nil {
		l.lineStarts = map[string][]int{}
	}
	starts, ok := l.lineStarts[file]
	if !ok {
		starts = []int{0}
		for i, c := range l.in.Sources[file] {
			if c == '\n' {
				starts = append(starts, i+1)
			}
		}
		l.lineStarts[file] = starts
	}
	return sort.Search(len(starts), func(i int) bool { return starts[i] > off })
}

// forwardInExpr checks every dotted name an evaluated expression uses
// (calls, names, subscripts, containers and keyword values; never string
// literals or lambda bodies, which run later).
func (l *linker) forwardInExpr(file string, scope, classScope int, e *facts.PythonModelExpr, useLine int) string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case "literal", "lambda", "other":
		return ""
	case "name", "call", "subscript":
		if e.Name != "" {
			if why := l.forwardRef(file, scope, classScope, e.Name, useLine); why != "" {
				return why
			}
		}
	}
	for i := range e.Keys {
		if why := l.forwardInExpr(file, scope, classScope, &e.Keys[i], useLine); why != "" {
			return why
		}
	}
	for i := range e.Args {
		if why := l.forwardInExpr(file, scope, classScope, &e.Args[i], useLine); why != "" {
			return why
		}
	}
	for i := range e.Keywords {
		if why := l.forwardInExpr(file, scope, classScope, &e.Keywords[i].Value, useLine); why != "" {
			return why
		}
	}
	return ""
}

// forwardInClass checks one class statement: decorators, bases and
// keywords at the class line, and each member's evaluated parts (the
// value of an assignment, the decorators of a method) at the member's
// line. A method's returned expression (declared_attr) runs later and is
// not checked.
func (l *linker) forwardInClass(cr *classRec) string {
	if cr == nil || cr.rec.Scope != 0 {
		return ""
	}
	classScope := 0
	if b, ok := l.classBinding(cr); ok {
		classScope = b.ClassScope
	}
	line := cr.rec.Line
	for i := range cr.rec.Decorators {
		if why := l.forwardInExpr(cr.file, 0, 0, &cr.rec.Decorators[i], line); why != "" {
			return why
		}
	}
	for i := range cr.rec.Bases {
		if why := l.forwardInExpr(cr.file, 0, 0, &cr.rec.Bases[i], line); why != "" {
			return why
		}
	}
	for i := range cr.rec.Keywords {
		if why := l.forwardInExpr(cr.file, 0, 0, &cr.rec.Keywords[i].Value, line); why != "" {
			return why
		}
	}
	for i := range cr.rec.Members {
		m := &cr.rec.Members[i]
		switch m.Kind {
		case "assign", "annotated":
			if why := l.forwardInExpr(cr.file, 0, classScope, m.Value, m.Line); why != "" {
				return why
			}
		case "method":
			for j := range m.Decorators {
				if why := l.forwardInExpr(cr.file, 0, classScope, &m.Decorators[j], m.Line); why != "" {
					return why
				}
			}
		}
	}
	return ""
}

// forwardInOrder checks every repository class of a method resolution
// order: a class whose statement fails is never created, and neither is
// a class that uses it.
func (l *linker) forwardInOrder(order []mroEntry) string {
	for _, e := range order {
		if e.key == nil {
			continue
		}
		if why := l.forwardInClass(l.classes[*e.key]); why != "" {
			if len(order) > 0 && order[0].key != nil && *order[0].key != *e.key {
				return why + " in class " + e.key.name
			}
			return why
		}
	}
	return ""
}

// pythonBuiltins are the names of Python 3's builtins module: a module
// binding of one of them after a use does not make the use fail.
var pythonBuiltins = func() map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(`ArithmeticError AssertionError AttributeError BaseException BaseExceptionGroup
BlockingIOError BrokenPipeError BufferError BytesWarning ChildProcessError ConnectionAbortedError ConnectionError
ConnectionRefusedError ConnectionResetError DeprecationWarning EOFError Ellipsis EncodingWarning EnvironmentError
Exception ExceptionGroup False FileExistsError FileNotFoundError FloatingPointError FutureWarning GeneratorExit
IOError ImportError ImportWarning IndentationError IndexError InterruptedError IsADirectoryError KeyError
KeyboardInterrupt LookupError MemoryError ModuleNotFoundError NameError None NotADirectoryError NotImplemented
NotImplementedError OSError OverflowError PendingDeprecationWarning PermissionError ProcessLookupError
PythonFinalizationError RecursionError ReferenceError ResourceWarning RuntimeError RuntimeWarning
StopAsyncIteration StopIteration SyntaxError SyntaxWarning SystemError SystemExit TabError TimeoutError True
TypeError UnboundLocalError UnicodeDecodeError UnicodeEncodeError UnicodeError UnicodeTranslateError
UnicodeWarning UserWarning ValueError Warning ZeroDivisionError __build_class__ __debug__ __doc__ __import__
__loader__ __name__ __package__ __spec__ abs aiter all anext any ascii bin bool breakpoint bytearray bytes
callable chr classmethod compile complex copyright credits delattr dict dir divmod enumerate eval exec exit
filter float format frozenset getattr globals hasattr hash help hex id input int isinstance issubclass iter len
license list locals map max memoryview min next object oct open ord pow print property quit range repr reversed
round set setattr slice sorted staticmethod str sum super tuple type vars zip`) {
		out[n] = true
	}
	return out
}()
