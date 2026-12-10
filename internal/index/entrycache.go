package index

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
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
	// err is the first store error; the run fails with it.
	err error
}

type entryCacheEntry struct {
	key  string
	data []byte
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

// flush writes the outputs the last link stored.
func (c *entryCache) flush() error {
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
		if err := c.store.SaveFactCache(c.ctx, c.repository, store.LinkCachePath(pass), p.key, c.version, p.data); err != nil {
			return fmt.Errorf("saving the %s entry point cache: %w", pass, err)
		}
	}
	c.pending = nil
	return nil
}

// entryPayloads is the part of a cached fact entry restore decodes.
type entryPayloads struct {
	TypeScript *struct{ Entry *facts.TSEntry }
	Go         *struct{ Entry *facts.GoEntry }
}

// restore implements entry.Input.Restore: it reads back, from the fact
// cache entry each was replayed from, the payloads the cache phase left
// out of the view's TypeScript and Go facts (entryMark). The entry is the one the
// cache phase validated (same path, content hash and version; the index
// lock keeps other runs out). A store error or an entry that no longer
// decodes fails the run (err).
func (c *entryCache) restore(in entry.Input) entry.Input {
	in.TypeScript = c.restoreFamily(in.TypeScript, false)
	in.Go = c.restoreFamily(in.Go, true)
	return in
}

// restoreFamily restores the TypeScript payloads of files (golang false)
// or the Go ones. The TypeScript map holds every file, the others with
// placeholder facts: only a file whose facts are of the family has a
// payload to restore there.
func (c *entryCache) restoreFamily(files map[string]facts.Facts, golang bool) map[string]facts.Facts {
	if c.err != nil || len(files) == 0 {
		return files
	}
	var out map[string]facts.Facts
	for file := range files {
		repo, ok := c.deferred[file]
		if fx := files[file]; !ok || golang && fx.Go == nil || !golang && fx.TypeScript == nil {
			continue
		}
		if out == nil {
			out = make(map[string]facts.Facts, len(files))
			for k, v := range files {
				out[k] = v
			}
		}
		data, err := c.store.FactCache(c.ctx, repo, file, c.hashes[file].Hash, c.version)
		var payload entryPayloads
		if err == nil && (len(data) == 0 || json.Unmarshal(data, &payload) != nil) {
			err = fmt.Errorf("the cached facts of %s changed during the run", file)
		}
		if err != nil {
			c.err = fmt.Errorf("reading the entry point payload of %s: %w", file, err)
			return files
		}
		fx := out[file]
		switch {
		case !golang && payload.TypeScript != nil && payload.TypeScript.Entry != nil:
			t := *fx.TypeScript
			t.Entry = payload.TypeScript.Entry
			fx.TypeScript = &t
		case golang && payload.Go != nil && payload.Go.Entry != nil:
			g := *fx.Go
			g.Entry = payload.Go.Entry
			fx.Go = &g
		default:
			c.err = fmt.Errorf("reading the entry point payload of %s: the cached facts of %s changed during the run", file, file)
			return files
		}
		out[file] = fx
	}
	if out == nil {
		return files
	}
	return out
}
