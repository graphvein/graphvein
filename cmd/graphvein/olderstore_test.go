package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/store/storetest"
)

// servedAPI calls a server that a test started.
type servedAPI struct {
	t     *testing.T
	base  string
	token string
}

func (a servedAPI) call(method, path string, want int, v any) []byte {
	a.t.Helper()
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequest(method, a.base+path, body)
	if err != nil {
		a.t.Fatal(err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Graphvein-Token", a.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		a.t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, data)
	}
	if v != nil {
		if err := json.Unmarshal(data, v); err != nil {
			a.t.Fatal(err, string(data))
		}
	}
	return data
}

type servedJob struct {
	Lock struct{ State string }
	Job  *struct {
		State   string
		EndedAt *string `json:"ended_at"`
		Error   *struct{ Code, Message string }
	}
}

// job waits for the end of the run and returns its state.
func (a servedAPI) job(query string) servedJob {
	a.t.Helper()
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		var j servedJob
		a.call(http.MethodGet, "/api/v0/index/run"+query, 200, &j)
		if j.Job != nil && j.Job.EndedAt != nil && j.Lock.State == "free" {
			return j
		}
	}
	a.t.Fatal("the run did not end")
	return servedJob{}
}

type servedStatus struct {
	Extractor struct{ Matches *bool }
	Freshness struct{ State string }
}

// olderShop is the folder of storetest with the store of version inside it.
func olderShop(t *testing.T, version string) (folder, path string) {
	t.Helper()
	folder = filepath.Join(t.TempDir(), "shop")
	storetest.Shop(t, folder)
	path = filepath.Join(folder, sqlite.DefaultPath)
	storetest.Write(t, version, path)
	return folder, path
}

func serveURL(line string) string {
	return strings.TrimSuffix(line[strings.Index(line, "http://"):], "/")
}

// TestServeOlderIndex opens an index of v0.4.2, which this version can't
// read, and re-indexes it from the page: the server starts, every view says
// older_store, the re-index works, and the history is kept. The index of
// v0.4.4 can be read and is only outdated.
func TestServeOlderIndex(t *testing.T) {
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	t.Setenv("GRAPHVEIN_SQLITE_PATH", "")
	for _, version := range []string{storetest.V042, storetest.V044} {
		t.Run(version, func(t *testing.T) {
			freshWorkspace(t)
			folder, path := olderShop(t, version)
			api := servedAPI{t: t, base: serveURL(startServe(t, folder))}
			var st servedStatus
			if version == storetest.V042 {
				for _, p := range []string{"/api/v0/status", "/api/v0/architecture", "/api/v0/api/endpoints"} {
					if body := api.call(http.MethodGet, p, 409, nil); !strings.Contains(string(body), `"older_store"`) {
						t.Fatalf("%s: %s", p, body)
					}
				}
				// A run that fails leaves what the index held.
				config := filepath.Join(folder, "graphvein.yaml")
				if err := os.WriteFile(config, []byte("version: [\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				api.call(http.MethodPost, "/api/v0/index/run", 202, nil)
				if j := api.job(""); j.Job.State != "failed" {
					t.Fatalf("a run with a broken graphvein.yaml: %+v", j.Job)
				}
				if err := os.Remove(config); err != nil {
					t.Fatal(err)
				}
			}
			api.call(http.MethodGet, "/api/v0/status", 200, &st)
			if st.Extractor.Matches == nil || *st.Extractor.Matches || st.Freshness.State != "fresh" {
				t.Fatalf("before the re-index: %+v", st)
			}
			if body := api.call(http.MethodGet, "/api/v0/api/endpoints", 200, nil); !strings.Contains(string(body), "/api/orders") {
				t.Fatalf("the earlier index's routes: %s", body)
			}
			api.call(http.MethodPost, "/api/v0/index/run", 202, nil)
			if j := api.job(""); j.Job.State != "committed" {
				t.Fatalf("re-index: %+v", j.Job)
			}
			api.call(http.MethodGet, "/api/v0/status", 200, &st)
			if st.Extractor.Matches == nil || !*st.Extractor.Matches || st.Freshness.State != "fresh" {
				t.Fatalf("after the re-index: %+v", st)
			}
			s, err := sqlite.OpenRead(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			runs, err := s.ChangeRuns(context.Background(), storetest.Repository)
			if err != nil || len(runs) != 3 {
				t.Fatalf("%d runs in the history, want the 2 before and this one (%v)", len(runs), err)
			}
		})
	}
}

// TestReindexAll re-indexes every outdated entry of the workspace, one after
// the other, and leaves the others alone.
func TestReindexAll(t *testing.T) {
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	t.Setenv("GRAPHVEIN_SQLITE_PATH", "")
	freshWorkspace(t)
	older, _ := olderShop(t, storetest.V042)
	outdated, _ := olderShop(t, storetest.V044)
	current := filepath.Join(t.TempDir(), "current")
	storetest.Shop(t, current)
	if code, out, errOut := runCLI("index", current); code != 0 {
		t.Fatalf("index = %d\n%s\n%s", code, out, errOut)
	}
	// Each serve registers its folder.
	for _, f := range []string{older, outdated} {
		t.Run("register", func(t *testing.T) { startServe(t, f) })
	}
	api := servedAPI{t: t, base: serveURL(startServe(t, current))}
	type list struct {
		Token      string
		Reindexing []string
		Entries    []struct {
			Path      string
			Freshness *struct {
				State    string
				Outdated bool
			}
		}
	}
	state := func() (map[string]string, list) {
		var l list
		api.call(http.MethodGet, "/api/v0/workspace", 200, &l)
		api.token = l.Token
		out := map[string]string{}
		for _, e := range l.Entries {
			word := "not checked"
			if e.Freshness != nil {
				word = e.Freshness.State
				if e.Freshness.Outdated {
					word += ", outdated"
				}
			}
			for name, folder := range map[string]string{"older": older, "outdated": outdated, "current": current} {
				if resolved, _ := filepath.EvalSymlinks(folder); resolved == e.Path || folder == e.Path {
					out[name] = word
				}
			}
		}
		return out, l
	}
	await := func(want map[string]string) {
		t.Helper()
		var got map[string]string
		var l list
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			got, l = state()
			if len(l.Reindexing) == 0 && len(got) == len(want) && got["older"] == want["older"] && got["outdated"] == want["outdated"] && got["current"] == want["current"] {
				return
			}
		}
		t.Fatalf("workspace %v, want %v", got, want)
	}
	await(map[string]string{"older": "older_index, outdated", "outdated": "fresh, outdated", "current": "fresh"})
	var started struct{ Reindexing []string }
	api.call(http.MethodPost, "/api/v0/workspace/reindex", 202, &started)
	if len(started.Reindexing) != 2 {
		t.Fatalf("re-indexing %v, want the two outdated entries", started.Reindexing)
	}
	await(map[string]string{"older": "fresh", "outdated": "fresh", "current": "fresh"})
	api.call(http.MethodPost, "/api/v0/workspace/reindex", 202, &started)
	if len(started.Reindexing) != 0 {
		t.Fatalf("nothing is outdated, but it re-indexes %v", started.Reindexing)
	}
}
