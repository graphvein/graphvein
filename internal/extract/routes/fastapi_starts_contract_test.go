package routes

import (
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestFSContract keeps the fastapi-factory-starts table of
// docs/extract/routes.md and FastAPIStartContract 1:1 (T092 Revision 3):
// the same rows in order, every form named in its row's text, every fsTag
// the code reports declared by exactly one row and used by the code, and
// every start case of testdata/fixtures/fastapi-router-factory naming a
// row.
func TestFSContract(t *testing.T) {
	ids, rows := goTable(t, goDocsPath, "\n### Application factory starts (T092 Revisions 3 and 4)\n")
	var want []string
	declared := map[string]string{}
	for _, r := range FastAPIStartContract {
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
	used := map[string]bool{}
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`fsTag\("([^"]+)"\)`)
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
	readme, err := os.ReadFile("../../../testdata/fixtures/fastapi-router-factory/README.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := regexp.MustCompile(`(?m)^- ([SKN]\d+) \(([^)]*)\)`).FindAllStringSubmatch(string(readme), -1)
	if len(cases) == 0 {
		t.Fatal("no start cases in the README")
	}
	for _, c := range cases {
		for _, id := range strings.Split(c[2], ", ") {
			if _, ok := rows[id]; !ok {
				t.Errorf("fixture case %s names %q, no row of the table", c[1], id)
			}
		}
	}
}
