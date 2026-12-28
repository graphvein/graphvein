package config

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"go.yaml.in/yaml/v3"
)

// ClientWrapper is one valid clients.wrappers declaration (ADR 0097, rows
// UD-C1..UD-C3 of docs/extract/clients.md): a function the source cannot
// prove an HTTP client wrapper, which the user declares one. It is the
// user's statement, never a proof, so every call it gives carries the
// assumption user_declared_wrapper.
type ClientWrapper struct {
	// Module is the repository-relative file that exports Function.
	Module string `json:"module"`
	// Function is the name Module exports the function under.
	Function string `json:"function"`
	// URL says which argument carries the URL.
	URL WrapperArgument `json:"url"`
	// Method says where the method comes from.
	Method WrapperMethod `json:"method"`
	// Prefix is the text the function puts in front of the path, "" for
	// none: `/api` or `/api/v1` (ADR 0136).
	Prefix string `json:"prefix,omitempty"`
	// Line is the entry's line in graphvein.yaml (never part of what an
	// index records: a comment above it must not change the inputs).
	Line int `json:"-"`
}

// WrapperArgument is a call argument by index, a property of that argument
// when Property is not empty, or an attribute of a component's element when
// Attribute is not empty (Argument is then 0).
type WrapperArgument struct {
	Argument  int    `json:"argument"`
	Property  string `json:"property,omitempty"`
	Attribute string `json:"attribute,omitempty"`
}

// WrapperMethod is the method rule of a declaration: a fixed method
// (Fixed, "unknown" for a dynamic one), or an argument (Argument, with
// Property for an options property) with a Default ("unknown" allowed)
// that applies when the argument or property is absent.
type WrapperMethod struct {
	Fixed    string           `json:"fixed,omitempty"`
	Argument *WrapperArgument `json:"argument,omitempty"`
	Default  string           `json:"default,omitempty"`
}

// MethodUnknown is the method value that says the method is not known.
const MethodUnknown = "unknown"

// WrapperProblem is one clients.wrappers entry that is ignored (rows
// UD-C2, UD-C3): the index reports it as client_wrapper_invalid.
type WrapperProblem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
	// Duplicate marks a valid entry ignored because its function is
	// declared more than once (row UD-C3).
	Duplicate bool `json:"duplicate,omitempty"`
}

// maxWrapperArgument bounds a declared argument index: no real wrapper
// takes its URL past its sixteenth argument, and a bound keeps a typo
// (1000) a reported problem instead of a silent no-op.
const maxWrapperArgument = 15

// decodeWrappers reads clients.wrappers. The key must hold a list (a
// config error otherwise, like every key); each entry is decoded alone and
// an invalid one is a problem, never a guess (ADR 0097).
func decodeWrappers(n *yaml.Node) ([]ClientWrapper, []WrapperProblem, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, nil, fmt.Errorf("clients.wrappers must be a list")
	}
	var valid []ClientWrapper
	var problems []WrapperProblem
	for _, item := range n.Content {
		w, err := decodeWrapper(item)
		if err != nil {
			problems = append(problems, WrapperProblem{Line: item.Line, Message: err.Error()})
			continue
		}
		valid = append(valid, w)
	}
	// Row UD-C3: one function declared twice is ambiguous; neither entry
	// is used.
	lines := map[string][]int{}
	for _, w := range valid {
		key := w.Module + "\x00" + w.Function
		lines[key] = append(lines[key], w.Line)
	}
	var out []ClientWrapper
	for _, w := range valid {
		at := lines[w.Module+"\x00"+w.Function]
		if len(at) > 1 {
			var text []string
			for _, l := range at {
				text = append(text, strconv.Itoa(l))
			}
			problems = append(problems, WrapperProblem{Line: w.Line, Message: fmt.Sprintf("%s in %s is declared more than once (lines %s); no declaration of it is used", w.Function, w.Module, strings.Join(text, ", ")), Duplicate: true})
			continue
		}
		out = append(out, w)
	}
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Line < problems[j].Line })
	return out, problems, nil
}

func decodeWrapper(n *yaml.Node) (ClientWrapper, error) {
	w := ClientWrapper{Line: n.Line}
	if n.Kind != yaml.MappingNode {
		return w, fmt.Errorf("a clients.wrappers entry must be a mapping with module, function, url and method")
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return w, fmt.Errorf("clients.wrappers keys must be strings")
		}
		if seen[k.Value] {
			return w, fmt.Errorf("duplicate key %s", k.Value)
		}
		seen[k.Value] = true
		var err error
		switch k.Value {
		case "module":
			w.Module, err = wrapperString(v, "module")
			if err == nil && !contract.ValidPath(w.Module, false) {
				err = fmt.Errorf("module %q is not a repository-relative file path", w.Module)
			}
		case "function":
			w.Function, err = wrapperString(v, "function")
			if err == nil && !identifierName(w.Function) {
				err = fmt.Errorf("function %q is not an identifier", w.Function)
			}
		case "url":
			w.URL, err = wrapperArgument(v, "url", true)
		case "method":
			w.Method, err = wrapperMethod(v)
		case "prefix":
			w.Prefix, err = wrapperString(v, "prefix")
			if err == nil && (w.Prefix == "/" || !ValidPrefixValue(w.Prefix)) {
				err = fmt.Errorf("prefix %q is not a path such as /api/v1, without a / at its end", w.Prefix)
			}
		default:
			err = fmt.Errorf("unknown key %s (expected module, function, url, method, prefix)", k.Value)
		}
		if err != nil {
			return w, err
		}
	}
	for _, key := range []string{"module", "function", "url", "method"} {
		if !seen[key] {
			return w, fmt.Errorf("missing %s", key)
		}
	}
	if a := w.Method.Argument; a != nil && (a.Attribute != "") != (w.URL.Attribute != "") {
		return w, fmt.Errorf("url and method must both name an attribute of the component, or both an argument of the function")
	}
	return w, nil
}

