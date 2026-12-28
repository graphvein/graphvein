package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	schemas "github.com/graphvein/graphvein/docs/contract/v1"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var loadSchemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(embeddedOnly{})
	compiler.AssertFormat()
	names := []string{"header", "file", "node", "edge", "diagnostic", "footer"}
	for _, name := range names {
		data, err := schemas.Files.ReadFile(name + ".schema.json")
		if err != nil {
			return nil, err
		}
		var obj any
		if err := json.Unmarshal(data, &obj); err != nil {
			return nil, err
		}
		if err := compiler.AddResource(name+".schema.json", obj); err != nil {
			return nil, err
		}
	}
	result := make(map[string]*jsonschema.Schema)
	for _, name := range names {
		schema, err := compiler.Compile(name + ".schema.json")
		if err != nil {
			return nil, err
		}
		result[name] = schema
	}
	return result, nil
})

type embeddedOnly struct{}

func (embeddedOnly) Load(url string) (any, error) {
	return nil, fmt.Errorf("schema resource %q is not embedded", url)
}

// Validate checks the published structural schemas and canonical graph semantics.
func Validate(record any) error {
	_, err := Encode(record)
	return err
}

// Encode validates a record as Validate does and returns its wire form, so a
// caller that needs both encodes the record once.
func Encode(record any) ([]byte, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("encoding record: %w", err)
	}
	value := typed(record)
	if value == nil || bytes.Contains(data, replacementEscape) {
		// Another type, or a string that is not UTF-8 and is not what the
		// wire form says: judge what a reader would decode.
		if _, _, err := decode(data, true); err != nil {
			return nil, err
		}
		return data, nil
	}
	if !wellFormed(value) {
		if _, _, err := structure(data, true); err != nil {
			return nil, err
		}
	}
	if err := semantic(value); err != nil {
		return nil, err
	}
	return data, nil
}

// replacementEscape is what json.Marshal writes for bytes that are not UTF-8.
var replacementEscape = []byte(`\ufffd`)

// typed returns the body record types as semantic reads them, nil for any
// other value.
func typed(record any) any {
	switch v := record.(type) {
	case File:
		return &v
	case Node:
		return &v
	case Edge:
		return &v
	case Diagnostic:
		return &v
	}
	return nil
}

// Decode ignores extension fields but reports their JSON paths for diagnostics.
func Decode(data []byte) (any, []string, error) {
	return decode(data, false)
}

func decode(data []byte, explain bool) (any, []string, error) {
	obj, typ, err := structure(data, explain)
	if err != nil {
		return nil, nil, err
	}
	value := recordTypes[typ]()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(value); err != nil {
		return nil, nil, fmt.Errorf("decoding %s: %w", typ, err)
	}
	if err := semantic(value); err != nil {
		return nil, nil, err
	}
	unknown := unknownFields(obj, reflect.TypeOf(value), "")
	sort.Strings(unknown)
	return value, unknown, nil
}

// recordTypes makes an empty record of each wire type.
var recordTypes = map[string]func() any{
	"header":     func() any { return &Header{} },
	"file":       func() any { return &File{} },
	"node":       func() any { return &Node{} },
	"edge":       func() any { return &Edge{} },
	"diagnostic": func() any { return &Diagnostic{} },
	"footer":     func() any { return &Footer{} },
}

