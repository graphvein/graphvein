package config

import (
	"strings"
	"testing"
)

func TestUnderstanding(t *testing.T) {
	for _, c := range []struct {
		text, allow, err string
		overview         bool
	}{
		{"version: 1\n", "", "", true},
		{"version: 1\nunderstanding:\n  allow: off\n", "off", "", false},
		{"version: 1\nunderstanding:\n  allow: \"off\"\n", "off", "", false},
		{"version: 1\nunderstanding:\n  allow: false\n", "off", "", false},
		{"version: 1\nunderstanding:\n  allow: overview\n", "overview", "", true},
		{"version: 1\nunderstanding:\n  allow: everything\n", "everything", "", true},
		{"version: 1\nunderstanding:\n  allow: on\n", "", "line 3: understanding.allow must be one of off, overview, gaps, other_languages, all_languages, everything", false},
		{"version: 1\nunderstanding:\n  allow: [off]\n", "", "line 3: understanding.allow must be one of", false},
		{"version: 1\nunderstanding:\n  deny: off\n", "", "line 3: unknown understanding key deny", false},
		{"version: 1\nunderstanding: off\n", "", "line 2: understanding must be a mapping", false},
	} {
		got, err := Parse("graphvein.yaml", []byte(c.text))
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: %v, want %s", c.text, err, c.err)
			}
			continue
		}
		if err != nil || got.Understanding.Allow != c.allow || got.Understanding.Overview() != c.overview {
			t.Errorf("%q: %+v %v", c.text, got.Understanding, err)
		}
	}
	c, _ := Parse("graphvein.yaml", []byte("version: 1\nunderstanding:\n  allow: off\n"))
	if want := "graphvein.yaml line 3 rules out text written by a model for this repository (understanding.allow: off)."; c.Understanding.Refusal() != want {
		t.Error(c.Understanding.Refusal())
	}
}
