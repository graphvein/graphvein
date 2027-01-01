package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/workspace"
)

// slowStore is a store on a slow disk: every read of nodes and file hashes
// waits until the disk is let go, or its request is cancelled.
type slowStore struct {
	store.Store
	disk    chan struct{}
	entered chan struct{}
	nodes   atomic.Int32
	hashes  atomic.Int32
}

func newSlowStore(s store.Store) *slowStore {
	return &slowStore{Store: s, disk: make(chan struct{}), entered: make(chan struct{}, 1000)}
}

func (s *slowStore) wait(ctx context.Context) error {
	s.entered <- struct{}{}
	select {
	case <-s.disk:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *slowStore) Nodes(ctx context.Context, repo string, q store.Query) ([]contract.Node, error) {
	s.nodes.Add(1)
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	return s.Store.Nodes(ctx, repo, q)
}

func (s *slowStore) FileHashes(ctx context.Context, repo string) (map[string]string, error) {
	s.hashes.Add(1)
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	return s.Store.FileHashes(ctx, repo)
}

// slowFixture serves an indexed folder from a slow store.
func slowFixture(t *testing.T) (*wsFixture, *slowStore, string) {
	t.Helper()
	root := indexedFolder(t, "alpha")
	var slow *slowStore
	f := newWSFixture(t, func(ctx context.Context, e workspace.Entry, create bool) (*WorkspaceIndex, error) {
		wi, err := sqliteOpen(ctx, e, create)
		if err == nil {
			if slow == nil {
				slow = newSlowStore(wi.Options.Store)
			}
			wi.Options.Store = slow
		}
		return wi, err
	}, nil)
	a := f.register(workspace.KindRepository, "alpha", root)
	ws := "?ws=" + url.QueryEscape(a.ID)
	// Open the index.
	f.do(http.MethodGet, indexRunPath+ws, "", nil)
	return f, slow, ws
}

// leave sends a request and gives up on it once the store reads for it.
func leave(t *testing.T, f *wsFixture, slow *slowStore, path string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.serveWith(ctx, path)
	}()
	<-slow.entered
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a request whose client left did not return")
	}
}

// TestLeftRequestIsFinished is the start on a slow disk: the page gives up
// on its first request, and the second is served from the first one's work.
func TestLeftRequestIsFinished(t *testing.T) {
	for _, c := range []struct{ path, header string }{
		{"/api/v0/architecture", "joined"},
		{"/api/v0/unread", "joined"},
		{"/api/v0/security", "joined"},
	} {
		t.Run(c.path, func(t *testing.T) {
			f, slow, ws := slowFixture(t)
			leave(t, f, slow, c.path+ws)
			second := make(chan *httptest.ResponseRecorder, 1)
			go func() { second <- f.serveWith(context.Background(), c.path+ws) }()
			waitFor(t, func() bool {
				fs := f.flightsOf(t)
				fs.mu.Lock()
				defer fs.mu.Unlock()
				for _, fl := range fs.running {
					if fl.waiting == 1 {
						return true
					}
				}
				return false
			})
			close(slow.disk)
			rec := <-second
			if rec.Code != http.StatusOK || rec.Header().Get(cacheHeader) != c.header {
				t.Fatalf("second request: %d %q %s", rec.Code, rec.Header().Get(cacheHeader), rec.Body)
			}
			nodes, hashes := slow.nodes.Load(), slow.hashes.Load()
			// Made once: the same answer from a fresh start reads as much.
			f2, slow2, ws2 := slowFixture(t)
			close(slow2.disk)
			f2.serveWith(context.Background(), c.path+ws2)
			if slow2.nodes.Load() != nodes || slow2.hashes.Load() != hashes {
				t.Fatalf("two requests read nodes %d times and hashes %d times, one reads %d and %d", nodes, hashes, slow2.nodes.Load(), slow2.hashes.Load())
			}
			if rec := f.serveWith(context.Background(), c.path+ws); rec.Header().Get(cacheHeader) != "hit" {
				t.Fatalf("third request: %q", rec.Header().Get(cacheHeader))
			}
		})
	}
}

