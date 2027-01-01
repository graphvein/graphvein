package mcp

import (
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/scan/scantest"
	"github.com/graphvein/graphvein/internal/store"
)

// TestUnresolvedLeftOutFolders checks row MC-59: unresolved names the
// folders with source code left out because of their name, narrowed by a
// file filter, the copied repositories apart, and nothing about agent folders.
func TestUnresolvedLeftOutFolders(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := scantest.Checkout(t, "../../testdata/fixtures/left-out-folders")
		indexRepository(t, root, w, "left")
		c := startSession(t, Options{Root: root, Repository: "left", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		unknown := func(kind string, args map[string]any) map[string]any {
			t.Helper()
			for _, u := range callEnvelope(t, c, "unresolved", args)["unknowns"].([]any) {
				if m, _ := u.(map[string]any); m["kind"] == kind {
					return m
				}
			}
			return nil
		}
		note := func(args map[string]any) map[string]any { return unknown("folders_left_out", args) }
		if m := unknown("repositories_left_out", map[string]any{}); m == nil || m["text"] != "Copies of 2 other repositories in .repos were left out (6 files)." {
			t.Errorf("copies %v", m)
		}
		if m := unknown("repositories_left_out", map[string]any{"file": "static/"}); m != nil {
			t.Errorf("copies in static/: %v", m)
		}
		m := note(map[string]any{})
		if m == nil || m["text"] != "3 folders with source code were left out because of their names. Calls and routes in them are not on the map." {
			t.Fatalf("note %v", m)
		}
		data, _ := m["data"].(map[string]any)
		folders, _ := data["folders"].([]any)
		first, _ := folders[0].(map[string]any)
		if len(folders) != 3 || first["path"] != "build" || first["include"] != "!/build/" || first["reason"] != "beside_package_file" {
			t.Errorf("folders %v", folders)
		}
		data, _ = note(map[string]any{"file": "static/"})["data"].(map[string]any)
		if list, _ := data["folders"].([]any); len(list) != 1 {
			t.Errorf("folders in static/: %v", data)
		}
		if m := note(map[string]any{"file": "server/main.js"}); m != nil {
			t.Errorf("a file no folder is near: %v", m)
		}
	})
}

// TestUnresolvedCauses checks row MC-61: unresolved says by cause what could
// not be read, and lists everything behind one cause.
func TestUnresolvedCauses(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := scantest.Checkout(t, "../../testdata/fixtures/left-out-folders")
		indexRepository(t, root, w, "left")
		c := startSession(t, Options{Root: root, Repository: "left", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		summary, _ := callEnvelope(t, c, "unresolved", map[string]any{})["summary"].(map[string]any)
		notRead, _ := summary["not_read"].(map[string]any)
		causes, _ := notRead["causes"].([]any)
		var texts []string
		for _, x := range causes {
			m, _ := x.(map[string]any)
			texts = append(texts, m["cause"].(string)+": "+m["text"].(string))
		}
		if !slices.Contains(texts, "left_out_folders: 3 folders were left out because of their names. Calls and routes in them are not on the map.") {
			t.Fatalf("causes %q", texts)
		}
		if summary, _ := callEnvelope(t, c, "unresolved", map[string]any{"file": "static/"})["summary"].(map[string]any); summary["not_read"] != nil {
			t.Error("a filtered answer repeats the causes")
		}

		answer := callEnvelope(t, c, "unresolved", map[string]any{"cause": "left_out_folders"})
		list, _ := answer["results"].([]any)
		first, _ := list[0].(map[string]any)
		if len(list) != 3 || first["code"] != "build" || first["include"] != "!/build/" || first["mark"] != "beside_package_file" {
			t.Errorf("folders %v", list)
		}
		if summary, _ := answer["summary"].(map[string]any); summary["questions"] == nil || summary["count"] == nil {
			t.Errorf("summary %v", summary)
		}
		if res := c.call("tools/call", map[string]any{"name": "unresolved", "arguments": map[string]any{"cause": "nothing"}}); res["isError"] != true {
			t.Error("a cause that is not there is answered")
		}
	})
}
