package index_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestRsEntryPayloadVersionCache checks that a cached Rust file
// whose entry payload has another version (an index written by an
// earlier binary of the same extractor version) is a cache miss: the
// file is parsed again and the fresh payload carries the entry syntax
// the old one lacked. An unchanged cache is reused.
func TestRsEntryPayloadVersionCache(t *testing.T) {
	root := t.TempDir()
	source := "use clap::Parser;\n\n#[derive(Parser)]\nstruct Cli {}\n\nfn main() {\n    let _ = Cli::parse();\n}\n"
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "main.rs"), []byte(source), 0o644); err != nil {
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
		if f.Path == "src/main.rs" {
			hash = f.ContentHash
		}
	}
	version := fmt.Sprintf("%s/max=%d", index.Version, 2<<20)
	data, err := s.FactCache(context.Background(), "fixture", "src/main.rs", hash, version)
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
	var cached map[string]json.RawMessage
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	var rf facts.RustFacts
	if err := json.Unmarshal(unmarked(cached["Rust"]), &rf); err != nil {
		t.Fatal(err)
	}
	var entry facts.RsEntry
	payloadRow(t, s, "src/main.rs", hash, version, &entry)
	if rf.EntryVersion != facts.RsEntryVersion || entry.Gate != facts.RsGateLibrary {
		t.Fatalf("the cached payload holds no entry syntax: %+v %+v", rf, entry)
	}
	rf.EntryVersion, rf.Entry = facts.RsEntryVersion-1, nil
	if cached["Rust"], err = json.Marshal(rf); err != nil {
		t.Fatal(err)
	}
	old, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFactCache(context.Background(), "fixture", "src/main.rs", hash, version, old); err != nil {
		t.Fatal(err)
	}
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 1 || summary.Reused != 0 {
		t.Fatalf("a payload of version %d was replayed (%+v)", facts.RsEntryVersion-1, summary)
	}
	data, err = s.FactCache(context.Background(), "fixture", "src/main.rs", hash, version)
	if err != nil {
		t.Fatal(err)
	}
	cached = nil
	rf = facts.RustFacts{}
	if json.Unmarshal(data, &cached) != nil || json.Unmarshal(unmarked(cached["Rust"]), &rf) != nil || rf.EntryVersion != facts.RsEntryVersion || !bytes.Contains(cached["Rust"], []byte(`"Entry":true`)) {
		t.Fatalf("the re-extracted payload holds no entry syntax: %+v", rf)
	}
}
