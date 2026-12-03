package facts

import "github.com/graphvein/graphvein/internal/contract"

// RustMethods holds the declared syntax that Rust method-call resolution
// reads at link time (T099, docs/lang/rust-method-calls.md): the receiver of
// each method call, and the declared types the receivers can be typed
// with. It is syntax only: every path resolves at link time against the
// current inventory.
type RustMethods struct {
	// Calls are the method calls `recv.m(..)` of the file whose receiver
	// has a form rows RM-T1..RM-T8 can type.
	Calls []RustMethodCall `json:",omitempty"`
	// Returns maps a function or method identity to its declared return
	// type, when it has one of the forms rows RM-T6 and RM-T7 read.
	Returns map[string]RustDeclaredType `json:",omitempty"`
	// Fields maps a struct identity to its named fields' declared types
	// and visibility (row RM-T8 reads only fields the call can access).
	Fields map[string]map[string]RustMethodField `json:",omitempty"`
	// Methods maps a method identity of an inherent impl to its self
	// parameter and visibility.
	Methods map[string]RustMethod `json:",omitempty"`
	// TraitImpls are the `impl Trait for Type` blocks and the derives of
	// the file (row RM-2).
	TraitImpls []RustTraitImpl `json:",omitempty"`
	// TraitMethods are the names of the functions declared by the file's
	// trait items (row RM-2).
	TraitMethods []string `json:",omitempty"`
	// Aliases maps a module-level type alias identity to the type path it
	// names (T109): an inherent impl written on an alias refuses the type
	// the alias resolves to (row RM-1).
	Aliases map[string]RustDeclaredType `json:",omitempty"`
	// ItemMacros are the spans of the file's module-level invocations of
	// macros outside the standard-library list (T109): such a macro may
	// declare a trait or shadow a glob import, so the module's calls claim
	// no RM-2 edge and its glob-supplied type paths do not resolve.
	ItemMacros []contract.Span `json:",omitempty"`
	// Items are the module-level items carrying an attribute outside the
	// built-in list or a derive outside the standard library's (T109
	// Revision 1): link time decides which of them are macros (a listed
	// derive and its helper attribute are not).
	Items []RustMacroItem `json:",omitempty"`
	// TraitMacro marks a file with a trait whose body holds a macro
	// invocation outside the standard-library list (T109 Revision 1): the
	// trait's method names are not known.
	TraitMacro bool `json:",omitempty"`
	// MacroUse are the crates of the file's `#[macro_use] extern crate`
	// items (T109 Revision 1).
	MacroUse []string `json:",omitempty"`
	// MacroUseCfg are the crates of those items that carry a `#[cfg(..)]`
	// or `#[cfg_attr(..)]` attribute (T113 Revision 4): a bare macro name
	// is not resolved through them.
	MacroUseCfg []string `json:",omitempty"`
	// CfgMethods are the identities of the file's methods outside
	// inherent impls (trait impls and trait bodies) that carry a
	// `#[cfg(..)]` or `#[cfg_attr(..)]` attribute, or whose impl block or
	// trait does (T113 Revision 5): a path call `Type::m` that may reach
	// one is refused (row CF-6). Inherent methods carry the mark in
	// Methods.
	CfgMethods []string `json:",omitempty"`
	// TraitPaths maps a trait impl method's identity to the trait path its
	// impl names, as written (white space and generic arguments removed;
	// T113 Revision 6): a path call `Type::m` takes a trait method only
	// when that trait is in scope at the call.
	TraitPaths map[string]string `json:",omitempty"`
	// Blanket are the identities of the methods of the file's trait impls
	// whose self type is a type parameter of the impl (`impl<T> Tr for T`,
	// `&T`, `&mut T`; T113 Revision 6): such an impl may supply a method of
	// the name for any type, so a path call `Type::m` takes no method of
	// that name from another trait.
	Blanket []string `json:",omitempty"`
	// TraitSelf maps a method of a trait impl or of a trait body to its
	// self parameter form, as RustMethod.Self (T113 Revision 7): RM-E1's
	// `self.m()` compares the target's form with the receiver's.
	TraitSelf map[string]string `json:",omitempty"`
	// AssocConsts are the names of the associated consts of the file's
	// inherent impls, and Variants maps an enum identity to its variant
	// names (T113 Revision 7): a path `Type::m` may name either before a
	// method.
	AssocConsts []string            `json:",omitempty"`
	Variants    map[string][]string `json:",omitempty"`
	// LocalImpls are the self type names (last path segment) of the impls
	// written inside blocks (T113 Revision 7): an impl is not scoped, so
	// such an inherent impl is a candidate the scan has no method node for.
	LocalImpls []string `json:",omitempty"`
	// BlockMacros are the statement macros outside stdMacros of every block
	// of the file, with the block holding each (T113 Revision 7): such a
	// macro may declare an item that shadows the enclosing scopes' names in
	// that block, or emit an impl.
	BlockMacros []RustBlockMacro `json:",omitempty"`
}

