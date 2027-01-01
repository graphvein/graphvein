package server

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/scan"
)

// filesRead are the files of the checkout that one answer was made from, each
// with what the read gave. A cached answer that read files is served again
// only while a new read of each gives the same (workspace_cache.go).
type filesRead struct {
	mu   sync.Mutex
	seen map[checkoutFile]string
}

// checkoutFile is one read: the way of reading decides what a link or a
// special file gives.
type checkoutFile struct {
	root, file string
	confined   bool
}

type filesReadKey struct{}

// filesReadOf are the files noted for the request of ctx, nil when no one
// asks for them.
func filesReadOf(ctx context.Context) *filesRead {
	f, _ := ctx.Value(filesReadKey{}).(*filesRead)
	return f
}

// plain is a read of the presenter that notes the file.
func (f *filesRead) plain(root string) func(file string) ([]byte, error) {
	return func(file string) ([]byte, error) {
		data, err := readPlain(root, file)
		if f != nil {
			f.note(checkoutFile{root, file, false}, plainSum(data, err))
		}
		return data, err
	}
}

func (f *filesRead) note(at checkoutFile, sum string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil {
		f.seen = map[checkoutFile]string{}
	}
	if old, ok := f.seen[at]; ok && old != sum {
		// It changed while the answer was made: no later read gives both.
		sum = "changed"
	}
	f.seen[at] = sum
}

// unchanged reads the files again.
func (f *filesRead) unchanged() bool {
	if f == nil {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	files := make(chan checkoutFile)
	var changed atomic.Bool
	var wg sync.WaitGroup
	for range min(scan.Readers, len(f.seen)) {
		wg.Go(func() {
			for at := range files {
				if at.sum() != f.seen[at] {
					changed.Store(true)
				}
			}
		})
	}
	for at := range f.seen {
		if changed.Load() {
			break
		}
		files <- at
	}
	close(files)
	wg.Wait()
	return !changed.Load()
}

// sum reads the file now.
func (at checkoutFile) sum() string {
	if at.confined {
		return readConfined(at.root, at.file).sum()
	}
	return plainSum(readPlain(at.root, at.file))
}

func readPlain(root, file string) ([]byte, error) {
	return os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
}

func plainSum(data []byte, err error) string {
	if err != nil {
		return "not read"
	}
	return contract.ContentHash(data)
}

// sum is what the read gave, for a comparison.
func (r fileRead) sum() string { return r.state + " " + r.reason + " " + contract.ContentHash(r.data) }
