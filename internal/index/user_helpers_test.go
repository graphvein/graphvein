package index_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
)

// userHelperRows are the rows of the user-declared wrapper contract that the
// fixture user-helpers reaches; the others are user-wrappers'.
var userHelperRows = []string{"UD-I5", "UD-P1", "UD-P2", "UD-E1", "UD-E2"}

// TestUserHelpers checks the declarations of ADR 0136: a text in front of the
// path, a property the function unpacks in its parameter list, a component by
// its attribute, a default export and a hook around a library.
func TestUserHelpers(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/user-helpers")); err != nil {
		t.Fatal(err)
	}
	tags := map[string]int{}
	clients.SetUserWrapperTagHook(func(row string) { tags[row]++ })
	defer clients.SetUserWrapperTagHook(nil)
	s, opt := open(t), options(t)
	first, _, _ := emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	got := map[int]string{}
	var projection []map[string]any
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		projection = append(projection, map[string]any{"identity": n.Identity, "attributes": n.Attributes, "edges": edges[n.Identity]})
		if n.File != "web/calls.tsx" {
			continue
		}
		var to []string
		for _, e := range edges[n.Identity] {
			_, name, _ := strings.Cut(e.Target, "#")
			to = append(to, fmt.Sprintf("%s %.1f", name, e.Confidence))
			list := clients.LinkAssumptions(n.Attributes, e.Target)
			if len(list) == 0 || list[len(list)-1].ID != clients.AssumeUserDeclaredWrapper {
				t.Errorf("%s: its link to %s does not carry the declaration: %v", n.Name, e.Target, list)
			}
		}
		sort.Strings(to)
		method, _ := n.Attributes["method"].(string)
		got[n.Span.StartLine] = strings.TrimSpace(fmt.Sprintf("%v %s: %s", n.Attributes["status"], method, strings.Join(to, ", ")))
	}
	sort.Slice(projection, func(i, j int) bool {
		return projection[i]["identity"].(string) < projection[j]["identity"].(string)
	})
	var codes []string
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "client_wrapper_") {
			codes = append(codes, d.Code+" "+d.Message)
		}
	}
	sort.Strings(codes)
	golden.Check(t, "../../testdata/fixtures/user-helpers.golden.json", map[string]any{"client_calls": projection, "diagnostics": codes})
	const items, item, name = "GET%20%2Ft163%2Fapi%2Fitems", "%20%2Ft163%2Fapi%2Fitems%2F%3Aid 0.9", "POST%20%2Ft163%2Fapi%2Fsettings%2Fname 0.9"
	want := map[int]string{
		11: "linked GET: " + items + " 0.9",
		12: "linked GET: GET" + item,
		13: "linked GET: " + items + " 0.9",
		14: "linked GET: " + items + " 0.9",
		// An object that a call is handed may be changed there, a spread
		// that is not read may replace the path.
		15: "dynamic GET:", 16: "dynamic GET:",
		// No written path to put behind the text: a name, a base address, a
		// whole address, a path that holds the text already, no path.
		17: "dynamic GET:", 18: "dynamic GET:", 19: "dynamic GET:", 20: "dynamic GET:", 21: "dynamic GET:", 22: "dynamic GET:",
		23: "linked GET: " + items + " 0.9",
		24: "linked POST: POST%20%2Ft163%2Fapi%2Fitems 0.9",
		25: "linked DELETE: DELETE" + item,
		26: "dynamic :",
		27: "linked GET: GET%20%2Ft163%2Fapi%2Fpages 0.9",
		28: "linked GET: " + items + " 0.9, GET%20%2Ft163%2Fapi%2Fpages 0.9",
		29: "linked GET: GET%20%2Ft163%2Fopen%2Fstatus 0.9",
		// 35 and 36 give the component no path: no request.
		34: "linked POST: " + name,
		37: "dynamic POST:",
		38: "linked PUT: PUT%20%2Ft163%2Fapi%2Fsettings%2Fopen 0.9",
		39: "linked POST: " + name,
		45: "linked GET: " + items + " 0.9",
		// The value a caller gives for the last part is tried too (row CP-12).
		47: "linked GET: GET" + item,
	}
	for line, text := range want {
		if got[line] != text {
			t.Errorf("web/calls.tsx:%d is %q, want %q", line, got[line], text)
		}
	}
	for line, text := range got {
		if _, listed := want[line]; !listed {
			t.Errorf("web/calls.tsx:%d is %q, which the test does not expect", line, text)
		}
	}
	second, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 0 || string(first) != string(second) {
		t.Fatalf("cache replay differed: parsed %d", summary.Parsed)
	}
	for _, row := range userHelperRows {
		if tags[row] == 0 {
			t.Errorf("the fixture reaches no %s branch", row)
		}
	}
	for row := range tags {
		if !slices.Contains(clients.UserWrapperRows, row) {
			t.Errorf("a branch reports %s, which is no row", row)
		}
	}
	wantCodes := map[string]int{clients.WrapperInvalidDiagnostic: 2, clients.WrapperNotFoundDiagnostic: 1, clients.WrapperRefusedDiagnostic: 3}
	for code, n := range wantCodes {
		if count := len(slices.DeleteFunc(slices.Clone(codes), func(c string) bool { return !strings.HasPrefix(c, code+" ") })); count != n {
			t.Errorf("%d %s diagnostics, want %d: %v", count, code, n, codes)
		}
	}
}
