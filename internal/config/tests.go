package config

import (
	"fmt"
	"github.com/graphvein/graphvein/internal/testscope"
	"go.yaml.in/yaml/v3"
)

func decodeTests(n *yaml.Node) (testscope.Rules, error) {
	return decodePatterns(n, "tests")
}

// decodeDocs reads docs.include and docs.exclude (T124, ADR 0109): the
// tests pattern syntax exactly, with the patterns as written.
func decodeDocs(n *yaml.Node) (testscope.Rules, []string, []string, error) {
	include, exclude, err := patternLists(n, "docs")
	if err != nil {
		return testscope.Rules{}, nil, nil, err
	}
	rules, err := testscope.Compile(include, exclude)
	return rules, include, exclude, err
}

func decodePatterns(n *yaml.Node, section string) (testscope.Rules, error) {
	include, exclude, err := patternLists(n, section)
	if err != nil {
		return testscope.Rules{}, err
	}
	return testscope.Compile(include, exclude)
}

// patternLists validates a section of include and exclude pattern lists.
func patternLists(n *yaml.Node, section string) ([]string, []string, error) {
	if n.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("%s must be a mapping", section)
	}
	seen := map[string]bool{}
	var include, exclude []string
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Value != "include" && k.Value != "exclude" {
			return nil, nil, fmt.Errorf("line %d: unknown %s key %s", k.Line, section, k.Value)
		}
		if seen[k.Value] {
			return nil, nil, fmt.Errorf("line %d: duplicate %s key %s", k.Line, section, k.Value)
		}
		seen[k.Value] = true
		if v.Kind != yaml.SequenceNode {
			return nil, nil, fmt.Errorf("line %d: %s.%s must be a list", v.Line, section, k.Value)
		}
		for _, item := range v.Content {
			if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
				return nil, nil, fmt.Errorf("line %d: %s.%s patterns must be strings", item.Line, section, k.Value)
			}
			if _, err := testscope.Compile([]string{item.Value}, nil); err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", item.Line, err)
			}
			if k.Value == "include" {
				include = append(include, item.Value)
			} else {
				exclude = append(exclude, item.Value)
			}
		}
	}
	return include, exclude, nil
}
