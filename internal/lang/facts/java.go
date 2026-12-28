package facts

import "github.com/graphvein/graphvein/internal/contract"

// JavaVersion identifies the Java framework payload shape (ADR 0118).
// Readers treat any other version as a cache miss.
const JavaVersion = 5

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
	// Security are the methods that configure Spring Security: those that
	// take an HttpSecurity or a WebSecurity, or give a
	// WebSecurityCustomizer.
	Security []JavaSecurity `json:",omitempty"`
}

// JavaSecurity is one method that configures Spring Security, with its
// body's statements.
type JavaSecurity struct {
	Type        string // the type path the method belongs to
	Name        string
	Node        string
	Returns     string     `json:",omitempty"`
	Annotations []JavaMark `json:",omitempty"`
	// Parameter is the name of the HttpSecurity or WebSecurity.
	Parameter string `json:",omitempty"`
	// Web is set for a WebSecurity or a WebSecurityCustomizer.
	Web  bool       `json:",omitempty"`
	Body []JavaCode `json:",omitempty"`
	Line int
}

// Kinds of JavaCode.
const (
	JavaCallCode   = "call"   // Object.Name(Args); Object is nil for a plain call
	JavaNewCode    = "new"    // new Name(Args)
	JavaLambdaCode = "lambda" // Name -> Body
	JavaLetCode    = "let"    // Name = Object
	JavaWhenCode   = "when"   // Body runs under a condition or several times: for each Name of Object
	JavaValueCode  = "value"  // Value
	JavaReturnCode = "return" // the method or lambda ends here (return, throw)
	JavaOtherCode  = "other"  // Body: the parts of a form that is not read; Name "?:" for a ? b : c
)

// JavaCode is one statement or expression of a configuring method, as far
// as fluent calls and lambdas go; every other form is a value.
type JavaCode struct {
	Kind   string
	Name   string     `json:",omitempty"`
	Object *JavaCode  `json:",omitempty"`
	Args   []JavaCode `json:",omitempty"`
	Body   []JavaCode `json:",omitempty"`
	Value  *JavaExpr  `json:",omitempty"`
	Line   int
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
	Overrides int `json:",omitempty"`
	// Final marks the `final` modifier; a record is always final.
	Final bool `json:",omitempty"`
	// TypeParams are the names of the type's own type parameters.
	TypeParams []string `json:",omitempty"`
	// Extends is the superclass with its type arguments.
	Extends *JavaTypeRef `json:",omitempty"`
	// Members are what JSON and data binding read of the type: fields,
	// record components, getters, setters and enum constants.
	Members []JavaMember `json:",omitempty"`
	// Constructors says which constructors the type declares: "" none,
	// "empty" one without parameters among them, "other" only others.
	Constructors string        `json:",omitempty"`
	Span         contract.Span // the declaration's header, from its first modifier to its name
}

// JavaConstant is one constant field. Type is its declared type: String or
// a primitive type.
type JavaConstant struct {
	Name  string
	Type  string
	Value JavaExpr
}

// JavaTypeRef is a type as written: its name without type arguments, the
// arguments and the number of array dimensions. A wildcard is "?", a form
// that is not read "".
type JavaTypeRef struct {
	Name string        `json:",omitempty"`
	Args []JavaTypeRef `json:",omitempty"`
	Dims int           `json:",omitempty"`
}

// Kinds of JavaMember.
const (
	JavaField     = "field"
	JavaComponent = "component" // of a record
	JavaGetter    = "getter"    // getX(), isX()
	JavaSetter    = "setter"    // setX(value)
	JavaAccessor  = "accessor"  // another method with a Jackson annotation
	JavaEnumValue = "enum"      // an enum constant
)

// JavaMember is one field, record component, getter, setter or enum
// constant of a type. Type is a setter's parameter type.
type JavaMember struct {
	Kind        string
	Name        string
	Type        JavaTypeRef
	Annotations []JavaMark `json:",omitempty"`
	Public      bool       `json:",omitempty"`
	Final       bool       `json:",omitempty"`
	Transient   bool       `json:",omitempty"`
	// Static marks a static method or a constructor (JavaAccessor): kept only
	// with an annotation of Jackson.
	Static bool `json:",omitempty"`
	// Default marks a method an interface gives a body.
	Default bool `json:",omitempty"`
	// Set marks a field with an initializer.
	Set  bool `json:",omitempty"`
	Line int
}

// JavaMark is an annotation without its place.
type JavaMark struct {
	Name string
	Args []JavaArgument `json:",omitempty"`
}

// JavaParameter is one parameter of a method.
type JavaParameter struct {
	Name        string
	Type        JavaTypeRef
	Annotations []JavaMark `json:",omitempty"`
	Line        int
}

// JavaUse is one use of a parameter in the method's body: the method called
// on it with its first argument, or "" for any other use.
type JavaUse struct {
	Parameter string
	Method    string    `json:",omitempty"`
	Argument  *JavaExpr `json:",omitempty"`
	Line      int
}

// JavaReturn is one returned expression that is a chain of calls on a type
// name (`ResponseEntity.status(...).body(...)`) or a constructor call: Base
// is the type's name, New marks the constructor, whose arguments are those
// of the only call. Base is "" for every other expression.
type JavaReturn struct {
	Base  string     `json:",omitempty"`
	New   bool       `json:",omitempty"`
	Calls []JavaCall `json:",omitempty"`
	// Optional marks one of the two values of `x.map(value).orElse(other)`.
	Optional bool `json:",omitempty"`
	Line     int
}

// JavaCall is one call of a chain.
type JavaCall struct {
	Name string     `json:",omitempty"`
	Args []JavaExpr `json:",omitempty"`
}

// JavaMethod is one method with an annotation of interest, on itself or on
// a parameter.
type JavaMethod struct {
	Name   string
	Node   string
	Static bool `json:",omitempty"`
	// Closed names the modifier that keeps a proxy of the class from
	// taking the method: static, private or final.
	Closed      string `json:",omitempty"`
	Annotations []JavaAnnotation
	// Returns is the return type's name without type arguments, ReturnArg
	// the name of its only type argument.
	Returns   string `json:",omitempty"`
	ReturnArg string `json:",omitempty"`
	// Params are the parameter types' names without type arguments.
	Params []string `json:",omitempty"`
	// Result is the return type; Parameters are the parameters in full,
	// Uses what the body does with those of the Servlet API, and Sent the
	// returned expressions. All are kept for a method with a request
	// mapping, or with a parameter annotation, only.
	Result     *JavaTypeRef    `json:",omitempty"`
	Parameters []JavaParameter `json:",omitempty"`
	Uses       []JavaUse       `json:",omitempty"`
	Sent       []JavaReturn    `json:",omitempty"`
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
