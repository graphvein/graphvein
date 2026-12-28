package config

import (
	"strings"
	"testing"
)

// TestSetClientWrapperTwice: two entries for one function are both unused, so
// an answer replaces the first and removes the other.
func TestSetClientWrapperTwice(t *testing.T) {
	data := []byte(`version: 1
clients:
  wrappers:
    - {module: a.ts, function: get, url: 0, method: GET}
    - {module: b.ts, function: get, url: 0, method: GET} # kept
    - {module: a.ts, function: get, url: 1, method: POST}
`)
	out, err := SetClientWrapper(data, ClientWrapper{Module: "a.ts", Function: "get", Method: WrapperMethod{Fixed: "PUT"}, Prefix: "/api"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Count(text, "a.ts") != 1 || !strings.Contains(text, "PUT") || !strings.Contains(text, "b.ts") || !strings.Contains(text, "# kept") {
		t.Errorf("written:\n%s", text)
	}
}
