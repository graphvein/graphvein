package facts

import "github.com/graphvein/graphvein/internal/contract"

// AngularJSSyntaxVersion identifies the AngularJS payload shape. Readers
// treat any other version as a cache miss.
const AngularJSSyntaxVersion = 2

// AngularJSSyntax is what one script says about AngularJS 1.x (ADR 0113,
// rows AJ of docs/extract/angularjs-http.md): the modules it creates,
// the requests it makes through the injected `$http` and the places where it
// changes `$http` itself. It is absent for a file with none.
type AngularJSSyntax struct {
	Version int
	Modules []AngularJSModule `json:",omitempty"`
	Calls   []AngularJSCall   `json:",omitempty"`
	Changes []AngularJSChange `json:",omitempty"`
}

// AngularJSChange is a write to a member of the injected `$http`, or a call
// that extends it (row AJ-R2).
type AngularJSChange struct {
	Text string
	Line int
}

// AngularJSModule is one `angular.module(name, [requires])` creation.
// RequiresRead is false when an element of the list is not a string
// literal.
type AngularJSModule struct {
	Name         string
	Requires     []string `json:",omitempty"`
	RequiresRead bool     `json:",omitempty"`
	Line         int
}

// Injection forms of an AngularJSCall (rows AJ-3 to AJ-5).
const (
	AngularJSImplicit = "implicit"
	AngularJSArray    = "array"
	AngularJSInject   = "$inject"
)

// AngularJSCall is one request through the injected `$http` (rows AJ-6 and
// AJ-7). URL holds the pieces of the evaluated URL (row AJ-8), empty when
// the URL is not read; URLText and MethodText are the written arguments.
type AngularJSCall struct {
	// Module is "" when a variable that no statement of the file declares
	// holds the module: Holder is its name (row AJ-R9).
	Module    string `json:",omitempty"`
	Holder    string `json:",omitempty"`
	Kind      string
	Name      string `json:",omitempty"`
	Injection string
	// Form is "config" for `$http({...})`, else the short method's name.
	Form       string
	Method     string           `json:",omitempty"`
	MethodText string           `json:",omitempty"`
	URL        []AngularJSPiece `json:",omitempty"`
	URLText    string
	// Cached is a `cache` option other than true or false: the request may
	// be answered without being sent (row AJ-U).
	Cached bool `json:",omitempty"`
	Span   contract.Span
	Hash   string
}

// AngularJSPiece is a literal text of a URL, or a parameter with the name
// the code gives it ("" when it has none).
type AngularJSPiece struct {
	Literal bool   `json:",omitempty"`
	Text    string `json:",omitempty"`
}

// Valid accepts an absent payload or a complete one of this version.
func (a *AngularJSSyntax) Valid() bool {
	if a == nil {
		return true
	}
	if a.Version != AngularJSSyntaxVersion {
		return false
	}
	for _, m := range a.Modules {
		if m.Name == "" || m.Line < 1 {
			return false
		}
	}
	for _, c := range a.Changes {
		if c.Text == "" || c.Line < 1 {
			return false
		}
	}
	for _, c := range a.Calls {
		if (c.Module == "") == (c.Holder == "") || c.Kind == "" || c.Form == "" || c.Hash == "" || c.Span.StartLine < 1 {
			return false
		}
		if c.Injection != AngularJSImplicit && c.Injection != AngularJSArray && c.Injection != AngularJSInject {
			return false
		}
	}
	return true
}
