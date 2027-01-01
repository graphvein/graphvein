package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/indexrun"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/workspace"
)

// TestSavedAnswers: the answers a run keeps with its index survive a restart
// of the server, are those the server would make, and are not served after
// anything they rest on has changed.
func TestSavedAnswers(t *testing.T) {
	root := indexedFolder(t, "alpha")
	var a workspace.Entry
	// serve asks a server that has just started for request.
	serve := func(request string) (state, body string) {
		t.Helper()
		f := newWSFixture(t, savingOpen(1), nil)
		a = f.register(workspace.KindRepository, "alpha", root)
		sep := "?"
		if strings.Contains(request, "?") {
			sep = "&"
		}
		rec := f.do(http.MethodGet, request+sep+"ws="+url.QueryEscape(a.ID), "", nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("%s: %d %v %s", request, rec.Code, rec.Header(), rec.Body)
		}
		state, body = rec.Header().Get(cacheHeader), rec.Body.String()
		if again := f.do(http.MethodGet, request+sep+"ws="+url.QueryEscape(a.ID), "", nil); again.Header().Get(cacheHeader) != "hit" || again.Body.String() != body {
			t.Fatalf("%s asked again: %q", request, again.Header().Get(cacheHeader))
		}
		return state, body
	}
	run := func(body string) {
		t.Helper()
		f := newWSFixture(t, savingOpen(1), nil)
		a = f.register(workspace.KindRepository, "alpha", root)
		f.json(http.MethodPost, indexRunPath+"?ws="+url.QueryEscape(a.ID), body, http.StatusAccepted, nil)
		waitJob(t, f, a.ID, jobCommitted)
	}
	expect := func(when, want string) {
		t.Helper()
		for _, request := range savedRequests {
			if state, _ := serve(request); state != want {
				t.Errorf("%s: %s is %q, want %q", when, request, state, want)
			}
		}
	}
	expect("an index without saved answers", "miss")
	made := map[string]string{}
	run(`{"force": true}`)
	for _, request := range savedRequests {
		state, body := serve(request)
		if state != "saved" {
			t.Errorf("%s after a run: %q", request, state)
		}
		made[request] = body
	}
	run("{}")
	expect("a run that found nothing changed", "saved")

	// Without the cache file the server makes the same answers.
	index := filepath.Join(root, sqlite.DefaultPath)
	if err := sqlite.RemoveCache(index); err != nil {
		t.Fatal(err)
	}
	for _, request := range savedRequests {
		if state, body := serve(request); state != "miss" || body != made[request] {
			t.Errorf("%s made by the server: %q, the same body: %v", request, state, body == made[request])
		}
	}

	run(`{"force": true}`)
	expect("a run after the cache was deleted", "saved")
	settings := filepath.Join(root, config.File)
	if err := os.WriteFile(settings, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	expect("changed settings", "miss")
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	expect("the settings as they were", "saved")
	// An edited file: the answers made from it are made again, except for one
	// who asks for the run's.
	const unread = "/api/v0/unread/causes?limit=1&scope=production"
	_, asMade := serve(unread)
	main := filepath.Join(root, "main.go")
	text, err := os.ReadFile(main)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, append([]byte("// edited\n"), text...), 0o644); err != nil {
		t.Fatal(err)
	}
	if state, body := serve(unread + "&wait=false"); state != "saved" || body != asMade {
		t.Errorf("the run's answer after an edit: %q, the same body: %v", state, body == asMade)
	}
	if state, _ := serve(unread); state != "miss" {
		t.Errorf("an answer from an edited file: %q", state)
	}
	if err := os.WriteFile(main, text, 0o644); err != nil {
		t.Fatal(err)
	}
	// Another run, by a process that saves no answers.
	w, err := sqlite.Open(context.Background(), index)
	if err != nil {
		t.Fatal(err)
	}
	indexRepository(t, root, w, "alpha")
	w.Close()
	expect("another run", "miss")
}

// savingOpen is sqliteOpen for servers that save answers from an index of so
// many bytes on.
func savingOpen(from int64) wsOpenFunc {
	return func(ctx context.Context, e workspace.Entry, create bool) (*WorkspaceIndex, error) {
		wi, err := sqliteOpen(ctx, e, create)
		if err == nil {
			wi.Options.answersFrom = from
		}
		return wi, err
	}
}

