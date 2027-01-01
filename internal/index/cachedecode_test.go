package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestDecodeCachedLeavesEntryPayload checks that a replayed entry's
// entry point payload is left out of the decoded facts and marked, and
// that every other field decodes as a plain decode does.
func TestDecodeCachedLeavesEntryPayload(t *testing.T) {
	root := t.TempDir()
	source := "import { Command } from 'commander';\nconst program = new Command();\nprogram.command('serve').action(() => {});\nprogram.parse();\n"
	if err := os.WriteFile(filepath.Join(root, "cli.ts"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	opt := Options{Repository: "fixture", Parser: parse.Options{CacheDir: parsetest.CacheDir(t)}}
	if _, err := Emit(ctx, root, s, io.Discard, opt); err != nil {
		t.Fatal(err)
	}
	scanned, err := scan.Walk(ctx, root)
	if err != nil || len(scanned.Files) != 1 {
		t.Fatal(len(scanned.Files), err)
	}
	f := scanned.Files[0]
	data, err := s.FactCache(ctx, "fixture", f.Record.Path, f.Record.ContentHash, fmt.Sprintf("%s/max=%d", Version, 2<<20))
	if err != nil || len(data) == 0 {
		t.Fatal("no cached facts", err)
	}
	var plain typescript.CachedFacts
	if err := json.Unmarshal(bytes.ReplaceAll(data, []byte(`"Entry":true`), []byte(`"Entry":null`)), &plain); err != nil {
		t.Fatal(err)
	}
	if payload, err := s.FactCache(ctx, "fixture", store.EntryCachePath(f.Record.Path), f.Record.ContentHash, fmt.Sprintf("%s/max=%d", Version, 2<<20)); err != nil || len(payload) == 0 {
		t.Fatal("the cached facts hold no entry point payload", err)
	}
	got := decodeCached(f, data)
	if got.payload == nil || !got.deferred || got.payload.Facts.TypeScript == nil || got.payload.Facts.TypeScript.Entry != nil {
		t.Fatalf("the payload was decoded or not marked: %+v", got)
	}
	if !reflect.DeepEqual(*got.payload, plain) {
		t.Fatalf("decoded facts differ from a plain decode without the payload")
	}

	goFacts := facts.Facts{Exports: map[string]string{}, Go: &facts.GoFacts{Version: facts.GoModelsVersion, Entry: &facts.GoEntry{}}}
	rows, err := encodeFacts("main.go", goFacts, nil)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	got = decodeCached(scan.File{Record: contract.File{Path: "main.go", Language: "go"}}, rows[0].Payload)
	if got.facts == nil || !got.deferred || got.facts.Go == nil || got.facts.Go.Entry != nil || got.facts.Go.Version != facts.GoModelsVersion {
		t.Fatalf("the Go payload was decoded or not marked: %+v", got)
	}
	// The layout before ADR 0006 Revision 4 is a miss.
	for language, v := range map[string]any{"go": goFacts, "rust": facts.Facts{Exports: map[string]string{}, Rust: &facts.RustFacts{EntryVersion: facts.RsEntryVersion, Entry: &facts.RsEntry{Bin: true}}},
		"typescript": facts.Facts{Exports: map[string]string{}, TypeScript: &facts.TypeScriptFacts{EntryVersion: facts.TSEntryVersion, Entry: &facts.TSEntry{}}}} {
		if data, err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
		if got := decodeCached(scan.File{Record: contract.File{Path: "f", Language: language}}, data); got.facts != nil || got.payload != nil || got.invalid != nil {
			t.Errorf("an inline %s payload was replayed: %+v", language, got)
		}
	}
}
