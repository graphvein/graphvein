package server

import (
	"context"
	"log/slog"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/shownhash"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds what every answer with lines of a file shares: the parts of
// the file that no answer shows (ADR 0157). They are looked up by the file's
// content, before anything is asked of its text, so neither what an answer
// holds nor how long it takes depends on a hidden text.

// hiddenFiles has the ranges of the files of one index.
type hiddenFiles struct {
	store      store.Store
	repository string

	mu     sync.Mutex
	kept   secretplaces.Kept // as the last index run saved them
	loaded time.Time
	made   secretplaces.Kept // made here, for files the run did not read
	// computed counts the files read for their ranges, and looked the lines
	// that searches compared with a pattern, for the tests.
	computed int
	looked   atomic.Int64
}

const (
	// reloadHidden is how old the saved ranges may be before a file they
	// don't have asks for newer ones.
	reloadHidden = 10 * time.Second
	// maxMade bounds the files whose ranges are kept here.
	maxMade = 20_000
	// maxHiddenIndexes bounds the indexes whose ranges are kept.
	maxHiddenIndexes = 8
)

var hiddenIndexes struct {
	sync.Mutex
	list []*hiddenFiles // the one used last is the last
}

// hiddenOf is the ranges of an index. A search and a view of one index share
// them, whatever handler asks.
func hiddenOf(s store.Store, repository string) *hiddenFiles {
	if s != nil && !reflect.ValueOf(s).Comparable() {
		return &hiddenFiles{store: s, repository: repository, made: secretplaces.Kept{}}
	}
	hiddenIndexes.Lock()
	defer hiddenIndexes.Unlock()
	list := hiddenIndexes.list
	for i, h := range list {
		if h.store == s && h.repository == repository {
			hiddenIndexes.list = append(append(list[:i:i], list[i+1:]...), h)
			return h
		}
	}
	h := &hiddenFiles{store: s, repository: repository, made: secretplaces.Kept{}}
	if len(list) >= maxHiddenIndexes {
		list = list[1:]
	}
	hiddenIndexes.list = append(list[:len(list):len(list)], h)
	return h
}

// ranges are those of a file with this text (secretplaces.Text) and content
// hash.
func (h *hiddenFiles) ranges(ctx context.Context, file, hash, text string) []secretplaces.Range {
	if h == nil {
		return secretplaces.Ranges(file, text)
	}
	key := secretplaces.Key(file, hash)
	h.mu.Lock()
	r, ok := h.lookup(key)
	if !ok && time.Since(h.loaded) > reloadHidden {
		h.loaded = time.Now()
		if h.store != nil {
			data, err := h.store.FactCache(ctx, h.repository, store.HiddenRangesPath, store.HiddenRangesPath, secretplaces.HideVersion)
			if err == nil && len(data) > 0 {
				if kept, err := secretplaces.DecodeKept(data); err == nil {
					h.kept = kept
				} else {
					slog.Warn("the saved ranges of hidden texts are not readable, so they are made again", "error", err)
				}
			}
		}
		r, ok = h.lookup(key)
	}
	h.mu.Unlock()
	if ok && (len(r) == 0 || r[len(r)-1].End <= len(text)) {
		return r
	}
	r = secretplaces.Ranges(file, text)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.computed++
	if len(h.made) >= maxMade {
		h.made = secretplaces.Kept{}
	}
	h.made[key] = r
	return r
}

func (h *hiddenFiles) lookup(key string) ([]secretplaces.Range, bool) {
	if r, ok := h.kept[key]; ok {
		return r, true
	}
	r, ok := h.made[key]
	return r, ok
}

// view is a file as it may be shown.
func (h *hiddenFiles) view(ctx context.Context, file, hash, text string) *secretplaces.View {
	return secretplaces.NewView(text, h.ranges(ctx, file, hash, text))
}

// shownNode is a node as an answer may hold it.
func shownNode(n contract.Node) contract.Node {
	n.ContentHash = shownhash.Of(n.ContentHash)
	return n
}