// RustBlockMacro is a statement macro and the span of the block holding it.
type RustBlockMacro struct {
	Macro RustMacro
	Block contract.Span
}

// RustMacro is a macro invocation a claim depends on: its path as written
// (white space removed) and its span (T109 Revision 1).
type RustMacro struct {
	Path string
	Span contract.Span
}

// RustMacroItem is a module-level item with attributes outside the
// built-in list or derives outside the standard library's: Kind is the
// item's syntax kind ("struct_item", "trait_item", "impl_item", ...),
// Identity its node identity for a struct, enum, union or trait, Attrs the
// attribute names, Derives the derive paths.
type RustMacroItem struct {
	Kind     string
	Identity string `json:",omitempty"`
	Span     contract.Span
	Attrs    []RustMacroAttr `json:",omitempty"`
	Derives  []string        `json:",omitempty"`
}

// RustMacroAttr is an attribute outside the built-in list: its path and its
// arguments as written, white space removed (T109 Revision 2).
type RustMacroAttr struct {
	Path string
	Args string `json:",omitempty"`
}

// RustMethodField is a named struct field: its declared type and visibility
// ("pub", "crate", "private", "restricted", as RustMethod.Visibility).
type RustMethodField struct {
	Type       RustDeclaredType
	Visibility string
}

// RustDeclaredType is a declared type path of a form the method-call rows read:
// Path without generic arguments and Form "" (owned), "&" or "&mut". Span
// is where the path is written (its resolution scope).
type RustDeclaredType struct {
	Path string
	Form string `json:",omitempty"`
	Span contract.Span
}

// RustRecv is a receiver expression: Kind "type" (Type is known from the
// declaration, rows RM-T1..RM-T3, RM-T5), "let" (a name bound by `let
// name = Base`, RM-T4), "call" (a path call Name, row
// RM-T6), "method" (method Name called on Base, RM-T7) or "field" (field
// Name of Base, RM-T8). Row names the typing row of the receiver itself.
type RustRecv struct {
	Kind string
	Row  string
	Type RustDeclaredType `json:",omitempty"`
	Name string           `json:",omitempty"`
	Base *RustRecv        `json:",omitempty"`
	Span contract.Span
}

// RustMethodCall is one method call: Span is the call expression's span
// (the facts.Call it belongs to), Name the method name.
// Macros are the macro invocations outside the standard-library list the
// claim depends on (T109 Revision 1): the statement macros of the
// enclosing function and the macros whose token tree names a name the
// receiver typing reads. Each must be a reviewed external macro.
// FnAttrs are the attributes outside the built-in list on the enclosing
// function, and BodyNames the identifiers of its body that start with
// `__` (T109 Revision 2): each attribute must be a reviewed attribute
// macro, whose condition may read them.
type RustMethodCall struct {
	Span      contract.Span
	Name      string
	Recv      RustRecv
	Macros    []RustMacro     `json:",omitempty"`
	FnAttrs   []RustMacroAttr `json:",omitempty"`
	BodyNames []string        `json:",omitempty"`
}

// RustMethod is an inherent method's self parameter form (Self "self",
// "&self", "&mut self", "other" for a typed self parameter, "" for an
// associated function) and visibility ("pub", "crate", "private", "restricted").
// Blocked marks a method of an impl block, or a method, carrying an
// attribute that may be a macro: never a resolution target. Partial marks
// a method of an impl that applies to only some instantiations of its self
// type (concrete or repeated generic arguments, bounded parameters, a
// where-clause; T109): rustc skips it for the others, so it is never a
// resolution target either. Cfg marks a method or impl block carrying a
// `#[cfg(..)]` or `#[cfg_attr(..)]` attribute (T113 Revision 4): it may be
// configured out, so it is no resolution target.
type RustMethod struct {
	Self       string `json:",omitempty"`
	Visibility string
	Blocked    bool `json:",omitempty"`
	Partial    bool `json:",omitempty"`
	Cfg        bool `json:",omitempty"`
}

// RustTraitImpl is a trait implementation: Trait is the trait path as
// written (a derive's macro path), Type the implementing type.
// Macro marks a trait impl carrying an attribute outside the built-in
// list (T109 Revision 1): the macro may rewrite it.
type RustTraitImpl struct {
	Trait  string
	Type   RustDeclaredType
	Derive bool `json:",omitempty"`
	Macro  bool `json:",omitempty"`
}
