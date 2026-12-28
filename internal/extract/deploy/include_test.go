package deploy

import (
	"slices"
	"testing"
)

// TestNamedUnreadText checks what a reader is told about a Compose file that
// is named and not in the index: the file, and what is missing because of it. An
// address can hold a password, so it is not shown.
func TestNamedUnreadText(t *testing.T) {
	source := []byte("include:\n  - infra/lost.yml\n  - https://user:planted@example.org/a.yml\nservices:\n  api:\n    extends:\n      file: base/lost.yml\n      service: web\n")
	var got []string
	for _, d := range followRefs(map[string]bool{"compose.yml": true}, map[string][]byte{"compose.yml": source}) {
		if d.File != "compose.yml" || d.Code != NamedUnreadCode {
			t.Errorf("%+v", d)
		}
		got = append(got, d.Message)
	}
	want := []string{
		"compose.yml includes infra/lost.yml, which is not in the index, so its services and ports are missing.",
		"compose.yml includes a file named by an address, a variable or a path outside this repository, so its services and ports are missing.",
		"compose.yml extends a service of base/lost.yml, which is not in the index, so its services and ports are missing.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
