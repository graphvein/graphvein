// Package entrytest holds the contract-test helpers every entry point
// family shares (T104 EF): reading a public table's row ids, checking a
// code table against it, and collecting the rows a linking run tagged.
package entrytest

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// RepoRoot is the repository root, found from this file's location so a
// test in any package can read the public tables.
func RepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller information")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

// rowID is a table row id: letters, a dash, then digits or D (EF-1,
// ECB-K1, EMC-D).
var rowID = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[A-Z]*[0-9]*[A-Z]?[0-9]*$`)

// SectionRows returns the first-cell ids of the table rows under heading
// (a whole heading line such as "### Index rows") in document order, up
// to the next heading of the same or a higher level. The header and
// separator lines are skipped.
func SectionRows(t *testing.T, path, heading string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	level := strings.Index(heading, " ")
	if level < 1 || strings.Trim(heading[:level], "#") != "" {
		t.Fatalf("%q is not a heading line", heading)
	}
	var ids []string
	in, found := false, false
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			l := strings.Index(line, " ")
			switch {
			case line == heading:
				in, found = true, true
				continue
			case in && l > 0 && l <= level:
				in = false
			}
		}
		if !in || !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}
		id := strings.TrimSpace(cells[1])
		if rowID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	if !found {
		t.Fatalf("%s: no heading %q", path, heading)
	}
	return ids
}

// CheckTable checks a code table against its document: the same ids in
// the same order, no repeats, and a default row (an id ending in "-D")
// last. A table without a Doc is a stub and must have no rows.
func CheckTable(t *testing.T, table entry.Table) {
	t.Helper()
	if table.Doc == "" {
		if len(table.Rows) != 0 {
			t.Errorf("table %s has rows but no document", table.Name)
		}
		return
	}
	doc := SectionRows(t, filepath.Join(RepoRoot(t), filepath.FromSlash(table.Doc)), table.Section)
	if !reflect.DeepEqual(doc, table.Rows) {
		t.Errorf("table %s: document %s rows %v, code rows %v", table.Name, table.Doc, doc, table.Rows)
	}
	seen := map[string]bool{}
	for _, id := range table.Rows {
		if seen[id] {
			t.Errorf("table %s: row %s twice", table.Name, id)
		}
		seen[id] = true
	}
	if n := len(table.Rows); n == 0 || !strings.HasSuffix(table.Rows[n-1], "-D") {
		t.Errorf("table %s: the default row is not last: %v", table.Name, table.Rows)
	}
}

// Collect runs fn with the entry tag hook installed and returns how often
// each row was tagged. Not for parallel tests.
func Collect(t *testing.T, fn func()) map[string]int {
	t.Helper()
	tagged := map[string]int{}
	entry.SetTagHook(func(row string) { tagged[row]++ })
	defer entry.SetTagHook(nil)
	fn()
	return tagged
}

// CheckCovered reports every row of table that tagged does not hold,
// except those in exempt (rows no fixture can reach, each with its
// reason in the caller), and every tagged row of the table's prefixes
// that the table does not list.
func CheckCovered(t *testing.T, table entry.Table, tagged map[string]int, exempt map[string]string) {
	t.Helper()
	listed := map[string]bool{}
	prefixes := map[string]bool{}
	for _, id := range table.Rows {
		listed[id] = true
		prefixes[id[:strings.Index(id, "-")+1]] = true
		if _, ok := exempt[id]; !ok && tagged[id] == 0 {
			t.Errorf("table %s: row %s is never tagged", table.Name, id)
		}
	}
	for id := range tagged {
		if i := strings.Index(id, "-"); i >= 0 && prefixes[id[:i+1]] && !listed[id] {
			t.Errorf("table %s: tagged row %s is not in the table", table.Name, id)
		}
	}
}
