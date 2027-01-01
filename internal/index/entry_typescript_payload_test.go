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

// TestTSEntryPayloadVersionCache checks that a cached TypeScript file
// whose entry payload has another version (an index written by an
// earlier binary of the same extractor version) is a cache miss: the
// file is parsed again and the fresh payload carries the entry syntax
// the old one lacked. An unchanged cache is reused.
func TestTSEntryPayloadVersionCache(t *testing.T) {
	root := t.TempDir()
	source := "import { Command } from 'commander';\n\nconst program = new Command();\nprogram.command('serve').action(() => {});\nprogram.parse();\n"
	if err := os.WriteFile(filepath.Join(root, "cli.ts"), []byte(source), 0o644); err != nil {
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
		if f.Path == "cli.ts" {
			hash = f.ContentHash
		}
	}
	version := fmt.Sprintf("%s/max=%d", index.Version, 2<<20)
	data, err := s.FactCache(context.Background(), "fixture", "cli.ts", hash, version)
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
	var cached map[string]json.RawMessage
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	var ts facts.TypeScriptFacts
	if err := json.Unmarshal(unmarked(cached["TypeScript"]), &ts); err != nil {
		t.Fatal(err)
	}
	var entry facts.TSEntry
	payloadRow(t, s, "cli.ts", hash, version, &entry)
	if ts.EntryVersion != facts.TSEntryVersion || entry.Gate != facts.TSGateImport {
		t.Fatalf("the cached payload holds no entry syntax: %+v %+v", ts, entry)
	}
	ts.EntryVersion, ts.Entry = facts.TSEntryVersion-1, nil
	if cached["TypeScript"], err = json.Marshal(ts); err != nil {
		t.Fatal(err)
	}
	old, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFactCache(context.Background(), "fixture", "cli.ts", hash, version, old); err != nil {
		t.Fatal(err)
	}
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 1 || summary.Reused != 0 {
		t.Fatalf("a payload of version %d was replayed (%+v)", facts.TSEntryVersion-1, summary)
	}
	data, err = s.FactCache(context.Background(), "fixture", "cli.ts", hash, version)
	if err != nil {
		t.Fatal(err)
	}
	cached = nil
	ts = facts.TypeScriptFacts{}
	if json.Unmarshal(data, &cached) != nil || json.Unmarshal(unmarked(cached["TypeScript"]), &ts) != nil || ts.EntryVersion != facts.TSEntryVersion || !bytes.Contains(cached["TypeScript"], []byte(`"Entry":true`)) {
		t.Fatalf("the re-extracted payload holds no entry syntax: %+v", ts)
	}
}
