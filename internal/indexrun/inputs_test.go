package indexrun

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
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/outside"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// inputsRepository is a Git checkout whose run reads something of every kind
// beside its scan: a local env file, vendor/modules.txt, a migrations folder,
// a cargo configuration and a Next.js env file.
func inputsRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"main.go":                    "package main\n\nfunc main() { hello() }\n\nfunc hello() {}\n",
		"go.mod":                     "module example.com/shop\n\ngo 1.24\n",
		".gitignore":                 ".env\n.env.local\n*.log\nlocal.sql\n",
		"compose.yaml":               "services:\n  web:\n    build: web\n    env_file: .env\n    environment:\n      API_URL: ${API_URL}\n",
		"api/Cargo.toml":             "[package]\nname = \"api\"\nversion = \"0.1.0\"\n\n[dependencies]\nsqlx = { version = \"0.8\", features = [\"postgres\"] }\n",
		"api/src/main.rs":            "fn main() {}\n",
		"api/migrations/1_first.sql": "CREATE TABLE users (id INT PRIMARY KEY);\n",
		"web/package.json":           "{\"name\":\"web\",\"dependencies\":{\"next\":\"15.0.0\",\"react\":\"19.0.0\"}}\n",
		"web/app/page.tsx":           "export default async function Page() {\n  const r = await fetch(`${process.env.NEXT_PUBLIC_API}/items`);\n  return <p>{r.status}</p>;\n}\n",
		".env":                       "API_URL=http://api:8080\n",
	} {
		write(t, root, name, text)
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first")
	return root
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	if out, err := scan.GitCommand(context.Background(), root, args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestUnchangedRunEndsEarly: a second run ends after its scan, keeps the
// stored run and says when it checked; a change of any one input makes the
// next run do its work, and the one after it ends early again.
func TestUnchangedRunEndsEarly(t *testing.T) {
	backends(t, func(t *testing.T, rs runStore) {
		ctx := context.Background()
		h := newHarness(t, rs)
		h.root = inputsRepository(t)
		run := func(change func(*Options)) Result {
			t.Helper()
			opt := h.options()
			if change != nil {
				change(&opt)
			}
			result, err := Run(ctx, opt)
			if err != nil {
				t.Fatal(err)
			}
			h.noSnapshotLeft()
			return result
		}
		withStore := func(fn func(store.Store)) {
			t.Helper()
			s, err := rs.open(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			fn(s)
		}
		first := run(nil)
		if first.Unchanged {
			t.Fatal("the first run found nothing to do")
		}
		withStore(func(s store.Store) {
			if at, err := CheckedAt(ctx, s, "fixture", first.Run.ID); at != "" || err != nil {
				t.Fatalf("checked at %q before a second run (%v)", at, err)
			}
			in, err := readInputs(ctx, s, "fixture", first.Run.ID)
			if err != nil || in == nil {
				t.Fatalf("no record of the run's inputs (%v)", err)
			}
			for _, want := range []outside.Probe{{Op: "lstat", Path: ".git"}, {Op: "file", Path: ".env"}, {Op: "file", Path: "vendor/modules.txt"}, {Op: "dir", Path: "api/migrations"}, {Op: "lstat", Path: "api/.cargo/config.toml"}, {Op: "lstat", Path: "web/.env.local"}} {
				if !slices.Contains(in.Beside, want) {
					t.Errorf("the run did not note %v: %v", want, in.Beside)
				}
			}
		})
		before := time.Now()
		second := run(nil)
		if !second.Unchanged || second.Run.ID != first.Run.ID || second.Summary.Files == 0 {
			t.Fatalf("second run %+v", second)
		}
		if runs := h.runs(); len(runs) != 1 {
			t.Fatalf("%d runs stored", len(runs))
		}
		withStore(func(s store.Store) {
			at, err := CheckedAt(ctx, s, "fixture", first.Run.ID)
			if when, perr := time.Parse(time.RFC3339Nano, at); err != nil || perr != nil || when.Before(before.Add(-time.Second)) {
				t.Fatalf("checked at %q (%v, %v)", at, err, perr)
			}
		})

		commit := func(message string) {
			git(t, h.root, "add", ".")
			git(t, h.root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", message)
		}
		for _, tc := range []struct {
			name   string
			change func()
		}{
			{"a file changed", func() { write(t, h.root, "main.go", "package main\n\nfunc main() { howdy() }\n\nfunc howdy() {}\n") }},
			{"a file changed, same size and time", func() {
				p := filepath.Join(h.root, "main.go")
				info, err := os.Stat(p)
				if err != nil {
					t.Fatal(err)
				}
				write(t, h.root, "main.go", "package main\n\nfunc main() { hallo() }\n\nfunc hallo() {}\n")
				if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}},
			{"line ends changed", func() {
				write(t, h.root, "main.go", "package main\r\n\r\nfunc main() { hallo() }\r\n\r\nfunc hallo() {}\r\n")
			}},
			{"a file added", func() { write(t, h.root, "other.go", "package main\n") }},
			{"a file removed", func() { os.Remove(filepath.Join(h.root, "other.go")) }},
			{"an ignored file added", func() { write(t, h.root, "debug.log", "x\n") }},
			{"an ignore file changed", func() { write(t, h.root, ".gitignore", ".env\n.env.local\nlocal.sql\n") }},
			{"Graphvein's ignore file added", func() { write(t, h.root, ".graphveinignore", "debug.log\n") }},
			{"the settings added", func() { write(t, h.root, "graphvein.yaml", "version: 1\n") }},
			{"an answer in the settings", func() {
				write(t, h.root, "graphvein.yaml", "version: 1\ndecisions:\n  accepted_folders:\n    - docs/adr\n")
			}},
			{"the local env file changed", func() { write(t, h.root, ".env", "API_URL=http://api:9090\n") }},
			{"the local env file removed", func() { os.Remove(filepath.Join(h.root, ".env")) }},
			{"another local env file", func() { write(t, h.root, "web/.env.local", "NEXT_PUBLIC_API=http://localhost:4000\n") }},
			{"vendored modules", func() { write(t, h.root, "vendor/modules.txt", "# example.com/x v1.0.0\n") }},
			{"vendored modules changed", func() { write(t, h.root, "vendor/modules.txt", "# example.com/x v1.1.0\n") }},
			{"an ignored migration", func() { write(t, h.root, "api/migrations/2_local.sql", "CREATE TABLE a (id INT);\n") }},
			{"a cargo configuration", func() { write(t, h.root, "api/.cargo/config.toml", "[build]\n") }},
			{"a commit without a change", func() { commit("second") }},
			{"a source folder with an output name", func() { write(t, h.root, "web/dist/x.ts", "export const x = 1;\n") }},
			{"files Git starts to track", func() { git(t, h.root, "add", "-f", "web/dist") }},
			{"a commit of the index", func() { commit("third") }},
			{"a folder that becomes a repository of its own", func() { git(t, h.root, "init", "-q", filepath.Join(h.root, "web")) }},
			{"the latest run is another indexer's", func() {
				withStore(func(s store.Store) {
					tx, err := s.BeginRun(ctx, contract.Header{Type: "header", ContractVersion: contract.Version, Indexer: contract.Indexer{Name: "other", Version: "1"}, Repository: "fixture", GeneratedAt: "2026-11-03T00:00:00Z"}, store.RunOptions{PreserveFactCache: true})
					if err != nil {
						t.Fatal(err)
					}
					if err := tx.Commit(ctx); err != nil {
						t.Fatal(err)
					}
				})
			}},
			{"another build of the program", func() {
				latest := store.LatestRun(h.runs()).ID
				withStore(func(s store.Store) {
					in, err := readInputs(ctx, s, "fixture", latest)
					if err != nil || in == nil {
						t.Fatal(err)
					}
					in.Build = "another"
					data, _ := json.Marshal(in)
					if err := s.SaveFactCache(ctx, "fixture", inputsPath, latest, inputsVersion, data); err != nil {
						t.Fatal(err)
					}
				})
			}},
		} {
			tc.change()
			if run(nil).Unchanged {
				t.Errorf("%s: the run found nothing to do", tc.name)
			}
			if !run(nil).Unchanged {
				t.Errorf("%s: the run after it did not end early", tc.name)
			}
		}
		// What the caller asks for.
		emitted := filepath.Join(t.TempDir(), "out.ndjson")
		for name, change := range map[string]func(*Options){
			"force":       func(o *Options) { o.Force = true },
			"emit":        func(o *Options) { o.EmitPath = emitted },
			"shape depth": func(o *Options) { o.ShapeDepth = 2 },
			"file size":   func(o *Options) { o.MaxFileSize = 1 << 19 },
		} {
			if run(change).Unchanged {
				t.Errorf("%s: the run found nothing to do", name)
			}
			run(nil)
		}
	})
}

// TestUnparsedFileIsTriedAgain: a run that could not parse a file is no
// proof for the next one, which may succeed.
func TestUnparsedFileIsTriedAgain(t *testing.T) {
	backends(t, func(t *testing.T, rs runStore) {
		h := newHarness(t, rs)
		opt := h.options()
		opt.Parser.Timeout = 10 * time.Millisecond
		restore := parse.HoldParseUntilDeadline()
		result, err := Run(context.Background(), opt)
		restore()
		if err != nil || result.Summary.ParseFailed == 0 {
			t.Fatalf("a run whose parser is held: %+v (%v)", result, err)
		}
		result, err = Run(context.Background(), h.options())
		if err != nil || result.Unchanged || result.Summary.ParseFailed != 0 {
			t.Fatalf("run after a failed parse: %+v (%v)", result, err)
		}
	})
}

// TestRunWithoutItsCache: a run after the cache file was deleted, or damaged
// in a place that only shows while it is read, does all its work and stores
// the same index.
func TestRunWithoutItsCache(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "index.db")
	h := newHarness(t, runStore{
		open:   func(ctx context.Context) (store.Store, error) { return sqlite.Open(ctx, path) },
		locker: func() store.IndexLocker { return sqlite.IndexLocker(path) },
		dir:    filepath.Dir(path),
	})
	// Enough rows for a cache of many pages.
	for i := range 40 {
		write(t, h.root, fmt.Sprintf("more/f%d.go", i), fmt.Sprintf("package more\n\nfunc f%d() { f%d() }\n", i, (i+1)%40))
	}
	run := func() Result {
		t.Helper()
		result, err := Run(ctx, h.options())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	dump := func() store.Snapshot {
		t.Helper()
		s, err := sqlite.OpenRead(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		out, err := s.Dump(ctx, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := run()
	want := dump()
	for name, spoil := range map[string]func(){
		"deleted": func() {
			if err := sqlite.RemoveCache(path); err != nil {
				t.Fatal(err)
			}
		},
		"damaged": func() {
			f, err := os.OpenFile(sqlite.CachePath(path), os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteAt(bytes.Repeat([]byte{0xff}, int(info.Size())-8192), 8192); err != nil {
				t.Fatal(err)
			}
		},
	} {
		spoil()
		result := run()
		if result.Unchanged || result.Summary.Parsed != first.Summary.Parsed || result.Summary.Reused != 0 {
			t.Errorf("%s: parsed %d and reused %d, want %d and 0 (unchanged %v)", name, result.Summary.Parsed, result.Summary.Reused, first.Summary.Parsed, result.Unchanged)
		}
		if got := dump(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: another index", name)
		}
		if !run().Unchanged {
			t.Errorf("%s: the run after it did not end early", name)
		}
	}
}

// TestRunEndedInFinish: a run that is stopped or cancelled while it makes what
// is kept with the index leaves no record, so the next one does it again
// although nothing has changed.
func TestRunEndedInFinish(t *testing.T) {
	backends(t, func(t *testing.T, rs runStore) {
		h := newHarness(t, rs)
		made := 0
		run := func(ctx context.Context, force bool, finish func(context.Context, store.Store)) (Result, error) {
			opt := h.options()
			opt.Force, opt.Finish = force, finish
			return Run(ctx, opt)
		}
		again := func(after string) {
			t.Helper()
			before := made
			for i, want := range []bool{false, true} {
				result, err := run(context.Background(), false, func(context.Context, store.Store) { made++ })
				if err != nil || result.Unchanged != want {
					t.Fatalf("%s, run %d: unchanged %v (%v)", after, i+1, result.Unchanged, err)
				}
			}
			if made != before+1 {
				t.Fatalf("%s: made %d times", after, made-before)
			}
		}
		func() {
			// As a kill: nothing after Finish runs.
			defer func() { recover() }()
			run(context.Background(), false, func(context.Context, store.Store) { panic("stopped") })
		}()
		if len(h.runs()) != 1 {
			t.Fatal("the stopped run was not committed")
		}
		again("after a stopped run")
		ctx, cancel := context.WithCancel(context.Background())
		run(ctx, true, func(context.Context, store.Store) { cancel() })
		again("after a cancelled run")
	})
}
