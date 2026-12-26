package openapi

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The offset of every node is where its text stands, with several bytes per
// character, Windows line ends and an empty last line.
func TestYAMLTextOffset(t *testing.T) {
	source := "openapi: 3.1.0\r\ninfo:\n  title: \"Größe – 数\"   # note\n  other: {a: x, ü: y}\npaths:\n  /items:\n    - one\n    - two\n"
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(source), &doc); err != nil {
		t.Fatal(err)
	}
	text, seen := newYAMLText([]byte(source)), 0
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			seen++
			at := strings.TrimPrefix(source[text.offset(n):], `"`)
			if !strings.HasPrefix(at, n.Value) {
				t.Errorf("%q: offset %d stands before %.12q", n.Value, text.offset(n), at)
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&doc)
	if seen != 14 {
		t.Errorf("checked %d texts, want 14", seen)
	}
	if got := text.offset(&yaml.Node{Line: 99, Column: 3}); got != len(source) {
		t.Errorf("a line past the end: offset %d, want %d", got, len(source))
	}
}
