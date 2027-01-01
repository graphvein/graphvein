package index

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/postgres"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// stagingBackends runs test on a fresh SQLite store and, when
// GRAPHVEIN_TEST_POSTGRES_URL is set, on Postgres; open returns a new
// empty store each call (a unique repository on Postgres).
func stagingBackends(t *testing.T, test func(t *testing.T, open func() (store.Store, string))) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			ctx := context.Background()
			url := os.Getenv("GRAPHVEIN_TEST_POSTGRES_URL")
			if backend == "postgres" && url == "" {
				if os.Getenv("GRAPHVEIN_REQUIRE_POSTGRES") == "1" {
					t.Fatal("GRAPHVEIN_TEST_POSTGRES_URL is required")
				}
				t.Skip("GRAPHVEIN_TEST_POSTGRES_URL is unset")
			}
			test(t, func() (store.Store, string) {
				t.Helper()
				var s store.Store
				var err error
				if backend == "sqlite" {
					s, err = sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
				} else {
					s, err = postgres.Open(ctx, url)
				}
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { s.Close() })
				return s, "staging-" + strings.ToLower(rand.Text())
			})
		})
	}
}

// withStaging runs f with staging set to on, restoring the default.
func withStaging(on bool, f func()) {
	defer func(previous bool) { stageFacts = previous }(stageFacts)
	stageFacts = on
	f()
}

// stagingRun is one emit and its fact cache rows for every scanned file and
// its entry point payload row, by path (payload under the run's version, and whether a staged row is left).
type stagingRun struct {
	stream  []byte
	summary Summary
	cached  map[string]string
	staged  map[string]bool
}

