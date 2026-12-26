package facts

import "github.com/graphvein/graphvein/internal/contract"

// JavaVersion identifies the Java framework payload shape (ADR 0118).
// Readers treat any other version as a cache miss.
const JavaVersion = 3

// JavaFacts is the per-file Java syntax the Spring MVC route pass reads:
// type declarations with their annotations, supertypes, string constants
// and annotated methods, as written. Names are resolved at link time
// against the current inventory (package and imports are in
// BestEffortFacts), so a changed file re-resolves every other one.
type JavaFacts struct {
	Version int
	Types   []JavaType `json:",omitempty"`
	// Hooks are the names of the methods called or declared in the file
	// that change where Spring MVC serves controllers (`addPathPrefix`,
	// `setContextPath`, `setUseTrailingSlashMatch`, ...), and the settings
	// the code writes ("property server.servlet.context-path"), in source
	// order.
	Hooks []JavaHook `json:",omitempty"`
}

// JavaHook is one place in code that changes or chooses configuration.
// Value is the literal value it gives, when it writes one.
type JavaHook struct {
	Name  string
	Value string `json:",omitempty"`
	Line  int
}

// JavaType is one importable type: a top-level type or a member type.
type JavaType struct {
	// Path is the type path below the package ("Outer.Inner").
	Path string
	// Kind is class, interface, enum, record or annotation.
	Kind string
	// Node is the identity of the type's node.
	Node string
	// Inner marks a member class that is not static: it needs an outer
	// instance, so Spring's component scan does not take it.
	Inner bool `json:",omitempty"`
	// Abstract marks the `abstract` modifier.
	Abstract bool `json:",omitempty"`
	// Supers are the extended and implemented type names without type
	// arguments.
	Supers      []string         `json:",omitempty"`
	Annotations []JavaAnnotation `json:",omitempty"`
	// Constants are the fields a compile-time constant expression may name:
	// `static final` fields, and every field of an interface.
	Constants []JavaConstant `json:",omitempty"`
	// Fields are the names of the type's other fields: they hide an
	// outer or inherited constant of the same name.
	Fields  []string     `json:",omitempty"`
	Methods []JavaMethod `json:",omitempty"`
	// Overrides counts methods marked @Override without a mapping
	// annotation, other than those of java.lang.Object.
	Overrides int           `json:",omitempty"`
	Span      contract.Span // the declaration's header, from its first modifier to its name
}

// JavaConstant is one constant field. Type is its declared type: String or
// a primitive type.
type JavaConstant struct {
	Name  string
	Type  string
	Value JavaExpr
}

// JavaMethod is one method with at least one annotation of interest.
type JavaMethod struct {
	Name        string
	Node        string
	Static      bool `json:",omitempty"`
	Annotations []JavaAnnotation
	// Returns is the return type's name without type arguments, ReturnArg
	// the name of its only type argument.
	Returns   string `json:",omitempty"`
	ReturnArg string `json:",omitempty"`
	// Params are the parameter types' names without type arguments.
	Params []string `json:",omitempty"`
}

// JavaAnnotation is one annotation as written. Args are kept for the
// request mapping, component scan and property source annotations only.
type JavaAnnotation struct {
	Name string
	Args []JavaArgument `json:",omitempty"`
	Span contract.Span
}

// JavaArgument is one element of an annotation; Name is "value" for the
// single-element form.
type JavaArgument struct {
	Name  string
	Value JavaExpr
}

// Kinds of JavaExpr.
const (
	JavaString = "string" // Text is the literal's value
	JavaInt    = "int"    // Text is the decimal value of an int literal
	JavaChar   = "char"   // Text is the character
	JavaBool   = "bool"   // Text is true or false
	JavaChoice = "choice" // Items are the condition and the two values of ?:
	JavaName   = "name"   // Text is the name as written, a dotted name joined
	JavaConcat = "concat" // Items are the operands of +
	JavaArray  = "array"  // Items are the elements
	JavaOther  = "other"  // Text is the source, shortened
)

// JavaExpr is an annotation argument or a constant's initializer.
type JavaExpr struct {
	Kind  string
	Text  string     `json:",omitempty"`
	Items []JavaExpr `json:",omitempty"`
}

// Valid reports whether a cached payload has the current shape. A Java
// file always has one, a refused file an empty one.
func (j *JavaFacts) Valid() bool { return j != nil && j.Version == JavaVersion }