func wrapperString(v *yaml.Node, key string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" || v.Value == "" {
		return "", fmt.Errorf("%s must be a nonempty string", key)
	}
	return v.Value, nil
}

func wrapperIndex(v *yaml.Node, key string) (int, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!int" {
		return 0, fmt.Errorf("%s must be an argument index 0..%d", key, maxWrapperArgument)
	}
	i, err := strconv.Atoi(v.Value)
	if err != nil || i < 0 || i > maxWrapperArgument {
		return 0, fmt.Errorf("%s must be an argument index 0..%d", key, maxWrapperArgument)
	}
	return i, nil
}

// wrapperArgument reads `N` (when bare is true) or {argument: N,
// property: P}.
func wrapperArgument(v *yaml.Node, key string, bare bool) (WrapperArgument, error) {
	if bare && v.Kind == yaml.ScalarNode {
		i, err := wrapperIndex(v, key)
		return WrapperArgument{Argument: i}, err
	}
	if v.Kind != yaml.MappingNode {
		return WrapperArgument{}, fmt.Errorf("%s must be an argument index, {argument, property} or {attribute}", key)
	}
	a := WrapperArgument{}
	seen := map[string]bool{}
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, x := v.Content[i], v.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || seen[k.Value] {
			return a, fmt.Errorf("%s has a duplicate or non-string key", key)
		}
		seen[k.Value] = true
		var err error
		switch k.Value {
		case "argument":
			a.Argument, err = wrapperIndex(x, key+".argument")
		case "property":
			a.Property, err = wrapperString(x, key+".property")
			if err == nil && !identifierName(a.Property) {
				err = fmt.Errorf("%s.property %q is not an identifier", key, a.Property)
			}
		case "attribute":
			a.Attribute, err = wrapperString(x, key+".attribute")
			if err == nil && !identifierName(a.Attribute) {
				err = fmt.Errorf("%s.attribute %q is not an identifier", key, a.Attribute)
			}
		default:
			err = fmt.Errorf("unknown key %s.%s (expected argument, property, attribute)", key, k.Value)
		}
		if err != nil {
			return a, err
		}
	}
	if seen["attribute"] && len(seen) == 1 {
		return a, nil
	}
	if seen["attribute"] || !seen["argument"] || !seen["property"] {
		return a, fmt.Errorf("%s must have both argument and property, or attribute alone", key)
	}
	return a, nil
}

func wrapperMethod(v *yaml.Node) (WrapperMethod, error) {
	if v.Kind == yaml.ScalarNode {
		m, err := methodValue(v, "method")
		return WrapperMethod{Fixed: m}, err
	}
	if v.Kind != yaml.MappingNode {
		return WrapperMethod{}, fmt.Errorf("method must be an HTTP method, unknown, or {argument, property, default}")
	}
	out := WrapperMethod{}
	arg := WrapperArgument{}
	seen := map[string]bool{}
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, x := v.Content[i], v.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || seen[k.Value] {
			return out, fmt.Errorf("method has a duplicate or non-string key")
		}
		seen[k.Value] = true
		var err error
		switch k.Value {
		case "argument":
			arg.Argument, err = wrapperIndex(x, "method.argument")
		case "property":
			arg.Property, err = wrapperString(x, "method.property")
			if err == nil && !identifierName(arg.Property) {
				err = fmt.Errorf("method.property %q is not an identifier", arg.Property)
			}
		case "attribute":
			arg.Attribute, err = wrapperString(x, "method.attribute")
			if err == nil && !identifierName(arg.Attribute) {
				err = fmt.Errorf("method.attribute %q is not an identifier", arg.Attribute)
			}
		case "default":
			out.Default, err = methodValue(x, "method.default")
		default:
			err = fmt.Errorf("unknown key method.%s (expected argument, property, attribute, default)", k.Value)
		}
		if err != nil {
			return out, err
		}
	}
	if seen["attribute"] && (seen["argument"] || seen["property"]) {
		return out, fmt.Errorf("method must name an attribute, or an argument, not both")
	}
	if !seen["argument"] && !seen["attribute"] || !seen["default"] {
		return out, fmt.Errorf("method must have argument or attribute, and default (a method, or unknown)")
	}
	out.Argument = &arg
	return out, nil
}

// methodValue reads an HTTP method token or "unknown". Forbidden methods
// are refused as Fetch refuses them (row CP-2).
func methodValue(v *yaml.Node, key string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
		return "", fmt.Errorf("%s must be an HTTP method or unknown", key)
	}
	if v.Value == MethodUnknown {
		return v.Value, nil
	}
	if !httpToken(v.Value) {
		return "", fmt.Errorf("%s %q is not an HTTP method token", key, v.Value)
	}
	switch strings.ToUpper(v.Value) {
	case "CONNECT", "TRACE", "TRACK":
		return "", fmt.Errorf("%s %q is a forbidden method", key, v.Value)
	}
	return v.Value, nil
}

// httpToken is RFC 9110's token: one or more tchar.
func httpToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}

// identifierName is an ASCII JavaScript identifier (the names a module
// exports and an object literal's plain keys); non-ASCII names are refused
// rather than read through Unicode identifier rules.
func identifierName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}
