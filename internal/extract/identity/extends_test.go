package identity_test

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
)

// TestComposeExtends: a service with `extends` states the service it names
// and its file; nothing it inherits is read (row CE-U).
func TestComposeExtends(t *testing.T) {
	got := identity.ComposeExtends(map[string][]byte{"deploy/compose.yml": []byte(`services:
  a: {build: ../a}
  short: {extends: a}
  long: {extends: {service: a}}
  file: {extends: {service: a, file: ../common.yml}}
  outside: {extends: {service: a, file: ../../x.yml}}
  variable: {extends: {service: a, file: "${F}"}}
`)})
	want := map[string][3]any{"a": {}, "short": {"a", nil, nil}, "long": {"a", nil, nil}, "file": {"a", "common.yml", nil}, "outside": {"a", nil, true}, "variable": {"a", nil, true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