func stagingEmit(t *testing.T, root string, s store.Store, opt Options, staging bool, extract func(string, []byte, *parse.Node, string) (typescript.Facts, error)) stagingRun {
	t.Helper()
	ctx := context.Background()
	var out stagingRun
	var stream bytes.Buffer
	var err error
	withStaging(staging, func() { out.summary, err = emit(ctx, root, s, &stream, opt, extract) })
	if err != nil {
		t.Fatal(err)
	}
	// The header names the repository, which differs between the stores of
	// one Postgres database; the records after it do not.
	_, out.stream, _ = bytes.Cut(stream.Bytes(), []byte("\n"))
	scanned, err := scan.Walk(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	version := fmt.Sprintf("%s/max=%d", Version, 2<<20)
	out.cached, out.staged = map[string]string{}, map[string]bool{}
	for _, f := range scanned.Files {
		for _, path := range []string{f.Record.Path, store.EntryCachePath(f.Record.Path)} {
			data, err := s.FactCache(ctx, opt.Repository, path, f.Record.ContentHash, version)
			if err != nil {
				t.Fatal(err)
			}
			if data != nil {
				out.cached[path] = string(data)
			}
			data, err = s.FactCache(ctx, opt.Repository, path, f.Record.ContentHash, stagedVersion(version))
			if err != nil {
				t.Fatal(err)
			}
			out.staged[path] = data != nil
		}
		// A file's facts and its payload row are stored together.
		path := store.EntryCachePath(f.Record.Path)
		// The masked row is no JSON everywhere (secretmask).
		held := strings.Contains(out.cached[f.Record.Path], `"Entry":true`)
		if held != (out.cached[path] != "") || out.staged[path] && !out.staged[f.Record.Path] {
			t.Fatalf("%s says %v of its payload row, which is there: %v", f.Record.Path, held, out.cached[path] != "")
		}
	}
	return out
}

// sameRuns fails unless a staged run emitted what the in-memory run did,
// with the same parse counts, and cached the same bytes for every file.
func sameRuns(t *testing.T, label string, memory, staged stagingRun) {
	t.Helper()
	if !bytes.Equal(memory.stream, staged.stream) {
		t.Fatalf("%s: the staged run's snapshot differs from the in-memory run's\nin memory:\n%s\nstaged:\n%s", label, memory.stream, staged.stream)
	}
	if memory.summary.Parsed != staged.summary.Parsed || memory.summary.Reused != staged.summary.Reused || memory.summary.Dropped != staged.summary.Dropped {
		t.Fatalf("%s: summaries differ: %+v, %+v", label, memory.summary, staged.summary)
	}
	if len(memory.cached) != len(staged.cached) {
		t.Fatalf("%s: %d cached files in memory, %d staged", label, len(memory.cached), len(staged.cached))
	}
	for file, data := range memory.cached {
		if staged.cached[file] != data {
			t.Fatalf("%s: the fact cache entry of %s differs", label, file)
		}
	}
	// A staged entry is left only by a file dropped while linking (one row
	// per path: such a file has no cached entry).
	left := 0
	for path, kept := range staged.staged {
		if kept && !strings.HasPrefix(path, store.EntryCachePrefix) {
			left++
		}
	}
	if left > staged.summary.Dropped {
		t.Fatalf("%s: %d staged entries left after the run, %d files dropped", label, left, staged.summary.Dropped)
	}
}

// copyRepository copies a committed fixture and restores the inert names
// the TypeScript repository fixture uses (testdata/repos/README.md).
func copyRepository(t *testing.T, fixture string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(fixture) == "typescript" {
		for _, names := range [][2]string{{"_graphveinignore", ".graphveinignore"}, {"_claude", ".claude"}, {"nested/_gitignore", "nested/.gitignore"}, {"nested/_skip.ts", "nested/skip.ts"}} {
			if err := os.Rename(filepath.Join(root, names[0]), filepath.Join(root, names[1])); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

// TestStagingMatchesInMemory checks T116 MEM-B on the language repository
// fixtures and both backends: a first index, its unchanged re-index, a
// re-index after an edit and a run with one file failing extraction emit
// the same snapshot and cache the same bytes with staging as without, and
// no staged entry outlives a run.
func TestStagingMatchesInMemory(t *testing.T) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		for _, fixture := range []string{"typescript", "go", "python", "rust", "identities"} {
			t.Run(fixture, func(t *testing.T) {
				root := copyRepository(t, filepath.Join("../../testdata/repos", fixture))
				memoryStore, memoryRepository := open()
				stagedStore, stagedRepository := open()
				memoryOpt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
				opt := memoryOpt
				opt.Repository = stagedRepository
				first := stagingEmit(t, root, memoryStore, memoryOpt, false, extractFile)
				staged := stagingEmit(t, root, stagedStore, opt, true, extractFile)
				if staged.summary.Parsed == 0 {
					t.Fatal("the fixture parsed nothing")
				}
				sameRuns(t, "first index", first, staged)
				warm := stagingEmit(t, root, stagedStore, opt, true, extractFile)
				if warm.summary.Parsed != 0 || !bytes.Equal(warm.stream, first.stream) {
					t.Fatalf("unchanged re-index: %+v", warm.summary)
				}
				sameRuns(t, "unchanged re-index", stagingEmit(t, root, memoryStore, memoryOpt, false, extractFile), warm)

				// One edited file is parsed (and staged) again.
				scanned, err := scan.Walk(context.Background(), root)
				if err != nil {
					t.Fatal(err)
				}
				var edited string
				for _, f := range scanned.Files {
					if supported(f.Record.Language) && f.Record.Language != "html" {
						edited = f.Record.Path
						break
					}
				}
				full := filepath.Join(root, filepath.FromSlash(edited))
				data, err := os.ReadFile(full)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, append(data, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				memoryEdit := stagingEmit(t, root, memoryStore, memoryOpt, false, extractFile)
				stagedEdit := stagingEmit(t, root, stagedStore, opt, true, extractFile)
				if stagedEdit.summary.Parsed != 1 {
					t.Fatalf("edit re-index parsed %d files, want 1", stagedEdit.summary.Parsed)
				}
				sameRuns(t, "re-index after an edit", memoryEdit, stagedEdit)

				// A file whose extraction fails is a diagnostic; the other
				// files are staged and cached as before.
				failing := func(file string, source []byte, node *parse.Node, language string) (typescript.Facts, error) {
					if file == edited {
						return typescript.Facts{}, errors.New("injected extraction failure")
					}
					return extractFile(file, source, node, language)
				}
				if err := os.WriteFile(full, append(data, '\n', '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				memoryFail := stagingEmit(t, root, memoryStore, memoryOpt, false, failing)
				stagedFail := stagingEmit(t, root, stagedStore, opt, true, failing)
				if !bytes.Contains(stagedFail.stream, []byte("injected extraction failure")) {
					t.Fatal("the extraction failure left no diagnostic")
				}
				sameRuns(t, "extraction failure", memoryFail, stagedFail)
			})
		}
	})
}

// failingStore fails PromoteFactCache, or saving a staged entry, as a run
// interrupted at that point would stop.
type failingStore struct {
	store.Store
	promote, stage bool
}

var errInjected = errors.New("injected store failure")

func (s failingStore) PromoteFactCache(ctx context.Context, repository, from, to string, entries []store.FactCacheKey) error {
	if s.promote {
		return errInjected
	}
	return s.Store.PromoteFactCache(ctx, repository, from, to, entries)
}

func (s failingStore) SaveFactCache(ctx context.Context, repository, path, hash, version string, data []byte) error {
	if s.stage && strings.HasPrefix(version, "+") {
		return errInjected
	}
	return s.Store.SaveFactCache(ctx, repository, path, hash, version, data)
}

func (s failingStore) SaveFactCacheRows(ctx context.Context, repository, hash, version string, rows []store.FactCacheRow) error {
	if s.stage && strings.HasPrefix(version, "+") {
		return errInjected
	}
	return s.Store.SaveFactCacheRows(ctx, repository, hash, version, rows)
}

// TestStagingInterruptedRun checks that a run that stops after staging
// (before or while promoting) fails, that nothing it staged is served to
// the next run under the run's version, and that the next run parses
// every file again and emits what a clean first index emits.
func TestStagingInterruptedRun(t *testing.T) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		for _, c := range [][2]string{{"typescript", "promote"}, {"typescript", "stage"}, {"python", "promote"}, {"python", "stage"}} {
			t.Run(c[0]+"/"+c[1], func(t *testing.T) {
				root, failure := copyRepository(t, "../../testdata/repos/"+c[0]), c[1]
				ctx := context.Background()
				clean, cleanRepository := open()
				opt := Options{Repository: cleanRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
				want := stagingEmit(t, root, clean, opt, false, extractFile)

				s, repository := open()
				opt.Repository = repository
				broken := failingStore{Store: s, promote: failure == "promote", stage: failure == "stage"}
				var stream bytes.Buffer
				_, err := Emit(ctx, root, broken, &stream, opt)
				if !errors.Is(err, errInjected) {
					t.Fatalf("the interrupted run returned %v", err)
				}
				after := stagingEmit(t, root, s, opt, true, extractFile)
				if after.summary.Parsed != want.summary.Parsed || after.summary.Reused != 0 {
					t.Fatalf("the run after the interrupted one replayed staged facts: %+v", after.summary)
				}
				sameRuns(t, "after an interrupted run", want, after)
			})
		}
	})
}

// TestStagingFixtures compares staged and in-memory first indexes and the
// staged re-index on every committed fixture directory that has a golden
// output (SQLite): the staged facts round-trip through the fact cache, so
// any field the cache encoding loses would show here.
func TestStagingFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("indexes every fixture three times")
	}
	entries, err := os.ReadDir("../../testdata/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	cache := parsetest.CacheDir(t)
	compared := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join("../../testdata/fixtures", e.Name()+".golden.json")); err != nil {
			continue
		}
		compared++
		t.Run(e.Name(), func(t *testing.T) {
			root := copyRepository(t, filepath.Join("../../testdata/fixtures", e.Name()))
			memoryStore, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "memory.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer memoryStore.Close()
			stagedStore, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "staged.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer stagedStore.Close()
			opt := Options{Repository: "fixture", GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: cache}}
			memory := stagingEmit(t, root, memoryStore, opt, false, extractFile)
			staged := stagingEmit(t, root, stagedStore, opt, true, extractFile)
			sameRuns(t, "first index", memory, staged)
			warm := stagingEmit(t, root, stagedStore, opt, true, extractFile)
			files := 0
			for path := range staged.cached {
				if !strings.HasPrefix(path, store.EntryCachePrefix) {
					files++
				}
			}
			if warm.summary.Parsed != staged.summary.Parsed-files {
				t.Fatalf("re-index parsed %d files, want the %d not cached", warm.summary.Parsed, staged.summary.Parsed-files)
			}
			sameRuns(t, "unchanged re-index", stagingEmit(t, root, memoryStore, opt, false, extractFile), warm)
		})
	}
	if compared < 100 {
		t.Fatalf("compared %d fixtures, want the committed set", compared)
	}
}

