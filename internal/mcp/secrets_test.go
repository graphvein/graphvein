package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/secretmask/planted"
	"github.com/graphvein/graphvein/internal/store"
)

// TestNoCredentialInAnyTool asks every tool about every node of the planted
// repository (ADR 0122). The source tool shows a file's own lines, and so do
// the text matches of an answer without a match (MC-54): they may hold what
// the source view shows, the literals no rule finds.
func TestNoCredentialInAnyTool(t *testing.T) {
	root := t.TempDir()
	values := planted.Write(t, "../../testdata/fixtures/secrets-in-code", root, true)
	backends(t, func(t *testing.T, w, ro store.Store) {
		indexRepository(t, root, w, "fixture")
		indexRepository(t, root, w, "fixture")
		dump, err := w.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		s := startSession(t, Options{Store: ro, Repository: "fixture", Root: root, Version: "test"})
		s.initialize()
		answered, said := 0, 0
		ask := func(tool string, args map[string]any) {
			t.Helper()
			res := s.call("tools/call", map[string]any{"name": tool, "arguments": args})
			if res["isError"] != true && res["error"] == nil {
				answered++
			}
			data, err := json.Marshal(res)
			if err != nil {
				t.Fatal(err)
			}
			if tool == "source" && strings.Count(string(data), "Graphvein hides passwords and tokens") > 0 {
				said++
			}
			found := values.Find(data)
			sort.Strings(found)
			structured, _ := res["structuredContent"].(map[string]any)
			summary, _ := structured["summary"].(map[string]any)
			if tool == "source" || tool == "search_text" || summary["text_matches"] != nil {
				found = slices.DeleteFunc(found, func(l string) bool { return planted.ShownInSource[l] })
			}
			if len(found) > 0 {
				t.Errorf("%s %v holds %v", tool, args, found)
			}
		}
		for _, tl := range tools {
			ask(tl.name, map[string]any{})
			for _, args := range []map[string]any{{"limit": 500}, {"limit": 500, "scope": "all"}, {"limit": 500, "scope": "all", "detail": "full"}, {"limit": 500, "detail": "full"}, {"term": "https", "limit": 500}, {"term": "users"},
				{"transport": "cli"}, {"transport": "cli", "tier": "inferred"}, {"transport": "mcp"}, {"transport": "mcp", "tier": "inferred"}, {"target": "users"}, {"target": "accounts"}, {"target": "GET /api/items"},
				{"kind": "passwords", "tests": true, "limit": 500, "detail": "full"}, {"kind": "ports", "limit": 500, "detail": "full"}, {"kind": "login_checks", "state": "all", "limit": 500, "detail": "full"}} {
				ask(tl.name, args)
			}
		}
		for _, n := range dump.Nodes {
			if n.Kind == "external" {
				continue
			}
			ask("find", map[string]any{"term": n.Identity})
			for _, tool := range []string{"endpoint", "callers", "impact", "chain", "table"} {
				ask(tool, map[string]any{"target": n.Identity})
			}
			if n.Kind == "client_call" {
				ask("source", map[string]any{"target": n.Identity, "context": 0})
			}
		}
		if said == 0 {
			t.Error("no answer of the source tool says that Graphvein hides passwords")
		}
		// Every line of every file, page by page (row MC-53).
		for cursor := ""; ; {
			ask("search_text", map[string]any{"text": ".", "regexp": true, "scope": "all", "context": 2, "limit": 500, "cursor": cursor})
			env := callEnvelope(t, s, "search_text", map[string]any{"text": ".", "regexp": true, "scope": "all", "limit": 500, "cursor": cursor})
			next, _ := env["page"].(map[string]any)["next_cursor"].(string)
			if next == "" {
				break
			}
			cursor = next
		}
		// A search for a credential, for a part of one and for one or its
		// mask answers as a search for a text that is nowhere does.
		lines := func(text string, regexp bool) string {
			env := callEnvelope(t, s, "search_text", map[string]any{"text": text, "regexp": regexp, "scope": "all"})
			return fmt.Sprint(env["summary"].(map[string]any)["matching_lines"])
		}
		for label, value := range values.Secret {
			if planted.ShownInSource[label] {
				continue
			}
			if n := lines(value, false); n != "0" {
				t.Errorf("a search for %s finds %s lines", label, n)
			}
			if n := lines(value[:8]+".*", true); n != "0" {
				t.Errorf("a search for the start of %s finds %s lines", label, n)
			}
			right, wrong := lines(`[*]{8}|`+value, true), lines(`[*]{8}|nowhere-in-this-repository`, true)
			if right != wrong {
				t.Errorf("a search for %s or its mask finds %s lines, for a wrong guess %s", label, right, wrong)
			}
		}
		if answered < 200 {
			t.Errorf("%d answers", answered)
		}
	})
}
