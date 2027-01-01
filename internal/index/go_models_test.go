package index_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestGoModelPayloadCache checks the Go model payload's cache wiring (ADR
// 0063): a second run replays it, and an entry with another payload
// version, a damaged payload or no payload (written before extractors-36) is
// a cache miss whose re-extraction restores the payload.
func TestGoModelPayloadCache(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/app\n\ngo 1.22\n\nrequire gorm.io/gorm v1.31.2\n")
	write("model/user.go", "package model\n\ntype User struct {\n\tID   uint `gorm:\"primaryKey\"`\n\tName string\n}\n")
	write("db/db.go", "package db\n\nimport (\n\t\"example.com/app/model\"\n\t\"gorm.io/gorm\"\n)\n\nfunc Migrate(db *gorm.DB) error {\n\treturn db.AutoMigrate(&model.User{})\n}\n")
	s, opt := open(t), options(t)
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 2 {
		t.Fatalf("first run parsed %d files", summary.Parsed)
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	hashes := map[string]string{}
	for _, f := range snapshot.Files {
		hashes[f.Path] = f.ContentHash
	}
	version := fmt.Sprintf("%s/max=%d", index.Version, 2<<20)
	read := func(path string) facts.Facts {
		t.Helper()
		data, err := s.FactCache(context.Background(), "fixture", path, hashes[path], version)
		if err != nil || len(data) == 0 {
			t.Fatal(path, err)
		}
		var cached facts.Facts
		if err := json.Unmarshal(unmarked(data), &cached); err != nil {
			t.Fatal(err)
		}
		return cached
	}
	for path, gated := range map[string]bool{"model/user.go": false, "db/db.go": true} {
		g := read(path).Go
		if g == nil || g.Version != facts.GoModelsVersion || g.Gated != gated {
			t.Fatalf("%s: cached payload %+v", path, g)
		}
	}
	if len(read("model/user.go").Go.Structs) != 1 || len(read("db/db.go").Go.Funcs) != 1 {
		t.Fatal("cached payload lacks the struct or the function")
	}
	if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 0 || summary.Reused != 2 {
		t.Fatalf("second run parsed %d, reused %d", summary.Parsed, summary.Reused)
	}
	want := read("db/db.go").Go
	damage := map[string]func(*facts.Facts){
		"version":    func(f *facts.Facts) { f.Go.Version = facts.GoModelsVersion + 1 },
		"no payload": func(f *facts.Facts) { f.Go = nil },
		"site kind":  func(f *facts.Facts) { f.Go.Funcs[0].Sites[0].Call.Kind = "lambda" },
		"ungated":    func(f *facts.Facts) { f.Go.Gated = false },
	}
	for name, mutate := range damage {
		cached := read("db/db.go")
		mutate(&cached)
		broken, err := json.Marshal(cached)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveFactCache(context.Background(), "fixture", "db/db.go", hashes["db/db.go"], version, broken); err != nil {
			t.Fatal(err)
		}
		if _, summary, _ := emit(t, root, s, opt); summary.Parsed != 1 {
			t.Fatalf("%s: damaged Go payload replayed (%+v)", name, summary)
		}
		if got := read("db/db.go").Go; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: re-extracted payload differs", name)
		}
	}
}

// TestGoEntryPayloadVersionCache checks that a cached Go payload of an
// older payload version (an index written by an earlier binary of the same
// extractor version, such as payload 18 under extractors-68) is a cache
// miss for the entry point pass too: the file is parsed again and no
// entry fact of the old payload is replayed. The old payload here carries
// no entry syntax at all, so a replay would drop the command.
func TestGoEntryPayloadVersionCache(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/app\n\ngo 1.22\n\nrequire github.com/spf13/cobra v1.10.2\n")
	write("main.go", "package main\n\nimport \"github.com/spf13/cobra\"\n\nfunc main() {\n\troot := &cobra.Command{Use: \"app\"}\n\troot.AddCommand(&cobra.Command{Use: \"serve\", Run: func(*cobra.Command, []string) {}})\n\t_ = root.Execute()\n}\n")
	s, opt := open(t), options(t)
	commands := func(data []byte) []string {
		var out []string
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			var n struct {
				Type, Kind, Identity string
			}
			if json.Unmarshal(line, &n) == nil && n.Type == "node" && n.Kind == "cli_command" {
				out = append(out, n.Identity)
			}
		}
		return out
	}
	fresh, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 1 || len(commands(fresh)) != 2 {
		t.Fatalf("first run parsed %d files, commands %v", summary.Parsed, commands(fresh))
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	hash := ""
	for _, f := range snapshot.Files {
		if f.Path == "main.go" {
			hash = f.ContentHash
		}
	}
	version := fmt.Sprintf("%s/max=%d", index.Version, 2<<20)
	data, err := s.FactCache(context.Background(), "fixture", "main.go", hash, version)
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
	var cached facts.Facts
	if err := json.Unmarshal(unmarked(data), &cached); err != nil {
		t.Fatal(err)
	}
	var entry facts.GoEntry
	payloadRow(t, s, "main.go", hash, version, &entry)
	if cached.Go == nil || reflect.DeepEqual(entry, facts.GoEntry{}) {
		t.Fatal("the cached payload holds no entry syntax")
	}
	cached.Go.Version = facts.GoModelsVersion - 1
	cached.Go.Entry = nil
	old, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFactCache(context.Background(), "fixture", "main.go", hash, version, old); err != nil {
		t.Fatal(err)
	}
	again, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 1 || summary.Reused != 0 {
		t.Fatalf("a payload of version %d was replayed (%+v)", facts.GoModelsVersion-1, summary)
	}
	if got, want := commands(again), commands(fresh); !slices.Equal(got, want) {
		t.Fatalf("commands after the re-index %v, fresh %v", got, want)
	}
}
