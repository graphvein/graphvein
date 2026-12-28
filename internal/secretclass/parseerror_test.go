package secretclass

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestParseErrorQuotesNothing(t *testing.T) {
	for _, source := range []string{
		"services:\n  db:\n    environment:\n      PASSWORD: *plantedvalue\n",
		"PASSWORD: *plantedvalue's\n",
		"plantedvalue: 1\nplantedvalue: 2\n",
		"PASSWORD: \"plantedvalue\n",
		"PASSWORD: %plantedvalue\n",
		"PASSWORD: @plantedvalue\n",
		"PASSWORD: a: plantedvalue\n",
	} {
		var out map[string]any
		err := yaml.Unmarshal([]byte(source), &out)
		if err == nil {
			t.Errorf("%q: parses, so it tests nothing", source)
			continue
		}
		if got := ParseError(err).Error(); strings.Contains(got, "planted") || got == "" {
			t.Errorf("%q: %q quotes the file (parser: %q)", source, got, err)
		}
	}
	if ParseError(nil) != nil {
		t.Error("no error became one")
	}
}
