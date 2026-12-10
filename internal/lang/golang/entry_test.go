package golang

import (
	"strings"
	"testing"
)

// TestEntryGate covers the entry payload gate (T104 EGO Revision 1, P4): a
// file importing a library is always captured; any other file only when it
// stores to a command field, calls a registration method or assigns a
// package-level name. Every other non-test file with functions keeps only
// their callee syntax (GoEntry.Lite, without occurrences; T104 resumed,
// grammar row GG-149); a test file outside the gate keeps nothing.
func TestEntryGate(t *testing.T) {
	cases := []struct {
		name, source string
		captured     bool
	}{
		{"import", "package p\n\nimport \"github.com/spf13/cobra\"\n\nvar _ = cobra.Command{}\n", true},
		{"store", "package p\n\nfunc f() { aCmd.Use = \"alpha\" }\n", true},
		{"remove", "package p\n\nfunc f() { rootCmd.RemoveCommand(bCmd) }\n", true},
		{"global", "package p\n\nfunc f() { aCmd = bCmd }\n", true},
		{"global in literal", "package p\n\nfunc f() { g := func() { aCmd = nil }; g() }\n", true},
		{"local", "package p\n\nfunc f() { x := 1; x = 2; _ = x }\n", false},
		{"closure local", "package p\n\nfunc f() { x := 1; g := func() { x = 2 }; g() }\n", false},
		{"other field", "package p\n\nfunc f(o *T) { o.Name = \"n\" }\n", false},
		{"other call", "package p\n\nfunc f() { fmt.Println(1) }\n", false},
	}
	for _, c := range cases {
		f := parseGo(t, "p.go", c.source)
		if got := f.Go.Entry != nil && !f.Go.Entry.Lite; got != c.captured {
			t.Errorf("%s: captured %v, want %v", c.name, got, c.captured)
		}
		if !c.captured {
			if e := f.Go.Entry; e == nil || len(e.Funcs) == 0 || len(e.Vars)+len(e.Uses) > 0 || len(e.Funcs[0].Uses) > 0 {
				t.Errorf("%s: want the callee syntax only, got %+v", c.name, e)
			}
		}
	}
	if f := parseGo(t, "p_test.go", "package p\n\nfunc f() { fmt.Println(1) }\n"); f.Go.Entry != nil {
		t.Errorf("an ungated test file keeps %+v", f.Go.Entry)
	}
	if f := parseGo(t, "p.go", "package p\n\nvar x = 1\n"); f.Go.Entry != nil {
		t.Errorf("a file without functions keeps %+v", f.Go.Entry)
	}
}

// TestBuildConditional covers the files only some builds select (P3).
func TestBuildConditional(t *testing.T) {
	cases := []struct {
		file  string
		build []string
		want  bool
	}{
		{"cmd/root.go", nil, false},
		{"cmd/root_test.go", nil, false},
		{"cmd/win_windows.go", nil, true},
		{"cmd/x_linux_amd64.go", nil, true},
		{"cmd/x_arm64.go", nil, true},
		{"cmd/tagged.go", []string{"//go:build extra"}, true},
		{"cmd/windowsonly.go", nil, false},
	}
	for _, c := range cases {
		if got := BuildConditional(c.file, c.build); got != c.want {
			t.Errorf("%s %v: %v, want %v", c.file, c.build, got, c.want)
		}
	}
}

// TestPredeclaredDecls covers GoFacts.Predeclared (payload version 22;
// T104 verification VF2, A1): the predeclared identifiers a file declares
// at package level, in every Go file (test files included), never a local
// or a method.
func TestPredeclaredDecls(t *testing.T) {
	cases := []struct {
		file, source string
		want         []string
	}{
		{"p.go", "package p\n\nvar len = func(s []string) int { return 0 }\n\ntype cap []string\n", []string{"cap", "len"}},
		{"p.go", "package p\n\nconst (\n\tmin = 1\n\tx   = 2\n)\n\nfunc new() {}\n\ntype (\n\tstring = int\n)\n", []string{"min", "new", "string"}},
		{"p_test.go", "package p\n\nvar panic = func(any) {}\n", []string{"panic"}},
		{"p.go", "package p\n\nfunc f() { len := 1; _ = len }\n\nfunc (T) cap() {}\n\ntype T struct{}\n", nil},
	}
	for _, c := range cases {
		f := parseGo(t, c.file, c.source)
		if f.Go == nil || strings.Join(f.Go.Predeclared, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s %q: %v, want %v", c.file, c.source, f.Go.Predeclared, c.want)
		}
	}
}

