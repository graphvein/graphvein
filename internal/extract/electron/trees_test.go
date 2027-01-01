package electron

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
)

type memory map[string][]byte

func (m memory) Load(pass, key string) ([]byte, bool) {
	data, ok := m[pass]
	return data, ok
}
func (m memory) Save(pass, key string, data []byte)         { m[pass] = data }
func (m memory) SaveUnmasked(pass, key string, data []byte) { m[pass] = data }

// TestTrees compares the result without packed trees with that of a run that
// parsed the files, of one that takes the trees of the last run, and of one
// that finds them damaged. The stored trees hold no text of a file.
func TestTrees(t *testing.T) {
	for _, project := range []string{"app", "workspace", "unread"} {
		in := fixture(t, project)
		want := Link(in)
		in.Hashes = map[string]string{}
		var files []string
		for file, source := range in.Sources {
			in.Hashes[file] = string(source)
			files = append(files, file)
		}
		trees := NewTrees(files, func(i int) []byte { return in.Sources[files[i]] })
		for _, file := range files {
			if !scriptFile(file) {
				continue
			}
			r, err := parse.Batch(context.Background(), []parse.Job{{Language: languageOf(file), Source: in.Sources[file]}}, parse.Options{})
			if err != nil {
				t.Fatal(err)
			}
			trees.Add(file, languageOf(file), r[0].Root)
			trees.Add(file, "python", nil)
		}
		if !trees.keep || len(trees.packed) < 3 {
			t.Fatalf("%s: %d trees are kept", project, len(trees.packed))
		}
		cache := memory{}
		same := func(what string) {
			t.Helper()
			if got := Link(in); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: another result with %s", project, what)
			}
		}
		in.Trees, in.Cache = trees, cache
		same("the trees of the run")
		stored := string(cache[treesPass])
		if len(stored) < 100 || strings.Contains(stored, ".ts") {
			t.Errorf("%s: stored %.200s", project, stored)
		}
		delete(cache, memoPass)
		in.Trees = nil
		same("the trees of the last run")
		delete(cache, memoPass)
		var all map[string][]byte
		if err := json.Unmarshal(cache[treesPass], &all); err != nil {
			t.Fatal(err)
		}
		for key, packed := range all {
			all[key] = packed[:len(packed)/2]
		}
		cache[treesPass], _ = json.Marshal(all)
		same("damaged trees")
	}
	if NewTrees([]string{"package.json"}, func(int) []byte { return []byte(`{"name":"a"}`) }).keep {
		t.Error("trees are kept without Electron")
	}
}
