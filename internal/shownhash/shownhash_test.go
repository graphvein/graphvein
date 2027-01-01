package shownhash

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestShownHash: HM-6.
func TestShownHash(t *testing.T) {
	a, b := contract.ContentHash([]byte("DB_PASSWORD=zebra7\n")), contract.ContentHash([]byte("DB_PASSWORD=zebra8\n"))
	if Of("") != "" || Of(a) != Of(a) || Of(a) == Of(b) || strings.Contains(Of(a), a[len("sha256:"):]) {
		t.Errorf("%q and %q", Of(a), Of(b))
	}
	got := string(In([]byte(`{"before":{"content_hash":"` + a + `"},"basis":"content_hash"}`)))
	if want := `{"before":{"content_hash":"` + Of(a) + `"},"basis":"content_hash"}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	defer Plain()()
	if Of(a) != a {
		t.Errorf("plain %q", Of(a))
	}
}
