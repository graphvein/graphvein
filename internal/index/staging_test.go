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
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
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

// stagingRun is one emit and its fact cache rows for every scanned file
// (payload under the run's version, and whether a staged row is left).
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
		data, err := s.FactCache(ctx, opt.Repository, f.Record.Path, f.Record.ContentHash, version)
		if err != nil {
			t.Fatal(err)
		}
		if data != nil {
			out.cached[f.Record.Path] = string(data)
		}
		data, err = s.FactCache(ctx, opt.Repository, f.Record.Path, f.Record.ContentHash, stagedVersion(version))
		if err != nil {
			t.Fatal(err)
		}
		out.staged[f.Record.Path] = data != nil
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
	for _, kept := range staged.staged {
		if kept {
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
				memoryOpt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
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
	if s.stage && strings.HasSuffix(version, "+staged") {
		return errInjected
	}
	return s.Store.SaveFactCache(ctx, repository, path, hash, version, data)
}

// TestStagingInterruptedRun checks that a run that stops after staging
// (before or while promoting) fails, that nothing it staged is served to
// the next run under the run's version, and that the next run parses
// every file again and emits what a clean first index emits.
func TestStagingInterruptedRun(t *testing.T) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		root := copyRepository(t, "../../testdata/repos/typescript")
		for _, failure := range []string{"promote", "stage"} {
			t.Run(failure, func(t *testing.T) {
				ctx := context.Background()
				clean, cleanRepository := open()
				opt := Options{Repository: cleanRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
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
	cache := filepath.Join(t.TempDir(), "cache")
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
			if warm.summary.Parsed != staged.summary.Parsed-len(staged.cached) {
				t.Fatalf("re-index parsed %d files, want the %d not cached", warm.summary.Parsed, staged.summary.Parsed-len(staged.cached))
			}
			sameRuns(t, "unchanged re-index", stagingEmit(t, root, memoryStore, opt, false, extractFile), warm)
		})
	}
	if compared < 100 {
		t.Fatalf("compared %d fixtures, want the committed set", compared)
	}
}

// countingStore counts the fact cache reads of one path.
type countingStore struct {
	store.Store
	path  string
	reads *int
}

func (s countingStore) FactCache(ctx context.Context, repository, path, hash, version string) ([]byte, error) {
	if path == s.path {
		*s.reads++
	}
	return s.Store.FactCache(ctx, repository, path, hash, version)
}

// TestStagingPythonPrograms checks that the Python entry pass reads the
// payloads the index left in the fact cache one file at a time: two
// console scripts import one shared module, and the staged first index and
// a re-index after an edit (the shared module replayed) emit what the
// in-memory runs emit. The shared module's row is read once by the index
// (read-back or cache phase, after the first index's cache miss), once by
// the pass's checks, and then once by each program that runs it when
// nothing is kept between programs (budget 0), or once for both within the
// default budget.
func TestStagingPythonPrograms(t *testing.T) {
	for _, c := range []struct {
		name               string
		budget             int
		firstReads, reRead int
	}{{"released per program", 0, 5, 4}, {"kept between programs", -1, 4, 3}} {
		t.Run(c.name, func(t *testing.T) {
			if c.budget >= 0 {
				defer entry.SetPythonResidentBudget(c.budget)()
			}
			stagingPythonPrograms(t, c.firstReads, c.reRead)
		})
	}
}

func stagingPythonPrograms(t *testing.T, firstReads, reReads int) {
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
		memoryOpt := Options{Repository: memoryRepository, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
		opt := memoryOpt
		opt.Repository = stagedRepository
		run := func(label string, want int) {
			t.Helper()
			memory := stagingEmit(t, root, memoryStore, memoryOpt, false, extractFile)
			if !bytes.Contains(memory.stream, []byte(`"cli_command"`)) {
				t.Fatalf("%s: no command record\n%s", label, memory.stream)
			}
			reads := 0
			var stream bytes.Buffer
			var err error
			withStaging(true, func() {
				_, err = emit(ctx, root, countingStore{Store: stagedStore, path: "p/shared.py", reads: &reads}, &stream, opt, extractFile)
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, records, _ := bytes.Cut(stream.Bytes(), []byte("\n")); !bytes.Equal(records, memory.stream) {
				t.Fatalf("%s: the staged run's snapshot differs\nin memory:\n%s\nstaged:\n%s", label, memory.stream, records)
			}
			if reads != want {
				t.Fatalf("%s: the shared module's row was read %d times, want %d", label, reads, want)
			}
		}
		run("first index", firstReads)
		// p/a.py is parsed and staged again; p/shared.py is replayed, its
		// payload left in its cached row.
		full := filepath.Join(root, "p", "a.py")
		if err := os.WriteFile(full, []byte(files["p/a.py"]+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("re-index after an edit", reReads)
	})
}

// TestDecodeStagedRustPayload: a staged Rust file's entry point payload
// is left in its staged row (entryMark), as a replayed one's is, so the
// first index does not hold it from validation to the end of linking;
// entryCache.restore reads it back when the Rust pass runs.
func TestDecodeStagedRustPayload(t *testing.T) {
	rs := facts.Facts{Exports: map[string]string{}, Rust: &facts.RustFacts{EntryVersion: facts.RsEntryVersion, Entry: &facts.RsEntry{Gate: facts.RsGateBin, Bin: true}}}
	data, err := json.Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeStaged(scan.File{Record: contract.File{Path: "src/main.rs", Language: "rust"}}, data)
	if got.invalid != nil || got.facts == nil || !got.deferred || got.facts.Rust == nil || got.facts.Rust.Entry != nil || got.facts.Rust.EntryVersion != facts.RsEntryVersion {
		t.Fatalf("the staged Rust payload was decoded or not marked: %+v", got)
	}
	rs.Rust.Entry = nil
	if data, err = json.Marshal(rs); err != nil {
		t.Fatal(err)
	}
	if got := decodeStaged(scan.File{Record: contract.File{Path: "src/lib.rs", Language: "rust"}}, data); got.facts == nil || got.deferred {
		t.Fatalf("a staged Rust file without a payload was marked: %+v", got)
	}
}
