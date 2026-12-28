package index_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const returnedFixture = "../../testdata/fixtures/client-returned-functions"

// returnedRoutes is the route each caller of the client-returned-functions
// fixture reaches, by its name in calls.ts; "" for a caller that is no call.
var returnedRoutes = map[string]string{
	"outerGet": "", "outerFrom": "", "outerUnder": "", "outerSame": "", "outerOpen": "", "outerBelow": "", "outerMethod": "", "outerField": "",

	"bothGet":     "GET /items",
	"bothFrom":    "GET /api/items",
	"bothUnder":   "GET /api/items/:id",
	"bothSend":    "POST /api/items",
	"bothSame":    "GET /items",
	"bothOpen":    "GET /api/items",
	"bothPosting": "POST /api/items",
	"bothMethod":  "GET /api/items",
	"bothNoted":   "GET /api/items",

	"thunk":    "GET /api/items",
	"thunkRun": "GET /api/items",

	"bothBuild": "", "keptCall": "", "deepCall": "", "deepOuter": "", "waitsCall": "", "eitherCall": "", "writtenCall": "", "spreadCall": "",
}

// TestReturnedFunctionContract keeps clients.ReturnedFunctionRows and the
// table in docs/extract/clients.md 1:1 and checks the callers and the requests
// of the fixture, and that every row's branch reports.
func TestReturnedFunctionContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	var docs []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| RF-") {
			docs = append(docs, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(docs, clients.ReturnedFunctionRows) {
		t.Errorf("docs rows %v, code rows %v", docs, clients.ReturnedFunctionRows)
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(returnedFixture)); err != nil {
		t.Fatal(err)
	}
	tags := map[string]int{}
	clients.SetReturnedFunctionTagHook(func(row string) { tags[row]++ })
	defer clients.SetReturnedFunctionTagHook(nil)
	snapshot, _ := pageIndexedAt(t, root)
	golden.Check(t, returnedFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	for _, row := range clients.ReturnedFunctionRows {
		if tags[row] == 0 {
			t.Errorf("row %s never reported", row)
		}
	}

	nodes, edges := pageCalls(snapshot)
	source, err := os.ReadFile(returnedFixture + "/web/src/calls.ts")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for i, line := range strings.Split(string(source), "\n") {
		key := "web/src/calls.ts:" + strconv.Itoa(i+1)
		name, _, _ := strings.Cut(strings.TrimPrefix(line, "export const "), " ")
		want, listed := returnedRoutes[name]
		n, called := nodes[key]
		if !strings.HasPrefix(line, "export const ") || !listed {
			if called {
				t.Errorf("%s: a call no caller expects: %s", key, n.Name)
			}
			continue
		}
		seen++
		var got []string
		for _, e := range edges[key] {
			got = append(got, routeOf(e.Target))
		}
		if called != (want != "") || want != "" && !slices.Equal(got, []string{want}) {
			t.Errorf("%s: call %v, links %v, want %q", name, called, got, want)
		}
	}
	if seen != len(returnedRoutes) {
		t.Errorf("%d callers in the fixture, %d expected", seen, len(returnedRoutes))
	}

	// A request whose callers are all read is the function's; every other
	// one stays a call that is not read (row RF-3).
	var read []string
	for _, n := range snapshot.Nodes {
		if n.Kind == "client_call" && n.Attributes["status"] == "wrapper" {
			owner, _, _ := strings.Cut(n.QualifiedName, " ")
			read = append(read, owner)
		}
	}
	slices.Sort(read)
	if len(read) != 5 {
		t.Errorf("%d requests whose callers are all read, want 5: %v", len(read), read)
	}
}
