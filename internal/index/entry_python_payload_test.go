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
	data, err := s.FactCache(context.Background(), "fixture", "cli.py", hash, version)
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
	var cached map[string]json.RawMessage
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	var py facts.PythonFacts
	if err := json.Unmarshal(cached["Python"], &py); err != nil {
		t.Fatal(err)
	}
	if py.EntryVersion != facts.PyEntryVersion || py.Entry == nil || py.Entry.Gate != facts.PyGateImport {
		t.Fatalf("the cached payload holds no entry syntax: %+v", py)
	}
	py.EntryVersion, py.Entry = facts.PyEntryVersion-1, nil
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
	data, err = s.FactCache(context.Background(), "fixture", "cli.py", hash, version)
	if err != nil {
		t.Fatal(err)
	}
	cached = nil
	py = facts.PythonFacts{}
	if json.Unmarshal(data, &cached) != nil || json.Unmarshal(cached["Python"], &py) != nil || py.EntryVersion != facts.PyEntryVersion || py.Entry == nil {
		t.Fatalf("the re-extracted payload holds no entry syntax: %+v", py)
	}
}
