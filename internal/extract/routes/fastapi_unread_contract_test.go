package routes

import (
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestFastAPIUnreadContract checks the fastapi-registrations-read table
// (docs/extract/routes.md, T127) and the code table list the same rows in
// order, every form is named in its row, and every tag the code reports
// through fpTag is declared by exactly one row and every declared tag is
// reported.
func TestFastAPIUnreadContract(t *testing.T) {
	ids, rows := goTable(t, goDocsPath, "\n### Registrations inside functions and websocket routes (T127)\n")
	var want []string
	declared := map[string]string{}
	for _, r := range FastAPIUnreadContract {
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
			declared[tag] = r.ID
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
	call := regexp.MustCompile(`fpTag\("([^"]+)"\)`)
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
	if len(unknown) > 0 || len(unused) > 0 {
		t.Errorf("undeclared tags %v, unreported tags %v", unknown, unused)
	}
}
