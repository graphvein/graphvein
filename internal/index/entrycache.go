package index

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/secretmask"
	"github.com/graphvein/graphvein/internal/store"
)

// entryCache keeps the entry point passes' output in the store's fact
// cache (entry.Cache, ADR 0006 Revision 1), one entry per pass under
// store.LinkCachePath. Reads try the fallback repository first, as the
// fact cache does for a ref run; writes wait for flush, after linking, so
// a relink after dropped files stores only the last output, and go to the
// run's own repository only.
type entryCache struct {
	ctx        context.Context
	store      store.Store
	repository string
	fallback   string
	version    string
	pending    map[string]entryCacheEntry
	// deferred and hashes locate the payloads deferEntryPayload left out
	// (restore).
	deferred map[string]string
	hashes   map[string]entry.FileDigest
	// sources are the files' normalized sources, which the masked pieces
	// of their cached facts are read back from (facts).
	sources map[string][]byte
	// staged marks the deferred files parsed by this run, whose payload is
	// in their staged row until cache save promotes it (staging.go).
	staged map[string]bool
	// err is the first store error; the run fails with it.
	err error
}

type entryCacheEntry struct {
	key  string
	data []byte
	// plain data holds no text of a file and is stored as it is.
	plain bool
}

// Load implements entry.Cache.
func (c *entryCache) Load(pass, key string) ([]byte, bool) {
	if c.err != nil {
		return nil, false
	}
	if p, ok := c.pending[pass]; ok && p.key == key {
		return p.data, true
	}
	for _, repo := range []string{c.fallback, c.repository} {
		if repo == "" {
			continue
		}
		data, err := c.store.FactCache(c.ctx, repo, store.LinkCachePath(pass), key, c.version)
		if err != nil {
			c.err = fmt.Errorf("reading the %s entry point cache: %w", pass, err)
			return nil, false
		}
		if len(data) > 0 {
			return data, true
		}
	}
	return nil, false
}

// Save implements entry.Cache.
func (c *entryCache) Save(pass, key string, data []byte) {
	if c.pending == nil {
		c.pending = map[string]entryCacheEntry{}
	}
	c.pending[pass] = entryCacheEntry{key: key, data: data}
}

// SaveUnmasked keeps what holds no text of a file.
func (c *entryCache) SaveUnmasked(pass, key string, data []byte) {
	c.Save(pass, key, data)
	c.pending[pass] = entryCacheEntry{key: key, data: data, plain: true}
}

// flush writes the outputs the last link stored, masked as the records are.
func (c *entryCache) flush(records *secretmask.Records) error {
	if c.err != nil {
		return c.err
	}
	passes := make([]string, 0, len(c.pending))
	for pass := range c.pending {
		passes = append(passes, pass)
	}
	sort.Strings(passes)
	for _, pass := range passes {
		p := c.pending[pass]
		if !p.plain {
			p.data = records.Line(p.data)
		}
		if err := c.store.SaveFactCache(c.ctx, c.repository, store.LinkCachePath(pass), p.key, c.version, p.data); err != nil {
			return fmt.Errorf("saving the %s entry point cache: %w", pass, err)
		}
	}
	c.pending = nil
	return nil
}

// facts reads one file's cached facts with their masked pieces restored.
func (c *entryCache) facts(repo, file, version string) ([]byte, error) {
	return c.row(repo, file, file, version)
}

// row reads one of file's rows, at path, as facts does.
func (c *entryCache) row(repo, path, file, version string) ([]byte, error) {
	data, err := c.store.FactCache(c.ctx, repo, path, c.hashes[file].Hash, version)
	if err != nil {
		return nil, err
	}
	return secretmask.Restore(data, c.sources[file])
}

// restore implements entry.Input.Restore: it reads the payloads that
// the cache phase left out of the view's TypeScript, Go and Rust facts
// (splitMark) from their rows (store.EntryCachePath). The row was written with
// the entry the cache phase validated (same path, content hash and version; the
// index lock keeps other runs out), or, for a file this run parsed, with its
// staged entry, which is promoted only after linking. A store error or an
// entry that no longer decodes fails the run (err). Python payloads are
// read one file at a time by the Python pass (pyEntry).
func (c *entryCache) restore(in entry.Input) entry.Input {
	in.TypeScript = c.restoreFamily(in.TypeScript, familyTypeScript)
	in.Go = c.restoreFamily(in.Go, familyGo)
	in.Rust = c.restoreFamily(in.Rust, familyRust)
	return in
}

