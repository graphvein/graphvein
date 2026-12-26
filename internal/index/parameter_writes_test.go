package index_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// TestParameterWrites checks the parameter-writes fixture (T082): every row
// of the parameter-write claim contract is reached, each caller of a
// wrapper links only when the wrapper forwards its parameters unchanged
// (independent of the golden), the golden of every client_call and ipc_call
// with its route or command edges, and a warm replay parses no file.
func TestParameterWrites(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/parameter-writes")); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	tags := map[string]int{}
	typescript.SetParameterWriteTagHook(func(row string) {
		mu.Lock()
		tags[row]++
		mu.Unlock()
	})
	s, opt := open(t), options(t)
	first, _, _ := emit(t, root, s, opt)
	typescript.SetParameterWriteTagHook(nil)
	for _, row := range typescript.ParameterWriteRows {
		if tags[row] == 0 {
			t.Errorf("the fixture reaches no %s branch", row)
		}
	}
	for row := range tags {
		if !slices.Contains(typescript.ParameterWriteRows, row) {
			t.Errorf("a branch reports %s, which is not a parameter-write row", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" || e.Kind == "invokes_command" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	type site struct {
		status string
		edges  int
	}
	got := map[string]site{}
	var projection []map[string]any
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" && n.Kind != "ipc_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		status, _ := n.Attributes["status"].(string)
		got[key] = site{status, len(edges[n.Identity])}
		projection = append(projection, map[string]any{"identity": n.Identity, "attributes": n.Attributes, "edges": edges[n.Identity]})
	}
	sort.Slice(projection, func(i, j int) bool {
		return projection[i]["identity"].(string) < projection[j]["identity"].(string)
	})
	// Wrappers: the inner site is status wrapper and the invocation links.
	for _, key := range []string{"wrappers.ts:8", "wrappers.ts:11", "sloppy.js:7", "web/ipc.ts:3", "web/ipc.ts:5"} {
		if got[key].status != "wrapper" {
			t.Errorf("%s is a wrapper: %+v", key, got[key])
		}
	}
	// (A script's top-level functions are global, so the callers in
	// sloppy.js resolve to no callable and never link; their wrappers are
	// checked by the inner site's status alone.)
	for _, key := range []string{"calls.ts:2", "calls.ts:3", "web/ipc.ts:6", "web/ipc.ts:8"} {
		if got[key].status != "linked" || got[key].edges != 1 {
			t.Errorf("%s invokes a wrapper and links: %+v", key, got[key])
		}
	}
	// Written parameters: no wrapper, and no wrapper-derived invocation.
	notWrappers := []string{"web/ipc.ts:4", "recovered.ts:2"}
	for _, line := range []int{13, 15, 17, 18, 20, 21, 22, 23, 25, 26, 28} {
		notWrappers = append(notWrappers, fmt.Sprintf("wrappers.ts:%d", line))
	}
	for _, line := range []int{2, 3, 4, 5, 6, 8, 9, 10, 11} {
		notWrappers = append(notWrappers, fmt.Sprintf("sloppy.js:%d", line))
	}
	for _, key := range notWrappers {
		if s, ok := got[key]; !ok || s.status == "wrapper" {
			t.Errorf("%s writes a parameter and is no wrapper: %+v (present %v)", key, s, ok)
		}
	}
	invocations := []string{"recovered.ts:3", "web/ipc.ts:7"}
	for line := 4; line <= 14; line++ {
		invocations = append(invocations, fmt.Sprintf("calls.ts:%d", line))
	}
	for _, key := range invocations {
		if s, ok := got[key]; ok {
			t.Errorf("%s invokes a callable that writes its parameter: %+v", key, s)
		}
	}
	// A written method or options parameter leaves the path readable (row
	// HP-1): a call without a method.
	for _, key := range []string{"calls.ts:15", "calls.ts:16"} {
		if s := got[key]; s.status != "dynamic" || s.edges != 0 {
			t.Errorf("%s gives a path to a function that writes its method: %+v", key, s)
		}
	}
	golden.Check(t, "../../testdata/fixtures/parameter-writes.golden.json", projection)
	second, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 0 || string(first) != string(second) {
		t.Fatalf("cache replay differed: parsed %d", summary.Parsed)
	}
}
