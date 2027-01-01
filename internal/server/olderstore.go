package server

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/graphvein/graphvein/internal/store"
)

// An index made by an earlier version (store.ErrOlderStore) can't be read,
// but it can be re-indexed: the run upgrades it under the index lock. Its
// entry opens with an olderStore, and until a run upgraded the store only the
// re-index endpoint answers; every other request is refused with older_store.

// olderText is the message of older_store.
const olderText = "this index was made by an earlier version of Graphvein; re-index it to use it (Re-index in the app, or graphvein index)"

// olderStore stands in for the read store of an index an earlier version
// made. Until ready succeeds only Runs and Close may be called.
type olderStore struct {
	// Store is the read store once it opened.
	store.Store
	open func(context.Context) (store.Store, error)
	runs func(ctx context.Context, repository string) ([]store.Run, error)

	mu     sync.Mutex
	opened bool
	closed bool
}

// OlderStore returns the store of an index an earlier version made: open
// opens it for reading, which fails with store.ErrOlderStore until a run
// upgraded it, and runs reads the runs it lists meanwhile, so that a re-index
// never replaces an external indexer's facts.
func OlderStore(open func(context.Context) (store.Store, error), runs func(ctx context.Context, repository string) ([]store.Run, error)) store.Store {
	return &olderStore{open: open, runs: runs}
}

// ready opens the store when a run has upgraded it.
func (s *olderStore) ready(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opened {
		return nil
	}
	if s.closed {
		return errors.New("the index is closed")
	}
	st, err := s.open(ctx)
	if err != nil {
		return err
	}
	s.Store, s.opened = st, true
	return nil
}

func (s *olderStore) Runs(ctx context.Context, repository string) ([]store.Run, error) {
	err := s.ready(ctx)
	if errors.Is(err, store.ErrOlderStore) {
		return s.runs(ctx, repository)
	}
	if err != nil {
		return nil, err
	}
	return s.Store.Runs(ctx, repository)
}

func (s *olderStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if !s.opened {
		return nil
	}
	return s.Store.Close()
}

// readable reports whether the index of opt can be read now: a 409
// older_store while an earlier version's is not upgraded yet.
func (o Options) readable(ctx context.Context) error {
	s, ok := o.Store.(*olderStore)
	if !ok {
		return nil
	}
	err := s.ready(ctx)
	if errors.Is(err, store.ErrOlderStore) {
		return &apiError{http.StatusConflict, "older_store", olderText}
	}
	return err
}