// structure checks one wire record against its type's schema and returns it
// decoded without a Go type, and its type name.
func structure(data []byte, explain bool) (any, string, error) {
	if !utf8.Valid(data) {
		return nil, "", fmt.Errorf("invalid UTF-8 record")
	}
	obj, err := uniqueValue(data)
	if err != nil {
		return nil, "", err
	}
	fields, ok := obj.(map[string]any)
	if !ok && obj != nil {
		return nil, "", fmt.Errorf("invalid JSON object")
	}
	var typ string
	switch v, ok := fields["type"]; {
	case v != nil:
		if typ, ok = v.(string); !ok {
			return nil, "", fmt.Errorf("missing record type")
		}
	case !ok:
		return nil, "", fmt.Errorf("missing record type")
	}
	if typ == "header" {
		var version int
		if n, ok := fields["contract_version"].(json.Number); ok {
			_ = json.Unmarshal([]byte(n), &version)
		}
		if version != Version {
			return nil, "", fmt.Errorf("unsupported contract_version %d; supported: %d", version, Version)
		}
	}
	if recordTypes[typ] == nil {
		return nil, "", fmt.Errorf("unknown record type %q", typ)
	}
	compiled, err := loadSchemas()
	if err != nil {
		return nil, "", fmt.Errorf("loading contract schemas: %w", err)
	}
	if err := compiled[typ].Validate(obj); err != nil {
		if explain {
			if validation, ok := err.(*jsonschema.ValidationError); ok {
				for len(validation.Causes) > 0 {
					validation = validation.Causes[0]
				}
				return nil, "", fmt.Errorf("invalid %s record: schema validation failed: %s", typ, validation.Error())
			}
		}
		return nil, "", fmt.Errorf("invalid %s record: schema validation failed", typ)
	}
	return obj, typ, nil
}

func semantic(value any) error {
	switch v := value.(type) {
	case *Header:
		if strings.ContainsRune(v.Repository, 0) {
			return fmt.Errorf("repository identifier must not contain NUL")
		}
	case *File:
		if !ValidPath(v.Path, false) {
			return fmt.Errorf("invalid file path %q", v.Path)
		}
	case *Node:
		kind, file, q, err := ParseIdentity(v.Identity)
		if err != nil {
			return err
		}
		if kind != v.Kind || file != v.File || q != v.QualifiedName {
			return fmt.Errorf("identity components disagree with node fields")
		}
		if v.Span != nil && !validSpan(*v.Span) {
			return fmt.Errorf("invalid node span")
		}
		if v.File != "." && v.Span == nil {
			return fmt.Errorf("source node requires span")
		}
		if v.Kind == "external" && (v.File != "." || v.Span != nil) {
			return fmt.Errorf("external nodes must be synthetic")
		}
		if v.File == "." {
			if v.Span != nil {
				return fmt.Errorf("synthetic nodes must omit span")
			}
			hash, err := SyntheticHash(v.Attributes)
			if err != nil {
				return err
			}
			if hash != v.ContentHash {
				return fmt.Errorf("synthetic node content hash does not match attributes")
			}
		}
	case *Edge:
		if _, _, _, err := ParseIdentity(v.Source); err != nil {
			return err
		}
		if _, _, _, err := ParseIdentity(v.Target); err != nil {
			return err
		}
		for _, e := range v.Evidence {
			if !ValidPath(e.File, false) || !validSpan(e.Span) {
				return fmt.Errorf("invalid edge evidence")
			}
		}
	case *Diagnostic:
		if v.File != "" && !ValidPath(v.File, false) {
			return fmt.Errorf("invalid diagnostic file")
		}
	}
	return nil
}

func validSpan(s Span) bool {
	return s.StartLine >= 1 && s.EndLine >= s.StartLine && s.StartColumn >= 0 && s.EndColumn >= 0 && (s.EndLine != s.StartLine || s.EndColumn >= s.StartColumn)
}

func unknownFields(value any, typ reflect.Type, prefix string) []string {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	var result []string
	if typ.Kind() == reflect.Slice {
		if arr, ok := value.([]any); ok {
			for i, v := range arr {
				result = append(result, unknownFields(v, typ.Elem(), fmt.Sprintf("%s[%d]", prefix, i))...)
			}
		}
		return result
	}
	if typ.Kind() != reflect.Struct {
		return result
	} // Attribute maps are deliberately open.
	obj, ok := value.(map[string]any)
	if !ok {
		return result
	}
	fields := map[string]reflect.Type{}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		fields[strings.Split(f.Tag.Get("json"), ",")[0]] = f.Type
	}
	for key, v := range obj {
		p := key
		if prefix != "" {
			p = prefix + "." + key
		}
		if t, ok := fields[key]; ok {
			result = append(result, unknownFields(v, t, p)...)
		} else {
			result = append(result, p)
		}
	}
	return result
}
