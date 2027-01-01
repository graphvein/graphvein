package traverse

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// WalkRows are the rows of docs/lang/callers.md that this file claims.
var WalkRows = []string{"WK-1", "WK-2"}

// FieldsEndText is what a walk says of a class whose own calls it does not
// follow (row WK-1 of docs/lang/callers.md).
const FieldsEndText = "? not modelled: calls in fields and static blocks of a class are not followed"

// constructorNames are the methods that run when a class is called: the
// constructor of a TypeScript or JavaScript class, Python's `__init__`.
var constructorNames = []string{".constructor", ".__init__"}

// Constructs reports a contains edge from a class to its constructor.
func Constructs(e contract.Edge) bool {
	return Kind(e.Source) == "class" && ConstructedClass(e.Target) == e.Source
}

// ConstructedClass is the class whose constructor identity is, "" for any
// other node.
func ConstructedClass(identity string) string {
	kind, file, q, err := contract.ParseIdentity(identity)
	if err != nil || kind != "method" {
		return ""
	}
	for _, name := range constructorNames {
		if class, ok := strings.CutSuffix(q, name); ok {
			id, _ := contract.Identity("class", file, class)
			return id
		}
	}
	return ""
}

// FromCreated is rows WK-1 and WK-2, the one rule of every walk along calls: whether
// it follows e from node, which it reached through a `calls` edge. A class
// leads only to its constructor. The calls of the class itself stand in its
// fields and static blocks: a function kept in a field runs when something
// calls the field, never because the class is created, so neither what they
// call nor what creates the class follows from the other. A file that calls
// a function at its top level is not used by the files that import it.
func FromCreated(node string, e contract.Edge) bool {
	switch Kind(node) {
	case "class":
		return e.Kind != "calls" && (e.Kind != "contains" || e.Source != node || Constructs(e))
	case "file":
		return e.Kind != "imports"
	}
	return true
}

// Created remembers the classes and files a walk reached only through a call.
type Created map[string]bool

// byCall reports a step that says of a class or file only that it is created,
// or that code of its own makes a call: a `calls` edge, or the call record
// that a field or the top level of the file contains.
func byCall(s Step) bool {
	return s.Edge.Kind == "calls" || s.Edge.Kind == "contains" && s.Edge.Source == s.To && !Constructs(s.Edge)
}

// Follows reports whether the walk follows e from node.
func (c Created) Follows(node string, e contract.Edge) bool {
	return !c[node] || FromCreated(node, e)
}

// Step is one edge of a level and the node it leads to.
type Step struct {
	To   string
	Edge contract.Edge
}

// Reach notes what a level of a walk leads to. visited reports a node reached
// before the level. It returns the nodes among those that the level reaches
// in another way, so that their edges are followed after all.
func (c Created) Reach(level []Step, visited func(string) bool) (reopened []string) {
	other := map[string]bool{}
	for _, s := range level {
		if !byCall(s) {
			other[s.To] = true
		}
	}
	for _, s := range level {
		k := Kind(s.To)
		switch {
		case k != "class" && k != "file":
		case other[s.To]:
			if c[s.To] && visited(s.To) {
				reopened = append(reopened, s.To)
			}
			delete(c, s.To)
		case !visited(s.To):
			c[s.To] = true
		}
	}
	return reopened
}