// terminalRun runs graphvein index as a terminal beside the server does.
func terminalRun(t *testing.T, root string, finish func(context.Context, store.Store)) indexrun.Result {
	t.Helper()
	path := filepath.Join(root, sqlite.DefaultPath)
	locker := sqlite.IndexLocker(path)
	defer locker.Close()
	lease, err := locker.Acquire(context.Background(), indexrun.LockWait)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	result, err := indexrun.Run(context.Background(), indexrun.Options{Root: root, Repository: "alpha", Lease: lease, Finish: finish,
		OpenStore: func(ctx context.Context) (store.Store, error) { return sqlite.Open(ctx, path) },
		Parser:    parse.Options{CacheDir: parsetest.CacheDir(t)}, SnapshotDir: filepath.Dir(path)})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// TestRunningServerUsesSavedAnswers: a server that holds the answers of the run
// before serves those that a run in the terminal saved.
func TestRunningServerUsesSavedAnswers(t *testing.T) {
	root := indexedFolder(t, "alpha")
	f := newWSFixture(t, savingOpen(1), nil)
	a := f.register(workspace.KindRepository, "alpha", root)
	ask := func(want string) {
		t.Helper()
		for _, request := range savedRequests {
			path, query, _ := strings.Cut(request, "?")
			rec := f.do(http.MethodGet, path+"?ws="+url.QueryEscape(a.ID)+"&"+query, "", nil)
			if rec.Code != http.StatusOK || rec.Header().Get(cacheHeader) != want {
				t.Errorf("%s: %d %q, want %q", request, rec.Code, rec.Header().Get(cacheHeader), want)
			}
		}
	}
	ask("miss")
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opt := Options{Root: root, Repository: "alpha", Version: "test", answersFrom: 1}
	if terminalRun(t, root, opt.saveAnswers).Unchanged {
		t.Fatal("the run found nothing to do")
	}
	ask("saved")
	ask("hit")

	// The same folder by another name: a link, a short name of Windows, D:\ and
	// d:\. The run in the terminal writes it as its user typed it.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() { println() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opt.Root = link
	if terminalRun(t, link, opt.saveAnswers).Unchanged {
		t.Fatal("the run found nothing to do")
	}
	ask("saved")
}

// TestAnswersOfSmallIndex: an index below the limit saves no answers and keeps
// none of a run that did.
func TestAnswersOfSmallIndex(t *testing.T) {
	root := indexedFolder(t, "alpha")
	rows := func() (n int) {
		t.Helper()
		db, err := sql.Open("sqlite", sqlite.CachePath(filepath.Join(root, sqlite.DefaultPath)))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRow("SELECT count(*) FROM fact_cache WHERE path LIKE '/link/answer/%'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	opt := Options{Root: root, Repository: "alpha", Version: "test"}
	for _, step := range []struct {
		from int64
		want int
	}{{0, 0}, {1, len(savedRequests)}, {1 << 40, 0}} {
		opt.answersFrom = step.from
		if err := os.WriteFile(filepath.Join(root, "step.go"), fmt.Appendf(nil, "package main\n\n// %d\n", step.from), 0o644); err != nil {
			t.Fatal(err)
		}
		terminalRun(t, root, opt.saveAnswers)
		if got := rows(); got != step.want {
			t.Errorf("saved from %d bytes on (0: the constant): %d answers, want %d", step.from, got, step.want)
		}
	}
}

// TestSharedDatabaseHoldsNoAnswers: with Postgres a run saves no answers, whose
// editor links name the folder of the one who ran it.
func TestSharedDatabaseHoldsNoAnswers(t *testing.T) {
	backends(t, func(t *testing.T, w, _ store.Store) {
		if !strings.HasSuffix(t.Name(), "/postgres") {
			t.Skip("SQLite keeps them in a file beside the index")
		}
		ctx := context.Background()
		root := fixtureRoot(t)
		indexRepository(t, root, w, "alpha")
		opt := Options{Root: root, Repository: "alpha", Version: "test", Store: w, answersFrom: 1}
		if err := SaveAnswers(ctx, opt, w); err != nil {
			t.Fatal(err)
		}
		fp, err := newIndexHandler(opt).fingerprint(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for key := range savedKeys {
			data, err := w.FactCache(ctx, "alpha", savedPath(key), fp, opt.savedVersion())
			if err != nil || len(data) != 0 {
				t.Errorf("%s: %d bytes in the shared database (%v)", key, len(data), err)
			}
		}
	})
}

// TestSavedRequests holds the list against the file that the web UI's test
// holds against the page.
func TestSavedRequests(t *testing.T) {
	data, err := os.ReadFile("testdata/overview-requests.json")
	if err != nil {
		t.Fatal(err)
	}
	var page []string
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(page, savedRequests) {
		t.Fatalf("savedRequests %q, the page asks for %q", savedRequests, page)
	}
	for _, request := range savedRequests {
		if path, _, _ := strings.Cut(request, "?"); !cachedPaths[path] {
			t.Errorf("%s is no cached path", request)
		}
	}
}

// TestSavedAnswersOfAnotherPlace: an answer names the folder in its editor
// links, so a folder that moved together with its index makes its own.
func TestSavedAnswersOfAnotherPlace(t *testing.T) {
	here := Options{Version: "1.0.0", Root: t.TempDir()}
	there := Options{Version: "1.0.0", Root: t.TempDir()}
	next := Options{Version: "1.0.1", Root: here.Root}
	if v := here.savedVersion(); v == "" || v == there.savedVersion() || v == next.savedVersion() {
		t.Fatalf("versions %q, %q, %q", v, there.savedVersion(), next.savedVersion())
	}
}