// The families whose entry point payloads restore reads back.
const (
	familyTypeScript = iota
	familyGo
	familyRust
)

// pyEntry implements entry.Input.PyEntry: it reads one Python file's
// payload from its own row (store.EntryCachePath), with the row's size,
// or returns nil for a file whose payload was not left out. The pass may
// read a payload again for a later program, so nothing here keeps it. A store
// error or a row that no longer decodes fails the run (err), as in
// restore.
func (c *entryCache) pyEntry(file string) (*facts.PyEntry, int) {
	repo, ok := c.deferred[file]
	if !ok || c.err != nil {
		return nil, 0
	}
	version := c.version
	if c.staged[file] {
		version = stagedVersion(version)
	}
	data, err := c.row(repo, store.EntryCachePath(file), file, version)
	var payload *facts.PyEntry
	if err == nil && (len(data) == 0 || json.Unmarshal(data, &payload) != nil || payload == nil) {
		err = fmt.Errorf("the cached facts of %s changed during the run", file)
	}
	if err != nil {
		c.err = fmt.Errorf("reading the entry point payload of %s: %w", file, err)
		return nil, 0
	}
	payload.Intern()
	return payload, len(data)
}

// restoreFamily restores the payloads of one family's files. The
// TypeScript map holds every file, the others with placeholder facts:
// only a file whose facts are of the family has a payload to restore
// there.
func (c *entryCache) restoreFamily(files map[string]facts.Facts, family int) map[string]facts.Facts {
	if c.err != nil || len(files) == 0 {
		return files
	}
	var paths []string
	for file, fx := range files {
		if _, ok := c.deferred[file]; !ok || family == familyGo && fx.Go == nil || family == familyTypeScript && fx.TypeScript == nil || family == familyRust && fx.Rust == nil {
			continue
		}
		paths = append(paths, file)
	}
	if len(paths) == 0 {
		return files
	}
	sort.Strings(paths)
	restored, failed := make([]facts.Facts, len(paths)), make([]error, len(paths))
	inParallel(len(paths), 1, func(i int) {
		restored[i], failed[i] = c.restoreFile(paths[i], files[paths[i]], family)
	})
	out := make(map[string]facts.Facts, len(files))
	for k, v := range files {
		out[k] = v
	}
	for i, file := range paths {
		if failed[i] != nil {
			c.err = fmt.Errorf("reading the entry point payload of %s: %w", file, failed[i])
			return files
		}
		out[file] = restored[i]
	}
	return out
}

// restoreFile returns fx, one file's facts, with its entry point payload.
func (c *entryCache) restoreFile(file string, fx facts.Facts, family int) (facts.Facts, error) {
	version := c.version
	if c.staged[file] {
		version = stagedVersion(version)
	}
	changed := fmt.Errorf("the cached facts of %s changed during the run", file)
	data, err := c.row(c.deferred[file], store.EntryCachePath(file), file, version)
	if err != nil {
		return fx, err
	}
	// The passes change none of it, but fx is shared: it gets a copy with the
	// payload.
	switch family {
	case familyTypeScript:
		t := *fx.TypeScript
		t.Entry = nil
		if err = json.Unmarshal(data, &t.Entry); err != nil || t.Entry == nil {
			return fx, changed
		}
		fx.TypeScript = &t
	case familyGo:
		g := *fx.Go
		g.Entry = nil
		if err = json.Unmarshal(data, &g.Entry); err != nil || g.Entry == nil {
			return fx, changed
		}
		fx.Go = &g
	case familyRust:
		r := *fx.Rust
		r.Entry = nil
		if err = json.Unmarshal(data, &r.Entry); err != nil || r.Entry == nil {
			return fx, changed
		}
		fx.Rust = &r
	}
	return fx, nil
}
