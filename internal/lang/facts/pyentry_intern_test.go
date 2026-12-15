package facts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestPyEntryIntern checks that interning a payload read back from JSON
// (the Python entry capture goldens) changes no value.
func TestPyEntryIntern(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "fixtures", "entry-py-capture", "*.golden.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no capture goldens: %v", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var a, b *PyEntry
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &b); err != nil {
			t.Fatal(err)
		}
		b.Intern()
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: interning changed the payload", filepath.Base(file))
		}
	}
}
