package index

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/template"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/secretmask"
	"github.com/graphvein/graphvein/internal/store"
)

// Staging (T116 MEM-B). A first index used to hold every parsed file's
// facts from its extraction to the end of the run, so its memory peaked
// at the end of parsing, with every file's facts and the parsers'
// WebAssembly memories held at once. Instead, each parsed file's cache
// entry is encoded as soon as the file is extracted and saved in the
// store's fact cache under the staging version (stagedVersion), and its
// facts are dropped from memory; once the parsers are closed, the staged
// entries are read back for validation, labels and linking, as a re-index
// reads its replayed entries. At cache save, a file that was validated and
// linked has its staged entry promoted to the run's version
// (store.PromoteFactCache): the bytes it was encoded to after extraction
// are the bytes it is cached under, never encoded twice. A file dropped
// while linking keeps its staged entry, which no lookup under the run's
// version serves, so the rule that only validated, linked files are
// replayed (ADR 0006) holds, and an interrupted run leaves only staged
// entries behind.

// stageFacts turns staging on. Tests turn it off to compare a run with the
// in-memory run it replaces; nothing else changes it.
var stageFacts = true

// stagedVersion is the fact cache version a parsed file's entry is staged
// under until it is promoted to version.
func stagedVersion(version string) string { return version + "+staged" }

// stagedEntry is one file's cache entry waiting to be encoded and saved.
type stagedEntry struct {
	path, hash string
	source     []byte
	value      any
}

// encodeFacts encodes a file's cache entry with every literal of its source
// that may be a secret replaced by its position (ADR 0122).
// secretmask.Restore turns it back with the same source. The entry point
// payload of a Python file gets a row of its own (store.EntryCachePath),
// and the file's row only says that there is one (splitPyFacts).
func encodeFacts(path string, value any, source []byte) ([]store.FactCacheRow, error) {
	paths := []string{path}
	var payload *facts.PyEntry
	if f, ok := value.(facts.Facts); ok && f.Python != nil && f.Python.Entry != nil {
		payload = f.Python.Entry
		value = splitFacts{Facts: f, Python: &splitPyFacts{PythonFacts: *f.Python, Entry: true}}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	encoded := [][]byte{data}
	if payload != nil {
		if data, err = json.Marshal(payload); err != nil {
			return nil, err
		}
		paths, encoded = append(paths, store.EntryCachePath(path)), append(encoded, data)
	}
	if encoded, err = secretmask.Checked(source, encoded...); err != nil {
		return nil, err
	}
	rows := make([]store.FactCacheRow, len(paths))
	for i := range paths {
		rows[i] = store.FactCacheRow{Path: paths[i], Payload: encoded[i]}
	}
	return rows, nil
}

// saveFacts encodes a file's cache entry and saves its rows under version.
func saveFacts(ctx context.Context, s store.Store, repository, path, hash, version string, value any, source []byte) error {
	rows, err := encodeFacts(path, value, source)
	if err != nil {
		return fmt.Errorf("encoding fact cache for %s: %w", path, err)
	}
	if len(rows) == 1 {
		err = s.SaveFactCache(ctx, repository, path, hash, version, rows[0].Payload)
	} else {
		err = s.SaveFactCacheRows(ctx, repository, hash, version, rows)
	}
	if err != nil {
		return fmt.Errorf("saving fact cache for %s: %w", path, err)
	}
	return nil
}

// stager encodes and saves staged entries on its own goroutine, so the
// encoding overlaps the parse of the next files; at most stagerQueue
// entries wait. The first error is kept and fails the run (finish).
type stager struct {
	ctx        context.Context
	store      store.Store
	repository string
	version    string
	queue      chan stagedEntry
	done       chan struct{}
	once       sync.Once
	err        error
}

// stagerQueue bounds the entries extracted and not yet saved.
const stagerQueue = 16

func newStager(ctx context.Context, s store.Store, repository, version string) *stager {
	st := &stager{ctx: ctx, store: s, repository: repository, version: version, queue: make(chan stagedEntry, stagerQueue), done: make(chan struct{})}
	go st.run()
	return st
}

func (st *stager) run() {
	defer close(st.done)
	for e := range st.queue {
		if st.err != nil {
			continue
		}
		if err := saveFacts(st.ctx, st.store, st.repository, e.path, e.hash, st.version, e.value, e.source); err != nil {
			st.err = fmt.Errorf("staging: %w", err)
		}
	}
}

// stage queues one file's entry; the caller drops its own reference.
func (st *stager) stage(path, hash string, source []byte, value any) {
	st.queue <- stagedEntry{path: path, hash: hash, source: source, value: value}
}

// finish waits for every queued entry to be saved and returns the first
// error. It is safe to call more than once.
func (st *stager) finish() error {
	st.once.Do(func() { close(st.queue) })
	<-st.done
	return st.err
}

// decodeStaged decodes one staged entry as the cache phase decodes a
// replayed one, leaving its entry point payload undecoded (entryMark):
// only the entry point passes read it, and entryCache.restore reads it
// back from the staged row when a pass runs, as it does for a replayed
// file from its cached row. A Python file's payload is in a row of its own
// (splitMark), staged and promoted with the file's row and read by pyEntry. Nothing else is checked: the entry is what
// this run's extraction encoded.
func decodeStaged(f scan.File, data []byte) (out cacheDecoded) {
	if len(data) == 0 {
		out.invalid = fmt.Errorf("the staged facts of %s are missing", f.Record.Path)
		return out
	}
	data, err := secretmask.Restore(data, f.Source)
	if err != nil {
		out.invalid = fmt.Errorf("reading the staged facts of %s: %w", f.Record.Path, err)
		return out
	}
	switch {
	case f.Record.Language == "html":
		var v template.Facts
		if err = json.Unmarshal(data, &v); err == nil {
			out.template = &v
		}
	case isTypeScript(f.Record.Language):
		var lazy lazyCachedFacts
		if err = json.Unmarshal(data, &lazy); err == nil {
			payload := lazy.CachedFacts
			var tsEntry, goEntry bool
			payload.Facts.TypeScript, tsEntry = lazy.TypeScript.plain()
			payload.Facts.Go, goEntry = lazy.Go.plain()
			out.payload, out.deferred = &payload, tsEntry || goEntry
		}
	default:
		var lazy lazyFacts
		if err = json.Unmarshal(data, &lazy); err == nil {
			cached := lazy.Facts
			var tsEntry, goEntry, pyEntry, rsEntry bool
			cached.TypeScript, tsEntry = lazy.TypeScript.plain()
			cached.Go, goEntry = lazy.Go.plain()
			cached.Python, pyEntry = lazy.Python.plain()
			cached.Rust, rsEntry = lazy.Rust.plain()
			out.facts, out.deferred = &cached, tsEntry || goEntry || pyEntry || rsEntry
		}
	}
	if err != nil {
		out.invalid = fmt.Errorf("decoding the staged facts of %s: %w", f.Record.Path, err)
	}
	return out
}