// TestLeftRequestIsKept is the same without a second request meanwhile: the
// answer waits in the cache.
func TestLeftRequestIsKept(t *testing.T) {
	f, slow, ws := slowFixture(t)
	leave(t, f, slow, "/api/v0/architecture"+ws)
	close(slow.disk)
	f.flightsOf(t).wg.Wait()
	if rec := f.serveWith(context.Background(), "/api/v0/architecture"+ws); rec.Header().Get(cacheHeader) != "hit" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get(cacheHeader))
	}
}

// TestLeftStatusCheckIsNotShared: a file edited after a check began is seen by
// the next request, although the page that asked first has gone.
func TestLeftStatusCheckIsNotShared(t *testing.T) {
	f, slow, ws := slowFixture(t)
	leave(t, f, slow, "/api/v0/status"+ws)
	entry := f.list().Entries[0]
	if err := os.WriteFile(filepath.Join(entry.Path, "main.go"), []byte("package main\n\nfunc main() { edited() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() { second <- f.serveWith(context.Background(), "/api/v0/status"+ws) }()
	// The check of the first request ends with it; the second makes its own.
	<-slow.entered
	close(slow.disk)
	if got := decodeStatus(t, <-second); got.Freshness.State != stateStale {
		t.Fatalf("after an edit: %+v", got.Freshness)
	}
}

// TestFlightsBound: at most maxLeft answers nobody waits for go on; closing
// the index stops them all; a panic is an error answer.
func TestFlightsBound(t *testing.T) {
	fs := newFlights()
	stopped := make(chan string, maxLeft+2)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		stopped <- r.URL.Path
	})
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for i := range maxLeft + 1 {
		key := "/" + string(rune('a'+i))
		f, _, _ := fs.join(httptest.NewRequest(http.MethodGet, key, nil), key, h)
		fs.wait(gone, f)
	}
	if first := <-stopped; first != "/a" {
		t.Fatalf("stopped %s first", first)
	}
	select {
	case p := <-stopped:
		t.Fatalf("stopped %s too", p)
	case <-time.After(20 * time.Millisecond):
	}
	fs.shutdown()
	if len(stopped) != maxLeft {
		t.Fatalf("%d stopped at the end", len(stopped))
	}
	if _, _, ok := fs.join(httptest.NewRequest(http.MethodGet, "/", nil), "k", h); ok {
		t.Fatal("a closed index started an answer")
	}
	rec := httptest.NewRecorder()
	bad := newFlights()
	f, _, _ := bad.join(httptest.NewRequest(http.MethodGet, "/", nil), "k", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	bad.wait(context.Background(), f)
	f.rec.writeTo(rec, "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a panic answered %d", rec.Code)
	}
}

// TestLongAnswerIsWritten: the server's write limit does not cut off an
// answer that took longer than it to make.
func TestLongAnswerIsWritten(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		time.Sleep(300 * time.Millisecond)
		if err := r.Context().Err(); err != nil {
			t.Errorf("the request was cancelled while its client waited: %v", err)
		}
		writeJSON(w, http.StatusOK, map[string]int{"a": 1})
	}))
	srv.Config.WriteTimeout, srv.Config.ReadTimeout = 100*time.Millisecond, 100*time.Millisecond
	srv.Start()
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func (f *wsFixture) serveWith(ctx context.Context, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+testHosts[0]+path, nil)
	f.ws.handler.ServeHTTP(rec, r)
	return rec
}

// flightsOf are the flights of the one open index.
func (f *wsFixture) flightsOf(t *testing.T) *flights {
	t.Helper()
	f.ws.mu.Lock()
	defer f.ws.mu.Unlock()
	for _, oi := range f.ws.open {
		return oi.handler.flights
	}
	t.Fatal("no open index")
	return nil
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("did not happen in time")
		}
	}
}
