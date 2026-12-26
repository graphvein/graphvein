package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
)

// TestPyEntryPayloadVersionCache checks that a cached Python file
// whose entry payload has another version (an index written by an
// earlier binary of the same extractor version) is a cache miss: the
// file is parsed again and the fresh payload carries the entry syntax
// the old one lacked. An unchanged cache is reused.
func TestPyEntryPayloadVersionCache(t *testing.T) {
	root := t.TempDir()
	source := "import click\n\n\n@click.group()\ndef cli():\n    pass\n\n\ncli()\n"
	if err := os.WriteFile(filepath.Join(root, "cli.py"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 1 {
		t.Fatalf("first run parsed %d files", summary.Parsed)
	}
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 0 || summary.Reused != 1 {
		t.Fatalf("an unchanged cache was not reused (%+v)", summary)
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	hash := ""
	for _, f := range snapshot.Files {
		if f.Path == "cli.py" {
			hash = f.ContentHash
		}
	}
	version := fmt.Sprintf("%s/max=%d", index.Version, 2<<20)
	// The file's row gives the payload's version and says that the payload
	// has a row of its own (ADR 0006 Revision 3).
	stored := func() (row, python map[string]json.RawMessage, payload facts.PyEntry) {
		t.Helper()
		for path, into := range map[string]any{"cli.py": &row, store.EntryCachePath("cli.py"): &payload} {
			data, err := s.FactCache(context.Background(), "fixture", path, hash, version)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, into); err != nil {
				t.Fatalf("the row %s: %v", path, err)
			}
		}
		if err := json.Unmarshal(row["Python"], &python); err != nil {
			t.Fatal(err)
		}
		if string(python["EntryVersion"]) != fmt.Sprint(facts.PyEntryVersion) || string(python["Entry"]) != "true" || payload.Gate != facts.PyGateImport {
			t.Fatalf("the cached payload holds no entry syntax: version %s, entry %s, %+v", python["EntryVersion"], python["Entry"], payload)
		}
		return row, python, payload
	}
	cached, py, _ := stored()
	py["EntryVersion"] = json.RawMessage(fmt.Sprint(facts.PyEntryVersion - 1))
	delete(py, "Entry")
	if cached["Python"], err = json.Marshal(py); err != nil {
		t.Fatal(err)
	}
	old, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFactCache(context.Background(), "fixture", "cli.py", hash, version, old); err != nil {
		t.Fatal(err)
	}
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 1 || summary.Reused != 0 {
		t.Fatalf("a payload of version %d was replayed (%+v)", facts.PyEntryVersion-1, summary)
	}
	stored()
}
