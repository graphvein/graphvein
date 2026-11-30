package routes

import (
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestFRContract keeps the fastapi-router-factories table of
// docs/extract/routes.md and FastAPIFactoryContract 1:1: the same rows in
// order, every form named in its row's text, and every frTag the code
// reports declared by exactly one row and used by the code, and every
// fixture case of testdata/fixtures/fastapi-router-factory names a row.
func TestFRContract(t *testing.T) {
	ids, rows := goTable(t, goDocsPath, "\n### Router factories (T083, ADR 0096)\n")
	var want []string
	declared := map[string]string{}
	for _, r := range FastAPIFactoryContract {
		want = append(want, r.ID)
		for _, f := range r.Forms {
			if !strings.Contains(rows[r.ID], f) {
				t.Errorf("row %s: form %q is not named in the row", r.ID, f)
			}
		}
		for _, tag := range r.Tags {
			if !strings.HasPrefix(tag, r.ID+"/") {
				t.Errorf("row %s: tag %q names another row", r.ID, tag)
			}
			if other, dup := declared[tag]; dup {
				t.Errorf("tag %q is declared by %s and %s", tag, other, r.ID)
			}
			declared[tag] = r.ID
		}
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("docs rows %v, code rows %v", ids, want)
	}
	// Every tag the code reports is declared, and every declared tag is
	// reported somewhere in the code.
	used := map[string]bool{}
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`frTag\("([^"]+)"\)`)
	for _, f := range files {
		name := f.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(data), -1) {
			used[m[1]] = true
		}
	}
	var unknown, unused []string
	for tag := range used {
		if declared[tag] == "" {
			unknown = append(unknown, tag)
		}
	}
	for tag := range declared {
		if !used[tag] {
			unused = append(unused, tag)
		}
	}
	sort.Strings(unknown)
	sort.Strings(unused)
	if len(unknown) > 0 {
		t.Errorf("code reports undeclared tags %v", unknown)
	}
	if len(unused) > 0 {
		t.Errorf("declared tags the code never reports %v", unused)
	}
	// Every fixture case names a row of the table.
	readme, err := os.ReadFile("../../../testdata/fixtures/fastapi-router-factory/README.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := regexp.MustCompile(`(?m)^- ([PRC]\d+) \(([^)]*)\)`).FindAllStringSubmatch(string(readme), -1)
	if len(cases) == 0 {
		t.Fatal("no fixture cases in the README")
	}
	for _, c := range cases {
		for _, id := range strings.Split(c[2], ", ") {
			if _, ok := rows[id]; !ok {
				t.Errorf("fixture case %s names %q, no row of the table", c[1], id)
			}
		}
	}
}
