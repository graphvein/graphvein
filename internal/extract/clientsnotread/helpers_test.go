package clientsnotread

import (
	"context"
	"path"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// input parses every script of sources and fills the pass's input.
func input(t *testing.T, sources map[string]string) Input {
	t.Helper()
	in := Input{TypeScript: map[string]facts.Facts{}, Sources: map[string][]byte{}}
	languages := map[string]string{".js": "javascript", ".ts": "typescript", ".tsx": "tsx"}
	var files []string
	var jobs []parse.Job
	for f, s := range sources {
		in.Sources[f] = []byte(s)
		if l := languages[path.Ext(f)]; l != "" {
			files = append(files, f)
			jobs = append(jobs, parse.Job{Language: l, Source: []byte(s)})
		}
	}
	err := parse.Consume(context.Background(), jobs, parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}, func(i int, r parse.Result) {
		if r.Err != nil {
			t.Errorf("%s: %v", files[i], r.Err)
			return
		}
		in.TypeScript[files[i]] = typescript.Extract(files[i], in.Sources[files[i]], r.Root)
	})
	if err != nil {
		t.Fatal(err)
	}
	return in
}
