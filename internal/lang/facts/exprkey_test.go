package facts

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestExprKeyIsTheJSON: two entries have the same key exactly when they are
// written as the same JSON, which decides which expressions of a file share
// an entry of its table.
func TestExprKeyIsTheJSON(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	texts := []string{"", "", "a", "b", "ab", "\x01a", "<", "\u2028", "\ufffd", "\xff", "\xfe", "\xff\xfe", "\ufffd\ufffd", "é"}
	text := func() string { return texts[r.Intn(len(texts))] }
	refs := func() []int {
		var out []int
		for range r.Intn(3) {
			out = append(out, r.Intn(3))
		}
		if out == nil && r.Intn(2) == 0 {
			out = []int{}
		}
		return out
	}
	// change sets one field of an entry, by its place in the type.
	change := func(e *exprEntry, field int) {
		switch v := reflect.ValueOf(e).Elem().Field(field).Addr().Interface().(type) {
		case *string:
			*v = text()
		case *int:
			*v = r.Intn(200) - 1
		case *bool:
			*v = r.Intn(2) == 0
		case *[]int:
			*v = refs()
		case *[]string:
			*v = nil
			for range r.Intn(3) {
				*v = append(*v, text())
			}
		case *[]keywordEntry:
			*v = nil
			for range r.Intn(3) {
				*v = append(*v, keywordEntry{Name: text(), Value: r.Intn(2)})
			}
		case *map[string]int:
			*v = map[string]int{}
			for range r.Intn(3) {
				// One key per written name, as a file's properties have.
				(*v)[[]string{"a", "b", "ab", "\ufffd"}[r.Intn(4)]] = r.Intn(2)
			}
		case **contract.Span:
			*v = nil
			if r.Intn(2) == 0 {
				*v = &contract.Span{StartLine: r.Intn(2), StartColumn: r.Intn(2), EndLine: r.Intn(2), EndColumn: r.Intn(2)}
			}
		default:
			t.Fatalf("appendKey does not write a field of type %T", v)
		}
	}
	fields := reflect.TypeFor[exprEntry]().NumField()
	byJSON, byKey := map[string]string{}, map[string]string{}
	check := func(e exprEntry) {
		data, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		key := string(e.appendKey(nil))
		if was, ok := byJSON[string(data)]; ok && was != key {
			t.Fatalf("%s has two keys: %q and %q", data, was, key)
		}
		if was, ok := byKey[key]; ok && was != string(data) {
			t.Fatalf("key %q stands for %s and %s", key, was, data)
		}
		byJSON[string(data)], byKey[key] = key, string(data)
	}
	for range 20000 {
		var e exprEntry
		for range 1 + r.Intn(4) {
			change(&e, r.Intn(fields))
			check(e)
		}
	}
}
