package routes

import (
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestExpressFactoryContract checks the express-router-factories table
// (docs/extract/routes.md, "Router factories (T127)") and the code table
// list the same rows in order, every form is named in its row, every tag
// the code reports is declared by exactly one row and every declared tag
// is reported, and every case of the fixture README is claimed by a row.
func TestExpressFactoryContract(t *testing.T) {
	ids, rows := goTable(t, goDocsPath, "\n### Router factories (T127)\n")
	var want []string
	declared := map[string]string{}
	claimed := map[string]bool{}
	for _, r := range ExpressFactoryContract {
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
		for _, c := range r.Cases {
			claimed[c] = true
		}
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("docs rows %v, code rows %v", ids, want)
	}
	used := map[string]bool{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`efTag\("([^"]+)"\)`)
	for _, e := range entries {
		name := e.Name()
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
	readme, err := os.ReadFile("../../../testdata/fixtures/express-factories/README.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := regexp.MustCompile(`(?m)^- ([FR]\d+) `).FindAllStringSubmatch(string(readme), -1)
	if len(cases) == 0 {
		t.Fatal("no fixture cases in the README")
	}
	for _, c := range cases {
		if !claimed[c[1]] {
			t.Errorf("fixture case %s is claimed by no row", c[1])
		}
	}
}
