package contract

import (
	"encoding"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
)

// wellFormed reports that a record, given as typed returns it, meets its
// type's schema (docs/contract/v1) for certain, so Encode need not read the
// record's JSON back to check it. It only ever accepts: false means that the
// schema decides, and words the error. A change of a schema changes this file
// too (TestWellFormedFollowsTheSchemas).
//
// The strings of the record are UTF-8: Encode asks only when the wire form
// holds no replacement character.
func wellFormed(record any) bool {
	switch v := record.(type) {
	case *File:
		return v.Type == "file" && wirePath(v.Path) && v.Language != "" && (v.Precision == "precise" || v.Precision == "best_effort") &&
			v.Size >= 0 && wireHash(v.ContentHash) && (v.GitBlobOID == "" || (len(v.GitBlobOID) == 40 || len(v.GitBlobOID) == 64) && lowerHex(v.GitBlobOID))
	case *Node:
		return v.Type == "node" && wireIdentity(v.Identity) && wireKind(v.Kind) && v.Level >= 0 && v.Level <= 5 && v.Name != "" && v.QualifiedName != "" &&
			wirePath(v.File) && (v.Span == nil || wireSpan(*v.Span)) && wireHash(v.ContentHash) && v.Attributes != nil && plainValue(v.Attributes, 0)
	case *Edge:
		if v.Type != "edge" || !wireKind(v.Kind) || !wireIdentity(v.Source) || !wireIdentity(v.Target) || v.Evidence == nil {
			return false
		}
		switch v.Provenance {
		case "fact":
			if v.Confidence != 1 {
				return false
			}
		case "inferred", "assessment", "agent_proposed":
			if !(v.Confidence >= 0 && v.Confidence <= 1) {
				return false
			}
		default:
			return false
		}
		for _, e := range v.Evidence {
			if !wirePath(e.File) || !wireSpan(e.Span) {
				return false
			}
		}
		return true
	case *Diagnostic:
		return v.Type == "diagnostic" && (v.File == "" || wirePath(v.File)) && (v.Severity == "info" || v.Severity == "warning" || v.Severity == "error") && v.Code != "" && v.Message != ""
	}
	return false
}

// wirePath is the pattern ^[^/\\:\x00\r\n][^\\:\x00\r\n]*$.
func wirePath(p string) bool {
	return p != "" && p[0] != '/' && !strings.ContainsAny(p, "\\:\x00\r\n")
}

// wireKind is the pattern ^[a-z][a-z0-9_]*$.
func wireKind(k string) bool {
	if k == "" || k[0] < 'a' || k[0] > 'z' {
		return false
	}
	for i := 1; i < len(k); i++ {
		if c := k[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

// wireIdentity is the pattern ^[a-z][a-z0-9_]*:[A-Za-z0-9._~/%-]+#[A-Za-z0-9._~%-]+$.
func wireIdentity(id string) bool {
	kind, rest, _ := strings.Cut(id, ":")
	file, name, _ := strings.Cut(rest, "#")
	return wireKind(kind) && escaped(file, true) && escaped(name, false)
}

func escaped(s string, slash bool) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '~' && c != '%' && c != '-' && !(slash && c == '/') {
			return false
		}
	}
	return s != ""
}

// wireHash is the pattern ^sha256:[0-9a-f]{64}$.
func wireHash(h string) bool {
	return len(h) == len("sha256:")+64 && strings.HasPrefix(h, "sha256:") && lowerHex(h[len("sha256:"):])
}

func lowerHex(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func wireSpan(s Span) bool {
	return s.StartLine >= 1 && s.StartColumn >= 0 && s.EndLine >= 1 && s.EndColumn >= 0
}

// plainDepth bounds how deep plainValue follows attributes, far below the
// depth at which a JSON decoder gives up.
const plainDepth = 100

// plainValue reports that an attribute value is written by encoding/json
// alone. No object of it can then name a member twice, which is all the
// contract asks of attributes.
func plainValue(value any, depth int) bool {
	if depth > plainDepth {
		return false
	}
	switch v := value.(type) {
	case nil, bool, string, int, int64, float64, []string, map[string]string:
		return true
	case map[string]any:
		for _, item := range v {
			if !plainValue(item, depth+1) {
				return false
			}
		}
		return true
	case []any:
		for _, item := range v {
			if !plainValue(item, depth+1) {
				return false
			}
		}
		return true
	case []map[string]any:
		for _, item := range v {
			if !plainValue(item, depth+1) {
				return false
			}
		}
		return true
	}
	t := reflect.TypeOf(value)
	plain, ok := plainTypes.Load(t)
	if !ok {
		plain = plainType(t, map[reflect.Type]bool{})
		plainTypes.Store(t, plain)
	}
	return plain.(bool)
}

var plainTypes sync.Map // reflect.Type -> bool

// plainType is plainValue for every value of a type: it holds no interface,
// no type that writes its own JSON and, so that its depth is bounded, not
// itself. above are the types it stands in.
func plainType(t reflect.Type, above map[reflect.Type]bool) bool {
	for _, own := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[encoding.TextMarshaler]()} {
		if t.Implements(own) || reflect.PointerTo(t).Implements(own) {
			return false
		}
	}
	if above[t] {
		return false
	}
	above[t] = true
	defer delete(above, t)
	switch t.Kind() {
	case reflect.Bool, reflect.String, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return plainType(t.Elem(), above)
	case reflect.Map:
		return t.Key().Kind() == reflect.String && plainType(t.Key(), above) && plainType(t.Elem(), above)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			_, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			if options != "" && options != "omitempty" && options != "omitzero" || !plainType(f.Type, above) {
				return false
			}
		}
		return true
	}
	return false
}
