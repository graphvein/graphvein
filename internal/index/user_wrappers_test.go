package index_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestUserWrappers checks the user-wrappers fixture (T088, ADR 0097):
// every row of the user-declared wrapper claim contract is reached, the
// declared invocations (options method, default method, re-export, alias,
// namespace) are client calls with the assumption and link where their
// URL and method evaluate, refused and missing declarations give their
// diagnostics, the golden of every client_call with its route edges, and
// a warm replay parses no file. Without the declarations the same source
// gives no declared call at all (row UD-C1).
func TestUserWrappers(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/user-wrappers")); err != nil {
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
	type site struct {
		status, method string
		edges          int
		declared       bool
	}
	got := map[string]site{}
	var projection []map[string]any
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		status, _ := n.Attributes["status"].(string)
		method, _ := n.Attributes["method"].(string)
		_, declared := n.Attributes["declared_wrapper"]
		got[key] = site{status, method, len(edges[n.Identity]), declared}
		projection = append(projection, map[string]any{"identity": n.Identity, "attributes": n.Attributes, "edges": edges[n.Identity]})
		if declared {
			assumes, _ := n.Attributes["assumes"].([]any)
			if len(assumes) == 0 || assumes[len(assumes)-1] != clients.AssumeUserDeclaredWrapper {
				t.Errorf("%s: a declared call ends its assumes with %s: %v", key, clients.AssumeUserDeclaredWrapper, n.Attributes["assumes"])
			}
			for _, e := range edges[n.Identity] {
				list := clients.LinkAssumptions(n.Attributes, e.Target)
				if len(list) == 0 || list[len(list)-1].ID != clients.AssumeUserDeclaredWrapper || !strings.Contains(list[len(list)-1].Text, "web/api.ts") {
					t.Errorf("%s: its link to %s does not carry the declaration: %v", key, e.Target, list)
				}
			}
		}
	}
	sort.Slice(projection, func(i, j int) bool {
		return projection[i]["identity"].(string) < projection[j]["identity"].(string)
	})
	// Declared invocations that evaluate and link, with their method.
	for key, method := range map[string]string{
		"web/calls.ts:11": "GET", "web/calls.ts:12": "POST", "web/calls.ts:13": "DELETE", "web/calls.ts:15": "GET",
		"web/calls.ts:20": "GET", "web/calls.ts:21": "PUT", "web/calls.ts:22": "GET",
		"web/calls.ts:23": "POST", "web/calls.ts:24": "GET", "web/calls.ts:26": "POST",
	} {
		if s := got[key]; !s.declared || s.status != "linked" || s.edges != 1 || s.method != method {
			t.Errorf("%s is a declared %s call that links: %+v", key, method, s)
		}
	}
	// Declared invocations whose URL or method does not evaluate.
	for _, key := range []string{"web/calls.ts:14", "web/calls.ts:16", "web/calls.ts:17", "web/calls.ts:18", "web/calls.ts:19", "web/calls.ts:25", "web/calls.ts:27", "web/calls.ts:28", "web/forward.ts:6"} {
		if s, ok := got[key]; !ok || !s.declared || s.edges != 0 {
			t.Errorf("%s is a declared call without a link: %+v (present %v)", key, s, ok)
		}
	}
	// Refused or unused declarations: no declared call. proven links as
	// the source proves it, without the assumption.
	for _, key := range []string{"web/calls.ts:29", "web/forward.ts:8"} {
		if s, ok := got[key]; ok {
			t.Errorf("%s invokes a function no declaration admits: %+v", key, s)
		}
	}
	// shaped is read from the source (row HP-1), not by its declaration.
	if got := got["web/calls.ts:30"]; got.status != "linked" || got.declared {
		t.Errorf("web/calls.ts:30 gives its path to a function with a pattern: %+v", got)
	}
	// T093: a declared method is read as the fetch method evaluator reads
	// one (rows UD-M3, UD-M4 with CP-1): an exported or escaped object, a
	// pattern name (CP-7) and an object an importer writes (CP-8) are
	// unknown; an unescaped module const is read.
	if s := got["web/t093.ts:7"]; !s.declared || s.status != "linked" || s.edges != 1 || s.method != "PUT" {
		t.Errorf("web/t093.ts:7 reads an unescaped const's method: %+v", s)
	}
	for _, key := range []string{"web/t093.ts:5", "web/t093.ts:10", "web/t093.ts:12", "web/t093.ts:14"} {
		if s, ok := got[key]; !ok || !s.declared || s.status != "dynamic" || s.edges != 0 {
			t.Errorf("%s is a declared call with an unknown method or URL: %+v (present %v)", key, s, ok)
		}
	}
	if s := got["web/calls.ts:31"]; s.declared || s.status != "linked" || s.edges != 1 {
		t.Errorf("proven links without the declaration: %+v", s)
	}
	// The declared functions' own request sites keep their status.
	for _, key := range []string{"web/api.ts:8", "web/api.ts:14", "web/api.ts:20"} {
		if s := got[key]; s.declared || s.status == "wrapper" {
			t.Errorf("%s is the declared function's own request: %+v", key, s)
		}
	}
	var codes []string
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "client_wrapper_") {
			codes = append(codes, d.Code+" "+d.Message)
		}
	}
	sort.Strings(codes)
	wantCodes := map[string]int{clients.WrapperInvalidDiagnostic: 5, clients.WrapperNotFoundDiagnostic: 3, clients.WrapperRefusedDiagnostic: 2, clients.WrapperProvenDiagnostic: 1}
	for code, n := range wantCodes {
		count := 0
		for _, c := range codes {
			if strings.HasPrefix(c, code+" ") {
				count++
			}
		}
		if count != n {
			t.Errorf("%d %s diagnostics, want %d: %v", count, code, n, codes)
		}
	}
	golden.Check(t, "../../testdata/fixtures/user-wrappers.golden.json", map[string]any{"client_calls": projection, "diagnostics": codes})
	second, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 0 || string(first) != string(second) {
		t.Fatalf("cache replay differed: parsed %d", summary.Parsed)
	}

	// Row UD-C1: the same source without declarations.
	if err := os.Remove(filepath.Join(root, "graphvein.yaml")); err != nil {
		t.Fatal(err)
	}
	plain := open(t)
	emit(t, root, plain, options(t))
	without, err := plain.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range without.Nodes {
		if _, declared := n.Attributes["declared_wrapper"]; declared || n.Attributes["library"] == "declared" {
			t.Errorf("%s is a declared call without a declaration", n.Identity)
		}
	}
	for _, row := range clients.UserWrapperRows {
		if tags[row] == 0 && !slices.Contains(userHelperRows, row) {
			t.Errorf("the fixture reaches no %s branch", row)
		}
	}
	for row := range tags {
		if !slices.Contains(clients.UserWrapperRows, row) {
			t.Errorf("a branch reports %s, which is not a user-declared wrapper row", row)
		}
	}
}
