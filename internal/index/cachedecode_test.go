package index

import (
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
	if err := json.Unmarshal(data, &plain); err != nil {
		t.Fatal(err)
	}
	if plain.Facts.TypeScript == nil || plain.Facts.TypeScript.Entry == nil {
		t.Fatal("the cached facts hold no entry point payload")
	}
	got := decodeCached(f, data)
	if got.payload == nil || !got.deferred || got.payload.Facts.TypeScript == nil || got.payload.Facts.TypeScript.Entry != nil {
		t.Fatalf("the payload was decoded or not marked: %+v", got)
	}
	plain.Facts.TypeScript.Entry = nil
	if !reflect.DeepEqual(*got.payload, plain) {
		t.Fatalf("decoded facts differ from a plain decode without the payload")
	}

	goFacts := facts.Facts{Exports: map[string]string{}, Go: &facts.GoFacts{Version: facts.GoModelsVersion, Entry: &facts.GoEntry{}}}
	if data, err = json.Marshal(goFacts); err != nil {
		t.Fatal(err)
	}
	got = decodeCached(scan.File{Record: contract.File{Path: "main.go", Language: "go"}}, data)
	if got.facts == nil || !got.deferred || got.facts.Go == nil || got.facts.Go.Entry != nil || got.facts.Go.Version != facts.GoModelsVersion {
		t.Fatalf("the Go payload was decoded or not marked: %+v", got)
	}
}
