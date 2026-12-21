package golang

import (
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestGoUncheckedResults covers row RN-unchecked: the forms that check
// the error record nothing, every other binding of a module call with two
// or more targets records an unchecked use.
func TestGoUncheckedResults(t *testing.T) {
	head := "package p\n\nimport (\n\t\"log\"\n\t\"os\"\n\t\"testing\"\n)\n\nvar _ = log.Print\nvar _ = os.Exit\n\n"
	cases := []struct {
		name, body string
		unchecked  bool
	}{
		{"return", "func f() error {\n\th, err := mk()\n\tif err != nil {\n\t\treturn err\n\t}\n\tuse(h)\n\treturn nil\n}\n", false},
		{"reversed", "func f() {\n\th, err := mk()\n\tif nil != err {\n\t\tpanic(err)\n\t}\n\tuse(h)\n}\n", false},
		{"assign", "func f() {\n\tvar h, err = 1, error(nil)\n\th, err = mk()\n\tif err != nil {\n\t\tos.Exit(1)\n\t}\n\tuse(h)\n}\n", false},
		{"log", "func f() {\n\th, err := mk()\n\tif err != nil {\n\t\tlog.Fatalf(\"x %v\", err)\n\t}\n\tuse(h)\n}\n", false},
		{"testing", "func TestF(t *testing.T) {\n\th, err := mk()\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tuse(h)\n}\n", false},
		{"blank", "func f() {\n\th, _ := mk()\n\tuse(h)\n}\n", true},
		{"late", "func f() error {\n\th, err := mk()\n\tuse(h)\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n", true},
		{"no exit", "func f() {\n\th, err := mk()\n\tif err != nil {\n\t\tprintln(err)\n\t}\n\tuse(h)\n}\n", true},
		{"uses value", "func f() error {\n\th, err := mk()\n\tif err != nil {\n\t\tuse(h)\n\t\treturn err\n\t}\n\treturn nil\n}\n", true},
		{"else", "func f() error {\n\th, err := mk()\n\tif err != nil {\n\t\treturn err\n\t} else {\n\t\tuse(h)\n\t}\n\treturn nil\n}\n", true},
		{"other receiver", "func f(t *T) {\n\th, err := mk()\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tuse(h)\n}\n", true},
		{"forwarded", "func f() (int, error) {\n\treturn mk()\n}\n", true},
		{"var", "func f() {\n\tvar h, err = mk()\n\t_ = err\n\tuse(h)\n}\n", true},
	}
	for _, c := range cases {
		f := parseGo(t, "a.go", head+c.body)
		got := false
		for _, u := range f.Go.Names["mk"].Results {
			if u.Use == facts.GoResultUnchecked {
				got = true
			}
		}
		if got != c.unchecked {
			t.Errorf("%s: unchecked = %v, want %v (%+v)", c.name, got, c.unchecked, f.Go.Names["mk"])
		}
	}
}