// TestEntryClauseStores covers the targets of a range clause, a select
// receive, ++ and -- that are not names (payload version 22; T104
// verification VF2, A2): stores, never reads.
func TestEntryClauseStores(t *testing.T) {
	src := "package p\n\nimport \"os\"\n\nfunc f(ch chan string, c *T) {\n" +
		"\tfor _, os.Args[1] = range []string{\"b\"} {\n\t}\n" +
		"\tselect {\n\tcase c.Use = <-ch:\n\t}\n" +
		"\tc.N++\n\tc.M--\n" +
		"\tfor k, v := range os.Args {\n\t\t_, _ = k, v\n\t}\n}\n"
	f := parseGo(t, "p.go", src)
	if f.Go.Entry == nil || len(f.Go.Entry.Funcs) == 0 {
		t.Fatal("not captured")
	}
	fn := f.Go.Entry.Funcs[0]
	var got []string
	for _, s := range fn.Stores {
		name := s.Target.Name
		if s.Target.Kind == "index" && s.Target.Object != nil {
			name = s.Target.Object.Name + "[]"
		}
		got = append(got, name+s.Op)
	}
	if want := "Args[]=,Use=,N++,M--"; strings.Join(got, ",") != want {
		t.Errorf("stores %v, want %s", got, want)
	}
	for _, u := range fn.Uses {
		if len(u.Path) == 1 && u.Path[0] == "Args" && u.Read && u.Span.StartLine == 6 {
			t.Errorf("os.Args stored by the range clause is recorded as a read %+v", u)
		}
	}
	reads := 0
	for _, u := range fn.Uses {
		if u.Read && u.Name == "os" {
			reads++
		}
	}
	if reads != 1 {
		t.Errorf("%d reads of os.Args, want the range over it only", reads)
	}
}

// TestEntryPredeclaredBindings covers locals named like the predeclared
// constants (payload version 23; T104 unit GF9): the grammar gives true,
// false, nil and iota node kinds of their own on the left of := and in a
// range or type switch, yet each declares a local there (Go
// specification, "Predeclared identifiers"), and an assignment to one is
// a binding, never a store.
func TestEntryPredeclaredBindings(t *testing.T) {
	src := "package p\n\nfunc f(x any, m map[string]bool, s []int) {\n" +
		"\tfalse := true\n" +
		"\tfor nil := range s {\n\t\t_ = nil\n\t}\n" +
		"\tswitch iota := x.(type) {\n\tdefault:\n\t\t_ = iota\n\t}\n" +
		"\ttrue, ok := m[\"k\"]\n\t_, _ = true, ok\n" +
		"\tfalse = true\n}\n"
	f := parseGo(t, "p.go", src)
	if f.Go.Entry == nil || len(f.Go.Entry.Funcs) == 0 {
		t.Fatal("not captured")
	}
	fn := f.Go.Entry.Funcs[0]
	var got []string
	for _, b := range fn.Bindings {
		if names := strings.Join(b.Names, ","); strings.Trim(names, "_,") != "" {
			got = append(got, b.Kind+":"+names)
		}
	}
	if want := "define:false range:nil typeswitch:iota define:true,ok assign:false"; strings.Join(got, " ") != want {
		t.Errorf("bindings %v, want %s", got, want)
	}
	if len(fn.Stores) != 0 {
		t.Errorf("stores %+v, want none (assigning false is a binding)", fn.Stores)
	}
}
