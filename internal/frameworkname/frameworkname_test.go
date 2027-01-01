package frameworkname

import (
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestWebHasTheSameNames compares the list with the web app's.
func TestWebHasTheSameNames(t *testing.T) {
	data, err := os.ReadFile("../../web/src/lib/frameworks.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(data), "const NAMES: Record<string, string> = {")
	list, _, _ = strings.Cut(list, "\n};")
	web := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^  "?([^":]+)"?: "([^"]+)",$`).FindAllStringSubmatch(list, -1) {
		web[m[1]] = m[2]
	}
	if !maps.Equal(web, names) {
		t.Errorf("web %v\nserver %v", web, names)
	}
	if got := Of("effect") + " " + Of("chi"); got != "Effect chi" {
		t.Error(got)
	}
}
