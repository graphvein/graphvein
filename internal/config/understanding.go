package config

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// UnderstandingAllowKey is the most text written by a model that a repository
// allows (ADR 0132). It only restricts: no value turns anything on.
const UnderstandingAllowKey = "understanding.allow"

// The values of understanding.allow. Those after overview name parts that are
// not built yet and count as overview, so that a file can already name them.
const (
	AllowOff      = "off"
	AllowOverview = "overview"
)

var allowWords = []string{AllowOff, AllowOverview, "gaps", "other_languages", "all_languages", "everything"}

// Understanding is the understanding section.
type Understanding struct {
	// Allow is a word of allowWords, or "" when the file does not set it.
	Allow string
	Line  int
}

// Overview reports whether the overview page of the user's agent is allowed.
// It is unless the file says off.
func (u Understanding) Overview() bool { return u.Allow != AllowOff }

// Refusal is the sentence a command or view answers with when the file rules
// such text out.
func (u Understanding) Refusal() string {
	return fmt.Sprintf("%s line %d rules out text written by a model for this repository (%s: %s).", File, u.Line, UnderstandingAllowKey, u.Allow)
}

func decodeUnderstanding(n *yaml.Node) (Understanding, error) {
	if n.Kind != yaml.MappingNode {
		return Understanding{}, fmt.Errorf("understanding must be a mapping")
	}
	var out Understanding
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value != "allow" {
			return Understanding{}, fmt.Errorf("line %d: unknown understanding key %s", k.Line, k.Value)
		}
		if out.Line > 0 {
			return Understanding{}, fmt.Errorf("line %d: duplicate understanding key allow", k.Line)
		}
		// Some editors write off as the YAML 1.1 word false.
		value := v.Value
		if v.Kind == yaml.ScalarNode && v.Tag == "!!bool" && value == "false" {
			value = AllowOff
		}
		if v.Kind != yaml.ScalarNode || !slices.Contains(allowWords, value) {
			return Understanding{}, fmt.Errorf("line %d: %s must be one of %s", v.Line, UnderstandingAllowKey, strings.Join(allowWords, ", "))
		}
		out = Understanding{Allow: value, Line: k.Line}
	}
	return out, nil
}
