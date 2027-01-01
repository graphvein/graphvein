package index_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// notAnswered are the paths that Express does not answer, by program.
var notAnswered = map[string]struct {
	why   string
	paths []string
}{
	"catchall-in-body": {"a middleware of the body answers every request first", []string{"/x", "/y"}},
	"cond-return":      {"make(k) returns one of two apps, and the other is served nowhere; parameters are not followed", []string{"/a"}},
	"disabled":         {"the routes stand under an if on the environment", []string{"/a/x", "/c/b"}},
	"early":            {"the route stands under an if on a parameter: its path is conditional", []string{"/n/b"}},
	"inline-req":       {"the app that mounts it is never served", []string{"/lost/x"}},
	"param-cb":         {"Express was asked for fixed paths only", []string{"/a/u/{id}"}},
	"testonly":         {"only a test mounts it: the path is marked as one of a test", []string{"/wrong/h"}},
}

// TestExpressFactoryPrograms compares the routes of small programs with router
// and app factories with what Express 4.21.1 and 5.1.0 answer
// (answers.json, the same for both). A path that Express does not
// answer is wrong; one that it answers and no route names is kept in the golden
// file.
func TestExpressFactoryPrograms(t *testing.T) {
	expressPrograms(t, "../../testdata/fixtures/express-factory-programs")
}

// TestExpressModuleBodies does the same for modules that write their exports in a
// function that runs at once (row CJ-E7). No path is wrong, and callers/ has the
// calls through such exports.
func TestExpressModuleBodies(t *testing.T) {
	snapshot := expressPrograms(t, "../../testdata/fixtures/express-module-bodies")
	var got []string
	for _, e := range snapshot.Edges {
		if e.Kind == "calls" && strings.Contains(e.Source, ":callers/") {
			got = append(got, strings.ReplaceAll(e.Source+" -> "+e.Target, "callers/", ""))
		}
	}
	slices.Sort(got)
	want := []string{
		"file:helpers.js#callers%2Fhelpers.js -> function:helpers.js#two",
		"function:helpers.js#one -> function:o.js#x",
		"function:helpers.js#two -> function:helpers.js#one",
		"function:m.js#go -> function:helpers.js#one",
		"function:m.js#go -> function:helpers.js#two",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
}

func expressPrograms(t *testing.T, fixture string) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	var answers map[string][]string
	data, err := os.ReadFile(fixture + "/answers.json")
	if err == nil {
		err = json.Unmarshal(data, &answers)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	said := map[string][]string{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" || n.Attributes["method"] != "GET" {
			continue
		}
		program, _, _ := strings.Cut(n.File, "/")
		for _, p := range n.Attributes["paths"].([]any) {
			said[program] = append(said[program], p.(map[string]any)["template"].(string))
		}
	}
	unread := map[string][]string{}
	for program, answered := range answers {
		var wrong []string
		for _, p := range said[program] {
			if !slices.Contains(answered, p) && !slices.Contains(wrong, p) {
				wrong = append(wrong, p)
			}
		}
		for _, p := range answered {
			if !slices.Contains(said[program], p) {
				unread[program] = append(unread[program], p)
			}
		}
		slices.Sort(wrong)
		if want := notAnswered[program]; !reflect.DeepEqual(wrong, want.paths) {
			t.Errorf("%s: Express does not answer %q; expected of %q (%s)", program, wrong, want.paths, want.why)
		}
	}
	golden.Check(t, fixture+".golden.json", unread)
	return snapshot
}