// countingStore counts the fact cache reads by path. The index reads the
// store from one goroutine at a time but for the passes that restore
// payloads, so a mutex guards the counts.
type countingStore struct {
	store.Store
	mu    *sync.Mutex
	reads map[string]int
}

func (s countingStore) FactCache(ctx context.Context, repository, path, hash, version string) ([]byte, error) {
	s.mu.Lock()
	s.reads[path]++
	s.mu.Unlock()
	return s.Store.FactCache(ctx, repository, path, hash, version)
}

// TestStagingPythonPrograms checks that the Python entry pass reads the
// payloads the index left in the fact cache one file at a time: two
// console scripts import one shared module, and the staged first index and
// a re-index after an edit (the shared module replayed) emit what the
// in-memory runs emit. The shared module's facts are read by the index alone
// (read-back or cache phase, after the first index's cache miss); its
// payload row is read once by the pass's checks, and then once by each
// program that runs it when nothing is kept between programs (budget 0), or
// once for both within the default budget.
func TestStagingPythonPrograms(t *testing.T) {
	for _, c := range []struct {
		name   string
		budget int
		reads  int
	}{{"released per program", 0, 3}, {"kept between programs", -1, 2}} {
		t.Run(c.name, func(t *testing.T) {
			if c.budget >= 0 {
				defer entry.SetPythonResidentBudget(c.budget)()
			}
			stagingPythonPrograms(t, c.reads)
		})
	}
}

