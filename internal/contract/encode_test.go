package contract

import (
	"bytes"
	"encoding/json"
	"testing"
)

// TestEncodeJudgesAsReader checks that Encode, which looks at the record it
// is given, rejects and accepts what a reader of its wire form does, with
// the same message.
func TestEncodeJudgesAsReader(t *testing.T) {
	hash := "sha256:" + string(bytes.Repeat([]byte("a"), 64))
	span := &Span{StartLine: 1, EndLine: 2}
	attributes := map[string]any{"n": 1, "list": []string{"a"}, "nested": struct {
		A string `json:"a"`
	}{"b"}}
	synthetic, err := SyntheticHash(attributes)
	if err != nil {
		t.Fatal(err)
	}
	id := func(kind, file, name string) string {
		s, err := Identity(kind, file, name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	node := Node{Type: "node", Identity: id("function", "a.go", "F"), Kind: "function", Level: 4, Name: "F", QualifiedName: "F", File: "a.go", Span: span, ContentHash: hash, Attributes: map[string]any{}}
	change := func(f func(*Node)) Node { n := node; f(&n); return n }
	external := Node{Type: "node", Identity: id("external", ".", "x"), Kind: "external", Level: 1, Name: "x", QualifiedName: "x", File: ".", ContentHash: synthetic, Attributes: attributes}
	edge := Edge{Type: "edge", Kind: "calls", Source: node.Identity, Target: node.Identity, Provenance: "fact", Confidence: 1, Evidence: []Evidence{{"a.go", *span}}}
	valid := 0
	for i, record := range []any{
		node, &node, external, edge,
		change(func(n *Node) { n.Name = "\xff" }),
		change(func(n *Node) { n.QualifiedName = "\xff" }),
		change(func(n *Node) { n.QualifiedName = "\ufffd" }),
		change(func(n *Node) { n.Span = nil }),
		change(func(n *Node) { n.Span = &Span{StartLine: 3, EndLine: 2} }),
		change(func(n *Node) { n.Attributes = nil }),
		change(func(n *Node) { n.Attributes = map[string]any{"a": json.RawMessage(`{"b":1,"b":2}`)} }),
		change(func(n *Node) { n.Identity = "nothing" }),
		change(func(n *Node) { n.Type = "edge" }),
		change(func(n *Node) { n.Type = "" }),
		change(func(n *Node) { n.File = "../a.go" }),
		Node{Type: "node", Identity: external.Identity, Kind: "external", Level: 1, Name: "x", QualifiedName: "x", File: ".", ContentHash: hash, Attributes: attributes},
		Edge{Type: "edge", Kind: "calls", Source: "nothing", Target: node.Identity, Provenance: "fact", Confidence: 1, Evidence: edge.Evidence},
		Edge{Type: "edge", Kind: "calls", Source: node.Identity, Target: node.Identity, Provenance: "fact", Confidence: 2, Evidence: edge.Evidence},
		Edge{Type: "edge", Kind: "calls", Source: node.Identity, Target: node.Identity, Provenance: "fact", Confidence: 1, Evidence: []Evidence{{"/a", *span}}},
		File{Type: "file", Path: "a.go", Language: "go", Precision: "precise", Size: 1, ContentHash: hash},
		File{Type: "file", Path: "a/../b", Language: "go", Precision: "precise", Size: 1, ContentHash: hash},
		Diagnostic{Type: "diagnostic", File: ".", Severity: "error", Code: "c", Message: "m"},
		Diagnostic{Type: "diagnostic", Severity: "error", Code: "c", Message: "m"},
		Header{Type: "header", ContractVersion: 2},
		map[string]any{"type": "node"}, map[string]any{"type": 1}, map[string]any{}, map[string]any{"type": nil}, []int{1}, nil,
	} {
		data, err := Encode(record)
		wire, marshalErr := json.Marshal(record)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		_, _, want := decode(wire, true)
		if (err == nil) != (want == nil) || err != nil && err.Error() != want.Error() {
			t.Errorf("record %d: Encode says %v, a reader %v", i, err, want)
		}
		if err == nil {
			valid++
			if !bytes.Equal(data, wire) {
				t.Errorf("record %d: encoded as %s", i, data)
			}
		}
	}
	if valid < 7 {
		t.Errorf("%d records valid, want at least 7", valid)
	}
}

// TestDecodeMessages keeps the messages of records without a usable type.
func TestDecodeMessages(t *testing.T) {
	for data, want := range map[string]string{
		`[1]`: "invalid JSON object", `null`: "missing record type", `{}`: "missing record type", `{"type":1}`: "missing record type",
		`{"type":null}`: `unknown record type ""`, `{"type":"x"}`: `unknown record type "x"`, `{`: "invalid JSON object", `{} {}`: "invalid JSON object",
		`{"type":"header"}`:                         "unsupported contract_version 0; supported: 1",
		`{"type":"header","contract_version":"1"}`:  "unsupported contract_version 0; supported: 1",
		`{"type":"header","contract_version":1.0}`:  "unsupported contract_version 0; supported: 1",
		`{"type":"node","type":"node"}`:             `invalid JSON object: duplicate key "type"`,
		"{\"type\":\"\xff\"}":                       "invalid UTF-8 record",
		`{"type":"node","identity":"a","extra":{}}`: "invalid node record: schema validation failed",
	} {
		if _, _, err := Decode([]byte(data)); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", data, err, want)
		}
	}
}
