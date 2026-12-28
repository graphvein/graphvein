package routes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// The function that is followed hands objects with several objects in them to
// a call that is not read, on two ways that nothing else tells apart.
const steadyServer = `import express from 'express';
import { getRepository } from 'typeorm';
const app = express();
async function load(req, id) {
  const users = getRepository('User');
  if (req.query.page) {
    id = 1;
  }
  const user = await users.findOne({ where: { id: req.user?.id, page: id }, select: ['id'], relations: { a: true }, order: { id: 'ASC' }, cache: { id: 1 }, join: { alias: 'u' } });
  return user;
}
app.get('/list', async (req, res) => {
  const user = await load(req, 2);
  if (user && !user.name) {
    return res.json([]);
  }
  const more = await getRepository('More').findOne({ where: { user } });
  return res.json({ user, more });
});
app.listen(3000);
`

// TestLoginCheckIsTheSameInEveryRun indexes one repository many times, also
// several at once: the stream and the ways through each function never change,
// and no step is listed twice.
func TestLoginCheckIsTheSameInEveryRun(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"package.json": `{"name":"steady","dependencies":{"express":"4.21.2","typeorm":"0.3.20"}}`, "server.ts": steadyServer} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	ways := map[string]bool{}
	logincheck.Debug = func(name string, ends []logincheck.End, ok bool) {
		mu.Lock()
		defer mu.Unlock()
		ways[fmt.Sprintf("%s: %d ways, read %t", name, len(ends), ok)] = true
	}
	defer func() { logincheck.Debug = nil }()
	cache := parsetest.CacheDir(t)
	const at, runs = 4, 10
	streams := make([][]byte, at*runs)
	var wg sync.WaitGroup
	for g := range at {
		dir := t.TempDir()
		wg.Go(func() {
			for i := range runs {
				ctx := context.Background()
				s, err := sqlite.Open(ctx, filepath.Join(dir, fmt.Sprintf("%d.db", i)))
				if err != nil {
					t.Error(err)
					return
				}
				defer s.Close()
				var out bytes.Buffer
				if _, err := index.Emit(ctx, root, s, &out, index.Options{Repository: "steady", GeneratedAt: "2026-11-20T00:00:00Z", Parser: parse.Options{Workers: 1, CacheDir: cache}}); err != nil {
					t.Error(err)
					return
				}
				streams[g*runs+i] = out.Bytes()
			}
		})
	}
	wg.Wait()
	for i, s := range streams {
		if !bytes.Equal(s, streams[0]) {
			t.Errorf("run %d gives another stream than run 0", i)
		}
	}
	names := map[string]bool{}
	for w := range ways {
		name, _, _ := strings.Cut(w, ":")
		if names[name] {
			t.Errorf("a run differs from another: %v", w)
		}
		names[name] = true
	}
	if len(names) == 0 {
		t.Error("no function was followed")
	}
	found := false
	for line := range bytes.Lines(streams[0]) {
		var n contract.Node
		if err := json.Unmarshal(line, &n); err != nil || n.Type != "node" || n.Kind != "route" {
			continue
		}
		r, err := logincheck.Read(n.Attributes, "express")
		if err != nil {
			t.Fatal(err)
		}
		found = true
		for i, s := range r.Steps {
			if slices.Contains(r.Steps[:i], s) {
				t.Errorf("%s lists %s of line %d twice", n.Name, s.Name, s.Line)
			}
		}
	}
	if !found {
		t.Error("no route")
	}
}