func stagingPythonPrograms(t *testing.T, payloadReads int) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		root := t.TempDir()
		files := map[string]string{
			"pyproject.toml": "[project]\nname = \"p\"\nversion = \"0.1.0\"\nrequires-python = \">=3.14\"\ndependencies = [\"typer==0.29.2\"]\n\n[project.scripts]\npa = \"p.a:app\"\npb = \"p.b:app\"\n",
			"uv.lock":        "version = 1\nrevision = 3\nrequires-python = \">=3.14\"\n\n[[package]]\nname = \"typer\"\nversion = \"0.29.2\"\nsource = { registry = \"https://pypi.org/simple\" }\n\n[[package]]\nname = \"p\"\nversion = \"0.1.0\"\nsource = { editable = \".\" }\n\n[package.metadata]\nrequires-dist = [{ name = \"typer\", specifier = \"==0.29.2\" }]\n",
			"p/__init__.py":  "",
			"p/shared.py":    "import typer\n\n\ndef greet(name: str) -> None:\n    print(name)\n",
			"p/a.py":         "import typer\n\nfrom p.shared import greet\n\napp = typer.Typer()\n\n\n@app.command()\ndef hello(name: str) -> None:\n    greet(name)\n",
			"p/b.py":         "import typer\n\nfrom p.shared import greet\n\napp = typer.Typer()\n\n\n@app.command()\ndef bye(name: str) -> None:\n    greet(name)\n",
		}
		for name, src := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		ctx := context.Background()
		memoryStore, memoryRepository := open()
		stagedStore, stagedRepository := open()
		memoryOpt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
		opt := memoryOpt
		opt.Repository = stagedRepository
		run := func(label string, factReads int) {
			t.Helper()
			memory := stagingEmit(t, root, memoryStore, memoryOpt, false, extractFile)
			if !bytes.Contains(memory.stream, []byte(`"cli_command"`)) {
				t.Fatalf("%s: no command record\n%s", label, memory.stream)
			}
			reads := map[string]int{}
			var stream bytes.Buffer
			var err error
			withStaging(true, func() {
				_, err = emit(ctx, root, countingStore{Store: stagedStore, mu: &sync.Mutex{}, reads: reads}, &stream, opt, extractFile)
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, records, _ := bytes.Cut(stream.Bytes(), []byte("\n")); !bytes.Equal(records, memory.stream) {
				t.Fatalf("%s: the staged run's snapshot differs\nin memory:\n%s\nstaged:\n%s", label, memory.stream, records)
			}
			if got := reads["p/shared.py"]; got != factReads {
				t.Fatalf("%s: the shared module's facts were read %d times, want %d", label, got, factReads)
			}
			if got := reads[store.EntryCachePath("p/shared.py")]; got != payloadReads {
				t.Fatalf("%s: the shared module's payload was read %d times, want %d", label, got, payloadReads)
			}
		}
		run("first index", 2)
		// p/a.py is parsed and staged again; p/shared.py is replayed, its
		// payload left in its cached row.
		full := filepath.Join(root, "p", "a.py")
		if err := os.WriteFile(full, []byte(files["p/a.py"]+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("re-index after an edit", 1)
	})
}

// TestDroppedPythonPayload: a Python file dropped while linking keeps its
// facts and its payload staged, no run is served either, and the runs emit
// what the in-memory runs emit.
func TestDroppedPythonPayload(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"cli.py":   "import click\n\n\n@click.command()\ndef serve():\n    pass\n\n\nif __name__ == \"__main__\":\n    serve()\n",
		"ghost.py": "import click\n\nfrom cli import serve\n\n\n@click.command()\ndef ghost():\n    serve()\n\n\nif __name__ == \"__main__\":\n    ghost()\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	extract := func(file string, source []byte, node *parse.Node, language string) (typescript.Facts, error) {
		out, err := extractFile(file, source, node, language)
		if file == "ghost.py" && out.Python != nil && len(out.Nodes) > 0 {
			out.Nodes[0].Kind = ""
		}
		return out, err
	}
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		memoryStore, memoryRepository := open()
		stagedStore, stagedRepository := open()
		opt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-24T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
		memory := stagingEmit(t, root, memoryStore, opt, false, extract)
		opt.Repository = stagedRepository
		for _, label := range []string{"first index", "re-index"} {
			got := stagingEmit(t, root, stagedStore, opt, true, extract)
			if got.summary.Dropped != 1 || got.cached["cli.py"] == "" || got.cached[store.EntryCachePath("cli.py")] == "" {
				t.Fatalf("%s: %+v, cached %d rows", label, got.summary, len(got.cached))
			}
			if !got.staged["ghost.py"] || !got.staged[store.EntryCachePath("ghost.py")] || got.cached["ghost.py"] != "" || got.cached[store.EntryCachePath("ghost.py")] != "" {
				t.Fatalf("%s: the rows of the dropped file are served", label)
			}
			if !bytes.Equal(got.stream, memory.stream) {
				t.Fatalf("%s: the snapshot differs from the in-memory run's", label)
			}
		}
	})
}

