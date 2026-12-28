package mentions

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// find reads one line of a document in docs/ against a small repository.
func find(line string) string {
	x := New(Input{
		Files:   []string{"docs/a.md", "src/app.ts"},
		Tables:  []Named{{"t1", []string{"orders", "public.orders"}}, {"t2", []string{"users"}}, {"t3", []string{"users"}}},
		Symbols: []Named{{"f1", []string{"showOrder"}}, {"f2", []string{"save", "Store.save"}}, {"f3", []string{"send_mail"}}, {"f4", []string{"runJob"}}, {"f5", []string{"runJob"}}, {"f6", []string{"orders"}}},
	})
	var out []string
	found, _ := x.Find("docs/a.md", Blank(strings.Split(line, "\n"), false), nil)
	for _, m := range found {
		out = append(out, m.Row+" "+m.Kind+" "+strings.Join(m.Targets, ","))
	}
	return strings.Join(out, "; ")
}

func check(t *testing.T, cases [][2]string) {
	t.Helper()
	for _, c := range cases {
		if got := find(c[0]); got != c[1] {
			t.Errorf("%q: %q, want %q", c[0], got, c[1])
		}
	}
}

// TestTables: row MN-1.
func TestTables(t *testing.T) {
	check(t, [][2]string{
		{"Rows go to `orders`.", "MN-1 table t1"},
		{"Rows go to `public.orders`.", "MN-1 table t1"},
		{"Rows go to `users`.", ""},
		{"Rows go to orders.", ""},
	})
}

// TestSymbols: row MN-2.
func TestSymbols(t *testing.T) {
	check(t, [][2]string{
		{"See `showOrder`.", "MN-2 symbol f1"},
		{"See `save()` and `Store.save`.", "MN-2 symbol f2"},
		{"See `send_mail`.", "MN-2 symbol f3"},
		{"See `save`.", ""},
		{"See `runJob()`.", ""},
		{"See showOrder.", ""},
	})
}

// TestDefault: row MN-D, and the order after the rows of files.
func TestDefault(t *testing.T) {
	check(t, [][2]string{
		{"`src/app.ts` and `nothing()`", "DR-N1 file src/app.ts"},
		{"```\n`showOrder`\n```\n<!-- `showOrder` -->", ""},
	})
}

// TestContractTable keeps Rows and the document 1:1, and every row's test
// present.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/mentions.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("mentions_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (MN-[0-9D]+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	for _, r := range Rows {
		want = append(want, r.ID+" "+r.Topic)
		if !strings.Contains(string(source), "func "+r.Test+"(") {
			t.Errorf("%s names no test: %s", r.ID, r.Test)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("document rows\n%q\ncode rows\n%q", got, want)
	}
	for _, id := range []string{AssumptionTable, AssumptionSymbol} {
		if !strings.Contains(string(data), "**"+id+":** "+AssumptionTexts[id]) {
			t.Errorf("%s has another text in the document", id)
		}
	}
}
