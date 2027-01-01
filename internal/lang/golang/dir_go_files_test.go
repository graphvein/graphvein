package golang

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestDirGoFiles: only the Go files directly in the folder, in order.
func TestDirGoFiles(t *testing.T) {
	files := map[string]facts.Facts{}
	for _, p := range []string{"main.go", "b/x.go", "b/a.go", "b/a.txt", "b/c/d.go", "ab/e.go", "go"} {
		files[p] = facts.Facts{}
	}
	for dir, want := range map[string][]string{".": {"main.go"}, "b": {"b/a.go", "b/x.go"}, "b/c": {"b/c/d.go"}, "ab": {"ab/e.go"}, "c": nil, "": nil} {
		if got := dirGoFiles(dir, files); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", dir, got, want)
		}
	}
}