// TestPythonPayloadsOfSeveralRepositories: runs for two repositories of one
// store at the same time keep their payload rows apart, and a branch run
// after an edit reads the payloads of the unchanged files from the main
// repository's rows.
func TestPythonPayloadsOfSeveralRepositories(t *testing.T) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		ctx := context.Background()
		s, main := open()
		cache := parsetest.CacheDir(t)
		tree := func(command string) string {
			root := t.TempDir()
			for name, text := range map[string]string{
				"pyproject.toml": "[project]\nname = \"tool\"\nversion = \"0.1.0\"\nrequires-python = \">=3.14\"\ndependencies = [\"click==8.5.1\"]\n\n[project.scripts]\ntool = \"p.app:cli\"\n",
				"uv.lock":        "version = 1\nrevision = 3\nrequires-python = \">=3.14\"\n\n[[package]]\nname = \"click\"\nversion = \"8.5.1\"\nsource = { registry = \"https://pypi.org/simple\" }\n\n[[package]]\nname = \"tool\"\nversion = \"0.1.0\"\nsource = { editable = \".\" }\n\n[package.metadata]\nrequires-dist = [{ name = \"click\", specifier = \"==8.5.1\" }]\n",
				"p/__init__.py":  "",
				"p/shared.py":    "import click\n\n\n@click.group()\ndef cli():\n    pass\n\n\n@cli.command(\"" + command + "\")\ndef run():\n    pass\n",
				"p/app.py":       "from p.shared import cli\n",
			} {
				full := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return root
		}
		run := func(root, repository, fallback string, into store.Store) ([]byte, Summary, error) {
			var out bytes.Buffer
			summary, err := Emit(ctx, root, into, &out, Options{Repository: repository, CacheFallback: fallback, GeneratedAt: "2026-12-24T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: cache}})
			_, records, _ := bytes.Cut(out.Bytes(), []byte("\n"))
			return records, summary, err
		}
		alone := func(root string) []byte {
			clean, repository := open()
			records, _, err := run(root, repository, "", clean)
			if err != nil || !bytes.Contains(records, []byte(`"cli_command"`)) {
				t.Fatalf("no command record (%v):\n%s", err, records)
			}
			return records
		}
		roots, repositories := []string{tree("serve"), tree("halt")}, []string{main, main + "-second"}
		want := [][]byte{alone(roots[0]), alone(roots[1])}
		got, errs := make([][]byte, 2), make([]error, 2)
		var wg sync.WaitGroup
		for i := range roots {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got[i], _, errs[i] = run(roots[i], repositories[i], "", s)
			}()
		}
		wg.Wait()
		for i := range roots {
			if errs[i] != nil || !bytes.Equal(got[i], want[i]) {
				t.Fatalf("run %d beside another differs from the run alone (%v)", i, errs[i])
			}
		}
		// p/app.py is edited in the branch; p/shared.py comes from main's rows.
		if err := os.WriteFile(filepath.Join(roots[0], "p", "app.py"), []byte("from p.shared import cli\n\nNAME = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		branch, summary, err := run(roots[0], main+"-branch", main, s)
		if err != nil || summary.Parsed != 1 || summary.Reused != 2 || !bytes.Equal(branch, alone(roots[0])) {
			t.Fatalf("the branch run differs from a first index: %+v (%v)", summary, err)
		}
	})
}

// TestInlinePythonPayloadIsAMiss: a row written before the payload had a row
// of its own (ADR 0006 Revision 3) holds it inline; the file is parsed
// again instead of being replayed without its payload.
func TestInlinePythonPayloadIsAMiss(t *testing.T) {
	f := scan.File{Record: contract.File{Path: "cli.py", Language: "python"}}
	old := facts.Facts{Exports: map[string]string{}, Python: &facts.PythonFacts{EntryVersion: facts.PyEntryVersion, Entry: &facts.PyEntry{Main: true}}}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeCached(f, data); got.facts != nil || got.invalid != nil {
		t.Fatalf("an inline payload was replayed: %+v", got)
	}
	rows, err := encodeFacts("cli.py", old, nil)
	if err != nil || len(rows) != 2 || rows[1].Path != store.EntryCachePath("cli.py") {
		t.Fatal(rows, err)
	}
	if got := decodeCached(f, rows[0].Payload); got.facts == nil || !got.deferred || got.facts.Python.Entry != nil {
		t.Fatalf("the split row was not replayed, or its payload not marked: %+v", got)
	}
	old.Python.Entry = nil
	if rows, err = encodeFacts("cli.py", old, nil); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if got := decodeCached(f, rows[0].Payload); got.facts == nil || got.deferred {
		t.Fatalf("a file without a payload was marked: %+v", got)
	}
}

// TestDecodeStagedRustPayload: a staged Rust file's entry point payload
// is left in its own staged row (splitMark), as a replayed one's is, so the
// first index does not hold it from validation to the end of linking;
// entryCache.restore reads it back when the Rust pass runs.
func TestDecodeStagedRustPayload(t *testing.T) {
	rs := facts.Facts{Exports: map[string]string{}, Rust: &facts.RustFacts{EntryVersion: facts.RsEntryVersion, Entry: &facts.RsEntry{Gate: facts.RsGateBin, Bin: true}}}
	rows, err := encodeFacts("src/main.rs", rs, nil)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	got := decodeStaged(scan.File{Record: contract.File{Path: "src/main.rs", Language: "rust"}}, rows[0].Payload)
	if got.invalid != nil || got.facts == nil || !got.deferred || got.facts.Rust == nil || got.facts.Rust.Entry != nil || got.facts.Rust.EntryVersion != facts.RsEntryVersion {
		t.Fatalf("the staged Rust payload was decoded or not marked: %+v", got)
	}
	rs.Rust.Entry = nil
	if rows, err = encodeFacts("src/lib.rs", rs, nil); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if got := decodeStaged(scan.File{Record: contract.File{Path: "src/lib.rs", Language: "rust"}}, rows[0].Payload); got.facts == nil || got.deferred {
		t.Fatalf("a staged Rust file without a payload was marked: %+v", got)
	}
}

// TestRelinkReadsRouteSyntaxAgain drops a file while linking, after the
// route syntax was released for the entry point pass: the next link pass
// must read it back and link the routes as a run that kept it (ADR 0094
// Revision 3).
func TestRelinkReadsRouteSyntaxAgain(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"package.json":  `{"name":"app","dependencies":{"express":"4.21.0"}}`,
		"src/users.ts":  "import { Router } from 'express'\nexport const users = Router()\nusers.get('/:id', (req, res) => { res.json({ id: req.params.id }) })\n",
		"src/app.ts":    "import express from 'express'\nimport { users } from './users'\nconst app = express()\napp.use('/api/users', users)\napp.listen(3000)\n",
		"src/client.ts": "export async function load(id: string) { return fetch(`/api/users/${id}`) }\n",
		"src/unread.ts": "declare const $: any\nexport const ping = () => $.ajax({ url: '/api/users/1' })\n",
		"src/ghost.ts":  "import { load } from './client'\nexport function ghost() { return load('1') }\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// ghost.ts names a caller it does not emit: its linked edge is invalid,
	// so the file is dropped by the first link pass.
	extract := func(file string, source []byte, node *parse.Node, language string) (typescript.Facts, error) {
		out, err := extractFile(file, source, node, language)
		if file == "src/ghost.ts" {
			for i := range out.Calls {
				out.Calls[i].Source = "function:src/ghost.ts#nowhere"
			}
		}
		return out, err
	}
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		memoryStore, memoryRepository := open()
		stagedStore, stagedRepository := open()
		opt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-23T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
		memory := stagingEmit(t, root, memoryStore, opt, false, extract)
		opt.Repository = stagedRepository
		released := stagingEmit(t, root, stagedStore, opt, true, extract)
		if released.summary.Dropped != 1 {
			t.Fatalf("%d files dropped, want ghost.ts", released.summary.Dropped)
		}
		for _, want := range []string{`"kind":"client_call"`, `/api/users/{id}`, `"code":"client_not_read"`} {
			if !bytes.Contains(released.stream, []byte(want)) {
				t.Errorf("the relinked snapshot has no %s", want)
			}
		}
		sameRuns(t, "relink", memory, released)
		// Replayed files are read back from their promoted rows.
		again := stagingEmit(t, root, stagedStore, opt, true, extract)
		if again.summary.Parsed != 1 || again.summary.Dropped != 1 || !bytes.Equal(again.stream, released.stream) {
			t.Fatalf("re-index: %+v", again.summary)
		}
	})
}

// TestStagedVersionLength: a staged row is promoted in place only when both
// versions are of one length (stagedVersion).
func TestStagedVersionLength(t *testing.T) {
	v := fmt.Sprintf("%s/max=%d", Version, 2<<20)
	if s := stagedVersion(v); len(s) != len(v) || s == v {
		t.Errorf("%q is staged as %q", v, s)
	}
}
